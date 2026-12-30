package servicing

import (
	_ "embed"
	"testing"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
)

//go:embed testdata/python.json
var pythonJSON []byte

// tables are what the Python brain answers beside its calls: tables() in
// testdata/inputs.py.
var tables struct {
	Upper []struct{ Text, Upper string }
}

var python = demotest.Load(pythonJSON, &tables)

// Every tool with every kind of argument it tells apart, on cases the board has whole, in
// part and not at all, and the console after it; everything the advisor does by hand; and the
// boards a page may send. With them go the greeting, the voice, the prompt and the tools'
// declarations.
func TestAnswersAsPythonDoes(t *testing.T) { python.Replay(t, demo) }

func TestReferencesAreWrittenAsPythonWritesThem(t *testing.T) {
	if len(tables.Upper) < 100 {
		t.Fatalf("%d texts: too few to tell", len(tables.Upper))
	}
	for _, c := range tables.Upper {
		if got := upper(c.Text); got != c.Upper {
			t.Errorf("%q is written %q, want %q", c.Text, got, c.Upper)
		}
	}
}

// Logs are kept for months. Nothing in them may say what anyone said, or wrote on a case.
func TestTheLogHoldsNoWords(t *testing.T) {
	python.LogsNoWords(t, demo, demotest.SDKRefusedCall, demotest.SDKUnknownEvent, demotest.SDKRefusedEvent)
}
