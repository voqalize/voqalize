package belmonte

import (
	"bytes"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
)

// Nothing the guest said or typed, no name, day or request, and nothing the concierge said
// to them, may be in a log: not from the brain, and not from the SDK on its behalf.
func TestNoWordOfTheGuestIsLogged(t *testing.T) {
	python.LogsNoWords(t, demo, demotest.SDKNumberTooBig, demotest.SDKUnknownEvent, demotest.SDKRefusedEvent)
}

// What became of a move, and what the guest pressed, are logged by their names alone.
func TestWhatIsLogged(t *testing.T) {
	var log syncBuffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	defer slog.SetDefault(before)
	c := here.Dial(t, demotest.Calls("express_checkout", nil))
	c.Says("I'm off.")
	pageSays(c, "stage_result", map[string]any{"call_ref": "c1", "move": "Zorawar", "outcome": "refused", "detail": "no room for Zorawar"})
	guest(c, "visitor.added", map[string]any{"label": "Zorawar"})
	c.Settle()
	got := log.String()
	for _, want := range []string{"call_ref=c1 move=checkout.open outcome=refused", "event=visitor.added"} {
		if !strings.Contains(got, want) {
			t.Errorf("%s is not in the log: %s", want, got)
		}
	}
	if strings.Contains(got, "Zorawar") {
		t.Errorf("a name is logged: %s", got)
	}
}

// syncBuffer is a log that the call may still be writing to.
type syncBuffer struct {
	mu  sync.Mutex
	log bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.log.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.log.String()
}
