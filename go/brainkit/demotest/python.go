package demotest

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/scripted"
)

// Python is what a demo's Python brain answered: python.json, which
// demos/bin/pytable.py wrote by running that brain. An error of a port cannot be in
// it too.
type Python struct {
	Now   string
	Calls []PythonCall
}

// PythonCall is one call of the Python brain.
type PythonCall struct {
	// Now is the moment it began, where that is not the recording's.
	Now          string
	Init         json.RawMessage
	Opening      pythonTurn
	Declarations []any
	Steps        []PythonStep
}

// PythonStep is one step of a call, and what the brain did in it.
type PythonStep struct {
	// One of these is what happened; Language goes with Say.
	Say, Language string
	Idle          int
	Redial        bool
	Clock         string // the moment it is from here on
	Message       *Message
	// Replies are the model's, one for each request the brain made.
	Replies scripted.Script

	pythonTurn
	// Prompt is the system instruction, where it is not the one before.
	Prompt *string
	// Read is what the first request says after the model's last word.
	Read []string
	// Results are what the step's calls returned; nil when no later request says.
	Results []any
}

// Message is a message from the page.
type Message struct {
	Type wire.RTVIType
	// Data is a json.RawMessage in a recording, so that the brain gets the numbers as they
	// are written there: 40000 and 40000.0 are two things to Stage, and to Python.
	Data any
}

// UnmarshalJSON reads a message, and leaves its data as it is written.
func (m *Message) UnmarshalJSON(b []byte) error {
	var raw struct {
		Type wire.RTVIType
		Data json.RawMessage
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	*m = Message{Type: raw.Type}
	if raw.Data != nil {
		m.Data = raw.Data
	}
	return nil
}

type pythonTurn struct {
	Spoken     []string
	Shown      []Command
	Configured []map[string]any
	Ended      bool
}

// Load reads a python.json, and what its inputs.py returned from tables() into tables,
// which may be nil. It panics on a file it cannot read: call it for a package variable.
func Load(file []byte, tables any) Python {
	var all struct {
		Python
		Tables json.RawMessage
	}
	err := json.Unmarshal(file, &all)
	if err == nil && tables != nil {
		d := json.NewDecoder(bytes.NewReader(all.Tables))
		d.DisallowUnknownFields()
		err = d.Decode(tables)
	}
	if err != nil {
		panic(fmt.Sprintf("demotest: python.json: %v", err))
	}
	return all.Python
}

// LoadEdges reads an edges.json, what the Python functions answered where their answer
// changes, into tables: a struct with a field for each table, whose cases are arrays
// ([Case]) or objects. It panics on a file it cannot read, or that has a table the struct
// does not: call it for a package variable.
func LoadEdges(file []byte, tables any) {
	d := json.NewDecoder(bytes.NewReader(file))
	d.DisallowUnknownFields()
	if err := d.Decode(tables); err != nil {
		panic(fmt.Sprintf("demotest: edges.json: %v", err))
	}
}

// Case is one line of edges.json that is an array.
type Case []json.RawMessage

// Scan reads the case's values into those that into points at, one for each. A null
// sets a pointer to nil, and is refused for anything else that cannot be nil.
func (c Case) Scan(t testing.TB, into ...any) {
	t.Helper()
	if len(c) != len(into) {
		t.Fatalf("the case %s has %d values, want %d", c, len(c), len(into))
	}
	for i, raw := range c {
		if string(raw) == "null" {
			switch reflect.TypeOf(into[i]).Elem().Kind() {
			case reflect.Pointer, reflect.Interface, reflect.Map, reflect.Slice:
			default:
				t.Fatalf("value %d of the case %s is null, and %T cannot say so", i, c, into[i])
			}
		}
		if err := json.Unmarshal(raw, into[i]); err != nil {
			t.Fatalf("value %d of the case %s: %v", i, c, err)
		}
	}
}

// At stops the clock of [kit.Now] at a moment, RFC 3339, until it is stopped at another
// one or the test ends.
func At(t testing.TB, moment string) {
	t.Helper()
	if _, err := time.Parse(time.RFC3339, moment); err != nil {
		t.Fatal(err) // kit.Now would go on with the real time
	}
	t.Setenv("PARITY_NOW", moment)
}

// Replay plays the calls of the recording to the Go brain, and fails where it does not
// speak, show, configure, tell the model or declare what the Python brain did.
//
// One thing may differ: how a tool's refused arguments are explained, which is pydantic's
// text in Python. Go only has to refuse them too.
//
// The clock of [kit.Now] stands where it stood for Python, in each call and after each step
// that moved it.
func (p Python) Replay(t *testing.T, d Demo) {
	t.Helper()
	if len(p.Calls) == 0 {
		t.Fatal("the recording holds no calls")
	}
	for i, call := range p.Calls {
		if call.Declarations == nil {
			call.Declarations = p.Calls[0].Declarations
		}
		t.Run(fmt.Sprintf("call %d", i), func(t *testing.T) {
			At(t, cmp.Or(call.Now, p.Now))
			call.replay(t, d)
		})
	}
}

func (p PythonCall) replay(t testing.TB, d Demo) {
	var script scripted.Script
	for _, step := range p.Steps {
		script = append(script, step.Replies...)
	}
	d.Init = nil
	if len(p.Init) > 0 {
		d.Init = p.Init
	}
	c := d.Dial(t, script...)
	p.Opening.check(t, "the opening", c.Opening)

	type calls struct{ step, count, asked int }
	var made []calls
	for i, step := range p.Steps {
		name := step.name(i)
		before := len(c.Requests())
		var got Turn
		switch {
		case step.Clock != "":
			At(t, step.Clock)
		case step.Message != nil:
			c.Message(step.Message.Type, step.Message.Data)
			got = c.Settle()
		case step.Redial:
			got = c.Redial()
		case step.Idle > 0:
			got = c.Idle(step.Idle)
		default:
			c.BeginIn(step.Language, step.Say)
			got = c.Settle()
		}
		step.check(t, name, got)
		requests := c.Requests()
		if n := len(requests) - before; n != len(step.Replies) {
			t.Fatalf("%s: %d model requests, want %d", name, n, len(step.Replies))
		}
		if len(requests) > before {
			first := requests[before]
			if step.Prompt != nil {
				Diff(t, name+": the prompt", Prompt(first), *step.Prompt)
			}
			Diff(t, name+": what the model reads", strings.Join(Read(first), "\n"), strings.Join(step.Read, "\n"))
			if before == 0 {
				sameTools(t, Declarations(first), p.Declarations)
			}
		}
		if len(step.Results) > 0 {
			made = append(made, calls{i, len(step.Results), len(requests)})
		}
	}
	requests := c.Requests()
	for _, m := range made {
		name := p.Steps[m.step].name(m.step)
		if m.asked >= len(requests) {
			t.Errorf("%s: the model was not told the results", name)
			continue
		}
		got := Results(requests[m.asked])
		got = got[max(0, len(got)-m.count):]
		want := p.Steps[m.step].Results
		for i := range got {
			// The text of a refused argument is pydantic's or the Go SDK's own.
			if len(got) == len(want) && refused(want[i]) && isError(got[i]) {
				got[i] = want[i]
			}
		}
		same(t, name+": the results", got, want)
	}
}

// refused says that a result is pydantic's refusal of the tool's arguments.
func refused(result any) bool {
	text, _ := json.Marshal(result)
	return isError(result) && strings.Contains(string(text), "errors.pydantic.dev")
}

// isError says that the model is told the call failed: in an object from Gemini's
// brain, and from OpenAI's in the same object as text.
func isError(result any) bool {
	if text, ok := result.(string); ok {
		var body map[string]any
		if json.Unmarshal([]byte(text), &body) != nil {
			return false
		}
		result = body
	}
	_, ok := object(result)["error"]
	return ok
}

// name tells the step from the others in a failure.
func (s PythonStep) name(i int) string {
	what := fmt.Sprintf("%q", s.Say)
	switch {
	case s.Message != nil:
		data, _ := json.Marshal(s.Message.Data)
		what = string(s.Message.Type) + " " + string(data)
	case s.Redial:
		what = "redial"
	case s.Clock != "":
		what = "the clock at " + s.Clock
	case s.Idle > 0:
		what = fmt.Sprintf("idle %d", s.Idle)
	}
	for _, r := range s.Replies {
		for _, c := range r.Calls {
			args, _ := json.Marshal(c.Args)
			what += fmt.Sprintf(" %s(%s)", c.Name, args)
		}
	}
	return fmt.Sprintf("step %d, %s", i, what)
}

func (p pythonTurn) check(t testing.TB, name string, got Turn) {
	t.Helper()
	same(t, name+": what is spoken", got.Spoken, p.Spoken)
	same(t, name+": what is shown", got.Shown, p.Shown)
	var configured []map[string]any
	for _, c := range got.Configured {
		configured = append(configured, configuration(c))
	}
	same(t, name+": what is configured", configured, p.Configured)
	if got.Ended != p.Ended {
		t.Errorf("%s: hung up: %v, want %v", name, got.Ended, p.Ended)
	}
}

// configuration is the parts of c that are set, under Python's names.
func configuration(c wire.Config) map[string]any {
	all := map[string]any{}
	part := func(name string, isSet bool, fields func(set func(string, any))) {
		if !isSet {
			return
		}
		values := map[string]any{}
		fields(func(field string, v any) {
			if !reflect.ValueOf(v).IsZero() {
				values[field] = v
			}
		})
		all[name] = values
	}
	part("tts", c.TTS != nil, func(set func(string, any)) {
		set("voice", c.TTS.Voice)
		set("language", c.TTS.Language)
	})
	part("stt", c.STT != nil, func(set func(string, any)) {
		set("language", c.STT.Language)
		set("model", c.STT.Model)
		set("languages", c.STT.Languages)
		set("patience", c.STT.Patience)
	})
	part("idle", c.Idle != nil, func(set func(string, any)) {
		if c.Idle.Timeout != nil {
			set("timeout_ms", c.Idle.Timeout.Milliseconds())
		}
	})
	part("ack", c.Ack != nil, func(set func(string, any)) { set("enabled", c.Ack.Enabled) })
	part("redial", c.Redial != nil, func(set func(string, any)) { set("enabled", c.Redial.Enabled) })
	part("late", c.Late != nil, func(set func(string, any)) {
		set("enabled", c.Late.Enabled)
		set("text", c.Late.Text)
		if c.Late.After != nil {
			set("after_ms", c.Late.After.Milliseconds())
		}
	})
	return all
}

// sameTools compares what the model reads of the tools, the name of a tool's one parameter
// on Gemini included, which Go calls "args" until the port names it ([kit.Takes]).
func sameTools(t testing.TB, got, want []any) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("%d tools are declared, want %d", len(got), len(want))
		return
	}
	for i := range want {
		same(t, fmt.Sprintf("the declaration of %v", object(want[i])["name"]), got[i], want[i])
	}
}

// same compares two values as the JSON they are written as.
func same(t testing.TB, what string, got, want any) {
	t.Helper()
	if reflect.ValueOf(got).Len() == 0 && reflect.ValueOf(want).Len() == 0 {
		return // nil or empty
	}
	g, w := clone(got), clone(want)
	if !reflect.DeepEqual(g, w) {
		Diff(t, what, indented(g), indented(w))
	}
}

func clone(v any) (out any) {
	raw, err := json.Marshal(v)
	if err == nil {
		err = json.Unmarshal(raw, &out)
	}
	if err != nil {
		panic(err)
	}
	return out
}

// asWritten is v as the JSON it is written as, its numbers as they are in it.
func asWritten(v any) (out any) {
	raw, err := json.Marshal(v)
	if err == nil {
		d := json.NewDecoder(bytes.NewReader(raw))
		d.UseNumber()
		err = d.Decode(&out)
	}
	if err != nil {
		panic(err)
	}
	return out
}

func indented(v any) string {
	var out strings.Builder
	e := json.NewEncoder(&out)
	e.SetEscapeHTML(false)
	e.SetIndent("", " ")
	if err := e.Encode(v); err != nil {
		panic(err)
	}
	return out.String()
}

// Diff fails t when got is not want, and points at the first byte that differs: a
// prompt is too long to print.
func Diff(t testing.TB, what, got, want string) {
	t.Helper()
	if got == want {
		return
	}
	at := 0
	for at < min(len(got), len(want)) && got[at] == want[at] {
		at++
	}
	around := func(s string) string { return s[max(0, at-60):min(len(s), at+60)] }
	t.Errorf("%s differs from Python's at byte %d:\n got  …%q\n want …%q", what, at, around(got), around(want))
}
