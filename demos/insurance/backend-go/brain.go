// Package insurance is Ananya: the guide on the website of Chhatri Insurance, a fictional
// Indian insurer (demos/insurance/frontend). She has a job for each page the customer is
// on: a quote in a few sentences instead of a long form, "am I covered if…" out of the
// customer's own policy wording, and a claim, which she leads one question at a time.
//
// Every move on the screen is a Stage move that a tool sends, and the page reports what
// the customer does. A turn of a claim always ends on the next question: a tool leaves the
// line for it with [owe], and the brain says it when the model does not.
//
//   - brain.go: one call, its state and its lock, and the turns.
//   - page.go: what the page reports, and what became of the moves.
//   - tools.go: what the model may do, and the tools of the site and the policies.
//   - quote.go, claimtools.go: the tools of the quote and of the claim.
//   - claim.go: the claim form's rules and what is filled in.
//   - search.go: finding a clause.
//   - language.go: English and Hindi.
//   - prompt.go, prompt.tmpl, lines.go: what the model is told, and the brain's own lines.
//   - store.go, persona.go: the data files, which Python and the page read too.
//   - rating: the quote engine, held to the page's by its fixtures.
//   - amounts: rupee amounts in speech, both ways.
//   - scene: the moves, generated from the page's scene.json.
package insurance

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/openai"
	"github.com/voqalize/voqalize-go/stage"
	"github.com/voqalize/voqalize-go/voice"
	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/host"
	"github.com/voqalize/voqalize/go/brainkit/kit"

	"github.com/voqalize/voqalize/demos/insurance/backend-go/amounts"
	"github.com/voqalize/voqalize/demos/insurance/backend-go/scene"
)

// Brain is how a server hosts this demo.
var Brain = host.Brain{Name: "insurance", New: newBrain}

// The quiet before the agent may speak up by itself: as a rule, when the brain has a line
// for the customer, and when the model has something to talk about.
const (
	idleQuiet = 12 * time.Second
	sayQuiet  = 400 * time.Millisecond
	talkQuiet = 1500 * time.Millisecond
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
	fallback  kit.FallbackLine
	switching sync.Mutex    // held through a change of language; see call.speak
	onTurn    kit.StageTurn // its lock is the call's, see step
	today     time.Time     // in India, when the call began

	stage   *stage.Stage
	lang    string
	job     job
	route   string            // the page the customer is on, "quote/car"
	builder string            // the product of the quote builder on screen, "" for none
	quotes  map[string]*quote // by product
	claim   claim
	say     string // a line to say at the next quiet spell
	talk    string // what to ask the model for then, when there is no line
}

// india is the time that the customer's dates are in.
var india = time.FixedZone("IST", 5*3600+1800)

func newBrain(_ context.Context, deps *host.Deps, _ voqalize.Identity) (voqalize.Brain, error) {
	client, err := deps.OpenAI()
	if err != nil {
		return nil, err
	}
	c := &call{today: kit.Now().In(india), quotes: map[string]*quote{}}
	c.OpenAIBrain = openai.New(&client.Responses, openai.Options{
		SystemInstruction: systemInstruction,
		Model:             "gpt-6.1-terra",
		// At low, the model skipped screen moves that it had just promised.
		Reasoning: "medium",
		Tools:     func() []voice.Tool { return c.tools() },
	})
	c.stage = c.newStage(time.Now)
	return &brain{call: c}, nil
}

// newStage is the director of this call's screen. A move that the page has not answered in
// its time, by the clock, is given up.
func (c *call) newStage(clock func() time.Time) *stage.Stage {
	return stage.NewStage(c.onTurn.Dispatch, scene.Moves, stage.StageOptions{
		Clock: clock,
		// The Stage logs its moves' arguments and what was said around them: a claim holds
		// what is wrong with somebody, and where. page.go logs what became of each move.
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

// job is what the agent is there for on the page the customer is on. Its text is what the
// model reads.
type job string

const (
	atHome     job = "HOME: find out whether they want a quote, an answer about their cover, or to make a claim, and take them there with go_to."
	quoting    job = "QUOTE: build their quote from what they say with update_quote."
	explaining job = "POLICIES: answer 'am I covered if…' with search_policy, then say it plainly and mark_clause."
	claiming   job = "CLAIM: lead the claim one question at a time: fill each answer with fill_claim the moment it is given, confirm it in a few words, and ask the next question the tool gives you."
)

// id is the job's name in a log line.
func (j job) id() string {
	name, _, _ := strings.Cut(string(j), ":")
	return name
}

// arrive takes the page the customer is now on, as a path or as a whole address. It
// reports whether that changes the job. Call it in a step.
func (c *call) arrive(path string) (newJob bool) {
	if _, after, ok := strings.Cut(path, "/demos/insurance"); ok {
		path = after
	}
	path = strings.Trim(path, "/")
	page, product, _ := strings.Cut(path, "/")
	c.builder = ""
	if page == "quote" || page == "insurance" {
		c.builder, _, _ = strings.Cut(product, "/")
	}
	before := c.job
	switch {
	case strings.HasPrefix(path, "quote"), strings.HasPrefix(path, "insurance"):
		c.job = quoting
	case strings.HasPrefix(path, "my-policies"):
		c.job = explaining
	case strings.HasPrefix(path, "claim"):
		c.job = claiming
	default:
		c.job = atHome
	}
	if c.route = path; path == "" {
		c.route = "home"
	}
	return c.job != before
}

// OnSessionStart takes the job from the page the call began on, and puts both legs in the
// language of its toggle. On a redial it goes on with the call as it was instead: the page,
// job and language it had moved to, and not the ones the page began with.
func (b *brain) OnSessionStart(ctx context.Context, s *voqalize.Session) error {
	old, rejoined := calls.Take(s.ID())
	if rejoined {
		b.call, b.rejoined = old.call, true
		b.ForgetUnfinalized(s)
	} else {
		init, err := kit.ParseJSON(s.Init())
		if err != nil {
			return fmt.Errorf("insurance: the page's init: %w", err)
		}
		_ = b.step(s, func() error {
			b.lang = languageOf(initText(init, "lang"))
			b.arrive(initText(init, "landing"))
			return nil
		})
	}
	calls.Hold(s.ID(), b)

	var cfg wire.Config
	var job job
	_ = b.step(s, func() error {
		cfg, job = legs(b.lang), b.job
		return nil
	})
	cfg.Idle = &wire.IdleConfig{Timeout: new(idleQuiet)}
	if s.CanRedial() {
		cfg.Redial = &wire.RedialConfig{Enabled: new(true)}
	}
	slog.InfoContext(ctx, "insurance: session start", "rejoined", rejoined, "job", job.id(), "language", *cfg.TTS.Language)
	if err := s.Configure(ctx, cfg); err != nil || rejoined {
		return err
	}
	return b.step(s, func() error {
		b.AppendNote(fmt.Sprintf("[Today is %s (%s). The customer is on /%s. Your job here: %s The call is in %s.]",
			b.today.Format("Monday, 02 Jan 2006"), b.today.Format(isoDay), b.route, b.job, speakingOf(b.lang).Label))
		return nil
	})
}

// OnSessionEnd runs when the socket has closed: a hang-up, or a drop that Voqalize may
// dial again after.
func (b *brain) OnSessionEnd(_ context.Context, s *voqalize.Session) error {
	calls.Dropped(s.ID(), b)
	return nil
}

// Greet opens the call without asking the model. On a redial the customer was greeted long
// ago.
func (b *brain) Greet(_ context.Context, s *voqalize.Session) (line string, err error) {
	if b.rejoined {
		return "", nil
	}
	err = b.step(s, func() error {
		line = fill(greetings[b.job][b.lang], "name", persona.Names[b.lang], "first", customer.FirstName)
		return nil
	})
	return line, err
}

// OnUserMessage is the customer's turn. Hindi heard on the English recogniser moves the
// call to Hindi first.
func (c *call) OnUserMessage(ctx context.Context, s *voqalize.Session, msg voqalize.UserMessage, out voqalize.Speaker) error {
	var inHindi bool
	err := c.step(s, func() error {
		c.say, c.talk = "", ""
		c.stage.Expire()
		inHindi = c.lang != "hi" && soundsHindi(msg.Text)
		return nil
	})
	if err != nil {
		return err
	}
	if inHindi {
		if _, err := c.speak(ctx, s, "hi", s.Configure); err != nil {
			return err
		}
	}
	c.AppendNote(msg.Text)
	return c.respond(ctx, s, out)
}

// turn is what one turn has to keep: turns overlap, so it is in the turn's ctx and not in
// the call.
type turn struct {
	units atomic.Int32 // the units of speech that the model has begun

	// owed is the line that the last tool left for the end of the turn, and after how many
	// units it did. Used in a step.
	owed  string
	after int32
}

type turnKey struct{}

// owe is for a tool whose result has to be answered aloud: line is what the brain says
// itself if the model says nothing after the tool. The last tool of a turn decides. Call it
// in a step.
func owe(ctx context.Context, line string) {
	if t, ok := ctx.Value(turnKey{}).(*turn); ok {
		t.owed, t.after = line, t.units.Load()
	}
}

// counted counts the units of speech that pass through it.
type counted struct {
	voqalize.Speaker
	turn *turn
}

func (sp counted) Start() (int64, error) {
	sp.turn.units.Add(1)
	return sp.Speaker.Start()
}

// respond is the model's turn, its amounts said in words. One of the brain's own lines is
// said if the turn moved the screen in silence, and then the line that a tool left if
// nothing was said after it. What the model promised without doing it, it is told.
//
// Known bug, kept as in Python: a turn that changes the language says its amounts in the
// old one to its end.
func (c *call) respond(ctx context.Context, s *voqalize.Session, out voqalize.Speaker) error {
	_ = c.step(s, func() error {
		out = amounts.Speaker(out, c.lang)
		return nil
	})
	t := &turn{}
	ctx = context.WithValue(ctx, turnKey{}, t)
	err := c.fallback.SpeakIfSilent(ctx, c, out, func(ctx context.Context, out voqalize.Speaker) error {
		return c.Respond(ctx, s, c.onTurn.Speaker(s, c.stage.Cued(counted{out, t})))
	}, nil)
	if err != nil {
		return err
	}
	var line string
	_ = c.step(s, func() error {
		if t.after == t.units.Load() {
			line = t.owed
		}
		return nil
	})
	if line != "" {
		slog.WarnContext(ctx, "insurance: nothing said after the tool; the brain says its line")
		if err := c.SayLine(out, line, voice.SayLineOptions{Remember: true}); err != nil {
			return err
		}
	}
	return c.step(s, func() error {
		for _, promise := range c.stage.EndTurn() {
			c.AppendNote("[You said " + kit.PyRepr(promise.Sentence) + " but made no matching tool call. Make the call now if it is still wanted.]")
		}
		return nil
	})
}

// OnUserIdle is a quiet spell. The agent speaks only when the page left something to say:
// a line of the brain's, or an outcome for the model to talk about.
func (c *call) OnUserIdle(ctx context.Context, s *voqalize.Session, _ voqalize.UserIdle, out voqalize.Speaker) error {
	var line, ask, waiting, lang string
	err := c.step(s, func() error {
		c.stage.Expire()
		lang = c.lang
		if line, c.say = c.say, ""; line != "" {
			waiting = c.talk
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
		said := c.SayLine(amounts.Speaker(out, lang), line, voice.SayLineOptions{Remember: true})
		return errors.Join(said, c.quietAgain(ctx, s, waiting))
	case ask != "":
		return c.respond(ctx, s, out)
	}
	return nil
}

// quietAgain goes back to the usual quiet once a line is said, unless the page has brought
// something to say since: a line, or another talk than the one that was waiting.
func (c *call) quietAgain(ctx context.Context, s *voqalize.Session, waiting string) error {
	return c.step(s, func() error {
		if c.say != "" || c.talk != waiting {
			return nil
		}
		return c.waitFor(ctx, s, idleQuiet)
	})
}

// waitFor sets the quiet before the next OnUserIdle. Call it in a step.
func (c *call) waitFor(ctx context.Context, s *voqalize.Session, quiet time.Duration) error {
	return kit.ConfigureSoon(ctx, s, wire.Config{Idle: &wire.IdleConfig{Timeout: &quiet}})
}

// saySoon has line said at the next quiet spell, and talkSoon has the model asked then.
// Both make that spell soon. Call them in a step.
func (c *call) saySoon(ctx context.Context, s *voqalize.Session, line string) error {
	c.say = line
	return c.waitFor(ctx, s, sayQuiet)
}

func (c *call) talkSoon(ctx context.Context, s *voqalize.Session, ask string) error {
	c.talk = ask
	return c.waitFor(ctx, s, talkQuiet)
}

// send makes a move on the page now. The page makes its moves one after the other, so the
// fields of a form fill in turn; in the Stage's own queue a newer move takes the place of
// an older one. Call it in a step.
func (c *call) send(move stage.Move, args ...stage.ToolArg) error {
	_, err := c.stage.Send(move.ID, args, stage.SendOptions{NoQueue: true})
	return err
}

func arg(name string, value stage.ArgValue) stage.ToolArg {
	return stage.ToolArg{Name: name, Value: value}
}

// initText is a field of the page's init as text, "" when it says nothing.
func initText(init any, field string) string {
	if form, ok := init.(*kit.Dict); ok {
		if v, _ := form.Get(field); kit.Truthy(v) {
			return kit.PyStr(v)
		}
	}
	return ""
}
