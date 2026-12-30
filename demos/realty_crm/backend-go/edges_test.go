package realtycrm

import (
	_ "embed"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
	"github.com/voqalize/voqalize/go/brainkit/kit"
)

//go:embed testdata/edges.json
var edgesJSON []byte

// edges are what the Python functions answer where their answer changes: edges() in
// testdata/inputs.py.
var edges = func() (e struct {
	Amounts, Texts, Records, Finds, Matches, Spells, Times, Todays, Durations, Admissions []demotest.Case
}) {
	demotest.LoadEdges(edgesJSON, &e)
	return e
}()

// bookOf is a JSON object of records by id, in its order.
func bookOf(t *testing.T, object json.RawMessage) (b book) {
	t.Helper()
	v, err := kit.ParseJSON(object)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range *v.(*kit.Dict) {
		r := record{}
		for _, field := range *item.Value.(*kit.Dict) {
			r[field.Key.(string)] = field.Value
		}
		b.put(item.Key.(string), r)
	}
	return b
}

func TestValuesAtTheirEdges(t *testing.T) {
	for _, c := range edges.Amounts {
		var amount json.Number
		var want string
		c.Scan(t, &amount, &want)
		if got := rupees(amount); got != want {
			t.Errorf("rupees(%s) = %q, want %q", amount, got, want)
		}
	}
	for _, c := range edges.Durations {
		var seconds json.Number
		var want string
		c.Scan(t, &seconds, &want)
		if got := duration(record{"seconds": seconds}); got != want {
			t.Errorf("a call of %s s lasts %q, want %q", seconds, got, want)
		}
	}
	for _, c := range edges.Texts {
		var text, digits, apart, said string
		var bye bool
		c.Scan(t, &text, &digits, &apart, &said, &bye)
		if mobile(text) != digits || spaced(text) != apart || say(text) != said || goodbye.MatchString(text) != bye {
			t.Errorf("%q: mobile %q, spaced %q, said %q, goodbye %v, want %q %q %q %v", text,
				mobile(text), spaced(text), say(text), goodbye.MatchString(text), digits, apart, said, bye)
		}
	}
}

func TestRecordsAtTheirEdges(t *testing.T) {
	for _, c := range edges.Records {
		var kind Kind
		var r record
		var want string
		c.Scan(t, &kind, &r, &want)
		demotest.Diff(t, string(c[1]), title(kind, r)+" | "+summary(kind, r)+" | "+kit.PyRepr(problems(kind, r)), want)
	}
}

func TestSearchesAtTheirEdges(t *testing.T) {
	same := func(c demotest.Case, got, want []string) {
		t.Helper()
		if strings.Join(got, " ") != strings.Join(want, " ") {
			t.Errorf("%s: got %q", c, got)
		}
	}
	for _, c := range edges.Finds {
		var kind Kind
		var records json.RawMessage
		var query record
		var want []string
		c.Scan(t, &kind, &records, &query, &want)
		find := findLeads
		if kind == Property {
			find = findProperties
		}
		same(c, find(bookOf(t, records), query), want)
	}
	for _, c := range edges.Matches {
		var lead record
		var records json.RawMessage
		var want []string
		c.Scan(t, &lead, &records, &want)
		same(c, matchesFor(lead, bookOf(t, records)), want)
	}
	for _, c := range edges.Spells {
		var said, want string
		var records []record
		c.Scan(t, &said, &records, &want)
		var b book
		for i, r := range records {
			b.put(string(rune('a'+i)), r)
		}
		if got := spell(said, localities(b)); got != want {
			t.Errorf("%s: got %q", c, got)
		}
	}
}

// "Today" and "yesterday" are India's, whatever the server's day.
func TestTimesAtTheirEdges(t *testing.T) {
	for _, c := range edges.Times {
		var moment, first, second string
		var at *string
		c.Scan(t, &moment, &at, &first, &second)
		demotest.At(t, moment)
		call := record{}
		if at != nil {
			call["at"] = *at
		}
		if when(call) != first || shortDate(call) != second {
			t.Errorf("%s: got %q %q", c, when(call), shortDate(call))
		}
	}
	for _, c := range edges.Todays {
		var moment, day, line string
		c.Scan(t, &moment, &day, &line)
		demotest.At(t, moment)
		if got := isoDate(today()); got != day || !strings.Contains(prompt(english), "\n"+line+"\n") {
			t.Errorf("%s: today is %s, or not in the prompt", c, got)
		}
	}
}

func TestCallersAreHeldBackWhenPythonDoes(t *testing.T) {
	limit, start := &callerLimit{seen: map[string][]time.Time{}}, time.Now()
	for _, c := range edges.Admissions {
		var caller string
		var seconds float64
		var want bool
		c.Scan(t, &caller, &seconds, &want)
		if got := limit.admit(caller, start.Add(time.Duration(seconds*float64(time.Second)))); got != want {
			t.Errorf("%s: admitted %v", c, got)
		}
	}
}
