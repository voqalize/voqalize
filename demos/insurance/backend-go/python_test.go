package insurance

import (
	_ "embed"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/voqalize/voqalize/go/brainkit/demotest"

	"github.com/voqalize/voqalize/demos/insurance/backend-go/rating"
)

//go:embed testdata/python.json
var pythonJSON []byte

// tables are what the Python brain answers beside its calls: tables() in
// testdata/inputs.py, which says what is in a row.
var tables struct {
	Quotes        [][]json.RawMessage
	Searches      [][4]string
	Readings      [][5]string
	Rupees        [][]json.RawMessage
	Hindi         [][]json.RawMessage
	Languages     [][2]string
	Motor, Health map[string]string
}

var python = demotest.Load(pythonJSON, &tables)

// Every tool with every kind of argument it tells apart, every message of the page, both
// claims to their ends, both languages, and redials. With them go the prompt and the
// tools' declarations.
func TestAnswersAsPythonDoes(t *testing.T) { python.Replay(t, demo) }

// cells reads a row into values, one for each cell.
func cells(t *testing.T, row []json.RawMessage, into ...any) {
	t.Helper()
	for i, v := range into {
		if err := json.Unmarshal(row[i], v); err != nil {
			t.Fatal(err)
		}
	}
}

// written is a premium as Python's Quote.as_json has it.
func written(p *rating.Product, q rating.Quote) map[string]any {
	lines := []any{}
	for _, l := range q.Lines {
		lines = append(lines, map[string]any{"id": l.ID, "label": l.Label, "amount": l.Amount})
	}
	missing := q.Missing
	if missing == nil {
		missing = []string{}
	}
	out := map[string]any{"complete": q.Missing == nil && q.Refused == "", "missing": missing, "lines": lines,
		"net": q.Net, "gst_percent": p.GSTPercent, "gst": q.GST, "total": q.Total}
	if q.IDV != 0 {
		out["idv"] = q.IDV
	}
	if q.Refused != "" {
		out["error"] = q.Refused
	}
	if q.Unavailable != nil {
		why := map[string]string{}
		for _, u := range q.Unavailable {
			why[u.Addon.ID] = u.Why
		}
		out["unavailable"] = why
	}
	return out
}

// asJSON writes a value, or JSON that is already written, with the keys of every object in order.
func asJSON(t *testing.T, v any) string {
	t.Helper()
	raw, ok := v.(json.RawMessage)
	if !ok {
		raw, _ = json.Marshal(v)
	}
	var plain any
	if err := json.Unmarshal(raw, &plain); err != nil {
		t.Fatal(err)
	}
	out, _ := json.Marshal(plain)
	return string(out)
}

func TestQuotesArePythons(t *testing.T) {
	for _, row := range tables.Quotes {
		var product, want string
		var answers map[string]string
		var addons []string
		cells(t, row, &product, &answers, &addons, &want)
		p := rating.ProductOf(product)
		q, err := p.Quote(answers, addons)
		if err != nil {
			t.Fatal(err)
		}
		demotest.Diff(t, product, asJSON(t, written(p, q)), asJSON(t, json.RawMessage(want)))
	}
}

func TestSearchesArePythons(t *testing.T) {
	for _, row := range tables.Searches {
		question, words, policyID, want := row[0], row[1], row[2], row[3]
		demotest.Diff(t, question, strings.Join(terms(question), " "), words)
		found := list(search(question, policyID), " ", func(f found) string { return f.policy + ":" + f.clause.ID })
		demotest.Diff(t, question+" in "+policyID, found, want)
	}
}

func TestReadingsArePythons(t *testing.T) {
	claims := map[string]*claim{}
	for kind, filled := range map[string]map[string]string{"motor": tables.Motor, "health": tables.Health} {
		c := &claim{}
		c.start(kind, "")
		for field, value := range filled {
			c.values.set(field, value)
		}
		claims[kind+" claim"] = c
	}
	today := time.Date(2026, 12, 8, 0, 0, 0, 0, india)
	for _, row := range tables.Readings {
		form, field, said := row[0], row[1], row[2]
		var value, why string
		var err error
		if c := claims[form]; c != nil {
			value, why, err = c.read(field, said, today)
		} else {
			value, why, err = readAnswer(rating.ProductOf(form), field, said)
		}
		if err != nil || value != row[3] || why != row[4] {
			t.Errorf("%s %s = %q is %q, %q, %v; want %q, %q", form, field, said, value, why, err, row[3], row[4])
		}
	}
}

func TestRupeesArePythons(t *testing.T) {
	for _, row := range tables.Rupees {
		var amount float64
		var want string
		cells(t, row, &amount, &want)
		if got := rating.Rupees(amount); got != want {
			t.Errorf("%v is %s, want %s", amount, got, want)
		}
	}
}

func TestLanguagesArePythons(t *testing.T) {
	for _, row := range tables.Hindi {
		var want bool
		var said string
		cells(t, row, &want, &said)
		if got := soundsHindi(said); got != want {
			t.Errorf("%q in Hindi: %v, want %v", said, got, want)
		}
	}
	for _, row := range tables.Languages {
		if got := languageOf(row[0]); got != row[1] {
			t.Errorf("%q is %s, want %s", row[0], got, row[1])
		}
	}
}
