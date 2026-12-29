package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/voqalize/voqalize/go/brainkit/host"
)

// demos is demos/, from this package's folder.
const demos = "../.."

// ported are the demos with a backend-go folder.
func ported(t *testing.T) []string {
	t.Helper()
	folders, err := filepath.Glob(filepath.Join(demos, "*", "backend-go"))
	if err != nil || len(folders) == 0 {
		t.Fatalf("no backend-go folder found (%v)", err)
	}
	for i, folder := range folders {
		folders[i] = filepath.Base(filepath.Dir(folder))
	}
	return folders
}

func TestEveryBackendGoIsServed(t *testing.T) {
	var served []string
	for _, b := range brains {
		served = append(served, b.Name)
	}
	if want := ported(t); !slices.Equal(served, want) {
		t.Errorf("main.go serves %v, and the folders are %v", served, want)
	}
	if _, err := host.New(host.Config{}, brains...); err != nil {
		t.Error(err)
	}
}

// The page's types, made from the Go brain, are the file the page is built with.
//
// Two things are not compared: the header, which names the source, and how a closed
// set of strings is written. Python writes a Literal's values in place, and `voqalize
// types` gives a Go type a name of its own, which means the same to TypeScript.
func TestActionsAreThePages(t *testing.T) {
	for _, name := range ported(t) {
		t.Run(name, func(t *testing.T) {
			committed, err := os.ReadFile(filepath.Join(demos, name, "frontend", "src", "actions.gen.ts"))
			if err != nil {
				t.Fatal(err)
			}
			out := filepath.Join(t.TempDir(), "actions.gen.ts")
			types := exec.CommandContext(t.Context(), "go", "tool", "voqalize", "types", "./"+name+"/backend-go", "-o", out)
			types.Dir = demos
			if log, err := types.CombinedOutput(); err != nil {
				t.Fatalf("voqalize types: %v\n%s", err, log)
			}
			generated, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			want := withoutHeader(string(committed))
			got := inlineSets(withoutHeader(string(generated)), want)
			if got != want {
				t.Errorf("the types differ; the Go brain's, with sets in place:\n%s", firstDifference(got, want))
			}
		})
	}
}

// withoutHeader drops the two lines that name the source.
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
