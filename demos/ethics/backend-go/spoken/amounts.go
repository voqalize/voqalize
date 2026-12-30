package spoken

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// Note tells the model what the amounts are that the caller said in words or with a scale
// ("dedh hazaar" = 1500), so that the number it passes is the one they said. It is ""
// when there are none.
func Note(text string) string {
	var parts []string
	for _, a := range amounts(text) {
		if !a.scaled {
			continue
		}
		about, from := "", ""
		if a.approx {
			about = "about "
		}
		if a.isRange {
			from = whole(a.low) + " to "
		}
		parts = append(parts, "'"+a.said+"' = "+about+from+whole(a.value)+" rupees")
	}
	if parts == nil {
		return ""
	}
	return "[Amounts they said, in rupees: " + strings.Join(parts, "; ") + ".]"
}

// whole writes f without decimals. Python writes an infinite one "inf", and Go "+Inf".
func whole(f float64) string {
	if math.IsInf(f, 0) {
		return "inf"
	}
	return strconv.FormatFloat(f, 'f', 0, 64)
}

// Reconcile is the rupees to record when the model passes value for an amount, and a note
// for the model when they are not value. It guards against a misread scale: "dedh lakh"
// passed as 1.5, 15 or 150.
//
// Heard is the caller's turns, newest first, and the newest with an amount in it decides.
// A value they said stands, and so does any after a range. Another one, if smaller than
// the only amount they said with a scale, is taken for that amount misread.
func Reconcile(value int, heard []string) (rupees int, note string) {
	var said []amount
	for _, turn := range heard {
		if said = amounts(turn); said != nil {
			break
		}
	}
	var scaled []amount
	for _, a := range said {
		if a.isRange || isRupees(a.value, value) {
			return value, ""
		}
		if a.scaled {
			scaled = append(scaled, a)
		}
	}
	if len(scaled) != 1 || float64(value) >= scaled[0].value {
		return value, ""
	}
	meant := math.RoundToEven(scaled[0].value)
	if meant >= math.MaxInt64 {
		return value, "" // No int holds it. Python's does, up to where a float is infinite.
	}
	written := kit.Rupees(meant)
	return int(meant), fmt.Sprintf("You passed %s, but they said '%s', which is %s; recorded %s.",
		strconv.FormatFloat(float64(value), 'g', 6, 64), scaled[0].said, written, written)
}

// isRupees reports whether an amount said is n in whole rupees.
func isRupees(said float64, n int) bool {
	said = math.RoundToEven(said)
	return said < math.MaxInt64 && int(said) == n
}

// amount is one amount in what the recogniser heard.
type amount struct {
	value   float64 // In rupees: the high end of a range.
	low     float64 // The low end of a range, else 0.
	isRange bool
	said    string // The words it was said in, as heard.
	scaled  bool   // With a scale or a fraction word, the kind a model misreads, or a range.
	approx  bool   // After "around", "about" or lagbhag.
}

// amounts is every amount in text, in the order said. A range is one, and a scale said
// once belongs to both its ends: "1 to 1.5 crore" is one crore to one and a half.
func amounts(text string) []amount {
	h := listen(text)
	found := h.figures()
	var out []amount
	for i := 0; i < len(found); i++ {
		if i+1 < len(found) {
			if r, ok := h.asRange(found[i], found[i+1]); ok {
				out = append(out, r)
				i++
				continue
			}
		}
		out = append(out, found[i].amount)
	}
	return out
}

// rangeWords make two amounts one range.
var rangeWords = []string{"to", "till", "or", "se", "से", "-", "\u2013", "\u2014"}

// asRange makes one range of two figures side by side, if the words around them say so.
// Two plain figures are one only if they rise, and never with "or": "a 32 or a 34".
func (h heard) asRange(a, b figure) (amount, bool) {
	gap := kit.Strip(string(h.lower[a.end:b.start]))
	between := gap == "and" && h.isBetween(a.start)
	if !between && !slices.Contains(rangeWords, gap) {
		return amount{}, false
	}
	low := a.value
	if a.unit == 1 {
		low *= b.unit
	}
	if !b.scaled && (gap == "or" || low >= b.value) || low > b.value*10 {
		return amount{}, false
	}
	return amount{
		value:   b.value,
		low:     round2(low),
		isRange: true,
		said:    h.words(a.start, b.end),
		scaled:  true,
		approx:  a.approx,
	}, true
}

// isBetween reports whether the text before a place ends in "between".
func (h heard) isBetween(place int) bool {
	before := kit.Strip(string(h.lower[:place]))
	return strings.HasSuffix(before, "between") || strings.HasSuffix(before, "beech") ||
		strings.HasSuffix(before, "बीच")
}

// heard is what the recogniser heard, read into words.
type heard struct {
	text  []rune // In NFC.
	lower []rune // The same in small letters, with ASCII digits for Devanagari's.
	toks  tokens
}

func listen(text string) heard {
	// One spelling for a nukta: ड़ is one code point, or ड and a dot below. Go's NFC differs
	// from Python's only after 30 combining marks in a row, where it puts in a U+034F.
	text = norm.NFC.String(text)
	lower := strings.Map(func(r rune) rune {
		if '०' <= r && r <= '९' {
			return r - '०' + '0'
		}
		return r
	}, kit.Lower(text))
	return heard{text: []rune(text), lower: []rune(lower), toks: tokenize(lower)}
}

// words is the text as heard from start to end, which count the characters of lower.
// There İ is two characters, so they can be past the end of text. Python's slices allow
// that.
func (h heard) words(start, end int) string {
	return string(h.text[min(start, len(h.text)):min(end, len(h.text))])
}

// figure is an amount before ranges are made, and where it is in heard.lower.
type figure struct {
	amount
	unit       float64 // The last scale in it over a hundred, else 1.
	start, end int
}

func (h heard) figures() []figure {
	var found []figure
	approx := false
	for i := 0; i < len(h.toks); {
		if !h.toks.startsAmount(i) {
			w := h.toks.word(i)
			approx = approxWords[w] || approx && approxGoesOn[w]
			i++
			continue
		}
		r := h.toks.amount(i)
		if r.value > 0 {
			start, end := h.toks[i].start, h.toks[r.end-1].end
			found = append(found, figure{
				amount: amount{value: round2(r.value), said: h.words(start, end), scaled: r.scaled, approx: approx},
				unit:   max(r.unit, 1),
				start:  start,
				end:    end,
			})
		}
		approx = false
		i = r.end
	}
	return found
}

// token is one word or number of [heard].lower.
type token struct {
	word       string
	start, end int  // In characters, without a full stop.
	stop       bool // A stop or a comma follows, and no amount runs past one.
}

type tokens []token

var tokenPattern = regexp.MustCompile(`\p{Nd}+(?:,\p{Nd}+)*(?:\.\p{Nd}+)?|[a-z]+\.?|[ऀ-ॣॱ-ॿ]+`)

func tokenize(lower string) tokens {
	var toks tokens
	bytes, chars := 0, 0 // The same place in lower, counted both ways.
	for _, at := range tokenPattern.FindAllStringIndex(lower, -1) {
		whole := lower[at[0]:at[1]]
		word := strings.TrimSuffix(whole, ".")
		next, _ := utf8.DecodeRuneInString(lower[at[1]:])
		start := chars + utf8.RuneCountInString(lower[bytes:at[0]])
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

func (t tokens) startsAmount(i int) bool {
	w, next := t.word(i), t.word(i+1)
	return t.isNumber(i) ||
		(w == "a" || w == "half") && t.isScale(i+1) ||
		w == "half" && (next == "a" || next == "an") && t.isScale(i+2)
}

// reading is an amount as far as it is read. "Two lakh five thousand" is total 200000 and
// current 5 before its last word.
type reading struct {
	value  float64 // The sum, once it is over.
	scaled bool
	unit   float64 // The last scale over a hundred, 0 before there is one.
	end    int     // The index after its last word.

	total, current float64
	prefix         float64 // A sava, saade or paune whose scale has not come yet.
}

func (r reading) over() reading {
	r.value = r.total + r.current + r.prefix
	return r
}

// split is where a second amount may begin: the index of its first word, or of an "and"
// before it, and the sum up to there. "80 lakh and 1.2 crore" is two amounts, "1 crore 25
// lakh" is one, and only the next scale tells.
type split struct {
	at             int
	total, current float64
}

// isTwo reports whether a scale after the split makes a second amount: it is not smaller
// than the last one, or, with none before, could not have been part of the first.
func (s split) isTwo(last, scale float64) bool {
	if s.at < 0 || scale < 1000 {
		return false
	}
	if last > 0 {
		return scale >= last
	}
	return s.current < 100 || s.current >= scale
}

// amount reads the amount that starts at the i-th word. It always takes one word or more,
// since every way to start has a case below.
func (t tokens) amount(i int) reading {
	r := reading{end: i}
	second := split{at: -1}
	for r.end < len(t) {
		w, next, after := t.word(r.end), t.word(r.end+1), t.word(r.end+2)
		if r.end > i && startsWithDigit(w) && startsWithDigit(t.word(r.end-1)) {
			break // "1-1.5 crore": two figures in a row are two amounts.
		}
		if r.total != 0 && r.current == 0 && r.prefix == 0 && t.isNumber(r.end) &&
			(second.at < 0 || second.at != r.end-1) {
			second = split{r.end, r.total, r.current}
		}
		switch {
		case startsWithDigit(w):
			r.current += toFloat(w)
		case isIn(englishWords, w):
			r.current += englishWords[w]
		case isIn(hindiWords, w):
			r.current += hindiWords[w]
		case isIn(hindiLatin, w) && t.isNumber(r.end):
			r.current += hindiLatin[w]
		case isIn(wholeFractions, w):
			r.current += wholeFractions[w]
			r.scaled = true
		case isIn(prefixFractions, w):
			r.prefix = prefixFractions[w]
			r.scaled = true
			if t.isScale(r.end + 1) { // "Sava lakh" is 1¼ lakh.
				r.current++
			}
		case w == "a" && t.isScale(r.end+1) && r.current == 0:
			r.current = 1
		case w == "half" && r.current == 0 && (next == "a" || next == "an") && t.isScale(r.end+2):
			r.current, r.scaled = 0.5, true // "Half a lakh".
			r.end++
		case w == "half" && r.current == 0 && t.isScale(r.end+1):
			r.current, r.scaled = 0.5, true
		case w == "and" && next == "a" && after == "half" && r.current != 0:
			r.current, r.scaled = r.current+0.5, true
			r.end += 2
		case w == "and" && next == "half" && r.current != 0:
			r.current, r.scaled = r.current+0.5, true
			r.end++
		case w == "and" && startsWithDigit(next) && startsWithDigit(t.word(r.end-1)):
			return r.over() // "Between 1000 and 2000": two figures, never their sum.
		case w == "and" && t.isNumber(r.end+1) && (r.current != 0 || r.total != 0):
			// "Two thousand and eighty", or a second amount.
			//
			// Known bug, as in Python: a second amount with a smaller scale is added to the
			// first, so "paune do crore and dhai hazaar" is 1,75,02,500.
			second = split{r.end, r.total, r.current}
		case w == "point" && (startsWithDigit(next) || isIn(englishWords, next)):
			// Known bug, as in Python: only digits and zero to nine count as decimals. In
			// "sixteen point twenty five lakh" there are none, so twenty and five are added
			// to the sixteen: 41 lakh. Nor does a stop after the decimals end the amount.
			var decimals string
			decimals, r.end = t.decimals(r.end + 1)
			r.current += toFloat("0." + decimals)
			continue
		case t.isScale(r.end) && (r.current != 0 || r.prefix != 0):
			scale := scales[w]
			if second.isTwo(r.unit, scale) {
				r.end, r.total, r.current, r.prefix = second.at, second.total, second.current, 0
				return r.over()
			}
			r.current += r.prefix
			r.prefix = 0
			r.scaled = true
			// The conversions keep Go from multiplying and adding in one step, which it may
			// on some processors and which rounds otherwise.
			if scale == 100 {
				r.current = float64(r.current * 100)
			} else {
				r.total += float64(r.current * scale)
				r.current = 0
				r.unit = scale
			}
		default:
			return r.over()
		}
		r.end++
		if t[r.end-1].stop {
			break
		}
	}
	return r.over()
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
func isIn(table map[string]float64, w string) bool {
	_, ok := table[w]
	return ok
}

func startsWithDigit(w string) bool {
	r, _ := utf8.DecodeRuneInString(w)
	return unicode.IsDigit(r)
}

// toFloat is Python's float() for a number that a pattern here has matched. One too large
// is infinite in both.
func toFloat(raw string) float64 {
	f, _ := strconv.ParseFloat(plainDigits(raw), 64)
	return f
}

// round2 is Python's round(f, 2): the two decimals nearest to the exact value of f, the
// even one of two as near. math.Round(f*100)/100 is not, as f*100 is itself rounded.
func round2(f float64) float64 {
	f, _ = strconv.ParseFloat(strconv.FormatFloat(f, 'f', 2, 64), 64)
	return f
}

// plainDigits is raw without its commas and with ASCII digits. Python's \d, int and float
// take the digits of every script.
func plainDigits(raw string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == ',':
			return -1
		case unicode.IsDigit(r):
			return '0' + digitValue(r)
		}
		return r
	}, raw)
}

// digitValue is what a digit of any script stands for. Unicode keeps each script's ten
// together and in order, so it is how far r is into its run of digits.
func digitValue(r rune) rune {
	for _, run := range unicode.Nd.R16 {
		if rune(run.Lo) <= r && r <= rune(run.Hi) {
			return (r - rune(run.Lo)) % 10
		}
	}
	for _, run := range unicode.Nd.R32 {
		if rune(run.Lo) <= r && r <= rune(run.Hi) {
			return (r - rune(run.Lo)) % 10
		}
	}
	return 0
}
