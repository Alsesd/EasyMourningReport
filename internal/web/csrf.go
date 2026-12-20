package web

import (
	"net/http"
	"net/url"
	"strings"
)

// sameOriginGuard rejects cross-origin or unverifiable browser mutations.
func sameOriginGuard(trusted *TrustedHosts, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			next.ServeHTTP(w, r)
			return
		}
		values := r.Header.Values("Origin")
		fromOrigin := len(values) != 0
		if !fromOrigin {
			values = r.Header.Values("Referer")
		}
		var u *url.URL
		if len(values) == 1 {
			u, _ = url.Parse(values[0])
		}
		if u == nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil ||
			(fromOrigin && !strings.EqualFold(values[0], u.Scheme+"://"+u.Host)) {
			plain(w, http.StatusForbidden, "Відхилено запит без перевірки джерела.")
			return
		}
		if !strings.EqualFold(u.Host, r.Host) || (u.Scheme == "https") != requestHTTPS(trusted, r) {
			plain(w, http.StatusForbidden, "Відхилено запит з іншого джерела.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// plain writes a text body with no Content-Type header.
func plain(w http.ResponseWriter, status int, body string) {
	w.Header()["Content-Type"] = nil // stop net/http from sniffing one
	w.WriteHeader(status)
	_, _ = w.Write([]byte(body))
}
