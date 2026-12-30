package realtycrm

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/voqalize/voqalize/go/brainkit/host"
)

// routeCase is a server's environment, what Voqalize answers it, and what the app asks and
// gets. Python's is recorded from the real route, with a real server for Voqalize.
type routeCase struct {
	Env    *string
	Answer *upstream // nil when nobody is there
	Asks   []struct {
		Method, Path, Body string
		Headers            [][2]string
	}
	Answers []struct {
		Status  int
		Headers map[string]string
		Body    string
	}
	Asked []connectRequest
}

type upstream struct {
	status int
	body   string
}

func (u *upstream) UnmarshalJSON(data []byte) error {
	return json.Unmarshal(data, &[]any{&u.status, &u.body})
}

// connectRequest is what sessions.connect is asked.
type connectRequest struct {
	Path          string            `json:"path"`
	Authorization string            `json:"authorization"`
	Origin        string            `json:"origin"`
	ContentType   string            `json:"content_type"`
	Body          map[string]string `json:"body"`
}

// voqalizeServer answers sessions.connect as c says.
func voqalizeServer(t *testing.T, answer *upstream) (address string, asked func() []connectRequest) {
	t.Helper()
	var mu sync.Mutex
	requests := []connectRequest{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		request := connectRequest{Path: r.URL.String(), Authorization: r.Header.Get("Authorization"),
			Origin: r.Header.Get("Origin"), ContentType: r.Header.Get("Content-Type")}
		if err := json.NewDecoder(r.Body).Decode(&request.Body); err != nil || r.Method != http.MethodPost {
			t.Errorf("Voqalize is asked with %s and a body that is %v", r.Method, err)
		}
		mu.Lock()
		requests = append(requests, request)
		mu.Unlock()
		if answer.status/100 == 3 {
			w.Header().Set("Location", "/elsewhere")
		}
		w.WriteHeader(answer.status)
		_, _ = io.WriteString(w, answer.body)
	}))
	t.Cleanup(server.Close)
	if answer == nil {
		server.Close()
	}
	return server.Listener.Addr().String(), func() []connectRequest {
		mu.Lock()
		defer mu.Unlock()
		return requests
	}
}

// serve is a whole server with this brain, as brains-go runs it.
func serve(t *testing.T) *httptest.Server {
	t.Helper()
	h, err := host.New(host.Config{AllowUnverified: true}, Brain)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(h.Handler())
	t.Cleanup(server.Close)
	return server
}

var plainClient = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func TestTheSessionRouteIsPythons(t *testing.T) {
	quietLog(t)
	for i, c := range tables.Route {
		name := fmt.Sprintf("%d, unset", i)
		if c.Env != nil {
			name = fmt.Sprintf("%d, %s, %v", i, *c.Env, c.Answer)
		}
		t.Run(name, func(t *testing.T) {
			voqalize, asked := voqalizeServer(t, c.Answer)
			env := ""
			if c.Env != nil {
				env = strings.ReplaceAll(*c.Env, "//voqalize", "//"+voqalize)
			}
			t.Setenv("REALTY_CRM_MINT", env)
			server := serve(t)
			for i, ask := range c.Asks {
				req, err := http.NewRequest(ask.Method, server.URL+ask.Path, strings.NewReader(ask.Body))
				if err != nil {
					t.Fatal(err)
				}
				req.Host = "testserver"
				for _, h := range ask.Headers {
					req.Header.Add(h[0], h[1])
				}
				resp, err := plainClient.Do(req)
				if err != nil {
					t.Fatal(err)
				}
				body, err := io.ReadAll(resp.Body)
				resp.Body.Close()
				if err != nil {
					t.Fatal(err)
				}
				headers := map[string]string{}
				for _, name := range []string{"content-type", "allow", "location", "retry-after"} {
					if v := resp.Header.Get(name); v != "" {
						headers[name] = v
					}
				}
				want := c.Answers[i]
				if resp.StatusCode != want.Status || !maps.Equal(headers, want.Headers) || !sameBody(string(body), want.Body) {
					t.Errorf("%s %s %v:\n got  %d %v %s\n want %d %v %s", ask.Method, ask.Path, ask.Headers,
						resp.StatusCode, headers, body, want.Status, want.Headers, want.Body)
				}
			}
			if got := asked(); !reflect.DeepEqual(got, c.Asked) {
				t.Errorf("Voqalize is asked\n got  %+v\n want %+v", got, c.Asked)
			}
		})
	}
}

// sameBody says whether two bodies are the same bytes, but for how a letter is escaped in
// JSON: Python writes Voqalize's answer anew, and Go passes it on.
func sameBody(got, want string) bool {
	if got == want {
		return true
	}
	var g, w any
	var compact bytes.Buffer
	return json.Unmarshal([]byte(got), &g) == nil && json.Unmarshal([]byte(want), &w) == nil && reflect.DeepEqual(g, w) &&
		strings.Contains(got, `\`) && json.Compact(&compact, []byte(got)) == nil && compact.String() == got
}

// The mux must not send the app to another path than Python does, and the brain's socket is
// still the brain's.
func TestTheRouteLeavesTheSocketAlone(t *testing.T) {
	quietLog(t)
	server := serve(t)
	resp, err := plainClient.Get(server.URL + "/realty_crm?session_id=x")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUpgradeRequired {
		t.Errorf("a plain GET of the socket gets %d", resp.StatusCode)
	}
}

func TestACallerIsAdmittedAgainAfterTheWindow(t *testing.T) {
	limit := &callerLimit{seen: map[string][]time.Time{}}
	start := time.Now()
	for i := range perCaller {
		if !limit.admit("a", start.Add(time.Duration(i)*time.Second)) {
			t.Fatalf("held back at %d", i)
		}
	}
	for _, c := range []struct {
		after time.Duration
		want  bool
	}{
		{window - 1, false},
		{window, true}, // the first is a minute ago
		{window, false},
		{window + time.Second, true},
		{3 * window, true},
	} {
		if got := limit.admit("a", start.Add(c.after)); got != c.want {
			t.Errorf("admitted after %v: %v, want %v", c.after, got, c.want)
		}
	}
	limit.admit("b", start.Add(5*window))
	if len(limit.seen) != 1 {
		t.Errorf("%d callers are kept, want the one of the last minute", len(limit.seen))
	}
}

func TestCallersAreCountedTogetherAtOnce(t *testing.T) {
	limit := &callerLimit{seen: map[string][]time.Time{}}
	admitted := make(chan bool, 50)
	var all sync.WaitGroup
	for range cap(admitted) {
		all.Go(func() { admitted <- limit.admit("a", time.Now()) })
	}
	all.Wait()
	close(admitted)
	n := 0
	for ok := range admitted {
		if ok {
			n++
		}
	}
	if n != perCaller {
		t.Errorf("%d are admitted, want %d", n, perCaller)
	}
}

// The key never reaches the log, whatever goes wrong with it or with Voqalize.
func TestTheKeyIsNotLogged(t *testing.T) {
	const key = "sk_live_marigold"
	log := keepLog(t)
	quote := func(s string) string { q, _ := json.Marshal(s); return string(q) }
	answers := []*upstream{{200, `{"session_id":"s-1"}`}, {200, "[]"}, {403, `{"error":"` + key + `"}`}, {200, key}, nil}
	envs := []string{
		`{"key":` + quote(key) + `,"agent_id":"a","connect_url":"http://voqalize/?` + key + `"}`,
		`{"key":` + quote(key+"\n") + `,"agent_id":"a","connect_url":"http://voqalize/"}`,
		`{"key":` + quote(key) + `,"agent_id":"a","connect_url":"http://[` + key + `"}`,
		`{"key":` + quote(key) + `,"agent_id":"a","connect_url":"` + key + `://x"}`,
		`{"key":` + quote(key) + `}`,
		`{"key":` + quote(key),
		`["` + key + `"]`,
		key,
	}
	for _, answer := range answers {
		voqalize, _ := voqalizeServer(t, answer)
		for _, env := range envs {
			t.Setenv("REALTY_CRM_MINT", strings.ReplaceAll(env, "//voqalize", "//"+voqalize))
			resp, err := plainClient.Post(serve(t).URL+sessionPath, "", nil)
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
		}
	}
	for _, said := range []string{"session started", "refused", "unreachable", "not JSON", "needs key", "not an object", "no object"} {
		if !strings.Contains(log.String(), said) {
			t.Errorf("the log misses %q", said)
		}
	}
	if strings.Contains(log.String(), key) {
		t.Errorf("the log holds the key:\n%s", log)
	}
}

// keepLog collects the log, from the finest level on, until the test ends.
func keepLog(t *testing.T) *safeBuffer {
	log := &safeBuffer{}
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(log, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(before) })
	return log
}

func quietLog(t *testing.T) { keepLog(t) }

// safeBuffer is a buffer that a server's goroutines may write to while the test reads.
type safeBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *safeBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *safeBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
