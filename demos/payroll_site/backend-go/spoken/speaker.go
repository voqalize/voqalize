package spoken

import (
	"regexp"

	voqalize "github.com/voqalize/voqalize-go"
)

// Speaker is out with every amount said by [Text], in the language lang gives when the
// words are passed on. An amount may come in pieces, "₹1.25" and then " crore", so Chunk
// holds back the last words while they could still be part of one, and End says them. Like
// the SDK's Speaker it is for one goroutine.
func Speaker(out voqalize.Speaker, lang func() string) voqalize.Speaker {
	return &speaker{Speaker: out, lang: lang}
}

type speaker struct {
	voqalize.Speaker // Start is the SDK's own, and with it the ids.
	lang             func() string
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
	ready := s.held[:n]
	s.held = s.held[n:]
	return s.Speaker.Chunk(Text(ready, s.lang()))
}

var (
	spaces = regexp.MustCompile(`[` + spaceChars + `]+`)
	// openWord is a word that the next one may make a larger amount of.
	openWord = regexp.MustCompile(`(?i)[\p{Nd}₹%]|^(?:to|से|[-\x{2013}\x{2014}]|and|po[iİı]nt|rs\.?|[iİı]nr)$`)
)

// settled is how many bytes of held can be spoken now: up to the end of the last space
// that comes after a word which is not open.
func settled(held string) int {
	runs := spaces.FindAllStringIndex(held, -1)
	for i := len(runs) - 1; i >= 0; i-- {
		wordStart := 0
		if i > 0 {
			wordStart = runs[i-1][1]
		}
		word := held[wordStart:runs[i][0]]
		if word == "" { // held begins with a space.
			return 0
		}
		if !openWord.MatchString(word) {
			return runs[i][1]
		}
	}
	return 0
}
