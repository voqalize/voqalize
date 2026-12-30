package main

import (
	"os"
	"strings"
	"testing"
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
		"1 of 10 cells differ",
		"| greeting | same | differs | same | same | same |",
		"call differs: `plain/greeting`: brain frames, Python kit: event 2 of 3/3 differs: / a: x / b: y",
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

// A file that compared nothing, or a scenario with a cell left out, has not
// run.
func TestCallsMissingResults(t *testing.T) {
	for name, tc := range map[string]struct {
		edit func(m map[string]any)
		want string
	}{
		"no group":    {func(m map[string]any) { m["groups"] = []any{} }, "nothing was compared"},
		"no scenario": {func(m map[string]any) { m["groups"].([]any)[0].(map[string]any)["scenarios"] = []any{} }, "has no scenario"},
		"no cell": {func(m map[string]any) {
			s := m["groups"].([]any)[0].(map[string]any)["scenarios"].([]any)[1].(map[string]any)
			delete(s["cells"].(map[string]any), "verdict")
		}, "no cell for verdict"},
	} {
		t.Run(name, func(t *testing.T) {
			dir, p := copyClean(t)
			editJSON(t, p.result("calls"), tc.edit)
			code, md, _ := runPaths(t, dir, p)
			if code != 1 || !strings.Contains(md, "Result: FAIL (1 error)") || !strings.Contains(md, tc.want) {
				t.Fatalf("exit %d, want 1 and %q:\n%s", code, tc.want, md)
			}
		})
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
