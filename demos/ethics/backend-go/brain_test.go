package ethics

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
	"github.com/voqalize/voqalize/go/brainkit/host"
	"github.com/voqalize/voqalize/go/brainkit/scripted"
)

var (
	demo = demotest.Demo{Brain: Brain, Model: scripted.NewOpenAI}
	// inReview has a report that needs only a look at it.
	inReview = demotest.Demo{Brain: Brain, Model: scripted.NewOpenAI, Init: map[string]any{"intake": map[string]any{
		"track": "danger", "answers": map[string]any{
			"description": "A fire.", "category": "conduct", "relationship": "customer", "anonymity": "anonymous",
			"conduct_kind": []any{"other"}, "when": map[string]any{"kind": "unsure"}, "where": map[string]any{"city": "Pune"},
			"people_none": true, "evidence": []any{"a.png"},
		}}}}
)

func TestConformance(t *testing.T) { demo.Conformance(t) }

var (
	open    = demotest.Calls("begin", map[string]any{"track": "ethics"})
	writeUp = demotest.Calls("review", map[string]any{"title": "A fire", "summary": "A fire.", "timeline": []any{},
		"triage": []any{}, "next_steps": []any{}, "questions": []any{}, "short_version": "There was a fire."})
)

func pageSays(c *demotest.Call, event string, payload map[string]any) {
	c.Message(wire.RTVITypeUIEvent, map[string]any{"event": event, "payload": payload})
}

// changes has the page report a change of its own.
func changes(c *demotest.Call, name string, data map[string]any) {
	pageSays(c, "stage_event", map[string]any{"name": name, "by": "visitor", "data": data})
}

// moves are the ids of the Stage moves shown.
func moves(shown []demotest.Command) (ids []string) {
	for _, s := range shown {
		if s.Command == "stage_move" {
			ids = append(ids, s.Payload["move"].(string))
		}
	}
	return ids
}

// inside is a demo whose brain the test can reach: edit gets it before the call.
func inside(d demotest.Demo, edit func(*brain) voqalize.Brain) demotest.Demo {
	d.Brain = host.Brain{Name: "ethics", New: func(ctx context.Context, deps *host.Deps, id voqalize.Identity) (voqalize.Brain, error) {
		b, err := newBrain(ctx, deps, id)
		if err != nil {
			return nil, err
		}
		return edit(b.(*brain)), nil
	}}
	return d
}

// The caller talks over the model: of its words the next request has what was heard, and
// the cue in them went to the page.
func TestTalkingOverTheModel(t *testing.T) {
	long := scripted.Reply{Chunks: []string{"{show: evidence} You can drop files ", "here now, and ", "never heard."}, Hold: scripted.NewHold(2)}
	c := demo.Dial(t, open, long, demotest.Reply("Sure."))
	c.Says("It is about a buyer.")
	c.Begin("I have photos.")
	c.Hears("here now,")
	c.Interrupt("You can drop")
	got := c.Settle()
	if len(got.Shown) != 1 || got.Shown[0].Command != "stage_cue" || strings.Contains(strings.Join(got.Spoken, ""), "{") {
		t.Errorf("the turn was %+v", got)
	}
	c.Says("Stop.")
	if read := demotest.Conversation(c.Requests()[2]); !strings.Contains(read, "You can drop") || strings.Contains(read, "never heard") {
		t.Errorf("the model believes it said %q", read)
	}
}

// A turn cut after its tool ran says no line of the brain's over the caller, and the next
// silent turn is still covered.
func TestATurnCutAfterItsTool(t *testing.T) {
	danger := scripted.Reply{Chunks: []string{"One ", "moment ", "please."},
		Calls: []scripted.Call{{Name: "begin", Args: map[string]any{"track": "danger"}}}, Hold: scripted.NewHoldAfterCalls(1)}
	c := demo.Dial(t, danger, demotest.Calls("skip", map[string]any{"step": "outcome"}), demotest.Calls("go_to_step", map[string]any{"step": "when"}))
	c.Begin("There is a fire.")
	c.Hears("moment")
	<-danger.Hold.Reached
	c.Interrupt("One")
	if got := c.Settle(); strings.Contains(strings.Join(got.Spoken, ""), "112") {
		t.Errorf("the cut turn said %q", got.Spoken)
	}
	if got := c.Says("Hello?"); got.Spoken != nil {
		t.Errorf("a refused tool said %q", got.Spoken)
	}
	if got := c.Says("When?"); len(got.Spoken) != 1 || !strings.HasPrefix(got.Spoken[0], "It's on your screen. ") {
		t.Errorf("the silent turn said %q", got.Spoken)
	}
}

// The caller may press Submit while the model is speaking. The reference and the PIN wait
// for the next quiet spell, and the model reads in its next request that it is filed.
func TestSubmittedDuringATurn(t *testing.T) {
	held := scripted.Reply{Chunks: []string{"Take ", "your time."}, Hold: scripted.NewHold(1)}
	c := inReview.Dial(t, writeUp, held, demotest.Reply("Bye."))
	if got := c.Says("Write it up."); len(got.Spoken) != 1 || !strings.Contains(got.Spoken[0], "There was a fire. Is anything wrong") {
		t.Fatalf("the review is read back with %q", got.Spoken)
	}
	c.Begin("Let me see.")
	c.Hears("Take")
	changes(c, "case.submitted", map[string]any{"ref": "SPK-24051", "pin": "481290", "label": "x"})
	close(held.Hold.Release)
	got := c.Settle()
	if !slices.Equal(got.Spoken, []string{"Take your time."}) {
		t.Errorf("the turn said %q", got.Spoken)
	}
	if n := len(got.Configured); n != 1 || *got.Configured[0].Idle.Timeout != sayQuiet {
		t.Errorf("the quiet asked for is %+v", got.Configured)
	}
	if got := c.Idle(1); len(got.Spoken) != 1 || !strings.Contains(got.Spoken[0], "S P K, 2 4 0, 5 1. Your PIN is 4 8 1, 2 9 0.") {
		t.Errorf("the case is told with %q", got.Spoken)
	}
	c.Says("Thanks.")
	if read := demotest.Conversation(c.Requests()[2]); !strings.Contains(read, "never repeat the PIN") || !strings.Contains(read, "FILED as SPK-24051") {
		t.Errorf("the model reads %q", read)
	}
}

// A move the page never answers is told to the model, once its time is up.
func TestAMoveNobodyAnswered(t *testing.T) {
	now := time.Now()
	d := inside(demo, func(b *brain) voqalize.Brain {
		b.stage = b.newStage(func() time.Time { return now })
		return b
	})
	c := d.Dial(t, open, demotest.Reply("Yes."), demotest.Reply("No."), demotest.Calls("begin", map[string]any{"track": "hr"}), demotest.Reply("Well."))
	const told = "[Your intake.begin move did not land"
	reads := func(request int) bool {
		return strings.Contains(demotest.Conversation(c.Requests()[request]), told)
	}
	c.Says("A buyer.")
	c.Says("Well?")
	now = now.Add(time.Minute) // between two steps: no hook runs
	c.Says("Still nothing.")
	if reads(1) || !reads(2) {
		t.Errorf("before its time the model reads of it: %v; after: %v", reads(1), reads(2))
	}
	c.Says("Then HR.")
	now = now.Add(time.Minute)
	c.Idle(1) // gives it up too
	c.Says("Well?")
	if n := strings.Count(demotest.Conversation(c.Requests()[4]), told); n != 2 {
		t.Errorf("the model reads of %d moves, want 2", n)
	}
}

// A model that fails says nothing, and the call goes on.
func TestAModelThatFails(t *testing.T) {
	c := demo.Dial(t, scripted.Reply{Error: "overloaded"}, demotest.Reply("Here I am."))
	c.Says("Hi.")
	if got := c.Says("Hello?"); !slices.Equal(got.Spoken, []string{"Here I am."}) {
		t.Errorf("the next turn said %q", got.Spoken)
	}
}

// The model has to know what the brain asked in its place, or it asks again.
func TestTheModelReadsTheBrainsLine(t *testing.T) {
	c := demo.Dial(t, open, demotest.Reply("Anytime."))
	said := c.Says("A buyer takes money.").Spoken
	if len(said) != 1 || !strings.HasPrefix(said[0], landedLines[landedBegin]["en"][0]) {
		t.Fatalf("the brain said %q", said)
	}
	c.Says("Thanks.")
	if !strings.Contains(demotest.Conversation(c.Requests()[1]), said[0]) {
		t.Errorf("the model does not read %q", said[0])
	}
}

// A count that no page of ours sends does not fill the server's memory.
func TestAnAbsurdCountOfPeople(t *testing.T) {
	var b *brain
	c := inside(demo, func(made *brain) voqalize.Brain { b = made; return b }).Dial(t)
	for _, count := range []any{2, 1_000_000_000, -1} {
		changes(c, "person.changed", map[string]any{"count": count, "label": "?"})
	}
	c.Settle()
	if n := len(b.report.answers.people()); n != 2 {
		t.Errorf("%d people, want 2", n)
	}
}

func TestACallWithoutAKeyFails(t *testing.T) {
	if _, err := Brain.New(t.Context(), host.NewDeps(host.Config{}), voqalize.Identity{}); err == nil {
		t.Error("no error without an OpenAI key")
	}
}
