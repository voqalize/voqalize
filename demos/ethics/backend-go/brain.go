// Package ethics is Priya: she answers the Speak-Up helpline of Sutrava, a fictional
// clothing company (demos/ethics/frontend). She listens first and finds out what the call
// is about. A matter for customer care or HR she notes and closes. For a real concern she
// asks the questions of the case one at a time and fills the workspace on the caller's
// screen as they speak, until they read her write-up and press Submit themselves.
//
// The intake graph (data/intake.json) decides everything: the steps, the next question,
// when the report is ready, how urgent it is and who gets it. The brain keeps the answers
// as the page has them, and the model reads them in a note before each turn. Every move on
// the screen is a Stage move.
//
// What people say here can put them at risk. Nothing of it is ever logged: no word, no
// answer, not even which kind of matter it is. The caller types their own name and contact
// on the page, which never sends them.
//
//   - brain.go: one call, its state and its lock, and the turns.
//   - page.go: what the page reports, and what became of the moves.
//   - note.go: the note in front of what the caller says, and the next question.
//   - tools.go, closing.go: what the model may do.
//   - language.go: English and Hindi.
//   - prompt.go, prompt.tmpl, lines.go: what the model is told, and the brain's own lines.
//   - graph.go, persona.go: the data files, which Python and the page read too.
//   - report.go, answers.go, places.go: the rules of the intake, held to the page's.
//   - actions.go: what the brain and the page say beside Stage.
//   - scene: the moves, generated from the page's scene.json.
//   - spoken: amounts in speech, both ways.
package ethics

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/openai"
	"github.com/voqalize/voqalize-go/stage"
	"github.com/voqalize/voqalize-go/voice"
	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/host"
	"github.com/voqalize/voqalize/go/brainkit/kit"

	"github.com/voqalize/voqalize/demos/ethics/backend-go/scene"
	"github.com/voqalize/voqalize/demos/ethics/backend-go/spoken"
)

// Brain is how a server hosts this demo.
var Brain = host.Brain{Name: "ethics", New: newBrain}

// The quiet before the agent may speak up by itself: as a rule, and when it owes the
// caller a line.
const (
	idleQuiet = 15 * time.Second
	sayQuiet  = 400 * time.Millisecond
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
	stage     *stage.Stage
	onTurn    kit.StageTurn
	switching sync.Mutex // held through a change of language; see language.go

	mu       sync.Mutex
	lang     string
	report   report
	resumed  bool // the workspace was open before the call
	turns    int
	openedAt int      // the turn the track was opened in
	heard    []string // the caller's last three turns, the newest last
	floors   int      // how many landed lines were said
	nudged   map[nudge]bool
	owed     func() string // a line to say at the next quiet spell
}

func newBrain(_ context.Context, deps *host.Deps, _ voqalize.Identity) (voqalize.Brain, error) {
	client, err := deps.OpenAI()
	if err != nil {
		return nil, err
	}
	c := &call{
		lang:   persona.DefaultLanguage,
		report: report{passed: map[string]bool{}},
		nudged: map[nudge]bool{},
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
		Resolve: c.resolve,
		Mirror:  stage.NewMirror(scene.Spec),
		Clock:   clock,
		// The Stage logs its moves' arguments, which are the report, and the sentences
		// around its cues. page.go logs what became of each move instead.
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

// OnSessionStart puts both legs in the language of the page's toggle, and opens the
// report the tab already has. On a redial it goes on with the call as it was instead.
func (b *brain) OnSessionStart(ctx context.Context, s *voqalize.Session) error {
	if old, ok := calls.Take(s.ID()); ok {
		b.call = old.call
		b.ForgetUnfinalized(s)
		b.rejoined = true
	} else {
		init, err := kit.ParseJSON(s.Init())
		if err != nil {
			return fmt.Errorf("ethics: the page's init: %w", err)
		}
		b.lang = persona.tag(cmp.Or(text(in(init, "lang")), text(in(init, "language"))))
		b.resume(in(init, "intake"))
	}
	calls.Hold(s.ID(), b)

	cfg := legs(b.language())
	cfg.Idle = &wire.IdleConfig{Timeout: new(idleQuiet)}
	if s.CanRedial() {
		cfg.Redial = &wire.RedialConfig{Enabled: new(true)}
	}
	slog.InfoContext(ctx, "ethics: session start", "rejoined", b.rejoined, "language", *cfg.TTS.Language)
	return s.Configure(ctx, cfg)
}

// resume takes over a report that is open in the tab from before the call.
func (c *call) resume(intake any) {
	r := &c.report
	if track, _ := in(intake, "track").(string); graph.Tracks.has(track) {
		r.track, c.resumed = Track(track), true
	}
	if given, ok := in(intake, "answers").(*kit.Dict); ok {
		r.answers.given = *given
	}
	r.step = text(in(intake, "step"))
}

// OnSessionEnd runs when the socket has closed: a hang-up, or a drop that Voqalize may
// dial again after.
func (b *brain) OnSessionEnd(_ context.Context, s *voqalize.Session) error {
	calls.Dropped(s.ID(), b)
	return nil
}

// Greet opens the call without asking the model, and never asks who they are. On a redial
// the caller was greeted long ago.
func (b *brain) Greet(context.Context, *voqalize.Session) (string, error) {
	if b.rejoined {
		return "", nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	greeting := openingLine
	if b.resumed {
		greeting = resumedLine
	}
	return fill(greeting[b.lang], "name", persona.Name), nil
}

var devanagari = regexp.MustCompile(`[\x{0900}-\x{097F}]`)

// OnUserMessage is the caller's turn. The model reads the report as it stands, then what
// they said, and then what the brain makes of it.
func (c *call) OnUserMessage(ctx context.Context, s *voqalize.Session, msg voqalize.UserMessage, out voqalize.Speaker) error {
	var inHindi bool
	err := c.step(s, func() error {
		c.turns++
		c.heard = append(c.heard[max(0, len(c.heard)-2):len(c.heard):len(c.heard)], msg.Text)
		c.stage.VisitorSpoke()
		c.settleExpired()
		inHindi = c.lang != "hi" && persona.speaks("hi") && devanagari.MatchString(msg.Text)
		return nil
	})
	if err != nil {
		return err
	}
	if inHindi {
		if err := c.speak(ctx, s, "hi", s.Configure); err != nil {
			return err
		}
	}
	err = c.step(s, func() error {
		c.AppendNote(c.note())
		c.AppendNote(msg.Text)
		if spoken.HasContact(msg.Text) {
			c.AppendNote("[They said a phone number or an email aloud. Never repeat it, write it or use " +
				"it: they type their own contact on the anonymity card, if they want to.]")
		} else if note := spoken.Note(msg.Text); note != "" {
			c.AppendNote(note)
		}
		r := &c.report
		if (r.track == Service || r.track == HR) && !r.noted && c.turns > c.openedAt {
			c.AppendNote("[This is a service or HR matter: close it now with close_noted in this " +
				"response (with the order number if they gave one).]")
		}
		return nil
	})
	if err != nil {
		return err
	}
	return c.respond(ctx, s, spoken.Speaker(out, c.language))
}

// respond is the model's turn, and then the one line of the brain's own that it calls for,
// if any. Cues go to the page and not to the voice.
func (c *call) respond(ctx context.Context, s *voqalize.Session, out voqalize.Speaker) error {
	said := &listener{Speaker: out}
	var after ending
	err := c.Respond(context.WithValue(ctx, endingKey{}, &after), s, c.onTurn.Speaker(s, c.stage.Cued(said)))
	if err != nil {
		return err // the turn was cut: what it promised is still to be kept
	}
	var line string
	err = c.step(s, func() error {
		line = c.lastLine(after, said)
		return nil
	})
	if err != nil {
		return err
	}
	if said.units == 0 && line != "" {
		slog.InfoContext(ctx, "ethics: the model said nothing, and the brain speaks")
	}
	if line != "" {
		if err := c.SayLine(c.onTurn.Speaker(s, c.stage.Cued(out)), line, voice.SayLineOptions{Remember: true}); err != nil {
			return err
		}
	}
	return c.step(s, func() error {
		c.stage.EndTurn()
		return nil
	})
}

// listener is a Speaker that keeps what went through it.
type listener struct {
	voqalize.Speaker
	units int
	text  strings.Builder
}

func (l *listener) Start() (int64, error) {
	l.units++
	return l.Speaker.Start()
}

func (l *listener) Chunk(text string) error {
	l.text.WriteString(text)
	return l.Speaker.Chunk(text)
}

// ending is what the tools of a turn leave for its end, in the turn's context. The last
// tool wins. It is written and read in a step.
type ending struct {
	line   string // to say in any case: the brain answers for the step it took
	landed landed // what filled the screen, if the model should say nothing
}

type endingKey struct{}

// endWith has the turn end on a line of the brain's own.
func endWith(ctx context.Context, line string) {
	if after, ok := ctx.Value(endingKey{}).(*ending); ok {
		after.line = line
	}
}

// landed is a kind of move that a silent turn may have made.
type landed string

const (
	landedNoted    landed = "noted"
	landedBegin    landed = "begin"
	landedStep     landed = "step"
	landedEvidence landed = "evidence"
)

// show records that a move filled the screen.
func (l landed) show(ctx context.Context) {
	if after, ok := ctx.Value(endingKey{}).(*ending); ok {
		after.landed = l
	}
}

// lastLine is what the brain says after the model, or "". kit.FallbackLine does not know
// of a line that is owed in any case, nor of the question to go on with. Call it in a step.
func (c *call) lastLine(after ending, said *listener) string {
	r := &c.report
	switch {
	case after.line != "" || after.landed == "":
		return after.line
	case said.units == 0:
		// The caller is never left in silence before a filled screen.
		next := c.nextQuestion()
		if after.landed == landedEvidence && next == c.question("evidence") {
			return next // it says itself where to drop the files
		}
		lines := landedLines[after.landed][c.lang]
		c.floors++
		return kit.Strip(lines[(c.floors-1)%len(lines)] + " " + next)
	case r.ready() && !r.reviewed && len(r.next()) == 0 && !strings.HasSuffix(kit.Strip(said.text.String()), "?"):
		// The last answer is in, and the model did not offer the write-up.
		return allDoneLine[c.lang]
	}
	return ""
}

// OnUserIdle is a quiet spell: the brain says the line it owes, or nudges, or stays quiet.
func (c *call) OnUserIdle(ctx context.Context, s *voqalize.Session, _ voqalize.UserIdle, out voqalize.Speaker) error {
	var line string
	err := c.step(s, func() error {
		c.settleExpired()
		if c.owed != nil {
			line, c.owed = c.owed(), nil
		} else if spot := c.nudgeAbout(); spot != "" {
			line, c.nudged[spot] = nudges[spot][c.lang], true
		}
		return nil
	})
	if err != nil {
		return err
	}
	if line != "" {
		err = c.SayLine(spoken.Speaker(out, c.language), line, voice.SayLineOptions{Remember: true})
	}
	// Back to the usual quiet, unless another line has come to be owed since.
	return errors.Join(err, c.step(s, func() error {
		if c.owed != nil {
			return nil
		}
		return c.waitFor(ctx, s, idleQuiet)
	}))
}

// nudge is a place where a caller may need a word.
type nudge string

const (
	nudgeReview   nudge = "review"
	nudgeEvidence nudge = "evidence"
	nudgeContact  nudge = "contact"
)

// nudgeAbout is where the caller is stuck, or "" when there is nothing to say or it was
// said before.
func (c *call) nudgeAbout() (spot nudge) {
	r := &c.report
	mode := r.answers.text("anonymity")
	switch {
	case r.filed || r.noted:
	case r.reviewed:
		spot = nudgeReview
	case r.step == "evidence" && len(r.evidence) == 0:
		spot = nudgeEvidence
	case (mode == "named" || mode == "confidential") && !r.contactGiven:
		spot = nudgeContact
	}
	if c.nudged[spot] {
		return ""
	}
	return spot
}

// waitFor sets the quiet before the next OnUserIdle. Call it in a step.
func (c *call) waitFor(ctx context.Context, s *voqalize.Session, quiet time.Duration) error {
	return kit.ConfigureSoon(ctx, s, wire.Config{Idle: &wire.IdleConfig{Timeout: &quiet}})
}

// owe has line said at the next quiet spell, which it makes soon. line is written when it
// is said. Call it in a step.
func (c *call) owe(ctx context.Context, s *voqalize.Session, line func() string) error {
	c.owed = line
	return c.waitFor(ctx, s, sayQuiet)
}

// send makes a move on the page now. The page makes its moves one after the other, so the
// steps fill in turn; in the Stage's own queue a newer move takes the place of an older
// one. Call it in a step.
func (c *call) send(move stage.Move, args ...stage.ToolArg) error {
	_, err := c.stage.Send(move.ID, args, stage.SendOptions{NoQueue: true})
	return err
}

func arg(name string, value stage.ArgValue) stage.ToolArg {
	return stage.ToolArg{Name: name, Value: value}
}
