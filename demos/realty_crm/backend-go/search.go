package realtycrm

import (
	"cmp"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// Searching runs here and not in the app: a tool cannot wait for the phone to answer. The
// app shows the ids it is sent.
//
// A query is a record of what the model asked for. A field that is not in it does not
// filter.

// findLeads is the ids of the leads that match, the soonest follow-up first and then by
// name.
func findLeads(all book, query record) []string {
	found := all.matching(query, []string{"name", "phone", "email", "localities", "notes"},
		[]string{"status", "city", "deal", "bhk", "property_type", "source"},
		func(r record) bool {
			by := query.text("follow_up_by")
			return by == "" || r.has("follow_up") && r.text("follow_up") <= by
		})
	due := func(r record) string {
		if r.has("follow_up") {
			return r.text("follow_up")
		}
		return "9999"
	}
	slices.SortStableFunc(found, func(a, b string) int {
		one, two := all.byID[a], all.byID[b]
		return cmp.Or(cmp.Compare(due(one), due(two)), cmp.Compare(title(Lead, one), title(Lead, two)))
	})
	return found
}

// findProperties is the ids of the properties that match: those for sale first, and the
// cheapest first.
func findProperties(all book, query record) []string {
	least, most := query.number("min_amount"), query.number("max_amount")
	amenities, _ := query["amenities"].([]any)
	found := all.matching(query, []string{"project", "locality", "owner_name", "owner_phone", "rera"},
		[]string{"listing", "property_type", "bhk", "city", "status", "furnishing"},
		func(r record) bool {
			cost, known := amount(r)
			if least != 0 && (!known || cost < least) || most != 0 && (!known || cost > most) {
				return false
			}
			has, _ := r["amenities"].([]any)
			return !slices.ContainsFunc(amenities, func(a any) bool { return !slices.Contains(has, a) })
		})
	rented := func(r record) int {
		if r["listing"] == "sale" {
			return 0
		}
		return 1
	}
	slices.SortFunc(found, func(a, b string) int {
		one, two := all.byID[a], all.byID[b]
		costOne, _ := amount(one)
		costTwo, _ := amount(two)
		return cmp.Or(rented(one)-rented(two), cmp.Compare(costOne, costTwo), cmp.Compare(a, b))
	})
	return found
}

// matching is the ids of the records that have the query's text in one of the fields in
// texts, are equal to it in the fields in equal, and pass also.
func (b book) matching(query record, texts, equal []string, also func(record) bool) []string {
	found := []string{}
	for _, id := range b.ids {
		r := b.byID[id]
		differs := func(field string) bool { return query.has(field) && r[field] != query[field] }
		if hasText(r, texts, query.text("text")) && !slices.ContainsFunc(equal, differs) && also(r) {
			found = append(found, id)
		}
	}
	return found
}

var plainWords = regexp.MustCompile(`[a-z0-9]+`)

// hasText says whether every word of text is in one of the fields of r, or nearly so, or
// text is part of a number there.
func hasText(r record, fields []string, text string) bool {
	if text == "" {
		return true
	}
	values := make([]string, len(fields))
	for i, field := range fields {
		values[i] = r.text(field)
	}
	all := kit.Lower(strings.Join(values, " "))
	digits := mobile(text)
	if len([]rune(digits)) >= 4 && strings.Contains(notDigits.ReplaceAllString(all, ""), digits) {
		return true
	}
	words := plainWords.FindAllString(all, -1)
	for _, word := range kit.Fields(kit.Lower(text)) {
		if !strings.Contains(all, word) && !nearly(word, words) {
			return false
		}
	}
	return true
}

// nearly says whether word is spelled much like one of words. A short word is like too
// many.
func nearly(word string, words []string) bool {
	if len([]rune(word)) < 5 {
		return false
	}
	_, ok := closest(word, words)
	return ok
}

// split is a comma-separated list, without its blank items.
func split(list string) (items []string) {
	for item := range strings.SplitSeq(list, ",") {
		if item = kit.Strip(item); item != "" {
			items = append(items, item)
		}
	}
	return items
}

// localities is every place the records name, lower case, with how they first spell it.
func localities(books ...book) map[string]string {
	spelled := map[string]string{}
	for _, b := range books {
		for _, id := range b.ids {
			r := b.byID[id]
			places := r.text("localities")
			if places == "" {
				places = r.text("locality")
			}
			for _, place := range split(places) {
				if _, known := spelled[kit.Lower(place)]; !known {
					spelled[kit.Lower(place)] = place
				}
			}
		}
	}
	return spelled
}

// spell is a place as the records spell it, if they name it or one nearly like it, and
// else as it was said.
func spell(said string, known map[string]string) string {
	place := kit.Lower(said)
	if as, ok := known[place]; ok {
		return as
	}
	if near, ok := closest(place, slices.Collect(maps.Keys(known))); ok {
		return known[near]
	}
	return said
}

// matchesFor is the ids of the available properties that fit a lead (CONTRACT.md,
// "Matching"): the budget with a tenth more on either side, as an agent shows a little over
// it, and the places the lead named first.
func matchesFor(lead record, all book) []string {
	query := record{"status": "available", "min_amount": 0, "max_amount": 0}
	for _, field := range []string{"property_type", "bhk", "city"} {
		query[field] = lead[field]
	}
	switch lead["deal"] {
	case "buy":
		query["listing"] = "sale"
	case "rent":
		query["listing"] = "rent"
	}
	if lead.has("budget_min") {
		query["min_amount"] = int(lead.number("budget_min") * 0.9)
	}
	if lead.has("budget_max") {
		query["max_amount"] = int(lead.number("budget_max") * 1.1)
	}
	found := findProperties(all, query)
	if wanted := lead.text("possession"); wanted != "" && wanted != "any" {
		found = slices.DeleteFunc(found, func(id string) bool {
			offered := all.byID[id]["possession"]
			return offered != nil && offered != wanted
		})
	}
	places := split(kit.Lower(lead.text("localities")))
	named := func(id string) int {
		if len(places) == 0 || slices.Contains(places, kit.Lower(all.byID[id].text("locality"))) {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(found, func(a, b string) int { return named(a) - named(b) })
	return found
}
