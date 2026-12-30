package belmonte

import (
	"context"
	"fmt"
	"strings"

	"github.com/voqalize/voqalize/go/brainkit/kit"

	"github.com/voqalize/voqalize/demos/belmonte/backend-go/hotel"
	"github.com/voqalize/voqalize/demos/belmonte/backend-go/scene"
	"github.com/voqalize/voqalize/demos/belmonte/backend-go/spoken"
)

func (c *call) openBill(context.Context, struct{}) (string, error) {
	if err := c.send(scene.CheckoutOpen, arg("part", "folio")); err != nil {
		return "", err
	}
	var rows []string
	for _, l := range c.stay.folio() {
		day := "today"
		if l.Date != "" {
			day = l.Date.Short()
		}
		row := fmt.Sprintf("%s: %s %s", day, l.Label, hotel.Money(l.Amount))
		if c.stay.disputes[l.ID] {
			row += " (under review)"
		}
		if l.Detail != "" {
			row += " [" + l.Detail + "]"
		}
		rows = append(rows, row)
	}
	return fmt.Sprintf("The bill is open. %s. Balance due %s, on the %s.",
		strings.Join(rows, "; "), c.stay.balance(), hotel.Data.Guest.Card), nil
}

// ChargeQuestion is what question_charge takes.
type ChargeQuestion struct {
	Charge string `json:"charge" jsonschema:"The charge as the guest names it ('the minibar', 'the spa on Monday') or its id."`
	Reason string `json:"reason" jsonschema:"What they say is wrong, in their words."`
	Send   bool   `json:"send" default:"false" jsonschema:"True only once the guest agreed to send it to the front desk."`
}

func (c *call) questionCharge(ctx context.Context, r ChargeQuestion) (string, error) {
	charged := c.stay.charged()
	l := chargeOf(charged, r.Charge)
	if l == nil {
		names := hotel.Names(charged, func(l hotel.Charge) string { return l.Label })
		// Known bug, kept as in Python: with nothing charged yet it asks "Which one do you
		// mean: ?"
		return c.missed(ctx, fmt.Sprintf("no charge matches '%s'.", r.Charge),
			fmt.Sprintf("I couldn't find that charge. Which one do you mean: %s?", list(names[max(0, len(names)-4):], "or")))
	}
	if err := c.send(scene.Dispute, arg("line_id", l.ID), arg("reason", r.Reason), arg("send", r.Send)); err != nil {
		return "", err
	}
	if r.Send {
		c.stay.disputes[l.ID] = true
		kit.Landed(ctx, "Sent. It's held off your balance while the front desk reviews it, within 24 hours.")
		return fmt.Sprintf("Sent to the front desk: %s. %s", l.Label, hotel.Data.DisputeRule), nil
	}
	c.lead(ctx, "I've written it up for the front desk. Shall I send it?", "send")
	return fmt.Sprintf("The question about %s (%s) is filled in. Ask if they want it sent. %s", l.Label, hotel.Money(l.Amount), hotel.Data.DisputeRule), nil
}

// charged is the folio without what the guest has paid.
func (st *stay) charged() (lines []hotel.Charge) {
	for _, l := range st.folio() {
		if l.Amount > 0 {
			lines = append(lines, l)
		}
	}
	return lines
}

// chargeOf is the charge that they name: by its id, by its category when only one has it,
// and by its label. It is nil when there is none.
func chargeOf(lines []hotel.Charge, said string) *hotel.Charge {
	if l := hotel.Find(lines, func(l *hotel.Charge) bool { return l.ID == said }); l != nil {
		return l
	}
	s := fold(said)
	var inCategory []*hotel.Charge
	for i := range lines {
		if category := lines[i].Category; category != "" && strings.Contains(s, category) {
			inCategory = append(inCategory, &lines[i])
		}
	}
	if len(inCategory) == 1 {
		return inCategory[0]
	}
	if l := like(said, pointers(lines), func(l *hotel.Charge) string { return l.Label }); l != nil {
		return l
	}
	if len(inCategory) > 0 {
		return inCategory[0]
	}
	return nil
}

// LateRequest is what late_checkout takes.
type LateRequest struct {
	Time *string `json:"time" default:"null" jsonschema:"The late check-out time they chose ('1 pm'), or empty to read the options."`
}

func (c *call) lateCheckout(_ context.Context, r LateRequest) (string, error) {
	late := &hotel.Data.Late
	fee := func(o hotel.LateOption) string {
		if o.Fee == 0 {
			return "complimentary"
		}
		return hotel.Money(o.Fee)
	}
	options := strings.Join(hotel.Names(late.Options, func(o hotel.LateOption) string {
		option := o.Label + ": " + fee(o)
		if o.Note != "" {
			option += " (" + o.Note + ")"
		}
		return option
	}), "; ")

	said := orEmpty(r.Time)
	if said == "" {
		if err := c.send(scene.CheckoutOpen, arg("part", "late")); err != nil {
			return "", err
		}
		return fmt.Sprintf("Late check-out options for %s (standard check-out %s): %s. %s",
			c.stay.scenario.Depart.Short(), hotel.Data.Hotel.CheckOutTime, options, late.Rule), nil
	}
	t, ok := spoken.Time(said)
	o := hotel.Find(late.Options, func(o *hotel.LateOption) bool { return ok && o.Time == t })
	switch {
	case o == nil:
		return fmt.Sprintf("No late check-out at '%s'. Options: %s.", said, options), nil
	case !o.Available:
		return fmt.Sprintf("%s is %s. Options: %s.", o.Label, o.Note, options), nil
	}
	if err := c.send(scene.LatePick, arg("time", o.Time.String())); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s is selected (%s); the guest presses Request. %s", o.Label, fee(*o), late.Rule), nil
}

func (c *call) expressCheckout(ctx context.Context, _ struct{}) (string, error) {
	if !c.stay.checkedIn {
		return c.missed(ctx, "not checked in.", "You'll need to check in before you can check out.")
	}
	if c.stay.checkedOut {
		return c.missed(ctx, "already checked out.", "You're already checked out.")
	}
	if err := c.send(scene.CheckoutOpen, arg("part", "express")); err != nil {
		return "", err
	}
	due, g := c.stay.balance(), &hotel.Data.Guest
	c.lead(ctx, fmt.Sprintf("Here's your express check-out: %s on your %s. Press Check out now when you're ready.", due, g.Card), "check out now")
	return fmt.Sprintf("Express check-out is open: balance %s on the %s, receipt to %s. The guest presses Check out now.", due, g.Card, g.Email), nil
}
