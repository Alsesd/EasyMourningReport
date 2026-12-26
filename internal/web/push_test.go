package web

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"legkyi/internal/platform"
)

var pb64 = base64.RawURLEncoding

// browser plays the receiving side: it owns the subscription keys and can decrypt what the server sends.
type browser struct {
	priv *ecdh.PrivateKey
	auth []byte
}

func newBrowser(t *testing.T) *browser {
	t.Helper()
	priv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	auth := make([]byte, 16)
	rand.Read(auth)
	return &browser{priv, auth}
}

func (b *browser) subscription(endpoint string) map[string]any {
	return map[string]any{"endpoint": endpoint, "keys": map[string]string{
		"p256dh": pb64.EncodeToString(b.priv.PublicKey().Bytes()), "auth": pb64.EncodeToString(b.auth)}}
}

// decrypt reverses RFC 8291 the way a browser does.
func (b *browser) decrypt(t *testing.T, body []byte) []byte {
	t.Helper()
	salt, idlen := body[:16], int(body[20])
	asPub := body[21 : 21+idlen]
	cipherText := body[21+idlen:]
	as, err := ecdh.P256().NewPublicKey(asPub)
	if err != nil {
		t.Fatal(err)
	}
	shared, _ := b.priv.ECDH(as)
	prkKey, _ := hkdf.Extract(sha256.New, shared, b.auth)
	ikm, _ := hkdf.Expand(sha256.New, prkKey, "WebPush: info\x00"+string(b.priv.PublicKey().Bytes())+string(asPub), 32)
	prk, _ := hkdf.Extract(sha256.New, ikm, salt)
	cek, _ := hkdf.Expand(sha256.New, prk, "Content-Encoding: aes128gcm\x00", 16)
	nonce, _ := hkdf.Expand(sha256.New, prk, "Content-Encoding: nonce\x00", 12)
	blk, _ := aes.NewCipher(cek)
	gcm, _ := cipher.NewGCM(blk)
	plain, err := gcm.Open(nil, nonce, cipherText, nil)
	if err != nil {
		t.Fatalf("the browser could not decrypt the push: %v", err)
	}
	return plain[:len(plain)-1] // drop the 0x02 delimiter
}

// pushService is a fake push service: it records what it receives (bodies and headers) and answers with a settable
// status and Retry-After; a path can also be blocked until released, to play a slow device.
type pushService struct {
	srv        *httptest.Server
	mu         sync.Mutex
	got        map[string][][]byte // path -> bodies
	hdr        map[string][]http.Header
	status     map[string]int
	retryAfter map[string]string
	block      map[string]chan struct{}
}

func newPushService(t *testing.T) *pushService {
	p := &pushService{got: map[string][][]byte{}, hdr: map[string][]http.Header{}, status: map[string]int{},
		retryAfter: map[string]string{}, block: map[string]chan struct{}{}}
	p.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		p.mu.Lock()
		p.got[r.URL.Path] = append(p.got[r.URL.Path], b)
		p.hdr[r.URL.Path] = append(p.hdr[r.URL.Path], r.Header.Clone())
		st, ra, blk := p.status[r.URL.Path], p.retryAfter[r.URL.Path], p.block[r.URL.Path]
		p.mu.Unlock()
		if blk != nil {
			<-blk
		}
		if ra != "" {
			w.Header().Set("Retry-After", ra)
		}
		if st != 0 {
			w.WriteHeader(st)
			return
		}
		w.WriteHeader(201)
	}))
	t.Cleanup(p.srv.Close)
	return p
}

func (p *pushService) bodies(path string) [][]byte {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.got[path]
}

func (p *pushService) headers(path string) []http.Header {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.hdr[path]
}

func (p *pushService) answer(path string, status int, retryAfter string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.status[path], p.retryAfter[path] = status, retryAfter
}

func pushDeps(d *Deps) {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	d.Push = &platform.PushSender{Key: key, Subject: "https://example.org", Allow: func(*url.URL) error { return nil }}
}

func (d *desks) ownedSubscriptions() int {
	return count(d.e, "SELECT COUNT(*) FROM push_subscriptions")
}

// device registers a browser for the caller's session and returns what the server says about it.
func (d *desks) device(c *http.Cookie, br *browser, endpoint string, extra map[string]any) pushDeviceDTO {
	d.e.t.Helper()
	sub := br.subscription(endpoint)
	for k, v := range extra {
		sub[k] = v
	}
	w := d.post(c, "POST", "/api/v1/push/subscriptions", sub)
	if w.Code != 200 {
		d.e.t.Fatalf("subscribe %s: %d %s", endpoint, w.Code, w.Body)
	}
	var out pushDeviceDTO
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		d.e.t.Fatal(err)
	}
	return out
}

func (d *desks) devices(c *http.Cookie) []pushDeviceDTO {
	d.e.t.Helper()
	var out []pushDeviceDTO
	if w := d.e.do("GET", "/api/v1/push/devices", "", nil, c); w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil {
		d.e.t.Fatalf("devices: %d %s", w.Code, w.Body)
	}
	return out
}

func (d *desks) app() *App { return &App{Deps: d.e.depsForTest()} }

// notification inserts a bell row (not yet pushed) and returns its id.
func (d *desks) notification(login, kind, title string, created time.Time) int64 {
	d.e.t.Helper()
	res, err := d.e.st.W.Exec("INSERT INTO notifications (user_id, kind, title, created_at) VALUES (?, ?, ?, ?)", d.e.userID(login), kind, title, created.Unix())
	if err != nil {
		d.e.t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	return id
}

func (d *desks) pass(a *App) {
	d.e.t.Helper()
	if _, err := a.pushPass(context.Background()); err != nil {
		d.e.t.Fatal(err)
	}
}

func (d *desks) deliveries() int { return count(d.e, "SELECT COUNT(*) FROM push_deliveries") }

func TestPushKeyAndSubscriptionEndpoints(t *testing.T) {
	// Not configured: an empty key, and a subscription is refused.
	off := newDesks(t)
	var k pushKeyDTO
	json.Unmarshal(off.e.do("GET", "/api/v1/push/key", "", nil, off.a).Body.Bytes(), &k)
	if k.PublicKey != "" {
		t.Fatalf("key while off: %q", k.PublicKey)
	}
	if w := off.post(off.a, "POST", "/api/v1/push/subscriptions", newBrowser(t).subscription("https://fcm.googleapis.com/x")); w.Code != 404 {
		t.Fatalf("off: %d", w.Code)
	}

	d := newDesksWith(t, pushDeps)
	json.Unmarshal(d.e.do("GET", "/api/v1/push/key", "", nil, d.a).Body.Bytes(), &k)
	if raw, err := pb64.DecodeString(k.PublicKey); err != nil || len(raw) != 65 {
		t.Fatalf("public key %q", k.PublicKey)
	}
	if w := d.e.do("GET", "/api/v1/push/key", "", nil); w.Code != 401 {
		t.Fatalf("anonymous key: %d", w.Code)
	}
	br := newBrowser(t)
	// The default allowlist is replaced in tests, so check the validators that stay: keys must be real.
	bad := br.subscription("https://fcm.googleapis.com/x")
	bad["keys"].(map[string]string)["p256dh"] = pb64.EncodeToString([]byte("not a point"))
	if w := d.post(d.a, "POST", "/api/v1/push/subscriptions", bad); w.Code != 422 {
		t.Fatalf("bad key: %d %s", w.Code, w.Body)
	}
	short := br.subscription("https://fcm.googleapis.com/x")
	short["keys"].(map[string]string)["auth"] = pb64.EncodeToString([]byte("short"))
	if w := d.post(d.a, "POST", "/api/v1/push/subscriptions", short); w.Code != 422 {
		t.Fatalf("short auth: %d", w.Code)
	}
	ep := "https://fcm.googleapis.com/fcm/send/abc"
	good := br.subscription(ep)
	w := d.post(d.a, "POST", "/api/v1/push/subscriptions", good)
	var dev pushDeviceDTO
	json.Unmarshal(w.Body.Bytes(), &dev)
	if w.Code != 200 || d.ownedSubscriptions() != 1 || dev.ID == 0 || !dev.Current || dev.State != "unconfirmed" || dev.LastOkAt != nil || dev.SyncedAt == nil {
		t.Fatalf("subscribe: %d %s", w.Code, w.Body)
	}
	// The same browser used by another person moves to that person (and to nobody else), with the state reset.
	d.e.st.W.Exec("UPDATE push_subscriptions SET confirmed_at = 5, fails = 2, muted = 1")
	d.post(d.b, "POST", "/api/v1/push/subscriptions", good)
	if n := count(d.e, "SELECT COUNT(*) FROM push_subscriptions s JOIN users u ON u.id = s.user_id WHERE u.login = 'desk_b' AND confirmed_at = 0 AND fails = 0 AND muted = 0"); n != 1 || d.ownedSubscriptions() != 1 {
		t.Fatalf("a shared browser must belong to the last person who signed in, state reset (rows %d)", d.ownedSubscriptions())
	}
	// Only the owner can delete it.
	d.e.do("DELETE", "/api/v1/push/subscriptions?endpoint="+url.QueryEscape(ep), "", nil, d.a)
	if d.ownedSubscriptions() != 1 {
		t.Fatal("another user deleted a subscription that is not theirs")
	}
	d.e.do("DELETE", "/api/v1/push/subscriptions?endpoint="+url.QueryEscape(ep), "", nil, d.b)
	if d.ownedSubscriptions() != 0 {
		t.Fatal("delete")
	}
}

func TestSubscriptionEndpointMustBeAKnownPushService(t *testing.T) {
	// Real guard (no Allow override): http, loopback and unknown hosts are refused before anything is stored.
	d := newDesksWith(t, func(d *Deps) {
		key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		d.Push = &platform.PushSender{Key: key, Subject: "x"}
	})
	br := newBrowser(t)
	for _, ep := range []string{"http://fcm.googleapis.com/x", "https://127.0.0.1/x", "https://evil.example.com/x", "https://10.1.2.3/x"} {
		if w := d.post(d.a, "POST", "/api/v1/push/subscriptions", br.subscription(ep)); w.Code != 422 {
			t.Fatalf("%s: %d", ep, w.Code)
		}
	}
	if d.ownedSubscriptions() != 0 {
		t.Fatal("a refused endpoint was stored")
	}
	if w := d.post(d.a, "POST", "/api/v1/push/subscriptions", br.subscription("https://updates.push.services.mozilla.com/wpush/v2/abc")); w.Code != 200 {
		t.Fatalf("a Mozilla endpoint must be accepted: %d", w.Code)
	}
}

func TestDispatcherDeliversNewNotificationsToTheRecipientsBrowsersOnly(t *testing.T) {
	svc := newPushService(t)
	d := newDesksWith(t, pushDeps)
	a := d.app()
	d.e.addUser("disp", "Диспетчер", "Disp-pass1", nil, "platform", "transport.orders.manage")
	disp := sessionCookie(d.e.login("disp", "Disp-pass1"))
	dispBrowser, otherBrowser := newBrowser(t), newBrowser(t)
	d.device(disp, dispBrowser, svc.srv.URL+"/disp", nil)
	d.device(d.b, otherBrowser, svc.srv.URL+"/other", nil)

	d.create(d.a, order(day, "Іваненко І. І.", "d09:30")) // notifies the dispatcher
	if n, err := a.pushPass(context.Background()); err != nil || n == 0 {
		t.Fatalf("pass: %d %v", n, err)
	}
	bodies := svc.bodies("/disp")
	if len(bodies) != 1 {
		t.Fatalf("dispatcher's browser got %d pushes", len(bodies))
	}
	var p struct {
		ID          int64
		Title, Link string
		Body        string
	}
	json.Unmarshal(dispBrowser.decrypt(t, bodies[0]), &p)
	if p.Title != "Нове сповіщення" || p.Link != "/" || strings.Contains(p.Body, "Філія А") || p.ID == 0 {
		t.Fatalf("decrypted payload %+v", p)
	}
	h := svc.headers("/disp")[0]
	if h.Get("Urgency") != "normal" || h.Get("TTL") != "259200" { // 72 h in seconds
		t.Fatalf("headers: urgency %q ttl %q", h.Get("Urgency"), h.Get("TTL"))
	}
	if len(svc.bodies("/other")) != 0 {
		t.Fatal("another user's browser received the message")
	}
	if c := count(d.e, "SELECT COUNT(*) FROM push_subscriptions WHERE last_ok_at != 0 AND fails = 0 AND last_error = ''"); c != 1 || d.deliveries() != 0 {
		t.Fatalf("a success must delete the delivery (%d) and set last_ok_at (%d)", d.deliveries(), c)
	}
	// Sent once: a second pass finds nothing to do.
	if n, _ := a.pushPass(context.Background()); n != 0 || len(svc.bodies("/disp")) != 1 {
		t.Fatalf("a delivered notification was pushed again (%d)", n)
	}
}

func TestFailedPushesAreRetriedWithBackoffAndRetryAfterThenDelivered(t *testing.T) {
	svc := newPushService(t)
	d := newDesksWith(t, pushDeps)
	a := d.app()
	d.device(d.a, newBrowser(t), svc.srv.URL+"/a", nil)
	d.notification("desk_a", "x", "Привіт", d.e.now)
	nextAt := func() int64 {
		var n int64
		d.e.st.R.QueryRow("SELECT next_at FROM push_deliveries").Scan(&n)
		return n
	}
	step := func(status int, retryAfter string, wantWait time.Duration, wantFails int) {
		t.Helper()
		svc.answer("/a", status, retryAfter)
		before := len(svc.bodies("/a"))
		d.pass(a)
		if len(svc.bodies("/a")) != before+1 {
			t.Fatalf("status %d: expected one attempt", status)
		}
		if got := time.Unix(nextAt(), 0).Sub(d.e.now); got != wantWait {
			t.Fatalf("status %d: next attempt in %v, want %v", status, got, wantWait)
		}
		if f := count(d.e, "SELECT fails FROM push_subscriptions"); f != wantFails {
			t.Fatalf("fails %d, want %d", f, wantFails)
		}
		d.pass(a) // not due yet: nothing is sent
		if len(svc.bodies("/a")) != before+1 {
			t.Fatal("sent again before the retry time")
		}
		d.e.now = d.e.now.Add(wantWait)
	}
	step(503, "", 30*time.Second, 1)
	step(429, "", time.Minute, 2)
	step(500, "", 2*time.Minute, 3)
	step(408, "", 5*time.Minute, 4)
	step(429, "1200", 20*time.Minute, 5) // Retry-After longer than the 15 min backoff
	step(502, "10", 30*time.Minute, 6)   // shorter than the backoff: the backoff stays
	step(500, "", time.Hour, 7)          // then hourly
	step(500, "86400", 6*time.Hour, 8)   // never more than 6 h
	if e := count(d.e, "SELECT COUNT(*) FROM push_subscriptions WHERE last_error = 'HTTP 500'"); e != 1 {
		t.Fatal("the last error must be kept, without the endpoint")
	}
	svc.answer("/a", 0, "")
	d.e.now = d.e.now.Add(0)
	d.pass(a)
	if d.deliveries() != 0 || count(d.e, "SELECT fails FROM push_subscriptions") != 0 || count(d.e, "SELECT COUNT(*) FROM push_subscriptions WHERE last_error = ''") != 1 {
		t.Fatal("a later success must delete the delivery and clear fails")
	}
}

func TestOtherClientErrorsDropTheDeliveryButCountAsFailures(t *testing.T) {
	svc := newPushService(t)
	d := newDesksWith(t, pushDeps)
	d.device(d.a, newBrowser(t), svc.srv.URL+"/a", nil)
	svc.answer("/a", 400, "")
	d.notification("desk_a", "x", "Привіт", d.e.now)
	d.pass(d.app())
	if d.deliveries() != 0 || len(svc.bodies("/a")) != 1 || count(d.e, "SELECT fails FROM push_subscriptions") != 1 || d.ownedSubscriptions() != 1 {
		t.Fatal("a 400 drops this delivery, keeps the device and raises fails")
	}
}

func TestARestartBetweenFanOutAndSendStillDelivers(t *testing.T) {
	svc := newPushService(t)
	d := newDesksWith(t, pushDeps)
	d.device(d.a, newBrowser(t), svc.srv.URL+"/a", nil)
	d.notification("desk_a", "x", "Привіт", d.e.now)
	if n, err := d.app().pushFanOut(context.Background()); err != nil || n != 1 || d.deliveries() != 1 || len(svc.bodies("/a")) != 0 {
		t.Fatalf("fan out: %d %v", n, err)
	}
	d.pass(d.app()) // a new App: the process restarted
	if len(svc.bodies("/a")) != 1 || d.deliveries() != 0 {
		t.Fatal("the delivery made before the restart was not sent")
	}
}

func TestACrashMidSendIsRetriedWithinTheLease(t *testing.T) {
	svc := newPushService(t)
	d := newDesksWith(t, pushDeps)
	a := d.app()
	d.device(d.a, newBrowser(t), svc.srv.URL+"/a", nil)
	d.notification("desk_a", "x", "Привіт", d.e.now)
	a.pushFanOut(context.Background())
	var id int64
	d.e.st.R.QueryRow("SELECT id FROM push_deliveries").Scan(&id)
	if c, err := a.claimDelivery(context.Background(), id); err != nil || c == nil { // claimed, then the process died
		t.Fatalf("claim: %v", err)
	}
	d.pass(d.app())
	if len(svc.bodies("/a")) != 0 {
		t.Fatal("a delivery being sent was picked up a second time")
	}
	d.e.now = d.e.now.Add(pushLease + time.Second)
	d.pass(d.app())
	if len(svc.bodies("/a")) != 1 || d.deliveries() != 0 {
		t.Fatal("the delivery was not retried after the lease")
	}
	if pushLease > 2*time.Minute {
		t.Fatal("a crash must retry within about two minutes")
	}
}

func TestOneSlowDeviceDoesNotHoldUpAnother(t *testing.T) {
	svc := newPushService(t)
	d := newDesksWith(t, pushDeps)
	a := d.app()
	release := make(chan struct{})
	svc.block["/slow"] = release
	d.device(d.a, newBrowser(t), svc.srv.URL+"/slow", nil)
	d.device(d.a, newBrowser(t), svc.srv.URL+"/fast", nil)
	d.notification("desk_a", "x", "Привіт", d.e.now)
	done := make(chan struct{})
	go func() { a.pushPass(context.Background()); close(done) }()
	deadline := time.Now().Add(5 * time.Second)
	for len(svc.bodies("/fast")) == 0 || len(svc.bodies("/slow")) == 0 {
		if time.Now().After(deadline) {
			close(release)
			t.Fatal("both devices must be contacted while one is slow")
		}
		time.Sleep(5 * time.Millisecond)
	}
	for count(d.e, "SELECT COUNT(*) FROM push_deliveries") != 1 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if d.deliveries() != 1 {
		close(release)
		t.Fatalf("the fast device's delivery should be done while the slow one waits (%d left)", d.deliveries())
	}
	close(release)
	<-done
	if d.deliveries() != 0 {
		t.Fatal("the slow delivery must finish too")
	}
}

func TestReadAndExpiredNotificationsAreNotSent(t *testing.T) {
	svc := newPushService(t)
	d := newDesksWith(t, pushDeps)
	a := d.app()
	d.device(d.a, newBrowser(t), svc.srv.URL+"/a", nil)
	now := d.e.now
	d.notification("desk_a", "x", "history", now.Add(-73*time.Hour))
	read := d.notification("desk_a", "x", "read in the bell", now)
	d.e.st.W.Exec("UPDATE notifications SET read_at = ? WHERE id = ?", now.Unix(), read)
	if n, _ := a.pushPass(context.Background()); n != 2 || len(svc.bodies("/a")) != 0 || d.deliveries() != 0 {
		t.Fatalf("expired and read rows must be retired unsent (%d)", n)
	}
	if c := count(d.e, "SELECT COUNT(*) FROM notifications WHERE pushed_at = 0"); c != 0 {
		t.Fatalf("%d left unpushed", c)
	}
	// Read after the fan-out but before the send: the delivery goes away.
	svc.answer("/a", 500, "")
	id := d.notification("desk_a", "x", "fresh", now)
	d.pass(a)
	if len(svc.bodies("/a")) != 1 || d.deliveries() != 1 {
		t.Fatal("setup: one failed attempt")
	}
	d.e.st.W.Exec("UPDATE notifications SET read_at = ? WHERE id = ?", now.Unix(), id)
	svc.answer("/a", 0, "")
	d.e.now = now.Add(time.Hour)
	d.pass(a)
	if len(svc.bodies("/a")) != 1 || d.deliveries() != 0 {
		t.Fatal("a notification read in the bell was pushed")
	}
	// Past 72 h an undelivered one is dropped, not sent.
	svc.answer("/a", 500, "")
	d.notification("desk_a", "x", "late", d.e.now)
	d.pass(a)
	svc.answer("/a", 0, "")
	d.e.now = d.e.now.Add(73 * time.Hour)
	d.pass(a)
	if len(svc.bodies("/a")) != 2 || d.deliveries() != 0 {
		t.Fatal("an expired delivery was sent or kept")
	}
}

func TestAReminderExpiresAtTheEndOfTheLocalDay(t *testing.T) {
	svc := newPushService(t)
	d := newDesksWith(t, func(d *Deps) {
		pushDeps(d)
		d.Zone = time.FixedZone("EET", 2*3600) // 10:00 UTC is 12:00 here; the local day ends at 22:00 UTC
	})
	a := d.app()
	d.device(d.a, newBrowser(t), svc.srv.URL+"/a", nil)
	svc.answer("/a", 500, "")
	d.notification("desk_a", "transport.reminder", "Нагадування", d.e.now)
	d.pass(a)
	var exp int64
	d.e.st.R.QueryRow("SELECT expires_at FROM push_deliveries").Scan(&exp)
	if want := time.Date(2026, 11, 6, 22, 0, 0, 0, time.UTC); !time.Unix(exp, 0).Equal(want) {
		t.Fatalf("expires at %v, want %v", time.Unix(exp, 0).UTC(), want)
	}
	svc.answer("/a", 0, "")
	d.e.now = time.Date(2026, 11, 6, 21, 59, 0, 0, time.UTC)
	d.e.st.W.Exec("UPDATE push_deliveries SET next_at = 0")
	d.pass(a)
	if len(svc.bodies("/a")) != 2 {
		t.Fatal("a reminder is still worth sending before the day ends")
	}
	// A reminder created late and failing: gone at midnight.
	svc.answer("/a", 500, "")
	d.notification("desk_a", "transport.reminder", "Ще одне", d.e.now)
	d.pass(a)
	svc.answer("/a", 0, "")
	d.e.now = time.Date(2026, 11, 6, 22, 0, 0, 0, time.UTC)
	d.e.st.W.Exec("UPDATE push_deliveries SET next_at = 0")
	d.pass(a)
	if len(svc.bodies("/a")) != 3 || d.deliveries() != 0 {
		t.Fatalf("a reminder was sent after its local day ended (%d sends)", len(svc.bodies("/a")))
	}
}

func TestTestNotificationsExpireAfterTenMinutes(t *testing.T) {
	d := newDesks(t)
	if got := pushExpiry("test", d.e.now, time.UTC); got.Sub(d.e.now) != 10*time.Minute {
		t.Fatalf("test lives %v", got.Sub(d.e.now))
	}
	if got := pushExpiry("transport.order", d.e.now, time.UTC); got.Sub(d.e.now) != 72*time.Hour {
		t.Fatalf("others live %v", got.Sub(d.e.now))
	}
}

func TestUntiedRowsRequireRegistration(t *testing.T) {
	svc := newPushService(t)
	d := newDesksWith(t, pushDeps)
	br := newBrowser(t)
	// A row as the old program wrote it: only the old columns, every new one at its default.
	if _, err := d.e.st.W.Exec("INSERT INTO push_subscriptions (user_id, endpoint, p256dh, auth, created_at) VALUES (?, ?, ?, ?, 1)",
		d.e.userID("desk_a"), svc.srv.URL+"/old", pb64.EncodeToString(br.priv.PublicKey().Bytes()), pb64.EncodeToString(br.auth)); err != nil {
		t.Fatal(err)
	}
	d.notification("desk_a", "x", "Привіт", d.e.now)
	d.pass(d.app())
	if len(svc.bodies("/old")) != 0 {
		t.Fatal("untied subscription received a push")
	}
	if list := d.devices(d.a); len(list) != 0 {
		t.Fatalf("old row listed as %+v", list)
	}
}

func TestSessionExpiryStopsPushes(t *testing.T) {
	svc := newPushService(t)
	d := newDesksWith(t, pushDeps)
	d.device(d.a, newBrowser(t), svc.srv.URL+"/a", nil)
	d.e.now = d.e.now.Add(30 * 24 * time.Hour) // far past the 7-day session
	d.notification("desk_a", "x", "Привіт", d.e.now)
	d.pass(d.app())
	if len(svc.bodies("/a")) != 0 || d.ownedSubscriptions() != 0 {
		t.Fatal("expired subscription retained or delivered")
	}
}

func TestSigningOutWithoutTheClientsDeleteStopsPush(t *testing.T) {
	svc := newPushService(t)
	d := newDesksWith(t, pushDeps)
	d.device(d.a, newBrowser(t), svc.srv.URL+"/a", nil)
	if w := d.post(d.a, "POST", "/api/v1/auth/logout", map[string]any{}); w.Code != 200 {
		t.Fatalf("logout: %d", w.Code)
	}
	if d.ownedSubscriptions() != 0 {
		t.Fatal("the server kept the device of a signed-out session")
	}
	d.notification("desk_a", "x", "Привіт", d.e.now)
	d.pass(d.app())
	if len(svc.bodies("/a")) != 0 {
		t.Fatal("pushed to a signed-out device")
	}
}

func TestEndingOneSessionKeepsTheUsersOtherDevices(t *testing.T) {
	svc := newPushService(t)
	d := newDesksWith(t, pushDeps)
	phone := sessionCookie(d.e.login("desk_a", "Desk-a-pass1"))
	desk := d.a
	d.device(phone, newBrowser(t), svc.srv.URL+"/phone", map[string]any{})
	d.device(desk, newBrowser(t), svc.srv.URL+"/desk", nil)
	if list := d.devices(desk); len(list) != 2 || list[0].Current == list[1].Current {
		t.Fatalf("exactly one device is the current one: %+v", list)
	}
	d.post(phone, "POST", "/api/v1/auth/logout", map[string]any{})
	if list := d.devices(desk); len(list) != 1 || !list[0].Current {
		t.Fatalf("after one logout: %+v", list)
	}
	// A device registered before this release (no session) and one of an expired session are cleaned up by an
	// administrator ending another session; the live session's own device stays.
	uid := d.e.userID("desk_a")
	d.e.st.W.Exec("INSERT INTO push_subscriptions (user_id, endpoint, p256dh, auth, created_at) VALUES (?, 'https://fcm.googleapis.com/legacy', 'k', 'a', 1)", uid)
	d.e.st.W.Exec("INSERT INTO push_subscriptions (user_id, endpoint, p256dh, auth, created_at, session_hash) VALUES (?, 'https://fcm.googleapis.com/lost', 'k', 'a', 1, 'gone')", uid)
	sessionCookie(d.e.login("desk_a", "Desk-a-pass1")) // a second live session, the one the administrator ends
	var sid int64
	origin := map[string]string{"Origin": "http://testserver"}
	d.e.st.R.QueryRow("SELECT rowid FROM user_sessions WHERE user_id = ? ORDER BY rowid DESC LIMIT 1", uid).Scan(&sid)
	if w := d.e.do("DELETE", "/api/v1/admin/sessions/"+itoa(int(sid)), "", origin, d.boss); w.Code != 200 {
		t.Fatalf("end one: %d %s", w.Code, w.Body)
	}
	if n := count(d.e, "SELECT COUNT(*) FROM push_subscriptions WHERE user_id = ?", uid); n != 1 {
		t.Fatalf("untied devices must go, the live session's stays: %d left", n)
	}
	if list := d.devices(desk); len(list) != 1 || !list[0].Current {
		t.Fatalf("the other signed-in device lost its subscription: %+v", list)
	}
}

func TestAMutedDeviceStaysMutedAfterASyncAndReturnsWithEnable(t *testing.T) {
	svc := newPushService(t)
	d := newDesksWith(t, pushDeps)
	br := newBrowser(t)
	dev := d.device(d.a, br, svc.srv.URL+"/a", nil)
	d.notification("desk_a", "x", "pending", d.e.now)
	svc.answer("/a", 500, "")
	d.pass(d.app())
	svc.answer("/a", 0, "")
	if d.deliveries() != 1 {
		t.Fatal("setup")
	}
	if w := d.e.do("DELETE", "/api/v1/push/devices/"+itoa(int(dev.ID)), "", nil, d.a); w.Code != 200 {
		t.Fatalf("remove: %d %s", w.Code, w.Body)
	}
	if d.deliveries() != 0 || len(d.devices(d.a)) != 0 {
		t.Fatal("muting must drop the pending deliveries and hide the device")
	}
	// The page registers itself on every load: still muted.
	if again := d.device(d.a, br, svc.srv.URL+"/a", nil); again.ID != dev.ID || again.State != "muted" {
		t.Fatalf("a plain sync unmuted the device: %+v", again)
	}
	d.notification("desk_a", "x", "while muted", d.e.now)
	d.pass(d.app())
	if len(svc.bodies("/a")) != 1 || d.deliveries() != 0 { // the 1 is the earlier failed attempt
		t.Fatal("pushed to a muted device")
	}
	if on := d.device(d.a, br, svc.srv.URL+"/a", map[string]any{"enable": true}); on.State == "muted" || len(d.devices(d.a)) != 1 {
		t.Fatalf("enable must unmute: %+v", on)
	}
	d.notification("desk_a", "x", "after enable", d.e.now)
	d.pass(d.app())
	if len(svc.bodies("/a")) != 2 {
		t.Fatal("an enabled device does not receive")
	}
}

func TestReplacesCarriesTheConfirmationAndIgnoresAnotherUsersEndpoint(t *testing.T) {
	svc := newPushService(t)
	d := newDesksWith(t, pushDeps)
	old := d.device(d.a, newBrowser(t), svc.srv.URL+"/old", nil)
	other := d.device(d.b, newBrowser(t), svc.srv.URL+"/theirs", nil)
	if w := d.e.do("POST", "/api/v1/push/devices/"+itoa(int(old.ID))+"/confirm", "{}", nil, d.a); w.Code != 200 {
		t.Fatalf("confirm: %d", w.Code)
	}
	d.e.st.W.Exec("UPDATE push_subscriptions SET muted = 1 WHERE id = ?", old.ID)
	fresh := d.device(d.a, newBrowser(t), svc.srv.URL+"/new", map[string]any{"replaces": svc.srv.URL + "/old"})
	if fresh.State != "muted" || count(d.e, "SELECT COUNT(*) FROM push_subscriptions WHERE endpoint LIKE '%/old'") != 0 || fresh.ID == old.ID {
		t.Fatalf("the new row must take over the old one: %+v", fresh)
	}
	if count(d.e, "SELECT confirmed_at FROM push_subscriptions WHERE id = ?", fresh.ID) == 0 {
		t.Fatal("confirmation lost")
	}
	// Another user's endpoint is neither carried nor deleted.
	d.device(d.a, newBrowser(t), svc.srv.URL+"/new2", map[string]any{"replaces": svc.srv.URL + "/theirs"})
	if count(d.e, "SELECT COUNT(*) FROM push_subscriptions WHERE id = ?", other.ID) != 1 ||
		count(d.e, "SELECT COUNT(*) FROM push_subscriptions WHERE endpoint LIKE '%/new2' AND confirmed_at = 0 AND muted = 0") != 1 {
		t.Fatal("replaces touched another user's subscription")
	}
	// What waited for the old endpoint moves to the new one.
	pend := d.device(d.a, newBrowser(t), svc.srv.URL+"/pend", nil)
	d.e.st.W.Exec("UPDATE push_subscriptions SET muted = 0")
	svc.answer("/pend", 500, "")
	d.notification("desk_a", "x", "waiting", d.e.now)
	d.e.st.W.Exec("UPDATE push_subscriptions SET muted = 1 WHERE id != ?", pend.ID)
	d.pass(d.app())
	moved := d.device(d.a, newBrowser(t), svc.srv.URL+"/moved", map[string]any{"replaces": svc.srv.URL + "/pend", "enable": true})
	if count(d.e, "SELECT COUNT(*) FROM push_deliveries WHERE subscription_id = ?", moved.ID) != 1 {
		t.Fatal("a pending delivery was lost when the endpoint changed")
	}
}

func TestTheDeviceLimitDropsTheLeastRecentlySynced(t *testing.T) {
	d := newDesksWith(t, pushDeps)
	var first pushDeviceDTO
	for i := 0; i < 20; i++ {
		dev := d.device(d.a, newBrowser(t), "https://fcm.googleapis.com/fcm/send/b"+itoa(i), nil)
		if i == 0 {
			first = dev
		}
		d.e.now = d.e.now.Add(time.Second)
	}
	// The first one syncs again (it is now the most recent), then a 21st arrives: the second-oldest goes.
	d.device(d.a, newBrowser(t), "https://fcm.googleapis.com/fcm/send/b0", nil)
	d.e.now = d.e.now.Add(time.Second)
	d.device(d.a, newBrowser(t), "https://fcm.googleapis.com/fcm/send/b20", nil)
	if n := count(d.e, "SELECT COUNT(*) FROM push_subscriptions"); n != 20 {
		t.Fatalf("%d devices, want 20", n)
	}
	if count(d.e, "SELECT COUNT(*) FROM push_subscriptions WHERE id = ?", first.ID) != 1 ||
		count(d.e, "SELECT COUNT(*) FROM push_subscriptions WHERE endpoint LIKE '%/b1'") != 0 {
		t.Fatal("the least recently synced device must go first")
	}
}

func TestTheTestGoesToThatDeviceOnlyAndIsRateLimited(t *testing.T) {
	svc := newPushService(t)
	d := newDesksWith(t, pushDeps)
	a := d.app()
	b1, b2 := newBrowser(t), newBrowser(t)
	one := d.device(d.a, b1, svc.srv.URL+"/one", nil)
	two := d.device(d.a, b2, svc.srv.URL+"/two", nil)
	theirs := d.device(d.b, newBrowser(t), svc.srv.URL+"/theirs", nil)
	testURL := func(id int64) string { return "/api/v1/push/devices/" + itoa(int(id)) + "/test" }
	if w := d.e.do("POST", testURL(one.ID), "{}", nil, d.a); w.Code != 200 {
		t.Fatalf("test: %d %s", w.Code, w.Body)
	}
	d.pass(a)
	if len(svc.bodies("/one")) != 1 || len(svc.bodies("/two")) != 0 || len(svc.bodies("/theirs")) != 0 {
		t.Fatal("the test must reach that device only")
	}
	var p struct{ Link, Title string }
	json.Unmarshal(b1.decrypt(t, svc.bodies("/one")[0]), &p)
	if p.Link != "/?push-ok=1" || svc.headers("/one")[0].Get("TTL") != "600" {
		t.Fatalf("pushed link %q, ttl %q", p.Link, svc.headers("/one")[0].Get("TTL"))
	}
	var bell struct{ Items []struct{ Kind, Link string } }
	json.Unmarshal(d.e.do("GET", "/api/v1/notifications", "", nil, d.a).Body.Bytes(), &bell)
	if len(bell.Items) != 1 || bell.Items[0].Kind != "test" || bell.Items[0].Link != "/" {
		t.Fatalf("bell row: %+v", bell.Items)
	}
	if w := d.e.do("POST", testURL(one.ID), "{}", nil, d.a); w.Code != 429 || w.Header().Get("Retry-After") == "" {
		t.Fatalf("a second test within 10 s: %d", w.Code)
	}
	if w := d.e.do("POST", testURL(two.ID), "{}", nil, d.a); w.Code != 200 { // another device has its own limit
		t.Fatalf("test of another device: %d", w.Code)
	}
	d.e.now = d.e.now.Add(11 * time.Second)
	if w := d.e.do("POST", testURL(one.ID), "{}", nil, d.a); w.Code != 200 {
		t.Fatalf("test after 10 s: %d", w.Code)
	}
	// Not mine, muted, unknown, anonymous.
	if w := d.e.do("POST", testURL(theirs.ID), "{}", nil, d.a); w.Code != 404 {
		t.Fatalf("another user's device: %d", w.Code)
	}
	d.e.do("DELETE", "/api/v1/push/devices/"+itoa(int(two.ID)), "", nil, d.a)
	if w := d.e.do("POST", testURL(two.ID), "{}", nil, d.a); w.Code != 404 {
		t.Fatalf("muted device: %d", w.Code)
	}
	if w := d.e.do("POST", testURL(99999), "{}", nil, d.a); w.Code != 404 {
		t.Fatalf("unknown device: %d", w.Code)
	}
	if w := d.e.do("POST", testURL(one.ID), "{}", nil); w.Code != 401 {
		t.Fatalf("anonymous: %d", w.Code)
	}
}

func TestNoAccessToAnotherUsersDeviceId(t *testing.T) {
	svc := newPushService(t)
	d := newDesksWith(t, pushDeps)
	theirs := d.device(d.b, newBrowser(t), svc.srv.URL+"/theirs", nil)
	id := itoa(int(theirs.ID))
	if w := d.e.do("DELETE", "/api/v1/push/devices/"+id, "", nil, d.a); w.Code != 404 {
		t.Fatalf("remove: %d", w.Code)
	}
	if w := d.e.do("POST", "/api/v1/push/devices/"+id+"/confirm", "{}", nil, d.a); w.Code != 404 {
		t.Fatalf("confirm: %d", w.Code)
	}
	if got := d.devices(d.a); len(got) != 0 {
		t.Fatalf("listed another user's device: %+v", got)
	}
	if got := d.devices(d.b); len(got) != 1 || got[0].State != "unconfirmed" {
		t.Fatalf("their device was changed: %+v", got)
	}
	// Confirm works for the owner and turns the state ok.
	var dto pushDeviceDTO
	w := d.e.do("POST", "/api/v1/push/devices/"+id+"/confirm", "{}", nil, d.b)
	json.Unmarshal(w.Body.Bytes(), &dto)
	if w.Code != 200 || dto.State != "ok" {
		t.Fatalf("confirm: %d %s", w.Code, w.Body)
	}
}

func TestACompletedFailureShowsAsFailingUntilASuccess(t *testing.T) {
	svc := newPushService(t)
	d := newDesksWith(t, pushDeps)
	dev := d.device(d.a, newBrowser(t), svc.srv.URL+"/a", nil)
	d.e.do("POST", "/api/v1/push/devices/"+itoa(int(dev.ID))+"/confirm", "{}", nil, d.a)
	svc.answer("/a", 500, "")
	d.notification("desk_a", "x", "Привіт", d.e.now)
	d.pass(d.app())
	if got := d.devices(d.a); got[0].State != "failing" || got[0].LastOkAt != nil {
		t.Fatalf("%+v", got)
	}
	svc.answer("/a", 0, "")
	d.e.now = d.e.now.Add(time.Minute)
	d.pass(d.app())
	if got := d.devices(d.a); got[0].State != "ok" || got[0].LastOkAt == nil {
		t.Fatalf("%+v", got)
	}
}

func TestPushCoveragePermissionsAndContent(t *testing.T) {
	svc := newPushService(t)
	d := newDesksWith(t, pushDeps)
	get := func(c *http.Cookie) (int, pushCoverageDTO) {
		var cookies []*http.Cookie
		if c != nil {
			cookies = append(cookies, c)
		}
		w := d.e.do("GET", "/api/v1/admin/push/coverage", "", nil, cookies...)
		var out pushCoverageDTO
		json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	if code, _ := get(nil); code != 401 {
		t.Fatalf("anonymous: %d", code)
	}
	if code, _ := get(d.a); code != 403 {
		t.Fatalf("a desk user: %d", code)
	}
	code, out := get(d.boss)
	if code != 200 || !out.PushConfigured || len(out.Users) == 0 {
		t.Fatalf("%d %+v", code, out)
	}
	find := func(login string) *pushCoverageUserDTO {
		_, out := get(d.boss)
		for i := range out.Users {
			if out.Users[i].Login == login {
				return &out.Users[i]
			}
		}
		return nil
	}
	if u := find("desk_a"); u == nil || u.Devices != 0 || u.Organisation == nil || u.Organisation.Name != "Філія А" {
		t.Fatalf("a user without a device must be listed: %+v", u)
	}
	dev := d.device(d.a, newBrowser(t), svc.srv.URL+"/a", nil)
	if u := find("desk_a"); u == nil || u.Devices != 1 { // not confirmed yet
		t.Fatalf("an unconfirmed device is not a working one: %+v", u)
	}
	d.e.do("POST", "/api/v1/push/devices/"+itoa(int(dev.ID))+"/confirm", "{}", nil, d.a)
	if find("desk_a") != nil {
		t.Fatal("a user with a working device must not be listed")
	}
	d.e.st.W.Exec("UPDATE push_subscriptions SET fails = 1")
	if find("desk_a") == nil {
		t.Fatal("a failing device is not a working one")
	}
	d.e.st.W.Exec("UPDATE push_subscriptions SET fails = 0")
	d.e.do("DELETE", "/api/v1/push/devices/"+itoa(int(dev.ID)), "", nil, d.a)
	if u := find("desk_a"); u == nil || u.Devices != 0 {
		t.Fatalf("a muted device counts neither as working nor as a device: %+v", u)
	}
	d.e.st.W.Exec("UPDATE users SET active = 0 WHERE login = 'desk_a'")
	if find("desk_a") != nil {
		t.Fatal("an inactive user must not be listed")
	}
	// Push not configured: says so.
	off := newDesks(t)
	w := off.e.do("GET", "/api/v1/admin/push/coverage", "", nil, off.boss)
	var offOut pushCoverageDTO
	json.Unmarshal(w.Body.Bytes(), &offOut)
	if w.Code != 200 || offOut.PushConfigured {
		t.Fatalf("off: %d %s", w.Code, w.Body)
	}
}

func TestADeviceHandedToAnotherUserNeverGetsTheFirstUsersMessages(t *testing.T) {
	svc := newPushService(t)
	d := newDesksWith(t, pushDeps)
	a := d.app()
	br := newBrowser(t)
	d.device(d.a, br, svc.srv.URL+"/shared", nil)
	svc.answer("/shared", 500, "")
	d.notification("desk_a", "x", "for the first user", d.e.now)
	d.pass(a)
	if d.deliveries() != 1 {
		t.Fatal("setup")
	}
	// The next person signs in on the same browser: the pending delivery goes in the same transaction.
	svc.answer("/shared", 0, "")
	d.device(d.b, br, svc.srv.URL+"/shared", nil)
	if d.deliveries() != 0 {
		t.Fatal("the first user's pending delivery survived the hand-over")
	}
	d.e.now = d.e.now.Add(time.Hour)
	d.pass(a)
	if len(svc.bodies("/shared")) != 1 { // only the earlier failed attempt
		t.Fatal("the next person received the first person's message")
	}
	// The check right before sending also holds when the row was changed behind the dispatcher's back.
	d.notification("desk_a", "x", "second", d.e.now)
	d.e.st.W.Exec("UPDATE push_subscriptions SET user_id = ? WHERE endpoint LIKE '%/shared'", d.e.userID("desk_a"))
	a.pushFanOut(context.Background())
	d.e.st.W.Exec("UPDATE push_subscriptions SET user_id = ? WHERE endpoint LIKE '%/shared'", d.e.userID("desk_b"))
	d.pass(a)
	if len(svc.bodies("/shared")) != 1 || d.deliveries() != 0 {
		t.Fatal("a delivery was sent to a device that no longer belongs to the notification's user")
	}
}

func TestDeletingASubscriptionOrNotificationCascadesToDeliveries(t *testing.T) {
	svc := newPushService(t)
	d := newDesksWith(t, pushDeps)
	br := newBrowser(t)
	d.device(d.a, br, svc.srv.URL+"/a", nil)
	svc.answer("/a", 500, "")
	nid := d.notification("desk_a", "x", "Привіт", d.e.now)
	d.pass(d.app())
	if d.deliveries() != 1 {
		t.Fatal("setup")
	}
	if _, err := d.e.st.W.Exec("DELETE FROM notifications WHERE id = ?", nid); err != nil || d.deliveries() != 0 {
		t.Fatalf("foreign keys must cascade a notification's deliveries: %v", err)
	}
	d.notification("desk_a", "x", "Ще", d.e.now)
	d.e.now = d.e.now.Add(time.Hour)
	d.pass(d.app())
	d.e.do("DELETE", "/api/v1/push/subscriptions?endpoint="+url.QueryEscape(svc.srv.URL+"/a"), "", nil, d.a)
	if d.deliveries() != 0 {
		t.Fatal("a deleted subscription left deliveries behind")
	}
}

func TestDispatcherSkipsInactiveUsersAndForgetsGoneBrowsers(t *testing.T) {
	svc := newPushService(t)
	d := newDesksWith(t, pushDeps)
	a := d.app()
	d.device(d.a, newBrowser(t), svc.srv.URL+"/a", nil)
	uid := d.e.userID("desk_a")
	now := d.e.now
	d.e.st.W.Exec("UPDATE users SET active = 0 WHERE id = ?", uid)
	d.notification("desk_a", "x", "for nobody", now)
	d.pass(a)
	if len(svc.bodies("/a")) != 0 || d.deliveries() != 0 {
		t.Fatal("pushed to a deactivated user")
	}
	d.e.st.W.Exec("UPDATE users SET active = 1 WHERE id = ?", uid)
	// 410 Gone removes the subscription; a 500 keeps it.
	svc.answer("/a", 500, "")
	d.notification("desk_a", "x", "first", now)
	d.pass(a)
	if d.ownedSubscriptions() != 1 {
		t.Fatal("a temporary failure must keep the subscription")
	}
	svc.answer("/a", 410, "")
	d.e.now = now.Add(time.Hour)
	d.pass(a)
	if d.ownedSubscriptions() != 0 || d.deliveries() != 0 {
		t.Fatal("a gone subscription must be forgotten with its deliveries")
	}
}

func TestPushFailuresNeverKeepTheEndpoint(t *testing.T) {
	if got := pushErrorText(&platform.PushError{Status: 503}); got != "HTTP 503" {
		t.Fatal(got)
	}
	err := &url.Error{Op: "Post", URL: "https://fcm.googleapis.com/fcm/send/SECRET", Err: io.ErrUnexpectedEOF}
	if got := pushErrorText(err); strings.Contains(got, "SECRET") || strings.Contains(got, "fcm") {
		t.Fatalf("%q", got)
	}
}

// deskPush is desk A with one subscribed browser, and a way to write a notification for it.
func deskPush(t *testing.T) (*desks, *pushService, *App, func(kind string)) {
	svc := newPushService(t)
	d := newDesksWith(t, pushDeps)
	d.device(d.a, newBrowser(t), svc.srv.URL+"/a", nil)
	return d, svc, d.app(), func(kind string) { d.notification("desk_a", kind, kind, d.e.now) }
}

func TestIdlePushPassDoesNotTakeTheWriter(t *testing.T) {
	d, svc, a, add := deskPush(t)
	idle := func(what string) {
		t.Helper()
		tx, err := d.e.st.W.Begin() // the only writer is busy
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		defer cancel()
		if n, err := a.pushPass(ctx); n != 0 || err != nil {
			t.Fatalf("%s: a pass with nothing to do must only read: %d %v", what, n, err)
		}
	}
	idle("nothing waits")
	svc.answer("/a", 503, "")
	add("x")
	d.pass(a)
	if d.deliveries() != 1 {
		t.Fatal("the failed delivery must wait")
	}
	idle("a retry is not due yet")
}

func TestNoPushToStaffOfAnArchivedOrganisation(t *testing.T) {
	d, svc, a, add := deskPush(t)
	archived := func(on int) { d.e.st.W.Exec("UPDATE organisations SET archived = ?", on) }
	archived(1)
	add("for nobody")
	d.pass(a)
	archived(0)
	svc.answer("/a", 503, "")
	add("waits for a retry")
	d.pass(a)
	sent := len(svc.bodies("/a"))
	archived(1)
	svc.answer("/a", 0, "")
	d.e.now = d.e.now.Add(time.Minute)
	d.pass(a)
	if sent != 1 || len(svc.bodies("/a")) != 1 || d.deliveries() != 0 {
		t.Fatalf("pushed to a member of an archived organisation (%d, then %d; %d wait)", sent, len(svc.bodies("/a")), d.deliveries())
	}
	archived(0)
	add("back")
	d.pass(a)
	if len(svc.bodies("/a")) != 2 {
		t.Fatal("a restored organisation must receive messages again")
	}
}

func TestOnlyLostTransportIsUrgent(t *testing.T) {
	d, svc, a, add := deskPush(t)
	for kind, want := range map[string]string{"transport.cancelled": "high", "transport.bumped": "high", "transport.status": "normal", "transport.new": "normal", "test": "high"} {
		add(kind)
		d.pass(a)
		h := svc.headers("/a")
		if got := h[len(h)-1].Get("Urgency"); got != want {
			t.Errorf("%s: urgency %q, want %q", kind, got, want)
		}
	}
}

func TestExpiryBetweenGatewayFailureAndRetry(t *testing.T) {
	svc := newPushService(t)
	d := newDesksWith(t, pushDeps)
	a := d.app()
	d.device(d.a, newBrowser(t), svc.srv.URL+"/retry-expired", nil)
	svc.answer("/retry-expired", 503, "60")
	d.notification("desk_a", "x", "synthetic retry", d.e.now)
	d.pass(a)
	if d.deliveries() != 1 {
		t.Fatal("retry missing")
	}
	if _, err := d.e.st.W.Exec("UPDATE user_sessions SET expires_at=? WHERE user_id=?", d.e.now.Unix(), d.e.userID("desk_a")); err != nil {
		t.Fatal(err)
	}
	d.e.now = d.e.now.Add(time.Hour)
	svc.answer("/retry-expired", 0, "")
	d.pass(a)
	if len(svc.bodies("/retry-expired")) != 1 || d.deliveries() != 0 || d.ownedSubscriptions() != 0 {
		t.Fatal("expired retry was sent or retained")
	}
}
