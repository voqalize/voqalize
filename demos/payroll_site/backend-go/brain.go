// Package payrollsite is Aditya: the sales agent on the marketing site of Paynora, a
// fictional payroll product (demos/payroll_site/frontend). It has three jobs, picked by
// the page the visitor is on: sales rep, pricing explainer and demo booker.
//
// Every move on the screen is a Stage move. Tools send them, the model writes {show:},
// {module:} and {line:} cues into its speech, and the page reports what the visitor does.
//
//   - brain.go: one call, its state and its lock, and the turns.
//   - page.go: what the page reports, and what became of the moves.
//   - screen.go: the note in front of what the visitor says.
//   - tools.go, booking.go: what the model may do.
//   - language.go: English and Hindi.
//   - prompt.go, prompt.tmpl, lines.go: what the model is told, and the brain's own lines.
//   - facts.go, persona.go: the data files, which Python and the page read too.
//   - pricing.go, calendar.go: the maths and the slots, held to the page's by its fixtures.
//   - actions.go: what the brain and the page say beside Stage.
//   - scene: the moves, generated from the page's scene.json.
//   - spoken: amounts in speech, both ways.
package payrollsite

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"sync"
	"time"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/openai"
	"github.com/voqalize/voqalize-go/stage"
	"github.com/voqalize/voqalize-go/voice"
	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/host"
	"github.com/voqalize/voqalize/go/brainkit/kit"

	"github.com/voqalize/voqalize/demos/payroll_site/backend-go/scene"
	"github.com/voqalize/voqalize/demos/payroll_site/backend-go/spoken"
)

// Brain is how a server hosts this demo.
var Brain = host.Brain{Name: "payroll_site", New: newBrain}

// The quiet before the agent may speak up by itself: as a rule, when it owes the visitor
// a line, and when the visitor did something worth a word.
const (
	idleQuiet  = 15 * time.Second
	sayQuiet   = 400 * time.Millisecond
	reactQuiet = 1500 * time.Millisecond
)

// brain is one socket of a call. All that a call has built is in its *call, so that a
// redial, which starts a new brain, goes on with the call of the old one by taking its
// pointer.
type brain struct {
	*call
	rejoined bool // it took over a call whose socket had dropped
}

// calls are the live ones by session id, for a redial to find.
var calls kit.Rejoin[*brain]

// call is everything a redial keeps: the conversation, the Stage with its picture of the
// page, and the state below.
//
// The state and the Stage are used in a [call.step] and nowhere else. The fields after mu
// belong to it.
type call struct {
	*openai.OpenAIBrain
	fallback  kit.FallbackLine
	stage     *stage.Stage
	onTurn    kit.StageTurn
	switching sync.Mutex // held through a change of language; see call.speak

	mu      sync.Mutex
	lang    string
	path    string // the page the visitor is on
	job     job
	turns   int
	heard   []string // the visitor's last three turns, the newest last
	lead    lead
	price   *calculator // nil until the calculator was set
	booking booking
	booked  map[string]bool  // slots booked in this call, by id
	held    *hold            // the slot that waits for their yes
	flights map[string]*hold // bookings the page has yet to answer, by the move's call_ref
	owed    func() string    // a line to say at the next quiet spell
	talk    string           // what to ask the model for then, when no line is owed
}

// hold is a slot picked for a visitor who has yet to say yes.
type hold struct {
	slot slot
	name string
	turn int // the turn it was held in: the yes has to come in a later one
}

func newBrain(_ context.Context, deps *host.Deps, _ voqalize.Identity) (voqalize.Brain, error) {
	client, err := deps.OpenAI()
	if err != nil {
		return nil, err
	}
	c := &call{
		lang:    persona.DefaultLanguage,
		path:    "/",
		job:     salesRep,
		lead:    emptyLead(),
		booked:  map[string]bool{},
		flights: map[string]*hold{},
	}
	c.OpenAIBrain = openai.New(&client.Responses, openai.Options{
		SystemInstruction: systemInstruction,
		Model:             "gpt-6.1-terra",
		Reasoning:         "medium",
		Tools:             func() []voice.Tool { return c.tools() },
	})
	c.stage = c.newStage(time.Now)
	return &brain{call: c}, nil
}

// newStage is the director of this call's screen. A move that the page has not answered in
// its time, by the clock, is given up.
func (c *call) newStage(clock func() time.Time) *stage.Stage {
	return stage.NewStage(c.onTurn.Dispatch, scene.Moves, stage.StageOptions{
		Resolve: resolve,
		Mirror:  stage.NewMirror(scene.Spec),
		Clock:   clock,
		// The Stage logs its moves' arguments and the sentences around its cues, and so the
		// visitor's name and email. page.go logs what became of each move instead.
		Logger: slog.New(slog.DiscardHandler),
	})
}

// step runs do with the state locked and the Stage sending on s, the session the hook or
// the tool was handed. What do changes and the moves that show it are one step: turns
// overlap, and the page's messages come beside them.
//
// The order is the Stage's lock and then the state's. do must not wait for anything: it
// may change state, use the Stage, dispatch, add a note and call kit.ConfigureSoon, which
// only queue. No speaking, no Configure and no log line.
func (c *call) step(s *voqalize.Session, do func() error) error {
	return c.onTurn.With(s, func() error {
		c.mu.Lock()
		defer c.mu.Unlock()
		return do()
	})
}

// OnSessionStart takes the job from the page the call began on, and puts both legs in
// the language of its toggle. On a redial it goes on with the call as it was instead: the
// page, job and language it had moved to, and not the ones the page began with.
func (b *brain) OnSessionStart(ctx context.Context, s *voqalize.Session) error {
	if old, ok := calls.Take(s.ID()); ok {
		b.call = old.call
		b.ForgetUnfinalized(s)
		b.rejoined = true
	} else {
		init, err := kit.ParseJSON(s.Init())
		if err != nil {
			return fmt.Errorf("payroll_site: the page's init: %w", err)
		}
		b.lang = persona.tag(initText(init, "lang", "language"))
		b.moveTo(canonical(cmp.Or(initText(init, "page"), "/")))
	}
	calls.Hold(s.ID(), b)

	b.mu.Lock()
	cfg, job := legs(b.lang), b.job
	b.mu.Unlock()
	cfg.Idle = &wire.IdleConfig{Timeout: new(idleQuiet)}
	if s.CanRedial() {
		cfg.Redial = &wire.RedialConfig{Enabled: new(true)}
	}
	slog.InfoContext(ctx, "payroll_site: session start", "rejoined", b.rejoined, "job", job.id(), "language", *cfg.TTS.Language)
	return s.Configure(ctx, cfg)
}

// OnSessionEnd runs when the socket has closed: a hang-up, or a drop that Voqalize may
// dial again after.
func (b *brain) OnSessionEnd(_ context.Context, s *voqalize.Session) error {
	calls.Dropped(s.ID(), b)
	return nil
}

// Greet opens the call without asking the model. On a redial the visitor was greeted long
// ago.
func (b *brain) Greet(context.Context, *voqalize.Session) (string, error) {
	if b.rejoined {
		return "", nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return spoken.Text(fill(greetings[b.job][b.lang], "name", persona.Name), b.lang), nil
}

var devanagari = regexp.MustCompile(`[\x{0900}-\x{097F}]`)

// OnUserMessage is the visitor's turn. The brain itself answers a yes or a no to a held
// slot, so that nothing but the visitor's own word books it. The model answers the rest.
//
// The turn is counted and answered in one step, or a slot that another turn holds in between
// is booked by a yes said before. Only a change to Hindi comes between the two, as in Python.
func (c *call) OnUserMessage(ctx context.Context, s *voqalize.Session, msg voqalize.UserMessage, out voqalize.Speaker) error {
	out = spoken.Speaker(out, c.language)
	var inHindi bool
	var confirmed string
	err := c.step(s, func() error {
		c.turns++
		c.heard = append(c.heard[max(0, len(c.heard)-2):len(c.heard):len(c.heard)], msg.Text)
		c.stage.VisitorSpoke()
		c.talk = ""
		if err := c.settleExpired(ctx, s); err != nil {
			return err
		}
		inHindi = c.lang != "hi" && persona.speaks("hi") && devanagari.MatchString(msg.Text)
		if inHindi {
			return nil
		}
		return c.hears(msg.Text, &confirmed)
	})
	if err != nil {
		return err
	}
	if inHindi {
		if err := c.speak(ctx, s, "hi", s.Configure); err != nil {
			return err
		}
		if err := c.step(s, func() error { return c.hears(msg.Text, &confirmed) }); err != nil {
			return err
		}
	}
	if confirmed != "" {
		return c.SayLine(out, confirmed, voice.SayLineOptions{Remember: true})
	}
	return c.respond(ctx, s, out)
}

// hears tells the model what is on screen and what the visitor said. A yes to a held slot
// books it, and sets confirmed to the line that says so. Call it in a step.
func (c *call) hears(said string, confirmed *string) error {
	c.AppendNote(c.screenNow())
	c.AppendNote(said)
	if note := spoken.Note(said); note != "" {
		c.AppendNote(note)
	}
	if c.held == nil || c.held.turn >= c.turns {
		return nil
	}
	switch yesOrNo(said) {
	case yes:
		return c.confirm(confirmed)
	case no:
		c.held = nil
		c.AppendNote("[They did not confirm the demo; nothing was booked.]")
	}
	return nil
}

// respond is the model's turn. Its cues go to the page and not to the voice, and one of
// the brain's own lines is said if the turn moved the screen in silence.
func (c *call) respond(ctx context.Context, s *voqalize.Session, out voqalize.Speaker) error {
	err := c.fallback.SpeakIfSilent(ctx, c, out, func(ctx context.Context, out voqalize.Speaker) error {
		return c.Respond(ctx, s, c.onTurn.Speaker(s, c.stage.Cued(out)))
	}, nil)
	if err != nil {
		return err // the turn was cut: what it promised is still to be kept
	}
	return c.step(s, func() error {
		c.stage.EndTurn()
		return nil
	})
}

// OnUserIdle is a quiet spell. The brain says the line it owes, or has the model speak
// about what the visitor did by hand, or stays quiet.
func (c *call) OnUserIdle(ctx context.Context, s *voqalize.Session, _ voqalize.UserIdle, out voqalize.Speaker) error {
	out = spoken.Speaker(out, c.language)
	var line, ask, waiting string
	err := c.step(s, func() error {
		if err := c.settleExpired(ctx, s); err != nil {
			return err
		}
		if c.owed != nil {
			line, c.owed, waiting = c.owed(), nil, c.talk
			return nil // the quiet is set after the line, below
		}
		if ask, c.talk = c.talk, ""; ask != "" {
			c.AppendNote("[" + ask + "]")
		}
		// In the same step as talk is taken: what the page asks for from now on sets its own
		// quiet, after this one.
		return c.waitFor(ctx, s, idleQuiet)
	})
	switch {
	case err != nil:
		return err
	case line != "":
		return errors.Join(c.SayLine(out, line, voice.SayLineOptions{Remember: true}), c.quietAgain(ctx, s, waiting))
	case ask != "":
		return c.respond(ctx, s, out)
	}
	return nil
}

// quietAgain goes back to the usual quiet once an owed line is said, unless the page has
// brought something to say since: a line, or another talk than the one that was waiting.
func (c *call) quietAgain(ctx context.Context, s *voqalize.Session, waiting string) error {
	return c.step(s, func() error {
		if c.owed != nil || c.talk != waiting {
			return nil
		}
		return c.waitFor(ctx, s, idleQuiet)
	})
}

// waitFor sets the quiet before the next OnUserIdle. Call it in a step.
func (c *call) waitFor(ctx context.Context, s *voqalize.Session, quiet time.Duration) error {
	return kit.ConfigureSoon(ctx, s, wire.Config{Idle: &wire.IdleConfig{Timeout: &quiet}})
}

// owe has line said at the next quiet spell, which it makes soon. line is written when it
// is said, in the language of then. Call it in a step.
//
// Known bug, kept as in Python: there is room for one line, so a press on the language
// toggle right after a booking takes the place of the line that says it is booked.
func (c *call) owe(ctx context.Context, s *voqalize.Session, line func() string) error {
	c.owed = line
	return c.waitFor(ctx, s, sayQuiet)
}

// send makes a move on the page now. The page makes its moves one after the other, so the
// fields of a card fill in turn; in the Stage's own queue a newer move takes the place of
// an older one. Call it in a step.
func (c *call) send(move stage.Move, args ...stage.ToolArg) (callRef string, err error) {
	return c.stage.Send(move.ID, args, stage.SendOptions{NoQueue: true})
}

func arg(name string, value stage.ArgValue) stage.ToolArg {
	return stage.ToolArg{Name: name, Value: value}
}

// initText is the first of the fields of the page's init that says something, as text.
func initText(init any, fields ...string) string {
	form, ok := init.(*kit.Dict)
	if !ok {
		return ""
	}
	for _, field := range fields {
		if v, _ := form.Get(field); kit.Truthy(v) {
			return kit.PyStr(v)
		}
	}
	return ""
}
