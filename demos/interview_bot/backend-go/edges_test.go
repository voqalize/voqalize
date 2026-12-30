package interviewbot

import (
	_ "embed"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
	"github.com/voqalize/voqalize/go/brainkit/kit"
)

//go:embed testdata/edges.json
var edgesJSON []byte

// edges are what the Python functions answer where their answer changes: edges() in
// testdata/inputs.py.
var edges struct{ Text, Cut, Order []demotest.Case }

func init() { demotest.LoadEdges(edgesJSON, &edges) }

// parsed is a value of the page's as the brain reads it.
func parsed(t *testing.T, raw json.RawMessage) any {
	t.Helper()
	v, err := kit.ParseJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestTextAtItsEdges(t *testing.T) {
	for _, c := range edges.Text {
		var raw json.RawMessage
		var want string
		c.Scan(t, &raw, &want)
		if got := asText(parsed(t, raw)); got != want {
			t.Errorf("%s reads %q, want %q", raw, got, want)
		}
	}
}

func TestCutAtItsEdges(t *testing.T) {
	for _, c := range edges.Cut {
		var limit int
		var text, want string
		c.Scan(t, &limit, &text, &want)
		filled := strings.NewReplacer("Y", strings.Repeat("y", limit-10)) // the file leaves them out
		if got := truncate(filled.Replace(text), limit); got != filled.Replace(want) {
			t.Errorf("%q cut at %d ends in %q, want %q", text, limit, got[max(0, len(got)-20):], want)
		}
	}
}

// Introductions first, closings last, and those that tie as the plan has them.
func TestOrderAtItsEdges(t *testing.T) {
	for _, c := range edges.Order {
		var raw json.RawMessage
		var want, got []string
		c.Scan(t, &raw, &want)
		for _, s := range inOrder(asObject(parsed(t, raw))) {
			got = append(got, s.key)
		}
		if !slices.Equal(got, want) {
			t.Errorf("the sections of %s are held as %q, want %q", raw, got, want)
		}
	}
}
