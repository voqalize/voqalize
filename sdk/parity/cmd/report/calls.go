package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/voqalize/voqalize/sdk/parity/internal/calltrace"
)

// Layer 7 error classes.
const (
	ClassCallDiffers = "call differs"
	ClassCallsBench  = "calls bench"
	ClassCallMissing = "missing call result"
	ClassCallSource  = "calls source"
	ClassCallRun     = "conformance run"
)

// The two kinds of brain a language serves (CONTRACT.md, "Layer 7").
const (
	groupReference = "reference"
	groupPlain     = "plain"
)

const (
	probe         = "(probe)" // the connection before the catalog's
	aspectVerdict = "verdict"
	aspectRepeat  = "same across repeats"
	catalogID     = "voqalize.conformance.CATALOG"
)

// plainFails are the scenarios a plain brain runs and fails, with either kit:
// it does not greet.
var plainFails = []string{"greeting"}

// scenario is one of the conformance suite's.
type scenario struct {
	Name     string `json:"name"`
	NeedsRef bool   `json:"requires_reference"`
}

// catalog reads the suite's scenarios, in order, from Python's interface.
func catalog(python *Surface) ([]scenario, error) {
	for _, it := range python.Items {
		if it.ID != catalogID {
			continue
		}
		var list []scenario
		if it.Value == nil {
			break
		}
		if err := json.Unmarshal([]byte(*it.Value), &list); err != nil {
			return nil, fmt.Errorf("python.json: %s: %v", catalogID, err)
		}
		if len(list) == 0 {
			break
		}
		return list, nil
	}
	return nil, fmt.Errorf("python.json has no value for %s: the scenarios are not known", catalogID)
}

// analyzeCalls turns calls.json into layer 7 problems: one per differing
// cell, one per bench error, and one per thing that did not run. Every kit
// must have run against every brain with the counts that brain gives, and
// every scenario of Python's catalog must have its cells; "n/a" is right only
// where there was no call.
func analyzeCalls(in *Inputs, r *Result, add addFunc) {
	if !checkRun(in, LayerCalls, in.Calls != nil, ClassCallMissing, add) {
		return
	}
	r.Calls = in.Calls
	verdict := map[string]string{}
	r.Verdicts["calls"] = verdict
	checkSource(in, LayerCalls, ClassCallSource, in.Calls.Source, add)
	for _, e := range in.Calls.Errors {
		add(LayerCalls, ClassCallsBench, "", "%s", e)
	}
	suite, err := catalog(in.Python)
	if err != nil {
		add(LayerCalls, ClassCallMissing, "", "%v", err)
		return
	}
	checkCallRuns(in, suite, add)

	name := in.Lang.Name
	aspects := []string{aspectVerdict, "brain frames, Python kit", "brain frames, " + name + " kit", "driver frames, Python brain", "driver frames, " + name + " brain"}
	if in.Calls.Repeats > 1 {
		aspects = append(aspects, aspectRepeat)
	}
	if in.Calls.Repeats < 1 {
		add(LayerCalls, ClassCallMissing, "", "calls.json says the runs were made %d times", in.Calls.Repeats)
	}
	if !slices.Equal(in.Calls.Aspects, aspects) {
		add(LayerCalls, ClassCallMissing, "", "calls.json compares %q, want %q", in.Calls.Aspects, aspects)
	}

	groups := map[string]calltrace.Group{}
	for _, g := range in.Calls.Groups {
		if _, dup := groups[g.Name]; dup || (g.Name != groupReference && g.Name != groupPlain) {
			add(LayerCalls, ClassCallMissing, g.Name, "calls.json: want one group %s and one group %s", groupReference, groupPlain)
			continue
		}
		groups[g.Name] = g
	}
	for _, group := range []string{groupReference, groupPlain} {
		g, ok := groups[group]
		if !ok {
			add(LayerCalls, ClassCallMissing, group, "the group has no result")
			continue
		}
		want, called := []string{probe}, map[string]bool{probe: true}
		for _, s := range suite {
			want = append(want, s.Name)
			called[s.Name] = group == groupReference || !s.NeedsRef
		}
		var got []string
		for _, s := range g.Scenarios {
			got = append(got, s.Name)
		}
		if !slices.Equal(got, want) {
			add(LayerCalls, ClassCallMissing, group, "the scenarios are not the probe and Python's catalog, in order: %s", listsDiffer(got, want))
		}
		for _, s := range g.Scenarios {
			for _, a := range in.Calls.Aspects {
				id := group + "/" + s.Name
				c, ok := s.Cells[a]
				if !ok {
					add(LayerCalls, ClassCallMissing, id, "no cell for %s", a)
					continue
				}
				verdict[id+": "+a] = c.Status
				// The probe has no verdict, and a skipped scenario no call.
				nothing := (a == aspectVerdict && s.Name == probe) || (strings.Contains(a, " frames, ") && !called[s.Name])
				switch {
				case c.Status == calltrace.Differs:
					add(LayerCalls, ClassCallDiffers, id, "%s: %s", a, oneLine(c.Detail))
				case c.Status == calltrace.NA && !nothing:
					add(LayerCalls, ClassCallMissing, id, "%s is n/a, but there is something to compare here: nothing was compared", a)
				case c.Status == calltrace.Same && nothing:
					add(LayerCalls, ClassCallMissing, id, "%s is same, but there is nothing to compare: want n/a", a)
				}
			}
		}
	}
}

// checkCallRuns holds the kit runs to what a brain of each kind gives: every
// kit against every brain, once, with the whole catalog run or skipped as the
// brain's kind says and the exit code that goes with it.
func checkCallRuns(in *Inputs, suite []scenario, add addFunc) {
	ran := 0 // by a plain brain
	for _, s := range suite {
		if !s.NeedsRef {
			ran++
		}
	}
	reference := calltrace.RunSummary{Passed: len(suite)}
	plain := calltrace.RunSummary{Passed: ran - len(plainFails), Failed: len(plainFails), Skipped: len(suite) - ran, Exit: 1}
	runs := map[string]calltrace.RunSummary{}
	for _, run := range in.Calls.Runs {
		id := fmt.Sprintf("%s: %s kit + %s brain", run.Group, run.Kit, run.Brain)
		if _, dup := runs[id]; dup {
			add(LayerCalls, ClassCallRun, id, "calls.json has two runs of it")
			continue
		}
		runs[id] = run
	}
	for group, want := range map[string]calltrace.RunSummary{groupReference: reference, groupPlain: plain} {
		for _, kit := range []string{"python", in.Lang.ID} {
			for _, brain := range []string{"python", in.Lang.ID} {
				id := fmt.Sprintf("%s: %s kit + %s brain", group, kit, brain)
				got, ok := runs[id]
				delete(runs, id)
				if !ok {
					add(LayerCalls, ClassCallRun, id, "calls.json has no run of it")
					continue
				}
				got.Group, got.Kit, got.Brain = "", "", ""
				if got != want {
					add(LayerCalls, ClassCallRun, id, "%s, want %s", runCounts(got), runCounts(want))
				}
			}
		}
	}
	for _, id := range sortedKeys(runs) {
		add(LayerCalls, ClassCallRun, id, "no such run is made")
	}
}

func runCounts(r calltrace.RunSummary) string {
	return fmt.Sprintf("%d passed, %d failed, %d skipped, exit %d", r.Passed, r.Failed, r.Skipped, r.Exit)
}

// listsDiffer names what two lists of names do not share, or their order.
func listsDiffer(got, want []string) string {
	var out []string
	for _, w := range want {
		if !slices.Contains(got, w) {
			out = append(out, "no "+w)
		}
	}
	seen := map[string]bool{}
	for _, g := range got {
		if !slices.Contains(want, g) {
			out = append(out, "unknown "+g)
		} else if seen[g] {
			out = append(out, g+" twice")
		}
		seen[g] = true
	}
	if len(out) == 0 {
		return fmt.Sprintf("the order is %s", strings.Join(got, ", "))
	}
	return strings.Join(out, ", ")
}

// analyzeSchemas is layer 6, which has no format and no rule yet: phase 2 of
// the Node SDK decides them. Until then no language can have results for it,
// and the report says that nobody is judged.
func analyzeSchemas(in *Inputs, r *Result, add addFunc) {
	if in.SchemasFound {
		add(LayerSchemas, ClassLayerUndefined, "", "schemas.json is there, but this judge has no rule for layer 6 yet: nothing was compared")
	}
}

func schemasSection(r *Result) section {
	sec := section{title: "Layer 6: tool schemas", list: problemLines(r, LayerSchemas)}
	sec.lines = []string{"Not judged for any language: the shared bench has no cases, format or rule for this layer yet."}
	if _, pending := r.Pending[LayerSchemas]; pending {
		sec.lines = append(sec.lines, pendingLine(r, LayerSchemas))
	}
	return sec
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(s, "\n", " / ")), " ")
}

// callsSection is layer 7: the kit runs, then one table per brain group with
// a cell per scenario and aspect.
func callsSection(r *Result) section {
	sec := section{title: "Layer 7: full calls (conformance)", list: problemLines(r, LayerCalls)}
	c := r.Calls
	if c == nil {
		if _, pending := r.Pending[LayerCalls]; pending {
			sec.lines = []string{pendingLine(r, LayerCalls)}
		} else {
			sec.lines = []string{r.Lang.Name + ": no results."}
		}
		return sec
	}
	sec.lines = []string{fmt.Sprintf("%d of %d cells differ; matrix run %d time%s.", c.Differences(), cellCount(c), c.Repeats, plural(c.Repeats))}
	runs := &table{head: []string{"Run (kit + brain)", "passed", "failed", "skipped", "exit"}}
	for _, run := range c.Runs {
		runs.add(fmt.Sprintf("%s: %s kit + %s brain", run.Group, run.Kit, run.Brain),
			fmt.Sprint(run.Passed), fmt.Sprint(run.Failed), fmt.Sprint(run.Skipped), fmt.Sprint(run.Exit))
	}
	sec.tables = append(sec.tables, runs)
	for _, g := range c.Groups {
		t := &table{head: append([]string{"Scenario (" + g.Name + " brains)"}, c.Aspects...)}
		for _, s := range g.Scenarios {
			row := []string{s.Name}
			for _, a := range c.Aspects {
				st := calltrace.NA
				if cell, ok := s.Cells[a]; ok {
					st = cell.Status
				}
				row = append(row, st)
			}
			t.add(row...)
		}
		sec.tables = append(sec.tables, t)
	}
	sec.notes = c.Notes
	sec.notesTitle = "Relay notes"
	return sec
}

func cellCount(c *calltrace.Results) int {
	n := 0
	for _, g := range c.Groups {
		for _, s := range g.Scenarios {
			for _, cell := range s.Cells {
				if cell.Status != calltrace.NA {
					n++
				}
			}
		}
	}
	return n
}
