package payrollsite

import (
	"context"
	"log/slog"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// language is the one the call is in, for whoever is not in a step: the voice asks for it
// with every piece of speech, some of them while the Stage's lock is held.
func (c *call) language() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lang
}

// legs puts the recognizer and the voice in one language, so that the call is never half
// in each.
func legs(lang string) wire.Config {
	voice := persona.Voices[lang]
	return wire.Config{
		STT: &wire.STTConfig{Language: &lang, Patience: new(kit.Patience)},
		TTS: &wire.TTSConfig{Voice: &voice, Language: &lang},
	}
}

// speak moves the call to a language: the page's toggle, the recognizer and the voice.
// configure is s.Configure to wait for Voqalize's answer, and a refusal then fails the
// hook, or [soon] in a tool, which has no time for it. Not in a step.
//
// It holds a lock of its own through the wait. Two switches at once would else leave the
// brain in the one language and the voice in the other, and the step's lock would stop
// the page and the other turns for as long.
func (c *call) speak(ctx context.Context, s *voqalize.Session, lang string, configure func(context.Context, wire.Config) error) error {
	c.switching.Lock()
	defer c.switching.Unlock()
	err := c.step(s, func() error {
		if lang == c.lang {
			return nil
		}
		c.lang = lang
		return s.Dispatch(LanguageChanged{Language: lang})
	})
	if err != nil {
		return err
	}
	slog.InfoContext(ctx, "payroll_site: language", "language", lang)
	return configure(ctx, legs(lang))
}

// soon configures s without waiting for the answer.
func soon(s *voqalize.Session) func(context.Context, wire.Config) error {
	return func(ctx context.Context, cfg wire.Config) error { return kit.ConfigureSoon(ctx, s, cfg) }
}

// toggled is a press on the page's EN / हिंदी toggle.
func (c *call) toggled(ctx context.Context, s *voqalize.Session, said string) error {
	lang := persona.tag(said)
	if lang == c.language() {
		return nil
	}
	if err := c.speak(ctx, s, lang, s.Configure); err != nil {
		return err
	}
	return c.step(s, func() error {
		c.AppendNote("[The call is now in " + persona.languageName(lang) + ", switched on the toggle.]")
		return c.owe(ctx, s, func() string { return toggledLine[c.lang] })
	})
}
