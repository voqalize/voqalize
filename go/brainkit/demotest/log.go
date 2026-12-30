package demotest

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"log/slog"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/voqalize/voqalize/go/brainkit/scripted"
)

// Lines that the SDK (v0.4.0) writes with what the sender sent in them. A port names the
// ones its test meets in [Python.LogsNoWords]. They go when the SDK no longer does it.
const (
	// SDKRefusedCall is a call that Gemini's brain refused: the line holds all its arguments.
	SDKRefusedCall = "tool %s failed: Failed to parse parameter %s for function %s"
	// SDKUnknownArgument is one that OpenAI's brain refused for a field that an action does
	// not have, and the line holds its name.
	SDKUnknownArgument = "tool %s failed: %s: extra inputs are not permitted"
	// SDKNumberTooBig is one that OpenAI's brain refused for a number that does not fit, and
	// the line holds it.
	SDKNumberTooBig = "tool %s failed: %s is out of range for %s"
	// SDKUnknownEvent is an event that the brain does not know: the line holds its name.
	SDKUnknownEvent = "voqalize: no app event answers to this name; the app knows an act this brain does not"
	// SDKRefusedEvent is an event that does not fit: the line may hold a field's name or a
	// number.
	SDKRefusedEvent = "voqalize: app event did not fit"
)

// The person whose words must not be in the log. The number is also sent as one too big for
// an int, which an error about it would quote.
const (
	firstName, lastName = "Marigold", "Pennyfeather"
	number              = "5550142778"
	private             = firstName + " " + lastName + " on " + number
	bigNumber           = json.Number(number + "5550142778555")
)

// LogsNoWords plays the recording's calls with a made-up name and number in every place
// where a word may come from the person, the model or the page, and fails for each log line
// that holds them, or a line that the brain spoke.
//
// Each step is played as it was recorded, and then again for each value in its tool calls
// and its message: with the name and number in its place, with a type or a number that does
// not fit, and beside it a field that is not known. The same goes for the data the page
// starts with. So the log of refused calls and events is covered too. The user and the model
// say the name throughout.
//
// known are lines of the SDK that may hold them, by the fixed text they begin with: %s
// stands for what changes. Never put a line of the brain's own there.
func (p Python) LogsNoWords(t testing.TB, d Demo, known ...string) {
	t.Helper()
	if _, before := wordlessTests.LoadOrStore(t.Name(), true); before {
		return
	}
	w := &wordless{t: t, d: d, log: recordLog(t), seen: map[string]bool{}, played: map[string]bool{}, used: make([]bool, len(known))}
	for _, line := range known {
		text := strings.ReplaceAll(regexp.QuoteMeta(line), "%s", ".*")
		w.known = append(w.known, regexp.MustCompile("(?s)^"+text))
	}
	for _, call := range p.Calls {
		At(t, cmp.Or(call.Now, p.Now))
		w.d.Init = nil
		if len(call.Init) > 0 {
			w.d.Init = call.Init
		}
		w.play(call.Steps, call.declared(p))
		for _, init := range spoiled(decoded(call.Init), "") {
			w.d.Init = init.value
			w.play([]PythonStep{{Say: private}}, nil)
		}
	}
	for i, line := range known {
		if !w.used[i] {
			t.Logf("%q held none of the words: it need not be listed", line)
		}
	}
}

func (p PythonCall) declared(all Python) []any {
	if p.Declarations == nil {
		return all.Calls[0].Declarations
	}
	return p.Declarations
}

// wordlessTests are the tests that have run in this process. The steps are the same each
// time, one after the other, so -count repeats none.
var wordlessTests sync.Map

// wordless is one run of LogsNoWords.
type wordless struct {
	t     testing.TB
	d     Demo
	log   *recorder
	known []*regexp.Regexp
	used  []bool
	seen  map[string]bool // lines reported, so that each is once

	played map[string]bool // changes tried

	call *Call
	mu   sync.Mutex
	next []scripted.Reply // the model's, for the step under way
}

// play plays the steps on one call, each followed by all that can be made of it.
func (w *wordless) play(steps []PythonStep, tools []any) {
	w.t.Helper()
	for i, step := range steps {
		w.step(step.name(i), step)
		for _, changed := range w.changed(step, tools) {
			w.step(changed.name(i), changed)
		}
	}
	if w.call != nil {
		w.call.hangUp()
		w.check("the end of the call", nil)
		w.call = nil
	}
}

func (w *wordless) step(name string, step PythonStep) {
	w.t.Helper()
	if w.call == nil {
		w.dial(name)
	}
	w.mu.Lock()
	w.next = slices.Clone(step.Replies)
	w.mu.Unlock()
	var got Turn
	switch {
	case step.Clock != "":
		At(w.t, step.Clock)
	case step.Message != nil:
		w.call.Message(step.Message.Type, step.Message.Data)
		got = w.call.Settle()
	case step.Redial:
		got = w.call.Redial()
	case step.Idle > 0:
		got = w.call.Idle(step.Idle)
	default:
		w.call.BeginIn(step.Language, step.Say)
		got = w.call.Settle()
	}
	w.check(name, got.Spoken)
	if got.Ended {
		w.call = nil // the brain hung up; the next step is on a new call
	}
}

func (w *wordless) dial(name string) {
	w.t.Helper()
	model := w.d.Model(nil)
	model.Otherwise(w.answer)
	w.call = w.d.dial(w.t, 10*failsafe, model)
	w.check(name+", the opening", w.call.Opening.Spoken)
}

// answer is the model: the step's replies, and then a word with the name in it. A changed
// step may leave the brain where it no longer offers a tool, which is then not called.
func (w *wordless) answer(r scripted.Request) scripted.Reply {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.next) == 0 {
		return Reply("Noted for " + private + ".")
	}
	reply := w.next[0]
	w.next = w.next[1:]
	offered := map[any]bool{}
	for _, tool := range Declarations(r) {
		offered[object(tool)["name"]] = true
	}
	reply.Calls = slices.DeleteFunc(slices.Clone(reply.Calls), func(c scripted.Call) bool { return !offered[c.Name] })
	return reply
}

// check looks through what was logged since the last time.
func (w *wordless) check(name string, spoken []string) {
	w.t.Helper()
	words := []string{firstName, lastName, number}
	for _, unit := range spoken {
		if unit = strings.TrimSpace(unit); strings.Contains(unit, " ") { // "Hello" may be anyone's
			words = append(words, unit)
		}
	}
	for _, line := range w.log.take() {
		i := slices.IndexFunc(words, func(word string) bool {
			return strings.Contains(strings.ToLower(line.text), strings.ToLower(word))
		})
		if i < 0 {
			continue
		}
		if k := slices.IndexFunc(w.known, func(known *regexp.Regexp) bool { return known.MatchString(line.message) }); k >= 0 {
			w.used[k] = true
			continue
		}
		if once := line.message + words[i]; !w.seen[once] {
			w.seen[once] = true
			w.t.Errorf("the log holds %q in %s:\n%s", words[i], name, line.text)
		}
	}
}

// ─── What a step can become ──────────────────────────────────────────────────

// changed are the steps that differ from s in one value, but for those played before: tools
// are the declared ones. Between them they are every value a sender can spoil, not every
// pair of a step and a value, which would take minutes.
func (w *wordless) changed(s PythonStep, tools []any) (all []PythonStep) {
	fresh := func(of string, c change) bool {
		once := c.once
		if once == "" {
			raw, _ := json.Marshal(c.value)
			once = string(raw)
		}
		played := w.played[of+" "+once]
		w.played[of+" "+once] = true
		return !played
	}
	if s.Message != nil {
		data := asWritten(s.Message.Data)
		of := fmt.Sprint(s.Message.Type, object(data)["event"], object(data)["t"])
		for _, c := range spoiled(data, "") {
			if fresh(of, c) {
				message := *s.Message
				message.Data = c.value
				s.Message = &message
				all = append(all, s)
			}
		}
		return all
	}
	if s.Redial || s.Clock != "" {
		return nil
	}
	if s.Say != "" {
		s.Say += " This is " + private + "."
	}
	for i, reply := range s.Replies {
		with := func(edit func(*scripted.Reply)) {
			changed := reply
			changed.Calls = slices.Clone(reply.Calls)
			edit(&changed)
			step := s
			step.Replies = slices.Clone(s.Replies)
			step.Replies[i] = changed
			all = append(all, step)
		}
		if reply.Error == "" {
			with(func(r *scripted.Reply) { r.Text, r.Chunks = "Noted for "+private+".", nil })
		}
		for j, call := range reply.Calls {
			args, _ := asWritten(call.Args).(map[string]any)
			if args == nil {
				args = map[string]any{}
			}
			changes := spoiled(args, "")
			for _, field := range fields(tools, call.Name) {
				if _, sent := args[field]; !sent {
					more := maps.Clone(args)
					more[field] = private
					changes = append(changes, change{more, ""})
				}
			}
			for _, c := range changes {
				if fresh(call.Name, c) {
					with(func(r *scripted.Reply) { r.Calls[j].Args = c.value.(map[string]any) })
				}
			}
		}
	}
	return all
}

// change is a value that differs from another in one place. once names a change that is
// refused, or passed over, whatever the rest of the value is, and so is worth one try.
type change struct {
	value any
	once  string
}

// spoiled are the values that differ from v, decoded JSON at path, in one place. An object
// stays an object.
func spoiled(v any, path string) (all []change) {
	within := func(path string, v any, put func(any) any) {
		for _, c := range spoiled(v, path) {
			all = append(all, change{put(c.value), c.once})
		}
	}
	switch v := v.(type) {
	case nil, string:
		return []change{{private, ""}}
	case bool:
		return []change{{private, path + " a text"}}
	case float64, json.Number:
		return []change{{private, path + " a text"}, {bigNumber, path + " too big"}}
	case []any:
		if len(v) == 0 {
			return []change{{private, path + " a text"}, {[]any{private}, ""}}
		}
		for i, item := range v {
			within(path+"[]", item, func(changed any) any {
				list := slices.Clone(v)
				list[i] = changed
				return list
			})
		}
	case map[string]any:
		with := func(key string, value any) any {
			object := maps.Clone(v)
			object[key] = value
			return object
		}
		all = append(all, change{with(private, private), path + " a field more"})
		for _, key := range slices.Sorted(maps.Keys(v)) {
			within(path+"."+key, v[key], func(changed any) any { return with(key, changed) })
		}
	}
	return all
}

// fields are the names of a tool's own fields, from its declaration in the recording.
func fields(tools []any, name string) []string {
	for _, t := range tools {
		tool := object(t)
		if tool["name"] != name {
			continue
		}
		if schema := object(tool["parameters"]); schema != nil { // OpenAI
			return slices.Sorted(maps.Keys(object(schema["properties"])))
		}
		schema := object(tool["parametersJsonSchema"])
		for _, only := range object(schema["properties"]) {
			model := object(only)
			if ref, ok := model["$ref"].(string); ok {
				model = object(object(schema["$defs"])[strings.TrimPrefix(ref, "#/$defs/")])
			}
			if own := object(model["properties"]); own != nil && len(object(schema["properties"])) == 1 {
				return slices.Sorted(maps.Keys(own))
			}
		}
		return slices.Sorted(maps.Keys(object(schema["properties"])))
	}
	return nil
}

func decoded(raw json.RawMessage) (v any) {
	if len(raw) > 0 && json.Unmarshal(raw, &v) != nil {
		return nil
	}
	if object(v) == nil {
		return map[string]any{}
	}
	return v
}

// ─── The log ─────────────────────────────────────────────────────────────────

// setLog makes h the default logger's handler, and package log's, until the test ends.
func setLog(t testing.TB, h slog.Handler) {
	logger, out, flags := slog.Default(), log.Writer(), log.Flags()
	slog.SetDefault(slog.New(h))
	t.Cleanup(func() {
		slog.SetDefault(logger)
		log.SetOutput(out) // SetDefault leaves package log with h
		log.SetFlags(flags)
	})
}

// recorder keeps what is logged, on every level.
type recorder struct {
	attrs []slog.Attr
	lines *lines
}

type lines struct {
	mu  sync.Mutex
	all []logged
}

// logged is one line: its message, and everything in it as text.
type logged struct{ message, text string }

func recordLog(t testing.TB) *recorder {
	r := &recorder{lines: &lines{}}
	setLog(t, r)
	return r
}

// take returns the lines since the last take.
func (r *recorder) take() []logged {
	r.lines.mu.Lock()
	defer r.lines.mu.Unlock()
	all := r.lines.all
	r.lines.all = nil
	return all
}

func (r *recorder) Enabled(context.Context, slog.Level) bool { return true }

func (r *recorder) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &recorder{slices.Concat(r.attrs, attrs), r.lines}
}

func (r *recorder) WithGroup(string) slog.Handler { return r }

func (r *recorder) Handle(_ context.Context, record slog.Record) error {
	text := record.Message
	add := func(a slog.Attr) bool {
		text += " " + a.Key + "=" + written(a.Value.Resolve().Any())
		return true
	}
	for _, a := range r.attrs {
		add(a)
	}
	record.Attrs(add)
	r.lines.mu.Lock()
	defer r.lines.mu.Unlock()
	r.lines.all = append(r.lines.all, logged{record.Message, text})
	return nil
}

// written is a value as the handlers there are may write it: Go's print, and JSON, which
// follows a pointer.
func written(v any) string {
	text := fmt.Sprintf("%+v", v)
	if raw, ok := v.([]byte); ok {
		text = string(raw)
	}
	var out bytes.Buffer
	e := json.NewEncoder(&out)
	e.SetEscapeHTML(false)
	if e.Encode(v) == nil {
		if asJSON := strings.TrimSpace(out.String()); strings.Trim(asJSON, `"`) != text && asJSON != "{}" {
			text += " " + asJSON
		}
	}
	return text
}
