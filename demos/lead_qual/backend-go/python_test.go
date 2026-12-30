package leadqual

import (
	_ "embed"
	"encoding/json"
	"testing"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
	"github.com/voqalize/voqalize/go/brainkit/kit"
)

//go:embed testdata/python.json
var pythonJSON []byte

// tables are what the Python brain answers beside its calls: tables() in
// testdata/inputs.py.
var tables struct {
	Languages []struct {
		Form     json.RawMessage
		Language Language
	}
	Eligibility []struct {
		CheckEligibility
		Verdict string
	}
}

var python = demotest.Load(pythonJSON, &tables)

// Every tool with every kind of argument it tells apart, and the opening of a call in
// every language and from every state. With them go the prompt and the tools'
// declarations.
func TestAnswersAsPythonDoes(t *testing.T) { python.Replay(t, demo) }

func TestCallsStartInPythonsLanguage(t *testing.T) {
	for _, c := range tables.Languages {
		form, err := kit.ParseJSON(c.Form)
		if err != nil {
			t.Fatal(err)
		}
		if got := languageFor(*form.(*kit.Dict)); got != c.Language {
			t.Errorf("%s starts in %s, want %s", c.Form, got, c.Language)
		}
	}
}

func TestEligibilityIsPythons(t *testing.T) {
	for _, c := range tables.Eligibility {
		eligible, reason := eligibility(c.CheckEligibility)
		got := kit.PyRepr(kit.Dict{{"eligible", eligible}, {"reason", reason}})
		demotest.Diff(t, kit.PyRepr(c.Verdict), got, c.Verdict)
	}
}

// Logs are kept for months. Nothing in them may say what the person or the assistant said.
func TestTheLogHoldsNoWords(t *testing.T) { python.LogsNoWords(t, demo, demotest.SDKRefusedCall) }
