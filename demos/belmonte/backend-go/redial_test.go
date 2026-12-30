package belmonte

import (
	"strings"
	"testing"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
	"github.com/voqalize/voqalize/go/brainkit/scripted"
)

// A socket may drop more than once in a call. Every new brain goes on with the order, the
// line that was owed and the conversation, greets nobody, and moves the app on its own
// socket.
//
// The Python brain does not after the second drop: its Stage still sends to the socket of
// the first redial, so the app gets nothing. That is not kept.
func TestACallOutlivesEveryDrop(t *testing.T) {
	c := here.Dial(t, demotest.Calls("add_to_order", map[string]any{"outlet": "bar", "item": "Bay mule"}),
		demotest.Calls("remove_from_order", map[string]any{"outlet": "bar", "item": "Bay mule"}), demotest.Reply("Yes."))
	c.Says("A bay mule, please.")
	answer(c, "c1")
	guest(c, "visitor.added", map[string]any{"label": "Sam"})
	c.Settle()
	for range 3 {
		got := c.Redial()
		if len(got.Spoken) != 0 || len(got.Configured) != 1 || !*got.Configured[0].Redial.Enabled {
			t.Fatalf("a redial opens with %+v", got)
		}
	}
	if got := c.Idle(1); len(got.Spoken) != 1 || !strings.HasPrefix(got.Spoken[0], "They're on the list") {
		t.Errorf("the line that was owed is %q", got.Spoken)
	}
	if got := c.Says("Take it off."); len(moves(got.Shown)) != 1 || got.Shown[0].Payload["args"].(map[string]any)["item_id"] != "bay-mule" {
		t.Errorf("a tool after a redial showed %+v", got)
	}
	c.Says("Anything left?")
	if read := readLast(c); !strings.Contains(read, "A bay mule, please.") || strings.Contains(read[strings.LastIndex(read, "[Stay now"):], "Bay mule") {
		t.Errorf("the model has lost the start of the call: %q", read)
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

// Another call finds nothing of this one, though both read the same hotel.
func TestCallsShareNothing(t *testing.T) {
	first := here.Dial(t, demotest.Calls("add_to_order", map[string]any{"outlet": "bar", "item": "Bay mule"}))
	first.Says("A bay mule.")
	guest(first, "late.requested", map[string]any{"value": "13:00", "total": 40, "label": "1:00 PM"})
	guest(first, "folio.disputed", map[string]any{"id": "deposit"})
	guest(first, "visitor.decided", map[string]any{"id": "v-chen", "value": "approved"})
	first.Settle()
	second := here.Dial(t, demotest.Reply("Nothing yet."))
	second.Says("What have I ordered?")
	read := readLast(second)
	for _, theirs := range []string{"Bay mule", "requested until", "under review"} {
		if strings.Contains(read, theirs) {
			t.Errorf("the other call reads %q: %s", theirs, read)
		}
	}
	if !strings.Contains(read, "Priya Chen") {
		t.Errorf("the other call has lost a visitor: %s", read)
	}
}
