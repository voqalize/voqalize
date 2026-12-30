package realtycrm

import (
	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/wire"
)

// This file is the contract with the app, which is CONTRACT.md's. The app is written in
// Dart, so no file of it is generated from here: a new name has to go into
// app/lib/crm/voice.dart too. ScreenSynced.Shown has, per kind, the chip and the ids that
// the brain last put on that list, if they still stand.

type GoTo struct {
	Screen List `json:"screen"`
}

func (GoTo) ActionName() string { return "go_to" }

type ShowLeads struct {
	IDs   []string `json:"ids"`
	Label string   `json:"label"`
}

func (ShowLeads) ActionName() string { return "show_leads" }

type ShowProperties struct {
	IDs   []string `json:"ids"`
	Label string   `json:"label"`
}

func (ShowProperties) ActionName() string { return "show_properties" }

type OpenRecord struct {
	Kind Kind   `json:"kind"`
	ID   string `json:"id"`
}

func (OpenRecord) ActionName() string { return "open_record" }

type NewRecord struct {
	Kind   Kind           `json:"kind"`
	Values map[string]any `json:"values"`
}

func (NewRecord) ActionName() string { return "new_record" }

type SetFields struct {
	Kind   Kind           `json:"kind"`
	Values map[string]any `json:"values"`
}

func (SetFields) ActionName() string { return "set_fields" }

type SaveForm struct {
	Kind Kind `json:"kind"`
}

func (SaveForm) ActionName() string { return "save_form" }

// Hang up once Priya's goodbye has played.
type EndCall struct{}

func (EndCall) ActionName() string { return "end_call" }

// Change a saved record and save it, without opening its form.
type UpdateRecord struct {
	Kind   Kind           `json:"kind"`
	ID     string         `json:"id"`
	Values map[string]any `json:"values"`
}

func (UpdateRecord) ActionName() string { return "update_record" }

// events are what the app tells the brain.
var events = must(voqalize.NewAppEvents(RecordsLoaded{}, ScreenShown{}, ScreenSynced{}, ListSearched{},
	FieldEdited{}, RecordSaved{}, SaveRefused{}, RecordUpdated{}, CallsLoaded{}, CallToLog{}))

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

type RecordsLoaded struct {
	Leads      []record `json:"leads"`
	Properties []record `json:"properties"`
}

type ScreenShown struct {
	Screen   Screen  `json:"screen"`
	RecordID *string `json:"record_id" default:"null"`
}

// What the app shows as the call connects, or reconnects: the screen, the
// open form's values as they stand, and each list's filter. Nobody did
// anything, so the model is not told; the mirror just starts from it.
type ScreenSynced struct {
	Screen   Screen             `json:"screen"`
	RecordID *string            `json:"record_id" default:"null"`
	Values   *record            `json:"values" default:"null"`
	Dirty    bool               `json:"dirty" default:"false"`
	Shown    map[string]*record `json:"shown" default_factory:"{}"`
}

type ListSearched struct {
	Kind Kind   `json:"kind"`
	Text string `json:"text"`
}

type FieldEdited struct {
	Kind  Kind      `json:"kind"`
	Field string    `json:"field"`
	Value wire.JSON `json:"value" default:"null"`
}

type RecordSaved struct {
	Kind   Kind   `json:"kind"`
	Record record `json:"record"`
}

type SaveRefused struct {
	Kind    Kind     `json:"kind"`
	Missing []string `json:"missing"`
}

// The app's answer to `update_record`: the record as it now stands.
type RecordUpdated struct {
	Kind   Kind   `json:"kind"`
	Record record `json:"record"`
}

// The phone's latest calls, newest first, as the call connects. Each call is
// `phone`, `name` (from the phone's contacts, or null), `direction`
// (incoming, outgoing, missed or rejected), `at` (local ISO time) and
// `seconds`. `allowed` is false when the agent has not let the app read
// the call log.
type CallsLoaded struct {
	Calls   []record `json:"calls" default_factory:"[]"`
	Allowed bool     `json:"allowed" default:"true"`
}

// The agent tapped "Log it" on a call that just ended.
type CallToLog struct {
	Call record `json:"call"`
}
