package ethics

import (
	"slices"
	"strings"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// report is the contact as told so far. What to ask, what is missing and how urgent it is
// follow from it and the graph alone: these are the rules of CONTRACT.md, which the page
// has too (frontend/src/intake/rules.ts). data/rules_cases.json holds both to one answer.
type report struct {
	track   Track // "" until it is known what the call is about
	answers answers
	passed  map[string]bool // steps skipped or declined, never asked again
	step    string          // the one in front

	evidence     []string // the names of the files dropped
	evidenceNote string   // what exists and was not shared
	contactGiven bool     // typed on the page, which never says what

	reviewed bool   // the write-up is on screen
	noted    bool   // the note is with the team
	filed    bool   // the page has filed it
	ref      string // under this reference
}

// amountFields are the ones in rupees.
var amountFields = []string{"brib_amount", "fraud_amount", "coi_value"}

// priorities are the levels, the most urgent first.
var priorities = []string{"critical", "high", "medium", "low"}

// steps are those of the track, with the questions of the chosen category in their place.
func (r *report) steps() []string {
	var steps []string
	for _, id := range graph.Tracks.of[string(r.track)].Steps {
		if id != "@category" {
			steps = append(steps, id)
		} else if c := categoryOf(r.answers.text("category")); c != nil {
			steps = append(steps, c.Questions...)
		}
	}
	return slices.DeleteFunc(steps, func(id string) bool { return !r.shows(id) })
}

// shows says that the answers so far call for a field.
func (r *report) shows(id string) bool {
	f := graph.Fields.of[id]
	return r.meets(f.When) && (len(f.Unless.ids) == 0 || !r.meets(f.Unless))
}

// meets says that every field of the table has one of its values.
func (r *report) meets(among table[[]string]) bool {
	for id, values := range among.of {
		answer := r.answers.get(id)
		if id == "track" {
			answer = string(r.track)
		}
		if !includes(answer, values) {
			return false
		}
	}
	return true
}

func (r *report) holds(c condition) bool {
	if c.amount > 0 && !slices.ContainsFunc(amountFields, func(id string) bool { return r.reaches(id, c.amount) }) {
		return false
	}
	return (c.records == 0 || r.reaches("data_count", c.records)) && r.meets(c.among)
}

func (r *report) reaches(id string, least int) bool {
	n, ok := numberOf(r.answers.get(id))
	return ok && n >= float64(least)
}

// answered says that a field needs no more asking. "No one else" answers people, and a
// date needs its kind.
func (r *report) answered(id string) bool {
	switch id {
	case "people":
		return r.answers.has("people") || r.answers.has("people_none")
	case "when":
		if when, ok := r.answers.get("when").(*kit.Dict); ok {
			kind, _ := when.Get("kind")
			return kit.Truthy(kind)
		}
		return r.answers.text("when") != ""
	}
	return isSet(r.answers.get(id))
}

// missing are the required fields without an answer.
func (r *report) missing() []string {
	return slices.DeleteFunc(r.steps(), func(id string) bool { return !graph.Fields.of[id].Required || r.answered(id) })
}

// ready says that the report can be reviewed.
func (r *report) ready() bool { return r.track.isConcern() && len(r.missing()) == 0 }

// next are the questions still to ask, in order.
func (r *report) next() []string {
	var next []string
	ask := func(id string) {
		if !r.answered(id) && !r.passed[id] {
			next = append(next, id)
		}
	}
	for _, id := range r.steps() {
		if id == "review" || id == "noted" { // the end of a track, and no question
			continue
		}
		ask(id)
		if detail := graph.Fields.of[id].Detail; detail != "" && r.answered(id) && r.shows(detail) {
			ask(detail)
		}
	}
	return next
}

// give takes in the answer to a field, also to one that was skipped before.
func (r *report) give(id string, value any) {
	r.answers.set(id, value)
	delete(r.passed, id)
}

// setPeople takes in who is involved, in place of "no one else".
func (r *report) setPeople(people []any) {
	r.answers.set("people", people)
	r.answers.drop("people_none")
}

// priority is how urgent the case is and why: the highest level of the category and of the
// rules that hold. It is "" for a matter that is no concern, or not known yet.
func (r *report) priority() (level string, reasons []string) {
	if !r.track.isConcern() {
		return "", nil
	}
	rank := len(priorities)
	raise := func(to, reason string) {
		switch at := slices.Index(priorities, to); {
		case at < rank:
			rank, level, reasons = at, to, []string{reason}
		case at == rank:
			reasons = append(reasons, reason)
		}
	}
	for _, rule := range graph.PriorityRules {
		if r.holds(rule.If) {
			raise(rule.Priority, rule.Reason)
		}
	}
	// The category's own level is a reason only when no rule reaches it.
	if c := categoryOf(r.answers.text("category")); c != nil && (level == "" || slices.Index(priorities, c.Priority) < rank) {
		raise(c.Priority, c.Short+" concerns are "+c.Priority+" by default")
	}
	return level, reasons
}

// routing are the ids of the teams that get the case.
func (r *report) routing() []string {
	if !r.track.isConcern() {
		return nil
	}
	var teams []string
	add := func(ids []string) {
		for _, id := range ids {
			if !slices.Contains(teams, id) {
				teams = append(teams, id)
			}
		}
	}
	if c := categoryOf(r.answers.text("category")); c != nil {
		add(c.Routing)
	}
	for _, rule := range graph.RoutingRules {
		if r.holds(rule.If) {
			add(rule.Add)
		}
	}
	return teams
}

// teamLabels are the names of the teams that get the case.
func (r *report) teamLabels() []string {
	teams := r.routing()
	for i, id := range teams {
		teams[i] = teamLabel(id)
	}
	return teams
}

// notOpen is why nothing can be filled yet, or "".
func (r *report) notOpen() string {
	if r.track == "" {
		return "No report is open yet: call begin with the track first."
	}
	return ""
}

// refuses is why a field cannot be filled now, or "".
func (r *report) refuses(id string) string {
	if why := r.notOpen(); why != "" {
		return why
	}
	if !graph.Fields.has(id) {
		return "No field " + kit.PyRepr(id) + "."
	}
	steps := r.steps()
	if slices.Contains(steps, id) || id == "reported_outcome" && r.shows(id) {
		return ""
	}
	if isCategoryQuestion(id) && !r.answers.has("category") {
		return id + " is a category question: set the category first."
	}
	return id + " is not a step now. Steps: " + strings.Join(steps, ", ") + "."
}
