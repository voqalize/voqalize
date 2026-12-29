package interviewbot

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/voqalize/voqalize-go"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
	"github.com/voqalize/voqalize/go/brainkit/host"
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

func TestTheBrainAddsNothingWhenTheModelSpoke(t *testing.T) {
	moved := demotest.Calls("advance_to_next_section", nil)
	moved.Text = "Next, Beta."
	c := demo.Dial(t, moved)
	if got := c.Says("That's all."); !slices.Equal(got.Spoken, []string{moved.Text}) || len(got.Shown) != 1 {
		t.Errorf("the turn was %+v", got)
	}
}

// A model that reads its own turn say the brain's line learns to leave it the saying.
func TestTheBrainsLineIsNotTheModels(t *testing.T) {
	c := demo.Dial(t, demotest.Calls("advance_to_next_section", nil), demotest.Reply("Go on."))
	said := c.Says("That's all.").Spoken
	if !slices.Equal(said, []string{"Let's move on to Beta."}) {
		t.Fatalf("the brain said %q", said)
	}
	c.Says("Well.")
	if strings.Contains(demotest.Conversation(c.Requests()[1]), said[0]) {
		t.Errorf("the model reads %q", said[0])
	}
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

// rushed is a brain whose turn moves on many times at once, as turns that overlap may.
type rushed struct{ *brain }

func (r rushed) OnUserMessage(ctx context.Context, s *voqalize.Session, _ voqalize.UserMessage, _ voqalize.Speaker) error {
	var moves sync.WaitGroup
	for range len(r.sections) + 5 {
		moves.Go(func() { _, _ = r.advance(ctx, s, SectionNotes{}) })
	}
	moves.Wait()
	return nil
}

// The page draws the last move it gets, so the moves have to reach it in order.
func TestMovesAtOnceReachThePageInOrder(t *testing.T) {
	sections := map[string]any{}
	for i := range 40 {
		sections[fmt.Sprint(i)] = map[string]any{}
	}
	d := demotest.Demo{Model: scripted.NewGemini, Init: map[string]any{"plan": map[string]any{"sections": sections}}}
	d.Brain = host.Brain{Name: "rushed", New: func(ctx context.Context, deps *host.Deps, id voqalize.Identity) (voqalize.Brain, error) {
		b, err := newBrain(ctx, deps, id)
		if err != nil {
			return nil, err
		}
		return rushed{b.(*brain)}, nil
	}}
	shown := d.Dial(t).Says("Go.").Shown
	if len(shown) != len(sections)-1 {
		t.Fatalf("%d moves, want %d", len(shown), len(sections)-1)
	}
	for i, move := range shown {
		if move.Payload["index"] != float64(i+1) {
			t.Fatalf("move %d goes to section %v", i+1, move.Payload["index"])
		}
	}
}

func TestACallWithoutAKeyFails(t *testing.T) {
	if _, err := Brain.New(t.Context(), host.NewDeps(host.Config{}), voqalize.Identity{}); err == nil {
		t.Error("no error without a Gemini key")
	}
}
