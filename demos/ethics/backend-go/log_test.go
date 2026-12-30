package ethics

import (
	"bytes"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
	"github.com/voqalize/voqalize/go/brainkit/scripted"
)

// Logs are kept for months, and what people say here can put them at risk. Nothing the
// caller said or typed and nothing the agent said to them may be in one: not from the
// brain, and not from the SDK on its behalf.
//
// Every string that goes through the call below holds one of these words.
var secrets = []string{"Zorawar", "zorawar@quibblex", "98765", "SPK-77", "4417", "track danger", "Noted.", "Opened",
	"call 112", "Is anything wrong", "150000", "ज़ोरावर"}

func TestNoWordOfTheCallerIsLogged(t *testing.T) {
	var log syncBuffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug})))
	defer slog.SetDefault(before)

	const who, email, phone = "Zorawar", "zorawar@quibblex.example", "9876501234"
	calls := func(name string, args map[string]any) scripted.Call { return scripted.Call{Name: name, Args: args} }
	c := inReview.Dial(t,
		// Every tool, with every argument that takes words.
		scripted.Reply{Calls: []scripted.Call{
			calls("begin", map[string]any{"track": "danger", "description": who, "category": "bribery", "issue_types": []any{who}}),
			calls("begin", map[string]any{"track": who}),
			calls("begin", map[string]any{"track": "danger", "kind": who}),
			calls("set_category", map[string]any{"category": who}),
			calls("choose", map[string]any{"field": who, "options": []any{who}}),
			calls("choose", map[string]any{"field": "relationship", "options": []any{who}}),
			calls("write", map[string]any{"field": "description", "text": who, "mode": "append"}),
			calls("write", map[string]any{"field": who, "text": who, "mode": who}),
			calls("set_number", map[string]any{"field": "brib_amount", "value": phone + "x"}),
			calls("set_number", map[string]any{"field": who, "value": 9876501234}),
			calls("set_when", map[string]any{"kind": "date", "start": who, "note": who}),
			calls("set_when", map[string]any{"kind": who}),
			calls("set_place", map[string]any{"place": who, "city": who, "pin": phone, "note": who}),
			calls("add_person", map[string]any{"kind": "subject", "role": who, "name": who, "unit": who, "note": who}),
			calls("add_person", map[string]any{"kind": who, "role": who}),
			calls("set_anonymity", map[string]any{"mode": who}),
			calls("go_to_step", map[string]any{"step": who}),
			calls("describe_evidence", map[string]any{"text": who}),
			calls("skip", map[string]any{"step": who}),
			calls("close_noted", map[string]any{"summary": who, "order_ref": who}),
			calls("set_language", map[string]any{"language": who}),
			calls("read_report", map[string]any{"who": who}),
		}},
		demotest.Reply("{show: when} Thank you Zorawar. {show: Zorawar} {dance: Zorawar} {show: a | Zorawar} I'm opening the report for Zorawar."),
		demotest.Calls("write", map[string]any{"field": "description", "text": who}), // the brain ends the turn
		demotest.Calls("review", map[string]any{"title": who, "summary": who, "timeline": []any{who}, "triage": []any{who},
			"next_steps": []any{who}, "questions": []any{who}, "short_version": who, "statements": []any{who}}),
		scripted.Reply{Text: "Zorawar, ", Error: "it broke"},
		demotest.Reply("Zorawar?"),
	)
	c.Says("I'm Zorawar, " + email + ", " + phone + ".")
	c.Says("Zorawar did it, for dedh lakh.")
	c.Says("Write it up, says Zorawar.")
	c.Says("ज़ोरावर, Zorawar.")

	refused := []any{map[string]any{"arg": "text", "why": "Zorawar is not known", "options": []any{who}}}
	page := func(event string, payload map[string]any) { pageSays(c, event, payload); c.Settle() }
	for _, by := range []string{"visitor", "agent", who} {
		change := func(name string, data map[string]any) {
			page("stage_event", map[string]any{"name": name, "by": by, "data": data})
		}
		change("screen.viewed", map[string]any{"path": "/" + who, "page": who})
		change("intake.opened", map[string]any{"track": who})
		change("intake.step_opened", map[string]any{"step": who})
		change("intake.changed", map[string]any{"field": "description", "value": who, "label": who})
		change("intake.changed", map[string]any{"field": who, "values": []any{who}, "label": who, "count": who})
		change("person.changed", map[string]any{"count": who, "label": who})
		change("evidence.changed", map[string]any{"names": []any{who + ".png"}, "label": who})
		change("contact.changed", map[string]any{"label": who, "name": who, "email": email, "phone": phone})
		change("case.submitted", map[string]any{"ref": "SPK-77", "pin": "4417", "label": who})
		change("case.noted", map[string]any{"ref": "SPK-77", "kind": who, "label": who})
	}
	page("stage_result", map[string]any{"call_ref": "c1", "move": "intake.text", "outcome": "applied", "detail": who})
	page("stage_result", map[string]any{"call_ref": "c2", "move": who, "outcome": "refused", "refused": refused, "detail": who})
	page("stage_result", map[string]any{"call_ref": "c3", "move": "intake.text", "outcome": who})
	page("stage_progress", map[string]any{"call_ref": "c4", "move": who, "phase": who, "ms": 5})
	page("stage_hello", map[string]any{"runtime": who, "contract": 9, "url": "/" + who})
	page("language_requested", map[string]any{"language": who, "by": who, "name": who})
	page("language_requested", map[string]any{"language": map[string]any{"name": who}})
	c.Idle(1)
	c.Redial()
	c.Says("Zorawar here.")

	got := log.String()
	for _, word := range secrets {
		if i := strings.Index(got, word); i >= 0 {
			line := got[strings.LastIndex(got[:i], "\n")+1:]
			line, _, _ = strings.Cut(line, "\n")
			t.Errorf("%q is logged: %s", word, line)
		}
	}
	if !strings.Contains(got, "outcome=applied") || !strings.Contains(got, "the brain speaks") {
		t.Error("what became of a move, or a silent turn, is not logged")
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
