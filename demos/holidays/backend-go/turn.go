package holidays

import (
	"context"
	"slices"
	"strings"

	"github.com/voqalize/voqalize-go"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// turn is what one turn has to keep: turns overlap, so it is in the turn's ctx and not in
// the call. The tools and the [listener] write it with the call locked.
type turn struct {
	units int             // how many units of speech the model has begun
	said  strings.Builder // the model's own words, without the cues
	debt  debt
}

// debt is a line that a tool leaves to be said when the model is done. Of several tools in
// a turn, the last one's holds.
//
// Known bug, kept as in Python: so of two picks that could not be done, the visitor hears of
// the second only.
type debt struct {
	kind  debtKind
	line  string
	units int // of the model's speech when the tool ran

	// For a pick, next is the part of line that is the next choice, and cover the names of
	// what there is to choose from.
	next  string
	cover []string
}

type debtKind int

const (
	nothing debtKind = iota
	// afterRead: the model has to speak from a read's result. Line is said if it says
	// nothing once the tool has run.
	afterRead
	// afterPick: the model says the pick and the next choice in the reply that calls the
	// tool. If its words name none of cover, next is said, and all of line if it had none.
	afterPick
	// missed: a pick could not be done, which the model may already have said it did. Line
	// is said in any case.
	missed
)

type turnKey struct{}

// owe leaves a debt in the turn that ctx is of. Call it in a step.
func owe(ctx context.Context, d debt) {
	if t, ok := ctx.Value(turnKey{}).(*turn); ok {
		d.units = t.units
		t.debt = d
	}
}

// owes is the line to say at the end of the turn, if any.
//
// Known bug, kept as in Python: after an activity is taken off, next is empty, and it is
// "said" all the same: a unit of speech with nothing in it.
func (t *turn) owes() (line string, ok bool) {
	d := t.debt
	switch d.kind {
	case nothing:
		return "", false
	case missed:
		return d.line, true
	case afterRead:
		return d.line, t.units == d.units
	}
	if kit.Strip(t.said.String()) == "" {
		return d.line, true
	}
	said := fold(t.said.String())
	named := slices.ContainsFunc(d.cover, func(name string) bool { return strings.Contains(said, inPassing(name)) })
	return d.next, !named
}

// inPassing is a name as people say it: its first two words, "Sayan Ridge" for Sayan Ridge
// Villas and "Azure Atoll" for Azure Atoll Resort & Spa.
func inPassing(name string) string {
	words := slices.DeleteFunc(strings.Fields(fold(name)), func(w string) bool { return w == "the" || w == "&" })
	return strings.Join(words[:min(2, len(words))], " ")
}

// listener keeps what of the model's speech passes through it.
type listener struct {
	voqalize.Speaker
	turn *turn
}

func (l listener) Start() (int64, error) {
	l.turn.units++
	return l.Speaker.Start()
}

func (l listener) Chunk(text string) error {
	l.turn.said.WriteString(text)
	return l.Speaker.Chunk(text)
}
