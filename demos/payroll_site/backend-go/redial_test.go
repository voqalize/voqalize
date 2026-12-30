package payrollsite

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
	"github.com/voqalize/voqalize/go/brainkit/host"
	"github.com/voqalize/voqalize/go/brainkit/scripted"
)

// A socket may drop more than once in a call. Every new brain goes on with the slot that
// is held, the page and the language, greets nobody, and moves the page on its own socket.
//
// The Python brain does not after the second drop: its Stage still sends to the socket of
// the first redial, so the page gets nothing. That is not kept.
func TestACallOutlivesEveryDrop(t *testing.T) {
	c := dial(t, demo, hold10, demotest.Reply("पक्का कर दूँ?"),
		demotest.Calls("open_page", map[string]any{"page": "/tax"}), demotest.Reply("Asha."))
	pageSays(c, "stage_event", map[string]any{"name": "screen.viewed", "by": "visitor", "data": map[string]any{"path": "/book-demo", "title": "Book a demo"}})
	pageSays(c, "language_requested", map[string]any{"language": "hi"})
	c.Settle()
	c.Idle(1)
	c.Says("Thursday at ten.")
	for range 3 {
		got := c.Redial()
		if len(got.Spoken) != 0 || len(got.Configured) != 1 {
			t.Fatalf("a redial opens with %+v", got)
		}
		if cfg := got.Configured[0]; *cfg.STT.Language != "hi" || *cfg.TTS.Language != "hi" || !*cfg.Redial.Enabled {
			t.Errorf("a redial configures %+v", cfg)
		}
	}
	got := c.Says("Yes.")
	if !slices.Equal(moves(got.Shown), []string{"booking.confirm"}) || !slices.Equal(got.Spoken, []string{bookingLine["hi"]}) {
		t.Fatalf("the yes got %+v", got)
	}
	c.Redial()
	pageSays(c, "stage_result", map[string]any{"call_ref": got.Shown[0].Payload["call_ref"], "move": "booking.confirm", "outcome": "applied"})
	c.Settle()
	if got := c.Idle(1); len(got.Spoken) != 1 || !strings.Contains(got.Spoken[0], "TKD-1012-1000-AB") {
		t.Errorf("the booking is told with %q", got.Spoken)
	}
	if got := c.Says("Show me tax."); !slices.Equal(moves(got.Shown), []string{"site.go"}) {
		t.Errorf("a tool after a redial showed %+v", got)
	}
	c.Says("Who am I?")
	requests := c.Requests()
	if read := demotest.Conversation(requests[len(requests)-1]); !strings.Contains(read, "Thursday at ten.") {
		t.Errorf("the model has lost the start of the call: %q", read)
	}
}

// The socket drops while the model speaks. What it had said stays as it is, and the
// finalizes of the new socket are for the new socket's words.
func TestADropWhileTheModelSpeaks(t *testing.T) {
	cut := scripted.Reply{Chunks: []string{"First of all, ", "never said."}, Hold: scripted.NewHold(1)}
	next := scripted.Reply{Chunks: []string{"Second, a ", "long answer."}, Hold: scripted.NewHold(1)}
	c := dial(t, demo, cut, next, demotest.Reply("Third."))
	c.Begin("Hello.")
	c.Hears("First of")
	c.Redial()
	c.Begin("Go on.")
	c.Hears("Second,")
	c.Interrupt("Second")
	c.Settle()
	c.Says("And?")
	read := demotest.Conversation(c.Requests()[2])
	if !strings.Contains(read, "First of all") || !strings.Contains(read, "Second") || strings.Contains(read, "Second, a") {
		t.Errorf("the model believes it said %q", read)
	}
}

// Another call finds nothing of this one.
func TestCallsShareNothing(t *testing.T) {
	first := dial(t, onCalendar, hold10, demotest.Reply("Shall I?"))
	first.Says("Thursday at ten.")
	second := dial(t, onCalendar, demotest.Reply("Yes to what?"))
	if got := second.Says("Yes."); moves(got.Shown) != nil || !slices.Equal(got.Spoken, []string{"Yes to what?"}) {
		t.Errorf("a yes in another call got %+v", got)
	}
}

// old is a Voqalize that cannot dial again: one connection, on which the brain gets no
// more than the start of the session.
type old struct {
	start  []byte
	first  chan wire.Frame
	closed context.Context
}

func (o *old) Recv(context.Context) ([]byte, error) {
	if start := o.start; start != nil {
		o.start = nil
		return start, nil
	}
	<-o.closed.Done()
	return nil, o.closed.Err()
}

func (o *old) Send(_ context.Context, data []byte) error {
	f, err := wire.WireSerializer{}.Deserialize(data)
	if err != nil {
		return err
	}
	select {
	case o.first <- f:
	default:
	}
	return nil
}

// Where redial is not offered, asking for it fails the start of the call.
func TestRedialIsAskedOnlyWhereItIsOffered(t *testing.T) {
	ctx, hangUp := context.WithCancel(t.Context())
	defer hangUp()
	start, err := wire.WireSerializer{}.Serialize(&wire.SessionStartFrame{SessionID: "old", TurnID: 1,
		WireVersion: wire.WireVersion, Capabilities: []wire.Capability{wire.CapabilityStringConfig}})
	if err != nil {
		t.Fatal(err)
	}
	line := &old{start: start, first: make(chan wire.Frame, 1), closed: ctx}
	deps := host.NewDeps(host.Config{OpenAIAPIKey: "test"})
	over := make(chan struct{})
	go func() {
		defer close(over)
		_ = voqalize.RunSession(ctx, line, func(ctx context.Context, id voqalize.Identity) (voqalize.Brain, error) {
			return Brain.New(ctx, deps, id)
		}, voqalize.RunOptions{SessionID: "old", AllowUnverified: true})
	}()
	got, ok := (<-line.first).(*wire.ConfigureFrame)
	if !ok || got.Config.Redial != nil || *got.Config.TTS.Language != "en" {
		t.Errorf("the call opens with %+v", got)
	}
	hangUp()
	<-over
}
