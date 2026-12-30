package hotel

import (
	"bytes"
	"encoding/json"
	"slices"
)

// Meetings is the conference center.
type Meetings struct {
	Dates        []Date
	Blocks       []Block
	From         Time `json:"hours_from"`
	To           Time `json:"hours_to"`
	Rooms        []MeetingRoom
	LayoutLabels map[Layout]string `json:"layout_labels"`
	Catering     []struct {
		ID, Name  string
		PerPerson float64 `json:"per_person"`
	}
	AV []struct {
		ID, Name string
		Price    float64
		PerHour  bool `json:"per_hour"`
	} `json:"av_addons"`
	CateringServicePct float64 `json:"fb_service_pct"`
	Policy             string
	Taken              map[string]map[Date][]Span // by room
}

// Block is a part of the day that a room can be booked for. ByTheHour is one too.
type Block struct {
	ID       string
	Label    string
	From, To Time
}

// The ids of the blocks.
const (
	Morning   = "morning"
	Afternoon = "afternoon"
	FullDay   = "full"
	ByTheHour = "hours"
)

// Layout is how a room is set up.
type Layout string

// Capacity is how many people a layout seats.
type Capacity struct {
	Layout Layout
	Seats  int
}

// Capacities are a room's, in the order of the file, which a Go map would lose.
type Capacities []Capacity

// UnmarshalJSON reads {"boardroom": 10, "classroom": 12}.
func (c *Capacities) UnmarshalJSON(b []byte) error {
	d := json.NewDecoder(bytes.NewReader(b))
	if _, err := d.Token(); err != nil {
		return err
	}
	for d.More() {
		layout, err := d.Token()
		if err != nil {
			return err
		}
		next := Capacity{Layout: Layout(layout.(string))} // a key is a string
		if err := d.Decode(&next.Seats); err != nil {
			return err
		}
		*c = append(*c, next)
	}
	return nil
}

// MeetingRoom is a room for meetings.
type MeetingRoom struct {
	ID, Name, AV string
	Layouts      Capacities
	Rates        struct{ Hour, Half, Full float64 }
}

// Seats is how many people the room takes in a layout, 0 when it is not set up that way.
func (r *MeetingRoom) Seats(l Layout) int {
	if c := Find(r.Layouts, func(c *Capacity) bool { return c.Layout == l }); c != nil {
		return c.Seats
	}
	return 0
}

// RoomsFor are the rooms that seat so many. A headcount of 0 and a layout of "" are not
// told yet.
func RoomsFor(headcount int, layout Layout) (rooms []*MeetingRoom) {
	for i := range Data.Meetings.Rooms {
		r := &Data.Meetings.Rooms[i]
		seats := r.Seats(layout)
		if layout == "" {
			for _, c := range r.Layouts {
				seats = max(seats, c.Seats)
			}
		}
		if seats > 0 && (headcount == 0 || seats >= headcount) {
			rooms = append(rooms, r)
		}
	}
	return rooms
}

// Span is a stretch of a day.
type Span struct{ From, To Time }

// UnmarshalJSON reads ["09:00", "11:00"].
func (s *Span) UnmarshalJSON(b []byte) error { return json.Unmarshal(b, &[]any{&s.From, &s.To}) }

// SpanOf is the time a block takes. By the hour it needs a start and a number of hours.
func SpanOf(block string, start *Time, hours int) (span Span, ok bool) {
	if block == ByTheHour {
		if start == nil || hours == 0 {
			return Span{}, false
		}
		return Span{*start, *start + Time(hours*60)}, true
	}
	b := Find(Data.Meetings.Blocks, func(b *Block) bool { return b.ID == block })
	return Span{b.From, b.To}, true
}

// Free says whether nobody has the room then, in the hours the center is open.
func (r *MeetingRoom) Free(d Date, span Span) bool {
	m := &Data.Meetings
	return span.From >= m.From && span.To <= m.To &&
		!slices.ContainsFunc(m.Taken[r.ID][d], func(taken Span) bool {
			return span.To > taken.From && span.From < taken.To
		})
}

// Quote is what a meeting comes to.
type Quote struct{ Room, Catering, CateringService, Tax, AV, Total float64 }

// Quote works out a booking of a block, or of so many hours, with catering for everybody
// and equipment, both by their ids.
func (r *MeetingRoom) Quote(block string, hours, headcount int, catering, av []string) Quote {
	m := &Data.Meetings
	var q Quote
	switch block {
	case Morning, Afternoon:
		hours, q.Room = 4, r.Rates.Half
	case FullDay:
		hours, q.Room = 9, r.Rates.Full
	default:
		q.Room = r.Rates.Hour * float64(hours)
	}
	each := 0.0
	for _, c := range m.Catering {
		if slices.Contains(catering, c.ID) {
			each += c.PerPerson
		}
	}
	q.Catering = cents(each * float64(headcount))
	q.CateringService = percent(q.Catering, m.CateringServicePct)
	q.Tax = percent(q.Catering, Data.Hotel.SalesTaxPct)
	equipment := 0.0
	for _, a := range m.AV {
		switch {
		case !slices.Contains(av, a.ID):
		case a.PerHour:
			equipment += float64(a.Price * float64(hours))
		default:
			equipment += a.Price
		}
	}
	q.AV = cents(equipment)
	q.Total = cents(q.Room + q.Catering + q.CateringService + q.Tax + q.AV)
	return q
}
