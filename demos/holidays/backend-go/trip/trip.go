package trip

import (
	"fmt"
	"slices"
	"time"
)

// Trip is one trip, as the page keeps it too. What is not chosen yet is its field's zero
// value.
//
// A Trip is a value: a copy can be tried out with another pick, and the trip it was copied
// from stays as it is. So no method writes into a slice that a copy may share.
type Trip struct {
	From        *Origin
	Destination *Destination
	Start       time.Time // the day they leave home
	Nights      int
	Adults      int
	Kids        []int // each child's age
	Budget      int   // in rupees for everyone, 0 for none
	Style       Style
	Split       []int // nights in each of the destination's cities, 0 for one left out
	Flight      *Flight
	Stays       []Stay // one for each city that has a hotel, in the order they were chosen
	Activities  []Plan
}

// Stay is the hotel in one city.
type Stay struct {
	Hotel *Hotel
	Room  *Room
}

// Plan is an activity on a day of the trip. The first day is 1.
type Plan struct {
	Day      int
	Activity *Activity
}

// New is an empty trip for two.
func New() Trip { return Trip{Adults: 2} }

// Missing is what the brief needs before there can be flights, by the page's names.
func (t Trip) Missing() []string {
	var need []string
	if t.From == nil {
		need = append(need, "from_city")
	}
	if t.Destination == nil {
		need = append(need, "destination")
	}
	if t.Start.IsZero() {
		need = append(need, "start_date")
	}
	if t.Nights == 0 {
		need = append(need, "nights")
	}
	return need
}

// Travellers is how many people go.
func (t Trip) Travellers() int { return t.Adults + len(t.Kids) }

// infants and children are the kids by what they pay. A child of twelve is no kid here.
func (t Trip) infants() (n int) {
	for _, age := range t.Kids {
		if age <= Rules.InfantMaxAge {
			n++
		}
	}
	return n
}

func (t Trip) children() int { return len(t.Kids) - t.infants() }

// StayIn is the hotel chosen in a city.
func (t Trip) StayIn(c *City) (s Stay, ok bool) {
	i := slices.IndexFunc(t.Stays, func(s Stay) bool { return s.Hotel.City == c })
	if i < 0 {
		return Stay{}, false
	}
	return t.Stays[i], true
}

// Has reports whether an activity is on some day of the trip.
func (t Trip) Has(a *Activity) bool {
	return slices.ContainsFunc(t.Activities, func(p Plan) bool { return p.Activity == a })
}

// Check fails for a trip that cannot be read or priced: one whose hotel has not got the
// room. Only the page can report such a pick.
func (t Trip) Check() error {
	for _, s := range t.Stays {
		if s.Room == nil {
			return fmt.Errorf("the trip has a room that %s does not", s.Hotel.ID)
		}
	}
	return nil
}

// ─── Changes ─────────────────────────────────────────────────────────────────

// Book puts a hotel in for its city, in place of the one there.
func (t *Trip) Book(s Stay) {
	stays := slices.Clone(t.Stays)
	i := slices.IndexFunc(stays, func(old Stay) bool { return old.Hotel.City == s.Hotel.City })
	if i < 0 {
		stays = append(stays, s)
	} else {
		stays[i] = s
	}
	t.Stays = stays
}

// Add puts an activity on a day, whether it fits there or not: see [Trip.CanAdd].
func (t *Trip) Add(p Plan) { t.Activities = append(slices.Clip(t.Activities), p) }

// Remove takes an activity off a day.
func (t *Trip) Remove(p Plan) {
	t.Activities = slices.DeleteFunc(slices.Clone(t.Activities), func(q Plan) bool { return q == p })
}

// FlyFrom changes the city they fly from, which no flight chosen before fits.
func (t *Trip) FlyFrom(o *Origin) { t.From, t.Flight = o, nil }

// GoTo changes the destination. Nothing chosen for the one before stays but the number of
// nights, if the new one is sold for so many.
func (t *Trip) GoTo(d *Destination) {
	t.Destination, t.Flight, t.Stays, t.Activities = d, nil, nil, nil
	if !d.SoldFor(t.Nights) {
		t.Nights = 0
	}
	t.Split = d.Splits[t.Nights]
}

// StayFor changes the length of the trip.
//
// Known bug, kept as in Python: a number of nights that the destination is not sold for,
// which the page should not send, is an error and stays in the trip all the same, over the
// split and the days of the old one.
func (t *Trip) StayFor(nights int) error {
	if nights == t.Nights && nights != 0 {
		return nil
	}
	t.Nights = nights
	var split []int
	if t.Destination != nil {
		if split = t.Destination.Splits[nights]; split == nil {
			return fmt.Errorf("%s is not sold for %d nights", t.Destination.ID, nights)
		}
	}
	t.resplit(split)
	return nil
}

// SplitNights shares the nights out over the cities. A split that cannot be served changes
// nothing.
func (t *Trip) SplitNights(split []int) {
	if t.CanSplit(split) {
		t.resplit(split)
	}
}

// resplit also lets go of the hotels in cities that have no nights now, and of the
// activities that no longer fit.
func (t *Trip) resplit(split []int) {
	t.Split = split
	stops := t.Stops()
	t.Stays = slices.DeleteFunc(slices.Clone(t.Stays), func(s Stay) bool {
		return !slices.ContainsFunc(stops, func(stop Stop) bool { return stop.City == s.Hotel.City })
	})
	t.Refit()
}

// Refit looks at every activity again, in order, and takes off the ones that no longer
// fit, which it returns.
func (t *Trip) Refit() (dropped []*Activity) {
	plans := t.Activities
	t.Activities = nil
	for _, p := range plans {
		if t.CanAdd(p.Activity, p.Day) == "" {
			t.Add(p)
		} else {
			dropped = append(dropped, p.Activity)
		}
	}
	return dropped
}

// ─── The route ───────────────────────────────────────────────────────────────

// Stop is a city of the route and the nights there.
type Stop struct {
	City   *City
	Nights int
}

// Stops are the cities that have nights, in the order they are travelled.
func (t Trip) Stops() (stops []Stop) {
	for i, n := range t.Split {
		if n > 0 {
			stops = append(stops, Stop{t.Destination.Cities[i], n})
		}
	}
	return stops
}

// NightsIn is the nights in a city, 0 for one the trip does not stop in.
func (t Trip) NightsIn(c *City) int {
	for _, s := range t.Stops() {
		if s.City == c {
			return s.Nights
		}
	}
	return 0
}

// CanSplit reports whether the nights can be shared out like that: a number for each city,
// the trip's nights in all, a way from each city to the next, and the arrival in a city
// that is reached from the airport.
func (t Trip) CanSplit(split []int) bool {
	d := t.Destination
	if d == nil || t.Nights == 0 || len(split) != len(d.Cities) {
		return false
	}
	sum := 0
	for _, n := range split {
		if n < 0 {
			return false
		}
		sum += n
	}
	if sum != t.Nights {
		return false
	}
	t.Split = split
	stops := t.Stops()
	for i := range stops[1:] {
		if d.between(stops[i].City, stops[i+1].City) == nil {
			return false
		}
	}
	first := d.arrival().To
	return first == "first" || first == stops[0].City.ID
}
