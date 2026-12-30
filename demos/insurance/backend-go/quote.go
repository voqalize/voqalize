package insurance

import (
	"cmp"
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/voqalize/voqalize-go"

	"github.com/voqalize/voqalize/go/brainkit/kit"

	"github.com/voqalize/voqalize/demos/insurance/backend-go/amounts"
	"github.com/voqalize/voqalize/demos/insurance/backend-go/rating"
	"github.com/voqalize/voqalize/demos/insurance/backend-go/scene"
)

// quote is the quote form of one product as the brain knows it.
type quote struct {
	answers map[string]string
	addons  []string // the ids of those that are on, in the order they were switched on
}

// quoteFor is the form of a product, a new one with the usual add-ons at first.
func (c *call) quoteFor(product string) *quote {
	if c.quotes[product] == nil {
		c.quotes[product] = &quote{map[string]string{}, rating.ProductOf(product).DefaultAddons()}
	}
	return c.quotes[product]
}

// Answer is one answer for a form.
type Answer struct {
	Field string `json:"field" jsonschema:"A field id, e.g. vehicle_class, incident_date."`
	Value string `json:"value" jsonschema:"The value: an option value, digits, '14 lakh', YYYY-MM-DD, HH:MM or text."`
}

// Product is a product of data/products.json.
type Product string

// JSONSchemaEnum lists them, for the model.
func (Product) JSONSchemaEnum() []any {
	return []any{"car", "bike", "health", "term", "home", "travel"}
}

// QuoteUpdate is what update_quote takes.
type QuoteUpdate struct {
	Product   Product  `json:"product"`
	Answers   []Answer `json:"answers" default_factory:"[]" jsonschema:"Every answer the customer gave, all at once."`
	AddonsOn  []string `json:"addons_on" default_factory:"[]" jsonschema:"Add-on ids to switch on."`
	AddonsOff []string `json:"addons_off" default_factory:"[]" jsonschema:"Add-on ids to switch off."`
}

func (c *call) updateQuote(ctx context.Context, _ *voqalize.Session, r QuoteUpdate) (string, error) {
	product, q := rating.ProductOf(string(r.Product)), c.quoteFor(string(r.Product))
	// Known bug, kept as in Python: builder is not cleared when the agent opens a policy
	// or a claim, and a quote after that fills a form that is not on screen.
	if c.builder != product.ID {
		c.builder = product.ID
		if err := c.send(scene.QuoteOpen, arg("product", product.ID)); err != nil {
			return "", err
		}
	}
	var done, refused []string
	for _, a := range r.Answers {
		value, why, err := readAnswer(product, a.Field, a.Value)
		if err != nil {
			return "", err
		}
		if value == "" {
			refused = append(refused, fmt.Sprintf("%s = %s not taken: %s", a.Field, kit.PyRepr(a.Value), why))
			continue
		}
		q.answers[a.Field] = value
		done = append(done, a.Field+"="+value)
		if err := c.send(scene.QuoteFill, arg("field", a.Field), arg("value", value)); err != nil {
			return "", err
		}
	}
	notOffered, err := c.switchAddons(product, q, r.AddonsOn, r.AddonsOff)
	if err != nil {
		return "", err
	}
	refused = append(refused, notOffered...)

	head := fmt.Sprintf("%s (%s). Set: %s.", product.Name, product.Plan, cmp.Or(strings.Join(done, ", "), "nothing new"))
	if refused != nil {
		head += " " + strings.Join(refused, " ") + "."
	}
	premium, err := product.Quote(q.answers, q.addons)
	switch {
	case err != nil:
		return "", err
	case premium.Refused != "":
		kit.Landed(ctx, c.line("quote_refused"))
		return head + " Cannot quote: " + premium.Refused + ". Tell the customer and ask what to change.", nil
	case premium.Missing != nil:
		var asks []string
		for _, f := range product.Fields {
			if slices.Contains(premium.Missing, f.ID) {
				asks = append(asks, f.ID+" ("+f.Ask+")")
			}
		}
		kit.Landed(ctx, c.line("ack"))
		return head + " Still needed, in order: " + strings.Join(asks, "; ") + ". Ask for the next one or two in one short question.", nil
	}
	kit.Landed(ctx, c.line("quote"))
	return head + breakdown(product, q, premium), c.send(scene.Show)
}

// switchAddons puts add-ons on the quote and takes others off it, and returns why some
// were not.
func (c *call) switchAddons(product *rating.Product, q *quote, on, off []string) (refused []string, err error) {
	before, err := product.Quote(q.answers, q.addons)
	if err != nil {
		return nil, err
	}
	for _, id := range on {
		i := slices.IndexFunc(product.Addons, func(a rating.Addon) bool { return a.ID == id })
		if i < 0 {
			offered := list(product.Addons, ", ", func(a rating.Addon) string { return a.ID })
			refused = append(refused, "add-on "+kit.PyRepr(id)+": not offered (add-ons: "+offered+")")
			continue
		}
		if why := before.WhyNot(id); why != "" {
			refused = append(refused, "add-on "+product.Addons[i].Label+": unavailable, "+why)
			continue
		}
		if slices.Contains(q.addons, id) {
			continue
		}
		q.addons = append(q.addons, id)
		if err := c.send(scene.Addon, arg("addon", id), arg("on", true)); err != nil {
			return nil, err
		}
	}
	for _, id := range off {
		i := slices.Index(q.addons, id)
		if i < 0 {
			continue
		}
		q.addons = slices.Delete(q.addons, i, i+1)
		if err := c.send(scene.Addon, arg("addon", id), arg("on", false)); err != nil {
			return nil, err
		}
	}
	return refused, nil
}

// breakdown is a finished quote as the model reads it.
func breakdown(product *rating.Product, q *quote, premium rating.Quote) string {
	rupees := func(n int) string { return rating.Rupees(float64(n)) }
	lines := list(premium.Lines, "; ", func(l rating.Line) string { return l.Label + " " + rupees(l.Amount) })
	gst := "GST nil (" + product.GSTNote + ")"
	if product.GSTPercent != 0 {
		gst = fmt.Sprintf("GST %d%% %s", product.GSTPercent, rupees(premium.GST))
	}
	out := fmt.Sprintf(" Quote on screen — %s; net %s; %s; TOTAL PAYABLE %s a year.", lines, rupees(premium.Net), gst, rupees(premium.Total))
	if premium.IDV != 0 {
		out += " IDV " + rupees(premium.IDV) + "."
	}
	var off []string
	for _, a := range product.Addons {
		if !slices.Contains(q.addons, a.ID) && premium.WhyNot(a.ID) == "" {
			off = append(off, a.Label)
		}
	}
	out += " Add-ons not taken: " + cmp.Or(strings.Join(off, ", "), "none") + "."
	if premium.Unavailable != nil {
		out += " Unavailable: " + list(premium.Unavailable, "; ", func(u rating.Unavailable) string { return u.Addon.Label + ": " + u.Why }) + "."
	}
	return out
}

var firstNumber = regexp.MustCompile(`\p{Nd}+`)

// readAnswer is the value that the quote form stores for what the customer said, or "" and
// why it was not taken. The error is that of [amounts.Parse].
func readAnswer(product *rating.Product, field, said string) (value, why string, err error) {
	i := slices.IndexFunc(product.Fields, func(f rating.Field) bool { return f.ID == field })
	if i < 0 {
		fields := list(product.Fields, ", ", func(f rating.Field) string { return f.ID })
		return "", "not a " + product.ID + " quote field (fields: " + fields + ")", nil
	}
	f := product.Fields[i]
	said = kit.Strip(said)
	if said == "" {
		return "", "empty", nil
	}
	var number float64
	switch f.Type {
	case "text":
		return said, "", nil
	case "select":
		return readChoice(f, said)
	case "money":
		heard, ok, err := amounts.Parse(said)
		if err != nil {
			return "", "", err
		}
		if !ok {
			return "", "a number", nil
		}
		number = heard.Rupees
	default:
		digits := firstNumber.FindString(said)
		if digits == "" {
			return "", "a number", nil
		}
		number, _ = strconv.ParseFloat(amounts.Digits(digits), 64) // One too large is infinite.
	}
	if field == "claim_free_years" {
		number = min(number, 5)
	}
	switch {
	case f.Min != nil && number < *f.Min:
		return "", "at least " + whole(*f.Min), nil
	case f.Max != nil && number > *f.Max:
		return "", "at most " + whole(*f.Max), nil
	}
	return whole(number), "", nil
}

// readChoice reads a select field: by the value or the label of a choice, or by the amount
// that a choice stands for, "ten lakh". A city that is not in the list is "other".
func readChoice(f rating.Field, said string) (value, why string, err error) {
	choices := f.Choices()
	named := func(value string) bool {
		return slices.ContainsFunc(choices, func(o rating.Option) bool { return o.Value == value })
	}
	if value := kit.Lower(said); named(value) {
		return value, "", nil
	}
	heard, ok, err := amounts.Parse(said)
	if err != nil {
		return "", "", err
	}
	if value := whole(heard.Rupees); ok && named(value) {
		return value, "", nil
	}
	if value := chosen(said, choices); value != "" {
		return value, "", nil
	}
	if f.OptionsFrom == "cities" {
		return "other", "", nil
	}
	return "", "options: " + list(choices, ", ", optionValue), nil
}

// whole writes a whole number.
func whole(n float64) string { return strconv.FormatFloat(n, 'f', 0, 64) }
