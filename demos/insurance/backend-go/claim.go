package insurance

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/text/cases"
	"golang.org/x/text/language"

	"github.com/voqalize/voqalize-go/stage"

	insurancedata "github.com/voqalize/voqalize/demos/insurance"
	"github.com/voqalize/voqalize/go/brainkit/kit"

	"github.com/voqalize/voqalize/demos/insurance/backend-go/amounts"
	"github.com/voqalize/voqalize/demos/insurance/backend-go/rating"
)

// The claim form's rules: which fields a claim shows, given the answers so far, what each
// field takes, and what is still missing. The page applies the same file, so that a field
// the brain thinks hidden is hidden on screen too.

// claimForm is data/claim_form.json.
var claimForm = load[struct {
	Types     []claimType
	Sections  []claimSection
	Documents []document
}](insurancedata.ClaimForm)

type claimType struct {
	ID, Hint string
	Products []string
}

type claimSection struct {
	ID, Title string
	Types     []string // the claims that have it
	Fields    []claimField
}

type claimField struct {
	ID, Label, Type string
	Optional        bool
	Options         []rating.Option
	OptionsFrom     string         `json:"options_from"` // "policies", "members", "garages", "hospitals" or empty
	ShowIf          rule           `json:"show_if"`
	Pattern         *regexp.Regexp // what the value must look like, nil for anything
}

// document is one that the customer uploads.
type document struct {
	ID, Label string
	Types     []string // the claims that need it
	Optional  bool
	ShowIf    rule `json:"show_if"`
}

// rule is when a field is shown: when each of these other fields has one of its values.
type rule []condition

type condition struct {
	field   string
	allowed []string
}

func (r *rule) UnmarshalJSON(object []byte) error {
	v, err := kit.ParseJSON(object)
	if err != nil {
		return err
	}
	for _, item := range *v.(*kit.Dict) {
		c := condition{field: item.Key.(string)}
		for _, value := range item.Value.([]any) {
			c.allowed = append(c.allowed, value.(string))
		}
		*r = append(*r, c)
	}
	return nil
}

// text writes each condition of the rule in a form, such as "%s is %s" with or between
// the values.
func (r rule) text(form, or string) string {
	return list(r, ", ", func(c condition) string { return fmt.Sprintf(form, c.field, strings.Join(c.allowed, or)) })
}

// claimFieldOf is the field with this id and the section it is in, and false when the form
// has none. fieldPlace is its place in the form, and one past the last for no field.
func claimFieldOf(id string) (f claimField, in claimSection, ok bool) {
	for _, s := range claimForm.Sections {
		for _, f := range s.Fields {
			if f.ID == id {
				return f, s, true
			}
		}
	}
	return claimField{}, claimSection{}, false
}

func fieldPlace(id string) int {
	place := 0
	for _, s := range claimForm.Sections {
		for _, f := range s.Fields {
			if f.ID == id {
				return place
			}
			place++
		}
	}
	return place
}

func claimTypeOf(id string) (claimType, bool) {
	i := slices.IndexFunc(claimForm.Types, func(t claimType) bool { return t.ID == id })
	if i < 0 {
		return claimType{}, false
	}
	return claimForm.Types[i], true
}

// claim is the claim form as the brain knows it.
type claim struct {
	kind      string // "motor" or "health", "" before there is a claim
	values    answers
	byHand    []string // the fields that the page says hold something
	documents []string // the ids of those uploaded
}

// answers are what a form holds, in the order it was filled in.
type answers []struct{ field, value string }

func (a answers) get(field string) string {
	for _, item := range a {
		if item.field == field {
			return item.value
		}
	}
	return ""
}

func (a *answers) set(field, value string) {
	for i := range *a {
		if (*a)[i].field == field {
			(*a)[i].value = value
			return
		}
	}
	*a = append(*a, struct{ field, value string }{field, value})
}

// start opens a claim of this kind. What is filled in stays when the kind does. A new form
// has the customer's own phone number and email in it.
func (c *claim) start(kind, policyID string) {
	if kind != c.kind {
		*c = claim{kind: kind}
		c.values.set("contact_phone", customer.Phone)
		c.values.set("contact_email", customer.Email)
	}
	if policyID != "" {
		c.values.set("policy_id", policyID)
	}
}

func (c *claim) filled(id string) bool {
	return c.values.get(id) != "" || slices.Contains(c.byHand, id)
}

func (c *claim) shows(r rule) bool {
	for _, condition := range r {
		if !slices.Contains(condition.allowed, c.values.get(condition.field)) {
			return false
		}
	}
	return true
}

// missing are the ids of the fields still to be filled in, in the order of the form.
func (c *claim) missing() (ids []string) {
	for _, s := range sectionsFor(c.kind) {
		for _, f := range s.Fields {
			if !f.Optional && c.shows(f.ShowIf) && !c.filled(f.ID) {
				ids = append(ids, f.ID)
			}
		}
	}
	return ids
}

// documentsNeeded are those still to be uploaded.
func (c *claim) documentsNeeded() (needed []document) {
	for _, d := range claimForm.Documents {
		if slices.Contains(d.Types, c.kind) && !d.Optional && c.shows(d.ShowIf) && !slices.Contains(c.documents, d.ID) {
			needed = append(needed, d)
		}
	}
	return needed
}

// sectionsFor are the sections of a claim of this kind, none for "".
func sectionsFor(kind string) (sections []claimSection) {
	for _, s := range claimForm.Sections {
		if slices.Contains(s.Types, kind) {
			sections = append(sections, s)
		}
	}
	return sections
}

// choices are what a select field takes now, none for a free field.
func (c *claim) choices(f claimField) (choices []rating.Option) {
	switch f.OptionsFrom {
	case "policies":
		t, _ := claimTypeOf(c.kindOrMotor())
		for _, p := range policiesFor(t.Products) {
			choices = append(choices, rating.Option{Value: p.ID, Label: p.Plan + " — " + p.Number})
		}
	case "members":
		covered := customer.Family
		if p := policyOf(c.values.get("policy_id")); p != nil {
			covered = p.Insured
		}
		for _, m := range covered {
			choices = append(choices, rating.Option{Value: m.ID, Label: m.Name})
		}
	case "garages":
		choices = append(placeChoices(network.Garages), rating.Option{Value: "other", Label: "Other garage"})
	case "hospitals":
		choices = append(placeChoices(network.Hospitals), rating.Option{Value: "other", Label: "Other hospital"})
	default:
		choices = f.Options
	}
	return choices
}

func placeChoices(places []place) (choices []rating.Option) {
	for _, p := range places {
		choices = append(choices, rating.Option{Value: p.ID, Label: p.Name})
	}
	return choices
}

// kindOrMotor is the kind of claim whose form a field is looked up in.
func (c *claim) kindOrMotor() string {
	if c.kind == "" {
		return "motor"
	}
	return c.kind
}

var (
	isDate = regexp.MustCompile(`^\p{Nd}{4}-\p{Nd}{2}-\p{Nd}{2}$`)
	isTime = regexp.MustCompile(`^([01]?\p{Nd}|2[0-3]):([0-5]\p{Nd})$`)
)

const isoDay = "2006-01-02"

// parseDay reads YYYY-MM-DD. The year 0 is no year.
func parseDay(value string) (time.Time, bool) {
	day, err := time.Parse(isoDay, value)
	return day, err == nil && day.Year() > 0
}

// read is the value that the form stores for what the customer said, with a note on it, or
// "" and why it was not taken. The error is that of [amounts.Parse].
func (c *claim) read(id, said string, today time.Time) (value, why string, err error) {
	f, in, ok := claimFieldOf(id)
	if !ok {
		return "", "no such field on the claim form", nil
	}
	kind := c.kindOrMotor()
	if !slices.Contains(in.Types, kind) {
		return "", "not a field of a " + kind + " claim", nil
	}
	if !c.shows(f.ShowIf) {
		return "", "only asked when " + f.ShowIf.text("%s is %s", " or "), nil
	}
	said = kit.Strip(said)
	if said == "" {
		return "", "empty", nil
	}
	switch f.Type {
	case "select":
		choices := c.choices(f)
		if value := chosen(said, choices); value != "" {
			return value, "", nil
		}
		return "", "options: " + list(choices, "; ", func(o rating.Option) string { return o.Value + " (" + o.Label + ")" }), nil
	case "date":
		if !isDate.MatchString(said) {
			return "", "a date as YYYY-MM-DD", nil
		}
		day, ok := parseDay(said)
		if !ok {
			return "", "not a real date", nil
		}
		if today := today.Format(isoDay); day.Format(isoDay) > today {
			return "", "a date in the future (today is " + today + ")", nil
		}
		return said, "", nil
	case "time":
		at := isTime.FindStringSubmatch(said)
		if at == nil {
			return "", "a time as HH:MM, 24-hour", nil
		}
		hour := "0" + amounts.Digits(at[1])
		return hour[len(hour)-2:] + ":" + at[2], "", nil
	case "money":
		return readMoney(id, said)
	}
	if f.Pattern != nil {
		said = strings.ReplaceAll(cases.Upper(language.Und).String(said), " ", "")
		if !f.Pattern.MatchString(said) {
			return "", "does not look like an " + f.Label, nil
		}
	}
	return said, "", nil
}

// chosen is the value of the choice that the customer named by its value or by its label,
// "" for none.
func chosen(said string, choices []rating.Option) string {
	var labels []string
	for _, o := range choices {
		if kit.Lower(o.Value) == kit.Lower(said) {
			return o.Value
		}
		labels = append(labels, o.Label)
	}
	if label, ok := stage.MatchLabel(said, labels); ok {
		return choices[slices.Index(labels, label)].Value
	}
	return ""
}

// leastMoney is the least an amount can plausibly be. Below it the unit was surely lost,
// "1.5 lakh" read as 15, so the customer is asked, and it is never stored.
var leastMoney = map[string]float64{"claim_amount": 1000, "estimate_amount": 500}

const mostMoney = 10e7

func readMoney(id, said string) (value, why string, err error) {
	heard, ok, err := amounts.Parse(said)
	if err != nil {
		return "", "", err
	}
	if !ok {
		return "", "no amount heard: ask how much, in rupees", nil
	}
	rupees := kit.Rupees(heard.Rupees)
	switch {
	case heard.Rupees < leastMoney[id]:
		return "", rupees + " is too small to be right (a unit like lakh was probably lost): ask the customer to confirm the amount", nil
	case heard.Rupees > mostMoney:
		return "", rupees + " is too large to be right: ask the customer to confirm the amount", nil
	case heard.Range:
		why = fmt.Sprintf("a range (%s to %s): the higher end was taken; check it", kit.Rupees(heard.Low), rupees)
	case heard.Approx:
		why = "an estimate: fine for the form"
	}
	return strconv.FormatFloat(heard.Rupees, 'f', 0, 64), why, nil
}

// display is a field's value as the customer reads it on the form.
func (c *claim) display(id string) string {
	value := c.values.get(id)
	f, _, _ := claimFieldOf(id)
	switch f.Type {
	case "money":
		return kit.Rupees(c.money(id))
	case "date":
		if day, ok := parseDay(value); ok {
			return day.Format("02 Jan ") + strconv.Itoa(day.Year()) // Go pads the year 202 to 0202
		}
	case "select":
		for _, o := range c.choices(f) {
			if o.Value == value {
				return o.Label
			}
		}
	}
	return value
}

// money is the rupees in a money field, which [readMoney] has written.
func (c *claim) money(id string) float64 {
	rupees, _ := strconv.ParseFloat(c.values.get(id), 64)
	return rupees
}

// outline is the form as a list that the model can work through.
func (c *claim) outline() string {
	var lines []string
	for _, s := range sectionsFor(c.kind) {
		var fields []string
		for _, f := range s.Fields {
			if !c.shows(f.ShowIf) {
				continue
			}
			field := f.ID
			if f.Optional {
				field += " (optional)"
			}
			if c.filled(f.ID) {
				field += " ✓"
			}
			if choices := c.choices(f); len(choices) > 0 && len(choices) <= 9 {
				field += " [" + list(choices, ", ", optionValue) + "]"
			}
			fields = append(fields, field)
		}
		if fields != nil {
			lines = append(lines, "- "+s.ID+" ("+s.Title+"): "+strings.Join(fields, "; "))
		}
	}
	return strings.Join(lines, "\n")
}

func optionValue(o rating.Option) string { return o.Value }

// claimFormOutline is every section and field of both kinds of claim, for the prompt.
func claimFormOutline() string {
	var lines []string
	for _, t := range claimForm.Types {
		lines = append(lines, t.ID+" claim ("+t.Hint+"):")
		for _, s := range sectionsFor(t.ID) {
			if len(s.Fields) > 0 {
				lines = append(lines, "  "+s.ID+": "+list(s.Fields, "; ", claimField.outline))
			}
		}
	}
	documents := list(claimForm.Documents, "; ", func(d document) string { return d.ID + " (" + strings.Join(d.Types, "/") + ")" })
	return strings.Join(append(lines, "Documents (the customer uploads them): "+documents+"."), "\n")
}

func (f claimField) outline() string {
	out := f.ID
	switch {
	case f.Options != nil:
		out += " [" + list(f.Options, ", ", optionValue) + "]"
	case f.OptionsFrom != "":
		out += " [" + f.OptionsFrom + " id]"
	case f.Type == "date" || f.Type == "time" || f.Type == "money":
		out += " (" + f.Type + ")"
	}
	if f.Optional {
		out += " optional"
	}
	if f.ShowIf != nil {
		out += " only if " + f.ShowIf.text("%s=%s", "/")
	}
	return out
}

// policyChoices names the policies that a kind of claim can be made on.
func policyChoices(kind string) string {
	t, _ := claimTypeOf(kind)
	return list(policiesFor(t.Products), "; ", func(p policy) string {
		summary := []rune(p.Summary)
		return fmt.Sprintf("%s (%s, %s)", p.ID, p.Plan, string(summary[:min(90, len(summary))]))
	})
}
