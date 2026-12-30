package belmonte

import (
	"bytes"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
	"github.com/voqalize/voqalize/go/brainkit/scripted"
)

// Logs are kept for months. Nothing the guest said or typed, no name, day or request, and
// nothing the concierge said to them, may be in one: not from the brain, and not from the
// SDK on its behalf.
func TestNoWordOfTheGuestIsLogged(t *testing.T) {
	var log syncBuffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug})))
	defer slog.SetDefault(before)

	const name, phone, day, request = "Zorawar", "9876501234", "2026-02-30", "quibblex"
	// Every tool, with their words in each argument, where it takes words.
	var replies []scripted.Reply
		for _, tool := range (&call{}).tools() {
		args := map[string]any{}
		for _, field := range []string{"topic", "arrival", "floor", "bed", "charge", "reason", "time", "outlet", "section", "search", "item",
			"note", "deliver_to", "cabana", "category", "treatment", "date", "therapist", "kind", "place", "activity", "room", "block", "layout",
			"start", "visitor", "meet", "name", "from_time", "to_time", "issue", "option", "details"} {
			args[field] = name + " " + request
		}
		for _, field := range []string{"choices", "catering", "av", "items"} {
			args[field] = []any{name}
		}
		for _, field := range []string{"want", "quiet", "send", "headcount", "hours", "guests", "quantity", "tip_percent"} {
			args[field] = 1
		}
		words := demotest.Calls(tool.Name, args)
		words.Text = "{show: Zorawar} Thank you Zorawar. {dance: quibblex} I'm opening the menu for Zorawar."
		replies = append(replies, words)
	}
	calls := func(tool string, args map[string]any) { replies = append(replies, demotest.Calls(tool, args)) }
	calls("choose_spa_time", map[string]any{"treatment": "deep-50", "date": day, "time": "9 am"})
	calls("expect_visitor", map[string]any{"name": name, "from_time": "5 pm", "to_time": "6 pm", "note": request})
	calls("expect_visitor", map[string]any{"name": name, "from_time": "5 pm", "to_time": "6 pm", "note": request})
	calls("front_desk_request", map[string]any{"kind": "lost", "details": name + phone, "send": true})
	calls("add_to_order", map[string]any{"outlet": "bar", "item": name, "quantity": phone + "x"}) // refused
	calls("show_on_map", map[string]any{"place": name})
	replies = append(replies, scripted.Reply{Text: "Zorawar, ", Error: "it broke"})
	call := here.Dial(t, padded(replies)...)
	for range replies {
		call.Says("I'm Zorawar, " + phone + ", quibblex.")
	}
	page := func(event string, payload map[string]any) { pageSays(call, event, payload); call.Settle() }
	page("stage_result", map[string]any{"call_ref": "c1", "move": "visitor.expect", "outcome": "applied", "detail": "added Zorawar"})
	page("stage_result", map[string]any{"call_ref": "c2", "move": "request.fill", "outcome": "refused", "refused": []any{
		map[string]any{"arg": "details", "why": "quibblex is not known", "options": []any{name}}}})
	for _, event := range []string{"stay.page", "stay.scenario", "checkin.prefs", "cart.changed", "order.placed", "spa.booked", "visitor.decided",
		"visitor.added", "late.requested", "request.sent", "folio.disputed", "checkin.done", "checkout.done"} {
		page("stage_event", map[string]any{"name": event, "by": "visitor", "data": map[string]any{
			"label": name, "value": name, "id": request, "page": name, "scenario": name, "room": phone, "time": day, "field": name}})
		call.Idle(1)
	}
	page("stage_event", map[string]any{"name": "visitor.added", "by": name, "data": map[string]any{"label": name}})
	page("stage_event", map[string]any{"name": "visitor.added", "by": "visitor", "data": map[string]any{"qty": name}})

	got := log.String()
	for _, word := range []string{name, phone, day, request, "Thank you", "They're on the list", "couldn't find"} {
		if i := strings.Index(strings.ToLower(got), strings.ToLower(word)); i >= 0 {
			line := got[strings.LastIndex(got[:i], "\n")+1:]
			line, _, _ = strings.Cut(line, "\n")
			t.Errorf("%q is logged: %s", word, line)
		}
	}
	for _, kept := range []string{"outcome=applied", "event=visitor.added"} {
		if !strings.Contains(got, kept) {
			t.Errorf("%s is not logged", kept)
		}
	}
}

// actions are the tools whose result the model reads with its next turn. After any other
// it makes a second request, to speak from the result.
var actions = strings.Fields(`start_check_in confirm_reservation set_early_check_in question_charge express_checkout
	add_to_order remove_from_order choose_spa_time show_on_map book_activity open_visitor expect_visitor front_desk_request`)

func padded(replies []scripted.Reply) (all []scripted.Reply) {
	for _, r := range replies {
		all = append(all, r)
		if len(r.Calls) > 0 && !slices.Contains(actions, r.Calls[0].Name) {
			all = append(all, demotest.Reply("Thank you, Zorawar."))
		}
	}
	return all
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
