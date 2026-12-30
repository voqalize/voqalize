// Code generated from insurance/frontend/src/stage/scene.json by "voqalize stage gen". DO NOT EDIT.
// Regenerate with:
//
//	voqalize stage gen insurance/frontend/src/stage/scene.json --go insurance/backend-go/scene/scene.go --go-package scene

// Package scene holds the moves of chhatri_insurance, from its Stage Spec.
package scene

import "github.com/voqalize/voqalize-go/stage"

// specJSON is the spec itself, as StageSpec.Canonical writes it, carried here
// so the brain never reads the JSON at run time (and a deploy that ships
// this file ships the spec with it).
const specJSON = `{"events":[{"doc":"A quote field or add-on changed.","id":"quote.changed","note":"{by} changed {field} on the {product} quote","op":"set","slice":"quote"},{"doc":"A policy document was opened.","id":"policy.viewed","note":"{by} opened policy {policy_id}","op":"set","slice":"policy_view"},{"doc":"A claim field changed, or the type or section did.","id":"claim.changed","note":"{by} changed {field} on the claim form","slice":"claim_form"},{"doc":"A document was uploaded (mock).","id":"claim.document_uploaded","note":"{by} uploaded {field}","slice":"claim_form"},{"ask":"thank them, give the claim reference and say what happens next from the claims guide, in two short sentences","doc":"The customer pressed Submit claim.","id":"claim.submitted","note":"{by} submitted the claim {reference}","react":"speak","slice":"claim_form"},{"doc":"The EN / हिंदी toggle moved.","id":"site.language_chosen","note":"{by} switched the language toggle to {language}","op":"set","slice":"site"}],"id":"chhatri_insurance","languages":["en","hi"],"moves":[{"args":[{"doc":"home, quote, quote/<product>, insurance/<product>, my-policies, my-policies/<policy_id>, claim. Products: car, bike, health, term, home, travel.","name":"page"}],"claims":["taking you to","opening the","le chalti hoon"],"class":"navigate","doc":"Go to one page of the site, ringing the nav item or the card that leads there first.","id":"site.go","objects":["page","quote","policy","policies","claim","home"]},{"args":[{"doc":"A language code from persona.json.","name":"language"}],"claims":["switching to"],"class":"reversible","doc":"Move the EN / हिंदी toggle by the call button to the language the call is now in. The brain has already moved both speech legs.","id":"site.language","objects":["language","hindi","english"]},{"args":[{"enum":["car","bike","health","term","home","travel"],"name":"product"}],"claims":["opening the quote","starting a quote"],"class":"navigate","doc":"Put that product's quote builder on screen: stays on /insurance/<product> or /quote/<product> when that product's builder is already showing, else goes to /quote/<product>. Rings the product tab.","id":"quote.open","objects":["quote","form"]},{"args":[{"doc":"A quote field id of the product on screen (data/products.json).","name":"field"},{"doc":"The value as the form stores it: an option value (suv, pune, 1000000) or a number (1400000).","name":"value"}],"claims":["filling in","putting in"],"class":"reversible","doc":"Ring the quote field, set it, and let the premium recompute. Refused with the options when the value is not one of them, or when no quote builder is on screen.","id":"quote.fill","objects":["quote","field","form"]},{"args":[{"doc":"An add-on id of the product on screen.","name":"addon"},{"name":"on","type":"boolean"}],"claims":["adding the","removing the"],"class":"reversible","doc":"Ring the add-on's toggle and switch it on or off; its line appears or leaves the breakdown. Refused, with why, when the add-on is unavailable for these answers.","id":"quote.addon","objects":["add-on","addon","cover"]},{"claims":["here's the breakdown"],"class":"look","doc":"Scroll to and ring the premium breakdown panel.","id":"quote.show","objects":["premium","breakdown"]},{"args":[{"doc":"A policy id of the signed-in customer (data/customer.json).","name":"policy_id"},{"doc":"A section id of that document, to scroll to.","name":"section","optional":true}],"claims":["opening your","pulling up your"],"class":"navigate","doc":"Open the customer's policy document at /my-policies/<policy_id> (and scroll to a section).","id":"policy.open","objects":["policy","document","wording"]},{"args":[{"name":"policy_id"},{"doc":"A clause id in that document, e.g. 3.4.","name":"clause_id"},{"enum":["covered","not_covered","covered_with_limits","depends"],"name":"verdict"}],"claims":["marking the clause","highlighting the clause"],"class":"look","doc":"Open the document if it is not open, scroll to the clause, ring it, highlight it and pin a verdict chip on it (Covered, Not covered, Covered with limits, Depends). Earlier marks are cleared.","id":"policy.mark","objects":["clause","policy","wording"]},{"args":[{"enum":["motor","health"],"name":"claim_type"},{"name":"policy_id","optional":true}],"claims":["starting the claim","opening the claim form"],"class":"reversible","doc":"Go to /claim, choose the claim type (and the policy), and open the form at its first section. Keeps what is already filled when the type is the same.","id":"claim.start","objects":["claim","form"]},{"args":[{"doc":"A claim form field id (data/claim_form.json).","name":"field"},{"doc":"Option value, date YYYY-MM-DD, time HH:MM, number, or text.","name":"value"}],"claims":["filling in","putting down"],"class":"reversible","doc":"Open the field's section, ring the field and set it. Refused with the options for a value the field does not take, or for a field hidden by the answers so far.","id":"claim.fill","objects":["claim","form","field"]},{"args":[{"doc":"A section id: policy, incident, driver, other_party, police, garage, patient, treatment, bank, documents, review.","name":"section"}],"claims":["showing the"],"class":"look","doc":"Open a section of the claim form, scroll to it and ring it (documents: rings the uploads still missing).","id":"claim.section","objects":["section","documents","claim"]},{"claims":["taking you to the review"],"class":"reversible","doc":"Check every section like the Review button and open the review step. Refused naming the fields still missing. Never submits: the customer ticks the declaration and presses Submit claim.","id":"claim.review","objects":["review","claim"]}],"slices":[{"doc":"the quote builder on screen: product, answers, add-ons on, and the total","fields":[{"name":"product","optional":true},{"doc":"The field or add-on that just changed.","name":"field","optional":true},{"fields":[{"name":"field"},{"name":"value"}],"name":"answers","type":"array"},{"doc":"Ids of the add-ons switched on.","name":"addons","type":"array"},{"doc":"Field ids still empty.","name":"missing","type":"array"},{"doc":"Total payable, rupees, once complete.","name":"total","optional":true,"type":"integer"}],"id":"quote"},{"doc":"the policy document on screen","fields":[{"name":"policy_id","optional":true},{"name":"section","optional":true}],"id":"policy_view"},{"doc":"the claim form: type, section in front, which fields hold something (names only) and which documents are uploaded","fields":[{"name":"claim_type","optional":true},{"name":"policy_id","optional":true},{"name":"section","optional":true},{"doc":"The field or document that just changed.","name":"field","optional":true},{"name":"filled","type":"array"},{"name":"missing","type":"array"},{"doc":"Ids of the documents uploaded.","name":"documents","type":"array"},{"name":"reference","optional":true}],"id":"claim_form"},{"doc":"the language the visitor chose on the toggle","fields":[{"name":"language","optional":true}],"id":"site"}],"stage":1}`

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
const SpecSHA256 = "53a37187127da92aa6770e7ae44a3488b427b5807e40ba774bba3ee9364fd7a6"

// GoArgs are the arguments of site.go.
type GoArgs struct {
	// home, quote, quote/<product>, insurance/<product>, my-policies, my-policies/<policy_id>, claim. Products: car, bike, health, term, home, travel.
	Page string `json:"page"`
}

// LanguageArgs are the arguments of site.language.
type LanguageArgs struct {
	// A language code from persona.json.
	Language string `json:"language"`
}

// QuoteOpenArgs are the arguments of quote.open.
type QuoteOpenArgs struct {
	Product QuoteOpenProduct `json:"product"`
}

// QuoteOpenProduct is a value of quote.open's product.
type QuoteOpenProduct string

// The values of QuoteOpenProduct, in the spec's order.
const (
	QuoteOpenProductCar    QuoteOpenProduct = "car"
	QuoteOpenProductBike   QuoteOpenProduct = "bike"
	QuoteOpenProductHealth QuoteOpenProduct = "health"
	QuoteOpenProductTerm   QuoteOpenProduct = "term"
	QuoteOpenProductHome   QuoteOpenProduct = "home"
	QuoteOpenProductTravel QuoteOpenProduct = "travel"
)

// JSONSchemaEnum returns the values of QuoteOpenProduct, in the spec's order
// (voqalize.JSONSchema reads it).
func (QuoteOpenProduct) JSONSchemaEnum() []any {
	return []any{"car", "bike", "health", "term", "home", "travel"}
}

// QuoteFillArgs are the arguments of quote.fill.
type QuoteFillArgs struct {
	// A quote field id of the product on screen (data/products.json).
	Field string `json:"field"`
	// The value as the form stores it: an option value (suv, pune, 1000000) or a number (1400000).
	Value string `json:"value"`
}

// AddonArgs are the arguments of quote.addon.
type AddonArgs struct {
	// An add-on id of the product on screen.
	Addon string `json:"addon"`
	On    bool   `json:"on"`
}

// ShowArgs are the arguments of quote.show, which takes none.
type ShowArgs struct{}

// PolicyOpenArgs are the arguments of policy.open.
type PolicyOpenArgs struct {
	// A policy id of the signed-in customer (data/customer.json).
	PolicyId string `json:"policy_id"`
	// A section id of that document, to scroll to.
	//
	// Optional: it may be left out (nil).
	Section *string `json:"section,omitempty"`
}

// MarkArgs are the arguments of policy.mark.
type MarkArgs struct {
	PolicyId string `json:"policy_id"`
	// A clause id in that document, e.g. 3.4.
	ClauseId string      `json:"clause_id"`
	Verdict  MarkVerdict `json:"verdict"`
}

// MarkVerdict is a value of policy.mark's verdict.
type MarkVerdict string

// The values of MarkVerdict, in the spec's order.
const (
	MarkVerdictCovered           MarkVerdict = "covered"
	MarkVerdictNotCovered        MarkVerdict = "not_covered"
	MarkVerdictCoveredWithLimits MarkVerdict = "covered_with_limits"
	MarkVerdictDepends           MarkVerdict = "depends"
)

// JSONSchemaEnum returns the values of MarkVerdict, in the spec's order
// (voqalize.JSONSchema reads it).
func (MarkVerdict) JSONSchemaEnum() []any {
	return []any{"covered", "not_covered", "covered_with_limits", "depends"}
}

// StartArgs are the arguments of claim.start.
type StartArgs struct {
	ClaimType StartClaimType `json:"claim_type"`
	// Optional: it may be left out (nil).
	PolicyId *string `json:"policy_id,omitempty"`
}

// StartClaimType is a value of claim.start's claim_type.
type StartClaimType string

// The values of StartClaimType, in the spec's order.
const (
	StartClaimTypeMotor  StartClaimType = "motor"
	StartClaimTypeHealth StartClaimType = "health"
)

// JSONSchemaEnum returns the values of StartClaimType, in the spec's order
// (voqalize.JSONSchema reads it).
func (StartClaimType) JSONSchemaEnum() []any { return []any{"motor", "health"} }

// ClaimFillArgs are the arguments of claim.fill.
type ClaimFillArgs struct {
	// A claim form field id (data/claim_form.json).
	Field string `json:"field"`
	// Option value, date YYYY-MM-DD, time HH:MM, number, or text.
	Value string `json:"value"`
}

// SectionArgs are the arguments of claim.section.
type SectionArgs struct {
	// A section id: policy, incident, driver, other_party, police, garage, patient, treatment, bank, documents, review.
	Section string `json:"section"`
}

// ReviewArgs are the arguments of claim.review, which takes none.
type ReviewArgs struct{}

// Go is the move site.go.
//
// Go to one page of the site, ringing the nav item or the card that leads there first.
var Go = stage.Move{
	ID:      "site.go",
	Class:   stage.MoveClassNavigate,
	Args:    []string{"page"},
	Claims:  []string{"taking you to", "opening the", "le chalti hoon"},
	Objects: []string{"page", "quote", "policy", "policies", "claim", "home"},
}

// Language is the move site.language.
//
// Move the EN / हिंदी toggle by the call button to the language the call is now in. The brain has already moved both speech legs.
var Language = stage.Move{
	ID:      "site.language",
	Class:   stage.MoveClassReversible,
	Args:    []string{"language"},
	Claims:  []string{"switching to"},
	Objects: []string{"language", "hindi", "english"},
}

// QuoteOpen is the move quote.open.
//
// Put that product's quote builder on screen: stays on /insurance/<product> or /quote/<product> when that product's builder is already showing, else goes to /quote/<product>. Rings the product tab.
var QuoteOpen = stage.Move{
	ID:      "quote.open",
	Class:   stage.MoveClassNavigate,
	Args:    []string{"product"},
	Claims:  []string{"opening the quote", "starting a quote"},
	Objects: []string{"quote", "form"},
}

// QuoteFill is the move quote.fill.
//
// Ring the quote field, set it, and let the premium recompute. Refused with the options when the value is not one of them, or when no quote builder is on screen.
var QuoteFill = stage.Move{
	ID:      "quote.fill",
	Class:   stage.MoveClassReversible,
	Args:    []string{"field", "value"},
	Claims:  []string{"filling in", "putting in"},
	Objects: []string{"quote", "field", "form"},
}

// Addon is the move quote.addon.
//
// Ring the add-on's toggle and switch it on or off; its line appears or leaves the breakdown. Refused, with why, when the add-on is unavailable for these answers.
var Addon = stage.Move{
	ID:      "quote.addon",
	Class:   stage.MoveClassReversible,
	Args:    []string{"addon", "on"},
	Claims:  []string{"adding the", "removing the"},
	Objects: []string{"add-on", "addon", "cover"},
}

// Show is the move quote.show.
//
// Scroll to and ring the premium breakdown panel.
var Show = stage.Move{
	ID:      "quote.show",
	Class:   stage.MoveClassLook,
	Claims:  []string{"here's the breakdown"},
	Objects: []string{"premium", "breakdown"},
}

// PolicyOpen is the move policy.open.
//
// Open the customer's policy document at /my-policies/<policy_id> (and scroll to a section).
var PolicyOpen = stage.Move{
	ID:      "policy.open",
	Class:   stage.MoveClassNavigate,
	Args:    []string{"policy_id", "section"},
	Claims:  []string{"opening your", "pulling up your"},
	Objects: []string{"policy", "document", "wording"},
}

// Mark is the move policy.mark.
//
// Open the document if it is not open, scroll to the clause, ring it, highlight it and pin a verdict chip on it (Covered, Not covered, Covered with limits, Depends). Earlier marks are cleared.
var Mark = stage.Move{
	ID:      "policy.mark",
	Class:   stage.MoveClassLook,
	Args:    []string{"policy_id", "clause_id", "verdict"},
	Claims:  []string{"marking the clause", "highlighting the clause"},
	Objects: []string{"clause", "policy", "wording"},
}

// Start is the move claim.start.
//
// Go to /claim, choose the claim type (and the policy), and open the form at its first section. Keeps what is already filled when the type is the same.
var Start = stage.Move{
	ID:      "claim.start",
	Class:   stage.MoveClassReversible,
	Args:    []string{"claim_type", "policy_id"},
	Claims:  []string{"starting the claim", "opening the claim form"},
	Objects: []string{"claim", "form"},
}

// ClaimFill is the move claim.fill.
//
// Open the field's section, ring the field and set it. Refused with the options for a value the field does not take, or for a field hidden by the answers so far.
var ClaimFill = stage.Move{
	ID:      "claim.fill",
	Class:   stage.MoveClassReversible,
	Args:    []string{"field", "value"},
	Claims:  []string{"filling in", "putting down"},
	Objects: []string{"claim", "form", "field"},
}

// Section is the move claim.section.
//
// Open a section of the claim form, scroll to it and ring it (documents: rings the uploads still missing).
var Section = stage.Move{
	ID:      "claim.section",
	Class:   stage.MoveClassLook,
	Args:    []string{"section"},
	Claims:  []string{"showing the"},
	Objects: []string{"section", "documents", "claim"},
}

// Review is the move claim.review.
//
// Check every section like the Review button and open the review step. Refused naming the fields still missing. Never submits: the customer ticks the declaration and presses Submit claim.
var Review = stage.Move{
	ID:      "claim.review",
	Class:   stage.MoveClassReversible,
	Claims:  []string{"taking you to the review"},
	Objects: []string{"review", "claim"},
}

// Moves are the spec's moves, as the director runs them.
var Moves = func() *stage.MoveSet {
	s, err := stage.NewMoveSet(Go, Language, QuoteOpen, QuoteFill, Addon, Show, PolicyOpen, Mark, Start, ClaimFill, Section, Review)
	if err != nil {
		panic(err)
	}
	return s
}()

// PromptLines are the line each cue is taught with, in the spec's order.
var PromptLines = []string{}

// SliceID is a slice of the page's state a read may name.
type SliceID string

// The slices of the page's state, in the spec's order.
const (
	// quote: the quote builder on screen: product, answers, add-ons on, and the total
	SliceQuote SliceID = "quote"
	// policy_view: the policy document on screen
	SlicePolicyView SliceID = "policy_view"
	// claim_form: the claim form: type, section in front, which fields hold something (names only) and which documents are uploaded
	SliceClaimForm SliceID = "claim_form"
	// site: the language the visitor chose on the toggle
	SliceSite SliceID = "site"
)

// JSONSchemaEnum returns the slices' ids, in the spec's order
// (voqalize.JSONSchema reads it).
func (SliceID) JSONSchemaEnum() []any { return []any{"quote", "policy_view", "claim_form", "site"} }

// ReadRequest is what the read tool takes: the slice to read, from the brain's
// mirror.
type ReadRequest struct {
	// Slice is which part of their screen to read. quote: the quote builder on screen: product, answers, add-ons on, and the total; policy_view: the policy document on screen; claim_form: the claim form: type, section in front, which fields hold something (names only) and which documents are uploaded; site: the language the visitor chose on the toggle
	Slice SliceID `json:"slice" jsonschema:"Which part of their screen to read. quote: the quote builder on screen: product, answers, add-ons on, and the total; policy_view: the policy document on screen; claim_form: the claim form: type, section in front, which fields hold something (names only) and which documents are uploaded; site: the language the visitor chose on the toggle."`
}

// JSONSchemaDescription is what the model reads about the request
// (voqalize.JSONSchema reads it).
func (ReadRequest) JSONSchemaDescription() string {
	return "What the read tool takes: the slice to read, from the brain's mirror."
}
