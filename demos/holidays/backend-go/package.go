package holidays

import (
	"context"
	"fmt"
	"slices"

	"github.com/voqalize/voqalize/go/brainkit/kit"

	"github.com/voqalize/voqalize/demos/holidays/backend-go/scene"
	"github.com/voqalize/voqalize/demos/holidays/backend-go/trip"
)

func (c *call) buildPackage(ctx context.Context, _ struct{}) (string, error) {
	if why := c.needBrief(); why != "" {
		return why, nil
	}
	t := c.trip.Package()
	c.trip = t
	hotels, activities := []string{}, []string{}
	for _, s := range t.Stays {
		hotels = append(hotels, s.Hotel.City.ID+":"+s.Hotel.ID+":"+s.Room.ID)
	}
	for _, p := range t.Activities {
		activities = append(activities, fmt.Sprintf("%d:%s", p.Day, p.Activity.ID))
	}
	if err := c.send(scene.Build, arg("flight_id", t.Flight.ID), arg("hotels", hotels), arg("activities", activities)); err != nil {
		return "", err
	}
	first := t.Stays[0].Hotel // to look forward to
	owe(ctx, debt{kind: afterRead, line: fmt.Sprintf(
		"Here's your whole holiday, %s all in, with %s in %s. Happy with it, or shall we change anything before you book?",
		trip.Money(t.Price().Total), first.Name, first.City.Name)})
	return "Package on screen:\n" + packageNotes(t) +
		"\nNEXT, in this same reply: the total, one or two highlights that will thrill them " +
		"(a hotel, an activity), and ask: happy to book, or change anything?", nil
}

func (c *call) tripSummary(ctx context.Context, _ struct{}) (string, error) {
	t := c.trip
	if t.Destination == nil {
		return "No trip yet. " + tripNote(t), nil
	}
	if t.Flight == nil && len(t.Stays) == 0 {
		owe(ctx, debt{kind: afterRead, line: offer(t)})
		return "Nothing is priced yet: no flight or hotel is chosen, so there is no total to say. " +
			fmt.Sprintf("Say so and lead on. %s %s", tripNote(t), nextNote(t)), nil
	}
	owe(ctx, debt{kind: afterRead, line: "Here's where your trip stands. " + offer(t)})
	return tripNote(t) + "\n" + packageNotes(t) + "\nAnswer what they asked, then lead on. " + nextNote(t), nil
}

// goToCheckout opens the page where the visitor pays.
//
// Known bug, kept as in Python: while the brief is not complete, nothing is said for a
// model that says nothing itself.
func (c *call) goToCheckout(ctx context.Context, _ struct{}) (string, error) {
	if why := c.needBrief(); why != "" {
		return why, nil
	}
	t := c.trip
	if t.Flight == nil {
		return c.notPicked(ctx, "Not yet: the trip needs a flight and a hotel in every city first.",
			"Before we book, let's pick your flight. "+offerFlights)
	}
	stops := t.Stops()
	if i := slices.IndexFunc(stops, func(s trip.Stop) bool { _, ok := t.StayIn(s.City); return !ok }); i >= 0 {
		city := stops[i].City
		return c.notPicked(ctx, fmt.Sprintf("Not yet: no hotel in %s. The trip needs a hotel in every city first.", city.Name),
			fmt.Sprintf("Almost there, but you don't have a hotel in %s yet, so I can't open the booking page. %s", city.Name, offerHotels(city)))
	}
	if err := c.send(scene.Go, arg("page", string(scene.GoPageCheckout))); err != nil {
		return "", err
	}
	kit.Landed(ctx, "Here's the review page. Check the details and press Pay when you're ready.")
	return "The review page is open. " + t.Line() + " They fill in the lead traveller and press Pay themselves.", nil
}
