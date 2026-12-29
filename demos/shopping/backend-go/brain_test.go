package shopping

import (
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/voqalize/voqalize-go"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
	"github.com/voqalize/voqalize/go/brainkit/host"
	"github.com/voqalize/voqalize/go/brainkit/scripted"
)

var demo = demotest.Demo{Brain: Brain, Model: scripted.NewGemini}

func TestConformance(t *testing.T) { demo.Conformance(t) }

func TestTheBrainAddsNothingWhenTheModelSpoke(t *testing.T) {
	spoke := demotest.Calls("open_product", map[string]any{"product_id": "pixel-8"})
	spoke.Text = "Here it is."
	c := demo.Dial(t, spoke)
	if got := c.Says("Open the Pixel 8."); !slices.Equal(got.Spoken, []string{"Here it is."}) || len(got.Shown) != 1 {
		t.Errorf("the turn was %+v", got)
	}
}

// A model that reads its own turn say the brain's line learns to leave it the saying.
func TestTheBrainsLineIsNotTheModels(t *testing.T) {
	c := demo.Dial(t, demotest.Calls("go_home", nil), demotest.Reply("Anytime."))
	said := c.Says("Home.").Spoken
	if len(said) != 1 {
		t.Fatalf("the brain said %q, want one line", said)
	}
	c.Says("Thanks.")
	if strings.Contains(demotest.Conversation(c.Requests()[1]), said[0]) {
		t.Errorf("the model reads %q", said[0])
	}
}

// Turns overlap when the shopper talks over one, so two can add at once.
func TestBasketCountsEachPhoneOnce(t *testing.T) {
	var b basket
	var adds sync.WaitGroup
	for range 4 {
		for _, id := range ids(catalog) {
			adds.Go(func() { b.add(id) })
		}
	}
	adds.Wait()
	if got := b.add(catalog[0].ID); got != len(catalog) {
		t.Errorf("%d phones, want %d", got, len(catalog))
	}
}

// Sorting works on the catalog every call shares.
func TestSearchingAndSortingLeaveTheCatalogAlone(t *testing.T) {
	before := ids(catalog)
	for _, key := range []SortKey{PriceLow, PriceHigh, Rating, Newest, ""} {
		sorted(catalog, key)
		sorted(search(filters{}), key)
		search(filters{query: "camera"})
	}
	if after := ids(catalog); !slices.Equal(after, before) {
		t.Errorf("the catalog is now %v", after)
	}
}

func TestACallWithoutAKeyFails(t *testing.T) {
	if _, err := Brain.New(t.Context(), host.NewDeps(host.Config{}), voqalize.Identity{}); err == nil {
		t.Error("no error without a Gemini key")
	}
}
