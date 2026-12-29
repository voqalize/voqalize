package host

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"google.golang.org/genai"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/conformance"
	"github.com/voqalize/voqalize-go/wire"
)

func TestNewRefuses(t *testing.T) {
	t.Parallel()
	ok := Brain{Name: "a", New: hello}
	with := func(edit func(*Brain)) Brain { b := ok; edit(&b); return b }
	route := func(pattern string) func(*http.ServeMux, *Deps) {
		return func(mux *http.ServeMux, _ *Deps) { mux.HandleFunc(pattern, http.NotFound) }
	}
	for _, tc := range []struct {
		name   string
		cfg    Config
		brains []Brain
		want   string
	}{
		{"no brains", Config{}, nil, "no brains"},
		{"empty name", Config{}, []Brain{with(func(b *Brain) { b.Name = "" })}, "no name"},
		{"nil New", Config{}, []Brain{with(func(b *Brain) { b.New = nil })}, "no New"},
		{"duplicate name", Config{}, []Brain{ok, with(func(b *Brain) { b.Path = "/other" })}, "two brains are named"},
		{"duplicate path", Config{}, []Brain{ok, {Name: "b", Path: "/a", New: hello}}, "taken by brain"},
		{"reserved path", Config{}, []Brain{with(func(b *Brain) { b.Path = "/_healthz" })}, "taken by the health check"},
		{"relative path", Config{}, []Brain{with(func(b *Brain) { b.Path = "a" })}, "not a plain path"},
		{"pattern path", Config{}, []Brain{with(func(b *Brain) { b.Path = "/{x}" })}, "not a plain path"},
		{"subtree path", Config{}, []Brain{with(func(b *Brain) { b.Path = "/a/" })}, "not a plain path"},
		{"name that is no path", Config{}, []Brain{with(func(b *Brain) { b.Name = "a b" })}, "not a plain path"},
		{"agents required", Config{RequireAgents: true}, []Brain{ok}, "names no agents"},
		{"empty agent", Config{}, []Brain{with(func(b *Brain) { b.Agents = []string{""} })}, "empty agent id"},
		{"negative limit", Config{}, []Brain{with(func(b *Brain) { b.MaxCalls = -1 })}, "MaxCalls"},
		{"no keys", Config{PublicKeys: []string{}}, []Brain{ok}, "holds no key"},
		{"blank key", Config{PublicKeys: []string{" "}}, []Brain{ok}, "entry 1: blank"},
		{"no PEM", Config{PublicKeys: []string{"secret-ish"}}, []Brain{ok}, "entry 1"},
		{"private key", Config{PublicKeys: []string{string(keys().PrivatePEM)}}, []Brain{ok}, "not a public key"},
		{"good and blank", Config{PublicKeys: []string{keys().PublicPEM, ""}}, []Brain{ok}, "entry 2: blank"},
		{"good and damaged", Config{PublicKeys: []string{keys().PublicPEM, keys().PublicPEM[:200]}}, []Brain{ok}, "entry 2"},
		{"good and private in one", Config{PublicKeys: []string{keys().PublicPEM + string(keys().PrivatePEM)}}, []Brain{ok}, "entry 1: key 2"},
		{"damaged, though unverified", Config{AllowUnverified: true, PublicKeys: []string{"x"}}, []Brain{ok}, "entry 1"},
		{"Routes panics", Config{}, []Brain{with(func(b *Brain) { b.Routes = func(*http.ServeMux, *Deps) { panic("boom") } })}, `brain "a": Routes panicked: boom`},
		{"Routes takes a brain's path", Config{}, []Brain{ok, {Name: "b", New: hello, Routes: route("GET /a")}}, `brain "b": Routes panicked`},
		{"Routes takes the health path", Config{}, []Brain{with(func(b *Brain) { b.Routes = route("GET /_healthz") })}, "Routes panicked"},
	} {
		s, err := New(tc.cfg, tc.brains...)
		if err == nil || s != nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v, want %q", tc.name, err, tc.want)
		}
	}
	if _, err := New(Config{RequireAgents: true}, with(func(b *Brain) { b.Agents = []string{"x"} })); err != nil {
		t.Error(err)
	}
}

// Several keys in one entry are all used: the SDK alone would read the first.
func TestKeysInOneEntry(t *testing.T) {
	t.Parallel()
	other, err := conformance.GenerateKeypair()
	if err != nil {
		t.Fatal(err)
	}
	s := serve(t, Config{PublicKeys: []string{other.PublicPEM + keys().PublicPEM}}, Brain{Name: "b", New: hello})
	start(t, s.ws("/b"), "bundle", token(t, "bundle", "a"))
}

func TestPathSlashIsThatPathAlone(t *testing.T) {
	t.Parallel()
	s := serve(t, Config{}, Brain{Name: "root", Path: "/", New: hello})
	start(t, s.ws("/"), "root", "")
	if _, status, _ := tryDial(s.ws("/elsewhere?session_id=x"), ""); status != http.StatusNotFound {
		t.Fatalf("/elsewhere got %d", status)
	}
}

func TestSessionIDLimit(t *testing.T) {
	t.Parallel()
	s := serve(t, Config{}, Brain{Name: "b", New: hello})
	name := newID("long") + "-"
	id := name + strings.Repeat("a", 255-len(name)) + "b"
	start(t, s.ws("/b"), url.QueryEscape(id), "")
	if !strings.Contains(logs.text(), id) {
		t.Error("an id within the limit is not logged whole")
	}
	id = name + strings.Repeat("é", 200) // 256 falls inside a character
	dial(t, s.ws("/b?session_id="+url.QueryEscape(id)), "").wantClose(`1008 "session_id is too long"`)
	n := 0
	for line := range strings.SplitSeq(logs.text(), "\n") {
		if strings.Contains(line, name) {
			n++
			if len(line) > 2000 || strings.Count(line, `\u00e9`) > 128 {
				t.Errorf("a log line holds too much of the session id: %s", line)
			}
		}
	}
	if n < 2 {
		t.Errorf("%d log lines", n)
	}
}

// The cause of a 1009 is in the log.
func TestTooBigIsLogged(t *testing.T) {
	t.Parallel()
	s := serve(t, Config{}, Brain{Name: "b", New: hello})
	id := newID("big")
	c := start(t, s.ws("/b"), id, "")
	_ = c.conn.Write(context.Background(), websocket.MessageBinary, make([]byte, 1<<20+1))
	c.closed()
	if err := s.Drain(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(logs.find(t, id, "host: message too big")) != 1 {
		t.Error("no log line")
	}
}

// Not in the lines of a call that is served, refused by its token or fails.
func TestNoTokenInTheLog(t *testing.T) {
	t.Parallel()
	s := serve(t, Config{PublicKeys: []string{keys().PublicPEM}}, Brain{Name: "b", New: hello, Agents: []string{"a"}},
		Brain{Name: "bad", New: func(context.Context, *Deps, voqalize.Identity) (voqalize.Brain, error) { panic("no") }})
	id := newID("quiet")
	good, wrongAgent, garbage := token(t, id, "a"), token(t, id, "z"), "GARBAGE"+id+".x.y"
	c := start(t, s.ws("/b"), id, good)
	c.send(&wire.EndFrame{})
	c.closed()
	for _, tok := range []string{wrongAgent, garbage} {
		dial(t, s.ws("/b?session_id="+id), tok).closed()
	}
	dial(t, s.ws("/bad?session_id="+id), good).closed()
	if err := s.Drain(context.Background()); err != nil {
		t.Fatal(err)
	}
	all := logs.text()
	for _, tok := range []string{good, wrongAgent, garbage} {
		for part := range strings.SplitSeq(tok, ".") {
			if len(part) > 5 && strings.Contains(all, part) {
				t.Errorf("the log holds %.12s...", part)
			}
		}
	}
	if !strings.Contains(all, id) {
		t.Fatal("the calls were not logged")
	}
}

func TestHealth(t *testing.T) {
	t.Parallel()
	s := serve(t, Config{GitSHA: "abc123"}, Brain{Name: "zeta", New: hello}, Brain{Name: "alpha", Path: "/x/alpha", New: hello})
	c := start(t, s.ws("/x/alpha"), "health", "")
	status, h := getHealth(t, s.http)
	if status != 200 || !*h.OK || *h.Draining || h.GitSHA != "abc123" ||
		!reflect.DeepEqual(h.Demos, []string{"alpha", "zeta"}) ||
		!reflect.DeepEqual(h.Active, map[string]int{"alpha": 1, "zeta": 0}) {
		t.Fatalf("%d %+v", status, h)
	}
	c.send(&wire.EndFrame{})
	c.wantClose(`1000 ""`)
	if n := s.Active()["alpha"]; n != 0 {
		t.Fatalf("%d calls after the close", n)
	}
}

func TestMaxCalls(t *testing.T) {
	t.Parallel()
	const limit, dials = 3, 40
	s := serve(t, Config{}, Brain{Name: "b", MaxCalls: limit, New: hello}, Brain{Name: "free", New: hello})
	var wg sync.WaitGroup
	statuses := make(chan int, dials)
	begin := make(chan struct{})
	for i := range dials {
		wg.Go(func() {
			<-begin
			conn, status, err := tryDial(fmt.Sprintf("%s?session_id=m%d", s.ws("/b"), i), "")
			if err != nil {
				t.Error(err)
			}
			if conn != nil {
				t.Cleanup(func() { _ = conn.CloseNow() })
			}
			statuses <- status
		})
	}
	close(begin)
	wg.Wait()
	close(statuses)
	got := map[int]int{}
	for st := range statuses {
		got[st]++
	}
	if !reflect.DeepEqual(got, map[int]int{101: limit, 503: dials - limit}) {
		t.Fatalf("statuses %v", got)
	}
	if n := s.Active()["b"]; n != limit {
		t.Fatalf("%d active", n)
	}
	start(t, s.ws("/free"), "m-free", "") // the limit is one brain's
}

// The same with nothing between the callers and the count.
func TestAdmitRacingAdmit(t *testing.T) {
	t.Parallel()
	const limit, callers = 3, 50
	for range 50 {
		s, err := New(Config{AllowUnverified: true}, Brain{Name: "b", MaxCalls: limit, New: hello})
		if err != nil {
			t.Fatal(err)
		}
		var in atomic.Int64
		var wg sync.WaitGroup
		begin := make(chan struct{})
		for range callers {
			wg.Go(func() {
				<-begin
				if c, _ := s.admit(s.brains[0]); c != nil {
					in.Add(1)
				}
			})
		}
		close(begin)
		wg.Wait()
		if in.Load() != limit {
			t.Fatalf("%d let in, the limit is %d", in.Load(), limit)
		}
	}
}

// A place is free as soon as the session ends, even if the peer never answers
// the close.
func TestSlowPeerDoesNotHoldAPlace(t *testing.T) {
	t.Parallel()
	s := serve(t, Config{CloseGrace: time.Millisecond}, Brain{Name: "b", MaxCalls: 1, New: hello})
	c := rawDial(t, s, "/b?session_id=slow")
	c.send(&wire.EndFrame{})
	if code := c.closeCode(); code != 1000 {
		t.Fatalf("closed with %d", code)
	}
	start(t, s.ws("/b"), "next", "")
}

func TestPanicsStayInTheirCall(t *testing.T) {
	t.Parallel()
	hook := func(ctx context.Context, _ *voqalize.Session, m voqalize.UserMessage, out voqalize.Speaker) error {
		if m.Text == "boom" {
			panic("hook boom")
		}
		return say(out, "echo: "+m.Text)
	}
	s := serve(t, Config{},
		Brain{Name: "new", New: func(context.Context, *Deps, voqalize.Identity) (voqalize.Brain, error) { panic("new boom") }},
		Brain{Name: "hook", New: always(&fnBrain{greet: "hi there", onMessage: hook})},
		Brain{Name: "route", New: hello, Routes: func(mux *http.ServeMux, _ *Deps) {
			mux.HandleFunc("GET /route/boom", func(http.ResponseWriter, *http.Request) { panic("route boom") })
			mux.HandleFunc("GET /route/fine", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "fine") })
		}})
	other := start(t, s.ws("/hook"), "p-other", "")

	broken := newID("p-new")
	c := dial(t, s.ws("/new?session_id="+broken), "")
	c.wantClose(`1011 ""`)
	if l := logs.find(t, broken, "host: New panicked"); len(l) != 1 || l[0].Fields["panic"] != "new boom" || l[0].Fields["stack"] == "" {
		t.Errorf("log lines %+v", l)
	}
	if n := s.Active()["new"]; n != 0 {
		t.Errorf("%d calls left", n)
	}

	h := start(t, s.ws("/hook"), "p-hook", "")
	h.send(&wire.UserMessageFrame{TurnID: 2, Text: "boom"})
	h.send(&wire.UserMessageFrame{TurnID: 3, Text: "still here"})
	h.until("echo: still here")

	if _, err := http.Get(s.http + "/route/boom"); !errors.Is(err, io.EOF) {
		t.Errorf("panicking route: %v", err)
	}
	if l := logs.find(t, "", "host: route panicked"); len(l) == 0 || l[0].Fields["panic"] != "route boom" {
		t.Errorf("log lines %+v", l)
	}
	resp, err := http.Get(s.http + "/route/fine")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if body, _ := io.ReadAll(resp.Body); string(body) != "fine" {
		t.Errorf("route said %q", body)
	}

	other.send(&wire.UserMessageFrame{TurnID: 2, Text: "ping"})
	other.until("echo: ping")
}

// A panic on the goroutine that serves the call, outside New and the hooks: here
// from a ctx that turns bad once New is done.
func TestPanicOutsideTheHooks(t *testing.T) {
	t.Parallel()
	s := serve(t, Config{}, Brain{Name: "b", New: hello})
	done := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(done)
		var bad atomic.Bool
		build := func(ctx context.Context, d *Deps, id voqalize.Identity) (voqalize.Brain, error) {
			bad.Store(true)
			return hello(ctx, d, id)
		}
		s.serveCall(&hosted{Brain: Brain{Name: "broken", New: build}, path: "/x"}, w, r.WithContext(panicky{r.Context(), &bad}))
	}))
	defer srv.Close()
	id := newID("outside")
	dial(t, "ws"+strings.TrimPrefix(srv.URL, "http")+"/x?session_id="+id, "").wantClose(`1011 ""`)
	await(t, done, "serveCall to return")
	if len(logs.find(t, id, "host: call panicked")) != 1 {
		t.Error("the panic was not logged as the call's")
	}
	start(t, s.ws("/b"), "after-outside", "")
}

// Close waits its grace for a plain request, then cuts it.
func TestCloseCutsSlowRequests(t *testing.T) {
	t.Parallel()
	in, out := make(chan struct{}), make(chan struct{})
	s, err := New(Config{AllowUnverified: true, CloseGrace: 50 * time.Millisecond}, Brain{Name: "b", New: hello, Routes: func(mux *http.ServeMux, _ *Deps) {
		mux.HandleFunc("GET /slow", func(_ http.ResponseWriter, r *http.Request) {
			close(in)
			<-r.Context().Done()
			close(out)
		})
	}})
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	served := make(chan error, 1)
	go func() { served <- s.Serve(ln) }()
	conn, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	fmt.Fprint(conn, "GET /slow HTTP/1.1\r\nHost: x\r\n\r\n")
	await(t, in, "the request")
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	await(t, out, "the request to be cut")
	if err := await(t, served, "Serve"); err != nil {
		t.Fatal(err)
	}
}

func TestMissingKeyFailsOneCall(t *testing.T) {
	t.Parallel()
	needsGemini := func(_ context.Context, d *Deps, _ voqalize.Identity) (voqalize.Brain, error) {
		if _, err := d.Gemini(); err != nil {
			return nil, err
		}
		return &fnBrain{greet: "hi there"}, nil
	}
	needsOpenAI := func(_ context.Context, d *Deps, _ voqalize.Identity) (voqalize.Brain, error) {
		if _, err := d.OpenAI(); err != nil {
			return nil, err
		}
		return &fnBrain{greet: "hi there"}, nil
	}
	s := serve(t, Config{OpenAIAPIKey: "k"}, Brain{Name: "g", New: needsGemini}, Brain{Name: "o", New: needsOpenAI})
	live := start(t, s.ws("/o"), "key-live", "")
	missing := newID("key-missing")
	dial(t, s.ws("/g?session_id="+missing), "").wantClose(`1011 ""`)
	l := logs.find(t, missing, "host: call failed")
	if len(l) != 1 || !strings.Contains(fmt.Sprint(l[0].Fields["err"]), "GEMINI_API_KEY") {
		t.Errorf("log lines %+v", l)
	}
	live.send(&wire.UserMessageFrame{TurnID: 2, Text: "ping"})
	live.until("echo: ping")
	start(t, s.ws("/o"), "key-after", "")
}

func TestDepsAreSharedAndUseTheBaseURLs(t *testing.T) {
	t.Parallel()
	seen := make(chan string, 2)
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen <- r.URL.Path + " " + r.Header.Get("X-Goog-Api-Key") + r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{}`)
	}))
	defer fake.Close()
	d := NewDeps(Config{GeminiAPIKey: "gk", OpenAIAPIKey: "ok", GeminiBaseURL: fake.URL + "/g", OpenAIBaseURL: fake.URL + "/o"})
	g1, err1 := d.Gemini()
	g2, err2 := d.Gemini()
	o1, err3 := d.OpenAI()
	o2, err4 := d.OpenAI()
	if err := errors.Join(err1, err2, err3, err4); err != nil || g1 != g2 || o1 != o2 {
		t.Fatalf("not shared (%v)", err)
	}
	if _, err := g1.Models.GenerateContent(t.Context(), "m", genai.Text("x"), nil); err != nil {
		t.Fatal(err)
	}
	if got := await(t, seen, "the Gemini request"); got != "/g/v1beta/models/m:generateContent gk" {
		t.Errorf("Gemini asked %q", got)
	}
	if _, err := o1.Models.Get(t.Context(), "m"); err != nil {
		t.Fatal(err)
	}
	if got := await(t, seen, "the OpenAI request"); got != "/o/models/m Bearer ok" {
		t.Errorf("OpenAI asked %q", got)
	}
}

func TestOpenAIBaseURL(t *testing.T) {
	t.Parallel()
	for _, u := range []string{"", "https://api.example.com/v1", "http://127.0.0.1:1/v1", "http://localhost:1", "http://[::1]:1", "HTTP://127.0.0.2:1"} {
		if _, err := New(Config{OpenAIBaseURL: u}, Brain{Name: "b", New: hello}); err != nil {
			t.Errorf("%q: %v", u, err)
		}
		if _, err := NewDeps(Config{OpenAIAPIKey: "k", OpenAIBaseURL: u}).OpenAI(); err != nil {
			t.Errorf("%q: %v", u, err)
		}
	}
	for _, u := range []string{"http://api.example.com/v1", "http://10.0.0.1", "http://127.0.0.1.example.com",
		"http://localhost.example.com", "http://127.0.0.1@example.com", "ftp://127.0.0.1", "127.0.0.1:80", "/v1"} {
		if _, err := New(Config{OpenAIBaseURL: u}, Brain{Name: "b", New: hello}); err == nil || !strings.Contains(err.Error(), "OPENAI_BASE_URL") {
			t.Errorf("New took %q: %v", u, err)
		}
		if _, err := NewDeps(Config{OpenAIAPIKey: "k", OpenAIBaseURL: u}).OpenAI(); err == nil {
			t.Errorf("NewDeps took %q", u)
		}
	}
	// The option is what lets a fake server be asked at all.
	asked := make(chan string, 1)
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked <- r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{}`)
	}))
	defer fake.Close()
	c, err := NewDeps(Config{OpenAIAPIKey: "k", OpenAIBaseURL: fake.URL}).OpenAI()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Models.Get(t.Context(), "m"); err != nil {
		t.Fatal(err)
	}
	if got := await(t, asked, "the request"); got != "Bearer k" {
		t.Errorf("Authorization %q", got)
	}
}

func TestLogLinesCarryTheCall(t *testing.T) {
	t.Parallel()
	s := serve(t, Config{PublicKeys: []string{keys().PublicPEM}}, Brain{Name: "b", New: hello})
	good, bad := newID("log"), newID("log")
	c := start(t, s.ws("/b"), good, token(t, good, "agent-7"))
	c.send(&wire.EndFrame{})
	c.wantClose(`1000 ""`)
	for _, msg := range []string{"host: call started", "host: call ended"} {
		l := logs.find(t, good, msg)
		if len(l) != 1 || l[0].AgentID != "agent-7" || l[0].Service != "brain" || l[0].Fields["brain"] != "b" {
			t.Errorf("%s: %+v", msg, l)
		}
	}
	dial(t, s.ws("/b?session_id="+bad), "forged").wantClose(`4000 "unauthorized"`)
	if l := logs.find(t, bad, "host: call rejected"); len(l) != 1 || l[0].AgentID != "" {
		t.Errorf("rejected: %+v", l)
	}
}

type panicky struct {
	context.Context
	bad *atomic.Bool
}

func (p panicky) Done() <-chan struct{} {
	if p.bad.CompareAndSwap(true, false) { // once: cancelling asks again
		panic("ctx boom")
	}
	return p.Context.Done()
}
