package support

import (
	_ "embed"
	"slices"
	"testing"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
	"github.com/voqalize/voqalize/go/brainkit/kit"
)

//go:embed testdata/python.json
var pythonJSON []byte

// tables are what the Python brain answers beside its calls: tables() in
// testdata/inputs.py.
var tables struct {
	More   string // the first order, of three mics and two pairs of buds
	Photos []struct {
		Image, Mime string
		Bytes       *[]byte // nil when Python drops the photo
	}
}

var python = demotest.Load(pythonJSON, &tables)

// Every tool with every kind of argument it tells apart, photos and submits with the
// silence that answers them, and the page's messages that say nothing. With them go the
// greeting, the voice, the prompt and the tools' declarations.
func TestAnswersAsPythonDoes(t *testing.T) { python.Replay(t, demo) }

func TestATotalCountsEveryPiece(t *testing.T) {
	more := orders[0]
	more.Lines = []line{{"bt-mic-pro", 3}, {"buds-sonic", 2}}
	demotest.Diff(t, "the order", kit.PyRepr(more.detail()), tables.More)
}

func TestPhotosAreReadAsPythonReadsThem(t *testing.T) {
	var read, dropped int
	for _, p := range tables.Photos {
		image, mimeType, err := readPhoto(p.Image)
		switch {
		case p.Bytes == nil:
			dropped++
			if err == nil {
				t.Errorf("%q is read as %x, and Python drops it", p.Image, image)
			}
		case err != nil:
			t.Errorf("%q is dropped (%v), and Python reads %x", p.Image, err, *p.Bytes)
		default:
			read++
			if mimeType != p.Mime || !slices.Equal(image, *p.Bytes) {
				t.Errorf("%q is %s %x, want %s %x", p.Image, mimeType, image, p.Mime, *p.Bytes)
			}
		}
	}
	if read < 100 || dropped < 100 {
		t.Errorf("Python reads %d and drops %d: too few to tell", read, dropped)
	}
}

// demotest lets a tool's parameter be "args", as it is in demos that do not name it. These
// do, so the model reads Python's own name.
func TestParametersHavePythonsNames(t *testing.T) {
	tools := (&brain{}).tools()
	for i, d := range python.Calls[0].Declarations {
		declared := d.(map[string]any)
		schema, _ := declared["parametersJsonSchema"].(map[string]any)
		parameters, _ := schema["properties"].(map[string]any)
		for name := range parameters {
			if tools[i].Name != declared["name"] || tools[i].Param != name {
				t.Errorf("%s takes %q, and Python's %v takes %q", tools[i].Name, tools[i].Param, declared["name"], name)
			}
		}
	}
}
