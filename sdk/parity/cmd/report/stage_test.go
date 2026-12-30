package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The clean fixture's layer 4: two cases the same, one accepted difference
// (pinned).
func TestStageClean(t *testing.T) {
	r := analyze(loadClean(t))
	if !r.OK() {
		t.Fatalf("errors: %v", r.Problems)
	}
	if got := r.StageCounts; got[CaseSame] != 2 || got[CaseExempt] != 1 || got[CasePending] != 0 {
		t.Fatalf("counts = %v", got)
	}
	if len(r.StageNotes) != 1 || !strings.Contains(r.StageNotes[0], "`key_order`: Go writes the args sorted") {
		t.Fatalf("notes = %v", r.StageNotes)
	}
}

func stageResult(m map[string]any, name string) map[string]any {
	for _, c := range m["cases"].([]any) {
		if c.(map[string]any)["name"] == name {
			return c.(map[string]any)
		}
	}
	return nil
}

func dropStage(name string) func(m map[string]any) {
	return func(m map[string]any) {
		m["cases"] = slices.DeleteFunc(m["cases"].([]any), func(c any) bool { return c.(map[string]any)["name"] == name })
	}
}

func firstEvents(c map[string]any) []any {
	return c["steps"].([]any)[0].(map[string]any)["events"].([]any)
}

func TestStageErrors(t *testing.T) {
	for _, tc := range []struct {
		name  string
		edit  func(t *testing.T, dir string, p Paths)
		class string
		id    string
	}{
		{"go differs", func(t *testing.T, _ string, p Paths) {
			editJSON(t, p.result("stage"), func(m map[string]any) {
				c := stageResult(m, "all_topics")
				firstEvents(c)[0] = `return "c2"`
			})
		}, ClassStageDiffers, "all_topics"},
		{"go log differs", func(t *testing.T, _ string, p Paths) {
			editJSON(t, p.result("stage"), func(m map[string]any) {
				c := stageResult(m, "all_topics")
				c["steps"].([]any)[0].(map[string]any)["log"] = []any{}
			})
		}, ClassStageDiffers, "all_topics"},
		{"python fails", func(t *testing.T, _ string, p Paths) {
			editJSON(t, p.python("stage"), func(m map[string]any) {
				firstEvents(stageResult(m, "later"))[0] = "return null"
			})
		}, ClassStagePythonFails, "later"},
		{"go missing", func(t *testing.T, _ string, p Paths) {
			editJSON(t, p.result("stage"), dropStage("later"))
		}, ClassStageMissing, "later"},
		{"listed pending in the results", func(t *testing.T, _ string, p Paths) {
			editJSON(t, p.result("stage"), func(m map[string]any) {
				dropStage("later")(m)
				m["pending"] = []any{map[string]any{"name": "later", "why": "not written yet"}}
			})
		}, ClassStageListed, "later"},
		{"python missing", func(t *testing.T, _ string, p Paths) {
			editJSON(t, p.python("stage"), func(m map[string]any) {
				dropStage("later")(m)
			})
		}, ClassStageMissing, "later"},
		{"stale result", func(t *testing.T, _ string, p Paths) {
			editJSON(t, p.result("stage"), func(m map[string]any) {
				m["pending"] = []any{map[string]any{"name": "gone", "why": "x"}}
			})
		}, ClassStageStale, "gone"},
		{"pin missing", func(t *testing.T, dir string, p Paths) {
			os.Remove(filepath.Join(p.Pins, "stage", "key_order.json"))
		}, ClassStagePinMissing, "key_order"},
		{"pin differs", func(t *testing.T, _ string, p Paths) {
			editJSON(t, p.result("stage"), func(m map[string]any) {
				firstEvents(stageResult(m, "key_order"))[0] = `return {"a": 3, "b": 1}`
			})
		}, ClassStagePinDiffers, "key_order"},
		{"accepted but same", func(t *testing.T, _ string, p Paths) {
			editJSON(t, p.result("stage"), func(m map[string]any) {
				firstEvents(stageResult(m, "key_order"))[0] = `return {"b": 1, "a": 2}`
			})
		}, ClassStageSameExempt, "key_order"},
		{"stale pin", func(t *testing.T, _ string, p Paths) {
			b, _ := os.ReadFile(filepath.Join(p.Pins, "stage", "key_order.json"))
			os.WriteFile(filepath.Join(p.Pins, "stage", "later.json"), []byte(strings.Replace(string(b), "key_order", "later", 1)), 0o644)
		}, ClassStagePinStale, "later"},
		{"source", func(t *testing.T, _ string, p Paths) {
			editJSON(t, p.python("stage"), func(m map[string]any) { m["source"] = "voqalize-agent-sdk 0.17.0" })
		}, ClassStageSource, ""},
		{"topic gap", func(t *testing.T, _ string, p Paths) {
			editJSON(t, filepath.Join(p.Shared, "stage", "cases", "all_topics.json"), func(m map[string]any) {
				m["topics"] = []any{"mirror", "move_classes"}
			})
		}, ClassStageTopicGap, "watch"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, p := copyClean(t)
			tc.edit(t, dir, p)
			in, err := loadInputs(p)
			if err != nil {
				t.Fatal(err)
			}
			r := analyze(in)
			if ids := classes(r)[tc.class]; !slices.Contains(ids, tc.id) {
				t.Fatalf("want %s %q, got %v", tc.class, tc.id, r.Problems)
			}
			for _, pr := range r.Problems {
				if pr.Layer == LayerStage && !strings.Contains(pr.String(), "[layer 4]") {
					t.Fatalf("problem %q does not name layer 4", pr.String())
				}
			}
		})
	}
}

// A case breaking the schema is unreadable input.
func TestStageBadCase(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(m map[string]any)
		want string
	}{
		{"unknown key", func(m map[string]any) { m["extra"] = 1 }, "unknown field"},
		{"two actions", func(m map[string]any) {
			m["steps"].([]any)[0].(map[string]any)["state"] = true
		}, "more than one action"},
		{"unknown step", func(m map[string]any) {
			m["steps"] = []any{map[string]any{"jump": true}}
		}, "unknown step key"},
		{"advance not a multiple of 125", func(m map[string]any) {
			m["steps"] = []any{map[string]any{"advance_ms": 100}}
		}, "multiple of 125"},
		{"unknown topic", func(m map[string]any) { m["topics"] = []any{"dancing"} }, "topic"},
		{"moves and spec", func(m map[string]any) { m["spec"] = map[string]any{} }, "exactly one of moves and spec"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, p := copyClean(t)
			editJSON(t, filepath.Join(p.Shared, "stage", "cases", "later.json"), tc.edit)
			if _, err := loadInputs(p); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestStageDuplicateResult(t *testing.T) {
	in := loadClean(t)
	bad := in.StageTarget.Cases[0]
	bad.Steps = nil
	in.StageTarget.Cases = append(in.StageTarget.Cases, bad)
	if got := classes(analyze(in))[ClassStageStale]; len(got) != 1 {
		t.Errorf("two Stage results of one case: %v", got)
	}
}
