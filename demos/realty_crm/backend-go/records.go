package realtycrm

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// record is a lead, a property or a phone call: its fields by name, as the app sent them
// or the model filled them in. It is a map and not a struct because the app owns the
// fields, and because a field nobody set is not the same as one that is empty.
//
// A number is a json.Number, so that 1180 is said as "1180" and not "1180.0".
type record map[string]any

// UnmarshalJSON reads an object, and nothing else.
func (r *record) UnmarshalJSON(data []byte) error {
	v, err := kit.ParseJSON(data)
	if err != nil {
		return err
	}
	object, ok := v.(*kit.Dict)
	if !ok {
		return errors.New("a record is an object")
	}
	*r = make(record, len(*object))
	for _, field := range *object {
		(*r)[field.Key.(string)] = field.Value
	}
	return nil
}

// asRecord is what the model set of a tool's arguments: the fields tagged omitempty that
// are not nil.
func asRecord(arguments any) record {
	data, err := json.Marshal(arguments)
	r := record{}
	if err == nil {
		err = r.UnmarshalJSON(data)
	}
	if err != nil {
		panic(err) // arguments that came as JSON
	}
	return r
}

// has says whether a field holds something: not null, zero or empty.
func (r record) has(field string) bool { return kit.Truthy(r[field]) }

// text is a field as text, "" when it holds nothing.
func (r record) text(field string) string {
	if !r.has(field) {
		return ""
	}
	return kit.PyStr(r[field])
}

// number is a field as a number, 0 when it holds none.
func (r record) number(field string) float64 { return number(r[field]) }

func number(v any) float64 {
	n, _ := strconv.ParseFloat(kit.PyStr(v), 64)
	return n
}

// with is r with changes made to it, and r as it was.
func (r record) with(changes record) record {
	changed := maps.Clone(r)
	maps.Copy(changed, changes)
	return changed
}

// blank says whether the app shows a value as an empty field. Zero and "no" are not.
func blank(v any) bool {
	list, isList := v.([]any)
	return v == nil || !isList && v == "" || isList && len(list) == 0
}

// say is a value as Priya says it.
func say(v any) string {
	switch v := v.(type) {
	case bool:
		if v {
			return "yes"
		}
		return "no"
	case []any:
		said := make([]string, len(v))
		for i, item := range v {
			said[i] = say(item)
		}
		return strings.Join(said, ", ")
	}
	text := kit.PyStr(v)
	if label, ok := labels[text]; ok {
		return label
	}
	return strings.ReplaceAll(text, "_", " ")
}

const (
	lakh  = 1_00_000
	crore = 1_00_00_000
)

// rupees is an amount as an agent says it, in lakh and crore. Zero is "", so that a deposit
// of 0 reads as nothing (suspected bug, kept from Python).
func rupees(amount any) string {
	if !kit.Truthy(amount) {
		return ""
	}
	switch n := number(amount); {
	case n >= crore:
		return "₹" + short(n/crore) + " crore"
	case n >= lakh:
		return "₹" + short(n/lakh) + " lakh"
	}
	return "₹" + thousands(kit.PyStr(amount))
}

// short is n with at most two decimals.
func short(n float64) string {
	return strings.TrimSuffix(strings.TrimRight(strconv.FormatFloat(n, 'f', 2, 64), "0"), ".")
}

// thousands puts a comma after every third digit before the point.
func thousands(n string) string {
	whole, _, _ := strings.Cut(n, ".")
	for at := len(whole) - 3; at > 0 && n[at-1] != '-'; at -= 3 {
		n = n[:at] + "," + n[at:]
	}
	return n
}

var (
	notDigits    = regexp.MustCompile(`\P{Nd}+`)
	mobileNumber = regexp.MustCompile(`^[6-9]\p{Nd}{9}$`)
)

// mobile is the digits of an Indian mobile number: ten, without +91, a leading 0, spaces
// or dashes. A number still being said keeps its 91, so a search for "+91 98765" finds
// nothing (suspected bug, kept from Python).
func mobile(text string) string {
	digits := []rune(notDigits.ReplaceAllString(text, ""))
	if len(digits) == 12 && digits[0] == '9' && digits[1] == '1' {
		digits = digits[2:]
	}
	if len(digits) == 11 && digits[0] == '0' {
		digits = digits[1:]
	}
	return string(digits)
}

// lastTen is what two numbers are compared by.
func lastTen(phone string) string {
	digits := []rune(mobile(phone))
	return string(digits[max(0, len(digits)-10):])
}

// spaced is a ten-digit mobile as it is read: 98765 43210.
func spaced(phone string) string {
	digits := []rune(phone)
	if len(digits) != 10 || notDigits.MatchString(phone) {
		return phone
	}
	return string(digits[:5]) + " " + string(digits[5:])
}

// problems is what stops a form from being saved, in words Priya can say. The app has the
// same rules (CONTRACT.md, "Saving").
func problems(kind Kind, form record) (missing []string) {
	need := func(met bool, said string) {
		if !met {
			missing = append(missing, said)
		}
	}
	if kind == Lead {
		need(kit.Strip(form.text("name")) != "", "the lead's name")
		if form.has("phone") {
			need(mobileNumber.MatchString(mobile(form.text("phone"))), "a valid ten-digit mobile number")
		} else {
			need(false, "a mobile number")
		}
		both := form.has("budget_min") && form.has("budget_max")
		need(!both || form.rupeesIn("budget_min") <= form.rupeesIn("budget_max"), "a minimum budget below the maximum")
		return missing
	}
	need(form.has("listing"), "whether it is for sale or rent")
	need(form.has("property_type"), "the property type")
	need(form.has("city"), "the city")
	need(form.has("locality"), "the locality")
	need(form["listing"] != "sale" || form.has("price"), "the asking price")
	need(form["listing"] != "rent" || form.has("rent"), "the monthly rent")
	need(!form.has("owner_phone") || mobileNumber.MatchString(mobile(form.text("owner_phone"))),
		"a valid ten-digit owner mobile number")
	return missing
}

// title is the one line a list shows for a record.
func title(kind Kind, r record) string {
	if kind == Lead {
		if r.has("name") {
			return r.text("name")
		}
		return "Unnamed lead"
	}
	var parts []string
	if r.has("bhk") {
		parts = append(parts, say(r["bhk"]))
	}
	if r.has("property_type") {
		parts = append(parts, say(r["property_type"]))
	} else {
		parts = append(parts, "property")
	}
	if r.has("project") {
		parts = append(parts, "in", r.text("project"))
	} else if r.has("locality") {
		parts = append(parts, "in", r.text("locality"))
	}
	return strings.Join(parts, " ")
}

// summary is what Priya reads after the title.
func summary(kind Kind, r record) string {
	if kind == Lead {
		return leadSummary(r)
	}
	var bits []string
	if r["listing"] == "rent" && r.has("rent") {
		bits = append(bits, rupees(r["rent"])+" a month")
	} else if r.has("price") {
		bits = append(bits, rupees(r["price"]))
	}
	if r.has("carpet_area") {
		bits = append(bits, r.text("carpet_area")+" sq ft")
	}
	if r.has("city") {
		bits = append(bits, say(r["city"]))
	}
	if r.has("status") {
		bits = append(bits, say(r["status"]))
	}
	return strings.Join(bits, ", ")
}

func leadSummary(r record) string {
	var bits, want []string
	for _, field := range []string{"bhk", "property_type"} {
		if r.has(field) {
			want = append(want, say(r[field]))
		}
	}
	if want != nil {
		if r["deal"] == "rent" {
			want = append(want, "to rent")
		}
		bits = append(bits, "wants "+strings.Join(want, " "))
	}
	if r.has("localities") {
		bits = append(bits, "in "+r.text("localities"))
	} else if r.has("city") {
		bits = append(bits, "in "+say(r["city"]))
	}
	if r.has("budget_max") {
		from := "up to "
		if r.has("budget_min") {
			from = rupees(r["budget_min"]) + " to "
		}
		bits = append(bits, "budget "+from+rupees(r["budget_max"]))
	}
	if r.has("status") {
		bits = append(bits, say(r["status"]))
	}
	if r.has("follow_up") {
		bits = append(bits, "follow up "+r.text("follow_up"))
	}
	return strings.Join(bits, ", ")
}

// rupeesIn is the whole rupees in a field: Python's int(), which cuts and does not round.
func (r record) rupeesIn(field string) float64 { return math.Trunc(r.number(field)) }

// amount is what a property costs in its own terms: the rent of a rental, else the price.
func amount(r record) (cost float64, known bool) {
	field := "price"
	if r["listing"] == "rent" {
		field = "rent"
	}
	return r.rupeesIn(field), r.has(field)
}

// book is the records of one kind by id, in the order the app sent them.
type book struct {
	ids  []string
	byID map[string]record
}

func (b *book) put(id string, r record) {
	if _, known := b.byID[id]; !known {
		b.ids = append(b.ids, id)
	}
	if b.byID == nil {
		b.byID = map[string]record{}
	}
	b.byID[id] = r
}

// add puts in records the app sent, or none of them if one has no id.
func (b *book) add(records ...record) error {
	for i, r := range records {
		if _, ok := r["id"]; !ok {
			return fmt.Errorf("realty_crm: record %d of %d has no id", i+1, len(records))
		}
	}
	for _, r := range records {
		b.put(kit.PyStr(r["id"]), r)
	}
	return nil
}

var india = time.FixedZone("IST", 5*3600+1800)

// today is the day it is in India. This and the times of the phone's calls are the time
// on a clock in India, without a zone; they are held as UTC to be compared.
func today() time.Time {
	year, month, day := kit.Now().In(india).Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

// isoDate is a date as the app writes it.
func isoDate(day time.Time) string { return day.Format(time.DateOnly) }

// unique is ids without the ones that are there already.
func unique(ids []string) (once []string) {
	for _, id := range ids {
		if !slices.Contains(once, id) {
			once = append(once, id)
		}
	}
	return once
}
