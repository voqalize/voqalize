package ethics

import (
	"slices"
	"testing"

	"github.com/voqalize/voqalize/go/brainkit/kit"

	"github.com/voqalize/voqalize/demos/ethics/backend-go/scene"
)

// A language added to persona.json needs its row in every table, or a call in it has
// silent turns.
func TestEveryLanguageIsWritten(t *testing.T) {
	tables := map[string]line{
		"openingLine": openingLine, "resumedLine": resumedLine, "dangerLine": dangerLine,
		"serviceLine": serviceLine, "hrLine": hrLine, "reviewLine": reviewLine,
		"allDoneLine": allDoneLine, "notReadyLine": notReadyLine, "submittedLine": submittedLine,
		"routeLine": routeLine, "anonymousLine": anonymousLine, "toggledLine": toggledLine,
		"askAnything": askAnything,
	}
	for spot, lines := range nudges {
		tables["the nudge about "+string(spot)] = lines
	}
	for _, l := range persona.Languages {
		if persona.Voices[l.Code] == "" {
			t.Errorf("%s has no voice", l.Label)
		}
		for name, lines := range tables {
			if lines[l.Code] == "" {
				t.Errorf("%s has no %s", name, l.Label)
			}
		}
		for kind, lines := range landedLines {
			if len(lines[l.Code]) == 0 {
				t.Errorf("the line of %s has no %s", kind, l.Label)
			}
		}
	}
}

// The questions are in the graph in English and in lines.go in Hindi: one added to the
// graph would be asked as "could you tell me more" in Hindi.
func TestEveryQuestionIsInHindi(t *testing.T) {
	inferred := []string{"service_kind", "hr_kind", "review", "noted"} // never asked
	for _, id := range graph.Fields.ids {
		if hindiAsk[id] == "" && !slices.Contains(inferred, id) {
			t.Errorf("%s has no Hindi", id)
		}
	}
	for id := range hindiAsk {
		if !graph.Fields.has(id) {
			t.Errorf("%s is not in the graph", id)
		}
	}
}

// The sets the model may choose from are written out in Go and are the files' own.
func TestSetsAreTheFiles(t *testing.T) {
	same := func(what string, set []any, file []string) {
		var got []string
		for _, v := range set {
			switch v := v.(type) {
			case string:
				got = append(got, v)
			case Track:
				got = append(got, string(v))
			}
		}
		slices.Sort(got)
		file = slices.Sorted(slices.Values(file))
		if !slices.Equal(got, file) {
			t.Errorf("%s: %v, want %v", what, got, file)
		}
	}
	ids := func(options []option) (ids []string) {
		for _, o := range options {
			ids = append(ids, o.ID)
		}
		return ids
	}
	var categories []string
	for _, c := range graph.Categories {
		categories = append(categories, c.ID)
	}
	same("tracks", Track("").JSONSchemaEnum(), graph.Tracks.ids)
	same("categories", scene.CategoryCategory("").JSONSchemaEnum(), categories)
	same("anonymity", scene.AnonymityMode("").JSONSchemaEnum(), ids(graph.Anonymity))
	same("when", scene.WhenKind("").JSONSchemaEnum(), ids(graph.WhenKinds))
	for _, c := range graph.Categories {
		if !slices.Contains(priorities, c.Priority) {
			t.Errorf("%s has the priority %q", c.ID, c.Priority)
		}
	}
	for _, r := range graph.PriorityRules {
		if !slices.Contains(priorities, r.Priority) {
			t.Errorf("%q gives the priority %q", r.Reason, r.Priority)
		}
	}
}

// No rule of today's graph asks for a place or a date, but one that is added must read
// them as Python does.
func TestARuleMayAskForAPlaceOrADate(t *testing.T) {
	place := &kit.Dict{{"unit_code", "FAC-PNY"}, {"city", "Bengaluru"}}
	date := &kit.Dict{{"kind", "ongoing"}}
	if !includes(place, []string{"x", "FAC-PNY"}) || !includes(date, []string{"ongoing"}) || includes(place, []string{"Bengaluru"}) {
		t.Error("a place is read by its code, and a date by its kind")
	}
}
