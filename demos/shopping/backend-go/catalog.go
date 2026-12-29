package shopping

import (
	"cmp"
	"slices"
	"strings"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// phone is one product. The catalog itself is in phones.go.
type phone struct {
	ID              string
	Brand           string
	Name            string
	Price           int // US dollars
	Category        Category
	Tagline         string
	Colors          []string
	Display         string
	Processor       string
	RAMGB           []int
	StorageGB       []int
	RearCamera      string
	FrontCamera     string
	BatteryMAh      int
	Charging        string
	OS              string
	WeightG         int
	WaterResistance string
	FiveG           bool
	Rating          float64 // out of 5
	ReviewCount     int
	ReleaseYear     int
	Highlights      []string
	Pros            []string
	Cons            []string
	BestFor         string
}

// details is everything the store knows of a phone, as the model reads it.
func (p phone) details() kit.Dict {
	return kit.Dict{
		{"id", p.ID},
		{"brand", p.Brand},
		{"name", p.Name},
		{"price", p.Price},
		{"category", p.Category},
		{"tagline", p.Tagline},
		{"colors", p.Colors},
		{"display", p.Display},
		{"processor", p.Processor},
		{"ram_gb", p.RAMGB},
		{"storage_gb", p.StorageGB},
		{"rear_camera", p.RearCamera},
		{"front_camera", p.FrontCamera},
		{"battery_mah", p.BatteryMAh},
		{"charging", p.Charging},
		{"os", p.OS},
		{"weight_g", p.WeightG},
		{"water_resistance", p.WaterResistance},
		{"five_g", p.FiveG},
		{"rating", p.Rating},
		{"review_count", p.ReviewCount},
		{"release_year", p.ReleaseYear},
		{"highlights", p.Highlights},
		{"pros", p.Pros},
		{"cons", p.Cons},
		{"best_for", p.BestFor},
	}
}

// summary is enough of a phone to talk about it in a list of results.
func (p phone) summary() kit.Dict {
	return kit.Dict{
		{"id", p.ID},
		{"brand", p.Brand},
		{"name", p.Name},
		{"price_usd", p.Price},
		{"category", p.Category},
		{"tagline", p.Tagline},
		{"rating", p.Rating},
		{"review_count", p.ReviewCount},
		{"highlights", p.Highlights},
	}
}

func summaries(phones []phone) []kit.Dict {
	out := make([]kit.Dict, len(phones))
	for i, p := range phones {
		out[i] = p.summary()
	}
	return out
}

// ids are the phones as the page is told them: it draws each from its own copy.
func ids(phones []phone) []string {
	out := make([]string, len(phones))
	for i, p := range phones {
		out[i] = p.ID
	}
	return out
}

func findPhone(id string) (phone, bool) {
	i := slices.IndexFunc(catalog, func(p phone) bool { return p.ID == id })
	if i < 0 {
		return phone{}, false
	}
	return catalog[i], true
}

// filters narrow the catalog. A nil field, or an empty brand or category, does not
// narrow it.
type filters struct {
	query    string
	brand    *string
	category *string
	minPrice *int
	maxPrice *int
}

// search returns the phones that pass every filter, in catalog order.
func search(f filters) []phone {
	return slices.DeleteFunc(slices.Clone(catalog), func(p phone) bool { return !f.match(p) })
}

func (f filters) match(p phone) bool {
	return sameWord(f.brand, p.Brand) &&
		sameWord(f.category, string(p.Category)) &&
		(f.minPrice == nil || p.Price >= *f.minPrice) &&
		(f.maxPrice == nil || p.Price <= *f.maxPrice) &&
		mentions(p, f.query)
}

func sameWord(want *string, got string) bool {
	return want == nil || *want == "" || strings.ToLower(*want) == strings.ToLower(got)
}

// mentions reports whether a phone's words hold the query, or any one word of it.
// It is loose on purpose: "best camera" should find phones, not nothing.
func mentions(p phone, query string) bool {
	query = strings.TrimSpace(strings.ToLower(query))
	if query == "" {
		return true
	}
	text := strings.ToLower(strings.Join(
		[]string{p.Name, p.Brand, p.Tagline, p.BestFor, strings.Join(p.Highlights, " ")}, " "))
	return strings.Contains(text, query) ||
		slices.ContainsFunc(strings.Fields(query), func(word string) bool { return strings.Contains(text, word) })
}

// sorted returns the phones in a new order, and phones that tie as they were. A key
// that is not a [SortKey] changes nothing.
func sorted(phones []phone, by SortKey) []phone {
	var order func(a, b phone) int
	switch by {
	case PriceLow:
		order = func(a, b phone) int { return cmp.Compare(a.Price, b.Price) }
	case PriceHigh:
		order = func(a, b phone) int { return cmp.Compare(b.Price, a.Price) }
	case Rating:
		order = func(a, b phone) int {
			return cmp.Or(cmp.Compare(b.Rating, a.Rating), cmp.Compare(b.ReviewCount, a.ReviewCount))
		}
	case Newest:
		order = func(a, b phone) int { return cmp.Compare(b.ReleaseYear, a.ReleaseYear) }
	default:
		return phones
	}
	phones = slices.Clone(phones)
	slices.SortStableFunc(phones, order)
	return phones
}
