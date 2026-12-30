package insurance

import (
	"context"
	"fmt"
	"log/slog"
	"runtime"
	"strings"
	"testing"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
)

// toolOf is one of the brain's tools, as the model calls it.
func toolOf(t *testing.T, b *brain, name string) func(ctx context.Context, s *voqalize.Session, args string) {
	for _, tool := range b.Tools() {
		if tool.Name == name {
			return func(ctx context.Context, s *voqalize.Session, args string) { _, _ = tool.Fn(ctx, s, []byte(args)) }
		}
	}
	t.Fatalf("no tool %s", name)
	return nil
}

// Turns that overlap fill in the same field. The page keeps the last value it is sent, and
// the brain has to believe the same one.
func TestTheFormAndTheBrainAgree(t *testing.T) {
	names := strings.Fields("Asha Bina Chetan Deepa Esha Farhan")
	t.Setenv("PARITY_NOW", python.Now)
	c, b := demotest.AtOnce(t, onClaim, func(ctx context.Context, b *brain, s *voqalize.Session) (work []func()) {
		b.claim.start("health", "health-2026")
		fill := toolOf(t, b, "fill_claim")
		for _, name := range names {
			work = append(work, func() {
				fill(ctx, s, fmt.Sprintf(`{"answers": [{"field": "treating_doctor", "value": %q}]}`, name))
			})
		}
		return work
	})
	for range 60 { // the wrong order is rare
		shown := c.Says("The doctor.").Shown
		if len(shown) != len(names) {
			t.Fatalf("%d fills, want %d", len(shown), len(names))
		}
		last := shown[len(shown)-1].Payload["args"].(map[string]any)["value"]
		if believed := b.claim.values.get("treating_doctor"); last != believed {
			t.Fatalf("the page shows %v, and the brain believes %s", last, believed)
		}
	}
}

// Of switches made at once, in tools that do not wait, turns that do, and by the page's
// toggle, the last holds for the voice and the brain alike.
func TestSwitchesAtOnceLeaveOneLanguage(t *testing.T) {
	before := slog.Default()
	slog.SetDefault(slog.New(yielding{slog.DiscardHandler}))
	defer slog.SetDefault(before)
	c, b := demotest.AtOnce(t, demo, func(ctx context.Context, b *brain, s *voqalize.Session) (work []func()) {
		for range 4 {
			for _, lang := range languageCodes {
				work = append(work,
					func() { _, _ = b.speak(ctx, s, lang, s.Configure) },
					func() { _, _ = b.speak(ctx, s, lang, soon(s)) },
					func() {
						_ = b.OnRTVI(ctx, s, voqalize.RTVIMessage{Type: wire.RTVITypeUIEvent, Data: []byte(
							`{"event": "stage_event", "payload": {"name": "site.language_chosen", "by": "visitor", "data": {"language": "` + lang + `"}}}`)})
					})
			}
		}
		return work
	})
	voice := persona.DefaultLanguage
	for range 60 {
		for _, cfg := range c.Says("Go.").Configured {
			if cfg.TTS != nil {
				if voice = *cfg.TTS.Language; voice != *cfg.STT.Language {
					t.Fatalf("the voice speaks %s and the recogniser hears %s", voice, *cfg.STT.Language)
				}
			}
		}
		if voice != b.lang {
			t.Fatalf("the voice speaks %s, and the brain believes %s", voice, b.lang)
		}
	}
}

// yielding is a log that lets every other goroutine run at each line. A switch logs one
// between what the brain believes and what the voice is told, where another must not come.
type yielding struct{ slog.Handler }

func (yielding) Enabled(context.Context, slog.Level) bool { return true }

func (yielding) Handle(context.Context, slog.Record) error {
	for range 100 {
		runtime.Gosched()
	}
	return nil
}

// The customer's changes on the page come beside a turn that reads and writes the same
// form. The race detector is the judge.
func TestThePageBesideATurn(t *testing.T) {
	c := dial(t, onClaim, started, demotest.Reply("Who is it?"), fills("patient_member", "aarav"), demotest.Reply("Noted."))
	c.Says("A health claim.")
	c.Begin("Aarav.")
	for i := range 20 {
		changed(c, "claim.changed", map[string]any{"claim_type": "health", "field": "ailment", "filled": []any{"ailment", "claim_mode"}[:i%3]})
		changed(c, "claim.document_uploaded", map[string]any{"field": "id_proof", "documents": []any{"id_proof"}[:i%2]})
		pageSays(c, "stage_hello", map[string]any{"runtime": "1", "contract": 1, "url": []string{"/quote/car", "/claim"}[i%2]})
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

type idler struct {
	*brain
	during func(ctx context.Context, s *voqalize.Session) error
}

func (b idler) OnUserIdle(ctx context.Context, s *voqalize.Session, idle voqalize.UserIdle, out voqalize.Speaker) error {
	return b.brain.OnUserIdle(ctx, s, idle, said{out, func() {
		_ = b.step(s, func() error { return b.during(ctx, s) })
	}})
}

// The page brings something to say while the brain says another line it owed. That sets a
// short quiet, and the usual one that follows the first line must not take its place. A
// talk that waited all along does not hold the usual quiet back, as in Python.
func TestWhatComesDuringALineKeepsItsQuiet(t *testing.T) {
	for name, c := range map[string]struct {
		during func(b *brain) func(context.Context, *voqalize.Session) error
		want   []string
	}{
		"nothing": {func(b *brain) func(context.Context, *voqalize.Session) error {
			return func(context.Context, *voqalize.Session) error { return nil }
		}, []string{idleQuiet.String()}},
		"a line": {func(b *brain) func(context.Context, *voqalize.Session) error {
			return func(ctx context.Context, s *voqalize.Session) error { return b.saySoon(ctx, s, "Two.") }
		}, []string{sayQuiet.String()}},
		"a talk": {func(b *brain) func(context.Context, *voqalize.Session) error {
			return func(ctx context.Context, s *voqalize.Session) error { return b.talkSoon(ctx, s, "Talk.") }
		}, []string{talkQuiet.String()}},
	} {
		call := dial(t, demotest.Inside(demo, func(b *brain) voqalize.Brain {
			b.say, b.talk = "One.", "Waiting."
			return idler{b, c.during(b)}
		}))
		var got []string
		for _, cfg := range call.Idle(1).Configured {
			got = append(got, cfg.Idle.Timeout.String())
		}
		if strings.Join(got, " ") != strings.Join(c.want, " ") {
			t.Errorf("%s during the line: the quiet is %v, want %v", name, got, c.want)
		}
	}
}
