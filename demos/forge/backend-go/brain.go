// Package forge is Ada, the voice copilot of Flowforge, a studio where an IT or HR admin
// builds service request workflows. The admin talks, and Ada edits the workflow on their
// screen (demos/forge/frontend).
//
//   - brain.go: the brain and the hooks it changes.
//   - prompt.go: what the model is told.
//   - tools.go: what the model may do.
//   - actions.go: what the page can be told to do.
//   - events.go: what the page tells the brain, and what that changes.
//   - studio.go: the brain's own picture of the studio, and how the model reads it.
//   - moves.go: what each action changes in that picture.
//   - lines.go: what Ada says for an action when the model said nothing.
//   - rows.go: the page's rows, which may hold any JSON.
package forge

import (
	"context"
	"fmt"
	"log/slog"
	"reflect"
	"sync"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/gemini"
	"github.com/voqalize/voqalize-go/voice"
	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/host"
	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// Brain is how a server hosts this demo.
var Brain = host.Brain{Name: "forge", New: newBrain}

// brain is one call. The embedded GeminiBrain keeps the conversation and runs the model;
// what is here is the studio as this admin has it.
type brain struct {
	*gemini.GeminiBrain
	fallback kit.FallbackLine

	// mu is held over a change of the studio and what goes with it, an action or a note in
	// the context: the page's messages, and a turn talked over, run beside a turn.
	mu     sync.Mutex
	studio studio
	// screen knows whether the model has read the studio since it last moved without Ada.
	screen *kit.ScreenState
}

func newBrain(_ context.Context, deps *host.Deps, _ voqalize.Identity) (voqalize.Brain, error) {
	client, err := deps.Gemini()
	if err != nil {
		return nil, err
	}
	b := &brain{studio: newStudio(nil), screen: kit.NewScreenState("read_screen", "admin")}
	// Built once for the call: reading the argument types takes some milliseconds, and the
	// SDK asks for the tools with every request.
	tools := b.tools()
	b.GeminiBrain = gemini.New(client.Models, gemini.Options{
		SystemInstruction: systemInstruction,
		Tools:             func() []voice.Tool { return tools },
	})
	return b, nil
}

// OnSessionStart takes the workflows that the page began the call with, and sets the voice
// and the language, which are Ada's own and not for the page to choose. The page also sends
// the admin's name, which nothing here needs.
func (b *brain) OnSessionStart(ctx context.Context, s *voqalize.Session) error {
	parsed, err := kit.ParseJSON(s.Init())
	if err != nil {
		return fmt.Errorf("forge: the session's init is not JSON (%d bytes)", len(s.Init()))
	}
	made := newStudio(parsed)
	b.mu.Lock()
	b.studio = made
	b.mu.Unlock()
	slog.InfoContext(ctx, "forge: session start", "workflows", len(made.workflows))
	return s.Configure(ctx, wire.Config{
		STT: &wire.STTConfig{Language: new("en"), Patience: new(kit.Patience)},
		TTS: &wire.TTSConfig{Voice: new("aurivox-1/emily"), Language: new("en")},
	})
}

// Greet opens the call without asking the model.
func (b *brain) Greet(context.Context, *voqalize.Session) (string, error) {
	return greeting, nil
}

// OnUserMessage is the model's turn, and a line of Ada's own when the model changed the
// studio and said nothing. The prompt asks it to speak with every call, and on a real call
// it sometimes did not.
func (b *brain) OnUserMessage(ctx context.Context, s *voqalize.Session, msg voqalize.UserMessage, out voqalize.Speaker) error {
	b.AppendNote(msg.Text)
	respond := func(ctx context.Context, out voqalize.Speaker) error { return b.Respond(ctx, s, out) }
	return b.fallback.SpeakIfSilent(ctx, b, out, respond, nil)
}

// OnRTVI hears what happened in the studio without Ada. It takes no turn: neither a click
// nor a test run that comes back means that the admin stopped talking. The model reads one
// line about it with their next words.
func (b *brain) OnRTVI(ctx context.Context, _ *voqalize.Session, msg voqalize.RTVIMessage) error {
	event, ok := events.Parse(ctx, msg)
	if !ok {
		return nil
	}
	// Which event, and not what is in it: a test's name is the admin's own words.
	slog.InfoContext(ctx, "forge: app event", "event", reflect.TypeOf(event).Name())
	return b.happened(event, b.AppendNote)
}

// happened puts an event in the picture of the studio and in what the model reads, in one
// step. tell is AppendNote.
func (b *brain) happened(event any, tell func(note string)) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	note, err := b.studio.happened(event, b.screen)
	if err != nil {
		return err
	}
	tell(note)
	return nil
}
