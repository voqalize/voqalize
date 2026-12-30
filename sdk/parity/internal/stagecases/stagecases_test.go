package stagecases

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The committed cases load, cover every topic, and each step has an expect
// recorded from Python.
func TestCommittedCases(t *testing.T) {
	all, err := Load(filepath.Join("..", "..", "stage", "cases"))
	if err != nil {
		t.Fatal(err)
	}
	covered := map[string]bool{}
	for _, c := range all {
		for _, tp := range c.Topics {
			covered[tp] = true
		}
		for i, s := range c.Steps {
			if s.Key != "advance_ms" && s.Key != "advance_us" && s.Key != "begin_turn" && s.Key != "visitor_spoke" && len(s.Expect.Events) == 0 && len(s.Expect.Log) == 0 {
				t.Errorf("%s step %d (%s): no expect", c.Name, i+1, s.Key)
			}
		}
	}
	for _, tp := range Topics {
		if !covered[tp] {
			t.Errorf("no case covers %s", tp)
		}
	}
}

func TestCompare(t *testing.T) {
	c := Case{Steps: []Step{{Key: "state", Expect: StepResult{Events: []string{"a", "b"}, Log: []string{"INFO x"}}}}}
	if d := Compare(c, Result{Steps: []StepResult{{Events: []string{"a", "b"}, Log: []string{"INFO x"}}}}); len(d) != 0 {
		t.Fatalf("diffs = %v", d)
	}
	d := Compare(c, Result{Steps: []StepResult{{Events: []string{"b", "a"}}}})
	if len(d) != 2 || !strings.Contains(d[0], "events: item 1 of 2/2: want a, got b") || !strings.Contains(d[1], "log:") {
		t.Fatalf("diffs = %v", d)
	}
	if d := Compare(c, Result{}); len(d) != 1 {
		t.Fatalf("diffs = %v", d)
	}
	pin := Result{Steps: []StepResult{{Events: []string{"z"}}}}
	if d := ComparePinned(c, pin)(Result{Steps: []StepResult{{Events: []string{"z"}}}}); len(d) != 0 {
		t.Fatalf("pinned diffs = %v", d)
	}
}

func TestStepStrict(t *testing.T) {
	for in, want := range map[string]string{
		`{"state": true, "running": true}`:          "more than one action",
		`{"note": "x"}`:                             "no action",
		`{"jump": 1}`:                               "unknown step key",
		`{"state": true, "expect": {"frames": []}}`: "unknown field",
	} {
		var s Step
		if err := s.UnmarshalJSON([]byte(in)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want %q", in, err, want)
		}
	}
	if !slices.Contains(StepKeys, "watch") {
		t.Fatal("watch is a step")
	}
}

func TestResultsAreReadStrictly(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.json")
	for name, text := range map[string]string{
		"cut short":         `{"source": "a"`,
		"a second document": `{"source": "a"}{"source": "b"}`,
		"a repeated key":    `{"source": "a", "source": "b"}`,
		"a key in capitals": `{"SOURCE": "a"}`,
		"an unknown key":    `{"source": "a", "skipped": ["b"]}`,
	} {
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadResults(p); err == nil {
			t.Errorf("results with %s are read", name)
		}
	}
	for name, text := range map[string]string{
		"right":           `{"name": "a", "steps": []}`,
		"of another name": `{"name": "b", "steps": []}`,
		"an unknown key":  `{"name": "a", "steps": [], "why": "x"}`,
	} {
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadPins(dir); (err == nil) != (name == "right") {
			t.Errorf("a pin, %s: err = %v", name, err)
		}
	}
}
