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
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"legkyi/internal/core"
	"legkyi/internal/platform"
)

// Web Push: the browser registers a subscription (after the person allowed notifications). A notification is turned
// into one delivery per device of its recipient, and the dispatcher sends what is due and retries what failed.
// Sending never happens inside a write transaction: the notification row is written with the event, deliveries
// are made and sent after the commit.

const (
	pushNotifyTTL = 72 * time.Hour   // an undelivered message is dropped after this
	pushTestTTL   = 10 * time.Minute // a test message is useless later
	pushLease     = 60 * time.Second // a delivery being sent is not due again before this (a crash retries within a minute)
	pushWorkers   = 8                // sends in flight at once
	pushBatch     = 64               // deliveries taken per pass
	pushFanOut    = 200              // notifications turned into deliveries per pass
	pushMaxDelay  = 6 * time.Hour    // longest wait between two attempts, also when the push service asks for more
	pushTestEvery = 10 * time.Second // one test per device in this time
	pushConfirmTo = "/?push-ok=1"    // the link of a pushed test: opening it confirms the device
)

// pushBackoff is the wait after the 1st, 2nd... failed attempt; later ones wait an hour.
var pushBackoff = []time.Duration{30 * time.Second, time.Minute, 2 * time.Minute, 5 * time.Minute, 15 * time.Minute, 30 * time.Minute}

type pushKeyDTO struct {
	PublicKey string `json:"public_key"` // "" when push is not configured
}

// pushDeviceDTO is one device of the caller. state: ok, unconfirmed (nobody checked yet), failing, muted.
type pushDeviceDTO struct {
	ID       int64   `json:"id"`
	Device   string  `json:"device"`
	Current  bool    `json:"current"`
	State    string  `json:"state"`
	LastOkAt *string `json:"last_ok_at"`
	SyncedAt *string `json:"synced_at"`
}

func (a *App) mountPush(rt *Router) {
	rt.Handle("GET", "/push/key", a.authed(nil, a.pushKey))
	rt.Handle("POST", "/push/subscriptions", a.authed(nil, a.savePushSubscription))
	rt.Handle("DELETE", "/push/subscriptions", a.authed(nil, a.deletePushSubscription))
	rt.Handle("GET", "/push/devices", a.authed(nil, a.listPushDevices))
	rt.Handle("DELETE", "/push/devices/{did}", a.authed(nil, a.removePushDevice))
	rt.Handle("POST", "/push/devices/{did}/test", a.authed(nil, a.testPushDevice))
	rt.Handle("POST", "/push/devices/{did}/confirm", a.authed(nil, a.confirmPushDevice))
	rt.Handle("GET", "/admin/push/coverage", a.authed([]string{platform.UsersManage}, a.pushCoverage))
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

func servedUnix(sec int64) *string {
	if sec == 0 {
		return nil
	}
	s := core.ServedTime(time.Unix(sec, 0))
	return &s
}

func (a *App) pushDeviceDTO(r *http.Request, d platform.PushDevice) pushDeviceDTO {
	return pushDeviceDTO{ID: d.ID, Device: deviceLabel(d.UserAgent), Current: d.SessionHash != "" && d.SessionHash == hashToken(SessionFrom(r).Token),
		State: d.State(), LastOkAt: servedUnix(d.LastOkAt), SyncedAt: servedUnix(d.SyncedAt)}
}

// savePushSubscription takes a PushSubscription.toJSON() body (plus enable and replaces). The endpoint is checked
// now (https, a known push service), because the server will later POST to it.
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
	meta := platform.PushSave{Enable: body.OptBool("enable", false), Replaces: body.OptString("replaces", "", 2000)}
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
	meta.SessionHash, meta.UserAgent = hashToken(SessionFrom(r).Token), a.metaOf(r).UserAgent
	var id int64
	if err := a.write(r.Context(), func(tx *sql.Tx) error {
		var err error
		id, err = platform.SavePushSubscription(tx, p.User.ID, sub, meta, a.now())
		return err
	}); err != nil {
		return err
	}
	d, err := platform.GetPushDevice(r.Context(), a.Store.R, p.User.ID, id)
	if err != nil {
		return err
	}
	if d == nil { // removed again between the two statements
		return HTTPError{Status: 404, Detail: "Пристрій не знайдено."}
	}
	writeJSON(w, http.StatusOK, a.pushDeviceDTO(r, *d))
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

func (a *App) listPushDevices(w http.ResponseWriter, r *http.Request, p *platform.Principal) error {
	list, err := platform.ListPushDevices(r.Context(), a.Store.R, p.User.ID)
	if err != nil {
		return err
	}
	out := make([]pushDeviceDTO, 0, len(list))
	for _, d := range list {
		out = append(out, a.pushDeviceDTO(r, d))
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

var errNoDevice = HTTPError{Status: 404, Detail: "Пристрій не знайдено."}

// removePushDevice mutes the device: the signed-in browser registers itself on every load, so deleting the row
// would bring it back; only an explicit "enable" turns it on again.
func (a *App) removePushDevice(w http.ResponseWriter, r *http.Request, p *platform.Principal) error {
	pm := Query(r)
	did := pm.PathInt("did")
	if err := pm.Err(); err != nil {
		return err
	}
	err := a.write(r.Context(), func(tx *sql.Tx) error {
		res, err := tx.Exec("UPDATE push_subscriptions SET muted = 1 WHERE id = ? AND user_id = ?", did, p.User.ID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return errNoDevice
		}
		_, err = tx.Exec("DELETE FROM push_deliveries WHERE subscription_id = ?", did)
		return err
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, messageDTO{"Пристрій вилучено зі списку сповіщень."})
	return nil
}

// testPushDevice sends a test message to that one device: a bell row (already marked pushed) and one delivery.
// The pushed link confirms the device when it is opened. Once per 10 s per device.
func (a *App) testPushDevice(w http.ResponseWriter, r *http.Request, p *platform.Principal) error {
	if a.Push == nil {
		return HTTPError{Status: 404, Detail: "Push-сповіщення не налаштовано."}
	}
	pm := Query(r)
	did := pm.PathInt("did")
	if err := pm.Err(); err != nil {
		return err
	}
	now := a.now()
	prefix := "test-" + strconv.FormatInt(did, 10) + "-"
	err := a.write(r.Context(), func(tx *sql.Tx) error {
		var muted int
		if err := tx.QueryRow("SELECT muted FROM push_subscriptions WHERE id = ? AND user_id = ?", did, p.User.ID).Scan(&muted); err != nil {
			if err == sql.ErrNoRows {
				return errNoDevice
			}
			return err
		}
		if muted != 0 {
			return errNoDevice
		}
		var last int64
		if err := tx.QueryRow("SELECT COALESCE(MAX(created_at), 0) FROM notifications WHERE user_id = ? AND kind = 'test' AND dedupe_key LIKE ?",
			p.User.ID, prefix+"%").Scan(&last); err != nil {
			return err
		}
		if wait := pushTestEvery - now.Sub(time.Unix(last, 0)); wait > 0 {
			return HTTPError{Status: 429, Detail: "Перевірку щойно надіслано. Спробуйте за кілька секунд.",
				Headers: map[string]string{"Retry-After": strconv.Itoa(int(wait/time.Second) + 1)}}
		}
		res, err := tx.Exec(`INSERT INTO notifications (user_id, kind, title, body, link, dedupe_key, created_at, pushed_at)
			VALUES (?, 'test', 'Перевірка сповіщень', 'Якщо ви бачите це на заблокованому екрані чи коли програма закрита, сповіщення на цьому пристрої працюють.', '/', ?, ?, ?)`,
			p.User.ID, prefix+strconv.FormatInt(now.Unix(), 10), now.Unix(), now.Unix())
		if err != nil {
			return err
		}
		nid, err := res.LastInsertId()
		if err != nil {
			return err
		}
		_, err = tx.Exec("INSERT INTO push_deliveries (notification_id, subscription_id, next_at, expires_at) VALUES (?, ?, ?, ?)",
			nid, did, now.Unix(), now.Add(pushTestTTL).Unix())
		return err
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, messageDTO{"Перевірочне сповіщення надіслано."})
	return nil
}

// confirmPushDevice records that a person saw a message arrive on this device.
func (a *App) confirmPushDevice(w http.ResponseWriter, r *http.Request, p *platform.Principal) error {
	pm := Query(r)
	did := pm.PathInt("did")
	if err := pm.Err(); err != nil {
		return err
	}
	if err := a.write(r.Context(), func(tx *sql.Tx) error {
		res, err := tx.Exec("UPDATE push_subscriptions SET confirmed_at = ? WHERE id = ? AND user_id = ? AND muted = 0", a.now().Unix(), did, p.User.ID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return errNoDevice
		}
		return nil
	}); err != nil {
		return err
	}
	d, err := platform.GetPushDevice(r.Context(), a.Store.R, p.User.ID, did)
	if err != nil {
		return err
	}
	if d == nil {
		return errNoDevice
	}
	writeJSON(w, http.StatusOK, a.pushDeviceDTO(r, *d))
	return nil
}

type pushCoverageUserDTO struct {
	UserID       int64            `json:"user_id"`
	Login        string           `json:"login"`
	FullName     string           `json:"full_name"`
	Organisation *organisationRef `json:"organisation"`
	Devices      int              `json:"devices"`
}

type pushCoverageDTO struct {
	PushConfigured bool                  `json:"push_configured"`
	Users          []pushCoverageUserDTO `json:"users"`
}

// pushCoverage lists the active users without a working device (not muted, confirmed, no failures): they would
// miss a notification while the app is closed. devices counts their devices that are not muted.
const livePushSession = `EXISTS (SELECT 1 FROM user_sessions us JOIN session_devices dev ON dev.token_hash=us.token_hash WHERE us.token_hash=s.session_hash AND us.user_id=s.user_id AND us.expires_at>?)`

func (a *App) pushCoverage(w http.ResponseWriter, r *http.Request, p *platform.Principal) error {
	rows, err := a.Store.R.QueryContext(r.Context(), `SELECT u.id, u.login, u.full_name, org.id, org.name,
			(SELECT COUNT(*) FROM push_subscriptions s WHERE s.user_id = u.id AND `+livePushSession+` AND s.muted = 0)
		FROM users u LEFT JOIN organisations org ON org.id = u.organisation_id
		WHERE u.active != 0 AND (org.id IS NULL OR org.archived = 0)
			AND NOT EXISTS (SELECT 1 FROM push_subscriptions s WHERE s.user_id = u.id AND `+livePushSession+` AND s.muted = 0 AND s.confirmed_at > 0 AND s.fails = 0)
		ORDER BY u.login COLLATE NOCASE`, a.now().Unix(), a.now().Unix())
	if err != nil {
		return err
	}
	defer rows.Close()
	out := pushCoverageDTO{PushConfigured: a.Push != nil, Users: []pushCoverageUserDTO{}}
	for rows.Next() {
		var u pushCoverageUserDTO
		var orgID sql.NullInt64
		var orgName sql.NullString
		if err := rows.Scan(&u.UserID, &u.Login, &u.FullName, &orgID, &orgName, &u.Devices); err != nil {
			return err
		}
		if orgID.Valid {
			u.Organisation = &organisationRef{orgID.Int64, orgName.String}
		}
		out.Users = append(out.Users, u)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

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

// pushExpiry is when an undelivered message stops being worth sending: a reminder at the end of its local day
// (the app's zone), a test after 10 minutes, anything else after 72 hours.
func pushExpiry(kind string, created time.Time, loc *time.Location) time.Time {
	switch {
	case kind == "test":
		return created.Add(pushTestTTL)
	case strings.HasSuffix(kind, ".reminder"):
		y, m, d := created.In(loc).Date()
		return time.Date(y, m, d+1, 0, 0, 0, 0, loc)
	}
	return created.Add(pushNotifyTTL)
}

// pushRetryDelay is the wait after the failed attempt number attempt (1 = the first failure); a longer Retry-After wins.
func pushRetryDelay(attempt int, retryAfter time.Duration) time.Duration {
	d := time.Hour
	if attempt >= 1 && attempt <= len(pushBackoff) {
		d = pushBackoff[attempt-1]
	}
	return min(max(d, retryAfter), pushMaxDelay)
}

// urgency is "high" for the kinds a module declares urgent, and for a test: a person is waiting for it.
func (a *App) urgency(kind string) string {
	if kind == "test" {
		return platform.UrgencyHigh
	}
	for _, m := range a.Registry.Modules {
		if slices.Contains(m.UrgentKinds, kind) {
			return platform.UrgencyHigh
		}
	}
	return platform.UrgencyNormal
}

// pushAny answers a SELECT EXISTS: a pass with nothing to do only reads and leaves the one writer alone.
func (a *App) pushAny(ctx context.Context, query string, args ...any) (bool, error) {
	var yes bool
	err := a.Store.R.QueryRowContext(ctx, "SELECT EXISTS ("+query+")", args...).Scan(&yes)
	return yes, err
}

// pushFanOut turns every notification not yet pushed into one delivery per unmuted device of its active recipient and
// marks it pushed, all in one transaction (a crash leaves either nothing or everything). Expired and already read
// notifications are marked without deliveries. Returns how many notifications it handled.
func (a *App) pushFanOut(ctx context.Context) (int, error) {
	if any, err := a.pushAny(ctx, "SELECT 1 FROM notifications WHERE pushed_at = 0"); err != nil || !any {
		return 0, err
	}
	now := a.now()
	handled := 0
	err := a.write(ctx, func(tx *sql.Tx) error {
		handled = 0
		rows, err := tx.QueryContext(ctx, "SELECT id, user_id, kind, created_at, read_at FROM notifications WHERE pushed_at = 0 ORDER BY id LIMIT ?", pushFanOut)
		if err != nil {
			return err
		}
		type item struct {
			id, user, created, read int64
			kind                    string
		}
		var items []item
		for rows.Next() {
			var it item
			if err := rows.Scan(&it.id, &it.user, &it.kind, &it.created, &it.read); err != nil {
				rows.Close()
				return err
			}
			items = append(items, it)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, it := range items {
			exp := pushExpiry(it.kind, time.Unix(it.created, 0), a.zone())
			if it.read == 0 && now.Before(exp) {
				if _, err := tx.Exec(`INSERT OR IGNORE INTO push_deliveries (notification_id, subscription_id, next_at, expires_at)
					SELECT ?, s.id, ?, ? FROM push_subscriptions s JOIN users u ON u.id = s.user_id LEFT JOIN organisations o ON o.id = u.organisation_id
					WHERE s.user_id = ? AND s.muted = 0 AND u.active != 0 AND COALESCE(o.archived, 0) = 0 AND `+livePushSession, it.id, now.Unix(), exp.Unix(), it.user, now.Unix()); err != nil {
					return err
				}
			}
			if _, err := tx.Exec("UPDATE notifications SET pushed_at = ? WHERE id = ?", now.Unix(), it.id); err != nil {
				return err
			}
			handled++
		}
		return nil
	})
	return handled, err
}

// pushCleanup deletes deliveries that can no longer be sent: expired, read in the bell, muted, for a deactivated
// user or the staff of an archived organisation (the rule of User.CanSignIn), or whose device belongs to another user than the notification (a browser handed over to someone else).
func (a *App) pushCleanup(ctx context.Context) error {
	const dead = `SELECT d.id FROM push_deliveries d
		JOIN notifications n ON n.id = d.notification_id
		JOIN push_subscriptions s ON s.id = d.subscription_id
		JOIN users u ON u.id = n.user_id
		LEFT JOIN organisations o ON o.id = u.organisation_id
		WHERE d.expires_at <= ? OR n.read_at != 0 OR s.muted != 0 OR s.user_id != n.user_id OR u.active = 0 OR COALESCE(o.archived, 0) != 0`
	now := a.now().Unix()
	const orphan = "SELECT s.id FROM push_subscriptions s WHERE NOT " + livePushSession
	if any, err := a.pushAny(ctx, orphan, now); err != nil {
		return err
	} else if any {
		if err := a.write(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec("DELETE FROM push_subscriptions WHERE id IN ("+orphan+")", now)
			return err
		}); err != nil {
			return err
		}
	}
	if any, err := a.pushAny(ctx, dead, now); err != nil || !any {
		return err
	}
	return a.write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("DELETE FROM push_deliveries WHERE id IN ("+dead+")", now)
		return err
	})
}

// pushClaim is one delivery taken for sending.
type pushClaim struct {
	id       int64
	attempts int
	userID   int64
	sub      platform.PushSubscription
	subID    int64
	payload  []byte
	ttl      time.Duration
	urgency  string
}

// claimDelivery checks, right before sending and in one transaction, that the delivery is still due, that its device
// still belongs to the person the notification is for and is not muted, and that the notification is unread; it
// then leases the row (next_at moves a minute ahead) so no other pass takes it while it is being sent.
func (a *App) claimDelivery(ctx context.Context, id int64) (*pushClaim, error) {
	var c *pushClaim
	now := a.now()
	err := a.write(ctx, func(tx *sql.Tx) error {
		c = nil
		var cl pushClaim
		var nid, expires int64
		var kind, title, body, link string
		err := tx.QueryRowContext(ctx, `SELECT d.attempts, d.expires_at, s.id, s.endpoint, s.p256dh, s.auth, n.id, n.user_id, n.kind, n.title, n.body, n.link
			FROM push_deliveries d
			JOIN push_subscriptions s ON s.id = d.subscription_id
			JOIN notifications n ON n.id = d.notification_id
			JOIN users u ON u.id = n.user_id
			LEFT JOIN organisations o ON o.id = u.organisation_id
			WHERE d.id = ? AND d.next_at <= ? AND d.expires_at > ? AND s.user_id = n.user_id AND s.muted = 0 AND n.read_at = 0 AND u.active != 0 AND COALESCE(o.archived, 0) = 0 AND `+livePushSession,
			id, now.Unix(), now.Unix(), now.Unix()).Scan(&cl.attempts, &expires, &cl.subID, &cl.sub.Endpoint, &cl.sub.P256dh, &cl.sub.Auth, &nid, &cl.userID, &kind, &title, &body, &link)
		if err == sql.ErrNoRows {
			return nil
		}
		if err != nil {
			return err
		}
		title, body, link = "Нове сповіщення", "Відкрийте застосунок", "/"
		if kind == "test" {
			link = pushConfirmTo
		}
		cl.id, cl.urgency = id, a.urgency(kind)
		cl.payload, _ = json.Marshal(pushPayload{ID: nid, Title: clip(title, 200), Body: clip(body, 300), Link: link})
		cl.ttl = time.Unix(expires, 0).Sub(now)
		if _, err := tx.Exec("UPDATE push_deliveries SET next_at = ? WHERE id = ?", now.Add(pushLease).Unix(), id); err != nil {
			return err
		}
		c = &cl
		return nil
	})
	return c, err
}

// pushErrorText is what is kept of a failure: never the endpoint, a key or message text.
func pushErrorText(err error) string {
	var pe *platform.PushError
	switch {
	case errors.As(err, &pe):
		return "HTTP " + strconv.Itoa(pe.Status)
	case errors.Is(err, platform.ErrSubscriptionGone):
		return "підписку скасовано"
	case errors.Is(err, context.DeadlineExceeded):
		return "таймаут"
	}
	return "помилка мережі"
}

// retryable: a network error, 408, 429 and any 5xx are tried again; another 4xx means this message will never be accepted.
func retryable(err error) bool {
	var pe *platform.PushError
	if errors.As(err, &pe) {
		return pe.Status == http.StatusRequestTimeout || pe.Status == http.StatusTooManyRequests || pe.Status >= 500
	}
	return true
}

// deliver sends one delivery and writes the result. Results go through a.write; nothing is held during the send.
func (a *App) deliver(ctx context.Context, id int64) {
	c, err := a.claimDelivery(ctx, id)
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("push: could not claim a delivery: %v", err)
		}
		return
	}
	if c == nil {
		return
	}
	const owned = `SELECT 1 FROM push_deliveries d JOIN push_subscriptions s ON s.id=d.subscription_id
 JOIN users u ON u.id=s.user_id LEFT JOIN organisations o ON o.id=u.organisation_id
 WHERE d.id=? AND s.id=? AND s.user_id=? AND s.endpoint=? AND s.p256dh=? AND s.auth=? AND s.muted=0 AND u.active!=0 AND COALESCE(o.archived,0)=0 AND ` + livePushSession
	args := []any{c.id, c.subID, c.userID, c.sub.Endpoint, c.sub.P256dh, c.sub.Auth, a.now().Unix()}
	if ok, err := a.pushAny(ctx, owned, args...); err != nil || !ok {
		return
	}
	sendErr := a.Push.Send(ctx, c.sub, c.payload, c.ttl, c.urgency)
	if ctx.Err() != nil { // shutting down: the lease runs out and the delivery is tried again
		return
	}
	pushCounts.record(sendErr)
	now := a.now()
	werr := a.write(ctx, func(tx *sql.Tx) error {
		var ok int
		args[len(args)-1] = now.Unix()
		if err := tx.QueryRow(owned, args...).Scan(&ok); err == sql.ErrNoRows {
			return nil
		} else if err != nil {
			return err
		}
		switch {
		case sendErr == nil:
			if _, err := tx.Exec("DELETE FROM push_deliveries WHERE id = ?", c.id); err != nil {
				return err
			}
			_, err := tx.Exec("UPDATE push_subscriptions SET last_ok_at = ?, fails = 0, last_error = '' WHERE id = ? AND user_id = ?", now.Unix(), c.subID, c.userID)
			return err
		case errors.Is(sendErr, platform.ErrSubscriptionGone):
			_, err := tx.Exec("DELETE FROM push_subscriptions WHERE id = ?", c.subID)
			return err
		}
		if _, err := tx.Exec("UPDATE push_subscriptions SET fails = fails + 1, last_error = ? WHERE id = ? AND user_id = ?", pushErrorText(sendErr), c.subID, c.userID); err != nil {
			return err
		}
		if !retryable(sendErr) {
			_, err := tx.Exec("DELETE FROM push_deliveries WHERE id = ?", c.id)
			return err
		}
		var after time.Duration
		var pe *platform.PushError
		if errors.As(sendErr, &pe) {
			after = pe.RetryAfter
		}
		_, err := tx.Exec("UPDATE push_deliveries SET attempts = attempts + 1, next_at = ? WHERE id = ?",
			now.Add(pushRetryDelay(c.attempts+1, after)).Unix(), c.id)
		return err
	})
	if werr != nil && ctx.Err() == nil {
		log.Printf("push: could not record a result: %v", werr)
	}
	if sendErr != nil && !errors.Is(sendErr, platform.ErrSubscriptionGone) {
		log.Printf("push to one browser of user %d failed: %s", c.userID, pushErrorText(sendErr))
	}
}

// pushPass is one round: fan out new notifications, drop what cannot be sent, send what is due (at most pushWorkers at
// once, so one slow device does not hold up the others). Returns how many notifications it fanned out plus how many
// deliveries it took.
func (a *App) pushPass(ctx context.Context) (int, error) {
	handled, err := a.pushFanOut(ctx)
	if err != nil {
		return handled, err
	}
	if err := a.pushCleanup(ctx); err != nil {
		return handled, err
	}
	rows, err := a.Store.R.QueryContext(ctx, "SELECT id FROM push_deliveries WHERE next_at <= ? ORDER BY next_at, id LIMIT ?", a.now().Unix(), pushBatch)
	if err != nil {
		return handled, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return handled, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return handled, err
	}
	work := make(chan int64)
	var wg sync.WaitGroup
	for i := 0; i < min(pushWorkers, len(ids)); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for id := range work {
				a.deliver(ctx, id)
			}
		}()
	}
	for _, id := range ids {
		work <- id
	}
	close(work)
	wg.Wait()
	return handled + len(ids), nil
}

// RunPushDispatcher polls for new notifications every few seconds until ctx ends. It sends nothing when push is
// not configured.
func RunPushDispatcher(ctx context.Context, d Deps) {
	if d.Push == nil {
		return
	}
	a := &App{Deps: d}
	t := time.NewTicker(3 * time.Second)
	defer t.Stop()
	for {
		pctx, cancel := context.WithTimeout(ctx, 90*time.Second)
		_, err := a.pushPass(pctx)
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
