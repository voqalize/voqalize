package holidays

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/voqalize/voqalize/demos/holidays/backend-go/trip"
)

// tripNote is the trip in a few sentences, which the model reads in front of what the
// visitor says.
func tripNote(t trip.Trip) string {
	var brief []string
	if t.From != nil {
		brief = append(brief, "from "+t.From.Name)
	}
	if t.Destination != nil {
		brief = append(brief, "to "+t.Destination.Name)
	}
	if !t.Start.IsZero() {
		brief = append(brief, "leaving "+trip.Date(t.Start))
	}
	if t.Nights != 0 {
		brief = append(brief, fmt.Sprintf("%d nights", t.Nights))
	}
	who := count(t.Adults, "adult")
	if len(t.Kids) > 0 {
		who += " and children aged " + numbers(t.Kids)
	}
	brief = append(brief, who)
	if t.Budget != 0 {
		brief = append(brief, "budget "+trip.Money(t.Budget))
	}
	if t.Style != "" {
		brief = append(brief, string(t.Style)+" style")
	}

	note := strings.Join(brief, ", ") + "."
	if t.Split != nil {
		note += " Nights: " + splitWords(t) + "."
	}
	if t.Flight != nil {
		note += fmt.Sprintf(" Flight: %s, %s.", t.Flight.Airline, stopsOf(t.Flight))
	}
	for _, s := range t.Stays {
		note += fmt.Sprintf(" %s: %s, %s.", s.Hotel.City.Name, s.Hotel.Name, s.Room.Name)
	}
	if len(t.Activities) > 0 {
		var days []string
		for _, p := range slices.SortedFunc(slices.Values(t.Activities), func(a, b trip.Plan) int {
			return cmp.Or(cmp.Compare(a.Day, b.Day), cmp.Compare(a.Activity.ID, b.Activity.ID))
		}) {
			days = append(days, fmt.Sprintf("day %d %s", p.Day, p.Activity.Name))
		}
		note += " Activities: " + strings.Join(days, "; ") + "."
	}
	if t.Destination != nil && (t.Flight != nil || len(t.Stays) > 0) {
		note += " " + t.Line()
	}
	if missing := t.Missing(); missing != nil {
		note += " Brief still needs: " + strings.Join(missing, ", ") + "."
	}
	return note
}

// splitWords is the nights in each city: "Ubud 3, Seminyak 3".
func splitWords(t trip.Trip) string {
	var cities []string
	for _, stop := range t.Stops() {
		cities = append(cities, fmt.Sprintf("%s %d", stop.City.Name, stop.Nights))
	}
	return strings.Join(cities, ", ")
}

func count(n int, thing string) string {
	if n != 1 {
		thing += "s"
	}
	return fmt.Sprintf("%d %s", n, thing)
}

func numbers(ns []int) string {
	var texts []string
	for _, n := range ns {
		texts = append(texts, strconv.Itoa(n))
	}
	return strings.Join(texts, ", ")
}

func stopsOf(f *trip.Flight) string {
	if f.Stops == 0 {
		return "nonstop"
	}
	return fmt.Sprintf("%d stop", f.Stops)
}

// packageNotes is the whole trip as the model may say it: every item with its price.
func packageNotes(t trip.Trip) string {
	var out []string
	if t.Flight != nil {
		out = append(out, fmt.Sprintf("Flight: %s; %s.", flightNote(t.Flight), fareNote(t, t.Flight)))
	}
	for _, stop := range t.Stops() {
		s, ok := t.StayIn(stop.City)
		if !ok {
			continue
		}
		out = append(out, fmt.Sprintf("%s, %s: %s (%d star, %s), %s, %s a night x %d room(s) = %s; includes %s.",
			stop.City.Name, count(stop.Nights, "night"), s.Hotel.Name, s.Hotel.Stars, s.Hotel.Area, s.Room.Name,
			trip.Money(s.Room.Price), t.Rooms(), trip.Money(t.StayPrice(s)), strings.Join(s.Hotel.Inclusions, ", ")))
	}
	for _, d := range t.Days() {
		out = append(out, dayNote(t, d))
	}
	var rides []string
	for _, r := range t.Rides() {
		rides = append(rides, fmt.Sprintf("%s by %s %s", r.Label, r.Mode, trip.Money(r.Price)))
	}
	if rides != nil {
		out = append(out, "Transfers: "+strings.Join(rides, "; ")+".")
	}
	p := t.Price()
	out = append(out, fmt.Sprintf("Price: flights %s, hotels %s, transfers %s, activities %s, GST 5%% on the land part %s. Total %s, %s per person.",
		trip.Money(p.Flights), trip.Money(p.Hotels), trip.Money(p.Transfers), trip.Money(p.Activities), trip.Money(p.GST),
		trip.Money(p.Total), trip.Money(p.PerPerson)))
	if t.Budget != 0 {
		if gap := t.Budget - p.Total; gap >= 0 {
			out = append(out, fmt.Sprintf("That is %s under their %s budget.", trip.Money(gap), trip.Money(t.Budget)))
		} else {
			out = append(out, fmt.Sprintf("That is %s OVER their %s budget: offer cheaper hotels or fewer activities.", trip.Money(-gap), trip.Money(t.Budget)))
		}
	}
	return strings.Join(out, "\n")
}

func dayNote(t trip.Trip, d trip.Day) string {
	when := ""
	if !d.Date.IsZero() {
		when = trip.Date(d.Date)
	}
	what := map[trip.DayKind]string{
		trip.Arrival:   "arrive",
		trip.Transfer:  "move to " + d.City.Name,
		trip.Full:      "free",
		trip.GoingHome: "fly home",
	}[d.Kind]
	line := fmt.Sprintf("Day %d %s in %s: %s", d.N, when, d.City.Name, what)
	for _, p := range t.Activities {
		if a := p.Activity; p.Day == d.N {
			line += fmt.Sprintf("; %s (%s, %s, %s)", a.Name, a.Duration, slotOf(a), trip.Money(t.ActivityPrice(a)))
		}
	}
	return line + "."
}

func slotOf(a *trip.Activity) string { return strings.ReplaceAll(a.Slot, "_", " ") }

func flightNote(f *trip.Flight) string {
	return fmt.Sprintf("%s (%s), out %s; back %s; %s; %s", f.Airline, f.Kind, journeyNote(f.Out), journeyNote(f.Back), f.Baggage, f.Meal)
}

func fareNote(t trip.Trip, f *trip.Flight) string {
	adult, all := t.Fare(f)
	return fmt.Sprintf("%s per adult, %s for the group", trip.Money(adult), trip.Money(all))
}

// journeyNote is one way of a flight: "06:25 DEL to 09:45 COK, nonstop, 3h 20m".
func journeyNote(j trip.Journey) string {
	first, last := j.Legs[0], j.Legs[len(j.Legs)-1]
	nextDay := ""
	if last.ArriveDay > first.DepartDay {
		nextDay = " next day"
	}
	via := "nonstop"
	if len(j.Legs) > 1 {
		var stops []string
		for _, leg := range j.Legs[:len(j.Legs)-1] {
			stops = append(stops, trip.AirportCity(leg.To))
		}
		via = "via " + strings.Join(stops, ", ")
	}
	return fmt.Sprintf("%s %s to %s%s %s, %s, %dh %02dm", first.Depart, first.From, last.Arrive, nextDay, last.To, via, j.Minutes/60, j.Minutes%60)
}

// hotelNotes are hotels of the trip's cities to choose from, a line each.
func hotelNotes(t trip.Trip, hotels []*trip.Hotel) string {
	var lines []string
	for _, h := range hotels {
		lines = append(lines, hotelNote(t, h))
	}
	return strings.Join(lines, "\n")
}

func hotelNote(t trip.Trip, h *trip.Hotel) string {
	var rooms []string
	for _, r := range h.Rooms {
		rooms = append(rooms, fmt.Sprintf("%s %s a night (%s for %d nights, %d room(s))",
			r.Name, trip.Money(r.Price), trip.Money(t.StayPrice(trip.Stay{Hotel: h, Room: r})), t.NightsIn(h.City), t.Rooms()))
	}
	mine := ""
	if s, _ := t.StayIn(h.City); s.Hotel == h {
		mine = " (in the trip now)"
	}
	return fmt.Sprintf("%s, %d star, %s: %s Includes %s. Rooms: %s.%s",
		h.Name, h.Stars, h.Area, h.Blurb, strings.Join(h.Inclusions, ", "), strings.Join(rooms, "; "), mine)
}

// activityNotes are the first few activities that fit, a line each with every day it fits.
func activityNotes(t trip.Trip, fits []trip.Plan, limit int) string {
	var activities []*trip.Activity
	days := map[*trip.Activity][]int{}
	for _, p := range fits {
		if days[p.Activity] == nil {
			activities = append(activities, p.Activity)
		}
		days[p.Activity] = append(days[p.Activity], p.Day)
	}
	var lines []string
	for _, a := range activities[:min(limit, len(activities))] {
		lines = append(lines, fmt.Sprintf("%s (%s, %s, %s): %s %s for the group; fits day %s.",
			a.Name, a.City.Name, a.Duration, slotOf(a), a.Blurb, trip.Money(t.ActivityPrice(a)), numbers(days[a])))
	}
	return strings.Join(lines, "\n")
}
