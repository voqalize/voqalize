package leadqual

import (
	"context"
	"slices"
	"testing"

	"github.com/voqalize/voqalize-go"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
	"github.com/voqalize/voqalize/go/brainkit/kit"
	"github.com/voqalize/voqalize/go/brainkit/scripted"
)

var demo = demotest.Demo{Brain: Brain, Model: scripted.NewGemini}

func TestConformance(t *testing.T) { demo.Conformance(t) }

func TestASilentTurnGetsOneLine(t *testing.T) {
	demo.FallbackLine(t, demotest.Calls("end_call", map[string]any{"outcome": "not_interested"}), kit.Phrase("hi", kit.Thanks)[0])
}

// A language without a voice, a greeting or a goodbye would only be found on a call.
func TestEveryLanguageCanBeSpoken(t *testing.T) {
	all := Language("").JSONSchemaEnum()
	if len(speech) != len(all) {
		t.Errorf("%d languages have a voice, and the model can pick %d", len(speech), len(all))
	}
	for _, l := range all {
		in := speech[l.(Language)]
		if in.voice == "" || in.greeting == "" || len(kit.Phrases[in.tag][kit.Thanks]) == 0 {
			t.Errorf("%s has %+v", l, in)
		}
	}
}

// The customer asks for Tamil and for the verdict, and talks over the verdict. The
// switch holds: the goodbye after it is Tamil's.
func TestALanguageSwitchOutlivesABargeIn(t *testing.T) {
	both := scripted.Reply{Text: "ज़रूर, देखती हूँ।", Calls: []scripted.Call{
		{Name: "switch_language", Args: map[string]any{"language": "Tamil"}},
		{Name: "check_eligibility", Args: map[string]any{"is_jewellery": true, "gold_weight_grams": 20, "loan_amount_thousands": 100}},
	}}
	verdict := scripted.Reply{Chunks: []string{"நீங்கள் ", "தகுதியானவர்."}, Hold: scripted.NewHold(1)}
	c := demo.Dial(t, both, verdict, demotest.Calls("end_call", map[string]any{"outcome": "other"}))
	c.Begin("Tamil please. Do I qualify?")
	c.Hears(verdict.Chunks[0])
	c.Interrupt(verdict.Chunks[0])
	if got := c.Settle(); len(got.Configured) != 1 || *got.Configured[0].STT.Language != "ta" {
		t.Errorf("the switch was %+v", got)
	}
	if got := c.Says("போதும்."); !slices.Equal(got.Spoken, kit.Phrase("ta", kit.Thanks)) {
		t.Errorf("the goodbye was %q", got.Spoken)
	}
}

// Turns that overlap may switch at once. The language the brain believes in is the one the
// voice was switched to last.
func TestSwitchesAtOnceLeaveOneLanguage(t *testing.T) {
	c, b := demotest.AtOnce(t, demo, func(ctx context.Context, b *brain, s *voqalize.Session) (switches []func()) {
		for range 5 {
			for l := range speech {
				switches = append(switches, func() { _, _ = b.switchLanguage(ctx, s, SwitchLanguage{l}) })
			}
		}
		return switches
	})
	for range 100 { // the wrong order is rare
		asked := c.Says("Go.").Configured
		if len(asked) != 5*len(speech) {
			t.Fatalf("%d switches, want %d", len(asked), 5*len(speech))
		}
		b.mu.Lock()
		believed := b.language
		b.mu.Unlock()
		if last := *asked[len(asked)-1].STT.Language; last != speech[believed].tag {
			t.Fatalf("the voice speaks %q, and the brain believes %s", last, believed)
		}
	}
}
