package shopping

import (
	"context"
	"log/slog"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/voice"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// tools are what the model may call. A tool's description and its arguments' tags
// are part of the prompt.
//
// Only search_products is NeedsResultNow: its loose match decides which phones the
// screen shows, so the model has to read the result before it talks about them.
// Every other tool shows or saves what the model picked from the catalog in its own
// prompt, so it says its whole line with the call, and a second request would only
// be silence.
//
// Each tool that moves the screen records the lines that say so, for a turn in which
// the model said nothing (see brain.OnUserMessage).
func (b *brain) tools() []voice.Tool {
	return []voice.Tool{
		voice.NeedsResultNow(voice.NewTool("search_products", `Search the store and show the results on the shopper's screen. Use
whenever the shopper wants to browse or find phones by need, brand, or
budget. Opens the search results page and returns the matching phones;
you get them straight away, so say a short line with the call and talk
about the results after it.`, b.searchProducts)),
		voice.NewTool("open_product", `Open one phone's detail page on the shopper's screen. Use when the
shopper wants to look at or hear about a specific phone, and answer
from the catalog in the same reply.`, b.openProduct),
		voice.NewTool("apply_filters", `Filter the search results by brand, price, or tier and show them. Use
when the shopper narrows down what they want. Opens the results page;
name what fits from the catalog in the same reply.`, b.applyFilters),
		voice.NewTool("clear_filters", `Clear all active filters and show the full catalog again.`, b.clearFilters),
		voice.NewTool("go_home", `Return the shopper to the store home page.`, b.goHome),
		voice.NewTool("highlight_feature", `Highlight and scroll to one spec section on the currently open
product page, so the shopper's eye follows what you are describing
from the catalog in the same reply. Open the product first with
open_product if it is not already showing.`, b.highlightFeature),
		voice.NewTool("compare_products", `Show a side-by-side comparison of two or three phones on screen. Use
when the shopper is deciding between options, and give the difference
that matters from the catalog in the same reply.`, b.compareProducts),
		voice.NewTool("add_to_cart", `Add a phone to the shopper's cart. Confirm the choice first, then say
it is in the cart with the call.`, b.addToCart),
		voice.NewTool("sort_results", `Re-order the phones currently shown on the search results page. Use
when the shopper wants them sorted, e.g. 'cheapest first', 'show the
best rated', or 'newest'. Opens the results page if needed.`, b.sortResults),
		voice.NewTool("add_to_wishlist", `Save a phone to the shopper's wishlist (a shortlist of phones they
like but are not buying yet). Use when the shopper wants to remember
or compare a phone later rather than add it to the cart.`, b.addToWishlist),
		b.openFaqTool(),
	}
}

// SearchQuery is what search_products takes. A tag cannot be computed, so the brands
// and tiers in these are written out; TestTagsNameTheCatalog holds them to the
// catalog.
type SearchQuery struct {
	Query    string  `json:"query,omitempty" jsonschema:"Free-text search, e.g. 'best camera', 'small phone', 'long battery'. Optional."`
	Brand    *string `json:"brand,omitempty" jsonschema:"Restrict to one brand: Apple, Asus, Google, Motorola, Nothing, OnePlus, Samsung, Xiaomi. Optional."`
	MaxPrice *int    `json:"max_price,omitempty" jsonschema:"Maximum price in US dollars. Optional."`
	Category *string `json:"category,omitempty" jsonschema:"Restrict to a tier: flagship, mid-range, budget. Optional."`
	SortBy   *string `json:"sort_by,omitempty" jsonschema:"Order the results: 'price_low', 'price_high', 'rating' (top rated first), or 'newest'. Optional."`
}

// JSONSchemaDescription is what the model reads of the type.
func (SearchQuery) JSONSchemaDescription() string {
	return "The one parameter of ``search_products``."
}

func (b *brain) searchProducts(ctx context.Context, s *voqalize.Session, q SearchQuery) (string, error) {
	found := search(filters{query: q.Query, brand: q.Brand, category: q.Category, maxPrice: q.MaxPrice})
	order := known[SortKey](q.SortBy)
	if order != nil {
		found = sorted(found, *order)
	}
	slog.InfoContext(ctx, "shopping: search", "query", q.Query, "brand", q.Brand, "max_price", q.MaxPrice,
		"sort_by", q.SortBy, "found", len(found))
	err := s.Dispatch(ShowSearch{
		Query:     q.Query,
		Brand:     q.Brand,
		MaxPrice:  q.MaxPrice,
		Category:  known[Category](q.Category),
		SortBy:    order,
		ResultIDs: ids(found),
	})
	if err != nil {
		return "", err
	}
	kit.Landed(ctx, "Here are the phones.", "They're on your screen.")
	return kit.PyRepr(kit.Dict{{"count", len(found)}, {"results", summaries(found)}}), nil
}

func (b *brain) openProduct(ctx context.Context, s *voqalize.Session, open OpenProduct) (string, error) {
	p, ok := findPhone(open.ProductID)
	if !ok {
		return unknownProduct(open.ProductID), nil
	}
	slog.InfoContext(ctx, "shopping: open product", "product", p.ID)
	if err := s.Dispatch(open); err != nil {
		return "", err
	}
	kit.Landed(ctx, "Here's the "+p.Name+".", "The "+p.Name+" is open.")
	return kit.PyRepr(kit.Dict{{"product", p.details()}}), nil
}

// FilterQuery is what apply_filters takes.
type FilterQuery struct {
	Brand    *string `json:"brand,omitempty" jsonschema:"Brand filter. Optional."`
	MaxPrice *int    `json:"max_price,omitempty" jsonschema:"Maximum price in dollars. Optional."`
	MinPrice *int    `json:"min_price,omitempty" jsonschema:"Minimum price in dollars. Optional."`
	Category *string `json:"category,omitempty" jsonschema:"Tier filter: flagship, mid-range, budget. Optional."`
}

// JSONSchemaDescription is what the model reads of the type.
func (FilterQuery) JSONSchemaDescription() string {
	return "The one parameter of ``apply_filters``."
}

func (b *brain) applyFilters(ctx context.Context, s *voqalize.Session, q FilterQuery) (string, error) {
	found := search(filters{brand: q.Brand, category: q.Category, minPrice: q.MinPrice, maxPrice: q.MaxPrice})
	slog.InfoContext(ctx, "shopping: apply filters", "brand", q.Brand, "max_price", q.MaxPrice, "found", len(found))
	err := s.Dispatch(ApplyFilters{
		Brand:     q.Brand,
		MaxPrice:  q.MaxPrice,
		MinPrice:  q.MinPrice,
		Category:  known[Category](q.Category),
		ResultIDs: ids(found),
	})
	if err != nil {
		return "", err
	}
	kit.Landed(ctx, "Filtered.", "Here's what fits.")
	return kit.PyRepr(kit.Dict{{"count", len(found)}, {"results", summaries(found)}}), nil
}

func (b *brain) clearFilters(ctx context.Context, s *voqalize.Session, _ struct{}) (string, error) {
	slog.InfoContext(ctx, "shopping: clear filters")
	if err := s.Dispatch(ClearFilters{}); err != nil {
		return "", err
	}
	kit.Landed(ctx, "Filters cleared.", "Here's everything again.")
	return kit.PyRepr(kit.Dict{{"status", "cleared"}}), nil
}

func (b *brain) goHome(ctx context.Context, s *voqalize.Session, _ struct{}) (string, error) {
	slog.InfoContext(ctx, "shopping: go home")
	if err := s.Dispatch(NavigateHome{}); err != nil {
		return "", err
	}
	kit.Landed(ctx, "Back on the home page.", "Here's the home page.")
	return kit.PyRepr(kit.Dict{{"status", "home"}}), nil
}

func (b *brain) highlightFeature(ctx context.Context, s *voqalize.Session, h Highlight) (string, error) {
	slog.InfoContext(ctx, "shopping: highlight", "product", h.ProductID, "feature", h.Feature)
	if err := s.Dispatch(h); err != nil {
		return "", err
	}
	kit.Landed(ctx, "Right there.", "It's highlighted.")
	// An id the store does not have is not refused, as in Python: the model reads that
	// there is no detail.
	var detail any
	if p, ok := findPhone(h.ProductID); ok {
		detail = p.section(h.Feature)
	}
	return kit.PyRepr(kit.Dict{{"status", "highlighted"}, {"feature", h.Feature}, {"detail", detail}}), nil
}

// section is what one section of the product page shows.
func (p phone) section(f Feature) any {
	switch f {
	case Display:
		return p.Display
	case Camera:
		return p.RearCamera
	case Battery:
		return p.BatteryMAh
	case Performance:
		return p.Processor
	case Charging:
		return p.Charging
	case Colors:
		return p.Colors
	case Reviews:
		return kit.Dict{{"rating", p.Rating}, {"review_count", p.ReviewCount}, {"pros", p.Pros}, {"cons", p.Cons}}
	default: // Specs
		return p.Highlights
	}
}

// CompareRequest is what compare_products takes.
type CompareRequest struct {
	ProductIDs []string `json:"product_ids" jsonschema:"Two or three catalog ids to compare."`
}

// JSONSchemaDescription is what the model reads of the type.
func (CompareRequest) JSONSchemaDescription() string {
	return "The one parameter of ``compare_products``."
}

func (b *brain) compareProducts(ctx context.Context, s *voqalize.Session, r CompareRequest) (string, error) {
	var phones []phone
	products := []kit.Dict{}
	for _, id := range r.ProductIDs {
		if p, ok := findPhone(id); ok {
			phones = append(phones, p)
			products = append(products, p.details())
		}
	}
	slog.InfoContext(ctx, "shopping: compare", "products", r.ProductIDs)
	if err := s.Dispatch(Compare{ProductIDs: ids(phones)}); err != nil {
		return "", err
	}
	if len(phones) > 0 {
		kit.Landed(ctx, "Here they are side by side.", "The comparison is up.")
	}
	return kit.PyRepr(kit.Dict{{"products", products}}), nil
}

// AddToCartRequest is what add_to_cart takes.
type AddToCartRequest struct {
	ProductID string `json:"product_id" jsonschema:"The catalog id of the phone to add."`
}

// JSONSchemaDescription is what the model reads of the type.
func (AddToCartRequest) JSONSchemaDescription() string {
	return "The one parameter of ``add_to_cart``."
}

func (b *brain) addToCart(ctx context.Context, s *voqalize.Session, r AddToCartRequest) (string, error) {
	p, ok := findPhone(r.ProductID)
	if !ok {
		return unknownProduct(r.ProductID), nil
	}
	count, err := b.cart.add(p.ID, func(count int) error {
		return s.Dispatch(AddToCart{ProductID: p.ID, CartCount: count})
	})
	if err != nil {
		return "", err
	}
	slog.InfoContext(ctx, "shopping: add to cart", "product", p.ID, "cart", count)
	kit.Landed(ctx, "The "+p.Name+" is in your cart.", "Done, it's in your cart.")
	return kit.PyRepr(kit.Dict{{"status", "added"}, {"name", p.Name}, {"cart_count", count}}), nil
}

func (b *brain) sortResults(ctx context.Context, s *voqalize.Session, sort Sort) (string, error) {
	slog.InfoContext(ctx, "shopping: sort results", "sort_by", sort.SortBy)
	if err := s.Dispatch(sort); err != nil {
		return "", err
	}
	kit.Landed(ctx, "Sorted.", "They're re-ordered.")
	// The head of the whole catalog in that order: the page sorts what it shows, and
	// the brain does not know what that is.
	top := sorted(catalog, sort.SortBy)[:5]
	return kit.PyRepr(kit.Dict{{"status", "sorted"}, {"sort_by", sort.SortBy}, {"results", summaries(top)}}), nil
}

// AddToWishlistRequest is what add_to_wishlist takes.
type AddToWishlistRequest struct {
	ProductID string `json:"product_id" jsonschema:"The catalog id of the phone to save."`
}

// JSONSchemaDescription is what the model reads of the type.
func (AddToWishlistRequest) JSONSchemaDescription() string {
	return "The one parameter of ``add_to_wishlist``."
}

func (b *brain) addToWishlist(ctx context.Context, s *voqalize.Session, r AddToWishlistRequest) (string, error) {
	p, ok := findPhone(r.ProductID)
	if !ok {
		return unknownProduct(r.ProductID), nil
	}
	count, err := b.wishlist.add(p.ID, func(count int) error {
		return s.Dispatch(AddToWishlist{ProductID: p.ID, WishlistCount: count})
	})
	if err != nil {
		return "", err
	}
	slog.InfoContext(ctx, "shopping: add to wishlist", "product", p.ID, "wishlist", count)
	kit.Landed(ctx, "The "+p.Name+" is saved to your wishlist.", "Saved to your wishlist.")
	return kit.PyRepr(kit.Dict{{"status", "saved"}, {"name", p.Name}, {"wishlist_count", count}}), nil
}

// openFaqTool is open_faq. The model may leave the topic out, but the page is always
// sent one, null included: one field, optional in the tool and not in the action,
// which one struct cannot say. So the arguments are a second type. It is also named
// OpenFaq, inside this function, because a type's name is the title in its schema.
//
// Do not copy this into another demo. It goes when the SDK reads `default:"null"` in a
// tag, which lets the one OpenFaq in actions.go say both (demos/GO.md).
func (b *brain) openFaqTool() voice.Tool {
	type OpenFaq struct {
		action
		Topic *FaqTopic `json:"topic,omitempty" jsonschema:"Which policy topic to scroll to."`
	}
	return voice.NewTool("open_faq", `Open the store's FAQ / help page and scroll to a topic, and answer
the shopper's policy question from the store facts in the same reply.
Use for shipping, returns, warranty, payment, trade-in, price match, or
activation questions.`, func(ctx context.Context, s *voqalize.Session, faq OpenFaq) (string, error) {
		return b.openFaq(ctx, s, faq.Topic)
	})
}

// action marks a struct as an action, for the SDK to refuse unknown fields in it, as
// an ActionName method of its own would: a type inside a function can have none. The
// method is never called.
type action interface{ ActionName() string }

func (b *brain) openFaq(ctx context.Context, s *voqalize.Session, topic *FaqTopic) (string, error) {
	slog.InfoContext(ctx, "shopping: open faq", "topic", topic)
	if err := s.Dispatch(OpenFaq{Topic: topic}); err != nil {
		return "", err
	}
	kit.Landed(ctx, "It's on the help page.", "Here's the policy.")
	return kit.PyRepr(kit.Dict{{"status", "opened"}, {"topic", topic}}), nil
}

// unknownProduct refuses an id the store does not have. Nothing moved, so nothing
// landed.
func unknownProduct(id string) string {
	return kit.PyRepr(kit.Dict{{"error", "unknown product '" + id + "'"}})
}
