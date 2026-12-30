package spoken

import (
	"errors"
	"reflect"
	"testing"

	"github.com/voqalize/voqalize/demos/belmonte/backend-go/hotel"
	"github.com/voqalize/voqalize/demos/belmonte/backend-go/internal/phrases"
)

const table = "../testdata/phrases.json"

func TestText(t *testing.T) {
	for _, r := range phrases.Rows(t, table, "texts", 2000) {
		in := phrases.Read[string](t, r[0])
		if got, want := Text(in), phrases.Read[string](t, r[1]); got != want {
			t.Errorf("Text(%+q)\n got %+q\nwant %+q", in, got, want)
		}
	}
}

func TestTime(t *testing.T) {
	const now hotel.Time = 14*60 + 40
	text := func(at hotel.Time, ok bool) string {
		if !ok {
			return "no time"
		}
		return at.String()
	}
	for _, r := range phrases.Rows(t, table, "times", 1500) {
		in, want, wantFrom := phrases.Read[string](t, r[0]), "no time", "no time"
		if s := phrases.Read[*string](t, r[1]); s != nil {
			want = *s
		}
		if s := phrases.Read[*string](t, r[2]); s != nil {
			wantFrom = *s
		}
		if got := text(Time(in)); got != want {
			t.Errorf("Time(%+q) = %s, want %s", in, got, want)
		}
		if got := text(TimeFrom(in, now)); got != wantFrom {
			t.Errorf("TimeFrom(%+q) = %s, want %s", in, got, wantFrom)
		}
	}
}

func TestDate(t *testing.T) {
	for _, r := range phrases.Rows(t, table, "dates", 1000) {
		in, today := phrases.Read[string](t, r[0]), phrases.Read[hotel.Date](t, r[1])
		want := phrases.Read[*hotel.Date](t, r[2])
		got, ok := Date(in, today)
		if ok != (want != nil) || ok && got != *want {
			t.Errorf("Date(%+q, %s) = %q, %v, want %s", in, today, got, ok, r[2])
		}
	}
}

// heard is a Speaker that keeps the pieces of each unit.
type heard struct {
	units [][]string
	ended int
	err   error // what Chunk returns
}

func (h *heard) Start() (int64, error) {
	h.units = append(h.units, []string{})
	return int64(len(h.units)), nil
}

func (h *heard) Chunk(text string) error {
	if h.err != nil {
		return h.err
	}
	h.units[len(h.units)-1] = append(h.units[len(h.units)-1], text)
	return nil
}

func (h *heard) End() error {
	h.ended++
	return nil
}

func TestSpeaker(t *testing.T) {
	for _, r := range phrases.Rows(t, table, "speakers", 500) {
		units, want := phrases.Read[[][]string](t, r[0]), phrases.Read[[][]string](t, r[1])
		var out heard
		speaker := Speaker(&out)
		for i, unit := range units {
			if id, err := speaker.Start(); id != int64(i+1) || err != nil {
				t.Fatalf("Start() = %d, %v", id, err)
			}
			for _, piece := range unit {
				if err := speaker.Chunk(piece); err != nil {
					t.Fatal(err)
				}
			}
			if err := speaker.End(); err != nil || out.ended != i+1 {
				t.Fatalf("End() = %v, with %d ended", err, out.ended)
			}
		}
		if !reflect.DeepEqual(out.units, want) {
			t.Errorf("%+q\n got %+q\nwant %+q", units, out.units, want)
		}
	}
}

// A turn that was cut says so through Chunk and through End, which may be the first to
// pass anything on.
func TestSpeakerReturnsTheError(t *testing.T) {
	cut := errors.New("cut")
	out := &heard{err: cut}
	speaker := Speaker(out)
	if err := speaker.Chunk("Room"); err != nil {
		t.Errorf("a Chunk that only holds back: %v", err)
	}
	if err := speaker.End(); !errors.Is(err, cut) || out.ended != 0 {
		t.Errorf("End: %v", err)
	}
	if err := speaker.Chunk("one two three"); !errors.Is(err, cut) {
		t.Errorf("Chunk: %v", err)
	}
}
