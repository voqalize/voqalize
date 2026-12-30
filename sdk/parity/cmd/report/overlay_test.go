package main

import (
	"strings"
	"testing"
)

func TestParseOverlay(t *testing.T) {
	for _, tc := range []struct{ name, src, wantErr string }{
		{"whole", `language: node
source: "@voqalize/agent-sdk"
layers:
  wire: {pending: 1, reason: "the codec arrives in phase 1"}
wire:
  a: {part: encode, status: left_out, reason: "long enough"}
frames:
  b: {reason: "long enough"}
stage: {}
contract:
  c: {gemini: {reason: "long enough"}}
  d: {left_out: {reason: "long enough"}}
`, ""},
		{"empty file", "", "empty file"},
		{"unknown section", "language: node\ncalls: {}\n", "field calls not found"},
		{"unknown key of a layer", "layers:\n  wire: {phase: 1}\n", "field phase not found"},
		{"unknown key of a difference", "frames:\n  a: {reason: x, status: left_out}\n", "field status not found"},
		{"a reason with no engine", "contract:\n  a: {reason: \"long enough\"}\n", "cannot unmarshal"},
		{"duplicate case", "frames:\n  a: {reason: x}\n  a: {reason: y}\n", "already defined"},
		{"second document", "language: node\n---\nlanguage: go\n", "more than one YAML document"},
	} {
		_, err := parseOverlay("differs.yaml", []byte(tc.src))
		if tc.wantErr == "" && err != nil || tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
			t.Errorf("%s: err = %v, want %q", tc.name, err, tc.wantErr)
		}
	}
}

// Every mark names something of the bench and gives a reason.
func TestOverlayErrors(t *testing.T) {
	const why = "a reason long enough"
	for _, tc := range []struct {
		name   string
		mutate func(o *Overlay)
		layer  int
		class  string
		id     string
	}{
		{"another language's", func(o *Overlay) { o.Language = "node" }, LayerOverlay, ClassOverlay, ""},
		{"no source", func(o *Overlay) { o.Source = "" }, LayerOverlay, ClassOverlay, ""},
		{"unknown layer", func(o *Overlay) { o.Layers = map[string]PendingLayer{"speech": {1, why}} }, LayerOverlay, ClassStaleOverlay, "speech"},
		{"the interface cannot be pending", func(o *Overlay) { o.Layers = map[string]PendingLayer{"surface": {1, why}} }, LayerOverlay, ClassStaleOverlay, "surface"},
		{"pending with no phase", func(o *Overlay) { o.Layers = map[string]PendingLayer{"schemas": {0, why}} }, LayerOverlay, ClassOverlay, "schemas"},
		{"pending phase out of range", func(o *Overlay) { o.Layers = map[string]PendingLayer{"schemas": {5, why}} }, LayerOverlay, ClassOverlay, "schemas"},
		{"pending with a short reason", func(o *Overlay) { o.Layers = map[string]PendingLayer{"schemas": {1, "later"}} }, LayerOverlay, ClassOverlay, "schemas"},
		{"frames: no such case", func(o *Overlay) { o.Frames["gone"] = Accepted{why} }, LayerFrames, ClassStaleOverlay, "gone"},
		{"frames: short reason", func(o *Overlay) { o.Frames["overlap"] = Accepted{" x "} }, LayerFrames, ClassOverlay, "overlap"},
		{"stage: no such case", func(o *Overlay) { o.Stage["gone"] = Accepted{why} }, LayerStage, ClassStaleOverlay, "gone"},
		{"stage: short reason", func(o *Overlay) { o.Stage["key_order"] = Accepted{"no"} }, LayerStage, ClassOverlay, "key_order"},
		{"contract: no such script", func(o *Overlay) { o.Contract["gone"] = map[string]Accepted{"gemini": {why}} }, LayerContract, ClassStaleOverlay, "gone"},
		{"contract: no such engine", func(o *Overlay) { o.Contract["a"] = map[string]Accepted{"claude": {why}} }, LayerContract, ClassStaleOverlay, "a.claude"},
		{"contract: nothing said", func(o *Overlay) { o.Contract["a"] = map[string]Accepted{} }, LayerContract, ClassOverlay, "a"},
		{"contract: left out and different", func(o *Overlay) { o.Contract["p"]["gemini"] = Accepted{why} }, LayerContract, ClassOverlay, "p"},
		{"contract: left out for no reason", func(o *Overlay) { o.Contract["p"] = map[string]Accepted{StatusLeftOut: {"no"}} }, LayerContract, ClassOverlay, "p.left_out"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := loadClean(t)
			tc.mutate(in.Overlay)
			r := analyze(in)
			for _, p := range r.Problems {
				if p.Layer == tc.layer && p.Class == tc.class && p.ID == tc.id {
					if len(r.Problems) != 1 {
						t.Fatalf("more than one problem:\n%s", problemsText(r))
					}
					return
				}
			}
			t.Fatalf("want [layer %d] %s %q, got:\n%s", tc.layer, tc.class, tc.id, problemsText(r))
		})
	}
}
