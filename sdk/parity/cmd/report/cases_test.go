package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The clean fixture's layer 3: nine invariant cases and another one the same,
// one accepted difference.
func TestCasesClean(t *testing.T) {
	r := analyze(loadClean(t))
	if !r.OK() {
		t.Fatalf("errors: %v", r.Problems)
	}
	if got := r.CaseCounts; got[CaseSame] != 10 || got[CaseExempt] != 1 || got[CasePending] != 0 {
		t.Fatalf("counts = %v", got)
	}
	if len(r.CaseNotes) != 1 || !strings.Contains(r.CaseNotes[0], "`overlap`: Go runs the hook one call at a time") {
		t.Fatalf("notes = %v", r.CaseNotes)
	}
}

// editJSON rewrites one JSON file of a copied fixture.
func editJSON(t *testing.T, path string, edit func(m map[string]any)) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	edit(m)
	b, _ = json.MarshalIndent(m, "", "  ")
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func resultCases(m map[string]any) []any { return m["cases"].([]any) }

func caseResult(m map[string]any, name string) map[string]any {
	for _, c := range resultCases(m) {
		if c.(map[string]any)["name"] == name {
			return c.(map[string]any)
		}
	}
	return nil
}

func TestCasesErrors(t *testing.T) {
	for _, tc := range []struct {
		name  string
		edit  func(t *testing.T, dir string, p Paths)
		class string
		id    string
	}{
		{"python differs from expect", func(t *testing.T, _ string, p Paths) {
			editJSON(t, p.python("frames"), func(m map[string]any) {
				caseResult(m, "inv_brackets_balance")["ended"] = "hung"
			})
		}, ClassCasePythonFails, "inv_brackets_balance"},
		{"go differs", func(t *testing.T, _ string, p Paths) {
			editJSON(t, p.result("frames"), func(m map[string]any) {
				caseResult(m, "inv_brackets_balance")["steps"].([]any)[0].(map[string]any)["frames"] = []any{map[string]any{"end": map[string]any{}}}
			})
		}, ClassCaseDiffers, "inv_brackets_balance"},
		{"accepted but same", func(t *testing.T, _ string, p Paths) {
			editJSON(t, p.result("frames"), func(m map[string]any) {
				py := caseResult(m, "inv_brackets_balance")
				c := caseResult(m, "overlap")
				c["steps"] = py["steps"]
			})
		}, ClassCaseSameExempt, "overlap"},
		{"accepted without pin", func(t *testing.T, dir string, p Paths) {
			if err := os.Remove(filepath.Join(dir, "pins", "frames", "overlap.json")); err != nil {
				t.Fatal(err)
			}
		}, ClassCasePinMissing, "overlap"},
		{"accepted case differs from its pin", func(t *testing.T, _ string, p Paths) {
			// A new difference inside an accepted one: Go's frames change in
			// a step the pin recorded.
			editJSON(t, p.result("frames"), func(m map[string]any) {
				caseResult(m, "overlap")["steps"].([]any)[0].(map[string]any)["frames"] = []any{map[string]any{"end": map[string]any{}}, map[string]any{"end": map[string]any{}}}
			})
		}, ClassCasePinDiffers, "overlap"},
		{"accepted case ends otherwise than its pin", func(t *testing.T, _ string, p Paths) {
			editJSON(t, p.result("frames"), func(m map[string]any) { caseResult(m, "overlap")["ended"] = "hung" })
		}, ClassCasePinDiffers, "overlap"},
		{"pin of a case the overlay does not accept", func(t *testing.T, dir string, p Paths) {
			editJSON(t, filepath.Join(dir, "pins", "frames", "overlap.json"), func(m map[string]any) {
				m["name"] = "inv_brackets_balance"
			})
			if err := os.Rename(filepath.Join(dir, "pins", "frames", "overlap.json"),
				filepath.Join(dir, "pins", "frames", "inv_brackets_balance.json")); err != nil {
				t.Fatal(err)
			}
			// Pin overlap again, so the only error is the stale pin.
			editJSON(t, p.result("frames"), func(m map[string]any) {
				b, _ := json.MarshalIndent(caseResult(m, "overlap"), "", "  ")
				if err := os.WriteFile(filepath.Join(dir, "pins", "frames", "overlap.json"), b, 0o644); err != nil {
					t.Fatal(err)
				}
			})
		}, ClassCasePinStale, "inv_brackets_balance"},
		{"pin of no case", func(t *testing.T, dir string, p Paths) {
			b := []byte(`{"name": "gone", "steps": [], "ended": "ok"}`)
			if err := os.WriteFile(filepath.Join(dir, "pins", "frames", "gone.json"), b, 0o644); err != nil {
				t.Fatal(err)
			}
		}, ClassCasePinStale, "gone"},
		{"missing go result", func(t *testing.T, _ string, p Paths) {
			editJSON(t, p.result("frames"), func(m map[string]any) {
				m["cases"] = slices.DeleteFunc(resultCases(m), func(c any) bool { return c.(map[string]any)["name"] == "inv_watermark_one_way" })
			})
		}, ClassCaseMissing, "inv_watermark_one_way"},
		{"stale result", func(t *testing.T, _ string, p Paths) {
			editJSON(t, p.result("frames"), func(m map[string]any) {
				m["cases"] = append(resultCases(m), map[string]any{"name": "gone", "steps": []any{}, "ended": "ok"})
			})
		}, ClassCaseStale, "gone"},
		{"two results of one case", func(t *testing.T, _ string, p Paths) {
			editJSON(t, p.result("frames"), func(m map[string]any) { m["cases"] = append(resultCases(m), resultCases(m)[0]) })
		}, ClassCaseStale, "configure_later"},
		{"source", func(t *testing.T, _ string, p Paths) {
			editJSON(t, p.python("frames"), func(m map[string]any) { m["source"] = "voqalize-agent-sdk 0.17.0" })
		}, ClassCaseSource, ""},
		{"invariant without case", func(t *testing.T, dir string, p Paths) {
			editJSON(t, filepath.Join(p.Shared, "cases", "inv_watermark_one_way.json"), func(m map[string]any) { delete(m, "invariant") })
		}, ClassCaseInvariantGap, "watermark_one_way"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, p := copyClean(t)
			tc.edit(t, dir, p)
			in, err := loadInputs(p)
			if err != nil {
				t.Fatal(err)
			}
			r := analyze(in)
			if got := classes(r); len(r.Problems) != 1 || len(got[tc.class]) != 1 || got[tc.class][0] != tc.id {
				t.Fatalf("problems = %v, want one %s %q", r.Problems, tc.class, tc.id)
			}
		})
	}
}

// A bad case file is an unreadable input.
func TestCasesBadCase(t *testing.T) {
	_, p := copyClean(t)
	editJSON(t, filepath.Join(p.Shared, "cases", "overlap.json"), func(m map[string]any) { m["surprise"] = true })
	if _, err := loadInputs(p); err == nil || !strings.Contains(err.Error(), "surprise") {
		t.Fatalf("err = %v, want the unknown key named", err)
	}
	// So is a language's own mark: a shared case holds none.
	_, p = copyClean(t)
	editJSON(t, filepath.Join(p.Shared, "cases", "overlap.json"), func(m map[string]any) { m["go_differs"] = "a reason long enough" })
	if _, err := loadInputs(p); err == nil || !strings.Contains(err.Error(), "go_differs") {
		t.Fatalf("err = %v, want the unknown key named", err)
	}
}
