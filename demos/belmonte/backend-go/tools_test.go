package belmonte

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/stage"
	"github.com/voqalize/voqalize-go/voice"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
	"github.com/voqalize/voqalize/go/brainkit/host"
	"github.com/voqalize/voqalize/go/brainkit/kit"

	"github.com/voqalize/voqalize/demos/belmonte/backend-go/hotel"
	"github.com/voqalize/voqalize/demos/belmonte/backend-go/internal/phrases"
	"github.com/voqalize/voqalize/demos/belmonte/backend-go/scene"
)

// toolOf is one of the brain's tools, as the model calls it.
func toolOf(t *testing.T, c *call, name string) func(context.Context, *voqalize.Session, json.RawMessage) (any, error) {
	t.Helper()
	tools := c.tools()
	i := slices.IndexFunc(tools, func(tool voice.Tool) bool { return tool.Name == name })
	if i < 0 {
		t.Fatalf("no tool %s", name)
	}
	return tools[i].Fn
}

// done is what a tool did: a row of the table calls.
type done struct {
	Result string
	Moves  []stage.StageMove
	Must   string
	Next   string
	Cover  []string
	Stay   string
}

// Whole calls with random arguments: what each tool returned, the moves it made, the lines
// of the brain's own and the note on the stay after it.
func TestToolsAnswerAsPythonsDo(t *testing.T) { playCalls(t, "calls", 100) }

// The same at the hours when a menu, the alcohol and the pool bar begin and end. The demo's
// days have none of them.
func TestToolsAnswerAsPythonsDoAtNight(t *testing.T) { playCalls(t, "night", 57) }

func playCalls(t *testing.T, table string, atLeast int) {
	deps := host.NewDeps(host.Config{OpenAIAPIKey: "test"})
	failed := 0
	for _, row := range phrases.Rows(t, "testdata/phrases.json", table, atLeast) {
		made, err := newBrain(t.Context(), deps, voqalize.Identity{})
		if err != nil {
			t.Fatal(err)
		}
		c := made.(*brain).call
		tools := map[string]voice.Tool{}
		for _, tool := range c.tools() {
			tools[tool.Name] = tool
		}
		init, err := kit.ParseJSON(row[0])
		if err != nil {
			t.Fatal(err)
		}
		sent, _ := asFields(init)
		c.stay = stayFrom(sent)
		if now := sent.text("now"); now != "" {
			another := *c.stay.scenario // the hotel's own is shared
			another.Now = *timeOf(now)
			c.stay.scenario = &another
		}
		for _, step := range phrases.Read[[]phrases.Row](t, row[1]) {
			name := phrases.Read[string](t, step[0])
			lines := phrases.Read[phrases.Row](t, step[4])
			want := done{
				Result: phrases.Read[string](t, step[2]),
				Must:   phrases.Read[string](t, lines[0]),
				Next:   phrases.Read[string](t, lines[1]),
				Cover:  phrases.Read[[]string](t, lines[2]),
				Stay:   phrases.Read[string](t, step[5]),
			}
			for _, m := range phrases.Read[[]phrases.Row](t, step[3]) {
				want.Moves = append(want.Moves, stage.StageMove{Move: phrases.Read[string](t, m[0]), Args: phrases.Read[stage.ToolArgs](t, m[1])})
			}

			var got done
			// A Stage for each tool, so that no move waits for the one before.
			c.stage = stage.NewStage(func(a voqalize.Action) error {
				m := a.(stage.StageMove)
				got.Moves = append(got.Moves, stage.StageMove{Move: m.Move, Args: m.Args})
				return nil
			}, scene.Moves, stage.StageOptions{Clock: func() time.Time { return time.Time{} }})
			own := &turn{}
			result, err := tools[name].Fn(context.WithValue(t.Context(), turnKey{}, own), nil, step[1])
			if err != nil {
				t.Fatalf("%s(%s): %v", name, step[1], err)
			}
			got.Result, got.Must, got.Next, got.Cover, got.Stay = result.(string), own.must, own.next, own.cover, c.stay.String()
			if len(want.Cover) == 0 {
				want.Cover = nil
			}
			if g, w := text(t, got), text(t, want); g != w {
				demotest.Diff(t, name+"("+string(step[1])+")", g, w)
				if failed++; failed == 10 {
					t.Fatal("and maybe more")
				}
				break // what follows builds on this stay
			}
		}
	}
}

func text(t *testing.T, d done) string {
	t.Helper()
	b, err := json.MarshalIndent(d, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Two dishes are on two menus. The guest gets the one that is served, also at night, which
// neither scenario is.
func TestADishOnTwoMenus(t *testing.T) {
	for at, want := range map[hotel.Time]string{14 * 60: "all_day", 23 * 60: "late_night"} {
		if i := itemOf(hotel.MenuOf(hotel.Dining), "Belmonte burger", at); i.Section.ID != want {
			t.Errorf("at %s it is of %s, want %s", at, i.Section.ID, want)
		}
	}
}
