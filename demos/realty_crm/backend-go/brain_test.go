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
	"testing"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/voice"
	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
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

func TestTheBrainSaysWhatTheModelDidNot(t *testing.T) {
	demo.FallbackLine(t, demotest.Calls("go_to", fields{"screen": "leads"}), "Here you go.")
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

// rush is what turns that overlap may call at once.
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
	c, b := demotest.AtOnce(t, demo, func(ctx context.Context, b *brain, s *voqalize.Session) (work []func()) {
		tools := map[string]voice.Tool{}
		for _, tool := range b.tools() {
			tools[tool.Name] = tool
		}
		for _, call := range slices.Concat(rush, rush) {
			work = append(work, func() { _, _ = tools[call.tool].Call(ctx, s, json.RawMessage(call.args)) })
		}
		return work
	})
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

// A refused change of language leaves the call as it was, as in Python: the turn is answered
// in English, with the English prompt, and the next Hindi one asks again.
func TestARefusedLanguageLeavesTheCall(t *testing.T) {
	quietLog(t)
	d := demo
	d.Refuse = func(c wire.Config) string {
		if *c.TTS.Language == hindi {
			return "no such voice"
		}
		return ""
	}
	c := d.Dial(t, demotest.Reply("Sure."), demotest.Reply("Yes."))
	for i, says := range []string{"Mujhe Pune ke leads dikhao.", "Haan wahi dikhao na."} {
		c.BeginIn(hindi, says)
		got := c.Settle()
		if len(got.Configured) != 1 || *got.Configured[0].TTS.Language != hindi || len(got.Spoken) != 1 {
			t.Errorf("%q: configured %v and spoke %q, want Hindi asked for and one reply", says, got.Configured, got.Spoken)
		}
		if !strings.HasSuffix(demotest.Prompt(c.Requests()[i]), inEnglish) {
			t.Error("the prompt has left English, and the voice has not")
		}
	}
}
