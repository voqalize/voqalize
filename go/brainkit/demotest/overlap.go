package demotest

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"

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
// believes with what the page was sent last:
//
//	c, b := demotest.AtOnce(t, demo, func(ctx context.Context, b *brain, s *voqalize.Session) (work []func()) {
//		for _, it := range items {
//			work = append(work, func() { _, _ = b.open(ctx, s, Open{it.ID}) })
//		}
//		return work
//	})
//	for range 100 { // the wrong order is rare
//		shown := c.Says("Go.").Shown
//		…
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
