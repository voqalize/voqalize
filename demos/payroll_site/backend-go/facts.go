package payrollsite

import (
	"encoding/json"
	"fmt"
	"slices"

	payrollsitedata "github.com/voqalize/voqalize/demos/payroll_site"
	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// The facts the agent may state. The page reads the same files, and nothing in them is
// repeated in Go. The types name only the fields the brain reads.

type module struct {
	ID, Name, Short string
	MinPlan         string `json:"min_plan"`
}

type plan struct {
	ID, Name, Summary, Support string
	Price                      int `json:"price_per_employee_month"`
	Minimum                    int `json:"minimum_month"`
	MaxEmployees               int `json:"max_employees"`
	SetupFee                   int `json:"setup_fee"`
}

// rules are how a price is worked out.
type rules struct {
	GSTPct            int    `json:"gst_pct"`
	AnnualDiscountPct int    `json:"annual_discount_pct"`
	SetupFeeWaived    bool   `json:"setup_fee_waived_on_annual"`
	PlanChoice        string `json:"plan_choice"`
	AboveMaxEmployees string `json:"above_max_employees"`
	FreeTrialDays     int    `json:"free_trial_days"`
	Addons            []addon
}

type addon struct {
	ID, Name, Summary string
	Price             int      `json:"price_per_employee_month"`
	AvailableOn       []string `json:"available_on"`
}

type customer struct {
	Name, Industry, City, Plan, Quote, Metric string
	Employees, States                         int
	QuoteBy                                   string `json:"quote_by"`
}

type regime struct {
	StandardDeduction float64 `json:"standard_deduction"`
	Rebate            struct {
		IncomeLimit float64 `json:"income_limit"`
	} `json:"rebate_87a"`
}

// product is data/product.json.
var product = load[struct {
	Brand struct {
		Name, HQ   string
		OneLiner   string `json:"one_liner"`
		SalesEmail string `json:"sales_email"`
	}
	Modules   []module
	Plans     []plan // the cheapest first
	Rules     rules  `json:"pricing_rules"`
	Customers []customer
	Tax       struct {
		FYLabel  string `json:"fy_label"`
		CessPct  int    `json:"cess_pct"`
		Regimes  struct{ New, Old regime }
		Sections json.RawMessage // an object whose order counts
	}
}](payrollsitedata.Product)

type taxes struct {
	New, Old struct {
		TotalTax float64 `json:"total_tax"`
	}
}

// taxExample is data/tax_example.json: the worked example on the tax page.
var taxExample = load[struct {
	Profile struct {
		City        string
		AnnualCTC   float64 `json:"annual_ctc"`
		RentMonthly float64 `json:"rent_monthly"`
	}
	Declared    taxes
	AfterProofs struct {
		taxes
		Missing []string
	} `json:"after_proofs"`
}](payrollsitedata.TaxExample)

// labelled is a choice on the page: its id, and what the page calls it.
type labelled struct{ ID, Label string }

type pain struct {
	labelled
	Modules []string
}

type rep struct {
	ID, Name, Initials, Title, City, Focus string
	Hours                                  map[string][]string // by weekday, mon to fri
}

// site is content/site.json.
var site = load[struct {
	Pages       json.RawMessage             // an object whose order counts
	PricingPage struct{ Notes []string }    `json:"pricing_page"`
	BookPage    struct{ Topics []labelled } `json:"book_page"`
	Lead        struct {
		Labels       map[string]string
		CurrentTools []labelled `json:"current_tools"`
		Pains        []pain
		States       []string
	}
	Calendar struct {
		BusinessDays int `json:"business_days"`
		Holidays     []string
		Reps         []rep
	}
}](payrollsitedata.Site)

// The tables of the files that are looked things up in.
var (
	pages     = ordered(site.Pages) // a page's path, and its title
	moduleIDs = ids(product.Modules, func(m module) string { return m.ID })
	planIDs   = ids(product.Plans, func(p plan) string { return p.ID })
	painIDs   = ids(site.Lead.Pains, func(p pain) string { return p.ID })
	repIDs    = ids(site.Calendar.Reps, func(r rep) string { return r.ID })
)

func ids[T any](items []T, id func(T) string) []string {
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = id(item)
	}
	return out
}

func isModule(id string) bool { return slices.Contains(moduleIDs, id) }

// moduleOf is the module with an id that isModule.
func moduleOf(id string) module { return product.Modules[slices.Index(moduleIDs, id)] }

// planOf is the plan with an id from the files or from choosePlan.
func planOf(id string) plan { return product.Plans[slices.Index(planIDs, id)] }

// load reads one of the files. A file that does not fit stops the process at its start.
func load[T any](file []byte) (out T) {
	if err := json.Unmarshal(file, &out); err != nil {
		panic(fmt.Sprintf("payroll_site: a data file: %v", err))
	}
	return out
}

// ordered is an object of strings, in the order of the file, which a Go map would lose.
func ordered(object []byte) kit.Dict {
	v, err := kit.ParseJSON(object)
	if err != nil {
		panic(fmt.Sprintf("payroll_site: a data file: %v", err))
	}
	return *v.(*kit.Dict)
}
