package spoken

import (
	"regexp"

	"github.com/voqalize/voqalize-go"
)

// Speaker is out with every room number said by [Text]. A number may come in a later
// piece of speech than its "room", so Chunk holds back what follows the last space but
// one, and End says it. Like the SDK's Speaker it is for one goroutine.
func Speaker(out voqalize.Speaker) voqalize.Speaker { return &speaker{Speaker: out} }

type speaker struct {
	voqalize.Speaker // Start is the SDK's own, and with it the ids.
	held             string
}

var spaces = regexp.MustCompile(`[` + spaceChars + `]+`)

func (s *speaker) Chunk(text string) error {
	s.held += text
	gaps := spaces.FindAllStringIndex(s.held, -1)
	if len(gaps) < 2 {
		return nil
	}
	return s.say(gaps[len(gaps)-2][1])
}

func (s *speaker) End() error {
	if s.held != "" {
		if err := s.say(len(s.held)); err != nil {
			return err
		}
	}
	return s.Speaker.End()
}

// say passes on the first n bytes of what is held.
func (s *speaker) say(n int) error {
	ready := s.held[:n]
	s.held = s.held[n:]
	return s.Speaker.Chunk(Text(ready))
}
