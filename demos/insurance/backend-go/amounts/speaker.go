package amounts

import (
	"errors"
	"regexp"

	"github.com/voqalize/voqalize-go"
)

// Speaker is out with every amount said by [Speakable] in lang. An amount may come in
// pieces, "₹1," and then "50,000", so Chunk holds back the end of what it has while that
// could still be part of one, and End says it. Like the SDK's Speaker it is for one
// goroutine.
func Speaker(out voqalize.Speaker, lang string) voqalize.Speaker {
	return &speaker{Speaker: out, lang: lang}
}

type speaker struct {
	voqalize.Speaker // Start is the SDK's own, and with it the ids.
	lang             string
	held             string
}

func (s *speaker) Chunk(text string) error {
	s.held += text
	return s.say(settled(s.held))
}

func (s *speaker) End() error {
	if err := s.say(len(s.held)); err != nil {
		return err
	}
	return s.Speaker.End()
}

// say passes on the first n bytes of what is held.
func (s *speaker) say(n int) error {
	if n == 0 {
		return nil
	}
	ready, err := Speakable(s.held[:n], s.lang)
	if err != nil {
		// Nothing more of this unit will be said, and Voqalize waits for its end.
		return errors.Join(err, s.Speaker.End())
	}
	s.held = s.held[n:]
	return s.Speaker.Chunk(ready)
}

// arriving is the end of a text that may be an amount still to go on: a rupee mark, or
// digits with a mark before them and a word after.
var arriving = regexp.MustCompile(`(?:(?:₹|(Rs)\.?|(INR))[` + spaceChars + `]?)?\p{Nd}[\p{Nd},.]*(?:[` + spaceChars +
	`]?[A-Za-z` + devanagariWord + `]*)?\n?$|(?:₹|(Rs)\.?|(INR))[` + spaceChars + `]?\n?$`)

// settled is how many bytes of text can be spoken now.
func settled(text string) int {
	isMark := func(m match) bool {
		return !(m.has(1) || m.has(2) || m.has(3) || m.has(4)) || !isWordChar(m.before(0))
	}
	for m := range matches(text, arriving, isMark) {
		return m.at[0]
	}
	return len(text)
}
