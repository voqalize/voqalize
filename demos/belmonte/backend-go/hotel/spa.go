package hotel

import (
	"fmt"
	"slices"
)

// spaCloses is when the last treatment has to be over.
const spaCloses Time = 20 * 60

// Spa is the spa, its people and the hours they are free.
type Spa struct {
	Name, Hours, Arrive, Cancellation string
	ServicePct                        float64 `json:"service_charge_pct"`
	Therapists                        []Therapist
	Treatments                        []Treatment
	Schedule                          map[Date]map[string][]Time // the free starts, by therapist
}

// Therapist is one of the people at the spa.
type Therapist struct{ ID, Name, Gender string }

// Treatment is one length of a treatment.
type Treatment struct {
	ID, Name, Category, Desc string
	Minutes                  int
	Price                    float64
	Therapists               []string // by id
	ForTwo                   bool     `json:"for_two"`
}

// Label is the treatment with its length, which tells two of one name apart.
func (t *Treatment) Label() string { return fmt.Sprintf("%s, %d min", t.Name, t.Minutes) }

// Total is the price and the service charge, and the two together.
func (t *Treatment) Total() (service, total float64) {
	service = percent(t.Price, Data.Spa.ServicePct)
	return service, cents(t.Price + service)
}

// TherapistOf is the therapist with an id from the data.
func TherapistOf(id string) *Therapist {
	return Find(Data.Spa.Therapists, func(t *Therapist) bool { return t.ID == id })
}

// AnyTherapist is the preference of a guest who has none. The others are "female", "male"
// and a therapist's id.
const AnyTherapist = "any"

func (t *Treatment) givenBy(preference string) (ids []string) {
	for _, id := range t.Therapists {
		if preference == AnyTherapist || preference == id || preference == TherapistOf(id).Gender {
			ids = append(ids, id)
		}
	}
	return ids
}

// Slot is a free start with a therapist.
type Slot struct {
	Time      Time
	Therapist string
}

// Slots are the free ones on a day, by time and then by therapist. A treatment for two
// takes two therapists, and the slot names the first.
func (t *Treatment) Slots(s *Scenario, d Date, preference string) (slots []Slot) {
	therapists := t.givenBy(preference)
	var times []Time
	for _, id := range therapists {
		times = append(times, Data.Spa.Schedule[d][id]...)
	}
	slices.Sort(times)
	for _, at := range slices.Compact(times) {
		if !s.stillAhead(d, at) {
			continue
		}
		var free []Slot
		for _, id := range therapists {
			if t.fits(Data.Spa.Schedule[d][id], at) {
				free = append(free, Slot{at, id})
			}
		}
		if t.ForTwo {
			if len(free) < 2 {
				continue
			}
			free = free[:1]
		}
		slots = append(slots, free...)
	}
	return slots
}

// fits says whether a therapist who is free at these hours has the time for it. More than
// an hour takes the next one too.
func (t *Treatment) fits(free []Time, at Time) bool {
	return slices.Contains(free, at) &&
		(t.Minutes <= 60 || slices.Contains(free, at+60)) &&
		at+Time(t.Minutes) <= spaCloses
}
