package realtycrm

// The closed sets of values, as the app sends and reads them. JSONSchemaEnum lists each for
// the model, and holds the app's events and the model's arguments to it. What Priya says
// for a value is in labels.

// Deal is what a lead wants to do.
type Deal string

// JSONSchemaEnum lists them.
func (Deal) JSONSchemaEnum() []any { return []any{"buy", "rent"} }

// Listing is how a property is offered.
type Listing string

// JSONSchemaEnum lists them.
func (Listing) JSONSchemaEnum() []any { return []any{"sale", "rent"} }

// PropertyType is the sort of property.
type PropertyType string

// JSONSchemaEnum lists them.
func (PropertyType) JSONSchemaEnum() []any {
	return []any{"apartment", "villa", "independent_house", "plot", "commercial"}
}

// Bhk is the size of a home, in bedrooms.
type Bhk string

// JSONSchemaEnum lists them.
func (Bhk) JSONSchemaEnum() []any { return []any{"1rk", "1bhk", "2bhk", "3bhk", "4bhk", "5bhk_plus"} }

// City is a city the brokerage works in.
type City string

// JSONSchemaEnum lists them.
func (City) JSONSchemaEnum() []any {
	return []any{"bengaluru", "mumbai", "pune", "hyderabad", "chennai", "delhi_ncr", "kolkata", "ahmedabad"}
}

// Source is where a lead came from.
type Source string

// JSONSchemaEnum lists them.
func (Source) JSONSchemaEnum() []any {
	return []any{"website", "99acres", "magicbricks", "housing", "walk_in", "referral", "facebook", "google_ads", "channel_partner"}
}

// LeadStatus is how far a lead has come.
type LeadStatus string

// JSONSchemaEnum lists them.
func (LeadStatus) JSONSchemaEnum() []any {
	return []any{"new", "contacted", "site_visit_scheduled", "site_visit_done", "negotiation", "booked", "lost"}
}

// Possession is when a property can be moved into.
type Possession string

// JSONSchemaEnum lists them.
func (Possession) JSONSchemaEnum() []any { return []any{"ready", "under_construction"} }

// WantedPossession is a lead's wish for that.
type WantedPossession string

// JSONSchemaEnum lists them.
func (WantedPossession) JSONSchemaEnum() []any { return []any{"ready", "under_construction", "any"} }

// Purpose is what a lead buys for.
type Purpose string

// JSONSchemaEnum lists them.
func (Purpose) JSONSchemaEnum() []any { return []any{"self_use", "investment"} }

// Facing is the way a property looks.
type Facing string

// JSONSchemaEnum lists them.
func (Facing) JSONSchemaEnum() []any {
	return []any{"east", "west", "north", "south", "north_east", "north_west", "south_east", "south_west"}
}

// Furnishing is how much of the furniture is in.
type Furnishing string

// JSONSchemaEnum lists them.
func (Furnishing) JSONSchemaEnum() []any {
	return []any{"unfurnished", "semi_furnished", "fully_furnished"}
}

// Amenity is what a building offers.
type Amenity string

// JSONSchemaEnum lists them.
func (Amenity) JSONSchemaEnum() []any {
	return []any{"lift", "power_backup", "covered_parking", "gym", "swimming_pool", "clubhouse", "security", "play_area", "garden"}
}

// PropertyStatus is whether a property can still be had.
type PropertyStatus string

// JSONSchemaEnum lists them.
func (PropertyStatus) JSONSchemaEnum() []any { return []any{"available", "on_hold", "sold", "rented"} }

// Kind is one of the two sorts of record.
type Kind string

const (
	Lead     Kind = "lead"
	Property Kind = "property"
)

// JSONSchemaEnum lists them.
func (Kind) JSONSchemaEnum() []any { return []any{"lead", "property"} }

// List is a screen that lists records.
type List string

const (
	Leads      List = "leads"
	Properties List = "properties"
)

// JSONSchemaEnum lists them.
func (List) JSONSchemaEnum() []any { return []any{"leads", "properties"} }

// Screen is a screen of the app: a list, or the form of one record.
type Screen string

const (
	LeadList     Screen = "leads"
	LeadForm     Screen = "lead"
	PropertyList Screen = "properties"
	PropertyForm Screen = "property"
)

// JSONSchemaEnum lists them.
func (Screen) JSONSchemaEnum() []any { return []any{"leads", "lead", "properties", "property"} }

// labels are what Priya says for a value that would read badly.
var labels = map[string]string{
	"1rk":                  "1 RK",
	"1bhk":                 "1 BHK",
	"2bhk":                 "2 BHK",
	"3bhk":                 "3 BHK",
	"4bhk":                 "4 BHK",
	"5bhk_plus":            "5+ BHK",
	"independent_house":    "independent house",
	"delhi_ncr":            "Delhi NCR",
	"99acres":              "99acres",
	"magicbricks":          "MagicBricks",
	"housing":              "Housing.com",
	"walk_in":              "walk-in",
	"google_ads":           "Google Ads",
	"channel_partner":      "channel partner",
	"site_visit_scheduled": "site visit scheduled",
	"site_visit_done":      "site visit done",
	"under_construction":   "under construction",
	"self_use":             "self use",
	"semi_furnished":       "semi-furnished",
	"fully_furnished":      "fully furnished",
	"on_hold":              "on hold",
	"north_east":           "north-east",
	"north_west":           "north-west",
	"south_east":           "south-east",
	"south_west":           "south-west",
	"power_backup":         "power backup",
	"covered_parking":      "covered parking",
	"swimming_pool":        "swimming pool",
	"play_area":            "play area",
}

// leadFields are a lead's fields, in the order its form shows them.
var leadFields = []string{"name", "phone", "email", "source", "status", "deal", "property_type", "bhk", "city", "localities", "budget_min", "budget_max", "possession", "purpose", "home_loan", "follow_up", "notes"}

// propertyFields are a property's.
var propertyFields = []string{"listing", "property_type", "bhk", "project", "city", "locality", "carpet_area", "floor", "total_floors", "facing", "furnishing", "price", "rent", "deposit", "possession", "rera", "amenities", "owner_name", "owner_phone", "status"}
