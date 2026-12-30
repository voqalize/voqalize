package servicing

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
var edges = func() (e struct{ Moves, Boards, Sent, Names []demotest.Case }) {
	demotest.LoadEdges(edgesJSON, &e)
	return e
}()

// desk is a brain that the edges are asked of, all in one turn.
type desk struct {
	*brain
	t     *testing.T
	ctx   context.Context
	s     *voqalize.Session
	tools []voice.Tool
}

// atDesk asks a desk each of the cases in order, and returns what the page was sent meanwhile.
// It takes them over many turns: the SDK sheds actions once 256 wait to be sent.
func atDesk(t *testing.T, cases []demotest.Case, ask func(d desk, c demotest.Case)) (shown []demotest.Command) {
	t.Helper()
	var next []demotest.Case
	c, _ := demotest.AtOnce(t, demo, func(ctx context.Context, b *brain, s *voqalize.Session) []func() {
		d := desk{b, t, ctx, s, b.tools()}
		return []func(){func() {
			for _, c := range next {
				ask(d, c)
			}
		}}
	})
	for next = range slices.Chunk(cases, 30) {
		shown = append(shown, c.Says("Go.").Shown...)
	}
	return shown
}

// has gives the desk a board and an advisor, as at the start of a call.
func (d desk) has(rows string) {
	cases, err := kit.ParseJSON([]byte(rows))
	if err != nil {
		d.t.Fatal(err)
	}
	d.advisor, d.console, d.screen = "Priya", newConsole(cases), kit.NewScreenState("get_advisor_context", "advisor")
}

// does is what the model reads of a tool or of an event, and nil where Python raises.
func (d desk) does(name string, args json.RawMessage) *string {
	for _, tool := range d.tools {
		if tool.Name != name {
			continue
		}
		result, err := tool.Call(d.ctx, d.s, args)
		if text, _ := result.(string); err == nil && !strings.HasPrefix(text, "error: ") {
			return &text
		}
		return nil
	}
	data, err := json.Marshal(map[string]any{"event": name, "payload": args})
	if err != nil {
		d.t.Fatal(err)
	}
	event, ok := events.Parse(d.ctx, voqalize.RTVIMessage{Type: wire.RTVITypeUIEvent, Data: data})
	if !ok {
		d.t.Errorf("the event %s is refused: %s", name, args)
		return nil
	}
	var note *string
	_ = d.advisorDid(event, func(text string) { note = &text })
	return note
}

// Boards with rows of any shape, eight moves on each. After every one the desk has told the
// model, and believes of the board, what Python has.
func TestAnyBoardIsWorkedAsInPython(t *testing.T) {
	if len(edges.Boards) < 200 {
		t.Fatalf("%d boards: too few to tell", len(edges.Boards))
	}
	atDesk(t, edges.Boards, func(d desk, c demotest.Case) {
		var board, after string
		var made []int
		c.Scan(t, &board, &made, &after)
		d.has(board)
		for i, want := range strings.Fields(after) {
			var name string
			var args json.RawMessage
			edges.Moves[made[i]].Scan(t, &name, &args)
			told := d.does(name, args)
			state := kit.PyRepr(kit.Tuple{told, d.console.cases, d.console.prose(), d.screen.Stale() != ""})
			if got := fmt.Sprintf("%x", sha256.Sum256([]byte(state)))[:8]; got != want {
				t.Errorf("move %d, %s %s, on %s\nleaves another desk than Python's: %s", i, name, args, board, state)
				break
			}
		}
	})
}

// Amounts, numbers written as text, what is no number or no text, and references,
// departments and values in every spelling: what the page is sent, and what the model reads.
func TestArgumentsArriveAsInPython(t *testing.T) {
	if len(edges.Sent) < 300 {
		t.Fatalf("%d calls: too few to tell", len(edges.Sent))
	}
	var want []demotest.Case
	shown := atDesk(t, edges.Sent, func(d desk, c demotest.Case) {
		var name string
		var args, payload json.RawMessage
		var result *string
		c.Scan(t, &name, &args, &result, &payload)
		d.has("[]")
		if got := d.does(name, args); kit.PyRepr(got) != kit.PyRepr(result) {
			t.Errorf("%s %s returns %s, want %s", name, args, kit.PyRepr(got), kit.PyRepr(result))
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

// The advisor's name is who their notes are by, and may be any JSON.
func TestTheAdvisorIsNamedAsInPython(t *testing.T) {
	var made *brain
	for _, c := range edges.Names {
		var name json.RawMessage
		var want string
		c.Scan(t, &name, &want)
		d := demotest.Inside(demo, func(b *brain) voqalize.Brain { made = b; return b })
		d.Init = map[string]any{"advisor": map[string]any{"name": name}}
		d.Dial(t)
		if made.advisor != want {
			t.Errorf("the advisor called %s is %q, want %q", name, made.advisor, want)
		}
	}
}
