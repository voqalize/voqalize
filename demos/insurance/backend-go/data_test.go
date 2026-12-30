package insurance

import (
	"encoding/json"
	"slices"
	"testing"

	insurancedata "github.com/voqalize/voqalize/demos/insurance"
	"github.com/voqalize/voqalize/go/brainkit/demotest"

	"github.com/voqalize/voqalize/demos/insurance/backend-go/rating"
)

// A language added to persona.json needs its row in every table, or a call in it has
// silent turns.
func TestEveryLanguageIsWritten(t *testing.T) {
	tables := map[string]map[string]string{"the switched line": switchedLine, "the name": persona.Names}
	for _, job := range []job{atHome, quoting, explaining, claiming} {
		tables["the greeting of "+job.id()] = greetings[job]
		tables["the first question of "+job.id()] = firstAsk[job]
	}
	for _, s := range claimForm.Sections {
		for _, f := range s.Fields {
			tables["the question for "+f.ID] = fieldAsk[f.ID]
		}
	}
	for name, line := range lines {
		tables["the line "+name] = line
	}
	for _, claim := range claimForm.Types {
		tables["the name of a claim, "+claim.ID] = kindName[claim.ID]
	}
	for _, l := range persona.Languages {
		if l.Voice == "" || l.STT == "" || l.TTS == "" {
			t.Errorf("%s is not spoken", l.Label)
		}
		for name, line := range tables {
			if line[l.Code] == "" {
				t.Errorf("%s has no %s", name, l.Label)
			}
		}
	}
	for _, d := range claimForm.Documents {
		if documentHindi[d.ID] == "" {
			t.Errorf("the document %s has no Hindi", d.ID)
		}
	}
}

// The sets the model may choose from are written out in Go and are the files' own.
func TestSetsAreTheFiles(t *testing.T) {
	same := func(what string, set []any, file []string) {
		t.Helper()
		var got []string
		for _, v := range set {
			got = append(got, v.(string))
		}
		if !slices.Equal(got, file) {
			t.Errorf("%s: %v, want %v", what, got, file)
		}
	}
	var products, claims []string
	for _, p := range rating.Products {
		products = append(products, p.ID)
	}
	for _, c := range claimForm.Types {
		claims = append(claims, c.ID)
	}
	same("products", Product("").JSONSchemaEnum(), products)
	same("claims", ClaimType("").JSONSchemaEnum(), claims)
}

// The quotes that the page's engine is held to.
func TestPricesAreThePages(t *testing.T) {
	file := load[struct {
		Cases []struct {
			Product  string
			Answers  map[string]string
			Addons   []string
			Expected json.RawMessage
		}
	}](insurancedata.QuoteCases)
	if len(file.Cases) == 0 {
		t.Fatal("no cases")
	}
	for _, c := range file.Cases {
		p := rating.ProductOf(c.Product)
		if c.Addons == nil {
			c.Addons = p.DefaultAddons()
		}
		q, err := p.Quote(c.Answers, c.Addons)
		if err != nil {
			t.Fatal(err)
		}
		demotest.Diff(t, c.Product, asJSON(t, written(p, q)), asJSON(t, c.Expected))
	}
}

// An answer that the form cannot hold, which only a broken page sends, is an error and not
// a wrong price.
func TestAnAnswerThatDoesNotFitIsAnError(t *testing.T) {
	good := map[string]map[string]string{}
	for _, row := range tables.Quotes {
		var product string
		var answers map[string]string
		cells(t, row, &product, &answers)
		if q, err := rating.ProductOf(product).Quote(answers, nil); err == nil && q.Total > 0 {
			good[product] = answers
		}
	}
	for product, answers := range good {
		p := rating.ProductOf(product)
		for _, f := range p.Fields {
			if f.Type == "text" || slices.Contains([]string{
				"city", "bike_type", "cover_type", "pre_existing", "gender", "smoker", "ownership", "security_system", // any other value is as good as the last
				"voluntary_deductible",
			}, f.ID) {
				continue
			}
			was, filled := answers[f.ID]
			answers[f.ID] = "soup"
			if q, err := p.Quote(answers, nil); err == nil {
				t.Errorf("%s %s = soup is quoted %+v", product, f.ID, q)
			}
			if answers[f.ID] = was; !filled {
				delete(answers, f.ID)
			}
		}
	}
	if len(good) != len(rating.Products) {
		t.Errorf("quotes of %d products", len(good))
	}
}
