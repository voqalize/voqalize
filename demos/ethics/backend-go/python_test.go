package ethics

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/voqalize/voqalize-go"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
	"github.com/voqalize/voqalize/go/brainkit/kit"
)

//go:embed testdata/python.json
var pythonJSON []byte

// tables are what the Python brain answers beside its calls: tables() in
// testdata/inputs.py.
var tables struct {
	Reports []string    // JSON: a report, and then what the rules make of it
	Places  []string    // what was said, a tab, and the units it fits
	Spelled [][2]string // a reference, and how it is read
	Digits  [][2]string
}

var python = demotest.Load(pythonJSON, &tables)

// Every tool with every kind of argument it tells apart, every message of the page, a
// report to each of its ends, both languages, and redials. With them go the prompt and
// the tools' declarations.
//
// No time passes for the Stage: on a busy machine the longest call takes more than the 20
// seconds the page has to answer a move, and the model would be told of it.
func TestAnswersAsPythonDoes(t *testing.T) {
	start := time.Now()
	python.Replay(t, demotest.Inside(demo, func(b *brain) voqalize.Brain {
		b.stage = b.newStage(func() time.Time { return start })
		return b
	}))
}

// told is a report made of what was answered.
func told(t *testing.T, track string, given []byte, passed []string) *report {
	t.Helper()
	parsed, err := kit.ParseJSON(given)
	if err != nil {
		t.Fatal(err)
	}
	r := &report{track: Track(track), answers: answers{*parsed.(*kit.Dict)}, passed: map[string]bool{}}
	for _, id := range passed {
		r.passed[id] = true
	}
	return r
}

// rules is all that the rules make of a report, for comparing.
func rules(steps, missing, next []string, ready bool, level string, reasons, teams []string) string {
	return fmt.Sprintf("steps %q\nmissing %q\nnext %q\nready %v\npriority %q %q\nrouting %q", steps, missing, next, ready, level, reasons, teams)
}

func rulesOf(r *report) string {
	level, reasons := r.priority()
	return rules(r.steps(), r.missing(), r.next(), r.ready(), level, reasons, r.routing())
}

func TestTheRulesArePythons(t *testing.T) {
	if len(tables.Reports) < 1000 {
		t.Fatal("too few reports")
	}
	for _, row := range tables.Reports {
		var c struct {
			track                                          string
			answers                                        json.RawMessage
			passed, steps, missing, next, reasons, routing []string
			ready                                          bool
			level                                          string
		}
		cells := []any{&c.track, &c.answers, &c.passed, &c.steps, &c.missing, &c.next, &c.ready, &c.level, &c.reasons, &c.routing}
		if err := json.Unmarshal([]byte(row), &cells); err != nil {
			t.Fatal(err)
		}
		want := rules(c.steps, c.missing, c.next, c.ready, c.level, c.reasons, c.routing)
		demotest.Diff(t, string(c.answers), rulesOf(told(t, c.track, c.answers, c.passed)), want)
	}
}

// The page is held to these as well.
func TestTheRulesAreThePages(t *testing.T) {
	file, err := os.ReadFile(filepath.Join("..", "data", "rules_cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var all struct {
		Cases []struct {
			Name, Track          string
			Answers              json.RawMessage
			Steps, Missing, Next []string
			Ready                bool
			Priority             string
			Reasons              []string `json:"priority_reasons"`
			Routing              []string
		}
	}
	if err := json.Unmarshal(file, &all); err != nil {
		t.Fatal(err)
	}
	if len(all.Cases) == 0 {
		t.Fatal("no cases")
	}
	for _, c := range all.Cases {
		want := rules(c.Steps, c.Missing, c.Next, c.Ready, c.Priority, c.Reasons, c.Routing)
		demotest.Diff(t, c.Name, rulesOf(told(t, c.Track, c.Answers, nil)), want)
	}
}

func TestPlacesArePythons(t *testing.T) {
	if len(tables.Places) < 1000 {
		t.Fatal("too few places")
	}
	for _, row := range tables.Places {
		said, want, _ := strings.Cut(row, "\t")
		var got []string
		for _, u := range findUnits(said) {
			got = append(got, u.String())
		}
		demotest.Diff(t, said, strings.Join(got, "; "), want)
	}
}

func TestReferencesAreReadAsPythonDoes(t *testing.T) {
	for _, c := range tables.Spelled {
		demotest.Diff(t, c[0], spell(c[0]), c[1])
	}
	for _, c := range tables.Digits {
		demotest.Diff(t, c[0], spellDigits(c[0]), c[1])
	}
}
