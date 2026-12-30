package hotel

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// Outlet is where an order goes to.
type Outlet string

const (
	Dining Outlet = "dining" // food, in the room
	Bar    Outlet = "bar"    // drinks, in the room or a cabana at the pool
)

// Menu is what an outlet sells.
type Menu struct {
	Outlet      Outlet  `json:"-"`
	ServicePct  float64 `json:"service_charge_pct"`
	DeliveryFee float64 `json:"delivery_fee"`
	Policy      string
	Sections    []MenuSection `json:"periods"` // of the dining menu; the bar has "sections"
}

// MenuSection is a part of a menu. One of the dining menu is served for a part of the day,
// and has the fields after Items.
type MenuSection struct {
	ID, Label string
	Items     []Item
	Hours     string
	From, To  Time
	ETA       string
}

// Item is a dish or a drink.
type Item struct {
	ID, Name, Desc  string
	Price           float64
	Bottle          float64 // the price of a bottle; 0 for what is not sold by it
	Allergens, Diet []string
	Alcohol         bool
	Section         *MenuSection `json:"-"`
	Groups          []Group      `json:"-"`
	Options         []string     // the ids of the groups
}

// Group is a set of options, such as how a burger is cooked.
type Group struct {
	ID      string `json:"-"`
	Label   string
	Pick    bool // the guest has to choose one
	Choices []Choice
}

// Choice is an option of a group, and what it adds to the price.
type Choice struct {
	ID, Label string
	Add       float64
}

// UnmarshalJSON reads ["whites", "Egg whites", 2].
func (c *Choice) UnmarshalJSON(b []byte) error {
	return json.Unmarshal(b, &[]any{&c.ID, &c.Label, &c.Add})
}

// ref is how an order line and the app name a choice: side:fries.
func (g Group) ref(c Choice) string { return g.ID + ":" + c.ID }

const byTheBottle = "size:bottle"

var sizes = Group{ID: "size", Label: "Size", Pick: true, Choices: []Choice{{ID: "glass", Label: "Glass"}, {ID: "bottle", Label: "Bottle"}}}

// link gives every item its section and its option groups, with the size of a wine first.
func (m *Menu) link(groups map[string]Group) {
	for s := range m.Sections {
		section := &m.Sections[s]
		for i := range section.Items {
			item := &section.Items[i]
			item.Section = section
			if item.Bottle != 0 {
				item.Groups = append(item.Groups, sizes)
			}
			for _, id := range item.Options {
				g := groups[id]
				g.ID = id
				item.Groups = append(item.Groups, g)
			}
		}
	}
}

// MenuOf is an outlet's menu, and nil for an outlet there is not.
func MenuOf(outlet Outlet) *Menu {
	switch outlet {
	case Dining:
		return &Data.Dining
	case Bar:
		return &Data.Bar.Menu
	}
	return nil
}

// Items are all of the menu, in its order.
func (m *Menu) Items() (items []*Item) {
	if m == nil {
		return nil
	}
	for s := range m.Sections {
		for i := range m.Sections[s].Items {
			items = append(items, &m.Sections[s].Items[i])
		}
	}
	return items
}

// Item is the one with an id, or nil.
func (m *Menu) Item(id string) *Item {
	for _, item := range m.Items() {
		if item.ID == id {
			return item
		}
	}
	return nil
}

// Section is the one with an id, or nil.
func (m *Menu) Section(id string) *MenuSection {
	return Find(m.Sections, func(s *MenuSection) bool { return s.ID == id })
}

// Open says whether a section of the dining menu is served now. One may run past midnight.
func (s *MenuSection) Open(now Time) bool {
	if s.From < s.To {
		return s.From <= now && now < s.To
	}
	return now >= s.From || now < s.To
}

// OpenSection is the part of the dining menu that is served now.
func OpenSection(now Time) *MenuSection {
	return Find(Data.Dining.Sections, func(s *MenuSection) bool { return s.Open(now) })
}

// AlcoholServed is California's law: none is sold from 2 to 6 in the morning.
func AlcoholServed(now Time) bool { return now < 2*60 || now >= 6*60 }

// CabanaOpen says whether the pool bar brings drinks to a cabana now.
func CabanaOpen(now Time) bool {
	for _, b := range Data.Bar.Bars {
		if b.ID == "pool" {
			return b.From <= now && now < b.To
		}
	}
	return false
}

// Line is a line of an order. Choices are in the app's words: side:fries.
type Line struct {
	Item    *Item
	Qty     int
	Choices []string
}

func (l Line) chosen() (chosen []Choice) {
	for _, g := range l.Item.Groups {
		for _, c := range g.Choices {
			if slices.Contains(l.Choices, g.ref(c)) {
				chosen = append(chosen, c)
			}
		}
	}
	return chosen
}

// UnitPrice is one of the item with its choices.
func (l Line) UnitPrice() float64 {
	price, extra := l.Item.Price, 0.0
	if l.Item.Bottle != 0 && slices.Contains(l.Choices, byTheBottle) {
		price = l.Item.Bottle
	}
	for _, c := range l.chosen() {
		extra += c.Add
	}
	return cents(price + extra)
}

// Total is the whole line.
func (l Line) Total() float64 { return l.UnitPrice() * float64(l.Qty) }

// String is the line as the model reads it: 2 Belmonte burger (Medium, Fries).
func (l Line) String() string {
	s := fmt.Sprintf("%d %s", l.Qty, l.Item.Name)
	if chosen := l.chosen(); len(chosen) > 0 {
		s += " (" + strings.Join(Names(chosen, func(c Choice) string { return c.Label }), ", ") + ")"
	}
	return s
}

// Choose finds the choices that the guest made, each by its label or its id. problems says
// what is not on offer and what they have yet to choose.
func (i *Item) Choose(said []string) (choices, problems []string) {
	choices = []string{} // the app wants a list
	for _, raw := range said {
		choice := i.choice(kit.Lower(kit.Strip(raw)))
		if choice == "" {
			problems = append(problems, fmt.Sprintf("'%s' is not an option for %s", raw, i.Name))
		} else if !slices.Contains(choices, choice) {
			choices = append(choices, choice)
		}
	}
	for _, g := range i.Groups {
		if !g.Pick {
			continue
		}
		n := 0
		for _, c := range choices {
			if strings.HasPrefix(c, g.ID+":") {
				n++
			}
		}
		switch label := kit.Lower(g.Label); {
		case n == 0:
			names := Names(g.Choices, func(c Choice) string { return c.Label })
			problems = append(problems, fmt.Sprintf("needs a choice of %s: %s", label, strings.Join(names, ", ")))
		case n > 1:
			problems = append(problems, "only one "+label)
		}
	}
	return choices, problems
}

// choice is the one that want names, "fries" or "side:fries", or "".
func (i *Item) choice(want string) string {
	group, name, ok := strings.Cut(want, ":")
	if !ok {
		group, name = "", want
	}
	for _, g := range i.Groups {
		if group != "" && group != g.ID {
			continue
		}
		for _, c := range g.Choices {
			if name == c.ID || name == kit.Lower(c.Label) || strings.ReplaceAll(name, " ", "_") == c.ID {
				return g.ref(c)
			}
		}
	}
	return ""
}

// Totals is what an order comes to.
type Totals struct{ Subtotal, Service, Delivery, Tax, Tip, Total float64 }

// Totals adds the service charge, the delivery, the sales tax and the guest's tip, a share
// of the subtotal, to an order.
func (m *Menu) Totals(lines []Line, tipPct int) Totals {
	sum := 0.0
	for _, l := range lines {
		sum += float64(l.Total())
	}
	t := Totals{Subtotal: cents(sum)}
	t.Service = percent(t.Subtotal, m.ServicePct)
	if len(lines) > 0 {
		t.Delivery = cents(m.DeliveryFee)
	}
	t.Tax = percent(t.Subtotal, Data.Hotel.SalesTaxPct)
	t.Tip = percent(t.Subtotal, float64(tipPct))
	t.Total = cents(t.Subtotal + t.Service + t.Delivery + t.Tax + t.Tip)
	return t
}
