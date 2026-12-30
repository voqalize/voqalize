package payrollsite

import (
	"slices"

	payrollsitedata "github.com/voqalize/voqalize/demos/payroll_site"
	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// character is who the agent is. The page reads the same file for the avatar and the
// EN / हिंदी toggle. A language added there needs its row in every table of lines.go;
// TestEveryLanguageIsWritten says which are missing.
type character struct {
	Name            string `json:"display_name"`
	Role            string
	HindiForms      string            `json:"hindi_forms"` // the gender of first-person verbs
	Voices          map[string]string // by language
	Languages       []struct{ Code, Label string }
	DefaultLanguage string `json:"default_language"`
}

var persona = load[character](payrollsitedata.Persona)

// tag is a language the character speaks, from a tag ("hi") or a name ("Hindi"), and the
// default for anything else: a stale page must still get a call.
func (c character) tag(said string) string {
	said = kit.Lower(kit.Strip(said))
	for _, l := range c.Languages {
		if said == l.Code || said == kit.Lower(l.Label) {
			return l.Code
		}
	}
	return c.DefaultLanguage
}

func (c character) speaks(tag string) bool { return c.languageName(tag) != "" }

func (c character) languageName(tag string) string {
	i := slices.IndexFunc(c.Languages, func(l struct{ Code, Label string }) bool { return l.Code == tag })
	if i < 0 {
		return ""
	}
	return c.Languages[i].Label
}
