package shopping

import (
	_ "embed"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// python is what the Python brain answers. testdata/gen.py wrote it by running that
// brain, so an error of this port cannot be in it too.
var python = func() (p struct {
	Prompt   string
	Greeting string
	Phones   []string // str(phone)
	Searches []struct {
		Query           string
		Brand, Category *string
		MinPrice        *int `json:"min_price"`
		MaxPrice        *int `json:"max_price"`
		Found           []string
	}
	Declarations []map[string]any
	Calls        []pythonCall
}) {
	if err := json.Unmarshal(pythonJSON, &p); err != nil {
		panic(err)
	}
	return p
}()

//go:embed testdata/python.json
var pythonJSON []byte

type pythonCall struct {
	Tool   string
	Args   map[string]any
	Shown  []command
	Landed []string
	Result string
}

// diff points at the first byte that differs: these texts are too long to print.
func diff(t *testing.T, what, got, want string) {
	t.Helper()
	if got == want {
		return
	}
	at := 0
	for at < min(len(got), len(want)) && got[at] == want[at] {
		at++
	}
	around := func(s string) string { return s[max(0, at-60):min(len(s), at+60)] }
	t.Errorf("%s differs from Python's at byte %d:\n got  …%q\n want …%q", what, at, around(got), around(want))
}

func TestPromptIsPythons(t *testing.T) {
	diff(t, "the prompt", systemInstruction, python.Prompt)
	diff(t, "the greeting", greeting, python.Greeting)
}

func TestCatalogIsPythons(t *testing.T) {
	if len(catalog) != len(python.Phones) {
		t.Fatalf("%d phones, want %d", len(catalog), len(python.Phones))
	}
	for i, p := range catalog {
		diff(t, p.ID, kit.PyRepr(p.details()), python.Phones[i])
	}
}

func TestSearchFindsWhatPythonFinds(t *testing.T) {
	for _, s := range python.Searches {
		found := ids(search(filters{query: s.Query, brand: s.Brand, category: s.Category, minPrice: s.MinPrice, maxPrice: s.MaxPrice}))
		if !slices.Equal(found, s.Found) {
			t.Errorf("search query=%q brand=%s category=%s min=%s max=%s\n got  %v\n want %v", s.Query,
				kit.PyRepr(s.Brand), kit.PyRepr(s.Category), kit.PyRepr(s.MinPrice), kit.PyRepr(s.MaxPrice), found, s.Found)
		}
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

// What the model reads of the tools, taken from a request the real client made.
func TestToolsAreDeclaredAsPythons(t *testing.T) {
	c := dial(t, reply("Hello."))
	c.says("Hi.")
	config := c.requests()[0].Body
	got := config["tools"].([]any)[0].(map[string]any)["functionDeclarations"].([]any)
	if len(got) != len(python.Declarations) {
		t.Fatalf("%d tools, want %d", len(got), len(python.Declarations))
	}
	for i, want := range python.Declarations {
		wrapperNamedArgs(want)
		if !reflect.DeepEqual(got[i], any(want)) {
			g, _ := json.MarshalIndent(got[i], "", " ")
			w, _ := json.MarshalIndent(want, "", " ")
			diff(t, want["name"].(string), string(g), string(w))
		}
	}
}

// wrapperNamedArgs renames a tool's one parameter, which Python names after the
// method's and Go cannot: the one known difference (demos/GO.md).
func wrapperNamedArgs(declaration map[string]any) {
	schema, ok := declaration["parametersJsonSchema"].(map[string]any)
	if !ok {
		return // takes nothing
	}
	for _, only := range schema["properties"].(map[string]any) {
		schema["properties"] = map[string]any{"args": only}
	}
	schema["required"] = []any{"args"}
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
