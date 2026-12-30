package insurance

import (
	_ "embed"
	"strings"
	"text/template"

	insurancedata "github.com/voqalize/voqalize/demos/insurance"
	"github.com/voqalize/voqalize/go/brainkit/kit"

	"github.com/voqalize/voqalize/demos/insurance/backend-go/rating"
)

// promptText is the system instruction: who the agent is, her three jobs, and the facts.
// No fact is written there that the data files do not hold.
//
//go:embed prompt.tmpl
var promptText string

// systemInstruction is the same for every call, so that the provider can cache it. What
// changes is in the notes between the turns.
var systemInstruction = func() string {
	page := template.Must(template.New("prompt").Option("missingkey=error").Funcs(template.FuncMap{
		"rupees": rating.Rupees,
	}).Parse(promptText))
	var out strings.Builder
	err := page.Execute(&out, map[string]any{
		"Persona":     persona,
		"Languages":   list(persona.Languages, " and ", func(l speaking) string { return l.Label }),
		"Customer":    customer,
		"Policies":    policies,
		"Products":    rating.Products,
		"AddonCopy":   addonCopy,
		"Cities":      rating.Cities,
		"ClaimForm":   claimFormOutline(),
		"Network":     network,
		"ClaimsGuide": kit.PyRepr(parse(insurancedata.ClaimsGuide)), // as Python prints it
	})
	if err != nil {
		panic(err)
	}
	return out.String()
}()
