package belmonte

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/voqalize/voqalize/go/brainkit/kit"

	"github.com/voqalize/voqalize/demos/belmonte/backend-go/hotel"
	"github.com/voqalize/voqalize/demos/belmonte/backend-go/scene"
	"github.com/voqalize/voqalize/demos/belmonte/backend-go/spoken"
)

// ActivityQuery is what find_activities takes.
type ActivityQuery struct {
	Kind *string `json:"kind" default:"null" jsonschema:"pools, kids, golf, sport (tennis), fitness, tours, music (tonight)."`
}

func (c *call) findActivities(_ context.Context, r ActivityQuery) (string, error) {
	kind := activityKinds.find(kit.Lower(orEmpty(r.Kind)))
	if err := c.send(scene.Go, arg("page", "activities")); err != nil {
		return "", err
	}
	var rows []string
	for _, a := range hotel.Data.Activities {
		if kind == "" || a.Kind == kind {
			rows = append(rows, activityWords(a))
		}
	}
	return "Activities on screen: " + strings.Join(rows, "; ") + ".", nil
}

// activityWords is an activity as the model reads it.
func activityWords(a hotel.Activity) string {
	per, price, booking, age := a.Per, "free", "no booking needed", ""
	if per == "" {
		per = "guest"
	}
	if a.Price != 0 {
		price = hotel.Money(a.Price) + " per " + per
	}
	if a.Bookable {
		booking = "book ahead"
	}
	if a.MinAge != 0 {
		age = fmt.Sprintf(", %d+", a.MinAge)
	}
	return fmt.Sprintf("%s (%s, %s, %s, %s%s): %s", a.Name, hotel.PlaceOf(a.Place).Name, a.Hours, price, booking, age, a.Desc)
}

// PlaceQuery is what show_on_map takes.
type PlaceQuery struct {
	Place string `json:"place" jsonschema:"An activity or a place on the resort ('kayak tour', 'the cliff pool', 'the spa')."`
}

// showOnMap pins an activity. A place without one cannot be pinned: known, as in Python.
func (c *call) showOnMap(ctx context.Context, r PlaceQuery) (string, error) {
	a := activityOf(r.Place)
	if a == nil {
		if p := like(r.Place, pointers(hotel.Data.Places), func(p *hotel.Place) string { return p.Name }); p != nil {
			a = hotel.Find(hotel.Data.Activities, func(a *hotel.Activity) bool { return a.Place == p.ID })
		}
	}
	if a == nil {
		return c.missed(ctx, fmt.Sprintf("no place '%s'.", r.Place), "I couldn't find that on the resort map.")
	}
	if err := c.send(scene.ActivityShow, arg("activity_id", a.ID), arg("map", true)); err != nil {
		return "", err
	}
	place := hotel.PlaceOf(a.Place).Name
	// Known bug, kept as in Python: "the The Compass Room bar".
	kit.Landed(ctx, fmt.Sprintf("Here it is on the map: the %s.", place))
	return fmt.Sprintf("%s pinned at the %s.", a.Name, place), nil
}

// ActivityBooking is what book_activity takes.
type ActivityBooking struct {
	Activity string `json:"activity"`
	Date     string `json:"date" jsonschema:"The day as said."`
	Time     string `json:"time" jsonschema:"The start time they chose."`
	Guests   int    `json:"guests" default:"1" limits:"ge=1,le=20"`
}

func (c *call) bookActivity(ctx context.Context, r ActivityBooking) (string, error) {
	a, s := activityOf(r.Activity), c.stay.scenario
	if a == nil {
		return c.missed(ctx, fmt.Sprintf("no activity '%s'.", r.Activity), "Which activity would you like to book?")
	}
	if !a.Bookable {
		return c.missed(ctx, a.Name+" needs no booking.", fmt.Sprintf("No booking needed for the %s: just come along, %s.", a.Name, a.Hours))
	}
	day, _ := spoken.Date(r.Date, s.Today)
	if !slices.Contains(s.BookableDates(), day) {
		return c.missed(ctx, "not a day of the stay.", fmt.Sprintf("I can book days of your stay, through %s.", s.Depart.Short()))
	}
	at, ok := spoken.Time(r.Time)
	if times := a.Free(s, day); !ok || !slices.Contains(times, at) {
		runs := list(hotel.Names(times, hotel.Time.Clock), "or")
		if runs == "" {
			return c.missed(ctx, fmt.Sprintf("%s on %s runs at no more times.", a.Name, day.Short()),
				fmt.Sprintf("The %s on %s has no more times that day.", a.Name, day.Short()))
		}
		return c.missed(ctx, fmt.Sprintf("%s on %s runs at %s.", a.Name, day.Short(), runs),
			fmt.Sprintf("The %s on %s is at %s. Which would you like?", a.Name, day.Short(), runs))
	}
	if a.Capacity != 0 && r.Guests > a.Capacity {
		return c.missed(ctx, fmt.Sprintf("at most %d.", a.Capacity), fmt.Sprintf("The %s takes up to %d people.", a.Name, a.Capacity))
	}
	err := c.send(scene.ActivityPick, arg("activity_id", a.ID), arg("date", string(day)), arg("time", at.String()), arg("guests", r.Guests))
	if err != nil {
		return "", err
	}
	price, onRoom, age := "free", "", ""
	if total := a.Total(r.Guests); total != 0 {
		price = hotel.Money(total)
		onRoom = ", " + price + " on your room"
	}
	if a.MinAge != 0 {
		age = fmt.Sprintf(" Guests must be %d or over.", a.MinAge)
	}
	c.lead(ctx, "It's all set up"+onRoom+". Press Book to confirm.", "book")
	return fmt.Sprintf("%s %s at %s for %d: %s. The guest presses Book.%s", a.Name, day.Short(), at.Clock(), r.Guests, price, age), nil
}
