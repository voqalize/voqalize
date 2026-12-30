package forge

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/voice"
	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
	"github.com/voqalize/voqalize/go/brainkit/kit"
)

//go:embed testdata/edges.json
var edgesJSON []byte

// edges are what Python answers where its answer changes: edges() in testdata/inputs.py.
var edges = func() (e struct{ Shapes, Moves, Walks, Arguments []demotest.Case }) {
	demotest.LoadEdges(edgesJSON, &e)
	return e
}()

// ada is a brain that the edges are asked of.
type ada struct {
	*brain
	t     *testing.T
	ctx   context.Context
	s     *voqalize.Session
	tools []voice.Tool
}

// inTurns asks ada each of the cases in order, and returns what the page was sent meanwhile.
// It takes her over many turns: the SDK sheds actions once 256 wait to be sent.
func inTurns(t *testing.T, cases []demotest.Case, ask func(a ada, c demotest.Case)) (shown []demotest.Command) {
	t.Helper()
	var next []demotest.Case
	c, _ := demotest.AtOnce(t, demo, func(ctx context.Context, b *brain, s *voqalize.Session) []func() {
		a := ada{b, t, ctx, s, b.tools()}
		return []func(){func() {
			for _, c := range next {
				ask(a, c)
			}
		}}
	})
	for next = range slices.Chunk(cases, 20) {
		shown = append(shown, c.Says("Go.").Shown...)
	}
	return shown
}

// has begins a call anew, with one workflow, which is open and read.
func (a ada) has(workflow string) {
	a.studio = newStudio(parse(a.t, `{"workflows": [`+workflow+`]}`))
	a.studio.enter("w")
	a.screen = kit.NewScreenState("read_screen", "admin")
}

// does is what the model reads of a tool or of an event, and nil where Python raises and for
// an event that is not taken.
func (a ada) does(name string, args json.RawMessage) *string {
	for _, tool := range a.tools {
		if tool.Name != name {
			continue
		}
		result, err := tool.Call(a.ctx, a.s, args)
		if text, _ := result.(string); err == nil && !strings.HasPrefix(text, "error: ") {
			return &text
		}
		return nil
	}
	data, err := json.Marshal(map[string]any{"event": name, "payload": args})
	if err != nil {
		a.t.Fatal(err)
	}
	var told *string
	if event, ok := events.Parse(a.ctx, voqalize.RTVIMessage{Type: wire.RTVITypeUIEvent, Data: data}); ok {
		_ = a.happened(event, func(note string) { told = &note })
	}
	return told
}

// digest is the studio after a move that told the model this, as inputs.py has it.
func (a ada) digest(told *string) (digest, state string) {
	st := &a.studio
	state = kit.PyRepr(kit.Tuple{told, a.screen.Stale() != "", st.open != nil, st.workflows, st.fields(), screen(st)})
	return fmt.Sprintf("%x", sha256.Sum256([]byte(state)))[:8], state
}

// Ten moves in turn on a workflow. After every one Ada has told the model, and believes of the
// studio, what Python has: where a move leaves the next one something to trip over, too.
func TestManyMovesAreMadeAsInPython(t *testing.T) {
	if len(edges.Walks) < 150 {
		t.Fatalf("%d walks: too few to tell", len(edges.Walks))
	}
	inTurns(t, edges.Walks, func(a ada, c demotest.Case) {
		var shape int
		var workflow, after string
		var made []int
		c.Scan(t, &shape, &made, &after)
		edges.Shapes[shape].Scan(t, &workflow)
		a.has(workflow)
		for i, want := range strings.Fields(after) {
			var name string
			var args json.RawMessage
			edges.Moves[made[i]].Scan(t, &name, &args)
			told := a.does(name, args)
			if got, state := a.digest(told); got != want {
				t.Errorf("move %d, %s %s, on %s\nleaves another studio than Python's: %s", i, name, args, workflow, state)
				return
			}
		}
	})
}

// Whole numbers in every spelling, what is no text, no list or no choice, and texts: what the
// page is sent, what the model reads, and what Ada believes.
func TestArgumentsArriveAsInPython(t *testing.T) {
	if len(edges.Arguments) < 300 {
		t.Fatalf("%d calls: too few to tell", len(edges.Arguments))
	}
	var want []demotest.Case
	var workflow string
	edges.Shapes[0].Scan(t, &workflow)
	shown := inTurns(t, edges.Arguments, func(a ada, c demotest.Case) {
		var name, after string
		var args, payload json.RawMessage
		var told *string
		c.Scan(t, &name, &args, &told, &payload, &after)
		a.has(workflow)
		got := a.does(name, args)
		if kit.PyRepr(got) != kit.PyRepr(told) {
			t.Errorf("%s %s tells the model %s, want %s", name, args, kit.PyRepr(got), kit.PyRepr(told))
		} else if digest, state := a.digest(got); digest != after {
			t.Errorf("%s %s\nleaves another studio than Python's: %s", name, args, state)
		}
		if string(payload) != "null" {
			want = append(want, c)
		}
	})
	if len(shown) != len(want) {
		t.Fatalf("the page was sent %d actions, want %d", len(shown), len(want))
	}
	for i, c := range want {
		var payload map[string]any
		if err := json.Unmarshal(c[3], &payload); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(shown[i].Payload, payload) {
			t.Errorf("%s %s sends %v, want %v", c[0], c[1], shown[i].Payload, payload)
		}
	}
}
