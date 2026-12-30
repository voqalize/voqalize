package spoken

import (
	"fmt"
	"strings"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// Note tells the model what the amounts are that the traveller said in words, with a scale
// or as a range ("one and a half lakh" = 150000), so that the budget it passes is the one
// they said. It is "" when there are none.
//
// Known bug, as in Python: it does not ask what a range is of, so "2 to 3 nights" is "2 to
// 3 rupees" here.
func Note(text string) string {
	var said []amount
	for _, a := range amounts(text) {
		if a.scaled || a.ranged {
			said = append(said, a)
		}
	}
	if said == nil {
		return ""
	}
	var parts []string
	for i := 0; i < len(said); i++ {
		a := said[i]
		about := ""
		if a.approx {
			about = "about "
		}
		part := "'" + a.said + "' = " + about + wholeNumber(a.value)
		if a.ranged && i+1 < len(said) && said[i+1].said == a.said {
			i++ // The other end, said in the same words.
			part += " to " + wholeNumber(said[i].value) + " rupees (a range)"
		} else {
			part += " rupees"
		}
		parts = append(parts, part)
	}
	return "[Amounts they said, in rupees: " + strings.Join(parts, "; ") + ".]"
}

// What a traveller could mean by a budget, in rupees. The cheapest holiday sold is about
// ₹16,000 a head, and the dearest, for nine people, is well under a crore.
const (
	lowestBudget  = 5_000
	highestBudget = 1_00_00_000
)

func isBudget(rupees float64) bool { return lowestBudget <= rupees && rupees <= highestBudget }

// Implausible is "" when budget is one a traveller could mean, or 0, which is "not given".
// Otherwise it is what the model must do before it uses the budget: confirm it, with the
// amount they seem to have said if there is just one. Heard is their turns, newest first,
// and the newest that has a possible budget in it decides.
func Implausible(budget int, heard []string) string {
	if budget == 0 || isBudget(float64(budget)) {
		return ""
	}
	var fits []amount
	for _, turn := range heard {
		for _, a := range amounts(turn) {
			if isBudget(a.value) {
				fits = append(fits, a)
			}
		}
		if fits != nil {
			break
		}
	}
	ask, hint := "Sorry, what budget was that?", ""
	if len(fits) == 1 {
		ask = "Just to check, " + sayBack(fits[0].value) + ", right?"
		hint = fmt.Sprintf(" From their words ('%s') it sounds like %s.", fits[0].said, kit.Rupees(fits[0].value))
	}
	return fmt.Sprintf("Not done: a budget of %s is not one a traveller means; do not use it."+
		`%s Confirm it back in a few words first (e.g. "%s"), then call again `+
		"with the rupees they confirm.", kit.Rupees(float64(budget)), hint, ask)
}

// sayBack is an amount as the planner says it back: ₹1.5 lakh, ₹1 crore, ₹15,000.
func sayBack(rupees float64) string {
	size, scale := 1e5, " lakh"
	if rupees >= 1e7 {
		size, scale = 1e7, " crore"
	}
	if rupees < size {
		return kit.Rupees(rupees)
	}
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("₹%.2f", rupees/size), "0"), ".") + scale
}
