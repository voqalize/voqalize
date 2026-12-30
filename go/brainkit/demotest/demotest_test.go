package demotest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/gemini"
	"github.com/voqalize/voqalize-go/openai"
	"github.com/voqalize/voqalize-go/voice"
	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/host"
	"github.com/voqalize/voqalize/go/brainkit/kit"
	"github.com/voqalize/voqalize/go/brainkit/scripted"
)

// The toy brain of these tests, once on each provider: a tool, a note for a page's
// message, a nudge, and hanging up when the farewell was heard.

type toy struct {
	hooks
	note  func(string)
	bye   string
	boom  bool
	greet string

	started func(*voqalize.Session)
}

type LampSet struct {
	On bool `json:"on" jsonschema:"Whether it is lit."`
}

func (LampSet) ActionName() string { return "lamp_set" }

func lamp(_ context.Context, s *voqalize.Session, set LampSet) (string, error) {
	return fmt.Sprintf("{'on': %v}", set.On), s.Dispatch(set)
}

func tools() []voice.Tool { return []voice.Tool{voice.NewTool("lamp", "Light the lamp.", lamp)} }

func newToy(edit func(*toy)) func(b hooks, note func(string)) voqalize.Brain {
	return func(b hooks, note func(string)) voqalize.Brain {
		t := &toy{hooks: b, note: note, bye: "Bye.", greet: "Hello."}
		edit(t)
		return t
	}
}

func (b *toy) OnSessionStart(ctx context.Context, s *voqalize.Session) error {
	if b.started != nil {
		b.started(s)
	}
	return nil
}

func (b *toy) Greet(context.Context, *voqalize.Session) (string, error) { return b.greet, nil }

func (b *toy) OnUserMessage(ctx context.Context, s *voqalize.Session, msg voqalize.UserMessage, out voqalize.Speaker) error {
	if b.boom {
		panic("boom")
	}
	return b.hooks.OnUserMessage(ctx, s, msg, out)
}

func (b *toy) OnUserIdle(ctx context.Context, s *voqalize.Session, idle voqalize.UserIdle, out voqalize.Speaker) error {
	if idle.Level < 2 {
		return nil
	}
	_, err := out.Start()
	return errors.Join(err, out.Chunk("Still there?"), out.End())
}

func (b *toy) OnRTVI(ctx context.Context, s *voqalize.Session, msg voqalize.RTVIMessage) error {
	b.note("[The page said " + string(msg.Data) + "]")
	language := "hi"
	return s.Configure(ctx, wire.Config{TTS: &wire.TTSConfig{Language: &language}, STT: &wire.STTConfig{Language: &language}})
}

func (b *toy) OnFinalize(ctx context.Context, s *voqalize.Session, fin voqalize.Finalize) error {
	if fin.Heard == b.bye {
		s.End("bye")
	}
	return b.hooks.OnFinalize(ctx, s, fin)
}

// each runs a test with the toy on Gemini and on OpenAI.
func each(t *testing.T, edit func(*toy), run func(t *testing.T, d Demo)) {
	if edit == nil {
		edit = func(*toy) {}
	}
	made := newToy(edit)
	t.Run("gemini", func(t *testing.T) {
		run(t, Demo{Model: scripted.NewGemini, Brain: host.Brain{Name: "toy", New: func(_ context.Context, deps *host.Deps, _ voqalize.Identity) (voqalize.Brain, error) {
			client, err := deps.Gemini()
			if err != nil {
				return nil, err
			}
			b := gemini.New(client.Models, gemini.Options{SystemInstruction: "Be brief.", Tools: tools})
			return made(b, b.AppendNote), nil
		}}})
	})
	t.Run("openai", func(t *testing.T) {
		run(t, Demo{Model: scripted.NewOpenAI, Brain: host.Brain{Name: "toy", New: func(_ context.Context, deps *host.Deps, _ voqalize.Identity) (voqalize.Brain, error) {
			client, err := deps.OpenAI()
			if err != nil {
				return nil, err
			}
			b := openai.New(&client.Responses, openai.Options{SystemInstruction: "Be brief.", Model: "gpt-5.5", Tools: tools})
			return made(b, b.AppendNote), nil
		}}})
	})
}

// result is what the model reads of a tool's answer: OpenAI is sent it in JSON.
func result(t *testing.T, answer string) string {
	if strings.Contains(t.Name(), "/openai") {
		return `{"result":"` + answer + `"}`
	}
	return answer
}

func TestACall(t *testing.T) {
	each(t, nil, func(t *testing.T, d Demo) {
		lit := Calls("lamp", map[string]any{"on": true})
		lit.Text = "Lit."
		c := d.Dial(t, lit, Reply("You're welcome."), Reply("Bye."))
		if !slices.Equal(c.Opening.Spoken, []string{"Hello."}) {
			t.Errorf("it opens with %+v", c.Opening)
		}
		got := c.Says("Light, please.")
		if !slices.Equal(got.Spoken, []string{"Lit."}) || len(got.Shown) != 1 || got.Shown[0].Command != "lamp_set" || got.Shown[0].Payload["on"] != true {
			t.Errorf("the first turn was %+v", got)
		}
		if got := c.Idle(1); len(got.Spoken) != 0 {
			t.Errorf("a first silence gets %q", got.Spoken)
		}
		if got := c.Idle(2); !slices.Equal(got.Spoken, []string{"Still there?"}) {
			t.Errorf("a second silence gets %q", got.Spoken)
		}
		c.Message(wire.RTVITypeUIEvent, map[string]any{"tap": 1})
		if got := c.Settle(); len(got.Configured) != 1 || *got.Configured[0].TTS.Language != "hi" {
			t.Errorf("the message got %+v", got)
		}
		c.Says("Thanks.")
		if got := c.Says("Goodbye."); !got.Ended {
			t.Error("the brain hung up when its farewell was heard, and the turn does not say so")
		}

		asked := c.Requests()
		if got := Prompt(asked[0]); got != "Be brief." {
			t.Errorf("the prompt is %q", got)
		}
		if got := Declarations(asked[0]); len(got) != 1 || object(got[0])["name"] != "lamp" {
			t.Errorf("the tools are %v", got)
		}
		if got := Results(asked[1]); !slices.Equal(got, []any{result(t, "{'on': true}")}) {
			t.Errorf("the results are %q", got)
		}
		if got := Read(asked[1]); !slices.Equal(got, []string{`[The page said {"tap": 1}]`, "Thanks."}) {
			t.Errorf("the model reads %q", got)
		}
		if got := Conversation(asked[1]); !strings.Contains(got, "Lit.") {
			t.Errorf("the conversation is %q", got)
		}
	})
}

func TestTalkingOverATurn(t *testing.T) {
	each(t, nil, func(t *testing.T, d Demo) {
		held := scripted.Reply{Chunks: []string{"One. ", "Two. ", "Three."}, Hold: scripted.NewHold(2)}
		c := d.Dial(t, held, Reply("Sorry."))
		c.Begin("Count.")
		c.Hears("Two.")
		c.Interrupt("One.")
		if got := c.Settle(); strings.Contains(strings.Join(got.Spoken, ""), "Three.") {
			t.Errorf("a cut turn said %q", got.Spoken)
		}
		if got := c.Says("Stop."); !slices.Equal(got.Spoken, []string{"Sorry."}) {
			t.Errorf("the next turn said %q", got.Spoken)
		}
		if got := Conversation(c.Requests()[1]); !strings.Contains(got, "One.") || strings.Contains(got, "Two.") {
			t.Errorf("the model believes %q", got)
		}
	})
}

func TestAHookThatPanicsEndsItsStep(t *testing.T) {
	each(t, func(b *toy) { b.boom = true }, func(t *testing.T, d Demo) {
		if got := d.Dial(t).Says("Hi."); len(got.Spoken) != 0 {
			t.Errorf("it said %q", got.Spoken)
		}
	})
}

func TestABrainThatOpensSilently(t *testing.T) {
	each(t, func(b *toy) { b.greet = "" }, func(t *testing.T, d Demo) {
		if got := d.Dial(t).Opening; len(got.Spoken) != 0 {
			t.Errorf("it opens with %q", got.Spoken)
		}
	})
}

// A brain that remembers its calls tells a redial from a new one by the session.
func TestARedialHasTheSessionOfItsCall(t *testing.T) {
	each(t, nil, func(t *testing.T, d Demo) {
		var ids []string
		made := d.Brain.New
		d.Brain.New = func(ctx context.Context, deps *host.Deps, id voqalize.Identity) (voqalize.Brain, error) {
			b, err := made(ctx, deps, id)
			b.(*toy).started = func(s *voqalize.Session) { ids = append(ids, s.ID()) }
			return b, err
		}
		d.Dial(t)
		held := scripted.Reply{Chunks: []string{"One. ", "Two."}, Hold: scripted.NewHold(1)}
		c := d.Dial(t, held, Reply("Hello again."))
		c.Begin("Count.")
		c.Hears("One.")
		if got := c.Redial(); !slices.Equal(got.Spoken, []string{"Hello."}) {
			t.Errorf("the new brain opens with %q", got.Spoken)
		}
		if got := c.Says("Hi."); !slices.Equal(got.Spoken, []string{"Hello again."}) {
			t.Errorf("the new brain says %q", got.Spoken)
		}
		if len(ids) != 3 || ids[0] == ids[1] || ids[1] != ids[2] {
			t.Errorf("the sessions are %q", ids)
		}
	})
}

func TestToyConforms(t *testing.T) {
	each(t, func(b *toy) { b.bye = "" }, func(t *testing.T, d Demo) { d.Conformance(t) })
}

// ─── What makes a test fail ──────────────────────────────────────────────────

// failing stands in for the T of a test that is to fail.
type failing struct {
	testing.TB
	cleanup []func()
	said    []string
}

func (f *failing) Helper()                        {}
func (f *failing) Cleanup(fn func())              { f.cleanup = append(f.cleanup, fn) }
func (f *failing) Errorf(format string, a ...any) { f.said = append(f.said, fmt.Sprintf(format, a...)) }
func (f *failing) Error(a ...any)                 { f.said = append(f.said, fmt.Sprint(a...)) }
func (f *failing) Fatalf(format string, a ...any) {
	f.Errorf(format, a...)
	runtime.Goexit()
}
func (f *failing) Fatal(a ...any) { f.Fatalf("%s", fmt.Sprint(a...)) }

// failures are what run reports.
func failures(t *testing.T, run func(testing.TB)) []string {
	f := &failing{TB: t}
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer func() {
			for _, fn := range slices.Backward(f.cleanup) {
				fn()
			}
		}()
		run(f)
	}()
	<-done
	return f.said
}

// The model's server is asked for its verdict without the test doing it.
func TestAScriptThatDoesNotFitFails(t *testing.T) {
	each(t, nil, func(t *testing.T, d Demo) {
		for what, run := range map[string]func(t testing.TB){
			"a reply nobody asked for": func(t testing.TB) { d.Dial(t, Reply("Unused.")) },
			"one request too many":     func(t testing.TB) { d.Dial(t).Says("Hi.") },
			"other words": func(t testing.TB) {
				d.Dial(t, scripted.Reply{Match: "Bye", Text: "Bye."}).Says("Hi.")
			},
			"a tool that is not there": func(t testing.TB) { d.Dial(t, Calls("bulb", nil)).Says("Hi.") },
		} {
			if failures(t, run) == nil {
				t.Errorf("%s: no failure", what)
			}
		}
	})
}

// recorded is what the toy does, as pytable.py would have written it.
const recorded = `{"now": "2026-12-08T05:00:00+00:00", "tables": {}, "calls": [{
	"init": {"a": 1},
	"opening": {"spoken": ["Hello."]},
	"steps": [
		{"say": "Light.", "replies": [{"calls": [{"name": "lamp", "args": {"on": true}}]}],
			"shown": [{"command": "lamp_set", "payload": {"on": true}, "turn": 2}],
			"read": ["Light."], "prompt": "Be brief.", "results": ["{'on': true}"]},
		{"idle": 2, "replies": [], "spoken": ["Still there?"]},
		{"message": {"type": "ui-event", "data": "tap"}, "replies": [],
			"configured": [{"tts": {"language": "hi"}, "stt": {"language": "hi", "languages": ["hi"]}}]},
		{"say": "Goodbye.", "replies": [{"text": "Bye."}], "spoken": ["Bye."], "ended": true,
			"read": ["[The page said \"tap\"]", "Goodbye."]},
		{"redial": true, "replies": [], "spoken": ["Hello."]}
	]}]}`

func TestReplayFindsEveryDifference(t *testing.T) {
	each(t, nil, func(t *testing.T, d Demo) {
		// The declarations are the provider's own: take the Go brain's.
		c := d.Dial(t, Reply("Hi."))
		c.Says("Hi.")
		declared, _ := json.Marshal(Declarations(c.Requests()[0]))
		file := strings.Replace(recorded, `"init"`, `"declarations": `+string(declared)+`, "init"`, 1)
		answer, _ := json.Marshal(result(t, "{'on': true}"))
		file = strings.Replace(file, `"{'on': true}"`, string(answer), 1)
		replay := func(file string) []string {
			python := Load([]byte(file), nil)
			return failures(t, func(t testing.TB) { python.Calls[0].replay(t, d) })
		}
		if said := replay(file); said != nil {
			t.Fatalf("the recording itself fails: %q", said)
		}
		for _, change := range [][2]string{
			{`["Hello."]`, `["Hullo."]`},
			{`"redial": true, "replies": [], "spoken": ["Hello."]`, `"redial": true, "replies": []`},
			{`"payload": {"on": true}`, `"payload": {"on": false}`},
			{`, "turn": 2}`, `}`},
			{`"shown": [{"command": "lamp_set"`, `"shown": [{"command": "lamp"`},
			{`"read": ["Light."]`, `"read": ["Lights."]`},
			{`"prompt": "Be brief."`, `"prompt": "Be brief"`},
			{`{'on': true}`, `{'on': True}`},
			{`"spoken": ["Still there?"]`, `"spoken": []`},
			{`"languages": ["hi"]`, `"languages": ["en"]`},
			{`{"tts": {"language": "hi"}, `, `{`},
			{`"ended": true,`, ``},
			{`[The page`, `[A page`},
			{`Light the lamp.`, `Light a lamp.`},
			{`"idle": 2, "replies": []`, `"idle": 2, "replies": [{"text": "?"}]`},
		} {
			wrong := strings.Replace(file, change[0], change[1], 1)
			if wrong == file {
				t.Fatalf("%s is not in the recording", change[0])
			}
			if replay(wrong) == nil {
				t.Errorf("%s for %s: no failure", change[1], change[0])
			}
		}
	})
}

// The page's numbers reach the brain as the recording has them. The toy tells the model the
// data it got.
func TestReplaySendsNumbersAsTheyAreWritten(t *testing.T) {
	const data = `{"price": 40000, "rate": 90.0, "list": [1, 2.5], "id": 9007199254740993}`
	quoted, _ := json.Marshal("[The page said " + data + "]")
	file := `{"calls": [{"opening": {"spoken": ["Hello."]}, "steps": [
		{"message": {"type": "ui-event", "data": ` + data + `}, "replies": [],
			"configured": [{"tts": {"language": "hi"}, "stt": {"language": "hi", "languages": ["hi"]}}]},
		{"say": "Hi.", "replies": [{"text": "Hi."}], "spoken": ["Hi."], "read": [` + string(quoted) + `, "Hi."]}
	]}]}`
	each(t, nil, func(t *testing.T, d Demo) {
		call := Load([]byte(file), nil).Calls[0]
		c := d.Dial(t, Reply("Hi."))
		c.Says("Hi.")
		call.Declarations = Declarations(c.Requests()[0])
		call.replay(t, d)
	})
	changed := asWritten(json.RawMessage(data))
	if raw, _ := json.Marshal(changed); string(raw) != `{"id":9007199254740993,"list":[1,2.5],"price":40000,"rate":90.0}` {
		t.Errorf("the log check would send %s", raw)
	}
}

func TestRefusals(t *testing.T) {
	const theirs = "1 validation error for LampSet\n  see https://errors.pydantic.dev/2.13/v/missing"
	inText := func(text string) string { b, _ := json.Marshal(map[string]string{"error": text}); return string(b) }
	for _, c := range []struct {
		result            any
		isError, byPython bool
	}{
		{map[string]any{"error": theirs}, true, true},
		{inText(theirs), true, true},
		{map[string]any{"error": "on: missing"}, true, false},
		{inText("on: missing"), true, false},
		{theirs, false, false},
		{`{"result":"fine"}`, false, false},
		{"{'on': true}", false, false},
	} {
		if isError(c.result) != c.isError || refused(c.result) != c.byPython {
			t.Errorf("%v is read as an error: %v, refused by pydantic: %v", c.result, isError(c.result), refused(c.result))
		}
	}
}

func TestNamedSetsAreWrittenInPlace(t *testing.T) {
	const page = "export interface Paint {\n  color: 'red' | 'blue';\n  all: ('red' | 'blue')[];\n  one: 'x' | null;\n}\n"
	const brain = "/** Colors. */\nexport type Color = 'red' | 'blue';\n\nexport type One = 'x';\n\n" +
		"export interface Paint {\n  color: Color;\n  all: Color[];\n  one: One | null;\n}\n"
	if got := inlineSets(brain, page); got != page {
		t.Errorf("got\n%s\nwant\n%s", got, page)
	}
	if got := inlineSets(strings.Replace(brain, "'blue'", "'green'", 1), page); got == page {
		t.Error("another set reads the same")
	}
}

// A recording may say that a call began at another moment, and that the clock moved in it.
func TestReplayMovesTheClock(t *testing.T) {
	var at []string
	recording := Load([]byte(`{"now": "2026-12-08T05:00:00+00:00", "calls": [
		{"opening": {"spoken": ["Hello."]}, "declarations": [], "steps": []},
		{"now": "2026-12-08T18:30:00+00:00", "opening": {"spoken": ["Hello."]}, "declarations": [], "steps": [
			{"clock": "2026-12-09T00:00:00+00:00"}, {"message": {"type": "ui-event", "data": {}}}]}
	]}`), nil)
	d := Demo{Model: scripted.NewGemini, Brain: host.Brain{Name: "clock", New: func(_ context.Context, deps *host.Deps, _ voqalize.Identity) (voqalize.Brain, error) {
		client, err := deps.Gemini()
		if err != nil {
			return nil, err
		}
		b := gemini.New(client.Models, gemini.Options{SystemInstruction: "Be brief."})
		return clocked{b, &at}, nil
	}}}
	recording.Replay(t, d)
	want := []string{"2026-12-08T05:00:00Z", "2026-12-08T18:30:00Z", "2026-12-09T00:00:00Z"}
	if !slices.Equal(at, want) {
		t.Errorf("the brain began and heard the page at %q, want %q", at, want)
	}
}

func TestLoadEdges(t *testing.T) {
	var edges struct{ Words []Case }
	LoadEdges([]byte(`{"words": [["a", null, 1.5], ["b", 2, 3]]}`), &edges)
	var word string
	var limit *int
	var share float64
	edges.Words[0].Scan(t, &word, &limit, &share)
	if word != "a" || limit != nil || share != 1.5 {
		t.Errorf("read %q, %v, %v", word, limit, share)
	}
	defer func() {
		if recover() == nil {
			t.Error("a table nobody reads is not refused")
		}
	}()
	LoadEdges([]byte(`{"numbers": []}`), &edges)
}

// clocked notes the time when a call begins, and when the page says something.
type clocked struct {
	hooks
	at *[]string
}

func (b clocked) Greet(context.Context, *voqalize.Session) (string, error) {
	*b.at = append(*b.at, kit.Now().UTC().Format(time.RFC3339))
	return "Hello.", nil
}

func (b clocked) OnRTVI(context.Context, *voqalize.Session, voqalize.RTVIMessage) error {
	*b.at = append(*b.at, kit.Now().UTC().Format(time.RFC3339))
	return nil
}
