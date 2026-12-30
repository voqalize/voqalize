package leadqual

import (
	"fmt"
	"math/big"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// Auric's limits, the loan in thousands of rupees as the model gives it.
const (
	minLoanThousands = 3
	maxLoanThousands = 10_000 // 1 crore
	minTenureMonths  = 3
	maxTenureMonths  = 12
)

// eligibility is Auric's verdict on a loan, and the reason in English for the model to
// translate. The rules are here and not in the prompt so that no model does the
// arithmetic.
func eligibility(d CheckEligibility) (eligible bool, reason string) {
	// A model can name any amount, so the rupees must not overflow.
	rupees := new(big.Int).Mul(big.NewInt(int64(d.LoanAmountThousands)), big.NewInt(1000))
	switch {
	case !d.IsJewellery:
		return false, "Auric Gold Finance accepts household gold jewellery only, in line with RBI guidelines. Coins and bars are not eligible."
	case d.LoanAmountThousands < minLoanThousands:
		return false, fmt.Sprintf("Minimum loan amount is 3000 rupees. The requested %d rupees is below the minimum.", rupees)
	case d.LoanAmountThousands > maxLoanThousands:
		return false, fmt.Sprintf("Maximum loan amount is 1 crore rupees. The requested %d rupees exceeds the maximum.", rupees)
	case d.TenureMonths != nil && (*d.TenureMonths < minTenureMonths || *d.TenureMonths > maxTenureMonths):
		return false, fmt.Sprintf("Tenure must be between 3 and 12 months. %d months is outside our range.", *d.TenureMonths)
	}
	return true, fmt.Sprintf("Eligible. %s grams of household ornaments, loan of %d rupees. Final amount confirmed after gold assessment at branch.",
		kit.PyStr(d.GoldWeightGrams), rupees)
}
