package web

import (
	"strings"
	"testing"
)

// Sign-in without a password exists only on the dev's test database (Deps.TestMode); a normal run has no such
// routes, and /healthz says which it is.
func TestTestModeSignInOnlyOnTheTestDatabase(t *testing.T) {
	normal := newEnv(t, nil)
	if w := normal.do("POST", "/api/v1/auth/test-login", `{"login":"boss"}`, nil); w.Code == 200 {
		t.Fatalf("test sign-in on a normal database: %d", w.Code)
	}
	if w := normal.do("GET", "/api/v1/auth/test-users", "", nil); w.Code == 200 {
		t.Fatalf("test users on a normal database: %d", w.Code)
	}
	if w := normal.do("GET", "/healthz", "", nil); strings.Contains(w.Body.String(), "test_data") {
		t.Fatalf("healthz on a normal database: %s", w.Body)
	}

	test := newEnv(t, func(d *Deps) { d.TestMode = true })
	if w := test.do("GET", "/healthz", "", nil); !strings.Contains(w.Body.String(), `"test_data":"1"`) {
		t.Fatalf("healthz: %s", w.Body)
	}
	if w := test.do("GET", "/api/v1/auth/test-users", "", nil); w.Code != 200 || !strings.Contains(w.Body.String(), `"login":"boss"`) {
		t.Fatalf("test users: %d %s", w.Code, w.Body)
	}
	w := test.do("POST", "/api/v1/auth/test-login", `{"login":"boss"}`, nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"login":"boss"`) {
		t.Fatalf("test sign-in: %d %s", w.Code, w.Body)
	}
	if w := test.do("GET", "/api/v1/session", "", nil, w.Result().Cookies()...); w.Code != 200 {
		t.Fatalf("session after test sign-in: %d", w.Code)
	}
	if w := test.do("POST", "/api/v1/auth/test-login", `{"login":"nobody"}`, nil); w.Code != 404 {
		t.Fatalf("unknown user: %d", w.Code)
	}
	// A user may be created without a password on the test database only.
	boss := test.login("boss", "Boss-pass1").Result().Cookies()
	if w := test.do("POST", "/api/v1/users", `{"login":"test-new","role_ids":[]}`, nil, boss...); w.Code >= 300 {
		t.Fatalf("create without a password (test): %d %s", w.Code, w.Body)
	}
	if w := test.do("POST", "/api/v1/auth/test-login", `{"login":"test-new"}`, nil); w.Code != 200 {
		t.Fatalf("new user signs in without a password: %d %s", w.Code, w.Body)
	}
	nb := normal.login("boss", "Boss-pass1").Result().Cookies()
	if w := normal.do("POST", "/api/v1/users", `{"login":"test-new","role_ids":[]}`, nil, nb...); w.Code < 400 {
		t.Fatalf("create without a password (normal): %d %s", w.Code, w.Body)
	}
}
