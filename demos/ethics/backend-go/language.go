package ethics

import (
	"context"
	"errors"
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

// configure is s.Configure to wait for Voqalize's answer, and a refusal then fails the
// hook, or [soon] in a tool, which has no time for it.
type configure func(context.Context, wire.Config) error

func soon(s *voqalize.Session) configure {
	return func(ctx context.Context, cfg wire.Config) error { return kit.ConfigureSoon(ctx, s, cfg) }
}

// speak moves the call to a language: the page's toggle, the recognizer and the voice. Not
// in a step.
//
// It holds a lock of its own through the wait. Two switches at once would else leave the
// brain in the one language and the voice in the other, and the step's lock would stop
// the page and the other turns for as long.
func (c *call) speak(ctx context.Context, s *voqalize.Session, lang string, apply configure) error {
	c.switching.Lock()
	defer c.switching.Unlock()
	return c.switchTo(ctx, s, lang, apply)
}

// switchTo is speak with the lock held.
func (c *call) switchTo(ctx context.Context, s *voqalize.Session, lang string, apply configure) error {
	if err := c.believe(s, lang); err != nil {
		return err
	}
	slog.InfoContext(ctx, "ethics: language", "language", lang)
	return apply(ctx, legs(lang))
}

// believe is the brain's half of a switch, and the page's.
func (c *call) believe(s *voqalize.Session, lang string) error {
	return c.step(s, func() error {
		if lang == c.lang {
			return nil
		}
		c.lang = lang
		return s.Dispatch(LanguageChanged{Language: lang})
	})
}

// toggled is a press on the page's EN / हिंदी toggle. When Voqalize refuses the language,
// the call goes on in the one it was in, and the toggle goes back.
func (c *call) toggled(ctx context.Context, s *voqalize.Session, lang string) error {
	c.switching.Lock()
	defer c.switching.Unlock()
	was := c.language()
	if lang == was || !persona.speaks(lang) {
		return nil
	}
	err := c.switchTo(ctx, s, lang, s.Configure)
	if refused, ok := errors.AsType[*voqalize.RequestRejected](err); ok {
		slog.WarnContext(ctx, "ethics: language refused", "language", lang, "why", refused.Detail)
		return c.believe(s, was)
	}
	if err != nil {
		return err
	}
	return c.step(s, func() error {
		name := persona.languageName(lang)
		c.AppendNote("[They switched the call to " + name + " on the toggle; speak " + name + " now.]")
		return c.owe(ctx, s, func() string { return toggledLine[lang] })
	})
}
