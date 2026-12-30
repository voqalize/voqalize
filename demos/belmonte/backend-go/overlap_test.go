package belmonte

import (
	"context"
	"encoding/json"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/voqalize/voqalize-go"

	"github.com/voqalize/voqalize/go/brainkit/demotest"

	"github.com/voqalize/voqalize/demos/belmonte/backend-go/hotel"
)

// rushed is a brain whose turn does many things at once, as turns that overlap may.
type rushed struct {
	*brain
	turn func(context.Context, *voqalize.Session)
}

func (r rushed) OnUserMessage(ctx context.Context, s *voqalize.Session, _ voqalize.UserMessage, _ voqalize.Speaker) error {
	r.turn(ctx, s)
	return nil
}

// Turns that overlap add to one order at once. The app gets the first, and the Stage keeps
// the last for when the first is made. So that has to be the last line of the order too:
// between the line and its move no other turn may come.
func TestTheOrderFillsInOrder(t *testing.T) {
	menu := hotel.MenuOf(hotel.Bar)
	var mixed []string // drinks that need no choice
	for _, i := range menu.Items() {
		if _, problems := i.Choose(nil); problems == nil {
			mixed = append(mixed, i.ID)
		}
	}
	if len(mixed) < 5 {
		t.Fatalf("only %v can be ordered as they are", mixed)
	}
	var b *brain
	c := inside(here, func(made *brain) voqalize.Brain {
		b = made
		return rushed{b, func(ctx context.Context, s *voqalize.Session) {
			b.stage = b.newStage(time.Now)
			b.stay.carts = map[hotel.Outlet][]hotel.Line{}
			add := toolOf(t, b.call, "add_to_order")
			var turns sync.WaitGroup
			for _, id := range mixed {
				turns.Go(func() { _, _ = add(ctx, s, json.RawMessage(`{"outlet": "bar", "item": "`+id+`"}`)) })
			}
			turns.Wait()
		}}
	}).Dial(t)
	item := func(s demotest.Command) any { return s.Payload["args"].(map[string]any)["item_id"] }
	for range 200 { // the wrong order is rare
		first := c.Says("All of them.").Shown
		answer(c, "c1")
		last := c.Settle().Shown
		cart := b.stay.carts[hotel.Bar]
		if len(first) != 1 || len(last) != 1 || len(cart) != len(mixed) {
			t.Fatalf("%d and %d moves for %d lines", len(first), len(last), len(cart))
		}
		if item(first[0]) != cart[0].Item.ID || item(last[0]) != cart[len(cart)-1].Item.ID {
			t.Fatalf("the app was sent %v and %v, and the order is %v", item(first[0]), item(last[0]), cart)
		}
	}
}

// One item that several turns take off goes once.
func TestAnItemIsTakenOffOnce(t *testing.T) {
	c := inside(here, func(b *brain) voqalize.Brain {
		return rushed{b, func(ctx context.Context, s *voqalize.Session) {
			b.stay.carts[hotel.Bar] = []hotel.Line{{Item: hotel.MenuOf(hotel.Bar).Item("bay-mule"), Qty: 1}}
			remove := toolOf(t, b.call, "remove_from_order")
			var turns sync.WaitGroup
			for range 8 {
				turns.Go(func() { _, _ = remove(ctx, s, json.RawMessage(`{"outlet": "bar", "item": "bay-mule"}`)) })
			}
			turns.Wait()
		}}
	}).Dial(t)
	if got := moves(c.Says("Take it off.").Shown); !slices.Equal(got, []string{"cart.remove"}) {
		t.Errorf("the app was sent %v", got)
	}
}

// The guest's own changes come beside a turn that reads and writes the same stay. The race
// detector is the judge.
func TestTheAppBesideATurn(t *testing.T) {
	c := here.Dial(t, demotest.Calls("add_to_order", map[string]any{"outlet": "bar", "item": "bay-mule"}), demotest.Reply("Noted."))
	c.Begin("A bay mule.")
	for i := range 20 {
		guest(c, "cart.changed", map[string]any{"outlet": "bar", "id": "bay-mule", "qty": i, "label": "changed"})
		guest(c, "stay.page", map[string]any{"page": []string{"bar", "spa"}[i%2]})
		guest(c, "stay.scenario", map[string]any{"scenario": []string{"arrival", "departure"}[i%2]})
	}
	c.Settle()
	c.Says("And?")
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
	presses bool
}

func (b idler) OnUserIdle(ctx context.Context, s *voqalize.Session, idle voqalize.UserIdle, out voqalize.Speaker) error {
	return b.brain.OnUserIdle(ctx, s, idle, said{out, func() {
		if b.presses {
			_ = b.step(s, func() error { return b.owe(ctx, s, "Two.") })
		}
	}})
}

// The guest presses a button while the brain says a line that it owed. The new line sets a
// short quiet, and the usual one that follows the first must not take its place.
func TestALineOwedDuringALineKeepsItsQuiet(t *testing.T) {
	for _, presses := range []bool{false, true} {
		c := inside(here, func(b *brain) voqalize.Brain {
			b.owed = "One."
			return idler{b, presses}
		}).Dial(t)
		got := c.Idle(1)
		want := idleQuiet
		if presses {
			want = sayQuiet
		}
		if n := len(got.Configured); n != 1 || *got.Configured[0].Idle.Timeout != want {
			t.Errorf("a press during the line: %v; the quiet is %+v, want %v", presses, got.Configured, want)
		}
	}
}
