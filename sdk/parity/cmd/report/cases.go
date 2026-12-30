package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/voqalize/voqalize/sdk/parity/internal/cases"
)

// Layer 3 error classes.
const (
	ClassCasePythonFails  = "case python fails"
	ClassCaseDiffers      = "case differs"
	ClassCaseMissing      = "missing case result"
	ClassCaseStale        = "stale case result"
	ClassCaseSameExempt   = "accepted but same"
	ClassCaseSource       = "case source"
	ClassCaseInvariantGap = "invariant without case"
	ClassCasePinDiffers   = "case differs from its pin"
	ClassCasePinMissing   = "accepted without pin"
	ClassCasePinStale     = "stale pin"
)

// Layer 3 per-case results.
const (
	CasePass    = "pass"
	CaseFail    = "FAIL"
	CaseSame    = "same"
	CaseDiffers = "differs"
	CaseExempt  = "exempt"  // differs, accepted by the overlay and equal to its pin
	CasePending = "pending" // the whole layer is, in the overlay
	CaseMissing = "missing" // no result: always an error
	CaseNotRun  = "not run" // Python, when the layer is pending
)

var caseOrder = []string{CaseSame, CaseDiffers, CaseExempt, CaseMissing, CasePending}

// CaseRow is one case in the layer 3 table.
type CaseRow struct {
	Name, Invariant string
	Python, Target  string
}

// analyzeCases compares Python's and the language's results with each case's
// expect (CONTRACT.md, "Layer 3: frame behavior"). Python must match (it is
// the reference: a mismatch means the case or the PIN is wrong). The
// language matching is "same", else "differs" (an error) unless the overlay
// accepts the case and the result is exactly the one pinned for it: an
// accepted difference is pinned, so it cannot hide a new one.
func analyzeCases(in *Inputs, r *Result, add addFunc) {
	if in.Cases == nil {
		return
	}
	lang := in.Lang.Name
	verdict := map[string]string{}
	r.Verdicts["frames"] = verdict
	r.CasesPythonRun = in.CasesPython != nil
	checkPython(in, LayerFrames, r.CasesPythonRun, ClassCaseMissing, add)
	r.CasesTargetRun = checkRun(in, LayerFrames, in.CasesTarget != nil, ClassCaseMissing, add)
	if r.CasesTargetRun {
		checkSource(in, LayerFrames, ClassCaseSource, in.CasesTarget.Source, add)
	}
	r.CaseCounts = map[string]int{}

	covered := map[string]bool{}
	names := map[string]bool{}
	for _, c := range in.Cases {
		names[c.Name] = true
		if c.Invariant != "" {
			covered[c.Invariant] = true
		}
	}
	pinNames := make([]string, 0, len(in.CasesPins))
	for name := range in.CasesPins {
		pinNames = append(pinNames, name)
	}
	slices.Sort(pinNames)
	for _, name := range pinNames {
		switch {
		case !names[name]:
			add(3, ClassCasePinStale, name, "pins/frames/%s.json names no case: remove it", name)
		case !hasKey(in.Overlay.Frames, name):
			add(3, ClassCasePinStale, name, "the overlay does not accept a difference here, so %s must match Python: remove pins/frames/%s.json", lang, name)
		}
	}
	for _, inv := range cases.Invariants {
		if !covered[inv] {
			add(3, ClassCaseInvariantGap, inv, "no case names this wire.md invariant")
		}
	}

	index := func(res *cases.Results, who string) map[string]cases.Result {
		m := map[string]cases.Result{}
		if res == nil {
			return m
		}
		for _, c := range res.Cases {
			if !names[c.Name] {
				add(3, ClassCaseStale, c.Name, "%s result names no case in cases/", who)
				continue
			}
			if _, dup := m[c.Name]; dup {
				add(3, ClassCaseStale, c.Name, "%s has two results for it", who)
				continue
			}
			m[c.Name] = c
		}
		return m
	}
	if in.CasesPython != nil && in.Python != nil && in.CasesPython.Source != in.Python.Source {
		add(3, ClassCaseSource, "", "Python's frames.json is from %q, python.json from %q",
			in.CasesPython.Source, in.Python.Source)
	}
	py := index(in.CasesPython, "Python")
	var tgt map[string]cases.Result
	if r.CasesTargetRun {
		tgt = index(in.CasesTarget, lang)
	}

	notRun := CaseMissing
	if _, pending := in.Overlay.pending(LayerFrames); pending {
		notRun = CasePending
	}
	for _, c := range in.Cases {
		row := CaseRow{Name: c.Name, Invariant: c.Invariant, Python: CaseNotRun, Target: notRun}
		if in.CasesPython != nil {
			res, ok := py[c.Name]
			switch {
			case !ok:
				row.Python = CaseFail
				add(3, ClassCaseMissing, c.Name, "Python's frames.json has no result for it")
			case len(cases.Compare(c, res)) > 0:
				row.Python = CaseFail
				add(3, ClassCasePythonFails, c.Name, "%s", strings.Join(cases.Compare(c, res), "; "))
			default:
				row.Python = CasePass
			}
		}
		if r.CasesTargetRun {
			accepted, isAccepted := in.Overlay.Frames[c.Name]
			res, ok := tgt[c.Name]
			switch {
			case !ok:
				row.Target = CaseMissing
				add(3, ClassCaseMissing, c.Name, "%s's frames.json has no result for it", lang)
			case runnerTrouble(res) != "":
				row.Target = CaseDiffers
				add(3, ClassRunner, c.Name, "%s", oneLine(runnerTrouble(res)))
			default:
				diffs := cases.Compare(c, res)
				switch {
				case len(diffs) == 0 && isAccepted:
					row.Target = CaseSame
					add(3, ClassCaseSameExempt, c.Name, "%s now matches Python: remove its frames entry from the overlay (%s)", lang, accepted.Reason)
				case len(diffs) == 0:
					row.Target = CaseSame
				case isAccepted:
					// An accepted difference is pinned: the language must still do
					// exactly what it did when the difference was accepted.
					pin, pinned := in.CasesPins[c.Name]
					if !pinned {
						row.Target = CaseDiffers
						add(3, ClassCasePinMissing, c.Name, "no pinned %s result (pins/frames/%s.json): read the difference, then pin it", lang, c.Name)
						break
					}
					if pd := cases.ComparePinned(c, pin, res); len(pd) > 0 {
						row.Target = CaseDiffers
						add(3, ClassCasePinDiffers, c.Name, "%s no longer does what the accepted difference pinned: %s", lang, oneLine(strings.Join(pd, "; ")))
						break
					}
					row.Target = CaseExempt
					r.CaseNotes = append(r.CaseNotes, fmt.Sprintf("`%s`: %s. %s", c.Name, accepted.Reason, oneLine(strings.Join(diffs, "; "))))
				default:
					row.Target = CaseDiffers
					add(3, ClassCaseDiffers, c.Name, "%s", oneLine(strings.Join(diffs, "; ")))
				}
			}
		}
		verdict[c.Name] = row.Target
		r.CaseCounts[row.Target]++
		r.CaseRows = append(r.CaseRows, row)
	}
	slices.SortFunc(r.CaseRows, func(a, b CaseRow) int { return strings.Compare(a.Name, b.Name) })
}

// casesSection is layer 3: the counts, then one row per case.
func casesSection(r *Result) section {
	sec := section{title: "Layer 3: frame behavior", list: problemLines(r, 3), notesTitle: "Accepted by the overlay"}
	pass := 0
	for _, row := range r.CaseRows {
		if row.Python == CasePass {
			pass++
		}
	}
	var lines []string
	if r.CasesPythonRun {
		lines = append(lines, fmt.Sprintf("Python (the reference): %d of %d cases match their expect.", pass, len(r.CaseRows)))
	} else {
		lines = append(lines, "Python: no results (make python-results writes frames.json).")
	}
	if _, pending := r.Pending[LayerFrames]; pending {
		lines = append(lines, pendingLine(r, LayerFrames))
	} else if !r.CasesTargetRun {
		lines = append(lines, r.Lang.Name+": no results.")
	}
	sec.lines = lines
	counts := &table{head: []string{r.Lang.Name + " result", "Cases"}}
	for _, s := range caseOrder {
		if n := r.CaseCounts[s]; n > 0 || s == CaseSame || s == CaseDiffers {
			counts.add(s, fmt.Sprint(n))
		}
	}
	counts.add("total", fmt.Sprint(len(r.CaseRows)))
	rows := &table{head: []string{"Case", "Invariant", "Python", r.Lang.Name}}
	for _, row := range r.CaseRows {
		inv := row.Invariant
		if inv == "" {
			inv = "-"
		}
		rows.add(row.Name, inv, row.Python, row.Target)
	}
	sec.tables = []*table{counts, rows}
	sec.notes = r.CaseNotes
	return sec
}
