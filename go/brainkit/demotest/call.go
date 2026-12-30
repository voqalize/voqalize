package demotest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/host"
	"github.com/voqalize/voqalize/go/brainkit/scripted"
)

// failsafe turns a hang into a failure. Nothing waits for it to pass. It is time that
// this process ran for, see running.
const failsafe = 30 * time.Second

// errHung is why a call's context ended, when the failsafe did it.
var errHung = errors.New("demotest: the call hung")

// running returns a context that ends once this process has run for limit, with where every
// goroutine then stood in the test's log. A deadline would go by the clock on the wall, which
// goes on while the process does not: a machine that ran out of memory stood still for 80
// seconds, and every call of that moment failed as if its brain had hung. A ticker drops the
// beats that nobody took, so a pause counts as one, however long it is.
func running(t testing.TB, limit time.Duration) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancelCause(t.Context())
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		const beats = 30
		beat := time.NewTicker(limit / beats)
		defer beat.Stop()
		for range beats {
			select {
			case <-beat.C:
			case <-ctx.Done():
				return
			}
		}
		stacks := make([]byte, 1<<20)
		t.Logf("the call hung; every goroutine:\n%s", stacks[:runtime.Stack(stacks, true)])
		cancel(errHung)
	}()
	return ctx, func() {
		cancel(nil)
		<-stopped // it may not log once the test is over
	}
}

// Demo is a brain under test and the model it speaks to.
type Demo struct {
	Brain host.Brain
	// Model starts the model's server: scripted.NewGemini or scripted.NewOpenAI.
	Model func(scripted.Script) *scripted.Server
	// Init is the data the page starts the call with; nil for none.
	Init any
	// Refuse answers a configuration with why Voqalize refuses it, or "" to accept it; nil
	// accepts all. One of the opening that the brain waits for ends the call, which Dial
	// takes for a failure of the test.
	Refuse func(wire.Config) string
}

// sessions counts the calls of this process, which must not share an id: a brain
// may remember them (kit.Rejoin).
var sessions atomic.Int64

// Reply is a model reply of words alone.
func Reply(text string) scripted.Reply { return scripted.Reply{Text: text} }

// Calls is a silent model reply that calls one tool.
func Calls(tool string, args map[string]any) scripted.Reply {
	return scripted.Reply{Calls: []scripted.Call{{Name: tool, Args: args}}}
}

// Turn is what the brain did in one step of a call.
type Turn struct {
	// Spoken has a string for each unit of speech.
	Spoken []string
	// Shown are the actions sent to the page.
	Shown []Command
	// Configured are the configurations asked for.
	Configured []wire.Config
	// Ended says that the brain hung up.
	Ended bool
}

// Command is an action as the page reads it.
type Command struct {
	Command string         `json:"command"`
	Payload map[string]any `json:"payload"`
	// Turn is the turn the action is marked with; 0 for one from outside a turn. A
	// call's greeting is turn 1.
	Turn uint64 `json:"turn,omitempty"`
}

// Call is one call of the real brain: the SDK's session on one side, over a channel
// in memory, and the provider's own client on the other, over HTTP to a scripted
// model. The test plays Voqalize. Nothing waits for time to pass: a step is over when
// the brain's hooks have returned.
//
// Voqalize's part is played as if the user listened to the end: a step ends with the
// finalizes of what was spoken in it, and what the brain does then belongs to it.
// Begin and Interrupt play a user who does not.
type Call struct {
	// Opening is everything up to the end of the greeting.
	Opening Turn

	t       testing.TB
	ctx     context.Context
	session string
	init    wire.JSON
	factory voqalize.BrainFactory
	model   *scripted.Server
	refuse  func(wire.Config) string
	changed chan struct{} // holds one: something below is new
	socket  *socket

	mu      sync.Mutex
	turn    uint64
	now     Turn
	hooks   int  // hooks that have yet to return
	greets  bool // the greeting's hook has, and its line is still being spoken
	units   map[uint64]string
	unheard []uint64 // units that are over and not finalized
	open    []uint64
}

// socket is one connection of a call, and the brain's end of it.
type socket struct {
	c       *Call
	inbox   chan []byte
	dropped chan struct{} // closed when the connection is
	over    chan struct{} // closed when RunSession has returned err
	err     error
}

// Dial starts a call whose model answers with replies, one for each request, and
// plays its greeting. When the test ends it hangs up, and fails if the brain made one
// request more or fewer, or called for a reply that does not fit.
func (d Demo) Dial(t testing.TB, replies ...scripted.Reply) *Call {
	t.Helper()
	return d.dial(t, failsafe, d.Model(replies))
}

func (d Demo) dial(t testing.TB, limit time.Duration, model *scripted.Server) *Call {
	t.Helper()
	t.Setenv("BRAINKIT_DETERMINISTIC", "1")
	init, err := json.Marshal(d.Init)
	if err != nil {
		t.Fatal(err)
	}
	if d.Init == nil {
		init = nil
	}
	ctx, cancel := running(t, limit)
	c := &Call{t: t, ctx: ctx, init: init, model: model, refuse: d.Refuse, changed: make(chan struct{}, 1),
		session: fmt.Sprintf("call %d", sessions.Add(1))}
	deps := d.deps(c.model)
	c.factory = func(ctx context.Context, id voqalize.Identity) (voqalize.Brain, error) {
		b, err := d.Brain.New(ctx, deps, id)
		if err != nil {
			return nil, err
		}
		all, ok := b.(hooks)
		if !ok {
			return nil, errors.New("demotest: the brain does not have every hook, as one that embeds GeminiBrain or OpenAIBrain does")
		}
		return watched{all}, nil
	}
	t.Cleanup(func() {
		cancel()
		c.ended()
		if err := c.model.Err(); err != nil {
			t.Error(err)
		}
		c.model.Close()
	})
	c.Opening = c.connect()
	return c
}

// Redial has the socket drop under the brain, whatever it is doing, and Voqalize dial
// again: a new brain, for the same session and with the same init. It returns that
// brain's opening, whose greeting Voqalize would not speak. What was spoken and not
// yet finalized never is.
func (c *Call) Redial() Turn {
	c.t.Helper()
	c.hangUp()
	return c.connect()
}

// hangUp drops the socket and waits for the brain's session to end.
func (c *Call) hangUp() {
	close(c.socket.dropped)
	c.ended()
}

// connect opens a socket and plays what a brain does before the first turn.
func (c *Call) connect() Turn {
	c.t.Helper()
	k := &socket{c: c, inbox: make(chan []byte, 256), dropped: make(chan struct{}), over: make(chan struct{})}
	c.mu.Lock()
	c.socket = k
	c.turn, c.now, c.hooks, c.greets = 1, Turn{}, 1, false
	c.units, c.unheard, c.open = map[uint64]string{}, nil, nil // their ids begin again
	c.mu.Unlock()
	go func() {
		defer close(k.over)
		k.err = voqalize.RunSession(c.ctx, k, c.factory, voqalize.RunOptions{SessionID: c.session, AllowUnverified: true})
	}()
	c.send(&wire.SessionStartFrame{SessionID: c.session, TurnID: 1, Init: c.init, WireVersion: wire.WireVersion,
		Capabilities: []wire.Capability{wire.CapabilitySpeechCancel, wire.CapabilityStringConfig,
			wire.CapabilityTurnSteps, wire.CapabilityRedial, wire.CapabilityLate}})
	return c.Settle()
}

// ended waits for the session of a closed socket, and fails if it ended another way.
func (c *Call) ended() {
	if c.socket == nil {
		return
	}
	<-c.socket.over
	if err := c.socket.err; err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, errDropped) {
		c.t.Errorf("the session ended with %v", err)
	}
}

// deps are a host's, with both providers at model: the brain uses the one it knows.
func (d Demo) deps(model *scripted.Server) *host.Deps {
	return host.NewDeps(host.Config{
		GeminiAPIKey: "test", GeminiBaseURL: model.URL(),
		OpenAIAPIKey: "test", OpenAIBaseURL: model.URL(),
	})
}

// Says plays one user turn.
func (c *Call) Says(text string) Turn {
	c.t.Helper()
	c.Begin(text)
	return c.Settle()
}

// Idle tells the brain that the user is silent for the level-th time in a row.
func (c *Call) Idle(level int) Turn {
	c.t.Helper()
	c.BeginIdle(level)
	return c.Settle()
}

// BeginIdle is Idle, and returns while the brain is still answering, as Begin does: for a
// user who talks over what the brain says into their silence.
func (c *Call) BeginIdle(level int) {
	c.t.Helper()
	c.stimulus(func(turn uint64) wire.Frame {
		return &wire.UserIdleFrame{TurnID: turn, Level: uint32(level), Idle: time.Duration(level) * 10 * time.Second}
	})
}

// Message sends an RTVI message from the page, such as a ui-event. It may be sent
// between Begin and Settle: the brain gets it beside the turn.
func (c *Call) Message(kind wire.RTVIType, data any) {
	c.t.Helper()
	raw, err := wire.NewJSON(data)
	if err != nil {
		c.t.Fatal(err)
	}
	c.expect(1)
	c.send(&wire.RTVIFrame{Type: kind, Data: raw})
}

// Begin says text and returns while the brain is still answering; Settle waits for the
// end. With a [scripted.Hold] in the reply the brain stops where the test wants it.
func (c *Call) Begin(text string) { c.BeginIn("", text) }

// BeginIn is Begin with the language the recognizer heard, as a BCP-47 tag.
func (c *Call) BeginIn(language, text string) {
	c.t.Helper()
	c.stimulus(func(turn uint64) wire.Frame {
		return &wire.UserMessageFrame{TurnID: turn, Text: text, Language: language}
	})
}

// Hears waits until the brain has spoken text in this step.
func (c *Call) Hears(text string) {
	c.t.Helper()
	c.wait("the brain did not say "+text, func() bool {
		return strings.Contains(strings.Join(c.now.Spoken, "\n"), text)
	})
}

// Sees waits until the page was sent the command in this step. After it, and with
// [scripted.NewHoldAfterCalls] in the reply, a test can Interrupt a turn whose tool has run.
func (c *Call) Sees(command string) {
	c.t.Helper()
	c.wait("the page was not sent "+command, func() bool {
		return slices.ContainsFunc(c.now.Shown, func(s Command) bool { return s.Command == command })
	})
}

// Interrupt has the user talk over the turn under way. Of the unit being spoken they
// heard heard; every unit before it played to its end.
func (c *Call) Interrupt(heard string) {
	c.t.Helper()
	c.mu.Lock()
	through, open := c.turn, c.open
	c.open = nil
	c.mu.Unlock()
	c.send(&wire.InterruptionFrame{ThroughTurn: through})
	c.finalize()
	for _, unit := range open {
		c.expect(1)
		c.send(&wire.FinalizeFrame{SpeechID: unit, HeardText: heard})
	}
}

// Settle waits until the brain has nothing left to do and returns what it did since
// the step before.
func (c *Call) Settle() Turn {
	c.t.Helper()
	for {
		c.wait("the step did not end", func() bool { return c.hooks == 0 })
		if !c.finalize() {
			break
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	got := c.now
	c.now = Turn{}
	return got
}

// Requests are the requests the model got so far.
func (c *Call) Requests() []scripted.Request { return c.model.Requests() }

// stimulus sends a frame that begins a turn.
func (c *Call) stimulus(frame func(turn uint64) wire.Frame) {
	c.t.Helper()
	c.mu.Lock()
	c.turn++
	turn := c.turn
	c.mu.Unlock()
	c.expect(1)
	c.send(frame(turn))
}

func (c *Call) expect(hooks int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.hooks += hooks
}

// finalize says that every finished unit was heard whole, and whether there was one.
func (c *Call) finalize() bool {
	c.t.Helper()
	c.mu.Lock()
	var frames []wire.Frame
	for _, unit := range c.unheard {
		frames = append(frames, &wire.FinalizeFrame{SpeechID: unit, HeardText: c.units[unit]})
	}
	c.unheard = nil
	c.hooks += len(frames)
	c.mu.Unlock()
	for _, f := range frames {
		c.send(f)
	}
	return len(frames) > 0
}

// wait returns when ready, which runs with c.mu held, says so.
func (c *Call) wait(otherwise string, ready func() bool) {
	c.t.Helper()
	for {
		c.mu.Lock()
		ok, now := ready(), c.now
		c.mu.Unlock()
		if ok {
			return
		}
		select {
		case <-c.changed:
		case <-c.socket.over:
			c.t.Fatalf("%s: the session is over (%v); so far %+v", otherwise, c.socket.err, now)
		case <-c.ctx.Done():
			c.t.Fatalf("%s (%v); so far %+v", otherwise, context.Cause(c.ctx), now)
		}
	}
}

func (c *Call) wake() {
	select {
	case c.changed <- struct{}{}:
	default: // it has yet to see the last one
	}
}

func (c *Call) send(f wire.Frame) {
	c.t.Helper()
	if err := c.socket.put(c.ctx, f); err != nil {
		c.t.Fatalf("the brain did not take %T: %v", f, err)
	}
}

func (k *socket) put(ctx context.Context, f wire.Frame) error {
	data, err := wire.WireSerializer{}.Serialize(f)
	if err != nil {
		return err
	}
	select {
	case k.inbox <- data:
		return nil
	case <-ctx.Done():
		return context.Cause(ctx)
	}
}

// took is one frame from the brain, and Voqalize's answer to it, or nil.
func (c *Call) took(f wire.Frame) (answer wire.Frame, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch f := f.(type) {
	case *wire.SpeechStartFrame:
		c.now.Spoken = append(c.now.Spoken, "")
		c.open = append(c.open, f.SpeechID)
	case *wire.SpeechChunkFrame:
		if len(c.now.Spoken) == 0 { // the unit began in the step before
			c.now.Spoken = append(c.now.Spoken, "")
		}
		c.now.Spoken[len(c.now.Spoken)-1] += f.Text
		c.units[f.SpeechID] += f.Text
	case *wire.SpeechEndFrame:
		if c.greets {
			c.greets = false
			c.hooks--
		}
		// Not one that Interrupt has finalized already.
		if i := slices.Index(c.open, f.SpeechID); i >= 0 {
			c.open = slices.Delete(c.open, i, i+1)
			c.unheard = append(c.unheard, f.SpeechID)
		}
	case *wire.SpeechCancelFrame:
		both := func(unit uint64) bool { return unit == f.SpeechID }
		c.open, c.unheard = slices.DeleteFunc(c.open, both), slices.DeleteFunc(c.unheard, both)
		c.hooks++
		return &wire.FinalizeFrame{SpeechID: f.SpeechID, HeardText: c.units[f.SpeechID]}, nil
	case *wire.ConfigureFrame:
		c.now.Configured = append(c.now.Configured, f.Config)
		detail := ""
		if c.refuse != nil {
			detail = c.refuse(f.Config)
		}
		return &wire.ResponseFrame{RequestID: f.RequestID, Accepted: detail == "", Detail: detail}, nil
	case *wire.RTVIFrame:
		if f.Type != wire.RTVITypeUICommand {
			break
		}
		var shown Command
		if err := json.Unmarshal(f.Data, &shown); err != nil {
			return nil, err
		}
		if f.TurnID != nil {
			shown.Turn = *f.TurnID
		}
		if shown.Command == (hookDone{}).ActionName() {
			if c.greets = shown.Payload["greets"] == true; !c.greets {
				c.hooks--
			}
		} else {
			c.now.Shown = append(c.now.Shown, shown)
		}
	case *wire.EndFrame:
		c.now.Ended = true
	case *wire.ErrorFrame:
		c.t.Errorf("the brain reported an error: %s", f.Message)
	}
	return nil, nil
}

var errDropped = errors.New("demotest: the socket dropped")

// Send and Recv are what the brain's session calls.
func (k *socket) Send(ctx context.Context, data []byte) error {
	f, err := wire.WireSerializer{}.Deserialize(data)
	if err != nil {
		return err
	}
	answer, err := k.c.took(f)
	k.c.wake()
	if err != nil || answer == nil {
		return err
	}
	return k.put(ctx, answer)
}

func (k *socket) Recv(ctx context.Context) ([]byte, error) {
	select {
	case data := <-k.inbox:
		return data, nil
	case <-k.dropped:
		return nil, errDropped
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// hooks is every hook there is.
type hooks interface {
	voqalize.Brain
	voqalize.Greeter
	voqalize.IdleHandler
	voqalize.RTVIHandler
	voqalize.Finalizer
	voqalize.ErrorHandler
	voqalize.SessionStarter
	voqalize.SessionEnder
}

// watched is the brain, and one more frame when a hook has returned, even by a panic:
// the wire has none for that, and the channel keeps order.
type watched struct{ hooks }

type hookDone struct {
	// Greets says that the SDK has yet to speak the line the hook returned.
	Greets bool `json:"greets"`
}

func (hookDone) ActionName() string { return "demotest_hook_done" }

func (w watched) Greet(ctx context.Context, s *voqalize.Session) (string, error) {
	line, err := w.hooks.Greet(ctx, s)
	return line, errors.Join(err, s.Dispatch(hookDone{Greets: line != ""}))
}

func (w watched) OnUserMessage(ctx context.Context, s *voqalize.Session, msg voqalize.UserMessage, out voqalize.Speaker) error {
	defer s.Dispatch(hookDone{})
	return w.hooks.OnUserMessage(ctx, s, msg, out)
}

func (w watched) OnUserIdle(ctx context.Context, s *voqalize.Session, idle voqalize.UserIdle, out voqalize.Speaker) error {
	defer s.Dispatch(hookDone{})
	return w.hooks.OnUserIdle(ctx, s, idle, out)
}

func (w watched) OnRTVI(ctx context.Context, s *voqalize.Session, msg voqalize.RTVIMessage) error {
	defer s.Dispatch(hookDone{})
	return w.hooks.OnRTVI(ctx, s, msg)
}

func (w watched) OnFinalize(ctx context.Context, s *voqalize.Session, fin voqalize.Finalize) error {
	defer s.Dispatch(hookDone{})
	return w.hooks.OnFinalize(ctx, s, fin)
}
