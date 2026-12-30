// Code generated from holidays/frontend/src/stage/scene.json by "voqalize stage gen". DO NOT EDIT.
// Regenerate with:
//
//	voqalize stage gen holidays/frontend/src/stage/scene.json --go holidays/backend-go/scene/scene.go --go-package scene

// Package scene holds the moves of wanderloom, from its Stage Spec.
package scene

import "github.com/voqalize/voqalize-go/stage"

// specJSON is the spec itself, as StageSpec.Canonical writes it, carried here
// so the brain never reads the JSON at run time (and a deploy that ships
// this file ships the spec with it).
const specJSON = `{"events":[{"doc":"One field of the brief changed.","id":"trip.brief_changed","note":"{by} set the brief's {field} to {value}","slice":"trip"},{"id":"trip.flight_picked","note":"{by} picked the flight {label}","slice":"trip"},{"id":"trip.hotel_picked","note":"{by} picked {label}","slice":"trip"},{"id":"trip.nights_changed","note":"{by} changed the nights: {label}","slice":"trip"},{"id":"trip.activity_added","note":"{by} added {label}","slice":"trip"},{"id":"trip.activity_removed","note":"{by} removed {label}","slice":"trip"},{"id":"trip.step_changed","note":"{by} opened the {step} step","react":"silent","slice":"trip"},{"id":"trip.page_changed","note":"{by} is on the {page} page","react":"silent","slice":"trip"},{"ask":"congratulate them in one short line and read the booking reference","id":"trip.paid","note":"{by} paid; booking {reference}","react":"speak","slice":"trip"}],"id":"wanderloom","languages":["en","hi"],"moves":[{"args":[{"doc":"home: the landing page with the destinations; plan: the trip builder; checkout: review and pay.","enum":["home","plan","checkout"],"name":"page"}],"claims":["taking you to","opening the planner","le chalti hoon"],"class":"navigate","doc":"Go to one of the site's pages, ringing the link first.","id":"trip.go","objects":["planner","checkout","destinations"],"say":"{go: plan} at the start of the sentence that takes them to the trip builder; {go: home} for the destinations.","verb":"go"},{"args":[{"doc":"A step of the trip builder.","enum":["brief","flights","hotels","days","package"],"name":"step"}],"class":"navigate","doc":"Open a step of the trip builder and ring its tab. Refused while the brief is missing what that step needs.","id":"trip.step","say":"{step: flights} as you start talking about that step of the trip builder: brief, flights, hotels, days or package.","verb":"step"},{"args":[{"doc":"Something on screen by the name it shows: flight 2, Sayan Ridge Villas, day 3, total, price breakdown.","name":"target"}],"class":"look","doc":"Scroll to a named thing on the page and ring it. Changes nothing.","id":"trip.show","say":"{show: day 3} right before the sentence about it, to ring it on screen; {show: flight 1}, {show: total}.","verb":"show"},{"args":[{"doc":"Airport code of the city they fly from: DEL, BOM, BLR, MAA, CCU, HYD, AMD, PNQ.","name":"from_city","optional":true},{"doc":"Destination id: kerala, goa, rajasthan, bali, dubai, thailand, singapore, maldives, switzerland.","name":"destination","optional":true},{"doc":"Departure date from home, YYYY-MM-DD.","name":"start_date","optional":true},{"name":"nights","optional":true,"type":"integer"},{"name":"adults","optional":true,"type":"integer"},{"doc":"Each child's age, 0 to 11, as digits (\"6\"). Strings, because a move's array arguments travel as strings.","name":"kids","optional":true,"type":"array"},{"doc":"Total budget in rupees for everyone, 0 for none.","name":"budget","optional":true,"type":"integer"},{"enum":["relaxed","adventure","honeymoon","family"],"name":"style","optional":true}],"claims":["filling in your trip","putting in your dates"],"class":"reversible","doc":"Fill the trip brief's fields that are given, ringing each one; the page opens the brief step if it is not on it.","id":"trip.brief","objects":["brief","dates","travellers"]},{"args":[{"default":"recommended","enum":["recommended","price","duration","departure"],"name":"sort"}],"claims":["showing you the flights","pulling up flights"],"class":"navigate","doc":"Open the flights step with the options for the brief, sorted.","id":"trip.flights","objects":["flights","flight options","fares"]},{"args":[{"doc":"A flight option id from the inventory, DEL-bali-2.","name":"flight_id"}],"claims":["picking the","booking the flight"],"class":"reversible","doc":"Ring a flight option and select it.","id":"trip.flight","objects":["flight"]},{"args":[{"doc":"City id: ubud, seminyak, munnar…","name":"city"},{"doc":"A tag to filter by: beach, pool, budget, luxury, family, honeymoon, relaxed, adventure, culture.","name":"want","optional":true}],"claims":["showing you hotels","pulling up hotels"],"class":"navigate","doc":"Open the hotels step on one city's tab, optionally filtered by a tag.","id":"trip.hotels","objects":["hotels","hotel options","stays"]},{"args":[{"doc":"City id.","name":"city"},{"name":"hotel_id"},{"name":"room_id"}],"claims":["swapping the hotel","switching the hotel","booking the hotel"],"class":"reversible","doc":"Ring a hotel's room in a city and select it, replacing that city's hotel.","id":"trip.hotel","objects":["hotel","room"]},{"args":[{"doc":"Nights in each city of the destination, in route order, as digits (\"2\", \"4\"), summing to the trip's nights. Strings, because a move's array arguments travel as strings.","name":"split","type":"array"}],"claims":["moving a night","changing the nights"],"class":"reversible","doc":"Set how the nights are split across the destination's cities; activities on days that move city are dropped.","id":"trip.nights","objects":["nights"]},{"args":[{"name":"activity_id"},{"doc":"Day of the holiday, 1 = arrival day.","name":"day","type":"integer"}],"claims":["adding the","adding a"],"class":"reversible","doc":"Ring a day and add an activity to it.","id":"trip.add","objects":["activity","day","itinerary"]},{"args":[{"name":"activity_id"},{"name":"day","type":"integer"}],"claims":["removing the","taking out the","dropping the"],"class":"reversible","doc":"Ring an activity on a day and take it off.","id":"trip.remove","objects":["activity"]},{"args":[{"name":"flight_id"},{"doc":"One per city with nights, as city:hotel_id:room_id.","name":"hotels","type":"array"},{"doc":"As day:activity_id.","name":"activities","type":"array"}],"claims":["building your package","putting your package together","putting the package together"],"class":"reversible","doc":"Lay a whole package on the page: the flight, a hotel per city, the activities, then open the package step with the priced day-by-day plan.","id":"trip.build","objects":["package","holiday","itinerary"]}],"slices":[{"doc":"the last change made to the trip on screen, by ids, as the page reports it","fields":[{"name":"step","optional":true},{"name":"field","optional":true},{"name":"value","optional":true},{"name":"flight_id","optional":true},{"name":"city","optional":true},{"name":"hotel_id","optional":true},{"name":"room_id","optional":true},{"items":{"type":"integer"},"name":"split","optional":true,"type":"array"},{"name":"activity_id","optional":true},{"name":"day","optional":true,"type":"integer"},{"name":"label","optional":true},{"name":"total","optional":true,"type":"integer"},{"name":"reference","optional":true},{"name":"page","optional":true}],"id":"trip"}],"stage":1}`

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
const SpecSHA256 = "aad631e27d5f72b50d7c34911f0b1d742d3ab8da9c089caad7a473cf775d6998"

// GoArgs are the arguments of trip.go.
type GoArgs struct {
	// home: the landing page with the destinations; plan: the trip builder; checkout: review and pay.
	Page GoPage `json:"page"`
}

// GoPage is a value of trip.go's page.
type GoPage string

// The values of GoPage, in the spec's order.
const (
	GoPageHome     GoPage = "home"
	GoPagePlan     GoPage = "plan"
	GoPageCheckout GoPage = "checkout"
)

// JSONSchemaEnum returns the values of GoPage, in the spec's order
// (voqalize.JSONSchema reads it).
func (GoPage) JSONSchemaEnum() []any { return []any{"home", "plan", "checkout"} }

// StepArgs are the arguments of trip.step.
type StepArgs struct {
	// A step of the trip builder.
	Step StepStep `json:"step"`
}

// StepStep is a value of trip.step's step.
type StepStep string

// The values of StepStep, in the spec's order.
const (
	StepStepBrief   StepStep = "brief"
	StepStepFlights StepStep = "flights"
	StepStepHotels  StepStep = "hotels"
	StepStepDays    StepStep = "days"
	StepStepPackage StepStep = "package"
)

// JSONSchemaEnum returns the values of StepStep, in the spec's order
// (voqalize.JSONSchema reads it).
func (StepStep) JSONSchemaEnum() []any { return []any{"brief", "flights", "hotels", "days", "package"} }

// ShowArgs are the arguments of trip.show.
type ShowArgs struct {
	// Something on screen by the name it shows: flight 2, Sayan Ridge Villas, day 3, total, price breakdown.
	Target string `json:"target"`
}

// BriefArgs are the arguments of trip.brief.
type BriefArgs struct {
	// Airport code of the city they fly from: DEL, BOM, BLR, MAA, CCU, HYD, AMD, PNQ.
	//
	// Optional: it may be left out (nil).
	FromCity *string `json:"from_city,omitempty"`
	// Destination id: kerala, goa, rajasthan, bali, dubai, thailand, singapore, maldives, switzerland.
	//
	// Optional: it may be left out (nil).
	Destination *string `json:"destination,omitempty"`
	// Departure date from home, YYYY-MM-DD.
	//
	// Optional: it may be left out (nil).
	StartDate *string `json:"start_date,omitempty"`
	// Optional: it may be left out (nil).
	Nights *int64 `json:"nights,omitempty"`
	// Optional: it may be left out (nil).
	Adults *int64 `json:"adults,omitempty"`
	// Each child's age, 0 to 11, as digits ("6"). Strings, because a move's array arguments travel as strings.
	//
	// Optional: it may be left out (nil).
	Kids []string `json:"kids,omitempty"`
	// Total budget in rupees for everyone, 0 for none.
	//
	// Optional: it may be left out (nil).
	Budget *int64 `json:"budget,omitempty"`
	// Optional: it may be left out (nil).
	Style *BriefStyle `json:"style,omitempty"`
}

// BriefStyle is a value of trip.brief's style.
type BriefStyle string

// The values of BriefStyle, in the spec's order.
const (
	BriefStyleRelaxed   BriefStyle = "relaxed"
	BriefStyleAdventure BriefStyle = "adventure"
	BriefStyleHoneymoon BriefStyle = "honeymoon"
	BriefStyleFamily    BriefStyle = "family"
)

// JSONSchemaEnum returns the values of BriefStyle, in the spec's order
// (voqalize.JSONSchema reads it).
func (BriefStyle) JSONSchemaEnum() []any { return []any{"relaxed", "adventure", "honeymoon", "family"} }

// FlightsArgs are the arguments of trip.flights.
type FlightsArgs struct {
	// Left out, it is "recommended".
	Sort *FlightsSort `json:"sort,omitempty"`
}

// FlightsSort is a value of trip.flights's sort.
type FlightsSort string

// The values of FlightsSort, in the spec's order.
const (
	FlightsSortRecommended FlightsSort = "recommended"
	FlightsSortPrice       FlightsSort = "price"
	FlightsSortDuration    FlightsSort = "duration"
	FlightsSortDeparture   FlightsSort = "departure"
)

// JSONSchemaEnum returns the values of FlightsSort, in the spec's order
// (voqalize.JSONSchema reads it).
func (FlightsSort) JSONSchemaEnum() []any {
	return []any{"recommended", "price", "duration", "departure"}
}

// FlightArgs are the arguments of trip.flight.
type FlightArgs struct {
	// A flight option id from the inventory, DEL-bali-2.
	FlightId string `json:"flight_id"`
}

// HotelsArgs are the arguments of trip.hotels.
type HotelsArgs struct {
	// City id: ubud, seminyak, munnar…
	City string `json:"city"`
	// A tag to filter by: beach, pool, budget, luxury, family, honeymoon, relaxed, adventure, culture.
	//
	// Optional: it may be left out (nil).
	Want *string `json:"want,omitempty"`
}

// HotelArgs are the arguments of trip.hotel.
type HotelArgs struct {
	// City id.
	City    string `json:"city"`
	HotelId string `json:"hotel_id"`
	RoomId  string `json:"room_id"`
}

// NightsArgs are the arguments of trip.nights.
type NightsArgs struct {
	// Nights in each city of the destination, in route order, as digits ("2", "4"), summing to the trip's nights. Strings, because a move's array arguments travel as strings.
	Split []string `json:"split"`
}

// AddArgs are the arguments of trip.add.
type AddArgs struct {
	ActivityId string `json:"activity_id"`
	// Day of the holiday, 1 = arrival day.
	Day int64 `json:"day"`
}

// RemoveArgs are the arguments of trip.remove.
type RemoveArgs struct {
	ActivityId string `json:"activity_id"`
	Day        int64  `json:"day"`
}

// BuildArgs are the arguments of trip.build.
type BuildArgs struct {
	FlightId string `json:"flight_id"`
	// One per city with nights, as city:hotel_id:room_id.
	Hotels []string `json:"hotels"`
	// As day:activity_id.
	Activities []string `json:"activities"`
}

// Go is the move trip.go.
//
// Go to one of the site's pages, ringing the link first.
var Go = stage.Move{
	ID:      "trip.go",
	Verb:    "go",
	Class:   stage.MoveClassNavigate,
	Args:    []string{"page"},
	Say:     "{go: plan} at the start of the sentence that takes them to the trip builder; {go: home} for the destinations.",
	Claims:  []string{"taking you to", "opening the planner", "le chalti hoon"},
	Objects: []string{"planner", "checkout", "destinations"},
}

// Step is the move trip.step.
//
// Open a step of the trip builder and ring its tab. Refused while the brief is missing what that step needs.
var Step = stage.Move{
	ID:    "trip.step",
	Verb:  "step",
	Class: stage.MoveClassNavigate,
	Args:  []string{"step"},
	Say:   "{step: flights} as you start talking about that step of the trip builder: brief, flights, hotels, days or package.",
}

// Show is the move trip.show.
//
// Scroll to a named thing on the page and ring it. Changes nothing.
var Show = stage.Move{
	ID:    "trip.show",
	Verb:  "show",
	Class: stage.MoveClassLook,
	Args:  []string{"target"},
	Say:   "{show: day 3} right before the sentence about it, to ring it on screen; {show: flight 1}, {show: total}.",
}

// Brief is the move trip.brief.
//
// Fill the trip brief's fields that are given, ringing each one; the page opens the brief step if it is not on it.
var Brief = stage.Move{
	ID:      "trip.brief",
	Class:   stage.MoveClassReversible,
	Args:    []string{"from_city", "destination", "start_date", "nights", "adults", "kids", "budget", "style"},
	Claims:  []string{"filling in your trip", "putting in your dates"},
	Objects: []string{"brief", "dates", "travellers"},
}

// Flights is the move trip.flights.
//
// Open the flights step with the options for the brief, sorted.
var Flights = stage.Move{
	ID:      "trip.flights",
	Class:   stage.MoveClassNavigate,
	Args:    []string{"sort"},
	Claims:  []string{"showing you the flights", "pulling up flights"},
	Objects: []string{"flights", "flight options", "fares"},
}

// Flight is the move trip.flight.
//
// Ring a flight option and select it.
var Flight = stage.Move{
	ID:      "trip.flight",
	Class:   stage.MoveClassReversible,
	Args:    []string{"flight_id"},
	Claims:  []string{"picking the", "booking the flight"},
	Objects: []string{"flight"},
}

// Hotels is the move trip.hotels.
//
// Open the hotels step on one city's tab, optionally filtered by a tag.
var Hotels = stage.Move{
	ID:      "trip.hotels",
	Class:   stage.MoveClassNavigate,
	Args:    []string{"city", "want"},
	Claims:  []string{"showing you hotels", "pulling up hotels"},
	Objects: []string{"hotels", "hotel options", "stays"},
}

// Hotel is the move trip.hotel.
//
// Ring a hotel's room in a city and select it, replacing that city's hotel.
var Hotel = stage.Move{
	ID:      "trip.hotel",
	Class:   stage.MoveClassReversible,
	Args:    []string{"city", "hotel_id", "room_id"},
	Claims:  []string{"swapping the hotel", "switching the hotel", "booking the hotel"},
	Objects: []string{"hotel", "room"},
}

// Nights is the move trip.nights.
//
// Set how the nights are split across the destination's cities; activities on days that move city are dropped.
var Nights = stage.Move{
	ID:      "trip.nights",
	Class:   stage.MoveClassReversible,
	Args:    []string{"split"},
	Claims:  []string{"moving a night", "changing the nights"},
	Objects: []string{"nights"},
}

// Add is the move trip.add.
//
// Ring a day and add an activity to it.
var Add = stage.Move{
	ID:      "trip.add",
	Class:   stage.MoveClassReversible,
	Args:    []string{"activity_id", "day"},
	Claims:  []string{"adding the", "adding a"},
	Objects: []string{"activity", "day", "itinerary"},
}

// Remove is the move trip.remove.
//
// Ring an activity on a day and take it off.
var Remove = stage.Move{
	ID:      "trip.remove",
	Class:   stage.MoveClassReversible,
	Args:    []string{"activity_id", "day"},
	Claims:  []string{"removing the", "taking out the", "dropping the"},
	Objects: []string{"activity"},
}

// Build is the move trip.build.
//
// Lay a whole package on the page: the flight, a hotel per city, the activities, then open the package step with the priced day-by-day plan.
var Build = stage.Move{
	ID:      "trip.build",
	Class:   stage.MoveClassReversible,
	Args:    []string{"flight_id", "hotels", "activities"},
	Claims:  []string{"building your package", "putting your package together", "putting the package together"},
	Objects: []string{"package", "holiday", "itinerary"},
}

// Moves are the spec's moves, as the director runs them.
var Moves = func() *stage.MoveSet {
	s, err := stage.NewMoveSet(Go, Step, Show, Brief, Flights, Flight, Hotels, Hotel, Nights, Add, Remove, Build)
	if err != nil {
		panic(err)
	}
	return s
}()

// PromptLines are the line each cue is taught with, in the spec's order.
var PromptLines = []string{
	"{go: plan} at the start of the sentence that takes them to the trip builder; {go: home} for the destinations.",
	"{step: flights} as you start talking about that step of the trip builder: brief, flights, hotels, days or package.",
	"{show: day 3} right before the sentence about it, to ring it on screen; {show: flight 1}, {show: total}.",
}

// SliceID is a slice of the page's state a read may name.
type SliceID string

// The slices of the page's state, in the spec's order.
const (
	// trip: the last change made to the trip on screen, by ids, as the page reports it
	SliceTrip SliceID = "trip"
)

// JSONSchemaEnum returns the slices' ids, in the spec's order
// (voqalize.JSONSchema reads it).
func (SliceID) JSONSchemaEnum() []any { return []any{"trip"} }

// ReadRequest is what the read tool takes: the slice to read, from the brain's
// mirror.
type ReadRequest struct {
	// Slice is which part of their screen to read. trip: the last change made to the trip on screen, by ids, as the page reports it
	Slice SliceID `json:"slice" jsonschema:"Which part of their screen to read. trip: the last change made to the trip on screen, by ids, as the page reports it."`
}

// JSONSchemaDescription is what the model reads about the request
// (voqalize.JSONSchema reads it).
func (ReadRequest) JSONSchemaDescription() string {
	return "What the read tool takes: the slice to read, from the brain's mirror."
}
