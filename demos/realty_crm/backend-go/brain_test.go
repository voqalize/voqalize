package realtycrm

import (
	"testing"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
	"github.com/voqalize/voqalize/go/brainkit/scripted"
)

var demo = demotest.Demo{Brain: Brain, Model: scripted.NewOpenAI}

func TestConformance(t *testing.T) { demo.Conformance(t) }
