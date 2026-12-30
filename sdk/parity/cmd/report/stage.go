package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/voqalize/voqalize/sdk/parity/internal/stagecases"
)

// Layer 4 error classes.
const (
	ClassStagePythonFails = "stage case python fails"
	ClassStageDiffers     = "stage case differs"
	ClassStageMissing     = "missing stage case result"
	ClassStageListed      = "stage case listed pending"
	ClassStageStale       = "stale stage case result"
	ClassStageSameExempt  = "stage accepted but same"
	ClassStageSource      = "stage case source"
	ClassStageTopicGap    = "stage topic without case"
	ClassStagePinDiffers  = "stage case differs from its pin"
	ClassStagePinMissing  = "stage accepted without pin"
	ClassStagePinStale    = "stale stage pin"
)

// StageRow is one case in the layer 4 table.
type StageRow struct {
	Name, Topics   string
	Python, Target string
}

// analyzeStage compares Python's and the language's Stage results with each
// case's expect (CONTRACT.md, "Layer 4: Stage cases"), by layer 3's rules:
// Python must match; the language is "same", or differs exactly as its pin
// where the overlay accepts it, or it is an error.
func analyzeStage(in *Inputs, r *Result, add addFunc) {
	if in.Stage == nil {
		return
	}
	lang := in.Lang.Name
	verdict := map[string]string{}
	r.Verdicts["stage"] = verdict
	r.StagePythonRun = in.StagePython != nil
	checkPython(in, LayerStage, r.StagePythonRun, ClassStageMissing, add)
	r.StageTargetRun = checkRun(in, LayerStage, in.StageTarget != nil, ClassStageMissing, add)
	if r.StageTargetRun {
		checkSource(in, LayerStage, ClassStageSource, in.StageTarget.Source, add)
	}
	r.StageCounts = map[string]int{}

	names := map[string]bool{}
	covered := map[string]bool{}
	for _, c := range in.Stage {
		names[c.Name] = true
		for _, t := range c.Topics {
			covered[t] = true
		}
	}
	for _, t := range stagecases.Topics {
		if !covered[t] {
			add(LayerStage, ClassStageTopicGap, t, "no Stage case covers this topic")
		}
	}
	pinNames := make([]string, 0, len(in.StagePins))
	for name := range in.StagePins {
		pinNames = append(pinNames, name)
	}
	slices.Sort(pinNames)
	for _, name := range pinNames {
		switch {
		case !names[name]:
			add(LayerStage, ClassStagePinStale, name, "pins/stage/%s.json names no case: remove it", name)
		case !hasKey(in.Overlay.Stage, name):
			add(LayerStage, ClassStagePinStale, name, "the overlay does not accept a difference here, so %s must match Python: remove pins/stage/%s.json", lang, name)
		}
	}
	if in.StagePython != nil && in.Python != nil && in.StagePython.Source != in.Python.Source {
		add(LayerStage, ClassStageSource, "", "Python's stage.json is from %q, python.json from %q",
			in.StagePython.Source, in.Python.Source)
	}
	index := func(res *stagecases.Results, who string) map[string]stagecases.Result {
		m := map[string]stagecases.Result{}
		if res == nil {
			return m
		}
		for _, c := range res.Cases {
			if !names[c.Name] {
				add(LayerStage, ClassStageStale, c.Name, "%s result names no case in stage/cases/", who)
				continue
			}
			if _, dup := m[c.Name]; dup {
				add(LayerStage, ClassStageStale, c.Name, "%s has two results for it", who)
				continue
			}
			m[c.Name] = c
		}
		for _, p := range res.Pending {
			if !names[p.Name] {
				add(LayerStage, ClassStageStale, p.Name, "%s pending entry names no case in stage/cases/", who)
				continue
			}
			add(LayerStage, ClassStageListed, p.Name, "%s lists it pending (%s): only a whole layer may be, in the overlay", who, oneLine(p.Why))
		}
		return m
	}
	py := index(in.StagePython, "Python")
	var tgt map[string]stagecases.Result
	if r.StageTargetRun {
		tgt = index(in.StageTarget, lang)
	}
	notRun := CaseMissing
	if _, pending := in.Overlay.pending(LayerStage); pending {
		notRun = CasePending
	}

	for _, c := range in.Stage {
		row := StageRow{Name: c.Name, Topics: strings.Join(c.Topics, ", "), Python: CaseNotRun, Target: notRun}
		if in.StagePython != nil {
			res, ok := py[c.Name]
			switch {
			case !ok:
				row.Python = CaseFail
				add(LayerStage, ClassStageMissing, c.Name, "Python's stage.json has no result for it")
			case len(stagecases.Compare(c, res)) > 0:
				row.Python = CaseFail
				add(LayerStage, ClassStagePythonFails, c.Name, "%s", oneLine(strings.Join(stagecases.Compare(c, res), "; ")))
			default:
				row.Python = CasePass
			}
		}
		if r.StageTargetRun {
			accepted, isAccepted := in.Overlay.Stage[c.Name]
			res, ok := tgt[c.Name]
			switch {
			case !ok:
				row.Target = CaseMissing
				add(LayerStage, ClassStageMissing, c.Name, "%s's stage.json has no result for it", lang)
			case runnerTrouble(res) != "":
				row.Target = CaseDiffers
				add(LayerStage, ClassRunner, c.Name, "%s", oneLine(runnerTrouble(res)))
			default:
				want := c
				if in.Overlay.rule(RuleSpokenText) {
					want = spokenAtDebug(c)
				}
				diffs := stagecases.Compare(want, res)
				switch {
				case len(diffs) == 0 && isAccepted:
					row.Target = CaseSame
					add(LayerStage, ClassStageSameExempt, c.Name, "%s now matches Python: remove its stage entry from the overlay (%s)", lang, accepted.Reason)
				case len(diffs) == 0:
					row.Target = CaseSame
				case isAccepted:
					pin, pinned := in.StagePins[c.Name]
					if !pinned {
						row.Target = CaseDiffers
						add(LayerStage, ClassStagePinMissing, c.Name, "no pinned %s result (pins/stage/%s.json): read the difference, then pin it", lang, c.Name)
						break
					}
					if pd := stagecases.ComparePinned(c, pin)(res); len(pd) > 0 {
						row.Target = CaseDiffers
						add(LayerStage, ClassStagePinDiffers, c.Name, "%s no longer does what the accepted difference pinned: %s", lang, oneLine(strings.Join(pd, "; ")))
						break
					}
					row.Target = CaseExempt
					r.StageNotes = append(r.StageNotes, fmt.Sprintf("`%s`: %s. %s", c.Name, accepted.Reason, oneLine(strings.Join(diffs, "; "))))
				default:
					row.Target = CaseDiffers
					add(LayerStage, ClassStageDiffers, c.Name, "%s", oneLine(strings.Join(diffs, "; ")))
				}
			}
		}
		verdict[c.Name] = row.Target
		r.StageCounts[row.Target]++
		r.StageRows = append(r.StageRows, row)
	}
	slices.SortFunc(r.StageRows, func(a, b StageRow) int { return strings.Compare(a.Name, b.Name) })
}

// stageSection is layer 4: the counts, then one row per case.
func stageSection(r *Result) section {
	sec := section{title: "Layer 4: Stage cases", list: problemLines(r, LayerStage), notesTitle: "Accepted by the overlay"}
	pass := 0
	for _, row := range r.StageRows {
		if row.Python == CasePass {
			pass++
		}
	}
	var lines []string
	if r.StagePythonRun {
		lines = append(lines, fmt.Sprintf("Python (the reference): %d of %d Stage cases match their expect.", pass, len(r.StageRows)))
	} else {
		lines = append(lines, "Python: no results (make python-results writes stage.json).")
	}
	if _, pending := r.Pending[LayerStage]; pending {
		lines = append(lines, pendingLine(r, LayerStage))
	} else if !r.StageTargetRun {
		lines = append(lines, r.Lang.Name+": no results.")
	}
	sec.lines = lines
	counts := &table{head: []string{r.Lang.Name + " result", "Cases"}}
	for _, s := range caseOrder {
		if n := r.StageCounts[s]; n > 0 || s == CaseSame || s == CaseDiffers {
			counts.add(s, fmt.Sprint(n))
		}
	}
	counts.add("total", fmt.Sprint(len(r.StageRows)))
	rows := &table{head: []string{"Case", "Topics", "Python", r.Lang.Name}}
	for _, row := range r.StageRows {
		rows.add(row.Name, row.Topics, row.Python, row.Target)
	}
	sec.tables = []*table{counts, rows}
	sec.notes = r.StageNotes
	return sec
}
