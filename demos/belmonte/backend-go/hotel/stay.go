package hotel

// bookingLead is how far ahead of its start something can still be booked.
const bookingLead = 30

// Nights is the length of the reservation.
func (s *Scenario) Nights() int { return s.Arrive.daysUntil(s.Depart) }

// BookableDates are today and every day after it, with the day they leave.
func (s *Scenario) BookableDates() (dates []Date) {
	for d := s.Today; d <= s.Depart; d = d.AddDays(1) {
		dates = append(dates, d)
	}
	return dates
}

// stillAhead says whether there is time to book what starts then.
func (s *Scenario) stillAhead(d Date, t Time) bool {
	return d > s.Today || d == s.Today && t >= s.Now+bookingLead
}

// AssignRoom is the first room that fits: floor is "high", "low" or anything else for no
// preference, and no bed is a king. When none fits, quiet is let go, and then the floor.
func AssignRoom(floor, bed string, quiet bool) *Room {
	if bed == "" {
		bed = "king"
	}
	try := func(floor string, quiet bool) *Room {
		return Find(Data.Checkin.Rooms, func(r *Room) bool {
			return r.Bed == bed && (floor != "high" || r.Floor >= 10) && (floor != "low" || r.Floor <= 6) && (!quiet || r.Quiet)
		})
	}
	for _, r := range []*Room{try(floor, quiet), try(floor, false), try("", false)} {
		if r != nil {
			return r
		}
	}
	return &Data.Checkin.Rooms[0]
}

// EarlyOffered says whether they arrive before the standard check-in. A nil arrival is one
// they have not told.
func EarlyOffered(arrival *Time, now Time) bool {
	return arrival != nil && arrival.At(now) < Data.Checkin.Early.Before
}

// ReadyBy says whether the room is clean when they arrive.
func (r *Room) ReadyBy(arrival, now Time) bool { return r.Ready.At(now) <= arrival.At(now) }

// Total is what an activity costs that many guests.
func (a *Activity) Total(guests int) float64 { return cents(a.Price * float64(guests)) }

// Free are the starts that can still be booked on a day.
func (a *Activity) Free(s *Scenario, d Date) (times []Time) {
	for _, t := range a.Times {
		if s.stillAhead(d, t) {
			times = append(times, t)
		}
	}
	return times
}

// Balance is what is due: every charge that is not in dispute.
func Balance(charges []Charge, disputed map[string]bool) float64 {
	sum := 0.0
	for _, c := range charges {
		if !disputed[c.ID] {
			sum += c.Amount
		}
	}
	return cents(sum)
}
