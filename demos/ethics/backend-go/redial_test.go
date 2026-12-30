package ethics

import (
	"context"
	"encoding/json"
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

// A socket may drop more than once in a call. Every new brain goes on with the report and
// the language, greets nobody, and moves the page on its own socket.
//
// The Python brain does not after the second drop: its Stage still sends to the socket of
// the first redial, so the page gets nothing. That is not kept.
func TestACallOutlivesEveryDrop(t *testing.T) {
	c := demo.Dial(t, demotest.Calls("begin", map[string]any{"track": "ethics", "description": "A buyer takes money."}),
		demotest.Calls("skip", map[string]any{"step": "category"}), demotest.Reply("जी।"))
	c.Says("A buyer takes money.")
	pageSays(c, "language_requested", map[string]any{"language": "hi"})
	c.Settle()
	for i := range 3 {
		got := c.Redial()
		if len(got.Spoken) != 0 || len(got.Configured) != 1 {
			t.Fatalf("a redial opens with %+v", got)
		}
		if cfg := got.Configured[0]; *cfg.STT.Language != "hi" || *cfg.TTS.Language != "hi" || !*cfg.Redial.Enabled {
			t.Errorf("a redial configures %+v", cfg)
		}
		if i == 1 { // the line that was owed when the socket dropped
			if got := c.Idle(1); !slices.Equal(got.Spoken, []string{toggledLine["hi"]}) {
				t.Errorf("the quiet after a redial says %q", got.Spoken)
			}
		}
	}
	if got := c.Says("Not sure."); len(got.Spoken) != 1 || got.Spoken[0] != landedLines[landedNoted]["hi"][1]+" "+hindiAsk["relationship"] {
		t.Errorf("a tool after a redial said %q", got.Spoken)
	}
	changes(c, "case.submitted", map[string]any{"ref": "SPK-1", "pin": "123456", "label": "?"})
	c.Settle()
	c.Redial()
	if got := c.Idle(1); len(got.Spoken) != 1 || !strings.Contains(got.Spoken[0], "1 2 3, 4 5 6") {
		t.Errorf("after a drop the PIN is told with %q", got.Spoken)
	}
	c.Says("क्या?")
	read := demotest.Conversation(c.Requests()[2])
	for _, want := range []string{"A buyer takes money.", "skipped: category", "FILED as SPK-1"} {
		if !strings.Contains(read, want) {
			t.Errorf("the model has lost %q: %q", want, read)
		}
	}
}

// A page is moved on the socket that is there, by a tool that runs after two drops.
func TestAMoveAfterTwoDrops(t *testing.T) {
	c := demo.Dial(t, open)
	c.Redial()
	c.Redial()
	if got := c.Says("A buyer."); !slices.Equal(moves(got.Shown), []string{"intake.begin"}) {
		t.Errorf("the page was sent %+v", got.Shown)
	}
}

// The socket drops while the model speaks. What it had said stays as it is, and the
// finalizes of the new socket are for the new socket's words.
func TestADropWhileTheModelSpeaks(t *testing.T) {
	cut := scripted.Reply{Chunks: []string{"First of all, ", "never said."}, Hold: scripted.NewHold(1)}
	next := scripted.Reply{Chunks: []string{"Second, a ", "long answer."}, Hold: scripted.NewHold(1)}
	c := demo.Dial(t, cut, next, demotest.Reply("Third."))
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

// Another call finds nothing of this one: here that would be somebody else's report.
func TestCallsShareNothing(t *testing.T) {
	first := demo.Dial(t, demotest.Calls("begin", map[string]any{"track": "ethics", "description": "A buyer takes money."}))
	first.Says("A buyer takes money.")
	second := demo.Dial(t, demotest.Reply("Tell me."))
	second.Says("Hello.")
	if read := demotest.Conversation(second.Requests()[0]); strings.Contains(read, "buyer") || !strings.Contains(read, "not opened yet") {
		t.Errorf("the model of another call reads %q", read)
	}
}

// wireLine is a Voqalize the test plays frame by frame, for what demotest's never does.
type wireLine struct {
	t     *testing.T
	ctx   context.Context
	toUs  chan wire.Frame
	brain chan []byte
}

func (l *wireLine) Recv(ctx context.Context) ([]byte, error) {
	select {
	case data := <-l.brain:
		return data, nil
	case <-l.ctx.Done():
		return nil, l.ctx.Err()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (l *wireLine) Send(ctx context.Context, data []byte) error {
	f, err := wire.WireSerializer{}.Deserialize(data)
	if err != nil {
		return err
	}
	select {
	case l.toUs <- f:
	case <-l.ctx.Done():
	}
	return nil
}

func (l *wireLine) says(f wire.Frame) {
	l.t.Helper()
	data, err := wire.WireSerializer{}.Serialize(f)
	if err != nil {
		l.t.Fatal(err)
	}
	l.brain <- data
}

// configures is the next request of the brain.
func (l *wireLine) configures() *wire.ConfigureFrame {
	for {
		select {
		case f := <-l.toUs:
			if f, ok := f.(*wire.ConfigureFrame); ok {
				return f
			}
		case <-l.ctx.Done():
			l.t.Fatal("no request came")
		}
	}
}

// toggle is what the brain next tells the page's toggle.
func (l *wireLine) toggle() string {
	for {
		select {
		case f := <-l.toUs:
			if f, ok := f.(*wire.RTVIFrame); ok {
				var data struct {
					Command string
					Payload LanguageChanged
				}
				if json.Unmarshal(f.Data, &data) == nil && data.Command == "language_changed" {
					return data.Payload.Language
				}
			}
		case <-l.ctx.Done():
			l.t.Fatal("nothing for the toggle came")
		}
	}
}

// dialWire starts a call with a Voqalize that has only these capabilities.
func dialWire(t *testing.T, can ...wire.Capability) *wireLine {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	l := &wireLine{t: t, ctx: ctx, toUs: make(chan wire.Frame, 100), brain: make(chan []byte, 10)}
	deps := host.NewDeps(host.Config{OpenAIAPIKey: "test"})
	over := make(chan struct{})
	go func() {
		defer close(over)
		defer cancel() // a brain that gives up ends the test's wait too
		_ = voqalize.RunSession(ctx, l, func(ctx context.Context, id voqalize.Identity) (voqalize.Brain, error) {
			return Brain.New(ctx, deps, id)
		}, voqalize.RunOptions{SessionID: t.Name(), AllowUnverified: true})
	}()
	t.Cleanup(func() { cancel(); <-over })
	l.says(&wire.SessionStartFrame{SessionID: t.Name(), TurnID: 1, WireVersion: wire.WireVersion,
		Capabilities: append(can, wire.CapabilityStringConfig)})
	return l
}

// Where redial is not offered, asking for it fails the start of the call.
func TestRedialIsAskedOnlyWhereItIsOffered(t *testing.T) {
	if got := dialWire(t).configures(); got.Config.Redial != nil || *got.Config.TTS.Language != "en" {
		t.Errorf("the call opens with %+v", got.Config)
	}
}

// Voqalize refuses the language: the toggle goes back, and a second press asks again
// rather than being taken for the language the call is in.
func TestARefusedLanguage(t *testing.T) {
	l := dialWire(t)
	l.says(&wire.ResponseFrame{RequestID: l.configures().RequestID, Accepted: true})
	press := &wire.RTVIFrame{Type: wire.RTVITypeUIEvent, Data: wire.JSON(`{"event": "language_requested", "payload": {"language": "hi"}}`)}
	for range 2 {
		l.says(press)
		if got := l.toggle(); got != "hi" {
			t.Fatalf("the toggle goes to %s", got)
		}
		asked := l.configures()
		if *asked.Config.STT.Language != "hi" || *asked.Config.TTS.Language != "hi" {
			t.Fatalf("the press asks for %+v", asked.Config)
		}
		l.says(&wire.ResponseFrame{RequestID: asked.RequestID, Detail: "voice does not speak that language"})
		if got := l.toggle(); got != "en" {
			t.Fatalf("refused, the toggle goes to %s", got)
		}
	}
}
