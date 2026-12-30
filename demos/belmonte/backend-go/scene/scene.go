// Code generated from belmonte/frontend/src/stage/scene.json by "voqalize stage gen". DO NOT EDIT.
// Regenerate with:
//
//	voqalize stage gen belmonte/frontend/src/stage/scene.json --go belmonte/backend-go/scene/scene.go --go-package scene

// Package scene holds the moves of belmonte, from its Stage Spec.
package scene

import "github.com/voqalize/voqalize-go/stage"

// specJSON is the spec itself, as StageSpec.Canonical writes it, carried here
// so the brain never reads the JSON at run time (and a deploy that ships
// this file ships the spec with it).
const specJSON = `{"events":[{"id":"stay.page","note":"{by} is on the {page} screen","react":"silent","slice":"stay"},{"id":"stay.scenario","note":"{by} switched the demo to {label}","slice":"stay"},{"id":"checkin.step","note":"{by} is on the check-in step {step}","react":"silent","slice":"stay"},{"id":"checkin.confirmed","note":"{by} confirmed the reservation","slice":"stay"},{"id":"checkin.id_verified","note":"{by} scanned their ID and it is verified","slice":"stay"},{"id":"checkin.prefs","note":"{by} set {label}","slice":"stay"},{"id":"checkin.early","note":"{by} set early check-in to {value}","slice":"stay"},{"id":"checkin.done","note":"{by} completed check-in: room {room}","slice":"stay"},{"id":"cart.changed","note":"{by} changed the {outlet} order: {label}","slice":"stay"},{"id":"order.placed","note":"{by} placed the {outlet} order: {label}","slice":"stay"},{"id":"spa.picked","note":"{by} picked {label}","slice":"stay"},{"id":"spa.booked","note":"{by} booked {label}","slice":"stay"},{"id":"activity.picked","note":"{by} set up {label}","slice":"stay"},{"id":"activity.booked","note":"{by} booked {label}","slice":"stay"},{"id":"meeting.picked","note":"{by} set up {label}","slice":"stay"},{"id":"meeting.booked","note":"{by} requested {label}","slice":"stay"},{"id":"visitor.decided","note":"{by} {value} the visitor {label}","slice":"stay"},{"id":"visitor.added","note":"{by} added an expected visitor: {label}","slice":"stay"},{"id":"request.sent","note":"{by} sent a request: {label}","slice":"stay"},{"id":"folio.disputed","note":"{by} questioned the charge {label}","slice":"stay"},{"id":"late.picked","note":"{by} picked late check-out at {label}","slice":"stay"},{"id":"late.requested","note":"{by} requested late check-out at {label}","slice":"stay"},{"id":"checkout.done","note":"{by} checked out: {label}","slice":"stay"},{"id":"sheet.closed","note":"{by} closed the {kind} sheet","react":"silent","slice":"stay"}],"id":"belmonte","languages":["en"],"moves":[{"args":[{"doc":"A screen of the guest app: home, dining (in-room dining menu), bar (drinks menu), spa, activities (things to do and the resort map), meetings (meeting rooms), requests (front desk requests), visitors, stay (the reservation and room key), checkin, checkout, info (hotel information).","enum":["home","dining","bar","spa","activities","meetings","requests","visitors","stay","checkin","checkout","info"],"name":"page"}],"claims":["taking you to","opening the","pulling up the"],"class":"navigate","doc":"Go to a screen of the app, ringing its tab first.","id":"app.go","objects":["menu","spa","activities","meeting rooms","requests","visitors","folio","check-in"],"say":"{go: spa} at the start of the sentence that takes them to another screen: home, dining, bar, spa, activities, meetings, requests, visitors, stay, checkin, checkout or info.","verb":"go"},{"args":[{"doc":"Something on the screen by the name it shows: an item, a treatment, a room, a charge, the total, the key.","name":"target"}],"class":"look","doc":"Scroll to a named thing on the screen and ring it. Changes nothing.","id":"app.show","say":"{show: total} right before the sentence about something on screen, to ring it: an item or a charge by name, the total, a time slot, the key.","verb":"show"},{"claims":["closing that"],"class":"reversible","doc":"Close the sheet that is open over the screen.","id":"sheet.close","objects":["sheet"]},{"args":[{"enum":["checkin","house_rules","quiet","pets","smoking","pools","wifi","parking","dining_hours","fitness","accessibility","contact"],"name":"topic"}],"claims":["opening the policy"],"class":"navigate","doc":"Open hotel information at one section, expanded and ringed.","id":"info.open","objects":["policy","house rules","information"]},{"args":[{"default":"reservation","enum":["reservation","id","room","early","review"],"name":"step"}],"claims":["starting your check-in","opening check-in"],"class":"navigate","doc":"Open the check-in flow at a step it has reached (an earlier one is fine; a later one is refused with what is missing).","id":"checkin.open","objects":["check-in"]},{"claims":["confirming your reservation"],"class":"reversible","doc":"Ring and press \"Yes, that's my reservation\" on the first step, after the guest said it is theirs.","id":"checkin.confirm","objects":["reservation"]},{"args":[{"enum":["now","15:00","16:00","17:00","19:00"],"name":"arrival","optional":true},{"enum":["high","low","any"],"name":"floor","optional":true},{"enum":["king","queens"],"name":"bed","optional":true},{"enum":["yes","no"],"name":"quiet","optional":true}],"claims":["setting your arrival","noting your preferences"],"class":"reversible","doc":"On the room step, ring and set each preference that is given.","id":"checkin.prefs","objects":["arrival time","preferences","floor"]},{"args":[{"enum":["yes","no"],"name":"want"}],"claims":["adding early check-in"],"class":"reversible","doc":"On the early check-in step, ring and choose whether to take the room now for the fee.","id":"checkin.early","objects":["early check-in"]},{"args":[{"default":"folio","enum":["folio","late","express"],"name":"part"}],"claims":["opening your bill","pulling up your folio"],"class":"navigate","doc":"Open check-out at the folio, the late check-out options or the express check-out review.","id":"checkout.open","objects":["bill","folio","charges","late check-out","check-out"]},{"args":[{"doc":"A folio line id: minibar-1124, spa-1123.","name":"line_id"},{"doc":"What the guest says is wrong, in their words.","name":"reason"},{"default":false,"doc":"Press Send, only after the guest said yes to sending it.","name":"send","type":"boolean"}],"claims":["flagging that charge","questioning that charge"],"class":"reversible","doc":"Ring a folio line and open its question form with the reason filled; with send, press Send to the front desk.","id":"folio.dispute","objects":["charge","dispute"]},{"args":[{"enum":["12:00","13:00","14:00","16:00"],"name":"time"}],"claims":["picking the late check-out"],"class":"reversible","doc":"Ring and select a late check-out option. The guest presses Request.","id":"late.pick","objects":["late check-out"]},{"args":[{"enum":["dining","bar"],"name":"outlet"},{"doc":"dining: breakfast, all_day, late_night. bar: cocktails, beer, wine, zero_proof, bites.","name":"section","optional":true}],"claims":["opening the menu","pulling up the menu"],"class":"navigate","doc":"Open the in-room dining or drinks menu at a section, its tab ringed.","id":"menu.open","objects":["menu","drinks","breakfast","cocktails","wine"]},{"args":[{"enum":["dining","bar"],"name":"outlet"},{"name":"item_id"},{"default":1,"name":"qty","type":"integer"},{"doc":"Option choices as group:choice, side:salad, burger_mods:no_onions; a wine as size:bottle.","name":"choices","optional":true,"type":"array"},{"name":"note","optional":true},{"default":true,"doc":"Press Add to order once the choices are set.","name":"add","type":"boolean"}],"claims":["adding the","adding a","adding two"],"class":"reversible","doc":"Ring an item, open its sheet, set its choices and quantity (each ringed), and add it to the order.","id":"menu.item","objects":["order","item"]},{"args":[{"enum":["dining","bar"],"name":"outlet"},{"name":"item_id"}],"claims":["taking off the","removing the"],"class":"reversible","doc":"Ring an order line and take it off.","id":"cart.remove","objects":["order"]},{"args":[{"enum":["dining","bar"],"name":"outlet"},{"doc":"Extra tip percent: 0, 10, 15 or 20.","name":"tip","optional":true,"type":"integer"},{"enum":["room","cabana"],"name":"deliver_to","optional":true},{"doc":"Cabana number, 1 to 8.","name":"cabana","optional":true}],"claims":["opening your order"],"class":"navigate","doc":"Open the order sheet (lines, charges, delivery time) and set the tip and delivery place if given. The guest presses Place order.","id":"cart.open","objects":["order","cart","basket"]},{"args":[{"enum":["massage","facial","ritual","nails"],"name":"category","optional":true}],"claims":["opening the spa"],"class":"navigate","doc":"Open the spa menu, at a category.","id":"spa.open","objects":["spa","treatments"]},{"args":[{"name":"treatment_id"},{"doc":"YYYY-MM-DD.","name":"date","optional":true},{"doc":"any, female, male, or a therapist id.","name":"therapist","optional":true}],"claims":["checking the times","pulling up the times"],"class":"navigate","doc":"Open a treatment's booking sheet with its free times for a date and a therapist preference.","id":"spa.treatment","objects":["times","slots","availability"]},{"args":[{"name":"treatment_id"},{"name":"date"},{"doc":"HH:MM, 24 hour.","name":"time"},{"name":"therapist_id"}],"claims":["holding the","picking the"],"class":"reversible","doc":"Ring and pick a free time with a therapist on the treatment's sheet. The guest presses Book.","id":"spa.slot","objects":["slot","appointment","time"]},{"args":[{"name":"activity_id"},{"default":false,"name":"map","type":"boolean"}],"claims":["showing you on the map"],"class":"look","doc":"Ring an activity's card; with map, pin and ring its place on the resort map.","id":"activity.show","objects":["map"]},{"args":[{"name":"activity_id"},{"name":"date"},{"name":"time"},{"default":1,"name":"guests","type":"integer"}],"claims":["booking the","reserving the"],"class":"reversible","doc":"Open an activity's booking sheet with the date, time and guests set. The guest presses Book.","id":"activity.pick","objects":["booking","spot","tee time","court"]},{"args":[{"name":"headcount","optional":true,"type":"integer"},{"enum":["boardroom","u_shape","classroom","theatre","banquet"],"name":"layout","optional":true},{"name":"date","optional":true}],"claims":["finding a room"],"class":"navigate","doc":"Open meeting rooms with the rooms that fit a headcount and layout, and their availability on a date.","id":"meeting.filter","objects":["meeting rooms","rooms","halls"]},{"args":[{"name":"room_id"},{"name":"date"},{"enum":["morning","afternoon","full","hours"],"name":"block"},{"doc":"HH:MM, for block hours.","name":"start","optional":true},{"doc":"For block hours.","name":"hours","optional":true,"type":"integer"},{"name":"headcount","type":"integer"},{"enum":["boardroom","u_shape","classroom","theatre","banquet"],"name":"layout"},{"doc":"Catering ids: coffee, breakfast, lunch, snack.","name":"catering","optional":true,"type":"array"},{"doc":"AV add-on ids: mics, recording, tech.","name":"av","optional":true,"type":"array"}],"claims":["putting the booking together","setting up the booking"],"class":"reversible","doc":"Open a room's booking form with everything set, each field ringed, and the price. The guest presses Request booking.","id":"meeting.pick","objects":["booking","quote"]},{"args":[{"name":"visitor_id"},{"enum":["room","lobby"],"name":"meet","optional":true}],"claims":["opening the request"],"class":"reversible","doc":"Ring a pending visitor and open their request, with where to meet set. The guest presses Approve or Decline.","id":"visitor.open","objects":["visitor","request"]},{"args":[{"name":"name"},{"doc":"HH:MM, start of the arrival window.","name":"arrive_from"},{"doc":"HH:MM, end of the arrival window.","name":"arrive_to"},{"enum":["room","lobby"],"name":"meet","optional":true},{"name":"note","optional":true}],"claims":["adding your visitor"],"class":"reversible","doc":"Fill the expected visitor form. The guest presses Add visitor.","id":"visitor.expect","objects":["visitor","guest list"]},{"args":[{"enum":["housekeeping","maintenance","wakeup","valet","transport","lost_found"],"name":"kind"},{"doc":"housekeeping item ids: towels, pillows, toiletries, robes, crib, turndown, clean, dnd.","name":"items","optional":true,"type":"array"},{"doc":"maintenance issue id: ac, tv, plumbing, lights, door, other.","name":"issue","optional":true},{"doc":"transport option id: house-car, airport, taxi.","name":"option","optional":true},{"name":"date","optional":true},{"doc":"HH:MM.","name":"time","optional":true},{"doc":"Free text: what is wrong, where to, what was lost and where.","name":"details","optional":true},{"default":false,"doc":"Press Send, only after the guest said yes and when it costs nothing.","name":"send","type":"boolean"}],"claims":["sending that to","putting in the request","setting your wake-up call"],"class":"reversible","doc":"Open a front desk request with its fields filled, each ringed; with send, press Send.","id":"request.fill","objects":["request","wake-up call","towels","car"]}],"slices":[{"doc":"the last change on screen, by ids, as the app reports it","fields":[{"name":"page","optional":true},{"name":"scenario","optional":true},{"name":"step","optional":true},{"name":"field","optional":true},{"name":"value","optional":true},{"name":"id","optional":true},{"name":"outlet","optional":true},{"name":"qty","optional":true,"type":"integer"},{"name":"choices","optional":true,"type":"array"},{"name":"date","optional":true},{"name":"time","optional":true},{"name":"therapist","optional":true},{"name":"guests","optional":true,"type":"integer"},{"name":"room","optional":true},{"name":"kind","optional":true},{"name":"total","optional":true,"type":"number"},{"name":"label","optional":true}],"id":"stay"}],"stage":1}`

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
const SpecSHA256 = "eb0bd4926d2a85f340417c12d87d539967bcc51857462fde4a4b57e93dd6eb2a"

// GoArgs are the arguments of app.go.
type GoArgs struct {
	// A screen of the guest app: home, dining (in-room dining menu), bar (drinks menu), spa, activities (things to do and the resort map), meetings (meeting rooms), requests (front desk requests), visitors, stay (the reservation and room key), checkin, checkout, info (hotel information).
	Page GoPage `json:"page"`
}

// GoPage is a value of app.go's page.
type GoPage string

// The values of GoPage, in the spec's order.
const (
	GoPageHome       GoPage = "home"
	GoPageDining     GoPage = "dining"
	GoPageBar        GoPage = "bar"
	GoPageSpa        GoPage = "spa"
	GoPageActivities GoPage = "activities"
	GoPageMeetings   GoPage = "meetings"
	GoPageRequests   GoPage = "requests"
	GoPageVisitors   GoPage = "visitors"
	GoPageStay       GoPage = "stay"
	GoPageCheckin    GoPage = "checkin"
	GoPageCheckout   GoPage = "checkout"
	GoPageInfo       GoPage = "info"
)

// JSONSchemaEnum returns the values of GoPage, in the spec's order
// (voqalize.JSONSchema reads it).
func (GoPage) JSONSchemaEnum() []any {
	return []any{"home", "dining", "bar", "spa", "activities", "meetings", "requests", "visitors", "stay", "checkin", "checkout", "info"}
}

// AppShowArgs are the arguments of app.show.
type AppShowArgs struct {
	// Something on the screen by the name it shows: an item, a treatment, a room, a charge, the total, the key.
	Target string `json:"target"`
}

// CloseArgs are the arguments of sheet.close, which takes none.
type CloseArgs struct{}

// InfoOpenArgs are the arguments of info.open.
type InfoOpenArgs struct {
	Topic InfoOpenTopic `json:"topic"`
}

// InfoOpenTopic is a value of info.open's topic.
type InfoOpenTopic string

// The values of InfoOpenTopic, in the spec's order.
const (
	InfoOpenTopicCheckin       InfoOpenTopic = "checkin"
	InfoOpenTopicHouseRules    InfoOpenTopic = "house_rules"
	InfoOpenTopicQuiet         InfoOpenTopic = "quiet"
	InfoOpenTopicPets          InfoOpenTopic = "pets"
	InfoOpenTopicSmoking       InfoOpenTopic = "smoking"
	InfoOpenTopicPools         InfoOpenTopic = "pools"
	InfoOpenTopicWifi          InfoOpenTopic = "wifi"
	InfoOpenTopicParking       InfoOpenTopic = "parking"
	InfoOpenTopicDiningHours   InfoOpenTopic = "dining_hours"
	InfoOpenTopicFitness       InfoOpenTopic = "fitness"
	InfoOpenTopicAccessibility InfoOpenTopic = "accessibility"
	InfoOpenTopicContact       InfoOpenTopic = "contact"
)

// JSONSchemaEnum returns the values of InfoOpenTopic, in the spec's order
// (voqalize.JSONSchema reads it).
func (InfoOpenTopic) JSONSchemaEnum() []any {
	return []any{"checkin", "house_rules", "quiet", "pets", "smoking", "pools", "wifi", "parking", "dining_hours", "fitness", "accessibility", "contact"}
}

// CheckinOpenArgs are the arguments of checkin.open.
type CheckinOpenArgs struct {
	// Left out, it is "reservation".
	Step *CheckinOpenStep `json:"step,omitempty"`
}

// CheckinOpenStep is a value of checkin.open's step.
type CheckinOpenStep string

// The values of CheckinOpenStep, in the spec's order.
const (
	CheckinOpenStepReservation CheckinOpenStep = "reservation"
	CheckinOpenStepId          CheckinOpenStep = "id"
	CheckinOpenStepRoom        CheckinOpenStep = "room"
	CheckinOpenStepEarly       CheckinOpenStep = "early"
	CheckinOpenStepReview      CheckinOpenStep = "review"
)

// JSONSchemaEnum returns the values of CheckinOpenStep, in the spec's order
// (voqalize.JSONSchema reads it).
func (CheckinOpenStep) JSONSchemaEnum() []any {
	return []any{"reservation", "id", "room", "early", "review"}
}

// ConfirmArgs are the arguments of checkin.confirm, which takes none.
type ConfirmArgs struct{}

// PrefsArgs are the arguments of checkin.prefs.
type PrefsArgs struct {
	// Optional: it may be left out (nil).
	Arrival *PrefsArrival `json:"arrival,omitempty"`
	// Optional: it may be left out (nil).
	Floor *PrefsFloor `json:"floor,omitempty"`
	// Optional: it may be left out (nil).
	Bed *PrefsBed `json:"bed,omitempty"`
	// Optional: it may be left out (nil).
	Quiet *PrefsQuiet `json:"quiet,omitempty"`
}

// PrefsArrival is a value of checkin.prefs's arrival.
type PrefsArrival string

// The values of PrefsArrival, in the spec's order.
const (
	PrefsArrivalNow  PrefsArrival = "now"
	PrefsArrival1500 PrefsArrival = "15:00"
	PrefsArrival1600 PrefsArrival = "16:00"
	PrefsArrival1700 PrefsArrival = "17:00"
	PrefsArrival1900 PrefsArrival = "19:00"
)

// JSONSchemaEnum returns the values of PrefsArrival, in the spec's order
// (voqalize.JSONSchema reads it).
func (PrefsArrival) JSONSchemaEnum() []any { return []any{"now", "15:00", "16:00", "17:00", "19:00"} }

// PrefsFloor is a value of checkin.prefs's floor.
type PrefsFloor string

// The values of PrefsFloor, in the spec's order.
const (
	PrefsFloorHigh PrefsFloor = "high"
	PrefsFloorLow  PrefsFloor = "low"
	PrefsFloorAny  PrefsFloor = "any"
)

// JSONSchemaEnum returns the values of PrefsFloor, in the spec's order
// (voqalize.JSONSchema reads it).
func (PrefsFloor) JSONSchemaEnum() []any { return []any{"high", "low", "any"} }

// PrefsBed is a value of checkin.prefs's bed.
type PrefsBed string

// The values of PrefsBed, in the spec's order.
const (
	PrefsBedKing   PrefsBed = "king"
	PrefsBedQueens PrefsBed = "queens"
)

// JSONSchemaEnum returns the values of PrefsBed, in the spec's order
// (voqalize.JSONSchema reads it).
func (PrefsBed) JSONSchemaEnum() []any { return []any{"king", "queens"} }

// PrefsQuiet is a value of checkin.prefs's quiet.
type PrefsQuiet string

// The values of PrefsQuiet, in the spec's order.
const (
	PrefsQuietYes PrefsQuiet = "yes"
	PrefsQuietNo  PrefsQuiet = "no"
)

// JSONSchemaEnum returns the values of PrefsQuiet, in the spec's order
// (voqalize.JSONSchema reads it).
func (PrefsQuiet) JSONSchemaEnum() []any { return []any{"yes", "no"} }

// EarlyArgs are the arguments of checkin.early.
type EarlyArgs struct {
	Want EarlyWant `json:"want"`
}

// EarlyWant is a value of checkin.early's want.
type EarlyWant string

// The values of EarlyWant, in the spec's order.
const (
	EarlyWantYes EarlyWant = "yes"
	EarlyWantNo  EarlyWant = "no"
)

// JSONSchemaEnum returns the values of EarlyWant, in the spec's order
// (voqalize.JSONSchema reads it).
func (EarlyWant) JSONSchemaEnum() []any { return []any{"yes", "no"} }

// CheckoutOpenArgs are the arguments of checkout.open.
type CheckoutOpenArgs struct {
	// Left out, it is "folio".
	Part *CheckoutOpenPart `json:"part,omitempty"`
}

// CheckoutOpenPart is a value of checkout.open's part.
type CheckoutOpenPart string

// The values of CheckoutOpenPart, in the spec's order.
const (
	CheckoutOpenPartFolio   CheckoutOpenPart = "folio"
	CheckoutOpenPartLate    CheckoutOpenPart = "late"
	CheckoutOpenPartExpress CheckoutOpenPart = "express"
)

// JSONSchemaEnum returns the values of CheckoutOpenPart, in the spec's order
// (voqalize.JSONSchema reads it).
func (CheckoutOpenPart) JSONSchemaEnum() []any { return []any{"folio", "late", "express"} }

// DisputeArgs are the arguments of folio.dispute.
type DisputeArgs struct {
	// A folio line id: minibar-1124, spa-1123.
	LineId string `json:"line_id"`
	// What the guest says is wrong, in their words.
	Reason string `json:"reason"`
	// Press Send, only after the guest said yes to sending it.
	//
	// Left out, it is false.
	Send *bool `json:"send,omitempty"`
}

// LatePickArgs are the arguments of late.pick.
type LatePickArgs struct {
	Time LatePickTime `json:"time"`
}

// LatePickTime is a value of late.pick's time.
type LatePickTime string

// The values of LatePickTime, in the spec's order.
const (
	LatePickTime1200 LatePickTime = "12:00"
	LatePickTime1300 LatePickTime = "13:00"
	LatePickTime1400 LatePickTime = "14:00"
	LatePickTime1600 LatePickTime = "16:00"
)

// JSONSchemaEnum returns the values of LatePickTime, in the spec's order
// (voqalize.JSONSchema reads it).
func (LatePickTime) JSONSchemaEnum() []any { return []any{"12:00", "13:00", "14:00", "16:00"} }

// MenuOpenArgs are the arguments of menu.open.
type MenuOpenArgs struct {
	Outlet MenuOpenOutlet `json:"outlet"`
	// dining: breakfast, all_day, late_night. bar: cocktails, beer, wine, zero_proof, bites.
	//
	// Optional: it may be left out (nil).
	Section *string `json:"section,omitempty"`
}

// MenuOpenOutlet is a value of menu.open's outlet.
type MenuOpenOutlet string

// The values of MenuOpenOutlet, in the spec's order.
const (
	MenuOpenOutletDining MenuOpenOutlet = "dining"
	MenuOpenOutletBar    MenuOpenOutlet = "bar"
)

// JSONSchemaEnum returns the values of MenuOpenOutlet, in the spec's order
// (voqalize.JSONSchema reads it).
func (MenuOpenOutlet) JSONSchemaEnum() []any { return []any{"dining", "bar"} }

// ItemArgs are the arguments of menu.item.
type ItemArgs struct {
	Outlet ItemOutlet `json:"outlet"`
	ItemId string     `json:"item_id"`
	// Left out, it is 1.
	Qty *int64 `json:"qty,omitempty"`
	// Option choices as group:choice, side:salad, burger_mods:no_onions; a wine as size:bottle.
	//
	// Optional: it may be left out (nil).
	Choices []string `json:"choices,omitempty"`
	// Optional: it may be left out (nil).
	Note *string `json:"note,omitempty"`
	// Press Add to order once the choices are set.
	//
	// Left out, it is true.
	Add *bool `json:"add,omitempty"`
}

// ItemOutlet is a value of menu.item's outlet.
type ItemOutlet string

// The values of ItemOutlet, in the spec's order.
const (
	ItemOutletDining ItemOutlet = "dining"
	ItemOutletBar    ItemOutlet = "bar"
)

// JSONSchemaEnum returns the values of ItemOutlet, in the spec's order
// (voqalize.JSONSchema reads it).
func (ItemOutlet) JSONSchemaEnum() []any { return []any{"dining", "bar"} }

// RemoveArgs are the arguments of cart.remove.
type RemoveArgs struct {
	Outlet RemoveOutlet `json:"outlet"`
	ItemId string       `json:"item_id"`
}

// RemoveOutlet is a value of cart.remove's outlet.
type RemoveOutlet string

// The values of RemoveOutlet, in the spec's order.
const (
	RemoveOutletDining RemoveOutlet = "dining"
	RemoveOutletBar    RemoveOutlet = "bar"
)

// JSONSchemaEnum returns the values of RemoveOutlet, in the spec's order
// (voqalize.JSONSchema reads it).
func (RemoveOutlet) JSONSchemaEnum() []any { return []any{"dining", "bar"} }

// CartOpenArgs are the arguments of cart.open.
type CartOpenArgs struct {
	Outlet CartOpenOutlet `json:"outlet"`
	// Extra tip percent: 0, 10, 15 or 20.
	//
	// Optional: it may be left out (nil).
	Tip *int64 `json:"tip,omitempty"`
	// Optional: it may be left out (nil).
	DeliverTo *CartOpenDeliverTo `json:"deliver_to,omitempty"`
	// Cabana number, 1 to 8.
	//
	// Optional: it may be left out (nil).
	Cabana *string `json:"cabana,omitempty"`
}

// CartOpenOutlet is a value of cart.open's outlet.
type CartOpenOutlet string

// The values of CartOpenOutlet, in the spec's order.
const (
	CartOpenOutletDining CartOpenOutlet = "dining"
	CartOpenOutletBar    CartOpenOutlet = "bar"
)

// JSONSchemaEnum returns the values of CartOpenOutlet, in the spec's order
// (voqalize.JSONSchema reads it).
func (CartOpenOutlet) JSONSchemaEnum() []any { return []any{"dining", "bar"} }

// CartOpenDeliverTo is a value of cart.open's deliver_to.
type CartOpenDeliverTo string

// The values of CartOpenDeliverTo, in the spec's order.
const (
	CartOpenDeliverToRoom   CartOpenDeliverTo = "room"
	CartOpenDeliverToCabana CartOpenDeliverTo = "cabana"
)

// JSONSchemaEnum returns the values of CartOpenDeliverTo, in the spec's order
// (voqalize.JSONSchema reads it).
func (CartOpenDeliverTo) JSONSchemaEnum() []any { return []any{"room", "cabana"} }

// SpaOpenArgs are the arguments of spa.open.
type SpaOpenArgs struct {
	// Optional: it may be left out (nil).
	Category *SpaOpenCategory `json:"category,omitempty"`
}

// SpaOpenCategory is a value of spa.open's category.
type SpaOpenCategory string

// The values of SpaOpenCategory, in the spec's order.
const (
	SpaOpenCategoryMassage SpaOpenCategory = "massage"
	SpaOpenCategoryFacial  SpaOpenCategory = "facial"
	SpaOpenCategoryRitual  SpaOpenCategory = "ritual"
	SpaOpenCategoryNails   SpaOpenCategory = "nails"
)

// JSONSchemaEnum returns the values of SpaOpenCategory, in the spec's order
// (voqalize.JSONSchema reads it).
func (SpaOpenCategory) JSONSchemaEnum() []any { return []any{"massage", "facial", "ritual", "nails"} }

// TreatmentArgs are the arguments of spa.treatment.
type TreatmentArgs struct {
	TreatmentId string `json:"treatment_id"`
	// YYYY-MM-DD.
	//
	// Optional: it may be left out (nil).
	Date *string `json:"date,omitempty"`
	// any, female, male, or a therapist id.
	//
	// Optional: it may be left out (nil).
	Therapist *string `json:"therapist,omitempty"`
}

// SlotArgs are the arguments of spa.slot.
type SlotArgs struct {
	TreatmentId string `json:"treatment_id"`
	Date        string `json:"date"`
	// HH:MM, 24 hour.
	Time        string `json:"time"`
	TherapistId string `json:"therapist_id"`
}

// ActivityShowArgs are the arguments of activity.show.
type ActivityShowArgs struct {
	ActivityId string `json:"activity_id"`
	// Left out, it is false.
	Map *bool `json:"map,omitempty"`
}

// ActivityPickArgs are the arguments of activity.pick.
type ActivityPickArgs struct {
	ActivityId string `json:"activity_id"`
	Date       string `json:"date"`
	Time       string `json:"time"`
	// Left out, it is 1.
	Guests *int64 `json:"guests,omitempty"`
}

// FilterArgs are the arguments of meeting.filter.
type FilterArgs struct {
	// Optional: it may be left out (nil).
	Headcount *int64 `json:"headcount,omitempty"`
	// Optional: it may be left out (nil).
	Layout *FilterLayout `json:"layout,omitempty"`
	// Optional: it may be left out (nil).
	Date *string `json:"date,omitempty"`
}

// FilterLayout is a value of meeting.filter's layout.
type FilterLayout string

// The values of FilterLayout, in the spec's order.
const (
	FilterLayoutBoardroom FilterLayout = "boardroom"
	FilterLayoutUShape    FilterLayout = "u_shape"
	FilterLayoutClassroom FilterLayout = "classroom"
	FilterLayoutTheatre   FilterLayout = "theatre"
	FilterLayoutBanquet   FilterLayout = "banquet"
)

// JSONSchemaEnum returns the values of FilterLayout, in the spec's order
// (voqalize.JSONSchema reads it).
func (FilterLayout) JSONSchemaEnum() []any {
	return []any{"boardroom", "u_shape", "classroom", "theatre", "banquet"}
}

// MeetingPickArgs are the arguments of meeting.pick.
type MeetingPickArgs struct {
	RoomId string           `json:"room_id"`
	Date   string           `json:"date"`
	Block  MeetingPickBlock `json:"block"`
	// HH:MM, for block hours.
	//
	// Optional: it may be left out (nil).
	Start *string `json:"start,omitempty"`
	// For block hours.
	//
	// Optional: it may be left out (nil).
	Hours     *int64            `json:"hours,omitempty"`
	Headcount int64             `json:"headcount"`
	Layout    MeetingPickLayout `json:"layout"`
	// Catering ids: coffee, breakfast, lunch, snack.
	//
	// Optional: it may be left out (nil).
	Catering []string `json:"catering,omitempty"`
	// AV add-on ids: mics, recording, tech.
	//
	// Optional: it may be left out (nil).
	Av []string `json:"av,omitempty"`
}

// MeetingPickBlock is a value of meeting.pick's block.
type MeetingPickBlock string

// The values of MeetingPickBlock, in the spec's order.
const (
	MeetingPickBlockMorning   MeetingPickBlock = "morning"
	MeetingPickBlockAfternoon MeetingPickBlock = "afternoon"
	MeetingPickBlockFull      MeetingPickBlock = "full"
	MeetingPickBlockHours     MeetingPickBlock = "hours"
)

// JSONSchemaEnum returns the values of MeetingPickBlock, in the spec's order
// (voqalize.JSONSchema reads it).
func (MeetingPickBlock) JSONSchemaEnum() []any { return []any{"morning", "afternoon", "full", "hours"} }

// MeetingPickLayout is a value of meeting.pick's layout.
type MeetingPickLayout string

// The values of MeetingPickLayout, in the spec's order.
const (
	MeetingPickLayoutBoardroom MeetingPickLayout = "boardroom"
	MeetingPickLayoutUShape    MeetingPickLayout = "u_shape"
	MeetingPickLayoutClassroom MeetingPickLayout = "classroom"
	MeetingPickLayoutTheatre   MeetingPickLayout = "theatre"
	MeetingPickLayoutBanquet   MeetingPickLayout = "banquet"
)

// JSONSchemaEnum returns the values of MeetingPickLayout, in the spec's order
// (voqalize.JSONSchema reads it).
func (MeetingPickLayout) JSONSchemaEnum() []any {
	return []any{"boardroom", "u_shape", "classroom", "theatre", "banquet"}
}

// VisitorOpenArgs are the arguments of visitor.open.
type VisitorOpenArgs struct {
	VisitorId string `json:"visitor_id"`
	// Optional: it may be left out (nil).
	Meet *VisitorOpenMeet `json:"meet,omitempty"`
}

// VisitorOpenMeet is a value of visitor.open's meet.
type VisitorOpenMeet string

// The values of VisitorOpenMeet, in the spec's order.
const (
	VisitorOpenMeetRoom  VisitorOpenMeet = "room"
	VisitorOpenMeetLobby VisitorOpenMeet = "lobby"
)

// JSONSchemaEnum returns the values of VisitorOpenMeet, in the spec's order
// (voqalize.JSONSchema reads it).
func (VisitorOpenMeet) JSONSchemaEnum() []any { return []any{"room", "lobby"} }

// ExpectArgs are the arguments of visitor.expect.
type ExpectArgs struct {
	Name string `json:"name"`
	// HH:MM, start of the arrival window.
	ArriveFrom string `json:"arrive_from"`
	// HH:MM, end of the arrival window.
	ArriveTo string `json:"arrive_to"`
	// Optional: it may be left out (nil).
	Meet *ExpectMeet `json:"meet,omitempty"`
	// Optional: it may be left out (nil).
	Note *string `json:"note,omitempty"`
}

// ExpectMeet is a value of visitor.expect's meet.
type ExpectMeet string

// The values of ExpectMeet, in the spec's order.
const (
	ExpectMeetRoom  ExpectMeet = "room"
	ExpectMeetLobby ExpectMeet = "lobby"
)

// JSONSchemaEnum returns the values of ExpectMeet, in the spec's order
// (voqalize.JSONSchema reads it).
func (ExpectMeet) JSONSchemaEnum() []any { return []any{"room", "lobby"} }

// FillArgs are the arguments of request.fill.
type FillArgs struct {
	Kind FillKind `json:"kind"`
	// housekeeping item ids: towels, pillows, toiletries, robes, crib, turndown, clean, dnd.
	//
	// Optional: it may be left out (nil).
	Items []string `json:"items,omitempty"`
	// maintenance issue id: ac, tv, plumbing, lights, door, other.
	//
	// Optional: it may be left out (nil).
	Issue *string `json:"issue,omitempty"`
	// transport option id: house-car, airport, taxi.
	//
	// Optional: it may be left out (nil).
	Option *string `json:"option,omitempty"`
	// Optional: it may be left out (nil).
	Date *string `json:"date,omitempty"`
	// HH:MM.
	//
	// Optional: it may be left out (nil).
	Time *string `json:"time,omitempty"`
	// Free text: what is wrong, where to, what was lost and where.
	//
	// Optional: it may be left out (nil).
	Details *string `json:"details,omitempty"`
	// Press Send, only after the guest said yes and when it costs nothing.
	//
	// Left out, it is false.
	Send *bool `json:"send,omitempty"`
}

// FillKind is a value of request.fill's kind.
type FillKind string

// The values of FillKind, in the spec's order.
const (
	FillKindHousekeeping FillKind = "housekeeping"
	FillKindMaintenance  FillKind = "maintenance"
	FillKindWakeup       FillKind = "wakeup"
	FillKindValet        FillKind = "valet"
	FillKindTransport    FillKind = "transport"
	FillKindLostFound    FillKind = "lost_found"
)

// JSONSchemaEnum returns the values of FillKind, in the spec's order
// (voqalize.JSONSchema reads it).
func (FillKind) JSONSchemaEnum() []any {
	return []any{"housekeeping", "maintenance", "wakeup", "valet", "transport", "lost_found"}
}

// Go is the move app.go.
//
// Go to a screen of the app, ringing its tab first.
var Go = stage.Move{
	ID:      "app.go",
	Verb:    "go",
	Class:   stage.MoveClassNavigate,
	Args:    []string{"page"},
	Say:     "{go: spa} at the start of the sentence that takes them to another screen: home, dining, bar, spa, activities, meetings, requests, visitors, stay, checkin, checkout or info.",
	Claims:  []string{"taking you to", "opening the", "pulling up the"},
	Objects: []string{"menu", "spa", "activities", "meeting rooms", "requests", "visitors", "folio", "check-in"},
}

// AppShow is the move app.show.
//
// Scroll to a named thing on the screen and ring it. Changes nothing.
var AppShow = stage.Move{
	ID:    "app.show",
	Verb:  "show",
	Class: stage.MoveClassLook,
	Args:  []string{"target"},
	Say:   "{show: total} right before the sentence about something on screen, to ring it: an item or a charge by name, the total, a time slot, the key.",
}

// Close is the move sheet.close.
//
// Close the sheet that is open over the screen.
var Close = stage.Move{
	ID:      "sheet.close",
	Class:   stage.MoveClassReversible,
	Claims:  []string{"closing that"},
	Objects: []string{"sheet"},
}

// InfoOpen is the move info.open.
//
// Open hotel information at one section, expanded and ringed.
var InfoOpen = stage.Move{
	ID:      "info.open",
	Class:   stage.MoveClassNavigate,
	Args:    []string{"topic"},
	Claims:  []string{"opening the policy"},
	Objects: []string{"policy", "house rules", "information"},
}

// CheckinOpen is the move checkin.open.
//
// Open the check-in flow at a step it has reached (an earlier one is fine; a later one is refused with what is missing).
var CheckinOpen = stage.Move{
	ID:      "checkin.open",
	Class:   stage.MoveClassNavigate,
	Args:    []string{"step"},
	Claims:  []string{"starting your check-in", "opening check-in"},
	Objects: []string{"check-in"},
}

// Confirm is the move checkin.confirm.
//
// Ring and press "Yes, that's my reservation" on the first step, after the guest said it is theirs.
var Confirm = stage.Move{
	ID:      "checkin.confirm",
	Class:   stage.MoveClassReversible,
	Claims:  []string{"confirming your reservation"},
	Objects: []string{"reservation"},
}

// Prefs is the move checkin.prefs.
//
// On the room step, ring and set each preference that is given.
var Prefs = stage.Move{
	ID:      "checkin.prefs",
	Class:   stage.MoveClassReversible,
	Args:    []string{"arrival", "floor", "bed", "quiet"},
	Claims:  []string{"setting your arrival", "noting your preferences"},
	Objects: []string{"arrival time", "preferences", "floor"},
}

// Early is the move checkin.early.
//
// On the early check-in step, ring and choose whether to take the room now for the fee.
var Early = stage.Move{
	ID:      "checkin.early",
	Class:   stage.MoveClassReversible,
	Args:    []string{"want"},
	Claims:  []string{"adding early check-in"},
	Objects: []string{"early check-in"},
}

// CheckoutOpen is the move checkout.open.
//
// Open check-out at the folio, the late check-out options or the express check-out review.
var CheckoutOpen = stage.Move{
	ID:      "checkout.open",
	Class:   stage.MoveClassNavigate,
	Args:    []string{"part"},
	Claims:  []string{"opening your bill", "pulling up your folio"},
	Objects: []string{"bill", "folio", "charges", "late check-out", "check-out"},
}

// Dispute is the move folio.dispute.
//
// Ring a folio line and open its question form with the reason filled; with send, press Send to the front desk.
var Dispute = stage.Move{
	ID:      "folio.dispute",
	Class:   stage.MoveClassReversible,
	Args:    []string{"line_id", "reason", "send"},
	Claims:  []string{"flagging that charge", "questioning that charge"},
	Objects: []string{"charge", "dispute"},
}

// LatePick is the move late.pick.
//
// Ring and select a late check-out option. The guest presses Request.
var LatePick = stage.Move{
	ID:      "late.pick",
	Class:   stage.MoveClassReversible,
	Args:    []string{"time"},
	Claims:  []string{"picking the late check-out"},
	Objects: []string{"late check-out"},
}

// MenuOpen is the move menu.open.
//
// Open the in-room dining or drinks menu at a section, its tab ringed.
var MenuOpen = stage.Move{
	ID:      "menu.open",
	Class:   stage.MoveClassNavigate,
	Args:    []string{"outlet", "section"},
	Claims:  []string{"opening the menu", "pulling up the menu"},
	Objects: []string{"menu", "drinks", "breakfast", "cocktails", "wine"},
}

// Item is the move menu.item.
//
// Ring an item, open its sheet, set its choices and quantity (each ringed), and add it to the order.
var Item = stage.Move{
	ID:      "menu.item",
	Class:   stage.MoveClassReversible,
	Args:    []string{"outlet", "item_id", "qty", "choices", "note", "add"},
	Claims:  []string{"adding the", "adding a", "adding two"},
	Objects: []string{"order", "item"},
}

// Remove is the move cart.remove.
//
// Ring an order line and take it off.
var Remove = stage.Move{
	ID:      "cart.remove",
	Class:   stage.MoveClassReversible,
	Args:    []string{"outlet", "item_id"},
	Claims:  []string{"taking off the", "removing the"},
	Objects: []string{"order"},
}

// CartOpen is the move cart.open.
//
// Open the order sheet (lines, charges, delivery time) and set the tip and delivery place if given. The guest presses Place order.
var CartOpen = stage.Move{
	ID:      "cart.open",
	Class:   stage.MoveClassNavigate,
	Args:    []string{"outlet", "tip", "deliver_to", "cabana"},
	Claims:  []string{"opening your order"},
	Objects: []string{"order", "cart", "basket"},
}

// SpaOpen is the move spa.open.
//
// Open the spa menu, at a category.
var SpaOpen = stage.Move{
	ID:      "spa.open",
	Class:   stage.MoveClassNavigate,
	Args:    []string{"category"},
	Claims:  []string{"opening the spa"},
	Objects: []string{"spa", "treatments"},
}

// Treatment is the move spa.treatment.
//
// Open a treatment's booking sheet with its free times for a date and a therapist preference.
var Treatment = stage.Move{
	ID:      "spa.treatment",
	Class:   stage.MoveClassNavigate,
	Args:    []string{"treatment_id", "date", "therapist"},
	Claims:  []string{"checking the times", "pulling up the times"},
	Objects: []string{"times", "slots", "availability"},
}

// Slot is the move spa.slot.
//
// Ring and pick a free time with a therapist on the treatment's sheet. The guest presses Book.
var Slot = stage.Move{
	ID:      "spa.slot",
	Class:   stage.MoveClassReversible,
	Args:    []string{"treatment_id", "date", "time", "therapist_id"},
	Claims:  []string{"holding the", "picking the"},
	Objects: []string{"slot", "appointment", "time"},
}

// ActivityShow is the move activity.show.
//
// Ring an activity's card; with map, pin and ring its place on the resort map.
var ActivityShow = stage.Move{
	ID:      "activity.show",
	Class:   stage.MoveClassLook,
	Args:    []string{"activity_id", "map"},
	Claims:  []string{"showing you on the map"},
	Objects: []string{"map"},
}

// ActivityPick is the move activity.pick.
//
// Open an activity's booking sheet with the date, time and guests set. The guest presses Book.
var ActivityPick = stage.Move{
	ID:      "activity.pick",
	Class:   stage.MoveClassReversible,
	Args:    []string{"activity_id", "date", "time", "guests"},
	Claims:  []string{"booking the", "reserving the"},
	Objects: []string{"booking", "spot", "tee time", "court"},
}

// Filter is the move meeting.filter.
//
// Open meeting rooms with the rooms that fit a headcount and layout, and their availability on a date.
var Filter = stage.Move{
	ID:      "meeting.filter",
	Class:   stage.MoveClassNavigate,
	Args:    []string{"headcount", "layout", "date"},
	Claims:  []string{"finding a room"},
	Objects: []string{"meeting rooms", "rooms", "halls"},
}

// MeetingPick is the move meeting.pick.
//
// Open a room's booking form with everything set, each field ringed, and the price. The guest presses Request booking.
var MeetingPick = stage.Move{
	ID:      "meeting.pick",
	Class:   stage.MoveClassReversible,
	Args:    []string{"room_id", "date", "block", "start", "hours", "headcount", "layout", "catering", "av"},
	Claims:  []string{"putting the booking together", "setting up the booking"},
	Objects: []string{"booking", "quote"},
}

// VisitorOpen is the move visitor.open.
//
// Ring a pending visitor and open their request, with where to meet set. The guest presses Approve or Decline.
var VisitorOpen = stage.Move{
	ID:      "visitor.open",
	Class:   stage.MoveClassReversible,
	Args:    []string{"visitor_id", "meet"},
	Claims:  []string{"opening the request"},
	Objects: []string{"visitor", "request"},
}

// Expect is the move visitor.expect.
//
// Fill the expected visitor form. The guest presses Add visitor.
var Expect = stage.Move{
	ID:      "visitor.expect",
	Class:   stage.MoveClassReversible,
	Args:    []string{"name", "arrive_from", "arrive_to", "meet", "note"},
	Claims:  []string{"adding your visitor"},
	Objects: []string{"visitor", "guest list"},
}

// Fill is the move request.fill.
//
// Open a front desk request with its fields filled, each ringed; with send, press Send.
var Fill = stage.Move{
	ID:      "request.fill",
	Class:   stage.MoveClassReversible,
	Args:    []string{"kind", "items", "issue", "option", "date", "time", "details", "send"},
	Claims:  []string{"sending that to", "putting in the request", "setting your wake-up call"},
	Objects: []string{"request", "wake-up call", "towels", "car"},
}

// Moves are the spec's moves, as the director runs them.
var Moves = func() *stage.MoveSet {
	s, err := stage.NewMoveSet(Go, AppShow, Close, InfoOpen, CheckinOpen, Confirm, Prefs, Early, CheckoutOpen, Dispute, LatePick, MenuOpen, Item, Remove, CartOpen, SpaOpen, Treatment, Slot, ActivityShow, ActivityPick, Filter, MeetingPick, VisitorOpen, Expect, Fill)
	if err != nil {
		panic(err)
	}
	return s
}()

// PromptLines are the line each cue is taught with, in the spec's order.
var PromptLines = []string{
	"{go: spa} at the start of the sentence that takes them to another screen: home, dining, bar, spa, activities, meetings, requests, visitors, stay, checkin, checkout or info.",
	"{show: total} right before the sentence about something on screen, to ring it: an item or a charge by name, the total, a time slot, the key.",
}

// SliceID is a slice of the page's state a read may name.
type SliceID string

// The slices of the page's state, in the spec's order.
const (
	// stay: the last change on screen, by ids, as the app reports it
	SliceStay SliceID = "stay"
)

// JSONSchemaEnum returns the slices' ids, in the spec's order
// (voqalize.JSONSchema reads it).
func (SliceID) JSONSchemaEnum() []any { return []any{"stay"} }

// ReadRequest is what the read tool takes: the slice to read, from the brain's
// mirror.
type ReadRequest struct {
	// Slice is which part of their screen to read. stay: the last change on screen, by ids, as the app reports it
	Slice SliceID `json:"slice" jsonschema:"Which part of their screen to read. stay: the last change on screen, by ids, as the app reports it."`
}

// JSONSchemaDescription is what the model reads about the request
// (voqalize.JSONSchema reads it).
func (ReadRequest) JSONSchemaDescription() string {
	return "What the read tool takes: the slice to read, from the brain's mirror."
}
