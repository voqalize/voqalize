package trip

import (
	"fmt"
	"math"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// Money writes an amount of rupees in Indian grouping: ₹1,25,000.
func Money(rupees int) string { return kit.Rupees(float64(rupees)) }

// percent is pct of an amount.
func percent(amount, pct int) float64 { return float64(amount*pct) / 100 }

// halfUp rounds a half up, as the page does. Python's own round, and [kit.Rupees], round it
// to the even number.
func halfUp(x float64) int { return int(math.Floor(x + 0.5)) }

// toTen rounds to ten rupees.
func toTen(x float64) int { return halfUp(x/10) * 10 }

// SeasonPct is what the month makes of a fare, in per cent.
func (t Trip) SeasonPct() int {
	if pct, ok := Rules.Season[int(t.Start.Month())]; ok && !t.Start.IsZero() {
		return pct
	}
	return 100
}

// Fare is a flight's price on this trip, for an adult and for the group.
func (t Trip) Fare(f *Flight) (adult, group int) {
	adult = toTen(percent(f.FareAdult, t.SeasonPct()))
	child := toTen(percent(adult, Rules.ChildFarePct))
	return adult, adult*t.Adults + child*t.children() + Rules.InfantFare*t.infants()
}

// Rooms is how many rooms they need in each hotel. Children sleep in their parents'.
func (t Trip) Rooms() int { return (t.Adults + Rules.AdultsPerRoom - 1) / Rules.AdultsPerRoom }

// StayPrice is a hotel's price for the nights in its city.
func (t Trip) StayPrice(s Stay) int { return s.Room.Price * t.NightsIn(s.Hotel.City) * t.Rooms() }

// ActivityPrice is an activity's price for the group.
func (t Trip) ActivityPrice(a *Activity) int {
	return a.PriceAdult*t.Adults + a.PriceChild*t.children()
}

// Ride is a transfer of the trip, as it is said and priced for this group.
type Ride struct {
	ID, Label, Mode string
	Price           int
}

// Rides are the transfers of the trip: from the airport, between its cities, and back.
func (t Trip) Rides() (rides []Ride) {
	stops := t.Stops()
	if stops == nil {
		return nil
	}
	d := t.Destination
	first, last := stops[0].City, stops[len(stops)-1].City
	arrive, depart := d.arrival(), d.departure()
	rides = append(rides, t.ride(arrive, arrive.From+" → "+first.Name, first))
	for i := range stops[1:] {
		a, b := stops[i].City, stops[i+1].City
		rides = append(rides, t.ride(d.between(a, b), a.Name+" → "+b.Name, b))
	}
	return append(rides, t.ride(depart, last.Name+" → "+depart.To, last))
}

// ride prices a transfer. City is the one whose hotel sets the price, where a hotel does.
func (t Trip) ride(x *transfer, label string, city *City) Ride {
	r := Ride{ID: x.ID, Label: label, Mode: x.Mode}
	if x.Pricing == "per_vehicle" {
		kind := t.vehicle()
		r.Price = x.Prices[kind]
		r.Mode = "private " + map[string]string{"sedan": "car", "suv": "SUV", "van": "van"}[kind]
		return r
	}
	adult, child := x.Prices["adult"], x.Prices["child"]
	if x.ByHotel != nil {
		r.Mode, adult, child = "boat or seaplane, set by the resort", 0, 0
		if s, ok := t.StayIn(city); ok {
			set := x.ByHotel[s.Hotel.ID]
			r.Mode, adult, child = set.Mode, set.Adult, set.Child
		}
	}
	r.Price = adult*t.Adults + child*t.children()
	return r
}

// vehicle is the smallest that seats them all.
func (t Trip) vehicle() string {
	for _, v := range Rules.Vehicles {
		if t.Travellers() <= v.seats {
			return v.kind
		}
	}
	return Rules.Vehicles[len(Rules.Vehicles)-1].kind
}

func (d *Destination) between(a, b *City) *transfer {
	return find(d.Transfers, func(x *transfer) bool { return x.From == a.ID && x.To == b.ID })
}

// arrival is the way from the airport, and departure the way back to it: the first transfer
// and the last.
func (d *Destination) arrival() *transfer   { return d.Transfers[0] }
func (d *Destination) departure() *transfer { return d.Transfers[len(d.Transfers)-1] }

// Price is what a trip costs, in rupees for the group.
type Price struct {
	Flights, Hotels, Transfers, Activities int
	GST                                    int // on all but the flights
	Total, PerPerson                       int
}

// Price adds up what is chosen so far. The trip must pass [Trip.Check].
func (t Trip) Price() (p Price) {
	if t.Flight != nil {
		_, p.Flights = t.Fare(t.Flight)
	}
	for _, s := range t.Stays {
		p.Hotels += t.StayPrice(s)
	}
	for _, r := range t.Rides() {
		p.Transfers += r.Price
	}
	for _, a := range t.Activities {
		p.Activities += t.ActivityPrice(a.Activity)
	}
	land := p.Hotels + p.Transfers + p.Activities
	p.GST = halfUp(percent(land, Rules.GSTPct))
	p.Total = p.Flights + land + p.GST
	p.PerPerson = halfUp(float64(p.Total) / float64(max(t.Travellers(), 1)))
	return p
}

// Line is the total in a sentence, with where it stands against the budget.
func (t Trip) Line() string {
	p := t.Price()
	line := fmt.Sprintf("Total now %s (%s per person)", Money(p.Total), Money(p.PerPerson))
	if t.Budget != 0 {
		gap, side := t.Budget-p.Total, "under"
		if gap < 0 {
			gap, side = -gap, "over"
		}
		line += fmt.Sprintf(", %s %s the %s budget", Money(gap), side, Money(t.Budget))
	}
	return line + "."
}
