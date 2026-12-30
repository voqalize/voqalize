package holidays

import (
	"strings"
	"testing"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
	"github.com/voqalize/voqalize/go/brainkit/scripted"
)

// A socket may drop more than once in a call. Every new brain goes on with the trip, the
// line that was owed and the conversation, greets nobody, and moves the page on its own
// socket.
func TestACallOutlivesEveryDrop(t *testing.T) {
	c := briefed.Dial(t, demotest.Calls("show_flights", nil), demotest.Reply("Two of them."),
		demotest.Calls("choose_hotel", map[string]any{"hotel": "Sayan Ridge"}), demotest.Reply("Yes."))
	c.Says("Which flights are there?")
	answer(c, "c1")
	byHand(c, "trip.flight_picked", map[string]any{"flight_id": "DEL-bali-2", "label": "that one"})
	c.Settle()
	for range 3 {
		got := c.Redial()
		if len(got.Spoken) != 0 || len(got.Configured) != 1 || !*got.Configured[0].Redial.Enabled {
			t.Fatalf("a redial opens with %+v", got)
		}
	}
	if got := c.Idle(1); len(got.Spoken) != 1 || !strings.HasSuffix(got.Spoken[0], "Shall I show you where to stay in Ubud?") {
		t.Errorf("the line that was owed is %q", got.Spoken)
	}
	if got := moves(c.Says("Sayan Ridge.").Shown); len(got) != 1 || got[0] != "trip.hotel" {
		t.Errorf("a tool after a redial made %v", got)
	}
	c.Says("Anything left?")
	if read := readLast(c); !strings.Contains(read, "Which flights are there?") || !strings.Contains(read, "Ubud: Sayan Ridge Villas") {
		t.Errorf("the model has lost the call: %q", read)
	}
}

// The socket drops while the model speaks. What it had said stays as it is, and the
// finalizes of the new socket are for the new socket's words.
func TestADropWhileTheModelSpeaks(t *testing.T) {
	cut := scripted.Reply{Chunks: []string{"First of all, the ", "never said."}, Hold: scripted.NewHold(1)}
	next := scripted.Reply{Chunks: []string{"Second, a rather ", "long answer."}, Hold: scripted.NewHold(1)}
	c := demo.Dial(t, cut, next, demotest.Reply("Third."))
	c.Begin("Hello.")
	c.Hears("First of")
	c.Redial()
	c.Begin("Go on.")
	c.Hears("Second,")
	c.Interrupt("Second")
	c.Settle()
	c.Says("And?")
	read := readLast(c)
	if !strings.Contains(read, "First of all") || !strings.Contains(read, "Second") || strings.Contains(read, "Second, a") {
		t.Errorf("the model believes it said %q", read)
	}
}

// Another call finds nothing of this one, though both read the same inventory.
func TestCallsShareNothing(t *testing.T) {
	first := briefed.Dial(t, demotest.Calls("build_package", nil), demotest.Reply("Here it is."))
	first.Says("Build it.")
	byHand(first, "trip.nights_changed", map[string]any{"split": []int{6, 0}})
	first.Settle()
	second := briefed.Dial(t, demotest.Reply("Nothing yet."))
	second.Says("What have I got?")
	read := readLast(second)
	if strings.Contains(read, "Flight:") || strings.Contains(read, "Activities:") || !strings.Contains(read, "Nights: Ubud 3, Seminyak 3.") {
		t.Errorf("the other call reads %q", read)
	}
}
