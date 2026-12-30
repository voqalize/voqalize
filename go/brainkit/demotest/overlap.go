package demotest

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/voqalize/voqalize-go"

	"github.com/voqalize/voqalize/go/brainkit/host"
	"github.com/voqalize/voqalize/go/brainkit/scripted"
)

// Inside is d with each new brain handed to wrap, and what wrap returns takes the call: for
// a test that looks into the brain, or gives it a hook of its own. B is the port's brain
// type.
func Inside[B voqalize.Brain](d Demo, wrap func(B) voqalize.Brain) Demo {
	made := d.Brain.New
	d.Brain.New = func(ctx context.Context, deps *host.Deps, id voqalize.Identity) (voqalize.Brain, error) {
		b, err := made(ctx, deps, id)
		if err != nil {
			return nil, err
		}
		return wrap(b.(B)), nil
	}
	return d
}

// AtOnce starts a call whose brain does not ask the model: each of its turns does all of
// work at once, as turns that overlap may. It returns the brain too, to compare what it
// believes with what the page was sent last.
//
// Comparing the two when all is over hardly ever finds a change that is one step under the
// lock and its action another: halves that wait in line are done in the same order. So have
// others look in between, who show what the brain believes, and Contend, which lets them:
//
//	c, _ := demotest.AtOnce(t, demo, func(ctx context.Context, b *brain, s *voqalize.Session) (work []func()) {
//		look := func() {
//			b.mu.Lock()
//			defer b.mu.Unlock()
//			_ = s.Dispatch(Open{ID: b.opened, Note: "believed"})
//		}
//		work = append(work, demotest.Contend(&b.mu))
//		for _, it := range items {
//			work = append(work, look, func() { _, _ = b.open(ctx, s, Open{ID: it.ID}) }, look)
//		}
//		return work
//	})
//	for range 20 {
//		for _, action := range c.Says("Go.").Shown {
//			… // each that is "believed" has the id of the one before it
//		}
//	}
func AtOnce[B voqalize.Brain](t testing.TB, d Demo, work func(ctx context.Context, b B, s *voqalize.Session) []func()) (*Call, B) {
	t.Helper()
	var brain B
	c := Inside(d, func(b B) voqalize.Brain {
		brain = b
		return rushed{any(b).(hooks), func(ctx context.Context, s *voqalize.Session) {
			var all sync.WaitGroup
			start := make(chan struct{})
			for _, do := range work(ctx, b, s) {
				all.Go(func() { <-start; do() })
			}
			close(start)
			all.Wait()
		}}
	}).Dial(t)
	return c, brain
}

type rushed struct {
	hooks
	turn func(context.Context, *voqalize.Session)
}

func (r rushed) OnUserMessage(ctx context.Context, s *voqalize.Session, _ voqalize.UserMessage, _ voqalize.Speaker) error {
	r.turn(ctx, s)
	return nil
}

// Contend is work for AtOnce that keeps mu for a while, twice. Whoever has waited longer than
// a millisecond for a mutex and finds it taken again is handed it by the next Unlock, and so
// are all those behind. From then on whoever lets go of mu half-way lets the next one in.
func Contend(mu sync.Locker) func() {
	return func() {
		for range 2 {
			mu.Lock()
			time.Sleep(2 * time.Millisecond)
			mu.Unlock()
		}
	}
}

// HoldLog stops the brain the first time it logs message, until the test closes Release or
// ends: a way to hold one tool half-way without a sleep, or a hook in the brain. Wait for
// Reached first. No other log line of the test is written.
func HoldLog(t testing.TB, message string) *scripted.Hold {
	h := scripted.NewHold(0)
	setLog(t, &holdLog{Handler: slog.DiscardHandler, message: message, hold: h, over: t.Context()})
	return h
}

type holdLog struct {
	slog.Handler
	message string
	hold    *scripted.Hold
	over    context.Context
	shut    atomic.Bool // it has held one
}

// Enabled is for every record: the handler inside, slog.DiscardHandler, is for none.
func (g *holdLog) Enabled(context.Context, slog.Level) bool { return true }

func (g *holdLog) Handle(_ context.Context, r slog.Record) error {
	if r.Message == g.message && !g.shut.Swap(true) {
		close(g.hold.Reached)
		select {
		case <-g.hold.Release:
		case <-g.over.Done():
		}
	}
	return nil
}
