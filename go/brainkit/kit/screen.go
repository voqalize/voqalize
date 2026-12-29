package kit

import (
	"fmt"
	"strings"
	"sync"
)

const defaultActor = "customer"

// ScreenState is what the model may assume about a screen the brain does not own.
//
// The screen does not go in the context. What the person does on it reaches the
// brain as a typed app event, the brain folds that into a mirror of its own, and
// the context gets one sentence naming the act ([ScreenState.Moved]). The model
// reads the screen through a tool that serves the mirror, and a tool that acts on
// the screen refuses while the model has not read the newest one
// ([ScreenState.Stale]).
type ScreenState struct {
	readTool string
	actor    string

	mu          sync.Mutex
	version     int
	readVersion int
}

// NewScreenState returns the state of a screen the model reads with the tool named
// readTool. actor is who is on the other side of the screen, the word the change
// note uses for them; "" is "customer".
func NewScreenState(readTool, actor string) *ScreenState {
	if actor == "" {
		actor = defaultActor
	}
	return &ScreenState{readTool: readTool, actor: actor}
}

// Version counts the changes so far.
func (s *ScreenState) Version() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.version
}

// Moved records that the actor did what, and returns the one line that says so.
// what is a verb phrase completing "The <actor> …" that names the act and not its
// values: "picked a flight for the outbound leg", never the flight.
func (s *ScreenState) Moved(what string) string {
	return s.changed(fmt.Sprintf("The %s %s.", s.actor, what))
}

// Happened records something the screen did by itself, such as a test run finishing,
// and returns the line that says so. Nobody chose the result and the browser is the
// only place it exists, so sentence is whole and carries it.
func (s *ScreenState) Happened(sentence string) string {
	return s.changed(sentence)
}

func (s *ScreenState) changed(sentence string) string {
	s.mu.Lock()
	s.version++
	s.mu.Unlock()
	return fmt.Sprintf("%s Call %s() before you act on anything on screen.", sentence, s.readTool)
}

// Read records that the model has just been served the screen. App events arrive
// beside the turn, so call it under the same lock as the read of the mirror, or a
// change in between would count as read.
func (s *ScreenState) Read() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.readVersion = s.version
}

// Stale is why a tool aimed at this screen should refuse, or "" to go ahead.
func (s *ScreenState) Stale() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.readVersion == s.version {
		return ""
	}
	return "the screen moved since you last read it, so the ids and figures you are " +
		"working from may no longer be right — call " + s.readTool + "() and try again"
}

// ScreenProse is the screen as a sentence and an indented outline, never a dict
// repr, which reads as one more blob of JSON in a context that had several. The
// "screen" key names the screen ("home" when it is missing or empty); actor is who
// is on it, "" for "customer".
func ScreenProse(where Dict, actor string) string {
	if actor == "" {
		actor = defaultActor
	}
	screen, _ := where.Get("screen")
	if !truthy(screen) {
		screen = "home"
	}
	lines := []string{fmt.Sprintf("The %s is on the %s screen.", actor, spaced(PyStr(screen)))}
	for _, item := range where {
		if !sameKey(item.Key, "screen") {
			lines = outline(lines, PyStr(item.Key), item.Value, 0)
		}
	}
	return strings.Join(lines, "\n")
}

func outline(lines []string, key string, value any, depth int) []string {
	label := strings.Repeat("  ", depth) + spaced(key) + ":"
	switch v := plain(value).(type) {
	case Dict:
		lines = append(lines, label)
		for _, item := range v {
			lines = outline(lines, PyStr(item.Key), item.Value, depth+1)
		}
	case []any:
		lines = append(lines, label)
		for i, item := range v {
			lines = outline(lines, fmt.Sprint(i+1), item, depth+1)
		}
	default:
		lines = append(lines, label+" "+PyStr(v))
	}
	return lines
}

func spaced(s string) string { return strings.ReplaceAll(s, "_", " ") }
