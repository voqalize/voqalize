package leadqual

import (
	_ "embed"
	"encoding/json"
	"testing"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
	"github.com/voqalize/voqalize/go/brainkit/kit"
)

//go:embed testdata/edges.json
var edgesJSON []byte

// edges are what the Python functions answer where their answer changes: edges() in
// testdata/inputs.py.
var edges struct{ Language, Eligibility []demotest.Case }

func init() { demotest.LoadEdges(edgesJSON, &edges) }

func TestLanguageAtItsEdges(t *testing.T) {
	for _, c := range edges.Language {
		var raw json.RawMessage
		var want Language
		c.Scan(t, &raw, &want)
		form, err := kit.ParseJSON(raw)
		if err != nil {
			t.Fatal(err)
		}
		if got := languageFor(*form.(*kit.Dict)); got != want {
			t.Errorf("%s starts in %s, want %s", raw, got, want)
		}
	}
}

// The limits of the loan and of the tenure, which of them is told first, and how a weight
// is written.
func TestEligibilityAtItsEdges(t *testing.T) {
	for _, c := range edges.Eligibility {
		var d CheckEligibility
		var want string
		c.Scan(t, &d.IsJewellery, &d.GoldWeightGrams, &d.LoanAmountThousands, &d.TenureMonths, &want)
		eligible, reason := eligibility(d)
		if got := kit.PyRepr(kit.Dict{{"eligible", eligible}, {"reason", reason}}); got != want {
			t.Errorf("of %s:\n got  %s\n want %s", c[:4], got, want)
		}
	}
}
