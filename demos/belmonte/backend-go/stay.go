package belmonte

import (
	"fmt"
	"strings"

	"github.com/voqalize/voqalize/go/brainkit/kit"

	"github.com/voqalize/voqalize/demos/belmonte/backend-go/hotel"
)

// outlets are the two that take an order, in the order the model reads them.
var outlets = []hotel.Outlet{hotel.Dining, hotel.Bar}

// stay is the stay as the concierge knows it: what the scenario starts with, and then
// every change that her moves made or the app reported.
type stay struct {
	scenario *hotel.Scenario
	page     string // the screen that is open
	checkin  checkin

	checkedIn, checkedOut bool
	room                  string // "" until they check in

	carts    map[hotel.Outlet][]hotel.Line
	charges  []hotel.Charge // made in the app, on top of the scenario's
	disputes map[string]bool
	late     *hotel.Time       // the late check-out they asked for
	visitors map[string]string // what became of each, by id: "pending", "approved"
}

// checkin is how far check-in has got.
type checkin struct {
	confirmed, idVerified bool
	arrival               *hotel.Time
	floor, bed            string
	quiet                 bool
	early                 *bool // nil until they said whether they want it
}

const pending = "pending"

// newStay is the start of a scenario.
func newStay(scenario string) *stay {
	s := hotel.ScenarioOf(scenario)
	st := &stay{
		scenario:  s,
		page:      "home",
		checkedIn: s.CheckedIn,
		room:      s.Room,
		carts:     map[hotel.Outlet][]hotel.Line{},
		disputes:  map[string]bool{},
		visitors:  map[string]string{},
	}
	for _, v := range hotel.Data.Visitors.Pending {
		st.visitors[v.ID] = v.Status
	}
	return st
}

// stayFrom is the stay that the app sends when the call starts: ids and flags, and nil
// from a page that has none.
func stayFrom(sent fields) *stay {
	st := newStay(sent.text("scenario"))
	if _, ok := sent["checked_in"]; ok {
		st.checkedIn = sent.is("checked_in")
	}
	st.checkedOut = sent.is("checked_out")
	if room := sent.text("room"); room != "" {
		st.room = room
	}
	if c := sent.object("checkin"); c != nil {
		st.checkin = checkin{
			confirmed:  c.is("confirmed"),
			idVerified: c.is("idVerified"),
			arrival:    timeOf(c.text("arrival")),
			floor:      c.text("floor"),
			bed:        c.text("bed"),
			quiet:      c.is("quiet"),
		}
		if c.has("early") {
			st.checkin.early = new(c.is("early"))
		}
	}
	carts := sent.object("carts")
	for _, outlet := range outlets {
		for _, l := range carts.objects(string(outlet)) {
			if item := hotel.MenuOf(outlet).Item(l.text("item_id")); item != nil {
				qty := int(l.number("qty"))
				if qty == 0 {
					qty = 1
				}
				st.carts[outlet] = append(st.carts[outlet], hotel.Line{Item: item, Qty: qty, Choices: l.texts("choices")})
			}
		}
	}
	for _, c := range sent.objects("charges") {
		st.charges = append(st.charges, hotel.Charge{
			ID:       c.text("id"),
			Date:     hotel.Date(c.text("date")),
			Category: c.text("category"),
			Label:    c.text("label"),
			Amount:   c.number("amount"),
			Detail:   c.text("detail"),
		})
	}
	for _, id := range sent.texts("disputes") {
		st.disputes[id] = true
	}
	st.late = timeOf(sent.text("late"))
	for id := range sent.object("visitors") {
		st.visitors[id] = kit.PyStr(sent.object("visitors")[id])
	}
	return st
}

// timeOf reads a time as the app writes it: "15:00", or "now". It is nil for anything else.
func timeOf(sent string) *hotel.Time {
	var t hotel.Time
	if t.UnmarshalText([]byte(sent)) != nil {
		return nil
	}
	return &t
}

// folio is every charge of the stay.
func (st *stay) folio() []hotel.Charge {
	return append(st.scenario.Folio[:len(st.scenario.Folio):len(st.scenario.Folio)], st.charges...)
}

func (st *stay) balance() string { return hotel.Money(hotel.Balance(st.folio(), st.disputes)) }

// roomNumber is the room as Python writes it, for whom there may be none.
func (st *stay) roomNumber() string {
	if st.room == "" {
		return "None"
	}
	return st.room
}

// waiting are the names of the visitors whom nobody has let in or sent away.
func (st *stay) waiting() (names []string) {
	for _, v := range hotel.Data.Visitors.Pending {
		if st.visitors[v.ID] == pending {
			names = append(names, v.Name)
		}
	}
	return names
}

func (c *checkin) earlyOffered(now hotel.Time) bool { return hotel.EarlyOffered(c.arrival, now) }

func (c *checkin) assigned() *hotel.Room { return hotel.AssignRoom(c.floor, c.bed, c.quiet) }

// step is the furthest one that check-in can be opened at.
func (c *checkin) step(now hotel.Time) string {
	switch {
	case !c.confirmed:
		return "reservation"
	case !c.idVerified:
		return "id"
	case c.arrival == nil:
		return "room"
	case c.earlyOffered(now) && c.early == nil:
		return "early"
	}
	return "review"
}

func (c *checkin) String() string {
	var done []string
	add := func(is bool, what string) {
		if is {
			done = append(done, what)
		}
	}
	add(c.confirmed, "reservation confirmed")
	add(c.idVerified, "ID verified")
	if c.arrival != nil {
		add(true, "arrival "+c.arrival.String())
	}
	add(c.floor != "", "floor "+c.floor)
	add(c.bed != "", "bed "+c.bed)
	add(c.quiet, "quiet room")
	if c.early != nil {
		add(true, "early check-in "+yesNo(*c.early))
	}
	if done == nil {
		return "not started"
	}
	return strings.Join(done, ", ")
}

func yesNo(yes bool) string {
	if yes {
		return "yes"
	}
	return "no"
}

// String is where the stay stands, for the model to read in front of what the guest says.
func (st *stay) String() string {
	s := st.scenario
	parts := []string{fmt.Sprintf("Stay now: %s, %s %s.", kit.Lower(s.Label), s.Today.Short(), s.Now.Clock())}
	add := func(format string, args ...any) { parts = append(parts, fmt.Sprintf(format, args...)) }
	switch {
	case st.checkedOut:
		add("Checked out.")
	case st.checkedIn:
		add("Checked in, room %s.", st.roomNumber())
	default:
		add("Not checked in yet; check-in: %s; next step %s.", &st.checkin, st.checkin.step(s.Now))
	}
	add("Screen: %s.", st.page)
	for _, outlet := range outlets {
		if lines := st.carts[outlet]; len(lines) > 0 {
			kind := "Food"
			if outlet == hotel.Bar {
				kind = "Drinks"
			}
			add("%s order not placed yet: %s.", kind, strings.Join(hotel.Names(lines, hotel.Line.String), "; "))
		}
	}
	if waiting := st.waiting(); len(waiting) > 0 {
		add("Visitors waiting at the front desk: %s.", list(waiting, "and"))
	}
	if st.late != nil {
		add("Late check-out requested until %s.", st.late.Clock())
	}
	if len(st.disputes) > 0 {
		add("Charges under review: %d.", len(st.disputes))
	}
	return strings.Join(parts, " ")
}
