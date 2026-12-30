package insurance

import (
	"bytes"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
)

// Logs are kept for months, and a claim holds what is wrong with somebody. Nothing the
// customer said or typed, and nothing the agent said to them, may be in one.
func TestNoWordOfTheCustomerIsLogged(t *testing.T) {
	python.LogsNoWords(t, demo, demotest.SDKUnknownEvent, demotest.SDKRefusedEvent)
}

// The recording's answers are each to a move already answered when they are played again,
// so here every one is to a move of its own.
func TestNoWordOfAnAnswerToAMoveIsLogged(t *testing.T) {
	var log syncBuffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug})))
	defer slog.SetDefault(before)

	c := dial(t, onClaim, started, demotest.Reply("Who?"), fills("ailment", "Zoster", "treating_doctor", "Quibble"), demotest.Reply("Noted."))
	c.Says("A health claim.")
	c.Says("Zoster, says Quibble.")
	for ref, answer := range map[string]map[string]any{
		"c1": {"move": "claim.start", "outcome": "applied", "detail": "Zoster"},
		"c2": {"move": "Quibble", "outcome": "failed", "detail": "no field for Zoster"},
		"c3": {"move": "claim.fill", "outcome": "refused", "refused": []any{map[string]any{"arg": "Zoster", "why": "Quibble", "options": []any{"Zoster"}}}},
	} {
		answer["call_ref"] = ref
		pageSays(c, "stage_result", answer)
	}
	c.Settle()
	got := log.String()
	if strings.Contains(got, "Zoster") || strings.Contains(got, "Quibble") {
		t.Errorf("the log holds what was said: %s", got)
	}
	if n := strings.Count(got, "move answered"); n != 3 {
		t.Errorf("%d answers are logged, want 3", n)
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
