package kit

import (
	"bytes"
	"context"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/wire"
)

// A real SDK session over an in-memory channel, in a synctest bubble: this side is
// Voqalize.

type memChannel struct {
	inbox chan []byte
	mu    sync.Mutex
	sent  []wire.Frame
}

func (c *memChannel) Send(_ context.Context, data []byte) error {
	f, err := wire.WireSerializer{}.Deserialize(data)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sent = append(c.sent, f)
	return nil
}

func (c *memChannel) Recv(ctx context.Context) ([]byte, error) {
	select {
	case b := <-c.inbox:
		return b, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

const (
	sessionID = "sess-41"
	greetTurn = 1
)

type call struct {
	t    *testing.T
	ch   *memChannel
	stop context.CancelFunc
	done chan error
	turn uint64
}

// dial opens a session on brain. Call it in a synctest bubble.
func dial(t *testing.T, brain voqalize.Brain) *call {
	t.Helper()
	ctx, stop := context.WithCancel(t.Context())
	c := &call{t: t, ch: &memChannel{inbox: make(chan []byte, 64)}, stop: stop, done: make(chan error, 1), turn: greetTurn}
	go func() {
		c.done <- voqalize.RunSession(ctx, c.ch, func(context.Context, voqalize.Identity) (voqalize.Brain, error) {
			return brain, nil
		}, voqalize.RunOptions{SessionID: sessionID, AllowUnverified: true})
	}()
	c.send(&wire.SessionStartFrame{
		SessionID: sessionID, TurnID: greetTurn, WireVersion: wire.WireVersion,
		Capabilities: []wire.Capability{wire.CapabilityStringConfig},
	})
	return c
}

func (c *call) hangUp() {
	c.stop()
	<-c.done
	synctest.Wait()
}

// send delivers one frame and waits until the brain has done all it will do.
func (c *call) send(f wire.Frame) {
	c.t.Helper()
	b, err := wire.WireSerializer{}.Serialize(f)
	if err != nil {
		c.t.Fatal(err)
	}
	c.ch.inbox <- b
	synctest.Wait()
}

// frames are what the brain has sent since they were last taken.
func (c *call) frames() []wire.Frame {
	c.ch.mu.Lock()
	defer c.ch.mu.Unlock()
	out := c.ch.sent
	c.ch.sent = nil
	return out
}

// says is one user turn: what the brain spoke, a string per speech unit, and the
// ids of the units.
func (c *call) says(text string) (units []string, ids []uint64) {
	c.t.Helper()
	c.frames()
	c.turn++
	c.send(&wire.UserMessageFrame{TurnID: c.turn, Text: text})
	for _, f := range c.frames() {
		switch f := f.(type) {
		case *wire.SpeechStartFrame:
			units, ids = append(units, ""), append(ids, f.SpeechID)
		case *wire.SpeechChunkFrame:
			units[len(units)-1] += f.Text
		}
	}
	return units, ids
}

// ─── The log ──────────────────────────────────────────────────────────────────

type logBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *logBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

// with are the lines so far that hold text.
func (b *logBuffer) with(text string) []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.DeleteFunc(strings.Split(b.buf.String(), "\n"), func(line string) bool {
		return !strings.Contains(line, text)
	})
}

// captureLog sends the default logger, with the SDK's handler that names the
// session, to a buffer until the test ends. Not for a parallel test.
func captureLog(t *testing.T) *logBuffer {
	b := &logBuffer{}
	before := slog.Default()
	slog.SetDefault(slog.New(voqalize.NewLogHandler(b, voqalize.LogOptions{})))
	t.Cleanup(func() { slog.SetDefault(before) })
	return b
}
