package realtycrm

// What the tools take. A tag is part of the prompt. A field the model may leave out is a
// pointer, so that one it left out is not one it set to nothing; asRecord keeps those it
// set. The amounts say how to write one each time, because the model otherwise writes 80
// for 80 lakh; JSONSchemaFieldDescriptions puts that text in.

const inRupees = "Whole rupees: 80 lakh is 8000000, 1.2 crore is 12000000, 35 thousand is 35000."

type LeadSearch struct {
	Text         *string       `json:"text,omitempty" default:"null" jsonschema:"Words from a name, phone, email, locality or note."`
	Status       *LeadStatus   `json:"status,omitempty" default:"null"`
	City         *City         `json:"city,omitempty" default:"null"`
	Deal         *Deal         `json:"deal,omitempty" default:"null"`
	Bhk          *Bhk          `json:"bhk,omitempty" default:"null"`
	PropertyType *PropertyType `json:"property_type,omitempty" default:"null"`
	Source       *Source       `json:"source,omitempty" default:"null"`
	FollowUpBy   *string       `json:"follow_up_by,omitempty" default:"null" jsonschema:"ISO date: leads whose follow-up is due on or before it."`
}

type PropertySearch struct {
	Text         *string         `json:"text,omitempty" default:"null" jsonschema:"Words from a project, locality, owner or RERA number."`
	Listing      *Listing        `json:"listing,omitempty" default:"null"`
	PropertyType *PropertyType   `json:"property_type,omitempty" default:"null"`
	Bhk          *Bhk            `json:"bhk,omitempty" default:"null"`
	City         *City           `json:"city,omitempty" default:"null"`
	Status       *PropertyStatus `json:"status,omitempty" default:"null"`
	Furnishing   *Furnishing     `json:"furnishing,omitempty" default:"null"`
	MinAmount    *int            `json:"min_amount,omitempty" default:"null"`
	MaxAmount    *int            `json:"max_amount,omitempty" default:"null"`
	Amenities    []Amenity       `json:"amenities" default_factory:"[]"`
}

func (PropertySearch) JSONSchemaFieldDescriptions() map[string]string {
	const amount = "Price, or monthly rent for rentals. " + inRupees
	return map[string]string{"min_amount": amount, "max_amount": amount}
}

type RecordRef struct {
	Kind Kind   `json:"kind"`
	ID   string `json:"id" jsonschema:"The record's id, as a search or the screen gave it, like L-1003."`
}

type LeadRef struct {
	LeadID *string `json:"lead_id" default:"null" jsonschema:"Omit for the lead open on screen."`
}

type Place struct {
	Screen List `json:"screen"`
}

type CallsQuery struct {
	MissedOnly bool `json:"missed_only" default:"false" jsonschema:"Only the calls the agent missed."`
}

type CallPick struct {
	Phone *string `json:"phone" default:"null" jsonschema:"The number the agent named. Omit for the call they just had."`
}

type CallNote struct {
	LeadID   *string     `json:"lead_id" default:"null" jsonschema:"Omit for the lead open on screen, or else the lead of the latest call."`
	Note     string      `json:"note" jsonschema:"What came of the call, short, in the agent's words."`
	Status   *LeadStatus `json:"status" default:"null"`
	FollowUp *string     `json:"follow_up" default:"null" jsonschema:"ISO date of the next follow-up."`
}

type LeadUpdate struct {
	LeadID   string      `json:"lead_id"`
	Status   *LeadStatus `json:"status" default:"null"`
	FollowUp *string     `json:"follow_up" default:"null" jsonschema:"ISO date."`
	Note     *string     `json:"note" default:"null" jsonschema:"A line to add to the lead's notes."`
}

type LeadFields struct {
	Name         *string           `json:"name,omitempty" default:"null"`
	Phone        *string           `json:"phone,omitempty" default:"null" jsonschema:"The mobile number's ten digits."`
	Email        *string           `json:"email,omitempty" default:"null"`
	Source       *Source           `json:"source,omitempty" default:"null"`
	Status       *LeadStatus       `json:"status,omitempty" default:"null"`
	Deal         *Deal             `json:"deal,omitempty" default:"null"`
	PropertyType *PropertyType     `json:"property_type,omitempty" default:"null"`
	Bhk          *Bhk              `json:"bhk,omitempty" default:"null"`
	City         *City             `json:"city,omitempty" default:"null"`
	Localities   *string           `json:"localities,omitempty" default:"null" jsonschema:"Comma separated, as said."`
	BudgetMin    *int              `json:"budget_min,omitempty" default:"null"`
	BudgetMax    *int              `json:"budget_max,omitempty" default:"null"`
	Possession   *WantedPossession `json:"possession,omitempty" default:"null"`
	Purpose      *Purpose          `json:"purpose,omitempty" default:"null"`
	HomeLoan     *bool             `json:"home_loan,omitempty" default:"null"`
	FollowUp     *string           `json:"follow_up,omitempty" default:"null" jsonschema:"ISO date."`
	Notes        *string           `json:"notes,omitempty" default:"null"`
	Clear        []string          `json:"clear" default_factory:"[]" jsonschema:"Field names to empty."`
}

const onlyWhatWasSaid = "Only what the agent said. Leave every other field out."

// JSONSchemaDescription is what the model reads of the type.
func (LeadFields) JSONSchemaDescription() string { return onlyWhatWasSaid }

func (LeadFields) JSONSchemaFieldDescriptions() map[string]string {
	return map[string]string{"budget_min": inRupees, "budget_max": inRupees}
}

type PropertyFields struct {
	Listing      *Listing        `json:"listing,omitempty" default:"null"`
	PropertyType *PropertyType   `json:"property_type,omitempty" default:"null"`
	Bhk          *Bhk            `json:"bhk,omitempty" default:"null"`
	Project      *string         `json:"project,omitempty" default:"null" jsonschema:"The project or society name."`
	City         *City           `json:"city,omitempty" default:"null"`
	Locality     *string         `json:"locality,omitempty" default:"null"`
	CarpetArea   *int            `json:"carpet_area,omitempty" default:"null" jsonschema:"Square feet."`
	Floor        *int            `json:"floor,omitempty" default:"null" jsonschema:"0 is the ground floor."`
	TotalFloors  *int            `json:"total_floors,omitempty" default:"null"`
	Facing       *Facing         `json:"facing,omitempty" default:"null"`
	Furnishing   *Furnishing     `json:"furnishing,omitempty" default:"null"`
	Price        *int            `json:"price,omitempty" default:"null"`
	Rent         *int            `json:"rent,omitempty" default:"null"`
	Deposit      *int            `json:"deposit,omitempty" default:"null"`
	Possession   *Possession     `json:"possession,omitempty" default:"null"`
	Rera         *string         `json:"rera,omitempty" default:"null" jsonschema:"The RERA registration number."`
	Amenities    *[]Amenity      `json:"amenities,omitempty" default:"null" jsonschema:"The whole list; replaces the old one."`
	OwnerName    *string         `json:"owner_name,omitempty" default:"null"`
	OwnerPhone   *string         `json:"owner_phone,omitempty" default:"null" jsonschema:"The mobile number's ten digits."`
	Status       *PropertyStatus `json:"status,omitempty" default:"null"`
	Clear        []string        `json:"clear" default_factory:"[]" jsonschema:"Field names to empty."`
}

// JSONSchemaDescription is what the model reads of the type.
func (PropertyFields) JSONSchemaDescription() string { return onlyWhatWasSaid }

func (PropertyFields) JSONSchemaFieldDescriptions() map[string]string {
	return map[string]string{
		"price":   "Asking price, for sale. " + inRupees,
		"rent":    "Monthly rent. " + inRupees,
		"deposit": "Security deposit, for rent. " + inRupees,
	}
}
