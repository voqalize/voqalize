package interviewbot

import (
	"context"
	"fmt"
	"slices"
	"testing"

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
// have to reach it in order.
func TestMovesAtOnceReachThePageInOrder(t *testing.T) {
	sections := map[string]any{}
	for i := range 40 {
		sections[fmt.Sprint(i)] = map[string]any{}
	}
	d := demo
	d.Init = map[string]any{"plan": map[string]any{"sections": sections}}
	c, _ := demotest.AtOnce(t, d, func(ctx context.Context, b *brain, s *voqalize.Session) []func() {
		move := func() { _, _ = b.advance(ctx, s, SectionNotes{}) }
		return slices.Repeat([]func(){move}, len(sections)+5)
	})
	shown := c.Says("Go.").Shown
	if len(shown) != len(sections)-1 {
		t.Fatalf("%d moves, want %d", len(shown), len(sections)-1)
	}
	for i, move := range shown {
		if move.Payload["index"] != float64(i+1) {
			t.Fatalf("move %d goes to section %v", i+1, move.Payload["index"])
		}
	}
}
