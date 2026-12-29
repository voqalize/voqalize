package shopping

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
)

// gate is a log handler that stops the first record with a message until the test
// lets it go: a way to hold one tool half-way without a sleep, or a hook in the brain.
type gate struct {
	slog.Handler
	message       string
	shut          atomic.Bool // it has held one
	held, release chan struct{}
}

// Enabled is for every record: the handler inside it, slog.DiscardHandler, is for none.
func (g *gate) Enabled(context.Context, slog.Level) bool { return true }

func (g *gate) Handle(ctx context.Context, r slog.Record) error {
	if r.Message == g.message && !g.shut.Swap(true) {
		close(g.held)
		<-g.release
	}
	return nil
}

// A turn the shopper talked over can still be in a tool when the next turn's tool runs
// to its end. The page keeps the last count it is sent, so the counts have to reach it
// in the order they were made.
func TestCountsReachThePageInOrder(t *testing.T) {
	for _, c := range []struct{ tool, logs, count, says string }{
		{"add_to_cart", "shopping: add to cart", "cart_count", "The Pixel 8 is in your cart."},
		{"add_to_wishlist", "shopping: add to wishlist", "wishlist_count", "The Pixel 8 is saved to your wishlist."},
	} {
		t.Run(c.tool, func(t *testing.T) {
			g := &gate{Handler: slog.DiscardHandler, message: c.logs, held: make(chan struct{}), release: make(chan struct{})}
			before := slog.Default()
			slog.SetDefault(slog.New(g))
			defer slog.SetDefault(before)
			letGo := sync.OnceFunc(func() { close(g.release) })
			defer letGo() // also when the test fails half-way

			call := demo.Dial(t,
				demotest.Calls(c.tool, map[string]any{"product_id": "galaxy-s24"}),
				demotest.Calls(c.tool, map[string]any{"product_id": "pixel-8"}))
			call.Begin("The Galaxy.")
			<-g.held
			call.Begin("And the Pixel.")
			call.Hears(c.says) // the second tool is over
			letGo()

			shown := call.Settle().Shown
			if len(shown) != 2 {
				t.Fatalf("the page was sent %+v, want two counts", shown)
			}
			for i, action := range shown {
				if got := action.Payload[c.count]; got != float64(i+1) {
					t.Errorf("count %d on the page is %v: %+v", i+1, got, shown)
				}
			}
		})
	}
}
