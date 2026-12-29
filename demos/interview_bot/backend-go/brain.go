// Package interviewbot is a voice interviewer: it holds a job interview from a plan the
// page sends, section by section, and moves the page's progress rail
// (demos/interview_bot/frontend).
//
//   - brain.go: the brain and the hooks it changes.
//   - plan.go: the job, the candidate and the plan, as the page sends them.
//   - prompt.go: what the model is told of them.
//   - text.go: the page's values as text.
//   - tools.go: what the model may do.
//   - actions.go: what the page can be told to do.
package interviewbot

import (
	"context"
	"fmt"
	"log/slog"
	"sync"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/gemini"
	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/host"
	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// Brain is how a server hosts this demo.
var Brain = host.Brain{Name: "interview_bot", New: newBrain}

// brain is one interview. The embedded GeminiBrain keeps the conversation and runs the
// model; what is here is where the interview stands. A redial starts it over.
type brain struct {
	*gemini.GeminiBrain
	fallback kit.FallbackLine
	sections []section // only OnSessionStart writes it

	mu      sync.Mutex // a turn the candidate talked over can still be running a tool
	current int        // index in sections
}

func newBrain(_ context.Context, deps *host.Deps, _ voqalize.Identity) (voqalize.Brain, error) {
	client, err := deps.Gemini()
	if err != nil {
		return nil, err
	}
	b := &brain{}
	// The prompt is OnSessionStart's: what it is made of comes with the session.
	b.GeminiBrain = gemini.New(client.Models, gemini.Options{SystemInstruction: systemBase, Tools: b.tools})
	return b, nil
}

// OnSessionStart sets the voice, and puts the whole interview in the prompt, so that the
// model can ask a section's first question in the reply that moves on to it.
func (b *brain) OnSessionStart(ctx context.Context, s *voqalize.Session) error {
	err := s.Configure(ctx, wire.Config{
		TTS: &wire.TTSConfig{Voice: new("aurivox-1/emily"), Language: new("en")},
		STT: &wire.STTConfig{Language: new("en"), Patience: new(kit.Patience)},
	})
	if err != nil {
		return err
	}
	iv, err := readInterview(s.Init())
	if err != nil {
		return fmt.Errorf("interview: %w", err)
	}
	prompt, err := systemInstruction(iv)
	if err != nil {
		return err
	}
	b.sections = iv.sections
	b.SetSystemInstruction(prompt)
	slog.InfoContext(ctx, "interview: session start", "sections", len(b.sections))
	return nil
}

// Greet opens the interview without asking the model.
func (b *brain) Greet(context.Context, *voqalize.Session) (string, error) {
	return greeting, nil
}

// OnUserMessage is the model's turn, and a line of the interviewer's own when the model
// called a tool and said nothing: the rail would move on and the candidate wait.
func (b *brain) OnUserMessage(ctx context.Context, s *voqalize.Session, msg voqalize.UserMessage, out voqalize.Speaker) error {
	b.AppendNote(msg.Text)
	respond := func(ctx context.Context, out voqalize.Speaker) error { return b.Respond(ctx, s, out) }
	return b.fallback.SpeakIfSilent(ctx, b, out, respond, nil)
}
