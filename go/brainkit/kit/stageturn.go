package kit

import (
	"sync"
	"sync/atomic"

	"github.com/voqalize/voqalize-go"
)

// StageTurn lets one Stage of a call send its moves on the turn that makes them.
//
// A Stage is given one way to dispatch, when the brain is built. In Python that is
// session.dispatch, which knows the turn it is called in; in Go only the *Session a
// hook was handed does, so the hook has to say which one it is:
//
//	b.stage = stage.NewStage(b.onTurn.Dispatch, Moves, …)
//
//	// In a hook, wherever Stage may send a move:
//	err := b.onTurn.With(s, func() error { _, err := b.stage.Send(…); return err })
//	out = b.onTurn.Speaker(s, b.stage.Cued(out))
//
// Everything that calls the Stage goes through one of the two: Send, Cue, Handle and
// Expire through With, and what the brain says through Speaker. With must not be
// called inside With. The zero value is ready to use.
type StageTurn struct {
	mu  sync.Mutex // held while a hook uses the Stage
	now atomic.Pointer[voqalize.Session]
}

// Dispatch sends an action on the session of the With under way, or of the last one.
func (t *StageTurn) Dispatch(a voqalize.Action) error { return t.now.Load().Dispatch(a) }

// With runs do with the Stage sending on s, the session the hook was handed.
func (t *StageTurn) With(s *voqalize.Session, do func() error) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.now.Store(s)
	return do()
}

// Speaker is out, which is a Stage's Cued, sending the cues in the words on s.
func (t *StageTurn) Speaker(s *voqalize.Session, out voqalize.Speaker) voqalize.Speaker {
	return stageSpeaker{out, t, s}
}

type stageSpeaker struct {
	voqalize.Speaker
	turn *StageTurn
	s    *voqalize.Session
}

func (sp stageSpeaker) Chunk(text string) error {
	return sp.turn.With(sp.s, func() error { return sp.Speaker.Chunk(text) })
}

func (sp stageSpeaker) End() error { return sp.turn.With(sp.s, sp.Speaker.End) }
