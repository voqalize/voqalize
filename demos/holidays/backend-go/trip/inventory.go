// Package trip is the holiday itself: what Wanderloom sells, a trip made of it, its days,
// its price and the picks that suit it. It is backend/engine.py in Go. The rules are
// written in demos/holidays/CONTRACT.md, "The engine", and the page has them too, for a
// visitor who builds a trip by hand: ../../data/engine_cases.json holds the three to one
// answer.
//
//   - inventory.go: what there is to sell, from data/inventory.json.
//   - trip.go: a trip, and how each change of it touches the rest.
//   - days.go: dates, the days of a trip and what fits on them.
//   - price.go: what it costs.
//   - picks.go: the flight, hotels and activities to suggest.
package trip

import (
	"encoding/json"
	"fmt"
	"slices"

	holidaysdata "github.com/voqalize/voqalize/demos/holidays"
)

// Style is the kind of holiday. "" is one that nobody has named.
type Style string

const (
	Relaxed   Style = "relaxed"
	Adventure Style = "adventure"
	Honeymoon Style = "honeymoon"
	Family    Style = "family"
)

// JSONSchemaEnum lists the styles, for the model.
func (Style) JSONSchemaEnum() []any { return []any{Relaxed, Adventure, Honeymoon, Family} }

// Origin is a city that flights leave from, by its airport's code.
type Origin struct {
	ID   string
	Name string `json:"city"`
}

// Destination is a place to go: one city or more, in the order they are travelled.
type Destination struct {
	ID, Name, Country, Tagline string
	Domestic                   bool
	BestMonths                 []int  `json:"best_months"`
	Nights                     [2]int // the fewest and the most it is sold for
	DefaultNights              int    `json:"default_nights"`
	// Splits is how a number of nights is shared out over the cities, unless the visitor
	// says otherwise.
	Splits    map[int][]int
	Cities    []*City
	Transfers []*transfer
}

type City struct {
	ID, Name    string
	Inland      bool // has no beach
	Hotels      []*Hotel
	Activities  []*Activity
	Destination *Destination `json:"-"`
}

type Hotel struct {
	ID, Name, Area, Blurb string
	Stars                 int
	Rooms                 []*Room // the usual one first
	Inclusions, Tags      []string
	City                  *City `json:"-"`
}

// Room is a kind of room. Its price is for a night, whoever sleeps in it.
type Room struct {
	ID, Name string
	Price    int
}

type Activity struct {
	ID, Name, Duration, Blurb string
	Slot                      string   // "morning", "afternoon", "evening" or "full_day"
	PriceAdult                int      `json:"price_adult"`
	PriceChild                int      `json:"price_child"`
	MinAge                    int      `json:"min_age"`
	Closed                    []string // weekdays: "Mon"
	Tags                      []string
	City                      *City `json:"-"`
}

// Flight is a return flight between an origin and a destination.
type Flight struct {
	ID, Origin, Destination string
	Airline                 string `json:"airline_name"`
	Kind, Baggage, Meal     string
	Out, Back               Journey
	Stops                   int
	FareAdult               int `json:"fare_adult"`
}

type Journey struct {
	Legs      []Leg
	Minutes   int
	ArriveDay int `json:"arrive_day"` // days after the departure
}

// Leg is one flight of a journey. Its days are counted from the journey's first.
type Leg struct {
	From, To, Depart, Arrive string
	DepartDay                int `json:"depart_day"`
	ArriveDay                int `json:"arrive_day"`
}

// transfer is a way between two cities, or an airport and a city.
type transfer struct {
	ID, From, To, Mode, Duration string
	Pricing                      string         // "per_vehicle" or "per_person"
	Prices                       map[string]int // by vehicle, or by "adult" and "child"
	// ByHotel are the prices of a transfer that the hotel sets, as an atoll's resorts do.
	ByHotel map[string]struct {
		Adult, Child int
		Mode         string
	} `json:"by_hotel"`
}

// rules are the numbers in a price, and what a booking may be.
type rules struct {
	ChildMaxAge   int         `json:"child_max_age"`  // older counts as an adult
	InfantMaxAge  int         `json:"infant_max_age"` // younger ones and these fly at one fare
	ChildFarePct  int         `json:"child_fare_pct"`
	InfantFare    int         `json:"infant_fare"`
	AdultsPerRoom int         `json:"adults_per_room"`
	GSTPct        int         `json:"gst_pct"`
	Season        map[int]int // per cent of the fare, by month; 100 for the others
	Vehicles      []vehicle   // the smallest first
	MinDaysAhead  int         `json:"min_days_ahead"`
	MaxTravellers int         `json:"max_travellers"`
}

// vehicle is a car's kind and how many it seats.
type vehicle struct {
	kind  string
	seats int
}

func (v *vehicle) UnmarshalJSON(b []byte) error { return json.Unmarshal(b, &[]any{&v.kind, &v.seats}) }

// inventory is the whole of data/inventory.json. It is shared by every call: read it, never
// write to it.
var inventory = func() (all struct {
	Rules        rules
	Origins      []*Origin
	Destinations []*Destination
	Flights      []*Flight
	Airports     map[string]struct{ City string } // by code
}) {
	if err := json.Unmarshal(holidaysdata.Inventory, &all); err != nil {
		panic(fmt.Sprintf("holidays: inventory.json: %v", err))
	}
	for _, d := range all.Destinations {
		for _, c := range d.Cities {
			c.Destination = d
			for _, h := range c.Hotels {
				h.City = c
			}
			for _, a := range c.Activities {
				a.City = c
			}
		}
	}
	return all
}()

// What there is to sell, in the order of the file, and the rules.
var (
	Rules        = inventory.Rules
	Origins      = inventory.Origins
	Destinations = inventory.Destinations
	Flights      = inventory.Flights
)

// find is the first of items that fits, nil when none does.
func find[T any](items []*T, fits func(*T) bool) *T {
	if i := slices.IndexFunc(items, fits); i >= 0 {
		return items[i]
	}
	return nil
}

// These find a thing by its id, and give nil for one that is not sold.

func OriginOf(id string) *Origin {
	return find(Origins, func(o *Origin) bool { return o.ID == id })
}

func DestinationOf(id string) *Destination {
	return find(Destinations, func(d *Destination) bool { return d.ID == id })
}

func FlightOf(id string) *Flight {
	return find(Flights, func(f *Flight) bool { return f.ID == id })
}

func HotelOf(id string) *Hotel {
	for _, d := range Destinations {
		for _, c := range d.Cities {
			if h := find(c.Hotels, func(h *Hotel) bool { return h.ID == id }); h != nil {
				return h
			}
		}
	}
	return nil
}

func ActivityOf(id string) *Activity {
	for _, d := range Destinations {
		for _, c := range d.Cities {
			if a := find(c.Activities, func(a *Activity) bool { return a.ID == id }); a != nil {
				return a
			}
		}
	}
	return nil
}

// Room is the hotel's room with an id, nil when it has none.
func (h *Hotel) Room(id string) *Room {
	return find(h.Rooms, func(r *Room) bool { return r.ID == id })
}

// SoldFor reports whether a holiday there can be so many nights long.
func (d *Destination) SoldFor(nights int) bool {
	return d.Nights[0] <= nights && nights <= d.Nights[1]
}

// AirportCity is the city of an airport, by its code.
func AirportCity(code string) string { return inventory.Airports[code].City }
