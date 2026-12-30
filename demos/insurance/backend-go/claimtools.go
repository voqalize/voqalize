package insurance

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/stage"

	"github.com/voqalize/voqalize/go/brainkit/kit"

	"github.com/voqalize/voqalize/demos/insurance/backend-go/amounts"
	"github.com/voqalize/voqalize/demos/insurance/backend-go/scene"
)

// The tools of a claim. Each leaves the next question twice: in its result, for the model
// to ask in its own words, and as the line that the brain says if the model does not.

// ClaimType is a kind of claim.
type ClaimType string

// JSONSchemaEnum lists them, for the model.
func (ClaimType) JSONSchemaEnum() []any { return []any{"motor", "health"} }

// StartClaim is what start_claim takes.
type StartClaim struct {
	ClaimType ClaimType `json:"claim_type"`
	PolicyID  *string   `json:"policy_id" default:"null" jsonschema:"The policy to claim on, once known."`
	Answers   []Answer  `json:"answers" default_factory:"[]" jsonschema:"Every claim answer the customer already gave (as for fill_claim), filled at once."`
}

func (c *call) startClaim(ctx context.Context, s *voqalize.Session, r StartClaim) (string, error) {
	kind := string(r.ClaimType)
	t, _ := claimTypeOf(kind)
	claimable := policiesFor(t.Products)
	var policyID string
	switch {
	case r.PolicyID == nil && len(claimable) == 1:
		policyID = claimable[0].ID
	case r.PolicyID != nil:
		policyID = *r.PolicyID
		if !slices.ContainsFunc(claimable, func(p policy) bool { return p.ID == policyID }) {
			options := list(claimable, ", ", func(p policy) string { return p.ID })
			return policyID + " is not a " + kind + " policy. Options: " + options + ".", nil
		}
	}

	c.claim.start(kind, policyID)
	c.route, c.job = "claim", claiming
	args := []stage.ToolArg{arg("claim_type", kind)}
	if policyID != "" {
		args = append(args, arg("policy_id", policyID))
	}
	if err := c.send(scene.Start, args...); err != nil {
		return "", err
	}

	out := "The " + kind + " claim form is open."
	whichPolicy := c.line("which_policy", "kind", kindName[kind][c.lang])
	if len(r.Answers) > 0 {
		filled, err := c.fillClaim(ctx, s, ClaimAnswers{r.Answers})
		if err != nil {
			return "", err
		}
		if policyID == "" {
			owe(ctx, whichPolicy)
			filled += " First ask which policy: " + policyChoices(kind) + "."
		}
		return out + " " + filled, nil
	}
	if policyID == "" {
		owe(ctx, whichPolicy)
		out += " Ask which policy: " + policyChoices(kind) + "."
	} else {
		_, question := c.nextQuestion()
		owe(ctx, c.line("start", "kind", kindName[kind][c.lang], "ask", question))
	}
	return out + " Fields (✓ = filled):\n" + c.claim.outline() +
		"\nIf they already told you some answers, fill_claim them now. " + c.nextAsk(), nil
}

// ClaimAnswers is what fill_claim takes.
type ClaimAnswers struct {
	Answers []Answer `json:"answers" jsonschema:"Every answer the customer gave, all at once."`
}

const noClaim = "No claim form is open: call start_claim first."

// errNoSuchPart is what Python raises for a rejected answer that it cannot take apart.
var errNoSuchPart = errors.New("list index out of range")

func (c *call) fillClaim(ctx context.Context, _ *voqalize.Session, r ClaimAnswers) (string, error) {
	if c.claim.kind == "" {
		return noClaim, nil
	}
	// In the order of the form, since an answer may show the fields that come after it.
	inOrder := slices.Clone(r.Answers)
	slices.SortStableFunc(inOrder, func(a, b Answer) int { return fieldPlace(a.Field) - fieldPlace(b.Field) })

	var done, doneIDs, refused, confirm []string
	var amount, amountNote string // the last one filled in
	amountRefused := false
	for _, a := range inOrder {
		f, _, _ := claimFieldOf(a.Field)
		value, why, err := c.claim.read(a.Field, a.Value, c.today)
		if err != nil {
			return "", err
		}
		if value == "" {
			refused = append(refused, a.Field+" = "+kit.PyRepr(a.Value)+" not taken: "+why)
			amountRefused = amountRefused || f.Type == "money"
			continue
		}
		c.claim.values.set(a.Field, value)
		if err := c.send(scene.ClaimFill, arg("field", a.Field), arg("value", value)); err != nil {
			return "", err
		}
		shown := c.claim.display(a.Field)
		done = append(done, a.Field+" = "+shown)
		doneIDs = append(doneIDs, a.Field)
		if f.Type == "money" {
			amount, amountNote = shown, why
			words, err := amounts.Words(c.claim.money(a.Field), c.lang, true)
			if err != nil {
				return "", err
			}
			if why != "" {
				why = "; " + why
			}
			confirm = append(confirm, "Say the amount back in words to confirm it ("+words+")"+why+".")
		}
	}

	out := "Filled on screen just now: " + cmp.Or(strings.Join(done, "; "), "nothing") + "."
	if refused != nil {
		out += " NOT taken: " + strings.Join(refused, " ") + "."
	}
	if confirm != nil {
		out += " " + strings.Join(confirm, " ")
	}
	var had []string
	for _, v := range c.claim.values {
		if v.value != "" && !slices.Contains(doneIDs, v.field) {
			had = append(had, v.field+" = "+c.claim.display(v.field))
		}
	}
	if had != nil {
		out += " Already on the form (never ask for these again): " + strings.Join(had, "; ") + "."
	}

	if amountRefused {
		line, err := c.askAmountAgain(refused)
		if err != nil {
			return "", err
		}
		owe(ctx, line)
		return out + " Ask for the amount again now; do not move on until you have it.", nil
	}
	lead := c.line("ack")
	switch {
	case done == nil && refused != nil:
		lead = kit.Strip(c.line("not_taken", "ask", ""))
	case strings.Contains(amountNote, "range"):
		lead = c.line("amount_check", "amount", amount)
	case amount != "":
		lead = c.line("amount_ack", "amount", amount)
	}
	line, err := c.leadOn(lead)
	if err != nil {
		return "", err
	}
	owe(ctx, line)
	return out + " " + c.nextAsk(), nil
}

// askAmountAgain is the line after an amount that was not taken.
//
// Known bugs, kept as in Python, which looks for the amount in the texts for the model. An
// amount far too large is asked about as if it were too small. The first text with " is
// too" in it is the one read, even when it is another field's or those are the customer's
// words, and then the tool may fail.
func (c *call) askAmountAgain(refused []string) (string, error) {
	if !slices.ContainsFunc(refused, func(r string) bool {
		return strings.Contains(r, "too small") || strings.Contains(r, "too large")
	}) {
		return c.line("amount_unclear"), nil
	}
	amount := ""
	for _, r := range refused {
		if before, _, ok := strings.Cut(r, " is too"); ok {
			parts := strings.Split(before, "not taken: ")
			if len(parts) < 2 {
				return "", errNoSuchPart
			}
			amount = parts[1]
			break
		}
	}
	return c.line("amount_small", "amount", amount), nil
}

// bankFields are filled in together from the account on file, which is offered as one
// question.
var bankFields = []string{"account_holder", "bank_name", "account_number", "ifsc"}

// nextQuestion is the next field to ask for and its question, "" when every field is filled.
func (c *call) nextQuestion() (field, question string) {
	missing := c.claim.missing()
	if len(missing) == 0 {
		return "", ""
	}
	field = missing[0]
	if slices.Contains(bankFields, field) && !slices.ContainsFunc(bankFields, c.claim.filled) {
		field = "account_holder"
	}
	return field, fill(fieldAsk[field][c.lang], "bank", customer.Bank.Name, "last4", customer.Bank.LastDigits())
}

// leadOn is lead and then the next step, for the brain to say: the next question, and once
// every field is filled the uploads, which it rings, or the review, which it opens.
//
// Known bug, kept as in Python: with no claim there is nothing missing, and the review
// opens.
func (c *call) leadOn(lead string) (string, error) {
	if field, question := c.nextQuestion(); field != "" {
		return kit.Strip(lead + " " + question), nil
	}
	if needed := c.claim.documentsNeeded(); needed != nil {
		return c.line("upload", "docs", documentsSaid(needed, c.lang)), c.send(scene.Section, arg("section", "documents"))
	}
	return c.line("review"), c.send(scene.Review)
}

// nextAsk is the same next step for the model.
func (c *call) nextAsk() string {
	if field, question := c.nextQuestion(); field != "" {
		f, _, _ := claimFieldOf(field)
		return fmt.Sprintf("NEXT QUESTION (%d left), ask only this, in a few words after confirming what you filled: "+
			`%s (%s), e.g. "%s" Every reply in a claim ends with the next question.`, len(c.claim.missing()), field, f.Label, question)
	}
	if needed := c.claim.documentsNeeded(); needed != nil {
		return "Every field is filled; the documents section is open and ringed on screen. " +
			"Tell the customer to upload these with the buttons on screen: " + list(needed, ", ", documentLabel) + ". " +
			"You open the review once they are uploaded."
	}
	return "Every field and document is done; the review step is open on screen. Tell the " +
		"customer to tick the declaration and press Submit claim."
}

func (c *call) reviewClaim(ctx context.Context, _ *voqalize.Session, _ struct{}) (string, error) {
	if c.claim.kind == "" {
		return noClaim, nil
	}
	line, err := c.leadOn("")
	if err != nil {
		return "", err
	}
	owe(ctx, line)
	if missing := c.claim.missing(); missing != nil {
		return "Not yet: still missing " + strings.Join(missing, ", ") + ". " + c.nextAsk(), nil
	}
	return c.nextAsk(), nil
}

// ClaimSection is what show_claim_section takes.
type ClaimSection struct {
	Section string `json:"section"`
}

// showClaimSection rings a section, also one that this claim does not have, as in Python.
func (c *call) showClaimSection(ctx context.Context, _ *voqalize.Session, r ClaimSection) (string, error) {
	i := slices.IndexFunc(claimForm.Sections, func(s claimSection) bool { return s.ID == r.Section })
	if i < 0 {
		return "No section " + kit.PyRepr(r.Section) + ".", nil
	}
	if err := c.send(scene.Section, arg("section", r.Section)); err != nil {
		return "", err
	}
	needed := c.claim.documentsNeeded()
	if r.Section == "documents" && needed != nil {
		owe(ctx, c.line("upload_only", "docs", documentsSaid(needed, c.lang)))
		return "The documents section is ringed. Still to upload: " + list(needed, ", ", documentLabel) + ". " + c.nextAsk(), nil
	}

	var holds []string
	for _, f := range claimForm.Sections[i].Fields {
		if !c.claim.shows(f.ShowIf) {
			continue
		}
		value := "EMPTY"
		if c.claim.filled(f.ID) {
			if c.claim.values.get(f.ID) == "" {
				// Known bug, kept as in Python: of a field filled in by hand only the name is
				// known, and the tool fails with it.
				return "", errors.New(kit.PyRepr(f.ID))
			}
			value = c.claim.display(f.ID)
		}
		holds = append(holds, f.ID+" = "+value)
	}
	line, err := c.leadOn("")
	if err != nil {
		return "", err
	}
	owe(ctx, line)
	if r.Section == "documents" {
		return "The documents section is ringed. Still to upload: none. " + c.nextAsk(), nil
	}
	return "Section " + r.Section + " is ringed on screen: " + strings.Join(holds, "; ") + ". " + c.nextAsk(), nil
}
