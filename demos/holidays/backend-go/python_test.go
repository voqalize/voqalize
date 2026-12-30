package holidays

import (
	_ "embed"
	"testing"

	"github.com/voqalize/voqalize/go/brainkit/demotest"

	"github.com/voqalize/voqalize/demos/holidays/backend-go/trip"
)

//go:embed testdata/python.json
var pythonJSON []byte

// tables are what Python answers beside its calls: tables() in testdata/inputs.py.
var tables struct {
	TwoLanguages []string `json:"two_languages"`
	Tags         string
	SetLanguage  string `json:"set_language"`
}

var python = demotest.Load(pythonJSON, &tables)

// Every tool with every kind of argument it tells apart, every message of the page, the
// line at the end of a turn, and a redial. With them go the prompts and the tools'
// declarations.
func TestAnswersAsPythonDoes(t *testing.T) { python.Replay(t, demo) }

// No name, day, budget or wish of a traveller, and nothing the planner said to them, may be
// in a log: not from the brain, and not from the SDK on its behalf.
func TestNoWordOfTheVisitorIsLogged(t *testing.T) {
	python.LogsNoWords(t, demo, demotest.SDKNumberTooBig, demotest.SDKUnknownEvent, demotest.SDKRefusedEvent)
}

// withHindi has the planner speak a second language until the test ends.
func withHindi(t *testing.T) (hindi *speaking) {
	hindi = &speaking{Tag: "hi", Name: "Hindi", Voice: "aurivox-1/kasia", GreetingHome: "नमस्ते", GreetingPlan: "नमस्ते", Switched: "अब हिंदी में।"}
	before := persona.Languages
	persona.Languages = append(before[:1:1], hindi)
	t.Cleanup(func() { persona.Languages = before })
	return hindi
}

func TestThePromptForTwoLanguages(t *testing.T) {
	withHindi(t)
	today, _ := trip.ParseDate("2026-12-08")
	for i, l := range persona.Languages {
		demotest.Diff(t, "the prompt in "+l.Name, systemInstruction("plan", l, today), tables.TwoLanguages[i])
	}
	want := "The language tag: " + tables.Tags
	demotest.Diff(t, "the languages", LanguageRequest{}.JSONSchemaFieldDescriptions()["language"], want)
}

// A second language in persona.json turns on the page's toggle and the model's tool. Each
// moves the voice, the recognizer, the page and the prompt together.
func TestASecondLanguage(t *testing.T) {
	hindi := withHindi(t)
	c := demo.Dial(t, demotest.Calls("set_language", map[string]any{"language": "Hindi"}), demotest.Reply("₹2.3 lakh."), demotest.Reply("Hi."))
	first := c.Says("Hindi, please.")
	if len(first.Configured) != 1 || *first.Configured[0].STT.Language != "hi" || *first.Configured[0].TTS.Language != "hi" ||
		len(first.Shown) != 1 || first.Shown[0].Command != "language_changed" || first.Shown[0].Payload["language"] != "hi" {
		t.Errorf("the tool did %+v", first)
	}
	if got := c.Says("How much?").Spoken; len(got) != 1 || got[0] != "₹2,30,000." {
		t.Errorf("an amount in Hindi is %q", got)
	}
	requests := c.Requests()
	if tools := demotest.Declarations(requests[0]); len(tools) != 14 || tools[13].(map[string]any)["description"] != tables.SetLanguage {
		t.Errorf("the tools are %v", tools)
	}
	demotest.Diff(t, "the prompt", demotest.Prompt(requests[1]), systemInstruction("plan", hindi, today()))

	c.Message("ui-event", map[string]any{"event": "language_chosen", "payload": map[string]any{"language": "hi"}})
	if got := c.Settle(); got.Configured != nil || got.Shown != nil {
		t.Errorf("a press on the language of the call did %+v", got)
	}
	c.Message("ui-event", map[string]any{"event": "language_chosen", "payload": map[string]any{"language": "en"}})
	if got := c.Settle(); len(got.Shown) != 1 || len(got.Configured) != 2 || *got.Configured[0].TTS.Language != "en" || *got.Configured[1].Idle.Timeout != sayQuiet {
		t.Errorf("a press did %+v", got)
	}
	if got := c.Idle(1).Spoken; len(got) != 1 || got[0] != "Sure, let's continue in English." {
		t.Errorf("it is told with %q", got)
	}
	c.Says("Hello.")
}
