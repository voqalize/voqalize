package holidays

import (
	"context"
	"fmt"
	"strings"

	"github.com/voqalize/voqalize-go/stage"

	"github.com/voqalize/voqalize/go/brainkit/kit"

	"github.com/voqalize/voqalize/demos/holidays/backend-go/scene"
	"github.com/voqalize/voqalize/demos/holidays/backend-go/trip"
)

// The planner leads: every step that lands is followed by the next one. Here is which step
// that is, and what the brain says of it when the model does not. A line has one detail
// from the inventory in it, and never one that is not there.

type tripStep int

const (
	theBrief tripStep = iota
	theFlights
	theHotels
	theDays
	thePackage
)

// nextStep is the first step of the trip that has nothing in it, and for a hotel its city.
// It reads the trip, so a visitor who skipped ahead is led from where they are.
func nextStep(t trip.Trip) (step tripStep, city *trip.City) {
	if t.Missing() != nil {
		return theBrief, nil
	}
	if t.Flight == nil {
		return theFlights, nil
	}
	for _, stop := range t.Stops() {
		if _, ok := t.StayIn(stop.City); !ok {
			return theHotels, stop.City
		}
	}
	if len(t.Activities) == 0 {
		return theDays, nil
	}
	return thePackage, nil
}

// nextNote is the next step, for the model.
func nextNote(t trip.Trip) string {
	switch step, city := nextStep(t); step {
	case theBrief:
		return "Next: finish the brief."
	case theFlights:
		return "Next: flights (or the whole package in one go)."
	case theHotels:
		return "Next: a hotel in " + city.Name + "."
	case theDays:
		return "Next: activities for their days."
	}
	return "Next: the package and checkout."
}

const (
	offerFlights = "Shall I pull up the flights?"
	offerPackage = "Shall I show you the whole package, or are you ready to book?"
)

func offerHotels(c *trip.City) string { return "Shall I show you where to stay in " + c.Name + "?" }

// offer is the next step as a question that changes nothing on screen.
func offer(t trip.Trip) string {
	switch step, city := nextStep(t); step {
	case theBrief:
		return askMissing(t)
	case theFlights:
		return offerFlights
	case theHotels:
		return offerHotels(city)
	case theDays:
		return "Shall I line up a few things to do?"
	}
	return offerPackage
}

func askMissing(t trip.Trip) string {
	ask := map[string]string{
		"from_city":   "which city you'll fly from",
		"destination": "where you'd love to go",
		"start_date":  "when you'd like to travel",
		"nights":      "how many nights",
	}
	var items []string
	for _, field := range t.Missing() {
		items = append(items, ask[field])
	}
	return "Just tell me " + list(items, "and") + "."
}

// list is "A", "A or B", "A, B or C".
func list(items []string, word string) string {
	if len(items) < 2 {
		return strings.Join(items, "")
	}
	last := len(items) - 1
	return strings.Join(items[:last], ", ") + " " + word + " " + items[last]
}

// flightIn and hotelIn are the happy word after a pick.
func flightIn(f *trip.Flight) string { return "Lovely, " + f.Airline + " is in." }
func hotelIn(h *trip.Hotel) string   { return h.Name + " is in, gorgeous choice." }

// group is who travels, as it is said to one of them.
func group(t trip.Trip) string {
	switch n := t.Travellers(); {
	case n == 1:
		return "you"
	case n == 2:
		return "both of you"
	case 3 <= n && n <= 9:
		return "the " + []string{"three", "four", "five", "six", "seven", "eight", "nine"}[n-3] + " of you"
	default:
		return fmt.Sprintf("the %d of you", n)
	}
}

// inSentence is a blurb or a tagline, to go on with a sentence.
func inSentence(blurb string) string {
	blurb = strings.TrimRight(kit.Strip(blurb), ".")
	if blurb == "" {
		return ""
	}
	first := []rune(blurb)[0]
	return kit.Lower(string(first)) + blurb[len(string(first)):]
}

// briefLine follows a change of the brief: what is still to ask, or the two ways on.
func briefLine(t trip.Trip) string {
	if t.Missing() != nil {
		return "Lovely, that's in. " + askMissing(t)
	}
	return fmt.Sprintf("Wonderful, %s it is, %s! Shall I pull up the flights from %s first, or build the whole package in one go?",
		t.Destination.Name, inSentence(t.Destination.Tagline), t.From.Name)
}

// flightsLine is the flight that the planner would take.
func flightsLine(t trip.Trip) string {
	f := t.SuggestedFlight()
	_, total := t.Fare(f)
	return fmt.Sprintf("Here are the flights from %s. My pick is %s, %s, leaving at %s, %s for %s. Which one shall I add?",
		t.From.Name, f.Airline, stopsOf(f), f.Out.Legs[0].Depart, trip.Money(total), group(t))
}

// hotelsLine is two hotels of a city, with a detail of each. Hotels has one at least.
func hotelsLine(c *trip.City, hotels []*trip.Hotel) string {
	line := fmt.Sprintf("Now the fun part, where you'll stay in %s: %s, %s", c.Name, hotels[0].Name, inSentence(hotels[0].Blurb))
	if len(hotels) == 1 {
		return line + ". Shall I add it?"
	}
	return line + fmt.Sprintf(", or %s, %s. Which one catches your eye?", hotels[1].Name, inSentence(hotels[1].Blurb))
}

// activityLine is one activity that fits, with a detail and its price.
func activityLine(t trip.Trip, p trip.Plan) string {
	return fmt.Sprintf("On day %d there's the %s, %s, %s for %s. Shall I add it, or hear another idea?",
		p.Day, p.Activity.Name, inSentence(p.Activity.Blurb), trip.Money(t.ActivityPrice(p.Activity)), group(t))
}

// packageWords are said by any offer of the package.
var packageWords = []string{"package", "book", "checkout", "total"}

// opening is what a trip's next step puts in front of the visitor.
type opening struct {
	line  string   // the brain's own, a question
	cover []string // the names that the model would say in presenting it
	step  string   // for the model, with all there is to choose from

	move stage.Move // opens it on the page; the zero Move where the page stays as it is
	args []stage.ToolArg
}

// opens is the step after t, which may be a trip with a pick that is not made yet.
func opens(t trip.Trip) opening {
	step, city := nextStep(t)
	total := fmt.Sprintf("Your holiday comes to %s all in. Shall I open the whole package for a look, or are you ready to review and book?", trip.Money(t.Price().Total))
	switch step {
	case theHotels:
		hotels, want := hotelsToOffer(t, city)
		o := opening{
			line: hotelsLine(city, hotels),
			step: fmt.Sprintf("the hotels step opens on %s (%d nights). Present the "+
				"two that suit them best, each with one vivid detail and its price for their nights, "+
				"and ask which:\n%s", city.Name, t.NightsIn(city), hotelNotes(t, hotels)),
			move: scene.Hotels,
			args: []stage.ToolArg{arg("city", city.ID)},
		}
		for _, h := range hotels {
			o.cover = append(o.cover, h.Name)
		}
		if want != "" {
			o.args = append(o.args, arg("want", string(want)))
		}
		return o
	case theDays:
		fits := fitting(t, nil, 0)
		if fits == nil {
			return opening{
				line:  total,
				cover: packageWords,
				step:  "nothing more fits their days: say the total and offer the package or checkout.",
				move:  scene.Step,
				args:  []stage.ToolArg{arg("step", string(scene.StepStepDays))},
			}
		}
		return opening{
			line:  "Now let's fill your days. " + activityLine(t, fits[0]),
			cover: namesOf(fits),
			step: "the days step opens. Suggest one or two of these that suit them, with one vivid " +
				"detail and the price, and ask whether to add one:\n" + activityNotes(t, fits, 5),
			move: scene.Step,
			args: []stage.ToolArg{arg("step", string(scene.StepStepDays))},
		}
	case thePackage:
		return opening{
			line:  total,
			cover: packageWords,
			step: "every step has something in it: say the total and offer another activity, a look " +
				"at the whole package, or review and book.",
		}
	}
	return opening{line: offer(t), step: nextNote(t)}
}

// namesOf are the first few activities, by name.
func namesOf(fits []trip.Plan) (names []string) {
	for _, p := range fits[:min(6, len(fits))] {
		names = append(names, p.Activity.Name)
	}
	return names
}

// ahead tells the model what opens after the visitor's next pick, to say in the reply that
// makes the pick: a pick's own result comes too late for that. It is "" when the next step
// is no pick. HotelIn is the city whose hotels they are looking at, nil for the next one.
func ahead(t trip.Trip, hotelIn *trip.City) string {
	step, city := nextStep(t)
	if hotelIn != nil && t.Flight != nil {
		step, city = theHotels, hotelIn
	}
	var thing, tool string
	switch step {
	case theFlights:
		t.Flight = t.SuggestedFlight()
		thing, tool = "a flight", "choose_flight"
	case theHotels:
		t.Book(t.SuggestedStay(city))
		thing, tool = "a hotel in "+city.Name, "choose_hotel"
	case theDays, thePackage:
		if fitting(t, nil, 0) == nil {
			return ""
		}
		return "AFTER THEIR PICK: when they choose an activity, call add_activity and, in the same " +
			"response, say it is in with a happy word and offer one more that fits (or the whole " +
			"package and booking). The tool gives you nothing more to say."
	default:
		return ""
	}
	return fmt.Sprintf("AFTER THEIR PICK: when they choose %s, call %s and, in the same response as "+
		"the call, say it is in with a happy word, then %s\nThe tool gives you nothing "+
		"more to say: everything for that reply is here.", thing, tool, opens(t).step)
}

// advance follows a pick that is made: it opens the next step on the page and owes the
// visitor its line, after ack if the model said nothing at all. It returns what is on
// screen now, for the model's next request. Nothing is chosen for the visitor.
func (c *call) advance(ctx context.Context, ack string) (string, error) {
	o := opens(c.trip)
	if o.move.ID != "" {
		if err := c.send(o.move, o.args...); err != nil {
			return "", err
		}
	}
	owe(ctx, debt{kind: afterPick, line: ack + " " + o.line, next: o.line, cover: o.cover})
	return c.trip.Line() + "\nOn screen now: " + o.step + "\n" +
		"They have been offered it (by you, or in the brain's words just after); do not " +
		"offer it again, take their answer.", nil
}
