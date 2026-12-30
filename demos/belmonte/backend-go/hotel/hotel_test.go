package hotel

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/voqalize/voqalize/demos/belmonte/backend-go/internal/phrases"
)

const table = "../testdata/phrases.json"

func TestMoney(t *testing.T) {
	for _, r := range phrases.Rows(t, table, "amounts", 500) {
		if got, want := Money(phrases.Read[float64](t, r[0])), phrases.Read[string](t, r[1]); got != want {
			t.Errorf("Money(%s) = %s, want %s", r[0], got, want)
		}
	}
}

func TestClock(t *testing.T) {
	for _, r := range phrases.Rows(t, table, "clocks", 1501) {
		at, text := phrases.Read[Time](t, r[0]), phrases.Read[string](t, r[0])
		if want := phrases.Read[string](t, r[1]); at.Clock() != want || at.String() != text {
			t.Errorf("%s is %s and %s, want %s", text, at, at.Clock(), want)
		}
	}
}

func TestDays(t *testing.T) {
	var before Date
	for _, r := range phrases.Rows(t, table, "days", 1096) {
		d := phrases.Read[Date](t, r[0])
		if want := phrases.Read[string](t, r[1]); d.Short() != want || d.Check() != nil {
			t.Errorf("%s is %s (%v), want %s", d, d.Short(), d.Check(), want)
		}
		if before != "" && (before.AddDays(1) != d || before.daysUntil(d) != 1) {
			t.Errorf("after %s comes %s, want %s", before, before.AddDays(1), d)
		}
		before = d
	}
}

func TestSlots(t *testing.T) {
	for _, r := range phrases.Rows(t, table, "slots", 500) {
		treatment := Find(Data.Spa.Treatments, func(tr *Treatment) bool { return tr.ID == phrases.Read[string](t, r[1]) })
		got := treatment.Slots(ScenarioOf(phrases.Read[string](t, r[0])), phrases.Read[Date](t, r[2]), phrases.Read[string](t, r[3]))
		var want []Slot
		for _, s := range phrases.Read[[][2]json.RawMessage](t, r[4]) {
			want = append(want, Slot{phrases.Read[Time](t, s[0]), phrases.Read[string](t, s[1])})
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", r[:4], got, want)
		}
	}
}

func TestAssignRoom(t *testing.T) {
	for _, r := range phrases.Rows(t, table, "rooms", 32) {
		got := AssignRoom(phrases.Read[string](t, r[0]), phrases.Read[string](t, r[1]), phrases.Read[bool](t, r[2]))
		if want := phrases.Read[string](t, r[3]); got.Number != want {
			t.Errorf("%s: %s, want %s", r[:3], got.Number, want)
		}
	}
}

// The answers that the app's own tests are held to.
func TestTheAppsCases(t *testing.T) {
	file, err := os.ReadFile("../../data/rules_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	cases := phrases.Read[struct {
		Orders []struct {
			Outlet Outlet
			Tip    int
			Lines  []struct {
				ItemID  string `json:"item_id"`
				Qty     int
				Choices []string
			}
			Totals Totals
		}
		Quotes []struct {
			Room, Block      string
			Hours, Headcount int
			Catering, AV     []string
			Quote            struct {
				Room, Catering, Tax, AV, Total float64
				Service                        float64 `json:"fb_service"`
			}
		}
	}](t, file)
	if len(cases.Orders) == 0 || len(cases.Quotes) == 0 {
		t.Fatal("no cases")
	}
	for _, c := range cases.Orders {
		var lines []Line
		for _, l := range c.Lines {
			lines = append(lines, Line{MenuOf(c.Outlet).Item(l.ItemID), l.Qty, l.Choices})
		}
		if got := MenuOf(c.Outlet).Totals(lines, c.Tip); got != c.Totals {
			t.Errorf("%v: %+v, want %+v", lines, got, c.Totals)
		}
	}
	for _, c := range cases.Quotes {
		room := Find(Data.Meetings.Rooms, func(r *MeetingRoom) bool { return r.ID == c.Room })
		q := c.Quote
		if got, want := room.Quote(c.Block, c.Hours, c.Headcount, c.Catering, c.AV), (Quote{q.Room, q.Catering, q.Service, q.Tax, q.AV, q.Total}); got != want {
			t.Errorf("%s: %+v, want %+v", c.Room, got, want)
		}
	}
}

// Laws that both scenarios are too early or too late in the day to show.
func TestTheHoursOfTheDay(t *testing.T) {
	for at, want := range map[Time]struct {
		section         string
		alcohol, cabana bool
	}{
		0:            {"late_night", true, false},
		1*60 + 59:    {"late_night", true, false},
		2 * 60:       {"late_night", false, false},
		5*60 + 59:    {"late_night", false, false},
		6 * 60:       {"late_night", true, false},
		6*60 + 30:    {"breakfast", true, false},
		10*60 + 59:   {"breakfast", true, false},
		11 * 60:      {"all_day", true, true},
		17*60 + 59:   {"all_day", true, true},
		18 * 60:      {"all_day", true, false},
		22 * 60:      {"late_night", true, false},
		midnight - 1: {"late_night", true, false},
	} {
		if s := OpenSection(at).ID; s != want.section || AlcoholServed(at) != want.alcohol || CabanaOpen(at) != want.cabana {
			t.Errorf("at %s: %s, alcohol %v, cabana %v", at, s, AlcoholServed(at), CabanaOpen(at))
		}
	}
}

func TestDatesThatAreNone(t *testing.T) {
	for d, want := range map[Date]string{
		"2026-02-30": "day is out of range for month",
		"2026-02-00": "day is out of range for month",
		"2026-13-01": "month must be in 1..12",
		"0000-01-01": "year 0 is out of range",
		"２０２６-01-01": "Invalid isoformat string",
	} {
		if err := d.Check(); err == nil || err.Error() != want {
			t.Errorf("%s: %v, want %s", d, err, want)
		}
	}
}

// What touches does not overlap, and half an hour ahead is far enough: the data has no
// time that shows either.
func TestTheEdges(t *testing.T) {
	pelican := &Data.Meetings.Rooms[0] // taken from 9 to 11 on the 26th
	for span, want := range map[Span]bool{
		{7 * 60, 9 * 60}: true, {7 * 60, 9*60 + 1}: false, {11 * 60, 21 * 60}: true, {10*60 + 59, 12 * 60}: false,
		{7*60 - 1, 8 * 60}: false, {20 * 60, 21*60 + 1}: false,
	} {
		if got := pelican.Free("2026-11-26", span); got != want {
			t.Errorf("%s to %s is free: %v", span.From, span.To, got)
		}
	}
	s := ScenarioOf("arrival") // 14:40 on the 25th
	for d, at := range map[Date]Time{"2026-11-25": 15*60 + 10, "2026-11-26": 0} {
		if !s.stillAhead(d, at) || d == s.Today && s.stillAhead(d, at-1) || s.stillAhead("2026-11-24", at) {
			t.Errorf("%s on %s", at, d)
		}
	}
}
