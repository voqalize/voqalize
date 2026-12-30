package payrollsite

import (
	"context"
	"encoding/json"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/voice"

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

// toolOf is one of the brain's tools, as the model calls it.
func toolOf(t *testing.T, b *brain, name string) func(context.Context, *voqalize.Session, json.RawMessage) (any, error) {
	tools := b.Tools()
	i := slices.IndexFunc(tools, func(tool voice.Tool) bool { return tool.Name == name })
	if i < 0 {
		t.Fatalf("no tool %s", name)
	}
	return tools[i].Fn
}

// Turns that overlap fill the card at once. The page keeps the last list it is sent, so
// each has to hold what the one before had, and the last is what the brain believes.
func TestTheCardFillsInOrder(t *testing.T) {
	var b *brain
	c := dial(t, inside(demo, func(made *brain) voqalize.Brain {
		b = made
		return rushed{b, func(ctx context.Context, s *voqalize.Session) {
			b.lead.states = nil
			fill := toolOf(t, b, "update_lead")
			var updates sync.WaitGroup
			for _, state := range site.Lead.States {
				updates.Go(func() { _, _ = fill(ctx, s, json.RawMessage(`{"states": ["`+state+`"]}`)) })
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
					switches.Go(func() { b.language() }) // the voice asks at any time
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
			confirm := toolOf(t, b, "confirm_booking")
			var turns sync.WaitGroup
			for range 8 {
				turns.Go(func() { _, _ = confirm(ctx, s, json.RawMessage(`{"visitor_said_yes": true}`)) })
			}
			turns.Wait()
		}}
	}))
	if got := moves(c.Says("Yes.").Shown); !slices.Equal(got, []string{"booking.confirm"}) {
		t.Errorf("the page was sent %v", got)
	}
}

// A slot held by a turn that began after the yes was said is not what the yes was for.
func TestAYesIsNotForALaterHold(t *testing.T) {
	c := dial(t, inside(onCalendar, func(b *brain) voqalize.Brain {
		picked, _ := parseSlot("2026-12-10-1000-arjun")
		b.held = &hold{slot: picked, turn: 2}
		return b
	}), demotest.Reply("Shall I?"))
	if got := moves(c.Says("Yes.").Shown); got != nil {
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

// said is a Speaker that tells when a unit is over.
type said struct {
	voqalize.Speaker
	then func()
}

func (sp said) End() error {
	defer sp.then()
	return sp.Speaker.End()
}

// The page answers a booking while the brain says another line it owed. The new line sets a
// short quiet, and the usual one that follows the first must not take its place.
func TestALineOwedDuringALineKeepsItsQuiet(t *testing.T) {
	for _, asks := range []bool{false, true} {
		c := dial(t, inside(demo, func(b *brain) voqalize.Brain {
			b.owed = func() string { return "One." }
			return idler{b, asks}
		}))
		got := c.Idle(1)
		want := idleQuiet
		if asks {
			want = sayQuiet
		}
		if n := len(got.Configured); n != 1 || *got.Configured[0].Idle.Timeout != want {
			t.Errorf("asked during the line: %v; the quiet is %+v, want %v", asks, got.Configured, want)
		}
	}
}

type idler struct {
	*brain
	asks bool
}

func (b idler) OnUserIdle(ctx context.Context, s *voqalize.Session, idle voqalize.UserIdle, out voqalize.Speaker) error {
	return b.brain.OnUserIdle(ctx, s, idle, said{out, func() {
		if b.asks {
			_ = b.step(s, func() error { return b.owe(ctx, s, func() string { return "Two." }) })
		}
	}})
}

// A change of language that Voqalize does not take fails the hook, as in Python: the call
// believes it is in the new language, no line and no note say so, and a yes in the same
// words books nothing.
func TestALanguageThatIsNotTaken(t *testing.T) {
	c := dial(t, inside(onCalendar, func(b *brain) voqalize.Brain {
		return rushed{b, func(ctx context.Context, s *voqalize.Session) {
			ctx, cancel := context.WithCancel(ctx)
			cancel() // Configure fails, as it does for a refusal
			picked, _ := parseSlot("2026-12-10-1000-arjun")
			b.held = &hold{slot: picked}
			for name, hook := range map[string]func() error{
				"the toggle": func() error { return b.toggled(ctx, s, "hi") },
				"a turn": func() error {
					return b.OnUserMessage(ctx, s, voqalize.UserMessage{Text: "हाँ"}, nil)
				},
			} {
				b.lang = "en"
				if err := hook(); err == nil {
					t.Errorf("%s: no error", name)
				}
				if b.lang != "hi" || b.owed != nil || b.held == nil || len(b.flights) > 0 {
					t.Errorf("%s leaves %s, a line owed: %v, held: %v", name, b.lang, b.owed != nil, b.held)
				}
			}
		}}
	}))
	if got := moves(c.Says("Go.").Shown); got != nil {
		t.Errorf("the page was sent %v", got)
	}
}

// quiet is a Speaker that nobody listens to.
type quiet struct{}

func (quiet) Start() (int64, error) { return 1, nil }
func (quiet) Chunk(string) error    { return nil }
func (quiet) End() error            { return nil }

// A yes is for what was held when it was said. An earlier turn's tool may hold a slot just
// after, and another turn be counted, before the yes is answered.
func TestAYesDoesNotBookWhatIsHeldAfterIt(t *testing.T) {
	c := dial(t, inside(onCalendar, func(b *brain) voqalize.Brain {
		return rushed{b, func(ctx context.Context, s *voqalize.Session) {
			cut, cancel := context.WithCancel(ctx)
			cancel() // no turn asks the model
			picked, _ := parseSlot("2026-12-10-1000-arjun")
			says := func(text string) func() {
				return func() { _ = b.OnUserMessage(cut, s, voqalize.UserMessage{Text: text}, quiet{}) }
			}
			for range 20 {
				b.turns, b.heard, b.held, b.flights = 1, nil, nil, map[string]*hold{}
				var all sync.WaitGroup
				_ = b.step(s, func() error {
					// They wait for the step in this order.
					for _, do := range []func(){
						says("yes"),
						func() {
							_ = b.step(s, func() error { b.held = &hold{slot: picked, turn: b.turns}; return nil })
						},
						says("hmm"),
					} {
						all.Go(do)
						time.Sleep(2 * time.Millisecond)
					}
					return nil
				})
				// One more, and they are let in in that order: see demotest.Contend.
				_ = b.step(s, func() error { time.Sleep(2 * time.Millisecond); return nil })
				all.Wait()
				for _, booked := range b.flights {
					if b.heard[0] == "yes" && booked.turn == 2 {
						t.Error("a yes booked a slot that was held after it")
						return
					}
				}
			}
		}}
	}))
	c.Says("Go.")
}
