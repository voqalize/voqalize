package scripted

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
)

// Server is one fake model server playing one [Script]. It is safe for
// concurrent requests; they take the replies in the order they arrive.
type Server struct {
	api  api
	http *httptest.Server

	mu       sync.Mutex
	script   Script
	next     int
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
	errorBody(status int, message string) any
	// events is the reply as the stream's events. When the reply has a hold,
	// the first len(r.spoken()) events carry one speech chunk each.
	events(r Reply, calls []Call, tools map[string]map[string]any, model string) []event
}

// event is one server-sent event; name "" sends no event line.
type event struct {
	name string
	data any
}

func newServer(a api, script Script) *Server {
	if _, err := json.Marshal(script); err != nil {
		panic(fmt.Sprintf("scripted: a script JSON cannot hold: %v", err))
	}
	held := map[*Hold]bool{}
	for _, r := range script {
		if r.Hold != nil && held[r.Hold] {
			panic("scripted: one Hold is used by two replies")
		}
		held[r.Hold] = true
	}
	s := &Server{api: a, script: slices.Clone(script)}
	s.http = httptest.NewServer(s)
	return s
}

// URL is the base URL to give the real client.
func (s *Server) URL() string { return s.http.URL }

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

// Close stops the server and ends any stream still open, a held one included.
// Closing it again does nothing.
func (s *Server) Close() {
	s.http.CloseClientConnections()
	s.http.Close()
}

// ServeHTTP answers one model request with the next reply.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	reply, events, err := s.take(r)
	if err != nil {
		s.fail(w, http.StatusBadRequest, err.Error())
		return
	}
	if reply.Error != "" {
		s.fail(w, http.StatusInternalServerError, reply.Error)
		return
	}
	s.stream(w, r, reply, events)
}

// take records the request and picks its reply. An error is a failure of the
// script, already recorded.
func (s *Server) take(r *http.Request) (reply Reply, events []event, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	req := Request{Path: r.URL.Path}
	// Read to the end: only then does net/http watch for the client leaving,
	// which is how a held stream learns of a barge-in.
	raw, bad := io.ReadAll(r.Body)
	if bad == nil {
		bad = json.Unmarshal(raw, &req.Body)
	}
	if bad == nil {
		req.Model, bad = s.api.open(r, req.Body)
	}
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
	if s.next == len(s.script) {
		return reply, nil, fmt.Errorf("no reply is left for %q", said)
	}
	reply = s.script[s.next]
	if !strings.Contains(said, reply.Match) {
		// The reply stays the next one, so it is reported unused too unless a
		// later request takes it.
		return reply, nil, fmt.Errorf("the last user text is %q, but reply %d matches %q", said, s.next+1, reply.Match)
	}
	s.next++
	if reply.Error != "" {
		return reply, nil, nil
	}

	tools := s.api.tools(req.Body)
	var calls []Call
	for _, c := range reply.Calls {
		if _, ok := tools[c.Name]; !ok {
			return reply, nil, fmt.Errorf("reply %d calls %q, which the request does not declare", s.next, c.Name)
		}
		if s.api.mayCall(req.Body, c.Name) {
			calls = append(calls, c)
		}
	}
	return reply, s.api.events(reply, calls, tools, req.Model), nil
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

// fail answers with the provider's error format.
func (s *Server) fail(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	// OpenAI's clients retry a 5xx unless told not to, and a retry would take
	// the next reply.
	w.Header().Set("X-Should-Retry", "false")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(s.api.errorBody(status, message))
}

// stream sends the events, each flushed as it is written, stopping at the
// reply's hold.
func (s *Server) stream(w http.ResponseWriter, r *http.Request, reply Reply, events []event) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.WriteHeader(http.StatusOK)
	flush := http.NewResponseController(w)
	// A held stream shows the client its headers.
	_ = flush.Flush()
	holdAt := -1
	if reply.Hold != nil {
		holdAt = max(0, min(reply.Hold.After, len(reply.spoken())))
	}
	for i, e := range events {
		if i == holdAt && !wait(r, reply.Hold) {
			return
		}
		data, _ := json.Marshal(e.data) // newServer checked the script
		if e.name != "" {
			_, _ = fmt.Fprintf(w, "event: %s\n", e.name)
		}
		_, _ = fmt.Fprintf(w, "data: %s\n\n", data)
		if flush.Flush() != nil {
			return
		}
	}
}

// wait holds the stream; false means it is over.
func wait(r *http.Request, h *Hold) bool {
	close(h.Reached)
	select {
	case <-h.Release:
		return true
	case <-r.Context().Done():
		close(h.Abandoned)
		return false
	}
}

// ─── Reading decoded JSON ────────────────────────────────────────────────────

func object(v any) map[string]any { m, _ := v.(map[string]any); return m }

func list(v any) []any { l, _ := v.([]any); return l }

func str(v any) string { t, _ := v.(string); return t }
