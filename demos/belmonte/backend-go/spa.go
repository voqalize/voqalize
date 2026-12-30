package belmonte

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/voqalize/voqalize-go/stage"

	"github.com/voqalize/voqalize/go/brainkit/kit"

	"github.com/voqalize/voqalize/demos/belmonte/backend-go/hotel"
	"github.com/voqalize/voqalize/demos/belmonte/backend-go/scene"
	"github.com/voqalize/voqalize/demos/belmonte/backend-go/spoken"
)

// SpaQuery is what spa_treatments takes.
type SpaQuery struct {
	Category *string `json:"category" default:"null" jsonschema:"massage, facial, ritual or nails."`
}

func (c *call) spaTreatments(_ context.Context, r SpaQuery) (string, error) {
	category := strings.TrimRight(kit.Lower(orEmpty(r.Category)), "s")
	if category == "nail" {
		category = "nails"
	}
	var args stage.ToolArgs
	if slices.Contains([]string{"massage", "facial", "ritual", "nails"}, category) {
		args = stage.ToolArgs{arg("category", category)}
	}
	if err := c.send(scene.SpaOpen, args...); err != nil {
		return "", err
	}
	spa := &hotel.Data.Spa
	var rows []string
	for _, t := range spa.Treatments {
		if args != nil && t.Category != category {
			continue
		}
		forTwo := ""
		if t.ForTwo {
			forTwo = " for two"
		}
		rows = append(rows, fmt.Sprintf("%s %s%s: %s", t.Label(), hotel.Money(t.Price), forTwo, t.Desc))
	}
	return fmt.Sprintf("%s, %s. %s. A %.0f%% service charge is added. %s %s",
		spa.Name, spa.Hours, strings.Join(rows, "; "), spa.ServicePct, spa.Cancellation, spa.Arrive), nil
}

// SpaTimes is what spa_times takes.
type SpaTimes struct {
	Treatment string  `json:"treatment" jsonschema:"The treatment as named, with its length if they said ('80 minute deep tissue')."`
	Date      *string `json:"date" default:"null" jsonschema:"The day as said: today, tomorrow, Friday, Nov 27."`
	Therapist *string `json:"therapist" default:"null" jsonschema:"any, female, male, or a therapist's name."`
}

func (c *call) spaTimes(_ context.Context, r SpaTimes) (string, error) {
	t, s := treatmentOf(r.Treatment), c.stay.scenario
	if t == nil {
		return fmt.Sprintf("Which treatment exactly? %s.", treatmentOptions(r.Treatment)), nil
	}
	day, _ := spoken.Date(orEmpty(r.Date), s.Today)
	days := s.BookableDates()
	if !slices.Contains(days, day) {
		return fmt.Sprintf("The spa can be booked %s to %s during this stay.", days[0].Short(), days[len(days)-1].Short()), nil
	}
	with := therapistOf(orEmpty(r.Therapist), t)
	args := stage.ToolArgs{arg("treatment_id", t.ID), arg("date", string(day))}
	if with != hotel.AnyTherapist {
		args = append(args, arg("therapist", with))
	}
	if err := c.send(scene.Treatment, args...); err != nil {
		return "", err
	}
	service, total := t.Total()
	out := fmt.Sprintf("%s, %s plus %s service charge, %s in all.", t.Label(), hotel.Money(t.Price), hotel.Money(service), hotel.Money(total))
	slots := t.Slots(s, day, with)
	if len(slots) == 0 {
		out += fmt.Sprintf(" No free times on %s", day.Short())
		if next := slices.IndexFunc(days, func(d hotel.Date) bool { return d > day && len(t.Slots(s, d, with)) > 0 }); next >= 0 {
			out += fmt.Sprintf("; the next day with times is %s", days[next].Short())
		}
		return out + ".", nil
	}
	times := hotel.Names(slots[:min(len(slots), 10)], func(s hotel.Slot) string {
		return s.Time.Clock() + " with " + hotel.TherapistOf(s.Therapist).Name
	})
	return out + fmt.Sprintf(" Free on %s: %s. %s", day.Short(), strings.Join(times, "; "), hotel.Data.Spa.Cancellation), nil
}

// SpaPick is what choose_spa_time takes.
type SpaPick struct {
	Treatment string  `json:"treatment"`
	Date      string  `json:"date" jsonschema:"The day as said."`
	Time      string  `json:"time" jsonschema:"The start time they chose."`
	Therapist *string `json:"therapist" default:"null" jsonschema:"The therapist's name, if they chose one."`
}

func (c *call) chooseSpaTime(ctx context.Context, r SpaPick) (string, error) {
	t, s := treatmentOf(r.Treatment), c.stay.scenario
	if t == nil {
		return c.missed(ctx, fmt.Sprintf("no treatment '%s'.", r.Treatment),
			fmt.Sprintf("Which treatment would you like: %s?", treatmentOptions(r.Treatment)))
	}
	day, dayOK := spoken.Date(r.Date, s.Today)
	at, timeOK := spoken.Time(r.Time)
	if !dayOK || !timeOK {
		return c.missed(ctx, "no day or time.", "Which day and time would you like?")
	}
	if err := day.Check(); err != nil {
		return "", err // as in Python, which has no line for the 30th of February
	}
	slots := t.Slots(s, day, therapistOf(orEmpty(r.Therapist), t))
	i := slices.IndexFunc(slots, func(s hotel.Slot) bool { return s.Time == at })
	if i < 0 {
		var near []string
		for _, slot := range slots[:min(len(slots), 6)] {
			if time := slot.Time.Clock(); !slices.Contains(near, time) {
				near = append(near, time)
			}
		}
		instead := "There are no times left that day."
		if near != nil {
			instead = "There's " + strings.Join(near, ", ") + "."
		}
		return c.missed(ctx, fmt.Sprintf("%s on %s is not free.", at.Clock(), day.Short()),
			fmt.Sprintf("I'm sorry, %s isn't free on %s. %s", at.Clock(), day.Short(), instead))
	}
	with := hotel.TherapistOf(slots[i].Therapist)
	err := c.send(scene.Slot, arg("treatment_id", t.ID), arg("date", string(day)), arg("time", at.String()), arg("therapist_id", with.ID))
	if err != nil {
		return "", err
	}
	_, total := t.Total()
	c.lead(ctx, fmt.Sprintf("I've picked %s with %s, %s in all. Press Book when you're ready.", at.Clock(), with.Name, hotel.Money(total)), "book")
	return fmt.Sprintf("Picked %s %s at %s with %s, %s including service. The guest presses Book. %s",
		t.Label(), day.Short(), at.Clock(), with.Name, hotel.Money(total), hotel.Data.Spa.Cancellation), nil
}
