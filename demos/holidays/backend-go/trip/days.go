package trip

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// ParseDate reads a date as Python's date.fromisoformat does, since a model may write it in
// any of its forms: 2027-02-12, 20270212, 2027-W06-5 and 2027W065, or a week alone, which
// is its Monday.
func ParseDate(s string) (day time.Time, ok bool) {
	if len(s) != 7 && len(s) != 8 && len(s) != 10 {
		return time.Time{}, false
	}
	compact := strings.ReplaceAll(s, "-", "")
	switch dashed := len(s) - len(compact); {
	case dashed == 0 && len(s) == 10:
		compact = s[:8] // as Python does: what comes after it is not looked at
	case dashed == 0:
	case s[4] != '-', dashed == 2 && s[7] != '-' && s[8] != '-', dashed > 2:
		return time.Time{}, false
	case dashed == 1 && len(s) != 8: // only 2027-W06 has one
		return time.Time{}, false
	}
	year, rest := compact[:4], compact[4:]
	if week, ok := strings.CutPrefix(rest, "W"); ok {
		return parseWeek(year, week)
	}
	day, err := time.Parse("20060102", compact)
	return day, err == nil && day.Year() > 0
}

// parseWeek is a day of an ISO week: "06" is the Monday of the sixth, "065" its Friday.
func parseWeek(year, week string) (day time.Time, ok bool) {
	if len(week) == 2 {
		week += "1"
	}
	y, err1 := strconv.ParseUint(year, 10, 16)
	n, err2 := strconv.ParseUint(week, 10, 16)
	if err1 != nil || err2 != nil || len(week) != 3 {
		return time.Time{}, false
	}
	w, weekday := int(n/10), int(n%10)
	if y == 0 || weekday < 1 || weekday > 7 {
		return time.Time{}, false
	}
	// The fourth of January is always in the first week.
	first := time.Date(int(y), 1, 4, 0, 0, 0, 0, time.UTC)
	monday := first.AddDate(0, 0, -mondayFirst(first)+7*(w-1))
	if inYear, inWeek := monday.ISOWeek(); inYear != int(y) || inWeek != w {
		return time.Time{}, false
	}
	day = monday.AddDate(0, 0, weekday-1)
	return day, day.Year() <= 9999
}

// mondayFirst is the day of the week, Monday 0 and Sunday 6.
func mondayFirst(d time.Time) int { return (int(d.Weekday()) + 6) % 7 }

// Date is a day as it is shown and said: "Fri 12 Feb 2027".
func Date(d time.Time) string { return d.Format("Mon 02 Jan 2006") }

// Earliest is the first day that a trip may leave on.
func Earliest(today time.Time) time.Time { return today.AddDate(0, 0, Rules.MinDaysAhead) }

// Departure is the day to suggest for a month: the first Friday from the tenth on, of the
// given year, or of the next one where it can still be booked when year is 0.
func Departure(month time.Month, year int, today time.Time) time.Time {
	given := year != 0
	if !given {
		year = today.Year()
	}
	for ; ; year++ {
		d := time.Date(year, month, 10, 0, 0, 0, 0, time.UTC)
		d = d.AddDate(0, 0, (int(time.Friday)-int(d.Weekday())+7)%7)
		if given || !d.Before(Earliest(today)) {
			return d
		}
	}
}

// Day is a day of the holiday. The first, 1, is the one they arrive on.
type Day struct {
	N    int
	City *City
	Kind DayKind
	Date time.Time // zero when the trip has no dates yet
}

type DayKind string

const (
	Arrival   DayKind = "arrival"
	Transfer  DayKind = "transfer" // to the next city
	Full      DayKind = "full"
	GoingHome DayKind = "departure"
)

// Travelling reports whether they arrive in a city on that day, so that only the evening is
// free.
func (d Day) Travelling() bool { return d.Kind == Arrival || d.Kind == Transfer }

func (d Day) free() []string {
	switch {
	case d.Kind == Full:
		return []string{"morning", "afternoon", "evening"}
	case d.Travelling():
		return []string{"evening"}
	}
	return nil
}

// Days are the days from the arrival to the flight home.
func (t Trip) Days() (days []Day) {
	if t.Nights == 0 {
		return nil
	}
	add := func(c *City, kind DayKind) {
		d := Day{N: len(days) + 1, City: c, Kind: kind}
		if !t.Start.IsZero() {
			d.Date = t.Start.AddDate(0, 0, len(days))
			if t.Flight != nil { // an overnight flight lands a day later
				d.Date = d.Date.AddDate(0, 0, t.Flight.Out.ArriveDay)
			}
		}
		days = append(days, d)
	}
	for _, stop := range t.Stops() {
		for night := range stop.Nights {
			switch {
			case len(days) == 0:
				add(stop.City, Arrival)
			case night == 0:
				add(stop.City, Transfer)
			default:
				add(stop.City, Full)
			}
		}
	}
	if days != nil {
		add(days[len(days)-1].City, GoingHome)
	}
	return days
}

// slots are the parts of a day that an activity takes.
func (a *Activity) slots() []string {
	if a.Slot == "full_day" {
		return []string{"morning", "afternoon"}
	}
	return []string{a.Slot}
}

// CanAdd is why an activity cannot go on a day, for the visitor to hear, and "" when it
// can.
func (t Trip) CanAdd(a *Activity, day int) string {
	days := t.Days()
	if day < 1 || day > len(days) {
		if days == nil {
			return "the trip has no days yet"
		}
		return fmt.Sprintf("the trip has days 1 to %d", len(days))
	}
	d := days[day-1]
	switch {
	case d.City != a.City:
		return fmt.Sprintf("day %d is in %s, and %s is in %s", day, d.City.Name, a.Name, a.City.Name)
	case d.Kind == GoingHome:
		return fmt.Sprintf("day %d is the day you fly home", day)
	}
	need := a.slots()
	for _, slot := range need {
		if slices.Contains(d.free(), slot) {
			continue
		}
		return fmt.Sprintf("day %d is a travel day, with only the evening free", day)
	}
	var taken []string
	for _, p := range t.Activities {
		if p.Day != day {
			continue
		}
		for _, slot := range p.Activity.slots() {
			if slices.Contains(need, slot) && !slices.Contains(taken, slot) {
				taken = append(taken, slot)
			}
		}
	}
	if taken != nil {
		slices.Sort(taken)
		return fmt.Sprintf("the %s of day %d is already taken", strings.Join(taken, ", "), day)
	}
	switch {
	case slices.ContainsFunc(t.Kids, func(age int) bool { return age < a.MinAge }):
		return fmt.Sprintf("%s is for ages %d and up", a.Name, a.MinAge)
	case !d.Date.IsZero() && slices.Contains(a.Closed, d.Date.Format("Mon")):
		// Known bug, kept as in Python: this says "Tuedays" and "Weddays".
		return fmt.Sprintf("%s does not run on %sdays", a.Name, d.Date.Format("Mon"))
	}
	return ""
}
