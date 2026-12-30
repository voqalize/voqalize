package support

import (
	"context"
	"testing"
	"time"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/host"
)

// refusing is a Voqalize that says no to every configuration, and hangs up once it knows
// what the brain makes of that.
type refusing struct {
	toBrain chan wire.Frame
	hangUp  context.CancelFunc
	then    chan wire.Frame // the error or the speech that came next
}

func (r *refusing) Send(_ context.Context, data []byte) error {
	f, err := wire.WireSerializer{}.Deserialize(data)
	switch f := f.(type) {
	case *wire.ConfigureFrame:
		r.toBrain <- &wire.ResponseFrame{RequestID: f.RequestID, Detail: "no such voice"}
	case *wire.ErrorFrame, *wire.SpeechStartFrame:
		select {
		case r.then <- f:
		default: // only the first tells
		}
		r.hangUp()
	}
	return err
}

func (r *refusing) Recv(ctx context.Context) ([]byte, error) {
	select {
	case f := <-r.toBrain:
		return wire.WireSerializer{}.Serialize(f)
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// A call whose voice was refused does not open: Python's session start raises there, and the
// SDK reports it and greets nobody. It is not an error to log and go on from.
func TestARefusedVoiceEndsTheCall(t *testing.T) {
	ctx, hangUp := context.WithTimeout(t.Context(), 10*time.Second)
	defer hangUp()
	r := &refusing{toBrain: make(chan wire.Frame, 1), hangUp: hangUp, then: make(chan wire.Frame, 1)}
	r.toBrain <- &wire.SessionStartFrame{SessionID: "refused", TurnID: 1, WireVersion: wire.WireVersion,
		Capabilities: []wire.Capability{wire.CapabilityStringConfig}}
	deps := host.NewDeps(host.Config{GeminiAPIKey: "test"})
	_ = voqalize.RunSession(ctx, r, func(ctx context.Context, id voqalize.Identity) (voqalize.Brain, error) {
		return Brain.New(ctx, deps, id)
	}, voqalize.RunOptions{SessionID: "refused", AllowUnverified: true})
	select {
	case f := <-r.then:
		if _, ok := f.(*wire.ErrorFrame); !ok {
			t.Errorf("the brain goes on with %#v", f)
		}
	default:
		t.Error("the brain reported nothing")
	}
}
