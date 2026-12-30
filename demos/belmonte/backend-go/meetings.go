package belmonte

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/voqalize/voqalize-go/stage"

	"github.com/voqalize/voqalize/go/brainkit/kit"

	"github.com/voqalize/voqalize/demos/belmonte/backend-go/hotel"
	"github.com/voqalize/voqalize/demos/belmonte/backend-go/scene"
	"github.com/voqalize/voqalize/demos/belmonte/backend-go/spoken"
)

// MeetingQuery is what meeting_rooms takes.
type MeetingQuery struct {
	Headcount *int    `json:"headcount" default:"null"`
	Layout    *string `json:"layout" default:"null" jsonschema:"boardroom, u-shape, classroom, theatre or banquet."`
	Date      *string `json:"date" default:"null" jsonschema:"The day as said."`
}

func (c *call) meetingRooms(_ context.Context, r MeetingQuery) (string, error) {
	m, headcount, layout := &hotel.Data.Meetings, orEmpty(r.Headcount), layoutOf(orEmpty(r.Layout))
	var day hotel.Date
	if said := orEmpty(r.Date); said != "" {
		day, _ = spoken.Date(said, c.stay.scenario.Today)
	}
	var args stage.ToolArgs
	if headcount != 0 {
		args = append(args, arg("headcount", headcount))
	}
	if layout != "" {
		args = append(args, arg("layout", string(layout)))
	}
	if day != "" {
		if !slices.Contains(m.Dates, day) {
			return "Meeting rooms can be booked on " + meetingDates() + ".", nil
		}
		args = append(args, arg("date", string(day)))
	}
	if err := c.send(scene.Filter, args...); err != nil {
		return "", err
	}
	rooms := hotel.RoomsFor(headcount, layout)
	if rooms == nil {
		return "No room fits that headcount and layout. Largest: the Grand Halcyon Ballroom, 300 theatre, 180 classroom, 220 banquet.", nil
	}
	rows := hotel.Names(rooms, func(r *hotel.MeetingRoom) string { return meetingRoomWords(r, day) })
	return "Rooms that fit: " + strings.Join(rows, "; ") + ". " + m.Policy, nil
}

func meetingDates() string {
	return strings.Join(hotel.Names(hotel.Data.Meetings.Dates, hotel.Date.Short), ", ")
}

// meetingRoomWords is a room as the model reads it, with the blocks that are free on a day
// unless that is "".
func meetingRoomWords(r *hotel.MeetingRoom, day hotel.Date) string {
	m := &hotel.Data.Meetings
	seats := hotel.Names(r.Layouts, func(c hotel.Capacity) string { return fmt.Sprintf("%s %d", m.LayoutLabels[c.Layout], c.Seats) })
	out := fmt.Sprintf("%s (%s; %s an hour, %s half day, %s full day; %s)", r.Name, strings.Join(seats, ", "),
		hotel.Money(r.Rates.Hour), hotel.Money(r.Rates.Half), hotel.Money(r.Rates.Full), r.AV)
	if day == "" {
		return out
	}
	var free []string
	for _, b := range m.Blocks {
		if b.ID != hotel.ByTheHour && r.Free(day, hotel.Span{From: b.From, To: b.To}) {
			free = append(free, kit.Lower(b.Label))
		}
	}
	if free == nil {
		free = []string{"no half or full day blocks"}
	}
	return out + ": on " + day.Short() + " free for " + list(free, "or")
}

// MeetingBooking is what quote_meeting takes.
type MeetingBooking struct {
	Room      string   `json:"room"`
	Date      string   `json:"date" jsonschema:"The day as said."`
	Block     string   `json:"block" jsonschema:"morning, afternoon, full day, or hours."`
	Start     *string  `json:"start" default:"null" jsonschema:"Start time, for a booking by the hour."`
	Hours     *int     `json:"hours" default:"null" jsonschema:"Hours, for a booking by the hour."`
	Headcount int      `json:"headcount"`
	Layout    string   `json:"layout" jsonschema:"boardroom, u-shape, classroom, theatre or banquet."`
	Catering  []string `json:"catering" default_factory:"[]" jsonschema:"Any of: coffee break, continental breakfast, working lunch, afternoon snack."`
	AV        []string `json:"av" default_factory:"[]" jsonschema:"Any of: extra mics, recording, AV technician."`
}

func (c *call) quoteMeeting(_ context.Context, r MeetingBooking) (string, error) {
	m, room := &hotel.Data.Meetings, meetingRoomOf(r.Room)
	if room == nil {
		names := hotel.Names(m.Rooms, func(r hotel.MeetingRoom) string { return r.Name })
		return fmt.Sprintf("No room '%s'. Rooms: %s.", r.Room, strings.Join(names, ", ")), nil
	}
	layout := layoutOf(r.Layout)
	setup := kit.Lower(m.LayoutLabels[layout])
	switch seats := room.Seats(layout); {
	case seats == 0:
		labels := hotel.Names(room.Layouts, func(c hotel.Capacity) string { return m.LayoutLabels[c.Layout] })
		return fmt.Sprintf("%s sets up as %s.", room.Name, list(labels, "or")), nil
	case r.Headcount > seats:
		return fmt.Sprintf("%s seats %d %s; that is too small for %d.", room.Name, seats, setup, r.Headcount), nil
	}
	day, _ := spoken.Date(r.Date, c.stay.scenario.Today)
	if !slices.Contains(m.Dates, day) {
		return "Bookable dates: " + meetingDates() + ".", nil
	}
	block, hours := blockWords.find(fold(r.Block)), orEmpty(r.Hours)
	if block == "" {
		block = hotel.ByTheHour
	}
	var start *hotel.Time
	if t, ok := spoken.Time(orEmpty(r.Start)); ok {
		start = &t
	}
	span, ok := hotel.SpanOf(block, start, hours)
	if !ok {
		return "By the hour needs a start time and how many hours.", nil
	}
	if !room.Free(day, span) {
		// Known bug, kept as in Python: it says so also of the hours when all is closed.
		return fmt.Sprintf("%s is taken then on %s; ask for another time or room.", room.Name, day.Short()), nil
	}
	catering, av := cateringOf(r.Catering), avOf(r.AV)
	args := stage.ToolArgs{
		arg("room_id", room.ID),
		arg("date", string(day)),
		arg("block", block),
		arg("headcount", r.Headcount),
		arg("layout", string(layout)),
		arg("catering", catering),
		arg("av", av),
	}
	if block == hotel.ByTheHour {
		args = append(args, arg("start", start.String()), arg("hours", hours))
	}
	if err := c.send(scene.MeetingPick, args...); err != nil {
		return "", err
	}
	q := room.Quote(block, hours, r.Headcount, catering, av)
	parts := "room " + hotel.Money(q.Room)
	if q.Catering != 0 {
		parts += fmt.Sprintf("; catering %s plus %s service and %s tax", hotel.Money(q.Catering), hotel.Money(q.CateringService), hotel.Money(q.Tax))
	}
	if q.AV != 0 {
		parts += "; AV " + hotel.Money(q.AV)
	}
	return fmt.Sprintf("The booking is filled in: %s, %s, %s to %s, %d people, %s. Estimate %s (%s). The guest presses Request booking. %s",
		room.Name, day.Short(), span.From.Clock(), span.To.Clock(), r.Headcount, setup, hotel.Money(q.Total), parts, m.Policy), nil
}

// cateringOf and avOf are the ids of what they ask for, in the hotel's order. The app wants
// a list, also an empty one.
func cateringOf(said []string) []string {
	ids := []string{}
	for _, c := range hotel.Data.Meetings.Catering {
		if anySaid(said, firstWord(c.Name), c.ID) {
			ids = append(ids, c.ID)
		}
	}
	return ids
}

func avOf(said []string) []string {
	clue := map[string]string{"mics": "mic", "recording": "record", "tech": "tech"}
	ids := []string{}
	for _, a := range hotel.Data.Meetings.AV {
		if anySaid(said, clue[a.ID]) {
			ids = append(ids, a.ID)
		}
	}
	return ids
}

// anySaid says whether one of the words is in any of what they said.
func anySaid(said []string, words ...string) bool {
	return slices.ContainsFunc(said, func(s string) bool { return anyIn(fold(s), words...) })
}
