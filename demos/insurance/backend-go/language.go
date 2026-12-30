package insurance

import (
	"context"
	"log/slog"
	"regexp"
	"slices"
	"strings"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/kit"

	"github.com/voqalize/voqalize/demos/insurance/backend-go/scene"
)

// legs puts the recogniser and the voice in one language, so that the call is never half
// in each.
func legs(lang string) wire.Config {
	speaks := speakingOf(lang)
	return wire.Config{
		STT: &wire.STTConfig{Language: &speaks.STT, Patience: new(kit.Patience)},
		TTS: &wire.TTSConfig{Voice: &speaks.Voice, Language: &speaks.TTS},
	}
}

// hindiGrammar are Hindi grammar words as the English recogniser writes them.
var hindiGrammar = strings.Fields(`
	hai hain hoon kya mein mujhe chahiye karo kariye karna dikhao aap baat nahi nahin sakti sakte
	sakta kitna kitne kitni liye bhi aur yeh woh accha haan ka ki ke ko se mera meri mere hua tha
	thi`)

var (
	devanagari = regexp.MustCompile(`[\x{0900}-\x{097F}]`)
	latinWord  = regexp.MustCompile(`[\p{L}\p{N}_]+`)
)

// soundsHindi reports whether a turn is in Hindi: any Devanagari in it, or two different
// Hindi grammar words.
func soundsHindi(text string) bool {
	if devanagari.MatchString(text) {
		return true
	}
	first := ""
	for _, word := range latinWord.FindAllString(kit.Lower(text), -1) {
		if !slices.Contains(hindiGrammar, word) || word == first {
			continue
		}
		if first != "" {
			return true
		}
		first = word
	}
	return false
}

// speak moves the call to a language: the page's toggle, the recogniser and the voice. It
// reports false when the call is in it already. configure is s.Configure to wait for
// Voqalize's answer, and a refusal then fails the hook, or [soon] in a tool, which has no
// time for it. Not in a step.
//
// It holds a lock of its own through the wait. Two switches at once would else leave the
// brain in the one language and the voice in the other, and the step's lock would stop
// the page and the other turns for as long.
func (c *call) speak(ctx context.Context, s *voqalize.Session, lang string, configure func(context.Context, wire.Config) error) (switched bool, err error) {
	c.switching.Lock()
	defer c.switching.Unlock()
	err = c.step(s, func() error {
		if lang == c.lang {
			return nil
		}
		switched = true
		c.lang = lang
		return c.send(scene.Language, arg("language", lang))
	})
	if err != nil || !switched {
		return false, err
	}
	slog.InfoContext(ctx, "insurance: language", "language", lang)
	return true, configure(ctx, legs(lang))
}

// soon configures s without waiting for the answer.
func soon(s *voqalize.Session) func(context.Context, wire.Config) error {
	return func(ctx context.Context, cfg wire.Config) error { return kit.ConfigureSoon(ctx, s, cfg) }
}

// toggled is a press on the page's EN / हिंदी toggle, and returns what the model reads of
// it. Call it in a step, with the lock of [call.speak] held.
func (c *call) toggled(ctx context.Context, s *voqalize.Session, lang string) (note string, err error) {
	if !isLanguage(lang) || lang == c.lang {
		return "", nil
	}
	c.lang = lang
	if err := kit.ConfigureSoon(ctx, s, legs(lang)); err != nil {
		return "", err
	}
	note = "[The customer switched the call to " + speakingOf(lang).Label + ". Answer in it from now on.]"
	return note, c.saySoon(ctx, s, switchedLine[lang])
}
