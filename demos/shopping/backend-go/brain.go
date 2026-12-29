// Package shopping is the Mobile Expert: a voice agent for a phone store that
// drives the store's page as it talks (demos/shopping/frontend).
//
//   - brain.go: the brain and the hooks it changes.
//   - prompt.go: what the model is told.
//   - tools.go: what the model may do.
//   - actions.go: what the page can be told to do.
//   - catalog.go, phones.go: what the store sells.
package shopping

import (
	"context"
	"slices"
	"sync"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/gemini"
	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/host"
	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// Brain is how a server hosts this demo.
var Brain = host.Brain{Name: "shopping", New: newBrain}

// brain is one call. The embedded GeminiBrain keeps the conversation and runs the
// model; what is here is this shopper's own.
type brain struct {
	*gemini.GeminiBrain
	fallback kit.FallbackLine
	cart     basket
	wishlist basket
}

func newBrain(_ context.Context, deps *host.Deps, _ voqalize.Identity) (voqalize.Brain, error) {
	client, err := deps.Gemini()
	if err != nil {
		return nil, err
	}
	b := &brain{}
	b.GeminiBrain = gemini.New(client.Models, gemini.Options{
		SystemInstruction: systemInstruction,
		Tools:             b.tools,
	})
	return b, nil
}

// OnSessionStart sets the voice, and the language on both legs.
func (b *brain) OnSessionStart(ctx context.Context, s *voqalize.Session) error {
	return s.Configure(ctx, wire.Config{
		TTS: &wire.TTSConfig{Voice: new("aurivox-1/aditya"), Language: new("en")},
		STT: &wire.STTConfig{Language: new("en"), Patience: new(kit.Patience)},
	})
}

// Greet welcomes the shopper without asking the model.
func (b *brain) Greet(context.Context, *voqalize.Session) (string, error) {
	return greeting, nil
}

// OnUserMessage is the model's turn, and a line of the brain's own when the model
// moved the screen and said nothing. The prompt asks it to speak with every call,
// and on a real call it sometimes did not.
func (b *brain) OnUserMessage(ctx context.Context, s *voqalize.Session, msg voqalize.UserMessage, out voqalize.Speaker) error {
	b.AppendNote(msg.Text)
	respond := func(ctx context.Context, out voqalize.Speaker) error { return b.Respond(ctx, s, out) }
	return b.fallback.SpeakIfSilent(ctx, b, out, respond, nil)
}

// basket is a list of phones, each at most once. It has a lock because a turn the
// shopper talked over can still be running a tool when the next one starts.
type basket struct {
	mu  sync.Mutex
	ids []string
}

// add puts a phone in, unless it is there, has show tell the page how many there are
// now, and returns that number.
//
// The change and its show are one step under the lock. Were the lock let go between
// them, another turn could add and show in the gap, and the page, which keeps the last
// count it is sent, would be left on the older one. show must do no more than
// dispatch, which never waits: it only puts the action in the session's queue.
func (b *basket) add(id string, show func(count int) error) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !slices.Contains(b.ids, id) {
		b.ids = append(b.ids, id)
	}
	return len(b.ids), show(len(b.ids))
}
