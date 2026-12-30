package legal

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
	"github.com/voqalize/voqalize/go/brainkit/scripted"
)

var demo = demotest.Demo{Brain: Brain, Model: scripted.NewGemini}

func TestConformance(t *testing.T) { demo.Conformance(t) }

func TestASilentTurnGetsOneLine(t *testing.T) {
	demo.FallbackLine(t, demotest.Calls("point_to_clause", map[string]any{"clause_id": "c8"}), "Here's Section 8, Limitation of Liability.")
}

// scroll is the page saying that the lawyer scrolled to a clause.
func scroll(id any) map[string]any {
	return map[string]any{"event": "clause_focused", "payload": map[string]any{"clause_id": id}}
}

// scrolls has the lawyer scroll, and waits for the brain to have heard it.
func scrolls(c *demotest.Call, id string) demotest.Turn {
	c.Message(wire.RTVITypeUIEvent, scroll(id))
	return c.Settle()
}

const moved = "scrolled to a different clause"

// The lawyer scrolls while the copilot talks. It says nothing about it, goes on, and
// knows where they are when they ask.
func TestAScrollDuringATurn(t *testing.T) {
	long := scripted.Reply{Chunks: []string{"It runs ", "three years."}, Hold: scripted.NewHold(1)}
	c := demo.Dial(t, long, demotest.Calls("get_reading_position", nil), demotest.Reply("That is payment."))
	c.Begin("What is the term?")
	c.Hears(long.Chunks[0])
	c.Message(wire.RTVITypeUIEvent, scroll("c3"))
	close(long.Hold.Release)
	if got := c.Settle(); !slices.Equal(got.Spoken, []string{"It runs three years."}) || len(got.Shown) != 0 {
		t.Errorf("the turn was %+v", got)
	}
	c.Says("And this?")
	requests := c.Requests()
	if got := demotest.Conversation(requests[1]); strings.Count(got, moved) != 1 {
		t.Errorf("the model reads %q", got)
	}
	want := "The lawyer is reading clause 3 — Fees & Payment (clause_id c3)."
	if got := demotest.Results(requests[2]); len(got) != 1 || got[0] != want {
		t.Errorf("the lawyer is said to be at %v", got)
	}
}

// The lawyer talks over the line about a clause. The page has already moved to it, so the
// brain takes them to be reading it.
func TestAClauseOutlivesABargeIn(t *testing.T) {
	point := demotest.Calls("point_to_clause", map[string]any{"clause_id": "c9"})
	point.Text = "Section 9, insurance."
	long := scripted.Reply{Chunks: []string{"The limits ", "are three million."}, Hold: scripted.NewHold(1)}
	c := demo.Dial(t, point, long, demotest.Calls("get_reading_position", nil), demotest.Reply("Insurance."))
	c.Says("Insurance?")
	c.Begin("What are the limits?")
	c.Hears(long.Chunks[0])
	c.Interrupt(long.Chunks[0])
	c.Settle()
	scrolls(c, "c9") // the page reports the scroll the brain asked for
	c.Says("Which one is this?")
	requests := c.Requests()
	if got := demotest.Results(requests[3]); len(got) != 2 || !strings.Contains(got[1].(string), "clause_id c9") {
		t.Errorf("the tools returned %v", got)
	}
	if got := demotest.Conversation(requests[3]); strings.Contains(got, moved) {
		t.Errorf("the brain's own scroll is news to the model: %q", got)
	}
}

// Where the lawyer reads is this call's own, and a new brain has yet to be told.
func TestTheReadingPositionIsTheCallsOwn(t *testing.T) {
	ask := []scripted.Reply{demotest.Calls("get_reading_position", nil), demotest.Reply("One moment.")}
	one, two := demo.Dial(t, ask...), demo.Dial(t, ask...)
	scrolls(one, "c2")
	one.Says("Where am I?")
	two.Says("Where am I?")
	if got := demotest.Results(one.Requests()[1]); !strings.Contains(got[0].(string), "c2") {
		t.Errorf("the first call is told %v", got)
	}
	if got := demotest.Results(two.Requests()[1]); !strings.Contains(got[0].(string), "not settled") {
		t.Errorf("the second call is told %v", got)
	}
}

// Turns that overlap may point at once. The page stays at the clause it was sent to last,
// and the brain has to mean that one.
func TestPointingAtOnceLeavesOneClause(t *testing.T) {
	c, b := demotest.AtOnce(t, demo, func(ctx context.Context, b *brain, s *voqalize.Session) (points []func()) {
		for range 5 {
			for _, to := range clauses {
				points = append(points, func() { _, _ = b.pointToClause(ctx, s, PointToClause{ClauseID: to.ID}) })
			}
		}
		return points
	})
	for range 100 { // the wrong order is rare
		shown := c.Says("Go.").Shown
		if len(shown) != 5*len(clauses) {
			t.Fatalf("%d scrolls, want %d", len(shown), 5*len(clauses))
		}
		b.mu.Lock()
		believed := b.focus.ID
		b.mu.Unlock()
		if last := shown[len(shown)-1].Payload["clause_id"]; last != string(believed) {
			t.Fatalf("the page shows %v, and the brain believes %s", last, believed)
		}
	}
}
