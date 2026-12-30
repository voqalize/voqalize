package belmonte

import (
	_ "embed"
	"testing"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
)

//go:embed testdata/python.json
var pythonJSON []byte

var python = demotest.Load(pythonJSON, nil)

// Every tool with every kind of argument it tells apart, every message of the app, the
// line at the end of a turn, and redials. With them go the prompts and the tools'
// declarations.
func TestAnswersAsPythonDoes(t *testing.T) { python.Replay(t, demo) }
