package belmonte

import (
	"testing"

	"github.com/voqalize/voqalize/demos/belmonte/backend-go/hotel"
	"github.com/voqalize/voqalize/demos/belmonte/backend-go/internal/phrases"
)

// What Python's brain takes words for: edges() in testdata/inputs.py asked it.
const edges = "testdata/edges.json"

// orNone is the id of what was found, or "" for nil.
func orNone[T any](found *T, id func(*T) string) string {
	if found == nil {
		return ""
	}
	return id(found)
}

// Every name in the hotel and every word that gives one away: in capitals, cut short, twice,
// decomposed, and with spaces, digits and quotes of all scripts in and around them.
func TestWordsAtTheirEdges(t *testing.T) {
	const now = 14*60 + 40
	dining, bar := hotel.MenuOf(hotel.Dining), hotel.MenuOf(hotel.Bar)
	item := func(i *hotel.Item) string { return i.ID }
	section := func(s *hotel.MenuSection) string { return s.ID }
	swedish := &hotel.Data.Spa.Treatments[0]
	for _, r := range phrases.Rows(t, edges, "words", 400) {
		said := phrases.Read[string](t, r[0])
		for i, found := range []struct{ by, got string }{
			{"fold", fold(said)},
			{"topicOf", orNone(topicOf(said), func(s *hotel.Section) string { return s.ID })},
			{"outletOf", string(outletOf(said))},
			{"itemOf dining", orNone(itemOf(dining, said, now), item)},
			{"itemOf bar", orNone(itemOf(bar, said, now), item)},
			{"sectionOf dining", orNone(sectionOf(dining, said), section)},
			{"sectionOf bar", orNone(sectionOf(bar, said), section)},
			{"treatmentOf", orNone(treatmentOf(said), func(t *hotel.Treatment) string { return t.ID })},
			{"therapistOf", therapistOf(said, swedish)},
			{"activityOf", orNone(activityOf(said), func(a *hotel.Activity) string { return a.ID })},
			{"meetingRoomOf", orNone(meetingRoomOf(said), func(r *hotel.MeetingRoom) string { return r.ID })},
			{"visitorOf", orNone(visitorOf(said), func(v *hotel.Visitor) string { return v.ID })},
			{"requestOf", requestOf(said)},
			{"layoutOf", string(layoutOf(said))},
			{"floors", floors.find(fold(said))},
		} {
			if want := phrases.Read[string](t, r[i+1]); found.got != want {
				t.Errorf("%s(%+q) = %q, want %q", found.by, said, found.got, want)
			}
		}
	}
}

// The minute that each arrival time of the app begins at, whenever the guest says it.
func TestArrivalsAtTheirEdges(t *testing.T) {
	for _, r := range phrases.Rows(t, edges, "arrivals", 80) {
		said, now, want := phrases.Read[string](t, r[0]), phrases.Read[hotel.Time](t, r[1]), "None"
		if option := phrases.Read[*string](t, r[2]); option != nil {
			want = *option
		}
		got := "None"
		if option, ok := arrivalOption(said, now); ok {
			got = option.String()
		}
		if got != want {
			t.Errorf("arrivalOption(%q) at %s = %s, want %s", said, now, got, want)
		}
	}
}
