package holidays

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/voqalize/voqalize-go"

	"github.com/voqalize/voqalize/go/brainkit/demotest"

	"github.com/voqalize/voqalize/demos/holidays/backend-go/trip"
)

// Turns that overlap pick one hotel each at once. The page gets the first, and the Stage
// keeps the last for when the first is made. So that has to be the hotel in the trip too:
// between the pick and its move no other turn may come.
func TestThePageAndTheTripHaveOneHotel(t *testing.T) {
	ubud := trip.DestinationOf("bali").Cities[0]
	c, b := demotest.AtOnce(t, flown, func(ctx context.Context, b *brain, s *voqalize.Session) (turns []func()) {
		b.stage = b.newStage(time.Now)
		b.trip.Stays = nil
		b.trip.Split = []int{6, 0} // no other city's hotels open after the pick
		b.trip.Activities = []trip.Plan{{Day: 2, Activity: ubud.Activities[0]}}
		choose := toolOf(t, b.call, "choose_hotel")
		for _, h := range ubud.Hotels {
			for _, r := range h.Rooms {
				turns = append(turns, func() { _, _ = choose(ctx, s, json.RawMessage(`{"hotel": "`+h.Name+`", "room": "`+r.Name+`"}`)) })
			}
		}
		return turns
	})
	for range 200 { // the wrong order is rare
		first := c.Says("All of them.").Shown
		answer(c, "c1")
		last := c.Settle().Shown
		if len(first) != 1 || len(last) != 1 || len(b.trip.Stays) != 1 {
			t.Fatalf("%d and %d moves for %d hotels", len(first), len(last), len(b.trip.Stays))
		}
		shown, stay := last[0].Payload["args"].(map[string]any), b.trip.Stays[0]
		if shown["hotel_id"] != stay.Hotel.ID || shown["room_id"] != stay.Room.ID {
			t.Fatalf("the page shows %v, and the trip has %s, %s", shown, stay.Hotel.ID, stay.Room.ID)
		}
	}
}

// One activity that several turns add at once is added once.
func TestAnActivityIsAddedOnce(t *testing.T) {
	c, b := demotest.AtOnce(t, flown, func(ctx context.Context, b *brain, s *voqalize.Session) (turns []func()) {
		b.stage = b.newStage(time.Now)
		b.trip.Activities = nil
		add := toolOf(t, b.call, "add_activity")
		for range 8 {
			turns = append(turns, func() { _, _ = add(ctx, s, json.RawMessage(`{"activity": "Mount Batur sunrise trek", "day": 2}`)) })
		}
		return turns
	})
	for range 50 {
		c.Says("The trek.")
		if n := len(b.trip.Activities); n != 1 {
			t.Fatalf("the trek is in the trip %d times", n)
		}
	}
}

// The visitor's own changes come beside a turn that reads and writes the same trip. The
// race detector is the judge.
func TestThePageBesideATurn(t *testing.T) {
	c := flown.Dial(t, demotest.Calls("build_package", nil), demotest.Reply("Here it is."), demotest.Reply("Yes."))
	c.Begin("Build it.")
	for i := range 20 {
		byHand(c, "trip.brief_changed", map[string]any{"field": "nights", "value": fmt.Sprint(4 + i%5)})
		byHand(c, "trip.hotel_picked", map[string]any{"city": "ubud", "hotel_id": "sayan-ridge", "room_id": "river-villa"})
		byHand(c, "trip.page_changed", map[string]any{"page": []string{"plan", "checkout"}[i%2]})
	}
	c.Settle()
	c.Says("And?")
}

// The page breaks the trip after the turn has begun and before its tool runs: the tool
// fails, and the call goes on.
func TestATripBrokenDuringATurn(t *testing.T) {
	c, b := demotest.AtOnce(t, flown, func(ctx context.Context, b *brain, s *voqalize.Session) (turns []func()) {
		b.trip.Book(trip.Stay{Hotel: trip.HotelOf("sayan-ridge")})
		for _, tool := range b.tools() {
			turns = append(turns, func() {
				if _, err := tool.Fn(ctx, s, json.RawMessage(`{"city": "Ubud", "nights": 3, "hotel": "x", "choice": "1", "activity": "x"}`)); err == nil {
					t.Errorf("%s answers for a trip with no such room", tool.Name)
				}
			})
		}
		return turns
	})
	c.Says("Go.")
	if b.trip.Check() == nil {
		t.Error("the trip is whole again")
	}
}

// said is a Speaker that tells when a unit is over.
type said struct {
	voqalize.Speaker
	then func()
}

func (sp said) End() error {
	defer sp.then()
	return sp.Speaker.End()
}

type idler struct {
	*brain
	picks bool
}

func (b idler) OnUserIdle(ctx context.Context, s *voqalize.Session, idle voqalize.UserIdle, out voqalize.Speaker) error {
	return b.brain.OnUserIdle(ctx, s, idle, said{out, func() {
		if b.picks {
			_ = b.step(s, func() error { return b.saySoon(ctx, s, "Two.") })
		}
	}})
}

// The visitor picks something while the brain says a line that it owed. The new line sets a
// short quiet, and the usual one that follows the first must not take its place.
func TestALineOwedDuringALineKeepsItsQuiet(t *testing.T) {
	for _, picks := range []bool{false, true} {
		c := demotest.Inside(briefed, func(b *brain) voqalize.Brain {
			b.owed = "One."
			return idler{b, picks}
		}).Dial(t)
		got := c.Idle(1)
		want := idleQuiet
		if picks {
			want = sayQuiet
		}
		if n := len(got.Configured); n != 1 || *got.Configured[0].Idle.Timeout != want {
			t.Errorf("a pick during the line: %v; the quiet is %+v, want %v", picks, got.Configured, want)
		}
	}
}

// A visitor who talks over the line that the brain owed is heard, and the quiet after it is
// the usual one.
func TestTalkingOverAnOwedLine(t *testing.T) {
	c := briefed.Dial(t, demotest.Reply("Sure."))
	byHand(c, "trip.flight_picked", map[string]any{"flight_id": "DEL-bali-2", "label": "that one"})
	c.Settle()
	c.BeginIdle(1)
	c.Hears("is in.")
	c.Interrupt("Lovely,")
	if got := c.Settle(); len(got.Configured) != 1 || *got.Configured[0].Idle.Timeout != idleQuiet {
		t.Errorf("the quiet is %+v", got.Configured)
	}
	if got := c.Says("Wait."); !slices.Equal(got.Spoken, []string{"Sure."}) {
		t.Errorf("the next turn said %q", got.Spoken)
	}
}
