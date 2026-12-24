// Package web wires HTTP routing, session cookies, and the HTMX handlers
// that return a primary fragment plus an out-of-band inspector update.
package web

import (
	"net"
	"net/http"
	"sync"
	"time"

	"http-anatomy/internal/store"
)

// maxPerMinute caps requests per address; a whole class can sit behind one.
// Opening a session counts as newSessionCost of them, because at the cap it
// pushes out someone else's.
const (
	maxPerMinute   = 1200
	newSessionCost = 10
)

// maxBody is ample for the largest form: two fields of maxFieldLen characters.
const maxBody = 16 << 10

// Server holds dependencies shared by the handlers.
type Server struct {
	store *store.Store
}

// NewServer builds the HTTP handler with all routes registered.
func NewServer(s *store.Store) http.Handler {
	srv := &Server{store: s}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", srv.handleIndex)
	mux.HandleFunc("GET /icon.svg", serveStatic)
	mux.HandleFunc("GET /og.jpg", serveStatic)
	mux.HandleFunc("GET /theme/toggle", srv.handleThemeToggle)
	mux.HandleFunc("GET /fragments/todos", srv.handleTodosFragment)
	mux.HandleFunc("GET /fragments/users", srv.handleUsersFragment)
	mux.HandleFunc("POST /api/todos", srv.handleCreateTodo)
	mux.HandleFunc("PUT /api/todos/{id}", srv.handlePutTodo)
	mux.HandleFunc("PATCH /api/todos/{id}", srv.handlePatchTodo)
	mux.HandleFunc("DELETE /api/todos/{id}", srv.handleDeleteTodo)
	mux.HandleFunc("POST /api/users", srv.handleCreateUser)
	mux.HandleFunc("PATCH /api/users/{id}", srv.handlePatchUser)
	mux.HandleFunc("DELETE /api/users/{id}", srv.handleDeleteUser)
	// A form posted from another site comes without the SameSite cookie, and
	// answering it would replace the visitor's session with an empty one.
	return limit(http.NewCrossOriginProtection().Handler(mux), s)
}

// limit caps the size of each request and the number per address and minute.
func limit(next http.Handler, s *store.Store) http.Handler {
	var mu sync.Mutex
	since, seen := time.Now(), map[string]int{}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The reverse proxy overwrites X-Real-IP with the peer it sees. It only
		// appends to X-Forwarded-For, so a client can put anything there.
		addr := r.Header.Get("X-Real-IP")
		if addr == "" {
			addr, _, _ = net.SplitHostPort(r.RemoteAddr)
		}
		cost := newSessionCost
		if c, err := r.Cookie(sessionCookie); err == nil && s.Has(c.Value) {
			cost = 1
		}
		mu.Lock()
		if time.Since(since) >= time.Minute {
			since, seen = time.Now(), map[string]int{}
		}
		seen[addr] += cost
		n := seen[addr]
		mu.Unlock()
		if n > maxPerMinute {
			w.Header().Set("Retry-After", "60")
			http.Error(w, http.StatusText(http.StatusTooManyRequests), http.StatusTooManyRequests)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		next.ServeHTTP(w, r)
	})
}

// serveStatic serves an embedded file by its URL path.
func serveStatic(w http.ResponseWriter, r *http.Request) {
	http.ServeFileFS(w, r, staticFS, "static"+r.URL.Path)
}
