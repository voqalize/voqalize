// Package hotel is Hotel Belmonte: the data in data/hotel.json, and the rules that follow
// from it. What an order costs with its charges, when the spa is free, which room the
// guest's preferences get, what a meeting comes to. It is backend/hotel.py in Go, and the
// app has the same rules in frontend/src/lib/rules.ts; data/rules_cases.json holds all
// three to one answer.
//
//   - hotel.go: the data.
//   - when.go, money.go: times, days and amounts, and how the app writes them.
//   - stay.go, order.go, spa.go, meeting.go: the rules.
//
// Everything here is read only, so any number of calls may use it.
package hotel

import (
	"encoding/json"
	"fmt"

	belmontedata "github.com/voqalize/voqalize/demos/belmonte"
)

// The types name only the fields that the brain reads.

// Scenario is a day that the demo can start on.
type Scenario struct {
	ID        string `json:"-"`
	Label     string
	Today     Date
	Now       Time
	Arrive    Date
	Depart    Date
	CheckedIn bool   `json:"checked_in"`
	Room      string // "" until they check in
	Folio     []Charge
}

// Charge is a line of the bill.
type Charge struct {
	ID       string
	Date     Date // "" for one made in the app today
	Category string
	Label    string
	Amount   float64
	Detail   string
}

// Room is a guest room that the front office can give.
type Room struct {
	Number string `json:"room"`
	Floor  int
	Bed    string
	Quiet  bool
	Ready  Time
	Note   string
}

// LateOption is a time to check out later than the standard one.
type LateOption struct {
	Time      Time `json:"id"`
	Label     string
	Fee       float64
	Available bool
	Note      string
}

// Place is somewhere on the resort map.
type Place struct{ ID, Name string }

// Activity is something to do.
type Activity struct {
	ID, Name, Kind, Desc, Hours string
	Place                       string // a Place's id
	Price                       float64
	Per                         string // "" for each guest
	Bookable                    bool
	Times                       []Time
	Capacity                    int // 0 for no limit
	MinAge                      int `json:"min_age"`
}

// Visitor is someone who waits at the front desk.
type Visitor struct {
	ID, Name, Purpose, Where, Status string
	WaitingMin                       int `json:"waiting_min"`
}

// Labelled is a choice in the app: its id, and what the app calls it.
type Labelled struct{ ID, Label string }

// Section is a part of the hotel's information.
type Section struct {
	ID, Title string
	Facts     []string
}

// Ride is a way to get somewhere. The price is 0 when it is free or on the meter.
type Ride struct {
	ID    string
	Price float64
}

// Data is data/hotel.json.
var Data = load(belmontedata.Hotel)

type data struct {
	Hotel struct {
		Name, Place string
		Weather     struct {
			TempF           int `json:"temp_f"`
			Summary, Sunset string
		}
		CheckOutTime string  `json:"check_out_time"`
		SalesTaxPct  float64 `json:"sales_tax_pct"`
	}
	Guest struct {
		FirstName   string `json:"first_name"`
		LastName    string `json:"last_name"`
		Companions  []string
		Email       string
		Member      string
		Card        string
		Reservation string
		RoomType    string `json:"room_type"`
		Adults      int
		Rate        float64
	}
	Scenarios map[string]*Scenario
	Checkin   struct {
		Early struct {
			Fee    float64
			Before Time
		}
		Rooms []Room
	}
	Late struct {
		Options []LateOption
		Rule    string
	} `json:"late_checkout"`
	DisputeRule  string           `json:"dispute_rule"`
	OptionGroups map[string]Group `json:"option_groups"`
	Dining       Menu
	Bar          struct {
		Menu
		AgeRule string `json:"age_rule"`
		ETA     string
		Cabanas []string
		Bars    []struct {
			ID       string
			From, To Time
		}
		Sections []MenuSection
	}
	Spa        Spa
	Places     []Place
	Activities []Activity
	Meetings   Meetings
	Visitors   struct {
		Pending []Visitor
		Rule    string
		Until   Time
	}
	Requests struct {
		Housekeeping struct {
			Items []Labelled
			ETA   string
		}
		Maintenance struct {
			Issues []Labelled
			ETA    string
		}
		Wakeup    struct{ Note string }
		Valet     struct{ ETA, Rate string }
		Transport struct{ Options []Ride }
	}
	Info []Section
}

// load reads the file, and ties its parts together. A file that does not fit stops the
// process at its start.
func load(file []byte) *data {
	d := &data{}
	if err := json.Unmarshal(file, d); err != nil {
		panic(fmt.Sprintf("belmonte: hotel.json: %v", err))
	}
	for id, s := range d.Scenarios {
		s.ID = id
	}
	d.Dining.Outlet, d.Bar.Outlet = Dining, Bar
	d.Bar.Menu.Sections = d.Bar.Sections // the file calls the same thing by two names
	for _, m := range []*Menu{&d.Dining, &d.Bar.Menu} {
		m.link(d.OptionGroups)
	}
	return d
}

// ScenarioOf is the scenario with an id, and the arrival for any other.
func ScenarioOf(id string) *Scenario {
	if s, ok := Data.Scenarios[id]; ok {
		return s
	}
	return Data.Scenarios["arrival"]
}

// Find is the first of items that fits, or nil.
func Find[T any](items []T, fits func(*T) bool) *T {
	for i := range items {
		if fits(&items[i]) {
			return &items[i]
		}
	}
	return nil
}

// PlaceOf is the place with an id from the data.
func PlaceOf(id string) *Place { return Find(Data.Places, func(p *Place) bool { return p.ID == id }) }

// Names are what name says of each item.
func Names[T any](items []T, name func(T) string) (names []string) {
	for _, item := range items {
		names = append(names, name(item))
	}
	return names
}
