package legal

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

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

// Turns that overlap may point at once. Whenever the lock is free, the brain has to mean the
// clause that the page was sent to last. So beside the turns that point, others look: each has
// the page say what the brain believes.
func TestPointingAtOnceLeavesOneClause(t *testing.T) {
	const believed = "believed"
	c, _ := demotest.AtOnce(t, demo, func(ctx context.Context, b *brain, s *voqalize.Session) (work []func()) {
		look := func() {
			b.mu.Lock()
			defer b.mu.Unlock()
			if b.focus != nil {
				_ = s.Dispatch(PointToClause{ClauseID: b.focus.ID, Reason: believed})
			}
		}
		// Who wakes after a millisecond's wait for a mutex and finds it taken again is handed
		// it by the next Unlock, and so are those behind. So this lets a look in between two
		// halves of a step, which else is rare.
		work = append(work, func() {
			for range 2 {
				b.mu.Lock()
				time.Sleep(2 * time.Millisecond)
				b.mu.Unlock()
			}
		})
		for _, to := range clauses {
			work = append(work, look, func() { _, _ = b.pointToClause(ctx, s, PointToClause{ClauseID: to.ID}) }, look)
		}
		return work
	})
	var last any
	for range 20 {
		for _, action := range c.Says("Go.").Shown {
			to := action.Payload["clause_id"]
			if action.Payload["reason"] == believed && to != last {
				t.Fatalf("the page shows %v, and the brain believes %v", last, to)
			}
			last = to
		}
	}
	if last == nil {
		t.Error("nothing was shown")
	}
}

// Where the lawyer reads and the line that says they moved are one change. In between, a turn
// would be told the new clause, and only the next one that they had moved.
func TestAScrollIsToldWithTheClause(t *testing.T) {
	log := demotest.HoldLog(t, "legal: clause focused")
	c := demo.Dial(t, demotest.Calls("get_reading_position", nil), demotest.Reply("Payment."))
	c.Message(wire.RTVITypeUIEvent, scroll("c3"))
	<-log.Reached
	c.Begin("And this?")
	c.Hears("Payment.")
	close(log.Release)
	c.Settle()
	requests := c.Requests()
	if got := demotest.Results(requests[1]); len(got) != 1 || !strings.Contains(got[0].(string), "clause_id c3") {
		t.Errorf("the lawyer is said to be at %v", got)
	}
	if got := demotest.Conversation(requests[1]); strings.Count(got, moved) != 1 {
		t.Errorf("the model reads %q", got)
	}
}
