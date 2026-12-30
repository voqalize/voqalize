package host

import (
	"context"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
)

// A peer that is gone without a word would hold its place under MaxCalls, and a
// drain, until TCP gives up. These are uvicorn's limits, which the Python host
// runs with, and one more for a peer that has stopped reading.
//
// The library adds its own: a pong or ping of ours that cannot be written in 5 s
// fails. So a peer that pings us while it does not read is dropped after 5 s.
const (
	pingEvery   = 20 * time.Second
	pongWithin  = 20 * time.Second
	writeWithin = 10 * time.Second
)

// readAhead is how many messages wait for a session that is not reading yet, as
// Python's websockets has it. Beyond it the peer waits.
const readAhead = 16

// wsChannel is a coder/websocket connection as a voqalize.Channel: the SDK's own
// (host.go there), plus ended and the dead-peer limits. A text message reads as
// empty, which the session skips. Reads run on a goroutine of their own, since
// coder/websocket drops a connection whose Read is cancelled, which would lose
// the close code. That goroutine also answers the peer's pings and hears its
// pongs, so it must run even while Brain.New does.
type wsChannel struct {
	conn    *websocket.Conn
	ended   context.Context
	dead    func(cause error) // the peer is gone; may be called more than once
	hungUp  func()            // no more can be read
	msgs    chan wsMessage
	done    chan struct{}
	start   sync.Once
	stopped sync.Once
	full    atomic.Bool // the reader waits for the session, not for the peer
	readErr error       // the last read error, once Recv has returned it
}

type wsMessage struct {
	data []byte
	err  error
}

func newWSChannel(conn *websocket.Conn, ended context.Context, dead func(error), hungUp func()) *wsChannel {
	return &wsChannel{conn: conn, ended: ended, dead: dead, hungUp: hungUp, msgs: make(chan wsMessage, readAhead), done: make(chan struct{})}
}

// begin starts reading and pinging.
func (c *wsChannel) begin() {
	c.start.Do(func() {
		go c.readLoop()
		go c.keepAlive()
	})
}

// stop releases both goroutines once the session is over.
func (c *wsChannel) stop() {
	c.stopped.Do(func() { close(c.done) })
}

func (c *wsChannel) Send(ctx context.Context, data []byte) error {
	wctx, cancel := context.WithTimeout(ctx, writeWithin)
	defer cancel()
	err := c.conn.Write(wctx, websocket.MessageBinary, data)
	if err != nil && ctx.Err() == nil && wctx.Err() != nil {
		c.dead(errNotTaken)
	}
	return err
}

func (c *wsChannel) Recv(ctx context.Context) ([]byte, error) {
	if c.readErr != nil {
		return nil, c.readErr
	}
	c.begin()
	select {
	case m := <-c.msgs:
		if m.err != nil {
			c.readErr = m.err
		}
		return m.data, m.err
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-c.ended.Done():
		// The session ends as if the peer hung up. Cancelling its ctx instead
		// would abort a Send in flight, and with it the socket before its close.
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
		if errors.Is(err, context.DeadlineExceeded) {
			c.dead(errNotTaken) // the only deadline here: a pong it does not take
		}
		if err != nil {
			c.hungUp() // before the send below, which waits for the session
		}
		c.full.Store(true)
		select {
		case c.msgs <- wsMessage{data: data, err: err}:
		case <-c.done:
			return
		}
		c.full.Store(false)
		if err != nil {
			return
		}
	}
}

// keepAlive pings the peer until the session is over or the peer is gone.
func (c *wsChannel) keepAlive() {
	tick := time.NewTicker(pingEvery)
	defer tick.Stop()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	context.AfterFunc(c.ended, cancel)
	for {
		select {
		case <-tick.C:
		case <-c.done:
			return
		case <-ctx.Done():
			return
		}
		pctx, stop := context.WithTimeout(ctx, pongWithin)
		err := c.conn.Ping(pctx)
		late := pctx.Err() != nil && ctx.Err() == nil
		stop()
		switch {
		case err == nil:
		case errors.Is(err, net.ErrClosed):
			return
		case late && !c.full.Load():
			c.dead(errNoPong)
			return
		}
		// Else the ping never got out, behind a write that has its own limit, or
		// the pong lies behind messages the session has yet to take.
	}
}
