package belmonte

import (
	"encoding/json"
	"fmt"
	"strings"

	belmontedata "github.com/voqalize/voqalize/demos/belmonte"
)

// character is who the concierge is. The app reads the same file.
type character struct {
	Name, Role string
	Language   string `json:"default_language"`
	Languages  map[string]speaking
}

// speaking is one language: its voice and the lines that open a call in it.
type speaking struct {
	Name, Voice       string
	Greeting          string
	GreetingCheckedIn string `json:"greeting_checked_in"`
}

// persona speaks one language, and so nothing here can switch it: the brain has no tool
// for that, the app no toggle, and the brain's own lines are English. A second one in the
// file stops the process at its start, until somebody writes all three.
var persona = func() character {
	var c character
	if err := json.Unmarshal(belmontedata.Persona, &c); err != nil {
		panic(fmt.Sprintf("belmonte: persona.json: %v", err))
	}
	if _, ok := c.Languages[c.Language]; !ok || len(c.Languages) != 1 {
		panic("belmonte: persona.json has more than the one language that the brain speaks")
	}
	return c
}()

func (c character) speaking() speaking { return c.Languages[c.Language] }

// greeting opens the call.
func (c character) greeting(guest string, checkedIn bool) string {
	line := c.speaking().Greeting
	if checkedIn {
		line = c.speaking().GreetingCheckedIn
	}
	return strings.NewReplacer("{name}", c.Name, "{guest}", guest).Replace(line)
}
