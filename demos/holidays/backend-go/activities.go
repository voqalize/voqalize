package holidays

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/voqalize/voqalize/demos/holidays/backend-go/scene"
	"github.com/voqalize/voqalize/demos/holidays/backend-go/trip"
)

// fitting are the activities that can still go in the trip, each on every day that has room
// for it: those of the trip's style first, and then by day. City nil is any city, and day 0
// any day.
func fitting(t trip.Trip, city *trip.City, day int) (fits []trip.Plan) {
	for _, d := range t.Days() {
		if day != 0 && d.N != day || city != nil && d.City != city {
			continue
		}
		stay, booked := t.StayIn(d.City)
		for _, a := range d.City.Activities {
			if t.Has(a) || t.CanAdd(a, d.N) != "" || booked && included(a, stay.Hotel) {
				continue
			}
			fits = append(fits, trip.Plan{Day: d.N, Activity: a})
		}
	}
	slices.SortStableFunc(fits, func(a, b trip.Plan) int {
		switch suits := t.Mood().Suits(a.Activity.Tags); {
		case suits == t.Mood().Suits(b.Activity.Tags):
			return a.Day - b.Day
		case suits:
			return -1
		}
		return 1
	})
	return fits
}

// included reports whether a hotel gives its guests an activity anyway, by its words: a
// planner who sells a dolphin cruise that the resort includes looks a fool.
func included(a *trip.Activity, h *trip.Hotel) bool {
	return slices.ContainsFunc(h.Inclusions, func(inclusion string) bool {
		given := strings.Fields(fold(inclusion))
		return !slices.ContainsFunc(strings.Fields(fold(a.Name)), func(w string) bool { return !slices.Contains(given, w) })
	})
}

// ActivitiesRequest is what suggest_activities takes.
type ActivitiesRequest struct {
	Day  *int    `json:"day" default:"null" jsonschema:"A day of the holiday, 1 = arrival day."`
	City *string `json:"city" default:"null"`
}

func (c *call) suggestActivities(ctx context.Context, r ActivitiesRequest) (string, error) {
	if why := c.needBrief(); why != "" {
		return why, nil
	}
	t, day := c.trip, orEmpty(r.Day)
	var city *trip.City // any, for one that is not on the trip
	if said := orEmpty(r.City); said != "" {
		city = citySaid(t, said)
	}
	fits := fitting(t, city, day)
	if err := c.send(scene.Step, arg("step", string(scene.StepStepDays))); err != nil {
		return "", err
	}
	if fits == nil {
		if days := t.Days(); 1 <= day && day <= len(days) && days[day-1].Travelling() {
			return fmt.Sprintf("Day %d is a travel day with only the evening free, and nothing else fits it.", day), nil
		}
		return "Nothing more fits there: the slots are taken, it is a travel day, or the ages or weekday rule it out.", nil
	}
	owe(ctx, debt{kind: afterRead, line: activityLine(t, fits[0])})
	return activityNotes(t, fits, 8) +
		"\nSuggest one or two that suit them, each with one vivid detail and the price, and ask " +
		"whether to add one.\n" + ahead(t, nil), nil
}

// ActivityChoice is what add_activity and remove_activity take.
type ActivityChoice struct {
	Activity string `json:"activity" jsonschema:"The activity's name as said."`
	Day      *int   `json:"day" default:"null" jsonschema:"The day, if they said one."`
}

func (c *call) addActivity(ctx context.Context, r ActivityChoice) (string, error) {
	if why := c.needBrief(); why != "" {
		return c.notPicked(ctx, why, askMissing(c.trip))
	}
	t := &c.trip
	var activities []*trip.Activity
	for _, city := range t.Destination.Cities {
		activities = append(activities, city.Activities...)
	}
	a := named(activities, r.Activity, func(a *trip.Activity) string { return a.Name })
	if a == nil {
		return c.notPicked(ctx, fmt.Sprintf("No activity on this trip is called '%s'. Use suggest_activities.", r.Activity),
			"Sorry, I couldn't find that activity on this trip. Shall I suggest a few?")
	}
	var fits []int // the days it can go on
	for _, d := range t.Days() {
		if t.CanAdd(a, d.N) == "" {
			fits = append(fits, d.N)
		}
	}
	var day int
	switch {
	case r.Day != nil:
		day = *r.Day
	case fits != nil:
		day = fits[0]
	default:
		return c.notPicked(ctx, fmt.Sprintf("%s does not fit any day: %s.", a.Name, t.CanAdd(a, 1)),
			fmt.Sprintf("Sorry, the %s doesn't fit any day of this trip.", a.Name))
	}
	if why := t.CanAdd(a, day); why != "" {
		where, instead := "", ""
		if fits != nil {
			where = fmt.Sprintf(" It fits day %s.", numbers(fits))
			instead = fmt.Sprintf(" Shall I put it on day %d instead?", fits[0])
		}
		return c.notPicked(ctx, fmt.Sprintf("Not added: %s.%s", why, where), fmt.Sprintf("I couldn't put it on day %d: %s.%s", day, why, instead))
	}
	t.Add(trip.Plan{Day: day, Activity: a})
	if err := c.send(scene.Add, arg("activity_id", a.ID), arg("day", day)); err != nil {
		return "", err
	}
	done := fmt.Sprintf("%s is on day %d, %s. %s\n", a.Name, day, trip.Money(t.ActivityPrice(a)), t.Line())
	ack := a.Name + " is on day " + strconv.Itoa(day) + "."
	if step, _ := nextStep(*t); step != thePackage {
		next, err := c.advance(ctx, ack)
		return done + next, err
	}
	more := fitting(*t, nil, 0)
	if more == nil {
		owe(ctx, debt{kind: afterPick, line: ack + " " + offerPackage, next: offerPackage, cover: packageWords})
		return done + "Nothing more fits their days; the package or review and book is next.", nil
	}
	next := activityLine(*t, more[0])
	owe(ctx, debt{kind: afterPick, line: ack + " " + next, next: next, cover: append(namesOf(more), packageWords...)})
	return done + "They have been offered one more (by you, or in the brain's words just " +
		"after) or the package; take their answer. What else fits:\n" + activityNotes(*t, more, 4), nil
}

func (c *call) removeActivity(ctx context.Context, r ActivityChoice) (string, error) {
	var activities []*trip.Activity // in the trip, on the day that was said
	days := map[*trip.Activity]int{}
	for _, p := range c.trip.Activities {
		if r.Day != nil && *r.Day != p.Day {
			continue
		}
		if days[p.Activity] == 0 {
			activities = append(activities, p.Activity)
		}
		days[p.Activity] = p.Day
	}
	a := named(activities, r.Activity, func(a *trip.Activity) string { return a.Name })
	if a == nil {
		if activities == nil {
			return c.notPicked(ctx, "That is not in the trip. In it: no activities.", "That one isn't in your trip.")
		}
		var has []string
		for _, a := range activities {
			has = append(has, a.Name)
		}
		return c.notPicked(ctx, "That is not in the trip. In it: "+strings.Join(has, ", ")+".",
			"That one isn't in your trip; it has "+list(has, "and")+".")
	}
	day := days[a]
	c.trip.Remove(trip.Plan{Day: day, Activity: a})
	if err := c.send(scene.Remove, arg("activity_id", a.ID), arg("day", day)); err != nil {
		return "", err
	}
	owe(ctx, debt{kind: afterPick, line: a.Name + " is off the plan. " + offer(c.trip)})
	return fmt.Sprintf("%s is off day %d. %s NEXT: %s", a.Name, day, c.trip.Line(), nextNote(c.trip)), nil
}
