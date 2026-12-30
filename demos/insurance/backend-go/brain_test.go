package insurance

import (
	"fmt"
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
	demo    = demotest.Demo{Brain: Brain, Model: scripted.NewOpenAI}
	onClaim = demotest.Demo{Brain: Brain, Model: scripted.NewOpenAI, Init: map[string]any{"landing": "/claim"}}
)

func TestConformance(t *testing.T) { demo.Conformance(t) }

func TestTheFallbackLine(t *testing.T) {
	demo.FallbackLine(t, demotest.Calls("mark_clause", map[string]any{"policy_id": "car-2026", "clause_id": "2.3", "verdict": "covered"}),
		lines["clause"]["en"])
}

// dial starts a call at the moment of python.json, and pageSays sends one of the page's
// messages to it.
func dial(t *testing.T, d demotest.Demo, replies ...scripted.Reply) *demotest.Call {
	t.Setenv("PARITY_NOW", python.Now)
	return d.Dial(t, replies...)
}

func pageSays(c *demotest.Call, event string, payload map[string]any) {
	c.Message(wire.RTVITypeUIEvent, map[string]any{"event": event, "payload": payload})
}

// changed is the page's report of a change that the customer made.
func changed(c *demotest.Call, name string, data map[string]any) {
	pageSays(c, "stage_event", map[string]any{"name": name, "by": "visitor", "data": data})
}

// started is a health claim, and fills are answers to it.
var started = demotest.Calls("start_claim", map[string]any{"claim_type": "health", "policy_id": "health-2026"})

func fills(answers ...string) scripted.Reply {
	var list []any
	for i := 0; i < len(answers); i += 2 {
		list = append(list, map[string]any{"field": answers[i], "value": answers[i+1]})
	}
	return demotest.Calls("fill_claim", map[string]any{"answers": list})
}

// moves are the Stage moves shown, each with its field, value, section or page.
func moves(shown []demotest.Command) (all []string) {
	for _, s := range shown {
		move := s.Payload["move"].(string)
		args := s.Payload["args"].(map[string]any)
		for _, name := range []string{"field", "value", "section", "page", "language"} {
			if v, ok := args[name].(string); ok {
				move += " " + v
			}
		}
		all = append(all, move)
	}
	return all
}

// lastRead is all that the model was sent last: what was said and what the tools returned.
func lastRead(c *demotest.Call) string {
	requests := c.Requests()
	last := requests[len(requests)-1]
	return demotest.Conversation(last) + fmt.Sprint(demotest.Results(last)...)
}

// The customer talks over the model: the next request has only what was heard.
func TestTalkingOverTheModel(t *testing.T) {
	long := scripted.Reply{Chunks: []string{"We cover cars, ", "homes and ", "trips."}, Hold: scripted.NewHold(2)}
	c := dial(t, demo, long, demotest.Reply("Sure."))
	c.Begin("What do you cover?")
	c.Hears("homes")
	c.Interrupt("We cover")
	c.Settle()
	c.Says("Stop.")
	if read := lastRead(c); !strings.Contains(read, "We cover") || strings.Contains(read, "homes") {
		t.Errorf("the model believes it said %q", read)
	}
}

// The customer talks over a turn whose tool has run. What it filled in stays, on the page
// and in the brain, and the line that the tool left goes with the turn.
func TestTalkingOverATurnWhoseToolHasRun(t *testing.T) {
	cut := fills("patient_member", "aarav")
	cut.Hold = scripted.NewHoldAfterCalls(1)
	c := dial(t, onClaim, started, demotest.Reply("Who is it?"), cut, fills("claim_mode", "cashless"), demotest.Reply("Good."))
	c.Says("A health claim.")
	c.Begin("Aarav.")
	c.Sees("stage_move")
	c.Interrupt("")
	if got := c.Settle(); len(got.Spoken) != 0 || !slices.Equal(moves(got.Shown), []string{"claim.fill patient_member aarav"}) {
		t.Errorf("the turn was %+v", got)
	}
	if got := c.Says("Cashless."); !slices.Equal(got.Spoken, []string{"Good."}) {
		t.Errorf("the next turn said %q", got.Spoken)
	}
	if read := lastRead(c); !strings.Contains(read, "Already on the form (never ask for these again): contact_phone = 98220 14521; "+
		"contact_email = rohan.kulkarni@example.com; policy_id = Chhatri Health Plus") || !strings.Contains(read, "patient_member = Aarav Kulkarni") {
		t.Errorf("the model reads %q", read)
	}
}

// The customer talks over a quiet spell in which the model speaks up. It is not asked
// about the same thing again.
func TestTalkingOverAQuietSpell(t *testing.T) {
	thanks := scripted.Reply{Chunks: []string{"Thank you. ", "A surveyor will call."}, Hold: scripted.NewHold(1)}
	c := dial(t, onClaim, thanks, demotest.Reply("All right."))
	changed(c, "claim.submitted", map[string]any{"reference": "CLM-M-7"})
	c.Settle()
	c.BeginIdle(1)
	c.Hears("Thank you.")
	c.Interrupt("Thank")
	c.Settle()
	if got := c.Idle(1); got.Spoken != nil {
		t.Errorf("the next quiet spell said %q", got.Spoken)
	}
	c.Says("Wait.")
	if read := lastRead(c); !strings.Contains(read, "Thank\n") || strings.Contains(read, "Thank you") || strings.Contains(read, "A surveyor will call.\n") {
		t.Errorf("the model reads %q", read)
	}
}

// The page refuses a move while the model speaks. The turn goes on, and the next quiet
// spell is soon, for the model to say what did not go through.
func TestARefusalDuringATurn(t *testing.T) {
	held := scripted.Reply{Chunks: []string{"One moment ", "please."}, Hold: scripted.NewHold(1)}
	c := dial(t, demo, demotest.Calls("go_to", map[string]any{"page": "quote"}), demotest.Reply("Here."), held, demotest.Reply("It did not open."))
	c.Says("Quotes.")
	c.Begin("Well?")
	c.Hears("One moment")
	pageSays(c, "stage_result", map[string]any{"call_ref": "c1", "move": "site.go", "outcome": "failed", "detail": "no page"})
	close(held.Hold.Release)
	got := c.Settle()
	if !slices.Equal(got.Spoken, []string{"One moment please."}) || len(got.Configured) != 1 || *got.Configured[0].Idle.Timeout != talkQuiet {
		t.Errorf("the turn was %+v", got)
	}
	if got := c.Idle(1); !slices.Equal(got.Spoken, []string{"It did not open."}) {
		t.Errorf("the quiet spell said %q", got.Spoken)
	}
	if read := lastRead(c); !strings.Contains(read, "[The screen did not do site.go: no page. Never say it did.]") {
		t.Errorf("the model reads %q", read)
	}
}

// A move the page never answers is given up in its time, at the next turn or the next quiet
// spell, and nothing is said of it. From then on it no longer keeps a promise that the
// agent makes.
func TestAMoveNobodyAnswered(t *testing.T) {
	for _, quiet := range []bool{false, true} {
		now := time.Now()
		d := demotest.Inside(demo, func(b *brain) voqalize.Brain {
			b.stage = b.newStage(func() time.Time { return now })
			return b
		})
		promise := demotest.Reply("I am opening the page now.")
		c := dial(t, d, demotest.Calls("go_to", map[string]any{"page": "quote"}), demotest.Reply("Here."), promise, promise, demotest.Reply("Oh."))
		c.Says("Quotes.")
		c.Says("Well?")
		if quiet {
			changed(c, "claim.submitted", map[string]any{"reference": "CLM-M-7"})
			c.Settle()
		}
		now = now.Add(time.Minute) // between two steps: no hook runs
		if quiet {
			c.Idle(1)
		} else {
			c.Says("Still nothing.")
		}
		const told = "but made no matching tool call"
		if read := lastRead(c); strings.Contains(read, told) || strings.Contains(read, "did not do") {
			t.Errorf("the model reads %q", read)
		}
		c.Says("Hm.")
		if read := lastRead(c); !strings.Contains(read, told) {
			t.Errorf("quiet %v: after its time the model reads %q", quiet, read)
		}
	}
}

// The line that a tool left is the model's to know: it asked the question.
func TestTheOwedLineIsTheModels(t *testing.T) {
	c := dial(t, onClaim, started, demotest.Reply(""), demotest.Reply("Right."))
	said := c.Says("A health claim.").Spoken
	if len(said) != 1 || !strings.HasSuffix(said[0], fieldAsk["patient_member"]["en"]) {
		t.Fatalf("the brain said %q", said)
	}
	c.Says("Hm.")
	if read := lastRead(c); !strings.Contains(read, said[0]) {
		t.Errorf("the model reads %q", read)
	}
}

func TestACallWithoutAKeyFails(t *testing.T) {
	if _, err := Brain.New(t.Context(), host.NewDeps(host.Config{}), voqalize.Identity{}); err == nil {
		t.Error("no error without an OpenAI key")
	}
}
