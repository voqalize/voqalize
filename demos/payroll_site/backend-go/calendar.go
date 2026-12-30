package payrollsite

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/voqalize/voqalize/go/brainkit/kit"

	"github.com/voqalize/voqalize/demos/payroll_site/backend-go/spoken"
)

// The sales calendar on /book-demo: which 30-minute slots there are, and which are taken.
// content/site.json has each rep's weekly hours in IST, the holidays, and how many days
// are shown. The page's half is frontend/src/lib/calendar.ts, and
// content/calendar_cases.json holds both to the same slots.
//
// A day is a time.Time at midnight UTC, so that two of the same day are ==.

var ist = time.FixedZone("IST", 5*3600+30*60)

// isoDay is how a day is written in a slot's id and to the page.
const isoDay = time.DateOnly

// today is the day it is in India.
func today() time.Time {
	y, m, d := kit.Now().In(ist).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// businessDays are the days on the calendar: the next weekdays after now that are not
// holidays.
func businessDays(now time.Time) []time.Time {
	var out []time.Time
	for d := now.AddDate(0, 0, 1); len(out) < site.Calendar.BusinessDays; d = d.AddDate(0, 0, 1) {
		weekend := d.Weekday() == time.Saturday || d.Weekday() == time.Sunday
		if !weekend && !slices.Contains(site.Calendar.Holidays, d.Format(isoDay)) {
			out = append(out, d)
		}
	}
	return out
}

// slot is half an hour of one rep's.
type slot struct {
	id    string
	day   time.Time
	at    clock
	rep   rep
	taken bool
}

// clock is a time of day, in minutes after midnight IST.
type clock int

// parseClock reads "HH:MM" from the data.
func parseClock(hhmm string) clock {
	at, err := time.Parse("15:04", hhmm)
	if err != nil {
		panic(fmt.Sprintf("payroll_site: the calendar: %v", err))
	}
	return clock(at.Hour()*60 + at.Minute())
}

func (c clock) hour() int   { return int(c) / 60 }
func (c clock) minute() int { return int(c) % 60 }

// digits is the time in a slot's id: 0930.
func (c clock) digits() string { return fmt.Sprintf("%02d%02d", c.hour(), c.minute()) }

// isTaken is calendar.taken_rule in content/site.json.
func isTaken(day time.Time, at clock, repIndex int) bool {
	epochDay := int(day.Unix() / (24 * 60 * 60))
	return (epochDay*3+int(at)/30*7+repIndex*11)%5 == 0
}

// slotsOn is every slot of a day, by time and then by rep.
func slotsOn(day time.Time) []slot {
	weekday := strings.ToLower(day.Format("Mon"))
	var out []slot
	for i, r := range site.Calendar.Reps {
		for _, hhmm := range r.Hours[weekday] {
			at := parseClock(hhmm)
			id := fmt.Sprintf("%s-%s-%s", day.Format(isoDay), at.digits(), r.ID)
			out = append(out, slot{id: id, day: day, at: at, rep: r, taken: isTaken(day, at, i)})
		}
	}
	slices.SortStableFunc(out, func(a, b slot) int { return cmp.Compare(a.at, b.at) })
	return out
}

// wholeNumber is what Python's int() reads: 10, but +10 and 1_0 as well.
var wholeNumber = regexp.MustCompile(`^\+?\p{Nd}+(?:_\p{Nd}+)*$`)

// parseSlot is the slot with an id the model wrote, if the calendar has one. The parts of
// the date are read as numbers, in any script, so 2026-12-9 and २०२६-१२-०९ are days too.
func parseSlot(id string) (slot, bool) {
	parts := strings.SplitN(kit.Strip(id), "-", 5)
	if len(parts) != 5 {
		return slot{}, false
	}
	var ymd [3]int
	for i := range ymd {
		part := kit.Strip(parts[i])
		if !wholeNumber.MatchString(part) {
			return slot{}, false
		}
		n, err := strconv.Atoi(strings.ReplaceAll(spoken.PlainDigits(part), "_", ""))
		if err != nil {
			return slot{}, false
		}
		ymd[i] = n
	}
	day := time.Date(ymd[0], time.Month(ymd[1]), ymd[2], 0, 0, 0, 0, time.UTC)
	if y, m, d := day.Date(); y != ymd[0] || int(m) != ymd[1] || d != ymd[2] {
		return slot{}, false // no such day, such as 31 November
	}
	want := fmt.Sprintf("%s-%s-%s", day.Format(isoDay), parts[3], parts[4])
	all := slotsOn(day)
	if i := slices.IndexFunc(all, func(s slot) bool { return s.id == want }); i >= 0 {
		return all[i], true
	}
	return slot{}, false
}

// reference is what a booking of the slot is known by.
func (s slot) reference() string {
	return fmt.Sprintf("TKD-%s-%s-%s", s.day.Format("0201"), s.at.digits(), s.rep.Initials)
}

// when is the slot as said in a language. In Hindi all of it is Hindi: English days and
// times inside a Hindi sentence were read as such.
func (s slot) when(lang string) string {
	if lang == "hi" {
		return spokenDayHindi(s.day) + ", " + s.at.spokenHindi()
	}
	return spokenDay(s.day) + " at " + s.at.spoken()
}

func (s slot) firstName() string { return kit.Fields(s.rep.Name)[0] }

func spokenDay(d time.Time) string { return d.Format("Monday 2 January") }

func (c clock) spoken() string {
	half := "am"
	if c.hour() >= 12 {
		half = "pm"
	}
	return c.onTwelve() + " " + half
}

// onTwelve is the time on a twelve-hour clock, without minutes on the hour.
func (c clock) onTwelve() string {
	hour := (c.hour()+11)%12 + 1
	if c.minute() == 0 {
		return strconv.Itoa(hour)
	}
	return fmt.Sprintf("%d:%02d", hour, c.minute())
}

// From Sunday, as time.Weekday counts.
var hindiDays = [...]string{"रविवार", "सोमवार", "मंगलवार", "बुधवार", "गुरुवार", "शुक्रवार", "शनिवार"}

var hindiMonths = [...]string{"जनवरी", "फ़रवरी", "मार्च", "अप्रैल", "मई", "जून", "जुलाई", "अगस्त", "सितंबर", "अक्टूबर", "नवंबर", "दिसंबर"}

func spokenDayHindi(d time.Time) string {
	return fmt.Sprintf("%s %d %s", hindiDays[d.Weekday()], d.Day(), hindiMonths[d.Month()-1])
}

func (c clock) spokenHindi() string {
	part := map[Part]string{Morning: "सुबह", Afternoon: "दोपहर", Evening: "शाम"}[c.part()]
	return part + " " + c.onTwelve() + " बजे"
}

// Part is a part of the day.
type Part string

const (
	Morning   Part = "morning"
	Afternoon Part = "afternoon"
	Evening   Part = "evening"
	AnyPart   Part = "any"
)

// JSONSchemaEnum lists the parts, for the model.
func (Part) JSONSchemaEnum() []any { return []any{Morning, Afternoon, Evening, AnyPart} }

func (c clock) part() Part {
	switch {
	case c.hour() < 12:
		return Morning
	case c.hour() < 16:
		return Afternoon
	}
	return Evening
}
