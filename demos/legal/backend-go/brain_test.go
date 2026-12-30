package legal

import (
	"bytes"
	"context"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
	"github.com/voqalize/voqalize/go/brainkit/host"
	"github.com/voqalize/voqalize/go/brainkit/scripted"
)

var demo = demotest.Demo{Brain: Brain, Model: scripted.NewGemini}

func TestConformance(t *testing.T) { demo.Conformance(t) }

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

func TestTheBrainAddsNothingWhenTheModelSpoke(t *testing.T) {
	spoke := demotest.Calls("point_to_clause", map[string]any{"clause_id": "c8"})
	spoke.Text = "Section 8, capped at two fifty."
	c := demo.Dial(t, spoke)
	if got := c.Says("The cap."); !slices.Equal(got.Spoken, []string{spoke.Text}) || len(got.Shown) != 1 {
		t.Errorf("the turn was %+v", got)
	}
}

// A model that reads its own turn say the brain's line learns to leave it the saying.
func TestTheBrainsLineIsNotTheModels(t *testing.T) {
	c := demo.Dial(t, demotest.Calls("point_to_clause", map[string]any{"clause_id": "c8"}), demotest.Reply("Of course."))
	said := c.Says("The cap.").Spoken
	if !slices.Equal(said, []string{"Here's Section 8, Limitation of Liability."}) {
		t.Fatalf("the brain said %q", said)
	}
	c.Says("Thanks.")
	if strings.Contains(demotest.Conversation(c.Requests()[1]), said[0]) {
		t.Errorf("the model reads %q", said[0])
	}
}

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

// rushed is a brain whose turn points at every clause many times at once, as turns that
// overlap may.
type rushed struct{ *brain }

func (r rushed) OnUserMessage(ctx context.Context, s *voqalize.Session, _ voqalize.UserMessage, _ voqalize.Speaker) error {
	var points sync.WaitGroup
	for range 5 {
		for _, c := range clauses {
			points.Go(func() { _, _ = r.pointToClause(ctx, s, PointToClause{ClauseID: c.ID}) })
		}
	}
	points.Wait()
	return nil
}

// The page stays at the clause it was sent to last, and the brain has to mean that one.
func TestPointingAtOnceLeavesOneClause(t *testing.T) {
	var b *brain
	d := demotest.Demo{Model: scripted.NewGemini}
	d.Brain = host.Brain{Name: "rushed", New: func(ctx context.Context, deps *host.Deps, id voqalize.Identity) (voqalize.Brain, error) {
		made, err := newBrain(ctx, deps, id)
		if err != nil {
			return nil, err
		}
		b = made.(*brain)
		return rushed{b}, nil
	}}
	c := d.Dial(t)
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

// Logs are kept for months. Nothing in them may say what the lawyer or the copilot said,
// or what is written on the page.
func TestTheLogHoldsNoWords(t *testing.T) {
	const name, number = "Marigold Pennyfeather", "555-0142-7788"
	private := name + " on " + number
	var log bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug})))
	defer slog.SetDefault(before)

	text := func(tool string, args map[string]any) scripted.Reply {
		r := demotest.Calls(tool, args)
		r.Text = "Noted for " + private + "."
		return r
	}
	job := map[string]any{"label": private, "kind": "memo", "summary": private, "memo_body": private}
	replies := []scripted.Reply{
		text("point_to_clause", map[string]any{"clause_id": "c8", "reason": private}),
		text("add_comment", map[string]any{"clause_id": "c8", "text": private}),
		text("propose_redline", map[string]any{"clause_id": "c8", "original_excerpt": private, "proposed_text": private, "rationale": private}),
		text("insert_clause", map[string]any{"after_clause_id": "c8", "heading": private, "proposed_text": private, "rationale": private}),
		text("run_diligence", map[string]any{"jobs": []any{job}}),
		text("route_for_approval", map[string]any{"title": private, "summary": private, "recommendation": private, "routed_to": private}),
		text("extract_obligations", map[string]any{"obligations": []any{map[string]any{"clause_id": "c2", "label": private, "window": private}}}),
		text("summarize_session", map[string]any{"headline": private, "highlights": []any{private}}),
		demotest.Calls("add_comment", map[string]any{"clause_id": "c8", "text": private}), // the brain's own line
	}
	c := demo.Dial(t, replies...)
	scrolls(c, private)
	scrolls(c, "c2")
	for range replies {
		c.Says("This is " + private + ".")
	}
	if !strings.Contains(log.String(), "legal: run diligence") || !strings.Contains(log.String(), "legal: clause focused") {
		t.Fatalf("the log misses what the brain did:\n%s", log.String())
	}
	for _, word := range append(strings.Fields(name), number) {
		if strings.Contains(log.String(), word) {
			t.Errorf("the log holds %q:\n%s", word, log.String())
		}
	}
}

func TestACallWithoutAKeyFails(t *testing.T) {
	if _, err := Brain.New(t.Context(), host.NewDeps(host.Config{}), voqalize.Identity{}); err == nil {
		t.Error("no error without a Gemini key")
	}
}
