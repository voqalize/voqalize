package kit

import (
	"context"
	"fmt"
	"log/slog"
	"runtime/debug"
)

// Go runs fn(ctx) on a goroutine of its own and returns at once. A panic in fn is
// logged with ctx, under name, and ends only fn: one brain's background work never
// ends the process or another call.
//
// ctx is passed on as it is, so work started in a turn stops with that turn. For
// work that must outlive it, pass context.WithoutCancel(ctx), which still carries
// the call's identity to the log.
func Go(ctx context.Context, name string, fn func(ctx context.Context)) {
	go func() {
		defer func() {
			if p := recover(); p != nil {
				slog.ErrorContext(ctx, fmt.Sprintf("background work %s panicked: %v", name, p),
					"stack", string(debug.Stack()))
			}
		}()
		fn(ctx)
	}()
}
