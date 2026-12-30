package ethics

import (
	"context"
	"slices"
	"strings"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/stage"

	"github.com/voqalize/voqalize/go/brainkit/kit"

	"github.com/voqalize/voqalize/demos/ethics/backend-go/scene"
)

// The ends of a call: a report to review, a matter noted for a team, and the hang-up. The
// caller presses Submit, never the agent.

// ReviewRequest is what review takes.
type ReviewRequest struct {
	Title        string    `json:"title" jsonschema:"A neutral one-line case title, no names."`
	Summary      string    `json:"summary" jsonschema:"The executive summary for the investigating officer, 3 to 6 sentences, neutral, only what was said, people by role."`
	Timeline     []string  `json:"timeline" jsonschema:"Events in order, each 'when | what'."`
	Statements   *[]string `json:"statements" default:"null" jsonschema:"Up to three key statements in their own words, verbatim."`
	Triage       []string  `json:"triage" jsonschema:"Why it is a genuine concern: specificity, corroboration signals."`
	NextSteps    []string  `json:"next_steps" jsonschema:"Suggested next steps for the investigation."`
	Questions    []string  `json:"questions" jsonschema:"Questions the investigator should answer."`
	ShortVersion string    `json:"short_version" jsonschema:"3 or 4 plain sentences of the write-up, in the call's language, read back to them."`
}

func (c *call) review(ctx context.Context, _ *voqalize.Session, q ReviewRequest) (string, error) {
	r := &c.report
	if why := r.notOpen(); why != "" {
		return why, nil
	}
	if !r.track.isConcern() {
		return "Review is for a genuine concern; a service or HR matter is closed with close_noted.", nil
	}
	if r.filed {
		return "Already submitted.", nil
	}
	if missing := r.missing(); len(missing) > 0 {
		endWith(ctx, fill(notReadyLine[c.lang], "ask", c.question(missing[0])))
		return "Not ready: still required " + strings.Join(missing, ", ") + ". You asked for " + missing[0] + ".", nil
	}
	triage := q.Triage
	if r.evidenceNote != "" && !slices.ContainsFunc(triage, aboutEvidence) {
		triage = append(slices.Clone(triage), "Evidence described: "+r.evidenceNote)
	}
	args := []stage.ToolArg{arg("title", q.Title), arg("summary", q.Summary), arg("timeline", q.Timeline)}
	if q.Statements != nil {
		args = append(args, arg("statements", *q.Statements))
	}
	args = append(args, arg("triage", triage), arg("next_steps", q.NextSteps), arg("questions", q.Questions))
	r.reviewed, r.step = true, "review"
	if err := c.send(scene.Review, args...); err != nil {
		return "", err
	}
	endWith(ctx, fill(reviewLine[c.lang], "short", kit.Strip(q.ShortVersion)))
	level, reasons := r.priority()
	if level == "" {
		level = "None" // a category that only a page of another version knows
	}
	return "The review is on screen. Priority " + level + " (" + strings.Join(reasons, "; ") + "); routing " +
		strings.Join(r.teamLabels(), ", ") + ". They press Submit.", nil
}

func aboutEvidence(reason string) bool { return strings.Contains(kit.Lower(reason), "evidence") }

// NotedRequest is what close_noted takes.
type NotedRequest struct {
	Summary  string  `json:"summary" jsonschema:"One or two neutral sentences of what they need."`
	OrderRef *string `json:"order_ref" default:"null" jsonschema:"An order number exactly as said."`
}

func (c *call) closeNoted(ctx context.Context, _ *voqalize.Session, q NotedRequest) (string, error) {
	r := &c.report
	closing := map[Track]line{Service: serviceLine, HR: hrLine}[r.track]
	if closing == nil {
		return "close_noted is for a service or HR matter; a genuine concern goes to review.", nil
	}
	if r.noted {
		return "Already noted.", nil
	}
	args := []stage.ToolArg{arg("summary", q.Summary)}
	if order := orEmpty(q.OrderRef); order != "" {
		r.answers.set("order_ref", order)
		args = append(args, arg("order_ref", order))
	}
	r.noted, r.step = true, "noted"
	if err := c.send(scene.Noted, args...); err != nil {
		return "", err
	}
	endWith(ctx, closing[c.lang])
	return "Noted and filed for the team. Close politely if they say anything more.", nil
}

// Known bug, kept as in Python: the hang-up goes out before the goodbye's last word, which
// is held back until it cannot be part of an amount.
func (c *call) endCall(_ context.Context, s *voqalize.Session, _ NoArgs) (string, error) {
	s.End("caller_done")
	return "ended", nil
}
