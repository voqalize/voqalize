package holidays

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/voqalize/voqalize-go/stage"

	"github.com/voqalize/voqalize/demos/holidays/backend-go/scene"
	"github.com/voqalize/voqalize/demos/holidays/backend-go/spoken"
	"github.com/voqalize/voqalize/demos/holidays/backend-go/trip"
)

// DestinationQuery is what list_destinations takes.
type DestinationQuery struct {
	Style    *trip.Style `json:"style" default:"null"`
	Month    *string     `json:"month" default:"null" jsonschema:"A month they mentioned, to say what is in season."`
	Domestic *bool       `json:"domestic" default:"null" jsonschema:"True for India only, False for abroad."`
}

func (c *call) listDestinations(_ context.Context, q DestinationQuery) (string, error) {
	from := c.trip.From
	if from == nil {
		from = trip.OriginOf("DEL")
	}
	month := 0
	if said := orEmpty(q.Month); said != "" {
		day, ok, err := departureSaid(said, c.today)
		if err != nil {
			return "", err
		}
		if ok {
			month = int(day.Month())
		}
	}
	var lines []string
	for _, d := range trip.Destinations {
		if q.Domestic != nil && *q.Domestic != d.Domestic || !hasStyle(d, orEmpty(q.Style)) {
			continue
		}
		country := d.Country
		if d.Domestic {
			country = "India"
		}
		season := ""
		if month != 0 {
			season = " Not its best season then."
			if slices.Contains(d.BestMonths, month) {
				season = " In season then."
			}
		}
		lines = append(lines, fmt.Sprintf("%s (%s): %s. From %s per person from %s, %d nights.%s",
			d.Name, country, d.Tagline, trip.Money(trip.FromPrice(d, from)), from.Name, d.DefaultNights, season))
	}
	return strings.Join(lines, "\n"), nil
}

// hasStyle reports whether a destination has an activity of a style, "" for any.
func hasStyle(d *trip.Destination, style trip.Style) bool {
	return style == "" || slices.ContainsFunc(d.Cities, func(c *trip.City) bool {
		return slices.ContainsFunc(c.Activities, func(a *trip.Activity) bool { return style.Suits(a.Tags) })
	})
}

// TripBrief is what set_trip takes.
type TripBrief struct {
	FromCity        *string     `json:"from_city" default:"null" jsonschema:"City or airport they fly from, as said."`
	Destination     *string     `json:"destination" default:"null" jsonschema:"Destination, or a city in it (Ubud means Bali), as said."`
	StartDate       *string     `json:"start_date" default:"null" jsonschema:"Departure from home, YYYY-MM-DD."`
	Month           *string     `json:"month" default:"null" jsonschema:"A month when they gave no date: 'February' or '2027-02'."`
	Nights          *int        `json:"nights" default:"null"`
	Adults          *int        `json:"adults" default:"null"`
	KidsAges        *[]int      `json:"kids_ages" default:"null" jsonschema:"Every child's age. An empty list removes the children."`
	Budget          *int        `json:"budget" default:"null" jsonschema:"Budget in rupees; 0 removes it."`
	BudgetPerPerson bool        `json:"budget_per_person" default:"false" jsonschema:"True when the budget was per person."`
	Style           *trip.Style `json:"style" default:"null"`
}

// JSONSchemaDescription is what the model reads of the type.
func (TripBrief) JSONSchemaDescription() string {
	return "Any part of the brief the visitor gave. Leave out what they did not say."
}

// changes are what set_trip makes of a brief: the fields that go to the page, in order,
// and what the model has to know.
type changes struct {
	sent  []stage.ToolArg
	notes []string
}

func (ch *changes) send(field string, value stage.ArgValue) {
	ch.sent = append(ch.sent, arg(field, value))
}

func (ch *changes) note(format string, args ...any) {
	ch.notes = append(ch.notes, fmt.Sprintf(format, args...))
}

func (c *call) setTrip(ctx context.Context, r TripBrief) (string, error) {
	t := &c.trip
	var ch changes
	setRoute(t, r, &ch)
	if err := setStart(t, r, &ch, c.today); err != nil {
		return "", err
	}
	setTravellers(t, r, &ch)
	if err := setNightsOf(t, r, &ch); err != nil {
		return "", err
	}
	if r.Budget != nil {
		budget := *r.Budget
		if r.BudgetPerPerson {
			budget *= t.Travellers()
		}
		if why := spoken.Implausible(budget, c.heard); why != "" {
			ch.notes = slices.Insert(ch.notes, 0, why) // to be confirmed before anything else
		} else if budget != t.Budget {
			t.Budget = budget
			ch.send("budget", budget)
		}
	}
	if style := orEmpty(r.Style); style != "" && style != t.Style {
		t.Style = style
		ch.send("style", string(style))
	}
	if dropped := t.Refit(); dropped != nil {
		ch.note("Dropped because they no longer fit: %s.", activityNames(dropped))
	}
	if ch.sent != nil {
		if err := c.send(scene.Brief, ch.sent...); err != nil {
			return "", err
		}
	}
	owe(ctx, debt{kind: afterRead, line: briefLine(*t)})
	return strings.Join(append(ch.notes, "Brief now: "+tripNote(*t), afterBrief(*t)), "\n"), nil
}

func setRoute(t *trip.Trip, r TripBrief, ch *changes) {
	if said := orEmpty(r.FromCity); said != "" {
		if from := originSaid(said); from == nil {
			ch.note("Wanderloom does not fly from %s. It flies from %s.", said,
				names(trip.Origins, func(o *trip.Origin) string { return o.Name }))
		} else if from != t.From {
			t.FlyFrom(from)
			ch.send("from_city", from.ID)
		}
	}
	if said := orEmpty(r.Destination); said != "" {
		if to := destinationSaid(said); to == nil {
			ch.note("Wanderloom does not sell %s. It sells %s.", said,
				names(trip.Destinations, func(d *trip.Destination) string { return d.Name }))
		} else if to != t.Destination {
			t.GoTo(to)
			ch.send("destination", to.ID)
		}
	}
}

func setStart(t *trip.Trip, r TripBrief, ch *changes, today time.Time) error {
	var start time.Time
	if said := orEmpty(r.StartDate); said != "" {
		var ok bool
		if start, ok = trip.ParseDate(said); !ok {
			ch.note("%s is not a date.", said)
			return nil
		}
	} else if said := orEmpty(r.Month); said != "" {
		var ok bool
		var err error
		if start, ok, err = departureSaid(said, today); err != nil {
			return err
		}
		if !ok {
			ch.note("%s is not a month I can use.", said)
			return nil
		}
		ch.note("For %s I picked %s; they can change the date.", said, trip.Date(start))
	} else {
		return nil
	}
	if earliest := trip.Earliest(today); start.Before(earliest) {
		ch.note("Trips must leave on or after %s; the date was not set.", trip.Date(earliest))
	} else if !start.Equal(t.Start) {
		t.Start = start
		ch.send("start_date", start.Format(time.DateOnly))
	}
	return nil
}

func setTravellers(t *trip.Trip, r TripBrief, ch *changes) {
	if r.Adults == nil && r.KidsAges == nil {
		return
	}
	adults, ages := t.Adults, t.Kids
	if r.Adults != nil {
		adults = *r.Adults
	}
	if r.KidsAges != nil {
		ages = *r.KidsAges
	}
	var kids, older []int
	for _, age := range ages {
		if age > trip.Rules.ChildMaxAge {
			older = append(older, age)
		} else {
			kids = append(kids, age)
		}
	}
	if older != nil {
		adults += len(older)
		ch.note("Children aged %s count as adults.", numbers(older))
	}
	if adults < 1 || adults+len(kids) > trip.Rules.MaxTravellers {
		ch.note("A booking here is 1 to %d travellers with at least one adult; not changed.", trip.Rules.MaxTravellers)
		return
	}
	if adults != t.Adults {
		t.Adults = adults
		ch.send("adults", adults)
	}
	if !slices.Equal(kids, t.Kids) {
		t.Kids = kids
		ch.send("kids", digits(kids))
	}
}

func setNightsOf(t *trip.Trip, r TripBrief, ch *changes) error {
	if r.Nights == nil {
		return nil
	}
	nights, d := *r.Nights, t.Destination
	if d != nil && !d.SoldFor(nights) {
		ch.note("%s is sold for %d to %d nights; nights not set.", d.Name, d.Nights[0], d.Nights[1])
		return nil
	}
	if nights == t.Nights && nights != 0 { // no nights are sent on, as in Python
		return nil
	}
	ch.send("nights", nights)
	return t.StayFor(nights)
}

// afterBrief is what the model does next: ask for what is missing, or lead on.
func afterBrief(t trip.Trip) string {
	d, missing := t.Destination, t.Missing()
	if missing == nil {
		return fmt.Sprintf("The brief is complete. NEXT, in this same reply: be excited for them, with one vivid "+
			"detail of %s (%s), then offer the two ways: the flights first, "+
			"or the whole package built in one go.", d.Name, d.Tagline)
	}
	ask := map[string]string{
		"from_city":   "where they fly from",
		"destination": "where to",
		"start_date":  "when (a date or a month)",
		"nights":      "how many nights",
	}
	var asks []string
	for _, field := range missing {
		asks = append(asks, ask[field])
	}
	tail := "Still need: " + strings.Join(asks, ", ") + ". React warmly to what they gave, then ask only for that."
	if d != nil && t.Nights == 0 {
		tail += fmt.Sprintf(" %s is sold for %d to %d nights, usually %d.", d.Name, d.Nights[0], d.Nights[1], d.DefaultNights)
	}
	return tail
}

// orEmpty is what an optional argument holds, and the zero value when it was left out.
func orEmpty[T any](p *T) (v T) {
	if p != nil {
		v = *p
	}
	return v
}

// names is a list of things by name: "Delhi, Mumbai".
func names[T any](items []*T, name func(*T) string) string {
	var out []string
	for _, item := range items {
		out = append(out, name(item))
	}
	return strings.Join(out, ", ")
}

func activityNames(activities []*trip.Activity) string {
	return names(activities, func(a *trip.Activity) string { return a.Name })
}

func cityNames(cities []*trip.City) string {
	return names(cities, func(c *trip.City) string { return c.Name })
}

// digits are numbers as a move's list carries them.
func digits(ns []int) []string {
	texts := []string{}
	for _, n := range ns {
		texts = append(texts, strconv.Itoa(n))
	}
	return texts
}
