package trip

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strconv"
	"testing"
	"time"
)

// cases are the ones that Python's engine wrote and the page is held to as well.
type cases struct {
	Cases []struct {
		Brief struct {
			From        string `json:"from_city"`
			Destination string
			Start       string `json:"start_date"`
			Nights      int
			Adults      int
			Kids        []int
			Budget      int
			Style       Style
		}
		Package struct {
			Split  []int
			Flight string `json:"flight_id"`
			Hotels map[string]struct {
				Hotel string `json:"hotel_id"`
				Room  string `json:"room_id"`
			}
			Activities []struct {
				Day int
				ID  string `json:"activity_id"`
			}
		}
		Price     struct{ Flights, Hotels, Transfers, Activities, GST, Total, Per_person int }
		Transfers []struct {
			ID    string
			Price int
		}
		Days []struct {
			N                int
			City, Kind, Date string
		}
		MonthStart map[string]string `json:"month_start"`
	}
	FromPrices map[string]map[string]int `json:"from_prices"`
}

func date(t *testing.T, s string) time.Time {
	t.Helper()
	d, ok := ParseDate(s)
	if !ok {
		t.Fatalf("%q is no date", s)
	}
	return d
}

func TestPackagesAreThePages(t *testing.T) {
	file, err := os.ReadFile("../../data/engine_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var all cases
	if err := json.Unmarshal(file, &all); err != nil {
		t.Fatal(err)
	}
	if len(all.Cases) == 0 || len(all.FromPrices) == 0 {
		t.Fatal("no cases")
	}
	same := func(what string, got, want any) {
		t.Helper()
		if g, w := fmt.Sprint(got), fmt.Sprint(want); g != w {
			t.Errorf("%s is %s, want %s", what, g, w)
		}
	}
	for _, c := range all.Cases {
		b := c.Brief
		trip := Trip{From: OriginOf(b.From), Destination: DestinationOf(b.Destination), Start: date(t, b.Start),
			Adults: b.Adults, Kids: b.Kids, Budget: b.Budget, Style: b.Style}
		if err := trip.StayFor(b.Nights); err != nil {
			t.Fatal(err)
		}
		built := trip.Package()
		where := b.From + " to " + b.Destination + ": "
		same(where+"the split", built.Split, c.Package.Split)
		same(where+"the flight", built.Flight.ID, c.Package.Flight)
		same(where+"the number of hotels", len(built.Stays), len(c.Package.Hotels))
		for _, s := range built.Stays {
			want := c.Package.Hotels[s.Hotel.City.ID]
			same(where+"a hotel", s.Hotel.ID+":"+s.Room.ID, want.Hotel+":"+want.Room)
		}
		var plans, wantPlans []string
		for _, p := range built.Activities {
			plans = append(plans, strconv.Itoa(p.Day)+p.Activity.ID)
		}
		for _, p := range c.Package.Activities {
			wantPlans = append(wantPlans, strconv.Itoa(p.Day)+p.ID)
		}
		same(where+"the activities", plans, wantPlans)
		same(where+"the price", built.Price(), c.Price)
		var rides, wantRides []string
		for _, r := range built.Rides() {
			rides = append(rides, r.ID+Money(r.Price))
		}
		for _, r := range c.Transfers {
			wantRides = append(wantRides, r.ID+Money(r.Price))
		}
		same(where+"the transfers", rides, wantRides)
		var days, wantDays []string
		for _, d := range built.Days() {
			days = append(days, fmt.Sprint(d.N, d.City.ID, d.Kind, d.Date.Format(time.DateOnly)))
		}
		for _, d := range c.Days {
			wantDays = append(wantDays, fmt.Sprint(d.N, d.City, DayKind(d.Kind), d.Date))
		}
		same(where+"the days", days, wantDays)
		for month, want := range c.MonthStart {
			m, _ := strconv.Atoi(month)
			today := date(t, "2026-11-18")
			same("the departure of month "+month, Departure(time.Month(m), 0, today).Format(time.DateOnly), want)
		}
	}
	for from, prices := range all.FromPrices {
		for to, want := range prices {
			same("the price from "+from+" to "+to, FromPrice(DestinationOf(to), OriginOf(from)), want)
		}
	}
}

// The code takes these of the inventory for granted.
func TestTheInventoryIsWhole(t *testing.T) {
	for _, d := range Destinations {
		for nights := d.Nights[0]; nights <= d.Nights[1]; nights++ {
			trip := Trip{Destination: d, Nights: nights}
			if !trip.CanSplit(d.Splits[nights]) {
				t.Errorf("%s cannot be split as it says for %d nights", d.ID, nights)
			}
		}
		if to := d.arrival().To; to != "first" && to != d.Cities[0].ID || d.departure().From != "last" {
			t.Errorf("%s does not begin with its arrival or end with its departure", d.ID)
		}
		for _, c := range d.Cities {
			for _, h := range c.Hotels {
				if len(h.Rooms) == 0 {
					t.Errorf("%s has no room", h.ID)
				}
			}
			for _, a := range c.Activities {
				if !slices.Contains([]string{"morning", "afternoon", "evening", "full_day"}, a.Slot) {
					t.Errorf("%s is at %q", a.ID, a.Slot)
				}
			}
		}
		for _, o := range Origins {
			if (Trip{From: o, Destination: d}).SuggestedFlight() == nil {
				t.Errorf("no flight from %s to %s", o.ID, d.ID)
			}
		}
	}
}

// A copy of a trip is another trip: what is tried on it does not reach the first.
func TestATripIsAValue(t *testing.T) {
	a := New()
	a.From, a.Start = OriginOf("DEL"), date(t, "2027-02-12")
	a.GoTo(DestinationOf("bali"))
	if err := a.StayFor(6); err != nil {
		t.Fatal(err)
	}
	a = a.Package()
	write := func(x Trip) string {
		s := fmt.Sprint(x.Nights, x.Split, x.Kids, x.Price())
		for _, st := range x.Stays {
			s += st.Hotel.ID + st.Room.ID
		}
		for _, p := range x.Activities {
			s += fmt.Sprint(p.Day, p.Activity.ID)
		}
		return s
	}
	before := write(a)
	for what, change := range map[string]func(*Trip){
		"a hotel":     func(b *Trip) { b.Book(Stay{b.Stays[0].Hotel, b.Stays[0].Hotel.Rooms[1]}) },
		"an activity": func(b *Trip) { b.Remove(b.Activities[0]); b.Add(Plan{2, b.Destination.Cities[0].Activities[0]}) },
		"the nights":  func(b *Trip) { b.SplitNights([]int{6, 0}) },
		"the length":  func(b *Trip) { _ = b.StayFor(5) },
		"the date":    func(b *Trip) { b.Start = b.Start.AddDate(0, 0, 1); b.Refit() },
		"everything":  func(b *Trip) { b.GoTo(DestinationOf("goa")); *b = b.Package() },
	} {
		b := a
		b.Activities = a.Activities[:len(a.Activities):cap(a.Activities)]
		change(&b)
		if what == "an activity" { // another copy, with room for one more in the same slice
			c := a
			c.Activities = b.Activities[:len(b.Activities):cap(b.Activities)]
			d := c
			c.Add(Plan{3, a.Destination.Cities[0].Activities[1]})
			after := write(c)
			d.Add(Plan{4, a.Destination.Cities[0].Activities[2]})
			if write(c) != after {
				t.Error("two copies add to one slice")
			}
		}
		if got := write(a); got != before {
			t.Fatalf("a copy changed %s, and the trip with it:\n%s\n%s", what, got, before)
		}
	}
}

// A package that costs all of the budget keeps its hotels, and one rupee less changes them.
func TestABudgetIsKeptTo(t *testing.T) {
	a := New()
	a.From, a.Start = OriginOf("DEL"), date(t, "2027-02-12")
	a.GoTo(DestinationOf("bali"))
	if err := a.StayFor(6); err != nil {
		t.Fatal(err)
	}
	usual := a.Package()
	a.Budget = usual.Price().Total
	if got := a.Package().Stays; !slices.Equal(got, usual.Stays) {
		t.Errorf("the budget is enough, and the hotels are others")
	}
	a.Budget--
	if got := a.Package().Stays; slices.Equal(got, usual.Stays) {
		t.Errorf("the budget is not enough, and the hotels are the same")
	}
}
