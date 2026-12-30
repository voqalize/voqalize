package ethics

import (
	_ "embed"
	"encoding/json"
	"testing"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
	"github.com/voqalize/voqalize/go/brainkit/kit"
)

//go:embed testdata/edges.json
var edgesJSON []byte

// edges are what Python answers where its answer changes: edges() in testdata/inputs.py.
var edges struct{ Short, Evidence []demotest.Case }

func init() { demotest.LoadEdges(edgesJSON, &edges) }

// A long answer is cut at 80 characters, whatever the letters: Python counts no bytes.
func TestAnswersAreCutAsPythonCutsThem(t *testing.T) {
	for _, c := range edges.Short {
		var answer json.RawMessage
		var want string
		c.Scan(t, &answer, &want)
		value, err := kit.ParseJSON(answer)
		if err != nil {
			t.Fatal(err)
		}
		demotest.Diff(t, string(answer), short(value), want)
	}
}

func TestReasonsAboutEvidenceArePythons(t *testing.T) {
	for _, c := range edges.Evidence {
		var reason string
		var want bool
		c.Scan(t, &reason, &want)
		if got := aboutEvidence(reason); got != want {
			t.Errorf("%q is about evidence: %v, want %v", reason, got, want)
		}
	}
}
