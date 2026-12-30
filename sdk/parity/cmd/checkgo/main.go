// Command checkgo proves that this judge gives the Go SDK the verdicts the
// Go SDK's own judge gives, item by item. The Go SDK's bench is where this
// one comes from, and its cases still carry Go's marks (go_differs,
// python_only) themselves. checkgo runs Go's runners in a copy of a checkout,
// turns Go's marks into an overlay, a map and pins, and runs both judges.
//
//	make check-go GO_SDK=/path/to/voqalize-go   (after make python-results)
//
// The checkout is only read. Not compared: layer 4 of the Go repo (layer 7
// here), whose runner, cmd/calls, stayed there.
package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

const source = "github.com/voqalize/voqalize-go"

// stricter are the entries this judge refuses and Go's own accepts, with the
// reason they are right all the same. Go's judge asks nothing of a same
// constant whose value Go does not record; this one wants to be told why
// (value_ok). Each is printed, and an entry that no longer needs its line
// here is an error of this judge.
var stricter = map[string]string{
	"voqalize.conformance.CATALOG":       "a Go variable (a slice of structs: no constant can hold it); layer 7 runs its scenarios",
	"voqalize.sdk.gemini.DEFAULT_MODEL":  "a Go variable, since the environment sets it, as in Python; layer 5's requests hold the model's name",
	"voqalize.sdk.gemini.VOICE_THINKING": "a Go variable (a struct: no constant can hold it); layer 5's requests hold its fields",
}

//go:embed verdicts_test.go.txt
var verdictsTest []byte

type object = map[string]any

func main() {
	checkout := flag.String("go", "", "a checkout of voqalize-go (required; only read)")
	flag.Parse()
	if *checkout == "" || flag.NArg() > 0 {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(*checkout); err != nil {
		fmt.Fprintln(os.Stderr, "check-go:", err)
		os.Exit(1)
	}
}

func run(checkout string) error {
	work, err := filepath.Abs(filepath.Join("build", "check-go"))
	if err != nil {
		return err
	}
	if err := os.RemoveAll(work); err != nil {
		return err
	}
	sdk, side := filepath.Join(work, "voqalize-go"), filepath.Join(work, "overlay")
	if err := copyTree(checkout, sdk); err != nil {
		return err
	}

	// Go's side: its runners, then its own judge.
	bench := filepath.Join(sdk, "parity")
	for layer, dir := range map[string]string{"frames": "cases", "stage": "stage", "contract": "contract"} {
		b, err := os.ReadFile(filepath.Join("results", "python", layer+".json"))
		if err != nil {
			return fmt.Errorf("%w (make python-results writes it)", err)
		}
		results := filepath.Join(bench, dir, "results")
		if err := os.RemoveAll(results); err != nil {
			return err
		}
		if err := write(filepath.Join(results, "python.json"), b); err != nil {
			return err
		}
	}
	if err := goTest(bench, []string{"PARITY_WRITE_RESULTS=1"}, "^Test(Case|Stage|Contract)Results$",
		"./internal/cases", "./internal/stagecases", "./internal/contract"); err != nil {
		return err
	}
	if err := write(filepath.Join(bench, "cmd", "report", "write_verdicts_test.go"), verdictsTest); err != nil {
		return err
	}
	theirsFile := filepath.Join(work, "go-judge.json")
	if err := goTest(bench, []string{"VERDICTS_ROOT=" + sdk, "VERDICTS_OUT=" + theirsFile}, "^TestWriteVerdicts$", "./cmd/report"); err != nil {
		return err
	}
	var theirs map[string]map[string]string
	if err := readJSON(theirsFile, &theirs); err != nil {
		return err
	}
	if len(theirs["problems"]) > 0 {
		return fmt.Errorf("Go's own judge reports errors on this checkout: %v", theirs["problems"])
	}

	// This side: Go's marks as an overlay, then this judge.
	if err := convert(bench, side); err != nil {
		return err
	}
	oursFile := filepath.Join(work, "this-judge.json")
	at := func(p string) string { return filepath.Join(side, p) }
	cmd := exec.Command("go", "run", "./cmd/report", "-lang", "go", "-overlay", at("differs.yaml"), "-pins", at("pins"),
		"-map", at("surface.yaml"), "-surface", at("go.json"), "-results", at("results"), "-verdicts", oursFile, "-out", filepath.Join(work, "report.md"))
	out, err := cmd.CombinedOutput()
	var ours map[string]map[string]string
	if readErr := readJSON(oursFile, &ours); readErr != nil {
		return fmt.Errorf("the judge wrote no verdicts: %v\n%s", err, out)
	}
	return compare(theirs, ours, string(out), err)
}

// compare holds the two judges' verdicts to each other, item by item. A
// golden case that only this bench has cannot have a Go result: it must be
// "missing" here, and nothing else may be wrong.
func compare(theirs, ours map[string]map[string]string, report string, exit error) error {
	differ, added := 0, 0
	for _, layer := range []string{"surface", "surface_target", "wire", "frames", "stage", "contract"} {
		if len(theirs[layer]) == 0 {
			return fmt.Errorf("Go's judge gave no verdict for layer %s", layer)
		}
		ids := map[string]bool{}
		for id := range theirs[layer] {
			ids[id] = true
		}
		for id := range ours[layer] {
			ids[id] = true
		}
		counts, only := map[string]int{}, 0
		for _, id := range sorted(ids) {
			t, inTheirs := theirs[layer][id]
			o, inOurs := ours[layer][id]
			t = strings.Replace(t, "not_in_go", "left_out", 1)
			switch {
			case layer == "wire" && !inTheirs && o == "missing":
				only++
			case t != o || !inTheirs || !inOurs:
				differ++
				fmt.Printf("  DIFFERS: %s: %s: Go's judge says %q, this one %q\n", layer, id, t, o)
			default:
				counts[o]++
			}
		}
		added += only
		var parts []string
		for _, v := range sorted(counts) {
			parts = append(parts, fmt.Sprintf("%d %s", counts[v], v))
		}
		line := fmt.Sprintf("%-15s %s", layer+":", strings.Join(parts, ", "))
		if only > 0 {
			line += fmt.Sprintf(" (and %d only in this bench, so missing)", only)
		}
		fmt.Println(line)
	}
	want := "Result: PASS (0 errors)"
	if added == 1 {
		want = "Result: FAIL (1 error)"
	} else if added > 1 {
		want = fmt.Sprintf("Result: FAIL (%d errors)", added)
	}
	if !strings.Contains(report, want) || (exit != nil) != (added > 0) {
		return fmt.Errorf("this judge's report does not say %q (%v):\n%s", want, exit, report)
	}
	if differ > 0 {
		return fmt.Errorf("%d verdicts differ", differ)
	}
	fmt.Printf("%d entries pass here only with a reason (value_ok) that Go's own judge does not ask for:\n", len(stricter))
	for _, id := range sorted(stricter) {
		fmt.Printf("  %s: %s\n", id, stricter[id])
	}
	fmt.Println("Every verdict is the one Go's own judge gives.")
	return nil
}

// convert writes the Go repo's bench as a language's own side of this one.
func convert(bench, side string) error {
	overlay := object{
		"language": "go", "source": source,
		"layers": object{"calls": object{"pending": 1, "reason": "the Go repo's own bench runs it (cmd/calls)"}},
	}

	// The interface, and the marks of the golden cases.
	var theirMap struct {
		Python         string            `yaml:"python"`
		GoldenRequired bool              `yaml:"golden_required"`
		Items          map[string]object `yaml:"items"`
		GoOnly         map[string]object `yaml:"go_only"`
		Golden         map[string]object `yaml:"golden"`
	}
	b, err := os.ReadFile(filepath.Join(bench, "surface.yaml"))
	if err != nil {
		return err
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if err := dec.Decode(&theirMap); err != nil {
		return err
	}
	for _, entries := range []map[string]object{theirMap.Items, theirMap.Golden} {
		for _, e := range entries {
			if e["status"] == "not_in_go" {
				e["status"] = "left_out"
			}
		}
	}
	overlay["wire"] = theirMap.Golden
	for id, why := range stricter {
		if theirMap.Items[id] == nil {
			return fmt.Errorf("Go's surface.yaml has no entry for %s", id)
		}
		theirMap.Items[id]["value_ok"] = why
	}
	// JSON is YAML.
	if err := writeJSON(filepath.Join(side, "surface.yaml"), object{"python": theirMap.Python, "items": theirMap.Items, "go_only": theirMap.GoOnly}); err != nil {
		return err
	}
	var surface object
	if err := readJSON(filepath.Join(bench, "surface", "go.json"), &surface); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(side, "go.json"), surface); err != nil {
		return err
	}

	// The results. Go's golden results do not name their source.
	var wire object
	if err := readJSON(filepath.Join(bench, "golden", "go-results.json"), &wire); err != nil {
		return err
	}
	wire["source"] = surface["source"]
	if err := writeJSON(filepath.Join(side, "results", "wire.json"), wire); err != nil {
		return err
	}

	// Each case file's marks, and the pins beside them.
	for _, l := range []struct{ layer, results, cases string }{
		{"frames", "cases", "cases"}, {"stage", "stage", "stage/cases"}, {"contract", "contract", "contract"},
	} {
		if err := copyFile(filepath.Join(bench, l.results, "results", "go.json"), filepath.Join(side, "results", l.layer+".json")); err != nil {
			return err
		}
		dir := filepath.Join(bench, filepath.FromSlash(l.cases))
		if err := os.CopyFS(filepath.Join(side, "pins", l.layer), os.DirFS(filepath.Join(dir, "go_differs"))); err != nil {
			return err
		}
		files, err := filepath.Glob(filepath.Join(dir, "*.json"))
		if err != nil {
			return err
		}
		marks := object{}
		for _, f := range files {
			var c struct {
				Name       string `json:"name"`
				GoDiffers  any    `json:"go_differs"`
				PythonOnly string `json:"python_only"`
			}
			if err := readJSON(f, &c); err != nil {
				return err
			}
			switch why := c.GoDiffers.(type) {
			case string:
				marks[c.Name] = object{"reason": why}
			case object:
				engines := object{}
				for e, reason := range why {
					engines[e] = object{"reason": reason}
				}
				marks[c.Name] = engines
			}
			if c.PythonOnly != "" {
				marks[c.Name] = object{"left_out": object{"reason": c.PythonOnly}}
			}
		}
		overlay[l.layer] = marks
	}
	return writeJSON(filepath.Join(side, "differs.yaml"), overlay)
}

func goTest(dir string, env []string, name string, pkgs ...string) error {
	cmd := exec.Command("go", append([]string{"test", "-count=1", "-run", name}, pkgs...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), append(env, "GOWORK=off")...)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("go test %s in the copy: %v\n%s", strings.Join(pkgs, " "), err, out)
	}
	return nil
}

// copyTree copies a checkout's files, without git's and Python's folders.
func copyTree(from, to string) error {
	return filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		if d.IsDir() {
			if slices.Contains([]string{".git", ".venv", "node_modules"}, d.Name()) {
				return filepath.SkipDir
			}
			return os.MkdirAll(filepath.Join(to, rel), 0o755)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		return copyFile(path, filepath.Join(to, rel))
	})
}

func copyFile(from, to string) error {
	b, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	return write(to, b)
}

func write(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return write(path, append(b, '\n'))
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	if err := dec.Decode(v); err != nil {
		return errors.Join(fmt.Errorf("reading %s", path), err)
	}
	return nil
}

func sorted[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
