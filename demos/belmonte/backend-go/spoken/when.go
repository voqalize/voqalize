package spoken

import (
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/voqalize/voqalize/go/brainkit/kit"

	"github.com/voqalize/voqalize/demos/belmonte/backend-go/hotel"
)

// word is a pattern that finds one of the words, standing alone.
func word(words string) *regexp.Regexp { return regexp.MustCompile(begins + `(` + words + `)` + ends) }

var (
	afterNoon  = word(`pm|p m|evening|tonight|afternoon`)
	beforeNoon = word(`am|a m|morning`)
	hourOfDay  = regexp.MustCompile(begins + `(\p{Nd}{1,2})(?::(\p{Nd}{2}))?` + ends)
	fourDigits = word(`\p{Nd}{3,4}`) // 730, 1930
	dayOfMonth = regexp.MustCompile(begins + `(\p{Nd}{1,2})(?:st|nd|rd|th)?` + ends)
	fullDate   = regexp.MustCompile(`^\p{Nd}{4}-\p{Nd}{2}-\p{Nd}{2}$`)
)

// TimeFrom is [Time] for a guest who may also say "now".
func TimeFrom(said string, now hotel.Time) (hotel.Time, bool) {
	switch plain(said) {
	case "now", "right now", "asap", "as soon as possible":
		return now, true
	}
	return Time(said)
}

func plain(said string) string {
	return strings.ReplaceAll(kit.Lower(kit.Strip(said)), ".", "")
}

// Time reads a time of day: "7:30 pm", "19:30", "730", "noon", "half past six in the
// evening". ok is false when it is not one.
//
// Known bugs, kept as in Python: "seven thirty pm" is 7:00 pm, since thirty is no number
// here, and "7pm" in one word is no time.
func Time(said string) (t hotel.Time, ok bool) {
	s := plain(said)
	switch s {
	case "":
		return 0, false
	case "noon", "midday", "12 noon":
		return 12 * 60, true
	case "midnight":
		return 24 * 60, true
	}
	var h, m int
	digits, compact := hourOfDay.FindStringSubmatch(s), fourDigits.FindStringSubmatch(s)
	switch {
	case digits != nil && (digits[2] != "" || compact == nil):
		h, m = Number(digits[1]), Number(digits[2])
	case compact != nil:
		h, m = Number(compact[1])/100, Number(compact[1])%100
	default:
		if h, m, ok = inWords(kit.Fields(strings.ReplaceAll(s, "-", " "))); !ok {
			return 0, false
		}
	}
	if h < 0 || h > 24 || m >= 60 {
		return 0, false
	}
	if h < 12 && afterNoon.MatchString(s) {
		h += 12
	}
	if h == 12 && beforeNoon.MatchString(s) {
		h = 0
	}
	return hotel.Time(h*60 + m), true
}

// inWords reads "half past six", "quarter to nine" and "seven fifteen".
func inWords(words []string) (h, m int, ok bool) {
	var numbers []int
	for _, w := range words {
		if n := slices.Index(ones, w); n >= 0 {
			numbers = append(numbers, n)
		}
	}
	if numbers == nil {
		return 0, 0, false
	}
	h = numbers[0]
	has := func(w string) bool { return slices.Contains(words, w) }
	if has("past") || has("to") {
		h = numbers[len(numbers)-1]
	}
	switch {
	case has("past") && has("half"):
		m = 30
	case has("past") && has("quarter"):
		m = 15
	case has("past"):
	case has("to") && has("quarter"):
		h, m = h-1, 45
	case len(numbers) > 1 && numbers[1] >= 10:
		m = numbers[1]
	}
	return h, m, true
}

var (
	weekdays = []string{"monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday"}
	months   = []string{"jan", "feb", "mar", "apr", "may", "jun", "jul", "aug", "sep", "oct", "nov", "dec"}
)

// Date reads a day against today: "tomorrow", "Friday", "Nov 27", "the 27th". ok is false
// when it is not one. What is written as a date comes back as it is, also when there is no
// such day.
func Date(said string, today hotel.Date) (d hotel.Date, ok bool) {
	s := kit.Lower(kit.Strip(said))
	if fullDate.MatchString(s) {
		return hotel.Date(s), true
	}
	switch s {
	case "", "today", "tonight", "this evening", "this afternoon", "this morning", "now":
		return today, true
	case "tomorrow", "tomorrow morning", "tomorrow evening", "tomorrow night":
		return today.AddDays(1), true
	}
	if strings.Contains(s, "day after tomorrow") {
		return today.AddDays(2), true
	}
	t := today.Time()
	for i, day := range weekdays {
		if strings.Contains(s, day) || s == day[:3] {
			weekday := (int(t.Weekday()) + 6) % 7 // from Monday, as in weekdays
			return today.AddDays((i - weekday + 7) % 7), true
		}
	}
	digits := dayOfMonth.FindStringSubmatch(s)
	if digits == nil {
		return "", false
	}
	month := t.Month()
	named := slices.IndexFunc(months, func(m string) bool { return strings.Contains(s, m) })
	if named >= 0 {
		month = time.Month(named + 1)
	}
	day := time.Date(t.Year(), month, Number(digits[1]), 0, 0, 0, 0, time.UTC)
	if day.Month() != month || Number(digits[1]) == 0 { // the 31st of November
		return "", false
	}
	if day.Before(t) && named >= 0 {
		day = day.AddDate(1, 0, 0)
	}
	return hotel.DateOf(day), true
}
