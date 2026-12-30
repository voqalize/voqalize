// Code generated from ethics/frontend/src/stage/scene.json by "voqalize stage gen". DO NOT EDIT.
// Regenerate with:
//
//	voqalize stage gen ethics/frontend/src/stage/scene.json --go ethics/backend-go/scene/scene.go --go-package scene

// Package scene holds the moves of ethics, from its Stage Spec.
package scene

import "github.com/voqalize/voqalize-go/stage"

// specJSON is the spec itself, as StageSpec.Canonical writes it, carried here
// so the brain never reads the JSON at run time (and a deploy that ships
// this file ships the spec with it).
const specJSON = `{"events":[{"id":"screen.viewed","note":"{by} opened {page}","op":"set","react":"silent","slice":"screen"},{"id":"intake.opened","note":"{by} opened the {track} workspace","react":"silent","slice":"intake"},{"id":"intake.step_opened","note":"{by} opened the step {step}","react":"silent","slice":"intake"},{"id":"intake.changed","note":"{by} set {field}: {label}","slice":"intake"},{"id":"person.changed","note":"{by} changed the people: {label}","slice":"intake"},{"id":"evidence.changed","note":"{by} changed the evidence: {label}","slice":"intake"},{"id":"contact.changed","note":"{by} {label}","slice":"intake"},{"id":"case.submitted","note":"{by} submitted the report: {label}","slice":"intake"},{"id":"case.noted","note":"the {kind} note was filed: {label}","slice":"intake"}],"id":"ethics","languages":["en","hi"],"moves":[{"args":[{"doc":"contact: the Contact Us page with the helpline section. speakup: the Speak-Up intake room.","enum":["contact","speakup"],"name":"page"}],"claims":["taking you to","opening the"],"class":"navigate","doc":"Go to a page of the site, ringing the link that leads there first.","id":"site.go","objects":["contact page","helpline","speak-up"]},{"args":[{"doc":"A step or a thing in the workspace by its id: a field id (when, where, people, evidence, anonymity, description, category, or a category question such as posh_nature), review, submit, reference, pin, danger.","name":"target"}],"class":"look","doc":"Scroll to a step or thing in the workspace and ring it. Changes nothing.","id":"intake.show","say":"{show: evidence} at the start of the sentence about one step or thing in the workspace, to ring it.","verb":"show"},{"args":[{"doc":"ethics: a genuine ethics or whistleblower concern. danger: someone is in danger right now (shows the call-112 banner, priority critical). service: a customer-service matter. hr: an HR request with no misconduct.","enum":["ethics","danger","service","hr"],"name":"track"}],"claims":["opening your report","starting a report","let me note this"],"class":"reversible","doc":"Open the case workspace for a track: the call moves to the right rail and the first step of the track opens on the left. Calling it again switches the track and keeps what was filled.","id":"intake.begin","objects":["report","workspace","case"]},{"args":[{"doc":"A step id of the open track: description, category, relationship, anonymity, a category question id (posh_role, brib_form…), when, where, people, how_known, reported_before, evidence, retaliation_fear, outcome, service_kind, order_ref, store, hr_kind, hr_unit, review.","name":"step"}],"claims":["moving to","next, the"],"class":"navigate","doc":"Open one step of the workspace and ring it. A step the track does not have is refused with the steps it has.","id":"intake.step","objects":["step","question"]},{"args":[{"enum":["posh","bribery","fraud","coi","safety","labour","harassment","data","retaliation","product","conduct"],"name":"category"},{"doc":"Issue type ids within the category from data/intake.json issue_types: kickbacks, false_expense_claims, child_labour…","name":"issue_types","optional":true,"type":"array"}],"claims":["noting this as","marking this as"],"class":"reversible","doc":"Set what the concern is about on the category step (ringed), which adds that category's questions to the steps.","id":"intake.category","objects":["category","type of concern"]},{"args":[{"doc":"A choice or multi-choice field id: relationship, posh_nature, brib_form, safety_injury, how_known, service_kind…","name":"field"},{"doc":"Option ids from the field's options; one for a single choice, the full set for a multi choice. prefer_not_to_say on any choice the caller declines. Field people with options [none] records 'no one else'.","name":"options","type":"array"}],"claims":["noting that","selecting","ticking"],"class":"reversible","doc":"Open the field's step if needed, ring and select the options. A multi choice is set to exactly the given options.","id":"intake.choose","objects":["answer","option"]},{"args":[{"doc":"A text field id (or evidence_note: evidence that exists but is not uploaded): description, brib_linked, fraud_systems, coi_relationship, coi_beneficiary, labour_ages, data_how, ret_earlier, prod_item, reported_outcome, outcome, order_ref.","name":"field"},{"doc":"The text in the reporter's words, neutral, first person kept as said.","name":"text"},{"default":"replace","enum":["replace","append"],"name":"mode"}],"claims":["writing that down","noting that down","adding that"],"class":"reversible","doc":"Write into a text field (ringed), replacing or appending. The visitor can always edit it.","id":"intake.text","objects":["description","note","details"]},{"args":[{"doc":"A number or amount field id: brib_amount, fraud_amount, coi_value (rupees), safety_exposed, labour_workers, data_count (people).","name":"field"},{"doc":"The number; for an amount, whole rupees (1.5 lakh is 150000).","name":"value","type":"integer"},{"default":true,"doc":"Shown as 'about' when the reporter guessed.","name":"approx","type":"boolean"}],"claims":["noting the amount","noting about"],"class":"reversible","doc":"Set a number or rupee amount field (ringed).","id":"intake.number","objects":["amount","number"]},{"args":[{"enum":["date","period","ongoing","unsure"],"name":"kind"},{"doc":"YYYY-MM-DD, or YYYY-MM for a month. The date, or the start of the period or of what is ongoing.","name":"start","optional":true},{"doc":"YYYY-MM-DD or YYYY-MM, the end of a period.","name":"end","optional":true},{"doc":"As said, when it is vague: 'around Diwali', 'last two weeks of October'.","name":"note","optional":true}],"claims":["noting the date","noting when"],"class":"reversible","doc":"Fill the When step (ringed).","id":"intake.when","objects":["date","period"]},{"args":[{"doc":"A unit, store, warehouse or vendor code from data/company.json: FAC-PNY, ST-BLR-07, WH-BHW, JW-TUP-03.","name":"unit_code","optional":true},{"default":"where","doc":"Which place field.","enum":["where","store","hr_unit"],"name":"field"},{"name":"city","optional":true},{"doc":"Six-digit PIN code, if they know it.","name":"pin","optional":true},{"doc":"Where exactly, as said: 'cutting floor, line 4', 'the trial rooms'.","name":"note","optional":true}],"claims":["noting the place","noting where"],"class":"reversible","doc":"Fill a place step (ringed): pick the unit by code, or a city and note when no unit fits.","id":"intake.where","objects":["place","unit","store","location"]},{"args":[{"enum":["subject","witness","affected"],"name":"kind"},{"doc":"Their role as said: 'line supervisor', 'store manager', 'purchase executive'.","name":"role"},{"doc":"Only if the reporter said it.","name":"name","optional":true},{"name":"unit_code","optional":true},{"name":"note","optional":true}],"claims":["adding","noting them as"],"class":"reversible","doc":"Add a person card to the People step (ringed). The same name and role again updates the card.","id":"intake.person","objects":["person","witness","people"]},{"args":[{"enum":["named","confidential","anonymous"],"name":"mode"}],"claims":["noting that you want","keeping this"],"class":"reversible","doc":"Ring and pick the anonymity card. For named or confidential the visitor types their own name and contact; the agent never fills them.","id":"intake.anonymity","objects":["anonymity","identity","name"]},{"args":[{"doc":"A neutral one-line case title, no names: 'Kickbacks on fabric purchase orders at the Peenya unit'.","name":"title"},{"doc":"The executive summary for the investigating officer, 3 to 6 sentences, neutral and factual, only what was said, people by role (names only as the reporter gave them, never the reporter's own if not named).","name":"summary"},{"doc":"Events in order, each 'when | what': '12 Oct 2026 | Supervisor asked for ₹2,000 to approve leave'.","name":"timeline","type":"array"},{"doc":"Up to three key statements in the reporter's own words, verbatim.","name":"statements","optional":true,"type":"array"},{"doc":"Why this is a genuine concern: specificity, corroboration signals (documents, witnesses, a pattern), each one sentence.","name":"triage","type":"array"},{"doc":"Suggested next steps for the investigation, each one sentence.","name":"next_steps","type":"array"},{"doc":"Questions the investigator should answer, each one sentence.","name":"questions","type":"array"}],"claims":["writing up your report","putting your report together","here's the summary"],"class":"reversible","doc":"Open the Review step with the agent's polished write-up beside every field. The visitor presses Submit.","id":"intake.review","objects":["review","summary","report"]},{"args":[{"doc":"One or two neutral sentences of what the customer or employee needs.","name":"summary"},{"doc":"An order number exactly as said, SUT-…","name":"order_ref","optional":true}],"claims":["I've noted this","passing this to the team"],"class":"reversible","doc":"Service and HR tracks: show the 'Noted' card and file the record for customer care or HR (the page gives it a reference). The call can then end.","id":"intake.noted","objects":["note","team"]}],"slices":[{"doc":"the page in front of the visitor","fields":[{"name":"path"},{"name":"page"}],"id":"screen"},{"doc":"the intake workspace: the last change, by field id","fields":[{"name":"track","optional":true},{"name":"step","optional":true},{"name":"field","optional":true},{"name":"value","optional":true},{"name":"values","optional":true,"type":"array"},{"name":"count","optional":true,"type":"integer"},{"name":"names","optional":true,"type":"array"},{"name":"ref","optional":true},{"name":"pin","optional":true},{"name":"kind","optional":true},{"name":"label","optional":true}],"id":"intake"}],"stage":1}`

// Spec is the spec, loaded from the text carried here.
var Spec = func() *stage.StageSpec {
	s, err := stage.LoadSpec([]byte(specJSON))
	if err != nil {
		panic(err)
	}
	return s
}()

// SpecSHA256 is the spec's hash: a page reading another spec reports a different
// one.
const SpecSHA256 = "12a479c73b21744d07ce72cdd3e0b8fcd5d2080f393fca4d4bb08553ad7de43f"

// GoArgs are the arguments of site.go.
type GoArgs struct {
	// contact: the Contact Us page with the helpline section. speakup: the Speak-Up intake room.
	Page GoPage `json:"page"`
}

// GoPage is a value of site.go's page.
type GoPage string

// The values of GoPage, in the spec's order.
const (
	GoPageContact GoPage = "contact"
	GoPageSpeakup GoPage = "speakup"
)

// JSONSchemaEnum returns the values of GoPage, in the spec's order
// (voqalize.JSONSchema reads it).
func (GoPage) JSONSchemaEnum() []any { return []any{"contact", "speakup"} }

// ShowArgs are the arguments of intake.show.
type ShowArgs struct {
	// A step or a thing in the workspace by its id: a field id (when, where, people, evidence, anonymity, description, category, or a category question such as posh_nature), review, submit, reference, pin, danger.
	Target string `json:"target"`
}

// BeginArgs are the arguments of intake.begin.
type BeginArgs struct {
	// ethics: a genuine ethics or whistleblower concern. danger: someone is in danger right now (shows the call-112 banner, priority critical). service: a customer-service matter. hr: an HR request with no misconduct.
	Track BeginTrack `json:"track"`
}

// BeginTrack is a value of intake.begin's track.
type BeginTrack string

// The values of BeginTrack, in the spec's order.
const (
	BeginTrackEthics  BeginTrack = "ethics"
	BeginTrackDanger  BeginTrack = "danger"
	BeginTrackService BeginTrack = "service"
	BeginTrackHr      BeginTrack = "hr"
)

// JSONSchemaEnum returns the values of BeginTrack, in the spec's order
// (voqalize.JSONSchema reads it).
func (BeginTrack) JSONSchemaEnum() []any { return []any{"ethics", "danger", "service", "hr"} }

// StepArgs are the arguments of intake.step.
type StepArgs struct {
	// A step id of the open track: description, category, relationship, anonymity, a category question id (posh_role, brib_form…), when, where, people, how_known, reported_before, evidence, retaliation_fear, outcome, service_kind, order_ref, store, hr_kind, hr_unit, review.
	Step string `json:"step"`
}

// CategoryArgs are the arguments of intake.category.
type CategoryArgs struct {
	Category CategoryCategory `json:"category"`
	// Issue type ids within the category from data/intake.json issue_types: kickbacks, false_expense_claims, child_labour…
	//
	// Optional: it may be left out (nil).
	IssueTypes []string `json:"issue_types,omitempty"`
}

// CategoryCategory is a value of intake.category's category.
type CategoryCategory string

// The values of CategoryCategory, in the spec's order.
const (
	CategoryCategoryPosh        CategoryCategory = "posh"
	CategoryCategoryBribery     CategoryCategory = "bribery"
	CategoryCategoryFraud       CategoryCategory = "fraud"
	CategoryCategoryCoi         CategoryCategory = "coi"
	CategoryCategorySafety      CategoryCategory = "safety"
	CategoryCategoryLabour      CategoryCategory = "labour"
	CategoryCategoryHarassment  CategoryCategory = "harassment"
	CategoryCategoryData        CategoryCategory = "data"
	CategoryCategoryRetaliation CategoryCategory = "retaliation"
	CategoryCategoryProduct     CategoryCategory = "product"
	CategoryCategoryConduct     CategoryCategory = "conduct"
)

// JSONSchemaEnum returns the values of CategoryCategory, in the spec's order
// (voqalize.JSONSchema reads it).
func (CategoryCategory) JSONSchemaEnum() []any {
	return []any{"posh", "bribery", "fraud", "coi", "safety", "labour", "harassment", "data", "retaliation", "product", "conduct"}
}

// ChooseArgs are the arguments of intake.choose.
type ChooseArgs struct {
	// A choice or multi-choice field id: relationship, posh_nature, brib_form, safety_injury, how_known, service_kind…
	Field string `json:"field"`
	// Option ids from the field's options; one for a single choice, the full set for a multi choice. prefer_not_to_say on any choice the caller declines. Field people with options [none] records 'no one else'.
	Options []string `json:"options"`
}

// TextArgs are the arguments of intake.text.
type TextArgs struct {
	// A text field id (or evidence_note: evidence that exists but is not uploaded): description, brib_linked, fraud_systems, coi_relationship, coi_beneficiary, labour_ages, data_how, ret_earlier, prod_item, reported_outcome, outcome, order_ref.
	Field string `json:"field"`
	// The text in the reporter's words, neutral, first person kept as said.
	Text string `json:"text"`
	// Left out, it is "replace".
	Mode *TextMode `json:"mode,omitempty"`
}

// TextMode is a value of intake.text's mode.
type TextMode string

// The values of TextMode, in the spec's order.
const (
	TextModeReplace TextMode = "replace"
	TextModeAppend  TextMode = "append"
)

// JSONSchemaEnum returns the values of TextMode, in the spec's order
// (voqalize.JSONSchema reads it).
func (TextMode) JSONSchemaEnum() []any { return []any{"replace", "append"} }

// NumberArgs are the arguments of intake.number.
type NumberArgs struct {
	// A number or amount field id: brib_amount, fraud_amount, coi_value (rupees), safety_exposed, labour_workers, data_count (people).
	Field string `json:"field"`
	// The number; for an amount, whole rupees (1.5 lakh is 150000).
	Value int64 `json:"value"`
	// Shown as 'about' when the reporter guessed.
	//
	// Left out, it is true.
	Approx *bool `json:"approx,omitempty"`
}

// WhenArgs are the arguments of intake.when.
type WhenArgs struct {
	Kind WhenKind `json:"kind"`
	// YYYY-MM-DD, or YYYY-MM for a month. The date, or the start of the period or of what is ongoing.
	//
	// Optional: it may be left out (nil).
	Start *string `json:"start,omitempty"`
	// YYYY-MM-DD or YYYY-MM, the end of a period.
	//
	// Optional: it may be left out (nil).
	End *string `json:"end,omitempty"`
	// As said, when it is vague: 'around Diwali', 'last two weeks of October'.
	//
	// Optional: it may be left out (nil).
	Note *string `json:"note,omitempty"`
}

// WhenKind is a value of intake.when's kind.
type WhenKind string

// The values of WhenKind, in the spec's order.
const (
	WhenKindDate    WhenKind = "date"
	WhenKindPeriod  WhenKind = "period"
	WhenKindOngoing WhenKind = "ongoing"
	WhenKindUnsure  WhenKind = "unsure"
)

// JSONSchemaEnum returns the values of WhenKind, in the spec's order
// (voqalize.JSONSchema reads it).
func (WhenKind) JSONSchemaEnum() []any { return []any{"date", "period", "ongoing", "unsure"} }

// WhereArgs are the arguments of intake.where.
type WhereArgs struct {
	// A unit, store, warehouse or vendor code from data/company.json: FAC-PNY, ST-BLR-07, WH-BHW, JW-TUP-03.
	//
	// Optional: it may be left out (nil).
	UnitCode *string `json:"unit_code,omitempty"`
	// Which place field.
	//
	// Left out, it is "where".
	Field *WhereField `json:"field,omitempty"`
	// Optional: it may be left out (nil).
	City *string `json:"city,omitempty"`
	// Six-digit PIN code, if they know it.
	//
	// Optional: it may be left out (nil).
	Pin *string `json:"pin,omitempty"`
	// Where exactly, as said: 'cutting floor, line 4', 'the trial rooms'.
	//
	// Optional: it may be left out (nil).
	Note *string `json:"note,omitempty"`
}

// WhereField is a value of intake.where's field.
type WhereField string

// The values of WhereField, in the spec's order.
const (
	WhereFieldWhere  WhereField = "where"
	WhereFieldStore  WhereField = "store"
	WhereFieldHrUnit WhereField = "hr_unit"
)

// JSONSchemaEnum returns the values of WhereField, in the spec's order
// (voqalize.JSONSchema reads it).
func (WhereField) JSONSchemaEnum() []any { return []any{"where", "store", "hr_unit"} }

// PersonArgs are the arguments of intake.person.
type PersonArgs struct {
	Kind PersonKind `json:"kind"`
	// Their role as said: 'line supervisor', 'store manager', 'purchase executive'.
	Role string `json:"role"`
	// Only if the reporter said it.
	//
	// Optional: it may be left out (nil).
	Name *string `json:"name,omitempty"`
	// Optional: it may be left out (nil).
	UnitCode *string `json:"unit_code,omitempty"`
	// Optional: it may be left out (nil).
	Note *string `json:"note,omitempty"`
}

// PersonKind is a value of intake.person's kind.
type PersonKind string

// The values of PersonKind, in the spec's order.
const (
	PersonKindSubject  PersonKind = "subject"
	PersonKindWitness  PersonKind = "witness"
	PersonKindAffected PersonKind = "affected"
)

// JSONSchemaEnum returns the values of PersonKind, in the spec's order
// (voqalize.JSONSchema reads it).
func (PersonKind) JSONSchemaEnum() []any { return []any{"subject", "witness", "affected"} }

// AnonymityArgs are the arguments of intake.anonymity.
type AnonymityArgs struct {
	Mode AnonymityMode `json:"mode"`
}

// AnonymityMode is a value of intake.anonymity's mode.
type AnonymityMode string

// The values of AnonymityMode, in the spec's order.
const (
	AnonymityModeNamed        AnonymityMode = "named"
	AnonymityModeConfidential AnonymityMode = "confidential"
	AnonymityModeAnonymous    AnonymityMode = "anonymous"
)

// JSONSchemaEnum returns the values of AnonymityMode, in the spec's order
// (voqalize.JSONSchema reads it).
func (AnonymityMode) JSONSchemaEnum() []any { return []any{"named", "confidential", "anonymous"} }

// ReviewArgs are the arguments of intake.review.
type ReviewArgs struct {
	// A neutral one-line case title, no names: 'Kickbacks on fabric purchase orders at the Peenya unit'.
	Title string `json:"title"`
	// The executive summary for the investigating officer, 3 to 6 sentences, neutral and factual, only what was said, people by role (names only as the reporter gave them, never the reporter's own if not named).
	Summary string `json:"summary"`
	// Events in order, each 'when | what': '12 Oct 2026 | Supervisor asked for ₹2,000 to approve leave'.
	Timeline []string `json:"timeline"`
	// Up to three key statements in the reporter's own words, verbatim.
	//
	// Optional: it may be left out (nil).
	Statements []string `json:"statements,omitempty"`
	// Why this is a genuine concern: specificity, corroboration signals (documents, witnesses, a pattern), each one sentence.
	Triage []string `json:"triage"`
	// Suggested next steps for the investigation, each one sentence.
	NextSteps []string `json:"next_steps"`
	// Questions the investigator should answer, each one sentence.
	Questions []string `json:"questions"`
}

// NotedArgs are the arguments of intake.noted.
type NotedArgs struct {
	// One or two neutral sentences of what the customer or employee needs.
	Summary string `json:"summary"`
	// An order number exactly as said, SUT-…
	//
	// Optional: it may be left out (nil).
	OrderRef *string `json:"order_ref,omitempty"`
}

// Go is the move site.go.
//
// Go to a page of the site, ringing the link that leads there first.
var Go = stage.Move{
	ID:      "site.go",
	Class:   stage.MoveClassNavigate,
	Args:    []string{"page"},
	Claims:  []string{"taking you to", "opening the"},
	Objects: []string{"contact page", "helpline", "speak-up"},
}

// Show is the move intake.show.
//
// Scroll to a step or thing in the workspace and ring it. Changes nothing.
var Show = stage.Move{
	ID:    "intake.show",
	Verb:  "show",
	Class: stage.MoveClassLook,
	Args:  []string{"target"},
	Say:   "{show: evidence} at the start of the sentence about one step or thing in the workspace, to ring it.",
}

// Begin is the move intake.begin.
//
// Open the case workspace for a track: the call moves to the right rail and the first step of the track opens on the left. Calling it again switches the track and keeps what was filled.
var Begin = stage.Move{
	ID:      "intake.begin",
	Class:   stage.MoveClassReversible,
	Args:    []string{"track"},
	Claims:  []string{"opening your report", "starting a report", "let me note this"},
	Objects: []string{"report", "workspace", "case"},
}

// Step is the move intake.step.
//
// Open one step of the workspace and ring it. A step the track does not have is refused with the steps it has.
var Step = stage.Move{
	ID:      "intake.step",
	Class:   stage.MoveClassNavigate,
	Args:    []string{"step"},
	Claims:  []string{"moving to", "next, the"},
	Objects: []string{"step", "question"},
}

// Category is the move intake.category.
//
// Set what the concern is about on the category step (ringed), which adds that category's questions to the steps.
var Category = stage.Move{
	ID:      "intake.category",
	Class:   stage.MoveClassReversible,
	Args:    []string{"category", "issue_types"},
	Claims:  []string{"noting this as", "marking this as"},
	Objects: []string{"category", "type of concern"},
}

// Choose is the move intake.choose.
//
// Open the field's step if needed, ring and select the options. A multi choice is set to exactly the given options.
var Choose = stage.Move{
	ID:      "intake.choose",
	Class:   stage.MoveClassReversible,
	Args:    []string{"field", "options"},
	Claims:  []string{"noting that", "selecting", "ticking"},
	Objects: []string{"answer", "option"},
}

// Text is the move intake.text.
//
// Write into a text field (ringed), replacing or appending. The visitor can always edit it.
var Text = stage.Move{
	ID:      "intake.text",
	Class:   stage.MoveClassReversible,
	Args:    []string{"field", "text", "mode"},
	Claims:  []string{"writing that down", "noting that down", "adding that"},
	Objects: []string{"description", "note", "details"},
}

// Number is the move intake.number.
//
// Set a number or rupee amount field (ringed).
var Number = stage.Move{
	ID:      "intake.number",
	Class:   stage.MoveClassReversible,
	Args:    []string{"field", "value", "approx"},
	Claims:  []string{"noting the amount", "noting about"},
	Objects: []string{"amount", "number"},
}

// When is the move intake.when.
//
// Fill the When step (ringed).
var When = stage.Move{
	ID:      "intake.when",
	Class:   stage.MoveClassReversible,
	Args:    []string{"kind", "start", "end", "note"},
	Claims:  []string{"noting the date", "noting when"},
	Objects: []string{"date", "period"},
}

// Where is the move intake.where.
//
// Fill a place step (ringed): pick the unit by code, or a city and note when no unit fits.
var Where = stage.Move{
	ID:      "intake.where",
	Class:   stage.MoveClassReversible,
	Args:    []string{"unit_code", "field", "city", "pin", "note"},
	Claims:  []string{"noting the place", "noting where"},
	Objects: []string{"place", "unit", "store", "location"},
}

// Person is the move intake.person.
//
// Add a person card to the People step (ringed). The same name and role again updates the card.
var Person = stage.Move{
	ID:      "intake.person",
	Class:   stage.MoveClassReversible,
	Args:    []string{"kind", "role", "name", "unit_code", "note"},
	Claims:  []string{"adding", "noting them as"},
	Objects: []string{"person", "witness", "people"},
}

// Anonymity is the move intake.anonymity.
//
// Ring and pick the anonymity card. For named or confidential the visitor types their own name and contact; the agent never fills them.
var Anonymity = stage.Move{
	ID:      "intake.anonymity",
	Class:   stage.MoveClassReversible,
	Args:    []string{"mode"},
	Claims:  []string{"noting that you want", "keeping this"},
	Objects: []string{"anonymity", "identity", "name"},
}

// Review is the move intake.review.
//
// Open the Review step with the agent's polished write-up beside every field. The visitor presses Submit.
var Review = stage.Move{
	ID:      "intake.review",
	Class:   stage.MoveClassReversible,
	Args:    []string{"title", "summary", "timeline", "statements", "triage", "next_steps", "questions"},
	Claims:  []string{"writing up your report", "putting your report together", "here's the summary"},
	Objects: []string{"review", "summary", "report"},
}

// Noted is the move intake.noted.
//
// Service and HR tracks: show the 'Noted' card and file the record for customer care or HR (the page gives it a reference). The call can then end.
var Noted = stage.Move{
	ID:      "intake.noted",
	Class:   stage.MoveClassReversible,
	Args:    []string{"summary", "order_ref"},
	Claims:  []string{"I've noted this", "passing this to the team"},
	Objects: []string{"note", "team"},
}

// Moves are the spec's moves, as the director runs them.
var Moves = func() *stage.MoveSet {
	s, err := stage.NewMoveSet(Go, Show, Begin, Step, Category, Choose, Text, Number, When, Where, Person, Anonymity, Review, Noted)
	if err != nil {
		panic(err)
	}
	return s
}()

// PromptLines are the line each cue is taught with, in the spec's order.
var PromptLines = []string{
	"{show: evidence} at the start of the sentence about one step or thing in the workspace, to ring it.",
}

// SliceID is a slice of the page's state a read may name.
type SliceID string

// The slices of the page's state, in the spec's order.
const (
	// screen: the page in front of the visitor
	SliceScreen SliceID = "screen"
	// intake: the intake workspace: the last change, by field id
	SliceIntake SliceID = "intake"
)

// JSONSchemaEnum returns the slices' ids, in the spec's order
// (voqalize.JSONSchema reads it).
func (SliceID) JSONSchemaEnum() []any { return []any{"screen", "intake"} }

// ReadRequest is what the read tool takes: the slice to read, from the brain's
// mirror.
type ReadRequest struct {
	// Slice is which part of their screen to read. screen: the page in front of the visitor; intake: the intake workspace: the last change, by field id
	Slice SliceID `json:"slice" jsonschema:"Which part of their screen to read. screen: the page in front of the visitor; intake: the intake workspace: the last change, by field id."`
}

// JSONSchemaDescription is what the model reads about the request
// (voqalize.JSONSchema reads it).
func (ReadRequest) JSONSchemaDescription() string {
	return "What the read tool takes: the slice to read, from the brain's mirror."
}
