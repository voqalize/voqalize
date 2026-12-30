package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/voqalize/voqalize/sdk/parity/internal/contract"
)

// contractInputs is a layer 5 with every test and clause carried (the
// coverage errors stay quiet): script "a" on both engines asserting one unit,
// "p" left out by the overlay; Python passes, and Go matches.
func contractInputs(t *testing.T) *Inputs {
	t.Helper()
	var scripts []contract.Script
	one := func(name, test, clause string) contract.Script {
		var s contract.Script
		src := `{"name": "` + name + `", "about": "x", "clause": "` + clause + `", "test": "` + test + `",
			"hops": [[{"say": ["Hi."]}]], "steps": [{"user": "hello"}], "assert": [{"check": "units", "equals": 1}]}`
		if err := json.Unmarshal([]byte(src), &s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	scripts = append(scripts, one("a", "", "1"))
	scripts = append(scripts, one("p", "", "6"))
	for i, name := range contract.Tests {
		scripts = append(scripts, one("t"+name, name, contract.Clauses[i%len(contract.Clauses)]))
	}
	unit := func(name, engine string) contract.Run {
		return contract.Run{Name: name, Engine: engine, Ended: "ok", Steps: []contract.StepResult{{}, {
			Frames: []json.RawMessage{
				json.RawMessage(`{"speech_start": {"speech_id": "1"}}`),
				json.RawMessage(`{"speech_chunk": {"speech_id": "1", "text": "Hi."}}`),
				json.RawMessage(`{"speech_end": {"speech_id": "1"}}`),
			},
			Context: []string{"user: hello", "model: Hi."},
		}}}
	}
	py := &contract.Results{Source: "voqalize-agent-sdk 0.18.0"}
	tgt := &contract.Results{Source: "github.com/voqalize/voqalize-go@dev"}
	for _, s := range scripts {
		for _, e := range s.EnginesOf() {
			py.Runs = append(py.Runs, unit(s.Name, e))
			if s.Name != "p" {
				tgt.Runs = append(tgt.Runs, unit(s.Name, e))
			}
		}
	}
	return &Inputs{
		Lang: languages["go"], Contract: scripts, ContractPython: py, ContractTarget: tgt, ContractPins: map[string]contract.Run{},
		Overlay: &Overlay{
			Language: "go", Source: "github.com/voqalize/voqalize-go",
			Contract: map[string]map[string]Accepted{"p": {StatusLeftOut: {Reason: "Go cannot write it at all"}}},
		},
	}
}

// writeContract writes contractInputs as files of a fixture folder.
func writeContract(t *testing.T, p Paths) {
	t.Helper()
	in := contractInputs(t)
	dir := filepath.Join(p.Shared, "contract")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, s := range in.Contract {
		b, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, s.Name+".json"), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := in.ContractPython.Write(p.python("contract")); err != nil {
		t.Fatal(err)
	}
	if err := in.ContractTarget.Write(p.result("contract")); err != nil {
		t.Fatal(err)
	}
}

// acceptOn accepts script a's difference on gemini.
func acceptOn(in *Inputs) {
	in.Overlay.Contract["a"] = map[string]Accepted{"gemini": {Reason: "Open finding: a reason"}}
}

func analyzeOnly(in *Inputs) *Result {
	r := &Result{Lang: in.Lang, Verdicts: map[string]map[string]string{}}
	add := func(layer int, class, id, format string, args ...any) {
		r.Problems = append(r.Problems, Problem{Layer: layer, Class: class, ID: id, Msg: format})
	}
	analyzeOverlay(in, r, add)
	analyzeContract(in, r, add)
	return r
}

func TestContractClean(t *testing.T) {
	r := analyzeOnly(contractInputs(t))
	if len(r.Problems) != 0 {
		t.Fatalf("problems: %v", r.Problems)
	}
	n := len(contract.Tests) + 1
	if got := r.ContractCounts; got[CaseSame] != 2*n || got[CasePending] != 0 || got[CaseNA] != 2 {
		t.Fatalf("counts = %v", got)
	}
	sec := contractSection(r)
	if len(sec.notes) != 2 || !strings.Contains(sec.notes[0], "n/a in Go: Go cannot write it at all") {
		t.Fatalf("section = %+v", sec)
	}
}

func TestContractErrors(t *testing.T) {
	for _, tc := range []struct {
		name  string
		edit  func(in *Inputs)
		class string
		id    string
	}{
		{"go differs", func(in *Inputs) {
			in.ContractTarget.Runs[0].Steps[1].Context = []string{"user: hello"}
		}, ClassContractDiffers, "a.gemini"},
		{"python fails", func(in *Inputs) {
			in.ContractPython.Runs[0].Steps[1].Frames = nil
		}, ClassContractPythonFails, "a.gemini"},
		{"missing go", func(in *Inputs) { in.ContractTarget.Runs = in.ContractTarget.Runs[1:] }, ClassContractMissing, "a.gemini"},
		{"stale go", func(in *Inputs) {
			in.ContractTarget.Runs = append(in.ContractTarget.Runs, contract.Run{Name: "zz", Engine: "gemini"})
		}, ClassContractStale, "zz.gemini"},
		{"go ran a left out script", func(in *Inputs) {
			in.ContractTarget.Runs = append(in.ContractTarget.Runs, contract.Run{Name: "p", Engine: "gemini"})
		}, ClassContractStale, "p.gemini"},
		{"two runs of one script", func(in *Inputs) {
			in.ContractTarget.Runs = append(in.ContractTarget.Runs, in.ContractTarget.Runs[0])
		}, ClassContractStale, "a.gemini"},
		{"listed pending in the results", func(in *Inputs) {
			in.ContractTarget.Pending = []contract.Pending{{Name: "a", Engine: "gemini", Why: "not written yet"}}
			in.ContractTarget.Runs = in.ContractTarget.Runs[1:]
		}, ClassContractListed, "a.gemini"},
		{"test gap", func(in *Inputs) {
			in.Contract = slices.DeleteFunc(in.Contract, func(s contract.Script) bool { return s.Test == contract.Tests[3] })
		}, ClassContractTestGap, contract.Tests[3]},
		{"accepted without pin", func(in *Inputs) {
			acceptOn(in)
			in.ContractTarget.Runs[0].Steps[1].Context = nil
		}, ClassContractPinMissing, "a.gemini"},
		{"accepted but same", func(in *Inputs) {
			acceptOn(in)
		}, ClassContractSameExempt, "a.gemini"},
		{"stale pin", func(in *Inputs) {
			in.ContractPins["a.gemini"] = contract.Run{Name: "a", Engine: "gemini"}
		}, ClassContractPinStale, "a.gemini"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := contractInputs(t)
			tc.edit(in)
			r := analyzeOnly(in)
			if !slices.Contains(classes(r)[tc.class], tc.id) {
				t.Fatalf("want %s %s; problems: %v", tc.class, tc.id, r.Problems)
			}
		})
	}
}

// An accepted engine whose Go run is exactly its pin is exempt, and a run
// that moves off the pin is an error.
func TestContractPinned(t *testing.T) {
	in := contractInputs(t)
	acceptOn(in)
	in.ContractTarget.Runs[0].Steps[1].Context = []string{"user: hello"}
	pin := in.ContractTarget.Runs[0]
	pin.Steps = slices.Clone(pin.Steps)
	in.ContractPins["a.gemini"] = pin
	r := analyzeOnly(in)
	if len(r.Problems) != 0 || r.ContractCounts[CaseExempt] != 1 || len(r.ContractNotes) != 1 {
		t.Fatalf("problems %v counts %v notes %v", r.Problems, r.ContractCounts, r.ContractNotes)
	}
	in.ContractTarget.Runs[0].Steps[1].Context = []string{"user: bye"}
	r = analyzeOnly(in)
	if !slices.Contains(classes(r)[ClassContractPinDiffers], "a.gemini") {
		t.Fatalf("problems: %v", r.Problems)
	}
}
