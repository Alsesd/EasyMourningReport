// Package web is the HTTP layer: routing, error shapes, static files and the SPA fallback.
package web

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Pinger reports whether the database is reachable (store.Store implements it).
type Pinger interface{ Ping() error }

// Server routes requests: PWA files and /healthz first, then /api/v1, and the SPA fallback strictly last.
type Server struct {
	DB     Pinger
	Assets fs.FS        // contains "static/..."
	API    http.Handler // /api/v1 router (nil: every /api/v1 path is a JSON 404)
	// TestMode is sent by /healthz as test_data (the dev bar shows it).
	TestMode bool

	swOnce sync.Once
	sw     []byte // sw.js with the build written into it
}

type route func(w http.ResponseWriter, r *http.Request)

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	get := r.Method == http.MethodGet || r.Method == http.MethodHead
	switch {
	case p == "/healthz":
		s.only(w, r, get, s.healthz)
	case p == "/manifest.webmanifest":
		s.only(w, r, get, func(w http.ResponseWriter, r *http.Request) {
			s.file(w, r, "static/manifest.webmanifest", "application/manifest+json", "")
		})
	case p == "/sw.js":
		s.only(w, r, get, func(w http.ResponseWriter, r *http.Request) {
			s.serviceWorker(w, r)
		})
	case p == "/offline":
		s.only(w, r, get, func(w http.ResponseWriter, r *http.Request) {
			s.file(w, r, "static/offline.html", "text/html; charset=utf-8", "")
		})
	case strings.HasPrefix(p, "/static/"):
		s.only(w, r, get, s.static)
	case isAPIPath(p):
		if s.API == nil {
			httpError(w, r, http.StatusNotFound)
			return
		}
		s.API.ServeHTTP(w, r)
	default:
		s.only(w, r, get, s.spaFallback)
	}
}

// only answers 405 for other methods (a known path with the wrong method is a 405, not a 404).
func (s *Server) only(w http.ResponseWriter, r *http.Request, ok bool, h route) {
	if !ok {
		w.Header().Set("Allow", "GET, HEAD")
		httpError(w, r, http.StatusMethodNotAllowed)
		return
	}
	h(w, r)
}

func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	if err := s.DB.Ping(); err != nil {
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	body := map[string]string{"status": "ok"}
	if s.TestMode {
		body["test_data"] = "1"
	}
	writeJSON(w, http.StatusOK, body)
}

// file serves one embedded file; a missing file is a 404.
func (s *Server) file(w http.ResponseWriter, r *http.Request, name, contentType, cacheControl string) {
	f, err := s.Assets.Open(name)
	if err != nil {
		httpError(w, r, http.StatusNotFound)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.IsDir() {
		httpError(w, r, http.StatusNotFound)
		return
	}
	rs, ok := f.(readSeeker)
	if !ok {
		httpError(w, r, http.StatusInternalServerError)
		return
	}
	if contentType == "" {
		contentType = mime.TypeByExtension(path.Ext(name))
	}
	if contentType != "" {
		w.Header().Set("Content-Type", contentType)
	}
	if cacheControl != "" {
		w.Header().Set("Cache-Control", cacheControl)
	}
	http.ServeContent(w, r, name, time.Time{}, rs)
}

type readSeeker interface {
	Read([]byte) (int, error)
	Seek(int64, int) (int64, error)
}

// static serves /static/<path>; directories and missing files are 404.
func (s *Server) static(w http.ResponseWriter, r *http.Request) {
	rel := strings.TrimPrefix(r.URL.Path, "/static/")
	if rel == "" || strings.Contains(rel, "..") || strings.HasSuffix(rel, "/") || !fs.ValidPath(rel) {
		httpError(w, r, http.StatusNotFound)
		return
	}
	cache := ""
	if strings.HasPrefix(rel, "app/assets/") {
		cache = "public, max-age=31536000, immutable" // Vite puts a content hash in these names
	}
	s.file(w, r, "static/"+rel, "", cache)
}

var buildAssetRE = regexp.MustCompile(`(?:src|href)="(/static/app/assets/[^"]+)"`)

// serviceWorker serves sw.js with the current build's entry files written in front of it. The file therefore changes
// with every new build of the interface, which is how a browser learns that there is a new version; the worker keeps
// those files and drops the ones of older builds.
func (s *Server) serviceWorker(w http.ResponseWriter, r *http.Request) {
	s.swOnce.Do(func() {
		sw, err := fs.ReadFile(s.Assets, "static/sw.js")
		if err != nil {
			return
		}
		files := []string{}
		index, _ := fs.ReadFile(s.Assets, "static/app/index.html") // no build: an empty list
		for _, m := range buildAssetRE.FindAllSubmatch(index, -1) {
			files = append(files, string(m[1]))
		}
		sum := sha256.Sum256(index)
		build, _ := json.Marshal(map[string]any{"id": hex.EncodeToString(sum[:6]), "files": files})
		s.sw = append([]byte("self.LEGKYI_BUILD = "+string(build)+";\n"), sw...)
	})
	if s.sw == nil {
		httpError(w, r, http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/javascript")
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeContent(w, r, "sw.js", time.Time{}, bytes.NewReader(s.sw))
}

// spaFallback serves index.html for client-side routes but never masks missing API or static files.
func (s *Server) spaFallback(w http.ResponseWriter, r *http.Request) {
	full := strings.TrimPrefix(r.URL.Path, "/")
	if strings.HasPrefix(full, "api/") || full == "api" || strings.HasPrefix(full, "static/") || full == "static" {
		httpError(w, r, http.StatusNotFound)
		return
	}
	s.file(w, r, "static/app/index.html", "text/html; charset=utf-8", "no-cache")
}
