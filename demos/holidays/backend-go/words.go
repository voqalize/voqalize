package holidays

import (
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/voqalize/voqalize-go/stage"

	"github.com/voqalize/voqalize/go/brainkit/kit"

	"github.com/voqalize/voqalize/demos/holidays/backend-go/spoken"
	"github.com/voqalize/voqalize/demos/holidays/backend-go/trip"
)

// The model passes on what the visitor said, as the recogniser heard it. Here it is matched
// with what is sold.

// fold is text to compare: small letters, and one space for every gap and hyphen.
func fold(s string) string {
	return strings.Join(kit.Fields(strings.ReplaceAll(kit.Lower(s), "-", " ")), " ")
}

// alias is another word for a thing, by its id.
type alias struct{ said, id string }

var cityAliases = []alias{
	{"bombay", "BOM"},
	{"bangalore", "BLR"},
	{"bengalu", "BLR"}, // the recogniser writes Bengaluru as "Bengalou" too
	{"bengalo", "BLR"},
	{"banglore", "BLR"},
	{"madras", "MAA"},
	{"calcutta", "CCU"},
	{"new delhi", "DEL"},
	{"ncr", "DEL"},
	{"gurgaon", "DEL"},
	{"gurugram", "DEL"},
	{"noida", "DEL"},
}

// originSaid is the city they fly from, by its airport's code or by name, nil for one that
// there are no flights from.
func originSaid(said string) *trip.Origin {
	if o := trip.OriginOf(strings.ToUpper(said)); o != nil {
		return o
	}
	folded := fold(said)
	for _, a := range cityAliases {
		if strings.Contains(folded, a.said) {
			return trip.OriginOf(a.id)
		}
	}
	return named(trip.Origins, said, originName)
}

// places is every name of a destination: its own, its cities', and others.
var places = func() (names []alias) {
	add := func(name, id string) {
		if !slices.ContainsFunc(names, func(a alias) bool { return a.said == name }) {
			names = append(names, alias{name, id})
		}
	}
	for _, d := range trip.Destinations {
		add(d.Name, d.ID)
	}
	for _, d := range trip.Destinations {
		for _, c := range d.Cities {
			add(c.Name, d.ID)
		}
	}
	for _, a := range []alias{
		{"Thai", "thailand"},
		{"Phi Phi", "thailand"},
		{"Krabi", "thailand"},
		{"Swiss", "switzerland"},
		{"UAE", "dubai"},
		{"Indonesia", "bali"},
		{"Male", "maldives"},
	} {
		add(a.said, a.id)
	}
	return names
}()

// destinationSaid is a destination by its name, one of its cities or its id, nil for one
// that is not sold.
func destinationSaid(said string) *trip.Destination {
	folded := fold(said)
	if d := trip.DestinationOf(folded); d != nil {
		return d
	}
	words := strings.Fields(folded)
	for _, p := range places {
		if name := fold(p.said); name == folded || slices.Contains(words, name) {
			return trip.DestinationOf(p.id)
		}
	}
	names := each(places, func(a alias) string { return a.said })
	name, ok := stage.MatchLabel(said, names)
	if !ok {
		return nil
	}
	return trip.DestinationOf(places[slices.Index(names, name)].id)
}

// departureSaid is the day to leave for a month: "February", "feb 2027", "2027-02" or "2".
// ok is false for a text that is no month.
//
// Known bugs, kept as in Python: the first three letters decide, so "late January" is no
// month and "ma" is May; and of a text such as "2027-Q1" it makes an error, not a no.
func departureSaid(said string, today time.Time) (day time.Time, ok bool, err error) {
	folded := fold(said)
	month, year := 0, 0
	if chars := []rune(folded); len(chars) == 7 && chars[4] == ' ' && isNumber(string(chars[:4])) {
		year, _ = spoken.Int(string(chars[:4]))
		if month, ok = spoken.Int(string(chars[5:])); !ok {
			return time.Time{}, false, errors.New("a year and something that is no month")
		}
	} else if n, ok := spoken.Int(folded); ok && 1 <= n && n <= 12 {
		month = n
	} else {
		start := string(chars[:min(3, len(chars))])
		for m := time.January; m <= time.December; m++ {
			if strings.HasPrefix(kit.Lower(m.String()), start) {
				month = int(m)
			}
		}
		for _, word := range strings.Fields(folded) {
			if n, ok := spoken.Int(word); ok && len([]rune(word)) == 4 {
				year = n
			}
		}
	}
	if month < 1 || month > 12 {
		return time.Time{}, false, nil
	}
	return trip.Departure(time.Month(month), year, today), true, nil
}

func isNumber(s string) bool {
	_, ok := spoken.Int(s)
	return ok
}

// named is the one of items that said names, nil when it names none or more than one
// equally well.
func named[T any](items []*T, said string, name func(*T) string) *T {
	names := each(items, name)
	hit, ok := stage.MatchLabel(said, names)
	if !ok {
		return nil
	}
	return items[slices.Index(names, hit)]
}

// each is what text makes of every item, for [strings.Join] and [list].
func each[T any](items []T, text func(T) string) []string {
	var texts []string
	for _, item := range items {
		texts = append(texts, text(item))
	}
	return texts
}

func originName(o *trip.Origin) string     { return o.Name }
func cityName(c *trip.City) string         { return c.Name }
func hotelName(h *trip.Hotel) string       { return h.Name }
func roomName(r *trip.Room) string         { return r.Name }
func activityName(a *trip.Activity) string { return a.Name }
