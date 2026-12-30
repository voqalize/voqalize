package trip

import (
	"cmp"
	"slices"
)

// FlightOptions are the flights for the trip's route.
func (t Trip) FlightOptions() (options []*Flight) {
	for _, f := range Flights {
		if t.From != nil && t.Destination != nil && f.Origin == t.From.ID && f.Destination == t.Destination.ID {
			options = append(options, f)
		}
	}
	return options
}

// SuggestedFlight is the cheapest that does not stop on the way, or the cheapest of all.
func (t Trip) SuggestedFlight() *Flight {
	options := t.FlightOptions()
	if nonstop := Nonstop(options); nonstop != nil {
		options = nonstop
	}
	return Cheapest(options)
}

// Nonstop are the flights that do not stop on the way.
func Nonstop(flights []*Flight) (nonstop []*Flight) {
	for _, f := range flights {
		if f.Stops == 0 {
			nonstop = append(nonstop, f)
		}
	}
	return nonstop
}

// Cheapest is the first of the flights with the lowest fare, nil for none.
func Cheapest(flights []*Flight) *Flight {
	if len(flights) == 0 {
		return nil
	}
	return slices.MinFunc(flights, func(a, b *Flight) int { return cmp.Compare(a.FareAdult, b.FareAdult) })
}

// Mood is the style to choose by, for a visitor who may not have named one.
func (t Trip) Mood() Style {
	switch {
	case t.Style != "":
		return t.Style
	case len(t.Kids) > 0:
		return Family
	}
	return Relaxed
}

// Suits reports whether a hotel or an activity with these tags is for a style.
func (s Style) Suits(tags []string) bool { return slices.Contains(tags, string(s)) }

// suiting are the hotels of a city that suit the trip, or all when none does.
func (t Trip) suiting(c *City) []*Hotel {
	var suit []*Hotel
	for _, h := range c.Hotels {
		if t.Mood().Suits(h.Tags) {
			suit = append(suit, h)
		}
	}
	if suit == nil {
		return c.Hotels
	}
	return suit
}

// SuggestedStay is the hotel to suggest in a city, in its usual room.
func (t Trip) SuggestedStay(c *City) Stay {
	h := t.suiting(c)[0]
	return Stay{h, h.Rooms[0]}
}

func (t Trip) cheapestStay(c *City) Stay {
	h := slices.MinFunc(t.suiting(c), func(a, b *Hotel) int { return cmp.Compare(a.Rooms[0].Price, b.Rooms[0].Price) })
	return Stay{h, h.Rooms[0]}
}

// suggestedActivities are one for the first evening and one for each full day.
func (t Trip) suggestedActivities() []Plan {
	t.Activities = nil
	for _, d := range t.Days() {
		var wanted [][]string
		switch d.Kind {
		case Arrival:
			wanted = [][]string{{"evening"}}
		case Full:
			wanted = [][]string{{"morning", "full_day"}, {"afternoon"}}
		}
		for _, slots := range wanted {
			a := find(d.City.Activities, func(a *Activity) bool {
				return slices.Contains(slots, a.Slot) && t.Mood().Suits(a.Tags) && !t.Has(a) && t.CanAdd(a, d.N) == ""
			})
			if a != nil {
				t.Add(Plan{d.N, a})
				break
			}
		}
	}
	return t.Activities
}

// Package is the whole holiday for a complete brief, whatever was chosen before: a flight,
// a hotel in each city and activities. When that costs more than the budget, it has the
// cheapest hotels instead.
func (t Trip) Package() Trip {
	t.Flight = t.SuggestedFlight()
	book := func(pick func(*City) Stay) {
		t.Stays = nil
		for _, stop := range t.Stops() {
			t.Stays = append(t.Stays, pick(stop.City))
		}
	}
	book(t.SuggestedStay)
	t.Activities = t.suggestedActivities()
	if t.Budget != 0 && t.Price().Total > t.Budget {
		book(t.cheapestStay)
	}
	return t
}

// FromPrice is the "from" price of a destination for each of two adults: its usual nights,
// the cheapest flight and rooms, no activities, and no season.
func FromPrice(d *Destination, from *Origin) int {
	t := New()
	t.From = from
	t.GoTo(d)
	t.Nights = d.DefaultNights
	t.Split = d.Splits[t.Nights]
	t.Flight = Cheapest(t.FlightOptions())
	cheapest := func(h *Hotel) *Room {
		return slices.MinFunc(h.Rooms, func(a, b *Room) int { return cmp.Compare(a.Price, b.Price) })
	}
	for _, stop := range t.Stops() {
		h := slices.MinFunc(stop.City.Hotels, func(a, b *Hotel) int { return cmp.Compare(cheapest(a).Price, cheapest(b).Price) })
		t.Book(Stay{h, cheapest(h)})
	}
	return t.Price().PerPerson
}
