package belmonte

import (
	"context"
	"fmt"
	"strings"

	"github.com/voqalize/voqalize-go/stage"

	"github.com/voqalize/voqalize/go/brainkit/kit"

	"github.com/voqalize/voqalize/demos/belmonte/backend-go/hotel"
	"github.com/voqalize/voqalize/demos/belmonte/backend-go/scene"
	"github.com/voqalize/voqalize/demos/belmonte/backend-go/spoken"
)

func (c *call) showVisitors(context.Context, struct{}) (string, error) {
	if err := c.send(scene.Go, arg("page", "visitors")); err != nil {
		return "", err
	}
	rows := hotel.Names(hotel.Data.Visitors.Pending, func(v hotel.Visitor) string {
		row := fmt.Sprintf("%s: %s, waiting %d minutes at the %s", v.Name, v.Purpose, v.WaitingMin, kit.Lower(v.Where))
		if status := c.stay.visitors[v.ID]; status != pending {
			row += " (already " + status + ")"
		}
		return row
	})
	return "Visitors: " + strings.Join(rows, "; ") + ". " + hotel.Data.Visitors.Rule, nil
}

// VisitorOpen is what open_visitor takes.
type VisitorOpen struct {
	Visitor string  `json:"visitor" jsonschema:"The visitor's name as said."`
	Meet    *string `json:"meet" default:"null" jsonschema:"room (send them up) or lobby (wait in the lobby), only if the guest said."`
}

func (c *call) openVisitor(ctx context.Context, r VisitorOpen) (string, error) {
	v := visitorOf(r.Visitor)
	if v == nil {
		waiting := list(c.stay.waiting(), "and")
		if waiting == "" {
			waiting = "nobody"
		}
		return c.missed(ctx, fmt.Sprintf("no visitor '%s'.", r.Visitor),
			fmt.Sprintf("I don't see that name at the desk. Waiting now: %s.", waiting))
	}
	if status := c.stay.visitors[v.ID]; status != pending {
		already := fmt.Sprintf("%s was already %s.", v.Name, status)
		return c.missed(ctx, already, already)
	}
	args, meeting := stage.ToolArgs{arg("visitor_id", v.ID)}, "where to meet not chosen yet"
	if said := kit.Lower(orEmpty(r.Meet)); said != "" {
		meet := "room"
		if anyIn(said, "lobby", "wait") {
			meet = "lobby"
		}
		args, meeting = append(args, arg("meet", meet)), "meeting in the "+meet
	}
	if err := c.send(scene.VisitorOpen, args...); err != nil {
		return "", err
	}
	c.lead(ctx, fmt.Sprintf("Here's %s's request. Press Approve or Decline.", v.Name), "approve", "decline")
	return fmt.Sprintf("%s's request is open, %s. The guest presses Approve or Decline.", v.Name, meeting), nil
}

// VisitorExpect is what expect_visitor takes.
type VisitorExpect struct {
	Name     string  `json:"name"`
	FromTime string  `json:"from_time" jsonschema:"Start of the arrival window, as said."`
	ToTime   string  `json:"to_time" jsonschema:"End of the arrival window, as said."`
	Meet     *string `json:"meet" default:"null" jsonschema:"room or lobby, only if the guest said."`
	Note     *string `json:"note" default:"null"`
}

func (c *call) expectVisitor(ctx context.Context, r VisitorExpect) (string, error) {
	name := kit.Strip(r.Name)
	from, ok := spoken.Time(r.FromTime)
	to, ok2 := spoken.Time(r.ToTime)
	switch {
	case name == "" || !ok || !ok2:
		return c.missed(ctx, "needs a name and an arrival window.", "Who are you expecting, and between what times?")
	case from >= to:
		return c.missed(ctx, "the window ends before it starts.", "When does the window end?")
	case to > hotel.Data.Visitors.Until:
		return c.missed(ctx, "visitors only until 10:00 PM.", "Visitors are welcome until 10 PM. Shall I make the window end by then?")
	}
	args := stage.ToolArgs{arg("name", name), arg("arrive_from", from.String()), arg("arrive_to", to.String())}
	if said := kit.Lower(orEmpty(r.Meet)); said != "" {
		meet := "room"
		if strings.Contains(said, "lobby") {
			meet = "lobby"
		}
		args = append(args, arg("meet", meet))
	}
	if note := orEmpty(r.Note); note != "" {
		args = append(args, arg("note", note))
	}
	if err := c.send(scene.Expect, args...); err != nil {
		return "", err
	}
	c.lead(ctx, "It's filled in. Press Add visitor to put them on the list.", "add visitor")
	return fmt.Sprintf("%s, %s to %s, is filled in. The guest presses Add visitor.", r.Name, from.Clock(), to.Clock()), nil
}

// DeskRequest is what front_desk_request takes.
type DeskRequest struct {
	Kind    string   `json:"kind" jsonschema:"housekeeping, maintenance, wakeup, valet, transport or lost_found."`
	Items   []string `json:"items" default_factory:"[]" jsonschema:"Housekeeping: towels, pillows, toiletries, robes, crib, turndown, clean, dnd."`
	Issue   *string  `json:"issue" default:"null" jsonschema:"Maintenance: ac, tv, plumbing, lights, door, other."`
	Option  *string  `json:"option" default:"null" jsonschema:"Transport: house car, airport sedan, taxi."`
	Date    *string  `json:"date" default:"null" jsonschema:"Wake-up call: the day as said."`
	Time    *string  `json:"time" default:"null" jsonschema:"The time as said."`
	Details *string  `json:"details" default:"null" jsonschema:"What is wrong, where to, or what was lost and where."`
	Send    bool     `json:"send" default:"false" jsonschema:"True only after the guest said yes to sending it."`
}

func (c *call) frontDeskRequest(ctx context.Context, r DeskRequest) (string, error) {
	kind := requestOf(r.Kind)
	if kind == "" {
		return c.missed(ctx, fmt.Sprintf("no request kind '%s'.", r.Kind),
			"I can arrange housekeeping, maintenance, a wake-up call, your car, a ride or lost and found. Which would you like?")
	}
	form := c.stay.fillRequest(kind, r)
	args := append(stage.ToolArgs{arg("kind", kind)}, form.args...)
	if details := orEmpty(r.Details); details != "" {
		args = append(args, arg("details", details))
	}
	send := r.Send && form.missing == "" && form.fee == 0
	if err := c.send(scene.Fill, append(args, arg("send", send))...); err != nil {
		return "", err
	}
	switch {
	case send:
		kit.Landed(ctx, "Sent. Anything else I can do?")
		return kit.Strip("Sent to the front desk. " + sentNote(kind)), nil
	case form.missing != "":
		kit.Landed(ctx, "It's open on screen. Tell me the rest and I'll fill it in.")
		return fmt.Sprintf("The request is open; still needed: %s.", form.missing), nil
	case form.fee != 0:
		c.lead(ctx, fmt.Sprintf("It's filled in: %s, fixed fare. Press Send to book it.", hotel.Money(form.fee)), "send")
		return fmt.Sprintf("Filled in. It costs %s, so the guest presses Send.", hotel.Money(form.fee)), nil
	}
	c.lead(ctx, "It's filled in. Shall I send it?", "send", "?")
	return "Filled in and ready. Ask if they want it sent, then call again with send=true.", nil
}

// form is a request as it can be filled in from what the guest said.
type form struct {
	args    stage.ToolArgs
	missing string // what they have yet to say, or ""
	fee     float64
}

func (st *stay) fillRequest(kind string, r DeskRequest) (f form) {
	fill := func(name string, value stage.ArgValue) { f.args = append(f.args, arg(name, value)) }
	desk, now := &hotel.Data.Requests, st.scenario.Now
	switch kind {
	case housekeeping:
		items := []string{} // the app wants a list
		for _, i := range desk.Housekeeping.Items {
			if anySaid(r.Items, i.ID, lastWord(i.Label)) {
				items = append(items, i.ID)
			}
		}
		if len(items) == 0 {
			f.missing = "what they need"
		}
		fill("items", items)
	case maintenance:
		issue := hotel.Find(desk.Maintenance.Issues, func(i *hotel.Labelled) bool {
			return anyIn(fold(orEmpty(r.Issue)), i.ID, firstWord(i.Label))
		})
		if issue == nil {
			f.missing = "what is wrong"
			break
		}
		fill("issue", issue.ID)
	case wakeUp:
		at, ok := spoken.Time(orEmpty(r.Time))
		if !ok {
			f.missing = "the day and time"
			break
		}
		var day hotel.Date
		if said := orEmpty(r.Date); said != "" {
			day, _ = spoken.Date(said, st.scenario.Today)
		}
		if day == "" { // the next time that it is that late
			day = st.scenario.Today
			if at <= now {
				day = day.AddDays(1)
			}
		}
		fill("date", string(day))
		fill("time", at.String())
	case valet:
		at, ok := spoken.TimeFrom(orEmpty(r.Time), now)
		if !ok {
			f.missing = "when they need the car"
			break
		}
		fill("time", at.String())
	case transport:
		said := orEmpty(r.Option)
		if said == "" {
			said = orEmpty(r.Details)
		}
		option := rides.find(fold(said))
		if option != "" {
			fill("option", option)
			f.fee = hotel.Find(desk.Transport.Options, func(o *hotel.Ride) bool { return o.ID == option }).Price
		}
		at, ok := spoken.TimeFrom(orEmpty(r.Time), now)
		if ok {
			fill("time", at.String())
		}
		if option == "" || !ok {
			f.missing = "which ride and when"
		}
	case lostFound:
		if kit.Strip(orEmpty(r.Details)) == "" {
			f.missing = "what they lost and where"
		}
	}
	return f
}

var rides = clues{
	{"airport", []string{"airport"}},
	{"taxi", []string{"taxi", "cab"}},
	{"house-car", []string{"house", "shuttle", "car"}},
}

// sentNote is what the model may tell them of a request that is sent, or "".
func sentNote(kind string) string {
	desk := &hotel.Data.Requests
	switch kind {
	case housekeeping:
		return "Expect " + desk.Housekeeping.ETA + "."
	case maintenance:
		return "Expect " + desk.Maintenance.ETA + "."
	case wakeUp:
		return desk.Wakeup.Note
	case valet:
		return desk.Valet.Rate
	}
	return ""
}
