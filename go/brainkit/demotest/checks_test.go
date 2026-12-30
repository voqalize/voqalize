package demotest

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/voqalize/voqalize-go"

	"github.com/voqalize/voqalize/go/brainkit/host"
	"github.com/voqalize/voqalize/go/brainkit/scripted"
)

// asks is a brain that answers a silence with the model.
type asks struct{ hooks }

func (b asks) OnUserIdle(ctx context.Context, s *voqalize.Session, _ voqalize.UserIdle, out voqalize.Speaker) error {
	return b.OnUserMessage(ctx, s, voqalize.UserMessage{Text: "(They are quiet.)"}, out)
}

func TestTalkingOverAnIdleTurn(t *testing.T) {
	each(t, nil, func(t *testing.T, d Demo) {
		held := scripted.Reply{Chunks: []string{"Still ", "there?"}, Hold: scripted.NewHold(1)}
		c := Inside(d, func(b *toy) voqalize.Brain { return asks{b} }).Dial(t, held, Reply("Go on."))
		c.BeginIdle(1)
		c.Hears("Still")
		c.Interrupt("Still")
		if got := c.Settle(); strings.Contains(strings.Join(got.Spoken, ""), "there?") {
			t.Errorf("a cut turn said %q", got.Spoken)
		}
		if got := c.Says("I am."); !slices.Equal(got.Spoken, []string{"Go on."}) {
			t.Errorf("the next turn said %q", got.Spoken)
		}
	})
}

// The tool has run when the user talks over the reply: the page and the model keep it.
func TestTalkingOverATurnWhoseToolHasRun(t *testing.T) {
	each(t, nil, func(t *testing.T, d Demo) {
		held := Calls("lamp", map[string]any{"on": true})
		held.Text, held.Hold = "Lighting it.", scripted.NewHoldAfterCalls(1)
		c := d.Dial(t, held, Reply("It is lit."))
		c.Begin("Light.")
		c.Sees("lamp_set")
		<-held.Hold.Reached
		c.Interrupt("Lighting")
		if got := c.Settle(); len(got.Shown) != 1 {
			t.Errorf("the page was sent %+v", got.Shown)
		}
		<-held.Hold.Abandoned
		c.Says("Well?")
	})
}

func TestTheModelReadsAPicture(t *testing.T) {
	encoded := base64.StdEncoding.EncodeToString([]byte("one"))
	const want = "[image/png, 3 bytes, sha256 7692c3ad3540bb80]Look."
	if sum := fmt.Sprintf("%x", sha256.Sum256([]byte("one"))); !strings.Contains(want, sum[:16]) {
		t.Fatal(sum)
	}
	for name, body := range map[string]map[string]any{
		"gemini": {"contents": []any{map[string]any{"role": "user", "parts": []any{
			map[string]any{"inlineData": map[string]any{"mimeType": "image/png", "data": encoded}}, map[string]any{"text": "Look."}}}}},
		"openai": {"input": []any{map[string]any{"role": "user", "content": []any{
			map[string]any{"type": "input_image", "image_url": "data:image/png;base64," + encoded}, map[string]any{"type": "input_text", "text": "Look."}}}}},
	} {
		if got := Read(scripted.Request{Body: body}); !slices.Equal(got, []string{want}) {
			t.Errorf("%s: the model reads %q", name, got)
		}
	}
}

func TestAParameterHasPythonsName(t *testing.T) {
	tool := func(parameter string) []any {
		return []any{map[string]any{"name": "lamp", "parametersJsonSchema": map[string]any{
			"properties": map[string]any{parameter: map[string]any{"type": "object"}}, "required": []any{parameter}}}}
	}
	if said := failures(t, func(t testing.TB) { sameTools(t, tool("action"), tool("action")) }); said != nil {
		t.Errorf("the same name fails: %q", said)
	}
	if failures(t, func(t testing.TB) { sameTools(t, tool("args"), tool("action")) }) == nil {
		t.Error("args passes for action")
	}
}

func TestABrainMadeWithoutAKeyFails(t *testing.T) {
	each(t, nil, func(t *testing.T, d Demo) {
		if said := failures(t, d.needsAKey); said != nil {
			t.Errorf("a brain that refuses fails: %q", said)
		}
		d.Brain.New = func(context.Context, *host.Deps, voqalize.Identity) (voqalize.Brain, error) { return nil, nil }
		if failures(t, d.needsAKey) == nil {
			t.Error("a brain that is made passes")
		}
	})
}

// speaksFor says a line when the model did not, well or in one of three wrong ways.
type speaksFor struct {
	*toy
	wrong string
}

func (b *speaksFor) OnUserMessage(ctx context.Context, s *voqalize.Session, msg voqalize.UserMessage, out voqalize.Speaker) error {
	heard := &hears{Speaker: out}
	err := b.toy.OnUserMessage(ctx, s, msg, heard)
	if err != nil || b.wrong == "never" || heard.spoke && b.wrong != "always" {
		return err
	}
	if b.wrong == "in the context" {
		b.note("Lit it.")
	}
	_, err = out.Start()
	return errors.Join(err, out.Chunk("Lit it."), out.End())
}

type hears struct {
	voqalize.Speaker
	spoke bool
}

func (h *hears) Start() (int64, error) { h.spoke = true; return h.Speaker.Start() }

// OnFinalize keeps the line, which the toy does not wait for, out of the context.
func (b *speaksFor) OnFinalize(ctx context.Context, s *voqalize.Session, fin voqalize.Finalize) error {
	if fin.Heard == "Lit it." {
		return nil
	}
	return b.toy.OnFinalize(ctx, s, fin)
}

func TestFallbackLineFindsAWrongOne(t *testing.T) {
	each(t, nil, func(t *testing.T, d Demo) {
		for _, wrong := range []string{"", "never", "always", "in the context"} {
			said := failures(t, func(t testing.TB) {
				Inside(d, func(b *toy) voqalize.Brain { return &speaksFor{toy: b, wrong: wrong} }).
					FallbackLine(t, Calls("lamp", map[string]any{"on": true}), "Lit it.")
			})
			if (said == nil) != (wrong == "") {
				t.Errorf("%q: %q", wrong, said)
			}
		}
	})
}

func TestAtOnceRunsAllOfTheWork(t *testing.T) {
	each(t, nil, func(t *testing.T, d Demo) {
		c, b := AtOnce(t, d, func(ctx context.Context, b *toy, s *voqalize.Session) []func() {
			return slices.Repeat([]func(){func() { _, _ = lamp(ctx, s, LampSet{On: true}) }}, 7)
		})
		for range 2 {
			if got := c.Says("Go.").Shown; len(got) != 7 || got[0].Turn == 0 {
				t.Errorf("the page was sent %+v", got)
			}
		}
		if b == nil || b.greet != "Hello." || len(c.Requests()) != 0 {
			t.Errorf("the brain is %+v, and asked the model %d times", b, len(c.Requests()))
		}
	})
}

func TestHoldLogStopsAtTheFirst(t *testing.T) {
	before := slog.Default()
	t.Run("held", func(t *testing.T) {
		h := HoldLog(t, "here")
		over := make(chan struct{})
		go func() { slog.Info("elsewhere"); slog.Info("here"); close(over) }()
		<-h.Reached
		slog.Info("here") // a second one goes on
		select {
		case <-over:
			t.Error("the first was not held")
		default:
		}
		close(h.Release)
		<-over
	})
	if slog.Default() != before {
		t.Error("the logger is not put back")
	}
}

// ─── The log ─────────────────────────────────────────────────────────────────

// leaky is a brain that logs something it should not.
type leaky struct {
	hooks
	words, page, heard func(context.Context, string)
}

func (b leaky) OnUserMessage(ctx context.Context, s *voqalize.Session, msg voqalize.UserMessage, out voqalize.Speaker) error {
	if b.words != nil {
		b.words(ctx, msg.Text)
	}
	return b.hooks.OnUserMessage(ctx, s, msg, out)
}

func (b leaky) OnRTVI(ctx context.Context, s *voqalize.Session, msg voqalize.RTVIMessage) error {
	if b.page != nil {
		b.page(ctx, string(msg.Data))
	}
	_, _ = events.Parse(ctx, msg)
	return b.hooks.OnRTVI(ctx, s, msg)
}

func (b leaky) OnFinalize(ctx context.Context, s *voqalize.Session, fin voqalize.Finalize) error {
	if b.heard != nil {
		b.heard(ctx, fin.Heard)
	}
	return b.hooks.OnFinalize(ctx, s, fin)
}

type Tapped struct {
	Times int `json:"times"`
}

var events = func() *voqalize.AppEvents {
	all, err := voqalize.NewAppEvents(Tapped{})
	if err != nil {
		panic(err)
	}
	return all
}()

var logRuns atomic.Int64

func TestLogsNoWordsFindsThem(t *testing.T) {
	const file = `{"now": "2026-12-08T05:00:00+00:00", "tables": {}, "calls": [{"init": {"name": "A"}, "steps": [
		{"say": "Light.", "replies": [{"calls": [{"name": "lamp", "args": {"on": true}}]}]},
		{"message": {"type": "ui-event", "data": {"event": "tapped", "payload": {"times": 1}}}, "replies": []},
		{"redial": true, "replies": []},
		{"say": "Bye.", "replies": [{"text": "Bye."}], "ended": true},
		{"idle": 2, "replies": []}]}]}`
	log := func(level slog.Level, value func(string) any) func(context.Context, string) {
		return func(ctx context.Context, text string) { slog.Log(ctx, level, "toy: it was said", "text", value(text)) }
	}
	as := func(text string) any { return text }
	pointer := func(text string) any { return &text }
	each(t, nil, func(t *testing.T, d Demo) {
		sdk := []string{SDKRefusedCall, SDKUnknownEvent, SDKRefusedEvent}
		if strings.Contains(t.Name(), "/openai") {
			sdk[0] = SDKUnknownArgument
		}
		run := func(t *testing.T, b leaky, known ...string) (said []string) {
			// A test runs the check once in a process, so each run has a name of its own.
			t.Run(fmt.Sprint(logRuns.Add(1)), func(t *testing.T) {
				python := Load([]byte(file), nil)
				said = failures(t, func(t testing.TB) {
					python.LogsNoWords(t, Inside(d, func(made *toy) voqalize.Brain { b.hooks = made; return b }), known...)
				})
			})
			return said
		}
		if said := run(t, leaky{}, sdk...); said != nil {
			t.Errorf("a brain that logs nothing fails: %q", said)
		}
		for i, line := range sdk {
			rest := slices.Delete(slices.Clone(sdk), i, i+1)
			if run(t, leaky{}, rest...) == nil {
				t.Errorf("no failure for a refusal: %s", line)
			}
		}
		for name, b := range map[string]leaky{
			"the user's words":    {words: log(slog.LevelInfo, as)},
			"on debug":            {words: log(slog.LevelDebug, as)},
			"behind a pointer":    {words: log(slog.LevelInfo, pointer)},
			"in capitals":         {words: log(slog.LevelInfo, func(s string) any { return strings.ToUpper(strings.ReplaceAll(s, number, "")) })},
			"the page's data":     {page: log(slog.LevelInfo, as)},
			"what the brain said": {heard: log(slog.LevelInfo, as)},
			"a line of the brain's own, with nobody's name": {heard: func(ctx context.Context, text string) {
				if text == "Still there?" {
					slog.InfoContext(ctx, "toy: said "+text)
				}
			}},
		} {
			said := run(t, b, sdk...)
			if len(said) == 0 || !strings.Contains(said[0], "toy: ") {
				t.Errorf("%s: %q", name, said)
			}
		}
	})
}

func TestSpoiledChangesOnePlaceEach(t *testing.T) {
	var v any
	if err := json.Unmarshal([]byte(`{"a": "x", "b": [1, {"c": true}], "d": []}`), &v); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range spoiled(v, "") {
		raw, _ := json.Marshal(c.value)
		got = append(got, strings.NewReplacer(private, "P", string(bigNumber), "N").Replace(string(raw)))
	}
	slices.Sort(got)
	want := []string{
		`{"P":"P","a":"x","b":[1,{"c":true}],"d":[]}`,
		`{"a":"P","b":[1,{"c":true}],"d":[]}`,
		`{"a":"x","b":["P",{"c":true}],"d":[]}`,
		`{"a":"x","b":[N,{"c":true}],"d":[]}`,
		`{"a":"x","b":[1,{"P":"P","c":true}],"d":[]}`,
		`{"a":"x","b":[1,{"c":"P"}],"d":[]}`,
		`{"a":"x","b":[1,{"c":true}],"d":"P"}`,
		`{"a":"x","b":[1,{"c":true}],"d":["P"]}`,
	}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
