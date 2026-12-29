package support

import (
	_ "embed"
	"slices"
	"testing"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
)

//go:embed testdata/python.json
var pythonJSON []byte

// tables are what the Python brain answers beside its calls: tables() in
// testdata/inputs.py.
var tables struct {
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
