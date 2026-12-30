package sugar

import (
	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// LanguageName is a language the coach speaks, by the name the page has for it.
type LanguageName string

const (
	English LanguageName = "English"
	Hindi   LanguageName = "Hindi"
)

// JSONSchemaEnum lists the languages, for the model.
func (LanguageName) JSONSchemaEnum() []any { return []any{English, Hindi} }

// spoken is the tag of each language, which is also its key in kit.Phrases.
var spoken = map[LanguageName]string{English: "en", Hindi: "hi"}

// greetings open the call. Neither says the patient's name: that comes from the page in
// English letters, and the Hindi voice would mispronounce it.
var greetings = map[LanguageName]string{
	English: "Hi there! Your evening check-in — how did today go?",
	Hindi:   "नमस्ते! आपकी शाम की चेक-इन — आज का दिन कैसा रहा?",
}

// config is both legs of the call in the language, with the same voice.
func (l LanguageName) config() wire.Config {
	return wire.Config{
		STT: &wire.STTConfig{Language: new(spoken[l]), Patience: new(kit.Patience)},
		TTS: &wire.TTSConfig{Language: new(spoken[l]), Voice: new("aurivox-1/ananya")},
	}
}
