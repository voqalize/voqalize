package servicing

// This file and workup.go are the contract with the page: `voqalize types` reads them and
// writes frontend/src/actions.gen.ts. The generator copies a doc comment on an action, an
// event or a field into that file, so what is only for Go readers stands apart from the
// declaration, as here.
//
// Every action is also the arguments of the tool that sends it. A default says what the
// page is sent when the model leaves the field out; every field is always sent.

// Tab is a tab of an open case.
type Tab string

const (
	Overview  Tab = "overview"
	Payments  Tab = "payments"
	Documents Tab = "documents"
	Activity  Tab = "activity"
)

// JSONSchemaEnum lists the tabs, for the model and for what the page may send.
func (Tab) JSONSchemaEnum() []any { return []any{Overview, Payments, Documents, Activity} }

// AssigneeKind is whether a case goes to someone or to a department's queue.
type AssigneeKind string

const (
	ToPerson     AssigneeKind = "person"
	ToDepartment AssigneeKind = "department"
)

// JSONSchemaEnum lists the kinds, for the model.
func (AssigneeKind) JSONSchemaEnum() []any { return []any{ToPerson, ToDepartment} }

// Stage is a column of the board.
type Stage string

const (
	New           Stage = "new"
	InProgress    Stage = "in_progress"
	NeedsApproval Stage = "needs_approval"
	WithDept      Stage = "with_dept"
	Done          Stage = "done"
)

// JSONSchemaEnum lists the stages, for the model.
func (Stage) JSONSchemaEnum() []any {
	return []any{New, InProgress, NeedsApproval, WithDept, Done}
}

// Section is a part of the open case's page.
type Section string

const (
	SummarySection   Section = "summary"
	LoanSection      Section = "loan"
	PaymentsSection  Section = "payments"
	DocumentsSection Section = "documents"
	ApprovalsSection Section = "approvals"
	NotesSection     Section = "notes"
	ActivitySection  Section = "activity"
)

// JSONSchemaEnum lists the sections, for the model.
func (Section) JSONSchemaEnum() []any {
	return []any{SummarySection, LoanSection, PaymentsSection, DocumentsSection, ApprovalsSection, NotesSection, ActivitySection}
}

// Decision is what the advisor made of a draft.
type Decision string

const (
	Approved Decision = "approved"
	Declined Decision = "declined"
)

// JSONSchemaEnum lists the decisions.
func (Decision) JSONSchemaEnum() []any { return []any{Approved, Declined} }

// Show the advisor's case board (the worklist of all their cases). No fields.
type OpenBoard struct{}

func (OpenBoard) ActionName() string { return "open_board" }

type OpenCase struct {
	// Case reference, e.g. 'MS-1042'.
	Ref string `json:"ref" jsonschema:"Case reference, e.g. 'MS-1042'."`
}

func (OpenCase) ActionName() string { return "open_case" }

type SetTab struct {
	// Which tab of the open case to show.
	Tab Tab `json:"tab" jsonschema:"Which tab of the open case to show."`
}

func (SetTab) ActionName() string { return "set_tab" }

type AssignCase struct {
	// Case reference, e.g. 'MS-1057'.
	Ref string `json:"ref" jsonschema:"Case reference, e.g. 'MS-1057'."`
	// Whether routing to a teammate or a department queue.
	AssigneeKind AssigneeKind `json:"assignee_kind" jsonschema:"Whether routing to a teammate or a department queue."`
	// The person's name (e.g. 'Marcus Bell') or department key: one of pricing, closures, legal, insurance, compliance.
	Assignee string `json:"assignee" jsonschema:"The person's name (e.g. 'Marcus Bell') or department key: one of pricing, closures, legal, insurance, compliance."`
}

func (AssignCase) ActionName() string { return "assign_case" }

type MoveCase struct {
	// Case reference.
	Ref string `json:"ref" jsonschema:"Case reference."`
	// Target stage column.
	Stage Stage `json:"stage" jsonschema:"Target stage column."`
}

func (MoveCase) ActionName() string { return "move_case" }

type AddComment struct {
	// Case reference, e.g. 'MS-1057'.
	Ref string `json:"ref" jsonschema:"Case reference, e.g. 'MS-1057'."`
	// The note text — a sentence or two of context for the case.
	Text string `json:"text" jsonschema:"The note text — a sentence or two of context for the case."`
	// Optional department this note is about (one of pricing, closures, legal, insurance, compliance). Tags the note; omit if it's a general note.
	Dept string `json:"dept" default:"" jsonschema:"Optional department this note is about (one of pricing, closures, legal, insurance, compliance). Tags the note; omit if it's a general note."`
}

func (AddComment) ActionName() string { return "add_comment" }

type PrepareCase struct {
	// Case reference to prepare, e.g. 'MS-1057'.
	Ref string `json:"ref" jsonschema:"Case reference to prepare, e.g. 'MS-1057'."`
	// One-line summary of what you're preparing for this case.
	Summary string `json:"summary" default:"" jsonschema:"One-line summary of what you're preparing for this case."`
	// The background prep steps (usually 3-4). They animate to completion.
	Jobs []JobSpec `json:"jobs" jsonschema:"The background prep steps (usually 3-4). They animate to completion."`
	// The workup result — the cross-system facts you assembled and figures you reconciled (payoff, accrued interest, escrow, in-flight payments). Flag the ones the advisor would likely have missed with 'warn'.
	Findings []FindingSpec `json:"findings" default_factory:"[]" jsonschema:"The workup result — the cross-system facts you assembled and figures you reconciled (payoff, accrued interest, escrow, in-flight payments). Flag the ones the advisor would likely have missed with 'warn'."`
	// The one risk you caught that gates a regulated step — the thing the advisor wouldn't have known to look for (e.g. an open second lien before a title release). Omit if the case is clean.
	Blocker *BlockerSpec `json:"blocker" default:"null" jsonschema:"The one risk you caught that gates a regulated step — the thing the advisor wouldn't have known to look for (e.g. an open second lien before a title release). Omit if the case is clean."`
	// The regulated packet (multi-step form) you filled from the workup, e.g. an early-closure packet with payoff figures, document-release, escrow sections. Mark the section a blocker gates with blocked:true. Omit if not relevant.
	Packet *PacketSpec `json:"packet" default:"null" jsonschema:"The regulated packet (multi-step form) you filled from the workup, e.g. an early-closure packet with payoff figures, document-release, escrow sections. Mark the section a blocker gates with blocked:true. Omit if not relevant."`
	// The draft items to reveal for the advisor's approval once prep finishes (settlement letter, fee waiver, document release, etc.). If a blocker gates one (e.g. document release), set blocked:true on it.
	Approvals []ApprovalSpec `json:"approvals" default_factory:"[]" jsonschema:"The draft items to reveal for the advisor's approval once prep finishes (settlement letter, fee waiver, document release, etc.). If a blocker gates one (e.g. document release), set blocked:true on it."`
}

func (PrepareCase) ActionName() string { return "prepare_case" }

type PostWorkup struct {
	// Case reference, e.g. 'MS-1042'.
	Ref string `json:"ref" jsonschema:"Case reference, e.g. 'MS-1042'."`
	// The facts/reconciliations you assembled for this case.
	Findings []FindingSpec `json:"findings" jsonschema:"The facts/reconciliations you assembled for this case."`
	// A risk you caught that needs attention. Omit if the case is clean.
	Blocker *BlockerSpec `json:"blocker" default:"null" jsonschema:"A risk you caught that needs attention. Omit if the case is clean."`
}

func (PostWorkup) ActionName() string { return "post_workup" }

type LookupPrecedent struct {
	// What you're searching for, e.g. 'early closure with an open second lien'.
	Query string `json:"query" jsonschema:"What you're searching for, e.g. 'early closure with an open second lien'."`
	// The 2-3 most relevant past cases, each with how it was resolved.
	Results []PrecedentSpec `json:"results" jsonschema:"The 2-3 most relevant past cases, each with how it was resolved."`
}

func (LookupPrecedent) ActionName() string { return "lookup_precedent" }

type UpdatePacketField struct {
	// Case reference.
	Ref string `json:"ref" jsonschema:"Case reference."`
	// Section id or title to edit, e.g. 'payoff'.
	Section string `json:"section" jsonschema:"Section id or title to edit, e.g. 'payoff'."`
	// Field label to set, e.g. 'Payoff date'.
	Field string `json:"field" jsonschema:"Field label to set, e.g. 'Payoff date'."`
	// The new value.
	Value string `json:"value" jsonschema:"The new value."`
	// Optional one-line activity note.
	Note string `json:"note" default:"" jsonschema:"Optional one-line activity note."`
}

func (UpdatePacketField) ActionName() string { return "update_packet_field" }

type ResolveBlocker struct {
	// Case reference.
	Ref string `json:"ref" jsonschema:"Case reference."`
	// What cleared it, e.g. 'Legal subordinated the home-equity line'.
	Note string `json:"note" default:"" jsonschema:"What cleared it, e.g. 'Legal subordinated the home-equity line'."`
}

func (ResolveBlocker) ActionName() string { return "resolve_blocker" }

type SubmitPacket struct {
	// Case reference whose packet to submit.
	Ref string `json:"ref" jsonschema:"Case reference whose packet to submit."`
}

func (SubmitPacket) ActionName() string { return "submit_packet" }

type DraftApproval struct {
	// Case reference.
	Ref string `json:"ref" jsonschema:"Case reference."`
	// The draft to add.
	Approval ApprovalSpec `json:"approval" jsonschema:"The draft to add."`
}

func (DraftApproval) ActionName() string { return "draft_approval" }

type Highlight struct {
	// Which section to highlight.
	Section Section `json:"section" jsonschema:"Which section to highlight."`
}

func (Highlight) ActionName() string { return "highlight" }

// What the advisor does on the console with their own hand. There is no event for the
// console opening: the board comes with the session's init. They stand in the order of the
// page's file.

// The advisor approved or declined a draft — the maker-checker half that is
// his alone. The desk must never claim it decided one.
type ApprovalDecided struct {
	Ref        string   `json:"ref"`
	ApprovalID string   `json:"approval_id"`
	Decision   Decision `json:"decision"`
	Title      string   `json:"title" default:""`
}

// The advisor filtered the board — which cases he is now looking at.
type BoardFiltered struct {
	Showing string `json:"showing"`
}

// The advisor went back to the case board. No case is open.
type BoardOpened struct{}

// The advisor opened a case himself — off the board, the approvals tray, or a
// precedent result.
type CaseOpened struct {
	Ref string `json:"ref"`
}

// The advisor routed a case to a department queue himself.
type CaseRouted struct {
	Ref string `json:"ref"`
	To  string `json:"to"`
}

// The advisor wrote a note on a case, optionally routing it to a department.
//
// The text rides the event because the desk's mirror is its only view of the
// console: what the advisor typed exists nowhere else the desk can reach. It
// goes into the mirror, not the context — read through `get_advisor_context`
// like everything else on screen.
type NoteAdded struct {
	Ref  string `json:"ref"`
	Text string `json:"text" default:""`
	Dept string `json:"dept" default:""`
}

// The advisor submitted a regulated packet himself.
type PacketSubmitted struct {
	Ref string `json:"ref"`
}

// The advisor closed the precedent-search panel.
type SearchDismissed struct{}

// The advisor switched tabs on the open case.
type TabOpened struct {
	Tab Tab `json:"tab"`
}
