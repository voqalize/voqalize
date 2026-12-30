package belmonte

import (
	_ "embed"
	"strings"
	"text/template"

	"github.com/voqalize/voqalize/go/brainkit/kit"

	"github.com/voqalize/voqalize/demos/belmonte/backend-go/hotel"
	"github.com/voqalize/voqalize/demos/belmonte/backend-go/scene"
)

// promptText is the system instruction: who the concierge is, the stay, and how she works
// the app. No price, time or policy is in it: she reads those with her tools.
//
//go:embed prompt.tmpl
var promptText string

var promptPage = template.Must(template.New("prompt").Option("missingkey=error").Funcs(template.FuncMap{
	"join":  strings.Join,
	"lower": kit.Lower,
	"money": hotel.Money,
}).Parse(promptText))

// systemInstruction is the prompt for a scenario. What changes in a call is in the note in
// front of what the guest says (stay.go), so that the provider can cache the prompt.
func systemInstruction(s *hotel.Scenario) string {
	var out strings.Builder
	err := promptPage.Execute(&out, map[string]any{
		"Persona": persona,
		"Hotel":   hotel.Data.Hotel,
		"Guest":   hotel.Data.Guest,
		"Stay":    s,
		"Cues":    scene.PromptLines,
	})
	if err != nil {
		panic(err)
	}
	return out.String()
}
