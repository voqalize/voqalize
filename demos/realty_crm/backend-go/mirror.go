package realtycrm

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/voqalize/voqalize-go"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// mirror is the app as the brain knows it: its records, its screen and the phone's calls.
// The app owns them, and says what changed. A tool answers from here, because it cannot
// wait for the phone.
//
// Its methods run under brain.mu.
type mirror struct {
	leads, properties book
	loaded            bool // the app has sent its records, or the first part of them

	screen Screen
	form   *form // nil when a list is on screen
	shown  map[Kind]*filter
	state  *kit.ScreenState

	calls       []record // the phone's latest calls, newest first
	callsBarred bool     // the agent does not let the app read the call log
}

// form is the capture form on screen.
type form struct {
	kind   Kind
	id     *string // of the record it edits; nil for a new one, until it is saved
	values record  // what each field holds now
	dirty  bool    // changed since the last save, by either side
}

// filter is what a list on screen is narrowed down to: a chip, and the ids it left.
type filter struct {
	label string
	ids   []string
}

func newMirror() mirror {
	return mirror{screen: LeadList, shown: map[Kind]*filter{}, state: kit.NewScreenState("read_screen", "sales agent")}
}

func (m *mirror) records(kind Kind) *book {
	if kind == Lead {
		return &m.leads
	}
	return &m.properties
}

// record is one record, by an id that may be missing. It is nil when there is none.
func (m *mirror) record(kind Kind, id *string) record {
	if id == nil {
		return nil
	}
	return m.records(kind).byID[*id]
}

// apply folds one message of the app into the mirror. The note is what the model has to
// know of it, "" for nothing: it says what the agent did, and the model reads the screen
// for what it looks like now.
func (m *mirror) apply(event voqalize.AppEvent) (note string, err error) {
	switch event := event.(type) {
	case RecordsLoaded:
		// Many records come in parts, and each part adds to what is there.
		if err := m.leads.add(event.Leads...); err != nil {
			return "", err
		}
		if err := m.properties.add(event.Properties...); err != nil {
			return "", err
		}
		m.loaded = true
	case ScreenSynced:
		m.sync(event)
	case ScreenShown:
		return m.moved(event), nil
	case ListSearched:
		return m.searched(event.Kind, event.Text), nil
	case FieldEdited:
		return m.edited(event)
	case RecordSaved:
		if err := m.records(event.Kind).add(event.Record); err != nil {
			return "", err
		}
		id := kit.PyStr(event.Record["id"])
		// Also when another form of this kind was opened meanwhile, which is then lost
		// (suspected bug, kept from Python).
		if m.form != nil && m.form.kind == event.Kind {
			m.form = &form{kind: event.Kind, id: &id, values: maps.Clone(event.Record)}
		}
		return fmt.Sprintf("The %s %s was saved as %s.", event.Kind, title(event.Kind, event.Record), id), nil
	case SaveRefused:
		if m.form != nil && m.form.kind == event.Kind {
			m.form.dirty = true
		}
		return fmt.Sprintf("The %s did not save. It still needs: %s.", event.Kind, strings.Join(event.Missing, ", ")), nil
	case RecordUpdated:
		return "", m.records(event.Kind).add(event.Record)
	case CallsLoaded:
		m.calls, m.callsBarred = event.Calls, !event.Allowed
	case CallToLog:
		return m.toLog(event.Call), nil
	}
	return "", nil
}

// sync starts the mirror from what the app shows.
func (m *mirror) sync(event ScreenSynced) {
	m.screen, m.form = event.Screen, nil
	if kind, ok := event.Screen.form(); ok {
		values := m.record(kind, event.RecordID)
		if event.Values != nil {
			values = *event.Values
		}
		m.form = &form{kind: kind, id: event.RecordID, values: record{}.with(values), dirty: event.Dirty}
	}
	for _, kind := range []Kind{Lead, Property} {
		m.shown[kind] = nil
		shown := event.Shown[string(kind)]
		if shown == nil {
			continue
		}
		if ids, ok := (*shown)["ids"].([]any); ok {
			f := &filter{label: shown.text("label")}
			for _, id := range ids {
				f.ids = append(f.ids, kit.PyStr(id))
			}
			m.shown[kind] = f
		}
	}
}

// form is the kind of record a screen is the form of, if it is one.
func (s Screen) form() (kind Kind, ok bool) {
	return Kind(s), s == LeadForm || s == PropertyForm
}

// moved is the agent on another screen.
func (m *mirror) moved(event ScreenShown) string {
	sameForm := m.form != nil && (m.form.id == event.RecordID ||
		m.form.id != nil && event.RecordID != nil && *m.form.id == *event.RecordID)
	// Without an id this also passes over a blank form opened while another of its kind is
	// on screen (suspected bug, kept from Python).
	if event.Screen == m.screen && (event.RecordID == nil || sameForm) {
		return ""
	}
	m.screen, m.form = event.Screen, nil
	kind, ok := event.Screen.form()
	if !ok {
		return m.state.Moved(fmt.Sprintf("went to the %s list", event.Screen))
	}
	r := m.record(kind, event.RecordID)
	m.form = &form{kind: kind, id: event.RecordID, values: record{}.with(r)}
	if r == nil {
		// Also for an id the brain does not know (suspected bug, kept from Python).
		return m.state.Moved(fmt.Sprintf("started a new %s", kind))
	}
	return m.state.Moved(fmt.Sprintf("opened a %s", kind))
}

// searched is the agent typing in the search box of a list, or clearing it.
func (m *mirror) searched(kind Kind, text string) string {
	if text == "" {
		m.shown[kind] = nil
		return m.state.Moved(fmt.Sprintf("cleared the filter on %s", plural(kind)))
	}
	// The app finds these rows itself, by the same rules.
	find := findLeads
	if kind == Property {
		find = findProperties
	}
	m.shown[kind] = &filter{"“" + text + "”", find(*m.records(kind), record{"text": text})}
	return m.state.Moved(fmt.Sprintf("searched the %s list by hand", plural(kind)))
}

// edited is the agent changing a field of the open form.
func (m *mirror) edited(event FieldEdited) (note string, err error) {
	if m.form == nil || m.form.kind != event.Kind {
		return "", nil
	}
	v, err := kit.ParseJSON(event.Value)
	if err != nil {
		return "", errors.New("realty_crm: a field's value is not JSON")
	}
	m.form.set(event.Field, v)
	return m.state.Moved(fmt.Sprintf("changed %s on the %s form", say(event.Field), event.Kind)), nil
}

// set puts a value in a field, or empties it.
func (f *form) set(field string, v any) {
	if blank(v) {
		delete(f.values, field)
	} else {
		f.values[field] = v
	}
	f.dirty = true
}

// plural is the list of a kind of record.
func plural(kind Kind) List {
	if kind == Lead {
		return Leads
	}
	return Properties
}

// rowsRead is how many rows of a list the model reads. The list on screen has them all.
const rowsRead = 6

// rows are the first ids of a list, as the model reads them.
func (m *mirror) rows(kind Kind, ids []string) []string {
	rows := []string{}
	for _, id := range ids[:min(len(ids), rowsRead)] {
		if r, ok := m.records(kind).byID[id]; ok {
			rows = append(rows, fmt.Sprintf("%s: %s, %s", id, title(kind, r), summary(kind, r)))
		}
	}
	return rows
}

// where is the screen, for the model to read.
func (m *mirror) where() kit.Dict {
	if m.form != nil {
		return m.form.where()
	}
	kind := Property
	if m.screen == LeadList {
		kind = Lead
	}
	ids, label := m.records(kind).ids, "none, the whole list"
	if shown := m.shown[kind]; shown != nil {
		label = shown.label
		// A search that found nothing reads as the whole list (suspected bug, kept from
		// Python).
		if len(shown.ids) > 0 {
			ids = shown.ids
		}
	}
	var top any = "none"
	if rows := m.rows(kind, ids); len(rows) > 0 {
		top = rows
	}
	return kit.Dict{{"screen", string(m.screen) + " list"}, {"filter", label}, {"top rows", top}}
}

func (f *form) where() kit.Dict {
	id, unsaved := "new, not saved yet", "no"
	if f.id != nil && *f.id != "" {
		id = *f.id
	}
	if f.dirty {
		unsaved = "yes"
	}
	names := leadFields
	if f.kind == Property {
		names = propertyFields
	}
	var filled kit.Dict
	for _, name := range names {
		v := f.values[name]
		if blank(v) {
			continue
		}
		said := say(v)
		if slices.Contains([]string{"budget_min", "budget_max", "price", "rent", "deposit"}, name) {
			said = rupees(int(number(v)))
		}
		filled.Set(say(name), said)
	}
	var fields any = "all empty"
	if len(filled) > 0 {
		fields = filled
	}
	missing := "nothing"
	if m := problems(f.kind, f.values); m != nil {
		missing = strings.Join(m, ", ")
	}
	return kit.Dict{{"screen", string(f.kind) + " form"}, {"record", id}, {"unsaved changes", unsaved},
		{"fields", fields}, {"still needed to save", missing}}
}
