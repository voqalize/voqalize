package host

import (
	"context"
	"errors"
	"net"
	"testing"
	"testing/synctest"
	"time"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/wire"
)

// These run on synctest's clock: a time compared with == is exact.

// lone is a server for tests that need no connection.
func lone(t *testing.T, cfg Config) *Server {
	t.Helper()
	cfg.AllowUnverified = true
	s, err := New(cfg, Brain{Name: "b", New: hello})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// reporting is a brain that has work left when its call ends.
func reporting(work func(ctx context.Context)) func(context.Context, *Deps, voqalize.Identity) (voqalize.Brain, error) {
	return func(_ context.Context, d *Deps, _ voqalize.Identity) (voqalize.Brain, error) {
		return &fnBrain{greet: "hi there", onEnd: func(ctx context.Context) error {
			d.Finish(ctx, "report", work)
			return nil
		}}, nil
	}
}

// Drain has begun, and seen a call without work, when the call ends and leaves some.
func TestDrainWaitsForTheLastCallsWork(t *testing.T) {
	var reported bool // Drain's return orders it; -race would say if not
	bubble(t, Brain{New: reporting(func(ctx context.Context) {
		time.Sleep(20 * time.Second)
		info, _ := CallFrom(ctx)
		reported = ctx.Err() == nil && info.SessionID == "s"
	})}, func(t *testing.T, s *Server, connect func() net.Conn) {
		p := newPeer(t, connect())
		p.hear("hi there")
		done := drain(context.Background(), s)
		synctest.Wait()
		begun := time.Now()
		p.end()
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		if took := time.Since(begun); took != 20*time.Second || !reported {
			t.Errorf("Drain returned after %v, reported: %v", took, reported)
		}
	})
}

// The same for a call that the drain cuts: its report has the close grace.
func TestACutCallsWorkIsWaitedFor(t *testing.T) {
	var reported bool
	bubble(t, Brain{New: reporting(func(ctx context.Context) {
		time.Sleep(defaultCloseGrace - time.Second)
		reported = ctx.Err() == nil
	})}, func(t *testing.T, s *Server, connect func() net.Conn) {
		p := newPeer(t, connect())
		p.hear("hi there")
		begun := time.Now()
		if err := s.Drain(cancelled()); !errors.Is(err, context.Canceled) {
			t.Fatalf("Drain: %v", err)
		}
		if took := time.Since(begun); took != defaultCloseGrace-time.Second || !reported {
			t.Errorf("Drain returned after %v, reported: %v", took, reported)
		}
	})
}

// A call's work holds neither its place nor the health check's count.
func TestWorkIsNoLiveCall(t *testing.T) {
	bubble(t, Brain{MaxCalls: 1, New: reporting(func(ctx context.Context) { <-ctx.Done() })},
		func(t *testing.T, s *Server, connect func() net.Conn) {
			p := newPeer(t, connect())
			p.hear("hi there")
			p.end()
			synctest.Wait()
			if calls, work := s.Active()["b"], s.deps.finishing.count(); calls != 0 || work != 1 {
				t.Fatalf("%d calls and %d pieces of work", calls, work)
			}
			next := newPeer(t, connect())
			next.hear("hi there")
			next.end()
		})
}

// Work is known the moment Finish returns, before it has run at all.
func TestWorkIsCountedBeforeItStarts(t *testing.T) {
	t.Parallel()
	for range 200 {
		s := lone(t, Config{CloseGrace: time.Nanosecond})
		release := make(chan struct{})
		s.deps.Finish(t.Context(), "w", func(context.Context) { <-release })
		if n := s.deps.finishing.count(); n != 1 {
			t.Fatalf("%d pieces of work are counted", n)
		}
		if err := s.Drain(cancelled()); !errors.Is(err, context.Canceled) {
			t.Fatalf("Drain returned %v with work left", err)
		}
		close(release)
		if err := s.Drain(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
}

// With no server at all, and after the ctx it was given has ended.
func TestFinishsContext(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		want := CallInfo{SessionID: "s", OrganizationID: "o"}
		parent, cancel := context.WithCancel(WithCall(t.Context(), want))
		cancel()
		begun := time.Now()
		done := make(chan struct{})
		NewDeps(Config{}).Finish(parent, "w", func(ctx context.Context) {
			defer close(done)
			if err := ctx.Err(); err != nil {
				t.Errorf("the ctx began as %v", err)
			}
			if got, _ := CallFrom(ctx); got != want {
				t.Errorf("the ctx is of call %+v", got)
			}
			<-ctx.Done()
			if took := time.Since(begun); took != 30*time.Second || !errors.Is(ctx.Err(), context.DeadlineExceeded) {
				t.Errorf("the ctx ended after %v with %v", took, ctx.Err())
			}
		})
		<-done
	})
}

// Past Drain's ctx the work has the grace and no more: what ends in it is left
// alone, the rest is cancelled and named in the log. Drain does not wait for work
// that ignores its ctx.
func TestDrainDeadlineCutsWork(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		s := lone(t, Config{CloseGrace: 8 * time.Second})
		begun := time.Now()
		quick, slow, deaf := newID("quick"), newID("slow"), newID("deaf")
		finish := func(id string, work func(ctx context.Context)) {
			s.deps.Finish(voqalize.WithSession(t.Context(), id, ""), "report", work)
		}
		finish(quick, func(ctx context.Context) {
			time.Sleep(12 * time.Second)
			if ctx.Err() != nil {
				t.Error("work was cut within the grace")
			}
		})
		var cutAfter time.Duration
		finish(slow, func(ctx context.Context) {
			<-ctx.Done()
			cutAfter = time.Since(begun)
		})
		finish(deaf, func(context.Context) { time.Sleep(time.Minute) })

		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		if err := s.Drain(ctx); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("Drain: %v", err)
		}
		if took := time.Since(begun); took != 13*time.Second {
			t.Errorf("Drain returned after %v", took)
		}
		synctest.Wait()
		if cutAfter != 13*time.Second {
			t.Errorf("the ctx ended after %v", cutAfter)
		}
		for id, want := range map[string]int{quick: 0, slow: 1, deaf: 1} {
			lines := logs.find(t, id, "host: work did not finish in the close grace")
			if len(lines) != want || want == 1 && lines[0].Fields["work"] != "report" {
				t.Errorf("%s is logged as %+v", id, lines)
			}
		}
		// The deaf one is still there, and a later Drain says so by waiting.
		if err := s.Drain(t.Context()); err != nil || time.Since(begun) != time.Minute {
			t.Errorf("the next Drain returned %v after %v", err, time.Since(begun))
		}
	})
}

func TestPanicInWork(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		s := lone(t, Config{})
		id := newID("panics")
		s.deps.Finish(voqalize.WithSession(t.Context(), id, ""), "report", func(context.Context) { panic("boom") })
		var other bool
		s.deps.Finish(t.Context(), "other", func(context.Context) { time.Sleep(time.Second); other = true })
		if err := s.Drain(t.Context()); err != nil || !other {
			t.Errorf("Drain: %v, the other work done: %v", err, other)
		}
		lines := logs.find(t, id, "host: finishing work panicked")
		if len(lines) != 1 || lines[0].Fields["work"] != "report" || lines[0].Fields["panic"] != "boom" {
			t.Errorf("logged as %+v", lines)
		}
	})
}

// Work may start more work, and may come after a drain: each Drain waits for what
// there is, and so do two at once.
func TestDrainAgainWaitsForNewWork(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		s := lone(t, Config{})
		for range 3 {
			begun := time.Now()
			s.deps.Finish(t.Context(), "first", func(ctx context.Context) {
				time.Sleep(time.Second)
				s.deps.Finish(ctx, "second", func(ctx context.Context) { time.Sleep(time.Second) })
			})
			one, two := drain(t.Context(), s), drain(t.Context(), s)
			for _, done := range []<-chan error{one, two} {
				if err := <-done; err != nil || time.Since(begun) != 2*time.Second {
					t.Errorf("Drain returned %v after %v", err, time.Since(begun))
				}
			}
			if err := s.Drain(cancelled()); err != nil { // nothing left: nil even now
				t.Errorf("Drain: %v", err)
			}
		}
	})
}

// A call that ends as Drain starts: whatever the order, Drain sees the call or its work.
func TestFinishRacingDrain(t *testing.T) {
	t.Parallel()
	for range 500 {
		s := lone(t, Config{})
		b := s.brains[0]
		c, _ := s.admit(b)
		begin, reported := make(chan struct{}), false
		go func() {
			<-begin
			s.deps.Finish(t.Context(), "report", func(context.Context) { reported = true })
			s.remove(b, c)
		}()
		done := make(chan error, 1)
		go func() {
			<-begin
			done <- s.Drain(context.Background())
		}()
		close(begin)
		if err := await(t, done, "Drain"); err != nil || !reported {
			t.Fatalf("Drain returned %v, reported: %v", err, reported)
		}
	}
}

// The whole of it once on a real socket and the real clock.
func TestDrainWaitsForWorkOnARealSocket(t *testing.T) {
	t.Parallel()
	working, release := make(chan struct{}), make(chan struct{})
	s := serve(t, Config{}, Brain{Name: "b", New: reporting(func(context.Context) {
		close(working)
		<-release
	})})
	c := start(t, s.ws("/b"), "work", "")
	done := drain(context.Background(), s.Server)
	awaitDraining(t, s.Server)
	c.send(&wire.EndFrame{})
	c.wantClose(`1000 ""`)
	await(t, working, "the work")
	if status, h := getHealth(t, s.http); status != 503 || h.Active["b"] != 0 {
		t.Errorf("health is %d %+v", status, h)
	}
	select {
	case err := <-done:
		t.Fatalf("Drain returned %v with work left", err)
	default:
	}
	close(release)
	if err := await(t, done, "Drain"); err != nil {
		t.Fatal(err)
	}
}
