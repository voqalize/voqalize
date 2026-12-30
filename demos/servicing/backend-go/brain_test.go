package servicing

import (
	"context"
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

var demo = demotest.Demo{Brain: Brain, Model: scripted.NewGemini}

func TestConformance(t *testing.T) { demo.Conformance(t) }

func TestASilentTurnGetsOneLine(t *testing.T) {
	demo.FallbackLine(t, demotest.Calls("open_board", nil), "Here's the board.")
}

const cho = "MS-1042"

// board is demo with a call that starts with one case, Cho's, which has these fields too.
func board(fields map[string]any) demotest.Demo {
	row := map[string]any{"ref": cho, "stage": "new"}
	for key, v := range fields {
		row[key] = v
	}
	d := demo
	d.Init = map[string]any{"advisor": map[string]any{"name": "Priya"}, "cases": []any{row}}
	return d
}

var read = []scripted.Reply{demotest.Calls("get_advisor_context", nil), demotest.Reply("I see.")}

func moveTo(stage Stage) scripted.Reply {
	return demotest.Calls("move_case", map[string]any{"ref": cho, "stage": stage})
}

// does has the page say what the advisor did, and does not wait for the brain.
func does(c *demotest.Call, event string, payload map[string]any) {
	c.Message(wire.RTVITypeUIEvent, map[string]any{"event": event, "payload": payload})
}

// listening is a brain that says when it has heard the page: during a turn a test has no
// other way to know.
type listening struct {
	*brain
	heard chan struct{}
}

func (l listening) OnRTVI(ctx context.Context, s *voqalize.Session, msg voqalize.RTVIMessage) error {
	defer func() { l.heard <- struct{}{} }()
	return l.brain.OnRTVI(ctx, s, msg)
}

// consoles are what get_advisor_context gave the model over the whole call, the newest last.
func consoles(c *demotest.Call) (all []string) {
	requests := c.Requests()
	for _, r := range demotest.Results(requests[len(requests)-1]) {
		if text, ok := r.(string); ok && strings.HasPrefix(text, "The advisor is on") {
			all = append(all, text)
		}
	}
	return all
}

// A case that the page sent in another shape is left as it is. The page is told nothing, and
// the model is told so in a result: an error would be logged with the words of the note.
func TestACaseInAnotherShapeIsLeftAlone(t *testing.T) {
	for name, c := range map[string]struct {
		fields map[string]any
		call   scripted.Reply
	}{
		"notes": {map[string]any{"notes": nil}, demotest.Calls("add_comment", map[string]any{"ref": cho, "text": "Call back."})},
		"drafts": {map[string]any{"pending_approvals": "none"}, demotest.Calls("draft_approval",
			map[string]any{"ref": cho, "approval": map[string]any{"title": "Letter", "summary": "x"}})},
		"packet": {map[string]any{"packet": map[string]any{"fields set": 3}}, demotest.Calls("update_packet_field",
			map[string]any{"ref": cho, "section": "s", "field": "f", "value": "v"})},
	} {
		t.Run(name, func(t *testing.T) {
			call := board(c.fields).Dial(t, c.call, demotest.Reply("Sorry."))
			if got := call.Says("Do it."); len(got.Shown)+len(got.Spoken) != 0 {
				t.Errorf("the turn was %+v", got)
			}
			call.Says("And?")
			if got := demotest.Results(call.Requests()[1]); len(got) != 1 || got[0] != "error: "+errNotRow.Error() {
				t.Errorf("the model is told %v", got)
			}
		})
	}
}

// Nor is the model told of something the advisor did that the picture cannot hold.
func TestAGestureOnACaseInAnotherShapeIsDropped(t *testing.T) {
	c := board(map[string]any{"notes": "none", "pending_approvals": 3}).Dial(t, moveTo(Done))
	does(c, "note_added", map[string]any{"ref": cho, "text": "x", "dept": "legal"})
	does(c, "approval_decided", map[string]any{"ref": cho, "approval_id": "a1", "decision": "approved"})
	c.Settle()
	if got := c.Says("Done with it."); len(got.Shown) != 1 {
		t.Errorf("the card was not moved: %+v", got)
	}
	if got := demotest.Read(c.Requests()[0]); !slices.Equal(got, []string{"Done with it."}) {
		t.Errorf("the model reads %q", got)
	}
}

// The advisor routes a case by hand while Emily talks. She goes on, and what she aims at the
// console after that is refused until she has read it.
func TestAGestureDuringATurn(t *testing.T) {
	ask := moveTo(Done)
	ask.Chunks, ask.Hold = []string{"Closing ", "Cho's case."}, scripted.NewHold(1)
	heard := make(chan struct{}, 1)
	d := demotest.Inside(board(nil), func(b *brain) voqalize.Brain { return listening{b, heard} })
	c := d.Dial(t, ask, read[0], moveTo(Done), demotest.Reply("Closed."))
	c.Begin("Close it.")
	c.Hears(ask.Chunks[0])
	does(c, "case_routed", map[string]any{"ref": cho, "to": "Legal"})
	<-heard
	close(ask.Hold.Release)
	if got := c.Settle(); !slices.Equal(got.Spoken, []string{"Closing Cho's case."}) || len(got.Shown) != 0 {
		t.Errorf("the turn was %+v", got)
	}
	if got := c.Says("Is it closed?"); len(got.Shown) != 1 || got.Shown[0].Command != "move_case" {
		t.Errorf("after the console was read: %+v", got)
	}
	c.Says("Thanks.")
	if got := demotest.Conversation(c.Requests()[1]); strings.Count(got, "routed MS-1042 to another queue himself") != 1 {
		t.Errorf("the model reads %q", got)
	}
	if got := consoles(c); len(got) != 1 || !strings.Contains(got[0], "assignee: Legal") || !strings.Contains(got[0], "stage: with_dept") {
		t.Errorf("the console is read as %q", got)
	}
}

// The advisor talks over a turn whose tool has run. The console shows the note, so the brain
// has it too.
func TestANoteOutlivesABargeIn(t *testing.T) {
	note := demotest.Calls("add_comment", map[string]any{"ref": cho, "text": "Call back on Friday."})
	note.Text, note.Hold = "Noted for Friday.", scripted.NewHoldAfterCalls(1)
	c := board(nil).Dial(t, note, read[0], read[1])
	c.Begin("Note a call back.")
	c.Sees("add_comment")
	c.Interrupt("Noted")
	c.Settle()
	c.Says("What did you write?")
	if got := consoles(c); len(got) != 1 || !strings.Contains(got[0], "text: Call back on Friday.") {
		t.Errorf("the console is read as %q", got)
	}
}

// A dropped socket begins the call again: a new brain, with the board the page sent.
func TestARedialBeginsWithThePagesBoard(t *testing.T) {
	c := board(nil).Dial(t, moveTo(Done), read[0], read[1])
	c.Says("Close it.")
	c.Redial()
	c.Says("Where is it?")
	if got := consoles(c); len(got) != 1 || !strings.Contains(got[0], "stage: new") {
		t.Errorf("the console is read as %q", got)
	}
}

// The board, and what the advisor did to it, is that call's own.
func TestTheBoardIsTheCallsOwn(t *testing.T) {
	d := board(nil)
	one, two := d.Dial(t, moveTo(Done)), d.Dial(t, read[0], read[1], moveTo(InProgress))
	one.Says("Close it.")
	does(one, "case_opened", map[string]any{"ref": cho})
	one.Settle()
	two.Says("Where are we?")
	if got := consoles(two); len(got) != 1 || !strings.Contains(got[0], "stage: new") || !strings.Contains(got[0], "the open case: None") {
		t.Errorf("the second call reads %q", got)
	}
	does(one, "board_opened", map[string]any{})
	one.Settle()
	if got := two.Says("Start it."); len(got.Shown) != 1 {
		t.Errorf("the first advisor's click holds up the second's desk: %+v", got)
	}
}

// Turns that overlap may move the console at once. It stays as it was moved last, and the
// brain has to take it for that. Between the turns others look: each has the page say what the
// brain believes.
func TestMovesAtOnceLeaveOneConsole(t *testing.T) {
	const believed = "believed"
	c, _ := demotest.AtOnce(t, board(nil), func(ctx context.Context, b *brain, s *voqalize.Session) []func() {
		look := func() {
			b.mu.Lock()
			defer b.mu.Unlock()
			stage, _ := b.console.find(cho).Get("stage")
			_ = s.Dispatch(MoveCase{Ref: believed, Stage: Stage(stage.(string))})
		}
		work := []func(){demotest.Contend(&b.mu)}
		for _, stage := range Stage("").JSONSchemaEnum() {
			work = append(work, look, func() { _, _ = b.moveCase(ctx, s, MoveCase{cho, stage.(Stage)}) }, look)
		}
		return work
	})
	var last any = "new"
	moved := 0
	for range 20 {
		for _, action := range c.Says("Go.").Shown {
			stage := action.Payload["stage"]
			if action.Payload["ref"] != believed {
				moved++
			} else if stage != last {
				t.Fatalf("the console shows %v, and the brain believes %v", last, stage)
			}
			last = stage
		}
	}
	if want := 20 * len(Stage("").JSONSchemaEnum()); moved != want {
		t.Errorf("%d moves, want %d", moved, want)
	}
}

// together runs all of work at once, with others that want b's lock: it is likelier then to
// change hands half-way.
func together(b *brain, work ...func()) {
	for range 4 {
		work = append(work, func() {
			for range 20 {
				b.mu.Lock()
				b.mu.Unlock() //nolint:staticcheck // held for nothing, on purpose
			}
		})
	}
	var all sync.WaitGroup
	start := make(chan struct{})
	for _, do := range work {
		all.Go(func() { <-start; do() })
	}
	close(start)
	all.Wait()
}

// When the console counts as read, the model has what is on it now, and what it aims there is
// refused once the advisor has moved it. The advisor submits a packet, which leaves the case
// with the department, while the model reads and moves the card.
func TestAGestureBesideAReadAndAMove(t *testing.T) {
	const rounds = 2000 // the wrong order is rare
	fresh := 0
	c, _ := demotest.AtOnce(t, demo, func(ctx context.Context, b *brain, s *voqalize.Session) []func() {
		submits := func() {
			_ = b.OnRTVI(ctx, s, voqalize.RTVIMessage{Type: wire.RTVITypeUIEvent, Data: wire.JSON(`{"event": "packet_submitted", "payload": {"ref": "MS-1042"}}`)})
		}
		again := func() {
			b.mu.Lock()
			defer b.mu.Unlock()
			b.console = newConsole([]any{&kit.Dict{{"ref", cho}, {"stage", "new"}}})
			b.screen.Read()
		}
		moves := func() { _, _ = b.moveCase(ctx, s, MoveCase{cho, Done}) }
		var prose string
		read := func() { prose, _ = b.getAdvisorContext(ctx, s, struct{}{}) }
		return []func(){func() {
			for range rounds {
				again()
				together(b, moves, submits, moves)
				if stage, _ := b.console.find(cho).Get("stage"); stage != string(WithDept) {
					t.Errorf("the card went to %v on a console that the model had not read", stage)
					return
				}
				again()
				together(b, submits, read)
				if b.screen.Stale() != "" {
					continue
				}
				fresh++
				if !strings.Contains(prose, "stage: with_dept") {
					t.Errorf("the console counts as read, with the packet submitted, and the model read\n%s", prose)
					return
				}
			}
		}}
	})
	c.Says("Go.")
	if fresh == 0 || fresh == rounds {
		t.Errorf("the read came last %d times of %d: too few or too many to tell", fresh, rounds)
	}
}

// What the advisor did and what the model reads of it change together.
func TestAGestureIsOneStep(t *testing.T) {
	b := &brain{console: newConsole(nil), screen: kit.NewScreenState("get_advisor_context", "advisor")}
	noted := ""
	err := b.advisorDid(TabOpened{Payments}, func(note string) {
		if b.mu.TryLock() {
			b.mu.Unlock()
			t.Error("the context is added to without the lock")
		}
		if b.console.tab != "payments" || b.screen.Stale() == "" {
			t.Error("the model is told before the picture has changed")
		}
		noted = note
	})
	if want := "The advisor switched to the payments tab. Call get_advisor_context() before you act on anything on screen."; err != nil || noted != want {
		t.Errorf("the model is told %q (%v)", noted, err)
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

// A turn cut while its tool reads the console never gives it to the model. So the next turn's
// move is refused, as one on a console that the model has not read.
func TestAReadThatWasCutIsNoRead(t *testing.T) {
	h := demotest.HoldLog(t, "servicing: read the console")
	done := make(chan struct{}, 2)
	c := demotest.Inside(board(nil), func(b *brain) voqalize.Brain { return answering{b, done} }).Dial(t, read[0], moveTo(Done))
	does(c, "case_routed", map[string]any{"ref": cho, "to": "Legal"})
	c.Settle()
	c.Begin("Where is it?")
	<-h.Reached
	c.Interrupt("")
	c.Begin("Close it.")
	<-done
	close(h.Release)
	if shown := c.Settle().Shown; len(shown) != 0 {
		t.Errorf("the card moved, on a console that the model never got: %+v", shown)
	}
}
