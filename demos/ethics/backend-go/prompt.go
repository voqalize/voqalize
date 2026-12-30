package ethics

import (
	_ "embed"
	"slices"
	"strings"
	"text/template"

	"github.com/voqalize/voqalize/demos/ethics/backend-go/scene"
)

// promptText is the system instruction: who the agent is, how she runs the line, and the
// graph she follows. No fact is written there that the data files do not hold.
//
//go:embed prompt.tmpl
var promptText string

// systemInstruction is the same for every call: what changes is in the note in front of
// what the caller says (note.go), so that the provider can cache the prompt.
var systemInstruction = func() string {
	page := template.Must(template.New("prompt").Option("missingkey=error").Funcs(template.FuncMap{
		"join":  strings.Join,
		"inc":   func(i int) int { return i + 1 },
		"field": func(id string) field { return graph.Fields.of[id] },
	}).Parse(promptText))
	var out strings.Builder
	err := page.Execute(&out, map[string]any{
		"Persona": persona,
		"Company": company.Company,
		"Cues":    scene.PromptLines,
		"Graph":   graph,
		"Common": slices.DeleteFunc(slices.Clone(graph.Fields.ids), func(id string) bool {
			return isCategoryQuestion(id) || id == "review" || id == "noted"
		}),
	})
	if err != nil {
		panic(err)
	}
	return out.String()
}()
