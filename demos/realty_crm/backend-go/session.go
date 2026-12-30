package realtycrm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/voqalize/voqalize/go/brainkit/host"
	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// The app holds no Voqalize key. It POSTs to /realty_crm/session, which asks Voqalize for
// one session with a key that stays here, and it connects with the answer. This is what
// the backend of a real app would do.
//
// Anyone who finds the URL can start a session, as on a demo's web page, so a caller gets
// only a few in a minute.
const (
	sessionPath = "/realty_crm/session"
	perCaller   = 6 // a call, a few retries and a redial
	window      = time.Minute
	// connectTimeout is for the whole request to Voqalize.
	connectTimeout = 20 * time.Second
)

// routes serves the session route and, because an app may read them, the answers Python's
// server gives to anything else below this demo's path.
func routes(mux *http.ServeMux, _ *host.Deps) {
	limit := &callerLimit{seen: map[string][]time.Time{}}
	mux.HandleFunc("/realty_crm", notFound)
	mux.HandleFunc("/realty_crm/", func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == sessionPath && r.Method == http.MethodPost:
			startSession(w, r, limit)
		case r.URL.Path == sessionPath:
			w.Header().Set("Allow", http.MethodPost)
			answer(w, http.StatusMethodNotAllowed, []byte(`{"detail":"Method Not Allowed"}`))
		case strings.TrimRight(r.URL.Path, "/") == sessionPath:
			// To http also when the app came by https: the proxy in front does not say
			// (suspected bug, kept from Python).
			to := url.URL{Scheme: "http", Host: r.Host, Path: sessionPath, RawQuery: r.URL.RawQuery}
			w.Header().Set("Location", to.String())
			w.WriteHeader(http.StatusTemporaryRedirect)
		default:
			notFound(w, r)
		}
	})
}

func notFound(w http.ResponseWriter, _ *http.Request) {
	answer(w, http.StatusNotFound, []byte(`{"detail":"Not Found"}`))
}

// answer sends a JSON body.
func answer(w http.ResponseWriter, status int, body []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

// broken is the answer where Python's route raises: a configuration, or an answer of
// Voqalize's, that nobody expects.
func broken(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusInternalServerError)
	_, _ = io.WriteString(w, "Internal Server Error")
}

// startSession answers with what Voqalize's sessions.connect does, as it came.
func startSession(w http.ResponseWriter, r *http.Request, limit *callerLimit) {
	ctx := r.Context()
	cfg, err := readMint(os.Getenv("REALTY_CRM_MINT"))
	switch {
	case errors.Is(err, errMintShape):
		slog.ErrorContext(ctx, "realty_crm: "+err.Error())
		broken(w)
		return
	case err != nil:
		if !errors.Is(err, errNoMint) {
			slog.ErrorContext(ctx, "realty_crm: "+err.Error())
		}
		answer(w, http.StatusServiceUnavailable, []byte(`{"error":"not_configured"}`))
		return
	case !limit.admit(callerOf(r), time.Now()):
		w.Header().Set("Retry-After", "60")
		answer(w, http.StatusTooManyRequests, []byte(`{"error":"rate_limited"}`))
		return
	}

	status, body, err := cfg.connect(ctx)
	if err != nil {
		slog.WarnContext(ctx, "realty_crm: sessions.connect unreachable", "err", err)
		answer(w, http.StatusBadGateway, []byte(`{"error":"upstream_unreachable"}`))
		return
	}
	var compact bytes.Buffer
	if json.Compact(&compact, body) != nil {
		// With Voqalize's own status, so with a 200 too (suspected bug, kept from Python).
		compact.Reset()
		compact.WriteString(`{"error":"upstream_not_json"}`)
	}
	if status != http.StatusOK {
		slog.WarnContext(ctx, "realty_crm: sessions.connect refused", "status", status)
		answer(w, status, compact.Bytes())
		return
	}
	var session record
	if session.UnmarshalJSON(compact.Bytes()) != nil {
		slog.ErrorContext(ctx, "realty_crm: sessions.connect answered with no object")
		broken(w)
		return
	}
	slog.InfoContext(ctx, "realty_crm: session started", "session_id", session.text("session_id"))
	answer(w, status, compact.Bytes())
}

// mint is how to ask Voqalize for a session: the environment's REALTY_CRM_MINT.
type mint struct {
	key, agentID, connectURL string
	origin                   string // one on a publishable key's list; "" for a secret key
}

var (
	errNoMint    = errors.New("REALTY_CRM_MINT is not set") // so in every environment without the app
	errMintShape = errors.New("REALTY_CRM_MINT is not an object with a text for an origin")
)

// readMint reads the configuration. Its errors never quote it: it holds the key.
func readMint(raw string) (mint, error) {
	if raw = kit.Strip(raw); raw == "" {
		return mint{}, errNoMint
	}
	v, err := kit.ParseJSON([]byte(raw))
	if err != nil {
		return mint{}, errors.New("REALTY_CRM_MINT is not JSON")
	}
	object, ok := v.(*kit.Dict)
	if !ok {
		return mint{}, errMintShape
	}
	text := func(field string) string {
		v, _ := object.Get(field)
		s, _ := v.(string)
		return s
	}
	cfg := mint{key: text("key"), agentID: text("agent_id"), connectURL: text("connect_url"), origin: text("origin")}
	if cfg.key == "" || cfg.agentID == "" || cfg.connectURL == "" {
		return mint{}, errors.New("REALTY_CRM_MINT needs key, agent_id and connect_url")
	}
	if origin, _ := object.Get("origin"); cfg.origin == "" && kit.Truthy(origin) {
		return mint{}, errMintShape
	}
	return cfg, nil
}

// voqalizeAPI asks for sessions. It takes a redirect for the answer, and does not carry the
// key to another address.
var voqalizeAPI = &http.Client{
	Timeout:       connectTimeout,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// connect asks for one session. Its error does not quote the request.
func (m mint) connect(ctx context.Context) (status int, body []byte, err error) {
	body, err = json.Marshal(map[string]string{"agent_id": m.agentID})
	if err != nil {
		return 0, nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.connectURL, bytes.NewReader(body))
	if err != nil {
		return 0, nil, errors.New("connect_url is not a URL")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+m.key)
	if m.origin != "" {
		req.Header.Set("Origin", m.origin)
	}
	resp, err := voqalizeAPI.Do(req)
	if err != nil {
		if failed, ok := errors.AsType[*url.Error](err); ok {
			err = failed.Err // without the URL
		}
		return 0, nil, err
	}
	defer resp.Body.Close()
	body, err = io.ReadAll(resp.Body)
	return resp.StatusCode, body, err
}

// callerOf is the caller's address: the last hop in X-Forwarded-For, which the node's own
// proxy adds (the ones before it are the client's to write), or else the peer's.
func callerOf(r *http.Request) string {
	hops := split(r.Header.Get("X-Forwarded-For"))
	if len(hops) > 0 {
		return hops[len(hops)-1]
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// callerLimit admits a caller perCaller times in any window.
type callerLimit struct {
	mu   sync.Mutex
	seen map[string][]time.Time // when each caller was admitted, in the last window
}

func (l *callerLimit) admit(caller string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	old := func(at time.Time) bool { return now.Sub(at) >= window }
	// Forget who has not been back, or the map only grows.
	maps.DeleteFunc(l.seen, func(_ string, times []time.Time) bool { return old(times[len(times)-1]) })
	times := l.seen[caller]
	for len(times) > 0 && old(times[0]) {
		times = times[1:]
	}
	if len(times) >= perCaller {
		l.seen[caller] = times
		return false
	}
	l.seen[caller] = append(times, now)
	return true
}
