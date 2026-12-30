package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/voqalize/voqalize/sdk/parity/internal/calltrace"
)

// A differing cell and a bench error are layer 7 errors; the report still
// renders the table.
func TestCallsDiffersIsAnError(t *testing.T) {
	dir, p := copyClean(t)
	b, _ := os.ReadFile(p.result("calls"))
	s := strings.Replace(string(b),
		`{"name": "greeting", "cells": {"verdict": {"status": "same"}, "brain frames, Python kit": {"status": "same"}`,
		`{"name": "greeting", "cells": {"verdict": {"status": "same"}, "brain frames, Python kit": {"status": "differs", "detail": "event 2 of 3/3 differs:\n  a: x\n  b: y"}`, 1)
	s = strings.Replace(s, `"errors": []`, `"errors": ["plain/python-kit/python-brain: 3 connections for 2 expected"]`, 1)
	if s == string(b) {
		t.Fatal("fixture did not change")
	}
	os.WriteFile(p.result("calls"), []byte(s), 0o644)
	code, md, stderr := runPaths(t, dir, p)
	if code != 1 {
		t.Fatalf("exit %d, want 1; stderr: %s", code, stderr)
	}
	for _, want := range []string{
		"Result: FAIL (2 errors)",
		"1 of 126 cells differ",
		"| greeting | same | differs | same | same | same |",
		"call differs: `reference/greeting`: brain frames, Python kit: event 2 of 3/3 differs: / a: x / b: y",
		"calls bench: plain/python-kit/python-brain: 3 connections for 2 expected",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("report.md lacks %q:\n%s", want, md)
		}
	}
}

// calls.json is read strictly.
func TestCallsStrict(t *testing.T) {
	for name, edit := range map[string][2]string{
		"unknown key":    {`"repeats": 1,`, `"repeats": 1, "extra": 1,`},
		"unknown status": {`"verdict": {"status": "n/a"}`, `"verdict": {"status": "maybe"}`},
		"unknown aspect": {`"verdict": {"status": "n/a"}`, `"verdicts": {"status": "n/a"}`},
	} {
		t.Run(name, func(t *testing.T) {
			dir, p := copyClean(t)
			b, _ := os.ReadFile(p.result("calls"))
			s := strings.Replace(string(b), edit[0], edit[1], 1)
			if s == string(b) {
				t.Fatal("fixture did not change")
			}
			os.WriteFile(p.result("calls"), []byte(s), 0o644)
			if code, _, stderr := runPaths(t, dir, p); code != 1 || !strings.Contains(stderr, "calls.json") {
				t.Fatalf("exit %d, stderr %q; want 1 naming calls.json", code, stderr)
			}
		})
	}
}

// Whatever did not run is an error, though no cell differs.
func TestCallsThatDidNotRun(t *testing.T) {
	last := func(in *Inputs) *calltrace.Group { return &in.Calls.Groups[1] } // plain
	for name, tc := range map[string]struct {
		edit func(in *Inputs)
		n    int // problems
		want string
	}{
		"every cell n/a": {func(in *Inputs) {
			for _, g := range in.Calls.Groups {
				for _, s := range g.Scenarios {
					for a := range s.Cells {
						s.Cells[a] = calltrace.Cell{Status: calltrace.NA}
					}
				}
			}
		}, 126, "nothing was compared"},
		"one scenario and no run": {func(in *Inputs) {
			in.Calls.Groups = in.Calls.Groups[:1]
			in.Calls.Groups[0].Scenarios = in.Calls.Groups[0].Scenarios[:1]
			in.Calls.Runs = nil
		}, 10, "no greeting, no single_turn"},
		"every kit run failed": {func(in *Inputs) {
			for i := range in.Calls.Runs {
				run := &in.Calls.Runs[i]
				run.Exit, run.Passed, run.Failed, run.Skipped = 1, 0, 17, 0
			}
		}, 8, "0 passed, 17 failed, 0 skipped, exit 1, want 17 passed"},
		"a reference run with another exit code": {func(in *Inputs) { in.Calls.Runs[0].Exit = 1 }, 1, "exit 1, want 17 passed"},
		"a reference run that skipped one": {func(in *Inputs) {
			in.Calls.Runs[0].Passed, in.Calls.Runs[0].Skipped = 16, 1
		}, 1, "1 skipped"},
		"a plain run that says all passed": {func(in *Inputs) { in.Calls.Runs[7].Exit = 0 }, 1, "exit 0, want 3 passed"},
		"a plain run where two failed": {func(in *Inputs) {
			in.Calls.Runs[7].Passed, in.Calls.Runs[7].Failed = 2, 2
		}, 1, "2 failed"},
		"a run missing":             {func(in *Inputs) { in.Calls.Runs = in.Calls.Runs[1:] }, 1, "no run of it"},
		"a run twice":               {func(in *Inputs) { in.Calls.Runs = append(in.Calls.Runs, in.Calls.Runs[0]) }, 1, "two runs"},
		"a run of another language": {func(in *Inputs) { in.Calls.Runs[1].Brain = "node" }, 2, "no such run"},
		"no group":                  {func(in *Inputs) { in.Calls.Groups = nil }, 2, "has no result"},
		"a group twice":             {func(in *Inputs) { in.Calls.Groups = append(in.Calls.Groups, in.Calls.Groups[0]) }, 1, "want one group"},
		"a group of another name":   {func(in *Inputs) { in.Calls.Groups[0].Name = "custom" }, 2, "want one group"},
		"no scenario":               {func(in *Inputs) { last(in).Scenarios = nil }, 1, "no (probe), no greeting"},
		"a scenario missing":        {func(in *Inputs) { last(in).Scenarios = last(in).Scenarios[:17] }, 1, "no app_message_never_speaks"},
		"a scenario twice":          {func(in *Inputs) { last(in).Scenarios = append(last(in).Scenarios, last(in).Scenarios[1]) }, 1, "greeting twice"},
		"an invented scenario":      {func(in *Inputs) { last(in).Scenarios[1].Name = "hello" }, 5, "unknown hello"},
		"another order": {func(in *Inputs) {
			s := last(in).Scenarios
			s[1], s[2] = s[2], s[1]
		}, 1, "the order is"},
		"one cell n/a": {func(in *Inputs) {
			last(in).Scenarios[1].Cells["verdict"] = calltrace.Cell{Status: calltrace.NA}
		}, 1, "nothing was compared"},
		"a cell of a scenario that was skipped": {func(in *Inputs) {
			last(in).Scenarios[5].Cells["brain frames, Go kit"] = calltrace.Cell{Status: calltrace.Same}
		}, 1, "nothing to compare"},
		"no cell":                   {func(in *Inputs) { delete(last(in).Scenarios[1].Cells, "verdict") }, 1, "no cell for verdict"},
		"an aspect less":            {func(in *Inputs) { in.Calls.Aspects = in.Calls.Aspects[:4] }, 1, "calls.json compares"},
		"no repeat":                 {func(in *Inputs) { in.Calls.Repeats = 0 }, 1, "0 times"},
		"two repeats, not compared": {func(in *Inputs) { in.Calls.Repeats = 2 }, 1, "same across repeats"},
		"no catalog in Python": {func(in *Inputs) {
			in.Python.Items = sortItems(append(in.Python.Items[1:], SurfaceItem{ID: catalogID, Kind: "constant"}))
		}, 1, "the scenarios are not known"},
	} {
		t.Run(name, func(t *testing.T) {
			in := loadClean(t)
			tc.edit(in)
			r := analyze(in)
			if len(r.Problems) != tc.n || !strings.Contains(problemsText(r), tc.want) {
				t.Fatalf("want %d problems and %q, got %d:\n%s", tc.n, tc.want, len(r.Problems), problemsText(r))
			}
		})
	}
}

// A file that no layer reads is an error: its name is wrong.
func TestFilesNothingReads(t *testing.T) {
	for _, tc := range []struct{ folder, name string }{
		{"pins", "frame/overlap.json"}, {"pins", "overlap.json"}, {"pins", "frames/overlap.jsn"}, {"pins", "frames/old/overlap.json"},
		{"pins", "schemas/x.json"}, {"results", "frames2.json"}, {"results", "Wire.json"}, {"results", "old/wire.json"}, {"python", "wire.json"},
	} {
		dir, p := copyClean(t)
		at := filepath.Join(dir, tc.folder, filepath.FromSlash(tc.name))
		if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at, []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
		if code, _, stderr := runPaths(t, dir, p); code != 1 || !strings.Contains(stderr, filepath.Dir(tc.name)) && !strings.Contains(stderr, tc.name) {
			t.Errorf("%s/%s: exit %d, %q", tc.folder, tc.name, code, stderr)
		}
	}
}

// Layer 6 has no rule yet: the report says so, a mark is allowed, and
// results would be an error rather than silently unread.
func TestSchemasLayer(t *testing.T) {
	dir, p := copyClean(t)
	code, md, _ := runPaths(t, dir, p)
	if code != 0 || !strings.Contains(md, "Not judged for any language") {
		t.Fatalf("exit %d:\n%s", code, md)
	}
	os.WriteFile(p.result("schemas"), []byte("{}"), 0o644)
	if code, md, _ = runPaths(t, dir, p); code != 1 || !strings.Contains(md, ClassLayerUndefined) {
		t.Fatalf("with schemas.json: exit %d:\n%s", code, md)
	}
}
