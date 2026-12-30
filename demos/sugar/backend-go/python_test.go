package sugar

import (
	_ "embed"
	"testing"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
	"github.com/voqalize/voqalize/go/brainkit/kit"
)

//go:embed testdata/python.json
var pythonJSON []byte

// tables are what the Python brain answers beside its calls: tables() in
// testdata/inputs.py.
var tables struct {
	Dumps []struct{ Sent, Written string }
}

var python = demotest.Load(pythonJSON, &tables)

// Every tool with every kind of argument it tells apart and the screen after it, in both
// languages, what the patient does by hand, and the days a page may send. With them go the
// greeting, the prompt and the tools' declarations.
func TestAnswersAsPythonDoes(t *testing.T) { python.Replay(t, demo) }

func TestTheDayIsWrittenAsPythonWritesIt(t *testing.T) {
	if len(tables.Dumps) < 100 {
		t.Fatalf("%d values: too few to tell", len(tables.Dumps))
	}
	for _, v := range tables.Dumps {
		parsed, err := kit.ParseJSON([]byte(v.Sent))
		if err != nil {
			t.Fatal(err)
		}
		demotest.Diff(t, v.Sent, dumps(parsed), v.Written)
	}
}

// Logs are kept for months, and this is a health diary. The lines of the SDK are about
// events, which carry nothing the patient said; that of a refused call, which would hold all
// its arguments, is not among them: see private.
func TestTheLogHoldsNoWords(t *testing.T) {
	python.LogsNoWords(t, demo, demotest.SDKUnknownEvent, demotest.SDKRefusedEvent)
}
