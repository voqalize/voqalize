package holidays

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/voqalize/voqalize/demos/holidays/backend-go/scene"
	"github.com/voqalize/voqalize/demos/holidays/backend-go/spoken"
	"github.com/voqalize/voqalize/demos/holidays/backend-go/trip"
)

// FlightsRequest is what show_flights takes.
type FlightsRequest struct {
	Sort scene.FlightsSort `json:"sort" default:"recommended"`
}

func (c *call) showFlights(ctx context.Context, r FlightsRequest) (string, error) {
	if why := c.needBrief(); why != "" {
		return why, nil
	}
	t := c.trip
	c.flightSort = r.Sort
	if err := c.send(scene.Flights, arg("sort", string(r.Sort))); err != nil {
		return "", err
	}
	owe(ctx, debt{kind: afterRead, line: flightsLine(t)})
	options, suggested := sorted(t, r.Sort), t.SuggestedFlight()
	out := []string{fmt.Sprintf("%d options from %s, sorted %s:", len(options), t.From.Name, r.Sort)}
	for i, f := range options {
		line := fmt.Sprintf("%d. %s; %s", i+1, flightNote(f), fareNote(t, f))
		if f == suggested {
			line += " (suggested: best-value nonstop)"
		}
		if f == t.Flight {
			line += " (in the trip now)"
		}
		out = append(out, line+".")
	}
	if t.SeasonPct() != 100 {
		out = append(out, "These fares include the season's peak pricing for that month.")
	}
	out = append(out, "Say the two or three that matter (time, stops, price for the group), which you suggest "+
		"and why, and ask which one to add.")
	if ahead := ahead(t, nil); ahead != "" {
		out = append(out, ahead)
	}
	return strings.Join(out, "\n"), nil
}

// sorted are the flights for the trip in the order that the page lists them.
func sorted(t trip.Trip, by scene.FlightsSort) []*trip.Flight {
	suggested := t.SuggestedFlight()
	return slices.SortedStableFunc(slices.Values(t.FlightOptions()), func(a, b *trip.Flight) int {
		switch by {
		case scene.FlightsSortDuration:
			return cmp.Compare(a.Out.Minutes, b.Out.Minutes)
		case scene.FlightsSortDeparture:
			return cmp.Compare(a.Out.Legs[0].Depart, b.Out.Legs[0].Depart)
		case scene.FlightsSortRecommended:
			switch suggested {
			case a:
				return -1
			case b:
				return 1
			}
		}
		return cmp.Compare(a.FareAdult, b.FareAdult)
	})
}

// FlightChoice is what choose_flight takes.
type FlightChoice struct {
	Choice string `json:"choice" jsonschema:"The option as the visitor named it: its number on screen ('2'), the airline, or 'the nonstop' / 'the cheapest'."`
}

func (c *call) chooseFlight(ctx context.Context, r FlightChoice) (string, error) {
	if why := c.needBrief(); why != "" {
		return c.notPicked(ctx, why, askMissing(c.trip))
	}
	options := sorted(c.trip, c.flightSort)
	f := flightSaid(options, r.Choice)
	if f == nil {
		var airlines, numbered []string
		for i, f := range options {
			airlines = append(airlines, f.Airline)
			numbered = append(numbered, fmt.Sprintf("%d. %s", i+1, f.Airline))
		}
		return c.notPicked(ctx, fmt.Sprintf("No option matches '%s'. Options: %s", r.Choice, strings.Join(numbered, "; ")),
			fmt.Sprintf("Sorry, I couldn't match that to a flight. On screen there's %s. Which one shall I add?", list(airlines, "or")))
	}
	c.trip.Flight = f
	c.trip.Refit() // an overnight flight moves every day to another date
	if err := c.send(scene.Flight, arg("flight_id", f.ID)); err != nil {
		return "", err
	}
	next, err := c.advance(ctx, flightIn(f))
	return f.Airline + " is in the trip. " + next, err
}

// flightSaid is the option that the visitor named, nil for none.
//
// Known bug, kept as in Python: "the second one" has a "one" in it, and is the first.
func flightSaid(options []*trip.Flight, choice string) *trip.Flight {
	if f := trip.FlightOf(choice); f != nil {
		return f
	}
	said := fold(choice)
	n, written := spoken.Int(strings.Map(func(r rune) rune {
		if unicode.IsDigit(r) {
			return r
		}
		return -1
	}, said))
	if !written {
		words := strings.Fields(said)
		for _, number := range []struct {
			word string
			n    int
		}{{"first", 1}, {"one", 1}, {"second", 2}, {"two", 2}, {"third", 3}, {"three", 3}} {
			if slices.Contains(words, number.word) {
				n = number.n
				break
			}
		}
	}
	switch {
	case 1 <= n && n <= len(options):
		return options[n-1]
	case strings.Contains(said, "cheap"):
		return trip.Cheapest(options)
	case strings.Contains(said, "nonstop"), strings.Contains(said, "direct"):
		if nonstop := trip.Nonstop(options); nonstop != nil {
			return nonstop[0]
		}
		return nil
	}
	return named(options, choice, func(f *trip.Flight) string { return f.Airline })
}
