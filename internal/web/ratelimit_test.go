package web

import (
	"context"
	"net/http"
	"strconv"
	"sync"
	"testing"
	"time"

	"legkyi/internal/platform"
)

// Clear forgets the failures of one address and login, so a test can go on after using up the attempts.
func (l *LoginLimiter) Clear(ip, login string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.fails, keys(ip, login)[0])
}

// together runs n requests at the same moment and returns how many answered each status.
func together(n int, req func(i int) int) map[int]int {
	start, codes := make(chan struct{}), make([]int, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			<-start
			codes[i] = req(i)
		})
	}
	close(start)
	wg.Wait()
	out := map[int]int{}
	for _, c := range codes {
		out[c]++
	}
	return out
}

func (l *LoginLimiter) assertNothingPending(t *testing.T) {
	t.Helper()
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.pending) != 0 {
		t.Errorf("reservations left behind: %v", l.pending)
	}
}

func TestParallelWrongPasswordsCannotPassTheLimits(t *testing.T) {
	e := newEnv(t, nil)
	got := together(60, func(int) int { return e.login("boss", "bad").Code })
	if got[401] != rlPair || got[429] != 60-rlPair {
		t.Fatalf("one login: %v, want %d x 401 and the rest 429", got, rlPair)
	}
	e.lim.assertNothingPending(t)

	e = newEnv(t, nil)
	got = together(60, func(i int) int { return e.login("user"+strconv.Itoa(i), "bad").Code })
	if got[401] != rlIP || got[429] != 60-rlIP {
		t.Fatalf("many logins from one address: %v, want %d x 401 and the rest 429", got, rlIP)
	}
	e.lim.assertNothingPending(t)
}

func TestParallelWrongConfirmationsCannotPassTheLimit(t *testing.T) {
	e := newEnv(t, nil)
	c := sessionCookie(e.login("boss", "Boss-pass1"))
	got := together(30, func(int) int {
		return e.do("PUT", "/api/v1/me/password", `{"current_password":"bad","password":"New-pass-22"}`, nil, c).Code
	})
	if got[422] != rlPair || got[429] != 30-rlPair {
		t.Fatalf("%v, want %d x 422 and the rest 429", got, rlPair)
	}
	e.lim.assertNothingPending(t)
}

func TestParallelPasskeyFailuresCannotPassTheLimit(t *testing.T) {
	e := newEnv(t, nil)
	body := `{"challenge_id":"x","id":"x","client_data_json":"e30","authenticator_data":"AA","signature":"AA"}`
	got := together(30, func(int) int { return e.doFrom("10.0.0.7:1", "POST", "/api/v1/auth/passkey", body).Code })
	if got[401] != rlPair || got[429] != 30-rlPair {
		t.Fatalf("%v, want %d x 401 and the rest 429", got, rlPair)
	}
	e.lim.assertNothingPending(t)
}

// A shop's staff share one public address: more of them than the address limit sign in at once, with the address
// already one failure away from it.
func TestStaffSigningInTogetherFromOneAddressAllSucceed(t *testing.T) {
	e := newEnv(t, nil)
	hash, err := platform.HashPassword("Staff-pass1", nil)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := e.st.W.Begin()
	if err != nil {
		t.Fatal(err)
	}
	const staff = rlIP + 10
	for i := range staff {
		if _, err := platform.CreateUser(tx, "staff"+strconv.Itoa(i), hash, nil, e.now); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	for i := range rlIP - 1 {
		e.login("stranger"+strconv.Itoa(i), "bad")
	}
	if got := together(staff, func(i int) int { return e.login("staff"+strconv.Itoa(i), "Staff-pass1").Code }); got[200] != staff {
		t.Fatalf("%v, want %d x 200", got, staff)
	}
	// The same person on several devices at once.
	if got := together(rlPair*3, func(int) int { return e.login("staff0", "Staff-pass1").Code }); got[200] != rlPair*3 {
		t.Fatalf("%v, want %d x 200", got, rlPair*3)
	}
	e.lim.assertNothingPending(t)
}

func TestAttemptEndsOnceAndWaitersFollowTheOutcome(t *testing.T) {
	l := NewLoginLimiter()
	ctx := context.Background()
	var held []*Attempt
	for range rlPair {
		at, wait := l.Reserve(ctx, "ip", "u")
		if wait != 0 {
			t.Fatal(wait)
		}
		held = append(held, at)
	}
	// The client of a waiting attempt hangs up.
	gone, cancel := context.WithCancel(ctx)
	cancel()
	if at, wait := l.Reserve(gone, "ip", "u"); at != nil || wait == 0 {
		t.Fatal("a full limiter must not admit another attempt")
	}
	admitted := make(chan *Attempt)
	go func() {
		at, _ := l.Reserve(ctx, "ip", "u")
		admitted <- at
	}()
	select {
	case <-admitted:
		t.Fatal("admitted while every place was taken")
	case <-time.After(20 * time.Millisecond):
	}
	held[0].Release()
	held[0].Release() // the second call must not free someone else's place
	at := <-admitted
	if at == nil {
		t.Fatal("a released place was not given to the waiting attempt")
	}
	at.Fail()
	at.Release()
	if n := len(l.fails["ip\x00ip"]); n != 1 {
		t.Fatalf("%d failures recorded, want 1", n)
	}
	for _, h := range held[1:] {
		h.Fail()
	}
	if at, wait := l.Reserve(ctx, "ip", "u"); at != nil || wait < 890 {
		t.Fatalf("after %d failures: %v %d", rlPair, at, wait)
	}
	l.assertNothingPending(t)
}

// An error on our side is not a wrong password.
func TestServerErrorDuringSignInGivesTheAttemptBack(t *testing.T) {
	e := newEnv(t, nil)
	if _, err := e.st.W.Exec("ALTER TABLE audit_log RENAME TO audit_away"); err != nil {
		t.Fatal(err)
	}
	for range rlPair + 1 {
		if w := e.login("boss", "Boss-pass1"); w.Code != http.StatusInternalServerError {
			t.Fatal(w.Code)
		}
	}
	if _, err := e.st.W.Exec("ALTER TABLE audit_away RENAME TO audit_log"); err != nil {
		t.Fatal(err)
	}
	if w := e.login("boss", "Boss-pass1"); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	e.lim.assertNothingPending(t)
}
