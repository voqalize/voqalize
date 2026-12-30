package spoken

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// amount is one amount in what the recogniser heard, in rupees.
type amount struct {
	value  float64
	said   string // The words it was said in, as heard. A range's, for one end of it.
	scaled bool   // With a scale or a fraction word, the kind a model misreads.
	approx bool   // After "around", "about" or lagbhag.
	ranged bool   // One end of a range. The other end is the amount next to it.
}

// reading is an amount and what [joinRanges] needs to know about it.
type reading struct {
	amount
	start, end int     // Where it was said, in characters of the lowered text.
	scale      float64 // The last scale said, but for "hundred"; 0 if there was none.
}

// amounts is every amount in text, in the order said.
func amounts(text string) []amount {
	// One spelling for a nukta: ड़ is one code point, or ड and a dot below. Go's NFC differs
	// from Python's only after 30 combining marks in a row, where it puts in a U+034F.
	text = norm.NFC.String(text)
	toks, chars := tokenize(text), characters(text)
	var found []reading
	approx := false
	for i := 0; i < len(toks); {
		if !toks.startsAmount(i) {
			w := toks.word(i)
			approx = approxWords[w] || approx && approxGoesOn[w]
			i++
			continue
		}
		r, next := toks.read(i)
		if r.value > 0 {
			r.value = round2(r.value)
			r.said = chars.slice(r.start, r.end)
			r.approx = approx
			found = append(found, r)
		}
		approx = false
		i = next
	}
	return joinRanges(chars, found)
}

// characters is a text to cut by the offsets of its lowered form, in which İ is two
// characters. They can be past the end, and Python's slices allow that.
type characters []rune

func (c characters) slice(from, to int) string {
	return string(c[min(from, len(c)):min(to, len(c))])
}

var (
	// rangeJoin is all that stands between the ends of a range: "1.5 to 2 lakh", "1.5-2 lakh".
	rangeJoin = regexp.MustCompile(
		`(?i)^[` + spaceChars + `]*(?:to|or|se|से|या|[-\x{2013}\x{2014}])[` + spaceChars + `]*$`)
	// between is what comes before a range whose ends an "and" joins.
	between = regexp.MustCompile(
		`(?i)(?:between|beech|बीच)[` + spaceChars + `]*(?:of[` + spaceChars + `]*)?$`)
)

// joinRanges marks the ends of each range. One says its scale once, at the end, and the
// low end takes it: "one and a half to two lakh" is 150000 to 200000, never ₹1.5 and
// ₹2,00,000.
//
// Known bug, as in Python: an end takes the scale of the next amount only, so in "one to
// two to three lakh" the one stays 1.
func joinRanges(text characters, found []reading) []amount {
	var out []amount
	for _, r := range found {
		out = append(out, r.amount)
	}
	for i := range len(found) - 1 {
		a, b := found[i], found[i+1]
		join := text.slice(a.end, b.start)
		if !rangeJoin.MatchString(join) {
			and := kit.Lower(kit.Strip(join))
			if and != "and" && and != "और" || !between.MatchString(text.slice(0, a.start)) {
				continue
			}
		}
		low := a.value
		if a.scale == 0 && b.scale != 0 && low < 1000 {
			low *= b.scale
		}
		if low > b.value {
			continue
		}
		// Only the low end can be approximate: a second "about" would stand in between.
		said, approx := text.slice(a.start, b.end), a.approx
		out[i] = amount{low, said, true, approx, true}
		out[i+1] = amount{b.value, said, b.scaled, approx, true}
	}
	return out
}

// token is one word or number, in small letters and with ASCII digits for Devanagari's.
type token struct {
	word       string
	start, end int  // In characters of the lowered text, without a full stop.
	stop       bool // A stop or a comma follows, and no amount runs past one.
}

type tokens []token

var tokenPattern = regexp.MustCompile(`\p{Nd}+(?:,\p{Nd}+)*(?:\.\p{Nd}+)?|[a-z]+\.?|[ऀ-ॣॱ-ॿ]+`)

func tokenize(text string) tokens {
	text = strings.Map(func(r rune) rune {
		if '०' <= r && r <= '९' {
			return r - '०' + '0'
		}
		return r
	}, kit.Lower(text))
	var toks tokens
	bytes, chars := 0, 0 // The same place in text, counted both ways.
	for _, at := range tokenPattern.FindAllStringIndex(text, -1) {
		whole := text[at[0]:at[1]]
		word := strings.TrimSuffix(whole, ".")
		next, _ := utf8.DecodeRuneInString(text[at[1]:])
		start := chars + utf8.RuneCountInString(text[bytes:at[0]])
		end := start + utf8.RuneCountInString(word)
		toks = append(toks, token{word, start, end, word != whole || strings.ContainsRune(".,;?!।", next)})
		bytes, chars = at[0], start
	}
	return toks
}

// word is the i-th word, "" past the last one.
func (t tokens) word(i int) string {
	if i < len(t) {
		return t[i].word
	}
	return ""
}

// isScale reports whether the i-th word is a scale.
func (t tokens) isScale(i int) bool { return isIn(scales, t.word(i)) }

// isNumber reports whether the i-th word is a number. A Hindi one in Latin letters is only
// right before a scale or another number: "do lakh", never the English "do".
func (t tokens) isNumber(i int) bool {
	if isIn(hindiLatin, t.word(i)) {
		return t.isScale(i+1) || isPlainNumber(t.word(i+1))
	}
	return isPlainNumber(t.word(i))
}

// isPlainNumber reports whether w is a number whatever comes after it.
func isPlainNumber(w string) bool {
	return startsWithDigit(w) || isIn(englishWords, w) || isIn(hindiWords, w) ||
		isIn(wholeFractions, w) || isIn(prefixFractions, w)
}

func isIn(table map[string]float64, w string) bool {
	_, ok := table[w]
	return ok
}

func (t tokens) startsAmount(i int) bool {
	w, next := t.word(i), t.word(i+1)
	return t.isNumber(i) ||
		(w == "a" || w == "half") && t.isScale(i+1) ||
		w == "half" && (next == "a" || next == "an") && t.isScale(i+2)
}

// read reads the amount that starts at the i-th word, and returns the index after its
// last. It always takes one word or more, since every way to start has a case below.
func (t tokens) read(i int) (r reading, end int) {
	// "Two lakh five thousand" is total 200000 and current 5 before its last word. Prefix
	// is a sava, saade or paune whose scale has not come yet.
	var total, current, prefix float64
words:
	for end = i; end < len(t); {
		w, next, after := t.word(end), t.word(end+1), t.word(end+2)
		switch {
		case startsWithDigit(w):
			if current != 0 && !t.isScale(end-1) {
				break words // "1.5-2 lakh" is two numbers, never 3.5.
			}
			current += toFloat(w)
		case isIn(englishWords, w):
			// Known bug, as in Python: numbers in words are added up, as "twenty five" must
			// be, so "ten fifteen thousand" is 25000. So are Hindi ones.
			current += englishWords[w]
		case isIn(hindiWords, w):
			current += hindiWords[w]
		case isIn(hindiLatin, w) && t.isNumber(end):
			current += hindiLatin[w]
		case isIn(wholeFractions, w):
			current += wholeFractions[w]
			r.scaled = true
		case isIn(prefixFractions, w):
			prefix = prefixFractions[w]
			r.scaled = true
			if t.isScale(end + 1) { // "Sava lakh" is 1¼ lakh.
				current++
			}
		case w == "a" && t.isScale(end+1) && current == 0:
			current = 1
		case w == "half" && current == 0 && (next == "a" || next == "an") && t.isScale(end+2):
			current, r.scaled = 0.5, true // "Half a lakh".
			end++
		case w == "half" && current == 0 && t.isScale(end+1):
			current, r.scaled = 0.5, true
		case w == "and" && (next == "half" || next == "a" && after == "half") && (current != 0 || r.scale != 0):
			if current != 0 {
				current += 0.5 // "One and a half".
				r.scaled = true
			} else {
				total += float64(0.5 * r.scale) // "A lakh and a half".
			}
			if end++; next == "a" {
				end++
			}
		case w == "and" && isIn(englishWords, next) && (total != 0 || current >= 100):
			// "Two thousand and eighty", never "between 1 and 2 lakh". Known bug, as in
			// Python: "between one lakh and two lakh" is one amount, 3 lakh.
		case w == "point" && (startsWithDigit(next) || isIn(englishWords, next)):
			// Known bug, as in Python: only digits and zero to nine count as decimals. In
			// "one point twenty five lakh" there are none, so twenty and five are added to
			// the one: 26 lakh. Nor does a stop after the decimals end the amount.
			var decimals string
			decimals, end = t.decimals(end + 1)
			current += toFloat("0." + decimals)
			continue
		case t.isScale(end) && (current != 0 || prefix != 0):
			current += prefix
			prefix = 0
			if scales[w] == 100 { // "Two hundred lakh": it only makes the number larger.
				current *= 100
			} else {
				// The conversion, here and above, keeps Go from adding and multiplying in one
				// step, which it may on some processors and which rounds otherwise.
				total += float64(current * scales[w])
				current = 0
				r.scaled = true
				r.scale = scales[w]
			}
		default:
			break words
		}
		end++
		if t[end-1].stop {
			break
		}
	}
	r.value = total + current + prefix
	r.start, r.end = t[i].start, t[end-1].end
	return r, end
}

// decimals is the digits said from the i-th word on, "" if there are none, and the index
// after them.
func (t tokens) decimals(i int) (string, int) {
	var digits strings.Builder
	for ; i < len(t); i++ {
		w := t[i].word
		if n, ok := englishWords[w]; ok && n < 10 {
			digits.WriteByte('0' + byte(n))
		} else if startsWithDigit(w) && !strings.ContainsAny(w, ",.") {
			digits.WriteString(w)
		} else {
			break
		}
	}
	return digits.String(), i
}
