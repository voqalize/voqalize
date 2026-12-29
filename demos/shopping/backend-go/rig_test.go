package shopping

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/host"
	"github.com/voqalize/voqalize/go/brainkit/scripted"
)

// One call of the real brain: the SDK's session on one side, over a channel in
// memory, and Google's own client on the other, over HTTP to a scripted model. This
// side is Voqalize. Nothing waits for time to pass: a turn is over when the brain's
// hook has returned.

// failsafe turns a hang into a failure. Nothing waits for it to pass.
const failsafe = 30 * time.Second

type rig struct {
	t      *testing.T
	ctx    context.Context
	model  *scripted.Server
	toUs   chan wire.Frame
	toThem chan []byte
	turn   uint64
	// opening is everything sent up to the end of the greeting.
	opening turn
}

// turn is what one user turn did.
type turn struct {
	spoken     []string // a string for each unit of speech
	shown      []command
	configured []wire.Config
}

type command struct {
	Command string         `json:"command"`
	Payload map[string]any `json:"payload"`
}

func reply(text string) scripted.Reply { return scripted.Reply{Text: text} }

func calls(tool string, args map[string]any) scripted.Reply {
	return scripted.Reply{Calls: []scripted.Call{{Name: tool, Args: args}}}
}

// dial starts a call whose model answers with replies, one for each request, and
// plays its greeting. When the test ends it hangs up, and fails if the brain made one
// request more or fewer.
func dial(t *testing.T, replies ...scripted.Reply) *rig {
	t.Helper()
	t.Setenv("BRAINKIT_DETERMINISTIC", "1")
	ctx, cancel := context.WithTimeout(t.Context(), failsafe)
	r := &rig{t: t, ctx: ctx, model: scripted.NewGemini(replies), toUs: make(chan wire.Frame), toThem: make(chan []byte), turn: 1}
	deps := host.NewDeps(host.Config{GeminiAPIKey: "test", GeminiBaseURL: r.model.URL()})
	ended := make(chan error, 1)
	go func() {
		ended <- voqalize.RunSession(ctx, r, func(ctx context.Context, id voqalize.Identity) (voqalize.Brain, error) {
			b, err := newBrain(ctx, deps, id)
			if err != nil {
				return nil, err
			}
			return watched{b.(*brain)}, nil
		}, voqalize.RunOptions{SessionID: "s1", AllowUnverified: true})
	}()
	t.Cleanup(func() {
		cancel()
		if err := <-ended; err != nil && !errors.Is(err, context.Canceled) {
			t.Errorf("the session ended with %v", err)
		}
		if err := r.model.Err(); err != nil {
			t.Error(err)
		}
		r.model.Close()
	})
	r.send(&wire.SessionStartFrame{SessionID: "s1", TurnID: 1, WireVersion: wire.WireVersion,
		Capabilities: []wire.Capability{wire.CapabilityStringConfig}})
	r.opening = r.until(func(f wire.Frame) bool { _, ok := f.(*wire.SpeechEndFrame); return ok })
	return r
}

// says plays one user turn.
func (r *rig) says(text string) turn {
	r.t.Helper()
	r.turn++
	r.send(&wire.UserMessageFrame{TurnID: r.turn, Text: text})
	return r.until(func(f wire.Frame) bool {
		c, ok := shown(f)
		return ok && c.Command == turnOver{}.ActionName()
	})
}

func (r *rig) requests() []scripted.Request { return r.model.Requests() }

// until collects what the brain sends up to the frame that last names, and answers
// its requests as Voqalize does.
func (r *rig) until(last func(wire.Frame) bool) (got turn) {
	r.t.Helper()
	for {
		var f wire.Frame
		select {
		case f = <-r.toUs:
		case <-r.ctx.Done():
			r.t.Fatalf("the turn did not end; so far %+v", got)
		}
		done := last(f)
		switch f := f.(type) {
		case *wire.SpeechStartFrame:
			got.spoken = append(got.spoken, "")
		case *wire.SpeechChunkFrame:
			got.spoken[len(got.spoken)-1] += f.Text
		case *wire.ConfigureFrame:
			got.configured = append(got.configured, f.Config)
			r.send(&wire.ResponseFrame{RequestID: f.RequestID, Accepted: true})
		case *wire.RTVIFrame:
			if c, ok := shown(f); ok && !done {
				got.shown = append(got.shown, c)
			}
		}
		if done {
			return got
		}
	}
}

func shown(f wire.Frame) (c command, ok bool) {
	rtvi, ok := f.(*wire.RTVIFrame)
	if !ok || rtvi.Type != wire.RTVITypeUICommand {
		return c, false
	}
	return c, json.Unmarshal(rtvi.Data, &c) == nil
}

func (r *rig) send(f wire.Frame) {
	r.t.Helper()
	data, err := wire.WireSerializer{}.Serialize(f)
	if err != nil {
		r.t.Fatal(err)
	}
	select {
	case r.toThem <- data:
	case <-r.ctx.Done():
		r.t.Fatalf("the brain did not take %T", f)
	}
}

// Send and Recv are the brain's end of the channel.
func (r *rig) Send(ctx context.Context, data []byte) error {
	f, err := wire.WireSerializer{}.Deserialize(data)
	if err != nil {
		return err
	}
	select {
	case r.toUs <- f:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (r *rig) Recv(ctx context.Context) ([]byte, error) {
	select {
	case data := <-r.toThem:
		return data, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// watched is the brain, and a last frame when a turn's hook has returned: the wire
// has none of its own, and the channel keeps order.
type watched struct{ *brain }

type turnOver struct{}

func (turnOver) ActionName() string { return "test_turn_over" }

func (w watched) OnUserMessage(ctx context.Context, s *voqalize.Session, msg voqalize.UserMessage, out voqalize.Speaker) error {
	return errors.Join(w.brain.OnUserMessage(ctx, s, msg, out), s.Dispatch(turnOver{}))
}
