package belmonte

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
	// here is a guest who has a room, in the afternoon.
	here = demotest.Demo{Brain: Brain, Model: scripted.NewOpenAI,
		Init: map[string]any{"stay": map[string]any{"scenario": "arrival", "checked_in": true, "room": "1412"}}}
)

func TestConformance(t *testing.T) { demo.Conformance(t) }

func pageSays(c *demotest.Call, event string, payload map[string]any) {
	c.Message(wire.RTVITypeUIEvent, map[string]any{"event": event, "payload": payload})
}

// guest is something that the guest did in the app.
func guest(c *demotest.Call, name string, data map[string]any) {
	pageSays(c, "stage_event", map[string]any{"name": name, "by": "visitor", "data": data})
}

// answer says that a move was made.
func answer(c *demotest.Call, ref string) {
	pageSays(c, "stage_result", map[string]any{"call_ref": ref, "move": "any", "outcome": "applied"})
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
	d.Brain = host.Brain{Name: "belmonte", New: func(ctx context.Context, deps *host.Deps, id voqalize.Identity) (voqalize.Brain, error) {
		b, err := newBrain(ctx, deps, id)
		if err != nil {
			return nil, err
		}
		return edit(b.(*brain)), nil
	}}
	return d
}

// readLast is all that the model read with its last request.
func readLast(c *demotest.Call) string {
	requests := c.Requests()
	return demotest.Conversation(requests[len(requests)-1])
}

// The guest talks over the model: of its words the next request has what was heard, and
// the cue in them went to the app.
func TestTalkingOverTheModel(t *testing.T) {
	long := scripted.Reply{Chunks: []string{"{go: spa} The spa has room ", "at five, and ", "it closes at eight."}, Hold: scripted.NewHold(2)}
	c := here.Dial(t, long, demotest.Reply("Sure."))
	c.Begin("The spa?")
	c.Hears("at five,")
	c.Interrupt("The spa has")
	got := c.Settle()
	if len(got.Shown) != 1 || got.Shown[0].Command != "stage_cue" || strings.Contains(strings.Join(got.Spoken, ""), "{") {
		t.Errorf("the turn was %+v", got)
	}
	c.Says("Stop.")
	if read := readLast(c); !strings.Contains(read, "The spa has") || strings.Contains(read, "closes at eight") {
		t.Errorf("the model believes it said %q", read)
	}
}

// A guest who talks over the turn does not hear the line that the turn still owed them,
// and the next turn owes nothing of it.
func TestACutTurnOwesNothing(t *testing.T) {
	lost := demotest.Calls("show_on_map", map[string]any{"place": "Atlantis"})
	lost.Chunks, lost.Hold = []string{"Let me ", "look for it ", "on the map."}, scripted.NewHold(1)
	c := here.Dial(t, lost, demotest.Reply("Of course."))
	c.Begin("Where is Atlantis?")
	c.Hears("Let")
	c.Interrupt("Let")
	c.Settle()
	if got := c.Says("Never mind."); !slices.Equal(got.Spoken, []string{"Of course."}) {
		t.Errorf("the next turn said %q", got.Spoken)
	}
}

// What could not be done is in the model's context, or it would say it once more. The line
// for a silent turn is not, or the model learns to leave the saying to it.
func TestWhichLinesTheModelReads(t *testing.T) {
	c := here.Dial(t,
		demotest.Calls("show_on_map", map[string]any{"place": "Atlantis"}),
		demotest.Calls("show_on_map", map[string]any{"place": "golf"}),
		demotest.Reply("Anytime."))
	missed, landed := c.Says("Atlantis?").Spoken, c.Says("Golf?").Spoken
	if len(missed) != 1 || len(landed) != 1 || !strings.HasPrefix(landed[0], "Here it is on the map") {
		t.Fatalf("the brain said %q and %q", missed, landed)
	}
	c.Says("Thanks.")
	read := readLast(c)
	if n := strings.Count(read, missed[0]); n != 2 { // in the tool's result, and as said
		t.Errorf("%q is in the context %d times", missed[0], n)
	}
	if strings.Contains(read, landed[0]) {
		t.Errorf("the model reads %q", landed[0])
	}
}

// The guest presses a button while the model speaks. The line about it waits for the next
// quiet spell, and the model reads of it in its next request.
func TestAPressDuringATurn(t *testing.T) {
	held := scripted.Reply{Chunks: []string{"One moment ", "please."}, Hold: scripted.NewHold(1)}
	c := here.Dial(t, held, demotest.Reply("Bye."))
	c.Begin("Is it done?")
	c.Hears("One moment")
	guest(c, "visitor.added", map[string]any{"label": "Sam"})
	close(held.Hold.Release)
	got := c.Settle()
	if !slices.Equal(got.Spoken, []string{"One moment please."}) {
		t.Errorf("the turn said %q", got.Spoken)
	}
	if n := len(got.Configured); n != 1 || *got.Configured[0].Idle.Timeout != sayQuiet {
		t.Errorf("the quiet asked for is %+v", got.Configured)
	}
	if got := c.Idle(1); len(got.Spoken) != 1 || !strings.HasPrefix(got.Spoken[0], "They're on the list") {
		t.Errorf("the visitor is told with %q", got.Spoken)
	}
	c.Says("Thanks.")
	if read := readLast(c); !strings.Contains(read, "[The guest pressed Add visitor: Sam.]") {
		t.Errorf("the model reads %q", read)
	}
}

// A move that the app never answers is told to the model, once its time is up. So is one
// that waited behind it.
func TestAMoveNobodyAnswered(t *testing.T) {
	now := time.Now()
	d := inside(here, func(b *brain) voqalize.Brain {
		b.stage = b.newStage(func() time.Time { return now })
		return b
	})
	bill := demotest.Calls("express_checkout", nil)
	bill.Text = "Check out now, then."
	c := d.Dial(t, bill, demotest.Reply("Yes."), demotest.Reply("No."))
	c.Says("I'm off.")
	c.Says("Well?")
	now = now.Add(time.Minute) // between two steps: no hook runs
	c.Says("Still nothing.")
	const told = "[Your checkout.open move did not happen on screen"
	if read := demotest.Conversation(c.Requests()[1]); strings.Contains(read, told) {
		t.Errorf("before its time the model reads %q", read)
	}
	if read := readLast(c); !strings.Contains(read, told) {
		t.Errorf("after its time the model reads %q", read)
	}
}

// A quiet spell gives up on it too, though it says nothing.
func TestAQuietSpellGivesUpOnAMove(t *testing.T) {
	now := time.Now()
	d := inside(here, func(b *brain) voqalize.Brain {
		b.stage = b.newStage(func() time.Time { return now })
		return b
	})
	c := d.Dial(t, demotest.Calls("express_checkout", nil), demotest.Reply("No."))
	c.Says("I'm off.")
	now = now.Add(time.Minute)
	if got := c.Idle(1); got.Spoken != nil || len(got.Configured) != 1 || *got.Configured[0].Idle.Timeout != idleQuiet {
		t.Errorf("the quiet spell got %+v", got)
	}
	now = now.Add(-time.Minute)
	c.Says("Well?")
	if read := readLast(c); !strings.Contains(read, "[Your checkout.open move did not happen") {
		t.Errorf("the model reads %q", read)
	}
}

// A model that fails says nothing, and the call goes on.
func TestAModelThatFails(t *testing.T) {
	c := here.Dial(t, scripted.Reply{Error: "overloaded"}, demotest.Reply("Here I am."))
	c.Says("Hi.")
	if got := c.Says("Hello?"); !slices.Equal(got.Spoken, []string{"Here I am."}) {
		t.Errorf("the next turn said %q", got.Spoken)
	}
}

func TestACallWithoutAKeyFails(t *testing.T) {
	if _, err := Brain.New(t.Context(), host.NewDeps(host.Config{}), voqalize.Identity{}); err == nil {
		t.Error("no error without an OpenAI key")
	}
}

// What a page may send that no page of ours does. Nothing of it ends a call.
func TestAnAppThatSendsNonsense(t *testing.T) {
	odd := []any{nil, true, 7, 1.5, "", "x", []any{1, nil, map[string]any{}}, map[string]any{"a": 1}}
	for _, v := range odd {
		stay := map[string]any{}
		for _, field := range []string{"scenario", "checked_in", "room", "checkin", "carts", "charges", "disputes", "late", "visitors"} {
			stay[field] = v
		}
		d := demo
		d.Init = map[string]any{"page": v, "lang": v, "stay": stay}
		c := d.Dial(t, demotest.Reply("Yes?"))
		for _, name := range []string{"stay.page", "stay.scenario", "checkin.prefs", "checkin.early", "cart.changed", "order.placed",
			"spa.booked", "visitor.decided", "late.requested", "checkin.done", "folio.disputed"} {
			guest(c, name, map[string]any{"field": "arrival", "value": v, "id": v, "outlet": v, "qty": v, "total": v, "label": v, "choices": v})
			c.Settle()
		}
		if got := c.Says("Hello?"); !slices.Equal(got.Spoken, []string{"Yes?"}) {
			t.Errorf("after %v everywhere the turn said %q", v, got.Spoken)
		}
	}
}
