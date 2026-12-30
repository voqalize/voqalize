package leadqual

import (
	"context"
	"log/slog"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/voice"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// tools are what the model may call. A tool's description and its arguments' tags are
// part of the prompt.
//
// Only check_eligibility is NeedsResultNow: the model cannot say the verdict without it.
// The others act on the call, and their results wait for the customer's next turn.
func (b *brain) tools() []voice.Tool {
	return []voice.Tool{
		kit.Takes("details", voice.NeedsResultNow(voice.NewTool("check_eligibility", `Check whether a customer qualifies for an Auric Gold Finance gold
loan. In the same response, before calling, tell the user you are
checking their eligibility. Returns {eligible, reason} in English, read
at once — translate the reason for the customer.`, b.checkEligibility))),
		kit.Takes("to", voice.NewTool("switch_language", `Switch the conversation to a different language when the user
explicitly requests one. In the same response, before calling,
acknowledge their request in one short sentence in the language the call
is in now — it is spoken before the voice changes. From the user's next
turn, the conversation continues in the new language and its native
script.`, b.switchLanguage)),
		kit.Takes("record", voice.NewTool("end_call", `End the call and record the outcome. Say the goodbye in the same
response, before calling — nothing is said after it. All arguments must
be in English regardless of the conversation language. Use
outcome='qualified' when every Step 1 and Step 2 question is answered; a
failure outcome when the call cannot proceed.`, b.endCall)),
	}
}

// CheckEligibility is what check_eligibility takes.
type CheckEligibility struct {
	IsJewellery         bool    `json:"is_jewellery" jsonschema:"True if the gold is household jewellery (not coins or bars)."`
	GoldWeightGrams     float64 `json:"gold_weight_grams" jsonschema:"Gold weight in grams."`
	LoanAmountThousands int     `json:"loan_amount_thousands" jsonschema:"Desired loan amount in thousands of rupees (e.g. 50 = 50000)."`
	TenureMonths        *int    `json:"tenure_months,omitempty" jsonschema:"Desired tenure in months (3 to 12)."`
}

// JSONSchemaDescription is what the model reads of the type.
func (CheckEligibility) JSONSchemaDescription() string {
	return "The one parameter of ``check_eligibility`` — not rendered, just the facts\n" +
		"the deterministic rules run on."
}

func (b *brain) checkEligibility(ctx context.Context, _ *voqalize.Session, d CheckEligibility) (string, error) {
	eligible, reason := eligibility(d)
	slog.InfoContext(ctx, "lead-qual: check eligibility", "eligible", eligible)
	return kit.PyRepr(kit.Dict{{"eligible", eligible}, {"reason", reason}}), nil
}

// SwitchLanguage is what switch_language takes.
type SwitchLanguage struct {
	Language Language `json:"language" jsonschema:"Target language."`
}

func (b *brain) switchLanguage(ctx context.Context, s *voqalize.Session, to SwitchLanguage) (string, error) {
	slog.InfoContext(ctx, "lead-qual: switch language", "language", to.Language)
	// One lock over both, so that of two switches the later one wins in both.
	b.mu.Lock()
	defer b.mu.Unlock()
	b.language = to.Language
	if err := kit.ConfigureSoon(ctx, s, to.Language.config()); err != nil {
		return "", err
	}
	return kit.PyRepr(kit.Dict{{"switched_to", to.Language}}), nil
}

// EndCall is what end_call takes: the page's Lead without who the customer is.
type EndCall struct {
	Outcome           Outcome   `json:"outcome" jsonschema:"Final outcome of the call."`
	GoldForm          *GoldForm `json:"gold_form,omitempty" jsonschema:"Form of the customer's gold."`
	GoldWeightGrams   *float64  `json:"gold_weight_grams,omitempty" jsonschema:"Gold weight in grams."`
	LoanAmountINR     *float64  `json:"loan_amount_inr,omitempty" jsonschema:"Desired loan amount in rupees."`
	LoanPurpose       *string   `json:"loan_purpose,omitempty" jsonschema:"Stated purpose of the loan."`
	Timeline          *Timeline `json:"timeline,omitempty" jsonschema:"How soon the customer needs funds."`
	PreferredNextStep *NextStep `json:"preferred_next_step,omitempty" jsonschema:"Preferred next step."`
}

// JSONSchemaDescription is what the model reads of the type.
func (EndCall) JSONSchemaDescription() string {
	return "The one parameter of ``end_call``. The identity fields on the rendered\n" +
		"lead (name/phone/state/city) come from the enquiry-form payload the brain\n" +
		"already holds, not from here — a hallucinated name is not one the model can\n" +
		"hand back to us."
}

func (b *brain) endCall(ctx context.Context, s *voqalize.Session, record EndCall) (string, error) {
	slog.InfoContext(ctx, "lead-qual: end call", "outcome", record.Outcome)
	ended := CallEnded{
		Outcome: record.Outcome,
		Lead: Lead{
			Name:              formText(b.form, "name"),
			Phone:             formText(b.form, "phone"),
			State:             formText(b.form, "state"),
			City:              formText(b.form, "city"),
			GoldForm:          record.GoldForm,
			GoldWeightGrams:   record.GoldWeightGrams,
			LoanAmountINR:     record.LoanAmountINR,
			LoanPurpose:       record.LoanPurpose,
			Timeline:          record.Timeline,
			PreferredNextStep: record.PreferredNextStep,
		},
	}
	if record.Outcome == Qualified {
		ended.Branch = &Branch{
			Name:    formText(b.form, "branch_name"),
			Address: formText(b.form, "branch_address"),
		}
	}
	if err := s.Dispatch(ended); err != nil {
		return "", err
	}
	b.mu.Lock()
	tag := speech[b.language].tag
	b.mu.Unlock()
	kit.Landed(ctx, kit.Phrase(tag, kit.Thanks)...)
	return kit.PyRepr(kit.Dict{{"status", record.Outcome}}), nil
}
