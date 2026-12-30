package ethics

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"

	ethicsdata "github.com/voqalize/voqalize/demos/ethics"
)

// The intake graph: every question, the track and category it belongs to, and the rules.
// The page reads the same files, and nothing in them is repeated in Go but the closed sets
// a tool declares, which data_test.go holds to them. The types name only what the brain
// reads.

// Track is the kind of matter a contact is: an id of tracks in data/intake.json.
type Track string

const (
	Ethics  Track = "ethics"
	Danger  Track = "danger"
	Service Track = "service"
	HR      Track = "hr"
)

// JSONSchemaEnum lists the tracks, for the model.
func (Track) JSONSchemaEnum() []any { return []any{Ethics, Danger, Service, HR} }

// isConcern says that the track ends in a report to review. The others end in a note.
func (t Track) isConcern() bool { return t == Ethics || t == Danger }

// field is one step of the workspace, which is also one answer.
type field struct {
	Step         string // what kind of answer: text, choice, multi, amount, place…
	Ask          string // the question in English
	Required     bool
	Options      []option
	OptionsFrom  string          `json:"options_from"` // or a list of the graph that has them
	When, Unless table[[]string] // shown only when, and never when, these answers were given
	Detail       string          `json:"detail_field"` // a field asked right after this one
}

type option struct{ ID, Label, Detail string }

type category struct {
	ID, Label, Short, Agent string
	IssueTypes              []string `json:"issue_types"`
	Questions               []string
	Routing                 []string
	Priority                string `json:"default_priority"`
}

// graph is data/intake.json.
var graph = load[struct {
	Stages []struct{ Label, Agent string }
	Tracks table[struct {
		Label, Agent string
		Steps        []string
	}]
	ReporterTypes []option `json:"reporter_types"`
	Anonymity     []option
	Teams         map[string]struct{ Label string }
	Categories    []category
	IssueTypes    map[string]string `json:"issue_types"`
	Fields        table[field]
	WhenKinds     []option `json:"when_kinds"`
	PriorityRules []struct {
		If               condition
		Priority, Reason string
	} `json:"priority_rules"`
	RoutingRules []struct {
		If  condition
		Add []string
	} `json:"routing_rules"`
}](ethicsdata.Intake)

// unit is a place of the company, or of one that works for it.
type unit struct{ Code, Kind, Name, City string }

func (u unit) String() string { return u.Code + " " + u.Name + ", " + u.City }

// company is data/company.json.
var company = load[struct {
	Company struct {
		Name      string
		LegalName string `json:"legal_name"`
	}
	Units []unit
}](ethicsdata.Company)

// optionsOf are a choice's options.
func optionsOf(id string) []option {
	f := graph.Fields.of[id]
	switch f.OptionsFrom {
	case "reporter_types":
		return graph.ReporterTypes
	case "anonymity":
		return graph.Anonymity
	}
	return f.Options
}

func hasOption(options []option, id string) bool {
	return slices.ContainsFunc(options, func(o option) bool { return o.ID == id })
}

// categoryOf is the category with an id, or nil.
func categoryOf(id string) *category {
	i := slices.IndexFunc(graph.Categories, func(c category) bool { return c.ID == id })
	if i < 0 {
		return nil
	}
	return &graph.Categories[i]
}

// isCategoryQuestion says that a field belongs to one of the categories.
func isCategoryQuestion(id string) bool {
	return slices.ContainsFunc(graph.Categories, func(c category) bool { return slices.Contains(c.Questions, id) })
}

func teamLabel(id string) string {
	if team, ok := graph.Teams[id]; ok {
		return team.Label
	}
	return id
}

// condition is when a rule of the graph holds: each listed field has one of its values,
// and the amounts are reached.
type condition struct {
	among   table[[]string]
	amount  int // the largest amount of the report is at least so many rupees
	records int // at least so many people's data is involved
}

func (c *condition) UnmarshalJSON(raw []byte) error {
	var all table[json.RawMessage]
	if err := json.Unmarshal(raw, &all); err != nil {
		return err
	}
	c.among.of = map[string][]string{}
	for _, id := range all.ids {
		var err error
		switch id {
		case "amount_at_least":
			err = json.Unmarshal(all.of[id], &c.amount)
		case "data_count_at_least":
			err = json.Unmarshal(all.of[id], &c.records)
		default:
			var values []string
			err = json.Unmarshal(all.of[id], &values)
			c.among.ids, c.among.of[id] = append(c.among.ids, id), values
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// table is an object of the files whose order counts, which a Go map would lose.
type table[T any] struct {
	ids []string
	of  map[string]T
}

func (t *table[T]) UnmarshalJSON(raw []byte) error {
	if err := json.Unmarshal(raw, &t.of); err != nil {
		return err
	}
	in := json.NewDecoder(bytes.NewReader(raw))
	if _, err := in.Token(); err != nil { // the opening brace
		return err
	}
	for in.More() {
		id, err := in.Token()
		if err != nil {
			return err
		}
		t.ids = append(t.ids, id.(string))
		var skipped json.RawMessage
		if err := in.Decode(&skipped); err != nil {
			return err
		}
	}
	return nil
}

// IDs and Of are the table for the prompt's template, which sees exported names only.
func (t table[T]) IDs() []string  { return t.ids }
func (t table[T]) Of(id string) T { return t.of[id] }

func (t table[T]) has(id string) bool {
	_, ok := t.of[id]
	return ok
}

// load reads one of the files. A file that does not fit stops the process at its start.
func load[T any](file []byte) (out T) {
	if err := json.Unmarshal(file, &out); err != nil {
		panic(fmt.Sprintf("ethics: a data file: %v", err))
	}
	return out
}
