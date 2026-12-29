package host

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/coder/websocket"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/wire"
)

// These run on synctest's clock, over in-memory connections: a write there
// blocks until the other end reads, so a peer that does not read is stuck from
// the first byte. A goroutine left behind fails the test.

type memListener struct {
	conns  chan net.Conn
	closed chan struct{}
	once   sync.Once
}

func (l *memListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.conns:
		return c, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}
func (l *memListener) Close() error   { l.once.Do(func() { close(l.closed) }); return nil }
func (l *memListener) Addr() net.Addr { return &net.TCPAddr{} }

// bufferedConn's writes do not wait for the other end, as on a real socket. On a
// bare net.Pipe two ends that ping each other at the same moment block forever.
type bufferedConn struct {
	net.Conn
	out    chan []byte
	closed chan struct{}
	once   sync.Once
}

func buffered(t *testing.T, conn net.Conn) *bufferedConn {
	c := &bufferedConn{Conn: conn, out: make(chan []byte, 1000), closed: make(chan struct{})}
	t.Cleanup(func() { _ = c.Close() })
	go func() {
		defer conn.Close()
		for {
			select {
			case b := <-c.out:
				if _, err := conn.Write(b); err != nil {
					return
				}
				continue
			default:
			}
			select {
			case b := <-c.out:
				if _, err := conn.Write(b); err != nil {
					return
				}
			case <-c.closed:
				return
			}
		}
	}()
	return c
}

func (c *bufferedConn) Write(b []byte) (int, error) {
	select {
	case c.out <- bytes.Clone(b):
		return len(b), nil
	case <-c.closed:
		return 0, net.ErrClosed
	}
}
func (c *bufferedConn) Close() error { c.once.Do(func() { close(c.closed) }); return nil }

// bubble runs test against a Server of one brain on a fake clock.
func bubble(t *testing.T, b Brain, test func(t *testing.T, s *Server, connect func() net.Conn)) {
	t.Helper()
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		b.Name = "b"
		s, err := New(Config{AllowUnverified: true}, b)
		if err != nil {
			t.Fatal(err)
		}
		ln := &memListener{conns: make(chan net.Conn), closed: make(chan struct{})}
		done := make(chan error, 1)
		go func() { done <- s.Serve(ln) }()
		var conns []net.Conn
		defer func() {
			_ = s.Drain(cancelled())
			for _, c := range conns {
				_ = c.Close()
			}
			_ = s.Close()
			if err := <-done; err != nil {
				t.Error(err)
			}
			time.Sleep(time.Hour) // what still sleeps may finish; what is blocked is a leak
		}()
		test(t, s, func() net.Conn {
			ours, theirs := net.Pipe()
			ln.conns <- theirs
			conns = append(conns, ours)
			return ours
		})
	})
}

// peer is Voqalize on a connection of bubble's: it reads all the time, so it
// answers pings, and it pings every 5 s and wants its pong within 10, as the
// voice runtime does.
type peer struct {
	*client
	frames chan wire.Frame // closed with the socket
	ended  chan struct{}
	err    error // how it ended
}

func newPeer(t *testing.T, conn net.Conn) *peer {
	t.Helper()
	conn = buffered(t, conn)
	ws, _, err := websocket.Dial(context.Background(), "ws://b/b?session_id=s", &websocket.DialOptions{
		HTTPClient: &http.Client{Transport: &http.Transport{
			DialContext: func(context.Context, string, string) (net.Conn, error) { return conn, nil }}},
	})
	if err != nil {
		t.Fatal(err)
	}
	p := &peer{client: &client{t, ws}, frames: make(chan wire.Frame, 10000), ended: make(chan struct{})}
	go func() {
		defer close(p.ended)
		defer close(p.frames)
		for {
			_, data, err := ws.Read(context.Background())
			if err != nil {
				p.err = err
				return
			}
			f, err := wire.WireSerializer{}.DeserializeMessage(data)
			if err != nil {
				t.Error(err)
			}
			p.frames <- f
		}
	}()
	go func() {
		tick := time.NewTicker(5 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-tick.C:
			case <-p.ended:
				return
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			err := ws.Ping(ctx)
			cancel()
			select {
			case <-p.ended:
				return
			default:
			}
			if err != nil {
				t.Errorf("the server did not answer our ping: %v", err)
				return
			}
		}
	}()
	p.send(&wire.SessionStartFrame{SessionID: "s", TurnID: 1, WireVersion: wire.WireVersion})
	return p
}

func (p *peer) hear(text string) {
	p.t.Helper()
	for f := range p.frames {
		if c, ok := f.(*wire.SpeechChunkFrame); ok && strings.Contains(c.Text, text) {
			return
		}
	}
	p.t.Fatalf("closed (%v) before it said %q", p.err, text)
}

func (p *peer) end() {
	p.t.Helper()
	p.send(&wire.EndFrame{})
	<-p.ended
	if websocket.CloseStatus(p.err) != 1000 {
		p.t.Fatalf("ended with %v", p.err)
	}
}

func TestLiveCallsAreNotCut(t *testing.T) {
	t.Parallel()
	const long = 30 * time.Minute
	slow := func(ctx context.Context, _ *Deps, _ voqalize.Identity) (voqalize.Brain, error) {
		time.Sleep(long)
		return hello(ctx, nil, voqalize.Identity{})
	}
	turn := func(f func(ctx context.Context, out voqalize.Speaker) error) func(context.Context, *Deps, voqalize.Identity) (voqalize.Brain, error) {
		return always(&fnBrain{greet: "hi there", onMessage: func(ctx context.Context, _ *voqalize.Session, _ voqalize.UserMessage, out voqalize.Speaker) error {
			return f(ctx, out)
		}})
	}
	for _, tc := range []struct {
		name  string
		quiet time.Duration
		new   func(context.Context, *Deps, voqalize.Identity) (voqalize.Brain, error)
	}{
		{"a long quiet call", 3 * time.Hour, hello},
		{"a slow New", 0, slow},
		{"a slow turn", 0, turn(func(_ context.Context, out voqalize.Speaker) error {
			time.Sleep(long)
			return say(out, "echo: x")
		})},
		{"a busy turn", 0, turn(func(_ context.Context, out voqalize.Speaker) error {
			if _, err := out.Start(); err != nil {
				return err
			}
			for range int(long / time.Second) {
				if err := out.Chunk("more"); err != nil {
					return err
				}
				time.Sleep(time.Second)
			}
			_ = out.Chunk("echo: x")
			return out.End()
		})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bubble(t, Brain{New: tc.new, MaxCalls: 1}, func(t *testing.T, s *Server, connect func() net.Conn) {
				p := newPeer(t, connect())
				p.hear("hi there")
				time.Sleep(tc.quiet)
				p.send(&wire.UserMessageFrame{TurnID: 2, Text: "x"})
				p.hear("echo: x")
				p.end()
			})
		})
	}
}

// More messages than are read ahead, while New runs: our pings' pongs lie behind
// them, and that is not the peer's fault.
func TestTalkativePeerDuringNewIsNotCut(t *testing.T) {
	bubble(t, Brain{New: func(context.Context, *Deps, voqalize.Identity) (voqalize.Brain, error) {
		time.Sleep(5 * time.Minute)
		return &fnBrain{greet: "hi there"}, nil
	}}, func(t *testing.T, s *Server, connect func() net.Conn) {
		c := pipeDial(t, connect(), "s")
		go c.discard()
		c.send(&wire.SessionStartFrame{SessionID: "s", TurnID: 1, WireVersion: wire.WireVersion})
		for range readAhead + 5 {
			_, _ = c.conn.Write([]byte{0x81, 0x80, 0, 0, 0, 0}) // an empty text message
		}
		time.Sleep(4 * time.Minute)
		if n := s.Active()["b"]; n != 1 {
			t.Fatal("the call was cut")
		}
	})
}

// pipeDial is rawDial on a connection of bubble's.
func pipeDial(t *testing.T, conn net.Conn, sessionID string) *rawClient {
	t.Helper()
	conn = buffered(t, conn)
	_, err := io.WriteString(conn, "GET /b?session_id="+sessionID+" HTTP/1.1\r\nHost: x\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n"+
		"Sec-WebSocket-Version: 13\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\n\r\n")
	if err != nil {
		t.Fatal(err)
	}
	r := bufio.NewReader(conn)
	resp, err := http.ReadResponse(r, nil)
	if err != nil || resp.StatusCode != 101 {
		t.Fatalf("upgrade: %v %v", resp, err)
	}
	return &rawClient{t, conn, r}
}

func (c *rawClient) discard() { _, _ = io.Copy(io.Discard, c.r) }

// It reads, and says nothing: 20 s to the first ping, 20 s for the pong. Its
// place is free at that moment, though the hook has yet to notice.
func TestSilentPeerIsDropped(t *testing.T) {
	var cut chan time.Time // made in the bubble
	b := &fnBrain{onMessage: func(ctx context.Context, _ *voqalize.Session, _ voqalize.UserMessage, _ voqalize.Speaker) error {
		<-ctx.Done()
		cut <- time.Now()
		return ctx.Err()
	}}
	bubble(t, Brain{New: always(b), MaxCalls: 1}, func(t *testing.T, s *Server, connect func() net.Conn) {
		cut = make(chan time.Time, 1)
		begun := time.Now()
		c := pipeDial(t, connect(), "s")
		c.send(&wire.SessionStartFrame{SessionID: "s", TurnID: 1, WireVersion: wire.WireVersion})
		c.send(&wire.UserMessageFrame{TurnID: 2, Text: "x"})
		code := make(chan int, 1)
		go func() { code <- c.closeCode() }()
		time.Sleep(pingEvery + pongWithin - time.Millisecond)
		synctest.Wait()
		if n := s.Active()["b"]; n != 1 {
			t.Fatal("dropped too soon")
		}
		time.Sleep(2 * time.Millisecond)
		synctest.Wait()
		if n := s.Active()["b"]; n != 0 {
			t.Fatal("its place is not free")
		}
		if got := <-code; got != 1011 {
			t.Errorf("closed with %d", got)
		}
		if took := (<-cut).Sub(begun); took > pingEvery+pongWithin+time.Second {
			t.Errorf("the hook's ctx ended after %v", took)
		}
		// All that is left is the close handshake, which it does not answer.
		if err := s.Drain(context.Background()); err != nil {
			t.Fatal(err)
		}
		if took := time.Since(begun); took > time.Minute {
			t.Errorf("a drain waited %v for it", took)
		}
	})
}

// Its place is free though the brain ignores its ctx, and New may be what runs.
func TestDeadPeerFreesItsPlaceAtOnce(t *testing.T) {
	bubble(t, Brain{MaxCalls: 1, New: func(ctx context.Context, d *Deps, id voqalize.Identity) (voqalize.Brain, error) {
		time.Sleep(10 * time.Minute)
		return hello(ctx, d, id)
	}}, func(t *testing.T, s *Server, connect func() net.Conn) {
		go pipeDial(t, connect(), "s").discard()
		time.Sleep(pingEvery + pongWithin + time.Millisecond)
		synctest.Wait()
		if n := s.Active()["b"]; n != 0 {
			t.Fatal("its place is not free")
		}
		pipeDial(t, connect(), "s") // and is there to take
	})
}

// The reader and the pinger are released with the call: bubble fails on a
// goroutine left behind. The peer is still sending, so the reader has a message
// in hand that no session will take.
func TestPeerGoneDuringASlowNewLeavesNothing(t *testing.T) {
	bubble(t, Brain{New: func(context.Context, *Deps, voqalize.Identity) (voqalize.Brain, error) {
		time.Sleep(time.Second)
		return nil, errors.New("no")
	}}, func(t *testing.T, s *Server, connect func() net.Conn) {
		c := pipeDial(t, connect(), "s")
		go c.discard()
		for range readAhead + 5 {
			_, _ = c.conn.Write([]byte{0x81, 0x80, 0, 0, 0, 0})
		}
		if err := s.Drain(context.Background()); err != nil {
			t.Fatal(err)
		}
	})
}

// It does not read: what we say is stuck for 10 s.
func TestStuckPeerIsDropped(t *testing.T) {
	bubble(t, Brain{New: hello, MaxCalls: 1}, func(t *testing.T, s *Server, connect func() net.Conn) {
		id := newID("stuck")
		c := pipeDial(t, connect(), id)
		c.send(&wire.SessionStartFrame{SessionID: "s", TurnID: 1, WireVersion: wire.WireVersion}) // it greets
		time.Sleep(writeWithin - time.Millisecond)
		synctest.Wait()
		if n := s.Active()["b"]; n != 1 {
			t.Fatal("dropped too soon")
		}
		time.Sleep(2 * time.Millisecond)
		synctest.Wait()
		if n := s.Active()["b"]; n != 0 {
			t.Fatal("its place is not free")
		}
		if err := s.Drain(context.Background()); err != nil {
			t.Fatal(err)
		}
		l := logs.find(t, id, "host: call failed")
		if len(l) != 1 || l[0].Fields["err"] != errNotTaken.Error() {
			t.Errorf("logged as %+v", l)
		}
	})
}

// It pings but does not read. Our pong is stuck behind what we say, and the
// library gives a pong 5 s.
func TestPeerThatPingsButDoesNotReadIsDropped(t *testing.T) {
	bubble(t, Brain{New: hello, MaxCalls: 1}, func(t *testing.T, s *Server, connect func() net.Conn) {
		c := pipeDial(t, connect(), "s")
		c.send(&wire.SessionStartFrame{SessionID: "s", TurnID: 1, WireVersion: wire.WireVersion})
		synctest.Wait()
		if _, err := c.conn.Write([]byte{0x89, 0x80, 0, 0, 0, 0}); err != nil {
			t.Fatal(err)
		}
		time.Sleep(5*time.Second + time.Millisecond)
		synctest.Wait()
		if n := s.Active()["b"]; n != 0 {
			t.Fatal("its place is not free")
		}
		if err := s.Drain(context.Background()); err != nil {
			t.Fatal(err)
		}
	})
}

// A write that takes 9 s, with our own ping due in the middle, is slow, not
// stuck.
func TestSlowReaderIsNotCut(t *testing.T) {
	b := &fnBrain{onMessage: func(_ context.Context, _ *voqalize.Session, m voqalize.UserMessage, out voqalize.Speaker) error {
		return say(out, "echo: "+m.Text)
	}}
	bubble(t, Brain{New: always(b)}, func(t *testing.T, s *Server, connect func() net.Conn) {
		c := pipeDial(t, connect(), "s")
		c.send(&wire.SessionStartFrame{SessionID: "s", TurnID: 1, WireVersion: wire.WireVersion})
		time.Sleep(pingEvery - 2*time.Second)
		c.send(&wire.UserMessageFrame{TurnID: 2, Text: "x"})
		time.Sleep(9 * time.Second)
		go c.discard()
		time.Sleep(10 * time.Second)
		if n := s.Active()["b"]; n != 1 {
			t.Fatal("the call was cut")
		}
	})
}

// Plain HTTP: a header, a body and an idle connection each have their limit, and
// a route may take longer than any of them.
func TestPlainHTTPLimits(t *testing.T) {
	routes := func(mux *http.ServeMux, _ *Deps) {
		mux.HandleFunc("POST /slow", func(w http.ResponseWriter, r *http.Request) {
			if _, err := io.ReadAll(r.Body); err != nil {
				http.Error(w, "no body", http.StatusRequestTimeout)
				return
			}
			select {
			case <-time.After(10 * time.Minute):
				_, _ = io.WriteString(w, "done")
			case <-r.Context().Done():
			}
		})
	}
	for _, tc := range []struct {
		name, sent, answer string
		limit              time.Duration
	}{
		{"nothing sent", "", "", headerTimeout},
		{"half a header", "GET /_healthz HTTP/1.1\r\nHost: x\r\nX-A: ", "", headerTimeout},
		{"half a body", "POST /slow HTTP/1.1\r\nHost: x\r\nContent-Length: 9\r\n\r\nx", "no body", requestTimeout},
		{"idle", "GET /_healthz HTTP/1.1\r\nHost: x\r\n\r\n", `"ok":true`, idleTimeout},
		{"slow route", "POST /slow HTTP/1.1\r\nHost: x\r\nContent-Length: 1\r\n\r\nx", "done", 10*time.Minute + idleTimeout},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bubble(t, Brain{New: hello, Routes: routes}, func(t *testing.T, _ *Server, connect func() net.Conn) {
				conn := connect()
				begun := time.Now()
				if _, err := io.WriteString(conn, tc.sent); err != nil {
					t.Fatal(err)
				}
				got, err := io.ReadAll(conn)
				if err != nil {
					t.Fatal(err)
				}
				// The server's own lingering close adds half a second at most.
				if took := time.Since(begun); took < tc.limit || took > tc.limit+time.Second {
					t.Errorf("closed after %v, want %v", took, tc.limit)
				}
				if !strings.Contains(string(got), tc.answer) {
					t.Errorf("answered %q", got)
				}
			})
		})
	}
}
