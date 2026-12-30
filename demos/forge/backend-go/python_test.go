package forge

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
	"github.com/voqalize/voqalize/go/brainkit/kit"
)

//go:embed testdata/python.json
var pythonJSON []byte

// tables are what the Python brain answers beside its calls: tables() in
// testdata/inputs.py.
var tables struct {
	// Moves are actions, by Name, and events, by Event.
	Moves []struct {
		Name, Event string
		Args        json.RawMessage
	}
	// Workflows are the shapes a page's workflow may have. After holds, for each move, a
	// digest of the picture it leaves.
	Workflows []struct{ Workflow, After string }
}

var python = demotest.Load(pythonJSON, &tables)

// Every tool with every kind of argument it tells apart and the screen after it, the edits
// that are refused, what happens in the studio without Ada, and the data a page may send.
// With them go the greeting, the prompt and the tools' declarations.
func TestAnswersAsPythonDoes(t *testing.T) { python.Replay(t, demo) }

// Logs are kept for months, and a workflow may be about one employee. The lines allowed here
// are the SDK's own.
func TestTheLogHoldsNoWords(t *testing.T) {
	python.LogsNoWords(t, demo, demotest.SDKRefusedCall, demotest.SDKUnknownEvent, demotest.SDKRefusedEvent)
}

// The page may send a workflow of any shape. Each move leaves the picture that it leaves in
// Python, and fails where Python raises, half-way too.
func TestAnyWorkflowIsEditedAsInPython(t *testing.T) {
	if len(tables.Moves) < 35 || len(tables.Workflows) < 200 {
		t.Fatalf("%d moves on %d workflows: too few to tell", len(tables.Moves), len(tables.Workflows))
	}
	for _, shape := range tables.Workflows {
		for i, want := range strings.Fields(shape.After) {
			move := tables.Moves[i]
			st := newStudio(parse(t, `{"workflows": [`+shape.Workflow+`]}`))
			st.enter("w")
			var err error
			if move.Event != "" {
				err = hears(t, &st, move.Event, move.Args)
			} else {
				_, err = st.apply(action(t, move.Name, move.Args))
			}
			state := picture(&st, err)
			if got := fmt.Sprintf("%x", sha256.Sum256([]byte(state)))[:8]; got != want {
				t.Fatalf("%s%s %s on %s\nleaves another picture than Python's: %s", move.Name, move.Event, move.Args, shape.Workflow, state)
			}
		}
	}
}

func parse(t *testing.T, text string) any {
	t.Helper()
	v, err := kit.ParseJSON([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// picture is all that a studio holds, as inputs.py writes it.
func picture(st *studio, err error) string {
	return kit.PyRepr(kit.Tuple{err != nil, st.open != nil, st.workflows, st.fields(), screen(st)})
}

// screen is what read_screen says of a studio, and nil where it cannot.
func screen(st *studio) any {
	prose, err := st.prose()
	if err != nil {
		return nil
	}
	return prose
}

// hears puts an event in the picture as the page sends it.
func hears(t *testing.T, st *studio, name string, payload json.RawMessage) error {
	t.Helper()
	data, err := json.Marshal(map[string]any{"event": name, "payload": payload})
	if err != nil {
		t.Fatal(err)
	}
	event, ok := events.Parse(t.Context(), voqalize.RTVIMessage{Type: wire.RTVITypeUIEvent, Data: data})
	if !ok {
		t.Fatalf("the event %s is refused: %s", name, payload)
	}
	_, err = st.happened(event, kit.NewScreenState("read_screen", "admin"))
	return err
}

// action is an action from its name and its fields, all of which are given.
func action(t *testing.T, name string, fields json.RawMessage) move {
	t.Helper()
	made, ok := actions[name]
	if !ok {
		t.Fatalf("no action is called %q", name)
	}
	m, err := made(fields)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

var actions = byName(
	of[OpenList], of[OpenWorkflow], of[CreateWorkflow], of[AddState], of[InsertGateway], of[AddBranch],
	of[SetRoute], of[UpdateState], of[RemoveState], of[AddContextField], of[AddField], of[SetCode],
	of[AddTest], of[RunTests], of[ReviewCoverage], of[ResolveGap], of[RunScenario], of[PublishWorkflow],
	of[SetPanel], of[FocusState], of[ShowCode],
)

func of[M move](fields json.RawMessage) (move, error) {
	var m M
	err := json.Unmarshal(fields, &m)
	return m, err
}

func byName(all ...func(json.RawMessage) (move, error)) map[string]func(json.RawMessage) (move, error) {
	named := map[string]func(json.RawMessage) (move, error){}
	for _, made := range all {
		m, _ := made(json.RawMessage(`{}`))
		named[m.ActionName()] = made
	}
	return named
}
