package main

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/voqalize/voqalize/sdk/parity/internal/contract"
)

// The layers, in Problem.Layer. Layer 0 is the overlay itself.
const (
	LayerOverlay  = 0
	LayerSurface  = 1
	LayerWire     = 2
	LayerFrames   = 3
	LayerStage    = 4
	LayerContract = 5
	LayerSchemas  = 6
	LayerCalls    = 7
)

// layerKeys are the names an overlay uses for the layers that have a results
// file, <results>/<key>.json. The interface (layer 1) is always judged.
var layerKeys = map[int]string{
	LayerWire: "wire", LayerFrames: "frames", LayerStage: "stage",
	LayerContract: "contract", LayerSchemas: "schemas", LayerCalls: "calls",
}

// maxPhase is the highest phase a pending mark may name.
const maxPhase = 4

// Overlay error classes.
const (
	ClassOverlay        = "overlay"
	ClassStaleOverlay   = "stale overlay key"
	ClassPendingRun     = "pending but has results"
	ClassLayerUndefined = "layer without rules"
)

// Overlay is a language's own list of accepted differences (its
// parity/differs.yaml; CONTRACT.md, "The overlay"). The shared bench holds
// no language's marks.
type Overlay struct {
	Language string `yaml:"language"`
	// Source is the SDK a results file must name as its source (isFrom).
	Source string `yaml:"source"`
	// Layers are the layers with no runner yet, by layer key.
	Layers map[string]PendingLayer `yaml:"layers"`
	// Rules turns on an accepted difference that touches many cases.
	Rules map[string]Accepted `yaml:"rules"`
	// Wire excuses a part of a golden case; one that differs is pinned in
	// <pins>/wire/<name>.json.
	Wire map[string]GoldenExemption `yaml:"wire"`
	// Frames and Stage accept a case's difference, pinned in
	// <pins>/frames/<name>.json and <pins>/stage/<name>.json.
	Frames map[string]Accepted `yaml:"frames"`
	Stage  map[string]Accepted `yaml:"stage"`
	// Contract accepts a script's difference per engine, pinned in
	// <pins>/contract/<name>.<engine>.json, or leaves the script out
	// (the key left_out).
	Contract map[string]map[string]Accepted `yaml:"contract"`
}

// PendingLayer marks a whole layer as not run yet.
type PendingLayer struct {
	Phase  int    `yaml:"pending"`
	Reason string `yaml:"reason"`
}

// Accepted is an approved difference.
type Accepted struct {
	Reason string `yaml:"reason"`
}

// GoldenExemption excuses one part of a golden case.
type GoldenExemption struct {
	Part   string `yaml:"part"`   // encode, decode or both
	Status string `yaml:"status"` // left_out or differs
	Reason string `yaml:"reason"`
}

func loadOverlay(path string) (*Overlay, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return parseOverlay(path, b)
}

// parseOverlay decodes an overlay strictly, as parseSurfaceMap does a map.
func parseOverlay(name string, b []byte) (*Overlay, error) {
	var o Overlay
	if err := decodeYAML(name, b, &o); err != nil {
		return nil, err
	}
	return &o, nil
}

// pending returns a layer's pending mark. A mark with a schema error is
// still a mark: the error is reported once, not once per missing result.
func (o *Overlay) pending(layer int) (PendingLayer, bool) {
	p, ok := o.Layers[layerKeys[layer]]
	return p, ok
}

// rule says whether the overlay turns a rule on.
func (o *Overlay) rule(id string) bool {
	_, on := o.Rules[id]
	return on
}

// contractLeftOut returns why a script is left out, "" when it is not.
func (o *Overlay) contractLeftOut(script string) string {
	return o.Contract[script][StatusLeftOut].Reason
}

// analyzeOverlay checks the overlay itself: its schema, and that every key
// names something of the shared bench. The wire section is checked with
// layer 2's cases (analyzeGolden).
func analyzeOverlay(in *Inputs, r *Result, add addFunc) {
	o := in.Overlay
	r.Pending = map[int]PendingLayer{}
	if o.Language != in.Lang.ID {
		add(LayerOverlay, ClassOverlay, "", "language is %q, want %q (-lang)", o.Language, in.Lang.ID)
	}
	if strings.TrimSpace(o.Source) == "" {
		add(LayerOverlay, ClassOverlay, "", "missing source (the SDK a results file is from)")
	}
	byKey := map[string]int{}
	for l, k := range layerKeys {
		byKey[k] = l
	}
	for _, k := range sortedKeys(o.Layers) {
		p := o.Layers[k]
		l, ok := byKey[k]
		if !ok {
			add(LayerOverlay, ClassStaleOverlay, k, "layers: no such layer (want one of %s)", strings.Join(sortedKeys(byKey), ", "))
			continue
		}
		r.Pending[l] = p
		if p.Phase < 1 || p.Phase > maxPhase {
			add(LayerOverlay, ClassOverlay, k, "layers: pending %d is not a phase (1-%d)", p.Phase, maxPhase)
		}
		if !reasonOK(p.Reason) {
			add(LayerOverlay, ClassOverlay, k, "layers: needs a reason (%s)", reasonRule)
		}
	}
	for _, id := range sortedKeys(o.Rules) {
		if !slices.Contains(ruleIDs, id) {
			add(LayerOverlay, ClassStaleOverlay, id, "rules: no such rule (want one of %s)", strings.Join(ruleIDs, ", "))
			continue
		}
		if !reasonOK(o.Rules[id].Reason) {
			add(LayerOverlay, ClassOverlay, id, "rules: needs a reason (%s)", reasonRule)
		}
		r.Rules = append(r.Rules, fmt.Sprintf("Rule `%s`: %s", id, o.Rules[id].Reason))
	}
	accepted := func(layer int, id string, a Accepted, known bool, what string) {
		if !known {
			add(layer, ClassStaleOverlay, id, "%s", what)
			return
		}
		if !reasonOK(a.Reason) {
			add(layer, ClassOverlay, id, "an accepted difference needs a reason (%s)", reasonRule)
		}
	}
	if in.Cases != nil {
		names := map[string]bool{}
		for _, c := range in.Cases {
			names[c.Name] = true
		}
		for _, name := range sortedKeys(o.Frames) {
			accepted(LayerFrames, name, o.Frames[name], names[name], "names no case in cases/")
		}
	}
	if in.Stage != nil {
		names := map[string]bool{}
		for _, c := range in.Stage {
			names[c.Name] = true
		}
		for _, name := range sortedKeys(o.Stage) {
			accepted(LayerStage, name, o.Stage[name], names[name], "names no case in stage/cases/")
		}
	}
	if in.Contract == nil {
		return
	}
	engines := map[string][]string{}
	for _, s := range in.Contract {
		engines[s.Name] = s.EnginesOf()
	}
	for _, name := range sortedKeys(o.Contract) {
		es, known := engines[name]
		if !known {
			add(LayerContract, ClassStaleOverlay, name, "names no script in contract/")
			continue
		}
		marks := o.Contract[name]
		if len(marks) == 0 {
			add(LayerContract, ClassOverlay, name, "wants an engine (%s) or left_out", strings.Join(contract.Engines, ", "))
		}
		if _, out := marks[StatusLeftOut]; out && len(marks) > 1 {
			add(LayerContract, ClassOverlay, name, "left_out and an engine's difference together")
		}
		for _, e := range sortedKeys(marks) {
			accepted(LayerContract, name+"."+e, marks[e], e == StatusLeftOut || slices.Contains(es, e), "the script does not run on this engine")
		}
	}
}

// checkRun says whether a layer's results are to be judged, and reports a
// missing file, and one for a layer still marked pending.
func checkRun(in *Inputs, layer int, found bool, class string, add addFunc) bool {
	p, pending := in.Overlay.pending(layer)
	file := layerKeys[layer] + ".json"
	switch {
	case found && pending:
		add(layer, ClassPendingRun, "", "%s is there, but the overlay marks the layer pending (phase %d): remove the mark", file, p.Phase)
		return false
	case !found && !pending:
		add(layer, class, "", "%s is absent: run %s's runner, or mark the layer pending in the overlay with its phase", file, in.Lang.Name)
	}
	return found
}

// isFrom says whether a source names this SDK: the name, then nothing, a space
// or "@" and a version. Another package whose name only starts alike is not it.
func isFrom(source, name string) bool {
	rest, ok := strings.CutPrefix(source, name) // an overlay with no name is an error of its own
	return name == "" || ok && (rest == "" || rest[0] == ' ' || rest[0] == '@')
}

// checkSource holds a results file's source to the overlay's.
func checkSource(in *Inputs, layer int, class, source string, add addFunc) {
	if want := in.Overlay.Source; want != "" && !isFrom(source, want) {
		add(layer, class, "", "%s.json is from %q, want %q, alone or with a version", layerKeys[layer], source, want)
	}
}

// checkPython reports missing Python results. A layer the language has no
// runner for yet does not need them.
func checkPython(in *Inputs, layer int, found bool, class string, add addFunc) {
	if _, pending := in.Overlay.pending(layer); !found && !pending {
		add(layer, class, "", "Python's %s.json is absent: make python-results writes it", layerKeys[layer])
	}
}

// overlaySection lists the pending layers by name, with their phase.
func overlaySection(r *Result) section {
	sec := section{title: "Overlay", list: problemLines(r, LayerOverlay)}
	sec.lines = slices.Clone(r.Rules)
	if len(r.Pending) == 0 {
		sec.lines = append(sec.lines, "No layer is pending.")
		return sec
	}
	t := &table{head: []string{"Pending layer", "Phase", "Why"}}
	for l := LayerWire; l <= LayerCalls; l++ {
		if p, ok := r.Pending[l]; ok {
			t.add(fmt.Sprintf("%d %s", l, layerKeys[l]), fmt.Sprint(p.Phase), p.Reason)
		}
	}
	sec.tables = []*table{t}
	return sec
}

// pendingLine says a layer is not judged yet.
func pendingLine(r *Result, layer int) string {
	return fmt.Sprintf("Pending (phase %d): %s", r.Pending[layer].Phase, r.Pending[layer].Reason)
}
