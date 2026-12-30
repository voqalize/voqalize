package amounts

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// Amount is the rupees heard, and how sure the words were. Rupees is a whole number; it is
// a float64 because the words may name one that no int holds.
type Amount struct {
	Rupees float64
	Approx bool    // They gave an estimate: "around", "about", "lagbhag".
	Range  bool    // They gave a range, "one to one and a half lakh", and Rupees is its higher end.
	Low    float64 // The lower end of the range.
}

var (
	// between is "between one and one and a half lakh", whose first "and" splits the range.
	// The optional group before the word is its \b: a character that no word has.
	between = regexp.MustCompile(`(?i)^((?:.*?[^\n` + wordChars + `])??)between[` + spaceChars + `]+(.+?)[` +
		spaceChars + `]+and[` + spaceChars + `]+(.+)\n?$`)

	// rangeSplit is what stands between the two ends of a range. A dash is one only before
	// a digit. No word of it begins another that also has a space after it, and after the
	// spaces behind a dash comes one certain character, so it matches in one way. İ and ı
	// are written out because Python counts them as an i when it ignores case.
	rangeSplit = regexp.MustCompile(`(?i)[` + spaceChars + `](?:to|or|se|t[iİı]ll|unt[iİı]l|upto|up to|से|या|तक)[` + spaceChars + `]` +
		`|[` + spaceChars + `]*([-\x{2013}\x{2014}])[` + spaceChars + `]*`)
)

func isRange(m match) bool { return !m.has(1) || unicode.IsDigit(m.after(0)) }

// Parse reads the rupees in what the customer said: "around 1 and half lakhs" is about
// 1,50,000, "15k" is 15,000, and "1 to 1.5 lakh" is a range up to 1,50,000. It is false
// when there is no amount. The error is for a number too large to be one.
func Parse(said string) (Amount, bool, error) {
	said = norm.NFC.String(said)
	if m := between.FindStringSubmatch(said); m != nil {
		said = m[1] + " " + m[2] + " to " + m[3]
	}
	var found []figure
	read := func(part string) {
		if f, ok := readFigure(part); ok {
			found = append(found, f)
		}
	}
	start := 0
	for m := range matches(said, rangeSplit, isRange) {
		read(said[start:m.at[0]])
		start = m.at[1]
	}
	read(said[start:])

	if len(found) == 0 {
		return Amount{}, false, nil
	}
	low, high := found[0], found[len(found)-1]
	heard := Amount{Rupees: rounded(low.rupees), Approx: low.approx}
	if len(found) > 1 {
		// "1 to 1.5 lakh": the unit said once belongs to both ends.
		if low.unit < high.unit && low.rupees*high.unit <= high.rupees*10 {
			low.rupees *= high.unit
		}
		heard = Amount{
			Rupees: rounded(max(low.rupees, high.rupees)), Approx: true,
			Range: true, Low: rounded(min(low.rupees, high.rupees)),
		}
	}
	if math.IsInf(heard.Rupees, 0) {
		return Amount{}, false, errInfinite
	}
	return heard, true, nil
}

// rounded is Python's round: a half goes to the even number, and there is no minus zero,
// which "paune zero" would else be.
func rounded(f float64) float64 {
	if f = math.RoundToEven(f); f != 0 {
		return f
	}
	return 0
}

var (
	// currency is the rupee mark in its many spellings, which says nothing about the amount.
	// The Latin ones are words: "rs" may begin one, the others also end there. A spelling
	// cut short is followed by a letter, and none has another way to match.
	currency = regexp.MustCompile(`₹|(rs)\.?|(inr|rupees?|rupaye|rupay)|रुपये|रुपए|रुपया|रु\.?`)

	// point is "one point five". Each word is taken whole.
	point = regexp.MustCompile(`([` + wordChars + `]+) point ([` + wordChars + `]+)`)

	// gluedUnit is "15k", "1.5l", "2cr" and "1.5lakh". The longer units come first, so that
	// one cut short is followed by a letter.
	gluedUnit = regexp.MustCompile(`(\p{Nd})(lakhs?|lacs?|crores?|cr|k|l)`)

	token = regexp.MustCompile(`\p{Nd}+(?:\.\p{Nd}+)?|[a-z]+\.?|[` + devanagariWord + `]+`)
)

// clean writes a figure the way [readFigure] reads it: small letters, ASCII for Devanagari
// digits, no commas and no rupee mark, and a space between the digits and the unit.
func clean(text string) string {
	text = kit.Lower(strings.Map(func(r rune) rune {
		if '०' <= r && r <= '९' {
			return r - '०' + '0'
		}
		return r
	}, norm.NFC.String(text)))
	text = withoutCommas(text)
	text = sub(text, currency,
		func(m match) bool {
			return !(m.has(1) || m.has(2)) || !isWordChar(m.before(0)) && !(m.has(2) && isWordChar(m.after(0)))
		},
		func(match) string { return " " })
	text = sub(text, point,
		func(m match) bool { return !isWordChar(m.before(0)) },
		func(m match) string {
			whole, isNumber := numberWords[m.get(1)]
			tenths, isDigit := numberWords[m.get(2)]
			if !isNumber || !isDigit || tenths >= 10 {
				return m.get(0)
			}
			return fmt.Sprintf("%.0f.%.0f", whole, tenths)
		})
	return sub(text, gluedUnit,
		func(m match) bool { return !isWordChar(m.after(0)) },
		func(m match) string { return m.get(1) + " " + m.get(2) })
}

// withoutCommas takes out the commas between two digits.
func withoutCommas(text string) string {
	var out strings.Builder
	var last rune
	for i, r := range text {
		if next, _ := utf8.DecodeRuneInString(text[i+1:]); r != ',' || !unicode.IsDigit(last) || !unicode.IsDigit(next) {
			out.WriteString(text[i : i+utf8.RuneLen(r)])
		}
		last = r
	}
	return out.String()
}

// figure is one amount in words or digits, and the largest unit it was said with.
type figure struct {
	rupees, unit float64
	approx       bool
}

// readFigure reads one amount. It is false when there is none.
//
// Known bugs, kept as in Python. Whatever else the text says is passed over, and numbers
// side by side are added up: "1 lakh, no sorry, 2 lakh" is 3 lakh. And [clean] reads one
// digit after a point, so "one point two five lakh" is 1.2 and 5, which make 6.2 lakh.
func readFigure(text string) (figure, bool) {
	words := token.FindAllString(clean(text), -1)
	word := func(i int) string {
		if i < 0 || i >= len(words) {
			return ""
		}
		return words[i]
	}
	isUnit := func(word string) bool { return units[word] > 0 }

	// "Two lakh five thousand" is total 200000 and current 5 before its last word. shift
	// is a sava, saade or paune whose number has not come yet.
	var total, current, shift float64
	seen, approx := false, false
	largest, last := 1.0, 1.0
	for i := 0; i < len(words); i++ {
		w := strings.TrimSuffix(words[i], ".")
		n, isNumber := numberWords[w]
		switch {
		case estimates[w]:
			approx = true
		case startsWithDigit(w):
			current += toFloat(w) + shift
			shift, seen = 0, true
		case fractions[w] > 0:
			current += fractions[w]
			seen = true
		case shifts[w] != 0:
			shift = shifts[w]
		case w == "half":
			// "One and a half lakh", "half a lakh", "a lakh and a half".
			switch {
			case current != 0:
				current += 0.5
			case last > 100 && i == len(words)-1:
				total += last / 2
			default:
				current = 0.5
			}
			seen = true
			if next := word(i + 1); next == "a" || next == "an" {
				i++
			}
		case w == "quarter":
			current += 0.25
			seen = true
		case isUnit(w):
			last = units[w]
			largest = max(largest, last)
			// "Lakh" alone is one lakh, and "sava lakh" one and a quarter.
			count := current
			if count == 0 {
				count = 1 + shift
			}
			shift, seen = 0, true
			if last == 100 {
				current = count * 100
			} else {
				// The conversion keeps Go from adding and multiplying in one step, which it
				// may on some processors and which rounds otherwise.
				total += float64(count * last)
				current = 0
			}
		case w == "a" || w == "an":
			if isUnit(strings.TrimSuffix(word(i+1), ".")) {
				current++
			}
		case w == "do" && !isUnit(word(i+1)) && (i == len(words)-1 || shifts[word(i-1)] == 0):
			// The English "do", and not the Hindi two of "do lakh" and "sava do lakh".
		case isNumber:
			current += n + shift
			shift, seen = 0, true
		}
	}
	return figure{total + current, largest, approx}, seen
}

func startsWithDigit(w string) bool {
	r, _ := utf8.DecodeRuneInString(w)
	return unicode.IsDigit(r)
}

// toFloat is Python's float() for a number that a pattern here has matched. One too large
// is infinite in both.
func toFloat(digits string) float64 {
	f, _ := strconv.ParseFloat(Digits(digits), 64)
	return f
}
