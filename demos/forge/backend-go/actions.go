package forge

// This file is the contract with the page: `voqalize types` reads it, and events.go, and
// writes frontend/src/actions.gen.ts. The generator copies a doc comment on an action, a
// shape or a field into that file, so what is only for Go readers stands apart from the
// declaration, as here.
//
// Every action is also the arguments of the tool that sends it: Ada assembles from a
// governed catalog, so what the model writes is already the edit the studio applies. The
// model reads a field's description from its jsonschema tag, and the page's file takes it
// from the comment: keep the two the same. A default says what the page is sent when the
// model leaves the field out; every field is always sent.
//
// What an action does to the studio is in moves.go.

// FieldType is what a field of the request holds.
type FieldType string

const (
	StringField  FieldType = "string"
	BooleanField FieldType = "boolean"
	NumberField  FieldType = "number"
	EnumField    FieldType = "enum"
	UserField    FieldType = "user"
)

// JSONSchemaEnum lists the types, for the model.
func (FieldType) JSONSchemaEnum() []any {
	return []any{StringField, BooleanField, NumberField, EnumField, UserField}
}

// Category is the desk a workflow belongs to.
type Category string

const (
	ITSM     Category = "ITSM"
	HR       Category = "HR"
	Security Category = "Security"
)

// JSONSchemaEnum lists the categories, for the model.
func (Category) JSONSchemaEnum() []any { return []any{ITSM, HR, Security} }

// StepKind is a block that Ada can add as a step. A workflow's start comes with it, and a
// gateway has an action of its own.
type StepKind string

const (
	FormStep     StepKind = "form"
	ApprovalStep StepKind = "approval"
	ServiceStep  StepKind = "service"
	WaitStep     StepKind = "wait"
	CodeStep     StepKind = "code"
	EndStep      StepKind = "end"
)

// JSONSchemaEnum lists the kinds, for the model.
func (StepKind) JSONSchemaEnum() []any {
	return []any{FormStep, ApprovalStep, ServiceStep, WaitStep, CodeStep, EndStep}
}

// Panel is what the studio shows beside the open workflow.
type Panel string

const (
	FlowPanel    Panel = "flow"
	CodePanel    Panel = "code"
	TestsPanel   Panel = "tests"
	RuntimePanel Panel = "runtime"
)

// JSONSchemaEnum lists the panels, for the model and for what the page may say.
func (Panel) JSONSchemaEnum() []any { return []any{FlowPanel, CodePanel, TestsPanel, RuntimePanel} }

// One field in a new workflow's request context.
type ContextFieldSpec struct {
	Key        string    `json:"key" default:""`
	Label      string    `json:"label" default:""`
	Type       FieldType `json:"type" default:"string"`
	EnumValues []string  `json:"enum_values" default_factory:"[]"`
	// True if computed from other fields by a JS expr.
	Derived bool `json:"derived" default:"false" jsonschema:"True if computed from other fields by a JS expr."`
	// JS expression for a derived field, e.g. ctx.app length check.
	Expr string `json:"expr" default:"" jsonschema:"JS expression for a derived field, e.g. ctx.app length check."`
	// Provenance, e.g. 'from Entra ID'.
	Note string `json:"note" default:"" jsonschema:"Provenance, e.g. 'from Entra ID'."`
}

func (ContextFieldSpec) JSONSchemaDescription() string {
	return `One field in a new workflow's request context.`
}

// One field on a form block.
type FormFieldSpec struct {
	Key        string    `json:"key" default:""`
	Label      string    `json:"label" default:""`
	Type       FieldType `json:"type" default:"string"`
	EnumValues []string  `json:"enum_values" default_factory:"[]"`
}

func (FormFieldSpec) JSONSchemaDescription() string {
	return `One field on a form block.`
}

// One guarded branch of a gateway.
type BranchSpec struct {
	// Human summary, e.g. 'Contractor + privileged app'.
	Label string `json:"label" default:"" jsonschema:"Human summary, e.g. 'Contractor + privileged app'."`
	// JS expression over ctx, first truthy wins.
	Guard string `json:"guard" default:"" jsonschema:"JS expression over ctx, first truthy wins."`
	// Target state id.
	To string `json:"to" default:"" jsonschema:"Target state id."`
}

func (BranchSpec) JSONSchemaDescription() string {
	return `One guarded branch of a gateway.`
}

// Return to the list of all Service Request Workflows. No fields.
type OpenList struct{}

func (OpenList) ActionName() string { return "open_list" }

type OpenWorkflow struct {
	ID string `json:"id"`
}

func (OpenWorkflow) ActionName() string { return "open_workflow" }

type CreateWorkflow struct {
	// Short kebab id, e.g. 'guest-wifi'. Auto-generated if omitted.
	ID          string   `json:"id" default:"" jsonschema:"Short kebab id, e.g. 'guest-wifi'. Auto-generated if omitted."`
	Name        string   `json:"name"`
	Description string   `json:"description" default:""`
	Category    Category `json:"category" default:"ITSM"`
	// How it starts, in plain words.
	Trigger  string             `json:"trigger" jsonschema:"How it starts, in plain words."`
	Channels []string           `json:"channels" default_factory:"[]"`
	Context  []ContextFieldSpec `json:"context" default_factory:"[]"`
}

func (CreateWorkflow) ActionName() string { return "create_workflow" }

type AddState struct {
	// Optional stable id; auto if omitted.
	ID string `json:"id" default:"" jsonschema:"Optional stable id; auto if omitted."`
	// Insert after this state id.
	After       string   `json:"after" default:"" jsonschema:"Insert after this state id."`
	Kind        StepKind `json:"kind"`
	Label       string   `json:"label"`
	Subtitle    string   `json:"subtitle" default:""`
	ConnectorID string   `json:"connector_id" default:""`
	ActionID    string   `json:"action_id" default:""`
	// e.g. 'Reporting manager', 'VP, Engineering'.
	Approver string          `json:"approver" default:"" jsonschema:"e.g. 'Reporting manager', 'VP, Engineering'."`
	Fields   []FormFieldSpec `json:"fields" default_factory:"[]"`
	// JS body ending in 'return ctx;'.
	Code     string `json:"code" default:"" jsonschema:"JS body ending in 'return ctx;'."`
	SLAHours int    `json:"sla_hours" default:"0"`
	Next     string `json:"next" default:""`
	RejectTo string `json:"reject_to" default:""`
	Outcome  string `json:"outcome" default:""`
}

func (AddState) ActionName() string { return "add_state" }

type InsertGateway struct {
	After    string       `json:"after"`
	ID       string       `json:"id" default:""`
	Label    string       `json:"label" default:""`
	Subtitle string       `json:"subtitle" default:""`
	Branches []BranchSpec `json:"branches"`
	// Optional explicit default target id.
	Otherwise string `json:"otherwise" default:"" jsonschema:"Optional explicit default target id."`
}

func (InsertGateway) ActionName() string { return "insert_gateway" }

type AddBranch struct {
	Gateway string `json:"gateway"`
	Label   string `json:"label" default:""`
	Guard   string `json:"guard"`
	To      string `json:"to"`
}

func (AddBranch) ActionName() string { return "add_branch" }

type SetRoute struct {
	State     string `json:"state"`
	Next      string `json:"next" default:""`
	RejectTo  string `json:"reject_to" default:""`
	Otherwise string `json:"otherwise" default:""`
}

func (SetRoute) ActionName() string { return "set_route" }

type UpdateState struct {
	ID          string `json:"id"`
	Label       string `json:"label" default:""`
	Subtitle    string `json:"subtitle" default:""`
	ConnectorID string `json:"connector_id" default:""`
	ActionID    string `json:"action_id" default:""`
	Approver    string `json:"approver" default:""`
	SLAHours    int    `json:"sla_hours" default:"0"`
	Outcome     string `json:"outcome" default:""`
}

func (UpdateState) ActionName() string { return "update_state" }

type RemoveState struct {
	ID string `json:"id"`
}

func (RemoveState) ActionName() string { return "remove_state" }

type AddContextField struct {
	// Dotted key, e.g. 'requester.type' or 'privilegedApp'.
	Key        string    `json:"key" jsonschema:"Dotted key, e.g. 'requester.type' or 'privilegedApp'."`
	Label      string    `json:"label" default:""`
	Type       FieldType `json:"type"`
	EnumValues []string  `json:"enum_values" default_factory:"[]"`
	// True if computed from other fields by a JS expr.
	Derived bool `json:"derived" default:"false" jsonschema:"True if computed from other fields by a JS expr."`
	// JS expression for a derived field, e.g. ctx.app length check.
	Expr string `json:"expr" default:"" jsonschema:"JS expression for a derived field, e.g. ctx.app length check."`
	// Provenance, e.g. 'from Entra ID'.
	Note string `json:"note" default:"" jsonschema:"Provenance, e.g. 'from Entra ID'."`
}

func (AddContextField) ActionName() string { return "add_context_field" }

type AddField struct {
	State string        `json:"state"`
	Field FormFieldSpec `json:"field"`
}

func (AddField) ActionName() string { return "add_field" }

type SetCode struct {
	State string `json:"state"`
	Code  string `json:"code"`
}

func (SetCode) ActionName() string { return "set_code" }

type AddTest struct {
	Name        string `json:"name"`
	GivenState  string `json:"given_state"`
	Event       string `json:"event"`
	ExpectState string `json:"expect_state"`
	// JSON, e.g. {"requester.type":"contractor","app":"AWS Console"}.
	Context string `json:"context" default:"" jsonschema:"JSON, e.g. {\"requester.type\":\"contractor\",\"app\":\"AWS Console\"}."`
}

func (AddTest) ActionName() string { return "add_test" }

// Run all tests for the open workflow. No fields.
type RunTests struct{}

func (RunTests) ActionName() string { return "run_tests" }

// Scan for unhandled (state, event) pairs. No fields.
type ReviewCoverage struct{}

func (ReviewCoverage) ActionName() string { return "review_coverage" }

// Clear one gap once it is really handled. Name it by the pair read_screen
// shows — the state id and the event.
type ResolveGap struct {
	// The gap's state id.
	State string `json:"state" jsonschema:"The gap's state id."`
	// The gap's event.
	Event string `json:"event" jsonschema:"The gap's event."`
}

func (ResolveGap) ActionName() string { return "resolve_gap" }

func (ResolveGap) JSONSchemaDescription() string {
	return `Clear one gap once it is really handled. Name it by the pair read_screen
shows — the state id and the event.`
}

type RunScenario struct {
	// e.g. 'Contractor · AWS Console'.
	PersonaLabel string `json:"persona_label" jsonschema:"e.g. 'Contractor · AWS Console'."`
	// JSON object of context values.
	Context string   `json:"context" default:"" jsonschema:"JSON object of context values."`
	Events  []string `json:"events" default_factory:"[]"`
}

func (RunScenario) ActionName() string { return "run_scenario" }

// Publish the open workflow — makes this version live and durable. No fields.
type PublishWorkflow struct{}

func (PublishWorkflow) ActionName() string { return "publish_workflow" }

type SetPanel struct {
	Panel Panel `json:"panel"`
}

func (SetPanel) ActionName() string { return "set_panel" }

type FocusState struct {
	ID string `json:"id"`
}

func (FocusState) ActionName() string { return "focus_state" }

type ShowCode struct {
	// The state id whose code to reveal.
	ID string `json:"id" jsonschema:"The state id whose code to reveal."`
}

func (ShowCode) ActionName() string { return "show_code" }
