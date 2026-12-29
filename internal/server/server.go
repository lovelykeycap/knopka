// Package server links LAN clients to independent, in-memory quiz rooms.
// The HTTP server owns all temporary archives and the lifetime of live sessions.
package server

import (
	"encoding/json"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"quizlan/internal/model"
)

const (
	maxRooms        = 16
	maxPreviews     = 8
	previewLifetime = 15 * time.Minute
	roomLifetime    = 3 * time.Hour // Measured from the last connection closing.
)

type Server struct {
	mux    *http.ServeMux
	demo   *model.Package
	static fs.FS

	mu       sync.Mutex
	rooms    map[string]*room
	previews map[string]*pack
	limits   map[string]*bucket
	uploads  chan struct{}
	sockets  chan struct{}
	done     chan struct{}
	stopped  chan struct{}
}

func New(static fs.FS, demo *model.Package) *Server {
	s := &Server{
		mux:      http.NewServeMux(),
		demo:     demo,
		static:   static,
		rooms:    make(map[string]*room),
		previews: make(map[string]*pack),
		limits:   make(map[string]*bucket),
		uploads:  make(chan struct{}, 2),
		sockets:  make(chan struct{}, 256),
		done:     make(chan struct{}),
		stopped:  make(chan struct{}),
	}
	s.mux.HandleFunc("GET /api/info", info)
	s.mux.HandleFunc("GET /api/qr", qrCode)
	s.mux.HandleFunc("GET /api/preview", s.demoInfo)
	s.mux.HandleFunc("POST /api/preview", s.preview)
	s.mux.HandleFunc("DELETE /api/preview/{key}", s.discard)
	s.mux.HandleFunc("POST /api/rooms", s.create)
	s.mux.HandleFunc("GET /api/rooms/{code}", s.roomInfo)
	s.mux.HandleFunc("POST /api/rooms/{code}/join", s.join)
	s.mux.HandleFunc("POST /api/rooms/{code}/pack", s.changePack)
	s.mux.HandleFunc("GET /api/rooms/{code}/ws", s.socket)
	s.mux.HandleFunc("GET /api/rooms/{code}/media/{asset}", s.media)
	s.mux.HandleFunc("GET /", s.index)
	go s.run()
	return s
}

// Close releases any remaining archives, even when the host never clicked Leave.
func (s *Server) Close() {
	s.mu.Lock()
	select {
	case <-s.done:
		s.mu.Unlock()
		<-s.stopped
		return
	default:
		close(s.done)
	}
	s.mu.Unlock()
	<-s.stopped
}

func (s *Server) run() {
	defer close(s.stopped)
	clock := time.NewTicker(100 * time.Millisecond)
	defer clock.Stop()
	sweep := time.NewTicker(time.Minute)
	defer sweep.Stop()
	for {
		select {
		case <-s.done:
			s.sweep(time.Now(), true)
			return
		case <-sweep.C:
			s.sweep(time.Now(), false)
		case <-clock.C:
			for _, room := range s.roomList() {
				room.tick()
			}
		}
	}
}

// Never hold the registry lock while acquiring a game lock or touching disk.
func (s *Server) roomList() []*room {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := make([]*room, 0, len(s.rooms))
	for _, r := range s.rooms {
		result = append(result, r)
	}
	return result
}

func (s *Server) lookup(code string) *room {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.rooms[code]
}

func (s *Server) sweep(now time.Time, stopping bool) {
	s.mu.Lock()
	var expired []*pack
	for key, p := range s.previews {
		if stopping || !now.Before(p.until) {
			delete(s.previews, key)
			expired = append(expired, p)
		}
	}
	for ip, b := range s.limits {
		if now.Sub(b.last) > time.Minute {
			delete(s.limits, ip)
		}
	}
	s.mu.Unlock()
	for _, p := range expired {
		p.close()
	}
	for _, r := range s.roomList() {
		r.mu.Lock()
		r.expirePending(now)
		if stopping || (!r.idleSince.IsZero() && now.Sub(r.idleSince) >= roomLifetime) {
			r.shutdown("Комната закрыта")
		}
		closed := r.closed
		r.mu.Unlock()
		if closed {
			s.remove(r)
		}
	}
}

func (s *Server) remove(r *room) {
	s.mu.Lock()
	if s.rooms[r.code] != r {
		s.mu.Unlock()
		return
	}
	delete(s.rooms, r.code)
	s.mu.Unlock()
	r.pack.close()
}

// A browser may submit a cross-site form to a private LAN address even when
// CORS prevents it from reading the result. Check writes and socket upgrades.
func sameOrigin(req *http.Request) bool {
	raw := req.Header.Get("Origin")
	if raw == "" {
		return req.Header.Get("Sec-Fetch-Site") != "cross-site"
	}
	u, err := url.Parse(raw)
	scheme := "http"
	if req.TLS != nil {
		scheme = "https"
	}
	return err == nil && u.Scheme == scheme && strings.EqualFold(u.Host, req.Host)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	if req.Method == http.MethodPost || req.Method == http.MethodDelete || strings.HasSuffix(req.URL.Path, "/ws") {
		if !sameOrigin(req) {
			fail(w, http.StatusForbidden, "Откройте ссылку на том же устройстве в браузере")
			return
		}
		if !s.allowed(req) {
			fail(w, http.StatusTooManyRequests, "Слишком много запросов. Попробуйте чуть позже")
			return
		}
	}
	s.mux.ServeHTTP(w, req)
}

func (s *Server) index(w http.ResponseWriter, req *http.Request) {
	path := strings.TrimPrefix(req.URL.Path, "/")
	if s.static == nil || path == "api" || strings.HasPrefix(path, "api/") {
		fail(w, http.StatusNotFound, "Страница не найдена")
		return
	}
	if path == "" || !strings.Contains(path, ".") {
		path = "index.html"
	}
	if st, err := fs.Stat(s.static, path); err != nil || st.IsDir() {
		http.NotFound(w, req)
		return
	}
	w.Header().Set("Content-Security-Policy", "default-src 'self'; connect-src 'self' ws: wss:; img-src 'self' data: blob: https: http:; media-src 'self' blob: https: http:; style-src 'self' 'unsafe-inline'; object-src 'none'; base-uri 'none'; form-action 'self'")
	if strings.HasPrefix(path, "assets/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	}
	http.ServeFileFS(w, req, s.static, path)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

// Token buckets are per remote host for registration and per tab for commands.
// Local games behind a shared IP can join at once without blocking each other.
type bucket struct {
	last   time.Time
	tokens float64
}

func (b *bucket) take(now time.Time, burst, perSecond float64) bool {
	if b.last.IsZero() {
		b.tokens = burst
	} else {
		b.tokens = min(burst, b.tokens+now.Sub(b.last).Seconds()*perSecond)
	}
	b.last = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

func (s *Server) allowed(req *http.Request) bool {
	ip, _, _ := net.SplitHostPort(req.RemoteAddr)
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.limits[ip]
	if b == nil {
		if len(s.limits) >= 1024 {
			return false
		}
		b = &bucket{}
		s.limits[ip] = b
	}
	return b.take(time.Now(), 80, 5)
}
