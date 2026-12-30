package belmonte

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/voqalize/voqalize-go/stage"

	"github.com/voqalize/voqalize/go/brainkit/kit"

	"github.com/voqalize/voqalize/demos/belmonte/backend-go/hotel"
	"github.com/voqalize/voqalize/demos/belmonte/backend-go/scene"
)

// MenuQuery is what show_menu takes.
type MenuQuery struct {
	Outlet  string  `json:"outlet" jsonschema:"dining (in-room dining food) or bar (drinks, wine, beer, bar bites)."`
	Section *string `json:"section" default:"null" jsonschema:"dining: breakfast, all day, late night. bar: cocktails, beer, wine, zero proof, bites."`
	Search  *string `json:"search" default:"null" jsonschema:"Optional: what they want ('gluten-free', 'vegetarian', 'no nuts', 'burger', 'red wine')."`
}

// itemsRead is how many items of a menu the model is read; the rest is on screen.
const itemsRead = 12

func (c *call) showMenu(_ context.Context, r MenuQuery) (string, error) {
	menu, now, search := hotel.MenuOf(outletOf(r.Outlet)), c.stay.scenario.Now, orEmpty(r.Search)
	section := sectionOf(menu, orEmpty(r.Section))
	if section == nil && menu.Outlet == hotel.Dining && search == "" {
		section = hotel.OpenSection(now)
	}
	items := menu.Items()
	if section != nil {
		items = where(items, func(i *hotel.Item) bool { return i.Section == section })
	}
	if search != "" {
		items = where(items, fits(search))
		if menu.Outlet == hotel.Dining {
			if served := where(items, func(i *hotel.Item) bool { return i.Section.Open(now) }); len(served) > 0 {
				items = served
			}
		}
	}
	if section == nil && len(items) > 0 {
		section = items[0].Section
	}
	args := stage.ToolArgs{arg("outlet", string(menu.Outlet))}
	if section != nil {
		args = append(args, arg("section", section.ID))
	}
	if err := c.send(scene.MenuOpen, args...); err != nil {
		return "", err
	}

	var out string
	if menu.Outlet == hotel.Dining {
		if section == nil {
			section = hotel.OpenSection(now)
		}
		served := "NOT served now"
		if section.Open(now) {
			served = "served now"
		}
		out = fmt.Sprintf("In-room dining, %s (%s, %s), delivery %s. %s", section.Label, section.Hours, served, section.ETA, menu.Policy)
	} else {
		out = fmt.Sprintf("Drinks, delivered in %s to the room, or to a pool cabana while the pool bar is open (11:00 AM to 6:00 PM). %s %s",
			hotel.Data.Bar.ETA, menu.Policy, hotel.Data.Bar.AgeRule)
		if !hotel.AlcoholServed(now) {
			out += " No alcohol can be served right now (2:00 to 6:00 AM)."
		}
	}
	if len(items) == 0 {
		return out + fmt.Sprintf(" Nothing on this menu fits '%s'.", search), nil
	}
	read := hotel.Names(items[:min(len(items), itemsRead)], itemWords)
	out += " Items: " + strings.Join(read, " | ")
	if more := len(items) - itemsRead; more > 0 {
		out += fmt.Sprintf(" (and %d more on screen)", more)
	}
	return out, nil
}

func where(items []*hotel.Item, fits func(*hotel.Item) bool) (fitting []*hotel.Item) {
	for _, i := range items {
		if fits(i) {
			fitting = append(fitting, i)
		}
	}
	return fitting
}

// allergens are the words of one that a search may have. "nut" finds "tree nuts" too, and
// shellfish has to come before fish.
var allergens = []string{"shellfish", "fish", "gluten", "dairy", "egg", "nut", "sesame", "soy"}

// fits says which items a search finds. An allergen in it means one to stay away from:
// "no nuts", "allergic to dairy", and "shellfish" too.
func fits(search string) func(*hotel.Item) bool {
	want := fold(search)
	diet := func(i *hotel.Item, one ...string) bool {
		return slices.ContainsFunc(one, func(d string) bool { return slices.Contains(i.Diet, d) })
	}
	switch {
	case anyIn(want, "gluten free", "celiac"):
		return func(i *hotel.Item) bool {
			return !slices.Contains(i.Allergens, "gluten") || diet(i, "gluten-free")
		}
	case strings.Contains(want, "vegan"):
		return func(i *hotel.Item) bool { return diet(i, "vegan") }
	case anyIn(want, "vegetarian", "veggie"):
		return func(i *hotel.Item) bool { return diet(i, "vegetarian", "vegan") }
	}
	for _, a := range allergens {
		if strings.Contains(want, a) {
			return func(i *hotel.Item) bool {
				return !slices.ContainsFunc(i.Allergens, func(has string) bool { return strings.Contains(has, a) })
			}
		}
	}
	if anyIn(want, "non alcoholic", "zero", "mocktail") {
		return func(i *hotel.Item) bool { return !i.Alcohol }
	}
	words := slices.DeleteFunc(kit.Fields(want), func(w string) bool { return utf8.RuneCountInString(w) < 3 })
	return func(i *hotel.Item) bool {
		return anyIn(fold(i.Name+" "+i.Desc+" "+strings.Join(i.Diet, " ")), words...)
	}
}

// itemWords is an item as the model reads it, with its options.
func itemWords(i *hotel.Item) string {
	price := hotel.Money(i.Price)
	if i.Bottle != 0 {
		price += " a glass, " + hotel.Money(i.Bottle) + " a bottle"
	}
	bits := []string{fmt.Sprintf("%s %s: %s", i.Name, price, i.Desc)}
	if len(i.Diet) > 0 {
		bits = append(bits, strings.Join(i.Diet, ", "))
	}
	if len(i.Allergens) > 0 {
		bits = append(bits, "contains "+strings.Join(i.Allergens, ", "))
	}
	for _, g := range i.Groups {
		if g.ID == "size" { // the price says it
			continue
		}
		how := "optional"
		if g.Pick {
			how = "choose one"
		}
		choices := hotel.Names(g.Choices, func(c hotel.Choice) string {
			if c.Add == 0 {
				return c.Label
			}
			return c.Label + " (+" + hotel.Money(c.Add) + ")"
		})
		bits = append(bits, fmt.Sprintf("%s (%s): %s", g.Label, how, strings.Join(choices, ", ")))
	}
	return strings.Join(bits, "; ")
}

// AddItem is what add_to_order takes.
type AddItem struct {
	Outlet   string   `json:"outlet" jsonschema:"dining or bar."`
	Item     string   `json:"item" jsonschema:"The item as named on the menu."`
	Quantity int      `json:"quantity" default:"1" limits:"ge=1,le=20"`
	Choices  []string `json:"choices" default_factory:"[]" jsonschema:"Every option the guest chose, as the menu names it ('medium', 'sweet potato fries', 'no onions', 'bottle', 'oat milk')."`
	Note     *string  `json:"note" default:"null" jsonschema:"A special request in their words, if any."`
}

func (c *call) addToOrder(ctx context.Context, r AddItem) (string, error) {
	menu, now := hotel.MenuOf(outletOf(r.Outlet)), c.stay.scenario.Now
	if c.stay.checkedOut {
		return c.missed(ctx, "checked out.", "You've checked out, so I can't send anything to the room.")
	}
	item := itemOf(menu, r.Item, now)
	if item == nil {
		where := "menu"
		if menu.Outlet == hotel.Bar {
			where = "drinks menu"
		}
		return c.missed(ctx, fmt.Sprintf("no %s item '%s'.", menu.Outlet, r.Item),
			fmt.Sprintf("I couldn't find %s on the %s. Shall I read you what's there?", r.Item, where))
	}
	if s := item.Section; menu.Outlet == hotel.Dining && !s.Open(now) {
		return c.missed(ctx, fmt.Sprintf("%s is served %s.", s.Label, s.Hours),
			fmt.Sprintf("The %s is on the %s menu, served %s, so I can't order it right now.", item.Name, kit.Lower(s.Label), s.Hours))
	}
	if item.Alcohol && !hotel.AlcoholServed(now) {
		return c.missed(ctx, "no alcohol from 2:00 to 6:00 AM.", "I'm sorry, we can't serve alcohol between 2 and 6 in the morning.")
	}
	said := slices.Clone(r.Choices)
	sized := func(choice string) bool { return anyIn(kit.Lower(choice), "glass", "bottle") }
	if item.Bottle != 0 && !slices.ContainsFunc(said, sized) && strings.Contains(fold(r.Item), "glass") {
		said = append(said, "glass")
	}
	choices, problems := item.Choose(said)
	if len(problems) > 0 {
		need := strings.Join(problems, "; ")
		return c.missed(ctx, item.Name+": "+need+".", fmt.Sprintf("For the %s, %s?", item.Name, need))
	}
	args := stage.ToolArgs{
		arg("outlet", string(menu.Outlet)),
		arg("item_id", item.ID),
		arg("qty", r.Quantity),
		arg("choices", choices),
		arg("add", true),
	}
	if note := orEmpty(r.Note); note != "" {
		args = append(args, arg("note", note))
	}
	if err := c.send(scene.Item, args...); err != nil {
		return "", err
	}
	line := hotel.Line{Item: item, Qty: r.Quantity, Choices: choices}
	c.stay.carts[menu.Outlet] = append(c.stay.carts[menu.Outlet], line)
	sum := hotel.Money(menu.Totals(c.stay.carts[menu.Outlet], 0).Subtotal)
	c.lead(ctx, fmt.Sprintf("Added. Your order is %s so far. Anything else?", sum), "?")
	return fmt.Sprintf("Added %s at %s each. Order so far %s before charges.", line, hotel.Money(line.UnitPrice()), sum), nil
}

// RemoveItem is what remove_from_order takes.
type RemoveItem struct {
	Outlet string `json:"outlet" jsonschema:"dining or bar."`
	Item   string `json:"item"`
}

func (c *call) removeFromOrder(ctx context.Context, r RemoveItem) (string, error) {
	menu := hotel.MenuOf(outletOf(r.Outlet))
	lines := c.stay.carts[menu.Outlet]
	i := -1
	if item := itemOf(menu, r.Item, c.stay.scenario.Now); item != nil {
		i = lineOf(lines, item)
	}
	if i < 0 {
		have := list(hotel.Names(lines, func(l hotel.Line) string { return l.Item.Name }), "and")
		if have == "" {
			have = "nothing yet"
		}
		return c.missed(ctx, fmt.Sprintf("'%s' is not in the order.", r.Item), fmt.Sprintf("That isn't in your order. You have %s.", have))
	}
	gone := lines[i]
	c.stay.carts[menu.Outlet] = slices.Delete(lines, i, i+1)
	if err := c.send(scene.Remove, arg("outlet", string(menu.Outlet)), arg("item_id", gone.Item.ID)); err != nil {
		return "", err
	}
	kit.Landed(ctx, "Taken off.")
	return fmt.Sprintf("Removed %s.", gone), nil
}

// ReviewOrder is what review_order takes.
type ReviewOrder struct {
	Outlet     string  `json:"outlet" jsonschema:"dining or bar."`
	TipPercent *int    `json:"tip_percent" default:"null" jsonschema:"Only the tip the guest said: 0, 10, 15 or 20."`
	DeliverTo  *string `json:"deliver_to" default:"null" jsonschema:"Drinks only, as the guest said: room or cabana."`
	Cabana     *string `json:"cabana" default:"null" jsonschema:"Cabana number 1 to 8, if they said."`
}

func (c *call) reviewOrder(_ context.Context, r ReviewOrder) (string, error) {
	menu := hotel.MenuOf(outletOf(r.Outlet))
	lines := c.stay.carts[menu.Outlet]
	if len(lines) == 0 {
		return "The order is empty: nothing to review.", nil
	}
	args := stage.ToolArgs{arg("outlet", string(menu.Outlet))}
	if r.TipPercent != nil {
		if !slices.Contains([]int{0, 10, 15, 20}, *r.TipPercent) {
			return "Tips are 0, 10, 15 or 20 percent: ask which.", nil
		}
		args = append(args, arg("tip", *r.TipPercent))
	}
	whereTo := menu.Outlet == hotel.Bar // drinks may go to the pool, and nobody said so yet
	if said := kit.Lower(orEmpty(r.DeliverTo)); whereTo && said != "" {
		whereTo = false
		to := "room"
		if anyIn(said, "cabana", "pool") {
			to = "cabana"
			if !hotel.CabanaOpen(c.stay.scenario.Now) {
				return "Cabana delivery is only while the pool bar is open, 11:00 AM to 6:00 PM; it can go to the room.", nil
			}
		}
		args = append(args, arg("deliver_to", to))
		if said := orEmpty(r.Cabana); said != "" {
			cabana := kit.Strip(said)
			if !slices.Contains(hotel.Data.Bar.Cabanas, cabana) {
				return "Cabanas are numbered 1 to 8: ask which.", nil
			}
			args = append(args, arg("cabana", cabana))
		}
	}
	if err := c.send(scene.CartOpen, args...); err != nil {
		return "", err
	}

	var missing []string
	if r.TipPercent == nil {
		missing = append(missing, "the tip (0, 10, 15 or 20 percent)")
	}
	if whereTo {
		missing = append(missing, "room or a pool cabana")
	}
	if !c.stay.checkedIn {
		missing = append(missing, "check-in first: orders go to the room, which is assigned at check-in")
	}
	out := c.stay.orderWords(menu, lines, r.TipPercent)
	if slices.ContainsFunc(lines, func(l hotel.Line) bool { return l.Item.Alcohol }) {
		out += " " + hotel.Data.Bar.AgeRule
	}
	if len(missing) > 0 {
		return out + " Still to choose: " + strings.Join(missing, "; ") + ".", nil
	}
	return out + " The guest presses Place order.", nil
}

// orderWords is an order with all it comes to. tip is nil until they said one.
func (st *stay) orderWords(menu *hotel.Menu, lines []hotel.Line, tip *int) string {
	eta := hotel.Data.Bar.ETA
	if menu.Outlet == hotel.Dining {
		eta = lines[0].Item.Section.ETA
	}
	room := st.room
	if room == "" {
		room = "(assigned at check-in)"
	}
	t := menu.Totals(lines, orEmpty(tip))
	items := hotel.Names(lines, func(l hotel.Line) string { return l.String() + " " + hotel.Money(l.Total()) })
	out := fmt.Sprintf("The order is open: %s. Subtotal %s, service charge %.0f%% %s",
		strings.Join(items, "; "), hotel.Money(t.Subtotal), menu.ServicePct, hotel.Money(t.Service))
	if t.Delivery != 0 {
		out += ", delivery " + hotel.Money(t.Delivery)
	}
	out += ", tax " + hotel.Money(t.Tax)
	total := hotel.Money(t.Total) + " before any tip"
	if tip != nil {
		out += fmt.Sprintf(", tip %d%% %s", *tip, hotel.Money(t.Tip))
		total = hotel.Money(t.Total)
	}
	return out + fmt.Sprintf(", total %s. Delivery in about %s, charged to room %s.", total, eta, room)
}
