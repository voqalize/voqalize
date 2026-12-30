package legal

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/voice"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// tools are what the model may call. A tool's description and its arguments' tags are
// part of the prompt.
//
// Only get_reading_position is NeedsResultNow: the answer depends on where the lawyer is.
// Every other tool shows what the model wrote, so the line it says with the call is its
// whole reply, and it reads the result with the lawyer's next words. The results say "ok"
// and no more, since the model pays for them on every turn after.
//
// Each tool that moves the document records the lines that say so, for a turn in which
// the model said nothing (see brain.OnUserMessage).
func (b *brain) tools() []voice.Tool {
	return []voice.Tool{
		voice.NeedsResultNow(voice.NewTool("get_reading_position", `Which clause the lawyer is looking at right now. Call this whenever they
say "this clause", "that one", "here" — anything that means the thing on
their screen rather than a clause they named.`, b.getReadingPosition)),
		takes("target", voice.NewTool("point_to_clause", `Bring a clause on screen — smooth-scrolls the document to it and briefly
highlights it. Call this BEFORE or WHILE discussing any clause that isn't
already the one the lawyer is looking at, in the same response as your line
about it.`, b.pointToClause)),
		takes("comment", voice.NewTool("add_comment", `Leave a short note anchored to a clause, as a sticky comment bubble. Use
for flags and observations that aren't a proposed text change — "flag this",
"note that this needs a co-marketing carve-out".`, b.addComment)),
		takes("redline", voice.NewTool("propose_redline", `Propose a specific text change to a clause — shown as inline strikethrough
of the original and an inserted replacement, with your rationale underneath.
Use when the lawyer asks you to fix, redline or change something, or when you
proactively catch a playbook failure and want to offer the fix.`, b.proposeRedline)),
		takes("insertion", voice.NewTool("insert_clause", `Add a wholly new clause after an existing one, for a protection MISSING
from the contract entirely — there is nothing to strike, only new text to
add. Use this instead of a redline whenever there is no existing excerpt to
point at.`, b.insertClause)),
		takes("diligence", voice.NewTool("run_diligence", `Kick off one or more background diligence angles in parallel from a single
spoken turn — the signature move. Use whenever the lawyer's turn contains
more than one distinct request, or you decide to investigate several angles
yourself. You generate each job's typed outcome yourself right now; the UI
animates queued → running → done and reveals the card when each finishes,
staggered so they visibly run concurrently. Say one short line that you've
set them going as you call it — never claim they are finished and never
read the results aloud; the cards fill in on their own.`, b.runDiligence)),
		takes("approval", voice.NewTool("route_for_approval", `Package a flagged issue into an approval card routed to a named role, for
when the lawyer wants to escalate something that crosses a real threshold —
dollar exposure, risk severity — rather than redline it themselves. Not for
routine redlines.`, b.routeForApproval)),
		takes("register", voice.NewTool("extract_obligations", `Walk the WHOLE document and pull every date-bound obligation — renewal and
notice windows, termination notice periods, payment terms, breach-notification
windows, insurance certs — into a standing register the lawyer keeps. Call
once, covering every clause with a real date-bound term, not just the one in
focus.`, b.extractObligations)),
		takes("summary", voice.NewTool("summarize_session", `Close out the review with a short summary card. Call at the natural end of
a session — "that's everything", "wrap this up", "give me a summary" — not
proactively mid-review.`, b.summarizeSession)),
	}
}

// takes names the one parameter of a tool, which the model reads.
func takes(parameter string, t voice.Tool) voice.Tool {
	t.Param = parameter
	return t
}

func (b *brain) getReadingPosition(context.Context, *voqalize.Session, struct{}) (string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.screen.Read()
	if b.focus == nil {
		return "The lawyer has not settled on a clause yet — nothing is centred on screen.", nil
	}
	return fmt.Sprintf("The lawyer is reading clause %s — %s (clause_id %s).", b.focus.Number, b.focus.Heading, b.focus.ID), nil
}

func (b *brain) pointToClause(ctx context.Context, s *voqalize.Session, target PointToClause) (string, error) {
	c := findClause(target.ClauseID) // never nil: see ClauseID
	if err := b.show(s, c, target); err != nil {
		return "", err
	}
	kit.Landed(ctx, fmt.Sprintf("Here's Section %s, %s.", c.Number, c.Heading))
	return "ok", nil
}

// show has the page scroll to a clause, and takes the lawyer to be reading it. Both are
// one step under the lock, so that of two turns that point, the page and the brain end on
// the same clause.
func (b *brain) show(s *voqalize.Session, c *clause, target PointToClause) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.focus = c
	return s.Dispatch(target)
}

func (b *brain) addComment(ctx context.Context, s *voqalize.Session, comment AddComment) (string, error) {
	return "ok", draw(ctx, s, comment, "Noted on the clause.", "Comment added.")
}

func (b *brain) proposeRedline(ctx context.Context, s *voqalize.Session, redline ProposeRedline) (string, error) {
	return "ok", draw(ctx, s, redline, "The redline is on screen.", "Redline proposed.")
}

func (b *brain) insertClause(ctx context.Context, s *voqalize.Session, insertion InsertClause) (string, error) {
	return "ok", draw(ctx, s, insertion, "The new clause is proposed.", "The insertion is on screen.")
}

// runDiligence is the one that says more than "ok": what the model must not do next is
// what it cannot know.
func (b *brain) runDiligence(ctx context.Context, s *voqalize.Session, diligence RunDiligence) (string, error) {
	slog.InfoContext(ctx, "legal: run diligence", "jobs", len(diligence.Jobs))
	return "ok — set running on screen, and each card fills in on its own as its job " +
			"finishes. Do NOT read the results aloud unless the lawyer asks about one.",
		draw(ctx, s, diligence, "They're running.", "The checks are under way.")
}

func (b *brain) routeForApproval(ctx context.Context, s *voqalize.Session, approval RouteForApproval) (string, error) {
	return "ok", draw(ctx, s, approval, "Routed for approval.", "It's with them for approval.")
}

func (b *brain) extractObligations(ctx context.Context, s *voqalize.Session, register ExtractObligations) (string, error) {
	return "ok", draw(ctx, s, register, "The obligations register is up.")
}

func (b *brain) summarizeSession(ctx context.Context, s *voqalize.Session, summary SummarizeSession) (string, error) {
	return "ok", draw(ctx, s, summary, "The summary is on screen.")
}

// draw sends the page what the model wrote, and records the lines that say it is there.
func draw(ctx context.Context, s *voqalize.Session, action voqalize.Action, lines ...string) error {
	if err := s.Dispatch(action); err != nil {
		return err
	}
	kit.Landed(ctx, lines...)
	return nil
}
