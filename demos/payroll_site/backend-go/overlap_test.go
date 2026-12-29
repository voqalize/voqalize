package payrollsite

import (
	"context"
	"slices"
	"sync"
	"testing"

	"github.com/voqalize/voqalize-go"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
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

// Turns that overlap fill the card at once. The page keeps the last list it is sent, so
// each has to hold what the one before had, and the last is what the brain believes.
func TestTheCardFillsInOrder(t *testing.T) {
	var b *brain
	c := dial(t, inside(demo, func(made *brain) voqalize.Brain {
		b = made
		return rushed{b, func(ctx context.Context, s *voqalize.Session) {
			b.lead.states = nil
			fill := oneStep(b.call, b.updateLead)
			var updates sync.WaitGroup
			for _, state := range site.Lead.States {
				updates.Go(func() { _, _ = fill(ctx, s, LeadUpdate{States: &[]string{state}}) })
			}
			updates.Wait()
		}}
	}))
	for range 60 { // the wrong order is rare
		shown := c.Says("Everywhere.").Shown
		if len(shown) != len(site.Lead.States) {
			t.Fatalf("%d fills, want %d", len(shown), len(site.Lead.States))
		}
		for i, s := range shown {
			if items := s.Payload["args"].(map[string]any)["items"].([]any); len(items) != i+1 {
				t.Fatalf("fill %d has %d states", i+1, len(items))
			}
		}
	}
}

// Of switches made at once, in tools that do not wait and turns that do, the last holds
// for the page, the voice and the brain alike.
func TestSwitchesAtOnceLeaveOneLanguage(t *testing.T) {
	var b *brain
	c := dial(t, inside(demo, func(made *brain) voqalize.Brain {
		b = made
		return rushed{b, func(ctx context.Context, s *voqalize.Session) {
			var switches sync.WaitGroup
			for range 5 {
				for _, l := range []string{"en", "hi"} {
					switches.Go(func() { _ = b.speak(ctx, s, l, s.Configure) })
					switches.Go(func() { _ = b.speak(ctx, s, l, soon(s)) })
				}
			}
			switches.Wait()
		}}
	}))
	for range 60 {
		got := c.Says("Go.")
		if len(got.Configured) != 20 {
			t.Fatalf("%d switches, want 20", len(got.Configured))
		}
		believed := b.language()
		if voice := *got.Configured[19].TTS.Language; voice != believed {
			t.Fatalf("the voice speaks %s, and the brain believes %s", voice, believed)
		}
		if i := len(got.Shown); i > 0 && got.Shown[i-1].Payload["language"] != believed {
			t.Fatalf("the toggle shows %v, and the brain believes %s", got.Shown[i-1].Payload, believed)
		}
	}
}

// One yes books once, however many turns hear it.
func TestAHeldSlotIsConfirmedOnce(t *testing.T) {
	c := dial(t, inside(onCalendar, func(b *brain) voqalize.Brain {
		return rushed{b, func(ctx context.Context, s *voqalize.Session) {
			picked, _ := parseSlot("2026-12-10-1000-arjun")
			b.held, b.turns = &hold{slot: picked}, 1
			confirm := oneStep(b.call, b.confirmBooking)
			var turns sync.WaitGroup
			for range 8 {
				turns.Go(func() { _, _ = confirm(ctx, s, ConfirmRequest{VisitorSaidYes: true}) })
			}
			turns.Wait()
		}}
	}))
	if got := moves(c.Says("Yes.").Shown); !slices.Equal(got, []string{"booking.confirm"}) {
		t.Errorf("the page was sent %v", got)
	}
}

// The visitor's changes on the page come beside a turn that reads and writes the same
// card. The race detector is the judge.
func TestThePageBesideATurn(t *testing.T) {
	c := dial(t, demo, demotest.Calls("update_lead", map[string]any{"pains": []any{"leave"}}), demotest.Reply("Noted."))
	c.Begin("Leave is what hurts.")
	for i := range 20 {
		pageSays(c, "stage_event", map[string]any{"name": "lead.changed", "by": "visitor", "data": map[string]any{"headcount": i, "field": "headcount"}})
		pageSays(c, "stage_event", map[string]any{"name": "screen.viewed", "by": "visitor", "data": map[string]any{"path": []string{"/", "/pricing"}[i%2], "title": "?"}})
	}
	c.Settle()
}
