package realtycrm

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
	"github.com/voqalize/voqalize/go/brainkit/kit"
)

//go:embed testdata/python.json
var pythonJSON []byte

// tables are what the Python brain answers beside its calls: tables() in
// testdata/inputs.py.
var tables struct {
	Closest struct {
		Known  string
		Said   []string // a misheard name, and the known one that is closest
		Small  []string // the answer, the word, and the words to choose from
		Blocks []string // two texts, and how many letters are in their equal blocks
	}
	Searches struct {
		// A record as JSON, and "title | summary | problems".
		Leads, Properties [][2]string
		Found             [][3]string // kind, query, ids
		Matches           []string    // the ids for each lead
	}
	Said struct {
		Amounts   []string
		Mobiles   map[string][3]string // its digits, those spaced, and itself spaced
		Goodbyes  map[string]bool
		Times     [][3]*string // a call's time, when, and its short date
		Durations []string     // of 0, 5, 10… seconds
	}
	Route []routeCase
}

var python = asWritten(demotest.Load(pythonJSON, &tables))

// asWritten puts the app's messages back as they are in the file. demotest reads their
// numbers as floats and sends 40000 as 40000.0, which this brain, like Python's, says as
// "40,000.0".
func asWritten(p demotest.Python) demotest.Python {
	var file struct {
		Calls []struct {
			Steps []struct {
				Message struct{ Data json.RawMessage }
			}
		}
	}
	if err := json.Unmarshal(pythonJSON, &file); err != nil {
		panic(err)
	}
	for i, call := range p.Calls {
		for j, step := range call.Steps {
			if step.Message != nil {
				step.Message.Data = file.Calls[i].Steps[j].Message.Data
			}
		}
	}
	return p
}

// Every tool with every kind of argument it tells apart, every event with every state it
// finds, the calls of the phone and the languages. With them go the greeting, the voice,
// the prompt in both languages and the tools' declarations.
func TestAnswersAsPythonDoes(t *testing.T) { python.Replay(t, demo) }

// Logs are kept for months. The names and numbers of a brokerage's leads must not be in
// them, nor what the agent said or typed.
func TestTheLogHoldsNoWords(t *testing.T) {
	python.LogsNoWords(t, demo, demotest.SDKNumberTooBig, demotest.SDKUnknownEvent, demotest.SDKRefusedEvent)
}

func TestTheClosestWordIsDifflibs(t *testing.T) {
	known := strings.Fields(tables.Closest.Known)
	check := func(line, word, want string, words []string) {
		if got, ok := closest(word, words); ok != (want != "-") || ok && got != want {
			t.Errorf("%s: got %q %v", line, got, ok)
		}
	}
	for _, line := range tables.Closest.Said {
		word, want, _ := strings.Cut(line, " ")
		check(line, word, want, known)
	}
	for _, line := range tables.Closest.Small {
		words := strings.Fields(line)
		check(line, words[1], words[0], words[2:])
	}
	for _, line := range tables.Closest.Blocks {
		texts := strings.Split(line, "|")
		p := newPattern(texts[1])
		if got := fmt.Sprint(p.equal([]rune(texts[0]), 0, len(p.text))); got != texts[2] {
			t.Errorf("%s: got %s", line, got)
		}
	}
	if n := len(tables.Closest.Said) + len(tables.Closest.Small); n < 5000 {
		t.Errorf("only %d words", n)
	}
}

func readRecord(t *testing.T, text string) record {
	t.Helper()
	var r record
	if err := json.Unmarshal([]byte(text), &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestRecordsAreFoundAndSaidAsInPython(t *testing.T) {
	books := map[Kind]*book{Lead: {}, Property: {}}
	for kind, lines := range map[Kind][][2]string{Lead: tables.Searches.Leads, Property: tables.Searches.Properties} {
		for _, line := range lines {
			r := readRecord(t, line[0])
			if err := books[kind].add(r); err != nil {
				t.Fatal(err)
			}
			got := title(kind, r) + " | " + summary(kind, r) + " | " + kit.PyRepr(problems(kind, r))
			demotest.Diff(t, line[0], got, line[1])
		}
	}
	for _, f := range tables.Searches.Found {
		find := findLeads
		if Kind(f[0]) == Property {
			find = findProperties
		}
		demotest.Diff(t, f[0]+" "+f[1], strings.Join(find(*books[Kind(f[0])], readRecord(t, f[1])), " "), f[2])
	}
	for i, want := range tables.Searches.Matches {
		lead := books[Lead].byID[books[Lead].ids[i]]
		demotest.Diff(t, "matches for "+tables.Searches.Leads[i][0], strings.Join(matchesFor(lead, *books[Property]), " "), want)
	}
}

func TestValuesAreSaidAsInPython(t *testing.T) {
	said := tables.Said
	for _, line := range said.Amounts {
		amount, want, _ := strings.Cut(line, " ")
		demotest.Diff(t, amount, rupees(json.Number(amount)), want)
	}
	for text, want := range said.Mobiles {
		demotest.Diff(t, text, strings.Join([]string{mobile(text), spaced(mobile(text)), spaced(text)}, "|"), strings.Join(want[:], "|"))
	}
	for text, want := range said.Goodbyes {
		if goodbye.MatchString(text) != want {
			t.Errorf("%q is a goodbye: %v, want %v", text, !want, want)
		}
	}
	t.Setenv("PARITY_NOW", python.Now)
	for _, c := range said.Times {
		call := record{}
		if c[0] != nil {
			call["at"] = *c[0]
		}
		demotest.Diff(t, fmt.Sprint(call), when(call)+"|"+shortDate(call), *c[1]+"|"+*c[2])
	}
	for i, want := range said.Durations {
		demotest.Diff(t, fmt.Sprint(5*i, " seconds"), duration(record{"seconds": 5 * i}), want)
	}
}

// The bench's clock stands in the morning, when it is the same day everywhere.
func TestTodayIsIndias(t *testing.T) {
	for now, want := range map[string]string{
		"2026-12-08T18:29:59Z": "2026-12-08",
		"2026-12-08T18:30:00Z": "2026-12-09",
	} {
		t.Setenv("PARITY_NOW", now)
		if got := isoDate(today()); got != want {
			t.Errorf("at %s it is %s in India, want %s", now, got, want)
		}
	}
}

// The form's fields are listed twice: for the model, and in the order read_screen has
// them.
func TestFormsHaveTheFieldsTheModelFills(t *testing.T) {
	for _, c := range []struct {
		tool   string
		fields []string
	}{{"fill_lead", leadFields}, {"fill_property", propertyFields}} {
		for _, tool := range (&brain{}).tools() {
			if tool.Name != c.tool {
				continue
			}
			var schema struct{ Properties map[string]any }
			if err := json.Unmarshal(tool.Parameters, &schema); err != nil {
				t.Fatal(err)
			}
			for _, field := range c.fields {
				if schema.Properties[field] == nil {
					t.Errorf("%s has no %s", c.tool, field)
				}
			}
			if len(schema.Properties) != len(c.fields)+1 || slices.Contains(c.fields, "clear") {
				t.Errorf("%s has %d parameters, want the %d fields and clear", c.tool, len(schema.Properties), len(c.fields))
			}
		}
	}
}
