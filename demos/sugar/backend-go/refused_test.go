package sugar

import (
	"context"
	"testing"
	"time"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/host"
)

// slow is a Voqalize that answers a configuration only when the test does.
type slow struct {
	toBrain chan wire.Frame
	asked   chan uint64 // the configurations it has been sent
}

func (v *slow) Send(_ context.Context, data []byte) error {
	f, err := wire.WireSerializer{}.Deserialize(data)
	if c, ok := f.(*wire.ConfigureFrame); ok {
		v.asked <- c.RequestID
	}
	return err
}

func (v *slow) Recv(ctx context.Context) ([]byte, error) {
	select {
	case f := <-v.toBrain:
		return wire.WireSerializer{}.Serialize(f)
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// switching is a brain whose turn is a switch to Hindi, and then what the test does.
type switching struct {
	*brain
	then func(result string, err error)
}

func (b switching) OnUserMessage(ctx context.Context, s *voqalize.Session, _ voqalize.UserMessage, _ voqalize.Speaker) error {
	b.then(b.switchLanguage(ctx, s, SwitchLanguage{Hindi}))
	return nil
}

// The tool answers before Voqalize does, and lets go of the lock. When the switch is then
// refused the coach goes on in Hindi all the same, as Python's does: nothing takes it back.
func TestASwitchDoesNotWaitAndIsNotTakenBack(t *testing.T) {
	ctx, hangUp := context.WithTimeout(t.Context(), 10*time.Second)
	defer hangUp()
	v := &slow{toBrain: make(chan wire.Frame, 2), asked: make(chan uint64, 1)}
	v.toBrain <- &wire.SessionStartFrame{SessionID: "slow", TurnID: 1, WireVersion: wire.WireVersion,
		Capabilities: []wire.Capability{wire.CapabilityStringConfig}}
	v.toBrain <- &wire.UserMessageFrame{TurnID: 2, Text: "Hindi, please."}
	switched := false
	deps := host.NewDeps(host.Config{GeminiAPIKey: "test"})
	_ = voqalize.RunSession(ctx, v, func(ctx context.Context, id voqalize.Identity) (voqalize.Brain, error) {
		made, err := Brain.New(ctx, deps, id)
		if err != nil {
			return nil, err
		}
		b := made.(*brain)
		return switching{b, func(result string, err error) {
			defer hangUp()
			if result != "ok" || err != nil || ctx.Err() != nil {
				t.Errorf("before an answer the tool gives %q, %v", result, err)
				return
			}
			select {
			case id := <-v.asked:
				v.toBrain <- &wire.ResponseFrame{RequestID: id, Detail: "no such voice"}
			case <-ctx.Done():
				t.Error("the switch was not sent")
				return
			}
			time.Sleep(50 * time.Millisecond) // for the refusal to have been heard
			b.mu.Lock()
			defer b.mu.Unlock()
			switched = b.language == Hindi
		}}, nil
	}, voqalize.RunOptions{SessionID: "slow", AllowUnverified: true})
	if !switched {
		t.Error("the coach is not in Hindi after a refused switch")
	}
}
