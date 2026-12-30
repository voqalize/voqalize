package shopping

import (
	_ "embed"
	"slices"
	"testing"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
)

//go:embed testdata/edges.json
var edgesJSON []byte

// edges are what the Python functions answer where their answer changes: edges() in
// testdata/inputs.py.
var edges struct{ Search, Sort, Known []demotest.Case }

func init() { demotest.LoadEdges(edgesJSON, &edges) }

func TestSearchAtItsEdges(t *testing.T) {
	for _, c := range edges.Search {
		var f filters
		var places []int
		c.Scan(t, &f.query, &f.brand, &f.category, &f.minPrice, &f.maxPrice, &places)
		var want []string
		for _, i := range places {
			want = append(want, catalog[i].ID)
		}
		if got := ids(search(f)); !slices.Equal(got, want) {
			t.Errorf("the search of %s finds %v, want %v", c, got, want)
		}
	}
}

// Phones that tie stay as they were, also from the highest to the lowest.
func TestSortAtItsEdges(t *testing.T) {
	for _, c := range edges.Sort {
		var key SortKey
		var rows [][4]float64
		var want []int
		c.Scan(t, &key, &rows, &want)
		phones := make([]phone, len(rows))
		for i, r := range rows {
			phones[i] = phone{Price: int(r[0]), Rating: r[1], ReviewCount: int(r[2]), ReleaseYear: int(r[3]), WeightG: i}
		}
		var got []int
		for _, p := range sorted(phones, key) {
			got = append(got, p.WeightG) // its place before
		}
		if !slices.Equal(got, want) {
			t.Errorf("sorted by %q, %v comes out as %v, want %v", key, rows, got, want)
		}
	}
}

func TestKnownAtItsEdges(t *testing.T) {
	for _, c := range edges.Known {
		var word string
		var tier *Category
		var key *SortKey
		c.Scan(t, &word, &tier, &key)
		if got := known[Category](&word); !equal(got, tier) {
			t.Errorf("%q as a tier: %v, want %v", word, got, tier)
		}
		if got := known[SortKey](&word); !equal(got, key) {
			t.Errorf("%q as an order: %v, want %v", word, got, key)
		}
	}
}

func equal[T comparable](a, b *T) bool { return a == b || a != nil && b != nil && *a == *b }
