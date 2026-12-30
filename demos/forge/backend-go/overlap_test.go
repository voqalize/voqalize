package forge

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
	"github.com/voqalize/voqalize/go/brainkit/kit"
	"github.com/voqalize/voqalize/go/brainkit/scripted"
)

// Turns overlap, and the page speaks beside them. These tests do it all at once, many times,
// since the wrong order is rare.
const (
	rounds     = 200
	manyRounds = 2000 // where a round takes no turn of its own
)

// page has the brain hear of an event, as OnRTVI does.
func page(ctx context.Context, b *brain, s *voqalize.Session, event string) {
	_ = b.OnRTVI(ctx, s, voqalize.RTVIMessage{Type: wire.RTVITypeUIEvent, Data: wire.JSON(event)})
}

// restart gives b the page's workflows anew, with one open that the model has read.
func restart(b *brain, open string) {
	parsed, err := kit.ParseJSON([]byte(twoWorkflows))
	if err != nil {
		panic(err)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.studio = newStudio(parsed)
	b.studio.enter(open)
	b.screen.Read()
}

// The page builds the workflow from the actions in the order they come, and shows the last
// panel it was sent. Ada's picture has the same.
func TestEditsAtOnceReachThePageInThePicturesOrder(t *testing.T) {
	c, b := demotest.AtOnce(t, demo, func(ctx context.Context, b *brain, s *voqalize.Session) (work []func()) {
		restart(b, "access")
		for _, p := range []Panel{FlowPanel, CodePanel, TestsPanel, RuntimePanel} {
			work = append(work,
				func() { _, _ = b.setPanel(ctx, s, SetPanel{Panel: p}) },
				func() { _, _ = b.addState(ctx, s, AddState{Kind: WaitStep, Label: "Wait", After: "s_form"}) },
				func() { _, _ = b.createWorkflow(ctx, s, CreateWorkflow{Name: "New"}) })
		}
		return work
	})
	for range rounds {
		// Where the page would put each step, and which panel it would show.
		steps := map[string][]string{"access": {"s_form", "s_done"}}
		open, panel := "access", "flow"
		for _, shown := range c.Says("Go.").Shown {
			id, _ := shown.Payload["id"].(string)
			switch shown.Command {
			case "set_panel":
				panel = shown.Payload["panel"].(string)
			case "create_workflow":
				open, panel = id, "flow"
				steps[id] = []string{id + "_start", id + "_done"}
			case "add_state":
				steps[open] = append(steps[open], id)
			}
		}
		b.mu.Lock()
		believed := map[string][]string{}
		for _, w := range b.studio.workflows {
			blocks, _ := rows(orElse(w, "the blocks", nil))
			id := kit.PyStr(orElse(w, "id", nil))
			for _, block := range blocks {
				believed[id] = append(believed[id], kit.PyStr(orElse(block, "id", nil)))
			}
		}
		believedPanel := string(b.studio.panel)
		b.mu.Unlock()
		delete(believed, "leaver")
		if panel != believedPanel || fmt.Sprint(steps) != fmt.Sprint(believed) {
			t.Fatalf("the page shows %s and %v,\nand Ada believes %s and %v", panel, steps, believedPanel, believed)
		}
	}
}

// Between the turns that show a panel others look: each has the page say what Ada believes.
func TestThePageShowsThePanelAdaBelieves(t *testing.T) {
	c, _ := demotest.AtOnce(t, demo, func(ctx context.Context, b *brain, s *voqalize.Session) []func() {
		restart(b, "access")
		look := func() {
			b.mu.Lock()
			defer b.mu.Unlock()
			_ = s.Dispatch(FocusState{ID: string(b.studio.panel)})
		}
		work := []func(){demotest.Contend(&b.mu)}
		for _, p := range []Panel{FlowPanel, CodePanel, TestsPanel, RuntimePanel} {
			work = append(work, look, func() { _, _ = b.setPanel(ctx, s, SetPanel{Panel: p}) }, look)
		}
		return work
	})
	for range 20 {
		panel, moved := any(string(FlowPanel)), 0
		for _, shown := range c.Says("Go.").Shown {
			if shown.Command == (SetPanel{}).ActionName() {
				panel = shown.Payload["panel"]
				moved++
			} else if believed := shown.Payload["id"]; believed != panel {
				t.Fatalf("the page shows %v, and Ada believes %v", panel, believed)
			}
		}
		if moved != 4 {
			t.Fatalf("%d panels were shown, want 4", moved)
		}
	}
}

// together runs all of work at once, and returns when it is done.
func together(work ...func()) {
	var all sync.WaitGroup
	start := make(chan struct{})
	for _, do := range work {
		all.Go(func() { <-start; do() })
	}
	close(start)
	all.Wait()
}

// An edit is made on the workflow the model has read, or not at all: never on the one the admin
// opened in between.
func TestNoEditIsMadeOnAWorkflowTheModelHasNotRead(t *testing.T) {
	made := 0
	c, _ := demotest.AtOnce(t, demo, func(ctx context.Context, b *brain, s *voqalize.Session) []func() {
		edit := func() {
			_, _ = b.addTest(ctx, s, AddTest{Name: "T", GivenState: "s_form", Event: "submit", ExpectState: "s_done"})
		}
		opens := func() { page(ctx, b, s, `{"event": "workflow_opened", "payload": {"id": "leaver"}}`) }
		tests := func(id string) int {
			list, _ := orElse(b.studio.workflow(id), "the tests", nil).([]any)
			return len(list)
		}
		return []func(){func() {
			for range manyRounds {
				restart(b, "access")
				together(edit, edit, opens, edit, edit, opens, edit, edit) // fewer rarely cross
				if n := tests("leaver"); n != 0 {
					t.Errorf("%d edits were made on a workflow that the model had not read", n)
					return
				}
				made += tests("access")
			}
		}}
	})
	if shown := len(c.Says("Go.").Shown); shown != made {
		t.Errorf("the page was sent %d edits, and %d were made", shown, made)
	}
	if made == 0 || made == 6*manyRounds {
		t.Errorf("%d edits of %d were made: too few or too many to tell", made, 6*manyRounds)
	}
}

// When the screen counts as read, the model has what is on it now.
func TestAReadIsOfTheScreenAsItIs(t *testing.T) {
	fresh := 0
	c, _ := demotest.AtOnce(t, demo, func(ctx context.Context, b *brain, s *voqalize.Session) []func() {
		var prose string
		// Others that want the lock make it likelier that it changes hands half-way.
		crowd := func() {
			for range 20 {
				b.mu.Lock()
				b.mu.Unlock() //nolint:staticcheck // held for nothing, on purpose
			}
		}
		read := func() { prose, _ = b.readScreen(ctx, s, struct{}{}) }
		opens := func() { page(ctx, b, s, `{"event": "panel_opened", "payload": {"panel": "code"}}`) }
		return []func(){func() {
			for range manyRounds {
				restart(b, "access")
				together(opens, read, crowd, crowd, crowd, crowd)
				if b.screen.Stale() != "" {
					continue
				}
				fresh++
				if !strings.Contains(prose, "the panel: code") {
					t.Errorf("the screen counts as read, with code open, and the model read\n%s", prose)
					return
				}
			}
		}}
	})
	c.Says("Go.")
	if fresh == 0 || fresh == manyRounds {
		t.Errorf("the read came last %d times of %d: too few or too many to tell", fresh, manyRounds)
	}
}

// What the screen shows and what the model reads of it change in one step.
func TestTheNoteIsAddedUnderTheLock(t *testing.T) {
	b := &brain{studio: newStudio(nil), screen: kit.NewScreenState("read_screen", "admin")}
	noted := ""
	err := b.happened(PanelOpened{Panel: CodePanel}, func(note string) {
		noted = note
		if b.mu.TryLock() {
			b.mu.Unlock()
			t.Error("the context is added to without the lock")
		}
	})
	if err != nil || !strings.Contains(noted, "switched to the code panel") || b.studio.panel != CodePanel {
		t.Errorf("noted %q with %s open (%v)", noted, b.studio.panel, err)
	}
}

// busy is a brain whose turn hears all of events at once, and then asks the model.
type busy struct {
	*brain
	events []string
}

func (b busy) OnUserMessage(ctx context.Context, s *voqalize.Session, _ voqalize.UserMessage, out voqalize.Speaker) error {
	var work []func()
	for _, event := range b.events {
		work = append(work, func() { page(ctx, b.brain, s, event) })
	}
	together(work...)
	return b.Respond(ctx, s, out)
}

// What the model is told last is what the screen shows: the note goes into the context in the
// step that changes the picture.
func TestTheLastNoteIsOfTheLastChange(t *testing.T) {
	var b *brain
	var switches []string
	for _, p := range []Panel{FlowPanel, CodePanel, TestsPanel, RuntimePanel} {
		switches = append(switches, fmt.Sprintf(`{"event": "panel_opened", "payload": {"panel": %q}}`, p))
	}
	busier := demotest.Inside(demo, func(made *brain) voqalize.Brain {
		b = made
		return busy{made, slices.Repeat(switches, 3)}
	})
	const calls, turns = 5, 10 // a long call is slow
	for range calls {
		c := busier.Dial(t, slices.Repeat([]scripted.Reply{demotest.Reply("I see.")}, turns)...)
		for i := range turns {
			c.Says("Go.")
			notes := demotest.Read(c.Requests()[i])
			if len(notes) != 3*len(switches) {
				t.Fatalf("the model reads %d notes: %q", len(notes), notes)
			}
			want := fmt.Sprintf("switched to the %s panel", b.studio.panel)
			if last := notes[len(notes)-1]; !strings.Contains(last, want) {
				t.Fatalf("the screen shows %s, and the last the model reads is %q", b.studio.panel, last)
			}
		}
	}
}

// answering is a brain that says when it is done with a turn.
type answering struct {
	*brain
	done chan struct{}
}

func (a answering) OnUserMessage(ctx context.Context, s *voqalize.Session, msg voqalize.UserMessage, out voqalize.Speaker) error {
	defer func() { a.done <- struct{}{} }()
	return a.brain.OnUserMessage(ctx, s, msg, out)
}

// A turn cut while its tool reads the screen never gives it to the model. So the next turn's
// edit is refused, as one on a screen that the model has not read.
func TestAReadThatWasCutIsNoRead(t *testing.T) {
	h := demotest.HoldLog(t, "forge: read screen")
	done := make(chan struct{}, 2)
	c := demotest.Inside(demo, func(b *brain) voqalize.Brain { return answering{b, done} }).Dial(t,
		demotest.Calls("read_screen", nil),
		demotest.Calls("set_route", map[string]any{"state": "s_form", "next": "s_done"}))
	c.Message(wire.RTVITypeUIEvent, map[string]any{"event": "workflow_opened", "payload": map[string]any{"id": "access"}})
	c.Settle()
	c.Begin("What is open?")
	<-h.Reached
	c.Interrupt("")
	c.Begin("Rewire it.")
	<-done
	close(h.Release)
	if shown := c.Settle().Shown; len(shown) != 0 {
		t.Errorf("the route was set, on a screen that the model never got: %+v", shown)
	}
}
