// Package legal is Docket: a voice copilot that follows along while a lawyer reads a
// contract, points at clauses, redlines them and runs checks beside them
// (demos/legal/frontend).
//
//   - brain.go: the brain and the hooks it changes.
//   - prompt.go: what the model is told.
//   - tools.go: what the model may do.
//   - actions.go: what the page can be told to do, and what it tells the brain.
//   - content.go: the contract and what it is held against.
package legal

import (
	"context"
	"log/slog"
	"sync"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/gemini"
	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/host"
	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// Brain is how a server hosts this demo.
var Brain = host.Brain{Name: "legal", New: newBrain}

// brain is one call. The embedded GeminiBrain keeps the conversation and runs the
// model; what is here is where this lawyer is reading.
type brain struct {
	*gemini.GeminiBrain
	fallback kit.FallbackLine
	screen   *kit.ScreenState

	// mu is held over a change of focus and the action or note that goes with it: the lawyer
	// scrolls beside a turn, and a turn they talked over can still be in a tool.
	mu sync.Mutex
	// focus is the clause on screen, nil before there is one. The lawyer's scroll moves it,
	// and so does point_to_clause.
	focus *clause
}

func newBrain(_ context.Context, deps *host.Deps, _ voqalize.Identity) (voqalize.Brain, error) {
	client, err := deps.Gemini()
	if err != nil {
		return nil, err
	}
	b := &brain{screen: kit.NewScreenState("get_reading_position", "lawyer")}
	b.GeminiBrain = gemini.New(client.Models, gemini.Options{
		SystemInstruction: systemInstruction,
		Tools:             b.tools,
	})
	return b, nil
}

// OnSessionStart sets the voice, and the language on both legs. The voice speaks only
// English, which is all a contract under Delaware law needs.
//
// The patience is low on purpose. A lawyer with the contract in front of them asks in
// fragments ("and the cap?") and waits with their eyes on the page, so the recognizer's
// pause is the delay they feel. The cost: one who stops to look for a clause may be
// answered before they finish. If that shows, raise it here.
func (b *brain) OnSessionStart(ctx context.Context, s *voqalize.Session) error {
	slog.InfoContext(ctx, "legal: session start")
	return s.Configure(ctx, wire.Config{
		STT: &wire.STTConfig{Language: new("en"), Patience: new(kit.Patience)},
		TTS: &wire.TTSConfig{Voice: new("aurivox-1/emily"), Language: new("en")},
	})
}

// Greet opens the call without asking the model.
func (b *brain) Greet(context.Context, *voqalize.Session) (string, error) {
	return greeting, nil
}

// OnUserMessage is the model's turn, and a line of the brain's own when the model moved
// the document and said nothing. The prompt asks it to speak with every call, and on a
// real call it sometimes did not.
func (b *brain) OnUserMessage(ctx context.Context, s *voqalize.Session, msg voqalize.UserMessage, out voqalize.Speaker) error {
	b.AppendNote(msg.Text)
	respond := func(ctx context.Context, out voqalize.Speaker) error { return b.Respond(ctx, s, out) }
	return b.fallback.SpeakIfSilent(ctx, b, out, respond, nil)
}

// events are what the page tells the brain.
var events = must(voqalize.NewAppEvents(ClauseFocused{}))

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// OnRTVI hears that the lawyer scrolled. It takes no turn, since a scroll does not mean
// they stopped speaking: the model reads one line about it with their next words, and
// asks for the clause itself with get_reading_position.
func (b *brain) OnRTVI(ctx context.Context, _ *voqalize.Session, msg voqalize.RTVIMessage) error {
	event, ok := events.Parse(ctx, msg)
	if !ok {
		return nil
	}
	if focused, ok := event.(ClauseFocused); ok && b.scrolled(ClauseID(focused.ClauseID)) {
		slog.InfoContext(ctx, "legal: clause focused", "clause", focused.ClauseID)
	}
	return nil
}

// scrolled moves the focus to a clause, tells the model that the lawyer moved, and reports
// whether that was news. It is not when the agreement has no such clause, or when the brain
// put it on screen itself: the page reports the scroll of a point_to_clause too.
//
// All of it is one step under the lock. Else a turn could read the new clause in between,
// and be told only after it that the lawyer moved.
func (b *brain) scrolled(to ClauseID) bool {
	c := findClause(to)
	b.mu.Lock()
	defer b.mu.Unlock()
	if c == nil || c == b.focus {
		return false
	}
	b.focus = c
	b.AppendNote(b.screen.Moved("scrolled to a different clause"))
	return true
}
