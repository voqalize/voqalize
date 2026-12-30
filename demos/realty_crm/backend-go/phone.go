package realtycrm

import (
	"context"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/voqalize/voqalize-go"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// callsRead is how many calls recent_calls reads out.
const callsRead = 8

func missed(call record) bool {
	return call["direction"] == "missed" || call["direction"] == "rejected"
}

// spoken says whether a direction is one in which people talked.
func spoken(direction string) bool { return direction == "incoming" || direction == "outgoing" }

// noCalls is why there is nothing to say about the phone's calls, "" when there is.
func (m *mirror) noCalls() string {
	if m.callsBarred {
		return "The app cannot read the call log: the agent has not allowed it. " +
			"Ask them to allow Call logs for this app in the phone's settings."
	}
	if len(m.calls) == 0 {
		return "There are no recent calls on the phone."
	}
	return ""
}

// leadOf is the id of the lead whose number a call is from or to, if there is one.
func (m *mirror) leadOf(call record) (id string, ok bool) {
	number := lastTen(call.text("phone"))
	if len([]rune(number)) < 10 {
		return "", false
	}
	for _, id := range m.leads.ids {
		if lastTen(m.leads.byID[id].text("phone")) == number {
			return id, true
		}
	}
	return "", false
}

// callLine is one call as the agent would say it.
func (m *mirror) callLine(call record) string {
	direction := call.text("direction")
	line := when(call) + ", " + direction
	if direction == "" {
		line += "call"
	}
	if spoken(direction) {
		line += ", " + duration(call)
	}
	if id, ok := m.leadOf(call); ok {
		lead := m.leads.byID[id]
		return fmt.Sprintf("%s: %s, lead %s, %s", line, title(Lead, lead), id, summary(Lead, lead))
	}
	number := "a hidden number"
	if digits := mobile(call.text("phone")); digits != "" {
		number = spaced(digits)
	}
	if call.has("name") {
		return fmt.Sprintf("%s: %s, in contacts as %s, not a lead", line, number, call.text("name"))
	}
	return fmt.Sprintf("%s: %s, not in contacts, not a lead", line, number)
}

// pick is the call from or to phone. Without one it is the latest call the agent spoke on,
// or else the latest.
func (m *mirror) pick(phone string) record {
	if phone != "" {
		// A phone without a digit in it is equal to a hidden number's (suspected bug, kept
		// from Python).
		number := lastTen(phone)
		for _, call := range m.calls {
			if lastTen(call.text("phone")) == number {
				return call
			}
		}
		return nil
	}
	for _, call := range m.calls {
		if int(call.number("seconds")) > 0 {
			return call
		}
	}
	if len(m.calls) > 0 {
		return m.calls[0]
	}
	return nil
}

// toLog is the agent having tapped "Log it" on a call.
func (m *mirror) toLog(call record) string {
	// A hidden number that is null and one that is "" are two calls, as in Python.
	same := func(c record) bool {
		return reflect.DeepEqual(c["at"], call["at"]) && reflect.DeepEqual(c["phone"], call["phone"])
	}
	if !slices.ContainsFunc(m.calls, same) {
		m.calls = slices.Insert(m.calls, 0, call)
	}
	who, then := "", "offer to add them as a lead"
	if id, ok := m.leadOf(call); ok {
		who, then = fmt.Sprintf("%s (%s)", title(Lead, m.leads.byID[id]), id), "log it with log_call"
	} else if call.has("name") {
		who = call.text("name")
	} else if call.has("phone") {
		who = spaced(call.text("phone"))
	} else {
		who = "an unknown number"
	}
	return fmt.Sprintf("The agent tapped Log it on their call: %s. Ask how it went with %s if they have not said, then %s.",
		m.callLine(call), who, then)
}

func (b *brain) recentCalls(ctx context.Context, s *voqalize.Session, q CallsQuery) (string, error) {
	if why := b.noCalls(); why != "" {
		return why, nil
	}
	var lines, ids []string
	for _, call := range b.calls {
		if q.MissedOnly && !missed(call) {
			continue
		}
		if lines = append(lines, b.callLine(call)); len(lines) > callsRead {
			lines = lines[:callsRead]
			break
		}
		if id, ok := b.leadOf(call); ok {
			ids = append(ids, id)
		}
	}
	if lines == nil {
		return "No missed calls.", nil
	}
	if q.MissedOnly && ids != nil {
		if _, err := b.show(ctx, s, Lead, "missed calls", unique(ids)); err != nil {
			return "", err
		}
	}
	return strings.Join(lines, "\n"), nil
}

func (b *brain) addCaller(ctx context.Context, s *voqalize.Session, pick CallPick) (string, error) {
	if why := b.noCalls(); why != "" {
		return why, nil
	}
	var phone string
	if pick.Phone != nil {
		phone = *pick.Phone
	}
	call := b.pick(phone)
	if call == nil {
		return fmt.Sprintf("No recent call from %s.", phone), nil
	}
	if id, ok := b.leadOf(call); ok {
		opened, err := b.openRecord(ctx, s, RecordRef{Kind: Lead, ID: id})
		return "That number is already a lead, so it is open instead. " + opened, err
	}
	direction := "call"
	if call.has("direction") {
		direction = call.text("direction")
	}
	fields := LeadFields{Notes: new(fmt.Sprintf("First call %s, %s.", shortDate(call), direction))}
	ask := "Ask for their name."
	if call.has("name") {
		fields.Name, ask = new(call.text("name")), "The name is from the phone's contacts."
	}
	if number := mobile(call.text("phone")); number != "" {
		fields.Phone = &number
	}
	result, err := b.newForm(ctx, s, Lead, b.values(fields))
	return fmt.Sprintf("New lead from the call %s. %s %s", b.callLine(call), ask, result), err
}

func (b *brain) logCall(ctx context.Context, s *voqalize.Session, entry CallNote) (string, error) {
	id := entry.LeadID
	if id == nil && b.form != nil && b.form.kind == Lead && b.form.id != nil && *b.form.id != "" {
		id = b.form.id
	}
	var call record
	if id == nil {
		if call = b.pick(""); call == nil {
			return "Which lead was the call with?", nil
		}
		of, ok := b.leadOf(call)
		if !ok {
			return fmt.Sprintf("The latest call was %s. Offer to add them as a lead with add_caller first.", b.callLine(call)), nil
		}
		id = &of
	}
	lead := b.record(Lead, id)
	if lead == nil {
		return fmt.Sprintf("There is no lead %s.", *id), nil
	}
	if call == nil {
		// A lead without a number gets the latest call, whoever it was with (suspected bug,
		// kept from Python).
		call = b.pick(lead.text("phone"))
	}
	head := today().Format("02 Jan")
	if call != nil {
		direction := "call" // which makes "call call" (suspected bug, kept from Python)
		if call.has("direction") {
			direction = call.text("direction")
		}
		head = fmt.Sprintf("%s, %s call", shortDate(call), direction)
		if spoken(direction) {
			head += ", " + duration(call)
		}
	}
	return b.update(ctx, s, *id, entry.Status, entry.FollowUp, head+": "+entry.Note)
}

func (b *brain) updateLead(ctx context.Context, s *voqalize.Session, change LeadUpdate) (string, error) {
	if b.record(Lead, &change.LeadID) == nil {
		return fmt.Sprintf("There is no lead %s. Search for it first.", change.LeadID), nil
	}
	var line string
	if change.Note != nil && *change.Note != "" {
		line = today().Format("02 Jan") + ": " + *change.Note
	}
	if change.Status == nil && change.FollowUp == nil && line == "" {
		return "Nothing to change.", nil
	}
	return b.update(ctx, s, change.LeadID, change.Status, change.FollowUp, line)
}

// update saves changes on a lead that is there, and a line under its notes unless it is "".
//
// What the agent has typed in the notes of the open form and not saved is overwritten
// (suspected bug, kept from Python).
func (b *brain) update(ctx context.Context, s *voqalize.Session, id string, status *LeadStatus, followUp *string, line string) (string, error) {
	lead := b.leads.byID[id]
	values := record{}
	var said []string
	if status != nil {
		values["status"] = string(*status)
		said = append(said, "status "+say(values["status"]))
	}
	if followUp != nil {
		values["follow_up"] = *followUp
		said = append(said, "follow-up "+*followUp)
	}
	if line != "" {
		values["notes"] = line
		if notes := lead.text("notes"); notes != "" {
			values["notes"] = notes + "\n" + line
		}
		said = append(said, "the note added")
	}
	lead = lead.with(values)
	b.leads.put(id, lead)
	if f := b.form; f != nil && f.kind == Lead && f.id != nil && *f.id == id {
		f.values = f.values.with(values)
	}
	if err := s.Dispatch(UpdateRecord{Kind: Lead, ID: id, Values: values}); err != nil {
		return "", err
	}
	kit.Landed(ctx, "Noted.", "Logged.")
	return fmt.Sprintf("Saved on %s: %s.", title(Lead, lead), strings.Join(said, ", ")), nil
}

// briefing reads at most six leads of a group, and shows them all (suspected bug, kept
// from Python: the model does not hear that there are more).
func (b *brain) briefing(ctx context.Context, s *voqalize.Session, _ struct{}) (string, error) {
	if !b.loaded {
		return notLoaded, nil
	}
	now := isoDate(today())
	var visits, overdue, due []string
	for _, id := range b.leads.ids {
		lead := b.leads.byID[id]
		if lead["status"] == "booked" || lead["status"] == "lost" || !lead.has("follow_up") {
			continue
		}
		switch on := lead.text("follow_up"); {
		case on < now:
			overdue = append(overdue, id)
		case on == now && lead["status"] == "site_visit_scheduled":
			visits = append(visits, id)
		case on == now:
			due = append(due, id)
		}
	}
	slices.SortStableFunc(overdue, func(one, two string) int {
		return strings.Compare(b.leads.byID[one].text("follow_up"), b.leads.byID[two].text("follow_up"))
	})
	var parts, callers, calls []string
	for _, call := range b.calls {
		if at, ok := clock(call); ok && missed(call) && !at.Before(today().AddDate(0, 0, -1)) {
			calls = append(calls, b.callLine(call))
			if id, ok := b.leadOf(call); ok {
				callers = append(callers, id)
			}
		}
	}
	for _, group := range []struct {
		name string
		ids  []string
	}{{"Site visits today", visits}, {"Follow-ups overdue", overdue}, {"Follow-ups due today", due}} {
		if group.ids != nil {
			parts = append(parts, group.name+":\n"+strings.Join(b.rows(Lead, group.ids), "\n"))
		}
	}
	if calls != nil {
		parts = append(parts, "Missed calls since yesterday:\n"+strings.Join(calls, "\n"))
	} else if b.callsBarred {
		parts = append(parts, "Missed calls: unknown, the app may not read the call log.")
	}
	if parts == nil {
		return "Nothing due today: no site visits, no follow-ups, no missed calls.", nil
	}
	if ids := unique(slices.Concat(visits, overdue, due, callers)); ids != nil {
		if _, err := b.show(ctx, s, Lead, "today's plan", ids); err != nil {
			return "", err
		}
	}
	return strings.Join(parts, "\n\n"), nil
}

// clock is when a call was, on a clock in India: the zone, which the app does not send, is
// passed over. See today.
func clock(call record) (at time.Time, ok bool) {
	for _, layout := range []string{"2006-01-02T15:04:05Z07:00", "2006-01-02T15:04:05", "2006-01-02T15:04", time.DateOnly} {
		if at, err := time.Parse(layout, strings.Replace(call.text("at"), " ", "T", 1)); err == nil {
			return time.Date(at.Year(), at.Month(), at.Day(), at.Hour(), at.Minute(), at.Second(), at.Nanosecond(), time.UTC), true
		}
	}
	return time.Time{}, false
}

// when is a call's time as the agent would say it: "today 10:42".
func when(call record) string {
	at, ok := clock(call)
	if !ok {
		return "at an unknown time"
	}
	switch day := isoDate(at); day {
	case isoDate(today()):
		return at.Format("today 15:04")
	case isoDate(today().AddDate(0, 0, -1)):
		return at.Format("yesterday 15:04")
	}
	return at.Format("Mon 02 Jan 15:04")
}

// shortDate is the day of a call, or today when the app does not say.
func shortDate(call record) string {
	at, ok := clock(call)
	if !ok {
		at = today()
	}
	return at.Format("02 Jan")
}

// duration is how long a call was. Half a minute goes to the even number, as in Python.
func duration(call record) string {
	seconds := int(call.number("seconds"))
	if seconds < 60 {
		return fmt.Sprintf("%d sec", seconds)
	}
	return fmt.Sprintf("%.0f min", math.RoundToEven(float64(seconds)/60))
}
