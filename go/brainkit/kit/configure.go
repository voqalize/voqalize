package kit

import (
	"context"
	"errors"
	"log/slog"
	"sync"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/wire"
)

// Patience is how long every demo's recognizer waits through a pause, on the
// 0-to-10 scale. At 0 sentences came back split into fragments that were each
// transcribed alone. A desk that needs longer raises its own patience for the step
// that needs it, rather than this.
const Patience = 3

// ConfigureSoon sends cfg and returns without waiting for Voqalize's answer,
// which is a round trip a tool has no time for. Nothing checks later that it
// applied: a refusal is logged, and the call goes on as it was.
//
// A configuration that is wrong in itself, such as a language named on one leg
// and not the other, is returned as an error before anything is sent: Python
// raises there, when the Config is built.
//
// The request is on its way when ConfigureSoon returns. Requests reach Voqalize in
// the order they were made, and before anything the brain says next, so a
// language switch is in place for the next words. A barge-in does not take the
// request back.
func ConfigureSoon(ctx context.Context, s *voqalize.Session, cfg wire.Config) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	queued := make(chan struct{})
	startConfigure(ctx, s, cfg, func() { close(queued) })
	<-queued
	return nil
}

// startConfigure sends cfg from a goroutine of its own and logs a refusal. It calls
// queued once, from that goroutine: when the request is in the session's queue, or
// when Configure has ended without sending one.
func startConfigure(ctx context.Context, s *voqalize.Session, cfg wire.Config, queued func()) {
	w := &sendWatch{Context: context.WithoutCancel(ctx), queued: sync.OnceFunc(queued)}
	Go(w, "configure", func(ctx context.Context) {
		defer w.queued() // refused before it was sent, or panicked
		err := s.Configure(ctx, cfg)
		// The session ended first: there is nothing left to configure.
		if err != nil && !errors.Is(err, context.Canceled) {
			slog.WarnContext(ctx, "configure was not applied: "+err.Error())
		}
	})
}

// sendWatch is a context that tells when Session.Configure starts waiting on it.
// Configure queues its request and only then waits for the answer or for its
// context, so the first call to Done means the request is queued. The SDK has no
// other way to say so; TestConfigureSoonReturnsOnceTheRequestIsQueued fails on an
// SDK that calls Done sooner.
type sendWatch struct {
	context.Context
	queued func()
}

func (w *sendWatch) Done() <-chan struct{} {
	w.queued()
	return w.Context.Done()
}
