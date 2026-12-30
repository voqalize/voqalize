// Package rating is the quote engine: the "method" lines of data/products.json. It is
// backend/rating.py in Go. The page has the same engine in TypeScript, so a premium is the
// same whether a visitor fills in the form by hand or the agent does it by voice, and the
// three are held together by data/quote_cases.json.
//
// Answers are strings, as the form stores them. Every line is rounded to the rupee, and
// the net is the sum of the rounded lines, so that the lines on screen add up to what the
// agent says.
//
// Products are written float64(a*b) where one is added to: that keeps Go from adding and
// multiplying in one step, which it may on some processors and which rounds otherwise.
package rating

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// Quote is the premium for some answers and add-ons, or why there is none.
type Quote struct {
	Missing []string // Fields still to be filled in. The rest is empty while there are any.
	Refused string   // Why these answers cannot be insured, and then the rest is empty too.

	Lines           []Line
	Net, GST, Total int
	IDV             int           // The vehicle's insured value, 0 for other products.
	Unavailable     []Unavailable // Add-ons that these answers rule out.
}

// Line is a line of the breakdown. A discount is negative.
type Line struct {
	ID, Label string
	Amount    int
}

// Unavailable is an add-on that cannot be had, and why.
type Unavailable struct {
	Addon Addon
	Why   string
}

// WhyNot is why an add-on cannot be had, "" when it can.
func (q Quote) WhyNot(addon string) string {
	for _, u := range q.Unavailable {
		if u.Addon.ID == addon {
			return u.Why
		}
	}
	return ""
}

// basis is what the add-ons' prices and conditions are worked out from.
type basis struct {
	lines              []Line
	base               float64
	idv, age, ncb      int
	adults, travellers int
}

// Quote works out the premium. The error is for an answer that the form does not take.
func (p *Product) Quote(answers map[string]string, addons []string) (Quote, error) {
	f := &form{answers: map[string]string{}}
	for _, field := range p.Fields {
		if field.Default != nil {
			f.answers[field.ID] = *field.Default
		}
	}
	for field, value := range answers {
		if value != "" {
			f.answers[field] = value
		}
	}
	var q Quote
	for _, field := range p.Fields {
		if _, filled := f.answers[field.ID]; !filled && !field.Optional {
			q.Missing = append(q.Missing, field.ID)
		}
	}
	if q.Missing != nil {
		return q, nil
	}

	engine := map[string]func(*Product, *form) (basis, string){
		"car": motor, "bike": motor, "health": health, "term": term, "home": home, "travel": travel,
	}[p.ID]
	b, refused := engine(p, f)
	if f.err != nil {
		return Quote{}, f.err
	}
	if refused != "" {
		return Quote{Refused: refused}, nil
	}
	for _, line := range b.lines {
		if line.Amount != 0 || !slices.Contains(discounts, line.ID) {
			q.Lines = append(q.Lines, line)
		}
	}
	for _, a := range p.Addons {
		if why := whyNot(p, a, f, b); why != "" {
			q.Unavailable = append(q.Unavailable, Unavailable{a, why})
		} else if slices.Contains(addons, a.ID) {
			q.Lines = append(q.Lines, Line{"addon:" + a.ID, a.Label, round(a.Price.of(f, b))})
		}
	}
	if f.err != nil {
		return Quote{}, f.err
	}
	for _, line := range q.Lines {
		q.Net += line.Amount
	}
	q.GST = round(float64(q.Net*p.GSTPercent) / 100)
	q.Total = q.Net + q.GST
	q.IDV = b.idv
	return q, nil
}

// discounts are the lines that are left out when they are nothing.
var discounts = []string{"ncb", "vd", "copay", "high_cover", "security", "group", "ped"}

// form is a filled form as the engines read it. The first answer that does not fit is kept
// as the error: every answer has been checked by then, by the brain or by the page.
type form struct {
	answers map[string]string
	err     error
}

func (f *form) misfit(field string) {
	if f.err == nil {
		f.err = errors.New("the quote form cannot hold this value of " + field)
	}
}

func (f *form) number(field string) int {
	n, err := strconv.Atoi(f.answers[field])
	if err != nil {
		f.misfit(field)
	}
	return n
}

// zone is the rating zone of the city, B for one that is not in the file.
func (f *form) zone() string {
	for _, c := range Cities {
		if c.Value == f.answers["city"] {
			return c.Zone
		}
	}
	return "B"
}

// pick is the row of a table that the answer in field names.
func pick[T any](f *form, field string, rows table[T]) T {
	row, ok := rows[f.answers[field]]
	if !ok {
		f.misfit(field)
	}
	return row
}

// motor is a car or a two-wheeler.
func motor(p *Product, f *form) (basis, string) {
	t := p.Tables
	class := "vehicle_class"
	if p.ID == "bike" {
		class = "engine_cc"
	}
	age := max(0, file.Year-f.number("registration_year"))
	rates := pick(f, class, t.ODRate)[f.zone()]
	thirdParty := pick(f, class, t.ThirdParty)
	fuel := pick(f, "fuel", t.FuelFactor)
	price, claimFree := f.number("ex_showroom"), f.number("claim_free_years")
	if claimFree < 0 {
		f.misfit("claim_free_years")
	}
	if f.err != nil {
		return basis{}, ""
	}
	rate := rates[0]
	switch {
	case len(rates) == 1: // the same at any age
	case age > 9:
		rate = rates[2]
	case age > 4:
		rate = rates[1]
	}

	lost := t.IDVDepreciation[min(age, 5)]
	idv := round(float64(price)*(1-lost/100)/100) * 100
	damage := float64(idv) * rate / 100 * fuel
	bonus := file.NCB.ByYears[min(claimFree, 5)]
	ncb := damage * float64(bonus) / 100
	deductible := t.VoluntaryDiscount[f.answers["voluntary_deductible"]] // a two-wheeler has none
	voluntary := (damage - ncb) * float64(deductible) / 100
	if f.answers["fuel"] == "electric" {
		thirdParty *= t.ThirdPartyFactor
	}
	return basis{idv: idv, age: age, ncb: bonus, lines: []Line{
		{"od", "Own damage (IDV " + Rupees(float64(idv)) + ")", round(damage)},
		{"ncb", fmt.Sprintf("No Claim Bonus (%d%%)", bonus), -round(ncb)},
		{"vd", fmt.Sprintf("Voluntary deductible discount (%d%%)", deductible), -round(voluntary)},
		{"tp", "Third-party cover", round(thirdParty)},
	}}, ""
}

func health(p *Product, f *form) (basis, string) {
	t := p.Tables
	adults, children, eldest := f.number("adults"), f.number("children"), f.number("eldest_age")
	if f.answers["cover_type"] == "individual" && (adults != 1 || children != 0) {
		return basis{}, "an individual policy covers one adult and no children; choose a family floater"
	}
	band := slices.IndexFunc(t.AgeBands, func(b [2]any) bool { return float64(eldest) <= b[0].(float64) })
	if band < 0 {
		f.misfit("eldest_age")
	}
	premiums := pick(f, "sum_insured", t.BaseByBand)
	copay := pick(f, "voluntary_copay", t.CopayDiscount)
	if f.err != nil {
		return basis{}, ""
	}
	people := 1 + float64(t.SecondAdultFactor*float64(adults-1)) + float64(t.ChildFactor*float64(children))
	base := premiums[band] * people * t.ZoneFactor[f.zone()]
	illness := 0.0
	if f.answers["pre_existing"] == "yes" {
		illness = base * t.IllnessLoading / 100
	}
	return basis{base: base, adults: adults, lines: []Line{
		{"base", "Base premium", round(base)},
		{"ped", "Pre-existing illness loading (10%)", round(illness)},
		{"copay", fmt.Sprintf("Voluntary co-pay discount (%d%%)", copay), -round((base + illness) * float64(copay) / 100)},
	}}, ""
}

func term(p *Product, f *form) (basis, string) {
	t := p.Tables
	age, till := f.number("age"), f.number("cover_till_age")
	if f.err == nil && till-age < t.MinTermYears {
		return basis{}, fmt.Sprintf("cover must run at least %d years; choose a later end age", t.MinTermYears)
	}
	cover := f.number("cover_amount")
	base := float64(cover) / 1000 * t.RatePerThousand.Bands.at(age) * pick(f, "cover_till_age", t.TermFactor)
	if f.answers["smoker"] == "yes" {
		base *= t.SmokerFactor
	}
	if f.answers["gender"] == "female" {
		base *= t.FemaleFactor
	}
	discount := 0
	for _, row := range t.HighCoverDiscount { // the largest cover first
		if cover >= row[0] {
			discount = row[1]
			break
		}
	}
	return basis{base: base, age: age, lines: []Line{
		{"base", "Base premium", round(base)},
		{"high_cover", fmt.Sprintf("High-cover discount (%d%%)", discount), -round(base * float64(discount) / 100)},
	}}, ""
}

func home(p *Product, f *form) (basis, string) {
	t := p.Tables
	value := f.number("building_value")
	if f.answers["ownership"] == "tenant" && value != 0 {
		return basis{}, "a tenant insures contents only; set the building value to zero"
	}
	zone := t.ZoneFactor[f.zone()]
	building := float64(value) / 1000 * pick(f, "property_type", t.BuildingRate) * zone
	if f.number("building_age") > t.OldBuildingYears {
		building *= 1 + t.OldBuildingLoading/100
	}
	contents := float64(f.number("contents_value")) / 1000 * t.ContentsRate * zone
	security := 0.0
	if f.answers["security_system"] == "yes" {
		security = (building + contents) * float64(t.SecurityDiscount) / 100
	}
	return basis{lines: []Line{
		{"building", "Building", round(building)},
		{"contents", "Contents", round(contents)},
		{"security", fmt.Sprintf("Security discount (%d%%)", t.SecurityDiscount), -round(security)},
	}}, ""
}

func travel(p *Product, f *form) (basis, string) {
	t := p.Tables
	travellers := f.number("travellers")
	each := pick(f, "plan", pick(f, "region", t.PerDay)) * float64(f.number("trip_days"))
	base := max(each, t.MinPerTraveller) * float64(travellers) * t.AgeLoading.at(f.number("eldest_age"))
	group := 0.0
	if travellers >= t.GroupSize {
		group = base * float64(t.GroupDiscount) / 100
	}
	return basis{base: base, travellers: travellers, lines: []Line{
		{"base", "Base premium", round(base)},
		{"group", fmt.Sprintf("Group discount (%d%%)", t.GroupDiscount), -round(group)},
	}}, ""
}

// whyNot is why these answers rule an add-on out, "" when they do not.
func whyNot(p *Product, a Addon, f *form, b basis) string {
	switch {
	case a.MaxAge != nil && b.age > *a.MaxAge:
		return fmt.Sprintf("only for vehicles up to %d years old", *a.MaxAge)
	case a.MinNCB != nil && b.ncb < *a.MinNCB:
		return fmt.Sprintf("needs a No Claim Bonus of at least %d%%", *a.MinNCB)
	}
	switch p.ID + " " + a.ID {
	case "health maternity":
		if f.answers["cover_type"] != "family_floater" || b.adults != 2 || f.number("eldest_age") > 45 {
			return "only on a family floater with two adults, the eldest 45 or younger"
		}
	case "home rent_loss":
		if f.answers["ownership"] != "owner" {
			return "only for owners"
		}
	case "home earthquake":
		if f.number("building_value") <= 0 {
			return "needs a building value"
		}
	}
	return ""
}

func (pr price) of(f *form, b basis) float64 {
	switch {
	case pr.Flat != nil:
		return *pr.Flat
	case pr.IDVPercent != nil:
		return float64(b.idv) * *pr.IDVPercent / 100
	case pr.IDVPercentByAge != nil:
		return float64(b.idv) * pr.IDVPercentByAge.at(b.age) / 100
	case pr.BasePercent != nil:
		return b.base * *pr.BasePercent / 100
	case pr.FlatPerAdult != nil:
		return *pr.FlatPerAdult * float64(b.adults)
	case pr.FlatPerTraveller != nil:
		return *pr.FlatPerTraveller * float64(b.travellers)
	case pr.FlatByAge != nil:
		return pr.FlatByAge.at(b.age)
	}
	return float64(f.number(pr.PerThousandOf)) / 1000 * pr.Rate
}

// halfUp rounds a half up, as the page's Math.round does. The little more is for an amount
// that arithmetic left just under its half.
func halfUp(amount float64) float64 { return math.Floor(float64(amount+0.5) + 1e-9) }

func round(amount float64) int { return int(halfUp(amount)) }

// Rupees writes a premium with Indian grouping: ₹1,25,000. It rounds as the page does, a
// half up; the amounts of the claim form are written by [kit.Rupees], which rounds a half
// to the even rupee.
func Rupees(amount float64) string {
	sign := ""
	if amount < 0 {
		sign = "-"
	}
	return sign + kit.Rupees(halfUp(math.Abs(amount)))
}
