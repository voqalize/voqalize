package belmonte

import (
	"context"
	"fmt"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/voice"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// tools are what the model may call. A tool's description and its arguments' tags are
// part of the prompt.
//
// NeedsResultNow are the reads: a menu, the bill, free times, a quote. The model has to
// speak from their result. An action's result it reads with the next turn, so an action
// says itself what the guest has to hear now: see [call.missed] and [call.lead].
//
// Each tool runs as one step of the call.
func (c *call) tools() []voice.Tool {
	read := func(t voice.Tool) voice.Tool { return voice.NeedsResultNow(t) }
	return []voice.Tool{
		read(tool(c, "hotel_info", `Read the hotel's information on a topic (pets, smoking, pools, Wi-Fi,
parking, quiet hours, check-in and check-out, house rules,
accessibility, restaurants and bars, fitness, contact) and open that
section on screen. Answer only from what it returns.`, c.hotelInfo)),

		tool(c, "start_check_in", `Open check-in where it has got to. Then confirm the reservation details
with the guest before confirm_reservation.`, c.startCheckIn),
		tool(c, "confirm_reservation", `The guest said the reservation is theirs: confirm it on screen. Next they
tap Scan ID themselves.`, c.confirmReservation),
		read(tool(c, "set_room_preferences", `Set the arrival time and room preferences the guest said (only those).
Answers with the room they get and whether early check-in applies.`, c.setRoomPreferences)),
		tool(c, "set_early_check_in", `Take, or not, early check-in, as the guest said. Then they review and
press Complete check-in.`, c.setEarlyCheckIn),

		read(tool(c, "open_bill", `Open the folio and read every charge and the balance.`, c.openBill)),
		tool(c, "question_charge", `Open a question about one charge with the guest's reason; with send,
send it to the front desk (only once they agreed).`, c.questionCharge),
		read(tool(c, "late_checkout", `Read the late check-out options, or pick the one the guest chose (they
press Request).`, c.lateCheckout)),
		tool(c, "express_checkout", `Open the express check-out review (balance, card, receipt email). The
guest presses Check out now.`, c.expressCheckout),

		read(tool(c, "show_menu", `Open a menu (in-room dining or drinks) at a section, and read its items
with prices, options, diet and allergens; with search, only what fits.`, c.showMenu)),
		tool(c, "add_to_order", `Add an item the guest chose, with every choice they made, to the in-room
dining or drinks order (it is opened, set and added on screen). Ask first
for any required choice they have not made.`, c.addToOrder),
		tool(c, "remove_from_order", `Take an item off the order.`, c.removeFromOrder),
		read(tool(c, "review_order", `Open the order with its totals; set the tip and, for drinks, where it
goes, only as the guest said. The guest presses Place order.`, c.reviewOrder)),

		read(tool(c, "spa_treatments", `Open the spa menu (at a category) and read the treatments with lengths
and prices, the service charge and the cancellation policy.`, c.spaTreatments)),
		read(tool(c, "spa_times", `Open a treatment's booking sheet and read its free times for a day and a
therapist preference.`, c.spaTimes)),
		tool(c, "choose_spa_time", `Pick the free time (and therapist) the guest chose; they press Book.`, c.chooseSpaTime),

		read(tool(c, "find_activities", `Open activities (things to do, with the resort map) and read them with
times, places and prices.`, c.findActivities)),
		tool(c, "show_on_map", `Pin an activity or a place on the resort map.`, c.showOnMap),
		tool(c, "book_activity", `Set up an activity booking the guest chose (day, time, guests); they
press Book.`, c.bookActivity),

		read(tool(c, "meeting_rooms", `Open meeting rooms filtered by headcount and layout, and read which fit,
their rates and which blocks are free on a day.`, c.meetingRooms)),
		read(tool(c, "quote_meeting", `Fill a meeting room booking with everything the guest said and read the
estimate. They press Request booking.`, c.quoteMeeting)),

		read(tool(c, "visitors", `Open visitors and read who is waiting at the front desk.`, c.showVisitors)),
		tool(c, "open_visitor", `Open a waiting visitor's request (with where to meet, if the guest said);
the guest presses Approve or Decline.`, c.openVisitor),
		tool(c, "expect_visitor", `Fill the form for a visitor the guest is expecting; they press Add visitor.`, c.expectVisitor),
		tool(c, "front_desk_request", `Fill a front desk request (housekeeping, maintenance, wake-up call, car
from valet, a ride, lost and found); with send, send it (free requests
only, after the guest said yes).`, c.frontDeskRequest),
	}
}

// tool declares a tool that runs in a [call.step]. One here only looks things up, changes
// the stay and sends moves, so it holds the lock for no time worth counting.
func tool[A any](c *call, name, description string, run func(context.Context, A) (string, error)) voice.Tool {
	return voice.NewTool(name, description, func(ctx context.Context, s *voqalize.Session, args A) (result string, err error) {
		err = c.step(s, func() error {
			result, err = run(ctx, args)
			return err
		})
		return result, err
	})
}

// missed is the result of an action that could not be done. The model reads why only with
// its next turn, so the brain itself tells the guest at the end of this one.
func (c *call) missed(ctx context.Context, why, said string) (string, error) {
	turnOf(ctx).must = said
	return fmt.Sprintf("Not done: %s The guest has already been told: %s", why, kit.PyRepr(said)), nil
}

// lead goes with an action that leaves a step for the guest, which line tells them. It is
// said if the model says nothing, or names none of cover: the button, in small letters.
func (c *call) lead(ctx context.Context, line string, cover ...string) {
	kit.Landed(ctx, line)
	t := turnOf(ctx)
	t.next, t.cover = line, cover
}

// orEmpty is what an optional argument holds, and the zero value when it was left out.
func orEmpty[T any](p *T) (v T) {
	if p != nil {
		v = *p
	}
	return v
}

// InfoQuery is what hotel_info takes.
type InfoQuery struct {
	Topic string `json:"topic" jsonschema:"What they asked about, in a word or two: pets, smoking, pools, wifi, parking, quiet hours, check-in, check-out, house rules, accessibility, restaurants, fitness, contact."`
}
