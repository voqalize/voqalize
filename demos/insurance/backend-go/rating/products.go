package rating

import (
	"encoding/json"
	"fmt"
	"slices"

	insurancedata "github.com/voqalize/voqalize/demos/insurance"
)

// Product is one product of data/products.json: its quote form, its add-ons and its
// rating tables.
type Product struct {
	ID, Name, Plan string
	GSTPercent     int    `json:"gst_percent"`
	GSTNote        string `json:"gst_note"`
	Fields         []Field
	Addons         []Addon
	Tables         tables
}

// Field is a field of a quote form.
type Field struct {
	ID, Label, Type, Ask string
	Optional             bool
	Default              *string
	Options              []Option
	OptionsFrom          string `json:"options_from"` // "cities", or empty
	Min, Max             *float64
}

// Option is a choice in a form: its value and what the page calls it.
type Option struct{ Value, Label string }

// Addon is a cover that the customer may switch on. MaxAge is of the vehicle, in years, and
// MinNCB a No Claim Bonus in per cent.
type Addon struct {
	ID, Label string
	Default   bool
	Price     price
	MaxAge    *int `json:"max_age"`
	MinNCB    *int `json:"min_ncb"`
}

// price has one of these shapes set; Rate goes with PerThousandOf, the id of a field.
type price struct {
	Flat             *float64
	IDVPercent       *float64 `json:"idv_percent"`
	IDVPercentByAge  steps    `json:"idv_percent_by_age"`
	BasePercent      *float64 `json:"base_percent"`
	FlatPerAdult     *float64 `json:"flat_per_adult"`
	FlatPerTraveller *float64 `json:"flat_per_traveller"`
	FlatByAge        steps    `json:"flat_by_age"`
	PerThousandOf    string   `json:"per_thousand_of"`
	Rate             float64
}

// tables are the rating tables of every product. Each product has only its own.
type tables struct {
	// Car and two-wheeler.
	IDVDepreciation   []float64           `json:"idv_depreciation_by_age"`
	ODRate            table[table[rates]] `json:"od_rate_percent"` // by class or engine, and zone
	FuelFactor        table[float64]      `json:"fuel_factor"`
	ThirdParty        table[float64]      `json:"third_party"`
	ThirdPartyFactor  float64             `json:"third_party_electric_factor"`
	VoluntaryDiscount table[int]          `json:"voluntary_deductible_discount_percent"`

	// Health.
	AgeBands          [][2]any         `json:"age_bands"` // the highest age, and what it is called
	BaseByBand        table[[]float64] `json:"base_by_band"`
	SecondAdultFactor float64          `json:"second_adult_factor"`
	ChildFactor       float64          `json:"child_factor"`
	ZoneFactor        table[float64]   `json:"zone_factor"` // home insurance has it too
	IllnessLoading    float64          `json:"pre_existing_loading_percent"`
	CopayDiscount     table[int]       `json:"copay_discount_percent"`

	// Term life.
	RatePerThousand   struct{ Bands steps } `json:"rate_per_thousand"`
	SmokerFactor      float64               `json:"smoker_factor"`
	FemaleFactor      float64               `json:"female_factor"`
	TermFactor        table[float64]        `json:"term_factor"`
	HighCoverDiscount [][2]int              `json:"high_cover_discount_percent"` // from this cover on, the per cent
	MinTermYears      int                   `json:"min_term_years"`

	// Home.
	BuildingRate       table[float64] `json:"building_rate_per_thousand"`
	OldBuildingYears   int            `json:"old_building_years"`
	OldBuildingLoading float64        `json:"old_building_loading_percent"`
	ContentsRate       float64        `json:"contents_rate_per_thousand"`
	SecurityDiscount   int            `json:"security_discount_percent"`

	// Travel.
	PerDay          table[table[float64]] `json:"per_day_per_traveller"` // by region and plan
	AgeLoading      steps                 `json:"age_loading"`
	MinPerTraveller float64               `json:"min_per_traveller"`
	GroupSize       int                   `json:"group_size"`
	GroupDiscount   int                   `json:"group_discount_percent"`
}

// table is an object of the file, some of which have a comment beside the values.
type table[T any] map[string]T

func (t *table[T]) UnmarshalJSON(object []byte) error {
	var rows map[string]json.RawMessage
	if err := json.Unmarshal(object, &rows); err != nil {
		return err
	}
	delete(rows, "$comment")
	*t = table[T]{}
	for key, raw := range rows {
		var value T
		if err := json.Unmarshal(raw, &value); err != nil {
			return err
		}
		(*t)[key] = value
	}
	return nil
}

// rates are the own-damage rates by the vehicle's age. A two-wheeler has one for all ages,
// which the file writes as a number.
type rates []float64

func (r *rates) UnmarshalJSON(value []byte) error {
	var one float64
	if json.Unmarshal(value, &one) == nil {
		*r = rates{one}
		return nil
	}
	return json.Unmarshal(value, (*[]float64)(r))
}

// steps are rows of a highest value and what holds up to it.
type steps [][2]float64

// at is what holds for value. Past the last row the last one holds.
func (s steps) at(value int) float64 {
	for _, row := range s {
		if float64(value) <= row[0] {
			return row[1]
		}
	}
	return s[len(s)-1][1]
}

// City is a city of the forms, in the rating zone A or B.
type City struct{ Value, Label, Zone string }

var file = func() (f struct {
	Year     int `json:"rating_year"`
	Cities   []City
	Products []*Product
	NCB      struct {
		ByYears []int `json:"by_years"`
	}
}) {
	if err := json.Unmarshal(insurancedata.Products, &f); err != nil {
		panic(fmt.Sprintf("insurance: data/products.json: %v", err))
	}
	return f
}()

// Products and Cities are in the order of the file.
var (
	Products = file.Products
	Cities   = file.Cities
)

// ProductOf is the product with this id, nil when there is none.
func ProductOf(id string) *Product {
	i := slices.IndexFunc(Products, func(p *Product) bool { return p.ID == id })
	if i < 0 {
		return nil
	}
	return Products[i]
}

// Choices are the values that a select field takes.
func (f Field) Choices() []Option {
	if f.OptionsFrom != "cities" {
		return f.Options
	}
	cities := make([]Option, len(Cities))
	for i, c := range Cities {
		cities[i] = Option{c.Value, c.Label}
	}
	return cities
}

// DefaultAddons are the ids of the add-ons that are on until the customer says otherwise.
func (p *Product) DefaultAddons() []string {
	ids := []string{}
	for _, a := range p.Addons {
		if a.Default {
			ids = append(ids, a.ID)
		}
	}
	return ids
}
