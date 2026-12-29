package payrollsite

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
)

// OnRTVI is what the page says, beside whatever turn is under way: the visitor changed
// something by hand, or a move was made or refused.
func (c *call) OnRTVI(ctx context.Context, s *voqalize.Session, msg voqalize.RTVIMessage) error {
	event, ok := events.Parse(ctx, msg)
	if !ok {
		return nil
	}
	switch event := event.(type) {
	case LanguageRequested:
		return c.toggled(ctx, s, event.Language)
	case stage.StageResult:
		// Not Detail, which may quote what the visitor said.
		slog.InfoContext(ctx, "payroll_site: move answered", "call_ref", event.CallRef, "outcome", event.Outcome, "moved", event.Moved)
	}
	return c.step(s, func() (err error) {
		var note string
		switch event := event.(type) {
		case stage.StageEvent:
			note, err = c.changed(ctx, s, event)
		case stage.StageResult:
			if result, ok := c.stage.Handle(event).(stage.StageResult); ok {
				note, err = c.settle(ctx, s, result)
			}
		default:
			c.stage.Handle(event)
		}
		if note != "" {
			c.AppendNote(note)
		}
		return err
	})
}

// changed folds a change of the page into the call's state, and returns the line the
// model reads of it: "" for a change the agent made.
func (c *call) changed(ctx context.Context, s *voqalize.Session, event stage.StageEvent) (note string, err error) {
	folded, known := c.stage.Handle(event).(stage.Folded)
	data := event.Data
	byVisitor := event.By != stage.ByAgent
	switch event.Name {
	case "screen.viewed":
		path := "/"
		take(data, "path", &path)
		if !c.moveTo(canonical(path)) {
			return "", nil
		}
		return fmt.Sprintf("[They are now on %s: your job here is %s.]", pageTitle(c.path), c.job), nil
	case "lead.changed":
		take(data, "company", &c.lead.company)
		take(data, "name", &c.lead.name)
		take(data, "headcount", &c.lead.headcount)
		take(data, "current_tool", &c.lead.currentTool)
		take(data, "recommended_plan", &c.lead.plan)
		take(data, "states", &c.lead.states)
		take(data, "pains", &c.lead.pains)
		take(data, "has_email", &c.lead.hasEmail)
	case "pricing.changed":
		c.price = nil
		if len(data) > 0 {
			c.price = &calculator{}
			take(data, "headcount", &c.price.headcount)
			take(data, "modules", &c.price.modules)
			take(data, "billing", &c.price.billing)
			take(data, "filing", &c.price.filing)
			take(data, "plan", &c.price.plan)
			take(data, "monthly", &c.price.monthly)
		}
	case "booking.changed", "booking.confirmed":
		err = c.bookingChanged(ctx, s, data, byVisitor)
	}
	if !known || !byVisitor {
		return "", err
	}
	return folded.Note, err
}

// bookingChanged folds a change of the booking. When the visitor pressed Confirm
// themselves, nothing waits for a yes any more, and the agent says a word about it.
func (c *call) bookingChanged(ctx context.Context, s *voqalize.Session, data map[string]wire.JSON, byVisitor bool) error {
	take(data, "day", &c.booking.day)
	take(data, "slot_id", &c.booking.slotID)
	take(data, "reference", &c.booking.reference)
	var reference string
	if take(data, "reference", &reference); reference == "" {
		return nil
	}
	if c.booking.slotID != "" {
		c.booked[c.booking.slotID] = true
	}
	if !byVisitor {
		return nil
	}
	c.held = nil
	if ask := c.stage.TakeReaction(); ask != "" {
		c.talk = ask
		return c.waitFor(ctx, s, reactQuiet)
	}
	return nil
}

// take reads a field of what the page sent into to. A field that was not sent leaves to
// as it is, null empties it, and a value of another type than the scene declares, which
// no page of ours sends, is let go.
func take[T any](data map[string]wire.JSON, field string, to *T) {
	sent, ok := data[field]
	if !ok {
		return
	}
	var value T
	if sent == nil || json.Unmarshal(sent, &value) == nil {
		*to = value
	}
}

// settleExpired gives up on the moves the page never answered. Call it in a step.
func (c *call) settleExpired(ctx context.Context, s *voqalize.Session) error {
	for _, result := range c.stage.Expire() {
		note, err := c.settle(ctx, s, result)
		if err != nil {
			return err
		}
		if note != "" {
			c.AppendNote(note)
		}
	}
	return nil
}

// settle takes in what became of a move, and returns what the model should know. The
// brain itself tells the visitor about a booking. Of a move that did not land the model
// is told, with what the page offers instead.
func (c *call) settle(ctx context.Context, s *voqalize.Session, result stage.StageResult) (note string, err error) {
	var refusals []string
	for _, r := range result.Refused {
		why := r.Why
		if len(r.Options) > 0 {
			why += " (options: " + strings.Join(r.Options, ", ") + ")"
		}
		refusals = append(refusals, why)
	}
	why := strings.Join(refusals, "; ")
	detail := ""
	if result.Detail != nil {
		detail = *result.Detail
	}
	landed := result.Outcome == stage.OutcomeApplied || result.Outcome == stage.OutcomePartial

	// A booking's first answer is its last, also one that only says that the next page
	// goes on with it.
	if held, ok := c.flights[result.CallRef]; ok {
		delete(c.flights, result.CallRef)
		if landed {
			c.booked[held.slot.id] = true
			c.booking.slotID, c.booking.reference = held.slot.id, held.slot.reference()
			note = fmt.Sprintf("[The demo is booked: %s, reference %s. Do not book again.]", held.slot.id, held.slot.reference())
			return note, c.owe(ctx, s, func() string {
				return fill(bookedLine[c.lang], "when", held.slot.when(c.lang), "rep", held.slot.firstName(), "reference", held.slot.reference())
			})
		}
		reason := cmp.Or(detail, why, string(result.Outcome))
		note = fmt.Sprintf("[The booking did not go through: %s. Offer to fix it or pick another slot.]", reason)
		return note, c.owe(ctx, s, func() string { return fill(failedLine[c.lang], "why", reason) })
	}
	if result.Moved || landed || result.Outcome == stage.OutcomeUndone {
		return "", nil
	}
	if why != "" {
		why = "; " + why
	}
	return fmt.Sprintf("[Your %s move did not land (%s%s). Never say it did.]", result.Move, cmp.Or(detail, string(result.Outcome)), why), nil
}
