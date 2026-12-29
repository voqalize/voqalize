package demotest

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Generated checks the files a demo's page is built with against the ones its Go brain
// makes: actions.gen.ts, and for a demo on Stage scene.gen.ts and the brain's own
// scene/scene.go. A page with neither fails.
//
// demos is the folder of the module that has the demos and the voqalize tool.
func Generated(t *testing.T, demos, name string) {
	t.Helper()
	actions := filepath.Join(demos, name, "frontend", "src", "actions.gen.ts")
	if exists(actions) {
		t.Run("actions", func(t *testing.T) { sameActions(t, demos, "./"+name+"/backend-go", actions) })
	}
	staged := exists(filepath.Join(demos, scene(name)))
	if staged {
		t.Run("scene", func(t *testing.T) { Scene(t, demos, name) })
		t.Run("scene.go", func(t *testing.T) { sameMoves(t, demos, name) })
	}
	if !staged && !exists(actions) && exists(filepath.Join(demos, name, "frontend")) {
		t.Errorf("%s has a page and no generated file", name)
	}
}

// scene is a demo's Stage Spec, from the demos' folder.
func scene(name string) string { return filepath.Join(name, "frontend", "src", "stage", "scene.json") }

func exists(path string) bool { _, err := os.Stat(path); return err == nil }

// sameActions compares `voqalize types` of the Go brain with the page's file.
//
// Two things are not compared: the header, which names the source, and how a closed
// set of strings is written. Python writes a Literal's values in place, and `voqalize
// types` gives a Go type a name of its own, which means the same to TypeScript.
func sameActions(t testing.TB, demos, brain, page string) {
	t.Helper()
	want := withoutHeader(read(t, page))
	got := inlineSets(withoutHeader(generate(t, demos, "types", brain, "-o")), want)
	if got != want {
		t.Errorf("the types differ; - is the page's, + the Go brain's with sets in place:\n%s", firstDifference(got, want))
	}
}

// Scene compares the Go tool's `voqalize stage gen` of a demo's scene with the file its
// page is built with. It needs no Go brain.
func Scene(t testing.TB, demos, name string) {
	t.Helper()
	want := withoutHeader(read(t, filepath.Join(demos, filepath.Dir(scene(name)), "scene.gen.ts")))
	got := withoutHeader(generate(t, demos, "stage", "gen", scene(name), "--ts"))
	if got != want {
		t.Errorf("the page's scene differs; - is the page's, + the Go tool's:\n%s", firstDifference(got, want))
	}
}

// sameMoves compares the brain's moves with what its scene makes. They are a package of
// their own, because the names in it are short: Go, Set, Line.
func sameMoves(t testing.TB, demos, name string) {
	t.Helper()
	file := filepath.Join(name, "backend-go", "scene", "scene.go")
	if !exists(filepath.Join(demos, file)) {
		t.Fatalf("no %s; in demos, run\n\tgo tool voqalize stage gen %s --go-package scene --go %s", file, scene(name), file)
	}
	_, got, _ := strings.Cut(read(t, filepath.Join(demos, file)), "\n\n") // the header
	_, want, _ := strings.Cut(generate(t, demos, "stage", "gen", scene(name), "--go-package", "scene", "--go"), "\n\n")
	if got != want {
		t.Errorf("scene.go is not what the scene makes; - is the tool's, + the file:\n%s", firstDifference(got, want))
	}
}

// generate runs the voqalize tool, whose last argument names the file to write, and
// returns that file.
func generate(t testing.TB, demos string, args ...string) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "generated")
	tool := exec.CommandContext(t.Context(), "go", append(append([]string{"tool", "voqalize"}, args...), out)...)
	tool.Dir = demos
	if log, err := tool.CombinedOutput(); err != nil {
		t.Fatalf("%v: %v\n%s", tool.Args, err, log)
	}
	return read(t, out)
}

func read(t testing.TB, path string) string {
	t.Helper()
	file, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(file)
}

// withoutHeader drops the comment a page's file names its source in, two lines. It
// holds the command, which is not the same in Python.
func withoutHeader(file string) string {
	parts := strings.SplitN(file, "\n", 3)
	return parts[len(parts)-1]
}

const shapes = "// ── Shapes used by the messages above ──────────────────────────────\n\n"

// set is a named set of strings or numbers, with its comment.
var set = regexp.MustCompile(`(?m)(?:^/\*\*(?:[^*]|\*[^/])*\*/\n)?^export type (\w+) = ((?:'[^']*'|\d+)(?: \| (?:'[^']*'|\d+))*);\n\n?`)

// inlineSets writes each named set the page's file does not have in the places that
// use it.
func inlineSets(file, page string) string {
	for _, m := range set.FindAllStringSubmatch(file, -1) {
		whole, name, values := m[0], m[1], m[2]
		if strings.Contains(page, "export type "+name+" = ") {
			continue
		}
		file = strings.Replace(file, whole, "", 1)
		// A field's type is what follows its colon, up to the semicolon.
		field := regexp.MustCompile(`(?m)^(  [^:\n]+\??: .*)\b` + name + `\b(.*;)$`)
		file = field.ReplaceAllStringFunc(file, func(line string) string {
			at := field.FindStringSubmatch(line)
			if strings.HasPrefix(at[2], "[]") && strings.Contains(values, "|") {
				return at[1] + "(" + values + ")" + at[2]
			}
			return at[1] + values + at[2]
		})
	}
	if before, after, _ := strings.Cut(file, shapes); after == "" || strings.HasPrefix(after, "/** Everything") {
		file = before + after
	}
	return file
}

func firstDifference(got, want string) string {
	g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
	for i := range min(len(g), len(w)) {
		if g[i] != w[i] {
			return "- " + w[i] + "\n+ " + g[i]
		}
	}
	return "one is longer: " + strings.Join(append(g[min(len(g), len(w)):], w[min(len(g), len(w)):]...), "\n")
}
