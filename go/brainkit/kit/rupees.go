package kit

import (
	"math"
	"strconv"
	"strings"
)

// Rupees writes an amount in whole rupees with Indian grouping: 125999 is "₹1,25,999".
// A half goes to the even number, as in Python's round. It is inr in payroll_site and
// ethics and money in holidays; insurance has two of its own, which round otherwise.
func Rupees(amount float64) string {
	digits := strconv.FormatFloat(math.Abs(math.RoundToEven(amount)), 'f', 0, 64)
	sign := ""
	if math.RoundToEven(amount) < 0 {
		sign = "-"
	}
	if len(digits) <= 3 {
		return sign + "₹" + digits
	}
	head, tail := digits[:len(digits)-3], digits[len(digits)-3:]
	var groups []string
	for ; len(head) > 2; head = head[:len(head)-2] {
		groups = append([]string{head[len(head)-2:]}, groups...)
	}
	return sign + "₹" + strings.Join(append(append([]string{head}, groups...), tail), ",")
}
