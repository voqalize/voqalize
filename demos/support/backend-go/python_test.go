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
	Photos []seen
}

// seen is a photo as the page sends it, and what Python shows the model of it.
type seen struct {
	Image, Mime string
	Bytes       *[]byte // nil when Python drops the photo
}

var python = demotest.Load(pythonJSON, &tables)

//go:embed testdata/edges.json
var edgesJSON []byte

// edges are what the Python brain answers where its answer changes: edges() in
// testdata/inputs.py.
var edges struct{ Photos []demotest.Case }

func init() { demotest.LoadEdges(edgesJSON, &edges) }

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
	photos := tables.Photos
	for _, c := range edges.Photos {
		var p seen
		c.Scan(t, &p.Image, &p.Mime, &p.Bytes)
		photos = append(photos, p)
	}
	var read, dropped int
	for _, p := range photos {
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
	if read < 500 || dropped < 500 {
		t.Errorf("Python reads %d and drops %d: too few to tell", read, dropped)
	}
}

// Logs are kept for months. Nothing in them may say what the person or the assistant said.
func TestTheLogHoldsNoWords(t *testing.T) {
	python.LogsNoWords(t, demo, demotest.SDKRefusedCall, demotest.SDKUnknownEvent, demotest.SDKRefusedEvent)
}
