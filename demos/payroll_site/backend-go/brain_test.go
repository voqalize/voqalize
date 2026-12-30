package payrollsite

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
	demo       = demotest.Demo{Brain: Brain, Model: scripted.NewOpenAI}
	onCalendar = demotest.Demo{Brain: Brain, Model: scripted.NewOpenAI, Init: map[string]any{"page": "/book-demo"}}
)

func TestConformance(t *testing.T) { demo.Conformance(t) }

// hold10 holds a free slot, with all the form needs.
var hold10 = demotest.Calls("hold_slot", map[string]any{"slot_id": "2026-12-10-1000-arjun", "name": "Asha",
	"company": "Inkwell", "email": "asha@inkwell.example", "email_confirmed": true})

// dial starts a call at the moment of python.json, and pageSays sends one of the page's
// messages to it.
func dial(t *testing.T, d demotest.Demo, replies ...scripted.Reply) *demotest.Call {
	t.Setenv("PARITY_NOW", python.Now)
	return d.Dial(t, replies...)
}

func pageSays(c *demotest.Call, event string, payload map[string]any) {
	c.Message(wire.RTVITypeUIEvent, map[string]any{"event": event, "payload": payload})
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
	d.Brain = host.Brain{Name: "payroll_site", New: func(ctx context.Context, deps *host.Deps, id voqalize.Identity) (voqalize.Brain, error) {
		b, err := newBrain(ctx, deps, id)
		if err != nil {
			return nil, err
		}
		return edit(b.(*brain)), nil
	}}
	return d
}

// The visitor talks over the model: of its words the next request has what was heard, and
// the cue in them went to the page.
func TestTalkingOverTheModel(t *testing.T) {
	long := scripted.Reply{Chunks: []string{"{module: leave} Leave feeds payroll, every ", "month, and ", "never late."}, Hold: scripted.NewHold(2)}
	c := dial(t, demo, long, demotest.Reply("Sure."))
	c.Begin("Tell me about leave.")
	c.Hears("payroll,")
	c.Interrupt("Leave feeds")
	got := c.Settle()
	if len(got.Shown) != 1 || got.Shown[0].Command != "stage_cue" || strings.Contains(strings.Join(got.Spoken, ""), "{") {
		t.Errorf("the turn was %+v", got)
	}
	c.Says("Stop.")
	if read := demotest.Conversation(c.Requests()[1]); !strings.Contains(read, "Leave feeds") || strings.Contains(read, "never late") {
		t.Errorf("the model believes it said %q", read)
	}
}

// A yes said over the question still books, once.
func TestAYesOverTheQuestionBooks(t *testing.T) {
	ask := scripted.Reply{Chunks: []string{"Shall I confirm ", "Thursday at ten?"}, Hold: scripted.NewHold(1)}
	c := dial(t, onCalendar, hold10, ask, demotest.Reply("It is on its way."))
	c.Begin("Thursday at ten.")
	c.Hears("Shall I")
	c.Interrupt("Shall")
	c.Settle()
	got := c.Says("Yes!")
	if !slices.Equal(moves(got.Shown), []string{"booking.confirm"}) || !slices.Equal(got.Spoken, []string{bookingLine["en"]}) {
		t.Errorf("the yes got %+v", got)
	}
	if got := c.Says("Yes, yes."); moves(got.Shown) != nil {
		t.Errorf("a second yes got %+v", got)
	}
}

// The page's answer to a booking may come while the model is speaking. The line about it
// waits for the next quiet spell, and the model reads it in its next request.
func TestAnAnswerDuringATurn(t *testing.T) {
	held := scripted.Reply{Chunks: []string{"One moment ", "please."}, Hold: scripted.NewHold(1)}
	c := dial(t, onCalendar, hold10, demotest.Reply("Shall I?"), held, demotest.Reply("Bye."))
	c.Says("Thursday at ten.")
	c.Says("Yes.")
	c.Begin("Is it done?")
	c.Hears("One moment")
	pageSays(c, "stage_result", map[string]any{"call_ref": "c6", "move": "booking.confirm", "outcome": "applied"})
	close(held.Hold.Release)
	got := c.Settle()
	if !slices.Equal(got.Spoken, []string{"One moment please."}) {
		t.Errorf("the turn said %q", got.Spoken)
	}
	if n := len(got.Configured); n != 1 || *got.Configured[0].Idle.Timeout != sayQuiet {
		t.Errorf("the quiet asked for is %+v", got.Configured)
	}
	if got := c.Idle(1); len(got.Spoken) != 1 || !strings.Contains(got.Spoken[0], "TKD-1012-1000-AB") {
		t.Errorf("the booking is told with %q", got.Spoken)
	}
	c.Says("Thanks.")
	if read := demotest.Conversation(c.Requests()[3]); !strings.Contains(read, "Do not book again") {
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
	open := demotest.Calls("open_page", map[string]any{"page": "/tax"})
	open.Text = "Opening it."
	c := dial(t, d, open, demotest.Reply("Yes."), demotest.Reply("No."))
	c.Says("Tax.")
	c.Says("Well?")
	now = now.Add(time.Minute) // between two steps: no hook runs
	c.Says("Still nothing.")
	const told = "[Your site.go move did not land"
	if read := demotest.Conversation(c.Requests()[1]); strings.Contains(read, told) {
		t.Errorf("before its time the model reads %q", read)
	}
	if read := demotest.Conversation(c.Requests()[2]); !strings.Contains(read, told) {
		t.Errorf("after its time the model reads %q", read)
	}
}

// A model that fails says nothing, and the call goes on.
func TestAModelThatFails(t *testing.T) {
	c := dial(t, demo, scripted.Reply{Error: "overloaded"}, demotest.Reply("Here I am."))
	c.Says("Hi.")
	if got := c.Says("Hello?"); !slices.Equal(got.Spoken, []string{"Here I am."}) {
		t.Errorf("the next turn said %q", got.Spoken)
	}
}

// The brain's own line is not in the model's context, or the model learns to leave the
// saying to it.
func TestTheBrainsLineIsNotTheModels(t *testing.T) {
	c := dial(t, demo, demotest.Calls("open_page", map[string]any{"page": "/tax"}), demotest.Reply("Anytime."))
	said := c.Says("Tax.").Spoken
	if !slices.Equal(said, landedLines["open"]["en"][:1]) {
		t.Fatalf("the brain said %q", said)
	}
	c.Says("Thanks.")
	if strings.Contains(demotest.Conversation(c.Requests()[1]), said[0]) {
		t.Errorf("the model reads %q", said[0])
	}
}

func TestACallWithoutAKeyFails(t *testing.T) {
	if _, err := Brain.New(t.Context(), host.NewDeps(host.Config{}), voqalize.Identity{}); err == nil {
		t.Error("no error without an OpenAI key")
	}
}
