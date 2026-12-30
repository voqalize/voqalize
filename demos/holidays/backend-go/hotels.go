package holidays

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/voqalize/voqalize-go/stage"

	"github.com/voqalize/voqalize/go/brainkit/kit"

	"github.com/voqalize/voqalize/demos/holidays/backend-go/scene"
	"github.com/voqalize/voqalize/demos/holidays/backend-go/trip"
)

// citySaid is a city of the trip, by its id or name.
func citySaid(t trip.Trip, said string) *trip.City {
	cities := t.Destination.Cities
	if i := slices.IndexFunc(cities, func(c *trip.City) bool { return c.ID == said }); i >= 0 {
		return cities[i]
	}
	return named(cities, said, func(c *trip.City) string { return c.Name })
}

// hotelsThat are the hotels of a city that fit.
func hotelsThat(c *trip.City, fit func(*trip.Hotel) bool) (hotels []*trip.Hotel) {
	for _, h := range c.Hotels {
		if fit(h) {
			hotels = append(hotels, h)
		}
	}
	return hotels
}

// hotelsToOffer are the ones in a city that suit the trip's style, and the style to have
// the page filter by. When none or all of them do, it is every hotel and no filter.
func hotelsToOffer(t trip.Trip, c *trip.City) (hotels []*trip.Hotel, want trip.Style) {
	if t.Style == "" && len(t.Kids) == 0 {
		return c.Hotels, ""
	}
	style := t.Mood()
	hotels = hotelsThat(c, func(h *trip.Hotel) bool { return style.Suits(h.Tags) })
	if hotels == nil || len(hotels) == len(c.Hotels) {
		return c.Hotels, ""
	}
	return hotels, style
}

// hotelsWanted are the ones in a city that have what the visitor wants, and all for a wish
// that no hotel is known by.
func hotelsWanted(c *trip.City, want string) []*trip.Hotel {
	want = fold(want)
	wants := func(words ...string) bool {
		return slices.ContainsFunc(words, func(w string) bool { return strings.Contains(want, w) })
	}
	switch {
	case wants("luxur", "5 star", "five star"):
		return hotelsThat(c, func(h *trip.Hotel) bool { return h.Stars == 5 })
	case wants("budget", "cheap"):
		return hotelsThat(c, func(h *trip.Hotel) bool { return h.Stars == 3 || slices.Contains(h.Tags, "budget") })
	case wants("pool"):
		return hotelsThat(c, func(h *trip.Hotel) bool {
			return slices.ContainsFunc(h.Rooms, func(r *trip.Room) bool { return strings.Contains(kit.Lower(r.Name), "pool") })
		})
	}
	for _, tag := range []string{"beach", "family", "honeymoon", "relaxed", "adventure", "culture"} {
		if wants(tag[:4]) {
			return hotelsThat(c, func(h *trip.Hotel) bool { return slices.Contains(h.Tags, tag) })
		}
	}
	return c.Hotels
}

// HotelsRequest is what show_hotels takes.
type HotelsRequest struct {
	City string  `json:"city" jsonschema:"A city of the trip, as said: Ubud, Seminyak, Munnar…"`
	Want *string `json:"want" default:"null" jsonschema:"What they want: beach, pool, luxury, budget, family, honeymoon, relaxed, adventure, culture."`
}

func (c *call) showHotels(ctx context.Context, r HotelsRequest) (string, error) {
	if why := c.needBrief(); why != "" {
		return why, nil
	}
	t := c.trip
	city := citySaid(t, r.City)
	if city == nil {
		return fmt.Sprintf("%s is not on this trip. Cities: %s", r.City, cityNames(t.Destination.Cities)), nil
	}
	var out []string
	if t.NightsIn(city) == 0 {
		out = append(out, city.Name+" has no nights in this trip now; use set_nights to add some.")
	}
	want := orEmpty(r.Want)
	hotels := hotelsWanted(city, want)
	move := []stage.ToolArg{arg("city", city.ID)}
	if hotels == nil {
		if err := c.send(scene.Hotels, move...); err != nil {
			return "", err
		}
		owe(ctx, debt{kind: afterRead, line: "Here are the hotels in " + city.Name + "."})
		return strings.Join(append(out, noSuchHotel(t, city, want)...), "\n"), nil
	}
	if want != "" {
		move = append(move, arg("want", want))
	}
	if err := c.send(scene.Hotels, move...); err != nil {
		return "", err
	}
	owe(ctx, debt{kind: afterRead, line: hotelsLine(city, hotels)})
	out = append(out,
		fmt.Sprintf("Hotels in %s (%d nights):", city.Name, t.NightsIn(city)),
		hotelNotes(t, hotels),
		"Present the two that suit them best, each with one vivid detail and its price for "+
			"their nights, and ask which one to add.")
	if t.NightsIn(city) > 0 {
		if ahead := ahead(t, city); ahead != "" {
			out = append(out, ahead)
		}
	}
	return strings.Join(out, "\n"), nil
}

// noSuchHotel is what the model reads when a city has no hotel with what the visitor
// wants, and which of the trip's other cities have.
func noSuchHotel(t trip.Trip, city *trip.City, want string) []string {
	line := fmt.Sprintf("No hotel in %s fits '%s'.", city.Name, want)
	if city.Inland && strings.Contains(kit.Lower(want), "beach") {
		line += " It is inland."
	}
	var others []string
	for _, stop := range t.Stops() {
		if stop.City == city {
			continue
		}
		for _, h := range hotelsWanted(stop.City, want) {
			others = append(others, stop.City.Name+": "+hotelNote(t, h))
		}
	}
	if others == nil {
		return []string{line}
	}
	return []string{line, "Elsewhere on this trip: " + strings.Join(others, " | ") +
		" Offer to move nights there with set_nights, or keep this city's hotel."}
}

// HotelChoice is what choose_hotel takes.
type HotelChoice struct {
	Hotel string  `json:"hotel" jsonschema:"The hotel's name as said."`
	Room  *string `json:"room" default:"null" jsonschema:"A room type, if they named one."`
}

func (c *call) chooseHotel(ctx context.Context, r HotelChoice) (string, error) {
	if why := c.needBrief(); why != "" {
		return c.notPicked(ctx, why, askMissing(c.trip))
	}
	var hotels []*trip.Hotel
	for _, city := range c.trip.Destination.Cities {
		hotels = append(hotels, city.Hotels...)
	}
	h := named(hotels, r.Hotel, func(h *trip.Hotel) string { return h.Name })
	if h == nil {
		return c.notPicked(ctx, fmt.Sprintf("No hotel on this trip is called '%s'. Hotels: %s.", r.Hotel,
			names(hotels, func(h *trip.Hotel) string { return h.Name })),
			"Sorry, I couldn't match that to a hotel on this trip. Which one did you mean?")
	}
	city := h.City
	if c.trip.NightsIn(city) == 0 {
		return c.notPicked(ctx, fmt.Sprintf("%s is in %s, which has no nights in this trip. Offer set_nights first.", h.Name, city.Name),
			fmt.Sprintf("%s is in %s, and the trip has no nights there yet. Shall I move a night or two to %s?", h.Name, city.Name, city.Name))
	}
	room := h.Rooms[0]
	if said := orEmpty(r.Room); said != "" {
		name := func(r *trip.Room) string { return r.Name }
		if room = named(h.Rooms, said, name); room == nil {
			var rooms []string
			for _, r := range h.Rooms {
				rooms = append(rooms, r.Name)
			}
			return c.notPicked(ctx, fmt.Sprintf("%s has: %s.", h.Name, strings.Join(rooms, ", ")),
				fmt.Sprintf("%s has %s. Which room would you like?", h.Name, list(rooms, "or")))
		}
	}
	stay, before := trip.Stay{Hotel: h, Room: room}, c.trip.Price().Total
	c.trip.Book(stay)
	if err := c.send(scene.Hotel, arg("city", city.ID), arg("hotel_id", h.ID), arg("room_id", room.ID)); err != nil {
		return "", err
	}
	moved, why := c.trip.Price().Total-before, "(hotel changes carry 5% GST)"
	if moved == 0 {
		why = "(the same price)"
	}
	next, err := c.advance(ctx, hotelIn(h))
	return fmt.Sprintf("%s, %s, is in for %s: %s for the stay; the total moved by %s %s. %s",
		h.Name, room.Name, city.Name, trip.Money(c.trip.StayPrice(stay)), trip.Money(max(moved, -moved)), why, next), err
}

// NightsRequest is what set_nights takes.
type NightsRequest struct {
	City   string `json:"city"`
	Nights int    `json:"nights" jsonschema:"How many nights they want in that city."`
}

func (c *call) setNights(ctx context.Context, r NightsRequest) (string, error) {
	if why := c.needBrief(); why != "" {
		return c.notPicked(ctx, why, askMissing(c.trip))
	}
	t := &c.trip
	d := t.Destination
	city := citySaid(*t, r.City)
	if city == nil {
		var cities []string
		for _, c := range d.Cities {
			cities = append(cities, c.Name)
		}
		return c.notPicked(ctx, fmt.Sprintf("%s is not on this trip. Cities: %s", r.City, strings.Join(cities, ", ")),
			fmt.Sprintf("%s isn't on this trip; it goes to %s.", r.City, list(cities, "and")))
	}
	split := splitWith(*t, slices.Index(d.Cities, city), r.Nights)
	if !t.CanSplit(split) {
		now := splitWords(*t)
		return c.notPicked(ctx, fmt.Sprintf("That split cannot be served: %s's cities in order are %s, and the trip is %d nights. Current: %s.",
			d.Name, cityNames(d.Cities), t.Nights, now),
			fmt.Sprintf("I can't split the nights that way; right now it's %s.", now))
	}
	before := t.Activities
	t.SplitNights(split)
	var dropped []*trip.Activity
	for _, p := range before {
		if !t.Has(p.Activity) && !slices.Contains(dropped, p.Activity) {
			dropped = append(dropped, p.Activity)
		}
	}
	if err := c.send(scene.Nights, arg("split", digits(split))); err != nil {
		return "", err
	}
	if err := c.fillStays(); err != nil {
		return "", err
	}
	next, err := c.advance(ctx, "Done, the nights are now "+splitWords(*t)+".")
	out := "Nights now: " + splitWords(*t) + "."
	if dropped != nil {
		out += fmt.Sprintf(" Dropped because their day moved: %s.", activityNames(dropped))
	}
	return out + " " + tripNote(*t) + "\n" + next, err
}

// splitWith is the trip's split with so many nights in one city. The others give or take
// the difference, the last one first. They may not have enough to give, and then the split
// is not the trip's length.
func splitWith(t trip.Trip, city, nights int) []int {
	split := slices.Clone(t.Split)
	nights = max(0, min(nights, t.Nights))
	diff := nights - split[city]
	split[city] = nights
	for i := range slices.Backward(split) {
		if i == city {
			continue
		}
		give := min(diff, split[i]) // less than none, when it takes
		split[i] -= give
		diff -= give
	}
	return split
}

// fillStays books the hotel to suggest in each city that has nights and no hotel, once the
// visitor has a flight and so is past the brief.
func (c *call) fillStays() error {
	if c.trip.Flight == nil {
		return nil
	}
	for _, stop := range c.trip.Stops() {
		if _, ok := c.trip.StayIn(stop.City); ok {
			continue
		}
		s := c.trip.SuggestedStay(stop.City)
		c.trip.Book(s)
		if err := c.send(scene.Hotel, arg("city", stop.City.ID), arg("hotel_id", s.Hotel.ID), arg("room_id", s.Room.ID)); err != nil {
			return err
		}
	}
	return nil
}
