package kit

// The character sets are Python 3.12's own (pytables.go), not package unicode's. The
// two draw their classes differently: \w takes a fraction and not a vowel sign, and
// U+001C is a space. And Go's follow the Unicode version of the Go release, so an
// upgrade would change what the model reads.

// in reports whether r is in one of the ranges, which are in order.
func in(ranges [][2]rune, r rune) bool {
	lo, hi := 0, len(ranges)
	for lo < hi {
		mid := (lo + hi) / 2
		if ranges[mid][1] < r {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return lo < len(ranges) && ranges[lo][0] <= r
}

func isSpace(r rune) bool     { return in(spaces, r) }
func isLetter(r rune) bool    { return in(letters, r) }
func isWordChar(r rune) bool  { return in(wordChars, r) }
func isPrintable(r rune) bool { return !in(unprintable, r) }
