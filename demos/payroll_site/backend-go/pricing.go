package payrollsite

import (
	"fmt"
	"slices"
	"strings"
)

// Paynora's price for a team: the plan and the per-employee maths, line by line. The
// page's calculator is frontend/src/lib/pricing.ts, and content/pricing_cases.json holds
// both to the same numbers, so that the agent says what the screen shows.

// Billing is how a team pays.
type Billing string

const (
	Monthly Billing = "monthly"
	Annual  Billing = "annual"
)

// JSONSchemaEnum lists the ways, for the model.
func (Billing) JSONSchemaEnum() []any { return []any{Monthly, Annual} }

// line is one line of the breakdown. key is what the {line:} cue calls it.
type line struct {
	key, label string
	amount     int
	note       string
}

// quote is a price. With no plan it is a custom one, above the largest plan.
type quote struct {
	headcount      int
	modules        []string
	billing        Billing
	filing         bool
	plan, planName string
	why            []string // why this plan and no cheaper one

	rate, base, minimum int
	minimumApplies      bool
	subscription        int
	filingFee           int
	monthly             int // before the discount and GST
	discount            int
	monthlyNet          int
	gst, monthlyTotal   int
	setupFee            int
	setupWaived         bool
	setupDue, setupGST  int
	annualTotal         int
	lines               []line
}

// percent is pct of amount in whole rupees, half up, as the page does it.
func percent(amount, pct int) int { return (amount*pct*100 + 5000) / 10000 }

// filingAddon is the statutory filing service.
var filingAddon = product.Rules.Addons[slices.IndexFunc(product.Rules.Addons, func(a addon) bool { return a.ID == "filing" })]

// choosePlan is the cheapest plan that covers the headcount, the modules and the filing
// service, and why in words. It is "" above the largest plan.
func choosePlan(headcount int, modules []string, filing bool) (id string, why []string) {
	need := 0
	for _, m := range modules {
		rank := slices.Index(planIDs, moduleOf(m).MinPlan)
		if rank > 0 {
			why = append(why, fmt.Sprintf("%s needs %s or above", moduleOf(m).Name, product.Plans[rank].Name))
		}
		need = max(need, rank)
	}
	if filing {
		first := slices.IndexFunc(planIDs, func(id string) bool { return slices.Contains(filingAddon.AvailableOn, id) })
		why = append(why, fmt.Sprintf("the filing service is on %s and above", product.Plans[first].Name))
		need = max(need, first)
	}
	for i, p := range product.Plans[need:] {
		if headcount > p.MaxEmployees {
			continue
		}
		if i > 0 {
			why = append(why, fmt.Sprintf("%d employees is above the %s limit", headcount, product.Plans[need].Name))
		}
		return p.ID, why
	}
	return "", why
}

// newQuote is the price of a team. Modules that do not exist are left out.
func newQuote(headcount int, modules []string, billing Billing, filing bool) quote {
	q := quote{headcount: headcount, billing: billing, filing: filing}
	for _, m := range modules {
		if isModule(m) && !slices.Contains(q.modules, m) {
			q.modules = append(q.modules, m)
		}
	}
	q.plan, q.why = choosePlan(headcount, q.modules, filing)
	if q.plan == "" {
		return q
	}
	chosen, rules := planOf(q.plan), product.Rules
	q.planName = chosen.Name
	q.rate = chosen.Price
	q.base = headcount * q.rate
	q.minimum = chosen.Minimum
	q.minimumApplies = q.base < q.minimum
	q.subscription = max(q.base, q.minimum)
	if filing {
		q.filingFee = headcount * filingAddon.Price
	}
	q.monthly = q.subscription + q.filingFee
	if billing == Annual {
		q.discount = percent(q.monthly, rules.AnnualDiscountPct)
	}
	q.monthlyNet = q.monthly - q.discount
	q.gst = percent(q.monthlyNet, rules.GSTPct)
	q.monthlyTotal = q.monthlyNet + q.gst
	q.setupFee = chosen.SetupFee
	q.setupWaived = billing == Annual && rules.SetupFeeWaived && q.setupFee > 0
	if !q.setupWaived {
		q.setupDue = q.setupFee
	}
	q.setupGST = percent(q.setupDue, rules.GSTPct)
	annualNet := q.monthlyNet * 12
	q.annualTotal = annualNet + percent(annualNet, rules.GSTPct)
	q.lines = q.breakdown()
	return q
}

func (q quote) breakdown() []line {
	minimum := "not applied: you are above it"
	if q.minimumApplies {
		minimum = "applies: your fee is the minimum"
	}
	out := []line{
		{"base", fmt.Sprintf("%d employees × %s", q.headcount, rupees(q.rate)), q.base, q.planName + " plan"},
		{"minimum", "Plan minimum " + rupees(q.minimum), q.subscription, minimum},
	}
	if q.filing {
		out = append(out, line{"filing", fmt.Sprintf("Filing service, %d × %s", q.headcount, rupees(filingAddon.Price)), q.filingFee, "add-on"})
	}
	out = append(out, line{"subtotal", "Monthly fee", q.monthly, "before GST"})
	if q.billing == Annual {
		out = append(out, line{"discount", fmt.Sprintf("Annual billing, %d%% off", product.Rules.AnnualDiscountPct), -q.discount, rupees(q.monthlyNet) + " a month"})
	}
	out = append(out,
		line{"gst", fmt.Sprintf("GST %d%%", product.Rules.GSTPct), q.gst, "on the monthly fee"},
		line{"total", "Monthly total with GST", q.monthlyTotal, ""})
	if q.billing == Annual {
		out = append(out, line{"annual", "Billed yearly, with GST", q.annualTotal, "12 months"})
	}
	setup := line{"setup", "One-time setup fee", q.setupDue, ""}
	switch {
	case q.setupFee == 0:
		setup.note = "none on this plan"
	case q.setupWaived:
		setup.note = "waived on annual billing"
	default:
		setup.note = fmt.Sprintf("plus %s GST, waived if you pay annually", rupees(q.setupGST))
	}
	return append(out, setup)
}

// String is the maths as the model reads it: every line, in order.
func (q quote) String() string {
	if q.plan == "" {
		return fmt.Sprintf("%d employees: %s", q.headcount, product.Rules.AboveMaxEmployees)
	}
	var out strings.Builder
	out.WriteString("Plan: " + q.planName)
	if len(q.why) > 0 {
		out.WriteString(" (" + strings.Join(q.why, "; ") + ")")
	}
	for i, l := range q.lines {
		between := "; "
		if i == 0 {
			between = ". "
		}
		out.WriteString(between + l.label + " = " + rupees(l.amount))
		if l.note != "" {
			out.WriteString(" (" + l.note + ")")
		}
	}
	out.WriteString(". Prices exclude GST unless the line says so.")
	return out.String()
}
