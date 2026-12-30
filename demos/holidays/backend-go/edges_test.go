package holidays

import (
	_ "embed"
	"testing"
	"time"

	"github.com/voqalize/voqalize/go/brainkit/demotest"

	"github.com/voqalize/voqalize/demos/holidays/backend-go/trip"
)

//go:embed testdata/edges.json
var edgesJSON []byte

// edges are what Python answers where its answer changes: edges() in testdata/inputs.py. A
// group of nine, and how far back a budget was said, are calls in python.json.
var edges struct{ Today, Months []demotest.Case }

func init() { demotest.LoadEdges(edgesJSON, &edges) }

// The day is UTC's, as in Python, on both sides of midnight there and in India.
func TestTheDayAtItsEdges(t *testing.T) {
	for _, c := range edges.Today {
		var moment, day, earliest string
		c.Scan(t, &moment, &day, &earliest)
		demotest.At(t, moment)
		if got := today().Format(time.DateOnly); got != day {
			t.Errorf("at %s it is %s, want %s", moment, got, day)
		}
		if got := trip.Earliest(today()).Format(time.DateOnly); got != earliest {
			t.Errorf("at %s a trip leaves on %s, want %s", moment, got, earliest)
		}
	}
}

func TestMonthsAtTheirEdges(t *testing.T) {
	for _, c := range edges.Months {
		var now, said string
		var want *string
		c.Scan(t, &now, &said, &want)
		today, _ := trip.ParseDate(now)
		day, ok, err := departureSaid(said, today)
		if err != nil || ok != (want != nil) || ok && day.Format(time.DateOnly) != *want {
			t.Errorf("on %s %q is %v, %v, %v; want %s", now, said, day, ok, err, c[2])
		}
	}
}
