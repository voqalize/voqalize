package kit

import (
	"fmt"
	"slices"
)

// PhraseKind is what a phrase says. None of them names the screen: the user can see
// it, and some demos never narrate it.
type PhraseKind string

// The kinds of phrase every language has.
const (
	// Shown is for something put on screen.
	Shown PhraseKind = "shown"
	// Done is for a change made.
	Done PhraseKind = "done"
	// Thanks is for a call that ends the conversation.
	Thanks PhraseKind = "thanks"
	// OverToYou is for a call that puts a question in front of the user and waits
	// for their answer.
	OverToYou PhraseKind = "over_to_you"
)

// Phrases are what a multilingual demo can say for a call that landed, by the tag of
// the language the voice speaks, which for a language no voice speaks is Hindi.
// Each line says the thing is done, not that it is being done: by the time it is
// spoken the call has run. Read it, never write to it.
var Phrases = map[string]map[PhraseKind][]string{
	"en": {
		Shown:     {"Here it is.", "There you go."},
		Done:      {"Done.", "That's done."},
		Thanks:    {"Thank you. Goodbye."},
		OverToYou: {"Go ahead.", "Please, go ahead."},
	},
	"hi": {
		Shown:     {"यह रहा।", "ये देखिए।"},
		Done:      {"हो गया।", "ठीक है, हो गया।"},
		Thanks:    {"धन्यवाद।"},
		OverToYou: {"बताइए।", "जी, बताइए।"},
	},
	"bn": {
		Shown:     {"এই যে।", "এই দেখুন।"},
		Done:      {"হয়ে গেছে।"},
		Thanks:    {"ধন্যবাদ।"},
		OverToYou: {"বলুন।"},
	},
	"gu": {
		Shown:     {"આ રહ્યું.", "આ જુઓ."},
		Done:      {"થઈ ગયું."},
		Thanks:    {"આભાર."},
		OverToYou: {"જણાવો."},
	},
	"kn": {
		Shown:     {"ಇಲ್ಲಿದೆ.", "ಇದನ್ನು ನೋಡಿ."},
		Done:      {"ಆಯ್ತು."},
		Thanks:    {"ಧನ್ಯವಾದಗಳು."},
		OverToYou: {"ಹೇಳಿ."},
	},
	"ml": {
		Shown:     {"ഇതാ.", "ഇത് നോക്കൂ."},
		Done:      {"ശരി, ചെയ്തു."},
		Thanks:    {"നന്ദി."},
		OverToYou: {"പറയൂ."},
	},
	"mr": {
		Shown:     {"हे पाहा.", "हे बघा."},
		Done:      {"झालं."},
		Thanks:    {"धन्यवाद."},
		OverToYou: {"सांगा."},
	},
	// Odia's lines were reviewed by Gemini (gemini-pro-latest and gemini-3.8-flash) on
	// 2026-11-11, not by a native speaker: both rated these natural, polite spoken
	// Odia, and split on ଏଇ ରହିଲା (a calque of ये रहा to one of them).
	"or": {
		Shown:     {"ଏଇ ଦେଖନ୍ତୁ।", "ଏଇଟା ଦେଖନ୍ତୁ।"},
		Done:      {"ହୋଇଗଲା।"},
		Thanks:    {"ଧନ୍ୟବାଦ।"},
		OverToYou: {"କୁହନ୍ତୁ।"},
	},
	"pa": {
		Shown:     {"ਇਹ ਰਿਹਾ।", "ਇਹ ਦੇਖੋ।"},
		Done:      {"ਹੋ ਗਿਆ।"},
		Thanks:    {"ਧੰਨਵਾਦ।"},
		OverToYou: {"ਦੱਸੋ।"},
	},
	"ta": {
		Shown:     {"இதோ.", "இதைப் பாருங்கள்."},
		Done:      {"முடிந்தது."},
		Thanks:    {"நன்றி."},
		OverToYou: {"சொல்லுங்கள்."},
	},
	"te": {
		Shown:     {"ఇదిగో.", "ఇది చూడండి."},
		Done:      {"అయిపోయింది."},
		Thanks:    {"ధన్యవాదాలు."},
		OverToYou: {"చెప్పండి."},
	},
}

// Phrase is the lines for what in the spoken language lang, for [Landed]:
//
//	kit.Landed(ctx, kit.Phrase(b.spoken, kit.Shown)...)
//
// It panics on a language or a kind with no row, where Python raises KeyError: hold
// a demo's languages to [Phrases] in a test, so this is found there and not on a
// call.
func Phrase(lang string, what PhraseKind) []string {
	lines, ok := Phrases[lang][what]
	if !ok {
		panic(fmt.Sprintf("kit: no phrase %q in language %q", string(what), lang))
	}
	return slices.Clone(lines)
}
