// Package sugar is the Sugar Coach: the evening check-in of a diabetes programme, by voice.
// The coach logs the day as the patient tells it, and moves their phone as it talks
// (demos/sugar/frontend).
//
//   - brain.go: the brain and the hooks it changes.
//   - prompt.go: what the model is told.
//   - tools.go: what the model may do.
//   - phone.go: what is on the patient's screen.
//   - languages.go: the two languages.
//   - actions.go: what the page can be told to do, and what it tells the brain.
//   - dumps.go: the patient's day as Python writes it into the prompt.
//
// This is a health diary. No log line here holds what the patient said or logged, a name, or
// how a dose went, and none may: see private in tools.go.
package sugar

import (
	"context"
	"fmt"
	"log/slog"
	"sync"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/gemini"
	"github.com/voqalize/voqalize-go/voice"

	"github.com/voqalize/voqalize/go/brainkit/host"
	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// Brain is how a server hosts this demo.
var Brain = host.Brain{Name: "sugar", New: newBrain}

// brain is one call. The embedded GeminiBrain keeps the conversation and runs the
// model; what is here is this patient's evening.
type brain struct {
	*gemini.GeminiBrain
	fallback kit.FallbackLine

	// mu is held over a change of what is below and what goes with it, an action or an
	// addition to the context: the page's messages, and a turn talked over, run beside a
	// turn.
	mu       sync.Mutex
	language LanguageName
	phone    phone
	// screen knows whether the model has read the phone since the patient last moved it.
	screen *kit.ScreenState
}

func newBrain(_ context.Context, deps *host.Deps, _ voqalize.Identity) (voqalize.Brain, error) {
	client, err := deps.Gemini()
	if err != nil {
		return nil, err
	}
	b := &brain{language: English, phone: newPhone(nil), screen: kit.NewScreenState("read_screen", "patient")}
	// Built once for the call: reading the argument types takes some milliseconds, and the
	// SDK asks for the tools with every request.
	tools := b.tools()
	b.GeminiBrain = gemini.New(client.Models, gemini.Options{
		SystemInstruction: systemInstruction,
		Tools:             func() []voice.Tool { return tools },
	})
	return b, nil
}

// OnSessionStart reads the patient's day. It configures nothing: the page asks for the
// language when it connects, so the call is already in it, and the coach only has to write
// in the same one. A language it does not know was opened as English.
func (b *brain) OnSessionStart(ctx context.Context, s *voqalize.Session) error {
	parsed, err := kit.ParseJSON(s.Init())
	if err != nil {
		return fmt.Errorf("sugar: the session's init is not JSON (%d bytes)", len(s.Init()))
	}
	init := dict(parsed)
	language := English
	if v, ok := init.Get("language"); ok {
		if name := LanguageName(kit.Strip(kit.PyStr(v))); spoken[name] != "" {
			language = name
		}
	}
	scenario := field(init, "scenario")
	b.SetSystemInstruction(systemInstruction + "\n\n" + patientContext(language, scenario))
	b.mu.Lock()
	b.language = language
	b.phone = newPhone(field(scenario, "today"))
	b.mu.Unlock()
	slog.InfoContext(ctx, "sugar: session start", "language", language)
	return nil
}

// dict is v when it is a JSON object, and an empty one when it is anything else.
func dict(v any) kit.Dict {
	if d, ok := v.(*kit.Dict); ok {
		return *d
	}
	return nil
}

func field(d kit.Dict, key string) kit.Dict {
	v, _ := d.Get(key)
	return dict(v)
}

// Greet opens the call without asking the model. The patient tapped Join on a message that
// told them what this is, so the coach says hello and lets them talk.
func (b *brain) Greet(context.Context, *voqalize.Session) (string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return greetings[b.language], nil
}

// OnUserMessage is the model's turn, and a line of the brain's own when the model moved the
// screen and said nothing. The prompt asks it to speak with every call, and on a real call
// it sometimes did not.
func (b *brain) OnUserMessage(ctx context.Context, s *voqalize.Session, msg voqalize.UserMessage, out voqalize.Speaker) error {
	b.AppendNote(msg.Text)
	respond := func(ctx context.Context, out voqalize.Speaker) error { return b.Respond(ctx, s, out) }
	return b.fallback.SpeakIfSilent(ctx, b, out, respond, nil)
}

// events are what the page tells the brain.
var events = must(voqalize.NewAppEvents(SensorOrderConfirmed{}, VideoClosed{}))

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// OnRTVI hears what the patient did with their thumb. It takes no turn, since a tap does not
// mean that they stopped talking: the model reads one line that names the act with their
// next words, and has to read the screen before it acts on it.
func (b *brain) OnRTVI(ctx context.Context, _ *voqalize.Session, msg voqalize.RTVIMessage) error {
	event, ok := events.Parse(ctx, msg)
	if !ok {
		return nil
	}
	switch event.(type) {
	case SensorOrderConfirmed:
		slog.InfoContext(ctx, "sugar: sensor order confirmed")
		b.moved("confirmed the sensor order by tapping the card", func(p *phone) { p.sensor = ordered }, b.AppendNote)
	case VideoClosed:
		slog.InfoContext(ctx, "sugar: video closed")
		b.moved("closed the video", func(p *phone) { p.video = nil }, b.AppendNote)
	}
	return nil
}

// moved is what the patient did: in the picture of their phone, and in what the model reads,
// which is note's to do. Both are one step under the lock, so that a move refused because
// the patient was at the screen is never news to the model.
func (b *brain) moved(what string, change func(*phone), note func(string)) {
	b.mu.Lock()
	defer b.mu.Unlock()
	change(&b.phone)
	note(b.screen.Moved(what))
}
