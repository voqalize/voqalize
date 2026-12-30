// Code generated from payroll_site/frontend/src/stage/scene.json by "voqalize stage gen". DO NOT EDIT.
// Regenerate with:
//
//	voqalize stage gen payroll_site/frontend/src/stage/scene.json --go payroll_site/backend-go/scene/scene.go --go-package scene

// Package scene holds the moves of paynora_site, from its Stage Spec.
package scene

import "github.com/voqalize/voqalize-go/stage"

// specJSON is the spec itself, as StageSpec.Canonical writes it, carried here
// so the brain never reads the JSON at run time (and a deploy that ships
// this file ships the spec with it).
const specJSON = `{"events":[{"id":"screen.viewed","note":"{by} opened {title}","op":"set","react":"silent","slice":"screen"},{"id":"lead.changed","note":"{by} changed the lead card: {field}","slice":"lead"},{"id":"pricing.changed","note":"{by} set the calculator to {headcount} employees, {billing} billing: {plan}, {monthly} a month before GST","op":"set","slice":"pricing"},{"id":"booking.changed","note":"{by} changed the booking: {status}","slice":"booking"},{"ask":"The visitor confirmed the demo booking themselves. Thank them, say the reference and that an invite is on its way, in one line.","id":"booking.confirmed","note":"{by} confirmed the demo booking, reference {reference}","react":"speak","slice":"booking"}],"id":"paynora_site","languages":["en","hi"],"moves":[{"args":[{"doc":"A page of the site: /, /modules, /modules/<module id>, /tax, /customers, /pricing, /book-demo.","name":"path"}],"claims":["taking you to","opening the * page","आपको * पेज पर"],"class":"navigate","doc":"Open a page of the site, ringing the link that leads there first.","id":"site.go","objects":["page","pricing","calendar","पेज","प्राइसिंग"]},{"args":[{"doc":"A section by its spoken name: pain points, modules, tax showcase, customer quotes, new regime slabs, old regime slabs, worked example, deductions, PF ESI PT, TDS and Form 16, plans, calculator, FAQ, calendar, booking form.","name":"thing"}],"claims":["showing you the","let me show you the","दिखाता हूँ"],"class":"look","doc":"Scroll to a section of the page in front and ring it. Refused with the sections the page has.","id":"site.show","objects":["section","example","slab","table"],"say":"{show: tax showcase} at the start of the sentence about a section of the page in front; it scrolls there and is ringed.","verb":"show"},{"args":[{"doc":"A module id: payroll, employees, leave, payslips, tax, compliance, reimbursements, declarations, multi_entity, api.","name":"id"}],"class":"look","doc":"Ring one module card on the page in front (the home page's grid or the modules page).","id":"modules.show","say":"{module: declarations} at the start of the sentence about one module; its card is ringed.","verb":"module"},{"args":[{"doc":"Module ids that fit what the visitor said, in the order they came up.","name":"ids","type":"array"}],"claims":["highlighting the modules","marking the modules"],"class":"reversible","doc":"Ring each module card in turn and mark it 'Fits your team'. Replaces the marked set.","id":"modules.highlight","objects":["module","मॉड्यूल"]},{"args":[{"enum":["company","name","headcount","states","current_tool","pains","recommended_plan","email"],"name":"field"},{"doc":"The field's value: a name, a number, a tool id, a plan id, an email the visitor confirmed.","name":"value","optional":true},{"doc":"For states and pains: the full list, state names or pain ids.","name":"items","optional":true,"type":"array"}],"claims":["noting that down","adding that to your","putting that on your"],"class":"reversible","doc":"Fill one field of the lead card on the home page, ringing it first. Opens the card when it is closed.","id":"lead.fill","objects":["lead card","brief","card"]},{"args":[{"name":"headcount","type":"integer"},{"doc":"Module ids beyond the plan's core six, ticked on the calculator.","name":"modules","type":"array"},{"default":"monthly","enum":["monthly","annual"],"name":"billing"},{"default":false,"name":"filing","type":"boolean"}],"claims":["setting the calculator","putting * into the calculator","working out the price"],"class":"reversible","doc":"Set the pricing calculator's controls one by one (headcount, each module checkbox, billing, the filing add-on), ringing each control that changes, then ring the breakdown. Opens /pricing first when the visitor is elsewhere.","id":"pricing.set","objects":["calculator","price","कैलकुलेटर"]},{"args":[{"enum":["base","minimum","filing","subtotal","discount","gst","total","annual","setup"],"name":"item"}],"class":"look","doc":"Ring one line of the calculator's breakdown.","id":"pricing.line","say":"{line: minimum} at the start of the sentence about one line of the price breakdown; that line is ringed.","verb":"line"},{"args":[{"doc":"A business day on the calendar, YYYY-MM-DD.","name":"day"}],"claims":["opening the * calendar","pulling up the slots"],"class":"reversible","doc":"Select a day on the sales calendar (opening /book-demo first when needed) and ring its free slots.","id":"calendar.show","objects":["calendar","slot","कैलेंडर","स्लॉट"]},{"args":[{"doc":"A free slot's id, 2026-11-19-1030-kavya.","name":"slot_id"}],"claims":["picking the * slot","holding the * slot"],"class":"reversible","doc":"Select one free slot on the calendar, ringing it first. Refused for a taken slot, with the free ones.","id":"booking.pick","objects":["slot","स्लॉट"]},{"args":[{"enum":["company","name","headcount","topic","email"],"name":"field"},{"name":"value"}],"claims":["filling in the","putting your * on the form"],"class":"reversible","doc":"Fill one field of the booking form, ringing it first.","id":"booking.fill","objects":["form","booking form","फ़ॉर्म"]},{"claims":["booking it now","confirming your demo"],"class":"confirmed","doc":"Press Confirm booking, after the visitor said yes. Refused, naming what is missing, while the form is incomplete.","id":"booking.confirm","objects":["booking","बुकिंग"]}],"slices":[{"doc":"the page the visitor is on","fields":[{"name":"path"},{"name":"title"}],"id":"screen"},{"doc":"the lead card on the home page, as filled so far","fields":[{"name":"company","optional":true},{"name":"name","optional":true},{"name":"headcount","optional":true,"type":"integer"},{"name":"states","type":"array"},{"name":"current_tool","optional":true},{"name":"pains","type":"array"},{"name":"recommended_plan","optional":true},{"doc":"Module cards marked as a fit.","name":"modules","type":"array"},{"name":"has_email","type":"boolean"},{"name":"email","optional":true,"private":true},{"doc":"The field that just changed.","name":"field","optional":true}],"id":"lead"},{"doc":"the pricing calculator's controls and the plan they give","fields":[{"name":"headcount","type":"integer"},{"name":"modules","type":"array"},{"name":"billing"},{"name":"filing","type":"boolean"},{"name":"plan"},{"doc":"The monthly fee before GST, in rupees.","name":"monthly","type":"integer"}],"id":"pricing"},{"doc":"the demo booking: the day in front, the slot picked, which form fields hold something, and the reference once confirmed","fields":[{"name":"day","optional":true},{"name":"slot_id","optional":true},{"name":"filled","type":"array"},{"name":"status"},{"name":"reference","optional":true}],"id":"booking"}],"stage":1}`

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
const SpecSHA256 = "19d39696cc2ebb9a38670fe2aa865503e67f230705694d4fbed1f6fd2aad6b0d"

// GoArgs are the arguments of site.go.
type GoArgs struct {
	// A page of the site: /, /modules, /modules/<module id>, /tax, /customers, /pricing, /book-demo.
	Path string `json:"path"`
}

// SiteShowArgs are the arguments of site.show.
type SiteShowArgs struct {
	// A section by its spoken name: pain points, modules, tax showcase, customer quotes, new regime slabs, old regime slabs, worked example, deductions, PF ESI PT, TDS and Form 16, plans, calculator, FAQ, calendar, booking form.
	Thing string `json:"thing"`
}

// ModulesShowArgs are the arguments of modules.show.
type ModulesShowArgs struct {
	// A module id: payroll, employees, leave, payslips, tax, compliance, reimbursements, declarations, multi_entity, api.
	Id string `json:"id"`
}

// HighlightArgs are the arguments of modules.highlight.
type HighlightArgs struct {
	// Module ids that fit what the visitor said, in the order they came up.
	Ids []string `json:"ids"`
}

// LeadFillArgs are the arguments of lead.fill.
type LeadFillArgs struct {
	Field LeadFillField `json:"field"`
	// The field's value: a name, a number, a tool id, a plan id, an email the visitor confirmed.
	//
	// Optional: it may be left out (nil).
	Value *string `json:"value,omitempty"`
	// For states and pains: the full list, state names or pain ids.
	//
	// Optional: it may be left out (nil).
	Items []string `json:"items,omitempty"`
}

// LeadFillField is a value of lead.fill's field.
type LeadFillField string

// The values of LeadFillField, in the spec's order.
const (
	LeadFillFieldCompany         LeadFillField = "company"
	LeadFillFieldName            LeadFillField = "name"
	LeadFillFieldHeadcount       LeadFillField = "headcount"
	LeadFillFieldStates          LeadFillField = "states"
	LeadFillFieldCurrentTool     LeadFillField = "current_tool"
	LeadFillFieldPains           LeadFillField = "pains"
	LeadFillFieldRecommendedPlan LeadFillField = "recommended_plan"
	LeadFillFieldEmail           LeadFillField = "email"
)

// JSONSchemaEnum returns the values of LeadFillField, in the spec's order
// (voqalize.JSONSchema reads it).
func (LeadFillField) JSONSchemaEnum() []any {
	return []any{"company", "name", "headcount", "states", "current_tool", "pains", "recommended_plan", "email"}
}

// SetArgs are the arguments of pricing.set.
type SetArgs struct {
	Headcount int64 `json:"headcount"`
	// Module ids beyond the plan's core six, ticked on the calculator.
	Modules []string `json:"modules"`
	// Left out, it is "monthly".
	Billing *SetBilling `json:"billing,omitempty"`
	// Left out, it is false.
	Filing *bool `json:"filing,omitempty"`
}

// SetBilling is a value of pricing.set's billing.
type SetBilling string

// The values of SetBilling, in the spec's order.
const (
	SetBillingMonthly SetBilling = "monthly"
	SetBillingAnnual  SetBilling = "annual"
)

// JSONSchemaEnum returns the values of SetBilling, in the spec's order
// (voqalize.JSONSchema reads it).
func (SetBilling) JSONSchemaEnum() []any { return []any{"monthly", "annual"} }

// LineArgs are the arguments of pricing.line.
type LineArgs struct {
	Item LineItem `json:"item"`
}

// LineItem is a value of pricing.line's item.
type LineItem string

// The values of LineItem, in the spec's order.
const (
	LineItemBase     LineItem = "base"
	LineItemMinimum  LineItem = "minimum"
	LineItemFiling   LineItem = "filing"
	LineItemSubtotal LineItem = "subtotal"
	LineItemDiscount LineItem = "discount"
	LineItemGst      LineItem = "gst"
	LineItemTotal    LineItem = "total"
	LineItemAnnual   LineItem = "annual"
	LineItemSetup    LineItem = "setup"
)

// JSONSchemaEnum returns the values of LineItem, in the spec's order
// (voqalize.JSONSchema reads it).
func (LineItem) JSONSchemaEnum() []any {
	return []any{"base", "minimum", "filing", "subtotal", "discount", "gst", "total", "annual", "setup"}
}

// CalendarShowArgs are the arguments of calendar.show.
type CalendarShowArgs struct {
	// A business day on the calendar, YYYY-MM-DD.
	Day string `json:"day"`
}

// PickArgs are the arguments of booking.pick.
type PickArgs struct {
	// A free slot's id, 2026-11-19-1030-kavya.
	SlotId string `json:"slot_id"`
}

// BookingFillArgs are the arguments of booking.fill.
type BookingFillArgs struct {
	Field BookingFillField `json:"field"`
	Value string           `json:"value"`
}

// BookingFillField is a value of booking.fill's field.
type BookingFillField string

// The values of BookingFillField, in the spec's order.
const (
	BookingFillFieldCompany   BookingFillField = "company"
	BookingFillFieldName      BookingFillField = "name"
	BookingFillFieldHeadcount BookingFillField = "headcount"
	BookingFillFieldTopic     BookingFillField = "topic"
	BookingFillFieldEmail     BookingFillField = "email"
)

// JSONSchemaEnum returns the values of BookingFillField, in the spec's order
// (voqalize.JSONSchema reads it).
func (BookingFillField) JSONSchemaEnum() []any {
	return []any{"company", "name", "headcount", "topic", "email"}
}

// ConfirmArgs are the arguments of booking.confirm, which takes none.
type ConfirmArgs struct{}

// Go is the move site.go.
//
// Open a page of the site, ringing the link that leads there first.
var Go = stage.Move{
	ID:      "site.go",
	Class:   stage.MoveClassNavigate,
	Args:    []string{"path"},
	Claims:  []string{"taking you to", "opening the * page", "आपको * पेज पर"},
	Objects: []string{"page", "pricing", "calendar", "पेज", "प्राइसिंग"},
}

// SiteShow is the move site.show.
//
// Scroll to a section of the page in front and ring it. Refused with the sections the page has.
var SiteShow = stage.Move{
	ID:      "site.show",
	Verb:    "show",
	Class:   stage.MoveClassLook,
	Args:    []string{"thing"},
	Say:     "{show: tax showcase} at the start of the sentence about a section of the page in front; it scrolls there and is ringed.",
	Claims:  []string{"showing you the", "let me show you the", "दिखाता हूँ"},
	Objects: []string{"section", "example", "slab", "table"},
}

// ModulesShow is the move modules.show.
//
// Ring one module card on the page in front (the home page's grid or the modules page).
var ModulesShow = stage.Move{
	ID:    "modules.show",
	Verb:  "module",
	Class: stage.MoveClassLook,
	Args:  []string{"id"},
	Say:   "{module: declarations} at the start of the sentence about one module; its card is ringed.",
}

// Highlight is the move modules.highlight.
//
// Ring each module card in turn and mark it 'Fits your team'. Replaces the marked set.
var Highlight = stage.Move{
	ID:      "modules.highlight",
	Class:   stage.MoveClassReversible,
	Args:    []string{"ids"},
	Claims:  []string{"highlighting the modules", "marking the modules"},
	Objects: []string{"module", "मॉड्यूल"},
}

// LeadFill is the move lead.fill.
//
// Fill one field of the lead card on the home page, ringing it first. Opens the card when it is closed.
var LeadFill = stage.Move{
	ID:      "lead.fill",
	Class:   stage.MoveClassReversible,
	Args:    []string{"field", "value", "items"},
	Claims:  []string{"noting that down", "adding that to your", "putting that on your"},
	Objects: []string{"lead card", "brief", "card"},
}

// Set is the move pricing.set.
//
// Set the pricing calculator's controls one by one (headcount, each module checkbox, billing, the filing add-on), ringing each control that changes, then ring the breakdown. Opens /pricing first when the visitor is elsewhere.
var Set = stage.Move{
	ID:      "pricing.set",
	Class:   stage.MoveClassReversible,
	Args:    []string{"headcount", "modules", "billing", "filing"},
	Claims:  []string{"setting the calculator", "putting * into the calculator", "working out the price"},
	Objects: []string{"calculator", "price", "कैलकुलेटर"},
}

// Line is the move pricing.line.
//
// Ring one line of the calculator's breakdown.
var Line = stage.Move{
	ID:    "pricing.line",
	Verb:  "line",
	Class: stage.MoveClassLook,
	Args:  []string{"item"},
	Say:   "{line: minimum} at the start of the sentence about one line of the price breakdown; that line is ringed.",
}

// CalendarShow is the move calendar.show.
//
// Select a day on the sales calendar (opening /book-demo first when needed) and ring its free slots.
var CalendarShow = stage.Move{
	ID:      "calendar.show",
	Class:   stage.MoveClassReversible,
	Args:    []string{"day"},
	Claims:  []string{"opening the * calendar", "pulling up the slots"},
	Objects: []string{"calendar", "slot", "कैलेंडर", "स्लॉट"},
}

// Pick is the move booking.pick.
//
// Select one free slot on the calendar, ringing it first. Refused for a taken slot, with the free ones.
var Pick = stage.Move{
	ID:      "booking.pick",
	Class:   stage.MoveClassReversible,
	Args:    []string{"slot_id"},
	Claims:  []string{"picking the * slot", "holding the * slot"},
	Objects: []string{"slot", "स्लॉट"},
}

// BookingFill is the move booking.fill.
//
// Fill one field of the booking form, ringing it first.
var BookingFill = stage.Move{
	ID:      "booking.fill",
	Class:   stage.MoveClassReversible,
	Args:    []string{"field", "value"},
	Claims:  []string{"filling in the", "putting your * on the form"},
	Objects: []string{"form", "booking form", "फ़ॉर्म"},
}

// Confirm is the move booking.confirm.
//
// Press Confirm booking, after the visitor said yes. Refused, naming what is missing, while the form is incomplete.
var Confirm = stage.Move{
	ID:      "booking.confirm",
	Class:   stage.MoveClassConfirmed,
	Claims:  []string{"booking it now", "confirming your demo"},
	Objects: []string{"booking", "बुकिंग"},
}

// Moves are the spec's moves, as the director runs them.
var Moves = func() *stage.MoveSet {
	s, err := stage.NewMoveSet(Go, SiteShow, ModulesShow, Highlight, LeadFill, Set, Line, CalendarShow, Pick, BookingFill, Confirm)
	if err != nil {
		panic(err)
	}
	return s
}()

// PromptLines are the line each cue is taught with, in the spec's order.
var PromptLines = []string{
	"{show: tax showcase} at the start of the sentence about a section of the page in front; it scrolls there and is ringed.",
	"{module: declarations} at the start of the sentence about one module; its card is ringed.",
	"{line: minimum} at the start of the sentence about one line of the price breakdown; that line is ringed.",
}

// SliceID is a slice of the page's state a read may name.
type SliceID string

// The slices of the page's state, in the spec's order.
const (
	// screen: the page the visitor is on
	SliceScreen SliceID = "screen"
	// lead: the lead card on the home page, as filled so far
	SliceLead SliceID = "lead"
	// pricing: the pricing calculator's controls and the plan they give
	SlicePricing SliceID = "pricing"
	// booking: the demo booking: the day in front, the slot picked, which form fields hold something, and the reference once confirmed
	SliceBooking SliceID = "booking"
)

// JSONSchemaEnum returns the slices' ids, in the spec's order
// (voqalize.JSONSchema reads it).
func (SliceID) JSONSchemaEnum() []any { return []any{"screen", "lead", "pricing", "booking"} }

// ReadRequest is what the read tool takes: the slice to read, from the brain's
// mirror.
type ReadRequest struct {
	// Slice is which part of their screen to read. screen: the page the visitor is on; lead: the lead card on the home page, as filled so far; pricing: the pricing calculator's controls and the plan they give; booking: the demo booking: the day in front, the slot picked, which form fields hold something, and the reference once confirmed
	Slice SliceID `json:"slice" jsonschema:"Which part of their screen to read. screen: the page the visitor is on; lead: the lead card on the home page, as filled so far; pricing: the pricing calculator's controls and the plan they give; booking: the demo booking: the day in front, the slot picked, which form fields hold something, and the reference once confirmed."`
}

// JSONSchemaDescription is what the model reads about the request
// (voqalize.JSONSchema reads it).
func (ReadRequest) JSONSchemaDescription() string {
	return "What the read tool takes: the slice to read, from the brain's mirror."
}
