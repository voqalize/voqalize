package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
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

// A page is built with files that the Go brain or its tool can make too.
func TestGeneratedFilesAreThePages(t *testing.T) {
	for _, name := range ported(t) {
		t.Run(name, func(t *testing.T) { demotest.Generated(t, demos, name) })
	}
}

// The scenes of the demos still to be ported, which the Go tool must read as Python's
// does.
func TestScenesAreThePages(t *testing.T) {
	scenes, err := filepath.Glob(filepath.Join(demos, "*", "frontend", "src", "stage", "scene.json"))
	if err != nil || len(scenes) == 0 {
		t.Fatalf("no scene found (%v)", err)
	}
	for _, scene := range scenes {
		name, _, _ := strings.Cut(strings.TrimPrefix(filepath.ToSlash(scene), demos+"/"), "/")
		if exists, _ := filepath.Glob(filepath.Join(demos, name, "backend-go")); exists == nil {
			t.Run(name, func(t *testing.T) { demotest.Scene(t, demos, name) })
		}
	}
}
