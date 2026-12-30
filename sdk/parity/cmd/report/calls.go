package main

import (
	"fmt"
	"strings"

	"github.com/voqalize/voqalize/sdk/parity/internal/calltrace"
)

// Layer 7 error classes.
const (
	ClassCallDiffers = "call differs"
	ClassCallsBench  = "calls bench"
	ClassCallMissing = "missing call result"
	ClassCallSource  = "calls source"
)

// analyzeCalls turns calls.json into layer 7 problems: one per differing
// cell, one per bench error. A file with no scenario, or a scenario without a
// cell for every aspect, has not run (a cell with nothing to compare says
// "n/a").
func analyzeCalls(in *Inputs, r *Result, add addFunc) {
	if !checkRun(in, LayerCalls, in.Calls != nil, ClassCallMissing, add) {
		return
	}
	r.Calls = in.Calls
	verdict := map[string]string{}
	r.Verdicts["calls"] = verdict
	checkSource(in, LayerCalls, ClassCallSource, in.Calls.Source, add)
	if len(in.Calls.Aspects) == 0 || len(in.Calls.Groups) == 0 {
		add(LayerCalls, ClassCallMissing, "", "calls.json has no aspect or no group: nothing was compared")
	}
	for _, e := range in.Calls.Errors {
		add(LayerCalls, ClassCallsBench, "", "%s", e)
	}
	for _, g := range in.Calls.Groups {
		if len(g.Scenarios) == 0 {
			add(LayerCalls, ClassCallMissing, g.Name, "the group has no scenario")
		}
		for _, s := range g.Scenarios {
			for _, a := range in.Calls.Aspects {
				c, ok := s.Cells[a]
				if !ok {
					add(LayerCalls, ClassCallMissing, g.Name+"/"+s.Name, "no cell for %s", a)
					continue
				}
				verdict[g.Name+"/"+s.Name+": "+a] = c.Status
				if c.Status == calltrace.Differs {
					add(LayerCalls, ClassCallDiffers, g.Name+"/"+s.Name, "%s: %s", a, oneLine(c.Detail))
				}
			}
		}
	}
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
