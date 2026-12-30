package sugar

import (
	"errors"
	"fmt"
	"strings"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// phone is the brain's own picture of the patient's screen. It starts as the day the page
// began the call with, and moves with every action and with what the patient does by hand.
// The model reads it with read_screen, and it is never put in the conversation, where an
// old one would stay.
type phone struct {
	// meals, activity and ticks are the page's own lists, and the coach's entries after
	// them. The page may send anything: what is not a list is shown as it is, and cannot be
	// added to.
	meals, activity, ticks any
	commitment             any // a kit.Dict, nil before there is one
	flagged                []string
	sensor                 sensorOrder
	video                  *video // nil when none is open
	summary                bool
}

// sensorOrder is how far the replacement of the glucose sensor is.
type sensorOrder string

const (
	notOffered sensorOrder = "none"
	offered    sensorOrder = "offered"
	ordered    sensorOrder = "ordered"
)

type video struct {
	id      string
	playing bool
}

// newPhone is the phone at the start of a call. today is the scenario's.
func newPhone(today kit.Dict) phone {
	list := func(key string) any {
		if v, _ := today.Get(key); kit.Truthy(v) {
			return v
		}
		return []any{}
	}
	return phone{
		meals:    list("logged_meals"),
		activity: list("logged_activity"),
		ticks:    list("medications"),
		sensor:   notOffered,
	}
}

// prose is the screen as the model reads it.
func (p *phone) prose() string {
	var playing any
	if p.video != nil {
		playing = kit.Dict{{"id", p.video.id}, {"playing", p.video.playing}}
	}
	return kit.ScreenProse(kit.Dict{
		{"screen", "check-in"},
		{"the meals logged", p.meals},
		{"the activity logged", p.activity},
		{"the medication ticks", p.ticks},
		{"the commitment", p.commitment},
		{"what is flagged for the care team", p.flagged},
		{"the sensor order", p.sensor},
		{"the video", playing},
		{"whether the summary is up", p.summary},
	}, "patient")
}

// errNotRows is for a day the page sent in a shape nothing can be logged to. Python raises
// there too, and shows nothing.
var errNotRows = errors.New("the day is not a list of rows")

// logMeal puts a meal in the food log, in the place of an earlier one of the same type: a
// meal logged again is a correction. So a second snack replaces the first, as in Python.
func (p *phone) logMeal(meal LogMeal) error {
	items := make([]string, len(meal.Items))
	for i, item := range meal.Items {
		items[i] = item.Name + " × " + item.Quantity
	}
	row := &kit.Dict{{"meal", string(meal.MealType)}, {"time", meal.TimeLabel}, {"items", items}, {"total_kcal", meal.TotalCalories}}
	meals, ok := p.meals.([]any)
	if !ok {
		return errNotRows
	}
	for i, m := range meals {
		logged, ok := m.(*kit.Dict)
		if !ok {
			return errNotRows
		}
		if of, _ := logged.Get("meal"); of == string(meal.MealType) {
			meals[i] = row
			return nil
		}
	}
	p.meals = append(meals, row)
	return nil
}

func (p *phone) logActivity(a LogActivity) error {
	done, ok := p.activity.([]any)
	if !ok {
		return errNotRows
	}
	p.activity = append(done, fmt.Sprintf("%s, %d min (%s)", a.Kind, a.DurationMin, a.TimeLabel))
	return nil
}

// tick marks every medicine whose name holds the one the model gave, or is held by it. Two
// doses of one medicine are both ticked, as in Python.
func (p *phone) tick(dose MarkMedication) error {
	ticks, ok := p.ticks.([]any)
	if !ok {
		return errNotRows
	}
	wanted := kit.Lower(dose.Name)
	for _, t := range ticks {
		medicine, ok := t.(*kit.Dict)
		if !ok {
			return errNotRows
		}
		v, ok := medicine.Get("name")
		if !ok {
			continue
		}
		// A null name reads "none", as Python's str() has it.
		name := kit.Lower(kit.PyStr(v))
		if name != "" && (strings.Contains(wanted, name) || strings.Contains(name, wanted)) {
			medicine.Set("status", dose.Status)
		}
	}
	return nil
}

// setPlaying pauses the open video or goes on with it. With none open the page is still
// told, as in Python.
func (p *phone) setPlaying(playing bool) error {
	if p.video != nil {
		p.video.playing = playing
	}
	return nil
}
