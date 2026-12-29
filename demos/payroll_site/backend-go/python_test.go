package payrollsite

import (
	_ "embed"
	"fmt"
	"iter"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
)

//go:embed testdata/python.json
var pythonJSON []byte

// tables are what the Python brain answers beside its calls: tables() in
// testdata/inputs.py.
var tables struct {
	Calendar    []string
	SpokenDays  []string `json:"spoken_days"`
	SpokenTimes []string `json:"spoken_times"`
	Quotes      []string
	Answers     []string // "yes ", "no " or "? ", and then what was said
	Titles      [][3]string
}

var python = withInts(demotest.Load(pythonJSON, &tables))

// withInts makes the whole numbers in the page's messages ints again. demotest reads them
// as float64 and would send 30 as 30.0, which Stage refuses for a field that is an
// integer, as Python does.
func withInts(p demotest.Python) demotest.Python {
	var ints func(v any) any
	ints = func(v any) any {
		switch v := v.(type) {
		case float64:
			return int(v)
		case map[string]any:
			for k := range v {
				v[k] = ints(v[k])
			}
		case []any:
			for i := range v {
				v[i] = ints(v[i])
			}
		}
		return v
	}
	for _, c := range p.Calls {
		for _, step := range c.Steps {
			if step.Message != nil {
				step.Message.Data = ints(step.Message.Data)
			}
		}
	}
	return p
}

// Every tool with every kind of argument it tells apart, every message of the page, a
// booking to each of its ends, both languages, and redials. With them go the prompt and
// the tools' declarations.
func TestAnswersAsPythonDoes(t *testing.T) { python.Replay(t, demo) }

// days are the ones of the tables.
func days() (out []time.Time) {
	for i := range tables.Calendar {
		out = append(out, time.Date(2026, 1, 1+i, 0, 0, 0, 0, time.UTC))
	}
	return out
}

func TestTheCalendarIsPythons(t *testing.T) {
	for i, d := range days() {
		var shown []string
		for _, b := range businessDays(d) {
			shown = append(shown, "'"+b.Format(isoDay)+"'")
		}
		var slots []string
		for _, s := range slotsOn(d) {
			mark := ""
			if s.taken {
				mark = "x"
			}
			slots = append(slots, s.id+mark+" "+s.reference())
		}
		got := fmt.Sprintf("%s [%s] %s", d.Format(isoDay), strings.Join(shown, ", "), strings.Join(slots, " "))
		demotest.Diff(t, "the calendar", got, tables.Calendar[i])
		got = d.Format("Mon 02 Jan 2006") + " | " + spokenDay(d) + " | " + spokenDayHindi(d)
		demotest.Diff(t, "a day", got, tables.SpokenDays[i])
	}
	for i, want := range tables.SpokenTimes {
		at := clock(i/3*60 + []int{0, 5, 30}[i%3])
		demotest.Diff(t, "a time", at.spoken()+" | "+at.spokenHindi()+" | "+string(at.part()), want)
	}
}

func TestQuotesArePythons(t *testing.T) {
	next, stop := iter.Pull(slices.Values(tables.Quotes))
	defer stop()
	for _, headcount := range []int{-1, 0, 1, 31, 32, 50, 51, 300, 301, 1000, 1001} {
		for _, modules := range [][]string{nil, {"tax"}, {"declarations", "api"}, {"api", "soup", "api"}, moduleIDs} {
			for _, billing := range []Billing{Monthly, Annual} {
				for _, filing := range []bool{false, true} {
					what := fmt.Sprint(headcount, modules, billing, filing)
					want, _ := next()
					demotest.Diff(t, what, newQuote(headcount, modules, billing, filing).String(), want)
				}
			}
		}
	}
}

func TestYesAndNoArePythons(t *testing.T) {
	names := map[answer]string{yes: "yes", no: "no", unclear: "?"}
	for _, c := range tables.Answers {
		want, said, _ := strings.Cut(c, " ")
		if got := names[yesOrNo(said)]; got != want {
			t.Errorf("%q is %s, want %s", said, got, want)
		}
	}
}

func TestPagesArePythons(t *testing.T) {
	for _, c := range tables.Titles {
		if path := canonical(c[0]); path != c[1] || pageTitle(path) != c[2] {
			t.Errorf("%q is %q, %q; want %q, %q", c[0], path, pageTitle(path), c[1], c[2])
		}
	}
}
