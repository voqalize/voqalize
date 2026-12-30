package insurance

import (
	"slices"

	insurancedata "github.com/voqalize/voqalize/demos/insurance"
	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// speaking is a language the call can be in: both speech legs and the voice.
type speaking struct{ Code, Label, Voice, STT, TTS string }

// persona is who the agent is. The page reads the same file for the avatar and the
// EN / हिंदी toggle. A language added there needs its row in every table of lines.go;
// TestEveryLanguageIsWritten says which are missing.
var persona = load[struct {
	Name            string
	Names           map[string]string // the name as written in each language
	Role, Gender    string
	Languages       []speaking
	DefaultLanguage string `json:"default_language"`
}](insurancedata.Persona)

var languageCodes = func() (codes []string) {
	for _, l := range persona.Languages {
		codes = append(codes, l.Code)
	}
	return codes
}()

// languageOf is the language that the page's tag names ("hi", "HI-in"), and the default for
// anything else: a stale page must still get a call.
func languageOf(tag string) string {
	code := []rune(kit.Lower(kit.Strip(tag)))
	if code := string(code[:min(2, len(code))]); isLanguage(code) {
		return code
	}
	return persona.DefaultLanguage
}

func isLanguage(code string) bool { return slices.Contains(languageCodes, code) }

// speakingOf is the language with a code that isLanguage.
func speakingOf(code string) speaking {
	return persona.Languages[slices.Index(languageCodes, code)]
}
