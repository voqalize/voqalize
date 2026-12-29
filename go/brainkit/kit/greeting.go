package kit

import "strings"

const defaultHello = "Hi!"

var helloByLanguage = map[string]string{
	"english": "Hi!",
	"hindi":   "नमस्ते!",
	"telugu":  "నమస్తే!",
	"tamil":   "வணக்கம்!",
	"kannada": "ನಮಸ್ಕಾರ!",
	"marathi": "नमस्कार!",
	"bengali": "নমস্কার!",
}

// HelloFor is a short opener in the named language ("Hindi", in any case, spaces
// around it ignored), and "Hi!" for a name it does not know.
func HelloFor(languageName string) string {
	name := strings.TrimFunc(languageName, isSpace)
	if hello, ok := helloByLanguage[strings.Map(lowerASCII, name)]; ok {
		return hello
	}
	return defaultHello
}

// lowerASCII is str.lower() for the characters it turns into one ASCII letter.
// The others are left alone: no name here holds one. (unicode.ToLower would turn İ
// into i, which Python does not.)
func lowerASCII(r rune) rune {
	switch {
	case 'A' <= r && r <= 'Z':
		return r + ('a' - 'A')
	case r == '\u212a': // the Kelvin sign
		return 'k'
	}
	return r
}
