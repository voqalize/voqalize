// Command selfcheck proves the judge judges. It relabels Python's own
// results as Node's, with an empty overlay, and requires "same" everywhere
// and exit 0; then it spoils one thing at a time (a result deleted, a value
// changed, a results file gone) in each layer and requires exit 1 every time.
//
//	make selfcheck        (after make python-results)
//
// Layer 7 has no Python results of its own yet, so its file here is made up:
// it checks how the judge reads one, not Python. Layer 6 has no
// rule in the judge yet.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

const source = "@voqalize/agent-sdk"

type object = map[string]any

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "selfcheck:", err)
		os.Exit(1)
	}
}

func run() error {
	work, err := filepath.Abs(filepath.Join("build", "selfcheck"))
	if err != nil {
		return err
	}
	if err := os.RemoveAll(work); err != nil {
		return err
	}
	clean := filepath.Join(work, "clean")
	if err := relabel(clean); err != nil {
		return err
	}
	bin := filepath.Join(work, "report")
	if out, err := exec.Command("go", "build", "-o", bin, "./cmd/report").CombinedOutput(); err != nil {
		return fmt.Errorf("go build: %v\n%s", err, out)
	}

	code, out, err := judge(bin, clean)
	if err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("Python relabelled as Node: exit %d, want 0\n%s", code, out)
	}
	n, err := allSame(filepath.Join(clean, "verdicts.json"))
	if err != nil {
		return err
	}
	fmt.Printf("Python relabelled as Node, empty overlay: exit 0, %s\n", n)

	failed := 0
	for _, m := range mutations() {
		dir := filepath.Join(work, "spoiled")
		if err := os.RemoveAll(dir); err != nil {
			return err
		}
		if err := os.CopyFS(dir, os.DirFS(clean)); err != nil {
			return err
		}
		if err := m.spoil(filepath.Join(dir, m.file)); err != nil {
			return fmt.Errorf("%s: %w", m.name, err)
		}
		code, out, err := judge(bin, dir)
		if err != nil {
			return err
		}
		switch {
		case code != 1:
			failed++
			fmt.Printf("  NOT CAUGHT (exit %d): %s\n", code, m.name)
		case !strings.Contains(out, m.want):
			failed++
			fmt.Printf("  WRONG REASON: %s: the output lacks %q\n%s", m.name, m.want, out)
		case m.errors == 0 && strings.Contains(out, "Result:"):
			failed++
			fmt.Printf("  READ ALL THE SAME: %s\n%s", m.name, out)
		case m.errors > 0 && !strings.Contains(out, "FAIL ("+plural(m.errors)+")"):
			failed++
			fmt.Printf("  MORE THAN THE ONE THING SPOILED: %s\n%s", m.name, out)
		default:
			fmt.Printf("  exit 1: %s\n", m.name)
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d spoiled runs were not judged right", failed)
	}
	return nil
}

func plural(n int) string {
	if n == 1 {
		return "1 error"
	}
	return fmt.Sprintf("%d errors", n)
}

// judge runs the report on a folder as relabel lays it out.
func judge(bin, dir string) (int, string, error) {
	at := func(p string) string { return filepath.Join(dir, p) }
	cmd := exec.Command(bin, "-lang", "node", "-overlay", at("differs.yaml"), "-pins", at("pins"), "-map", at("surface.yaml"),
		"-surface", at("node.json"), "-results", at("results"), "-python-results", at("python"), "-verdicts", at("verdicts.json"))
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), string(out), nil
	}
	return 0, string(out), err
}

// allSame checks that every verdict is "same" (every Node item: a target; a
// call that is not made: n/a),
// and says how many there are.
func allSame(path string) (string, error) {
	var v map[string]map[string]string
	if err := readJSON(path, &v); err != nil {
		return "", err
	}
	var counts []string
	for _, layer := range []string{"surface", "wire", "frames", "stage", "contract", "calls"} {
		if len(v[layer]) == 0 {
			return "", fmt.Errorf("layer %s has no verdicts", layer)
		}
		for id, got := range v[layer] {
			if layer == "calls" && got == "n/a" {
				continue // no call: the judge says where that is right
			}
			if got != "same" {
				return "", fmt.Errorf("%s: %s is %q, want same", layer, id, got)
			}
		}
		counts = append(counts, fmt.Sprintf("%d %s", len(v[layer]), layer))
	}
	for id, got := range v["surface_target"] {
		if got != "target" {
			return "", fmt.Errorf("surface: %s is %q, want target", id, got)
		}
	}
	return "all same: " + strings.Join(counts, ", "), nil
}

// ─── Python as Node ──────────────────────────────────────────────────────────

func relabel(dir string) error {
	if err := os.MkdirAll(filepath.Join(dir, "pins"), 0o755); err != nil {
		return err
	}
	overlay := "language: node\nsource: \"" + source + "\"\n"
	if err := os.WriteFile(filepath.Join(dir, "differs.yaml"), []byte(overlay), 0o644); err != nil {
		return err
	}

	// Layer 1: the same names; a command-line flag in the flag format.
	var surface object
	if err := readJSON(filepath.Join("surface", "python.json"), &surface); err != nil {
		return err
	}
	python := surface["source"].(string)
	surface["language"], surface["source"] = "node", source
	items := object{}
	for _, x := range surface["items"].([]any) {
		it := x.(object)
		id := it["id"].(string)
		items[id] = object{"status": "same", "node": id}
		if it["kind"] == "cli_flag" {
			sig, err := flagFormat(it["signature"].(string))
			if err != nil {
				return fmt.Errorf("%s: %w", id, err)
			}
			it["signature"] = sig
		}
	}
	if err := writeJSON(filepath.Join(dir, "node.json"), surface); err != nil {
		return err
	}
	// JSON is YAML.
	if err := writeJSON(filepath.Join(dir, "surface.yaml"), object{"python": python, "items": items}); err != nil {
		return err
	}

	// Layer 2: what frames.json records of Python's codec, as a result.
	var golden object
	if err := readJSON(filepath.Join("golden", "frames.json"), &golden); err != nil {
		return err
	}
	var wire []any
	for _, x := range golden["cases"].([]any) {
		c := x.(object)
		r := object{"name": c["name"]}
		if c["decode_only"] == true {
			for from, to := range map[string]string{"expect": "decoded", "expect_error": "error", "expect_lenient": "decoded_lenient", "expect_lenient_error": "error_lenient"} {
				if v, ok := c[from]; ok {
					r[to] = v
				}
			}
		} else {
			r["hex"], r["decoded"] = c["hex"], c["decoded"]
		}
		wire = append(wire, r)
	}
	results := filepath.Join(dir, "results")
	if err := writeJSON(filepath.Join(results, "wire.json"), object{"source": source, "cases": wire}); err != nil {
		return err
	}

	// Layers 3 to 5: Python's own results.
	for _, name := range []string{"frames.json", "stage.json", "contract.json"} {
		b, err := os.ReadFile(filepath.Join("results", "python", name))
		if err != nil {
			return fmt.Errorf("%w (make python-results writes it)", err)
		}
		if err := write(filepath.Join(dir, "python", name), b); err != nil {
			return err
		}
		from, to := fmt.Sprintf("%q", python), fmt.Sprintf("%q", source)
		if bytes.Count(b, []byte(`"source": `+from)) != 1 {
			return fmt.Errorf("%s does not name its source, %s, once", name, from)
		}
		if err := write(filepath.Join(results, name), bytes.Replace(b, []byte(`"source": `+from), []byte(`"source": `+to), 1)); err != nil {
			return err
		}
	}

	return writeCalls(filepath.Join(results, "calls.json"), surface)
}

// writeCalls makes up a calls.json (layer 7) in which everything ran and
// agreed: every kit against every brain, on every scenario of Python's
// catalog. What a plain brain does not run has no call to compare.
func writeCalls(path string, surface object) error {
	var suite []struct {
		Name     string `json:"name"`
		NeedsRef bool   `json:"requires_reference"`
	}
	for _, x := range surface["items"].([]any) {
		if it := x.(object); it["id"] == "voqalize.conformance.CATALOG" {
			if err := json.Unmarshal([]byte(it["value"].(string)), &suite); err != nil {
				return err
			}
		}
	}
	aspects := []string{"verdict", "brain frames, Python kit", "brain frames, Node kit", "driver frames, Python brain", "driver frames, Node brain"}
	var runs, groups []any
	for _, group := range []string{"reference", "plain"} {
		for _, kit := range []string{"python", "node"} {
			for _, brain := range []string{"python", "node"} {
				run := object{"group": group, "kit": kit, "brain": brain, "exit": 0, "passed": len(suite), "failed": 0, "skipped": 0}
				if group == "plain" { // it does not greet, and knows no commands
					run["exit"], run["passed"], run["failed"], run["skipped"] = 1, 3, 1, 13
				}
				runs = append(runs, run)
			}
		}
		row := func(name string, verdict, call bool) object {
			cells := object{}
			for i, a := range aspects {
				status := "same"
				if i == 0 && !verdict || i > 0 && !call {
					status = "n/a"
				}
				cells[a] = object{"status": status}
			}
			return object{"name": name, "cells": cells}
		}
		scenarios := []any{row("(probe)", false, true)}
		for _, s := range suite {
			scenarios = append(scenarios, row(s.Name, true, group == "reference" || !s.NeedsRef))
		}
		groups = append(groups, object{"name": group, "scenarios": scenarios})
	}
	return writeJSON(path, object{"source": source, "repeats": 1, "aspects": aspects, "runs": runs, "groups": groups, "notes": []any{}, "errors": []any{}})
}

// flagFormat writes a Python flag's signature in the format a language's
// lister uses (CONTRACT.md, "CLI"). Python's own flags need only these.
func flagFormat(sig string) (string, error) {
	if !strings.Contains(sig, "names=") {
		return sig, nil // a positional: the same in both
	}
	f := map[string]string{}
	for _, tok := range strings.Fields(sig) {
		k, v, _ := strings.Cut(tok, "=")
		f[k] = v
	}
	typ, def := "string", `""`
	switch {
	case f["action"] == "storetrue":
		typ, def = "bool", "false"
	case f["type"] == "int":
		typ, def = "int", f["default"]
	case f["type"] == "float":
		typ, def = "float64", f["default"]
	case f["type"] != "" || f["action"] != "":
		return "", fmt.Errorf("cannot write flag %q in the flag format", sig)
	case f["default"] != "":
		def = `"` + strings.Trim(f["default"], "'") + `"`
	}
	return fmt.Sprintf("names=%s type=%s default=%s", f["names"], typ, def), nil
}

// ─── Spoiling it ─────────────────────────────────────────────────────────────

type mutation struct {
	name, file string
	spoil      func(path string) error
	want       string // the output must name this
	errors     int    // how many errors the report must count; 0: the judge must refuse to read the file
}

func mutations() []mutation {
	first := func(m object, key string) object { return m[key].([]any)[0].(object) }
	dropFirst := func(key string) func(object) {
		return func(m object) { m[key] = m[key].([]any)[1:] }
	}
	const (
		wire, frames, stage, con, calls = "results/wire.json", "results/frames.json", "results/stage.json", "results/contract.json", "results/calls.json"
	)
	// one item of the interface
	item := func(id string, f func(it object)) func(string) error {
		return edit(func(m object) {
			for _, x := range m["items"].([]any) {
				if it := x.(object); it["id"] == id {
					f(it)
				}
			}
		})
	}
	const retry = "voqalize.sdk.voice._RETRY_TEXT"
	return []mutation{
		{"interface: a name deleted", "node.json", edit(func(m object) {
			m["items"] = slices.DeleteFunc(m["items"].([]any), func(x any) bool { return x.(object)["id"] == "voqalize.sdk.Session.end" })
		}), "missing target", 1},
		{"interface: a name of another kind", "node.json", edit(func(m object) {
			for _, x := range m["items"].([]any) {
				if x.(object)["id"] == "voqalize.sdk.Session.end" {
					x.(object)["kind"] = "class"
				}
			}
		}), "kind mismatch", 1},
		{"interface: a name that is only a stub", "node.json", edit(func(m object) {
			for _, x := range m["items"].([]any) {
				if x.(object)["id"] == "voqalize.sdk.Session.end" {
					x.(object)["stub"] = true
				}
			}
		}), "stub", 1},
		{"interface: one character of the retry note", "node.json", edit(func(m object) {
			for _, x := range m["items"].([]any) {
				if it := x.(object); it["id"] == "voqalize.sdk.voice._RETRY_TEXT" {
					it["value"] = strings.Replace(it["value"].(string), ",", "", 1)
				}
			}
		}), "value differs", 1},
		{"interface: the retry note has no value", "node.json", item(retry, func(it object) { delete(it, "value") }), "value differs", 1},
		{"interface: the retry note is not a constant", "node.json", item(retry, func(it object) { it["kind"] = "attribute" }), "value differs", 1},
		{"interface: another package's", "node.json", edit(func(m object) { m["source"] = source + "-go@1.0.0" }), "input", 1},
		{"interface: the file gone", "node.json", os.Remove, "no such file", 0},

		{"wire: a result deleted", wire, edit(dropFirst("cases")), "missing wire result", 1},
		{"wire: a byte changed", wire, edit(func(m object) {
			for _, x := range m["cases"].([]any) {
				if h, ok := x.(object)["hex"].(string); ok && len(h) > 4 {
					x.(object)["hex"] = h[:len(h)-1] + map[bool]string{true: "1", false: "0"}[h[len(h)-1] == '0']
					return
				}
			}
		}), "golden differs", 1},
		{"wire: 0 for -0.0", wire, replace(`"neg_zero": -0.0`, `"neg_zero": 0`), "golden differs", 1},
		{"wire: a crash where Python refuses the bytes", wire, edit(func(m object) {
			for _, x := range m["cases"].([]any) {
				if c := x.(object); c["error"] != nil {
					c["error"] = "[runner] TypeError: codec is not a function"
					return
				}
			}
		}), "runner trouble", 1},
		{"wire: a second document", wire, add("{}"), "wire.json", 0},
		{"wire: the file gone", wire, os.Remove, "wire.json is absent", 1},

		{"frames: a result deleted", frames, edit(dropFirst("cases")), "missing case result", 1},
		{"frames: a value changed", frames, edit(func(m object) { first(m, "cases")["ended"] = "hung" }), "case differs", 1},
		{"frames: a second document", frames, add("{}"), "trailing data", 0},
		{"frames: a repeated key", frames, replace(`"source":`, `"source": "x", "source":`), "repeated key", 0},
		{"frames: the file gone", frames, os.Remove, "frames.json is absent", 1},

		{"stage: a result deleted", stage, edit(dropFirst("cases")), "missing stage case result", 1},
		{"stage: a value changed", stage, edit(func(m object) {
			first(first(m, "cases"), "steps")["events"] = []any{"spoiled"}
		}), "stage case differs", 1},
		{"stage: a result listed pending instead", stage, edit(func(m object) {
			m["pending"] = []any{object{"name": first(m, "cases")["name"], "why": "not written yet"}}
			dropFirst("cases")(m)
		}), "stage case listed pending", 2},
		{"stage: a merge conflict's end", stage, add(">>>>>>> branch"), "stage.json", 0},
		{"stage: the file gone", stage, os.Remove, "stage.json is absent", 1},

		{"contract: a result deleted", con, edit(dropFirst("runs")), "missing contract result", 1},
		{"contract: a value changed", con, edit(func(m object) {
			first(first(m, "runs"), "steps")["context"] = []any{"spoiled"}
		}), "contract differs", 1},
		{"contract: 0 for -0.0 in a request", con, replace(`"nz": -0.0`, `"nz": 0`), "contract differs", 1},
		{"contract: a key in capitals", con, replace(`"source":`, `"SOURCE":`), "unknown field", 0},
		{"contract: the file gone", con, os.Remove, "contract.json is absent", 1},

		{"calls: a result deleted", calls, edit(func(m object) {
			g := first(m, "groups")
			g["scenarios"] = g["scenarios"].([]any)[:17]
		}), "missing call result", 1},
		{"calls: a value changed", calls, edit(func(m object) {
			first(first(m, "groups"), "scenarios")["cells"].(object)["brain frames, Node kit"] = object{"status": "differs", "detail": "spoiled"}
		}), "call differs", 1},
		{"calls: nothing compared", calls, edit(func(m object) {
			for _, c := range first(first(m, "groups"), "scenarios")["cells"].(object) {
				c.(object)["status"] = "n/a"
			}
		}), "nothing was compared", 4},
		{"calls: no run", calls, edit(func(m object) { m["runs"] = []any{} }), "conformance run", 8},
		{"calls: a run that failed", calls, edit(func(m object) { first(m, "runs")["exit"] = 1 }), "conformance run", 1},
		{"calls: the file gone", calls, os.Remove, "calls.json is absent", 1},

		{"a results file nothing reads", "results/frames2.json", add("{}"), "frames2.json", 0},
		{"a pin no layer reads", "pins/frame/overlap.json", add("{}"), "nothing reads this", 0},
		{"another SDK's results", frames, edit(func(m object) { m["source"] = "voqalize-agent-sdk 0.18.0" }), "case source", 1},
		{"Python fails a case", "python/stage.json", edit(func(m object) {
			first(first(m, "cases"), "steps")["events"] = []any{"spoiled"}
		}), "stage case python fails", 1},
		{"Python's results gone", "python/contract.json", os.Remove, "Python's contract.json is absent", 1},
		{"a layer marked pending that has results", "differs.yaml", func(p string) error {
			f, err := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0)
			if err != nil {
				return err
			}
			_, err = f.WriteString("layers:\n  frames: {pending: 1, reason: \"no runner yet\"}\n")
			return errors.Join(err, f.Close())
		}, "pending but has results", 1},
	}
}

// replace changes the first of some text in a file; the text must be there.
func replace(from, to string) func(string) error {
	return func(path string) error {
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if !bytes.Contains(b, []byte(from)) {
			return fmt.Errorf("%s does not hold %s", path, from)
		}
		return write(path, bytes.Replace(b, []byte(from), []byte(to), 1))
	}
}

// add writes text at a file's end, making the file if there is none.
func add(text string) func(string) error {
	return func(path string) error {
		b, err := os.ReadFile(path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return write(path, append(b, text...))
	}
}

func edit(f func(object)) func(string) error {
	return func(path string) error {
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		// A Stage result may hold half of a surrogate pair, which
		// encoding/json would replace: hide the escapes from it.
		escape, hidden := []byte(`\ud`), []byte(`\u0001d`)
		var m object
		if err := decode(bytes.ReplaceAll(b, escape, hidden), &m); err != nil {
			return err
		}
		f(m)
		if b, err = json.Marshal(m); err != nil {
			return err
		}
		return write(path, bytes.ReplaceAll(b, hidden, escape))
	}
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return decode(b, v)
}

func decode(b []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	return dec.Decode(v)
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return write(path, append(b, '\n'))
}

func write(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}
