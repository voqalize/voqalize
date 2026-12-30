package hotel

import (
	"reflect"
	"slices"
	"testing"

	"github.com/voqalize/voqalize/demos/belmonte/backend-go/internal/phrases"
)

// What Python's hotel.py answers where its answers change. edges() in ../testdata/inputs.py
// asked it, and says what is in a row.
const edges = "../testdata/edges.json"

// same fails the test unless the two are equal. An empty list is as good as none.
func same(t *testing.T, row phrases.Row, what string, got, want any) {
	t.Helper()
	g, w := reflect.ValueOf(got), reflect.ValueOf(want)
	if g.Kind() == reflect.Slice && g.Len() == 0 && w.Len() == 0 {
		return
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s of %s\n got %v\nwant %v", what, row, got, want)
	}
}

func TestMoneyAtItsEdges(t *testing.T) {
	for _, r := range phrases.Rows(t, edges, "money", 200) {
		x := phrases.Read[float64](t, r[0])
		same(t, r, "cents", cents(x), phrases.Read[float64](t, r[1]))
		same(t, r, "Money", Money(x), phrases.Read[string](t, r[2]))
	}
}

func TestOrdersAtTheirEdges(t *testing.T) {
	for _, r := range phrases.Rows(t, edges, "orders", 100) {
		menu := MenuOf(phrases.Read[Outlet](t, r[0]))
		var lines []Line
		for _, l := range phrases.Read[[]phrases.Row](t, r[1]) {
			line := Line{menu.Item(phrases.Read[string](t, l[0])), phrases.Read[int](t, l[1]), phrases.Read[[]string](t, l[2])}
			same(t, l, "UnitPrice", line.UnitPrice(), phrases.Read[float64](t, l[3]))
			same(t, l, "chosen", Names(line.chosen(), func(c Choice) string { return c.Label }), phrases.Read[[]string](t, l[4]))
			lines = append(lines, line)
		}
		w := phrases.Read[[6]float64](t, r[3])
		same(t, r, "Totals", menu.Totals(lines, phrases.Read[int](t, r[2])), Totals{w[0], w[1], w[2], w[3], w[4], w[5]})
	}
}

func TestChoicesAtTheirEdges(t *testing.T) {
	for _, r := range phrases.Rows(t, edges, "choices", 100) {
		item := MenuOf(phrases.Read[Outlet](t, r[0])).Item(phrases.Read[string](t, r[1]))
		choices, problems := item.Choose(phrases.Read[[]string](t, r[2]))
		same(t, r, "the choices", choices, phrases.Read[[]string](t, r[3]))
		same(t, r, "the problems", problems, phrases.Read[[]string](t, r[4]))
	}
}

func TestBalancesAtTheirEdges(t *testing.T) {
	for _, r := range phrases.Rows(t, edges, "balances", 50) {
		var charges []Charge
		for _, c := range phrases.Read[[]phrases.Row](t, r[0]) {
			charges = append(charges, Charge{ID: phrases.Read[string](t, c[0]), Amount: phrases.Read[float64](t, c[1])})
		}
		disputed := map[string]bool{}
		for _, id := range phrases.Read[[]string](t, r[1]) {
			disputed[id] = true
		}
		same(t, r, "Balance", Balance(charges, disputed), phrases.Read[float64](t, r[2]))
	}
}

func roomOf(id string) *MeetingRoom {
	return Find(Data.Meetings.Rooms, func(r *MeetingRoom) bool { return r.ID == id })
}

func TestQuotesAtTheirEdges(t *testing.T) {
	for _, r := range phrases.Rows(t, edges, "quotes", 100) {
		got := roomOf(phrases.Read[string](t, r[0])).Quote(phrases.Read[string](t, r[1]), phrases.Read[int](t, r[2]),
			phrases.Read[int](t, r[3]), phrases.Read[[]string](t, r[4]), phrases.Read[[]string](t, r[5]))
		w := phrases.Read[[6]float64](t, r[6])
		same(t, r, "Quote", got, Quote{w[0], w[1], w[2], w[3], w[4], w[5]})
	}
}

func TestTheHoursAtTheirEdges(t *testing.T) {
	for _, r := range phrases.Rows(t, edges, "hours", 20) {
		now := phrases.Read[Time](t, r[0])
		same(t, r, "OpenSection", OpenSection(now).ID, phrases.Read[string](t, r[1]))
		served := phrases.Read[[]string](t, r[2])
		for _, s := range Data.Dining.Sections {
			same(t, r, "Open of "+s.ID, s.Open(now), slices.Contains(served, s.ID))
		}
		same(t, r, "AlcoholServed", AlcoholServed(now), phrases.Read[bool](t, r[3]))
		same(t, r, "CabanaOpen", CabanaOpen(now), phrases.Read[bool](t, r[4]))
	}
}

func TestWhatIsStillAhead(t *testing.T) {
	for _, r := range phrases.Rows(t, edges, "ahead", 100) {
		s, day := &Scenario{Today: "2026-11-25", Now: phrases.Read[Time](t, r[0])}, phrases.Read[Date](t, r[1])
		for _, a := range phrases.Read[[]phrases.Row](t, r[2]) {
			id := phrases.Read[string](t, a[0])
			activity := Find(Data.Activities, func(a *Activity) bool { return a.ID == id })
			same(t, r[:2], id, activity.Free(s, day), phrases.Read[[]Time](t, a[1]))
		}
		for i, slots := range phrases.Read[[2][]phrases.Row](t, r[3]) {
			id := []string{"mani-pedi-75", "couples-80"}[i]
			var want []Slot
			for _, slot := range slots {
				want = append(want, Slot{phrases.Read[Time](t, slot[0]), phrases.Read[string](t, slot[1])})
			}
			treatment := Find(Data.Spa.Treatments, func(tr *Treatment) bool { return tr.ID == id })
			same(t, r[:2], id, treatment.Slots(s, day, AnyTherapist), want)
		}
	}
}

func TestSpansAtTheirEdges(t *testing.T) {
	for _, r := range phrases.Rows(t, edges, "spans", 150) {
		got, ok := SpanOf(phrases.Read[string](t, r[0]), phrases.Read[*Time](t, r[1]), phrases.Read[int](t, r[2]))
		want := phrases.Read[*[2]string](t, r[3])
		if ok != (want != nil) || ok && [2]string{got.From.String(), got.To.String()} != *want {
			t.Errorf("SpanOf(%s) = %v, %v, want %v", r[:3], got, ok, want)
		}
		day := phrases.Read[Date](t, r[4])
		if day == "" {
			continue
		}
		var free []string
		for _, room := range Data.Meetings.Rooms {
			if room.Free(day, got) {
				free = append(free, room.ID)
			}
		}
		same(t, r, "the free rooms", free, phrases.Read[[]string](t, r[5]))
	}
}

func TestStaysAtTheirEdges(t *testing.T) {
	for _, r := range phrases.Rows(t, edges, "stays", 7) {
		from, to := phrases.Read[Date](t, r[0]), phrases.Read[Date](t, r[1])
		s := &Scenario{Today: from, Arrive: from, Depart: to}
		same(t, r, "Nights", s.Nights(), phrases.Read[int](t, r[2]))
		same(t, r, "BookableDates", s.BookableDates(), phrases.Read[[]Date](t, r[3]))
	}
}

func TestEarlyAtItsEdges(t *testing.T) {
	for _, r := range phrases.Rows(t, edges, "early", 100) {
		arrival, now := phrases.Read[Time](t, r[0]), phrases.Read[Time](t, r[1])
		same(t, r, "EarlyOffered", EarlyOffered(&arrival, now), phrases.Read[bool](t, r[2]))
		ready := phrases.Read[[]string](t, r[3])
		for _, room := range Data.Checkin.Rooms {
			same(t, r, "ReadyBy of "+room.Number, room.ReadyBy(arrival, now), slices.Contains(ready, room.Number))
		}
	}
}
