package host

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"runtime/debug"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/voqalize/voqalize-go"
)

// voqalize.Handler owns its socket and always ends it with a code of its own,
// so a server built on it cannot say 1012. This file is that handler again over
// the exported RunSession, with two differences: call.force, and a call that
// fails closes with 1011 where the SDK's says 1000, as the Python demo host
// does. Everything else must stay as the SDK has it; parity_test.go runs the
// same calls against both.

const (
	closeRejected websocket.StatusCode = 4000 // Voqalize: permanent, do not retry
	readLimit                          = 1 << 20
)

// call is one connection, from before its upgrade until its socket is closed.
type call struct {
	counted bool // in its brain's active; guarded by Server.mu

	forced      context.Context // done once Drain gave up waiting
	cancelForce context.CancelFunc

	mu   sync.Mutex
	conn *websocket.Conn // nil until the upgrade is done

	closing sync.Once
}

func newCall() *call {
	c := &call{}
	c.forced, c.cancelForce = context.WithCancel(context.Background())
	return c
}

// force ends the call for a restart: its session sees the socket as gone, and
// the peer is told 1012 without waiting for the brain's hooks. It never blocks.
func (c *call) force() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cancelForce()
	if c.conn != nil {
		go c.close(websocket.StatusServiceRestart, "")
	}
}

// attach gives the call its socket; a call forced during its upgrade is closed
// here, since force had nothing to close.
func (c *call) attach(conn *websocket.Conn) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.conn = conn
	if c.forced.Err() != nil {
		go c.close(websocket.StatusServiceRestart, "")
	}
}

// close closes the socket once; a later caller waits for the first to finish.
// force also ends the session, which then wants to close with 1000, or with 1011
// when it ended New, and either may get here first: the peer must hear 1012 from
// both. A refusal (1008, 4000) stands.
func (c *call) close(code websocket.StatusCode, reason string) {
	c.closing.Do(func() {
		ended := code == websocket.StatusNormalClosure || code == websocket.StatusInternalError
		if ended && c.forced.Err() != nil {
			code = websocket.StatusServiceRestart
		}
		_ = c.conn.Close(code, reason)
	})
}

// serveCall runs one call of b.
func (s *Server) serveCall(b *hosted, w http.ResponseWriter, r *http.Request) {
	sessionID := r.URL.Query().Get("session_id")
	ctx := voqalize.WithSession(r.Context(), sessionID, "")
	c, refusal := s.admit(b)
	if c == nil {
		slog.WarnContext(ctx, "host: call refused", "brain", b.Name, "reason", refusal)
		http.Error(w, refusal, http.StatusServiceUnavailable)
		return
	}
	defer s.remove(b, c)
	defer c.cancelForce()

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

	if sessionID == "" {
		slog.WarnContext(ctx, "host: call without session_id", "brain", b.Name)
		s.settle(b, c)
		c.close(websocket.StatusPolicyViolation, "expected ?session_id=")
		return
	}

	ch := newWSChannel(conn, c.forced)
	defer ch.stop()
	started := time.Now()
	err = voqalize.RunSession(ctx, ch,
		func(fctx context.Context, id voqalize.Identity) (voqalize.Brain, error) {
			ctx = voqalize.WithSession(ctx, sessionID, id.AgentID) // for the lines below
			slog.InfoContext(fctx, "host: call started", "brain", b.Name)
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
		slog.WarnContext(ctx, "host: call rejected", "brain", b.Name, "err", err)
		c.close(closeRejected, "unauthorized")
		return
	}
	attrs := []any{"brain", b.Name, "seconds", time.Since(started).Seconds(), "active", active,
		"restarted", c.forced.Err() != nil}
	if err != nil {
		slog.ErrorContext(ctx, "host: call failed", append(attrs, "err", err)...)
		c.close(websocket.StatusInternalError, "")
		return
	}
	slog.InfoContext(ctx, "host: call ended", attrs...)
	c.close(websocket.StatusNormalClosure, "")
}

// build calls Brain.New. A panic is that call's error. The ctx New gets also
// ends when the call is forced: no hook runs yet, so nothing else would tell it.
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
	context.AfterFunc(c.forced, cancel)
	return b.New(nctx, s.deps, id)
}

// wsChannel is the SDK's own wsChannel (host.go there) plus forced: a
// coder/websocket connection as a voqalize.Channel. A text message reads as
// empty, which the session skips. Reads run on a goroutine of their own, since
// coder/websocket drops a connection whose Read is cancelled, which would lose
// the close code.
type wsChannel struct {
	conn    *websocket.Conn
	forced  context.Context
	msgs    chan wsMessage
	done    chan struct{}
	start   sync.Once
	stopped sync.Once
	readErr error // the last read error, once Recv has returned it
}

type wsMessage struct {
	data []byte
	err  error
}

func newWSChannel(conn *websocket.Conn, forced context.Context) *wsChannel {
	return &wsChannel{conn: conn, forced: forced, msgs: make(chan wsMessage), done: make(chan struct{})}
}

func (c *wsChannel) Send(ctx context.Context, data []byte) error {
	return c.conn.Write(ctx, websocket.MessageBinary, data)
}

func (c *wsChannel) Recv(ctx context.Context) ([]byte, error) {
	if c.readErr != nil {
		return nil, c.readErr
	}
	c.start.Do(func() { go c.readLoop() })
	select {
	case m := <-c.msgs:
		if m.err != nil {
			c.readErr = m.err
		}
		return m.data, m.err
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-c.forced.Done():
		// The session ends as if the peer hung up. Cancelling its ctx instead
		// would abort a Send in flight, and with it the socket before the 1012.
		return nil, net.ErrClosed
	case <-c.done:
		return nil, net.ErrClosed
	}
}

func (c *wsChannel) readLoop() {
	for {
		typ, data, err := c.conn.Read(context.Background())
		if err == nil && typ == websocket.MessageText {
			data = []byte{}
		}
		select {
		case c.msgs <- wsMessage{data: data, err: err}:
		case <-c.done:
			return
		}
		if err != nil {
			return
		}
	}
}

// stop releases the read goroutine once the session is over.
func (c *wsChannel) stop() {
	c.stopped.Do(func() { close(c.done) })
}
