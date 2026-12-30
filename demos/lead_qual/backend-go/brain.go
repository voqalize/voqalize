// Package leadqual is Priya: a voice agent who calls people back about a gold-loan
// enquiry, checks whether they qualify and records what they want
// (demos/lead_qual/frontend).
//
//   - brain.go: the brain and the hooks it changes.
//   - prompt.go: what the model is told.
//   - tools.go: what the model may do.
//   - eligibility.go: who qualifies.
//   - languages.go: the eight languages, and which one a call starts in.
//   - actions.go: what the page can be told to do.
package leadqual

import (
	"context"
	"fmt"
	"log/slog"
	"sync"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/gemini"

	"github.com/voqalize/voqalize/go/brainkit/host"
	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// Brain is how a server hosts this demo.
var Brain = host.Brain{Name: "lead_qual", New: newBrain}

// brain is one call. The embedded GeminiBrain keeps the conversation and runs the
// model; what is here is this customer's own.
type brain struct {
	*gemini.GeminiBrain
	fallback kit.FallbackLine
	form     kit.Dict // the enquiry form; only OnSessionStart writes it

	mu       sync.Mutex // a turn the customer talked over can still be running a tool
	language Language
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

// OnSessionStart reads the enquiry form and puts the call in the customer's language
// before the greeting. No setting of the agent could hold it: one agent speaks to
// Tamil Nadu in Tamil and to Gujarat in Gujarati.
func (b *brain) OnSessionStart(ctx context.Context, s *voqalize.Session) error {
	init, err := kit.ParseJSON(s.Init())
	if err != nil {
		return fmt.Errorf("lead-qual: the enquiry form: %w", err)
	}
	if form, ok := init.(*kit.Dict); ok {
		b.form = *form
	}
	language := languageFor(b.form)
	b.mu.Lock()
	b.language = language
	b.mu.Unlock()
	slog.InfoContext(ctx, "lead-qual: session start", "language", language)
	return s.Configure(ctx, language.config())
}

// Greet opens the call without asking the model.
func (b *brain) Greet(context.Context, *voqalize.Session) (string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return speech[b.language].greeting, nil
}

// OnUserMessage is the model's turn, and a line of Priya's own when the model acted and
// said nothing: an end_call without a goodbye would close the call in silence.
func (b *brain) OnUserMessage(ctx context.Context, s *voqalize.Session, msg voqalize.UserMessage, out voqalize.Speaker) error {
	b.AppendNote(msg.Text)
	respond := func(ctx context.Context, out voqalize.Speaker) error { return b.Respond(ctx, s, out) }
	return b.fallback.SpeakIfSilent(ctx, b, out, respond, nil)
}

// formText is a field of the enquiry form as Python's str() writes it, and "" when the
// form does not have it. The page may send anything: a phone number as a number, or
// null, which reads "None".
func formText(form kit.Dict, field string) string {
	if v, ok := form.Get(field); ok {
		return kit.PyStr(v)
	}
	return ""
}
