package leadqual

// This file is the contract with the page: `voqalize types` reads it and writes
// frontend/src/actions.gen.ts. The generator copies a doc comment on an action or on a
// shape into that file, so what is only for Go readers stands apart from the
// declaration, as here.
//
// Every field is always sent, null included, so none is omitempty. The closed sets are
// also the model's choices in end_call: one type for both, so they cannot drift.

// Outcome is how a call ended.
type Outcome string

const (
	Qualified     Outcome = "qualified"
	NotInterested Outcome = "not_interested"
	Unresponsive  Outcome = "unresponsive"
	Ineligible    Outcome = "ineligible"
	Other         Outcome = "other"
)

// JSONSchemaEnum lists the outcomes, for the model.
func (Outcome) JSONSchemaEnum() []any {
	return []any{Qualified, NotInterested, Unresponsive, Ineligible, Other}
}

// GoldForm is what the customer's gold is.
type GoldForm string

const (
	Jewelry GoldForm = "jewelry"
	Coins   GoldForm = "coins"
	Bars    GoldForm = "bars"
	Mixed   GoldForm = "mixed"
)

// JSONSchemaEnum lists the forms, for the model.
func (GoldForm) JSONSchemaEnum() []any { return []any{Jewelry, Coins, Bars, Mixed} }

// Timeline is how soon the customer needs the money.
type Timeline string

const (
	Immediate   Timeline = "immediate"
	WithinWeek  Timeline = "within_week"
	WithinMonth Timeline = "within_month"
	Exploring   Timeline = "exploring"
)

// JSONSchemaEnum lists the timelines, for the model.
func (Timeline) JSONSchemaEnum() []any {
	return []any{Immediate, WithinWeek, WithinMonth, Exploring}
}

// NextStep is where the customer wants to meet Auric.
type NextStep string

const (
	BranchVisit NextStep = "branch_visit"
	HomeVisit   NextStep = "home_visit"
)

// JSONSchemaEnum lists the steps, for the model.
func (NextStep) JSONSchemaEnum() []any { return []any{BranchVisit, HomeVisit} }

// The nearest Auric branch, from the enquiry payload the page sent.
type Branch struct {
	Name    string `json:"name"`
	Address string `json:"address"`
}

// The qualification record as the end screen renders it: the four identity
// fields the enquiry form already carried, plus the six `end_call`
// collected. Unanswered questions stay null and the screen omits their rows.
type Lead struct {
	Name              string    `json:"name"`
	Phone             string    `json:"phone"`
	State             string    `json:"state"`
	City              string    `json:"city"`
	GoldForm          *GoldForm `json:"gold_form"`
	GoldWeightGrams   *float64  `json:"gold_weight_grams"`
	LoanAmountINR     *float64  `json:"loan_amount_inr"`
	LoanPurpose       *string   `json:"loan_purpose"`
	Timeline          *Timeline `json:"timeline"`
	PreferredNextStep *NextStep `json:"preferred_next_step"`
}

// Rendered by the `/lead_qual` end screen. `branch` is set only for a
// qualified outcome.
type CallEnded struct {
	Outcome Outcome `json:"outcome"`
	Lead    Lead    `json:"lead"`
	Branch  *Branch `json:"branch"`
}

func (CallEnded) ActionName() string { return "call_ended" }
