package kit

import (
	"sync"
	"time"
)

const (
	keepAfterDrop = 2 * time.Minute
	keepLive      = 12 * time.Hour
)

// Rejoin holds the live brains of one demo by session id, for a call that outlives
// its socket: with redial on, Voqalize dials again when a socket drops without a
// hang-up, and the SDK starts a new brain that has to go on where the old one was.
//
//	OnSessionStart:  old, ok := calls.Take(s.ID()); if ok { b.adopt(old) }
//	                 calls.Hold(s.ID(), b)
//	OnSessionEnd:    calls.Dropped(s.ID(), b)
//
// It is the memory of this process: a redial that reaches another finds nothing and
// begins a new conversation. A brain goes two minutes after its socket dropped, since
// Voqalize redials for one at most, and twelve hours after it was held in any case.
//
// T is a pointer to the brain. The zero value is ready to use.
type Rejoin[T comparable] struct {
	mu   sync.Mutex
	held map[string]heldBrain[T]
	now  func() time.Time // nil for time.Now
}

type heldBrain[T comparable] struct {
	brain   T
	since   time.Time
	dropped time.Time // zero while its socket is up
}

// Hold says that brain now serves the call.
func (r *Rejoin[T]) Hold(sessionID string, brain T) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.prune()
	r.held[sessionID] = heldBrain[T]{brain: brain, since: now}
}

// Take returns the brain that served the call before, if it is still held, and lets
// go of it.
func (r *Rejoin[T]) Take(sessionID string) (T, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.prune()
	h, ok := r.held[sessionID]
	delete(r.held, sessionID)
	return h.brain, ok
}

// Dropped says that brain's socket closed. It changes nothing when another brain has
// the call by now.
func (r *Rejoin[T]) Dropped(sessionID string, brain T) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if h, ok := r.held[sessionID]; ok && h.brain == brain && h.dropped.IsZero() {
		h.dropped = r.clock()
		r.held[sessionID] = h
	}
}

func (r *Rejoin[T]) clock() time.Time {
	if r.now != nil {
		return r.now()
	}
	return time.Now()
}

// prune lets go of every brain whose time is up, and returns the time it is.
func (r *Rejoin[T]) prune() time.Time {
	now := r.clock()
	if r.held == nil {
		r.held = map[string]heldBrain[T]{}
	}
	for id, h := range r.held {
		if !h.dropped.IsZero() && now.Sub(h.dropped) > keepAfterDrop || now.Sub(h.since) > keepLive {
			delete(r.held, id)
		}
	}
	return now
}
