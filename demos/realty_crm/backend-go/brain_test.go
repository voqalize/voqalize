package realtycrm

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
	"github.com/voqalize/voqalize/go/brainkit/host"
	"github.com/voqalize/voqalize/go/brainkit/scripted"
)

var demo = demotest.Demo{Brain: Brain, Model: scripted.NewOpenAI}

func TestConformance(t *testing.T) { demo.Conformance(t) }

type fields = map[string]any

// sends has the app tell the brain of an event, and does not wait for it.
func sends(c *demotest.Call, name string, payload fields) {
	c.Message(wire.RTVITypeUIEvent, fields{"event": name, "payload": payload})
}

// loads gives the brain two leads and a property.
func loads(c *demotest.Call) {
	sends(c, "records_loaded", fields{
		"leads": []fields{
			{"id": "L-1", "name": "Asha", "phone": "9876543210", "status": "new", "city": "pune", "deal": "buy"},
			{"id": "L-2", "name": "Binod", "phone": "9876543211", "status": "lost", "city": "pune"},
		},
		"properties": []fields{{"id": "P-1", "listing": "sale", "price": 5000000, "city": "pune", "status": "available"}},
	})
	c.Settle()
}

func speaks(text string, r scripted.Reply) scripted.Reply {
	r.Text = text
	return r
}

func TestTheBrainAddsNothingWhenTheModelSpoke(t *testing.T) {
	c := demo.Dial(t, speaks("The whole list.", demotest.Calls("go_to", fields{"screen": "leads"})))
	if got := c.Says("The leads?"); !slices.Equal(got.Spoken, []string{"The whole list."}) || len(got.Shown) != 1 {
		t.Errorf("the turn was %+v", got)
	}
}

// A model that reads its own turn say the brain's line learns to leave it the saying.
func TestTheBrainsLineIsNotTheModels(t *testing.T) {
	c := demo.Dial(t, demotest.Calls("go_to", fields{"screen": "leads"}), demotest.Reply("Anytime."))
	said := c.Says("The leads?").Spoken
	if !slices.Equal(said, []string{"Here you go."}) {
		t.Fatalf("the brain said %q", said)
	}
	c.Says("Thanks.")
	if strings.Contains(demotest.Conversation(c.Requests()[1]), said[0]) {
		t.Errorf("the model reads %q", said[0])
	}
}

// The agent types while Priya still talks. She finishes, and the next turn knows.
func TestAnEditDuringATurnIsInTheNext(t *testing.T) {
	talks := scripted.Reply{Chunks: []string{"Two of them, ", "both in Pune."}, Hold: scripted.NewHold(1)}
	c := demo.Dial(t, demotest.Calls("open_record", fields{"kind": "lead", "id": "L-1"}), talks,
		demotest.Calls("read_screen", nil), demotest.Reply("Mumbai now."))
	loads(c)
	c.Says("Open Asha.")
	c.Begin("How many are there?")
	c.Hears(talks.Chunks[0])
	sends(c, "field_edited", fields{"kind": "lead", "field": "city", "value": "mumbai"})
	close(talks.Hold.Release)
	if got := c.Settle(); !slices.Equal(got.Spoken, []string{"Two of them, both in Pune."}) {
		t.Errorf("the turn was %+v", got)
	}
	c.Says("What is on screen?")
	asked := c.Requests()
	if read := strings.Join(demotest.Read(asked[2]), "\n"); !strings.Contains(read, "The sales agent changed city on the lead form. Call read_screen()") {
		t.Errorf("the model reads %q", read)
	}
	if screen := fmt.Sprint(demotest.Results(asked[3])); !strings.Contains(screen, "city: mumbai") {
		t.Errorf("the screen is %s", screen)
	}
}

// A tool the model asks for after the agent has talked over it opens no form.
func TestATurnTalkedOverLeavesTheScreen(t *testing.T) {
	fills := demotest.Calls("new_lead", fields{"name": "Chitra"})
	fills.Chunks, fills.Hold = []string{"Starting ", "the lead now."}, scripted.NewHold(1)
	c := demo.Dial(t, fills, demotest.Calls("read_screen", nil), demotest.Reply("Your leads."))
	c.Begin("New lead, Chitra.")
	c.Hears("Starting ")
	c.Interrupt("Starting")
	got := c.Settle() // the turn is over before the model goes on
	close(fills.Hold.Release)
	if len(got.Shown) != 0 {
		t.Errorf("the turn talked over shows %+v", got.Shown)
	}
	c.Says("Wait, what is on screen?")
	if screen := fmt.Sprint(demotest.Results(c.Requests()[2])); !strings.Contains(screen, "leads list") {
		t.Errorf("the screen is %s", screen)
	}
}

func TestACallKnowsNothingOfAnother(t *testing.T) {
	look := func() []scripted.Reply {
		return []scripted.Reply{demotest.Calls("find_leads", nil), demotest.Reply("There.")}
	}
	one, two := demo.Dial(t, look()...), demo.Dial(t, look()...)
	loads(one)
	one.Says("The leads?")
	if got := two.Says("The leads?"); len(got.Shown) != 0 {
		t.Errorf("the other call shows %+v", got.Shown)
	}
}

// rushed is a brain whose turn calls many tools at once, as turns that overlap may, while
// the agent types and saves.
type rushed struct{ *brain }

var rush = []struct{ tool, args string }{
	{"find_leads", `{"city":"pune"}`}, {"find_leads", `{"status":"new"}`},
	{"find_properties", `{"city":"pune"}`}, {"match_properties", `{"lead_id":"L-1"}`},
	{"open_record", `{"kind":"lead","id":"L-1"}`}, {"open_record", `{"kind":"lead","id":"L-2"}`},
	{"open_record", `{"kind":"property","id":"P-1"}`}, {"new_lead", `{"name":"Chitra"}`},
	{"fill_lead", `{"notes":"one"}`}, {"fill_lead", `{"notes":"two","clear":["city"]}`},
	{"fill_lead", `{"notes":"three"}`}, {"fill_lead", `{"name":"four"}`}, {"fill_property", `{"rent":5}`},
	{"update_lead", `{"lead_id":"L-1","status":"contacted"}`}, {"update_lead", `{"lead_id":"L-1","status":"booked"}`},
	{"log_call", `{"lead_id":"L-2","note":"Spoke."}`}, {"go_to", `{"screen":"leads"}`}, {"save", `{}`},
	{"read_screen", `{}`}, {"briefing", `{}`}, {"recent_calls", `{}`}, {"add_caller", `{}`},
}

func (r rushed) OnUserMessage(ctx context.Context, s *voqalize.Session, _ voqalize.UserMessage, _ voqalize.Speaker) error {
	tools := map[string]func(context.Context, *voqalize.Session, json.RawMessage) (any, error){}
	for _, tool := range r.tools() {
		tools[tool.Name] = tool.Fn
	}
	var calls sync.WaitGroup
	for _, call := range slices.Concat(rush, rush) {
		calls.Go(func() { _, _ = tools[call.tool](ctx, s, json.RawMessage(call.args)) })
	}
	calls.Wait()
	return nil
}

// app is what the app shows after the brain's commands (app/lib/crm/voice.dart).
type app struct {
	screen, label string
	form          fields // nil for a list
	id            any
	records       map[string]fields // the leads
}

func (a *app) takes(c demotest.Command) {
	values, _ := c.Payload["values"].(map[string]any)
	fill := func(into fields) {
		for field, v := range values {
			if into[field] = v; v == nil {
				delete(into, field)
			}
		}
	}
	list := func(screen, label string) { a.screen, a.label, a.form, a.id = screen, label, nil, nil }
	switch c.Command {
	case "go_to":
		list(c.Payload["screen"].(string), "")
	case "show_leads":
		list("leads", c.Payload["label"].(string))
	case "show_properties":
		list("properties", c.Payload["label"].(string))
	case "open_record":
		a.screen, a.id = c.Payload["kind"].(string), c.Payload["id"]
		a.form = maps.Clone(a.records[a.id.(string)])
	case "new_record":
		a.screen, a.id, a.form = c.Payload["kind"].(string), nil, fields{"status": "new"}
		if a.screen == "property" {
			a.form["status"] = "available"
		}
		fill(a.form)
	case "set_fields":
		fill(a.form)
	case "update_record":
		id := c.Payload["id"].(string)
		fill(a.records[id])
		if a.id == id {
			fill(a.form)
		}
	}
}

// The brain must believe what the app shows, whatever turns ran at once: the app keeps the
// last it is sent, so a command and the change it tells of are one step.
func TestToolsAtOnceLeaveTheAppAsTheBrainKnowsIt(t *testing.T) {
	quietLog(t)
	var b *brain
	d := demotest.Demo{Model: scripted.NewOpenAI}
	d.Brain = host.Brain{Name: "rushed", New: func(ctx context.Context, deps *host.Deps, id voqalize.Identity) (voqalize.Brain, error) {
		made, err := newBrain(ctx, deps, id)
		if err != nil {
			return nil, err
		}
		b = made.(*brain)
		return rushed{b}, nil
	}}
	c := d.Dial(t)
	loads(c)
	sends(c, "calls_loaded", fields{"calls": []fields{{"phone": "9000000001", "seconds": 5}}})
	c.Settle()
	a := app{screen: "leads", records: map[string]fields{}}
	plain := func(r record) (f fields) {
		data, err := json.Marshal(r)
		if err != nil || json.Unmarshal(data, &f) != nil {
			t.Fatal("a record is not JSON")
		}
		return f
	}
	for id, r := range b.leads.byID {
		a.records[id] = plain(r)
	}
	a.records["P-1"] = plain(b.properties.byID["P-1"])
	for range 100 { // the wrong order is rare
		c.Begin("Go.")
		sends(c, "record_updated", fields{"kind": "property", "record": fields{"id": "P-2", "status": "sold"}})
		for _, command := range c.Settle().Shown {
			a.takes(command)
		}
		b.mu.Lock()
		believes := app{screen: string(b.screen), records: a.records}
		if b.form != nil {
			believes.form = plain(b.form.values)
			if b.form.id != nil {
				believes.id = *b.form.id
			}
			a.label = "" // the app has a list's chip only while it shows the list
		} else if f := b.shown[map[string]Kind{"leads": Lead, "properties": Property}[a.screen]]; f != nil {
			believes.label = f.label
		}
		lead := plain(b.leads.byID["L-1"])
		b.mu.Unlock()
		if !reflect.DeepEqual(a, believes) || !reflect.DeepEqual(a.records["L-1"], lead) {
			t.Fatalf("the app shows\n %+v\nand the brain believes\n %+v\n lead %v", a, believes, lead)
		}
	}
}

// Logs are kept for months. Nothing in them may say what the agent or Priya said, what is
// in a record, whom the phone called, or what the app sent.
func TestTheLogHoldsNoWords(t *testing.T) {
	const name, number = "Marigold Pennyfeather", "9845077881"
	private := name + " on " + number
	log := keepLog(t)
	tools := []scripted.Reply{
		demotest.Calls("find_leads", fields{"text": private}),
		demotest.Calls("find_leads", fields{"city": private}),
		demotest.Calls("find_properties", fields{"text": private}),
		demotest.Calls("match_properties", fields{"lead_id": private}),
		demotest.Calls("open_record", fields{"kind": "lead", "id": private}),
		demotest.Calls("open_record", fields{"kind": "lead", "id": "L-9"}),
		demotest.Calls("new_lead", fields{"name": name, "phone": number, "notes": private, "budget_min": private}),
		demotest.Calls("new_lead", fields{"name": name, "phone": number, "localities": private}),
		demotest.Calls("fill_lead", fields{"notes": private, "clear": []any{private}}),
		demotest.Calls("fill_property", fields{"owner_name": name, "owner_phone": number, "locality": private}),
		demotest.Calls("read_screen", nil),
		demotest.Calls("save", nil),
		demotest.Calls("recent_calls", nil),
		demotest.Calls("add_caller", fields{"phone": number}),
		demotest.Calls("log_call", fields{"note": private}),
		demotest.Calls("update_lead", fields{"lead_id": "L-9", "note": private, "follow_up": private}),
		demotest.Calls("briefing", nil),
		demotest.Calls("end_call", nil),
	}
	var replies []scripted.Reply
	for _, r := range tools {
		replies = append(replies, speaks("Noted for "+private+".", r), demotest.Reply("Yes, "+private+"."))
	}
	// Only a tool the model needs the result of is followed by a second request.
	waits := []string{"read_screen", "find_leads", "find_properties", "match_properties", "save", "recent_calls", "briefing"}
	replies = slices.DeleteFunc(replies, func() func(scripted.Reply) bool {
		waited := false
		return func(r scripted.Reply) bool {
			if len(r.Calls) > 0 {
				waited = slices.Contains(waits, r.Calls[0].Name)
				return false
			}
			return !waited
		}
	}())
	c := demo.Dial(t, append(replies, demotest.Calls("end_call", nil))...)

	r := fields{"id": "L-9", "name": name, "phone": number, "notes": private, "localities": private, "follow_up": private}
	call := fields{"phone": number, "name": name, "direction": private, "at": private, "seconds": 5}
	stranger := fields{"phone": "9000000001", "name": name, "at": private}
	for _, e := range []struct {
		name    string
		payload fields
	}{
		{"records_loaded", fields{"leads": []any{r}, "properties": []any{r}}},
		{"records_loaded", fields{"leads": []any{private}, "properties": private}},
		{"records_loaded", fields{"leads": []any{fields{"name": private}}, "properties": []any{}}},
		{"screen_synced", fields{"screen": "lead", "values": r, "shown": fields{"lead": fields{"label": private, "ids": []any{private}}}}},
		{"screen_shown", fields{"screen": "lead", "record_id": private}},
		{"screen_shown", fields{"screen": private}},
		{"list_searched", fields{"kind": "lead", "text": private}},
		{"list_searched", fields{"kind": private, "text": private}},
		{"field_edited", fields{"kind": "lead", "field": "name", "value": private}},
		{"field_edited", fields{"kind": "lead", "field": private, "value": fields{private: private}}},
		{"record_saved", fields{"kind": "lead", "record": r}},
		{"save_refused", fields{"kind": "lead", "missing": []any{private}}},
		{"save_refused", fields{"kind": "lead", "missing": private}},
		{"record_updated", fields{"kind": "lead", "record": r}},
		{"calls_loaded", fields{"calls": []any{call, stranger}}},
		{"call_to_log", fields{"call": call}},
		{"call_to_log", fields{"call": private}},
	} {
		sends(c, e.name, e.payload)
		c.Settle()
	}
	for range tools {
		c.BeginIn("hi-IN", "This is "+private+", okay?")
		c.Settle()
	}
	c.Says("Bye from " + private)
	for _, said := range []string{"realty_crm: language", "end_call refused", "did not fit", "OnRTVI failed"} {
		if !strings.Contains(log.String(), said) {
			t.Errorf("the log misses %q", said)
		}
	}
	for _, word := range append(strings.Fields(name), number) {
		for line := range strings.Lines(log.String()) {
			if strings.Contains(line, word) {
				t.Errorf("the log holds %q: %s", word, line)
			}
		}
	}
}

func TestACallWithoutAKeyFails(t *testing.T) {
	if _, err := Brain.New(t.Context(), host.NewDeps(host.Config{}), voqalize.Identity{}); err == nil {
		t.Error("no error without an OpenAI key")
	}
}

// Nothing is generated for the app, so its names are held to the brain's here.
func TestTheAppKnowsTheNames(t *testing.T) {
	var app strings.Builder
	files, _ := filepath.Glob("../app/lib/crm/*.dart")
	for _, file := range files {
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		app.Write(text)
	}
	for _, a := range []voqalize.Action{GoTo{}, ShowLeads{}, ShowProperties{}, OpenRecord{}, NewRecord{}, SetFields{}, SaveForm{}, UpdateRecord{}, EndCall{}} {
		name := a.(interface{ ActionName() string }).ActionName()
		if !strings.Contains(app.String(), "case '"+name+"':") {
			t.Errorf("the app does not know the command %s", name)
		}
	}
	names := []string{"records_loaded", "screen_shown", "screen_synced", "list_searched", "field_edited",
		"record_saved", "save_refused", "record_updated", "calls_loaded", "call_to_log"}
	if events.Len() != len(names) {
		t.Errorf("the brain knows %d events, want %d", events.Len(), len(names))
	}
	for _, name := range names {
		if !strings.Contains(app.String(), "'"+name+"'") {
			t.Errorf("the app does not send %s", name)
		}
	}
}
