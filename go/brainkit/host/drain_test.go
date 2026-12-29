package host

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/wire"
)

const restart = `1012 ""`

func cancelled() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}

func TestDrainWaitsForLiveCalls(t *testing.T) {
	t.Parallel()
	s := serve(t, Config{}, Brain{Name: "b", New: hello})
	c := start(t, s.ws("/b"), "d1", "")
	done := drain(context.Background(), s.Server)
	awaitDraining(t, s.Server)

	if _, h := getHealth(t, s.http); *h.OK || !*h.Draining || h.Active["b"] != 1 {
		t.Fatalf("health %+v", h)
	}
	if _, status, _ := tryDial(s.ws("/b?session_id=d2"), ""); status != 503 {
		t.Fatalf("a new call got %d", status)
	}
	c.send(&wire.UserMessageFrame{TurnID: 2, Text: "ping"})
	c.until("echo: ping")
	select {
	case err := <-done:
		t.Fatalf("Drain returned %v with a call live", err)
	default:
	}
	c.send(&wire.EndFrame{})
	c.wantClose(`1000 ""`)
	if err := await(t, done, "Drain"); err != nil {
		t.Fatal(err)
	}
	// Nothing left: nil even on a ctx that is over, and as often as asked.
	if err := s.Drain(cancelled()); err != nil {
		t.Fatal(err)
	}
}

// Both waiters of a drain hear the end of it.
func TestDrainTwice(t *testing.T) {
	t.Parallel()
	s := serve(t, Config{}, Brain{Name: "b", New: hello})
	c := start(t, s.ws("/b"), "twice", "")
	first := drain(context.Background(), s.Server)
	awaitDraining(t, s.Server)
	go c.closed() // answers the close
	if err := s.Drain(cancelled()); !errors.Is(err, context.Canceled) {
		t.Fatalf("second Drain: %v", err)
	}
	if err := await(t, first, "the first Drain"); err != nil {
		t.Fatal(err)
	}
}

// A forced close says 1012 at once, cancels the hook, and lets OnSessionEnd
// finish before Drain returns.
func TestDrainDeadlineCloses1012(t *testing.T) {
	t.Parallel()
	inHook, inEnd, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var ended atomic.Bool
	b := &fnBrain{
		greet: "hi there",
		onMessage: func(ctx context.Context, _ *voqalize.Session, _ voqalize.UserMessage, _ voqalize.Speaker) error {
			close(inHook)
			<-ctx.Done()
			return ctx.Err()
		},
		onEnd: func(context.Context) error {
			close(inEnd)
			<-release
			ended.Store(true)
			return nil
		},
	}
	s := serve(t, Config{CloseGrace: failsafe}, Brain{Name: "b", New: always(b)})
	id := newID("force")
	c := start(t, s.ws("/b"), id, "")
	c.send(&wire.UserMessageFrame{TurnID: 2, Text: "x"})
	await(t, inHook, "the hook")

	ctx, cancel := context.WithCancel(context.Background())
	done := drain(ctx, s.Server)
	awaitDraining(t, s.Server)
	cancel()
	c.wantClose(restart)
	await(t, inEnd, "OnSessionEnd")
	select {
	case <-done:
		t.Fatal("Drain returned while OnSessionEnd ran")
	default:
	}
	close(release)
	if err := await(t, done, "Drain"); !errors.Is(err, context.Canceled) {
		t.Fatalf("Drain: %v", err)
	}
	if !ended.Load() {
		t.Fatal("OnSessionEnd did not finish")
	}
	if l := logs.find(t, id, "host: call ended"); len(l) != 1 || l[0].Fields["restarted"] != true {
		t.Errorf("logged as %+v", l)
	}
}

// Both racers of the close, the drain and the session it ends, must say 1012.
func TestEveryForcedCallHears1012(t *testing.T) {
	t.Parallel()
	const calls = 25
	s := serve(t, Config{CloseGrace: failsafe}, Brain{Name: "b", New: hello})
	var cs []*client
	for i := range calls {
		cs = append(cs, start(t, s.ws("/b"), fmt.Sprintf("many%d", i), ""))
	}
	done := drain(cancelled(), s.Server)
	var wg sync.WaitGroup
	for _, c := range cs {
		wg.Go(func() {
			if _, end := c.closed(); end != restart {
				t.Errorf("closed with %s", end)
			}
		})
	}
	wg.Wait()
	if err := await(t, done, "Drain"); !errors.Is(err, context.Canceled) {
		t.Fatalf("Drain: %v", err)
	}
	if n := s.Active()["b"]; n != 0 {
		t.Fatalf("%d calls left", n)
	}
}

// The same when the session's own close gets there first, every time. A
// refusal stands: it is permanent, and 1012 asks for a retry.
func TestForcedCallNeverCloses1000(t *testing.T) {
	t.Parallel()
	for code, want := range map[websocket.StatusCode]string{1000: restart, 1011: restart, 1008: `1008 ""`, closeRejected: `4000 ""`} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			conn, err := websocket.Accept(w, r, nil)
			if err != nil {
				return
			}
			c := newCall()
			c.conn = conn
			c.cancel(errRestart) // cut, before its own close has run
			c.close(code, "")
		}))
		conn, _, err := websocket.Dial(t.Context(), srv.URL, nil)
		if err != nil {
			t.Fatal(err)
		}
		(&client{t, conn}).wantClose(want)
		srv.Close()
	}
}

// A hook that ignores its ctx holds up neither the 1012 nor, past CloseGrace,
// Drain.
func TestStuckHookDoesNotHoldDrain(t *testing.T) {
	t.Parallel()
	inHook, release := make(chan struct{}), make(chan struct{})
	var left atomic.Bool
	b := &fnBrain{greet: "hi there", onMessage: func(context.Context, *voqalize.Session, voqalize.UserMessage, voqalize.Speaker) error {
		close(inHook)
		<-release
		left.Store(true)
		return nil
	}}
	s := serve(t, Config{CloseGrace: 50 * time.Millisecond}, Brain{Name: "b", New: always(b)})
	t.Cleanup(func() { close(release) })
	c := start(t, s.ws("/b"), "stuck", "")
	c.send(&wire.UserMessageFrame{TurnID: 2, Text: "x"})
	await(t, inHook, "the hook")
	done := drain(cancelled(), s.Server)
	c.wantClose(restart)
	if err := await(t, done, "Drain"); !errors.Is(err, context.Canceled) {
		t.Fatalf("Drain: %v", err)
	}
	if left.Load() {
		t.Fatal("the hook was meant to be stuck")
	}
}

// The same for a peer that never answers the close frame: it holds up neither
// Drain nor the end of the hook.
func TestSilentPeerDoesNotHoldDrain(t *testing.T) {
	t.Parallel()
	inHook, cut := make(chan struct{}), make(chan struct{})
	b := &fnBrain{onMessage: func(ctx context.Context, _ *voqalize.Session, _ voqalize.UserMessage, _ voqalize.Speaker) error {
		close(inHook)
		<-ctx.Done()
		close(cut)
		return ctx.Err()
	}}
	s := serve(t, Config{CloseGrace: 50 * time.Millisecond}, Brain{Name: "b", New: always(b)})
	c := rawDial(t, s, "/b?session_id=silent")
	c.send(&wire.SessionStartFrame{SessionID: "silent", TurnID: 1, WireVersion: wire.WireVersion})
	c.send(&wire.UserMessageFrame{TurnID: 2, Text: "x"})
	await(t, inHook, "the hook")
	begun := time.Now()
	if err := s.Drain(cancelled()); !errors.Is(err, context.Canceled) {
		t.Fatalf("Drain: %v", err)
	}
	await(t, cut, "the hook's ctx to end")
	// Left to the WebSocket library, both take its 5 s wait for the peer.
	if took := time.Since(begun); took > 4*time.Second {
		t.Fatalf("took %v", took)
	}
	if code := c.closeCode(); code != 1012 {
		t.Fatalf("closed with %d", code)
	}
}

// Forced while New runs: no hook exists yet, so New's own ctx must end, even
// with a peer that keeps its socket open.
func TestForceDuringNew(t *testing.T) {
	t.Parallel()
	inNew, outNew := make(chan struct{}), make(chan struct{})
	s := serve(t, Config{CloseGrace: failsafe}, Brain{Name: "b",
		New: func(ctx context.Context, _ *Deps, _ voqalize.Identity) (voqalize.Brain, error) {
			close(inNew)
			<-ctx.Done()
			close(outNew)
			return nil, ctx.Err()
		}})
	c := rawDial(t, s, "/b?session_id=innew")
	await(t, inNew, "New")
	begun := time.Now()
	done := drain(cancelled(), s.Server)
	await(t, outNew, "New to return")
	if took := time.Since(begun); took > 4*time.Second { // the library's 5 s
		t.Fatalf("took %v", took)
	}
	if code := c.closeCode(); code != 1012 {
		t.Fatalf("closed with %d", code)
	}
	_ = c.conn.Close()
	if err := await(t, done, "Drain"); !errors.Is(err, context.Canceled) {
		t.Fatalf("Drain: %v", err)
	}
}

// New's ctx is good for the whole call.
func TestNewContextLastsTheCall(t *testing.T) {
	t.Parallel()
	ctxs := make(chan context.Context, 1)
	s := serve(t, Config{}, Brain{Name: "b", New: func(ctx context.Context, _ *Deps, _ voqalize.Identity) (voqalize.Brain, error) {
		ctxs <- ctx
		return &fnBrain{greet: "hi there"}, nil
	}})
	c := start(t, s.ws("/b"), "newctx", "")
	ctx := await(t, ctxs, "New")
	if ctx.Err() != nil {
		t.Fatal("New's ctx ended with New")
	}
	c.send(&wire.EndFrame{})
	c.wantClose(`1000 ""`)
	await(t, ctx.Done(), "New's ctx to end with the call")
}

// slowUpgrade holds a connection inside its upgrade.
type slowUpgrade struct {
	http.ResponseWriter
	entered, release chan struct{}
}

func (w slowUpgrade) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	close(w.entered)
	<-w.release
	return w.ResponseWriter.(http.Hijacker).Hijack()
}

// A call let in just before Drain, and still upgrading, is a call: Drain waits
// for it, and a forced drain closes it as soon as it has a socket.
func TestDrainSeesACallStillUpgrading(t *testing.T) {
	t.Parallel()
	for _, forced := range []bool{false, true} {
		t.Run(fmt.Sprintf("forced=%v", forced), func(t *testing.T) {
			t.Parallel()
			// When forced, New is stuck too: the 1012 must not wait for it.
			stuck := make(chan struct{})
			unstick := sync.OnceFunc(func() { close(stuck) })
			defer unstick()
			build := hello
			if forced {
				build = func(context.Context, *Deps, voqalize.Identity) (voqalize.Brain, error) {
					<-stuck
					return &fnBrain{}, nil
				}
			}
			s, err := New(Config{AllowUnverified: true, CloseGrace: failsafe}, Brain{Name: "b", New: build})
			if err != nil {
				t.Fatal(err)
			}
			entered, release := make(chan struct{}), make(chan struct{})
			letGo := sync.OnceFunc(func() { close(release) })
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				s.Handler().ServeHTTP(slowUpgrade{w, entered, release}, r)
			}))
			defer srv.Close()
			defer letGo() // or a failure here would hang in srv.Close
			conns := make(chan *client, 1)
			go func() {
				conn, _, _ := tryDial("ws"+strings.TrimPrefix(srv.URL, "http")+"/b?session_id=up", "")
				conns <- &client{t, conn}
			}()
			await(t, entered, "the upgrade")

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := drain(ctx, s)
			awaitDraining(t, s)
			if forced {
				cancel()
				// Forced before there is a socket: the call's own signal says so.
				s.mu.Lock()
				var c *call
				for c = range s.calls {
				}
				s.mu.Unlock()
				if c == nil {
					t.Fatal("the upgrading call is not counted")
				}
				await(t, c.ended.Done(), "the call to be forced")
			}
			select {
			case err := <-done:
				t.Fatalf("Drain returned %v during an upgrade", err)
			default:
			}
			letGo()
			c := await(t, conns, "the dial")
			if c.conn == nil {
				t.Fatal("the call was refused after it was let in")
			}
			if forced {
				c.wantClose(restart)
				unstick()
				if err := await(t, done, "Drain"); !errors.Is(err, context.Canceled) {
					t.Fatalf("Drain: %v", err)
				}
				return
			}
			c.send(&wire.SessionStartFrame{SessionID: "up", TurnID: 1, WireVersion: wire.WireVersion})
			c.until("hi there")
			c.send(&wire.EndFrame{})
			c.wantClose(`1000 ""`)
			if err := await(t, done, "Drain"); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// A call is let in or Drain is done, never both, however the two interleave.
func TestAdmitRacingDrain(t *testing.T) {
	t.Parallel()
	admitted, refused := 0, 0
	for range 500 {
		s, err := New(Config{AllowUnverified: true}, Brain{Name: "b", New: hello})
		if err != nil {
			t.Fatal(err)
		}
		b := s.brains[0]
		calls := make(chan *call, 1)
		begin := make(chan struct{})
		go func() {
			<-begin
			c, _ := s.admit(b)
			calls <- c
		}()
		done := make(chan error, 1)
		go func() {
			<-begin
			done <- s.Drain(context.Background())
		}()
		close(begin)
		if c := await(t, calls, "admit"); c != nil {
			admitted++
			select {
			case <-done:
				t.Fatal("Drain returned with a call let in")
			default:
			}
			s.remove(b, c)
		} else {
			refused++
		}
		if err := await(t, done, "Drain"); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("admitted %d, refused %d", admitted, refused)
}

// Calls arriving as Drain starts are either refused or served to their end
// before Drain returns.
func TestDialsRacingDrain(t *testing.T) {
	t.Parallel()
	const dials = 40
	var built, ended atomic.Int64
	some := make(chan struct{})
	s := serve(t, Config{}, Brain{Name: "b", New: func(context.Context, *Deps, voqalize.Identity) (voqalize.Brain, error) {
		if built.Add(1) == 5 {
			close(some)
		}
		return &fnBrain{greet: "hi there", onEnd: func(context.Context) error { ended.Add(1); return nil }}, nil
	}})
	var served, refused atomic.Int64
	begin := make(chan struct{})
	var wg sync.WaitGroup
	for i := range dials {
		wg.Go(func() {
			<-begin
			conn, status, err := tryDial(fmt.Sprintf("%s?session_id=r%d", s.ws("/b"), i), "")
			switch {
			case conn != nil:
				served.Add(1)
				c := &client{t, conn}
				c.send(&wire.SessionStartFrame{SessionID: "r", TurnID: 1, WireVersion: wire.WireVersion})
				c.until("hi there")
				c.send(&wire.EndFrame{})
				if _, end := c.closed(); end != `1000 ""` {
					t.Errorf("closed with %s", end)
				}
			case status == 503:
				refused.Add(1)
			default:
				t.Errorf("status %d, %v", status, err)
			}
		})
	}
	close(begin)
	await(t, some, "the first calls")
	err := await(t, drain(context.Background(), s.Server), "Drain")
	atReturn, builtAtReturn := ended.Load(), built.Load()
	if err != nil || atReturn != builtAtReturn {
		t.Errorf("Drain returned %v with %d of %d calls ended", err, atReturn, builtAtReturn)
	}
	wg.Wait()
	if built.Load() != atReturn || served.Load() != atReturn || served.Load()+refused.Load() != dials {
		t.Errorf("built %d, ended %d at Drain's return, served %d, refused %d", built.Load(), atReturn, served.Load(), refused.Load())
	}
	t.Logf("served %d, refused %d", served.Load(), refused.Load())
}
