package host

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"github.com/voqalize/voqalize-go"
)

// voqalize.Handler owns its socket and always ends it with a code of its own,
// so a server built on it cannot say 1012. This file is that handler again over
// the exported RunSession, with these differences: call.cut, for a drain and for
// a peer that is gone (keepalive.go); 1011 for a call that fails, where the SDK's
// says 1000, as the Python demo host does; and a limit on session_id. Everything
// else must stay as the SDK has it; parity_test.go runs the same calls against
// both.

const (
	closeRejected websocket.StatusCode = 4000 // Voqalize: permanent, do not retry
	readLimit                          = 1 << 20
	// maxCallerValue bounds a value the caller chose: a longer session_id is
	// refused, and no log line holds more of one.
	maxCallerValue = 256
)

// Why a call was cut. The peer hears 1012 for the first, 1011 for the rest.
var (
	errRestart  = errors.New("host: drain deadline reached")
	errNoPong   = errors.New("host: the peer stopped answering pings")
	errNotTaken = errors.New("host: the peer stopped taking what we send")
)

// call is one connection, from before its upgrade until its socket is closed.
type call struct {
	counted bool // in its brain's active; guarded by Server.mu

	// ended is done once the call is cut, its cause one of the errors above, or
	// over.
	ended  context.Context
	cancel context.CancelCauseFunc

	// gone is done once the peer is seen to have hung up. That is no cut: the
	// session still takes what the peer said before, and ends as it does.
	gone   context.Context
	hangUp context.CancelFunc

	mu   sync.Mutex
	conn *websocket.Conn // nil until the upgrade is done

	closing atomic.Bool
	closed  chan struct{} // the one close is done
}

func newCall() *call {
	c := &call{closed: make(chan struct{})}
	c.ended, c.cancel = context.WithCancelCause(context.Background())
	c.gone, c.hangUp = context.WithCancel(context.Background())
	return c
}

// cut ends the call from our side: its session sees the socket as gone, and the
// peer is told without waiting for the brain's hooks. The first cause stands. It
// never blocks.
func (c *call) cut(cause error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ended.Err() != nil {
		return
	}
	c.cancel(cause)
	if c.conn != nil {
		go c.close(websocket.StatusInternalError, "")
	}
}

// attach gives the call its socket; a call cut during its upgrade is closed
// here, since cut had nothing to close.
func (c *call) attach(conn *websocket.Conn) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.conn = conn
	if c.ended.Err() != nil {
		go c.close(websocket.StatusInternalError, "")
	}
}

// close closes the socket once; a later caller waits for the first to finish.
// cut also ends the session, which then wants to close with 1000, or with 1011
// when it ended New, and either may get here first: the peer must hear the cut's
// code from both. A refusal (1008, 4000) stands.
func (c *call) close(code websocket.StatusCode, reason string) {
	if c.closing.Swap(true) {
		<-c.closed
		return
	}
	defer close(c.closed)
	if code == websocket.StatusNormalClosure || code == websocket.StatusInternalError {
		switch context.Cause(c.ended) {
		case errRestart:
			code = websocket.StatusServiceRestart
		case errNoPong, errNotTaken:
			code = websocket.StatusInternalError
		}
	}
	_ = c.conn.Close(code, reason)
}

// clip is a caller's value as a log line may hold it.
func clip(s string) string {
	if len(s) <= maxCallerValue {
		return s
	}
	return strings.ToValidUTF8(s[:maxCallerValue], "")
}

// serveCall runs one call of b.
func (s *Server) serveCall(b *hosted, w http.ResponseWriter, r *http.Request) {
	sessionID := r.URL.Query().Get("session_id")
	ctx := voqalize.WithSession(r.Context(), clip(sessionID), "")
	c, refusal := s.admit(b)
	if c == nil {
		slog.WarnContext(ctx, "host: call refused", "brain", b.Name, "reason", refusal)
		http.Error(w, refusal, http.StatusServiceUnavailable)
		return
	}
	defer s.remove(b, c)
	defer c.cancel(nil)

	// Any Origin, as the SDK: the caller is a server, the token is the check.
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return // Accept has answered the request
	}
	conn.SetReadLimit(readLimit)
	c.attach(conn)
	// New and the hooks recover on their own; this is for what is left, and it
	// is what guarantees the socket is closed however this returns.
	defer func() {
		if p := recover(); p != nil {
			slog.ErrorContext(ctx, "host: call panicked", "brain", b.Name,
				"panic", fmt.Sprint(p), "stack", string(debug.Stack()))
		}
		s.settle(b, c)
		c.close(websocket.StatusInternalError, "")
	}()

	if sessionID == "" || len(sessionID) > maxCallerValue {
		reason := "expected ?session_id="
		if sessionID != "" {
			reason = "session_id is too long"
		}
		slog.WarnContext(ctx, "host: call refused", "brain", b.Name, "reason", reason, "bytes", len(sessionID))
		s.settle(b, c)
		c.close(websocket.StatusPolicyViolation, reason)
		return
	}

	ch := newWSChannel(conn, c.ended, func(cause error) {
		s.settle(b, c) // now, not once the brain has noticed
		c.cut(cause)
	}, func() {
		s.settle(b, c) // the same
		c.hangUp()
	})
	defer ch.stop()
	started := time.Now()
	// The hooks' ctxs come from the one RunSession is given, before the token is
	// checked. So that one carries info, which is filled in after the check and
	// before New, the first to see it.
	info := &CallInfo{}
	err = voqalize.RunSession(context.WithValue(ctx, callInfoKey{}, info), ch,
		func(fctx context.Context, id voqalize.Identity) (voqalize.Brain, error) {
			ctx = voqalize.WithSession(ctx, sessionID, id.AgentID) // for the lines below
			slog.InfoContext(fctx, "host: call started", "brain", b.Name)
			ch.begin() // the token is good: from here on the peer is answered
			*info = CallInfo{SessionID: sessionID, AgentID: id.AgentID,
				OrganizationID: organizationOf(r.Header.Get("Authorization"))}
			return s.build(fctx, b, c, id)
		},
		voqalize.RunOptions{
			SessionID:       sessionID,
			Token:           r.Header.Get("Authorization"),
			ExpectAgent:     b.agents,
			PublicKeys:      s.cfg.PublicKeys,
			AllowUnverified: s.cfg.AllowUnverified,
		})
	active := s.settle(b, c)
	if errors.Is(err, voqalize.ErrSessionRejected) {
		slog.WarnContext(ctx, "host: call rejected", "brain", b.Name, "err", clip(err.Error()))
		c.close(closeRejected, "unauthorized")
		return
	}
	attrs := []any{"brain", b.Name, "seconds", time.Since(started).Seconds(), "active", active,
		"restarted", context.Cause(c.ended) == errRestart}
	if cause := context.Cause(c.ended); cause == errNoPong || cause == errNotTaken {
		err = cause // to the session it is a hang-up
	} else if cause == nil && c.gone.Err() != nil && errors.Is(err, context.Canceled) {
		err = nil // New gave up because the peer had: a hang-up, not a failure
	}
	if errors.Is(ch.readErr, websocket.ErrMessageTooBig) {
		slog.WarnContext(ctx, "host: message too big", "brain", b.Name, "limit", readLimit)
	}
	if err != nil {
		slog.ErrorContext(ctx, "host: call failed", append(attrs, "err", err)...)
		c.close(websocket.StatusInternalError, "")
		return
	}
	slog.InfoContext(ctx, "host: call ended", attrs...)
	c.close(websocket.StatusNormalClosure, "")
}

// build calls Brain.New. A panic is that call's error. The ctx New gets also
// ends when the call is cut, or the peer hangs up while New runs: no hook runs
// yet, so nothing else would tell it.
func (s *Server) build(ctx context.Context, b *hosted, c *call, id voqalize.Identity) (brain voqalize.Brain, err error) {
	defer func() {
		if p := recover(); p != nil {
			slog.ErrorContext(ctx, "host: New panicked", "brain", b.Name,
				"panic", fmt.Sprint(p), "stack", string(debug.Stack()))
			brain, err = nil, fmt.Errorf("host: brain %q: New panicked: %v", b.Name, p)
		}
	}()
	// Not cancelled when New returns: a brain may keep this ctx for the call.
	// It ends with the request's, which is when serveCall returns.
	nctx, cancel := context.WithCancel(ctx)
	context.AfterFunc(c.ended, cancel)
	// Once New is done a hang-up is the session's to handle: OnSessionEnd is
	// still to come, and may need this ctx.
	defer context.AfterFunc(c.gone, cancel)()
	return b.New(nctx, s.deps, id)
}
