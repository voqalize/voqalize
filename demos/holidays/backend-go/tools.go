package holidays

import (
	"context"
	"fmt"
	"strings"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/voice"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// tools are what the model may call. A tool's description and its arguments' tags are part
// of the prompt.
//
// NeedsResultNow are the reads: prices, the brief as it stands, options, the package. The
// model has to speak from their result. A pick's result it reads with its next request, and
// what it says with the pick it knows from [ahead].
//
// Each tool runs as one step of the call.
func (c *call) tools() []voice.Tool {
	read := voice.NeedsResultNow
	tools := []voice.Tool{
		read(tool(c, "list_destinations", `The destinations Wanderloom sells, with their 'from' price per person
(two adults, cheapest hotels, no activities) and best months. Use it to
help someone choose.`, c.listDestinations)),
		read(tool(c, "set_trip", `Put what the visitor said into the trip brief on screen (from-city,
destination, dates or month, nights, travellers, budget, style). Call it as
soon as they give any of it, with all of it. Returns the brief as it now
stands and what is still missing.`, c.setTrip)),
		read(tool(c, "show_flights", `Put the round-trip flight options on screen and read them, numbered as
the screen numbers them.`, c.showFlights)),
		tool(c, "choose_flight", `Put the flight option the visitor picked into the trip. Opens the next
step (a city's hotels) at once: in the same response as this call, say
the flight is in and present that step, as AFTER THEIR PICK said.`, c.chooseFlight),
		read(tool(c, "show_hotels", `Put one city's hotels on screen, optionally only those that fit what the
visitor wants, and read them.`, c.showHotels)),
		tool(c, "choose_hotel", `Put a hotel (and room) into the trip for its city, replacing the one
there. Opens the next step (the next city's hotels, or the days with
activities) at once: in the same response as this call, say the hotel is
in and present that step, as AFTER THEIR PICK said.`, c.chooseHotel),
		tool(c, "set_nights", `Change how many nights are spent in one city; the other cities give or
take the difference, so the trip's length stays the same. Returns at
once: say the change in the same response as this call.`, c.setNights),
		read(tool(c, "suggest_activities", `The activities that fit a day or a city of the trip, best for their
style first, with price for the group, and the days they fit.`, c.suggestActivities)),
		tool(c, "add_activity", `Add an activity to a day of the trip (the first day it fits, if no day
was said). Returns at once: in the same response as this call, say it is
in and offer one more that fits, or the package.`, c.addActivity),
		tool(c, "remove_activity", `Take an activity off the trip. Returns at once: say it in the same
response as this call.`, c.removeActivity),
		read(tool(c, "build_package", `Build the whole package for the brief at once — the suggested flight,
a hotel per city and activities for their style — and put it on screen.
Replaces any flight, hotels and activities already chosen. Returns the
package day by day with every price.`, c.buildPackage)),
		read(tool(c, "trip_summary", `The trip as it is on screen now: every item with its price, the total,
and how it compares with the budget.`, c.tripSummary)),
		tool(c, "go_to_checkout", `Open the review and payment page, once the trip has a flight and a
hotel in every city (the trip note says what is still missing; offer
that first). The visitor types their details and presses Pay; never
take payment details.`, c.goToCheckout),
	}
	if len(persona.Languages) > 1 {
		tools = append(tools, voice.NewTool("set_language", `Speak and listen in another language persona.json offers, from now on.`,
			func(ctx context.Context, s *voqalize.Session, r LanguageRequest) (result string, err error) {
				err = c.step(s, func() error {
					result, err = c.setLanguage(ctx, s, r)
					return err
				})
				return result, err
			}))
	}
	return tools
}

// tool declares a tool that runs in a [call.step]. One here only looks things up, changes
// the trip and sends moves, so it holds the lock for no time worth counting.
func tool[A any](c *call, name, description string, run func(context.Context, A) (string, error)) voice.Tool {
	return voice.NewTool(name, description, func(ctx context.Context, s *voqalize.Session, args A) (result string, err error) {
		err = c.step(s, func() error {
			// The page may have broken the trip since the turn began.
			if err := c.trip.Check(); err != nil {
				return err
			}
			result, err = run(ctx, args)
			return err
		})
		return result, err
	})
}

// needBrief is why nothing can be shown or picked yet, "" once the brief is complete.
func (c *call) needBrief() string {
	missing := c.trip.Missing()
	if missing == nil {
		return ""
	}
	return fmt.Sprintf("Not yet: the brief still needs %s. Ask for it, then call set_trip.", strings.Join(missing, ", "))
}

// notPicked is the result of a pick that could not be made. The model may already have said
// that it was, so the brain itself tells the visitor at the end of the turn.
func (c *call) notPicked(ctx context.Context, why, said string) (string, error) {
	owe(ctx, debt{kind: missed, line: said})
	return why + " Not done; the visitor was told: " + kit.PyRepr(said), nil
}
