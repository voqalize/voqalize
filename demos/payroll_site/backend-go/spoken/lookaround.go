package spoken

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Python's patterns look at the characters around a match, (?<!…) and (?!…), which Go's
// regexp cannot. So a pattern here is written without them, and [sub] asks a function
// whether what stands around the match is right.
//
// That is the same only if, from the place it starts, a pattern can match in one way:
// Python would go back and try a shorter match when a lookaround fails, and here the
// place is given up. Each pattern says why it has no second way.

// What Python's \w and \s match, for use inside [ ]. In Go they are ASCII only, and so
// are \d, which is \p{Nd} here, and \b, for which there is [match.standsAlone].
const (
	wordChars  = `\p{L}\p{N}_`
	spaceChars = `\t-\r\x1c-\x20\x{85}\p{Z}`
)

// isWordChar is Python's \w for one character.
func isWordChar(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) || r == '_' }

// match is one match of a pattern, in the text it was found in. Its methods take the
// name of a group, or "" for the whole match.
type match struct {
	re   *regexp.Regexp
	text string
	at   []int // as FindStringSubmatchIndex gives it, counted from the start of text
}

func (m match) span(group string) (start, end int) {
	i := 0
	if group != "" {
		i = m.re.SubexpIndex(group)
	}
	return m.at[2*i], m.at[2*i+1]
}

// has reports whether the group took part in the match.
func (m match) has(group string) bool {
	start, _ := m.span(group)
	return start >= 0
}

// get is the group's text, "" when it took no part.
func (m match) get(group string) string {
	if !m.has(group) {
		return ""
	}
	start, end := m.span(group)
	return m.text[start:end]
}

// before is the character just before a group that has matched, and after the one just
// after it. At either end of the text it is [utf8.RuneError], which no class here has.
func (m match) before(group string) rune {
	start, _ := m.span(group)
	r, _ := utf8.DecodeLastRuneInString(m.text[:start])
	return r
}

func (m match) after(group string) rune {
	_, end := m.span(group)
	r, _ := utf8.DecodeRuneInString(m.text[end:])
	return r
}

// standsAlone is \b on both sides of a group that is a word, true when it has not matched.
func (m match) standsAlone(group string) bool {
	return !m.has(group) || !isWordChar(m.before(group)) && !isWordChar(m.after(group))
}

// sub is Python's re.sub: it puts to(m) in place of each match m that fits. After one
// that does not fit it looks again from the next character, as Python does, so a match
// may begin inside the one refused. The pattern must not match an empty text or use ^
// and \b, which would take the place it looks from for the start of the text.
func sub(text string, re *regexp.Regexp, fits func(match) bool, to func(match) string) string {
	var out strings.Builder
	written, from := 0, 0
	for {
		at := re.FindStringSubmatchIndex(text[from:])
		if at == nil {
			break
		}
		for i := range at {
			if at[i] >= 0 {
				at[i] += from
			}
		}
		m := match{re, text, at}
		if !fits(m) {
			_, size := utf8.DecodeRuneInString(text[at[0]:])
			from = at[0] + size
			continue
		}
		out.WriteString(text[written:at[0]])
		out.WriteString(to(m))
		written, from = at[1], at[1]
	}
	out.WriteString(text[written:])
	return out.String()
}
