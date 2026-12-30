package host

import (
	"context"
	"testing"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// A panic in background work a brain started with kit.Go ends neither another
// call nor the call that started it.
func TestPanicInKitGoStaysInItsWork(t *testing.T) {
	t.Parallel()
	ran := make(chan struct{})
	s := serve(t, Config{}, Brain{Name: "b", New: always(&fnBrain{greet: "hi there",
		onMessage: func(ctx context.Context, _ *voqalize.Session, m voqalize.UserMessage, out voqalize.Speaker) error {
			if m.Text == "boom" {
				kit.Go(ctx, "work", func(context.Context) { defer close(ran); panic("kit boom") })
			}
			return say(out, "echo: "+m.Text)
		}})})
	other := start(t, s.ws("/b"), newID("kit-other"), "")
	c := start(t, s.ws("/b"), newID("kit"), "")
	c.send(&wire.UserMessageFrame{TurnID: 2, Text: "boom"})
	await(t, ran, "the work to panic")
	for _, c := range []*client{c, other} {
		c.send(&wire.UserMessageFrame{TurnID: 3, Text: "ping"})
		c.until("echo: ping")
		c.send(&wire.EndFrame{})
		c.wantClose(`1000 ""`)
	}
}
