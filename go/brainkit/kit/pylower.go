package kit

import (
	"strings"
	"unicode/utf8"
)

// Lower is Python's s.lower(). strings.ToLower turns İ into i, where Python keeps its
// dot as a second character, and makes every capital sigma σ, where Python writes ς at
// the end of a word. Which letters have a small one is Python 3.12's own (pytables.go).
func Lower(s string) string {
	if isASCII(s) {
		return strings.ToLower(s)
	}
	return convert(s, lowered, loweredLong, func(at int) rune {
		if endsWord(s, at) {
			return 'ς'
		}
		return 'σ'
	})
}

// Casefold is Python's s.casefold(), for comparing words whatever their case: Lower,
// and ß is ss. [strings.EqualFold] does not know that one.
func Casefold(s string) string {
	if isASCII(s) {
		return strings.ToLower(s)
	}
	return convert(s, folded, foldedLong, func(int) rune { return 'σ' })
}

// Fields is Python's s.split(). [strings.Fields] does not split at U+001C to U+001F.
func Fields(s string) []string { return strings.FieldsFunc(s, isSpace) }

// shift is a run of characters that change alike: from first to last, every step-th one
// becomes itself plus add.
type shift struct{ first, last, step, add rune }

// convert changes the characters of s that are in one of the two tables, and a capital
// sigma at byte at into sigma(at). A byte that is not UTF-8, as in a lone surrogate, is
// left as it is.
func convert(s string, one []shift, long map[rune]string, sigma func(at int) rune) string {
	var out strings.Builder
	out.Grow(len(s))
	for at := 0; at < len(s); {
		r, size := utf8.DecodeRuneInString(s[at:])
		switch {
		case r == utf8.RuneError:
			out.WriteString(s[at : at+size])
		case r == 'Σ':
			out.WriteRune(sigma(at))
		case long[r] != "":
			out.WriteString(long[r])
		default:
			out.WriteRune(shifted(one, r))
		}
		at += size
	}
	return out.String()
}

// shifted is what r becomes, which is r when no run has it.
func shifted(runs []shift, r rune) rune {
	lo, hi := 0, len(runs)
	for lo < hi {
		mid := (lo + hi) / 2
		if runs[mid].last < r {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	if lo < len(runs) && runs[lo].first <= r && (r-runs[lo].first)%runs[lo].step == 0 {
		return r + runs[lo].add
	}
	return r
}

// endsWord reports whether the capital sigma at byte at is the last letter of a word: a
// cased character comes before it and none after, not counting those in between that
// caseIgnorable has, such as an apostrophe or an accent.
func endsWord(s string, at int) bool {
	ignorable := func(r rune) bool { return in(caseIgnorable, r) }
	before := strings.TrimRightFunc(s[:at], ignorable)
	after := strings.TrimLeftFunc(s[at+len("Σ"):], ignorable)
	last, _ := utf8.DecodeLastRuneInString(before)
	next, _ := utf8.DecodeRuneInString(after)
	return in(cased, last) && !in(cased, next)
}

func isASCII(s string) bool {
	for i := range len(s) {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}
