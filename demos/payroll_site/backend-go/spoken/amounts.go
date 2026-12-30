package spoken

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

// maxHeadcount is the largest team. A bigger number said is something else, such as rupees.
const maxHeadcount = 100_000

// Note tells the model what the numbers are that the visitor said in words or with a scale
// ("dedh hazaar" = 1500), so that the headcount it passes is the one they said. It is ""
// when there are none.
func Note(text string) string {
	var parts []string
	for _, a := range amounts(text) {
		if !a.scaled {
			continue
		}
		about := ""
		if a.approx {
			about = "about "
		}
		value := strconv.FormatFloat(a.value, 'f', 0, 64)
		if math.IsInf(a.value, 0) {
			value = "inf" // As Python writes it; Go's is +Inf.
		}
		parts = append(parts, "'"+a.said+"' = "+about+value)
	}
	if parts == nil {
		return ""
	}
	return "[Numbers they said: " + strings.Join(parts, "; ") + ".]"
}

// DroppedScale is "" when headcount is the number the visitor said, and otherwise what the
// model must confirm with them before it uses it. It guards against a scale lost on the
// way: "one and a half thousand people" passed as 15, or "do hazaar" as 2. Heard is their
// turns, newest first, and the newest with a scaled count in it decides. The scale was
// lost if headcount is how that count's digits begin.
func DroppedScale(headcount int, heard []string) string {
	for _, turn := range heard {
		var lost *amount
		scaled := false
		for _, a := range amounts(turn) {
			if !a.scaled || a.value < 1 || a.value > maxHeadcount {
				continue
			}
			scaled = true
			said := math.RoundToEven(a.value)
			if said == float64(headcount) {
				return ""
			}
			digits := strings.ReplaceAll(strconv.FormatFloat(a.value, 'g', 6, 64), ".", "")
			if lost == nil && said > float64(headcount) && strings.HasPrefix(digits, strconv.Itoa(headcount)) {
				lost = &a
			}
		}
		if lost != nil {
			count := strings.TrimPrefix(kit.Rupees(lost.value), "₹")
			return fmt.Sprintf("Not done: %d employees does not match what they said ('%s' = "+
				"%.0f); do not use it. Confirm it back in a few words first "+
				`(e.g. "Just to check, %s employees, right?"), then call again with the `+
				"number they confirm.", headcount, lost.said, lost.value, count)
		}
		if scaled {
			return ""
		}
	}
	return ""
}

// amount is one number in what the recogniser heard.
type amount struct {
	value  float64
	said   string // The words it was said in, as heard.
	scaled bool   // With a scale or a fraction word, the kind a model misreads.
	approx bool   // After "around", "about" or lagbhag.
}

// amounts is every number in text, in the order said.
func amounts(text string) []amount {
	// One spelling for a nukta: ड़ is one code point, or ड and a dot below. Go's NFC differs
	// from Python's only after 30 combining marks in a row, where it puts in a U+034F.
	text = norm.NFC.String(text)
	toks := tokenize(text)
	chars := []rune(text)
	var found []amount
	approx := false
	for i := 0; i < len(toks); {
		if !toks.startsAmount(i) {
			w := toks.word(i)
			approx = approxWords[w] || approx && approxGoesOn[w]
			i++
			continue
		}
		value, scaled, end := toks.amount(i)
		if value > 0 {
			// The offsets are of the lowered text, where İ is two characters, so they can
			// be past the end of this one. Python's slices allow that.
			from, to := min(toks[i].start, len(chars)), min(toks[end-1].end, len(chars))
			found = append(found, amount{round2(value), string(chars[from:to]), scaled, approx})
		}
		approx = false
		i = end
	}
	return found
}

// token is one word or number, in small letters and with ASCII digits for Devanagari's.
type token struct {
	word       string
	start, end int  // In characters of the lowered text, without a full stop.
	stop       bool // A stop or a comma follows, and no amount runs past one.
}

type tokens []token

var tokenPattern = regexp.MustCompile(
	`[a-z]+\p{Nd}[` + wordChars + `]*|\p{Nd}+(?:,\p{Nd}+)*(?:\.\p{Nd}+)?|[a-z]+\.?|[ऀ-ॣॱ-ॿ]+`)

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

func (t tokens) startsAmount(i int) bool {
	w, next := t.word(i), t.word(i+1)
	return t.isNumber(i) ||
		(w == "a" || w == "half") && t.isScale(i+1) ||
		w == "half" && (next == "a" || next == "an") && t.isScale(i+2)
}

// amount reads the amount that starts at the i-th word, and returns the index after its
// last. It always takes one word or more, since every way to start has a case below.
func (t tokens) amount(i int) (value float64, scaled bool, end int) {
	// "Two lakh five thousand" is total 200000 and current 5 before its last word. Prefix
	// is a sava, saade or paune whose scale has not come yet.
	var total, current, prefix float64
	for end = i; end < len(t); {
		w, next, after := t.word(end), t.word(end+1), t.word(end+2)
		switch {
		case startsWithDigit(w):
			// Known bug, as in Python: numbers side by side are added up, and a dash is no
			// token, so "10-15 thousand" is 25000.
			current += toFloat(w)
		case isIn(englishWords, w):
			current += englishWords[w]
		case isIn(hindiWords, w):
			current += hindiWords[w]
		case isIn(hindiLatin, w) && t.isNumber(end):
			current += hindiLatin[w]
		case isIn(wholeFractions, w):
			current += wholeFractions[w]
			scaled = true
		case isIn(prefixFractions, w):
			prefix = prefixFractions[w]
			scaled = true
			if t.isScale(end + 1) { // "Sava lakh" is 1¼ lakh.
				current++
			}
		case w == "a" && t.isScale(end+1) && current == 0:
			current = 1
		case w == "half" && current == 0 && (next == "a" || next == "an") && t.isScale(end+2):
			current, scaled = 0.5, true // "Half a lakh".
			end++
		case w == "half" && current == 0 && t.isScale(end+1):
			current, scaled = 0.5, true
		case w == "and" && next == "a" && after == "half" && current != 0:
			current, scaled = current+0.5, true
			end += 2
		case w == "and" && next == "half" && current != 0:
			current, scaled = current+0.5, true
			end++
		case w == "and" && t.isNumber(end+1) && (current != 0 || total != 0):
			// "Two thousand and eighty".
		case w == "point" && (startsWithDigit(next) || isIn(englishWords, next)):
			// Known bug, as in Python: only digits and zero to nine count as decimals. In
			// "sixteen point twenty five lakh" there are none, so twenty and five are added
			// to the sixteen: 41 lakh. Nor does a stop after the decimals end the amount.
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
				// The conversion keeps Go from adding and multiplying in one step, which it
				// may on some processors and which rounds otherwise.
				total += float64(current * scales[w])
				current = 0
				scaled = true
			}
		default:
			return total + current + prefix, scaled, end
		}
		end++
		if t[end-1].stop {
			break
		}
	}
	return total + current + prefix, scaled, end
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
	f, _ := strconv.ParseFloat(PlainDigits(raw), 64)
	return f
}

// round2 is Python's round(f, 2): the two decimals nearest to the exact value of f, the
// even one of two as near. math.Round(f*100)/100 is not, as f*100 is itself rounded.
func round2(f float64) float64 {
	f, _ = strconv.ParseFloat(strconv.FormatFloat(f, 'f', 2, 64), 64)
	return f
}

// PlainDigits is raw without its commas and with ASCII digits. Python's \d, int and float
// take the digits of every script.
func PlainDigits(raw string) string {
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
