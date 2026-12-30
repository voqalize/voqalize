package sugar

// This file is the contract with the page: `voqalize types` reads it and writes
// frontend/src/actions.gen.ts. The generator copies a doc comment on an action, an event
// or a field into that file, so what is only for Go readers stands apart from the
// declaration, as here.
//
// Every action is also the arguments of the tool that sends it. A default says what the
// page is sent when the model leaves the field out; every field is always sent.

// MealType is which meal of the day.
type MealType string

const (
	Breakfast MealType = "breakfast"
	Lunch     MealType = "lunch"
	Snack     MealType = "snack"
	Dinner    MealType = "dinner"
	OtherMeal MealType = "other"
)

// JSONSchemaEnum lists the meals, for the model.
func (MealType) JSONSchemaEnum() []any { return []any{Breakfast, Lunch, Snack, Dinner, OtherMeal} }

// DoseStatus is what became of a dose.
type DoseStatus string

const (
	Taken   DoseStatus = "taken"
	Missed  DoseStatus = "missed"
	Skipped DoseStatus = "skipped"
)

// JSONSchemaEnum lists the statuses, for the model.
func (DoseStatus) JSONSchemaEnum() []any { return []any{Taken, Missed, Skipped} }

// Section is a part of the patient's "Today" screen. frontend/src/pages.tsx has the same.
type Section string

const (
	Glucose  Section = "glucose"
	Meals    Section = "meals"
	Activity Section = "activity"
	Meds     Section = "meds"
	Plan     Section = "plan"
	Summary  Section = "summary"
)

// JSONSchemaEnum lists the sections, for the model.
func (Section) JSONSchemaEnum() []any {
	return []any{Glucose, Meals, Activity, Meds, Plan, Summary}
}

type MealItem struct {
	// Food item in clean English, e.g. 'Roti' or 'Dal (katori)'.
	Name string `json:"name" jsonschema:"Food item in clean English, e.g. 'Roti' or 'Dal (katori)'."`
	// Quantity in the patient's units, e.g. '2', '1 katori', '1 bowl'.
	Quantity string `json:"quantity" jsonschema:"Quantity in the patient's units, e.g. '2', '1 katori', '1 bowl'."`
	// Your calorie estimate for that quantity, rounded to a friendly number.
	Calories int `json:"calories" jsonschema:"Your calorie estimate for that quantity, rounded to a friendly number."`
}

type LogMeal struct {
	// Which meal of the day this is.
	MealType MealType `json:"meal_type" jsonschema:"Which meal of the day this is."`
	// When they ate, as shown on screen, e.g. '1:30 PM' or 'around 2 PM'.
	TimeLabel string `json:"time_label" jsonschema:"When they ate, as shown on screen, e.g. '1:30 PM' or 'around 2 PM'."`
	// The foods with quantities and your calorie estimates.
	Items []MealItem `json:"items" limits:"min_length=1" jsonschema:"The foods with quantities and your calorie estimates."`
	// Optional one-line note, e.g. 'ate out — office canteen'.
	Note string `json:"note" default:"" jsonschema:"Optional one-line note, e.g. 'ate out — office canteen'."`
	// Summed here rather than asked of the model, so the number on screen is
	// always the sum of the items shown under it — and, being computed, it is
	// absent from the schema Gemini is given and present in the payload the
	// browser renders. That is the whole reason this is one class and not two.
	TotalCalories int `json:"total_calories" jsonschema:"-"`
}

func (LogMeal) ActionName() string { return "log_meal" }

type LogActivity struct {
	// Activity in English, e.g. 'Walk', 'Yoga', 'Desk stretches'.
	Kind string `json:"kind" jsonschema:"Activity in English, e.g. 'Walk', 'Yoga', 'Desk stretches'."`
	// Duration in minutes.
	DurationMin int `json:"duration_min" jsonschema:"Duration in minutes."`
	// When, e.g. '7:00 AM' or 'now'.
	TimeLabel string `json:"time_label" jsonschema:"When, e.g. '7:00 AM' or 'now'."`
	// Optional one-line note.
	Note string `json:"note" default:"" jsonschema:"Optional one-line note."`
}

func (LogActivity) ActionName() string { return "log_activity" }

type MarkMedication struct {
	// Medication name from the care plan, e.g. 'Metformin 500mg'.
	Name string `json:"name" jsonschema:"Medication name from the care plan, e.g. 'Metformin 500mg'."`
	// What the patient reported.
	Status DoseStatus `json:"status" jsonschema:"What the patient reported."`
	// When they took it, if they said, e.g. 'after breakfast'.
	TimeLabel string `json:"time_label" default:"" jsonschema:"When they took it, if they said, e.g. 'after breakfast'."`
}

func (MarkMedication) ActionName() string { return "mark_medication" }

type ShowGlucose struct {
	// Event time to zoom/highlight, e.g. '2:15 PM'. Omit for the whole day.
	FocusTimeLabel string `json:"focus_time_label" default:"" jsonschema:"Event time to zoom/highlight, e.g. '2:15 PM'. Omit for the whole day."`
	// Optional short on-screen label for the highlight, e.g. 'Rise after lunch'.
	Note string `json:"note" default:"" jsonschema:"Optional short on-screen label for the highlight, e.g. 'Rise after lunch'."`
}

func (ShowGlucose) ActionName() string { return "show_glucose" }

type PlayVideo struct {
	// Library video id from the PATIENT CONTEXT.
	VideoID string `json:"video_id" jsonschema:"Library video id from the PATIENT CONTEXT."`
	// Second to start from. Omit to start at the beginning.
	StartSec int `json:"start_sec" default:"0" jsonschema:"Second to start from. Omit to start at the beginning."`
}

func (PlayVideo) ActionName() string { return "play_video" }

type PauseVideo struct{}

func (PauseVideo) ActionName() string { return "pause_video" }

type ResumeVideo struct{}

func (ResumeVideo) ActionName() string { return "resume_video" }

type SetCommitment struct {
	// The commitment, short and specific, e.g. 'Fifteen-minute walk after dinner'.
	Text string `json:"text" jsonschema:"The commitment, short and specific, e.g. 'Fifteen-minute walk after dinner'."`
	// When they'll do it, e.g. 'tomorrow evening'.
	When string `json:"when" default:"" jsonschema:"When they'll do it, e.g. 'tomorrow evening'."`
}

func (SetCommitment) ActionName() string { return "set_commitment" }

type FlagForCareTeam struct {
	// Short topic in English, e.g. 'Metformin dose question'.
	Topic string `json:"topic" jsonschema:"Short topic in English, e.g. 'Metformin dose question'."`
	// One or two lines of what the patient asked or reported, in English.
	Detail string `json:"detail" jsonschema:"One or two lines of what the patient asked or reported, in English."`
}

func (FlagForCareTeam) ActionName() string { return "flag_for_care_team" }

type ShowSensorRenewal struct{}

func (ShowSensorRenewal) ActionName() string { return "show_sensor_renewal" }

type ConfirmSensorOrder struct{}

func (ConfirmSensorOrder) ActionName() string { return "confirm_sensor_order" }

type ShowSummary struct {
	// Three to five short lines capturing the day, e.g. 'Lunch and dinner logged — about 1,400 kcal', 'Evening walk: 20 minutes', 'All medications taken'.
	Lines []string `json:"lines" limits:"min_length=1" jsonschema:"Three to five short lines capturing the day, e.g. 'Lunch and dinner logged — about 1,400 kcal', 'Evening walk: 20 minutes', 'All medications taken'."`
	// If anything was flagged to the care team, one short line naming it.
	Flagged string `json:"flagged" default:"" jsonschema:"If anything was flagged to the care team, one short line naming it."`
}

func (ShowSummary) ActionName() string { return "show_summary" }

type Highlight struct {
	// Which section to highlight.
	Section Section `json:"section" jsonschema:"Which section to highlight."`
}

func (Highlight) ActionName() string { return "highlight" }

// What the patient does by hand. This screen is almost all the coach's to move, so there
// are only two such things. The day's meals, ticks and sensor come with the session's init,
// not in an event.

// The patient tapped Confirm on the sensor-replacement card themselves,
// rather than agreeing out loud. The order is placed; the coach must not call
// `confirm_sensor_order` on top of it.
type SensorOrderConfirmed struct{}

// The patient shut the video the coach opened. Nothing is playing.
type VideoClosed struct{}
