// Package spoken is amounts in speech, both ways, for the holiday planner's brain. It is
// backend/spoken.py in Go and answers as Python does, oddities included:
// ../testdata/phrases.json holds Python's answers.
//
// Out, brain to voice. The screen shows ₹2,28,975 and ₹1,14,488 per person, and the voice
// must say them the Indian way. [Text] writes the amounts that Voqalize's text normaliser
// reads wrong in a form it reads right, and [Speaker] does it to speech as it streams:
//
//   - English: a range is spelled out ("eight to twelve lakh rupees"), since "₹8 to 12
//     lakh" is read "eight rupees to 12 lakh". One rupee amount goes as written.
//   - Hindi: the scale is in Devanagari with the ₹ mark, so that a quarter, a half and
//     three quarters are said the Hindi way (सवा, डेढ़, ढाई, साढ़े, पौने). Any other decimal
//     becomes whole rupees: ₹2.3 lakh is ₹2,30,000, never "दो दशमलव तीन लाख".
//   - Both: a range says each end in full ("5% to 10%").
//
// In, voice to brain. The recogniser may write a budget in words or with a scale, in
// English or Hindi. [Note] tells the model what such an amount is ("one and a half lakh" =
// 150000), and [Implausible] stops a budget that no traveller would mean, such as ₹15.
package spoken

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

const (
	number = `\p{Nd}[\p{Nd},]*(?:\.\p{Nd}+)?`
	dash   = `[-\x{2013}\x{2014}]`
	// joiner is what stands between the two ends of a range. Python has \bto\b.
	joiner = `(?:` + dash + `|(?P<to>to)|से)`
)

// percentRange is "5-10%". It can match in one way only: a number cut short is
// followed by a digit or a point, which neither a joiner nor a % begins with.
var percentRange = regexp.MustCompile(
	`(?P<low>\p{Nd}+(?:\.\p{Nd}+)?)[ \t]*%?[ \t]*` + joiner + `[ \t]*(?P<high>\p{Nd}+(?:\.\p{Nd}+)?)[ \t]*%`)

// scaledAmount is an amount or a range before lakh or crore, as a model writes them.
// "L" is lakh only after a digit or a space: "₹5L", "₹5 L".
//
// It too can match in one way only. For the numbers, see percentRange; the spaces before
// a scale cannot be cut short either, as no scale begins with one. A scale cut short
// ("lakh" of "lakhs", "L" of "lakh", "cr" of "crore", करोड of करोड़) is followed by a
// character that no scale may be followed by, see isLetter. İ and ı are written out
// because Python counts them as an i when it ignores case, and Go does not.
var scaledAmount = regexp.MustCompile(`(?i)` +
	`(?:(?P<cur>₹|Rs\.?|[iİı]NR)[ \t]*)?(?P<a>` + number + `)` +
	`(?:[ \t]*` + joiner + `[ \t]*(?P<cur2>₹)?[ \t]*(?P<b>` + number + `))?` +
	`[ \t]*(?:(?P<scale>lakhs?|lacs?|crores?|cr|लाख|करो(?:\x{95c}|\x{921}\x{93c})|करोड)|(?P<L>L))` +
	`(?:[ \t]+(?P<word>rupees|रुपये|रुपए))?`)

// dashAfterScale is a dash after an amount said in full, which the voice passes over in
// silence: "₹8 lakh - ₹12 lakh". Another amount must follow, see amountNext.
var dashAfterScale = regexp.MustCompile(
	`(?P<said>lakh|crore|rupees|लाख|करो(?:\x{95c}|\x{921}\x{93c}))[ \t]*` + dash + `[ \t]*`)

// amountNext is held against the text after a dash. A lookahead at the end of a pattern
// needs no more than this: a pattern of its own, tied to the start of what follows.
var amountNext = regexp.MustCompile(
	`^(?:₹|\p{Nd}|(?:` + strings.Join(slices.Concat(ones[1:], tens[2:]), "|") + `)(?:[^` + wordChars + `]|$))`)

// Text is text as the voice should be given it, in lang: "hi", or English for any other.
func Text(text, lang string) string {
	to, write := "to", english
	if lang == "hi" {
		to, write = "से", hindi
	}
	text = sub(text, percentRange,
		func(m match) bool { return startsNumber(m) && m.standsAlone("to") },
		func(m match) string { return m.get("low") + "% " + to + " " + m.get("high") + "%" })
	text = sub(text, scaledAmount, isScaled, func(m match) string {
		if m.has("L") && !m.has("cur") {
			return m.get("") // "5L" with no rupee mark is litres.
		}
		return write(m)
	})
	return sub(text, dashAfterScale,
		func(m match) bool { return amountNext.MatchString(m.text[m.at[1]:]) },
		func(m match) string { return m.get("said") + " " + to + " " })
}

// startsNumber reports whether a match does not begin inside a word or another number:
// Python's (?<![\w.,]).
func startsNumber(m match) bool {
	r := m.before("")
	return !isWordChar(r) && r != '.' && r != ','
}

// isScaled is the lookarounds of scaledAmount.
func isScaled(m match) bool {
	scale := "scale"
	if m.has("L") {
		scale = "L"
		if m.before("L") == ',' { // "5,L". Only a digit or a space can be there otherwise.
			return false
		}
	}
	return startsNumber(m) && m.standsAlone("to") && !isLetter(m.after(scale))
}

// isLetter is Python's [A-Za-z] and Devanagari with case ignored, which takes in four
// letters that are neither. The stops । and ॥ are not letters: "₹2.3 लाख।" is an amount.
func isLetter(r rune) bool {
	return 'a' <= r && r <= 'z' || 'A' <= r && r <= 'Z' || strings.ContainsRune("İıſ\u212a", r) ||
		'\u0900' <= r && r <= '\u097f' && r != '।' && r != '॥'
}

// scaleOf is the size of a match's scale, and its name in English and Hindi.
func scaleOf(m match) (size float64, en, hi string) {
	scale := kit.Lower(m.get("scale") + m.get("L")) // One of the two is "".
	if strings.HasPrefix(scale, "l") || strings.HasPrefix(scale, "ल") {
		return 1e5, "lakh", "लाख"
	}
	return 1e7, "crore", "करोड\u093c"
}

func english(m match) string {
	if !m.has("b") && m.has("cur") && !m.has("word") && kit.Lower(m.get("scale")) != "lacs" {
		return m.get("") // The voice reads "₹1.25 crore" right as it stands.
	}
	_, scale, _ := scaleOf(m)
	said := numberInWords(m.get("a"))
	if m.has("b") {
		said += " to " + numberInWords(m.get("b"))
	}
	said += " " + scale
	if isMoney(m) {
		said += " rupees"
	}
	return said
}

func hindi(m match) string {
	size, _, scale := scaleOf(m)
	low, high := m.get("a"), m.get("b")
	if !isMoney(m) {
		if m.has("b") {
			low += " से " + high
		}
		return low + " " + scale
	}
	low = hindiRupees(low, size, scale)
	if m.has("b") {
		low += " से " + hindiRupees(high, size, scale)
	}
	return low
}

func isMoney(m match) bool { return m.has("cur") || m.has("cur2") || m.has("word") }

// hindiRupees is one end of an amount. With no decimals, or a quarter, a half or three
// quarters after at least one, it keeps its scale. Any other is written in whole rupees,
// and so is a quarter in digits that are not ASCII (१.२५), as in Python.
func hindiRupees(raw string, size float64, scale string) string {
	asWritten := "₹" + raw + " " + scale
	whole, frac, _ := strings.Cut(strings.ReplaceAll(raw, ",", ""), ".")
	switch frac {
	case "":
		return asWritten
	case "5", "50", "25", "75":
		if strings.Trim(plainDigits(whole), "0") != "" {
			return asWritten
		}
	}
	rupees := toFloat(raw) * size
	if math.IsInf(rupees, 0) {
		return asWritten // Over 300 digits long, where Python raises OverflowError.
	}
	return kit.Rupees(rupees)
}

// numberInWords is digits as written ("1.25", "1,25,000") in English words ("one point
// two five").
func numberInWords(raw string) string {
	whole, frac, _ := strings.Cut(plainDigits(raw), ".")
	said := cardinal(whole)
	if frac != "" {
		said += " point"
	}
	for _, d := range frac {
		said += " " + ones[d-'0']
	}
	return said
}

// cardinal is a whole number in Indian English ("one crore twenty five lakh"). It works on
// the digits, so that no number is too long for it: int() in Python raises above 4,300.
func cardinal(digits string) string {
	digits = strings.TrimLeft(digits, "0")
	if len(digits) <= 3 {
		n, _ := strconv.Atoi("0" + digits)
		return belowThousand(n)
	}
	var parts []string
	for _, scale := range []struct {
		zeros int
		name  string
	}{{7, "crore"}, {5, "lakh"}, {3, "thousand"}} {
		if cut := len(digits) - scale.zeros; cut > 0 {
			parts = append(parts, cardinal(digits[:cut])+" "+scale.name)
			digits = strings.TrimLeft(digits[cut:], "0")
		}
	}
	if digits != "" {
		parts = append(parts, cardinal(digits))
	}
	return strings.Join(parts, " ")
}

func belowThousand(n int) string {
	hundreds, rest := n/100, n%100
	var parts []string
	if hundreds > 0 {
		parts = append(parts, ones[hundreds], "hundred")
	}
	switch {
	case rest >= 20:
		parts = append(parts, tens[rest/10])
		if rest%10 > 0 {
			parts = append(parts, ones[rest%10])
		}
	case rest > 0 || n == 0:
		parts = append(parts, ones[rest])
	}
	return strings.Join(parts, " ")
}
