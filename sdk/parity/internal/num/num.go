// Package num compares numbers as JSON writes them, by their exact value: 1
// is 1.0 and 10e-1, 9007199254740993 is not 9007199254740992 (a float64
// cannot tell them apart), and -0.0 is not 0.
package num

import (
	"math/big"
	"regexp"
	"strings"
)

var number = regexp.MustCompile(`^(-?)(\d+)(?:\.(\d+))?(?:[eE]([+-]?\d+))?$`)

// plainDigits is how many digits Canonical writes without an exponent.
const plainDigits = 40

// Canonical is the one spelling of a number's value: two numbers are equal
// exactly when their Canonical forms are. Zero keeps its sign. What is not a
// JSON number (Python's NaN and Infinity) stays as it is.
func Canonical(s string) string {
	m := number.FindStringSubmatch(s)
	if m == nil {
		return s
	}
	sign, whole, fraction := m[1], m[2], m[3]
	digits := strings.TrimLeft(whole+fraction, "0")
	if digits == "" {
		return sign + "0"
	}
	exp := new(big.Int)
	if m[4] != "" {
		exp.SetString(strings.TrimPrefix(m[4], "+"), 10)
	}
	exp.Sub(exp, big.NewInt(int64(len(fraction))))
	short := strings.TrimRight(digits, "0")
	exp.Add(exp, big.NewInt(int64(len(digits)-len(short))))
	if exp.IsInt64() {
		switch e := exp.Int64(); {
		case e >= 0 && e <= plainDigits:
			return sign + short + strings.Repeat("0", int(e))
		case e < 0 && e >= -plainDigits:
			if at := len(short) + int(e); at > 0 {
				return sign + short[:at] + "." + short[at:]
			}
			return sign + "0." + strings.Repeat("0", -int(e)-len(short)) + short
		}
	}
	return sign + short + "e" + exp.String()
}

// Equal says whether two numbers have the same value.
func Equal(a, b string) bool { return Canonical(a) == Canonical(b) }
