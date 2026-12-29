package legal

import (
	_ "embed"
	"testing"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
)

//go:embed testdata/python.json
var pythonJSON []byte

// tables are what the Python brain answers beside its calls: tables() in
// testdata/inputs.py. The rest of the matter is held by the prompt.
var tables struct{ Clauses []ClauseID }

var python = demotest.Load(pythonJSON, &tables)

// Every tool with every kind of argument it tells apart, where the lawyer is reading
// after each kind of scroll, and the page's messages that are no news. With them go the
// greeting, the voice, the prompt and the tools' declarations.
func TestAnswersAsPythonDoes(t *testing.T) { python.Replay(t, demo) }

// The ids are written out as constants, for the page's file. One that no clause had would
// let the model point at nothing.
func TestTheAgreementHasEveryClause(t *testing.T) {
	ids := ClauseID("").JSONSchemaEnum()
	if len(ids) != len(clauses) || len(ids) != len(tables.Clauses) {
		t.Fatalf("%d ids, %d clauses, and Python has %d", len(ids), len(clauses), len(tables.Clauses))
	}
	for i, c := range clauses {
		if ids[i] != c.ID || tables.Clauses[i] != c.ID {
			t.Errorf("clause %d is %s, its id is %s, and Python's is %s", i+1, c.ID, ids[i], tables.Clauses[i])
		}
		if findClause(c.ID) != &clauses[i] {
			t.Errorf("%s is not found", c.ID)
		}
	}
}

// demotest lets a tool's parameter be "args", as it is in demos that do not name it. These
// do, so the model reads Python's own name.
func TestParametersHavePythonsNames(t *testing.T) {
	tools := (&brain{}).tools()
	for i, d := range python.Calls[0].Declarations {
		declared := d.(map[string]any)
		schema, _ := declared["parametersJsonSchema"].(map[string]any)
		parameters, _ := schema["properties"].(map[string]any)
		for name := range parameters {
			if tools[i].Name != declared["name"] || tools[i].Param != name {
				t.Errorf("%s takes %q, and Python's %v takes %q", tools[i].Name, tools[i].Param, declared["name"], name)
			}
		}
	}
}
