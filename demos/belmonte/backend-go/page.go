package belmonte

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/stage"

	"github.com/voqalize/voqalize/go/brainkit/kit"

	"github.com/voqalize/voqalize/demos/belmonte/backend-go/hotel"
)

// events is all the app may send. The brain has no actions beside its moves.
var events = func() *voqalize.AppEvents {
	set, err := voqalize.NewAppEvents(stage.StageResult{}, stage.StageHello{}, stage.StageProgress{}, stage.StageEvent{})
	if err != nil {
		panic(err)
	}
	return set
}()

// OnRTVI is what the app says, beside whatever turn is under way: the guest did something
// by hand, or a move was made or refused.
func (c *call) OnRTVI(ctx context.Context, s *voqalize.Session, msg voqalize.RTVIMessage) error {
	event, ok := events.Parse(ctx, msg)
	if !ok {
		return nil
	}
	// For the log, once they are known to be ours: a name or a call_ref that the app made up
	// may be anything, and so may a result's detail and its refusals.
	var pressed string
	var made stage.StageResult
	err := c.step(s, func() error {
		switch event := event.(type) {
		case stage.StageEvent:
			// The Stage need not hear of it: what it could keep of the app is in the stay.
			did := c.appDid(event.Name, event.By != stage.ByAgent, eventFields(event.Data))
			if did.note != "" {
				pressed = event.Name
				c.AppendNote("[" + did.note + "]")
			}
			if did.say != "" {
				return c.owe(ctx, s, did.say)
			}
		case stage.StageResult:
			if result, ok := c.stage.Handle(event).(stage.StageResult); ok {
				made = result
				c.settle(result)
			}
		default:
			c.stage.Handle(event)
		}
		return nil
	})
	if pressed != "" {
		slog.InfoContext(ctx, "belmonte: the guest did something in the app", "event", pressed)
	}
	if made.CallRef != "" {
		slog.InfoContext(ctx, "belmonte: move answered", "call_ref", made.CallRef, "move", made.Move, "outcome", made.Outcome, "moved", made.Moved)
	}
	return err
}

// did is what comes of a change that the app reports: note is for the model, and say for
// the guest at the next quiet moment. Each may be "".
type did struct{ note, say string }

// appDid takes a change in the app into the stay. The concierge's own moves come back too,
// not byGuest, and the stay has them. The presses that only the guest can make get an
// answer in the brain's own words. Call it in a step.
func (c *call) appDid(event string, byGuest bool, data fields) did {
	st := c.stay
	label := data.text("label")
	switch event {
	case "stay.page":
		st.page = cmp.Or(data.text("page"), st.page)
		return did{}
	case "stay.scenario":
		c.stay = newStay(data.text("scenario"))
		c.stay.page = st.page
		c.SetSystemInstruction(systemInstruction(c.stay.scenario))
		return did{note: fmt.Sprintf("The demo was switched to '%s': the stay starts over from that scenario. %s", c.stay.scenario.Label, c.stay)}

	case "checkin.id_verified":
		st.checkin.idVerified = true
		d := did{note: "The guest scanned their ID and it is verified. Next: arrival time and room preferences."}
		if st.checkin.arrival == nil {
			d.say = "Thank you, your ID is verified. What time will you get here, and any room preferences, like a higher floor, a quiet room, or one king versus two queens?"
		}
		return d
	case "checkin.done":
		return st.checkedInTo(data.text("room"))
	case "order.placed":
		return st.orderPlaced(hotel.Outlet(cmp.Or(data.text("outlet"), string(hotel.Dining))), label, data)
	case "spa.booked", "activity.booked":
		category, _, _ := strings.Cut(event, ".")
		if total := data.number("total"); total != 0 {
			st.charge(cmp.Or(data.text("id"), event), category, label, total)
		}
		return did{
			note: fmt.Sprintf("The guest pressed Book: %s. It is booked.", label),
			say:  fmt.Sprintf("Lovely, you're booked: %s. Anything else I can set up for you?", label),
		}
	case "meeting.booked":
		return did{
			note: fmt.Sprintf("The guest pressed Request booking: %s. The events team confirms within two hours.", label),
			say:  "Your booking request is with our events team; they'll confirm within two hours. Anything else for the meeting?",
		}
	case "visitor.decided":
		return st.visitorDecided(data.text("id"), data.text("value"), label)
	case "visitor.added":
		return did{
			note: fmt.Sprintf("The guest pressed Add visitor: %s.", label),
			say:  "They're on the list; the front desk will be expecting them.",
		}
	case "late.requested":
		st.late = timeOf(data.text("value"))
		if fee := data.number("total"); fee != 0 {
			st.charge("late", "fee", "Late check-out, "+label, fee)
		}
		return did{
			note: fmt.Sprintf("The guest pressed Request late check-out: %s.", label),
			say:  fmt.Sprintf("Requested: late check-out until %s. The front desk confirms in about 15 minutes.", label),
		}
	case "checkout.done":
		st.checkedOut = true
		return did{
			note: fmt.Sprintf("The guest pressed Check out now: %s. They are checked out.", label),
			say:  fmt.Sprintf("You're all checked out, %s. Your receipt is on its way to your email. Safe travels, and we'd love to welcome you back.", hotel.Data.Guest.FirstName),
		}
	case "folio.disputed":
		st.disputes[data.text("id")] = true
		if byGuest {
			return did{
				note: fmt.Sprintf("The guest sent a question about the charge %s to the front desk.", label),
				say:  "Thank you, I've passed that to the front desk; it's held off your balance while they review it, within 24 hours.",
			}
		}
	case "request.sent":
		if byGuest {
			return did{
				note: fmt.Sprintf("The guest sent a request: %s.", label),
				say:  fmt.Sprintf("Sent: %s. Anything else?", label),
			}
		}
	}
	if byGuest {
		return did{note: st.byHand(event, label, data)}
	}
	return did{}
}

// byHand takes in a step that a move could have made as well, and is what the model reads
// of it: "" for one it has no use for.
func (st *stay) byHand(event, label string, data fields) (note string) {
	switch event {
	case "checkin.confirmed":
		st.checkin.confirmed = true
	case "checkin.prefs":
		st.prefer(data.text("field"), data.text("value"))
	case "checkin.early":
		st.checkin.early = new(data.text("value") == "yes")
	case "cart.changed":
		st.cartChanged(label, data)
	case "late.picked", "spa.picked", "activity.picked", "meeting.picked":
	default:
		return ""
	}
	if label == "" {
		return fmt.Sprintf("The guest did %s on screen themselves", event)
	}
	_, what, _ := strings.Cut(event, ".")
	return fmt.Sprintf("The guest %s on screen themselves: %s", what, label)
}

func (st *stay) charge(id, category, label string, amount float64) {
	st.charges = append(st.charges, hotel.Charge{ID: id, Category: category, Label: label, Amount: amount})
}

func (st *stay) checkedInTo(room string) did {
	st.checkedIn, st.room = true, cmp.Or(room, st.room)
	if early := st.checkin.early; early != nil && *early {
		st.charge("early", "fee", "Early check-in", hotel.Data.Checkin.Early.Fee)
	}
	floor := ""
	if r := hotel.Find(hotel.Data.Checkin.Rooms, func(r *hotel.Room) bool { return r.Number == st.room }); r != nil {
		floor = fmt.Sprintf(", on floor %d", r.Floor)
	}
	return did{
		note: fmt.Sprintf("The guest pressed Complete check-in: checked in, room %s. Their digital key is on screen.", st.roomNumber()),
		say: fmt.Sprintf("You're all checked in, %s. Room %s%s, and your digital key is on screen. Can I arrange anything before you head up, maybe lunch or a spa time?",
			hotel.Data.Guest.FirstName, st.roomNumber(), floor),
	}
}

func (st *stay) orderPlaced(outlet hotel.Outlet, label string, data fields) did {
	delete(st.carts, outlet)
	what := "Drinks delivery"
	if outlet == hotel.Dining {
		what = "In-room dining"
	}
	total := data.number("total")
	st.charge(cmp.Or(data.text("id"), string(outlet)), string(outlet), what, total)
	return did{
		note: fmt.Sprintf("The guest pressed Place order: %s. It is ordered.", label),
		say: fmt.Sprintf("Thank you, your order is in: %s on your room bill, arriving in about %s. Anything else I can get you?",
			hotel.Money(total), data.text("time")),
	}
}

func (st *stay) visitorDecided(id, value, label string) did {
	st.visitors[id] = value
	who := "your visitor"
	if v := hotel.Find(hotel.Data.Visitors.Pending, func(v *hotel.Visitor) bool { return v.ID == id }); v != nil {
		who = v.Name
	}
	switch {
	case value != "approved":
		return did{
			note: fmt.Sprintf("The guest pressed Decline for %s.", label),
			say:  fmt.Sprintf("Done, the front desk will let %s know.", who),
		}
	case strings.Contains(label, "room"):
		who += " is on the way up to your room"
	default:
		who += " will wait for you in the lobby"
	}
	return did{note: fmt.Sprintf("The guest pressed Approve for %s.", label), say: "Done, " + who + "."}
}

func (st *stay) prefer(field, value string) {
	c := &st.checkin
	if value == "null" { // the app's way to say that one was taken back
		value = ""
	}
	switch field {
	case "quiet":
		c.quiet = kit.Lower(value) == "true"
	case "floor":
		c.floor = value
	case "bed":
		c.bed = value
	case "arrival":
		c.arrival = timeOf(value)
		if !c.earlyOffered(st.scenario.Now) {
			c.early = nil
		}
	}
}

func (st *stay) cartChanged(label string, data fields) {
	outlet := hotel.Outlet(cmp.Or(data.text("outlet"), string(hotel.Dining)))
	item := hotel.MenuOf(outlet).Item(data.text("id"))
	if item == nil {
		return
	}
	qty, lines := int(data.number("qty")), st.carts[outlet]
	if strings.HasPrefix(label, "added") {
		st.carts[outlet] = append(lines, hotel.Line{Item: item, Qty: max(qty, 1), Choices: data.texts("choices")})
		return
	}
	i := lineOf(lines, item)
	switch {
	case i < 0:
	case qty == 0:
		st.carts[outlet] = slices.Delete(lines, i, i+1)
	default:
		lines[i].Qty = qty
	}
}

// lineOf is the first line with an item, or -1.
func lineOf(lines []hotel.Line, item *hotel.Item) int {
	return slices.IndexFunc(lines, func(l hotel.Line) bool { return l.Item == item })
}

// settleExpired gives up on the moves that the app never answered. Call it in a step.
func (c *call) settleExpired() {
	for _, result := range c.stage.Expire() {
		c.settle(result)
	}
}

// settle tells the model of a move that did not land, with what the app offers instead.
// Call it in a step.
//
// Known bug, kept as in Python: the stay is not put back, so an item that the app refused
// stays in the order that the model reads.
func (c *call) settle(result stage.StageResult) {
	switch result.Outcome {
	case stage.OutcomeApplied, stage.OutcomePartial, stage.OutcomeUndone:
		return
	}
	if result.Moved {
		return
	}
	why := string(result.Outcome)
	if result.Detail != nil && *result.Detail != "" {
		why = *result.Detail
	}
	for _, r := range result.Refused {
		if r.Why == "interrupted" {
			return
		}
		why += "; " + r.Arg + ": " + r.Why
		if n := len(r.Options); n > 0 {
			why += " (options: " + strings.Join(r.Options[:min(n, 8)], ", ") + ")"
		}
	}
	c.AppendNote(fmt.Sprintf("[Your %s move did not happen on screen (%s). Never say it did.]", result.Move, why))
}
