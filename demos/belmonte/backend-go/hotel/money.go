package hotel

import (
	"fmt"
	"math"
	"strings"
)

// Money is US dollars. The app works out the same amounts in the same steps, so both round
// with [cents] after each one.
//
// The conversions to float64 around the products are not idle: without one Go may work out
// x*y+z in a single step on some machines, with another last digit than Python's.

// cents rounds half up to the cent.
func cents(dollars float64) float64 {
	return math.Floor(float64(dollars*100)+0.5+1e-9) / 100
}

func percent(of, pct float64) float64 { return cents(float64(of*pct) / 100) }

// Money is an amount as the app writes it: $1,234.50, and a credit as -$389.00.
func Money(dollars float64) string {
	sign := ""
	if dollars < 0 {
		sign = "-"
	}
	whole, fraction, _ := strings.Cut(fmt.Sprintf("%.2f", math.Abs(cents(dollars))), ".")
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "," + whole[i:]
	}
	return sign + "$" + whole + "." + fraction
}
