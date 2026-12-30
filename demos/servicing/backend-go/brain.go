// Package servicing is Emily, the copilot of a mortgage servicing desk: an advisor works a
// board of cases and talks to her, and she moves their console as she talks
// (demos/servicing/frontend).
//
//   - brain.go: the brain and the hooks it changes.
//   - prompt.go: what the model is told.
//   - tools.go: what the model may do.
//   - console.go: what is on the advisor's screen.
//   - actions.go, workup.go: what the page can be told to do, and what it tells the brain.
package servicing

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"sync"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/gemini"
	"github.com/voqalize/voqalize-go/voice"
	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/host"
	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// Brain is how a server hosts this demo.
var Brain = host.Brain{Name: "servicing", New: newBrain}

// brain is one call. The embedded GeminiBrain keeps the conversation and runs the
// model; what is here is this advisor's desk.
type brain struct {
	*gemini.GeminiBrain
	fallback kit.FallbackLine

	// mu is held over a change of what is below and what goes with it, an action or an
	// addition to the context: the page's messages, and a turn talked over, run beside a
	// turn.
	mu      sync.Mutex
	advisor string // their name
	console console
	// screen knows whether the model has read the console since the advisor last moved it.
	screen *kit.ScreenState
}

func newBrain(_ context.Context, deps *host.Deps, _ voqalize.Identity) (voqalize.Brain, error) {
	client, err := deps.Gemini()
	if err != nil {
		return nil, err
	}
	b := &brain{advisor: nobody, console: newConsole(nil), screen: kit.NewScreenState("get_advisor_context", "advisor")}
	// Built once for the call: reading the argument types takes some milliseconds, and the
	// SDK asks for the tools with every request.
	tools := b.tools()
	b.GeminiBrain = gemini.New(client.Models, gemini.Options{
		SystemInstruction: systemInstruction,
		Tools:             func() []voice.Tool { return tools },
	})
	return b, nil
}

// nobody is an advisor whose name the page did not say.
const nobody = "there"

// OnSessionStart reads who the advisor is and the board they have in front of them, and sets
// the voice and the language. The page asks for neither: this is a console inside the bank,
// with nobody to choose.
func (b *brain) OnSessionStart(ctx context.Context, s *voqalize.Session) error {
	parsed, err := kit.ParseJSON(s.Init())
	if err != nil {
		return fmt.Errorf("servicing: the session's init is not JSON (%d bytes)", len(s.Init()))
	}
	var cases, name any
	if init, ok := parsed.(*kit.Dict); ok {
		cases, _ = init.Get("cases")
		advisor, _ := init.Get("advisor")
		if advisor, ok := advisor.(*kit.Dict); ok {
			name, _ = advisor.Get("name")
		}
	}
	b.mu.Lock()
	if kit.Truthy(name) {
		b.advisor = cmp.Or(kit.Strip(kit.PyStr(name)), nobody)
	}
	b.console = newConsole(cases)
	count := len(b.console.cases)
	b.mu.Unlock()
	slog.InfoContext(ctx, "servicing: session start", "cases", count)
	return s.Configure(ctx, wire.Config{
		STT: &wire.STTConfig{Language: new("en"), Patience: new(kit.Patience)},
		TTS: &wire.TTSConfig{Voice: new("aurivox-1/emily"), Language: new("en")},
	})
}

// Greet opens the call without asking the model.
func (b *brain) Greet(context.Context, *voqalize.Session) (string, error) {
	return greeting, nil
}

// OnUserMessage is the model's turn, and a line of the brain's own when the model moved the
// console and said nothing. The prompt asks it to speak with every call, and on a real call
// it sometimes did not.
func (b *brain) OnUserMessage(ctx context.Context, s *voqalize.Session, msg voqalize.UserMessage, out voqalize.Speaker) error {
	b.AppendNote(msg.Text)
	respond := func(ctx context.Context, out voqalize.Speaker) error { return b.Respond(ctx, s, out) }
	return b.fallback.SpeakIfSilent(ctx, b, out, respond, nil)
}

// events are what the page tells the brain.
var events = must(voqalize.NewAppEvents(BoardOpened{}, CaseOpened{}, TabOpened{}, BoardFiltered{},
	CaseRouted{}, NoteAdded{}, ApprovalDecided{}, PacketSubmitted{}, SearchDismissed{}))

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// OnRTVI hears what the advisor did with their own hand. It takes no turn, since a click does
// not mean that they stopped talking: the model reads one line that names the act with their
// next words, and has to read the console before it acts on it.
func (b *brain) OnRTVI(ctx context.Context, _ *voqalize.Session, msg voqalize.RTVIMessage) error {
	event, ok := events.Parse(ctx, msg)
	if !ok {
		return nil
	}
	slog.InfoContext(ctx, "servicing: the advisor moved the console", "event", fmt.Sprintf("%T", event))
	return b.advisorDid(event, b.AppendNote)
}

// advisorDid is what the advisor did, in the picture of their console and in what the model
// reads, which is note's to do. Both are one step under the lock, so that a move refused
// because the advisor was at the console is never news to the model.
func (b *brain) advisorDid(event voqalize.AppEvent, note func(string)) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	what, err := b.console.advisorDid(event, b.advisor)
	if err != nil {
		return err
	}
	note(b.screen.Moved(what))
	return nil
}
