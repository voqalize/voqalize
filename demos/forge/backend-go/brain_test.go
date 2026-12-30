package forge

import (
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
	"github.com/voqalize/voqalize/go/brainkit/scripted"
)

var demo = demotest.Demo{Brain: Brain, Model: scripted.NewGemini, Init: json.RawMessage(twoWorkflows)}

// twoWorkflows is what the page begins a call with: two short workflows.
const twoWorkflows = `{"admin": {"name": "Priya"}, "workflows": [
	{"id": "access", "name": "Access", "category": "ITSM", "status": "published",
	 "the request context": [], "the tests": [], "the open gaps": [], "the blocks": [
		{"id": "s_form", "kind": "form", "label": "Details", "next": "s_done"},
		{"id": "s_done", "kind": "end", "label": "Done"}]},
	{"id": "leaver", "name": "Leaver", "category": "HR", "status": "draft",
	 "the request context": [], "the tests": [], "the open gaps": [], "the blocks": []}]}`

func TestConformance(t *testing.T) { demo.Conformance(t) }

func TestASilentTurnGetsOneLine(t *testing.T) {
	demo.FallbackLine(t, demotest.Calls("run_tests", nil), "The tests are running.")
}

// sends has the page tell the brain of an event, and does not wait for it.
func sends(c *demotest.Call, name string, payload map[string]any) {
	c.Message(wire.RTVITypeUIEvent, map[string]any{"event": name, "payload": payload})
}

func openAccess() scripted.Reply {
	return demotest.Calls("open_workflow", map[string]any{"id": "access"})
}

func addWait(id string) scripted.Reply {
	return demotest.Calls("add_state", map[string]any{"id": id, "kind": "wait", "label": "Wait", "after": "s_form"})
}

// commands are the names of the actions the page was sent.
func commands(got demotest.Turn) (names []string) {
	for _, c := range got.Shown {
		names = append(names, c.Command)
	}
	return names
}

func expectCommands(t *testing.T, got demotest.Turn, want ...string) {
	t.Helper()
	if !slices.Equal(commands(got), want) {
		t.Errorf("the page was sent %q, want %q", commands(got), want)
	}
}

// lastResult is what the last tool call that c's model knows of returned.
func lastResult(t *testing.T, c *demotest.Call) string {
	t.Helper()
	requests := c.Requests()
	results := demotest.Results(requests[len(requests)-1])
	if len(results) == 0 {
		t.Fatal("the model read no result")
	}
	text, ok := results[len(results)-1].(string)
	if !ok {
		t.Fatalf("the last result is %v", results[len(results)-1])
	}
	return text
}

// reads has the model read the screen, and returns what it read. The call's script needs a
// read_screen and a reply for it.
func reads(t *testing.T, c *demotest.Call) string {
	t.Helper()
	c.Says("What is there?")
	return lastResult(t, c)
}

var readsScreen = []scripted.Reply{demotest.Calls("read_screen", nil), demotest.Reply("I see.")}

func expectOnScreen(t *testing.T, prose, text string, want bool) {
	t.Helper()
	if strings.Contains(prose, text) != want {
		t.Errorf("%q is on the screen: %v, want %v, in\n%s", text, !want, want, prose)
	}
}

// Talked over before it calls, a turn changes nothing.
func TestATurnTalkedOverBeforeItsToolChangesNothing(t *testing.T) {
	add := addWait("s_wait")
	add.Chunks, add.Hold = []string{"Adding ", "a wait."}, scripted.NewHold(1)
	c := demo.Dial(t, append([]scripted.Reply{openAccess(), add}, readsScreen...)...)
	c.Says("Open access.")
	c.Begin("Add a wait.")
	c.Hears(add.Chunks[0])
	c.Interrupt("Adding")
	expectCommands(t, c.Settle())
	expectOnScreen(t, reads(t, c), "s_wait", false)
}

// Talked over after it, the block is on the page, and so in what the model reads.
func TestAnEditStandsWhenItsTurnIsTalkedOver(t *testing.T) {
	add := addWait("s_wait")
	add.Text, add.Hold = "Adding a wait.", scripted.NewHoldAfterCalls(1)
	c := demo.Dial(t, append([]scripted.Reply{openAccess(), add}, readsScreen...)...)
	c.Says("Open access.")
	c.Begin("Add a wait.")
	c.Sees("add_state")
	c.Interrupt("Adding")
	c.Settle()
	expectOnScreen(t, reads(t, c), "next: s_wait", true)
}

// told is a brain that says when it has heard a message from the page.
type told struct {
	*brain
	heard chan struct{}
}

func (b told) OnRTVI(ctx context.Context, s *voqalize.Session, msg voqalize.RTVIMessage) error {
	defer func() { b.heard <- struct{}{} }()
	return b.brain.OnRTVI(ctx, s, msg)
}

// The admin clicks while Ada speaks, before she edits: the edit is refused, and made once she
// has read the screen.
func TestAnEditIsRefusedWhenTheScreenMovesDuringItsTurn(t *testing.T) {
	add := addWait("s_wait")
	add.Chunks, add.Hold = []string{"Adding ", "a wait."}, scripted.NewHold(1)
	heard := make(chan struct{}, 1)
	telling := demotest.Inside(demo, func(b *brain) voqalize.Brain { return told{b, heard} })
	c := telling.Dial(t, append(append([]scripted.Reply{openAccess(), add}, readsScreen...), addWait("s_wait"))...)
	c.Says("Open access.")
	c.Begin("Add a wait.")
	c.Hears(add.Chunks[0])
	sends(c, "block_focused", map[string]any{"id": "s_done"})
	<-heard
	close(add.Hold.Release)
	got := c.Settle()
	expectCommands(t, got)
	if !slices.Equal(got.Spoken, []string{"Adding a wait."}) {
		t.Errorf("Ada said %q", got.Spoken)
	}
	prose := reads(t, c)
	expectOnScreen(t, prose, "the block selected: s_done", true)
	expectOnScreen(t, prose, "s_wait", false)
	expectCommands(t, c.Says("Now add it."), "add_state")
}

// What the admin does while the model has yet to get the screen it asked for is not in what
// it gets, and so not read.
func TestAClickAfterTheReadIsNotRead(t *testing.T) {
	read := demotest.HoldLog(t, "forge: read screen")
	heard := make(chan struct{}, 1)
	telling := demotest.Inside(demo, func(b *brain) voqalize.Brain { return told{b, heard} })
	c := telling.Dial(t, openAccess(), demotest.Calls("read_screen", nil), addWait("s_wait"))
	c.Says("Open access.")
	c.Begin("Add a wait.")
	<-read.Reached
	sends(c, "list_opened", nil)
	<-heard
	close(read.Release)
	expectCommands(t, c.Settle())
	if got := demotest.Conversation(c.Requests()[2]); !strings.Contains(got, "went back to the workflow list") {
		t.Errorf("the model is not told of the list before it edits: %s", got)
	}
}

// A redial has a brain of its own, which starts from the page's workflows again, also when the
// socket drops while Ada speaks.
func TestARedialStartsFromThePagesWorkflows(t *testing.T) {
	add := addWait("s_wait")
	add.Chunks, add.Hold = []string{"Adding ", "a wait."}, scripted.NewHold(2)
	c := demo.Dial(t, append([]scripted.Reply{openAccess(), addWait("s_first"), add, openAccess()}, readsScreen...)...)
	c.Says("Open access.")
	c.Says("Add one.")
	c.Begin("Add another.")
	c.Hears("Adding a wait.")
	c.Redial()
	c.Says("Open access again.")
	prose := reads(t, c)
	expectOnScreen(t, prose, "s_first", false)
	expectOnScreen(t, prose, "next: s_done", true)
	expectOnScreen(t, prose, "status: published", true)
}

// Two admins may begin with the same workflows, and each has their own from then on.
func TestCallsShareNoWorkflow(t *testing.T) {
	remove := demotest.Calls("remove_state", map[string]any{"id": "s_form"})
	walk := demotest.Calls("run_scenario", map[string]any{"persona_label": "Contractor"})
	one := demo.Dial(t, append([]scripted.Reply{openAccess(), remove, walk, addWait("")}, readsScreen...)...)
	two := demo.Dial(t, append([]scripted.Reply{openAccess(), addWait("")}, readsScreen...)...)
	one.Says("Open access.")
	two.Says("Open access.")
	one.Says("Remove the form.")
	one.Says("Walk it.")
	sends(one, "workflow_published", map[string]any{"id": "leaver", "version": 9})
	one.Settle()
	two.Says("Add a wait.")
	prose := reads(t, two)
	for text, want := range map[string]bool{
		"id: s_form": true, "id: s_a1": true, "Contractor": false, "the panel: flow": true, "what is deployed: None": true,
	} {
		expectOnScreen(t, prose, text, want)
	}
	if strings.Count(prose, "status: draft") != 3 { // the open one twice, and the other
		t.Errorf("a workflow was published in another call:\n%s", prose)
	}
	if got := one.Says("Add a wait."); len(got.Shown) != 0 {
		t.Errorf("an edit was made on a screen that had moved: %+v", got.Shown)
	}
	expectOnScreen(t, reads(t, one), "id: s_form", false)
}

// oddWorkflows hold the admin's own words, in workflows that Python raises on.
const oddWorkflows = `{"workflows": [
	{"id": "no blocks", "name": "Marigold", "category": "HR", "status": "draft"},
	{"id": "odd blocks", "name": "Marigold", "category": "HR", "status": "draft", "the blocks": "Marigold"},
	{"id": "odd block", "name": "Marigold", "category": "HR", "status": "draft", "the blocks": [{"id": "s"}, "Marigold"]}]}`

// Python raises on a workflow of the wrong shape. The model reads that the call failed, and the
// page is sent nothing. The result is not an error, which the SDK would log with the call's
// arguments.
func TestACallThatFailsSendsNothing(t *testing.T) {
	odd := demo
	odd.Init = json.RawMessage(oddWorkflows)
	name := map[string]any{"id": "Marigold", "kind": "wait", "label": "Marigold", "after": "Marigold"}
	for workflow, fails := range map[string][]scripted.Reply{
		"no blocks": {
			demotest.Calls("add_state", name), demotest.Calls("open_list", nil),
			demotest.Calls("open_workflow", map[string]any{"id": "odd block"}),
			demotest.Calls("create_workflow", map[string]any{"name": "Marigold", "trigger": "Marigold"}),
			demotest.Calls("set_panel", map[string]any{"panel": "code"}),
			demotest.Calls("publish_workflow", nil),
		},
		"odd blocks": {
			demotest.Calls("add_state", name),
			demotest.Calls("remove_state", map[string]any{"id": "Marigold"}),
			demotest.Calls("run_tests", nil),
			demotest.Calls("resolve_gap", map[string]any{"state": "Marigold", "event": "Marigold"}),
			demotest.Calls("add_context_field", map[string]any{"key": "Marigold", "type": "user"}),
		},
		"odd block": {
			demotest.Calls("set_code", map[string]any{"state": "Marigold", "code": "Marigold"}),
			demotest.Calls("add_test", map[string]any{"name": "Marigold", "given_state": "s", "event": "x", "expect_state": "s"}),
		},
	} {
		t.Run(workflow, func(t *testing.T) {
			var log lockedBuffer
			before := slog.Default()
			slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
			t.Cleanup(func() { slog.SetDefault(before) })
			script := []scripted.Reply{demotest.Calls("open_workflow", map[string]any{"id": workflow})}
			for _, call := range fails {
				script = append(script, call, demotest.Reply("Hm."))
			}
			c := odd.Dial(t, script...)
			c.Says("Open it.")
			for i := range fails {
				if got := c.Says("Now this."); len(got.Shown)+len(got.Spoken) != 0 {
					t.Errorf("call %d: a call that failed did something: %+v", i, got)
				}
				c.Says("And?")
				if got := lastResult(t, c); !strings.HasPrefix(got, "error: the workflow ") {
					t.Errorf("call %d: the model reads %q", i, got)
				}
			}
			sends(c, "tests_finished", map[string]any{"tests": []any{map[string]any{"name": "Marigold", "passed": true}}})
			if got := c.Settle(); len(got.Shown)+len(got.Spoken) != 0 {
				t.Errorf("an event that failed did something: %+v", got)
			}
			if strings.Contains(log.String(), "Marigold") {
				t.Errorf("the log holds the admin's words:\n%s", log.String())
			}
		})
	}
}

// A workflow that the list cannot show leaves nothing to read.
func TestAScreenThatCannotBeRead(t *testing.T) {
	odd := demo
	odd.Init = json.RawMessage(`{"workflows": [{"id": "x", "name": "Marigold"}]}`)
	c := odd.Dial(t, readsScreen...)
	if got, want := reads(t, c), "error: "+errOddField.Error(); got != want {
		t.Errorf("the model reads %q, want %q", got, want)
	}
}

// lockedBuffer is a log that several goroutines write.
type lockedBuffer struct {
	mu  sync.Mutex
	all strings.Builder
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.all.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.all.String()
}
