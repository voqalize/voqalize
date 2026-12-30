package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/voqalize/voqalize/sdk/parity/internal/calltrace"
)

// Statuses a map entry may have.
const (
	StatusSame    = "same"
	StatusDiffers = "differs"
	StatusPending = "pending"
	StatusLeftOut = "left_out"
)

// Derived Python statuses (never written in a map).
const (
	StatusInheritedLeftOut = "left_out (inherited)"
	StatusUnlisted         = "unlisted"
	StatusInvalid          = "invalid entry"
)

// Golden case results (per case and per part).
const (
	GoldenSame    = "same"
	GoldenDiffers = "differs"
	GoldenExempt  = "exempt"  // excused by the overlay
	GoldenPending = "pending" // the whole layer is, in the overlay
	GoldenMissing = "missing" // no usable result: always an error
)

// Golden case kinds: the report counts them separately.
const (
	GoldenRoundTrip  = "round trip"
	GoldenDecodeOnly = "decode only"
)

// Error classes. Every Problem has one.
const (
	ClassInput            = "input"
	ClassSchema           = "schema"
	ClassUnlisted         = "unlisted"
	ClassTargetMissing    = "missing target"
	ClassTargetUnlisted   = "unlisted target item"
	ClassStaleKey         = "stale yaml key"
	ClassStaleOnly        = "stale only key"
	ClassConflict         = "conflict"
	ClassGoldenDiffers    = "golden differs"
	ClassGoldenStale      = "stale wire result"
	ClassGoldenMissing    = "missing wire result"
	ClassPendingExists    = "pending but present"
	ClassGoldenSchema     = "golden schema"
	ClassGoldenSource     = "golden source"
	ClassVersionMismatch  = "version mismatch"
	ClassKindMismatch     = "kind mismatch"
	ClassExemptPresent    = "exempt but present"
	ClassGoldenStaleKey   = "stale golden key"
	ClassGoldenPinStale   = "stale golden pin"
	ClassGoldenPinMissing = "golden accepted without pin"
	ClassGoldenPinDiffers = "golden differs from its pin"
	ClassGoldenSameExempt = "golden accepted but same"
	ClassCLIFlag          = "cli flag differs"
	ClassValue            = "value differs"
	ClassStub             = "stub"
)

var validKinds = map[string]bool{
	"module": true, "class": true, "interface": true, "struct": true,
	"function": true, "method": true, "field": true, "attribute": true,
	"constant": true, "enum": true, "enum_value": true, "exception": true,
	"type": true, "cli_command": true, "cli_flag": true,
}

// stubKinds are the kinds that may be a stub: what has a body, or a value, to
// write.
var stubKinds = map[string]bool{
	"function": true, "method": true, "field": true, "attribute": true,
	"class": true, "constant": true, "cli_command": true, "cli_flag": true,
}

// Problem is one error found by the report. Any Problem fails the run.
type Problem struct {
	Layer int
	Class string
	ID    string
	Msg   string
}

func (p Problem) String() string {
	if p.ID == "" {
		return fmt.Sprintf("[layer %d] %s: %s", p.Layer, p.Class, p.Msg)
	}
	return fmt.Sprintf("[layer %d] %s: %s: %s", p.Layer, p.Class, p.ID, p.Msg)
}

// Result is everything the report prints.
type Result struct {
	Lang language
	// Pending are the layers the overlay marks pending.
	Pending map[int]PendingLayer
	// Rules are the overlay's rules, for the report, and JSONTextCases how
	// many cases RuleJSONText made the same.
	Rules         []string
	JSONTextCases int
	// Verdicts is each item's result, by layer key and id (-verdicts).
	Verdicts map[string]map[string]string

	PythonSource string
	TargetSource string
	MapPython    string

	// Layer 1.
	PythonStatus   map[string]string // python id -> effective status
	StatusCounts   map[string]int    // effective status -> count
	PhaseCounts    map[int]int       // pending phase -> count
	PythonTotal    int
	SameCount      int
	SameBase       int // python items whose effective status is not left_out
	TargetTotal    int
	TargetMapped   int
	OnlyListed     int
	OnlyPending    int // of OnlyListed and those not there yet, with a phase
	OnlyInherit    int
	TargetUnlisted int

	// Layer 2.
	GoldenTotal      int
	GoldenCounts     map[string]int                       // same/differs/exempt/missing/pending -> count
	GoldenKindCounts map[string]map[string]int            // round trip/decode only -> result -> count
	GoldenByFrame    map[string]map[string]map[string]int // kind -> frame -> result -> count
	WireFound        bool
	GoldenNotes      []string // exempted parts, for the report

	// Layer 3: CasesPythonRun / CasesTargetRun when there are results to
	// judge.
	CasesPythonRun bool
	CasesTargetRun bool
	CaseRows       []CaseRow
	CaseCounts     map[string]int // result -> cases
	CaseNotes      []string       // accepted cases that differ, with the reason and the detail

	// Layer 4 (Stage cases): as layer 3.
	StagePythonRun bool
	StageTargetRun bool
	StageRows      []StageRow
	StageCounts    map[string]int
	StageNotes     []string

	// Layer 7: nil when calls.json is absent.
	Calls *calltrace.Results

	// Layer 5 (adapter contract).
	ContractPythonRun bool
	ContractTargetRun bool
	ContractRows      []ContractRow
	ContractCounts    map[string]int
	ContractNotes     []string

	Problems []Problem
}

// SamePercent is same / python items not marked left_out (listed or inherited).
func (r *Result) SamePercent() float64 {
	if r.SameBase == 0 {
		return 0
	}
	return 100 * float64(r.SameCount) / float64(r.SameBase)
}

// OK reports whether the run found no errors.
func (r *Result) OK() bool { return len(r.Problems) == 0 }

func analyze(in *Inputs) *Result {
	r := &Result{
		Lang:             in.Lang,
		Verdicts:         map[string]map[string]string{},
		PythonSource:     in.Python.Source,
		TargetSource:     in.Target.Source,
		MapPython:        in.Map.Python,
		PythonStatus:     map[string]string{},
		StatusCounts:     map[string]int{},
		PhaseCounts:      map[int]int{},
		GoldenCounts:     map[string]int{},
		GoldenKindCounts: map[string]map[string]int{GoldenRoundTrip: {}, GoldenDecodeOnly: {}},
		GoldenByFrame:    map[string]map[string]map[string]int{GoldenRoundTrip: {}, GoldenDecodeOnly: {}},
	}
	add := func(layer int, class, id, format string, args ...any) {
		r.Problems = append(r.Problems, Problem{layer, class, id, fmt.Sprintf(format, args...)})
	}
	lang := in.Lang
	analyzeOverlay(in, r, add)

	py := indexSurface(in.Python, "python", 1, add)
	targetItems := indexSurface(in.Target, lang.ID, 1, add)

	if want := in.Overlay.Source; !isFrom(in.Target.Source, want) {
		add(1, ClassInput, "", "%s: source is %q, want %q, alone or with a version", lang.File(), in.Target.Source, want)
	}
	if in.Map.Python == "" {
		add(1, ClassSchema, "", "surface.yaml: missing top-level \"python\" (the matching Python release)")
	} else if in.Map.Python != in.Python.Source {
		add(1, ClassVersionMismatch, "", "surface.yaml python %q does not match python.json source %q", in.Map.Python, in.Python.Source)
	}

	// Schema of each entry.
	valid := map[string]bool{} // yaml keys whose entry passed schema checks
	for _, id := range sortedKeys(in.Map.Items) {
		e := in.Map.Items[id]
		if msgs := validateEntry(lang, e); len(msgs) > 0 {
			for _, m := range msgs {
				add(1, ClassSchema, id, "%s", m)
			}
			continue
		}
		valid[id] = true
	}
	for _, id := range sortedKeys(in.Map.Only) {
		if !reasonOK(in.Map.Only[id].Reason) {
			add(1, ClassSchema, id, "%s entry needs a reason (%s)", lang.Only(), reasonRule)
		}
		if p := in.Map.Only[id].Phase; p != nil {
			r.OnlyPending++
			if *p < 1 || *p > maxPhase {
				add(1, ClassSchema, id, "%s entry: phase %d out of range (1-%d)", lang.Only(), *p, maxPhase)
			}
		}
	}

	// Stale yaml keys.
	for _, id := range sortedKeys(in.Map.Items) {
		if _, ok := py[id]; !ok {
			add(1, ClassStaleKey, id, "not in python.json")
		}
	}

	// Python side: effective status of every item.
	for _, it := range in.Python.Items {
		if _, dup := r.PythonStatus[it.ID]; dup {
			continue // reported by indexSurface
		}
		anc := leftOutAncestor(it.ID, py, in.Map.Items)
		e, listed := in.Map.Items[it.ID]
		var st string
		switch {
		case listed && !valid[it.ID]:
			st = StatusInvalid // schema error already reported
		case listed:
			st = e.Status
			if anc != "" && st != StatusLeftOut {
				add(1, ClassConflict, it.ID, "status %s, but ancestor %s is left_out", st, anc)
			}
		case anc != "":
			st = StatusInheritedLeftOut
		default:
			st = StatusUnlisted
			add(1, ClassUnlisted, it.ID, "python item has no surface.yaml entry")
		}
		r.PythonStatus[it.ID] = st
		r.StatusCounts[st]++
		r.PythonTotal++
		if st == StatusPending {
			r.PhaseCounts[*e.Phase]++
		}
		if st == StatusSame {
			r.SameCount++
		}
		if st != StatusLeftOut && st != StatusInheritedLeftOut {
			r.SameBase++
		}
	}

	// Targets.
	targets := map[string][]string{} // target id -> python ids
	sameOf := map[string][]string{}  // target id -> python ids marked same
	checkKind := func(id string, e Entry) {
		pit, inPy := py[id]
		g, there := targetItems[e.Target]
		if !inPy || !there {
			return
		}
		switch compat := lang.Kinds(pit.Kind, g, targetItems); {
		case !compat && e.KindOK == "":
			add(1, ClassKindMismatch, id, "python kind %s cannot map to %s kind %s (%s); fix the %s target, or add kind_ok: \"<why>\"", pit.Kind, lang.ID, g.Kind, e.Target, lang.ID)
		case compat && e.KindOK != "":
			add(1, ClassKindMismatch, id, "kind_ok is set but python kind %s maps to %s kind %s (%s) anyway; remove kind_ok", pit.Kind, lang.ID, g.Kind, e.Target)
		}
	}
	for _, id := range sortedKeys(in.Map.Items) {
		e := in.Map.Items[id]
		if !valid[id] || e.Target == "" {
			continue
		}
		targets[e.Target] = append(targets[e.Target], id)
		_, there := targetItems[e.Target]
		switch e.Status {
		case StatusSame, StatusDiffers:
			if !there {
				add(1, ClassTargetMissing, id, "%s target %s (status %s) is not in %s", lang.ID, e.Target, e.Status, lang.File())
			} else if anc := onlyAncestor(e.Target, targetItems, in.Map.Only); anc != "" && targetItems[anc].Kind != "interface" {
				// An <lang>_only interface stands for the type only: a
				// method of it may map a Python item (CONTRACT.md,
				// "<lang>_only interfaces"); its other members inherit.
				add(1, ClassConflict, id, "%s target %s (status %s) is under %s %s", lang.ID, e.Target, e.Status, lang.Only(), anc)
			}
			if targetItems[e.Target].Stub {
				add(1, ClassStub, id, "%s target %s is a stub: mark pending with its phase, not %s", lang.ID, e.Target, e.Status)
			}
			checkKind(id, e)
			if e.Status == StatusDiffers && there && !targetItems[e.Target].Stub && slices.Contains(exactTexts, id) {
				// Its name may differ from Python's, its text may not.
				for _, m := range compareValue(id, py[id], targetItems[e.Target], e) {
					add(1, ClassValue, id, "%s; whatever else differs, this text may not", m)
				}
			}
			if e.Status == StatusSame {
				sameOf[e.Target] = append(sameOf[e.Target], id)
				// A same CLI flag must agree on type, default and names
				// after normalisation (CONTRACT.md, "CLI").
				if pit, ok := py[id]; ok && there && pit.Kind == "cli_flag" && targetItems[e.Target].Kind == "cli_flag" {
					if why := compareCLIFlag(lang.ID, pit.Signature, targetItems[e.Target].Signature); why != "" {
						add(1, ClassCLIFlag, id, "status same but %s (%s %s); fix the %s flag or mark differs with a reason", why, lang.ID, e.Target, lang.Name)
					}
				}
				if there && !targetItems[e.Target].Stub {
					for _, m := range compareValue(id, py[id], targetItems[e.Target], e) {
						add(1, ClassValue, id, "status same but %s", m)
					}
				}
			}
		case StatusPending:
			switch {
			case there && targetItems[e.Target].Stub: // its shape is there already
				checkKind(id, e)
			case there:
				add(1, ClassPendingExists, id, "%s target %s exists in %s: mark same or differs", lang.ID, e.Target, lang.Name)
			}
		}
	}
	for _, g := range sortedKeys(sameOf) {
		if ids := sameOf[g]; len(ids) > 1 {
			add(1, ClassConflict, g, "%s target of several same entries (%s); at most one may be same, mark the others differs with a reason", lang.ID, strings.Join(ids, ", "))
		}
	}

	// Names Python does not have. Without a phase the name must be there and
	// hold no stub; with one it must not be finished.
	unfinished := map[string]bool{}
	for _, it := range in.Target.Items {
		if !it.Stub {
			continue
		}
		for id, seen := it.ID, map[string]bool{}; !seen[id]; {
			seen[id], unfinished[id] = true, true
			if p := targetItems[id].Parent; p != nil {
				id = *p
			}
		}
	}
	for _, id := range sortedKeys(in.Map.Only) {
		phase := in.Map.Only[id].Phase
		it, ok := targetItems[id]
		switch {
		case !ok && phase == nil:
			add(1, ClassStaleOnly, id, "not in %s", lang.File())
		case !ok:
		case it.Kind == "module":
			add(1, ClassSchema, id, "%s may not list a package (kind module); list its items instead", lang.Only())
		case phase == nil && unfinished[id]:
			add(1, ClassStub, id, "%s entry is a stub or holds one: give it the phase that finishes it", lang.Only())
		case phase != nil && !unfinished[id]:
			add(1, ClassPendingExists, id, "%s entry has phase %d, but it is there and holds no stub: remove the phase", lang.Only(), *phase)
		}
		if py := targets[id]; len(py) > 0 {
			add(1, ClassConflict, id, "listed under %s but is the %s target of %s", lang.Only(), lang.ID, strings.Join(py, ", "))
		}
	}

	// The language's side: every item is a target or <lang>_only (directly
	// or via its parent chain).
	seenTarget := map[string]bool{}
	r.Verdicts["surface"], r.Verdicts["surface_target"] = r.PythonStatus, map[string]string{}
	targetIs := r.Verdicts["surface_target"]
	for _, it := range in.Target.Items {
		if seenTarget[it.ID] {
			continue
		}
		seenTarget[it.ID] = true
		r.TargetTotal++
		switch {
		case len(targets[it.ID]) > 0:
			r.TargetMapped++
			targetIs[it.ID] = "target"
		case hasKey(in.Map.Only, it.ID):
			r.OnlyListed++
			targetIs[it.ID] = "only"
		case onlyAncestor(it.ID, targetItems, in.Map.Only) != "":
			r.OnlyInherit++
			targetIs[it.ID] = "only (inherited)"
		default:
			r.TargetUnlisted++
			targetIs[it.ID] = StatusUnlisted
			add(1, ClassTargetUnlisted, it.ID, "%s item is not the %s target of any entry and not under %s", lang.ID, lang.ID, lang.Only())
		}
	}

	analyzeGolden(in, r, add)
	analyzeCases(in, r, add)
	analyzeStage(in, r, add)
	analyzeContract(in, r, add)
	analyzeSchemas(in, r, add)
	analyzeCalls(in, r, add)

	sort.SliceStable(r.Problems, func(i, j int) bool {
		a, b := r.Problems[i], r.Problems[j]
		if a.Layer != b.Layer {
			return a.Layer < b.Layer
		}
		if a.Class != b.Class {
			return a.Class < b.Class
		}
		if a.ID != b.ID {
			return a.ID < b.ID
		}
		return a.Msg < b.Msg
	})
	return r
}

type addFunc func(layer int, class, id, format string, args ...any)

// indexSurface checks a surface file's own integrity and indexes it by id.
func indexSurface(s *Surface, lang string, layer int, add addFunc) map[string]SurfaceItem {
	file := lang + ".json"
	if s.Language != lang {
		add(layer, ClassInput, "", "%s: language is %q, want %q", file, s.Language, lang)
	}
	if len(s.Items) == 0 {
		add(layer, ClassInput, "", "%s: items is empty or missing", file)
	}
	idx := map[string]SurfaceItem{}
	for i, it := range s.Items {
		if it.ID == "" {
			add(layer, ClassInput, "", "%s: item %d has an empty id", file, i)
			continue
		}
		if _, dup := idx[it.ID]; dup {
			add(layer, ClassInput, it.ID, "%s: duplicate id", file)
			continue
		}
		if !validKinds[it.Kind] {
			add(layer, ClassInput, it.ID, "%s: unknown kind %q", file, it.Kind)
		}
		if i > 0 && s.Items[i-1].ID > it.ID {
			add(layer, ClassInput, it.ID, "%s: items not sorted by id (after %s)", file, s.Items[i-1].ID)
		}
		idx[it.ID] = it
	}
	for _, it := range s.Items {
		if it.Stub && (lang == "python" || !stubKinds[it.Kind]) {
			add(layer, ClassInput, it.ID, "%s: stub is not allowed on this item (kind %s)", file, it.Kind)
		}
		if it.Parent != nil {
			if _, ok := idx[*it.Parent]; !ok {
				add(layer, ClassInput, it.ID, "%s: parent %s is not an item", file, *it.Parent)
			}
		}
	}
	return idx
}

// validateEntry returns the schema problems of one map entry.
func validateEntry(lang language, e Entry) []string {
	var msgs []string
	switch e.Status {
	case StatusSame, StatusDiffers, StatusPending, StatusLeftOut:
	case "":
		return []string{"missing status (want same, differs, pending or left_out)"}
	default:
		return []string{fmt.Sprintf("unknown status %q (want same, differs, pending or left_out)", e.Status)}
	}
	if e.Status == StatusPending {
		if e.Phase == nil {
			msgs = append(msgs, "status pending needs phase (1-4)")
		} else if *e.Phase < 1 || *e.Phase > maxPhase {
			msgs = append(msgs, fmt.Sprintf("phase %d out of range (1-4)", *e.Phase))
		}
	} else if e.Phase != nil {
		msgs = append(msgs, fmt.Sprintf("phase is only allowed with status pending (status is %s)", e.Status))
	}
	if (e.Status == StatusDiffers || e.Status == StatusLeftOut) && strings.TrimSpace(e.Reason) == "" {
		msgs = append(msgs, fmt.Sprintf("status %s needs reason (%s)", e.Status, reasonRule))
	} else if e.Reason != "" && !reasonOK(e.Reason) {
		msgs = append(msgs, fmt.Sprintf("reason %q is too short (%s)", e.Reason, reasonRule))
	}
	if e.KindOK != "" {
		if e.Status == StatusLeftOut {
			msgs = append(msgs, "kind_ok is not allowed with status left_out")
		} else if !reasonOK(e.KindOK) {
			msgs = append(msgs, fmt.Sprintf("kind_ok %q is too short (%s)", e.KindOK, reasonRule))
		}
	}
	if e.ValueOK != "" {
		if e.Status != StatusSame && e.Status != StatusPending {
			msgs = append(msgs, "value_ok is only allowed with status same or pending")
		} else if !reasonOK(e.ValueOK) {
			msgs = append(msgs, fmt.Sprintf("value_ok %q is too short (%s)", e.ValueOK, reasonRule))
		}
	}
	if (e.Status == StatusSame || e.Status == StatusDiffers) && e.Target == "" {
		msgs = append(msgs, fmt.Sprintf("status %s needs %s", e.Status, lang.ID))
	}
	if e.Status == StatusLeftOut && e.Target != "" {
		msgs = append(msgs, "status left_out must not have "+lang.ID)
	}
	return msgs
}

// reasonRule says what reasonOK requires.
const reasonRule = "at least 8 characters that are not whitespace or invisible format characters"

// reasonOK reports whether s has at least 8 characters that are neither
// Unicode whitespace nor format characters (category Cf, such as U+200B), so
// a blank or invisible reason does not pass.
func reasonOK(s string) bool {
	n := 0
	for _, r := range s {
		if !unicode.IsSpace(r) && !unicode.Is(unicode.Cf, r) {
			n++
		}
	}
	return n >= 8
}

// exactTexts are the constants whose value no value_ok excuses: what the
// model reads must be Python's text, to the letter.
var exactTexts = []string{"voqalize.sdk.voice._RETRY_TEXT"}

func isConstant(it SurfaceItem) bool { return it.Kind == "constant" || it.Kind == "enum_value" }

// sameConstant compares two recorded values: as JSON where both are, so that
// Python's 45.0 is 45, else as text.
func sameConstant(a, b string) bool {
	if a == b {
		return true
	}
	x, errX := parseJSON([]byte(a))
	y, errY := parseJSON([]byte(b))
	return errX == nil && errY == nil && diffJSON(x, y) == ""
}

// compareValue holds the value of a same constant to Python's. Both listers
// must have recorded it: a target without one, or of a kind that can change
// (an attribute), is a difference unless the entry's value_ok says why its
// value cannot be compared.
func compareValue(id string, py, target SurfaceItem, e Entry) []string {
	if !isConstant(py) || py.Value == nil {
		if e.ValueOK != "" {
			return []string{"value_ok is set, but Python has no value to compare here; remove value_ok"}
		}
		return nil
	}
	why := ""
	switch {
	case !isConstant(target):
		why = fmt.Sprintf("the target %s is of kind %s, not a constant, so its value is not held to Python's %s", target.ID, target.Kind, oneLine(*py.Value))
	case target.Value == nil:
		why = fmt.Sprintf("the target %s has no value recorded, Python's is %s", target.ID, oneLine(*py.Value))
	case !sameConstant(*target.Value, *py.Value):
		why = fmt.Sprintf("python is %s, %s is %s", oneLine(*py.Value), target.ID, oneLine(*target.Value))
	}
	switch {
	case e.ValueOK == "" && why != "":
		return []string{why}
	case e.ValueOK != "" && why == "":
		return []string{"value_ok is set, but the value is Python's; remove value_ok"}
	case e.ValueOK != "" && slices.Contains(exactTexts, id):
		return []string{why + "; value_ok cannot excuse this text"}
	case e.ValueOK != "" && isConstant(target) && target.Value != nil && json.Valid([]byte(*py.Value)):
		return []string{why + "; value_ok cannot excuse a text, a number or a list that differs"}
	}
	return nil
}

// kindGroups maps a Python kind to the Go kinds (as the Go SDK's gosurface
// command writes them) a
// same/differs entry may target. The hyphenated names are a Go kind allowed
// only in a narrower form, checked by kindCompatible.
var kindGroups = func() map[string][]string {
	types := []string{"struct", "interface", "type", "exception", "enum", "attribute-not-func"}
	callables := []string{"method", "function", "field-func", "interface-methodset"}
	values := []string{"field", "method", "attribute", "constant"}
	consts := []string{"constant", "attribute"}
	return map[string][]string{
		"module":      {"module"},
		"class":       types,
		"struct":      types,
		"enum":        types,
		"exception":   types,
		"type":        types,
		"interface":   types,
		"method":      callables,
		"function":    callables,
		"field":       values,
		"attribute":   values,
		"constant":    consts,
		"enum_value":  consts,
		"cli_command": {"cli_command"},
		"cli_flag":    {"cli_flag"},
	}
}()

// kindCompatible reports whether a Python item of kind pyKind may be marked
// same/differs against Go item g (CONTRACT.md, "Kind
// compatibility", Go). A class may map to a Go variable but not to one holding
// a function (a constructor: list it under go_only); a method or function
// may map to a func-typed field or a method-set interface. "Func-typed"
// includes a named func type of the module (type Fn func(), and aliases of
// it), looked up in targetItems.
func kindCompatible(pyKind string, g SurfaceItem, targetItems map[string]SurfaceItem) bool {
	isFunc := funcTyped(g, targetItems)
	for _, k := range kindGroups[pyKind] {
		switch k {
		case "attribute-not-func":
			if g.Kind == "attribute" && !isFunc {
				return true
			}
		case "field-func":
			if g.Kind == "field" && isFunc {
				return true
			}
		case "interface-methodset":
			// gosurface writes "interface" (after any type parameters) for a
			// method set; a constraint's signature is its type set.
			if g.Kind == "interface" && (g.Signature == "interface" || strings.HasSuffix(g.Signature, "] interface")) {
				return true
			}
		default:
			if g.Kind == k {
				return true
			}
		}
	}
	return false
}

// funcTyped reports whether Go item it (a field, variable or constant) has
// a func type: a func type literal, or a type of this module whose
// definition is one (type Fn func(), type Fn[T any] func(T)), directly or
// through aliases (type A = Fn). Types are named as gosurface writes them:
// unqualified in their own package, else by package id ("voqalize.Fn").
// A pointer to a func, or a type of another module, is not func-typed.
func funcTyped(it SurfaceItem, targetItems map[string]SurfaceItem) bool {
	sig := strings.TrimPrefix(it.Signature, "embedded ")
	pkg := packageOf(it, targetItems)
	for range 64 { // alias chains are short, and a cycle does not type-check
		if strings.HasPrefix(sig, "func(") || strings.HasPrefix(sig, "func[") {
			return true
		}
		name := sig
		if i := strings.IndexByte(name, '['); i >= 0 { // type arguments
			name = name[:i]
		}
		if name == "" || strings.ContainsAny(name, " *()") {
			return false
		}
		id := name
		if !strings.Contains(name, ".") {
			id = pkg + "." + name
		}
		def, ok := targetItems[id]
		if !ok || def.Kind != "type" {
			return false
		}
		sig = def.Signature
		if strings.HasPrefix(sig, "[") { // type parameters
			end := strings.Index(sig, "] ")
			if end < 0 {
				return false
			}
			sig = sig[end+2:]
		}
		sig = strings.TrimPrefix(sig, "= ")
		pkg = packageOf(def, targetItems)
	}
	return false
}

// packageOf returns the id of the package (kind module) Go item it
// belongs to, following its parents through targetItems; "" when there is none.
func packageOf(it SurfaceItem, targetItems map[string]SurfaceItem) string {
	for range 64 {
		if it.Kind == "module" {
			return it.ID
		}
		if it.Parent == nil {
			return ""
		}
		parent, ok := targetItems[*it.Parent]
		if !ok {
			return ""
		}
		it = parent
	}
	return ""
}

// leftOutAncestor walks id's parent chain in python.json and returns the
// nearest ancestor whose map entry is left_out, or "".
func leftOutAncestor(id string, py map[string]SurfaceItem, items map[string]Entry) string {
	seen := map[string]bool{id: true}
	for cur := py[id].Parent; cur != nil; {
		p := *cur
		if seen[p] {
			return "" // cycle; reported elsewhere as bad input if parent is missing
		}
		seen[p] = true
		if e, ok := items[p]; ok && e.Status == StatusLeftOut {
			return p
		}
		next, ok := py[p]
		if !ok {
			return ""
		}
		cur = next.Parent
	}
	return ""
}

// onlyAncestor walks a target item's parent chain and returns the nearest
// ancestor listed under <lang>_only, or "".
func onlyAncestor(id string, targetItems map[string]SurfaceItem, only map[string]OnlyEntry) string {
	seen := map[string]bool{id: true}
	for cur := targetItems[id].Parent; cur != nil; {
		p := *cur
		if seen[p] {
			return ""
		}
		seen[p] = true
		if _, ok := only[p]; ok {
			return p
		}
		next, ok := targetItems[p]
		if !ok {
			return ""
		}
		cur = next.Parent
	}
	return ""
}

func hasKey[V any](m map[string]V, k string) bool {
	_, ok := m[k]
	return ok
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
