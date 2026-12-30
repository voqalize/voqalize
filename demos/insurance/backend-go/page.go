package insurance

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/stage"
	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/kit"

	"github.com/voqalize/voqalize/demos/insurance/backend-go/rating"
	"github.com/voqalize/voqalize/demos/insurance/backend-go/scene"
)

// OnRTVI is what the page says, beside whatever turn is under way: the customer went to
// another page or changed something by hand, or a move was made or refused.
func (c *call) OnRTVI(ctx context.Context, s *voqalize.Session, msg voqalize.RTVIMessage) error {
	event, ok := events.Parse(ctx, msg)
	if !ok {
		return nil
	}
	if e, ok := event.(stage.StageEvent); ok && e.Name == languageChosen {
		c.switching.Lock()
		defer c.switching.Unlock()
	}
	var answered *stage.StageResult
	err := c.step(s, func() error {
		handled := c.stage.Handle(event)
		switch event := event.(type) {
		case stage.StageHello:
			if event.URL != "" && c.arrive(event.URL) {
				c.AppendNote("[PAGE] The customer is now on /" + c.route + ". Your job here: " + string(c.job))
			}
		case stage.StageEvent:
			note, err := c.changed(ctx, s, event.Name, event.By != stage.ByAgent, pageData(event.Data))
			if note != "" {
				c.AppendNote(note)
			}
			return err
		case stage.StageResult:
			if result, ok := handled.(stage.StageResult); ok {
				answered = &result
				return c.settle(ctx, s, result)
			}
		}
		return nil
	})
	if answered != nil {
		// Not Detail or Refused, which may quote what the customer said.
		slog.InfoContext(ctx, "insurance: move answered", "move", answered.Move, "outcome", answered.Outcome, "moved", answered.Moved)
	}
	return err
}

const languageChosen = "site.language_chosen"

// changed folds a change of the page into the call's state, and returns the line the model
// reads of it: "" for a change the agent made. Call it in a step.
func (c *call) changed(ctx context.Context, s *voqalize.Session, name string, byCustomer bool, data pageData) (note string, err error) {
	switch name {
	case "quote.changed":
		note = c.quoteChanged(data)
	case "policy.viewed":
		note = fmt.Sprintf("[The customer opened policy %s themselves.]", data.said("policy_id"))
	case "claim.changed":
		note = c.claimChanged(data)
	case "claim.document_uploaded":
		return c.uploaded(ctx, s, data)
	case "claim.submitted":
		reference := data.text("reference")
		return "[The customer submitted the claim, reference " + reference + ".]",
			c.talkSoon(ctx, s, "The customer just submitted claim "+reference+". Thank them, give the reference, and say what "+
				"happens next from these steps only, in two short sentences: "+c.nextSteps().String())
	case languageChosen:
		if byCustomer {
			return c.toggled(ctx, s, data.text("language"))
		}
	}
	if !byCustomer {
		return "", nil
	}
	return note, nil
}

func (c *call) quoteChanged(data pageData) (note string) {
	product := data.text("product")
	if rating.ProductOf(product) != nil {
		c.builder = product
		q := c.quoteFor(product)
		if rows, ok := data.list("answers"); ok {
			q.answers = map[string]string{}
			for _, row := range rows {
				if row, ok := row.(*kit.Dict); ok {
					field, _ := row.Get("field")
					value, _ := row.Get("value")
					if value != nil && value != "" {
						q.answers[kit.PyStr(field)] = kit.PyStr(value)
					}
				}
			}
		}
		if ids, ok := data.texts("addons"); ok {
			q.addons = ids
		}
	}
	total := ""
	if n, ok := data.get("total").(json.Number); ok {
		if rupees, err := n.Float64(); err == nil {
			total = " The total on screen is now " + rating.Rupees(rupees) + "."
		}
	}
	return fmt.Sprintf("[The customer changed %s on the %s quote themselves.%s]", cmp.Or(data.text("field"), "the quote"), product, total)
}

// claimChanged takes in the claim form as the page has it.
//
// Known bug, kept as in Python: the page names the fields that were filled in by hand and
// not their values, so a field that is asked only after a certain answer stays hidden when
// that answer was given by hand.
func (c *call) claimChanged(data pageData) (note string) {
	if kind := data.text("claim_type"); kind != c.claim.kind {
		if _, ok := claimTypeOf(kind); ok {
			c.claim.start(kind, "")
		}
	}
	if id := data.text("policy_id"); id != "" {
		c.claim.values.set("policy_id", id)
	}
	if filled, ok := data.texts("filled"); ok {
		c.claim.byHand = filled
	}
	field := data.text("field")
	if field == "" {
		return ""
	}
	return "[The customer filled " + field + " on the claim form themselves.]"
}

// uploaded takes in a document. The last step before the review is the agent's to lead too:
// once every field is filled she says what is left to upload, or opens the review.
//
// Known bug, kept as in Python: with no claim there is nothing missing, and an upload opens
// the review.
func (c *call) uploaded(ctx context.Context, s *voqalize.Session, data pageData) (note string, err error) {
	if ids, ok := data.texts("documents"); ok {
		c.claim.documents = ids
	}
	document, needed := data.said("field"), c.claim.documentsNeeded()
	left := cmp.Or(list(needed, ", ", documentLabel), "none")
	note = "[The customer uploaded " + document + ". Documents still needed: " + left + ".]"
	switch {
	case len(c.claim.missing()) > 0:
		return note, nil
	case len(needed) > 0:
		return note, c.saySoon(ctx, s, c.line("uploaded_left", "docs", documentsSaid(needed, c.lang)))
	}
	if err := c.send(scene.Review); err != nil {
		return "", err
	}
	note = "[The customer uploaded " + document + "; every document is in, and you opened the review step. They tick the declaration and press Submit claim.]"
	return note, c.saySoon(ctx, s, c.line("review"))
}

func documentLabel(d document) string { return d.Label }

// nextSteps is what the claims guide says for this claim.
func (c *call) nextSteps() nextSteps {
	switch {
	case c.claim.kind != "health":
		return claimsGuide.Motor
	case c.claim.values.get("claim_mode") == "cashless":
		return claimsGuide.Health.Cashless
	}
	return claimsGuide.Health.Reimbursement
}

// settle takes in what became of a move. Of one that did not land the model is told, with
// what the page offers instead, and the customer hears of it at the next quiet spell. Of
// one that nobody answered nothing is known, and nothing is said. Call it in a step.
func (c *call) settle(ctx context.Context, s *voqalize.Session, result stage.StageResult) error {
	switch result.Outcome {
	case stage.OutcomeApplied, stage.OutcomePartial, stage.OutcomeUndone, stage.OutcomeUnknown:
		return nil
	}
	if result.Moved {
		return nil
	}
	detail := ""
	if result.Detail != nil {
		detail = *result.Detail
	}
	refused := list(result.Refused, "; ", func(r stage.Refusal) string {
		if len(r.Options) == 0 {
			return r.Arg + ": " + r.Why
		}
		return r.Arg + ": " + r.Why + " (options: " + strings.Join(r.Options, ", ") + ")"
	})
	c.AppendNote("[The screen did not do " + result.Move + ": " + cmp.Or(detail, refused, string(result.Outcome)) + ". Never say it did.]")

	if needed := c.claim.documentsNeeded(); result.Move == scene.Review.ID && len(c.claim.missing()) == 0 && len(needed) > 0 {
		// Only the uploads stand between the form and its review: ring them and say which.
		if err := c.send(scene.Section, arg("section", "documents")); err != nil {
			return err
		}
		return c.saySoon(ctx, s, c.line("upload_only", "docs", documentsSaid(needed, c.lang)))
	}
	return c.talkSoon(ctx, s, "Tell the customer in one short sentence what did not go through on screen, and ask for what fixes it.")
}

// pageData is what a change of the page comes with. A value of another type than the
// scene declares, which no page of ours sends, is read as Python would write it.
type pageData map[string]wire.JSON

func (d pageData) get(field string) any {
	v, err := kit.ParseJSON(d[field])
	if err != nil {
		return nil // not sent
	}
	return v
}

// text is a field as text, "" when it says nothing. said is the same for a sentence, where
// Python writes None.
func (d pageData) text(field string) string {
	if v := d.get(field); kit.Truthy(v) {
		return kit.PyStr(v)
	}
	return ""
}

func (d pageData) said(field string) string { return kit.PyStr(d.get(field)) }

func (d pageData) list(field string) ([]any, bool) {
	items, ok := d.get(field).([]any)
	return items, ok
}

// texts is a list of ids, false when it was not sent. An empty one is not nil.
func (d pageData) texts(field string) ([]string, bool) {
	items, ok := d.list(field)
	ids := make([]string, len(items))
	for i, item := range items {
		ids[i] = kit.PyStr(item)
	}
	return ids, ok
}
