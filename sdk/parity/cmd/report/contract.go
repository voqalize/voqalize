package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/voqalize/voqalize/sdk/parity/internal/contract"
)

// Layer 5 error classes.
const (
	ClassContractPythonFails = "contract python fails"
	ClassContractDiffers     = "contract differs"
	ClassContractMissing     = "missing contract result"
	ClassContractListed      = "contract run listed pending"
	ClassContractStale       = "stale contract result"
	ClassContractSameExempt  = "contract accepted but same"
	ClassContractSource      = "contract source"
	ClassContractTestGap     = "contract test without script"
	ClassContractClauseGap   = "contract clause without script"
	ClassContractPinDiffers  = "contract differs from its pin"
	ClassContractPinMissing  = "contract accepted without pin"
	ClassContractPinStale    = "stale contract pin"
)

// CaseNA is the result for a script the overlay leaves out.
const CaseNA = "n/a"

// ContractRow is one script on one engine in the layer 5 table.
type ContractRow struct {
	Name, Engine, Clause, Test string
	Python, Target             string
	// TargetClauses is how the language's run fares against the script's assertions:
	// "pass", "FAIL (n)" or "" (no run).
	TargetClauses string
	// Why is the n/a reason.
	Why string
}

// analyzeContract compares Python's and the language's runs of every contract
// script (CONTRACT.md, "Layer 5: adapter contract"): Python's run must pass
// every assertion of its script; the language's run must equal Python's by
// contract.Compare ("same"), else it "differs" unless the overlay accepts
// the engine's difference and the run is exactly its pin ("exempt"). A
// script the overlay leaves out is "n/a".
func analyzeContract(in *Inputs, r *Result, add addFunc) {
	if in.Contract == nil {
		return
	}
	lang := in.Lang.Name
	verdict := map[string]string{}
	r.Verdicts["contract"] = verdict
	r.ContractPythonRun = in.ContractPython != nil
	checkPython(in, LayerContract, r.ContractPythonRun, ClassContractMissing, add)
	r.ContractTargetRun = checkRun(in, LayerContract, in.ContractTarget != nil, ClassContractMissing, add)
	if r.ContractTargetRun {
		checkSource(in, LayerContract, ClassContractSource, in.ContractTarget.Source, add)
	}
	r.ContractCounts = map[string]int{}

	scripts := map[string]contract.Script{}
	runsOn := map[string]bool{} // "<script>.<engine>"
	tests := map[string][]string{}
	clauses := map[string]bool{}
	for _, s := range in.Contract {
		scripts[s.Name] = s
		for _, e := range s.EnginesOf() {
			runsOn[s.Name+"."+e] = true
		}
		if s.Test != "" {
			tests[s.Test] = append(tests[s.Test], s.Name)
		}
		clauses[s.Clause] = true
	}
	for _, t := range contract.Tests {
		switch n := len(tests[t]); {
		case n == 0:
			add(LayerContract, ClassContractTestGap, t, "no script carries this test_brain_contract.py test")
		case n > 1:
			add(LayerContract, ClassContractTestGap, t, "carried by %d scripts (%s): one only", n, strings.Join(tests[t], ", "))
		}
	}
	for _, c := range contract.Clauses {
		if !clauses[c] {
			add(LayerContract, ClassContractClauseGap, c, "no script is the test of this clause")
		}
	}
	pinKeys := make([]string, 0, len(in.ContractPins))
	for k := range in.ContractPins {
		pinKeys = append(pinKeys, k)
	}
	slices.Sort(pinKeys)
	for _, k := range pinKeys {
		pin := in.ContractPins[k]
		switch {
		case !runsOn[k]:
			add(LayerContract, ClassContractPinStale, k, "pins/contract/%s.json names no script engine: remove it", k)
		case !hasKey(in.Overlay.Contract[pin.Name], pin.Engine):
			add(LayerContract, ClassContractPinStale, k, "the overlay does not accept a difference on %s, so %s must match Python: remove pins/contract/%s.json", pin.Engine, lang, k)
		}
	}
	if in.ContractPython != nil && in.Python != nil && in.ContractPython.Source != in.Python.Source {
		add(LayerContract, ClassContractSource, "", "Python's contract.json is from %q, python.json from %q",
			in.ContractPython.Source, in.Python.Source)
	}
	index := func(res *contract.Results, who string) map[string]contract.Run {
		runs := map[string]contract.Run{}
		if res == nil {
			return runs
		}
		for _, run := range res.Runs {
			switch _, dup := runs[run.Key()]; {
			case !runsOn[run.Key()]:
				add(LayerContract, ClassContractStale, run.Key(), "%s run names no script engine in contract/", who)
				continue
			case who != "Python" && in.Overlay.contractLeftOut(run.Name) != "":
				add(LayerContract, ClassContractStale, run.Key(), "%s ran a script the overlay leaves out", who)
				continue
			case dup:
				add(LayerContract, ClassContractStale, run.Key(), "%s has two runs of it", who)
				continue
			}
			runs[run.Key()] = run
		}
		for _, p := range res.Pending {
			key := p.Name + "." + p.Engine
			if !runsOn[key] {
				add(LayerContract, ClassContractStale, key, "%s pending entry names no script engine in contract/", who)
				continue
			}
			add(LayerContract, ClassContractListed, key, "%s lists it pending (%s): only a whole layer may be, in the overlay", who, oneLine(p.Why))
		}
		return runs
	}
	py := index(in.ContractPython, "Python")
	var tgt map[string]contract.Run
	if r.ContractTargetRun {
		tgt = index(in.ContractTarget, lang)
	}
	notRun := CaseMissing
	if _, pending := in.Overlay.pending(LayerContract); pending {
		notRun = CasePending
	}

	for _, s := range in.Contract {
		for _, engine := range s.EnginesOf() {
			key := s.Name + "." + engine
			row := ContractRow{Name: s.Name, Engine: engine, Clause: s.Clause, Test: s.Test, Python: CaseNotRun, Target: notRun}
			pyRun, pyOK := py[key]
			if in.ContractPython != nil {
				switch {
				case !pyOK:
					row.Python = CaseFail
					add(LayerContract, ClassContractMissing, key, "Python's contract.json has no run of it")
				default:
					if f := contract.Failed(contract.Evaluate(s, pyRun)); len(f) > 0 {
						row.Python = CaseFail
						add(LayerContract, ClassContractPythonFails, key, "%s", oneLine(strings.Join(f, "; ")))
					} else {
						row.Python = CasePass
					}
				}
			}
			switch {
			case in.Overlay.contractLeftOut(s.Name) != "":
				row.Target, row.Why = CaseNA, in.Overlay.contractLeftOut(s.Name)
			case !r.ContractTargetRun:
			default:
				targetRun, ok := tgt[key]
				switch {
				case !ok:
					row.Target = CaseMissing
					add(LayerContract, ClassContractMissing, key, "%s's contract.json has no run of it", lang)
				case runnerTrouble(targetRun) != "":
					row.Target = CaseDiffers
					add(LayerContract, ClassRunner, key, "%s", oneLine(runnerTrouble(targetRun)))
				default:
					if f := contract.Failed(contract.Evaluate(s, targetRun)); len(f) > 0 {
						row.TargetClauses = fmt.Sprintf("FAIL (%d)", len(f))
					} else {
						row.TargetClauses = CasePass
					}
					if !pyOK {
						break // no reference: "missing", and an error above
					}
					diffs := contract.Compare(pyRun, targetRun)
					accepted, isAccepted := in.Overlay.Contract[s.Name][engine]
					switch {
					case len(diffs) == 0 && isAccepted:
						row.Target = CaseSame
						add(LayerContract, ClassContractSameExempt, key, "%s now matches Python: remove its contract entry for %s from the overlay (%s)", lang, engine, accepted.Reason)
					case len(diffs) == 0:
						row.Target = CaseSame
					case isAccepted:
						pin, pinned := in.ContractPins[key]
						if !pinned {
							row.Target = CaseDiffers
							add(LayerContract, ClassContractPinMissing, key, "no pinned %s run (pins/contract/%s.json): read the difference, then pin it", lang, key)
							break
						}
						if pd := contract.Compare(pin, targetRun); len(pd) > 0 {
							row.Target = CaseDiffers
							add(LayerContract, ClassContractPinDiffers, key, "%s no longer does what the accepted difference pinned: %s", lang, oneLine(strings.Join(pd, "; ")))
							break
						}
						row.Target = CaseExempt
						r.ContractNotes = append(r.ContractNotes, fmt.Sprintf("`%s`: %s. %s", key, accepted.Reason, oneLine(strings.Join(diffs, "; "))))
					default:
						row.Target = CaseDiffers
						msg := strings.Join(diffs, "; ")
						if f := contract.Failed(contract.Evaluate(s, targetRun)); len(f) > 0 {
							msg += "; clauses failed: " + strings.Join(f, "; ")
						}
						add(LayerContract, ClassContractDiffers, key, "%s", oneLine(msg))
					}
				}
			}
			verdict[key] = row.Target
			r.ContractCounts[row.Target]++
			r.ContractRows = append(r.ContractRows, row)
		}
	}
	slices.SortFunc(r.ContractRows, func(a, b ContractRow) int {
		return strings.Compare(a.Name+"."+a.Engine, b.Name+"."+b.Engine)
	})
}

// contractSection is layer 5: the counts, then one row per script and
// engine.
func contractSection(r *Result) section {
	sec := section{title: "Layer 5: adapter contract", list: problemLines(r, LayerContract), notesTitle: "Accepted or left out by the overlay"}
	pass, runs := 0, 0
	for _, row := range r.ContractRows {
		runs++
		if row.Python == CasePass {
			pass++
		}
	}
	var lines []string
	if r.ContractPythonRun {
		lines = append(lines, fmt.Sprintf("Python (the reference): %d of %d script runs pass every assertion of their script.", pass, runs))
	} else {
		lines = append(lines, "Python: no results (make python-results writes contract.json).")
	}
	if _, pending := r.Pending[LayerContract]; pending {
		lines = append(lines, pendingLine(r, LayerContract))
	} else if !r.ContractTargetRun {
		lines = append(lines, r.Lang.Name+": no results.")
	}
	sec.lines = lines
	counts := &table{head: []string{r.Lang.Name + " result", "Runs"}}
	for _, s := range append(slices.Clone(caseOrder), CaseNA) {
		if n := r.ContractCounts[s]; n > 0 || s == CaseSame || s == CaseDiffers {
			counts.add(s, fmt.Sprint(n))
		}
	}
	counts.add("total", fmt.Sprint(len(r.ContractRows)))
	rows := &table{head: []string{"Script", "Engine", "Clause", "Python", r.Lang.Name, r.Lang.Name + " clauses"}}
	for _, row := range r.ContractRows {
		gc := row.TargetClauses
		if gc == "" {
			gc = "-"
		}
		rows.add(row.Name, row.Engine, row.Clause, row.Python, row.Target, gc)
	}
	sec.tables = []*table{counts, rows}
	notes := slices.Clone(r.ContractNotes)
	for _, row := range r.ContractRows {
		if row.Target == CaseNA {
			notes = append(notes, fmt.Sprintf("`%s.%s` is n/a in %s: %s", row.Name, row.Engine, r.Lang.Name, row.Why))
		}
	}
	sec.notes = notes
	return sec
}
