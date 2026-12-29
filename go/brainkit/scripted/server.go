package scripted

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
)

// Server is one fake model server playing one [Script]. It is safe for
// concurrent requests; they take the replies in the order they arrive.
type Server struct {
	api  api
	http http.Server
	ln   net.Listener
	// done is closed when Close starts: every hold ends, and a request that
	// arrives later is refused.
	done      chan struct{}
	closeOnce sync.Once

	mu       sync.Mutex
	script   Script
	next     int
	extra    func(Request) Reply // answers when the script is used up; nil for a failure
	calls    int                 // calls sent, which number their ids
	requests []Request
	failures []error
}

// api is what differs between the providers.
type api interface {
	// open checks that r is a streaming model request and returns its model.
	open(r *http.Request, body map[string]any) (model string, err error)
	// userTexts is the text of every user message, oldest first.
	userTexts(body map[string]any) []string
	// tools is the parameters schema of each declared tool, by name.
	tools(body map[string]any) map[string]map[string]any
	// mayCall reports whether the request lets the model call this tool.
	mayCall(body map[string]any, tool string) bool
	// errorBody is a failed request's response body.
	errorBody(message string) any
	// events is the reply as the stream's events, one for each speech chunk.
	events(r Reply, calls []sentCall, model string) []event
}

// The usage every finished reply reports, as the parity bench's server does.
const (
	inputTokens  = 100
	outputTokens = 10
)

// event is one server-sent event; name "" sends no event line.
type event struct {
	name   string
	data   map[string]any
	speech bool // carries a speech chunk
	call   bool // carries a tool call
}

// sentCall is one scripted call as it is sent: its id, unique in the server,
// and the declared parameters of its tool.
type sentCall struct {
	Call
	id     string
	params map[string]any
}

func newServer(a api, script Script) *Server {
	script.check()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(fmt.Sprintf("scripted: %v", err))
	}
	s := &Server{api: a, script: slices.Clone(script), ln: ln, done: make(chan struct{})}
	s.http.Handler = s
	go func() { _ = s.http.Serve(ln) }()
	return s
}

// URL is the base URL to give the real client.
func (s *Server) URL() string { return "http://" + s.ln.Addr().String() }

// Requests returns every request received, in order, those that failed included.
func (s *Server) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.requests)
}

// Unused returns the replies no request has taken.
func (s *Server) Unused() []Reply {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.script[s.next:])
}

// Otherwise has answer give the reply to each request that comes when the script is used
// up, which is a failure without it: for a test that cannot know how many requests the
// brain makes. answer is called for one request at a time and must not call the Server. The
// reply's Match is not looked at.
func (s *Server) Otherwise(answer func(Request) Reply) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.extra = answer
}

// Err returns everything that went wrong with the script, joined: each request
// that did not match the next reply or found none left, each scripted call to a
// tool the request did not declare, each request that was not a streaming model
// request, and each reply no request took. Check it when the call is over. A
// scripted [Reply.Error] is not a failure.
func (s *Server) Err() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	errs := slices.Clone(s.failures)
	for i, r := range s.script[s.next:] {
		errs = append(errs, fmt.Errorf("scripted: reply %d (match %q) was not used", s.next+i+1, r.Match))
	}
	return errors.Join(errs...)
}

// Close stops the server and breaks any stream still open, a held one included.
// It waits for no request, and one that arrives while it runs is refused.
// Closing it again does nothing.
func (s *Server) Close() {
	s.closeOnce.Do(func() { close(s.done) })
	_ = s.ln.Close() // http.Server closes it only once Serve has begun
	_ = s.http.Close()
}

// ServeHTTP answers one model request with the next reply.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Read to the end: only then does net/http watch for the client leaving,
	// which is how a held stream learns of a barge-in. And read before taking
	// the lock, so a slow request holds up no other.
	raw, err := io.ReadAll(r.Body)
	select {
	case <-s.done:
		panic(http.ErrAbortHandler)
	default:
	}
	reply, events, err := s.take(r, raw, err)
	switch {
	case err != nil:
		s.fail(w, err.Error())
	case events == nil:
		s.fail(w, reply.Error)
	default:
		s.stream(w, r, reply, events)
	}
}

// take records the request and picks its reply; no events means the request
// fails with the reply's Error. An error is a failure of the script, already
// recorded.
func (s *Server) take(r *http.Request, raw []byte, bad error) (reply Reply, events []event, err error) {
	req := Request{Path: r.URL.Path}
	if bad == nil {
		bad = json.Unmarshal(raw, &req.Body)
	}
	if bad == nil {
		req.Model, bad = s.api.open(r, req.Body)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = append(s.requests, req)
	defer func() {
		if err != nil {
			err = fmt.Errorf("scripted: request %d: %w", len(s.requests), err)
			s.failures = append(s.failures, err)
		}
	}()
	if bad != nil {
		return reply, nil, bad
	}

	said := lastText(s.api.userTexts(req.Body))
	switch {
	case s.next < len(s.script):
		reply = s.script[s.next]
	case s.extra != nil:
		reply = s.extra(req)
		reply.Match = ""
	default:
		return reply, nil, fmt.Errorf("no reply is left for %q", said)
	}
	if !strings.Contains(said, reply.Match) {
		// The reply stays the next one, so it is reported unused too unless a
		// later request takes it.
		return reply, nil, fmt.Errorf("the last user text is %q, but reply %d matches %q", said, s.next+1, reply.Match)
	}
	s.next = min(s.next+1, len(s.script))
	if reply.failsAtOnce() {
		return reply, nil, nil
	}

	tools := s.api.tools(req.Body)
	var calls []sentCall
	for _, c := range reply.Calls {
		params, ok := tools[c.Name]
		if !ok {
			return reply, nil, fmt.Errorf("reply %d calls %q, which the request does not declare", s.next, c.Name)
		}
		if s.api.mayCall(req.Body, c.Name) {
			s.calls++
			calls = append(calls, sentCall{c, fmt.Sprintf("call_%d", s.calls), params})
		}
	}
	return reply, s.api.events(reply, calls, req.Model), nil
}

// lastText is the newest text that is not empty; a message that holds only tool
// results has none.
func lastText(texts []string) string {
	for _, t := range slices.Backward(texts) {
		if t != "" {
			return t
		}
	}
	return ""
}

// fail answers with the provider's error format. The status is 400 because the
// clients retry a 5xx, and a retry would take the next reply.
func (s *Server) fail(w http.ResponseWriter, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)
	_ = json.NewEncoder(w).Encode(s.api.errorBody(message))
}

// stream sends the events, each flushed as it is written, stopping at the
// reply's hold.
func (s *Server) stream(w http.ResponseWriter, r *http.Request, reply Reply, events []event) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.WriteHeader(http.StatusOK)
	flush := http.NewResponseController(w)
	// A held stream shows the client its headers.
	_ = flush.Flush()
	for i, e := range events {
		if reply.Hold != nil && i == reply.Hold.before(events) {
			s.wait(r, reply.Hold)
		}
		data, _ := json.Marshal(e.data) // Script.check made sure it can be
		if e.name != "" {
			_, _ = fmt.Fprintf(w, "event: %s\n", e.name)
		}
		_, _ = fmt.Fprintf(w, "data: %s\n\n", data)
		if flush.Flush() != nil {
			return
		}
	}
}

// before is the index of the event the hold keeps back. There always is one: a stream ends
// with an event that is neither speech nor a call.
func (h *Hold) before(events []event) int {
	at, n, counts := 0, h.After, func(e event) bool { return e.speech }
	if h.Calls > 0 {
		// A request that may not call a tool is sent no call: stop at its end.
		at, n, counts = len(events)-1, h.Calls, func(e event) bool { return e.call }
	}
	for i, e := range events {
		if n > 0 && counts(e) {
			at, n = i+1, n-1
		}
	}
	return at
}

// wait holds the stream until the test releases it. When the client or the
// server went away instead, it breaks the stream off.
func (s *Server) wait(r *http.Request, h *Hold) {
	close(h.Reached)
	select {
	case <-h.Release:
		return
	case <-s.done:
	case <-r.Context().Done():
	}
	close(h.Abandoned)
	panic(http.ErrAbortHandler)
}

// ─── Reading decoded JSON ────────────────────────────────────────────────────

func object(v any) map[string]any { m, _ := v.(map[string]any); return m }

func list(v any) []any { l, _ := v.([]any); return l }

func str(v any) string { t, _ := v.(string); return t }
