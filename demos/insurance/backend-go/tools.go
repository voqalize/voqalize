package insurance

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/stage"
	"github.com/voqalize/voqalize-go/voice"

	"github.com/voqalize/voqalize/go/brainkit/kit"

	"github.com/voqalize/voqalize/demos/insurance/backend-go/scene"
)

// tools are what the model may call. A tool's description and its arguments' tags are
// part of the prompt.
//
// NeedsResultNow are the tools whose result the model has to say something of: a premium,
// a clause, the next question of the claim.
//
// Each tool runs as one step of the call ([oneStep]), but for set_language, whose
// configuration has an order of its own.
func (c *call) tools() []voice.Tool {
	return []voice.Tool{
		voice.NeedsResultNow(voice.NewTool("update_quote", `Fill the quote form on screen with the customer's answers (several at
once), switch add-ons on or off, and get the premium. Returns the
breakdown when complete, or what is still missing.`, oneStep(c, c.updateQuote))),
		voice.NeedsResultNow(voice.NewTool("search_policy", `Find the clauses of the customer's own policy wording that answer a
question like "am I covered if…". Read them, then answer and mark_clause.`, oneStep(c, c.searchPolicy))),
		voice.NewTool("mark_clause", `Open the policy document on screen and mark the clause that answers
the customer's question, with your verdict.`, oneStep(c, c.markClause)),
		voice.NeedsResultNow(voice.NewTool("open_policy", `Open one of the customer's policy documents on screen (optionally at a section).`, oneStep(c, c.openPolicy))),
		voice.NeedsResultNow(voice.NewTool("start_claim", `Open the claim form for a motor or health claim (and the policy, once
known), filling every answer the customer already gave in the same call.
Returns the form's sections and the next question.`, oneStep(c, c.startClaim))),
		voice.NeedsResultNow(voice.NewTool("fill_claim", `Fill the claim form on screen with every answer the customer gave, the
moment they give it (several at once). Pass each answer as they said it:
an amount in their own words ("around 1 and half lakhs"), a date as
YYYY-MM-DD. Returns what was filled, what is already on the form (never
ask for it again) and the one next question to ask.`, oneStep(c, c.fillClaim))),
		voice.NeedsResultNow(voice.NewTool("review_claim", `Check the whole claim form and open its review step once every field
and document is in. The customer ticks the declaration and presses
Submit claim themselves.`, oneStep(c, c.reviewClaim))),
		voice.NeedsResultNow(voice.NewTool("show_claim_section", `Ring one section of the claim form (documents rings the uploads still
missing) when the customer asks where something is. Returns what it
holds and the next question; it is never an answer on its own.`, oneStep(c, c.showClaimSection))),
		voice.NeedsResultNow(voice.NewTool("go_to", `Take the customer to another page (and so to another job). Then ask
the job's first question.`, oneStep(c, c.goTo))),
		voice.NewTool("set_language", `Switch the call to English or Hindi (listening and speaking) when the
customer asks. Say one short line in the new language in the same response.`, c.setLanguage),
	}
}

type tool[A any] func(context.Context, *voqalize.Session, A) (string, error)

// oneStep runs a tool in a [call.step]. A tool here only looks things up, changes the
// call's state and sends moves, so it holds the lock for no time worth counting.
func oneStep[A any](c *call, run tool[A]) tool[A] {
	return func(ctx context.Context, s *voqalize.Session, args A) (result string, err error) {
		err = c.step(s, func() error {
			result, err = run(ctx, s, args)
			return err
		})
		return result, err
	}
}

// PolicyQuestion is what search_policy takes.
type PolicyQuestion struct {
	Question string  `json:"question" jsonschema:"The customer's question, in English."`
	PolicyID *string `json:"policy_id" default:"null" jsonschema:"The policy it is about, when clear."`
}

func (c *call) searchPolicy(_ context.Context, _ *voqalize.Session, r PolicyQuestion) (string, error) {
	var asked *policy
	if r.PolicyID != nil {
		asked = policyOf(*r.PolicyID)
	}
	sections := "see the policy list"
	if asked != nil {
		if clauses := search(r.Question, asked.ID); clauses != nil {
			return list(clauses, "\n", found.String), nil
		}
		sections = asked.outline()
	}
	if clauses := search(r.Question, ""); clauses != nil {
		return list(clauses, "\n", found.String), nil
	}
	return "No clause matched. Sections: " + sections + ". Say the wording does not say.", nil
}

// Verdict is what a clause says to the customer's question.
type Verdict string

// JSONSchemaEnum lists them, for the model.
func (Verdict) JSONSchemaEnum() []any {
	return []any{"covered", "not_covered", "covered_with_limits", "depends"}
}

// MarkClause is what mark_clause takes.
type MarkClause struct {
	PolicyID string  `json:"policy_id"`
	ClauseID string  `json:"clause_id"`
	Verdict  Verdict `json:"verdict"`
}

func (c *call) markClause(ctx context.Context, _ *voqalize.Session, r MarkClause) (string, error) {
	p := policyOf(r.PolicyID)
	if p == nil {
		return noPolicy(r.PolicyID), nil
	}
	if !p.hasClause(r.ClauseID) {
		return "No clause " + r.ClauseID + " in " + p.ID + ". Use an id search_policy returned.", nil
	}
	c.reading(p)
	kit.Landed(ctx, c.line("clause"))
	return "Clause " + r.ClauseID + " of " + p.ID + " is marked on screen as " + string(r.Verdict) + ".",
		c.send(scene.Mark, arg("policy_id", p.ID), arg("clause_id", r.ClauseID), arg("verdict", string(r.Verdict)))
}

func noPolicy(id string) string {
	return "No policy " + kit.PyRepr(id) + "; policies: " + strings.Join(policyIDs, ", ") + "."
}

// reading takes in that a move opens this policy on screen.
func (c *call) reading(p *policy) {
	c.route, c.job = "my-policies/"+p.ID, explaining
}

// OpenPolicy is what open_policy takes.
type OpenPolicy struct {
	PolicyID string  `json:"policy_id"`
	Section  *string `json:"section" default:"null"`
}

func (c *call) openPolicy(ctx context.Context, _ *voqalize.Session, r OpenPolicy) (string, error) {
	p := policyOf(r.PolicyID)
	if p == nil {
		return noPolicy(r.PolicyID), nil
	}
	args := []stage.ToolArg{arg("policy_id", p.ID)}
	if r.Section != nil && *r.Section != "" {
		args = append(args, arg("section", *r.Section))
	}
	c.reading(p)
	owe(ctx, c.line("policy_open"))
	return p.ID + " (" + p.Plan + ") is open. Schedule: " + p.FirstLines(6) + ". Sections: " + p.outline() +
		". Say in a sentence what it is, and ask what they would like to check.", c.send(scene.PolicyOpen, args...)
}

// GoTo is what go_to takes.
type GoTo struct {
	Page string `json:"page" jsonschema:"home, quote, quote/<product>, insurance/<product>, my-policies, my-policies/<policy_id>, claim"`
}

func (c *call) goTo(ctx context.Context, _ *voqalize.Session, r GoTo) (string, error) {
	page := cmp.Or(strings.Trim(r.Page, "/"), "home")
	if !slices.Contains(pages, page) {
		return "No page " + kit.PyRepr(page) + ". Pages: " + strings.Join(pages, ", ") + ".", nil
	}
	c.arrive(page)
	owe(ctx, firstAsk[c.job][c.lang])
	return "Going to /" + page + ". Your job there: " + string(c.job) + " Ask the customer the first question " +
		"for it now, unless they already told you: then act on it.", c.send(scene.Go, arg("page", page))
}

// LanguageRequest is what set_language takes.
type LanguageRequest struct {
	Language string `json:"language"`
}

// JSONSchemaFieldDescriptions names the languages of persona.json.
func (LanguageRequest) JSONSchemaFieldDescriptions() map[string]string {
	return map[string]string{"language": "A language code: " + strings.Join(languageCodes, ", ") + "."}
}

func (c *call) setLanguage(ctx context.Context, s *voqalize.Session, r LanguageRequest) (string, error) {
	if !isLanguage(r.Language) {
		return "Not offered; languages: " + strings.Join(languageCodes, ", ") + ".", nil
	}
	switched, err := c.speak(ctx, s, r.Language, soon(s))
	if err != nil {
		return "", err
	}
	if !switched {
		return "The call is already in that language.", nil
	}
	return "The call is now in " + speakingOf(r.Language).Label + ".", nil
}
