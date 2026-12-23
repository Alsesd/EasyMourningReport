package web

import (
	"context"
	"sync"
	"time"
)

const (
	rlWindow = 15 * time.Minute
	rlPair   = 5  // failures per window for ip+login
	rlIP     = 20 // for ip
	rlLogin  = 30 // for login

	// rlPendingWait bounds how long an attempt waits for the ones being checked before it (see Reserve).
	rlPendingWait = 10 * time.Second
)

// LoginLimiter is the in-memory sign-in throttle. Resets on restart.
type LoginLimiter struct {
	mu    sync.Mutex
	Now   func() time.Time
	fails map[string][]time.Time
	// pending counts the attempts being checked right now, per key. settled is closed (and replaced) whenever one
	// of them ends, to wake the attempts waiting for its outcome.
	pending map[string]int
	settled chan struct{}
}

func NewLoginLimiter() *LoginLimiter {
	return &LoginLimiter{Now: time.Now, fails: map[string][]time.Time{}, pending: map[string]int{}, settled: make(chan struct{})}
}

func keys(ip, login string) [3]string {
	return [3]string{"pair\x00" + ip + "\x00" + login, "ip\x00" + ip, "login\x00" + login}
}

var limits = [3]int{rlPair, rlIP, rlLogin}

func (l *LoginLimiter) recent(key string) []time.Time {
	cutoff := l.Now().Add(-rlWindow)
	q := l.fails[key]
	i := 0
	for i < len(q) && q[i].Before(cutoff) {
		i++
	}
	// A lookup (including a throttled attempt) must never create an empty bucket.
	if i == len(q) {
		delete(l.fails, key)
		return nil
	}
	l.fails[key] = q[i:]
	return q[i:]
}

// RetryAfter returns seconds until the next attempt is allowed (0 = allowed now). It only looks: an attempt that
// checks a credential goes through Reserve.
func (l *LoginLimiter) RetryAfter(ip, login string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.retryAfter(keys(ip, login))
}

func (l *LoginLimiter) retryAfter(ks [3]string) int {
	wait := 0
	for i, k := range ks {
		q := l.recent(k)
		if len(q) >= limits[i] {
			w := int(q[0].Add(rlWindow).Sub(l.Now()).Seconds()) + 1
			if w > wait {
				wait = w
			}
		}
	}
	return wait
}

// Attempt is one credential check admitted by Reserve. It ends with the first of Fail, Succeed or Release; the
// calls after that do nothing, so Release is deferred to cover every other way out.
type Attempt struct {
	l    *LoginLimiter
	keys [3]string
	done bool // guarded by l.mu
}

// Reserve admits one credential check, or returns the seconds to wait (429). Checking a password takes long enough
// for many parallel guesses to pass a plain "how many failures so far", so an admitted attempt holds a place until
// its outcome is known: recorded failures and attempts in progress together never exceed a limit. When only the
// attempts in progress fill it, their outcome decides, so the caller waits for them instead of being refused:
// colleagues signing in at the same moment from one address are not taken for an attack.
func (l *LoginLimiter) Reserve(ctx context.Context, ip, login string) (*Attempt, int) {
	ks := keys(ip, login)
	timeout := time.NewTimer(rlPendingWait)
	defer timeout.Stop()
	for {
		l.mu.Lock()
		if wait := l.retryAfter(ks); wait > 0 {
			l.mu.Unlock()
			return nil, wait
		}
		free := true
		for i, k := range ks {
			free = free && len(l.fails[k])+l.pending[k] < limits[i]
		}
		if free {
			for _, k := range ks {
				l.pending[k]++
			}
			l.mu.Unlock()
			return &Attempt{l: l, keys: ks}, 0
		}
		settled := l.settled
		l.mu.Unlock()
		select {
		case <-settled:
		case <-timeout.C:
			return nil, 1
		case <-ctx.Done(): // the client is gone, nobody reads the answer
			return nil, 1
		}
	}
}

// settle gives the attempt's place back, once, and runs then under the same lock.
func (at *Attempt) settle(then func(l *LoginLimiter)) {
	l := at.l
	l.mu.Lock()
	defer l.mu.Unlock()
	if at.done {
		return
	}
	at.done = true
	for _, k := range at.keys {
		if l.pending[k]--; l.pending[k] <= 0 {
			delete(l.pending, k)
		}
	}
	if then != nil {
		then(l)
	}
	close(l.settled)
	l.settled = make(chan struct{})
}

// Release ends the attempt without a verdict on the credential (an error on our side, a changed account).
func (at *Attempt) Release() { at.settle(nil) }

// Fail turns the attempt into a recorded failure.
func (at *Attempt) Fail() {
	at.settle(func(l *LoginLimiter) {
		now := l.Now()
		for _, k := range at.keys {
			l.fails[k] = append(l.fails[k], now)
		}
		if len(l.fails) > 5000 { // drop expired entries so random logins cannot grow memory forever
			for k := range l.fails {
				l.recent(k)
			}
		}
	})
}

// Succeed ends the attempt and forgets the earlier failures of this login from this address.
func (at *Attempt) Succeed() {
	at.settle(func(l *LoginLimiter) { delete(l.fails, at.keys[0]) })
}
