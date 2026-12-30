package ethics

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/stage"
	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/kit"

	"github.com/voqalize/voqalize/demos/ethics/backend-go/scene"
)

// OnRTVI is what the page says, beside whatever turn is under way: the caller changed
// something by hand, or a move was made or refused.
func (c *call) OnRTVI(ctx context.Context, s *voqalize.Session, msg voqalize.RTVIMessage) error {
	event, ok := events.Parse(ctx, msg)
	if !ok {
		return nil
	}
	switch event := event.(type) {
	case LanguageRequested:
		return c.toggled(ctx, s, event.Language)
	case stage.StageEvent:
		// The Stage's mirror passes over one the scene does not have, and logs its name,
		// which may be anything.
		if !slices.ContainsFunc(scene.Spec.Events, func(e stage.EventSpec) bool { return e.ID == event.Name }) {
			return nil
		}
	case stage.StageResult:
		// Not Detail nor the move, which may quote what the caller said.
		slog.InfoContext(ctx, "ethics: move answered", "outcome", event.Outcome, "moved", event.Moved)
	}
	return c.step(s, func() (err error) {
		var note string
		switch event := event.(type) {
		case stage.StageEvent:
			note, err = c.changed(ctx, s, event)
		case stage.StageResult:
			if result, ok := c.stage.Handle(event).(stage.StageResult); ok {
				note = notLanded(result)
			}
		default:
			c.stage.Handle(event)
		}
		if note != "" {
			c.AppendNote(note)
		}
		return err
	})
}

// changed folds a change of the page into the report, and returns the line the model reads
// of it: "" for a change the agent made. Call it in a step.
func (c *call) changed(ctx context.Context, s *voqalize.Session, event stage.StageEvent) (note string, err error) {
	folded, _ := c.stage.Handle(event).(stage.Folded)
	r := &c.report
	field := func(name string) any { return sent(event.Data, name) }
	switch event.Name {
	case "screen.viewed":
		return "", nil
	case "intake.opened":
		if track, _ := field("track").(string); graph.Tracks.has(track) {
			r.track = Track(track)
		}
	case "intake.step_opened":
		r.step = cmp.Or(text(field("step")), r.step)
	case "intake.changed":
		r.edited(text(field("field")), field("value"), field("values"))
	case "person.changed":
		r.countPeople(field("count"))
	case "evidence.changed":
		names, _ := field("names").([]any)
		r.evidence = nil
		for _, name := range names {
			r.evidence = append(r.evidence, kit.PyStr(name))
		}
		r.answers.set("evidence", list(r.evidence))
	case "contact.changed":
		// Only that they typed or cleared it: the words never leave the page.
		r.contactGiven = !strings.Contains(text(field("label")), "cleared")
		if !r.contactGiven {
			return "[They cleared their contact on the card.]", nil
		}
		return "[They typed their name and contact on the card themselves. Never ask for it or read it back.]", nil
	case "case.submitted":
		ref, pin := text(field("ref")), text(field("pin"))
		r.filed, r.ref = true, ref
		return "[Submitted: the report is filed as " + ref + ". The brain reads the reference " +
			"and PIN to them now; never repeat the PIN.]", c.owe(ctx, s, func() string { return c.submitted(ref, pin) })
	case "case.noted":
		r.filed, r.ref = true, text(field("ref"))
		return "[Filed for the team as " + r.ref + ".]", nil
	}
	if event.By == stage.ByAgent {
		return "", nil
	}
	return folded.Note, nil
}

// edited takes in an answer the caller gave by hand. The page has one value for most
// fields and a list for a multi choice.
func (r *report) edited(id string, value, values any) {
	one := value
	if values != nil {
		value = values
	}
	said, isText := value.(string)
	switch id {
	case "":
		return
	case "category":
		// Known bug, kept as in Python: a new category without issue types leaves those of
		// the old one.
		if values != nil && one != nil {
			r.answers.set("category", one)
			r.answers.set("issue_types", values)
		} else {
			r.answers.set("category", value)
		}
		return
	case "people":
		// People come by person.changed; here is only the choice "no one else".
		if includes(value, []string{"none"}) {
			r.answers.set("people_none", true)
		} else {
			r.answers.drop("people_none")
		}
		return
	case "evidence_note":
		r.evidenceNote = text(value)
		return
	case "when":
		if isText && hasOption(graph.WhenKinds, said) {
			value = &kit.Dict{{"kind", said}}
		} else if isText {
			value = &kit.Dict{{"kind", "date"}, {"start", said}}
		}
	case "where", "store", "hr_unit":
		if isText && isUnit(said) {
			value = &kit.Dict{{"unit_code", said}}
		} else if isText {
			value = &kit.Dict{{"city", said}}
		}
	}
	r.give(id, value)
}

// maxPeople is more than a caller adds on the page. A count beyond it is not one of our
// page's, and a list that long would take the memory of every call on the server.
const maxPeople = 1000

// countPeople makes the list as long as the page's, which tells no more than its length.
func (r *report) countPeople(count any) {
	n, ok := numberOf(count)
	if count != nil && !ok || n < 0 || n > maxPeople {
		return
	}
	people := r.answers.people()
	people = people[:min(int(n), len(people))]
	for len(people) < int(n) {
		people = append(people, &kit.Dict{{"kind", "subject"}, {"role", "added on screen"}})
	}
	if len(people) > 0 {
		r.setPeople(people)
	} else {
		r.answers.set("people", people)
	}
}

// settleExpired gives up on the moves the page never answered. Call it in a step.
func (c *call) settleExpired() {
	for _, result := range c.stage.Expire() {
		if note := notLanded(result); note != "" {
			c.AppendNote(note)
		}
	}
}

// notLanded is what the model is told of a move that did not land, with what the page
// offers instead, and "" of one that did.
func notLanded(result stage.StageResult) string {
	switch result.Outcome {
	case stage.OutcomeApplied, stage.OutcomePartial, stage.OutcomeUndone:
		return ""
	}
	if result.Moved {
		return ""
	}
	var refusals []string
	for _, r := range result.Refused {
		why := r.Why
		if len(r.Options) > 0 {
			why += " (options: " + strings.Join(r.Options, ", ") + ")"
		}
		refusals = append(refusals, why)
	}
	why := strings.Join(refusals, "; ")
	if why != "" {
		why = "; " + why
	}
	detail := ""
	if result.Detail != nil {
		detail = *result.Detail
	}
	return fmt.Sprintf("[Your %s move did not land (%s%s). Never say it did.]", result.Move, cmp.Or(detail, string(result.Outcome)), why)
}

// resolve lets a {show: …} cue through when it names a step of the track or a thing the
// page always knows. The Stage calls it while the model speaks, never in a step.
func (c *call) resolve(move stage.Move, args []string) ([]string, bool) {
	if len(args) == 0 || slices.Contains([]string{"review", "submit", "reference", "pin", "danger", "evidence"}, args[0]) {
		return args, true
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return args, slices.Contains(c.report.steps(), args[0])
}

var inBrackets = regexp.MustCompile(`\s*\(.*?\)`)

// submitted is the end of a report: the reference and the PIN, read slowly, and who gets it.
func (c *call) submitted(ref, pin string) string {
	route, anonymous := "", ""
	if teams := c.report.teamLabels(); len(teams) > 0 {
		for i, team := range teams {
			teams[i] = inBrackets.ReplaceAllString(team, "")
		}
		route = fill(routeLine[c.lang], "teams", c.and(teams))
	}
	if c.report.answers.text("anonymity") == "anonymous" {
		anonymous = anonymousLine[c.lang]
	}
	digits := strings.Map(func(r rune) rune {
		if unicode.IsDigit(r) {
			return r
		}
		return -1
	}, pin)
	return fill(submittedLine[c.lang], "ref", spell(ref), "pin", spellDigits(digits), "route", route, "anon", anonymous)
}

// and is a list as it is said: "a, b and c".
func (c *call) and(items []string) string {
	word := " and "
	if c.lang == "hi" {
		word = " और "
	}
	last := len(items) - 1
	if last < 1 {
		return strings.Join(items, "")
	}
	return strings.Join(items[:last], ", ") + word + items[last]
}

// spell is a reference read slowly: SPK-24051 is "S P K, 2 4 0, 5 1".
func spell(ref string) string {
	var parts []string
	for _, chunk := range kit.Fields(strings.ReplaceAll(ref, "-", " ")) {
		if strings.ContainsFunc(chunk, func(r rune) bool { return !unicode.IsDigit(r) }) {
			parts = append(parts, strings.Join(strings.Split(strings.ToUpper(chunk), ""), " "))
		} else {
			parts = append(parts, spellDigits(chunk))
		}
	}
	return strings.Join(parts, ", ")
}

// spellDigits is digits one by one, in threes: 481290 is "4 8 1, 2 9 0".
func spellDigits(digits string) string {
	var groups []string
	for three := range slices.Chunk(strings.Split(digits, ""), 3) {
		groups = append(groups, strings.Join(three, " "))
	}
	return strings.Join(groups, ", ")
}

// sent is a field of what the page sent, nil when it is not there.
func sent(data map[string]wire.JSON, field string) any {
	raw := data[field]
	if raw == nil {
		return nil
	}
	value, err := kit.ParseJSON(json.RawMessage(raw))
	if err != nil {
		return nil
	}
	return value
}

// in is a field of an object from the page, nil when it is not there or this is no object.
func in(object any, field string) any {
	form, ok := object.(*kit.Dict)
	if !ok {
		return nil
	}
	value, _ := form.Get(field)
	return value
}

// text is a value of the page as text, "" for one that is null, empty or false.
func text(value any) string {
	if !kit.Truthy(value) {
		return ""
	}
	return kit.PyStr(value)
}
