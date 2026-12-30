package payrollsite

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/voqalize/voqalize-go"

	"github.com/voqalize/voqalize/go/brainkit/kit"

	"github.com/voqalize/voqalize/demos/payroll_site/backend-go/scene"
)

// SlotsRequest is what demo_slots takes.
type SlotsRequest struct {
	Day  *string `json:"day" default:"null" jsonschema:"YYYY-MM-DD, a weekday name (thursday), or tomorrow. Empty: the whole calendar."`
	Part Part    `json:"part" default:"any"`
}

func (c *call) demoSlots(ctx context.Context, _ *voqalize.Session, r SlotsRequest) (string, error) {
	days := businessDays(today())
	if r.Day == nil || *r.Day == "" {
		week := make([]string, len(days))
		for i, d := range days {
			week[i] = fmt.Sprintf("%s (%s): %d free", spokenDay(d), d.Format(isoDay), len(c.free(d, r.Part)))
		}
		return fmt.Sprintf("Free demo slots, %s: %s. Ask which day.", r.Part, strings.Join(week, "; ")), nil
	}
	day, ok := findDay(days, *r.Day)
	if !ok {
		names := make([]string, len(days))
		for i, d := range days {
			names[i] = spokenDay(d)
		}
		return "Demos are on business days only. The calendar has: " + strings.Join(names, ", ") + ". Ask which of these.", nil
	}

	if _, err := c.send(scene.CalendarShow, arg("day", day.Format(isoDay))); err != nil {
		return "", err
	}
	c.landed(ctx, "calendar")
	free := c.free(day, r.Part)
	if len(free) == 0 {
		var other []string
		for _, s := range first(4, c.free(day, AnyPart)) {
			other = append(other, s.at.spoken())
		}
		if other == nil {
			other = []string{"none"}
		}
		return fmt.Sprintf("No free %s slots on %s. Other free times that day: %s.", r.Part, spokenDay(day), strings.Join(other, ", ")), nil
	}
	var offers []string
	for _, s := range first(6, free) {
		offers = append(offers, fmt.Sprintf("%s with %s (%s)", s.at.spoken(), s.rep.Name, s.id))
	}
	return fmt.Sprintf("Free on %s (%s), IST: %s. Each demo is 30 minutes.", spokenDay(day), r.Part, strings.Join(offers, "; ")), nil
}

// findDay is the first of the calendar's days that said names: 2026-12-10, thursday, thu,
// tomorrow, 10 december or december 10.
func findDay(days []time.Time, said string) (time.Time, bool) {
	said = kit.Lower(kit.Strip(said))
	if said == "tomorrow" {
		said = today().AddDate(0, 0, 1).Format(isoDay)
	}
	for _, d := range days {
		for _, layout := range []string{isoDay, "Monday", "Mon", "2 January", "January 2"} {
			if said == strings.ToLower(d.Format(layout)) {
				return d, true
			}
		}
	}
	return time.Time{}, false
}

// free are a day's slots that nobody has, this visitor included.
func (c *call) free(day time.Time, part Part) []slot {
	return slices.DeleteFunc(slotsOn(day), func(s slot) bool {
		return s.taken || c.booked[s.id] || part != AnyPart && s.at.part() != part
	})
}

func first[T any](n int, items []T) []T { return items[:min(n, len(items))] }

// Topic is what a demo is about: an id of book_page.topics in content/site.json.
type Topic string

const (
	Walkthrough Topic = "walkthrough"
	Migration   Topic = "migration"
	Compliance  Topic = "compliance"
	Pricing     Topic = "pricing"
)

// JSONSchemaEnum lists the topics, for the model.
func (Topic) JSONSchemaEnum() []any { return []any{Walkthrough, Migration, Compliance, Pricing} }

func (t Topic) label() string {
	topics := site.BookPage.Topics
	return topics[slices.IndexFunc(topics, func(l labelled) bool { return l.ID == string(t) })].Label
}

// HoldRequest is what hold_slot takes.
type HoldRequest struct {
	SlotID         string  `json:"slot_id" jsonschema:"A free slot id from demo_slots, 2026-11-19-1030-kavya."`
	Name           string  `json:"name" jsonschema:"The visitor's name."`
	Company        string  `json:"company" jsonschema:"Their company."`
	Email          *string `json:"email" default:"null" jsonschema:"Their work email."`
	EmailConfirmed bool    `json:"email_confirmed" default:"false" jsonschema:"True only after you read the email back and they said yes."`
	Headcount      *int    `json:"headcount" default:"null"`
	Topic          Topic   `json:"topic" default:"walkthrough"`
}

func (c *call) holdSlot(ctx context.Context, _ *voqalize.Session, r HoldRequest) (string, error) {
	picked, ok := parseSlot(r.SlotID)
	if !ok || !slices.Contains(businessDays(today()), picked.day) {
		return r.SlotID + " is not a slot on the calendar. Call demo_slots for the day.", nil
	}
	if picked.taken || c.booked[picked.id] {
		return picked.id + " is taken. Offer a free one from demo_slots.", nil
	}
	name, company := kit.Strip(r.Name), kit.Strip(r.Company)
	if name == "" || company == "" {
		return "Ask for their name and company first.", nil
	}
	email, note := r.checkEmail()

	if _, err := c.send(scene.Pick, arg("slot_id", picked.id)); err != nil {
		return "", err
	}
	c.landed(ctx, "pick")
	form := []struct {
		field scene.BookingFillField
		value string
	}{
		{scene.BookingFillFieldName, name},
		{scene.BookingFillFieldCompany, company},
		{scene.BookingFillFieldHeadcount, ""},
		{scene.BookingFillFieldTopic, string(r.Topic)},
		{scene.BookingFillFieldEmail, email},
	}
	if r.Headcount != nil && *r.Headcount != 0 {
		form[2].value = strconv.Itoa(*r.Headcount)
	}
	for _, f := range form {
		if f.value == "" {
			continue
		}
		if _, err := c.send(scene.BookingFill, arg("field", string(f.field)), arg("value", f.value)); err != nil {
			return "", err
		}
	}

	when := picked.when(c.lang)
	if email == "" {
		c.held = nil
		return fmt.Sprintf("Picked %s with %s, form filled for %s at %s. %s", when, picked.rep.Name, name, company, note), nil
	}
	c.held = &hold{slot: picked, name: name, turn: c.turns}
	return fmt.Sprintf(`Held: %s IST with %s, for %s at %s, %s, topic %s. Ask them to confirm, e.g. "%s" Nothing is booked until they say yes.`,
		when, picked.rep.Name, name, company, email, r.Topic.label(), fill(askLine[c.lang], "when", when, "rep", picked.firstName())), nil
}

// checkEmail is the email to put on the form, or "" and what the model should do about it.
//
// Known bug, kept as in Python: "asha at inkwell dot example" is refused here, and
// update_lead takes it.
func (r HoldRequest) checkEmail() (email, note string) {
	if r.Email == nil || *r.Email == "" {
		return "", "The form still needs their work email: ask for it, read it back, then hold again."
	}
	email = kit.Lower(kit.Strip(*r.Email))
	switch {
	case !isEmail(email):
		return "", kit.PyRepr(*r.Email) + " is not an email address; ask them to spell it."
	case !r.EmailConfirmed:
		return "", "Email not filled: read " + email + " back and hold again once they say yes."
	}
	return email, ""
}

// isEmail says whether s is one word with one @, and a dot inside what follows it: in
// Python ^[^\s@]+@[^\s@]+\.[^\s@]+$, whose \s knows more spaces than a Go regexp's.
func isEmail(s string) bool {
	name, domain, _ := strings.Cut(s, "@")
	return name != "" && len(domain) > 2 && !strings.Contains(domain, "@") &&
		strings.Contains(domain[1:len(domain)-1], ".") && slices.Equal(kit.Fields(s), []string{s})
}

// ConfirmRequest is what confirm_booking takes.
type ConfirmRequest struct {
	VisitorSaidYes bool `json:"visitor_said_yes" jsonschema:"True only when they just said yes to the booking."`
}

func (c *call) confirmBooking(ctx context.Context, _ *voqalize.Session, r ConfirmRequest) (string, error) {
	if c.held == nil {
		return "Nothing is held. Pick a free slot with hold_slot first.", nil
	}
	if !r.VisitorSaidYes || c.held.turn >= c.turns {
		return "Not booked: ask them to confirm first and wait for their yes.", nil
	}
	var line string
	if err := c.confirm(&line); err != nil {
		return "", err
	}
	kit.Landed(ctx, line)
	return "confirming; the page answers with the confirmation", nil
}

// confirm presses Confirm booking on the page for the slot that is held, and sets line to
// what is said meanwhile. The page's answer comes to [call.settle]. Call it in a step.
func (c *call) confirm(line *string) error {
	held := c.held
	c.held = nil
	ref, err := c.send(scene.Confirm)
	if err != nil {
		return err
	}
	c.flights[ref] = held
	c.AppendNote(fmt.Sprintf("[They said yes: confirming %s for %s. The page answers; do not confirm again.]", held.slot.id, held.name))
	*line = bookingLine[c.lang]
	return nil
}
