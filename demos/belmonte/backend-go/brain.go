// Package belmonte is Kasia: the concierge in the guest app of Hotel Belmonte, a fictional
// resort (demos/belmonte/frontend). A guest asks for what they would call the front desk
// for, and she does it on their screen as she talks: check-in and check-out, food and
// drinks, the spa, activities, meeting rooms, visitors, housekeeping and the like.
//
// Every change of the screen is a Stage move. Tools send them, and the model writes {go:}
// and {show:} cues into its speech. The guest decides: a move opens, fills and selects,
// and the guest presses the button of all that costs money or lets someone in. The app
// says that they did, and the brain answers with a line of its own.
//
//   - brain.go: one call, its state and its lock, and the turns.
//   - stay.go: the stay as the concierge knows it, and the note in front of what a guest says.
//   - page.go: what the app reports, and what became of the moves.
//   - fields.go: what the app sends, read with care.
//   - tools.go: what the model may do, and what the tools share. The tools are in
//     checkin.go, checkout.go, menus.go, spa.go, activities.go, meetings.go and desk.go.
//   - words.go: the guest's words, matched with what the hotel has.
//   - prompt.go, prompt.tmpl, persona.go: what the model is told, and who it is.
//   - hotel: the data and the rules, which Python and the app have too.
//   - scene: the moves, generated from the app's scene.json.
//   - spoken: room numbers for the voice, and times and days from the guest.
package belmonte

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/openai"
	"github.com/voqalize/voqalize-go/stage"
	"github.com/voqalize/voqalize-go/voice"
	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/host"
	"github.com/voqalize/voqalize/go/brainkit/kit"

	"github.com/voqalize/voqalize/demos/belmonte/backend-go/hotel"
	"github.com/voqalize/voqalize/demos/belmonte/backend-go/scene"
	"github.com/voqalize/voqalize/demos/belmonte/backend-go/spoken"
)

// Brain is how a server hosts this demo.
var Brain = host.Brain{Name: "belmonte", New: newBrain}

// The quiet before OnUserIdle: as a rule, when a guest is reading a menu or a bill and is
// left to it, and when the brain owes them a line.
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

// call is everything a redial keeps: the conversation, the Stage, and the state below.
//
// The Stage and the fields under it are used in a [call.step] and nowhere else.
type call struct {
	*openai.OpenAIBrain
	fallback kit.FallbackLine
	onTurn   kit.StageTurn // its lock is the call's, see step

	stage    *stage.Stage
	stay     *stay
	lastNote string // the last note on the stay that the model was given
	owed     string // a line to say at the next quiet spell
}

func newBrain(_ context.Context, deps *host.Deps, _ voqalize.Identity) (voqalize.Brain, error) {
	client, err := deps.OpenAI()
	if err != nil {
		return nil, err
	}
	c := &call{stay: newStay("arrival")}
	c.OpenAIBrain = openai.New(&client.Responses, openai.Options{
		SystemInstruction: systemInstruction(c.stay.scenario),
		Model:             "gpt-6.1-terra",
		// At low, the model skipped screen moves that it had just promised.
		Reasoning: "medium",
		Tools:     func() []voice.Tool { return c.tools() },
	})
	c.stage = c.newStage(time.Now)
	return &brain{call: c}, nil
}

// newStage is the director of this call's screen. A move that the app has not answered in
// its time, by the clock, is given up.
func (c *call) newStage(clock func() time.Time) *stage.Stage {
	return stage.NewStage(c.onTurn.Dispatch, scene.Moves, stage.StageOptions{
		Clock: clock,
		// The Stage logs its moves' arguments and the sentences around its cues, and so what
		// the guest asked for and whom they expect. page.go logs what became of each move.
		Logger: slog.New(slog.DiscardHandler),
	})
}

// step runs do with the call locked and the Stage sending on s, the session the hook or
// the tool was handed. What do changes and the moves that show it are one step: turns
// overlap, and the app's messages come beside them. One lock is enough here, since nothing
// needs the state while the Stage is at work.
//
// Never call it inside itself. do must not wait for anything: it
// may change state, use the Stage, dispatch, add a note and call kit.ConfigureSoon, which
// only queue. No speaking, no Configure and no log line.
func (c *call) step(s *voqalize.Session, do func() error) error {
	return c.onTurn.With(s, do)
}

// OnSessionStart takes the stay that the app shows. On a redial it goes on with the call
// as it was instead, and not with the stay the call began with.
func (b *brain) OnSessionStart(ctx context.Context, s *voqalize.Session) error {
	if old, ok := calls.Take(s.ID()); ok {
		b.call = old.call
		b.ForgetUnfinalized(s)
		b.rejoined = true
	} else {
		init, err := parseFields(s.Init())
		if err != nil {
			return err
		}
		err = b.step(s, func() error {
			b.stay = stayFrom(init.object("stay"))
			if page := init.text("page"); page != "" {
				b.stay.page = page
			}
			b.SetSystemInstruction(systemInstruction(b.stay.scenario))
			return nil
		})
		if err != nil {
			return err
		}
	}
	calls.Hold(s.ID(), b)
	slog.InfoContext(ctx, "belmonte: session start", "rejoined", b.rejoined)

	cfg := wire.Config{
		STT:  &wire.STTConfig{Language: &persona.Language, Patience: new(kit.Patience)},
		TTS:  &wire.TTSConfig{Voice: new(persona.speaking().Voice), Language: &persona.Language},
		Idle: &wire.IdleConfig{Timeout: new(idleQuiet)},
	}
	if s.CanRedial() {
		cfg.Redial = &wire.RedialConfig{Enabled: new(true)}
	}
	return s.Configure(ctx, cfg)
}

// OnSessionEnd runs when the socket has closed: a hang-up, or a drop that Voqalize may
// dial again after.
func (b *brain) OnSessionEnd(_ context.Context, s *voqalize.Session) error {
	calls.Dropped(s.ID(), b)
	return nil
}

// Greet opens the call without asking the model. On a redial the guest was greeted long
// ago.
func (b *brain) Greet(_ context.Context, s *voqalize.Session) (line string, err error) {
	if b.rejoined {
		return "", nil
	}
	err = b.step(s, func() error {
		line = spoken.Text(persona.greeting(hotel.Data.Guest.FirstName, b.stay.checkedIn))
		return nil
	})
	return line, err
}

// OnUserMessage is the guest's turn. Where the stay stands goes in front of their words
// when it is not what the model read last.
func (c *call) OnUserMessage(ctx context.Context, s *voqalize.Session, msg voqalize.UserMessage, out voqalize.Speaker) error {
	err := c.step(s, func() error {
		c.owed = ""
		c.settleExpired()
		if note := c.stay.String(); note != c.lastNote {
			c.AppendNote("[" + note + "]")
			c.lastNote = note
		}
		c.AppendNote(msg.Text)
		return nil
	})
	if err != nil {
		return err
	}
	return c.respond(ctx, s, spoken.Speaker(out))
}

// turn is what one turn has to keep: turns overlap, so it is in the turn's ctx and not in
// the call. The tools write it in a step.
type turn struct {
	said strings.Builder // the model's own words, without the cues

	must string // a line for the guest whatever the model said: what could not be done

	// next is the step that an action leaves to the guest, "Press Book when you're ready."
	// It is said when the model named none of cover, the button in small letters.
	next  string
	cover []string
}

type turnKey struct{}

func turnOf(ctx context.Context) *turn {
	if t, ok := ctx.Value(turnKey{}).(*turn); ok {
		return t
	}
	return &turn{} // a tool called outside a turn, in a test
}

// owes is the brain's own line at the end of the turn, or "".
func (t *turn) owes() string {
	if t.must != "" {
		return t.must
	}
	said := kit.Lower(t.said.String())
	if kit.Strip(said) == "" { // then the fallback line has said it
		return ""
	}
	for _, c := range t.cover {
		if strings.Contains(said, c) {
			return ""
		}
	}
	return t.next
}

// listener keeps the words that pass through it.
type listener struct {
	voqalize.Speaker
	turn *turn
}

func (l listener) Chunk(text string) error {
	l.turn.said.WriteString(text)
	return l.Speaker.Chunk(text)
}

// respond is the model's turn. Its cues go to the app and not to the voice. One of the
// brain's own lines is said if the turn moved the screen in silence, and then the line that
// the turn owes the guest.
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
	err = c.step(s, func() error {
		line = t.owes()
		return nil
	})
	if err == nil && line != "" {
		slog.InfoContext(ctx, "belmonte: the brain adds a line", "could_not", line == t.must)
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
	said := c.SayLine(spoken.Speaker(out), line, voice.SayLineOptions{Remember: true})
	return errors.Join(said, c.step(s, func() error {
		if c.owed != "" {
			return nil // the guest pressed another button meanwhile
		}
		return c.waitFor(ctx, s, idleQuiet)
	}))
}

// waitFor sets the quiet before the next OnUserIdle. Call it in a step.
func (c *call) waitFor(ctx context.Context, s *voqalize.Session, quiet time.Duration) error {
	return kit.ConfigureSoon(ctx, s, wire.Config{Idle: &wire.IdleConfig{Timeout: &quiet}})
}

// owe has line said at the next quiet spell, which it makes soon. Call it in a step.
//
// Known bug, kept as in Python: there is room for one line, so when the guest presses two
// buttons at once they hear of the second only.
func (c *call) owe(ctx context.Context, s *voqalize.Session, line string) error {
	c.owed = line
	return c.waitFor(ctx, s, sayQuiet)
}

// send makes a move in the app. Call it in a step.
//
// Known bug, kept as in Python: the app is sent one move at a time, and of those that
// wait the Stage keeps the last one only. When a reply calls three tools, the second one's
// change never reaches the screen, though the call's state has it. A move that is just
// like the one before it is an error.
func (c *call) send(move stage.Move, args ...stage.ToolArg) error {
	_, err := c.stage.Send(move.ID, args, stage.SendOptions{})
	return err
}

func arg(name string, value stage.ArgValue) stage.ToolArg {
	return stage.ToolArg{Name: name, Value: value}
}
