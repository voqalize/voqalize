package holidays

import (
	_ "embed"
	"slices"
	"strings"
	"text/template"
	"time"

	"github.com/voqalize/voqalize/go/brainkit/kit"

	"github.com/voqalize/voqalize/demos/holidays/backend-go/scene"
	"github.com/voqalize/voqalize/demos/holidays/backend-go/trip"
)

// promptText is the system instruction: who the planner is, what she can sell, how she
// leads and how she works the page. No price is in it: she reads those with her tools.
//
//go:embed prompt.tmpl
var promptText string

var promptPage = template.Must(template.New("prompt").Option("missingkey=error").Funcs(template.FuncMap{
	"lower": kit.Lower,
	"date":  trip.Date,
}).Parse(promptText))

// systemInstruction is the prompt for a call that is on a page, "home" or the trip
// builder, in a language. What changes in a call is in the note in front of what the
// visitor says (note.go), so that the provider can cache the prompt.
func systemInstruction(page string, l *speaking, today time.Time) string {
	var out strings.Builder
	err := promptPage.Execute(&out, map[string]any{
		"Persona":      persona,
		"Speaking":     l,
		"HasHindi":     slices.ContainsFunc(persona.Languages, func(l *speaking) bool { return l.Tag == "hi" }),
		"Home":         page == "home",
		"Today":        today,
		"Origins":      trip.Origins,
		"Destinations": trip.Destinations,
		"Cues":         scene.PromptLines,
	})
	if err != nil {
		panic(err)
	}
	return out.String()
}
