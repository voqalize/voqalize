package shopping

import (
	_ "embed"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
	"github.com/voqalize/voqalize/go/brainkit/kit"
)

//go:embed testdata/python.json
var pythonJSON []byte

// tables are what the Python brain answers beside its calls: tables() in
// testdata/inputs.py.
var tables struct {
	Phones   []string // str(phone)
	Searches []struct {
		Query           string
		Brand, Category *string
		MinPrice        *int `json:"min_price"`
		MaxPrice        *int `json:"max_price"`
		Found           []string
	}
}

var python = demotest.Load(pythonJSON, &tables)

// Every tool, on one call, with every kind of argument it tells apart: what it shows,
// what the brain says when the model did not, and what the model reads back. With them
// go the greeting, the voice, the prompt and the tools' declarations.
func TestAnswersAsPythonDoes(t *testing.T) { python.Replay(t, demo) }

func TestCatalogIsPythons(t *testing.T) {
	if len(catalog) != len(tables.Phones) {
		t.Fatalf("%d phones, want %d", len(catalog), len(tables.Phones))
	}
	for i, p := range catalog {
		demotest.Diff(t, p.ID, kit.PyRepr(p.details()), tables.Phones[i])
	}
}

func TestSearchFindsWhatPythonFinds(t *testing.T) {
	for _, s := range tables.Searches {
		found := ids(search(filters{query: s.Query, brand: s.Brand, category: s.Category, minPrice: s.MinPrice, maxPrice: s.MaxPrice}))
		if !slices.Equal(found, s.Found) {
			t.Errorf("search query=%q brand=%s category=%s min=%s max=%s\n got  %v\n want %v", s.Query,
				kit.PyRepr(s.Brand), kit.PyRepr(s.Category), kit.PyRepr(s.MinPrice), kit.PyRepr(s.MaxPrice), found, s.Found)
		}
	}
}

// The brands and tiers are written out in SearchQuery's and FilterQuery's tags.
func TestTagsNameTheCatalog(t *testing.T) {
	var brands []string
	for _, p := range catalog {
		brands = append(brands, p.Brand)
	}
	slices.Sort(brands)
	allBrands := strings.Join(slices.Compact(brands), ", ")
	allTiers := strings.Trim(kit.PyRepr(kit.Tuple(Category("").JSONSchemaEnum())), "()")
	allTiers = strings.ReplaceAll(allTiers, "'", "")
	for _, c := range []struct {
		args        any
		field, want string
	}{
		{SearchQuery{}, "Brand", "Restrict to one brand: " + allBrands + ". Optional."},
		{SearchQuery{}, "Category", "Restrict to a tier: " + allTiers + ". Optional."},
		{FilterQuery{}, "Category", "Tier filter: " + allTiers + ". Optional."},
	} {
		f, _ := reflect.TypeOf(c.args).FieldByName(c.field)
		if got := f.Tag.Get("jsonschema"); got != c.want {
			t.Errorf("%T.%s says %q, want %q", c.args, c.field, got, c.want)
		}
	}
}

// Logs are kept for months. Nothing in them may say what the person or the assistant said.
func TestTheLogHoldsNoWords(t *testing.T) { python.LogsNoWords(t, demo, demotest.SDKRefusedCall) }
