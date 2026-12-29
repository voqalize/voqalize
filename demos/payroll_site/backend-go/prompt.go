package payrollsite

import (
	_ "embed"
	"fmt"
	"strconv"
	"strings"
	"text/template"

	"github.com/voqalize/voqalize/go/brainkit/kit"

	"github.com/voqalize/voqalize/demos/payroll_site/backend-go/scene"
)

// promptText is the system instruction: who the agent is, its three jobs, how it drives
// the page, and the facts. No fact is written there that the data files do not hold.
//
//go:embed prompt.tmpl
var promptText string

// systemInstruction is the same for every call: what changes is in the note in front of
// what the visitor says (screen.go), so that the provider can cache the prompt.
var systemInstruction = func() string {
	page := template.Must(template.New("prompt").Option("missingkey=error").Funcs(template.FuncMap{
		"join":      strings.Join,
		"plan":      planOf,
		"rupees":    rupees,
		"thousands": thousands,
	}).Parse(promptText))
	var out strings.Builder
	err := page.Execute(&out, map[string]any{
		"Persona":      persona,
		"Cues":         scene.PromptLines,
		"Brand":        product.Brand,
		"Modules":      product.Modules,
		"Plans":        product.Plans,
		"Rules":        product.Rules,
		"PricingNotes": site.PricingPage.Notes,
		"Customers":    product.Customers,
		"Tax":          product.Tax,
		"TaxSections":  ordered(product.Tax.Sections),
		"TaxExample":   taxExample,
		"Pains":        site.Lead.Pains,
		"CurrentTools": site.Lead.CurrentTools,
		"Reps":         site.Calendar.Reps,
	})
	if err != nil {
		panic(err)
	}
	return out.String()
}()

// rupees writes an amount with Indian grouping: ₹1,25,000.
func rupees(amount any) string {
	switch amount := amount.(type) {
	case int:
		return kit.Rupees(float64(amount))
	case float64:
		return kit.Rupees(amount)
	}
	panic(fmt.Sprintf("payroll_site: %T is no amount", amount))
}

// thousands writes a count in groups of three: 1,000.
func thousands(n int) string {
	if n < 1000 {
		return strconv.Itoa(n)
	}
	return fmt.Sprintf("%s,%03d", thousands(n/1000), n%1000)
}
