package kit

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/wire"
)

// hookBrain is a brain made of the hooks a test gives it.
type hookBrain struct {
	message func(ctx context.Context, s *voqalize.Session, out voqalize.Speaker) error
}

func (b *hookBrain) OnUserMessage(ctx context.Context, s *voqalize.Session, _ voqalize.UserMessage, out voqalize.Speaker) error {
	return b.message(ctx, s, out)
}

func idleAfter(d time.Duration) wire.Config { return wire.Config{Idle: &wire.IdleConfig{Timeout: &d}} }

func speakIn(lang string) wire.Config {
	return wire.Config{TTS: &wire.TTSConfig{Language: &lang}, STT: &wire.STTConfig{Languages: []string{lang}}}
}

// The requests go out in order, before the next words, while Voqalize has answered
// none of them.
func TestConfigureSoonIsSentInOrderAndNotWaitedFor(t *testing.T) {
	log := captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		const n = 50
		var took time.Duration
		c := dial(t, &hookBrain{message: func(ctx context.Context, s *voqalize.Session, out voqalize.Speaker) error {
			began := time.Now()
			for i := range n {
				if err := ConfigureSoon(ctx, s, idleAfter(time.Duration(i+1)*time.Millisecond)); err != nil {
					return err
				}
			}
			took = time.Since(began)
			if _, err := out.Start(); err != nil {
				return err
			}
			if err := out.Chunk("Claro."); err != nil {
				return err
			}
			return out.End()
		}})
		defer c.hangUp()
		c.frames()
		c.send(&wire.UserMessageFrame{TurnID: 2, Text: "hola"})
		var timeouts []time.Duration
		for _, f := range c.frames() {
			switch f := f.(type) {
			case *wire.ConfigureFrame:
				timeouts = append(timeouts, *f.Config.Idle.Timeout)
				c.send(&wire.ResponseFrame{RequestID: f.RequestID, Accepted: true})
			case *wire.SpeechStartFrame:
				if len(timeouts) != n {
					t.Errorf("speech began after %d of the %d requests", len(timeouts), n)
				}
			}
		}
		if len(timeouts) != n || !slices.IsSorted(timeouts) {
			t.Errorf("requests went out as %v", timeouts)
		}
		if took != 0 {
			t.Errorf("ConfigureSoon waited %v", took)
		}
	})
	if lines := log.with("not applied"); len(lines) > 0 {
		t.Errorf("logged %q", lines)
	}
}

// ConfigureSoon returns when queued is called, so the request must be in the
// session's queue by then. Holding the sending goroutine at that very moment leaves
// it no time to catch up: what is on the wire was queued before.
func TestConfigureSoonReturnsOnceTheRequestIsQueued(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var sess *voqalize.Session
		c := dial(t, &hookBrain{message: func(_ context.Context, s *voqalize.Session, _ voqalize.Speaker) error {
			sess = s
			return nil
		}})
		c.send(&wire.UserMessageFrame{TurnID: 2, Text: "hola"})
		c.frames()
		queued, hold := make(chan struct{}), make(chan struct{})
		startConfigure(t.Context(), sess, speakIn("hi"), func() { close(queued); <-hold })
		<-queued
		synctest.Wait() // the session's writer sends all it has
		n := 0
		for _, f := range c.frames() {
			if _, ok := f.(*wire.ConfigureFrame); ok {
				n++
			}
		}
		close(hold)
		c.hangUp()
		if n != 1 {
			t.Errorf("%d requests were queued when ConfigureSoon would return, want 1", n)
		}
	})
}

// A panic in Configure is logged, and the caller is let go.
func TestConfigureSoonReturnsWhenConfigurePanics(t *testing.T) {
	log := captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		returned := make(chan error, 1)
		go func() { returned <- ConfigureSoon(t.Context(), nil, speakIn("hi")) }()
		synctest.Wait()
		select {
		case err := <-returned:
			if err != nil {
				t.Error(err)
			}
		default:
			t.Fatal("ConfigureSoon is still waiting")
		}
	})
	if lines := log.with("background work configure panicked"); len(lines) != 1 {
		t.Errorf("logged %q", lines)
	}
}

func TestConfigureSoonLogsWhatWasNotApplied(t *testing.T) {
	for _, c := range []struct {
		name   string
		cfg    wire.Config
		answer func(c *call, id uint64)
		want   string
	}{
		{"refused", speakIn("xx"), func(c *call, id uint64) {
			c.send(&wire.ResponseFrame{RequestID: id, Detail: "no voice speaks xx"})
		}, "no voice speaks xx"},
		{"unanswered", speakIn("hi"), func(*call, uint64) {
			<-time.After(voqalize.RequestTimeout + time.Second) // the bubble's time
			synctest.Wait()
		}, "did not answer"},
		// Never sent: this Voqalize does not take it.
		{"unsupported", wire.Config{Late: &wire.LateConfig{}}, nil, "late"},
		// The call ended first, which Python passes over too.
		{"hung up", speakIn("hi"), func(c *call, _ uint64) { c.hangUp() }, ""},
		{"applied", speakIn("hi"), func(c *call, id uint64) {
			c.send(&wire.ResponseFrame{RequestID: id, Accepted: true})
		}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			log := captureLog(t)
			synctest.Test(t, func(t *testing.T) {
				var err error
				sess := dial(t, &hookBrain{message: func(ctx context.Context, s *voqalize.Session, _ voqalize.Speaker) error {
					err = ConfigureSoon(ctx, s, c.cfg)
					return nil
				}})
				sess.frames()
				sess.send(&wire.UserMessageFrame{TurnID: 2, Text: "hola"})
				if err != nil {
					t.Errorf("returned %v", err)
				}
				var ids []uint64
				for _, f := range sess.frames() {
					if f, ok := f.(*wire.ConfigureFrame); ok {
						ids = append(ids, f.RequestID)
					}
				}
				if sent := c.answer != nil; sent != (len(ids) == 1) {
					t.Fatalf("%d requests sent", len(ids))
				}
				if c.answer != nil {
					// The turn is over, and the next has begun: the request is still
					// waited for.
					c.answer(sess, ids[0])
				}
				if c.name != "hung up" {
					sess.hangUp()
				}
			})
			lines := log.with("configure was not applied")
			switch {
			case c.want == "" && len(lines) > 0:
				t.Errorf("logged %q", lines)
			case c.want != "" && (len(lines) != 1 || !strings.Contains(lines[0], c.want) ||
				!strings.Contains(lines[0], sessionID) || !strings.Contains(lines[0], "WARNING")):
				t.Errorf("logged %q, want one warning of this session with %q", lines, c.want)
			}
		})
	}
}

// A barge-in cuts the turn the request was made in, and not the request.
func TestConfigureSoonOutlivesItsTurn(t *testing.T) {
	log := captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		c := dial(t, &hookBrain{message: func(ctx context.Context, s *voqalize.Session, _ voqalize.Speaker) error {
			ctx, cut := context.WithCancel(ctx)
			defer cut()
			return ConfigureSoon(ctx, s, speakIn("xx"))
		}})
		defer c.hangUp()
		c.send(&wire.UserMessageFrame{TurnID: 2, Text: "hola"})
		c.send(&wire.ResponseFrame{RequestID: 1, Detail: "no voice speaks xx"})
	})
	if lines := log.with("no voice speaks xx"); len(lines) != 1 {
		t.Errorf("the refusal that came after the turn was logged as %q", lines)
	}
}

func TestConfigureSoonRefusesWhatPythonRefuses(t *testing.T) {
	type leg struct {
		Voice, Language *string
		Languages       []string
		Patience        *int
	}
	cases := table[[]struct {
		TTS   *leg
		STT   *leg
		Error string
	}](t, "config")
	atLeast(t, "config", cases, 14)
	log := captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		var got []string
		sent := 0
		c := dial(t, &hookBrain{message: func(ctx context.Context, s *voqalize.Session, _ voqalize.Speaker) error {
			for _, c := range cases {
				var cfg wire.Config
				if c.TTS != nil {
					cfg.TTS = &wire.TTSConfig{Voice: c.TTS.Voice, Language: c.TTS.Language}
				}
				if c.STT != nil {
					cfg.STT = &wire.STTConfig{Language: c.STT.Language, Languages: c.STT.Languages, Patience: c.STT.Patience}
				}
				var refused *wire.ConfigError
				switch err := ConfigureSoon(ctx, s, cfg); {
				case err == nil:
					got = append(got, "")
					sent++
				case errors.As(err, &refused):
					got = append(got, err.Error())
				default:
					return fmt.Errorf("%T: %w", err, err)
				}
			}
			return nil
		}})
		c.frames()
		c.send(&wire.UserMessageFrame{TurnID: 2, Text: "hola"})
		n := 0
		for _, f := range c.frames() {
			if _, ok := f.(*wire.ConfigureFrame); ok {
				n++
			}
		}
		c.hangUp()
		if len(got) != len(cases) {
			t.Fatalf("%d answers for %d configurations", len(got), len(cases))
		}
		// The number in the last sentence is the deployment's, not a rule: the Python in
		// this repository says 3 and voqalize-go v0.3.0 says 7.
		withoutCalibration := func(s string) string {
			s, _, _ = strings.Cut(s, " Unset takes the deployment's calibration, which is ")
			return s
		}
		for i, c := range cases {
			if withoutCalibration(got[i]) != withoutCalibration(c.Error) {
				t.Errorf("configuration %d:\n got %q\nwant %q", i, got[i], c.Error)
			}
		}
		if n != sent || sent == 0 || sent == len(cases) {
			t.Errorf("%d requests sent for %d good configurations", n, sent)
		}
	})
	if lines := log.with("not applied"); len(lines) > 0 {
		t.Errorf("logged %q", lines)
	}
}

func TestGo(t *testing.T) {
	log := captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		type key struct{}
		ctx := voqalize.WithSession(context.WithValue(t.Context(), key{}, "v"), sessionID, "agent-1")
		var got any
		hold := make(chan struct{})
		Go(ctx, "read", func(ctx context.Context) {
			<-hold // Go has returned: it did not wait for this
			got = ctx.Value(key{})
		})
		close(hold)
		Go(ctx, "export", func(context.Context) { panic("no such file") })
		Go(ctx, "index", func(context.Context) { var m map[string]int; m["a"] = 1 })
		synctest.Wait()
		if got != "v" {
			t.Errorf("fn got another ctx: %v", got)
		}
	})
	for name, says := range map[string]string{"export": "no such file", "index": "nil map"} {
		lines := log.with("background work " + name)
		// The stack names the function that panicked, in this file.
		if len(lines) != 1 || !strings.Contains(lines[0], says) || !strings.Contains(lines[0], "configure_test.go:") || !strings.Contains(lines[0], sessionID) ||
			!strings.Contains(lines[0], "ERROR") {
			t.Errorf("%s was logged as %q", name, lines)
		}
	}
	if lines := log.with("background work read"); len(lines) > 0 {
		t.Errorf("work that ended well was logged: %q", lines)
	}
}
