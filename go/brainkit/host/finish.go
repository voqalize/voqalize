package host

import (
	"context"
	"fmt"
	"log/slog"
	"runtime/debug"
	"sync"
	"time"
)

// finishLimit is how long work given to [Deps.Finish] may take. It is room for a
// few tries of a request, and short enough for a shutdown to wait for.
const finishLimit = 30 * time.Second

// Finish runs work in the background and returns at once. It is for what is left
// to do when a call is over, such as sending a report: [Server.Drain] waits for
// it, and it is no live call to /_healthz or Brain.MaxCalls.
//
// The ctx work gets keeps the values of ctx, so its log lines carry the call and
// [CallFrom] works, but does not end with ctx. It ends 30 seconds from now, or
// when a drain has no more time; work must return then. A panic in work is logged
// under name and ends only work.
//
// Call it from a hook (OnSessionEnd included), from Brain.New or from other such
// work, before that returns. Drain can miss it when it comes from a goroutine that
// may outlive the call.
func (d *Deps) Finish(ctx context.Context, name string, work func(ctx context.Context)) {
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), finishLimit)
	f := &finish{name: name, ctx: wctx, cancel: cancel}
	d.finishing.add(f) // before Finish returns, while its call still holds Drain
	go func() {
		defer d.finishing.remove(f)
		defer func() {
			if p := recover(); p != nil {
				slog.ErrorContext(wctx, "host: finishing work panicked", "work", name,
					"panic", clip(fmt.Sprint(p)), "stack", string(debug.Stack()))
			}
		}()
		work(wctx)
	}()
}

// finish is one piece of work given to Deps.Finish.
type finish struct {
	name   string
	ctx    context.Context
	cancel context.CancelFunc
}

// finishing is the work that has not returned. Unlike a server's calls it can
// become empty many times, since work may come at any time, also after a drain.
// Its zero value is ready to use.
type finishing struct {
	mu   sync.Mutex
	work map[*finish]struct{}
	none chan struct{} // closed when work becomes empty; a new one each time it fills
}

func (fs *finishing) add(f *finish) {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	if len(fs.work) == 0 {
		fs.work = map[*finish]struct{}{}
		fs.none = make(chan struct{})
	}
	fs.work[f] = struct{}{}
}

func (fs *finishing) remove(f *finish) {
	f.cancel() // frees its timer
	fs.mu.Lock()
	defer fs.mu.Unlock()
	delete(fs.work, f)
	if len(fs.work) == 0 {
		close(fs.none)
	}
}

// done is closed once there was a moment, from now on, with no work left.
func (fs *finishing) done() <-chan struct{} {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	if len(fs.work) == 0 {
		none := make(chan struct{})
		close(none)
		return none
	}
	return fs.none
}

func (fs *finishing) count() int {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	return len(fs.work)
}

// cut ends the ctx of what is left, and logs each as unfinished. It does not wait
// for the work to notice.
func (fs *finishing) cut() {
	fs.mu.Lock()
	left := make([]*finish, 0, len(fs.work))
	for f := range fs.work {
		left = append(left, f)
	}
	fs.mu.Unlock()
	for _, f := range left {
		f.cancel()
		slog.ErrorContext(f.ctx, "host: work did not finish in the close grace", "work", f.name)
	}
}
