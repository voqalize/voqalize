package kit

import (
	"context"
	"encoding/json"
	"errors"
	"iter"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/openai/openai-go/v4/option"
	"github.com/openai/openai-go/v4/packages/ssestream"
	"github.com/openai/openai-go/v4/responses"
	"google.golang.org/genai"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/gemini"
	"github.com/voqalize/voqalize-go/openai"
	"github.com/voqalize/voqalize-go/voice"
	"github.com/voqalize/voqalize-go/wire"
)

// ─── Alone: against what Python said ──────────────────────────────────────────

// voiceOf records what is spoken through it, a string per unit.
type voiceOf struct {
	units []string
	cut   error // what Start answers, when set
}

func (v *voiceOf) Start() (int64, error) {
	if v.cut != nil {
		return 0, v.cut
	}
	v.units = append(v.units, "")
	return int64(len(v.units)), nil
}

func (v *voiceOf) Chunk(text string) error { v.units[len(v.units)-1] += text; return nil }
func (v *voiceOf) End() error              { return nil }

func speak(out voqalize.Speaker, text string) error {
	if _, err := out.Start(); err != nil {
		return err
	}
	if err := out.Chunk(text); err != nil {
		return err
	}
	return out.End()
}

// sayer is all a FallbackLine touches of a brain.
type sayer struct {
	lines []string
	opts  []voice.SayLineOptions
}

func (s *sayer) SayLine(out voqalize.Speaker, line string, opts voice.SayLineOptions) error {
	s.lines, s.opts = append(s.lines, line), append(s.opts, opts)
	return speak(out, line)
}

// script is a stretch of a turn: ["land", lines...] and ["say", text] steps.
func script(steps [][]string) Turn {
	return func(ctx context.Context, out voqalize.Speaker) error {
		for _, step := range steps {
			if step[0] == "land" {
				Landed(ctx, step[1:]...)
			} else if err := speak(out, step[1]); err != nil {
				return err
			}
		}
		return nil
	}
}

func TestFallbackLineMatchesPython(t *testing.T) {
	captureLog(t)
	t.Setenv("BRAINKIT_DETERMINISTIC", "1") // as the table's own random.choice
	calls := table[[][]struct {
		Turn  [][]string
		Again [][]string // null: the brain passes none
		Heard []string
		Line  []string
	}](t, "fallback")
	atLeast(t, "fallback", calls, 400)
	for i, turns := range calls {
		var fallback FallbackLine
		b := &sayer{}
		for j, turn := range turns {
			var again Turn
			if turn.Again != nil {
				again = script(turn.Again)
			}
			out, before := &voiceOf{}, len(b.lines)
			if err := fallback.SpeakIfSilent(t.Context(), b, out, script(turn.Turn), again); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(out.units, turn.Heard) || !slices.Equal(b.lines[before:], turn.Line) {
				t.Errorf("call %d, turn %d %v: heard %q, lines %q; Python %q, %q",
					i, j, turn.Turn, out.units, b.lines[before:], turn.Heard, turn.Line)
			}
		}
		if slices.ContainsFunc(b.opts, func(o voice.SayLineOptions) bool { return o.Remember }) {
			t.Errorf("call %d: a line was to be remembered", i)
		}
	}
}

func TestTheLineSaidLastIsNotSaidAgain(t *testing.T) {
	captureLog(t)
	for _, env := range []string{"", "0", "true"} { // only "1" fixes the choice
		t.Setenv("BRAINKIT_DETERMINISTIC", env)
		var fallback FallbackLine
		b := &sayer{}
		lines := []string{"One.", "Two.", "Three."}
		for range 300 {
			if err := fallback.SpeakIfSilent(t.Context(), b, &voiceOf{}, script([][]string{append([]string{"land"}, lines...)}), nil); err != nil {
				t.Fatal(err)
			}
		}
		follows := map[[2]string]bool{}
		for i := 1; i < len(b.lines); i++ {
			follows[[2]string{b.lines[i-1], b.lines[i]}] = true
			if b.lines[i] == b.lines[i-1] {
				t.Fatalf("%q was said twice running", b.lines[i])
			}
		}
		// 1 in 2^49 or so to miss one of the six by chance.
		if len(follows) != 6 {
			t.Errorf("BRAINKIT_DETERMINISTIC=%q: the choice is not random: %v", env, follows)
		}
	}
}

func TestLandedOutsideATurnDoesNothing(t *testing.T) {
	Landed(t.Context(), "Here it is.")
}

// Landed keeps the lines, not the caller's slice.
func TestLandedCopiesItsLines(t *testing.T) {
	captureLog(t)
	out := &voiceOf{}
	lines := []string{"Here it is."}
	err := new(FallbackLine).SpeakIfSilent(t.Context(), &sayer{}, out, func(ctx context.Context, _ voqalize.Speaker) error {
		Landed(ctx, lines...)
		lines[0] = "changed"
		return nil
	}, nil)
	if err != nil || !slices.Equal(out.units, []string{"Here it is."}) {
		t.Errorf("heard %q, %v", out.units, err)
	}
}

// Two turns of one brain in flight at once, step by step: each keeps its own lines.
func TestOverlappingTurnsKeepTheirOwnLines(t *testing.T) {
	captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		var fallback FallbackLine
		b := struct{ lockedSayer }{}
		silent, spoken, acted := &voiceOf{}, &voiceOf{}, &voiceOf{}
		landed, finish := make(chan struct{}), make(chan struct{})
		run := func(out voqalize.Speaker, turn Turn) {
			Go(t.Context(), "turn", func(ctx context.Context) {
				if err := fallback.SpeakIfSilent(ctx, &b, out, turn, nil); err != nil {
					t.Error(err)
				}
			})
		}
		run(silent, func(context.Context, voqalize.Speaker) error { <-landed; <-finish; return nil })
		run(spoken, func(ctx context.Context, out voqalize.Speaker) error {
			<-landed
			Landed(ctx, "Spoken turn's line.")
			<-finish
			return speak(out, "It's open.")
		})
		run(acted, func(ctx context.Context, _ voqalize.Speaker) error {
			Landed(ctx, "Here it is.")
			close(landed)
			<-finish
			return nil
		})
		synctest.Wait()
		close(finish)
		synctest.Wait()
		if len(silent.units) > 0 || !slices.Equal(spoken.units, []string{"It's open."}) || !slices.Equal(acted.units, []string{"Here it is."}) {
			t.Errorf("heard %q, %q and %q", silent.units, spoken.units, acted.units)
		}
	})
}

// One turn's tools may land from goroutines of their own, while the turn ends.
func TestLandedFromSeveralGoroutines(t *testing.T) {
	const n = 100
	record := &landings{}
	ctx := context.WithValue(t.Context(), landedKey{}, record)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for range n {
		wg.Go(func() { <-start; Landed(ctx, "Here it is.") })
		wg.Go(func() { <-start; record.last() })
	}
	close(start)
	wg.Wait()
	if len(record.calls) != n {
		t.Errorf("%d of %d landings kept", len(record.calls), n)
	}
}

// Turns that end together choose one after the other. With two lines to choose from
// that means they alternate, so each is said as often.
func TestLinesPickedFromSeveralGoroutines(t *testing.T) {
	const n = 100
	var fallback FallbackLine
	var wg sync.WaitGroup
	start := make(chan struct{})
	said := make(chan string, n)
	for range n {
		wg.Go(func() { <-start; said <- fallback.pick([]string{"One.", "Two."}) })
	}
	close(start)
	wg.Wait()
	close(said)
	count := map[string]int{}
	for line := range said {
		count[line]++
	}
	if count["One."] != n/2 || count["Two."] != n/2 {
		t.Errorf("picked %v", count)
	}
}

type lockedSayer struct {
	mu sync.Mutex
	sayer
}

func (s *lockedSayer) SayLine(out voqalize.Speaker, line string, opts voice.SayLineOptions) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sayer.SayLine(out, line, opts)
}

// A turn that failed or was cut is not a silent one.
func TestNoLineAfterAnErrorOrABargeIn(t *testing.T) {
	log := captureLog(t)
	broken := errors.New("the model's stream broke")
	land := script([][]string{{"land", "Here it is."}})
	ctx, cut := context.WithCancel(t.Context())
	fails := func(context.Context, voqalize.Speaker) error { return broken }
	cuts := func(ctx context.Context, out voqalize.Speaker) error { cut(); return land(ctx, out) }
	for _, c := range []struct {
		name        string
		ctx         context.Context
		turn, again Turn
		out         voiceOf
		want        error
		asked       int
	}{
		{name: "turn fails", ctx: t.Context(), turn: func(ctx context.Context, out voqalize.Speaker) error {
			return errors.Join(land(ctx, out), broken)
		}, want: broken},
		{name: "again fails", ctx: t.Context(), turn: land, again: fails, want: broken},
		{name: "again is cut", ctx: ctx, turn: land, again: cuts, want: context.Canceled},
		{name: "turn is cut", ctx: ctx, turn: cuts, want: context.Canceled}, // cut already, above
		{name: "the line is cut", ctx: t.Context(), turn: land, out: voiceOf{cut: context.Canceled}, want: context.Canceled, asked: 1},
	} {
		b := &sayer{}
		err := new(FallbackLine).SpeakIfSilent(c.ctx, b, &c.out, c.turn, c.again)
		if !errors.Is(err, c.want) || len(b.lines) != c.asked || len(c.out.units) > 0 {
			t.Errorf("%s: %v, asked for %q, heard %q", c.name, err, b.lines, c.out.units)
		}
	}
	if lines := log.with("the brain says"); len(lines) != 1 {
		t.Errorf("logged %q", lines)
	}
}

// A line may hold a name or a number, and logs are kept.
func TestTheLogHasTheLinesLengthAndNotItsText(t *testing.T) {
	log := captureLog(t)
	const line = "Merci, Zoé."
	if err := new(FallbackLine).SpeakIfSilent(t.Context(), &sayer{}, &voiceOf{}, script([][]string{{"land", line}}), nil); err != nil {
		t.Fatal(err)
	}
	if lines := log.with("the brain says"); len(lines) != 1 || !strings.HasSuffix(lines[0], " chars=11") || strings.Contains(lines[0], "Zo") {
		t.Errorf("logged %q", lines)
	}
}

// ─── Through the real brains ──────────────────────────────────────────────────

// step is one thing a scripted model does in a response: say some text, or call
// open_case with no words.
type step struct{ say, call string }

// model is what the two fakes share: a response per request, and what each request
// carried.
type model struct {
	mu     sync.Mutex
	script [][]step
	seen   []string // each request's context, as JSON
	forbid []bool   // whether each request had its tools off
}

func (m *model) next(context any, forbid bool) []step {
	m.mu.Lock()
	defer m.mu.Unlock()
	raw, err := json.Marshal(context)
	if err != nil {
		panic(err)
	}
	m.seen, m.forbid = append(m.seen, string(raw)), append(m.forbid, forbid)
	if len(m.script) == 0 {
		return nil
	}
	steps := m.script[0]
	m.script = m.script[1:]
	return steps
}

// fakeGemini is a gemini.Models.
type fakeGemini struct{ *model }

func (m fakeGemini) GenerateContentStream(_ context.Context, _ string, contents []*genai.Content, config *genai.GenerateContentConfig) iter.Seq2[*genai.GenerateContentResponse, error] {
	forbid := config.ToolConfig != nil && config.ToolConfig.FunctionCallingConfig != nil &&
		config.ToolConfig.FunctionCallingConfig.Mode == genai.FunctionCallingConfigModeNone
	steps := m.next(contents, forbid)
	return func(yield func(*genai.GenerateContentResponse, error) bool) {
		for i := range len(steps) + 1 {
			c := &genai.Candidate{Content: &genai.Content{Role: "model"}}
			switch {
			case i == len(steps):
				c.FinishReason = genai.FinishReasonStop
			case steps[i].call != "":
				c.Content.Parts = []*genai.Part{{FunctionCall: &genai.FunctionCall{Name: steps[i].call, Args: map[string]any{}}}}
			default:
				c.Content.Parts = []*genai.Part{{Text: steps[i].say}}
			}
			if !yield(&genai.GenerateContentResponse{Candidates: []*genai.Candidate{c}}, nil) {
				return
			}
		}
	}
}

// fakeOpenAI is an openai.Responses.
type fakeOpenAI struct{ *model }

func (m fakeOpenAI) NewStreaming(_ context.Context, body responses.ResponseNewParams, _ ...option.RequestOption) *ssestream.Stream[responses.ResponseStreamEventUnion] {
	raw, err := json.Marshal(body)
	if err != nil {
		return ssestream.NewStream[responses.ResponseStreamEventUnion](nil, err)
	}
	var sent struct {
		Input      json.RawMessage `json:"input"`
		ToolChoice any             `json:"tool_choice"`
	}
	if err := json.Unmarshal(raw, &sent); err != nil {
		return ssestream.NewStream[responses.ResponseStreamEventUnion](nil, err)
	}
	type event = map[string]any
	d := &events{}
	for _, s := range m.next(sent.Input, sent.ToolChoice == "none") {
		if s.call != "" {
			d.queue = append(d.queue, event{"type": "response.output_item.done", "item": event{
				"type": "function_call", "id": "fc_1", "call_id": "call_1", "name": s.call, "arguments": "{}", "status": "completed"}})
		} else {
			d.queue = append(d.queue, event{"type": "response.output_text.delta", "item_id": "msg_1", "delta": s.say})
		}
	}
	d.queue = append(d.queue, event{"type": "response.completed", "response": event{"id": "resp_1", "status": "completed"}})
	return ssestream.NewStream[responses.ResponseStreamEventUnion](d, nil)
}

type events struct {
	queue []map[string]any
	now   ssestream.Event
}

func (d *events) Next() bool {
	if len(d.queue) == 0 {
		return false
	}
	raw, err := json.Marshal(d.queue[0])
	if err != nil {
		panic(err)
	}
	d.now = ssestream.Event{Type: d.queue[0]["type"].(string), Data: raw}
	d.queue = d.queue[1:]
	return true
}

func (d *events) Event() ssestream.Event { return d.now }
func (d *events) Close() error           { return nil }
func (d *events) Err() error             { return nil }

// layer is what a desk uses of a GeminiBrain or an OpenAIBrain.
type layer interface {
	voqalize.Brain
	voqalize.Finalizer
	Sayer
	AppendNote(text string)
	Respond(ctx context.Context, s *voqalize.Session, out voqalize.Speaker) error
	RespondWith(ctx context.Context, s *voqalize.Session, out voqalize.Speaker, tools voice.ToolChoice) error
}

// desk is a brain written as the docs say, on either layer.
type desk struct {
	layer
	fallback FallbackLine
	again    bool
}

func (d *desk) OnUserMessage(ctx context.Context, s *voqalize.Session, msg voqalize.UserMessage, out voqalize.Speaker) error {
	d.AppendNote(msg.Text)
	var again Turn
	if d.again {
		again = func(ctx context.Context, out voqalize.Speaker) error {
			return d.RespondWith(ctx, s, out, voice.ToolChoiceNone)
		}
	}
	return d.fallback.SpeakIfSilent(ctx, d, out, func(ctx context.Context, out voqalize.Speaker) error {
		return d.Respond(ctx, s, out)
	}, again)
}

const caseLine = "The case is open."

func openCase() []voice.Tool {
	return []voice.Tool{voice.NewTool("open_case", "Open the case on screen.",
		func(ctx context.Context, _ *voqalize.Session, _ struct{}) (string, error) {
			Landed(ctx, caseLine)
			return "ok", nil
		})}
}

// onEachLayer runs a call on a real GeminiBrain and on a real OpenAIBrain, each on a
// model that plays script.
func onEachLayer(t *testing.T, again bool, script [][]step, f func(t *testing.T, c *call, m *model)) {
	layers := map[string]func(m *model) layer{
		"gemini": func(m *model) layer { return gemini.New(fakeGemini{m}, gemini.Options{Tools: openCase}) },
		"openai": func(m *model) layer {
			return openai.New(fakeOpenAI{m}, openai.Options{Model: "gpt-test", Tools: openCase})
		},
	}
	for name, build := range layers {
		t.Run(name, func(t *testing.T) {
			captureLog(t)
			synctest.Test(t, func(t *testing.T) {
				m := &model{script: slices.Clone(script)}
				c := dial(t, &desk{layer: build(m), again: again})
				defer c.hangUp()
				f(t, c, m)
			})
		})
	}
}

func finalize(c *call, id uint64, heard string) {
	c.send(&wire.FinalizeFrame{SpeechID: id, HeardText: heard})
}

func TestTheLineIsSpokenAndStaysOutOfTheContext(t *testing.T) {
	onEachLayer(t, false, [][]step{
		{{call: "open_case"}},
		{{say: "It was opened on Monday. Anything else?"}},
		{{say: "Goodbye."}},
	}, func(t *testing.T, c *call, m *model) {
		units, first := c.says("Open the case.")
		if !slices.Equal(units, []string{caseLine}) {
			t.Fatalf("heard %q", units)
		}
		if len(m.seen) != 1 {
			t.Errorf("a silent turn made %d requests", len(m.seen))
		}
		units, second := c.says("When was it opened?")
		if !slices.Equal(units, []string{"It was opened on Monday. Anything else?"}) {
			t.Fatalf("heard %q", units)
		}
		// Voqalize reports the units in the order they played. The line's report is the
		// line's, and the model's own words are cut to what was heard of them.
		finalize(c, first[0], caseLine)
		finalize(c, second[0], "It was opened on Monday.")
		c.says("Thanks.")

		if len(m.seen) != 3 {
			t.Fatalf("%d requests", len(m.seen))
		}
		for i, seen := range m.seen {
			if strings.Contains(seen, caseLine) {
				t.Errorf("request %d has the line in it: %s", i, seen)
			}
		}
		last := m.seen[2]
		for _, want := range []string{"Open the case.", "open_case", "It was opened on Monday.", "Thanks."} {
			if !strings.Contains(last, want) {
				t.Errorf("the last request has no %q: %s", want, last)
			}
		}
		if strings.Contains(last, "Anything else?") {
			t.Errorf("the last request has words that were not heard: %s", last)
		}
	})
}

func TestATurnThatSpokeGetsNoLine(t *testing.T) {
	onEachLayer(t, true, [][]step{
		{{say: "Opening it now."}, {call: "open_case"}},
		{},
	}, func(t *testing.T, c *call, m *model) {
		if units, _ := c.says("Open the case."); !slices.Equal(units, []string{"Opening it now."}) {
			t.Errorf("heard %q", units)
		}
		// Nothing landed and nothing was said: that silence is not this one's to fill.
		if units, _ := c.says("Hm."); len(units) > 0 {
			t.Errorf("heard %q", units)
		}
		if len(m.seen) != 2 {
			t.Errorf("%d requests", len(m.seen))
		}
	})
}

func TestTheModelIsAskedAgainBeforeTheLine(t *testing.T) {
	onEachLayer(t, true, [][]step{
		{{call: "open_case"}}, {{say: "Here is the case you asked for."}},
		{{call: "open_case"}}, {}, // silent twice
	}, func(t *testing.T, c *call, m *model) {
		if units, _ := c.says("Open the case."); !slices.Equal(units, []string{"Here is the case you asked for."}) {
			t.Errorf("heard %q", units)
		}
		if units, _ := c.says("Open it again."); !slices.Equal(units, []string{caseLine}) {
			t.Errorf("heard %q after a second silence", units)
		}
		if want := []bool{false, true, false, true}; !slices.Equal(m.forbid, want) {
			t.Errorf("requests with their tools off: %v, want %v", m.forbid, want)
		}
	})
}
