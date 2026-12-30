package servicing

// The parts of a workup, inside the actions of actions.go. The model fills them, but for an
// id, which it is asked to leave out: the brain gives one to each row that has none, since
// the page keys its rows by it.

// FindingFlag says how much a finding matters.
type FindingFlag string

const (
	FlagOK   FindingFlag = "ok"
	FlagWarn FindingFlag = "warn"
	FlagInfo FindingFlag = "info"
)

// JSONSchemaEnum lists the flags, for the model.
func (FindingFlag) JSONSchemaEnum() []any { return []any{FlagOK, FlagWarn, FlagInfo} }

// Severity is what a blocker holds up.
type Severity string

const (
	SeverityBlock Severity = "block"
	SeverityWarn  Severity = "warn"
)

// JSONSchemaEnum lists the severities, for the model.
func (Severity) JSONSchemaEnum() []any { return []any{SeverityBlock, SeverityWarn} }

// ApprovalKind is what a draft is, which picks its icon.
type ApprovalKind string

const (
	SettlementLetter ApprovalKind = "settlement_letter"
	FeeWaiver        ApprovalKind = "fee_waiver"
	RateOffer        ApprovalKind = "rate_offer"
	DocumentRelease  ApprovalKind = "document_release"
	EscrowChange     ApprovalKind = "escrow_change"
	OtherApproval    ApprovalKind = "other"
)

// JSONSchemaEnum lists the kinds, for the model.
func (ApprovalKind) JSONSchemaEnum() []any {
	return []any{SettlementLetter, FeeWaiver, RateOffer, DocumentRelease, EscrowChange, OtherApproval}
}

// One background prep step of a `prepare_case` workup.
type JobSpec struct {
	// Assigned automatically; never set this.
	ID string `json:"id" default:"" jsonschema:"Assigned automatically; never set this."`
	// Short label of the background step, e.g. 'Pull payoff figure'.
	Label string `json:"label" jsonschema:"Short label of the background step, e.g. 'Pull payoff figure'."`
	// One short line of the result the step produces, e.g. 'Payoff 284,900 + 1,210 accrued interest'. Shown when the step finishes.
	Detail string `json:"detail" default:"" jsonschema:"One short line of the result the step produces, e.g. 'Payoff 284,900 + 1,210 accrued interest'. Shown when the step finishes."`
}

func (JobSpec) JSONSchemaDescription() string {
	return "One background prep step of a ``prepare_case`` workup."
}

// One line of the desk's "workup" — the cross-system assembly/reconciliation legwork.
type FindingSpec struct {
	// Assigned automatically; never set this.
	ID string `json:"id" default:"" jsonschema:"Assigned automatically; never set this."`
	// What was checked, e.g. 'Payoff reconciliation'.
	Label string `json:"label" jsonschema:"What was checked, e.g. 'Payoff reconciliation'."`
	// The assembled/reconciled result, e.g. 'Net payoff 286,400 (a payment posted yesterday wasn't applied)'.
	Value string `json:"value" jsonschema:"The assembled/reconciled result, e.g. 'Net payoff 286,400 (a payment posted yesterday wasn't applied)'."`
	// 'warn' for a reconciliation the advisor would likely have missed; 'ok' otherwise.
	Flag FindingFlag `json:"flag" default:"ok" jsonschema:"'warn' for a reconciliation the advisor would likely have missed; 'ok' otherwise."`
}

func (FindingSpec) JSONSchemaDescription() string {
	return `One line of the desk's "workup" — the cross-system assembly/reconciliation legwork.`
}

// A risk the workup caught that gates a regulated step — the thing nav never surfaces.
type BlockerSpec struct {
	// Short headline, e.g. 'Open second lien on the property'.
	Title string `json:"title" jsonschema:"Short headline, e.g. 'Open second lien on the property'."`
	// One or two lines on what it is and why it blocks, e.g. 'A 2021 home-equity line is still open — releasing the title now is a compliance exception.'
	Detail string `json:"detail" jsonschema:"One or two lines on what it is and why it blocks, e.g. 'A 2021 home-equity line is still open — releasing the title now is a compliance exception.'"`
	// 'block' = a regulated step cannot proceed until cleared; 'warn' = caution only.
	Severity Severity `json:"severity" jsonschema:"'block' = a regulated step cannot proceed until cleared; 'warn' = caution only."`
	// Department to route to in order to clear it, e.g. 'Legal & Custody'.
	SuggestedRoute string `json:"suggested_route" default:"" jsonschema:"Department to route to in order to clear it, e.g. 'Legal & Custody'."`
}

func (BlockerSpec) JSONSchemaDescription() string {
	return `A risk the workup caught that gates a regulated step — the thing nav never surfaces.`
}

// A field/section of a regulated packet (multi-step form) the desk fills.
type PacketFieldSpec struct {
	// Field name, e.g. 'Payoff date'.
	Label string `json:"label" jsonschema:"Field name, e.g. 'Payoff date'."`
	// Field value, e.g. '30 June 2026' or '286,400'.
	Value string `json:"value" jsonschema:"Field value, e.g. '30 June 2026' or '286,400'."`
	// True for figures/ids shown in monospace.
	Mono bool `json:"mono" default:"false" jsonschema:"True for figures/ids shown in monospace."`
}

func (PacketFieldSpec) JSONSchemaDescription() string {
	return `A field/section of a regulated packet (multi-step form) the desk fills.`
}

type PacketSectionSpec struct {
	// Short id, e.g. 'payoff', 'release', 'escrow'.
	ID string `json:"id" default:"" jsonschema:"Short id, e.g. 'payoff', 'release', 'escrow'."`
	// Section title, e.g. 'Payoff figures'.
	Title  string            `json:"title" jsonschema:"Section title, e.g. 'Payoff figures'."`
	Fields []PacketFieldSpec `json:"fields" default_factory:"[]"`
	// True if this section is locked by a blocker (e.g. the document-release section while a lien is open).
	Blocked bool `json:"blocked" default:"false" jsonschema:"True if this section is locked by a blocker (e.g. the document-release section while a lien is open)."`
	// If blocked, one short line why.
	BlockedReason string `json:"blocked_reason" default:"" jsonschema:"If blocked, one short line why."`
}

type PacketSpec struct {
	// Short id, e.g. 'closure'.
	ID string `json:"id" default:"" jsonschema:"Short id, e.g. 'closure'."`
	// Packet title, e.g. 'Early-closure packet'.
	Title string `json:"title" jsonschema:"Packet title, e.g. 'Early-closure packet'."`
	// One line on what this packet does.
	Summary string `json:"summary" default:"" jsonschema:"One line on what this packet does."`
	// The form sections (e.g. payoff figures, document release, escrow disposition).
	Sections []PacketSectionSpec `json:"sections" default_factory:"[]" jsonschema:"The form sections (e.g. payoff figures, document release, escrow disposition)."`
}

// A draft item dropped into the advisor's 'Needs your approval' queue.
type ApprovalSpec struct {
	// Assigned automatically; never set this.
	ID string `json:"id" default:"" jsonschema:"Assigned automatically; never set this."`
	// Draft title, e.g. 'Settlement letter' or 'Early-closure fee waiver'.
	Title string `json:"title" jsonschema:"Draft title, e.g. 'Settlement letter' or 'Early-closure fee waiver'."`
	// Category of the draft (drives the icon shown).
	Kind ApprovalKind `json:"kind" default:"other" jsonschema:"Category of the draft (drives the icon shown)."`
	// One-line summary of what the advisor is approving.
	Summary string `json:"summary" jsonschema:"One-line summary of what the advisor is approving."`
	// A few short detail lines shown on the draft card (figures, terms).
	Lines []string `json:"lines" default_factory:"[]" jsonschema:"A few short detail lines shown on the draft card (figures, terms)."`
	// Headline dollar amount if relevant (payoff total, fee waived, new payment).
	Amount *float64 `json:"amount" default:"null" jsonschema:"Headline dollar amount if relevant (payoff total, fee waived, new payment)."`
	// Your brief recommendation + reason for the advisor, e.g. 'Recommend waiving — 12-year customer in good standing'. Empty if none.
	Recommendation string `json:"recommendation" default:"" jsonschema:"Your brief recommendation + reason for the advisor, e.g. 'Recommend waiving — 12-year customer in good standing'. Empty if none."`
	// True if this draft CANNOT be approved yet because the workup caught a blocker (e.g. a document-release that's blocked by an open lien). It shows locked until the blocker is cleared.
	Blocked bool `json:"blocked" default:"false" jsonschema:"True if this draft CANNOT be approved yet because the workup caught a blocker (e.g. a document-release that's blocked by an open lien). It shows locked until the blocker is cleared."`
	// If blocked, one short line why, e.g. 'Open second lien must clear first'.
	BlockedReason string `json:"blocked_reason" default:"" jsonschema:"If blocked, one short line why, e.g. 'Open second lien must clear first'."`
}

func (ApprovalSpec) JSONSchemaDescription() string {
	return `A draft item dropped into the advisor's 'Needs your approval' queue.`
}

// A past (archived) case returned by the server-side precedent search.
type PrecedentSpec struct {
	// Assigned automatically; never set this.
	ID string `json:"id" default:"" jsonschema:"Assigned automatically; never set this."`
	// Archive case reference, e.g. 'MS-0907'.
	Ref string `json:"ref" jsonschema:"Archive case reference, e.g. 'MS-0907'."`
	// Customer name on the past case.
	Customer string `json:"customer" default:"" jsonschema:"Customer name on the past case."`
	// One line on what the past case was.
	Summary string `json:"summary" default:"" jsonschema:"One line on what the past case was."`
	// How it was handled/resolved, e.g. 'Legal subordinated the HELOC; title released after.'
	Resolution string `json:"resolution" jsonschema:"How it was handled/resolved, e.g. 'Legal subordinated the HELOC; title released after.'"`
	// How many days it took to resolve, if relevant.
	Days *float64 `json:"days" default:"null" jsonschema:"How many days it took to resolve, if relevant."`
}

func (PrecedentSpec) JSONSchemaDescription() string {
	return `A past (archived) case returned by the server-side precedent search.`
}
