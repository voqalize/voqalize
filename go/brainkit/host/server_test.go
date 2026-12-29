package host

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/genai"

	"github.com/voqalize/voqalize-go"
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
		{"blank keys", Config{PublicKeys: []string{" "}}, []Brain{ok}, "holds no key"},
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
