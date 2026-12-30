package hotel

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Time is a time of day in minutes after midnight, or [Now]. The files, the app and the
// model's tools write one as "14:40", on a 24 hour clock.
type Time int

const (
	// Now is whatever time it is: a room that is ready, or a guest who is here. [Time.At]
	// puts a time in its place.
	Now Time = -1

	midnight Time = 24 * 60 // at the end of a day
)

// UnmarshalText reads "14:40" and "now".
func (t *Time) UnmarshalText(text []byte) error {
	if string(text) == "now" {
		*t = Now
		return nil
	}
	hours, mins, ok := strings.Cut(string(text), ":")
	h, err := strconv.Atoi(hours)
	m, err2 := strconv.Atoi(mins)
	if !ok || err != nil || err2 != nil {
		return errors.New("hotel: not a time of day")
	}
	*t = Time(h*60 + m)
	return nil
}

func (t Time) String() string {
	if t == Now {
		return "now"
	}
	return fmt.Sprintf("%02d:%02d", int(t)/60, int(t)%60)
}

// At is t, or now for Now.
func (t Time) At(now Time) Time {
	if t == Now {
		return now
	}
	return t
}

// Clock is t as the app writes it: 2:40 PM, and midnight at the end of a day.
func (t Time) Clock() string {
	// A meeting of less than no hours, which Python lets a model book, may end before the
	// day begins.
	ofDay := (t%midnight + midnight) % midnight
	if ofDay == 0 && t != 0 {
		return "midnight"
	}
	h, suffix := int(ofDay)/60, "AM"
	if h >= 12 {
		h, suffix = h-12, "PM"
	}
	if h == 0 {
		h = 12
	}
	return fmt.Sprintf("%d:%02d %s", h, int(ofDay)%60, suffix)
}

// Date is a day as the files write it: 2026-11-25. Two of them compare as the days do.
type Date string

const isoDate = "2006-01-02"

// DateOf is the day of t.
func DateOf(t time.Time) Date { return Date(t.Format(isoDate)) }

// Time is the start of the day, in UTC. d must be a day there is, see [Date.Check].
func (d Date) Time() time.Time {
	t, _ := time.Parse(isoDate, string(d))
	return t
}

// Check says what is wrong with a date that is written as one and is no day, such as
// 2026-02-30, in Python's words. The model reads them.
func (d Date) Check() error {
	var year, month, day int
	if n, _ := fmt.Sscanf(string(d), "%4d-%2d-%2d", &year, &month, &day); n < 3 {
		return errors.New("Invalid isoformat string") //nolint:staticcheck // Python's text
	}
	switch _, err := time.Parse(isoDate, string(d)); {
	case year == 0:
		return errors.New("year 0 is out of range")
	case month < 1 || month > 12:
		return errors.New("month must be in 1..12")
	case err != nil:
		return errors.New("day is out of range for month")
	}
	return nil
}

// Short is the day as the app writes it: Wed, Nov 25.
func (d Date) Short() string { return d.Time().Format("Mon, Jan 2") }

// AddDays is the day n days later.
func (d Date) AddDays(n int) Date { return DateOf(d.Time().AddDate(0, 0, n)) }

// daysUntil counts the nights from d to a later day.
func (d Date) daysUntil(later Date) int { return int(later.Time().Sub(d.Time()).Hours() / 24) }
