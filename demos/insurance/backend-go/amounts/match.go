package amounts

import (
	"iter"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Python's patterns look at the characters around a match, (?<!…), (?=…) and \b, which
// Go's regexp cannot, or only for ASCII. So a pattern here is written without them, and
// [matches] asks a function whether what stands around the match is right.
//
// That is the same only if, from the place it starts, a pattern can match in one way:
// Python would go back and try a shorter match when a lookaround fails, and here the
// place is given up. Each pattern says why it has no second way.

// What Python's \w and \s match, for use inside [ ]. \d is \p{Nd}.
const (
	wordChars  = `\p{L}\p{N}_`
	spaceChars = `\t-\r\x1c-\x20\x{85}\p{Z}`
)

// isWordChar is Python's \w for one character.
func isWordChar(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) || r == '_' }

// match is one match of a pattern in a text. Of its groups, 0 is the whole match.
type match struct {
	text string
	at   []int // as FindStringSubmatchIndex gives it, counted from the start of text
}

func (m match) has(group int) bool { return m.at[2*group] >= 0 }

// get is the group's text, "" when it took no part.
func (m match) get(group int) string {
	if !m.has(group) {
		return ""
	}
	return m.text[m.at[2*group]:m.at[2*group+1]]
}

// before is the character just before a group that has matched, and after the one just
// after it. At either end of the text it is [utf8.RuneError], which no class here has.
func (m match) before(group int) rune {
	r, _ := utf8.DecodeLastRuneInString(m.text[:m.at[2*group]])
	return r
}

func (m match) after(group int) rune {
	r, _ := utf8.DecodeRuneInString(m.text[m.at[2*group+1]:])
	return r
}

// matches are Python's re.finditer: the matches of re that fit, one after the other. After
// one that does not fit it looks again from the next character, as Python does, so a match
// may begin inside the one refused. The loop's body may move the end of the match, m.at[1],
// and the search goes on from there. The pattern must not match an empty text or use ^ and \b, which would take the place it
// looks from for the start of the text.
func matches(text string, re *regexp.Regexp, fits func(match) bool) iter.Seq[match] {
	return func(yield func(match) bool) {
		for from := 0; ; {
			at := re.FindStringSubmatchIndex(text[from:])
			if at == nil {
				return
			}
			for i := range at {
				if at[i] >= 0 {
					at[i] += from
				}
			}
			if m := (match{text, at}); fits(m) {
				if !yield(m) {
					return
				}
				from = m.at[1]
			} else {
				_, size := utf8.DecodeRuneInString(text[at[0]:])
				from = at[0] + size
			}
		}
	}
}

// sub is Python's re.sub: it puts to(m) in place of each match m that fits.
func sub(text string, re *regexp.Regexp, fits func(match) bool, to func(match) string) string {
	var out strings.Builder
	written := 0
	for m := range matches(text, re, fits) {
		out.WriteString(text[written:m.at[0]])
		out.WriteString(to(m))
		written = m.at[1]
	}
	out.WriteString(text[written:])
	return out.String()
}

// Digits is s without its commas and with ASCII digits. Python's \d, int and float
// take the digits of every script.
func Digits(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == ',':
			return -1
		case unicode.IsDigit(r):
			return '0' + digitValue(r)
		}
		return r
	}, s)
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
