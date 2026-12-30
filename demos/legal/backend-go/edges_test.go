package legal

import (
	_ "embed"
	"testing"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
)

//go:embed testdata/edges.json
var edgesJSON []byte

// edges are what the Python tables answer: edges() in testdata/inputs.py.
var edges struct{ Clause []demotest.Case }

func init() { demotest.LoadEdges(edgesJSON, &edges) }

// The page may name any clause, and the agreement has ten, each under one name.
func TestFindClauseAtItsEdges(t *testing.T) {
	for _, c := range edges.Clause {
		var id ClauseID
		var want, got string // the clause's number, "" for none
		c.Scan(t, &id, &want)
		if found := findClause(id); found != nil {
			got = found.Number
		}
		if got != want {
			t.Errorf("%q is clause %q, want %q", id, got, want)
		}
	}
}
