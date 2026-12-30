package ethics

import (
	"maps"
	"slices"
	"strings"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// note is the [Report] note, which the model reads in front of what the caller says: what
// is filled, and what to ask next. With it the model fills and asks in one response.
func (c *call) note() string {
	r := &c.report
	language := " [Language: " + persona.languageName(c.lang) + "]"
	if r.track == "" {
		return "[Report: not opened yet. Listen, then triage: service, hr, ethics or danger.]" + language
	}
	parts := []string{"track " + string(r.track) + " (" + graph.Tracks.of[string(r.track)].Label + ")", "filled: " + r.filled()}
	switch {
	case r.filed:
		parts = append(parts, "FILED as "+r.ref+"; nothing more to fill")
	case r.noted:
		parts = append(parts, "noted and filed for the team; close politely")
	default:
		parts = append(parts, r.toDo()...)
	}
	if len(r.passed) > 0 {
		parts = append(parts, "skipped: "+strings.Join(slices.Sorted(maps.Keys(r.passed)), ", "))
	}
	note := "[Report: " + strings.Join(parts, ". ") + ".]"
	switch mode := r.answers.text("anonymity"); mode {
	case "anonymous":
		note += " [They chose to stay anonymous: never ask for or repeat their name or contact.]"
	case "named", "confidential":
		typed := "not typed their contact yet"
		if r.contactGiven {
			typed = "typed their contact"
		}
		note += " [Anonymity " + mode + ": they type their own name and contact; they have " + typed + ".]"
	}
	return note + language
}

// toDo is what is left before the end of the track.
func (r *report) toDo() (parts []string) {
	next := r.next()
	if len(next) > 0 {
		var asks []string
		for _, id := range next[:min(3, len(next))] {
			asks = append(asks, id+" ("+graph.Fields.of[id].Ask+")")
		}
		parts = append(parts, "next to ask, in order: "+strings.Join(asks, "; "))
	}
	if r.track.isConcern() {
		missing := r.missing()
		switch {
		case len(missing) > 0:
			parts = append(parts, "still required before review: "+strings.Join(missing, ", "))
		case len(next) > 0:
			parts = append(parts, "ready for review once the optional questions are asked")
		case !r.reviewed:
			parts = append(parts, "everything is answered: call review now, in this response")
		default:
			parts = append(parts, "ready for review")
		}
		if level, reasons := r.priority(); level != "" {
			parts = append(parts, "priority "+level+" ("+strings.Join(reasons, "; ")+"), routing "+strings.Join(r.teamLabels(), ", "))
		}
	}
	if r.reviewed {
		parts = append(parts, "the review is on screen; they press Submit")
	}
	return parts
}

// filled is every answer so far.
func (r *report) filled() string {
	var out []string
	for _, a := range r.answers.given {
		if isSet(a.Value) && a.Key != "people_none" {
			out = append(out, kit.PyStr(a.Key)+" "+short(a.Value))
		}
	}
	if r.answers.has("people_none") {
		out = append(out, "people: no one else")
	}
	if len(r.evidence) > 0 {
		out = append(out, "evidence files "+strings.Join(r.evidence, ", "))
	}
	if r.evidenceNote != "" {
		out = append(out, "evidence described "+short(r.evidenceNote))
	}
	if out == nil {
		return "nothing yet"
	}
	return strings.Join(out, "; ")
}

// question is what to ask for a step, in the call's language.
func (c *call) question(id string) string {
	ask := hindiAsk[id]
	if c.lang != "hi" {
		// In brackets the graph has a note for the agent, and no question.
		if ask = graph.Fields.of[id].Ask; strings.HasPrefix(ask, "(") {
			ask = ""
		}
	}
	if ask == "" {
		return askAnything[c.lang]
	}
	return ask
}

// nextQuestion is the next one, the offer to write the report up when none is left, or "".
func (c *call) nextQuestion() string {
	r := &c.report
	next := r.next()
	if !r.track.isConcern() && !r.noted {
		// What the matter is, is inferred and not asked.
		next = slices.DeleteFunc(next, func(id string) bool { return id == "service_kind" || id == "hr_kind" })
	}
	switch {
	case len(next) > 0:
		return c.question(next[0])
	case r.ready() && !r.reviewed:
		return allDoneLine[c.lang]
	}
	return ""
}
