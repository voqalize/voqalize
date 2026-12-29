// Package realtycrm is Priya: she runs a brokerage's CRM by voice for one of its sales
// agents, on their phone. The app is demos/realty_crm/app, and what it and the brain
// tell each other is in demos/realty_crm/CONTRACT.md.
//
//   - brain.go: the brain, the hooks it changes, and the language of the call.
//   - prompt.go: what the model is told.
//   - tools.go: what the model may do with the records and the forms.
//   - phone.go: what it may do with the phone's calls, and the day's plan.
//   - arguments.go: what the tools take.
//   - actions.go: what the app can be told to do, and what it tells the brain.
//   - mirror.go: the app's records and screen, as the brain knows them.
//   - records.go: a record's values, and how they are said.
//   - search.go: finding and matching records.
//   - closest.go: words that are spelled nearly alike.
//   - session.go: the HTTP route the app starts a call with.
package realtycrm

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/openai/openai-go/v4/option"
	"github.com/openai/openai-go/v4/shared"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/openai"
	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/host"
	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// Brain is how a server hosts this demo.
var Brain = host.Brain{Name: "realty_crm", New: newBrain, Routes: routes}

// The languages Priya hears and speaks, by their tags.
const (
	english = "en"
	hindi   = "hi"
)

// A turn of followWords or more in the other language moves the call into it, and so does
// a second one in a row of at least switchWords. Anything shorter, such as "ok" or "haan",
// is said the same way in both.
const (
	switchWords = 2
	followWords = 4
)

// quiet is how long the agent may be silent, which is long: they are often typing or
// reading. The brain does nothing about a silence, as in Python (suspected bug: the time
// is set, and nothing handles it).
const quiet = time.Minute

const greeting = "Hi, I'm Priya. I can pull up a lead or a property, or take down a new one. What do you need?"

// brain is one call. The embedded OpenAIBrain keeps the conversation and runs the model.
//
// Every tool and every message of the app is one step under mu: it reads the mirror,
// changes it and tells the app, and nothing comes in between.
type brain struct {
	*openai.OpenAIBrain
	fallback kit.FallbackLine

	mu sync.Mutex // the app's messages, and a turn talked over, run beside a turn
	mirror
	lastSaid string // the agent's last words
	language string // what Priya speaks now
	pending  string // the other language, heard once in a short turn; "" for none
}

func newBrain(_ context.Context, deps *host.Deps, _ voqalize.Identity) (voqalize.Brain, error) {
	client, err := deps.OpenAI()
	if err != nil {
		return nil, err
	}
	b := &brain{mirror: newMirror(), language: english}
	b.OpenAIBrain = openai.New(&client.Responses, openai.Options{
		SystemInstruction: prompt(english),
		Model:             "gpt-6.1-terra",
		// Every reasoning token is silence. Medium took about four seconds more.
		Reasoning: shared.ReasoningEffortLow,
		// The prompt and the tools are the same in every call, so one key has OpenAI
		// find them in one cache.
		RequestOptions: []option.RequestOption{option.WithJSONSet("prompt_cache_key", "realty_crm")},
		Tools:          b.tools,
	})
	return b, nil
}

// configuration is both legs of the call in one: a recognizer that hears English and
// Hindi, the one spoken first, and Priya's voice in that one. They are never set apart: a
// voice moved without its recognizer shows in no transcript.
func configuration(language string) wire.Config {
	listening := []string{english, hindi}
	if language == hindi {
		listening = []string{hindi, english}
	}
	return wire.Config{
		STT:  &wire.STTConfig{Model: new("audira-multi"), Languages: listening, Patience: new(kit.Patience)},
		TTS:  &wire.TTSConfig{Voice: new("aurivox-1/priya"), Language: new(language)},
		Idle: &wire.IdleConfig{Timeout: new(quiet)},
	}
}

// OnSessionStart sets the voice and the recognizer.
func (b *brain) OnSessionStart(ctx context.Context, s *voqalize.Session) error {
	return s.Configure(ctx, configuration(english))
}

// Greet opens the call without asking the model.
func (b *brain) Greet(context.Context, *voqalize.Session) (string, error) {
	return greeting, nil
}

// OnUserMessage answers the agent, in their language if they have just changed it.
//
// A line of the brain's own stands in when the model moved the screen and said nothing.
// It is English in a Hindi call too, as in Python (suspected bug).
func (b *brain) OnUserMessage(ctx context.Context, s *voqalize.Session, msg voqalize.UserMessage, out voqalize.Speaker) error {
	if language, moved := b.hears(msg); moved {
		if err := b.follow(ctx, s, language); err != nil {
			return err
		}
	}
	b.AppendNote(msg.Text)
	turn := func(ctx context.Context, out voqalize.Speaker) error { return b.Respond(ctx, s, out) }
	return b.fallback.SpeakIfSilent(ctx, b, out, turn, nil)
}

// hears notes what the agent said, and tells which language the call should move into, if
// it should.
func (b *brain) hears(msg voqalize.UserMessage) (language string, moved bool) {
	tag, _, _ := strings.Cut(msg.Language, "-")
	heard := kit.Lower(tag)
	words := len(kit.Fields(msg.Text))

	b.mu.Lock()
	defer b.mu.Unlock()
	b.lastSaid = msg.Text
	if heard != english && heard != hindi || words < switchWords {
		return "", false
	}
	before := b.pending
	b.pending = ""
	switch {
	case heard == b.language:
		return "", false
	case words >= followWords || heard == before:
		return heard, true
	}
	b.pending = heard
	return "", false
}

// follow moves the voice into language and then the prompt, before the reply. The prompt
// waits for Voqalize to accept: Hindi read by an English voice looks right in every log.
func (b *brain) follow(ctx context.Context, s *voqalize.Session, language string) error {
	err := s.Configure(ctx, configuration(language))
	if refused, ok := errors.AsType[*voqalize.RequestRejected](err); ok {
		slog.WarnContext(ctx, "realty_crm: could not follow the agent", "language", language, "err", refused)
		return nil
	}
	if err != nil {
		return err
	}
	slog.InfoContext(ctx, "realty_crm: language", "language", language)
	b.mu.Lock()
	defer b.mu.Unlock()
	b.language = language
	b.SetSystemInstruction(prompt(language)) // stores the text and returns
	return nil
}

// OnRTVI folds what the app says into the mirror. It takes no turn: the model reads the
// note, if there is one, with the agent's next words.
func (b *brain) OnRTVI(ctx context.Context, _ *voqalize.Session, msg voqalize.RTVIMessage) error {
	event, ok := events.Parse(ctx, msg)
	if !ok {
		return nil
	}
	b.mu.Lock()
	note, err := b.apply(event)
	b.mu.Unlock()
	if err != nil {
		return err
	}
	if note != "" {
		b.AppendNote(note)
	}
	return nil
}
