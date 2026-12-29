package kit

// EnglishSentences is how many full English sentences one turn must hold before a
// Spanish call moves to English.
const EnglishSentences = 2

// sentenceWords is how many words make a sentence a full one.
const sentenceWords = 3

// HeldNote is the context line for a turn that reads as English in a Spanish call.
const HeldNote = "[The words heard look English, but the visitor is speaking Spanish: speech " +
	"recognition often hears a short Spanish reply or a Chilean name as English. " +
	"Answer in Spanish.]"

// LanguageOf is a brain's own reading of a text: the language it is plainly in, as
// the brain's key ("en", "es"), or "" when it cannot tell. sure asks for more
// evidence, for what the visitor said, where one stray word must not move the call.
type LanguageOf func(text string, sure bool) string

// LanguageHold keeps a Spanish call in Spanish until the visitor plainly speaks
// English.
//
// Speech recognition hears a short Chilean reply or a place name as English ("See"
// for "sí"), and a brain that followed what it heard moved both speech legs to
// English in mid-call. So a call spoken in "es" moves to English only when one turn
// holds [EnglishSentences] full English sentences, or when the visitor asks for
// English. The rule is one way: an English call still follows a visitor who speaks
// Spanish.
//
// spoken, in its methods, is the language the call is in now.
type LanguageHold struct {
	// Of is the brain's own language reading. Required.
	Of LanguageOf
}

// Heard is the language the call should move to for what the visitor said, or "":
// Of(text, true), except that a Spanish call does not move to English on less than
// plain English ([LanguageHold.PlainlyEnglish]).
func (h LanguageHold) Heard(text, spoken string) string {
	heard := h.Of(text, true)
	if spoken == "es" && heard == "en" && !h.PlainlyEnglish(text) {
		return ""
	}
	return heard
}

// HoldsSpanish reports whether this turn reads as English in a Spanish call and is
// held in Spanish, so the model should be told ([HeldNote]).
func (h LanguageHold) HoldsSpanish(text, spoken string) bool {
	if spoken != "es" || h.PlainlyEnglish(text) || AsksForEnglish(text) {
		return false
	}
	return h.Of(text, false) == "en"
}

// MayWriteEnglish reports whether a reply written in English may move the call to
// English after the visitor said text: always outside Spanish, else only when they
// spoke plain English or asked for it.
func (h LanguageHold) MayWriteEnglish(text, spoken string) bool {
	return spoken != "es" || h.PlainlyEnglish(text) || AsksForEnglish(text)
}

// PlainlyEnglish reports whether text is enough English to move a Spanish call:
// English as a whole, in [EnglishSentences] full sentences.
func (h LanguageHold) PlainlyEnglish(text string) bool {
	return h.Of(text, true) == "en" && h.CountEnglish(text) >= EnglishSentences
}

// CountEnglish is how many of text's sentences are full English ones: three words
// or more, reading as English on their own. A turn of one such sentence is what a
// misheard Spanish reply looks like ("Yes, I hear you clearly.").
func (h LanguageHold) CountEnglish(text string) int {
	n := 0
	for _, s := range sentences(text) {
		if countWords(s) >= sentenceWords && h.Of(s, false) == "en" {
			n++
		}
	}
	return n
}

// sentences is re.split(r"(?<=[.?!])\s+", text): text cut at each run of spaces
// that follows a full stop, a question mark or an exclamation mark.
func sentences(text string) []string {
	var out []string
	start, gap := 0, -1 // gap is where the run of spaces being skipped began
	var last rune
	for i, r := range text {
		switch {
		case gap >= 0 && !isSpace(r):
			out = append(out, text[start:gap])
			start, gap = i, -1
		case gap < 0 && isSpace(r) && (last == '.' || last == '?' || last == '!'):
			gap = i
		}
		last = r
	}
	if gap >= 0 {
		return append(out, text[start:gap], "")
	}
	return append(out, text[start:])
}

// countWords is how many matches [^\W\d_]+ has in s.
func countWords(s string) int {
	n, inside := 0, false
	for _, r := range s {
		letter := isLetter(r)
		if letter && !inside {
			n++
		}
		inside = letter
	}
	return n
}

// AsksForEnglish reports whether text names English at all ("english", "inglés",
// "ingles", as a word), so a reply in English may follow.
func AsksForEnglish(text string) bool {
	// The word being read, as far as the longest of the three goes.
	var word [len("english")]rune
	n := 0
	for _, r := range text {
		if isWordChar(r) {
			if n < len(word) {
				word[n] = foldEnglish(r)
			}
			n++
			continue
		}
		if namesEnglish(word[:], n) {
			return true
		}
		n = 0
	}
	return namesEnglish(word[:], n)
}

// namesEnglish reports whether a word of n characters, which start as word does, is
// one of the three.
func namesEnglish(word []rune, n int) bool {
	if n > len(word) {
		return false
	}
	switch string(word[:n]) {
	case "english", "ingles", "inglés":
		return true
	}
	return false
}

// foldEnglish is how re.IGNORECASE compares the letters of those three words: the
// small letter, and the three other characters it takes for an i or an s.
func foldEnglish(r rune) rune {
	switch r {
	case 'É':
		return 'é'
	case 'İ', 'ı':
		return 'i'
	case 'ſ':
		return 's'
	}
	return lowerASCII(r)
}
