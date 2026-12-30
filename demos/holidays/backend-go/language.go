package holidays

import (
	"context"
	"strings"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// persona.json lists English alone today, so nothing here runs in a call but legs: the
// page shows no toggle, and the model is not offered set_language. A language added to the
// file turns all of it on. The brain's own lines (lead.go) are English until somebody
// writes them.

// legs puts the recognizer and the voice in one language, so that the call is never half
// in each.
func legs(l *speaking) wire.Config {
	return wire.Config{
		STT: &wire.STTConfig{Language: &l.Tag, Patience: new(kit.Patience)},
		TTS: &wire.TTSConfig{Voice: &l.Voice, Language: &l.Tag},
	}
}

// speak moves the call to a language: the recognizer, the voice, the page's toggle and the
// prompt. Call it in a step.
func (c *call) speak(ctx context.Context, s *voqalize.Session, l *speaking) error {
	c.language.Store(l)
	if err := kit.ConfigureSoon(ctx, s, legs(l)); err != nil {
		return err
	}
	c.SetSystemInstruction(systemInstruction(c.page, l, c.today))
	return s.Dispatch(LanguageChanged{Language: l.Tag})
}

// toggled is a press on the page's toggle. Call it in a step.
func (c *call) toggled(ctx context.Context, s *voqalize.Session, tag string) error {
	l := persona.speaking(tag)
	if l == c.language.Load() {
		return nil
	}
	if err := c.speak(ctx, s, l); err != nil {
		return err
	}
	c.AppendNote("[The visitor chose " + l.Name + " on the toggle. Reply in " + l.Name + " from now on.]")
	return c.saySoon(ctx, s, l.Switched)
}

// LanguageRequest is what set_language takes.
type LanguageRequest struct {
	Language string `json:"language"`
}

// JSONSchemaFieldDescriptions lists the languages of persona.json for the model.
func (LanguageRequest) JSONSchemaFieldDescriptions() map[string]string {
	var tags []string
	for _, l := range persona.Languages {
		tags = append(tags, l.Tag+" ("+l.Name+")")
	}
	return map[string]string{"language": "The language tag: " + strings.Join(tags, ", ")}
}

func (c *call) setLanguage(ctx context.Context, s *voqalize.Session, r LanguageRequest) (string, error) {
	if l := persona.speaking(r.Language); l != c.language.Load() {
		if err := c.speak(ctx, s, l); err != nil {
			return "", err
		}
	}
	return "Now speaking " + c.language.Load().Name + ".", nil
}
