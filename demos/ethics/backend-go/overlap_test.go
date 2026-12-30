package ethics

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/voice"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
)

// toolOf is one of the brain's tools as the model calls it, with its arguments as JSON.
func toolOf(ctx context.Context, b *brain, s *voqalize.Session, name string) func(args string) func() {
	tools := b.Tools()
	fn := tools[slices.IndexFunc(tools, func(tool voice.Tool) bool { return tool.Name == name })].Fn
	return func(args string) func() {
		return func() { _, _ = fn(ctx, s, json.RawMessage(args)) }
	}
}

// Turns that overlap add to one text. The page puts the pieces together in the order it is
// sent them, and must end with the text the brain has.
func TestATextGrowsInOrder(t *testing.T) {
	c, b := demotest.AtOnce(t, demo, func(ctx context.Context, b *brain, s *voqalize.Session) (work []func()) {
		b.report.track = Ethics
		b.report.answers.drop("description")
		write := toolOf(ctx, b, s, "write")
		for i := range 20 {
			work = append(work, write(fmt.Sprintf(`{"field": "description", "text": "piece-%02d", "mode": "append"}`, i)))
		}
		return work
	})
	for range 60 { // the wrong order is rare
		var page []string
		for _, s := range c.Says("Go.").Shown {
			page = append(page, s.Payload["args"].(map[string]any)["text"].(string))
		}
		if got := strings.Join(page, " "); len(page) != 20 || got != b.report.answers.text("description") {
			t.Fatalf("the page has %q, and the brain %q", got, b.report.answers.text("description"))
		}
	}
}

// A matter goes to its team once, however many turns close it.
func TestAMatterIsNotedOnce(t *testing.T) {
	c, _ := demotest.AtOnce(t, demo, func(ctx context.Context, b *brain, s *voqalize.Session) []func() {
		b.report.track = Service
		return slices.Repeat([]func(){toolOf(ctx, b, s, "close_noted")(`{"summary": "Late."}`)}, 8)
	})
	if got := moves(c.Says("Go.").Shown); !slices.Equal(got, []string{"intake.noted"}) {
		t.Errorf("the page was sent %v", got)
	}
}

// Of switches made at once, in tools that do not wait and turns that do, the last holds
// for the page, the voice and the brain alike.
func TestSwitchesAtOnceLeaveOneLanguage(t *testing.T) {
	c, b := demotest.AtOnce(t, demo, func(ctx context.Context, b *brain, s *voqalize.Session) (work []func()) {
		for range 5 {
			for _, l := range []string{"en", "hi"} {
				work = append(work,
					func() { _ = b.speak(ctx, s, l, s.Configure) },
					func() { _ = b.speak(ctx, s, l, soon(s)) },
					func() { b.language() }) // the voice asks at any time
			}
		}
		return work
	})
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

// The caller's changes on the page come beside a turn that reads and writes the same
// report, and whose cues look at its steps. The race detector is the judge.
func TestThePageBesideATurn(t *testing.T) {
	fill := demotest.Calls("add_person", map[string]any{"kind": "witness", "role": "guard"})
	fill.Text = "{show: when} One moment. {show: people} And who saw it?"
	c := inReview.Dial(t, fill, demotest.Reply("{show: where} Where?"))
	for _, text := range []string{"The guard.", "In Pune."} {
		c.Begin(text)
		for i := range 20 {
			changes(c, "person.changed", map[string]any{"count": i % 3, "label": "?"})
			changes(c, "intake.changed", map[string]any{"field": "description", "value": fmt.Sprint(i), "label": "?"})
			changes(c, "intake.opened", map[string]any{"track": []string{"ethics", "danger"}[i%2]})
		}
		c.Settle()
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

// The caller submits while the brain says another line it owed. The new line sets a short
// quiet, and the usual one that follows the first must not take its place.
func TestALineOwedDuringALineKeepsItsQuiet(t *testing.T) {
	for _, asks := range []bool{false, true} {
		c := demotest.Inside(demo, func(b *brain) voqalize.Brain {
			b.owed = func() string { return "One." }
			return idler{b, asks}
		}).Dial(t)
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
