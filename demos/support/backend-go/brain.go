// Package support is the Returns Assistant: a voice agent that helps a shopper send
// something back, and drives their orders page as it talks (demos/support/frontend).
//
//   - brain.go: the brain and the hooks it changes.
//   - prompt.go: what the model is told.
//   - tools.go: what the model may do.
//   - actions.go: what the page can be told to do, and what it tells the brain.
//   - photo.go: the shopper's photo, as the page sends it.
//   - catalog.go: the shopper's orders.
package support

import (
	"cmp"
	"context"
	"log/slog"
	"sync"
	"time"

	"google.golang.org/genai"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/gemini"
	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/host"
	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// Brain is how a server hosts this demo.
var Brain = host.Brain{Name: "support", New: newBrain}

// quiet is how long the shopper is silent before the assistant may speak about what they
// did on the page. It is the wait between a photo and the verdict, so it is short. That
// costs nothing when they did nothing: see brain.OnUserIdle.
const quiet = 3 * time.Second

// brain is one call. The embedded GeminiBrain keeps the conversation and runs the
// model; what is here is this shopper's return.
type brain struct {
	*gemini.GeminiBrain
	fallback kit.FallbackLine

	// mu is held over a change of what is below and what goes with it, an action or an
	// addition to the context: the page's messages, and a turn talked over, run beside a
	// turn.
	mu sync.Mutex
	// returning is the id of the item the return is for, "" before there is one. A photo
	// need not say what it is of.
	returning string
	// owed says that the shopper did something on the page that wants a word, and has not
	// had one.
	owed bool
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

// OnSessionStart sets the voice, the language on both legs, and when to be told that the
// shopper is quiet.
func (b *brain) OnSessionStart(ctx context.Context, s *voqalize.Session) error {
	return s.Configure(ctx, wire.Config{
		TTS:  &wire.TTSConfig{Voice: new("aurivox-1/aditya"), Language: new("en")},
		STT:  &wire.STTConfig{Language: new("en"), Patience: new(kit.Patience)},
		Idle: &wire.IdleConfig{Timeout: new(quiet)},
	})
}

// Greet opens the call without asking the model.
func (b *brain) Greet(context.Context, *voqalize.Session) (string, error) {
	return greeting, nil
}

// OnUserMessage answers the shopper, and with that whatever they last did on the page.
func (b *brain) OnUserMessage(ctx context.Context, s *voqalize.Session, msg voqalize.UserMessage, out voqalize.Speaker) error {
	if err := b.tell(false, b.note(msg.Text)); err != nil {
		return err
	}
	return b.respond(ctx, s, out)
}

// OnUserIdle answers what the shopper did on the page, now that they are quiet: a photo
// must never put the assistant's voice over someone still busy with the camera. Any other
// silence is left alone, since a shopper who reads is not one to prompt.
func (b *brain) OnUserIdle(ctx context.Context, s *voqalize.Session, _ voqalize.UserIdle, out voqalize.Speaker) error {
	if !b.settle() {
		return nil
	}
	slog.InfoContext(ctx, "support: quiet, answering what the shopper did on the page")
	return b.respond(ctx, s, out)
}

// respond is the model's turn, and a line of the brain's own when the model moved the
// screen and said nothing. The prompt asks it to speak with every call, and on a real call
// it sometimes did not.
func (b *brain) respond(ctx context.Context, s *voqalize.Session, out voqalize.Speaker) error {
	turn := func(ctx context.Context, out voqalize.Speaker) error { return b.Respond(ctx, s, out) }
	return b.fallback.SpeakIfSilent(ctx, b, out, turn, nil)
}

// note appends a sentence, for tell.
func (b *brain) note(text string) func(string) error {
	return func(string) error {
		b.AppendNote(text)
		return nil
	}
}

// settle reports whether the shopper was owed a word. They no longer are: the turn that
// asked gives it.
func (b *brain) settle() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	owed := b.owed
	b.owed = false
	return owed
}

// tell has add put something in the context, and sets whether the shopper is owed a word
// after it: yes for what they did on the page, which the next silence answers, and no for
// their words, since the reply reads those and all before them. add is given the id of the
// item being returned, and does no more than append.
//
// It is one step under the lock, which the SDK allows (demos/GO.md). Were the lock let go
// in between, the shopper's next words could be answered in the gap, a photo included, and
// the silence after them would answer the photo again.
func (b *brain) tell(owed bool, add func(returning string) error) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := add(b.returning); err != nil {
		return err
	}
	b.owed = owed
	return nil
}

// events are what the page tells the brain.
var events = must(voqalize.NewAppEvents(PhotoUploaded{}, ReturnSubmitted{}))

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// OnRTVI puts what the shopper did on the page in the context. It takes no turn; the next
// one, whether they speak or fall silent, answers it.
func (b *brain) OnRTVI(ctx context.Context, _ *voqalize.Session, msg voqalize.RTVIMessage) error {
	event, ok := events.Parse(ctx, msg)
	if !ok {
		return nil
	}
	switch event := event.(type) {
	case PhotoUploaded:
		return b.photoUploaded(ctx, event)
	case ReturnSubmitted:
		slog.InfoContext(ctx, "support: return submitted")
		return b.tell(true, b.note(returnSubmitted(event.RMA)))
	}
	return nil
}

// photoUploaded shows the model the photo, with what to look for. One that cannot be read
// is dropped, and the shopper is not told.
func (b *brain) photoUploaded(ctx context.Context, photo PhotoUploaded) error {
	image, mimeType, err := readPhoto(photo.Image)
	if err != nil {
		slog.WarnContext(ctx, "support: photo not read", "err", err, "chars", len(photo.Image))
		return nil
	}
	slog.InfoContext(ctx, "support: photo received", "bytes", len(image))
	return b.tell(true, func(returning string) error {
		name := "the item being returned"
		if it := findItem(cmp.Or(photo.ItemID, returning)); it != nil {
			name = it.Name
		}
		return b.AppendToContext(genai.NewContentFromParts([]*genai.Part{
			genai.NewPartFromBytes(image, mimeType),
			genai.NewPartFromText(verifyPhoto(name)),
		}, genai.RoleUser))
	})
}
