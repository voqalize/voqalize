// Package holidays is Kasia: the trip planner of Wanderloom Holidays, a fictional Indian
// holiday company (demos/holidays/frontend). The visitor says what they want in a sentence
// or two, and she builds the holiday on their screen: the brief, the flights, a hotel in
// each city, activities day by day, and a priced package that ends at a review page, where
// they pay themselves.
//
// Every change of the screen is a Stage move. Tools send them, and the model writes {show:},
// {step:} and {go:} cues into its speech. The page reports what the visitor does by hand,
// and the brain takes it into its own copy of the trip.
//
// She leads. A pick, such as a flight, does not wait for a second request to the model: the
// model is told before the pick what comes after it, and says both in one reply. Where it
// does not, the brain says the next step itself. See lead.go and turn.go.
//
//   - brain.go: one call, its state and its lock, and the turns.
//   - turn.go: the line that a turn may still owe the visitor when the model is done.
//   - lead.go: which step is next, and the brain's own words for it.
//   - note.go: the trip as the model reads it.
//   - page.go: what the page reports, and what became of the moves.
//   - fields.go: what the page sends, read with care.
//   - tools.go: what the model may do. The tools are in brief.go, flights.go, hotels.go,
//     activities.go and package.go.
//   - words.go: the visitor's words, matched with what is sold.
//   - prompt.go, prompt.tmpl, persona.go: what the model is told, and who she is.
//   - language.go, actions.go: a second language, for the day there is one.
//   - trip: what is sold, and the days and prices of a trip, which Python and the page have
//     too.
//   - scene: the moves, generated from the page's scene.json.
//   - spoken: amounts in speech, both ways.
package holidays

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/openai"
	"github.com/voqalize/voqalize-go/stage"
	"github.com/voqalize/voqalize-go/voice"
	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/host"
	"github.com/voqalize/voqalize/go/brainkit/kit"

	"github.com/voqalize/voqalize/demos/holidays/backend-go/scene"
	"github.com/voqalize/voqalize/demos/holidays/backend-go/spoken"
	"github.com/voqalize/voqalize/demos/holidays/backend-go/trip"
)

// Brain is how a server hosts this demo.
var Brain = host.Brain{Name: "holidays", New: newBrain}

// The quiet before OnUserIdle: as a rule, when a visitor is reading a package and is left
// to it, and when the brain has a line for them.
const (
	idleQuiet = 30 * time.Second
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
// The Stage and the fields under it are used in a [call.step] and nowhere else.
type call struct {
	*openai.OpenAIBrain
	fallback kit.FallbackLine
	onTurn   kit.StageTurn // its lock is the call's, see step
	today    time.Time

	// language is written in a step and read anywhere: the voice asks for it with every
	// piece of speech, some of them while the lock is held.
	language atomic.Pointer[speaking]

	stage      *stage.Stage
	page       string // the page the visitor is on
	trip       trip.Trip
	flightSort scene.FlightsSort // as the page lists the flights, so that "the second" is its second
	heard      []string          // the visitor's last three turns, the newest first
	lastNote   string            // the last trip that the model was told of
	owed       string            // a line to say at the next quiet spell
}

func newBrain(_ context.Context, deps *host.Deps, _ voqalize.Identity) (voqalize.Brain, error) {
	client, err := deps.OpenAI()
	if err != nil {
		return nil, err
	}
	c := &call{today: today(), page: "plan", trip: trip.New(), flightSort: scene.FlightsSortRecommended}
	c.language.Store(persona.speaking(""))
	c.OpenAIBrain = openai.New(&client.Responses, openai.Options{
		SystemInstruction: systemInstruction(c.page, c.language.Load(), c.today),
		Model:             "gpt-6.1-terra",
		// At low, the model skipped screen moves that it had just promised.
		Reasoning: "medium",
		Tools:     func() []voice.Tool { return c.tools() },
	})
	c.stage = c.newStage(time.Now)
	return &brain{call: c}, nil
}

// today is the date, for the whole of a call. As in Python it is London's and not India's,
// where the day begins five and a half hours earlier.
func today() time.Time {
	y, m, d := kit.Now().UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// newStage is the director of this call's screen. A move that the page has not answered in
// its time, by the clock, is given up.
func (c *call) newStage(clock func() time.Time) *stage.Stage {
	return stage.NewStage(c.onTurn.Dispatch, scene.Moves, stage.StageOptions{
		Mirror: stage.NewMirror(scene.Spec),
		Clock:  clock,
		// The Stage logs its moves' arguments and the sentences around its cues, and so who
		// travels, when and where. page.go logs what became of each move instead.
		Logger: slog.New(slog.DiscardHandler),
	})
}

// step runs do with the call locked and the Stage sending on s, the session the hook or
// the tool was handed. What do changes and the moves that show it are one step: turns
// overlap, and the page's messages come beside them.
//
// Never call it inside itself. do must not wait for anything: it may change state, use the
// Stage, dispatch, add a note and call kit.ConfigureSoon, which only queue. No speaking, no
// Configure and no log line.
func (c *call) step(s *voqalize.Session, do func() error) error {
	return c.onTurn.With(s, do)
}

// OnSessionStart takes the page, the language and any trip that the visitor has built by
// hand. On a redial it goes on with the call as it was instead, and not with what the page
// began it with.
func (b *brain) OnSessionStart(ctx context.Context, s *voqalize.Session) error {
	if old, ok := calls.Take(s.ID()); ok {
		b.call = old.call
		b.ForgetUnfinalized(s)
		b.rejoined = true
	} else {
		init, err := kit.ParseJSON(s.Init())
		if err != nil {
			return fmt.Errorf("holidays: the page's init is no JSON: %w", err)
		}
		if err := b.step(s, func() error { b.begin(asFields(init)); return nil }); err != nil {
			return err
		}
	}
	calls.Hold(s.ID(), b)
	slog.InfoContext(ctx, "holidays: session start", "rejoined", b.rejoined)

	cfg := legs(b.language.Load())
	cfg.Idle = &wire.IdleConfig{Timeout: new(idleQuiet)}
	if s.CanRedial() {
		cfg.Redial = &wire.RedialConfig{Enabled: new(true)}
	}
	return s.Configure(ctx, cfg)
}

// begin starts the call with what the page says.
func (c *call) begin(page fields) {
	if page["page"] == "home" {
		c.page = "home"
	}
	l := persona.speaking(page.text("lang"))
	c.language.Store(l)
	c.SetSystemInstruction(systemInstruction(c.page, l, c.today))
	c.trip = tripFrom(asFields(page["trip"]))
	if c.trip.Destination != nil {
		c.AppendNote("[The visitor already started a trip on screen. " + tripNote(c.trip) + "]")
	}
}

// OnSessionEnd runs when the socket has closed: a hang-up, or a drop that Voqalize may
// dial again after.
func (b *brain) OnSessionEnd(_ context.Context, s *voqalize.Session) error {
	calls.Dropped(s.ID(), b)
	return nil
}

// Greet opens the call without asking the model. On a redial the visitor was greeted long
// ago.
func (b *brain) Greet(_ context.Context, s *voqalize.Session) (line string, err error) {
	if b.rejoined {
		return "", nil
	}
	err = b.step(s, func() error {
		l := b.language.Load()
		line = spoken.Text(persona.greeting(l, b.page), l.Tag)
		return nil
	})
	return line, err
}

// speaker is out with every amount in a form that the voice reads right.
func (c *call) speaker(out voqalize.Speaker) voqalize.Speaker {
	return spoken.Speaker(out, func() string { return c.language.Load().Tag })
}

// OnUserMessage is the visitor's turn. In front of their words goes the trip, when it is
// not what the model read last, and after them the amounts they said.
func (c *call) OnUserMessage(ctx context.Context, s *voqalize.Session, msg voqalize.UserMessage, out voqalize.Speaker) error {
	err := c.step(s, func() error {
		c.stage.VisitorSpoke()
		c.heard = append([]string{msg.Text}, c.heard[:min(2, len(c.heard))]...)
		c.owed = ""
		c.settleExpired()
		if err := c.trip.Check(); err != nil {
			return err
		}
		if note := tripNote(c.trip); note != c.lastNote {
			c.lastNote = note
			note = "[Trip now: " + note + " " + nextNote(c.trip) + "]"
			if ahead := ahead(c.trip, nil); ahead != "" {
				note += "\n" + ahead
			}
			c.AppendNote(note)
		}
		c.AppendNote(msg.Text)
		if amounts := spoken.Note(msg.Text); amounts != "" {
			c.AppendNote(amounts)
		}
		return nil
	})
	if err != nil {
		return err
	}
	return c.respond(ctx, s, c.speaker(out))
}

// respond is the model's turn. Its cues go to the page and not to the voice. One of the
// brain's own lines is said if the turn moved the screen in silence, and then the line that
// the turn still owes: every turn that moves the plan ends on where it goes next.
func (c *call) respond(ctx context.Context, s *voqalize.Session, out voqalize.Speaker) error {
	t := &turn{}
	ctx = context.WithValue(ctx, turnKey{}, t)
	err := c.fallback.SpeakIfSilent(ctx, c, out, func(ctx context.Context, out voqalize.Speaker) error {
		return c.Respond(ctx, s, c.onTurn.Speaker(s, c.stage.Cued(listener{out, t})))
	}, nil)
	if err != nil {
		return err
	}
	var line string
	var owes bool
	err = c.step(s, func() error {
		line, owes = t.owes()
		return nil
	})
	if err == nil && owes {
		slog.InfoContext(ctx, "holidays: the brain adds a line", "chars", len(line))
		err = c.SayLine(out, line, voice.SayLineOptions{Remember: true})
	}
	if err != nil {
		return err
	}
	return c.step(s, func() error {
		c.stage.EndTurn()
		return nil
	})
}

// OnUserIdle is a quiet spell: the brain says the line that it owes, or nothing.
func (c *call) OnUserIdle(ctx context.Context, s *voqalize.Session, _ voqalize.UserIdle, out voqalize.Speaker) error {
	var line string
	err := c.step(s, func() error {
		c.settleExpired()
		if line, c.owed = c.owed, ""; line != "" {
			return nil // the quiet is set after the line, below
		}
		// In the same step as the look at what is owed: a line that is owed from now on sets
		// its own quiet, after this one.
		return c.waitFor(ctx, s, idleQuiet)
	})
	if err != nil || line == "" {
		return err
	}
	said := c.SayLine(c.speaker(out), line, voice.SayLineOptions{Remember: true})
	return errors.Join(said, c.step(s, func() error {
		if c.owed != "" {
			return nil // the visitor did something else meanwhile
		}
		return c.waitFor(ctx, s, idleQuiet)
	}))
}

// waitFor sets the quiet before the next OnUserIdle. Call it in a step.
func (c *call) waitFor(ctx context.Context, s *voqalize.Session, quiet time.Duration) error {
	return kit.ConfigureSoon(ctx, s, wire.Config{Idle: &wire.IdleConfig{Timeout: &quiet}})
}

// saySoon has line said at the next quiet spell, which it makes soon. A line that still
// waits gives way to it. Call it in a step.
func (c *call) saySoon(ctx context.Context, s *voqalize.Session, line string) error {
	c.owed = line
	return c.waitFor(ctx, s, sayQuiet)
}

// send makes a move on the page. Call it in a step.
//
// Known bug, kept as in Python: the page is sent one move at a time, and of those that wait
// the Stage keeps the last one only. When a reply calls several tools, a change in the
// middle never reaches the screen, though the trip has it. A move that is just like the one
// before it is an error.
func (c *call) send(move stage.Move, args ...stage.ToolArg) error {
	_, err := c.stage.Send(move.ID, args, stage.SendOptions{})
	return err
}

func arg(name string, value stage.ArgValue) stage.ToolArg {
	return stage.ToolArg{Name: name, Value: value}
}
