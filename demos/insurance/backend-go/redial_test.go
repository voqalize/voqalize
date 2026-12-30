package insurance

import (
	"context"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
	"github.com/voqalize/voqalize/go/brainkit/host"
	"github.com/voqalize/voqalize/go/brainkit/scripted"
)

// A socket may drop more than once in a call. Every new brain goes on with the claim, the
// page and the language, greets nobody, and moves the page on its own socket.
//
// The Python brain does not after the second drop: its Stage still sends to the socket of
// the first redial, so the page gets nothing. That is not kept.
func TestACallOutlivesEveryDrop(t *testing.T) {
	c := dial(t, demo, started, demotest.Reply("मरीज़ कौन है?"), fills("patient_member", "aarav"), demotest.Reply("ठीक है।"),
		demotest.Calls("go_to", map[string]any{"page": "home"}), demotest.Reply("आरव।"))
	changed(c, "site.language_chosen", map[string]any{"language": "hi"})
	c.Settle()
	c.Idle(1)
	c.Says("A health claim.")
	for range 3 {
		got := c.Redial()
		if len(got.Spoken) != 0 || len(got.Configured) != 1 {
			t.Fatalf("a redial opens with %+v", got)
		}
		if cfg := got.Configured[0]; *cfg.STT.Language != "hi" || *cfg.TTS.Language != "hi" || !*cfg.Redial.Enabled || *cfg.Idle.Timeout != idleQuiet {
			t.Errorf("a redial configures %+v", cfg)
		}
	}
	if got := moves(c.Says("Aarav.").Shown); !slices.Equal(got, []string{"claim.fill patient_member aarav"}) {
		t.Fatalf("a tool after three drops showed %v", got)
	}
	c.Redial()
	pageSays(c, "stage_result", map[string]any{"call_ref": "c2", "move": "claim.fill", "outcome": "failed", "detail": "no such name"})
	if got := c.Settle(); len(got.Configured) != 1 || *got.Configured[0].Idle.Timeout != talkQuiet {
		t.Errorf("an answer to a move of the old socket got %+v", got)
	}
	if got := moves(c.Says("Home.").Shown); !slices.Equal(got, []string{"site.go home"}) {
		t.Errorf("a tool after a redial showed %v", got)
	}
	read := lastRead(c)
	if !strings.Contains(read, "A health claim.") || strings.Count(read, "[Today is") != 1 {
		t.Errorf("the model has lost the start of the call, or has it twice: %q", read)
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
	first := dial(t, onClaim, started, demotest.Reply("Who is it?"))
	first.Says("A health claim.")
	second := dial(t, onClaim, fills("patient_member", "aarav"), demotest.Reply("Which claim?"))
	if got := second.Says("Aarav."); got.Shown != nil {
		t.Errorf("another call showed %+v", got)
	}
	if read := lastRead(second); !strings.Contains(read, noClaim) {
		t.Errorf("the model reads %q", read)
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

// A call whose socket dropped is let go when Voqalize has stopped dialling: what is in a
// claim is not kept for longer than it is needed.
func TestADroppedCallIsLetGo(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for _, wait := range []time.Duration{time.Minute, 3 * time.Minute} {
			ctx, hangUp := context.WithCancel(t.Context())
			start, err := wire.WireSerializer{}.Serialize(&wire.SessionStartFrame{SessionID: "dropped", TurnID: 1,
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
				}, voqalize.RunOptions{SessionID: "dropped", AllowUnverified: true})
			}()
			<-line.first
			hangUp()
			<-over
			time.Sleep(wait) // the bubble's clock
			if _, held := calls.Take("dropped"); held != (wait < 2*time.Minute) {
				t.Errorf("%v after the drop the call is held: %v", wait, held)
			}
		}
	})
}
