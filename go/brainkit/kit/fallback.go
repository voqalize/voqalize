package kit

import (
	"context"
	"log/slog"
	"math/rand/v2"
	"os"
	"slices"
	"sync"
	"unicode/utf8"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/voice"
)

// landedKey is the context key of the turn's *landings.
type landedKey struct{}

// landings are the lines of each call that landed in one turn, in order. Per turn,
// not per brain: turns overlap when the user speaks again before the last response
// has finished streaming, so a record on the brain would hand one turn's dispatch
// to the other.
type landings struct {
	mu    sync.Mutex
	calls [][]string
}

func (l *landings) add(lines []string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls = append(l.calls, slices.Clone(lines))
}

// last is the lines of the last call that landed, nil when none did.
func (l *landings) last() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.calls) == 0 {
		return nil
	}
	return l.calls[len(l.calls)-1]
}

// Landed records, beside a dispatch, the lines that say it landed. ctx is the one
// the tool was given.
//
// Call it for anything the user sees move as an answer. A read, a refused call, and
// a dispatch that is not an answer, such as a language switch, record nothing.
// Outside a turn run by [FallbackLine.SpeakIfSilent] it does nothing.
func Landed(ctx context.Context, lines ...string) {
	if l, ok := ctx.Value(landedKey{}).(*landings); ok && len(lines) > 0 {
		l.add(lines)
	}
}

// Sayer is the part of a brain a [FallbackLine] speaks through: the SayLine of a
// GeminiBrain or an OpenAIBrain.
type Sayer interface {
	SayLine(out voqalize.Speaker, line string, opts voice.SayLineOptions) error
}

// Turn is a stretch of a turn that speaks through out, such as a call to the
// brain's Respond.
type Turn func(ctx context.Context, out voqalize.Speaker) error

// FallbackLine speaks a landed call's line when the model's turn said nothing. One
// per brain; the zero value is ready to use. It must not be copied after first use.
//
// The model is asked to say a short line and call in the same response, and still
// sometimes calls alone: the screen changes and the user hears nothing. This is the
// floor under that request. It makes no model call, because the line is already
// written beside the dispatch ([Landed]).
type FallbackLine struct {
	mu   sync.Mutex
	said string
}

// SpeakIfSilent runs turn and then, if it spoke nothing and something landed, says
// one line of the last call that did, never the one it said last:
//
//	func (b *Desk) OnUserMessage(ctx context.Context, s *voqalize.Session, msg voqalize.UserMessage, out voqalize.Speaker) error {
//		b.AppendNote(msg.Text)
//		return b.fallback.SpeakIfSilent(ctx, b, out, func(ctx context.Context, out voqalize.Speaker) error {
//			return b.Respond(ctx, s, out)
//		}, nil)
//	}
//
// turn must use the ctx and the out it is given: the ctx carries this turn's landed
// lines to the tools, and the out is how speech is noticed.
//
// The line is a unit of the brain's own ([Sayer]): it takes its own finalize and is
// never in the model's context, where the model would learn to leave the saying to
// the brain.
//
// again, unless nil, is tried before the line: one more model request with tools
// off (RespondWith with voice.ToolChoiceNone), so that the model talks about what
// it just put on screen. The line stays as the floor under a second silence.
//
// An error from turn or again, a barge-in among them, is returned and no line is
// said.
func (f *FallbackLine) SpeakIfSilent(ctx context.Context, b Sayer, out voqalize.Speaker, turn, again Turn) error {
	record := &landings{}
	ctx = context.WithValue(ctx, landedKey{}, record)
	heard := &listener{Speaker: out}
	if err := turn(ctx, heard); err != nil {
		return err
	}
	if heard.spoke || record.last() == nil {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err // cut, not silent
	}
	if again != nil {
		slog.InfoContext(ctx, "turn: acted on screen and said nothing; asking the model to speak")
		if err := again(ctx, heard); err != nil {
			return err
		}
		if heard.spoke {
			return nil
		}
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	line := f.pick(record.last())
	// Its length and not its text: a line may read back what the person said.
	slog.WarnContext(ctx, "turn: acted on screen and said nothing; the brain says a line", "chars", utf8.RuneCountInString(line))
	return b.SayLine(out, line, voice.SayLineOptions{})
}

// pick is one of lines, never the one said last unless there is no other.
func (f *FallbackLine) pick(lines []string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	choices := slices.DeleteFunc(slices.Clone(lines), func(line string) bool { return line == f.said })
	if len(choices) == 0 {
		choices = lines
	}
	f.said = choose(choices)
	return f.said
}

// choose is Python's random.choice, or the first item with
// BRAINKIT_DETERMINISTIC=1.
func choose(items []string) string {
	if os.Getenv("BRAINKIT_DETERMINISTIC") == "1" {
		return items[0]
	}
	return items[rand.IntN(len(items))]
}

// listener passes speech on and notices whether any was started. It is used on its
// turn's goroutine only, as every Speaker is.
type listener struct {
	voqalize.Speaker
	spoke bool
}

func (l *listener) Start() (int64, error) {
	l.spoke = true
	return l.Speaker.Start()
}
