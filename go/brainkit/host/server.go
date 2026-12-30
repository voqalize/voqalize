package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"path"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"
)

// Defaults for the zero values of [Config].
const (
	defaultAddr         = ":8080"
	defaultGitSHA       = "unknown"
	defaultDrainTimeout = 60 * time.Minute
	defaultCloseGrace   = 10 * time.Second
)

// Limits on plain HTTP; net/http lifts them all from an upgraded call, and the
// request's once its body is in. There is no limit on a response: a brain's
// route may stream.
const (
	headerTimeout  = 10 * time.Second
	requestTimeout = 30 * time.Second // header and body
	idleTimeout    = 60 * time.Second
)

// healthPath is the health route; no brain may take it.
const healthPath = "/_healthz"

// Server serves the brains given to [New]. It is safe for concurrent use.
type Server struct {
	cfg     Config
	deps    *Deps
	brains  []*hosted // sorted by name
	handler http.Handler
	http    *http.Server

	// mu makes "is it draining, is there room, count it" one step, so no call
	// is accepted that Drain does not know about.
	mu       sync.Mutex
	draining bool
	calls    map[*call]struct{} // every connection until its socket is closed
	idle     chan struct{}      // closed once draining and calls is empty
}

// hosted is one brain and its live calls.
type hosted struct {
	Brain
	path   string
	agents []string // nil: any
	active int      // guarded by Server.mu
}

// New checks the brains and builds their server; it opens no socket. It
// refuses what would otherwise fail every call: no brains, an empty or
// duplicate name or path, a nil Brain.New, a path that is reserved or not one
// plain absolute path, a brain without agents when Config.RequireAgents, an
// empty agent id, a negative MaxCalls, public keys that are set but not all good, an
// OpenAI base URL that would send the key in the clear off this machine, and a
// Brain.Routes that panics (as http.ServeMux does on a conflicting route).
func New(cfg Config, brains ...Brain) (*Server, error) {
	if len(brains) == 0 {
		return nil, errors.New("host: no brains to serve")
	}
	if cfg.Addr == "" {
		cfg.Addr = defaultAddr
	}
	if cfg.GitSHA == "" {
		cfg.GitSHA = defaultGitSHA
	}
	if cfg.DrainTimeout <= 0 {
		cfg.DrainTimeout = defaultDrainTimeout
	}
	if cfg.CloseGrace <= 0 {
		cfg.CloseGrace = defaultCloseGrace
	}
	if cfg.PublicKeys != nil {
		keys, err := checkPublicKeys(cfg.PublicKeys)
		if err != nil {
			return nil, fmt.Errorf("host: Config.PublicKeys: %w", err)
		}
		if len(keys) == 0 && !cfg.AllowUnverified {
			return nil, errors.New("host: Config.PublicKeys holds no key; leave it nil for the SDK's embedded keys")
		}
		cfg.PublicKeys = keys
	}
	if _, err := openaiEndpoint(cfg.OpenAIBaseURL); err != nil {
		return nil, err
	}

	s := &Server{
		cfg:   cfg,
		deps:  NewDeps(cfg),
		calls: map[*call]struct{}{},
		idle:  make(chan struct{}),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+healthPath, s.serveHealth)
	names, paths := map[string]bool{}, map[string]string{healthPath: "the health check"}
	for _, b := range brains {
		h, err := s.check(b)
		if err != nil {
			return nil, err
		}
		if names[b.Name] {
			return nil, fmt.Errorf("host: two brains are named %q", b.Name)
		}
		names[b.Name] = true
		if other, taken := paths[h.path]; taken {
			return nil, fmt.Errorf("host: brain %q: path %q is taken by %s", b.Name, h.path, other)
		}
		paths[h.path] = fmt.Sprintf("brain %q", b.Name)
		s.brains = append(s.brains, h)

		pattern := "GET " + h.path
		if h.path == "/" {
			pattern = "GET /{$}" // that path alone, not everything under it
		}
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) { s.serveCall(h, w, r) })
	}
	slices.SortFunc(s.brains, func(a, b *hosted) int { return strings.Compare(a.Name, b.Name) })
	// The brains' own routes go last, so a clash is reported against them.
	for _, b := range brains {
		if err := addRoutes(b, mux, s.deps); err != nil {
			return nil, err
		}
	}

	s.handler = recoverRoutes(mux)
	s.http = &http.Server{
		Addr:              cfg.Addr,
		Handler:           s.handler,
		ReadHeaderTimeout: headerTimeout,
		ReadTimeout:       requestTimeout,
		IdleTimeout:       idleTimeout,
		ErrorLog:          slog.NewLogLogger(slog.Default().Handler(), slog.LevelWarn),
	}
	return s, nil
}

// check validates one brain on its own.
func (s *Server) check(b Brain) (*hosted, error) {
	switch {
	case b.Name == "":
		return nil, errors.New("host: a brain has no name")
	case b.New == nil:
		return nil, fmt.Errorf("host: brain %q has no New", b.Name)
	case b.MaxCalls < 0:
		return nil, fmt.Errorf("host: brain %q: MaxCalls is %d", b.Name, b.MaxCalls)
	case slices.Contains(b.Agents, ""):
		return nil, fmt.Errorf("host: brain %q: Agents holds an empty agent id", b.Name)
	case s.cfg.RequireAgents && len(b.Agents) == 0:
		return nil, fmt.Errorf("host: brain %q names no agents, and Config.RequireAgents is set", b.Name)
	}
	h := &hosted{Brain: b, path: b.Path}
	if h.path == "" {
		h.path = "/" + b.Name
	}
	// A pattern, an escape or an unclean path would not match what is dialled.
	if !strings.HasPrefix(h.path, "/") || path.Clean(h.path) != h.path || strings.ContainsAny(h.path, " \t\r\n{}?#%") {
		return nil, fmt.Errorf("host: brain %q: %q is not a plain path starting with /", b.Name, h.path)
	}
	if len(b.Agents) > 0 { // the SDK reads a non-nil empty list as an error
		h.agents = slices.Clone(b.Agents)
	}
	return h, nil
}

func addRoutes(b Brain, mux *http.ServeMux, deps *Deps) (err error) {
	if b.Routes == nil {
		return nil
	}
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("host: brain %q: Routes panicked: %v", b.Name, p)
		}
	}()
	b.Routes(mux, deps)
	return nil
}

// recoverRoutes keeps a panic in a brain's own HTTP route to that request, and
// logs it as every other line is logged. The response may be half written, so
// the connection is dropped rather than finished as if it were whole.
func recoverRoutes(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			p := recover()
			if p == nil {
				return
			}
			if err, ok := p.(error); !ok || !errors.Is(err, http.ErrAbortHandler) {
				slog.ErrorContext(r.Context(), "host: route panicked", "route", r.Pattern,
					"panic", clip(fmt.Sprint(p)), "stack", string(debug.Stack()))
			}
			panic(http.ErrAbortHandler)
		}()
		next.ServeHTTP(w, r)
	})
}

// Handler returns the whole server as a handler: every brain's route, the
// brains' own routes and /_healthz. Use it to serve from an http.Server of
// your own; calls are counted and drained the same way.
func (s *Server) Handler() http.Handler { return s.handler }

// Serve accepts connections on ln until [Server.Close]; it then returns nil.
func (s *Server) Serve(ln net.Listener) error {
	if err := s.http.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// ListenAndServe is Serve on Config.Addr.
func (s *Server) ListenAndServe() error {
	ln, err := net.Listen("tcp", s.cfg.Addr)
	if err != nil {
		return err
	}
	return s.Serve(ln)
}

// Close stops listening, waits up to Config.CloseGrace for plain HTTP requests
// to finish and cuts those that do not. It does not touch calls: Drain them
// first.
func (s *Server) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), s.cfg.CloseGrace)
	defer cancel()
	err := s.http.Shutdown(ctx)
	if errors.Is(err, context.DeadlineExceeded) {
		slog.Warn("host: cutting plain HTTP requests that did not finish")
		err = s.http.Close()
	}
	return err
}

// Active returns each brain's live calls by name, every brain listed.
func (s *Server) Active() map[string]int {
	active, _ := s.state()
	return active
}

func (s *Server) state() (active map[string]int, draining bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	active = make(map[string]int, len(s.brains))
	for _, b := range s.brains {
		active[b.Name] = b.active
	}
	return active, s.draining
}

func (s *Server) serveHealth(w http.ResponseWriter, _ *http.Request) {
	active, draining := s.state()
	names := make([]string, len(s.brains))
	for i, b := range s.brains {
		names[i] = b.Name
	}
	body, _ := json.Marshal(struct {
		OK       bool           `json:"ok"`
		GitSHA   string         `json:"git_sha"`
		Demos    []string       `json:"demos"`
		Active   map[string]int `json:"active"`
		Draining bool           `json:"draining"`
	}{!draining, s.cfg.GitSHA, names, active, draining})
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if draining {
		w.WriteHeader(http.StatusServiceUnavailable)
	}
	_, _ = w.Write(body)
}

// Drain stops taking calls and waits for the live ones. From the moment it is
// called a new call gets 503 and /_healthz says draining; there is no way
// back. It returns nil once no call is left, nor work given to [Deps.Finish]. If
// ctx ends first it closes the remaining sockets with 1012 (service restart),
// which cancels their hooks, waits up to Config.CloseGrace for them to finish
// (OnSessionEnd included) and for the work, then cancels the work that is left
// and returns ctx's error; a hook that ignores its ctx is left behind. The
// listener stays open throughout: see [Server.Close].
func (s *Server) Drain(ctx context.Context) error {
	s.mu.Lock()
	if !s.draining {
		s.draining = true
		s.idleLocked()
	}
	live := len(s.calls)
	s.mu.Unlock()
	slog.InfoContext(ctx, "host: draining", "calls", live, "work", s.deps.finishing.count())

	if s.finished(ctx.Done()) {
		slog.InfoContext(ctx, "host: drained")
		return nil
	}

	s.mu.Lock()
	live = len(s.calls)
	for c := range s.calls {
		c.cut(errRestart)
	}
	s.mu.Unlock()
	slog.WarnContext(ctx, "host: drain deadline reached, closing calls", "calls", live, "work", s.deps.finishing.count())

	grace, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.cfg.CloseGrace)
	defer cancel()
	if !s.finished(grace.Done()) {
		s.mu.Lock()
		live = len(s.calls)
		s.mu.Unlock()
		if live > 0 {
			slog.ErrorContext(ctx, "host: calls did not finish in the close grace", "calls", live)
		}
		s.deps.finishing.cut()
	}
	return ctx.Err()
}

// finished waits until neither a call nor finishing work is left, and returns
// false if stop comes first. The calls go first: a hook gives its work to Finish
// while its call is still in calls, and no call comes after the last, so work
// that is asked about only then holds all that the calls left.
func (s *Server) finished(stop <-chan struct{}) bool {
	return before(s.idle, stop) && before(s.deps.finishing.done(), stop)
}

// before waits for done or stop, and says whether done is closed, also when both
// were ready.
func before(done, stop <-chan struct{}) bool {
	select {
	case <-done:
	case <-stop:
	}
	select {
	case <-done:
		return true
	default:
		return false
	}
}

// admit counts a new call in, or says why it is refused.
func (s *Server) admit(b *hosted) (c *call, refusal string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.draining {
		return nil, "draining"
	}
	if b.MaxCalls > 0 && b.active >= b.MaxCalls {
		return nil, "at capacity"
	}
	c = newCall()
	c.counted = true
	b.active++
	s.calls[c] = struct{}{}
	return c, ""
}

// settle stops counting a call as live: its session is over, though its
// socket may still be waiting for the peer's half of the close. A peer slow to
// answer must not hold a place under MaxCalls. It returns the brain's calls.
func (s *Server) settle(b *hosted, c *call) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c.counted {
		c.counted = false
		b.active--
	}
	return b.active
}

// remove forgets a call whose socket is closed.
func (s *Server) remove(b *hosted, c *call) {
	s.settle(b, c)
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.calls, c)
	s.idleLocked()
}

// idleLocked wakes Drain once nothing is left. After draining is set no call
// is added, so calls empties at most once and idle is closed once.
func (s *Server) idleLocked() {
	if !s.draining || len(s.calls) > 0 {
		return
	}
	select {
	case <-s.idle:
	default:
		close(s.idle)
	}
}
