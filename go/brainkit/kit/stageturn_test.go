package kit_test

import (
	"context"
	"slices"
	"testing"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/openai"
	"github.com/voqalize/voqalize-go/stage"
	"github.com/voqalize/voqalize-go/voice"
	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
	"github.com/voqalize/voqalize/go/brainkit/host"
	"github.com/voqalize/voqalize/go/brainkit/kit"
	"github.com/voqalize/voqalize/go/brainkit/scripted"
)

// staged is a brain that moves a screen in the three ways the demos on Stage do: with
// a cue, from a tool, and when the page says something.
type staged struct {
	*openai.OpenAIBrain
	stage  *stage.Stage
	onTurn kit.StageTurn
}

const spec = `{"stage": 1, "id": "toy", "moves": [
	{"id": "toy.show", "class": "look", "verb": "show", "doc": "Ring it.", "args": [{"name": "thing"}]},
	{"id": "toy.set", "class": "reversible", "doc": "Set it."}]}`

func (b *staged) send(s *voqalize.Session, move string, args stage.ToolArgs) error {
	return b.onTurn.With(s, func() error {
		_, err := b.stage.Send(move, args, stage.SendOptions{})
		return err
	})
}

func (b *staged) OnUserMessage(ctx context.Context, s *voqalize.Session, msg voqalize.UserMessage, out voqalize.Speaker) error {
	b.AppendNote(msg.Text)
	return b.Respond(ctx, s, b.onTurn.Speaker(s, b.stage.Cued(out)))
}

func (b *staged) OnRTVI(_ context.Context, s *voqalize.Session, _ voqalize.RTVIMessage) error {
	return b.send(s, "toy.show", stage.ToolArgs{{Name: "thing", Value: "lamp"}})
}

func newStaged(_ context.Context, deps *host.Deps, _ voqalize.Identity) (voqalize.Brain, error) {
	client, err := deps.OpenAI()
	if err != nil {
		return nil, err
	}
	loaded, err := stage.LoadSpec([]byte(spec))
	if err != nil {
		return nil, err
	}
	b := &staged{}
	b.OpenAIBrain = openai.New(&client.Responses, openai.Options{Model: "gpt-5.5", Tools: func() []voice.Tool {
		return []voice.Tool{voice.NewTool("set", "Set it.", func(_ context.Context, s *voqalize.Session, _ struct{}) (string, error) {
			return "set", b.send(s, "toy.set", nil)
		})}
	}})
	b.stage = stage.NewStage(b.onTurn.Dispatch, loaded.MoveSet(), stage.StageOptions{})
	return b, nil
}

// In Python a move carries the turn it was made in, and one from outside a turn none.
func TestStageMovesCarryTheirTurn(t *testing.T) {
	demo := demotest.Demo{Brain: host.Brain{Name: "toy", New: newStaged}, Model: scripted.NewOpenAI}
	cued := scripted.Reply{Chunks: []string{"{show: lamp} Here is the lamp", ", and here."}, Hold: scripted.NewHold(1)}
	c := demo.Dial(t, demotest.Calls("set", nil), cued)
	turns := func(got demotest.Turn) (turns []uint64) {
		for _, shown := range got.Shown {
			turns = append(turns, shown.Turn)
		}
		return turns
	}
	if got := turns(c.Says("Set it.")); !slices.Equal(got, []uint64{2}) {
		t.Errorf("a tool's move is on %v, want turn 2", got)
	}
	// The page speaks while the brain does.
	c.Begin("Show me.")
	<-cued.Hold.Reached
	c.Message(wire.RTVITypeUIEvent, map[string]any{"event": "tap"})
	close(cued.Hold.Release)
	got := turns(c.Settle())
	slices.Sort(got)
	if !slices.Equal(got, []uint64{0, 3}) {
		t.Errorf("the page's move and the cue are on %v, want none and turn 3", got)
	}
}
