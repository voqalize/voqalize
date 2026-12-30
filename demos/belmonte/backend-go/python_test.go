package belmonte

import (
	_ "embed"
	"math"
	"testing"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
)

//go:embed testdata/python.json
var pythonJSON []byte

var python = withInts(demotest.Load(pythonJSON, nil))

// withInts makes the whole numbers in the app's messages ints again. demotest reads them
// as float64 and would send 2 as 2.0, which Stage refuses for a field that is an integer,
// as Python does.
func withInts(p demotest.Python) demotest.Python {
	var ints func(v any) any
	ints = func(v any) any {
		switch v := v.(type) {
		case float64:
			if v == math.Trunc(v) {
				return int(v)
			}
		case map[string]any:
			for k := range v {
				v[k] = ints(v[k])
			}
		case []any:
			for i := range v {
				v[i] = ints(v[i])
			}
		}
		return v
	}
	for _, c := range p.Calls {
		for _, step := range c.Steps {
			if step.Message != nil {
				step.Message.Data = ints(step.Message.Data)
			}
		}
	}
	return p
}

// Every tool with every kind of argument it tells apart, every message of the app, the
// line at the end of a turn, and redials. With them go the prompts and the tools'
// declarations.
func TestAnswersAsPythonDoes(t *testing.T) { python.Replay(t, demo) }
