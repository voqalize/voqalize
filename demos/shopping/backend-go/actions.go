package shopping

import "slices"

// This file is the contract with the page: `voqalize types` reads it and writes
// frontend/src/actions.gen.ts. The generator copies a doc comment on an action or
// on a field into that file, so what is only for Go readers stands apart from the
// declaration, as here.
//
// An action's wire name is its type name in snake_case. Every field is always
// sent, null included, so none is omitempty.
//
// OpenProduct, Highlight, Sort and OpenFaq are also the arguments of the tools that send
// them. The model reads a field's description from its jsonschema tag, and the page's
// file takes it from the comment: keep the two the same. Their ActionName method
// tells the SDK they are actions, whose schema refuses unknown fields.

// Category is a tier of phone.
type Category string

const (
	Flagship Category = "flagship"
	MidRange Category = "mid-range"
	Budget   Category = "budget"
)

// JSONSchemaEnum lists the tiers.
func (Category) JSONSchemaEnum() []any { return []any{Flagship, MidRange, Budget} }

// SortKey is an order the results page can show.
type SortKey string

const (
	PriceLow  SortKey = "price_low"
	PriceHigh SortKey = "price_high"
	Rating    SortKey = "rating"
	Newest    SortKey = "newest"
)

// JSONSchemaEnum lists the orders, for the model.
func (SortKey) JSONSchemaEnum() []any { return []any{PriceLow, PriceHigh, Rating, Newest} }

// Feature is a section of the product page: a data-feature anchor in
// frontend/src/pages.tsx.
type Feature string

const (
	Display     Feature = "display"
	Camera      Feature = "camera"
	Battery     Feature = "battery"
	Performance Feature = "performance"
	Charging    Feature = "charging"
	Colors      Feature = "colors"
	Specs       Feature = "specs"
	Reviews     Feature = "reviews"
)

// JSONSchemaEnum lists the sections, for the model.
func (Feature) JSONSchemaEnum() []any {
	return []any{Display, Camera, Battery, Performance, Charging, Colors, Specs, Reviews}
}

// FaqTopic is a topic of the help page: a data-topic anchor in
// frontend/src/pages.tsx.
type FaqTopic string

const (
	Shipping   FaqTopic = "shipping"
	Returns    FaqTopic = "returns"
	Warranty   FaqTopic = "warranty"
	Payment    FaqTopic = "payment"
	TradeIn    FaqTopic = "trade-in"
	PriceMatch FaqTopic = "price-match"
	Activation FaqTopic = "activation"
)

// JSONSchemaEnum lists the topics, for the model.
func (FaqTopic) JSONSchemaEnum() []any {
	return []any{Shipping, Returns, Warranty, Payment, TradeIn, PriceMatch, Activation}
}

type ShowSearch struct {
	Query     string    `json:"query"`
	Brand     *string   `json:"brand"`
	MaxPrice  *int      `json:"max_price"`
	Category  *Category `json:"category"`
	SortBy    *SortKey  `json:"sort_by"`
	ResultIDs []string  `json:"result_ids"`
}

type OpenProduct struct {
	// The id of the phone to open.
	ProductID string `json:"product_id" jsonschema:"The id of the phone to open."`
}

func (OpenProduct) ActionName() string { return "open_product" }

type ApplyFilters struct {
	Brand     *string   `json:"brand"`
	MaxPrice  *int      `json:"max_price"`
	MinPrice  *int      `json:"min_price"`
	Category  *Category `json:"category"`
	ResultIDs []string  `json:"result_ids"`
}

type ClearFilters struct{}

type NavigateHome struct{}

type Highlight struct {
	// The phone whose section to highlight.
	ProductID string `json:"product_id" jsonschema:"The phone whose section to highlight."`
	// Which spec section to highlight.
	Feature Feature `json:"feature" jsonschema:"Which spec section to highlight."`
}

func (Highlight) ActionName() string { return "highlight" }

type Compare struct {
	ProductIDs []string `json:"product_ids"`
}

type AddToCart struct {
	ProductID string `json:"product_id"`
	CartCount int    `json:"cart_count"`
}

type Sort struct {
	// 'price_low' (cheapest first), 'price_high' (most expensive first), 'rating' (top rated first), or 'newest'.
	SortBy SortKey `json:"sort_by" jsonschema:"'price_low' (cheapest first), 'price_high' (most expensive first), 'rating' (top rated first), or 'newest'."`
}

func (Sort) ActionName() string { return "sort" }

type AddToWishlist struct {
	ProductID     string `json:"product_id"`
	WishlistCount int    `json:"wishlist_count"`
}

type OpenFaq struct {
	// Which policy topic to scroll to.
	Topic *FaqTopic `json:"topic" default:"null" jsonschema:"Which policy topic to scroll to."`
}

func (OpenFaq) ActionName() string { return "open_faq" }

// known is what the model said when it is one of the values the page can draw, and
// nil when it is not.
func known[T interface {
	~string
	JSONSchemaEnum() []any
}](said *string) *T {
	if said == nil {
		return nil
	}
	value := T(*said)
	if !slices.Contains(value.JSONSchemaEnum(), any(value)) {
		return nil
	}
	return &value
}
