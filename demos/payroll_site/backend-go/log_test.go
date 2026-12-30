package payrollsite

import (
	"bytes"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
	"github.com/voqalize/voqalize/go/brainkit/scripted"
)

// Logs are kept for months. Nothing the visitor said or typed, and nothing the agent said
// to them, may be in one: not from the brain, and not from the SDK on its behalf.
func TestNoWordOfTheVisitorIsLogged(t *testing.T) {
	var log syncBuffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug})))
	defer slog.SetDefault(before)

	const name, company, email, phone = "Zorawar", "Quibblex", "zorawar@quibblex.example", "9876501234"
	about := map[string]any{"name": name, "company": company, "email": email, "email_confirmed": true}
	lead := demotest.Calls("update_lead", about)
	hold := scripted.Reply{Calls: []scripted.Call{{Name: "hold_slot", Args: map[string]any{"slot_id": "2026-12-10-1000-arjun",
		"name": name, "company": company, "email": email, "email_confirmed": true}}}}
	c := dial(t, onCalendar,
		lead, demotest.Reply("{show: calendar} Thank you Zorawar. {module: Zorawar} {dance: Quibblex} I'm opening the calendar for Quibblex."),
		demotest.Calls("update_lead", map[string]any{"company": "x", "headcount": phone + "x", "current_tool": name}), demotest.Reply(""),
		demotest.Calls("set_language", map[string]any{"language": name}),
		hold, demotest.Reply("Shall I, Zorawar?"),
		scripted.Reply{Text: "Zorawar, ", Error: "it broke"},
	)
	c.Says("I'm Zorawar of Quibblex, " + email + ", " + phone + ".")
	c.Says("Call me on " + phone + ".")
	c.Says("Speak Zorawar.")
	c.Says("Thursday at ten for Zorawar.")
	page := func(event string, payload map[string]any) { pageSays(c, event, payload); c.Settle() }
	page("stage_result", map[string]any{"call_ref": "c1", "move": "lead.fill", "outcome": "applied", "detail": "name set to Zorawar"})
	page("stage_result", map[string]any{"call_ref": "c2", "move": "lead.fill", "outcome": "refused", "refused": []any{
		map[string]any{"arg": "value", "why": "Quibblex is not known", "options": []any{name}}}})
	page("stage_event", map[string]any{"name": "lead.changed", "by": "visitor", "data": map[string]any{
		"name": name, "company": company, "email": email, "headcount": phone, "field": "name"}})
	page("stage_event", map[string]any{"name": "lead.changed", "by": name, "data": map[string]any{"name": name}})
	page("language_requested", map[string]any{"language": name, "name": name})
	page("language_requested", map[string]any{"language": map[string]any{"name": name}})
	c.Says("Yes, says Zorawar.")
	page("stage_result", map[string]any{"call_ref": "c9", "move": "booking.confirm", "outcome": "failed", "detail": "no room for Zorawar"})
	c.Idle(1)
	c.Says("Zorawar here.")

	got := log.String()
	for _, word := range []string{name, company, "quibblex", email, phone, "Thank you", "Shall I"} {
		if i := strings.Index(got, word); i >= 0 {
			line := got[strings.LastIndex(got[:i], "\n")+1:]
			line, _, _ = strings.Cut(line, "\n")
			t.Errorf("%q is logged: %s", word, line)
		}
	}
	if !strings.Contains(got, "outcome=applied") {
		t.Error("what became of a move is not logged")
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
