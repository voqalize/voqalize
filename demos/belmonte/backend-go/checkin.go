package belmonte

import (
	"context"
	"fmt"
	"strings"

	"github.com/voqalize/voqalize-go/stage"

	"github.com/voqalize/voqalize/go/brainkit/kit"

	"github.com/voqalize/voqalize/demos/belmonte/backend-go/hotel"
	"github.com/voqalize/voqalize/demos/belmonte/backend-go/scene"
	"github.com/voqalize/voqalize/demos/belmonte/backend-go/spoken"
)

// notArriving is why there is no check-in to do, or "".
func (st *stay) notArriving() string {
	switch {
	case st.checkedOut:
		return "the guest has checked out"
	case st.checkedIn:
		return "the guest is already checked in, room " + st.roomNumber()
	}
	return ""
}

func (c *call) startCheckIn(ctx context.Context, _ struct{}) (string, error) {
	st, s, g := c.stay, c.stay.scenario, &hotel.Data.Guest
	if why := st.notArriving(); why != "" {
		// Known bug, kept as in Python: after check-out they are told that they are
		// checked in.
		if st.checkedIn {
			return c.missed(ctx, why+".", fmt.Sprintf("You're already checked in, room %s.", st.roomNumber()))
		}
		return c.missed(ctx, why+".", "You've already checked out.")
	}
	step := st.checkin.step(s.Now)
	if err := c.send(scene.CheckinOpen, arg("step", step)); err != nil {
		return "", err
	}
	kit.Landed(ctx, "Here's your check-in.", "Let's get you checked in.")
	return fmt.Sprintf("Check-in is open at the %s step. Reservation %s: %s, %s to %s, %d nights, %d adults, %s a night. "+
		"Steps: confirm the reservation, the guest scans their ID, arrival time and room preferences, "+
		"early check-in if they arrive before 4:00 PM, then they press Complete check-in.",
		step, g.Reservation, g.RoomType, s.Arrive.Short(), s.Depart.Short(), s.Nights(), g.Adults, hotel.Money(g.Rate)), nil
}

func (c *call) confirmReservation(ctx context.Context, _ struct{}) (string, error) {
	if why := c.stay.notArriving(); why != "" {
		if c.stay.checkedIn { // the bug of startCheckIn
			return c.missed(ctx, why+".", "You're already checked in.")
		}
		return c.missed(ctx, why+".", "You've already checked out.")
	}
	c.stay.checkin.confirmed = true
	if err := c.send(scene.Confirm); err != nil {
		return "", err
	}
	c.lead(ctx, "Thank you. Next, tap Scan ID on screen and hold up your driver's license or passport.", "scan id")
	return "Confirmed. Next the guest taps Scan ID on screen themselves; you never see the ID.", nil
}

// RoomPrefs is what set_room_preferences takes.
type RoomPrefs struct {
	Arrival *string `json:"arrival" default:"null" jsonschema:"When they arrive: 'now', or a time as said ('5 pm')."`
	Floor   *string `json:"floor" default:"null" jsonschema:"high, low or any."`
	Bed     *string `json:"bed" default:"null" jsonschema:"king or queens (two queen beds)."`
	Quiet   *bool   `json:"quiet" default:"null" jsonschema:"True when they want a quiet room."`
}

func (c *call) setRoomPreferences(_ context.Context, r RoomPrefs) (string, error) {
	if why := c.stay.notArriving(); why != "" {
		return "Not done: " + why + ".", nil
	}
	in, now := &c.stay.checkin, c.stay.scenario.Now
	if !in.idVerified {
		return "Not done: the guest has not scanned their ID yet. Ask them to tap Scan ID on screen first.", nil
	}
	var args stage.ToolArgs
	if said := orEmpty(r.Arrival); said != "" {
		arrival, ok := arrivalOption(said, now)
		if !ok {
			return fmt.Sprintf("Not done: '%s' is not a time. Arrival options: now, 3:00 PM, 4:00 PM, 5:00 to 7:00 PM, after 7:00 PM.", said), nil
		}
		in.arrival = &arrival
		args = append(args, arg("arrival", arrival.String()))
		if !in.earlyOffered(now) {
			in.early = nil
		}
	}
	if floor := floors.find(fold(orEmpty(r.Floor))); floor != "" {
		in.floor = floor
		args = append(args, arg("floor", floor))
	}
	if said := kit.Lower(orEmpty(r.Bed)); said != "" {
		in.bed = "king"
		if anyIn(said, "queen", "two") {
			in.bed = "queens"
		}
		args = append(args, arg("bed", in.bed))
	}
	if r.Quiet != nil {
		in.quiet = *r.Quiet
		args = append(args, arg("quiet", yesNo(in.quiet)))
	}
	if args == nil {
		return "Nothing to set: ask for their arrival time and preferences.", nil
	}
	if err := c.send(scene.Prefs, args...); err != nil {
		return "", err
	}
	return in.outcome(now), nil
}

// outcome is what the preferences get them, and what comes next.
func (c *checkin) outcome(now hotel.Time) string {
	room, early := c.assigned(), &hotel.Data.Checkin.Early
	out := fmt.Sprintf("Set. That gets room %s, floor %d (%s).", room.Number, room.Floor, room.Note)
	if c.arrival == nil {
		return out + " Still needed: their arrival time."
	}
	if !c.earlyOffered(now) {
		return out + " No early check-in needed. Next they review and press Complete check-in."
	}
	ready := "now"
	if room.Ready != hotel.Now {
		ready = "by " + room.Ready.Clock()
	}
	out += fmt.Sprintf(" They arrive before %s, so early check-in applies: the room is ready %s", early.Before.Clock(), ready)
	if !room.ReadyBy(*c.arrival, now) {
		return out + ", which is not in time; early check-in is not possible, standard check-in is 4:00 PM."
	}
	return out + fmt.Sprintf(", and early check-in is %s. Ask if they want it.", hotel.Money(early.Fee))
}

// arrivalOption is the one of the app's arrival times that holds what they said. The last
// is for after seven.
func arrivalOption(said string, now hotel.Time) (option hotel.Time, ok bool) {
	if anyIn(kit.Lower(kit.Strip(said)), "now", "here", "arrived", "lobby", "right away") {
		return hotel.Now, true
	}
	t, ok := spoken.TimeFrom(said, now)
	switch {
	case !ok:
		return 0, false
	case t <= now+10:
		return hotel.Now, true
	case t <= 15*60:
		return 15 * 60, true
	case t <= 16*60:
		return 16 * 60, true
	case t <= 19*60:
		return 17 * 60, true
	}
	return 19 * 60, true
}

// EarlyChoice is what set_early_check_in takes.
type EarlyChoice struct {
	Want bool `json:"want" jsonschema:"True to take the room on arrival for the early check-in fee."`
}

func (c *call) setEarlyCheckIn(ctx context.Context, r EarlyChoice) (string, error) {
	in, now := &c.stay.checkin, c.stay.scenario.Now
	if !in.earlyOffered(now) {
		return c.missed(ctx, "early check-in only applies when arriving before 4:00 PM.",
			"Early check-in doesn't apply to your arrival time, so there's no fee. You can review and press Complete check-in.")
	}
	if room := in.assigned(); r.Want && !room.ReadyBy(*in.arrival, now) {
		return c.missed(ctx, "the room is not ready by their arrival.",
			fmt.Sprintf("I'm sorry, your room won't be ready until %s, so early check-in isn't possible.", room.Ready.Clock()))
	}
	in.early = &r.Want
	if err := c.send(scene.Early, arg("want", yesNo(r.Want))); err != nil {
		return "", err
	}
	c.lead(ctx, "Have a look at the summary and press Complete check-in when you're ready.", "complete check-in")
	what := "declined"
	if r.Want {
		what = "added, " + hotel.Money(hotel.Data.Checkin.Early.Fee)
	}
	return "Early check-in " + what + ". The review is on screen; the guest presses Complete check-in.", nil
}

func (c *call) hotelInfo(_ context.Context, r InfoQuery) (string, error) {
	section := topicOf(r.Topic)
	if section == nil {
		titles := hotel.Names(hotel.Data.Info, func(s hotel.Section) string { return s.Title })
		return fmt.Sprintf("No section on '%s'. Sections: %s.", r.Topic, strings.Join(titles, ", ")), nil
	}
	if err := c.send(scene.InfoOpen, arg("topic", section.ID)); err != nil {
		return "", err
	}
	return section.Title + " (open on screen): " + strings.Join(section.Facts, " "), nil
}
