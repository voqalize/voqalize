package forge

import (
	"cmp"
	"fmt"
	"strings"

	"github.com/voqalize/voqalize-go"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// What happens in the studio without Ada. Two kinds of thing, which the model is told of
// differently:
//
//   - what the admin did by hand: they opened a workflow, clicked a block. The model is told
//     that they did, and never what the screen now says, which it has to read.
//   - what the studio found out: a test run that ends, a scan for gaps. Nobody decided these,
//     and only the studio can know them, so the line carries the result.
//
// The page's list of workflows is in no event: it comes with the session's init.

// The admin selected a block — which one they are pointing at, not a change.
type BlockFocused struct {
	ID string `json:"id"`
}

// The admin opened one block's code.
type CodeOpened struct {
	ID string `json:"id"`
}

// A `review_coverage` came back. The gaps are read off the spec by the
// studio's interpreter, so a question Ada never thought to ask still shows up —
// which is the whole point of the linter, and why this is an event and not a
// tool result.
type CoverageScanned struct {
	Gaps []GapSpec `json:"gaps" default_factory:"[]"`
}

// The admin went back to the workflow list. Nothing is open.
type ListOpened struct{}

// The admin switched panels on the open workflow.
type PanelOpened struct {
	Panel Panel `json:"panel"`
}

// A persona run finished walking the flow — where it came to rest.
type ScenarioFinished struct {
	Persona  string `json:"persona" default:""`
	RestedAt string `json:"rested_at" default:""`
}

// A `run_tests` came back. The outcomes are the interpreter's, on its own
// clock, and arrive only here — there is no other way for Ada to learn them.
type TestsFinished struct {
	Tests []TestOutcome `json:"tests" default_factory:"[]"`
}

// The admin opened a workflow themselves, off the list.
type WorkflowOpened struct {
	ID string `json:"id"`
}

// The publish landed: the version that went live and the run id it minted.
type WorkflowPublished struct {
	ID      string `json:"id"`
	Version int    `json:"version" default:"0"`
	RunID   string `json:"run_id" default:""`
}

// One unhandled `(state, event)` pair the coverage linter found.
type GapSpec struct {
	State    string `json:"state"`
	Event    string `json:"event"`
	Question string `json:"question" default:""`
}

// One test as the interpreter settled it.
type TestOutcome struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
	// Where the run actually came to rest.
	RestedAt string `json:"rested_at" default:"" jsonschema:"Where the run actually came to rest."`
}

// events are what the page tells the brain.
var events = must(voqalize.NewAppEvents(
	BlockFocused{}, CodeOpened{}, CoverageScanned{}, ListOpened{}, PanelOpened{},
	ScenarioFinished{}, TestsFinished{}, WorkflowOpened{}, WorkflowPublished{},
))

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// happened puts an event in the picture, and returns the line that tells the model. The
// caller holds the brain's lock, and adds the line under it. After an error there is none,
// and the model may go on editing.
func (st *studio) happened(event any, screen *kit.ScreenState) (string, error) {
	switch e := event.(type) {
	// What the admin did.
	case ListOpened:
		st.leave()
		return screen.Moved("went back to the workflow list"), nil
	case WorkflowOpened:
		st.enter(e.ID)
		return screen.Moved("opened a workflow themselves"), nil
	case PanelOpened:
		st.panel = e.Panel
		return screen.Moved(fmt.Sprintf("switched to the %s panel", e.Panel)), nil
	case BlockFocused:
		st.selected = &e.ID
		return screen.Moved("selected a block themselves"), nil
	case CodeOpened:
		st.code, st.panel = &e.ID, CodePanel
		return screen.Moved("opened one block's code"), nil

	// What the studio found out.
	case TestsFinished:
		found, err := st.tested(e.Tests)
		if err != nil {
			return "", err
		}
		return screen.Happened(found), nil
	case CoverageScanned:
		return screen.Happened(st.scanned(e.Gaps)), nil
	case ScenarioFinished:
		st.panel = FlowPanel
		st.walk = &kit.Dict{{"persona", e.Persona}, {"rested at", e.RestedAt}}
		return screen.Happened(fmt.Sprintf("The %s run came to rest at %s.",
			cmp.Or(e.Persona, "persona"), cmp.Or(e.RestedAt, "nowhere"))), nil
	case WorkflowPublished:
		if w := st.workflow(e.ID); w != nil {
			w.Set("status", "published")
			w.Set("version", e.Version)
		}
		st.panel = RuntimePanel
		st.live = &kit.Dict{{"version", e.Version}, {"run id", e.RunID}}
		return screen.Happened(fmt.Sprintf("The publish landed: version %d is live, as request %s.", e.Version, e.RunID)), nil
	}
	return "", fmt.Errorf("forge: %T is an event with no case", event)
}

// tested puts the results beside the open workflow's tests, by name, and says how they went.
func (st *studio) tested(results []TestOutcome) (string, error) {
	byName := map[any]TestOutcome{}
	passed, failed := 0, strings.Builder{}
	for _, r := range results {
		byName[r.Name] = r
		if r.Passed {
			passed++
		} else {
			fmt.Fprintf(&failed, " '%s' rested at %s.", r.Name, cmp.Or(r.RestedAt, "nowhere"))
		}
	}
	if st.open != nil {
		tests, err := rows(orElse(st.open, "the tests", nil))
		for _, test := range tests {
			name := orElse(test, "name", "")
			switch name.(type) {
			case []any, *kit.Dict: // Python cannot look these up, and raises
				return "", errOddField
			}
			result, ran := byName[name]
			if !ran {
				continue
			}
			status := "fail"
			if result.Passed {
				status = "pass"
			}
			test.Set("status", status)
			test.Set("actual", result.RestedAt)
		}
		if err != nil {
			return "", err
		}
	}
	summary := fmt.Sprintf("%d of %d passing", passed, len(results))
	st.panel, st.testRun = TestsPanel, &summary
	return "The test run finished: " + summary + "." + failed.String(), nil
}

// scanned puts the gaps that the studio found in the open workflow, and says which.
func (st *studio) scanned(found []GapSpec) string {
	gaps, pairs := make([]any, len(found)), make([]string, len(found))
	for i, g := range found {
		gaps[i] = &kit.Dict{{"state", g.State}, {"event", g.Event}, {"question", g.Question}}
		pairs[i] = g.State + " on " + g.Event
	}
	if st.open != nil {
		st.open.Set("the open gaps", gaps)
	}
	st.panel = TestsPanel
	if len(found) == 0 {
		return "The coverage scan came back clean."
	}
	return fmt.Sprintf("The coverage scan found %d unhandled pairs: %s.", len(found), strings.Join(pairs, ", "))
}
