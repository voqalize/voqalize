package holidays

import (
	"encoding/json"
	"fmt"
	"strings"

	holidaysdata "github.com/voqalize/voqalize/demos/holidays"
	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// character is who the trip planner is. The page reads the same file.
type character struct {
	Name, Role string
	Default    string `json:"default_language"`
	Languages  languages
}

// languages are the ones she speaks, in the order of the file.
type languages []*speaking

// speaking is one language: its tag, its voice, and her lines in it.
type speaking struct {
	Tag          string `json:"-"`
	Name, Voice  string
	GreetingHome string `json:"greeting_home"`
	GreetingPlan string `json:"greeting_plan"`
	Switched     string // said after a press on the page's toggle
}

func (ls *languages) UnmarshalJSON(b []byte) error {
	byTag := map[string]*speaking{}
	if err := json.Unmarshal(b, &byTag); err != nil {
		return err
	}
	order, err := kit.ParseJSON(b)
	if err != nil {
		return err
	}
	for _, l := range *order.(*kit.Dict) {
		s := byTag[l.Key.(string)]
		s.Tag = l.Key.(string)
		*ls = append(*ls, s)
	}
	return nil
}

var persona = func() (c character) {
	if err := json.Unmarshal(holidaysdata.Persona, &c); err != nil {
		panic(fmt.Sprintf("holidays: persona.json: %v", err))
	}
	if c.speaking(c.Default).Tag != c.Default {
		panic("holidays: persona.json: default_language is not one of its languages")
	}
	return c
}()

// speaking is the language with a tag ("hi") or a name ("Hindi"), and the default for
// anything else: a stale page must still get a call.
func (c character) speaking(said string) *speaking {
	said = kit.Lower(kit.Strip(said))
	usual := c.Languages[0]
	for _, l := range c.Languages {
		if said == l.Tag || said == kit.Lower(l.Name) {
			return l
		}
		if l.Tag == c.Default {
			usual = l
		}
	}
	return usual
}

// greeting opens a call that begins on a page.
func (c character) greeting(l *speaking, page string) string {
	line := l.GreetingPlan
	if page == "home" {
		line = l.GreetingHome
	}
	return strings.ReplaceAll(line, "{name}", c.Name)
}
