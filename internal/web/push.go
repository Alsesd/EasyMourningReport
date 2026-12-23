package web

import (
	"context"
	"crypto/ecdh"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"legkyi/internal/platform"
)

// Web Push: the browser registers a subscription (after the person allowed notifications), and a dispatcher sends
// every new notification to the recipient's browsers. Delivery never happens inside a write transaction: the
// notification row is written with the event, the dispatcher sends after the commit.

type pushKeyDTO struct {
	PublicKey string `json:"public_key"` // "" when push is not configured
}

func (a *App) mountPush(rt *Router) {
	rt.Handle("GET", "/push/key", a.authed(nil, a.pushKey))
	rt.Handle("POST", "/push/subscriptions", a.authed(nil, a.savePushSubscription))
	rt.Handle("DELETE", "/push/subscriptions", a.authed(nil, a.deletePushSubscription))
}

func (a *App) pushKey(w http.ResponseWriter, r *http.Request, p *platform.Principal) error {
	out := pushKeyDTO{}
	if a.Push != nil {
		pub, err := platform.VAPIDPublicKey(a.Push.Key)
		if err != nil {
			return err
		}
		out.PublicKey = pub
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (a *App) pushAllow() func(*url.URL) error {
	if a.Push != nil && a.Push.Allow != nil {
		return a.Push.Allow
	}
	return platform.AllowedPushEndpoint
}

// savePushSubscription takes a PushSubscription.toJSON() body. The endpoint is checked now (https, a known push
// service), because the server will later POST to it.
func (a *App) savePushSubscription(w http.ResponseWriter, r *http.Request, p *platform.Principal) error {
	if a.Push == nil {
		return HTTPError{Status: 404, Detail: "Push-сповіщення не налаштовано."}
	}
	body, err := ReadBody(r)
	if err != nil {
		return err
	}
	endpoint := body.String("endpoint", 1, 2000)
	var sub platform.PushSubscription
	sub.Endpoint = endpoint
	if keys := body.Object("keys"); keys != nil {
		sub.P256dh = keys.String("p256dh", 1, 200)
		sub.Auth = keys.String("auth", 1, 100)
	} else {
		body.Fail("keys", "Field required", "missing")
	}
	if err := body.Err(); err != nil {
		return err
	}
	sub.P256dh, sub.Auth = strings.TrimRight(sub.P256dh, "="), strings.TrimRight(sub.Auth, "=") // stored unpadded
	bad := FormError{Message: "Некоректна підписка на сповіщення."}
	u, perr := url.Parse(endpoint)
	if perr != nil || a.pushAllow()(u) != nil {
		return bad
	}
	if pub, err := platform.DecodePushKey(sub.P256dh); err != nil {
		return bad
	} else if _, err := ecdh.P256().NewPublicKey(pub); err != nil {
		return bad
	}
	if auth, err := platform.DecodePushKey(sub.Auth); err != nil || len(auth) != 16 {
		return bad
	}
	if err := a.write(r.Context(), func(tx *sql.Tx) error { return platform.SavePushSubscription(tx, p.User.ID, sub, a.now()) }); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, messageDTO{"Сповіщення на цьому пристрої увімкнено."})
	return nil
}

func (a *App) deletePushSubscription(w http.ResponseWriter, r *http.Request, p *platform.Principal) error {
	endpoint := Query(r).String("endpoint")
	if endpoint != "" {
		if err := a.write(r.Context(), func(tx *sql.Tx) error { return platform.DeletePushSubscription(tx, p.User.ID, endpoint) }); err != nil {
			return err
		}
	}
	writeJSON(w, http.StatusOK, messageDTO{"Сповіщення на цьому пристрої вимкнено."})
	return nil
}

// pushFreshness: only a notification created this recently is pushed. A row older than that (the column was just
// added, or the program was off for a while) is retired without sending, so phones are not flooded with history.
const pushFreshness = 10 * time.Minute

type pushPayload struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
	Body  string `json:"body"`
	Link  string `json:"link"`
}

func clip(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n-1]) + "…"
}

// pushRetryDelays: a message the push service could not take (429, 5xx) is tried again after each of these, then
// given up. The waiting list is in memory: a restart loses a retry, like it loses the message being sent.
var pushRetryDelays = []time.Duration{10 * time.Second, 30 * time.Second, 2 * time.Minute}

// pushDispatcher is the one background sender: the app plus the messages waiting for another try.
type pushDispatcher struct {
	*App
	retries []pushRetry
}

type pushItem struct {
	userID  int64
	created time.Time
	urgency string
	p       pushPayload
}

type pushRetry struct {
	item     pushItem
	endpoint string
	attempt  int // how many retries were already made
	at       time.Time
}

// urgency is "high" for the kinds a module declares urgent.
func (a *App) urgency(kind string) string {
	for _, m := range a.Registry.Modules {
		if slices.Contains(m.UrgentKinds, kind) {
			return platform.UrgencyHigh
		}
	}
	return platform.UrgencyNormal
}

func (d *pushDispatcher) waiting(ctx context.Context) ([]pushItem, error) {
	rows, err := d.Store.R.QueryContext(ctx, "SELECT id, user_id, kind, title, body, link, created_at FROM notifications WHERE pushed_at = 0 ORDER BY id LIMIT 50")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []pushItem
	for rows.Next() {
		var it pushItem
		var kind string
		var created int64
		if err := rows.Scan(&it.p.ID, &it.userID, &kind, &it.p.Title, &it.p.Body, &it.p.Link, &created); err != nil {
			return nil, err
		}
		it.p.Body = clip(it.p.Body, 300)
		it.urgency, it.created = d.urgency(kind), time.Unix(created, 0)
		items = append(items, it)
	}
	return items, rows.Err()
}

// pushPass sends what is waiting and returns how many notifications it handled. An idle pass only reads. Each row is
// claimed (pushed_at set) just before it is sent: a crash loses at most that one push and never repeats it, and rows
// not reached before ctx ends stay for the next pass.
func (d *pushDispatcher) pushPass(ctx context.Context) (int, error) {
	items, err := d.waiting(ctx)
	if err != nil {
		return 0, err
	}
	cutoff := d.now().Add(-pushFreshness)
	stale := func(it pushItem) bool { return !it.created.After(cutoff) }
	if slices.ContainsFunc(items, stale) {
		if err := d.write(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE notifications SET pushed_at = 1 WHERE pushed_at = 0 AND created_at <= ?", cutoff.Unix())
			return err
		}); err != nil {
			return 0, err
		}
		items = slices.DeleteFunc(items, stale)
	}
	handled := 0
	for _, it := range items {
		if err := ctx.Err(); err != nil {
			return handled, err
		}
		if err := d.write(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE notifications SET pushed_at = ? WHERE id = ?", d.now().Unix(), it.p.ID)
			return err
		}); err != nil {
			return handled, err
		}
		handled++
		subs, err := platform.PushTargets(ctx, d.Store.R, it.userID)
		if err != nil {
			return handled, err
		}
		for _, sub := range subs {
			if ctx.Err() != nil { // the row is claimed: the browsers not reached yet are served by the next pass
				d.retries = append(d.retries, pushRetry{item: it, endpoint: sub.Endpoint, at: d.now()})
				continue
			}
			d.deliver(ctx, it, sub, 0)
		}
	}
	return handled, d.retryPass(ctx)
}

// retryPass tries again the messages whose time has come. The subscription is looked up anew: after a sign-out or a
// password reset it is gone, and a message already read in the app needs no push any more.
func (d *pushDispatcher) retryPass(ctx context.Context) error {
	queue := d.retries
	d.retries = nil
	for i, rt := range queue {
		if err := ctx.Err(); err != nil {
			d.retries = append(d.retries, queue[i:]...)
			return err
		}
		now := d.now()
		if now.Before(rt.at) {
			d.retries = append(d.retries, rt)
			continue
		}
		if now.Sub(rt.item.created) >= pushFreshness {
			continue
		}
		var unread int
		if err := d.Store.R.QueryRowContext(ctx, "SELECT COUNT(*) FROM notifications WHERE id = ? AND read_at = 0", rt.item.p.ID).Scan(&unread); err != nil {
			d.retries = append(d.retries, queue[i:]...)
			return err
		}
		if unread == 0 {
			continue
		}
		subs, err := platform.PushTargets(ctx, d.Store.R, rt.item.userID)
		if err != nil {
			d.retries = append(d.retries, queue[i:]...)
			return err
		}
		for _, sub := range subs {
			if sub.Endpoint == rt.endpoint {
				d.deliver(ctx, rt.item, sub, rt.attempt+1)
			}
		}
	}
	return nil
}

// deliver sends one message to one browser; attempt counts the retries made so far, this one included.
func (d *pushDispatcher) deliver(ctx context.Context, it pushItem, sub platform.PushSubscription, attempt int) {
	payload, _ := json.Marshal(it.p)
	err := d.Push.Send(ctx, sub, payload, it.urgency)
	pushCounts.record(err)
	if err == nil {
		return
	}
	if err == platform.ErrSubscriptionGone {
		if werr := d.write(ctx, func(tx *sql.Tx) error { return platform.ForgetPushEndpoint(tx, sub.Endpoint) }); werr != nil {
			log.Printf("push: could not forget a gone subscription: %v", werr)
		}
		return
	}
	log.Printf("push to one browser of user %d failed: %v", it.userID, err)
	var refused *platform.PushStatusError
	if errors.As(err, &refused) && refused.Temporary() && attempt < len(pushRetryDelays) {
		wait := max(pushRetryDelays[attempt], refused.RetryAfter)
		d.retries = append(d.retries, pushRetry{item: it, endpoint: sub.Endpoint, attempt: attempt, at: d.now().Add(wait)})
	}
}

// RunPushDispatcher polls for new notifications every few seconds until ctx ends. It sends nothing when push is
// not configured.
func RunPushDispatcher(ctx context.Context, deps Deps) {
	if deps.Push == nil {
		return
	}
	d := &pushDispatcher{App: &App{Deps: deps}}
	t := time.NewTicker(3 * time.Second)
	defer t.Stop()
	for {
		pctx, cancel := context.WithTimeout(ctx, 90*time.Second)
		_, err := d.pushPass(pctx)
		if err != nil && ctx.Err() == nil {
			log.Printf("push dispatcher: %v", err)
		}
		if ctx.Err() == nil {
			jobs.done("push", err)
		}
		cancel()
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
