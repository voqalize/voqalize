package holidays

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
	"github.com/voqalize/voqalize/go/brainkit/scripted"

	"github.com/voqalize/voqalize/demos/holidays/backend-go/trip"
)

// bali is a brief that is complete, and flown the same with its flight.
var (
	bali = map[string]any{"from_city": "DEL", "destination": "bali", "start_date": "2027-02-12", "nights": 6,
		"adults": 2, "style": "honeymoon", "split": []int{3, 3}}
	withFlight = map[string]any{"from_city": "DEL", "destination": "bali", "start_date": "2027-02-12", "nights": 6,
		"adults": 2, "style": "honeymoon", "split": []int{3, 3}, "flight_id": "DEL-bali-1"}
)

var (
	demo    = demotest.Demo{Brain: Brain, Model: scripted.NewOpenAI}
	briefed = demotest.Demo{Brain: Brain, Model: scripted.NewOpenAI, Init: map[string]any{"trip": bali}}
	flown   = demotest.Demo{Brain: Brain, Model: scripted.NewOpenAI, Init: map[string]any{"trip": withFlight}}
)

func TestConformance(t *testing.T) { demo.Conformance(t) }

func TestAMoveMadeInSilence(t *testing.T) {
	ready := map[string]any{"hotels": map[string]any{
		"ubud":     map[string]any{"hotel_id": "sayan-ridge", "room_id": "pool-villa"},
		"seminyak": map[string]any{"hotel_id": "seminyak-shore", "room_id": "ocean"},
	}}
	for k, v := range withFlight {
		ready[k] = v
	}
	d := demo
	d.Init = map[string]any{"trip": ready}
	d.FallbackLine(t, demotest.Calls("go_to_checkout", nil), "Here's the review page. Check the details and press Pay when you're ready.")
}

func pageSays(c *demotest.Call, event string, payload map[string]any) {
	c.Message(wire.RTVITypeUIEvent, map[string]any{"event": event, "payload": payload})
}

// byHand is something that the visitor did on the page.
func byHand(c *demotest.Call, name string, data map[string]any) {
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

// readLast is all that the model read with its last request.
func readLast(c *demotest.Call) string {
	requests := c.Requests()
	return demotest.Conversation(requests[len(requests)-1])
}

// The visitor talks over the model: of its words the next request has what was heard, and
// the cue in them went to the page.
func TestTalkingOverTheModel(t *testing.T) {
	long := scripted.Reply{Chunks: []string{"{show: total} The flights are ", "all good, and ", "one is nonstop."}, Hold: scripted.NewHold(2)}
	c := briefed.Dial(t, long, demotest.Reply("Sure."))
	c.Begin("Flights?")
	c.Hears("all good,")
	c.Interrupt("The flights")
	got := c.Settle()
	if len(got.Shown) != 1 || got.Shown[0].Command != "stage_cue" || strings.Contains(strings.Join(got.Spoken, ""), "{") {
		t.Errorf("the turn was %+v", got)
	}
	c.Says("Stop.")
	if read := readLast(c); !strings.Contains(read, "The flights") || strings.Contains(read, "nonstop.\"") {
		t.Errorf("the model believes it said %q", read)
	}
}

// A visitor who talks over a pick does not hear the line that the turn still owed. The pick
// is made, on the page and in what the model reads next, and is not owed again.
func TestACutTurnOwesNothing(t *testing.T) {
	picked := demotest.Calls("choose_flight", map[string]any{"choice": "1"})
	picked.Chunks, picked.Hold = []string{"It is ", "in."}, scripted.NewHoldAfterCalls(1)
	c := briefed.Dial(t, picked, demotest.Reply("Of course."))
	c.Begin("The first.")
	c.Sees("stage_move")
	c.Interrupt("It")
	if got := c.Settle(); !slices.Equal(moves(got.Shown), []string{"trip.flight"}) || strings.Contains(strings.Join(got.Spoken, ""), "fun part") {
		t.Errorf("the turn was %+v", got)
	}
	if got := c.Says("Wait."); !slices.Equal(got.Spoken, []string{"Of course."}) {
		t.Errorf("the next turn said %q", got.Spoken)
	}
	if read := readLast(c); !strings.Contains(read, " Flight: ") {
		t.Errorf("the model reads %q", read)
	}
}

// The brain's own line is in the model's context, or it would offer the same once more.
func TestTheModelReadsWhatTheBrainSaid(t *testing.T) {
	c := flown.Dial(t, demotest.Calls("choose_hotel", map[string]any{"hotel": "Atlantis"}), demotest.Reply("Anytime."))
	said := c.Says("Atlantis.").Spoken
	if len(said) != 1 {
		t.Fatalf("the brain said %q", said)
	}
	c.Says("Thanks.")
	if read := readLast(c); !strings.Contains(read, said[0]) {
		t.Errorf("%q is not in %q", said[0], read)
	}
}

// The visitor picks by hand while the model speaks. The line about it waits for the next
// quiet spell, and the model reads of it in its next request.
func TestAPickByHandDuringATurn(t *testing.T) {
	held := scripted.Reply{Chunks: []string{"One moment, I will ", "look."}, Hold: scripted.NewHold(1)}
	c := briefed.Dial(t, held, demotest.Reply("Bye."))
	c.Begin("Which one?")
	c.Hears("One moment,")
	byHand(c, "trip.flight_picked", map[string]any{"flight_id": "DEL-bali-2", "label": "that one"})
	close(held.Hold.Release)
	got := c.Settle()
	if !slices.Equal(got.Spoken, []string{"One moment, I will look."}) {
		t.Errorf("the turn said %q", got.Spoken)
	}
	if n := len(got.Configured); n != 1 || *got.Configured[0].Idle.Timeout != sayQuiet {
		t.Errorf("the quiet asked for is %+v", got.Configured)
	}
	if got := c.Idle(1); len(got.Spoken) != 1 || !strings.HasSuffix(got.Spoken[0], "is in. Shall I show you where to stay in Ubud?") {
		t.Errorf("the pick is told with %q", got.Spoken)
	}
	c.Says("Thanks.")
	if read := readLast(c); !strings.Contains(read, "The visitor picked the flight that one") {
		t.Errorf("the model reads %q", read)
	}
}

// What the visitor says takes the place of the line that waited for them to be quiet.
func TestAVisitorWhoSpeaksIsOwedNothing(t *testing.T) {
	c := briefed.Dial(t, demotest.Reply("Sure."))
	byHand(c, "trip.flight_picked", map[string]any{"flight_id": "DEL-bali-2", "label": "that one"})
	c.Settle()
	c.Says("That one.")
	if got := c.Idle(1).Spoken; got != nil {
		t.Errorf("the brain still said %q", got)
	}
}

// A move that the page never answers is told to the model, once its time is up.
func TestAMoveNobodyAnswered(t *testing.T) {
	now := time.Now()
	d := demotest.Inside(briefed, func(b *brain) voqalize.Brain {
		b.stage = b.newStage(func() time.Time { return now })
		return b
	})
	show := demotest.Calls("show_flights", nil)
	c := d.Dial(t, show, demotest.Reply("Two of them."), demotest.Reply("Yes."), demotest.Reply("No."))
	c.Says("Flights.")
	c.Says("Well?")
	const told = "[Your trip.flights move did not happen on screen"
	if read := readLast(c); strings.Contains(read, told) {
		t.Errorf("before its time the model reads %q", read)
	}
	now = now.Add(time.Minute) // between two steps: no hook runs
	c.Says("Still nothing.")
	if read := readLast(c); !strings.Contains(read, told) {
		t.Errorf("after its time the model reads %q", read)
	}
}

// So does a quiet spell, for the turn after it.
func TestAMoveNobodyAnsweredInSilence(t *testing.T) {
	now := time.Now()
	d := demotest.Inside(briefed, func(b *brain) voqalize.Brain {
		b.stage = b.newStage(func() time.Time { return now })
		return b
	})
	c := d.Dial(t, demotest.Calls("show_flights", nil), demotest.Reply("Two of them."), demotest.Reply("No."))
	c.Says("Flights.")
	now = now.Add(time.Minute)
	c.Idle(1)
	now = now.Add(-time.Minute) // only the quiet spell can have seen it
	c.Says("Hm.")
	if read := readLast(c); !strings.Contains(read, "[Your trip.flights move did not happen on screen") {
		t.Errorf("the model reads %q", read)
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

// Python raises for these too, but with the text in its error.
func TestAYearAndNoMonth(t *testing.T) {
	for _, said := range []string{"2027-Q1", "2027 ab"} {
		if _, ok, err := departureSaid(said, today()); ok || err == nil || strings.Contains(err.Error(), said[5:]) {
			t.Errorf("%q: %v, %v", said, ok, err)
		}
	}
}

// Two things of one name would be one to the visitor, and Python keeps the last of them.
func TestNamesAreOne(t *testing.T) {
	for _, d := range trip.Destinations {
		seen := map[string]bool{}
		for _, c := range d.Cities {
			names := []string{c.Name}
			for _, h := range c.Hotels {
				names = append(names, h.Name)
			}
			for _, a := range c.Activities {
				names = append(names, a.Name)
			}
			for _, n := range names {
				if seen[n] && n != d.Name {
					t.Errorf("%s has two of %q", d.ID, n)
				}
				seen[n] = true
			}
		}
	}
}
