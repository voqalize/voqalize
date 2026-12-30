package ethics

import (
	"regexp"
	"slices"
	"strings"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// kindWords are what people call a kind of unit.
var kindWords = map[string][]string{
	"corporate":  {"office", "corporate", "head", "hq", "headquarters", "corporate office"},
	"factory":    {"factory", "plant", "unit", "mill", "fabrication"},
	"warehouse":  {"warehouse", "godown", "depot", "dc"},
	"ecom":       {"website", "online", "app", "ecommerce", "e-commerce", "site"},
	"store":      {"store", "shop", "showroom", "outlet", "branch"},
	"franchise":  {"franchise", "store", "shop", "showroom", "outlet"},
	"vendor":     {"vendor", "supplier", "mill", "mills"},
	"jobwork":    {"jobwork", "job-work", "cmt", "workshop", "unit"},
	"logistics":  {"logistics", "courier", "transport", "delivery"},
	"contractor": {"security", "housekeeping", "contractor"},
	"agency":     {"agency", "manpower", "staffing", "contractor"},
}

// cityNames are old and other names of cities.
var cityNames = map[string]string{
	"bangalore": "bengaluru",
	"bombay":    "mumbai",
	"gurgaon":   "gurugram",
	"madras":    "chennai",
	"calcutta":  "kolkata",
	"mysore":    "mysuru",
	"cochin":    "kochi",
	"vizag":     "visakhapatnam",
	"poona":     "pune",
	"baroda":    "vadodara",
}

// smallWords say nothing about which place is meant.
var smallWords = strings.Fields("the a an at in on our your of near sutrava from to by and it its")

var (
	plainWord  = regexp.MustCompile(`[a-z0-9]+`)
	notInAWord = regexp.MustCompile(`[^a-z0-9]`)
)

// wordsOf are the words of a place that tell it from others.
func wordsOf(place string) []string {
	var words []string
	for _, w := range plainWord.FindAllString(strings.ReplaceAll(kit.Lower(place), "'s", ""), -1) {
		if slices.Contains(smallWords, w) {
			continue
		}
		if now, ok := cityNames[w]; ok {
			w = now
		}
		words = append(words, w)
	}
	return words
}

// codeKey is a unit's code as it may be said: "st blr 07" is ST-BLR-07.
func codeKey(code string) string { return notInAWord.ReplaceAllString(kit.Lower(code), "") }

// findUnits are the units that fit what was said best: one when it is clear, several when
// it is not, and none when nothing fits.
func findUnits(said string) []unit {
	if key := codeKey(said); key != "" {
		if i := slices.IndexFunc(company.Units, func(u unit) bool { return codeKey(u.Code) == key }); i >= 0 {
			return company.Units[i : i+1]
		}
	}
	words := wordsOf(said)
	best := 0
	var found []unit
	for _, u := range company.Units {
		name, city, kind := wordsOf(u.Name), wordsOf(u.City), kindWords[u.Kind]
		score := 0
		for _, w := range words {
			if slices.Contains(kind, w) {
				score++
			} else if slices.Contains(name, w) {
				score += 3 // its own name says more than its city or its kind
			}
			if slices.Contains(city, w) {
				score++
			}
		}
		if score > best {
			best, found = score, nil
		}
		if score > 0 && score == best {
			found = append(found, u)
		}
	}
	return found
}

func isUnit(code string) bool {
	return slices.ContainsFunc(company.Units, func(u unit) bool { return u.Code == code })
}
