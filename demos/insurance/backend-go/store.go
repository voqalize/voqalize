package insurance

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	insurancedata "github.com/voqalize/voqalize/demos/insurance"
	"github.com/voqalize/voqalize/go/brainkit/kit"

	"github.com/voqalize/voqalize/demos/insurance/backend-go/rating"
)

// The facts the agent may state. The page reads the same files, and nothing in them is
// repeated in Go. The types name only the fields the brain reads.

// member is somebody a policy covers, or one of the customer's family.
type member struct{ ID, Name, Relation, DOB string }

type pastClaim struct {
	Reference, Summary, Status string
	PolicyID                   string `json:"policy_id"`
	Amount                     float64
}

type bankAccount struct {
	Holder string `json:"account_holder"`
	Name   string `json:"bank_name"`
	Number string `json:"account_number"`
	IFSC   string
}

// LastDigits is how an account is known to its holder.
func (b bankAccount) LastDigits() string { return b.Number[len(b.Number)-4:] }

// customer is data/customer.json: the one who is signed in.
var customer = load[struct {
	ID, Name, DOB, Phone, Email, Address string
	FirstName                            string `json:"first_name"`
	Family                               []member
	Bank                                 bankAccount `json:"bank_on_file"`
	Policies                             []string
	PastClaims                           []pastClaim `json:"past_claims"`
}](insurancedata.Customer)

// policy is one of the customer's policy documents.
type policy struct {
	ID, Product, Title, Plan, Status, Start, End, Summary string
	Number                                                string `json:"policy_number"`
	Insured                                               []member
	Schedule                                              []entry
	Addons                                                []includable
	Sections                                              []section
}

// includable is an add-on, and whether the customer took it.
type includable struct {
	Label    string
	Included bool
}

// entry is a line of a policy's schedule.
type entry struct{ Label, Value string }

type section struct {
	ID, Title string
	Clauses   []clause
}

type clause struct {
	ID, Title, Text, Plain, Kind string
	Tags                         []string
}

// policies are in the order in which the customer's file names them, and policyIDs too.
var (
	policyIDs = customer.Policies
	policies  = func() (all []policy) {
		for _, id := range policyIDs {
			file, err := fs.ReadFile(insurancedata.Policies, "data/policies/"+id+".json")
			if err != nil {
				panic(err)
			}
			all = append(all, load[policy](file))
		}
		return all
	}()
)

// policyOf is the policy with this id, nil when the customer has none.
func policyOf(id string) *policy {
	if i := slices.Index(policyIDs, id); i >= 0 {
		return &policies[i]
	}
	return nil
}

// outline is the policy's sections: "s1 What this policy covers; s2 …".
func (p *policy) outline() string {
	return list(p.Sections, "; ", func(s section) string { return s.ID + " " + s.Title })
}

// FirstLines are the first lines of the policy's schedule, at most so many.
func (p policy) FirstLines(most int) string {
	return list(p.Schedule[:min(most, len(p.Schedule))], "; ", func(r entry) string { return r.Label + ": " + r.Value })
}

func (p *policy) hasClause(id string) bool {
	return slices.ContainsFunc(p.Sections, func(s section) bool {
		return slices.ContainsFunc(s.Clauses, func(c clause) bool { return c.ID == id })
	})
}

// policiesFor are the customer's policies of these products.
func policiesFor(products []string) (found []policy) {
	for _, p := range policies {
		if slices.Contains(products, p.Product) {
			found = append(found, p)
		}
	}
	return found
}

// place is a garage or a hospital of the network.
type place struct{ ID, Name, Area string }

// network is data/network.json.
var network = load[struct{ Garages, Hospitals []place }](insurancedata.Network)

// addonCopy is what each add-on does, in plain words, by product and add-on.
var addonCopy = func() map[string]map[string]string {
	file := load[struct {
		Products []struct {
			ID     string
			Addons map[string]string
		}
	}](insurancedata.ProductCopy)
	words := map[string]map[string]string{}
	for _, p := range file.Products {
		words[p.ID] = p.Addons
	}
	return words
}()

// nextSteps is what happens after a claim is submitted.
type nextSteps struct {
	Steps      []string `json:"next_steps"`
	Turnaround string
}

func (n nextSteps) String() string {
	return strings.Join(n.Steps, " ") + " Turnaround: " + n.Turnaround
}

// claimsGuide is content/claims_guide.json. What happens in a health claim depends on
// whether the hospital is paid directly.
var claimsGuide = load[struct {
	Motor  nextSteps
	Health struct{ Cashless, Reimbursement nextSteps }
}](insurancedata.ClaimsGuide)

// pages are where go_to may take the customer.
var pages = func() []string {
	all := []string{"home", "quote", "my-policies", "claim"}
	for _, under := range []string{"quote/", "insurance/"} {
		for _, p := range rating.Products {
			all = append(all, under+p.ID)
		}
	}
	for _, id := range policyIDs {
		all = append(all, "my-policies/"+id)
	}
	return all
}()

// load reads one of the files. A file that does not fit stops the process at its start.
func load[T any](file []byte) (out T) {
	if err := json.Unmarshal(file, &out); err != nil {
		panic(fmt.Sprintf("insurance: a data file: %v", err))
	}
	return out
}

// parse reads a file as Python does, keeping the order of its keys.
func parse(file []byte) any {
	v, err := kit.ParseJSON(file)
	if err != nil {
		panic(fmt.Sprintf("insurance: a data file: %v", err))
	}
	return v
}

// list writes each item as text, with sep between them.
func list[T any](items []T, sep string, text func(T) string) string {
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = text(item)
	}
	return strings.Join(out, sep)
}
