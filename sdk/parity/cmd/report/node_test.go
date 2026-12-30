package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// nodeInputs is a small Node side: a root module, a finished class with a
// method, and nothing else to judge.
func nodeInputs(t *testing.T) *Inputs {
	t.Helper()
	in := loadClean(t)
	in.Lang = languages["node"]
	in.Overlay.Language, in.Overlay.Source = "node", "@voqalize/agent-sdk"
	const source = "@voqalize/agent-sdk@dev"
	in.WireResults.Source, in.CasesTarget.Source, in.StageTarget.Source = source, source, source
	in.ContractTarget.Source, in.Calls.Source = source, source
	for i, a := range in.Calls.Aspects {
		in.Calls.Aspects[i] = strings.Replace(a, "Go", "Node", 1)
	}
	for i := range in.Calls.Runs {
		run := &in.Calls.Runs[i]
		run.Kit, run.Brain = strings.Replace(run.Kit, "go", "node", 1), strings.Replace(run.Brain, "go", "node", 1)
	}
	for _, g := range in.Calls.Groups {
		for _, s := range g.Scenarios {
			for a, c := range s.Cells {
				delete(s.Cells, a)
				s.Cells[strings.Replace(a, "Go", "Node", 1)] = c
			}
		}
	}
	in.Target = &Surface{Language: "node", Source: source, Items: []SurfaceItem{
		{ID: "voqalize", Kind: "module"},
		{ID: "voqalize.Brain", Kind: "class", Parent: ptr("voqalize"), Signature: "class"},
		{ID: "voqalize.Brain.onUserMessage", Kind: "method", Parent: ptr("voqalize.Brain"), Signature: "(message: UserMessage) => Speaking"},
	}}
	in.Map.Only = map[string]OnlyEntry{}
	in.Map.Items["voqalize.sdk.Brain.on_user_message"] = Entry{Status: StatusSame, Target: "voqalize.Brain.onUserMessage"}
	in.Map.Items["voqalize.sdk.Brain.on_greeting"] = Entry{Status: StatusPending, Phase: ptr(1), Target: "voqalize.Brain.onGreeting"}
	return in
}

func TestNodeClean(t *testing.T) {
	r := analyze(nodeInputs(t))
	if !r.OK() {
		t.Fatalf("problems:\n%s", problemsText(r))
	}
	var md strings.Builder
	writeMarkdown(&md, r)
	for _, want := range []string{"- Node: @voqalize/agent-sdk@dev", "| node target of an entry | 3 |", "| node_only | 0 |", "| Node result | Cases |"} {
		if !strings.Contains(md.String(), want) {
			t.Errorf("report lacks %q:\n%s", want, md.String())
		}
	}
	if strings.Contains(md.String(), "| go target") || strings.Contains(md.String(), "| Go ") {
		t.Errorf("a Node report has Go's words:\n%s", md.String())
	}
}

// A stub is there but not written: it is pending, whatever is pending is not
// finished, and a node_only name needs a phase exactly while it, or something
// under it, is not.
func TestStubs(t *testing.T) {
	addItem := func(in *Inputs, it SurfaceItem) { in.Target.Items = sortItems(append(in.Target.Items, it)) }
	greeting := SurfaceItem{ID: "voqalize.Brain.onGreeting", Kind: "method", Parent: ptr("voqalize.Brain"), Signature: "() => Speaking"}
	stub := func(it SurfaceItem) SurfaceItem { it.Stub = true; return it }
	turn := SurfaceItem{ID: "voqalize.Turn", Kind: "class", Parent: ptr("voqalize"), Signature: "class"}
	race := SurfaceItem{ID: "voqalize.Turn.race", Kind: "method", Parent: ptr("voqalize.Turn"), Signature: "() => Promise<void>"}
	only := func(phase *int) OnlyEntry { return OnlyEntry{Reason: "the third argument of a callback", Phase: phase} }
	for _, tc := range []struct {
		name   string
		mutate func(in *Inputs)
		class  string // the one problem; "" = none
		id     string
	}{
		{"pending names a target that is not there", func(in *Inputs) {}, "", ""},
		{"pending on a stub", func(in *Inputs) { addItem(in, stub(greeting)) }, "", ""},
		{"pending on a finished target", func(in *Inputs) { addItem(in, greeting) }, ClassPendingExists, "voqalize.sdk.Brain.on_greeting"},
		{"same on a stub", func(in *Inputs) { in.Target.Items[2].Stub = true }, ClassStub, "voqalize.sdk.Brain.on_user_message"},
		{"differs on a stub", func(in *Inputs) {
			in.Target.Items[2].Stub = true
			in.Map.Items["voqalize.sdk.Brain.on_user_message"] = Entry{Status: StatusDiffers, Target: "voqalize.Brain.onUserMessage", Reason: "it returns a generator"}
		}, ClassStub, "voqalize.sdk.Brain.on_user_message"},
		{"same on a class that holds a stub", func(in *Inputs) { addItem(in, stub(greeting)) }, "", ""},
		{"pending on a stub of the wrong kind", func(in *Inputs) {
			g := stub(greeting)
			g.Kind = "class"
			addItem(in, g)
		}, ClassKindMismatch, "voqalize.sdk.Brain.on_greeting"},

		{"only: finished", func(in *Inputs) { addItem(in, turn); addItem(in, race); in.Map.Only[turn.ID] = only(nil) }, "", ""},
		{"only: finished with a phase", func(in *Inputs) {
			addItem(in, turn)
			addItem(in, race)
			in.Map.Only[turn.ID] = only(ptr(1))
		}, ClassPendingExists, turn.ID},
		{"only: missing with a phase", func(in *Inputs) { in.Map.Only[turn.ID] = only(ptr(1)) }, "", ""},
		{"only: missing without a phase", func(in *Inputs) { in.Map.Only[turn.ID] = only(nil) }, ClassStaleOnly, turn.ID},
		{"only: a stub with a phase", func(in *Inputs) { addItem(in, stub(turn)); in.Map.Only[turn.ID] = only(ptr(2)) }, "", ""},
		{"only: a stub without a phase", func(in *Inputs) { addItem(in, stub(turn)); in.Map.Only[turn.ID] = only(nil) }, ClassStub, turn.ID},
		{"only: holds a stub, with a phase", func(in *Inputs) {
			addItem(in, turn)
			addItem(in, stub(race))
			in.Map.Only[turn.ID] = only(ptr(1))
		}, "", ""},
		{"only: holds a stub, without a phase", func(in *Inputs) {
			addItem(in, turn)
			addItem(in, stub(race))
			in.Map.Only[turn.ID] = only(nil)
		}, ClassStub, turn.ID},
		{"only: phase out of range", func(in *Inputs) { in.Map.Only[turn.ID] = only(ptr(5)) }, ClassSchema, turn.ID},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := nodeInputs(t)
			tc.mutate(in)
			r := analyze(in)
			if tc.class == "" {
				if !r.OK() {
					t.Fatalf("problems:\n%s", problemsText(r))
				}
				return
			}
			if got := classes(r); len(r.Problems) != 1 || len(got[tc.class]) != 1 || got[tc.class][0] != tc.id {
				t.Fatalf("problems:\n%swant one %s %s", problemsText(r), tc.class, tc.id)
			}
		})
	}
}

// What may be a stub: anything with a body or a value to write, and never a
// Python item.
func TestStubKinds(t *testing.T) {
	for kind, ok := range map[string]bool{
		"function": true, "method": true, "field": true, "attribute": true, "class": true, "constant": true, "cli_command": true, "cli_flag": true,
		"module": false, "interface": false, "type": false, "enum": false, "enum_value": false, "exception": false,
	} {
		in := nodeInputs(t)
		in.Target.Items = append(in.Target.Items, SurfaceItem{ID: "voqalize.Thing", Kind: kind, Parent: ptr("voqalize"), Stub: true})
		in.Map.Only["voqalize.Thing"] = OnlyEntry{Reason: "a thing of Node's own", Phase: ptr(1)}
		got := classes(analyze(in))[ClassInput]
		if ok != (len(got) == 0) {
			t.Errorf("a stub of kind %s: input problems %v, want allowed = %v", kind, got, ok)
		}
	}
	in := nodeInputs(t)
	in.Python.Items[1].Stub = true
	if r := analyze(in); len(r.Problems) != 1 || r.Problems[0].Class != ClassInput {
		t.Errorf("a Python stub: %v", r.Problems)
	}
}

// Node's kind table (CONTRACT.md, "Kind compatibility").
func TestNodeKinds(t *testing.T) {
	const fn, value = "(line: string) => void", "string"
	kinds := []string{"module", "class", "interface", "type", "enum", "enum_value", "exception", "method", "function", "field", "attribute", "constant", "cli_command", "cli_flag"}
	types := "class interface type enum exception"
	for py, want := range map[string]struct{ value, callable string }{
		"module": {"module", "module"},
		"class":  {types, types}, "struct": {types, types}, "enum": {types, types}, "exception": {types, types}, "type": {types, types}, "interface": {types, types},
		"method": {"method function", "method function field attribute constant"}, "function": {"method function", "method function field attribute constant"},
		"field": {"field attribute constant", "field attribute constant"}, "attribute": {"field attribute constant", "field attribute constant"},
		"constant": {"constant enum_value attribute", "constant enum_value attribute"}, "enum_value": {"constant enum_value attribute", "constant enum_value attribute"},
		"cli_command": {"cli_command", "cli_command"}, "cli_flag": {"cli_flag", "cli_flag"},
	} {
		for sig, list := range map[string]string{value: want.value, fn: want.callable} {
			for _, k := range kinds {
				ok := false
				for _, w := range strings.Fields(list) {
					ok = ok || w == k
				}
				if got := nodeKindCompatible(py, SurfaceItem{Kind: k, Signature: sig}, nil); got != ok {
					t.Errorf("%s -> %s %q: %v, want %v", py, k, sig, got, ok)
				}
			}
		}
	}
	for sig, ok := range map[string]bool{"<T>(x: T) => T": true, "(a: () => void) => void [static]": true, "() => void": true, "Fn": false, "{ on: () => void }": false, "": false} {
		if got := nodeKindCompatible("method", SurfaceItem{Kind: "field", Signature: sig}, nil); got != ok {
			t.Errorf("a field of type %q is callable: %v, want %v", sig, got, ok)
		}
	}
}

// Node's flags use the flag format, and are compared as Go's are.
func TestNodeCLIFlag(t *testing.T) {
	for sig, want := range map[string]string{
		`names=--timeout type=float64 default=5.0`: "",
		`names=--timeout type=float64 default=9.0`: "python float = 5.0, node float = 9.0",
	} {
		in := nodeInputs(t)
		in.Python.Items = sortItems(append(in.Python.Items, SurfaceItem{ID: "cli:tool --timeout", Kind: "cli_flag", Signature: "names=--timeout type=float default=5.0"}))
		in.Target.Items = sortItems(append(in.Target.Items, SurfaceItem{ID: "cli:voqalize --timeout", Kind: "cli_flag", Signature: sig}))
		in.Map.Items["cli:tool --timeout"] = Entry{Status: StatusSame, Target: "cli:voqalize --timeout"}
		got := problemsText(analyze(in))
		if (got == "") != (want == "") || !strings.Contains(got, want) {
			t.Errorf("%s: %q, want %q", sig, got, want)
		}
	}
}

// A same constant has Python's value, to the character. The case that matters
// is the retry note, taken from Python's real surface.
func TestValues(t *testing.T) {
	const id, target = "voqalize.sdk.voice._RETRY_TEXT", "voqalize/voice.RETRY_TEXT"
	shared, err := loadSurface(filepath.Join(sharedDir(), "surface", "python.json"))
	if err != nil {
		t.Fatal(err)
	}
	note := ""
	for _, it := range shared.Items {
		if it.ID == id {
			note = *it.Value
		}
	}
	if !strings.HasPrefix(note, `"Your last reply`) {
		t.Fatalf("python.json has no value for %s: %q", id, note)
	}
	for _, tc := range []struct {
		name         string
		python, node SurfaceItem
		status       string
		fails        bool
	}{
		{"the same", SurfaceItem{Kind: "constant", Value: ptr(note)}, SurfaceItem{Kind: "constant", Value: ptr(note)}, StatusSame, false},
		{"one character less", SurfaceItem{Kind: "constant", Value: ptr(note)}, SurfaceItem{Kind: "constant", Value: ptr(strings.Replace(note, ",", "", 1))}, StatusSame, true},
		{"one letter's case", SurfaceItem{Kind: "constant", Value: ptr(note)}, SurfaceItem{Kind: "constant", Value: ptr(strings.Replace(note, "Your", "your", 1))}, StatusSame, true},
		{"one space more at the end", SurfaceItem{Kind: "constant", Value: ptr(note)}, SurfaceItem{Kind: "constant", Value: ptr(strings.TrimSuffix(note, `"`) + ` "`)}, StatusSame, true},
		{"marked differs, the same text", SurfaceItem{Kind: "constant", Value: ptr(note)}, SurfaceItem{Kind: "constant", Value: ptr(note)}, StatusDiffers, false},
		{"marked differs, another text", SurfaceItem{Kind: "constant", Value: ptr(note)}, SurfaceItem{Kind: "constant", Value: ptr(`"x"`)}, StatusDiffers, true},
		{"an enum value", SurfaceItem{Kind: "enum_value", Value: ptr(`"internal"`)}, SurfaceItem{Kind: "enum_value", Value: ptr(`"Internal"`)}, StatusSame, true},
		{"a constant for an enum value", SurfaceItem{Kind: "enum_value", Value: ptr("1")}, SurfaceItem{Kind: "constant", Value: ptr("2")}, StatusSame, true},
		{"a number and its text", SurfaceItem{Kind: "constant", Value: ptr("1")}, SurfaceItem{Kind: "constant", Value: ptr(`"1"`)}, StatusSame, true},
		{"a float written as a whole number", SurfaceItem{Kind: "constant", Value: ptr("45.0")}, SurfaceItem{Kind: "constant", Value: ptr("45")}, StatusSame, false},
		{"another number", SurfaceItem{Kind: "constant", Value: ptr("45.0")}, SurfaceItem{Kind: "constant", Value: ptr("45.5")}, StatusSame, true},
		{"no value recorded in Node", SurfaceItem{Kind: "constant", Value: ptr(note)}, SurfaceItem{Kind: "constant"}, StatusSame, true},
		{"no value recorded in Python", SurfaceItem{Kind: "constant"}, SurfaceItem{Kind: "constant", Value: ptr("1")}, StatusSame, false},
		{"not a constant in Node", SurfaceItem{Kind: "constant", Value: ptr("1")}, SurfaceItem{Kind: "attribute", Value: ptr("2")}, StatusSame, true},
		{"not a constant in Node, the same value", SurfaceItem{Kind: "constant", Value: ptr("1")}, SurfaceItem{Kind: "attribute", Value: ptr("1")}, StatusSame, true},
	} {
		in := nodeInputs(t)
		tc.python.ID, tc.node.ID = id, target
		in.Python.Items = sortItems(append(in.Python.Items, tc.python))
		in.Target.Items = sortItems(append(in.Target.Items, tc.node))
		in.Map.Items[id] = Entry{Status: tc.status, Target: target, Reason: "an accepted wording"}
		r := analyze(in)
		if !tc.fails && !r.OK() || tc.fails && (len(r.Problems) != 1 || r.Problems[0].Class != ClassValue || r.Problems[0].ID != id) {
			t.Errorf("%s: want an error: %v; got:\n%s", tc.name, tc.fails, problemsText(r))
		}
	}
}

// value_ok says why a value cannot be compared. It is an error where one can
// be, and it never excuses another text, or the retry note.
func TestValueOK(t *testing.T) {
	const target = "voqalize.X"
	object, text := ptr("ToolChoice(mode='auto', name=None)"), ptr(`"a"`)
	for _, tc := range []struct {
		name, id     string
		python, node SurfaceItem
		entry        Entry
		want         string // in the one problem; "" for none
	}{
		{"an object with no value recorded", "x.X", SurfaceItem{Value: object}, SurfaceItem{Kind: "constant"}, Entry{}, ""},
		{"an object written another way", "x.X", SurfaceItem{Value: object}, SurfaceItem{Kind: "constant", Value: ptr(`{"mode":"auto"}`)}, Entry{}, ""},
		{"an attribute", "x.X", SurfaceItem{Value: text}, SurfaceItem{Kind: "attribute"}, Entry{}, ""},
		{"a text with no value recorded", "x.X", SurfaceItem{Value: text}, SurfaceItem{Kind: "constant"}, Entry{}, ""},
		{"pending", "x.X", SurfaceItem{Value: object}, SurfaceItem{Kind: "constant", Stub: true}, Entry{Status: StatusPending, Phase: ptr(1)}, ""},
		{"another text", "x.X", SurfaceItem{Value: text}, SurfaceItem{Kind: "constant", Value: ptr(`"b"`)}, Entry{}, "cannot excuse a text"},
		{"the same value", "x.X", SurfaceItem{Value: text}, SurfaceItem{Kind: "constant", Value: text}, Entry{}, "remove value_ok"},
		{"no value in Python", "x.X", SurfaceItem{}, SurfaceItem{Kind: "constant"}, Entry{}, "remove value_ok"},
		{"the retry note", exactTexts[0], SurfaceItem{Value: text}, SurfaceItem{Kind: "constant"}, Entry{}, "cannot excuse this text"},
		{"a short reason", "x.X", SurfaceItem{Value: object}, SurfaceItem{Kind: "constant"}, Entry{ValueOK: "no"}, "too short"},
		{"differs", "x.X", SurfaceItem{Value: object}, SurfaceItem{Kind: "constant"}, Entry{Status: StatusDiffers, Reason: "a reason long enough"}, "only allowed with status same"},
	} {
		in := nodeInputs(t)
		tc.python.ID, tc.python.Kind, tc.node.ID, tc.entry.Target = tc.id, "constant", target, target
		if tc.entry.Status == "" {
			tc.entry.Status = StatusSame
		}
		if tc.entry.ValueOK == "" {
			tc.entry.ValueOK = "an object: its lister records none"
		}
		in.Python.Items = sortItems(append(in.Python.Items, tc.python))
		in.Target.Items = sortItems(append(in.Target.Items, tc.node))
		in.Map.Items[tc.id] = tc.entry
		r := analyze(in)
		if tc.want == "" && !r.OK() || tc.want != "" && (len(r.Problems) == 0 || !strings.Contains(r.Problems[0].Msg, tc.want)) {
			t.Errorf("%s: want %q; got:\n%s", tc.name, tc.want, problemsText(r))
		}
	}
}

func TestSourceIsAWholeName(t *testing.T) {
	for source, want := range map[string]bool{
		"@voqalize/agent-sdk": true, "@voqalize/agent-sdk@1.0.0": true, "@voqalize/agent-sdk 1.0.0": true,
		"@voqalize/agent-sdk-go@1.0.0": false, "@voqalize/agent-sdk.x": false, "@voqalize/agent-sd": false, "x@voqalize/agent-sdk": false, "": false,
	} {
		in := nodeInputs(t)
		in.WireResults.Source = source
		if r := analyze(in); r.OK() != want {
			t.Errorf("wire.json from %q: passes: %v, want %v", source, r.OK(), want)
		}
		in = nodeInputs(t)
		in.Target.Source = source
		if r := analyze(in); r.OK() != want {
			t.Errorf("node.json from %q: passes: %v, want %v", source, r.OK(), want)
		}
	}
}
