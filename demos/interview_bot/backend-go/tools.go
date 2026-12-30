package interviewbot

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/voice"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// tools are what the model may call. A tool's description and its arguments' tags are
// part of the prompt.
//
// Neither is NeedsResultNow. The plan is in the prompt, so the model moves on and asks
// in one reply, and reads the result with the candidate's next answer.
func (b *brain) tools() []voice.Tool {
	return []voice.Tool{
		kit.Takes("notes", voice.NewTool("advance_to_next_section", `Move to the next interview section. Call this only when you have
finished the current section. In the same response, before calling, tell
the candidate you are moving on and ask the next section's first
question, from the INTERVIEW PLAN. Returns the section you have now
entered, which you read on your next turn.`, b.advance)),
		kit.Takes("summary", voice.NewTool("mark_interview_completed", `End the interview. Call this only after the final section. Thank the
candidate and say goodbye in the same response, before calling — nothing
is said after it.`, b.complete)),
	}
}

// SectionNotes is what advance_to_next_section takes. Writing them has the model sum the
// section up before it leaves it; nothing else reads them.
type SectionNotes struct {
	SectionNotes string `json:"section_notes,omitempty" jsonschema:"One or two sentences on how the candidate did in the section you are leaving."`
}

// JSONSchemaDescription is what the model reads of the type.
func (SectionNotes) JSONSchemaDescription() string {
	return "The one parameter of ``advance_to_next_section`` — not rendered, just\n" +
		"logged, since the section the app draws is computed from the brain's own\n" +
		"pointer rather than anything the model reports."
}

func (b *brain) advance(ctx context.Context, s *voqalize.Session, _ SectionNotes) (string, error) {
	// One lock over the move and its dispatch, so the page gets two moves in order.
	b.mu.Lock()
	defer b.mu.Unlock()
	last := len(b.sections) - 1
	if b.current >= last {
		slog.InfoContext(ctx, "interview: advance past the final section")
		return "There is no next section: you are still in the final one. When it is done, thank the candidate and call mark_interview_completed.", nil
	}
	b.current++
	now := b.sections[b.current]
	slog.InfoContext(ctx, "interview: advance", "section", b.current+1, "of", len(b.sections))
	title, ok := now.title().(string)
	if !ok {
		// The page cannot draw it. The interview has moved on all the same, as in
		// Python: the next call goes to the section after.
		return "", errors.New("the section's title is not text")
	}
	err := s.Dispatch(SectionChanged{Index: b.current, Key: now.key, Title: title, IsLast: b.current == last})
	if err != nil {
		return "", err
	}
	kit.Landed(ctx, "Let's move on to "+title+".")
	next := "When it is done, call advance_to_next_section."
	if b.current == last {
		next = "It is the final section; after it, call mark_interview_completed."
	}
	return fmt.Sprintf("Now in section %s (%s), position %d of %d. %s", now.key, title, b.current+1, len(b.sections), next), nil
}

func (b *brain) complete(ctx context.Context, s *voqalize.Session, done InterviewCompleted) (string, error) {
	slog.InfoContext(ctx, "interview: completed")
	if err := s.Dispatch(done); err != nil {
		return "", err
	}
	kit.Landed(ctx, "Thank you for your time today. That's the end of the interview.")
	return "completed", nil
}
