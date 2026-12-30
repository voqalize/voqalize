package sugar

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/voqalize/voqalize-go"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
	"github.com/voqalize/voqalize/go/brainkit/kit"
)

//go:embed testdata/python.json
var pythonJSON []byte

// tables are what the Python brain answers beside its calls: tables() in
// testdata/inputs.py.
var tables struct {
	Dumps []written
}

// written is JSON as the page sends it, and as Python writes it into the prompt.
type written struct{ Sent, Written string }

//go:embed testdata/edges.json
var edgesJSON []byte

// edges are what the Python brain answers where its answer changes: edges() in
// testdata/inputs.py.
var edges struct{ Opening, Language, Moved, Dumps []demotest.Case }

func init() { demotest.LoadEdges(edgesJSON, &edges) }

var python = demotest.Load(pythonJSON, &tables)

// Every tool with every kind of argument it tells apart and the screen after it, in both
// languages, what the patient does by hand, and the days a page may send. With them go the
// greeting, the prompt and the tools' declarations.
func TestAnswersAsPythonDoes(t *testing.T) { python.Replay(t, demo) }

func TestTheDayIsWrittenAsPythonWritesIt(t *testing.T) {
	if len(tables.Dumps) < 100 {
		t.Fatalf("%d values: too few to tell", len(tables.Dumps))
	}
	values := tables.Dumps
	for _, c := range edges.Dumps {
		var v written
		c.Scan(t, &v.Sent, &v.Written)
		values = append(values, v)
	}
	for _, v := range values {
		parsed, err := kit.ParseJSON([]byte(v.Sent))
		if err != nil {
			t.Fatal(err)
		}
		demotest.Diff(t, v.Sent, dumps(parsed), v.Written)
	}
}

// opened is a brain whose call has begun with init.
func opened(t *testing.T, init any) *brain {
	var b *brain
	d := demotest.Inside(demo, func(made *brain) voqalize.Brain {
		b = made
		return b
	})
	d.Init = init
	d.Dial(t)
	return b
}

func TestACallOpensAsInPython(t *testing.T) {
	for _, c := range edges.Opening {
		var init json.RawMessage
		var language, context, screen string
		c.Scan(t, &init, &language, &context, &screen)
		b := opened(t, init)
		if string(b.language) != language {
			t.Errorf("%s opens in %s, want %s", init, b.language, language)
		}
		demotest.Diff(t, string(init)+": the prompt", strings.TrimPrefix(b.SystemInstruction(), systemInstruction), context)
		demotest.Diff(t, string(init)+": the screen", b.phone.prose(), screen)
	}
	for _, c := range edges.Language {
		var sent any
		var want string
		c.Scan(t, &sent, &want)
		if b := opened(t, map[string]any{"language": sent}); string(b.language) != want {
			t.Errorf("%q opens in %s, want %s", sent, b.language, want)
		}
	}
}

// A day as a page may send it, a few moves, some of which it is no day for, and the screen
// after them: a move that fails half-way leaves what it did before.
func TestThePhoneMovesAsInPython(t *testing.T) {
	matched := 0
	for i, c := range edges.Moved {
		var today, want string
		var moves []demotest.Case
		c.Scan(t, &today, &moves, &want)
		parsed, err := kit.ParseJSON([]byte(today))
		if err != nil {
			t.Fatal(err)
		}
		p := newPhone(dict(parsed))
		for _, m := range moves {
			var name string
			var made bool
			var args json.RawMessage
			m.Scan(t, &name, &args, &made)
			if err := play(t, &p, name, args); (err == nil) != made {
				t.Errorf("case %d: %s %s of %s: %v, and Python makes it: %v", i, name, args, today, err, made)
			}
		}
		if strings.Contains(want, "status: skipped") {
			matched++
		}
		demotest.Diff(t, fmt.Sprintf("case %d, %s after %s", i, today, moves), p.prose(), want)
	}
	if matched < 20 {
		t.Errorf("a dose was skipped in %d cases: too few to tell", matched)
	}
}

// play makes one move of a case, by the name of its action in Python.
func play(t *testing.T, p *phone, name string, args json.RawMessage) error {
	read := func(into any) {
		if err := json.Unmarshal(args, into); err != nil {
			t.Fatal(err)
		}
	}
	switch name {
	case "LogMeal":
		var meal LogMeal
		read(&meal)
		return p.logMeal(meal)
	case "LogActivity":
		var activity LogActivity
		read(&activity)
		return p.logActivity(activity)
	case "MarkMedication":
		var dose MarkMedication
		read(&dose)
		return p.tick(dose)
	default:
		return p.setPlaying(name == "ResumeVideo")
	}
}

// Logs are kept for months, and this is a health diary. The lines of the SDK are about
// events, which carry nothing the patient said; that of a refused call, which would hold all
// its arguments, is not among them: see private.
func TestTheLogHoldsNoWords(t *testing.T) {
	python.LogsNoWords(t, demo, demotest.SDKUnknownEvent, demotest.SDKRefusedEvent)
}
