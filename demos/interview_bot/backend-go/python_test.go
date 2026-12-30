package interviewbot

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
	"github.com/voqalize/voqalize/go/brainkit/kit"
)

//go:embed testdata/python.json
var pythonJSON []byte

// tables are what the Python brain answers beside its calls: tables() in
// testdata/inputs.py.
var tables struct {
	Texts []struct {
		Value json.RawMessage
		Text  string
	}
	Cuts    []struct{ Text, Cut string }
	Prompts []struct {
		Init json.RawMessage
		// One of these: the prompt after the base, or why there is none.
		Prompt, Error string
	}
}

var python = demotest.Load(pythonJSON, &tables)

// Both tools through whole interviews: what the rail shows, what the brain says when the
// model did not, and what the model reads back. With them go the greeting, the voice, the
// prompt and the tools' declarations.
func TestAnswersAsPythonDoes(t *testing.T) { python.Replay(t, demo) }

func TestValuesReadAsPythons(t *testing.T) {
	for _, c := range tables.Texts {
		value, err := kit.ParseJSON(c.Value)
		if err != nil {
			t.Fatal(err)
		}
		demotest.Diff(t, string(c.Value), asText(value), c.Text)
	}
}

func TestLongTextsAreCutAsPythons(t *testing.T) {
	for _, c := range tables.Cuts {
		demotest.Diff(t, "a cut text", truncate(c.Text, maxField), c.Cut)
	}
}

// Interviews with every kind of value in every field.
func TestPromptsArePythons(t *testing.T) {
	for i, c := range tables.Prompts {
		iv, err := readInterview(wire.JSON(c.Init))
		if err != nil {
			t.Fatal(err)
		}
		name := fmt.Sprintf("prompt %d", i)
		got, err := systemInstruction(iv)
		if err != nil {
			demotest.Diff(t, name+": the error", err.Error(), c.Error)
			continue
		}
		demotest.Diff(t, name, strings.TrimPrefix(got, systemBase), c.Prompt)
	}
}

// Logs are kept for months. Nothing in them may say what the person or the assistant said.
func TestTheLogHoldsNoWords(t *testing.T) { python.LogsNoWords(t, demo, demotest.SDKRefusedCall) }
