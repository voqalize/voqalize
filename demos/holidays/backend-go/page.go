package holidays

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/stage"

	"github.com/voqalize/voqalize/go/brainkit/kit"

	"github.com/voqalize/voqalize/demos/holidays/backend-go/scene"
	"github.com/voqalize/voqalize/demos/holidays/backend-go/spoken"
	"github.com/voqalize/voqalize/demos/holidays/backend-go/trip"
)

// tripFrom is the trip that the page begins the call with. Only what is sold, and what may
// be together, is taken from it.
func tripFrom(page fields) trip.Trip {
	t := trip.New()
	t.From = trip.OriginOf(page.text("from_city"))
	t.Destination = trip.DestinationOf(page.text("destination"))
	if start, ok := page["start_date"].(string); ok {
		t.Start, _ = trip.ParseDate(start)
	}
	if n, ok := page.integer("nights"); ok && t.Destination != nil && t.Destination.SoldFor(n) {
		t.Nights = n
		t.Split = t.Destination.Splits[n]
		if split := integers(page.list("split")); t.CanSplit(split) {
			t.Split = split
		}
	}
	if n, ok := page.integer("adults"); ok && 1 <= n && n <= trip.Rules.MaxTravellers {
		t.Adults = n
	}
	for _, age := range integers(page.list("kids")) {
		if 0 <= age && age <= trip.Rules.ChildMaxAge {
			t.Kids = append(t.Kids, age)
		}
	}
	if n, ok := page.integer("budget"); ok && n >= 0 {
		t.Budget = n
	}
	t.Style = styleOf(page["style"])
	if f := trip.FlightOf(page.text("flight_id")); f != nil && slices.Contains(t.FlightOptions(), f) {
		t.Flight = f
	}
	if hotels, ok := page["hotels"].(*kit.Dict); ok {
		for _, h := range *hotels {
			if stay, ok := stayFrom(kit.PyStr(h.Key), asFields(h.Value)); ok && stay.Room != nil {
				t.Book(stay)
			}
		}
	}
	for _, v := range page.list("activities") {
		if p, ok := planFrom(asFields(v)); ok && t.CanAdd(p.Activity, p.Day) == "" {
			t.Add(p)
		}
	}
	return t
}

// integers are the whole numbers in a list. The page sends some as text in its events.
func integers(list []any) (numbers []int) {
	for _, v := range list {
		if n, ok := integer(v); ok {
			numbers = append(numbers, n)
		}
	}
	return numbers
}

func styleOf(v any) trip.Style {
	style, _ := v.(string)
	if slices.Contains(trip.Style("").JSONSchemaEnum(), any(trip.Style(style))) {
		return trip.Style(style)
	}
	return ""
}

// stayFrom is a hotel picked in a city, if it is one of that city's. Its room is nil when
// the hotel has no such room.
func stayFrom(city string, picked fields) (s trip.Stay, ok bool) {
	h := trip.HotelOf(picked.text("hotel_id"))
	if h == nil || h.City.ID != city {
		return trip.Stay{}, false
	}
	return trip.Stay{Hotel: h, Room: h.Room(picked.text("room_id"))}, true
}

func planFrom(picked fields) (p trip.Plan, ok bool) {
	day, ok := picked.integer("day")
	a := trip.ActivityOf(picked.text("activity_id"))
	return trip.Plan{Day: day, Activity: a}, ok && a != nil
}

// OnRTVI is what the page says, beside whatever turn is under way: the visitor changed
// something by hand, or a move was made or refused.
func (c *call) OnRTVI(ctx context.Context, s *voqalize.Session, msg voqalize.RTVIMessage) error {
	event, ok := events.Parse(ctx, msg)
	if !ok {
		return nil
	}
	// For the log, once they are known to be ours: a name or a call_ref that the page made up
	// may be anything, and so may a result's detail and its refusals.
	var changed string
	var made stage.StageResult
	err := c.step(s, func() error {
		switch event := event.(type) {
		case LanguageChosen:
			return c.toggled(ctx, s, event.Language)
		case stage.StageEvent:
			if !slices.ContainsFunc(scene.Spec.Events, func(e stage.EventSpec) bool { return e.ID == event.Name }) {
				return nil // the Stage would log a name that may be anything
			}
			changed = event.Name
			folded, _ := c.stage.Handle(event).(stage.Folded)
			note, err := c.pageDid(ctx, s, event, folded.Note)
			if err == nil && note != "" {
				c.AppendNote("[" + note + "]")
			}
			return err
		case stage.StageResult:
			if result, ok := c.stage.Handle(event).(stage.StageResult); ok {
				made = result
				c.settle(result)
			}
		default:
			c.stage.Handle(event)
		}
		return nil
	})
	if changed != "" {
		slog.InfoContext(ctx, "holidays: the page reports a change", "event", changed)
	}
	if made.CallRef != "" {
		slog.InfoContext(ctx, "holidays: move answered", "call_ref", made.CallRef, "move", made.Move, "outcome", made.Outcome, "moved", made.Moved)
	}
	return err
}

// pageDid takes a change on the page into the call, and returns what the model reads of
// it, "" for nothing. The planner's own moves come back too, and the trip has them. Folded
// is the note that the scene has for the event. Call it in a step.
//
// Known bug, kept as in Python: folded has brackets of its own already, and so the model
// reads "[[The visitor picked …]. Total now …]".
func (c *call) pageDid(ctx context.Context, s *voqalize.Session, event stage.StageEvent, folded string) (note string, err error) {
	data := eventFields(event.Data)
	switch event.Name {
	case "trip.page_changed":
		c.page = cmp.Or(data.text("page"), c.page)
		return "", nil
	case "trip.paid":
		if ref := data.text("reference"); ref != "" {
			spelled := strings.Join(strings.Split(ref, ""), " ")
			return fmt.Sprintf("The visitor paid. Booking reference %s. It is booked.", ref),
				c.saySoon(ctx, s, fmt.Sprintf("Congratulations, you're booked! Your reference is %s.", spelled))
		}
	}
	if event.By == stage.ByAgent {
		return "", nil
	}
	switch event.Name {
	case "trip.step_changed":
		return "", nil
	case "trip.brief_changed":
		err = c.briefChanged(data.text("field"), data.text("value"))
	case "trip.nights_changed":
		var split []int
		for _, v := range data.list("split") {
			if n, ok := spoken.Int(kit.PyStr(v)); ok {
				split = append(split, n)
			}
		}
		c.trip.SplitNights(split)
	case "trip.flight_picked":
		if f := trip.FlightOf(data.text("flight_id")); f != nil {
			c.trip.Flight = f
			err = c.leadAfterClick(ctx, s, flightIn(f))
		}
	case "trip.hotel_picked":
		if stay, ok := stayFrom(data.text("city"), data); ok {
			c.trip.Book(stay)
			err = c.leadAfterClick(ctx, s, hotelIn(stay.Hotel))
		}
	case "trip.activity_added":
		if p, ok := planFrom(data); ok && !slices.Contains(c.trip.Activities, p) {
			c.trip.Add(p)
		}
	case "trip.activity_removed":
		if p, ok := planFrom(data); ok {
			c.trip.Remove(p)
		}
	}
	if err != nil || folded == "" || c.trip.Destination == nil {
		return folded, err
	}
	// Known bug, kept as in Python: a room that its hotel has not got, which the page should
	// not send, stays in the trip. The visitor gets no answer until they pick another.
	if err := c.trip.Check(); err != nil {
		return "", err
	}
	return folded + ". " + c.trip.Line(), nil
}

// leadAfterClick follows a pick made by hand, in the next quiet moment, with a happy word
// and the next step as a question. Nothing on screen moves for the visitor: their click was
// the choice, and the next one is theirs too.
func (c *call) leadAfterClick(ctx context.Context, s *voqalize.Session, ack string) error {
	return c.saySoon(ctx, s, ack+" "+offer(c.trip))
}

// briefChanged takes in one field of the brief that the visitor changed by hand.
func (c *call) briefChanged(field, value string) error {
	t := &c.trip
	number, isNumber := spoken.Int(value)
	switch field {
	case "from_city":
		if from := trip.OriginOf(value); from != nil && from != t.From {
			t.FlyFrom(from)
		}
	case "destination":
		if to := trip.DestinationOf(value); to != nil && to != t.Destination {
			t.GoTo(to)
		}
	case "start_date":
		if start, ok := trip.ParseDate(value); ok {
			t.Start = start
			t.Refit()
		}
	case "nights":
		if isNumber {
			return t.StayFor(number)
		}
	case "adults":
		if isNumber {
			t.Adults = number
			t.Refit()
		}
	case "kids":
		t.Kids = nil
		for _, age := range strings.Split(strings.ReplaceAll(value, " ", ""), ",") {
			if n, ok := spoken.Int(age); ok {
				t.Kids = append(t.Kids, n)
			}
		}
		t.Refit()
	case "budget":
		if isNumber {
			t.Budget = number
		}
	case "style":
		t.Style = cmp.Or(styleOf(value), t.Style)
	}
	return nil
}

// settleExpired gives up on the moves that the page never answered. Call it in a step.
func (c *call) settleExpired() {
	for _, result := range c.stage.Expire() {
		c.settle(result)
	}
}

// settle tells the model of a move that did not land, with what the page offers instead.
// Call it in a step.
//
// Known bug, kept as in Python: the trip is not put back, so a pick that the page refused
// stays in the trip that the model reads.
func (c *call) settle(result stage.StageResult) {
	switch result.Outcome {
	case stage.OutcomeApplied, stage.OutcomePartial, stage.OutcomeUndone:
		return
	}
	if result.Moved {
		return
	}
	why := string(result.Outcome)
	if result.Detail != nil && *result.Detail != "" {
		why = *result.Detail
	}
	for _, r := range result.Refused {
		if r.Why == "interrupted" {
			return
		}
		why += "; " + r.Arg + ": " + r.Why
		if n := len(r.Options); n > 0 {
			why += " (options: " + strings.Join(r.Options[:min(n, 8)], ", ") + ")"
		}
	}
	c.AppendNote(fmt.Sprintf("[Your %s move did not happen on screen (%s). Never say it did.]", result.Move, why))
}
