package shopping

import (
	"slices"
	"sync"
	"testing"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
	"github.com/voqalize/voqalize/go/brainkit/scripted"
)

var demo = demotest.Demo{Brain: Brain, Model: scripted.NewGemini}

func TestConformance(t *testing.T) { demo.Conformance(t) }

func TestASilentTurnGetsOneLine(t *testing.T) {
	demo.FallbackLine(t, demotest.Calls("go_home", nil), "Back on the home page.")
}

// Turns overlap when the shopper talks over one, so two can add at once. shown has no
// lock of its own: the basket's is held while it is written, or the race detector says
// so.
func TestBasketCountsEachPhoneOnceAndInOrder(t *testing.T) {
	var b basket
	var shown []int
	show := func(count int) error {
		if b.mu.TryLock() {
			b.mu.Unlock()
			t.Error("a count is shown without the lock")
		}
		shown = append(shown, count)
		return nil
	}
	var adds sync.WaitGroup
	for range 4 {
		for _, id := range ids(catalog) {
			adds.Go(func() { b.add(id, show) })
		}
	}
	adds.Wait()
	if got, err := b.add(catalog[0].ID, show); got != len(catalog) || err != nil {
		t.Errorf("%d phones and %v, want %d", got, err, len(catalog))
	}
	if !slices.IsSorted(shown) {
		t.Errorf("the page was shown %v", shown)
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
