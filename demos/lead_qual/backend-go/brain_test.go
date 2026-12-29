package leadqual

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/voqalize/voqalize-go"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
	"github.com/voqalize/voqalize/go/brainkit/host"
	"github.com/voqalize/voqalize/go/brainkit/kit"
	"github.com/voqalize/voqalize/go/brainkit/scripted"
)

var demo = demotest.Demo{Brain: Brain, Model: scripted.NewGemini}

func TestConformance(t *testing.T) { demo.Conformance(t) }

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

func TestPriyaAddsNothingWhenTheModelSaidGoodbye(t *testing.T) {
	bye := demotest.Calls("end_call", map[string]any{"outcome": "not_interested"})
	bye.Text = "धन्यवाद, नमस्ते।"
	c := demo.Dial(t, bye)
	if got := c.Says("नहीं चाहिए।"); !slices.Equal(got.Spoken, []string{bye.Text}) || len(got.Shown) != 1 {
		t.Errorf("the turn was %+v", got)
	}
}

// A model that reads its own turn say the brain's line learns to leave it the saying.
func TestTheBrainsGoodbyeIsNotTheModels(t *testing.T) {
	c := demo.Dial(t, demotest.Calls("end_call", map[string]any{"outcome": "other"}), demotest.Reply("जी।"))
	said := c.Says("बस।").Spoken
	if !slices.Equal(said, kit.Phrase("hi", kit.Thanks)) {
		t.Fatalf("the brain said %q", said)
	}
	c.Says("ठीक है।")
	if strings.Contains(demotest.Conversation(c.Requests()[1]), said[0]) {
		t.Errorf("the model reads %q", said[0])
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

// rushed is a brain whose turn switches language many times at once, as turns that
// overlap may.
type rushed struct{ *brain }

func (r rushed) OnUserMessage(ctx context.Context, s *voqalize.Session, _ voqalize.UserMessage, _ voqalize.Speaker) error {
	var switches sync.WaitGroup
	for range 5 {
		for l := range speech {
			switches.Go(func() { _, _ = r.switchLanguage(ctx, s, SwitchLanguage{l}) })
		}
	}
	switches.Wait()
	return nil
}

// The language the brain believes in is the one the voice was switched to last.
func TestSwitchesAtOnceLeaveOneLanguage(t *testing.T) {
	var b *brain
	d := demotest.Demo{Model: scripted.NewGemini}
	d.Brain = host.Brain{Name: "rushed", New: func(ctx context.Context, deps *host.Deps, id voqalize.Identity) (voqalize.Brain, error) {
		made, err := newBrain(ctx, deps, id)
		if err != nil {
			return nil, err
		}
		b = made.(*brain)
		return rushed{b}, nil
	}}
	c := d.Dial(t)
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

func TestACallWithoutAKeyFails(t *testing.T) {
	if _, err := Brain.New(t.Context(), host.NewDeps(host.Config{}), voqalize.Identity{}); err == nil {
		t.Error("no error without a Gemini key")
	}
}
