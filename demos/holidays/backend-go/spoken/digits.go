package spoken

import (
	"math"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Python's \d, isdigit, int and float take the digits of every script, and Go's strconv
// only ASCII ones.

// Int is the number that s is, when s is digits and nothing else: no sign, space or comma.
// It is not ok for a number too large for an int.
func Int(s string) (n int, ok bool) {
	if strings.ContainsFunc(s, func(r rune) bool { return !unicode.IsDigit(r) }) {
		return 0, false
	}
	n, err := strconv.Atoi(plainDigits(s))
	if err != nil {
		return 0, false
	}
	return n, true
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

// wholeNumber is Python's f"{f:.0f}".
func wholeNumber(f float64) string {
	if math.IsInf(f, 0) {
		return "inf" // Go's is +Inf.
	}
	return strconv.FormatFloat(f, 'f', 0, 64)
}

// plainDigits is raw without its commas and with ASCII digits.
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
