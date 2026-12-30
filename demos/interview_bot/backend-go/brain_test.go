package interviewbot

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/voqalize/voqalize-go"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
	"github.com/voqalize/voqalize/go/brainkit/scripted"
)

var demo = demotest.Demo{Brain: Brain, Model: scripted.NewGemini, Init: map[string]any{
	"plan": map[string]any{"sections": map[string]any{
		"a": map[string]any{"title": "Alpha"},
		"b": map[string]any{"title": "Beta"},
		"c": map[string]any{"title": "Gamma"},
	}},
}}

func TestConformance(t *testing.T) { demo.Conformance(t) }

func TestASilentTurnGetsOneLine(t *testing.T) {
	demo.FallbackLine(t, demotest.Calls("advance_to_next_section", nil), "Let's move on to Beta.")
}

// The candidate talks over the reply before the model has called: the interview stays
// where it is, and the next move goes to the second section and not the third.
func TestATurnCutBeforeItsCallMovesNothing(t *testing.T) {
	cut := demotest.Calls("advance_to_next_section", nil)
	cut.Text, cut.Hold = "Let's move on.", scripted.NewHold(1)
	c := demo.Dial(t, cut, demotest.Calls("advance_to_next_section", nil))
	c.Begin("That's all.")
	c.Hears(cut.Text)
	c.Interrupt("Let's")
	if got := c.Settle(); len(got.Shown) != 0 {
		t.Errorf("the page was shown %+v", got.Shown)
	}
	if got := c.Says("Sorry, now I'm done.").Shown; len(got) != 1 || got[0].Payload["key"] != "b" {
		t.Errorf("the page was shown %+v", got)
	}
}

// The interview is kept in memory alone, so a new brain begins it again, as Python's does.
func TestARedialStartsTheInterviewOver(t *testing.T) {
	move := demotest.Calls("advance_to_next_section", nil)
	c := demo.Dial(t, move, move)
	c.Says("Done.")
	c.Redial()
	if got := c.Says("Done.").Shown; len(got) != 1 || got[0].Payload["key"] != "b" {
		t.Errorf("the page was shown %+v", got)
	}
}

// Turns that overlap may move on at once. The page draws the last move it gets, so the moves
// have to reach it in order, and whenever the lock is free it has the one the brain is at.
// So beside the turns that move, others look: each has the page say where the brain is.
func TestMovesAtOnceReachThePageInOrder(t *testing.T) {
	const believed = "believed"
	sections := map[string]any{}
	for i := range 40 {
		sections[fmt.Sprint(i)] = map[string]any{}
	}
	d := demo
	d.Init = map[string]any{"plan": map[string]any{"sections": sections}}
	c, _ := demotest.AtOnce(t, d, func(ctx context.Context, b *brain, s *voqalize.Session) []func() {
		move := func() { _, _ = b.advance(ctx, s, SectionNotes{}) }
		look := func() {
			b.mu.Lock()
			defer b.mu.Unlock()
			_ = s.Dispatch(SectionChanged{Index: b.current, Key: believed})
		}
		// Who wakes after a millisecond's wait for a mutex and finds it taken again is handed
		// it by the next Unlock, and so are those behind. So this lets a look in between two
		// halves of a step, which else is rare.
		hold := func() {
			for range 2 {
				b.mu.Lock()
				time.Sleep(2 * time.Millisecond)
				b.mu.Unlock()
			}
		}
		return append(slices.Repeat([]func(){look, move}, len(sections)+5), hold)
	})
	at := 0
	for _, move := range c.Says("Go.").Shown {
		if move.Payload["key"] != believed {
			at++
		}
		if move.Payload["index"] != float64(at) {
			t.Fatalf("the page is at section %d, and is sent %+v", at, move.Payload)
		}
	}
	if at != len(sections)-1 {
		t.Fatalf("%d moves, want %d", at, len(sections)-1)
	}
}

// A log line is written to a slow place sometimes. A turn held there must not hold the next
// one's move up, and the two moves still reach the page in order.
func TestAMoveDoesNotWaitForTheLog(t *testing.T) {
	first := demotest.HoldLog(t, "interview: advance")
	move := demotest.Calls("advance_to_next_section", nil)
	c := demo.Dial(t, move, move)
	c.Begin("Done.")
	<-first.Reached
	c.Begin("Done again.")
	c.Hears("Let's move on to Gamma.") // the second move is over
	close(first.Release)
	shown := c.Settle().Shown
	if len(shown) != 2 || shown[0].Payload["key"] != "b" || shown[1].Payload["key"] != "c" {
		t.Errorf("the page was shown %+v", shown)
	}
}
