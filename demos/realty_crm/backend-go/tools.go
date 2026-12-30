package realtycrm

import (
	"context"
	"fmt"
	"log/slog"
	"regexp"
	"strings"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/voice"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// tools are what the model may call. A tool's description and its arguments are part of
// the prompt.
//
// The ones that find something out are NeedsResultNow: the model talks about what they
// return. The others do what the agent said, and the model says its line with the call.
//
// None refuses because the agent touched the screen since the model last read it, though
// the mirror counts that: the prompt asks the model to read again, and save takes what is
// on screen, whoever typed it.
func (b *brain) tools() []voice.Tool {
	return []voice.Tool{
		voice.NeedsResultNow(voice.NewTool("read_screen", `What the agent's screen shows now: the list and its top rows, or the open
form's fields and what it still needs to save.`, step(b, b.readScreen))),
		voice.NeedsResultNow(voice.NewTool("find_leads", `Search the leads and show the matches on the agent's screen. Every field
given must hold. Returns the top matches to answer from.`, step(b, b.findLeads))),
		voice.NeedsResultNow(voice.NewTool("find_properties", `Search the properties and show the matches on the agent's screen. Every
field given must hold. Returns the top matches to answer from.`, step(b, b.findProperties))),
		voice.NeedsResultNow(voice.NewTool("match_properties", `Show the available properties that fit a lead's requirement: deal, type,
BHK, city, possession and budget, with the lead's localities first.`, step(b, b.matchProperties))),
		voice.NewTool("open_record", `Open one lead or property on the agent's screen, in its form.`, step(b, b.openRecord)),
		voice.NewTool("new_lead", `Open a blank lead capture form, filled with what the agent has said so far.`, step(b, b.newLead)),
		voice.NewTool("fill_lead", `Set fields on the open lead form. Opens a new lead if no lead form is open.`, step(b, b.fillLead)),
		voice.NewTool("new_property", `Open a blank property capture form, filled with what the agent has said so far.`, step(b, b.newProperty)),
		voice.NewTool("fill_property", `Set fields on the open property form. Opens a new property if none is open.`, step(b, b.fillProperty)),
		voice.NeedsResultNow(voice.NewTool("save", `Save the open form. Says what is missing instead, if it cannot save.`, step(b, b.save))),
		voice.NewTool("go_to", `Show the whole leads or properties list. Drops unsaved form changes.`, step(b, b.goTo)),
		voice.NeedsResultNow(voice.NewTool("recent_calls", `The agent's latest phone calls, newest first, each with the lead it belongs
to. Missed calls from leads also show on screen.`, step(b, b.recentCalls))),
		voice.NewTool("add_caller", `Start a new lead from a phone call: the person the agent just spoke to, or
the number they name, with the name from the phone's contacts. If the number
is already a lead, opens that lead instead.`, step(b, b.addCaller)),
		voice.NewTool("log_call", `Log how a phone call went on its lead: adds a dated line to the notes, sets
the status and next follow-up if given, and saves.`, step(b, b.logCall)),
		voice.NeedsResultNow(voice.NewTool("briefing", `The agent's day: site visits today, follow-ups overdue and due today, and
missed calls from leads. Shows those leads on screen, in that order.`, step(b, b.briefing))),
		voice.NewTool("update_lead", `Change a lead's status or follow-up date, or add a note, and save, without
leaving the screen the agent is on. For going through the day's plan.`, step(b, b.updateLead)),
		voice.NewTool("end_call", `Hang up, only when the agent says goodbye or asks to end the call. Say your
goodbye in the same reply.`, b.endCall),
	}
}

// step makes a tool one step: b.mu is held from its first look at the mirror to its last
// word to the app. A turn the agent talked over can still be in a tool when the next one
// calls another, and the app must end up with what the mirror says it has. So a tool
// only reads memory and dispatches, and logs nothing.
func step[A any](b *brain, run func(context.Context, *voqalize.Session, A) (string, error)) func(context.Context, *voqalize.Session, A) (string, error) {
	return func(ctx context.Context, s *voqalize.Session, args A) (string, error) {
		b.mu.Lock()
		defer b.mu.Unlock()
		return run(ctx, s, args)
	}
}

func (b *brain) readScreen(context.Context, *voqalize.Session, struct{}) (string, error) {
	b.state.Read()
	return kit.ScreenProse(b.where(), "sales agent"), nil
}

const notLoaded = "The app has not sent its records yet. Say you are still loading and try again."

func (b *brain) findLeads(ctx context.Context, s *voqalize.Session, q LeadSearch) (string, error) {
	if !b.loaded {
		return notLoaded, nil
	}
	query := asRecord(q)
	return b.found(ctx, s, Lead, chip(query, "leads"), findLeads(b.leads, query))
}

func (b *brain) findProperties(ctx context.Context, s *voqalize.Session, q PropertySearch) (string, error) {
	if !b.loaded {
		return notLoaded, nil
	}
	query := asRecord(q)
	return b.found(ctx, s, Property, chip(query, "properties"), findProperties(b.properties, query))
}

func (b *brain) matchProperties(ctx context.Context, s *voqalize.Session, ref LeadRef) (string, error) {
	if !b.loaded {
		return notLoaded, nil
	}
	id := ref.LeadID
	lead := b.record(Lead, id)
	if f := b.form; f != nil && f.kind == Lead && (id == nil || f.id != nil && *id == *f.id) {
		// The form as it is, saved or not: what the agent just said counts.
		id, lead = f.id, f.values
	}
	if lead == nil {
		return "Which lead? Find it first, or open it.", nil
	}
	who := "this lead"
	if lead.has("name") {
		who = lead.text("name")
	} else if id != nil && *id != "" {
		who = *id
	}
	return b.found(ctx, s, Property, "matches for "+who, matchesFor(lead, b.properties))
}

// found shows what a search found, and tells the model the top of it.
func (b *brain) found(ctx context.Context, s *voqalize.Session, kind Kind, label string, ids []string) (string, error) {
	dropped, err := b.show(ctx, s, kind, label, ids)
	if err != nil {
		return "", err
	}
	if len(ids) == 0 {
		// "propertys" is Python's (suspected bug).
		return fmt.Sprintf("No %ss match %s. The list on screen is empty.", kind, label) + dropped, nil
	}
	result := fmt.Sprintf("On screen now, %s: %d found.\n%s", label, len(ids), strings.Join(b.rows(kind, ids), "\n"))
	if more := len(ids) - rowsRead; more > 0 {
		result += fmt.Sprintf("\n…and %d more on screen.", more)
	}
	return result + dropped, nil
}

// show puts ids on screen, under a chip that says label.
func (b *brain) show(ctx context.Context, s *voqalize.Session, kind Kind, label string, ids []string) (dropped string, err error) {
	dropped = b.dropForm()
	b.shown[kind] = &filter{label, ids}
	b.screen = Screen(plural(kind))
	if kind == Lead {
		err = s.Dispatch(ShowLeads{IDs: ids, Label: label})
	} else {
		err = s.Dispatch(ShowProperties{IDs: ids, Label: label})
	}
	kit.Landed(ctx, "Here they are.", "These are on your screen.")
	return dropped, err
}

// dropForm closes the open form, and says so if that lost something.
func (b *brain) dropForm() (dropped string) {
	if b.form != nil && b.form.dirty {
		dropped = " The open form's unsaved changes were dropped."
	}
	b.form = nil
	return dropped
}

func (b *brain) openRecord(ctx context.Context, s *voqalize.Session, ref RecordRef) (string, error) {
	r := b.record(ref.Kind, &ref.ID)
	if r == nil {
		return fmt.Sprintf("There is no %s %s. Search for it first.", ref.Kind, ref.ID), nil
	}
	dropped := b.dropForm()
	b.screen = Screen(ref.Kind)
	b.form = &form{kind: ref.Kind, id: &ref.ID, values: record{}.with(r)}
	if err := s.Dispatch(OpenRecord{Kind: ref.Kind, ID: ref.ID}); err != nil {
		return "", err
	}
	kit.Landed(ctx, "It's open.", "Here it is.")
	return fmt.Sprintf("%s is open: %s, %s.%s", ref.ID, title(ref.Kind, r), summary(ref.Kind, r), dropped), nil
}

func (b *brain) newLead(ctx context.Context, s *voqalize.Session, fields LeadFields) (string, error) {
	return b.newForm(ctx, s, Lead, b.values(fields))
}

func (b *brain) newProperty(ctx context.Context, s *voqalize.Session, fields PropertyFields) (string, error) {
	return b.newForm(ctx, s, Property, b.values(fields))
}

func (b *brain) fillLead(ctx context.Context, s *voqalize.Session, fields LeadFields) (string, error) {
	return b.fill(ctx, s, Lead, b.values(fields), fields.Clear)
}

func (b *brain) fillProperty(ctx context.Context, s *voqalize.Session, fields PropertyFields) (string, error) {
	return b.fill(ctx, s, Property, b.values(fields), fields.Clear)
}

// values is what the model set of a form: phone numbers down to their ten digits, and each
// place as the records spell it.
func (b *brain) values(fields any) record {
	values := asRecord(fields)
	delete(values, "clear")
	for _, field := range []string{"phone", "owner_phone"} {
		if phone, ok := values[field].(string); ok {
			values[field] = mobile(phone)
		}
	}
	known := localities(b.leads, b.properties)
	if place, ok := values["locality"].(string); ok {
		values["locality"] = spell(place, known)
	}
	if said, ok := values["localities"].(string); ok {
		places := split(said)
		for i, place := range places {
			places[i] = spell(place, known)
		}
		values["localities"] = strings.Join(places, ", ")
	}
	return values
}

// newForm opens a blank form with values in it.
func (b *brain) newForm(ctx context.Context, s *voqalize.Session, kind Kind, values record) (string, error) {
	dropped := b.dropForm()
	b.screen = Screen(kind)
	// The app opens a new form with a status, which it is not told.
	status := "new"
	if kind == Property {
		status = "available"
	}
	b.form = &form{kind: kind, values: record{"status": status}.with(values), dirty: len(values) > 0}
	if err := s.Dispatch(NewRecord{Kind: kind, Values: values}); err != nil {
		return "", err
	}
	kit.Landed(ctx, "I've started it.", "It's on your screen.")
	return b.form.filled() + dropped, nil
}

// fill sets fields of the open form, and empties those in clear.
func (b *brain) fill(ctx context.Context, s *voqalize.Session, kind Kind, values record, clear []string) (string, error) {
	if b.form == nil || b.form.kind != kind {
		return b.newForm(ctx, s, kind, values)
	}
	for _, field := range clear {
		values[field] = nil
	}
	if len(values) == 0 {
		return "Nothing to set.", nil
	}
	for field, v := range values {
		if v == nil {
			delete(b.form.values, field)
		} else {
			b.form.values[field] = v
		}
	}
	b.form.dirty = true
	if err := s.Dispatch(SetFields{Kind: kind, Values: values}); err != nil {
		return "", err
	}
	kit.Landed(ctx, "Done.", "Updated.")
	return b.form.filled(), nil
}

// filled is what the model is told of a form it filled in.
func (f *form) filled() string {
	need := "It can be saved."
	if missing := problems(f.kind, f.values); missing != nil {
		need = "To save it still needs " + strings.Join(missing, ", ") + "."
	}
	return fmt.Sprintf("The %s form is filled in as said. %s", f.kind, need)
}

func (b *brain) save(ctx context.Context, s *voqalize.Session, _ struct{}) (string, error) {
	if b.form == nil {
		return "No form is open.", nil
	}
	if missing := problems(b.form.kind, b.form.values); missing != nil {
		return "Not saved. It still needs " + strings.Join(missing, ", ") + ".", nil
	}
	b.form.dirty = false
	if err := s.Dispatch(SaveForm{Kind: b.form.kind}); err != nil {
		return "", err
	}
	kit.Landed(ctx, "Saved.", "That's saved.")
	return "Saving. The app will confirm with the record's id.", nil
}

func (b *brain) goTo(ctx context.Context, s *voqalize.Session, place Place) (string, error) {
	dropped := b.dropForm()
	b.screen = Screen(place.Screen)
	kind := Property
	if place.Screen == Leads {
		kind = Lead
	}
	b.shown[kind] = nil
	if err := s.Dispatch(GoTo(place)); err != nil {
		return "", err
	}
	kit.Landed(ctx, "Here you go.")
	return fmt.Sprintf("The %s list is on screen.%s", place.Screen, dropped), nil
}

// goodbye is what the agent says when they want the call over. The words that Python
// bounds with \b, which knows every alphabet, have here a character on either side that is
// no letter or digit.
//
// It takes "That's it for Rahul, open Sneha" for a goodbye, and not "I’m done" with a
// curly apostrophe (suspected bugs, kept from Python).
var goodbye = regexp.MustCompile(`(?i)(?:^|[^\pL\pN_])(?:` +
	`bye|goodbye|good night|see you|talk (?:to you )?later|gotta go|got to go|have to go|` +
	`need to go|i'?m done|that'?s all|that'?s it|end (?:the |this )?call|hang up|disconnect|` +
	`alvida|call (?:kaat|band) (?:do|karo)` +
	`)(?:$|[^\pL\pN_])|बाय|अलविदा|बस इतना ही|कॉल (?:काट|बंद) (?:दो|करो)`)

// endCall is refused unless the agent's last words are a goodbye: a model left to judge
// alone has hung up in the middle of a call.
func (b *brain) endCall(ctx context.Context, s *voqalize.Session, _ struct{}) (string, error) {
	b.mu.Lock()
	said := b.lastSaid
	b.mu.Unlock()
	if !goodbye.MatchString(said) {
		slog.WarnContext(ctx, "realty_crm: end_call refused, no goodbye", "chars", len(said))
		return "Not ended: the agent did not say goodbye or ask to end. Keep helping.", nil
	}
	if err := s.Dispatch(EndCall{}); err != nil {
		return "", err
	}
	kit.Landed(ctx, "Bye for now.")
	return "Ending the call after your goodbye.", nil
}

// chip is what the app shows over a filtered list, in the agent's words.
func chip(query record, list string) string {
	bits := []string{}
	add := func(field, before string, said func(any) string) {
		if v, ok := query[field]; ok {
			bits = append(bits, before+said(v))
		}
	}
	either := func(is any, one, other string) func(any) string {
		return func(v any) string {
			if v == is {
				return one
			}
			return other
		}
	}
	add("status", "", say)
	add("bhk", "", say)
	add("furnishing", "", say)
	add("property_type", "", say)
	add("deal", "to ", either("buy", "buy", "rent"))
	add("listing", "for ", either("sale", "sale", "rent"))
	add("city", "in ", say)
	add("source", "from ", say)
	add("max_amount", "up to ", rupees)
	add("min_amount", "from ", rupees)
	if query.has("amenities") {
		add("amenities", "with ", say)
	}
	add("follow_up_by", "follow-up by ", kit.PyStr)
	add("text", "", func(v any) string { return "“" + kit.PyStr(v) + "”" })
	if len(bits) == 0 {
		return "all " + list
	}
	return list + " " + strings.Join(bits, " ")
}
