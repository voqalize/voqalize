package cases

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompare(t *testing.T) {
	c := Case{Steps: []Step{
		{Expect: StepResult{
			Frames: []any{map[string]any{"speech_start": map[string]any{"speech_id": "1", "turn_id": "2"}}, map[string]any{"end": map[string]any{}}},
			Log:    []string{"[message a] called", "[message a] start -> 1", "[rtvi x] called"},
		}},
		{Close: true, Expect: StepResult{Returned: true}},
	}}
	same := Result{Steps: []StepResult{
		{
			Frames: []any{map[string]any{"speech_start": map[string]any{"turn_id": "2", "speech_id": "1"}}, map[string]any{"end": map[string]any{}}},
			// Another order across streams, the same order within each.
			Log: []string{"[rtvi x] called", "[message a] called", "[message a] start -> 1"},
		},
		{Frames: []any{}, Log: []string{}, Returned: true},
	}, Ended: "ok"}
	if d := Compare(c, same); len(d) != 0 {
		t.Fatalf("differences: %v", d)
	}

	numbers := same
	numbers.Steps = append([]StepResult(nil), same.Steps...)
	var n any
	json.Unmarshal([]byte(`{"turn_step":{"start_ms":800.0}}`), &n)
	c2 := c
	c2.Steps = append([]Step(nil), c.Steps...)
	c2.Steps[1].Expect.Frames = []any{map[string]any{"turn_step": map[string]any{"start_ms": json.Number("800")}}}
	numbers.Steps[1] = StepResult{Frames: []any{n}, Returned: true}
	if d := Compare(c2, numbers); len(d) != 0 {
		t.Fatalf("numbers by value: %v", d)
	}

	for name, mutate := range map[string]func(r *Result){
		"frame order": func(r *Result) { r.Steps[0].Frames = []any{r.Steps[0].Frames[1], r.Steps[0].Frames[0]} },
		"order in a stream": func(r *Result) {
			r.Steps[0].Log = []string{"[message a] start -> 1", "[message a] called", "[rtvi x] called"}
		},
		"missing entry": func(r *Result) { r.Steps[0].Log = r.Steps[0].Log[:2] },
		"returned":      func(r *Result) { r.Steps[1].Returned = false },
		"ended":         func(r *Result) { r.Ended = "hung" },
		"extra frame":   func(r *Result) { r.Steps[1].Frames = []any{map[string]any{"end": map[string]any{}}} },
	} {
		r := same
		r.Steps = []StepResult{same.Steps[0], same.Steps[1]}
		r.Steps[0].Frames = append([]any(nil), same.Steps[0].Frames...)
		r.Steps[0].Log = append([]string(nil), same.Steps[0].Log...)
		mutate(&r)
		if d := Compare(c, r); len(d) != 1 {
			t.Errorf("%s: differences %v, want one", name, d)
		}
	}
}

func TestCheck(t *testing.T) {
	ok := Case{Name: "x", About: "a case", Steps: []Step{{Close: true}}}
	if err := ok.Check(); err != nil {
		t.Fatal(err)
	}
	yes := true
	for want, c := range map[string]Case{
		"about is empty":            {Steps: ok.Steps},
		"not one of":                {About: "a", Invariant: "nope", Steps: ok.Steps},
		"unknown hook":              {About: "a", Brain: Script{"bogus": {}}, Steps: ok.Steps},
		"unknown action":            {About: "a", Brain: Script{"message": {"*": {{Do: "dance"}}}}, Steps: ok.Steps},
		"must be {\"close\": true}": {About: "a", Steps: []Step{{Open: "g"}}},
		"close must be the last":    {About: "a", Steps: []Step{{Close: true}, {Close: true}}},
		"more than one action":      {About: "a", Steps: []Step{{Open: "g", HoldWrites: &yes}, {Close: true}}},
		"ended":                     {About: "a", Ended: "crashed", Steps: ok.Steps},
	} {
		if err := c.Check(); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("err = %v, want %q", err, want)
		}
	}
}

// The committed cases load, and every wire.md invariant has its case.
func TestCommittedCasesLoad(t *testing.T) {
	cs, err := Load(filepath.Join("..", "..", "cases"))
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, c := range cs {
		seen[c.Invariant] = true
	}
	for _, inv := range Invariants {
		if !seen[inv] {
			t.Errorf("no case for invariant %s", inv)
		}
	}
}

func TestNumbersAreExact(t *testing.T) {
	for _, p := range [][2]string{{"9007199254740993", "9007199254740992"}, {"-0.0", "0"}, {"1.5", "1.25"}} {
		if Canonical(json.Number(p[0])) == Canonical(json.Number(p[1])) {
			t.Errorf("%s and %s are the same", p[0], p[1])
		}
	}
	if Canonical(json.Number("1")) != Canonical(json.Number("1.0")) {
		t.Error("1 and 1.0 are not the same")
	}
}

func TestStepsMustMatch(t *testing.T) {
	step := Step{Expect: StepResult{Log: []string{"[a] 1"}}}
	c := Case{Name: "x", Steps: []Step{step, step}}
	r := Result{Name: "x", Ended: "ok", Steps: []StepResult{step.Expect, step.Expect}}
	fewer := r
	fewer.Steps = r.Steps[:1]
	if d := Compare(c, fewer); len(d) != 1 {
		t.Errorf("a result with a step less: %v", d)
	}
	if d := ComparePinned(c, fewer, r); len(d) != 1 {
		t.Errorf("a pin with a step less: %v", d)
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
		"half a pair":       `{"source": "\ud83d"}`,
	} {
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadResults(p); err == nil {
			t.Errorf("results with %s are read", name)
		}
	}
	for name, text := range map[string]string{
		"right":           `{"name": "a", "steps": [], "ended": "ok"}`,
		"of another name": `{"name": "b", "steps": [], "ended": "ok"}`,
		"an unknown key":  `{"name": "a", "steps": [], "ended": "ok", "why": "x"}`,
	} {
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadPins(dir); (err == nil) != (name == "right") {
			t.Errorf("a pin, %s: err = %v", name, err)
		}
	}
}
