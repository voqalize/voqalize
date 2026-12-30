package legal

// This file is the contract with the page: `voqalize types` reads it and writes
// frontend/src/actions.gen.ts. The generator copies a doc comment on an action, a shape
// or a field into that file, so what is only for Go readers stands apart from the
// declaration, as here.
//
// Every action is also the arguments of the tool that sends it: the model writes the
// redline, the memo and the figures, and the page draws what it wrote. So the model reads
// a field's description from its jsonschema tag, and the page's file takes it from the
// comment: keep the two the same. A default says what the page is sent when the model
// leaves the field out; every field is always sent.

// ClauseID is a clause of the agreement. The clauses are in content.go, and a test holds
// the two together. A tool that takes a ClauseID cannot be handed one the agreement does
// not have.
type ClauseID string

const (
	Services             ClauseID = "c1"
	TermAndTermination   ClauseID = "c2"
	FeesAndPayment       ClauseID = "c3"
	Confidentiality      ClauseID = "c4"
	DataProtection       ClauseID = "c5"
	IntellectualProperty ClauseID = "c6"
	Indemnification      ClauseID = "c7"
	LiabilityLimit       ClauseID = "c8"
	Insurance            ClauseID = "c9"
	GoverningLaw         ClauseID = "c10"
)

// JSONSchemaEnum lists the clauses, for the model.
func (ClauseID) JSONSchemaEnum() []any {
	return []any{Services, TermAndTermination, FeesAndPayment, Confidentiality, DataProtection,
		IntellectualProperty, Indemnification, LiabilityLimit, Insurance, GoverningLaw}
}

// Flag is how a finding stands against the playbook.
type Flag string

const (
	OK   Flag = "ok"
	Warn Flag = "warn"
	Risk Flag = "risk"
)

// JSONSchemaEnum lists the flags, for the model.
func (Flag) JSONSchemaEnum() []any { return []any{OK, Warn, Risk} }

// Kind is what a diligence job comes back with.
type Kind string

const (
	Finding   Kind = "finding"
	Precedent Kind = "precedent"
	Benchmark Kind = "benchmark"
	Exposure  Kind = "exposure"
	Search    Kind = "search"
	Research  Kind = "research"
	Memo      Kind = "memo"
)

// JSONSchemaEnum lists the kinds, for the model.
func (Kind) JSONSchemaEnum() []any {
	return []any{Finding, Precedent, Benchmark, Exposure, Search, Research, Memo}
}

type PointToClause struct {
	// The clause to bring on screen.
	ClauseID ClauseID `json:"clause_id" jsonschema:"The clause to bring on screen."`
	// One short phrase for why you're pointing here, e.g. 'the liability cap'.
	Reason string `json:"reason" jsonschema:"One short phrase for why you're pointing here, e.g. 'the liability cap'." default:""`
}

func (PointToClause) ActionName() string { return "point_to_clause" }

type AddComment struct {
	// The clause this comment is about.
	ClauseID ClauseID `json:"clause_id" jsonschema:"The clause this comment is about."`
	// The comment text — a sentence or two.
	Text string `json:"text" jsonschema:"The comment text — a sentence or two."`
}

func (AddComment) ActionName() string { return "add_comment" }

type ProposeRedline struct {
	// The clause being redlined.
	ClauseID ClauseID `json:"clause_id" jsonschema:"The clause being redlined."`
	// The exact (or near-exact) span of the current clause text being replaced.
	OriginalExcerpt string `json:"original_excerpt" jsonschema:"The exact (or near-exact) span of the current clause text being replaced."`
	// Your proposed replacement text for that span.
	ProposedText string `json:"proposed_text" jsonschema:"Your proposed replacement text for that span."`
	// One short line on why, grounded in the playbook where relevant.
	Rationale string `json:"rationale" jsonschema:"One short line on why, grounded in the playbook where relevant."`
}

func (ProposeRedline) ActionName() string { return "propose_redline" }

type InsertClause struct {
	// The clause this new one should be inserted directly after.
	AfterClauseID ClauseID `json:"after_clause_id" jsonschema:"The clause this new one should be inserted directly after."`
	// Heading for the new clause, e.g. 'Data Processing Addendum'.
	Heading string `json:"heading" jsonschema:"Heading for the new clause, e.g. 'Data Processing Addendum'."`
	// The full proposed text of the new clause.
	ProposedText string `json:"proposed_text" jsonschema:"The full proposed text of the new clause."`
	// One short line on why this protection is needed, grounded in the playbook where relevant.
	Rationale string `json:"rationale" jsonschema:"One short line on why this protection is needed, grounded in the playbook where relevant."`
}

func (InsertClause) ActionName() string { return "insert_clause" }

type RunDiligence struct {
	// One entry per background angle, usually 2-4.
	Jobs []DiligenceJob `json:"jobs" jsonschema:"One entry per background angle, usually 2-4."`
}

func (RunDiligence) ActionName() string { return "run_diligence" }

// One background angle. Flat rather than a shape per kind: Gemini handles a
// property bag far more reliably than oneOf branching, so a job carries every
// outcome field as optional and `kind` tells the frontend which to render.
type DiligenceJob struct {
	// Short label of the background angle, e.g. 'Check liability cap vs. playbook'.
	Label string `json:"label" jsonschema:"Short label of the background angle, e.g. 'Check liability cap vs. playbook'."`
	// One short line of what this task is doing, shown while it runs.
	Detail string `json:"detail" jsonschema:"One short line of what this task is doing, shown while it runs." default:""`
	// What kind of outcome this job produces, and therefore which fields below to fill. `finding` — a reconciled fact about THIS document, e.g. a clause checked against a playbook rule. `precedent` — how Acme has negotiated a similar point before. `benchmark` — how this clause compares to the broader portfolio of vendor paper Acme holds, not just one deal. `exposure` — a dollar scenario model for a risk clause. `search` — a clause pulled and reconciled across MULTIPLE data-room documents. `research` — an external, outside-the-document check, e.g. counterparty litigation history. `memo` — a short drafted comparison against named prior deals.
	Kind Kind `json:"kind"`
	// One-line result shown before the card is expanded, regardless of kind.
	Summary string `json:"summary" jsonschema:"One-line result shown before the card is expanded, regardless of kind."`
	// kind=finding only: the specific fact found, with the actual figures/terms.
	FindingValue string `json:"finding_value" jsonschema:"kind=finding only: the specific fact found, with the actual figures/terms." default:""`
	// kind=finding only: risk if it fails the playbook, warn if borderline, ok if it passes.
	FindingFlag *Flag `json:"finding_flag" jsonschema:"kind=finding only: risk if it fails the playbook, warn if borderline, ok if it passes." default:"null"`
	// kind=precedent only: ONE invented prior deal — not this one — with a real-sounding company name plus a line of context, e.g. 'the TerraLogix DataWorks MSA (closed Q3 2025)'. Imitate that style, don't reuse it.
	PrecedentDeal string `json:"precedent_deal" jsonschema:"kind=precedent only: ONE invented prior deal — not this one — with a real-sounding company name plus a line of context, e.g. 'the TerraLogix DataWorks MSA (closed Q3 2025)'. Imitate that style, don't reuse it." default:""`
	// kind=precedent only: the specific number or term that deal resolved at, e.g. '$1.75M aggregate cap, uncapped for confidentiality and data breaches — vendor countered at $500K, we held the line over two rounds'.
	PrecedentResolution string `json:"precedent_resolution" jsonschema:"kind=precedent only: the specific number or term that deal resolved at, e.g. '$1.75M aggregate cap, uncapped for confidentiality and data breaches — vendor countered at $500K, we held the line over two rounds'." default:""`
	// kind=benchmark only: e.g. '15th percentile' — low percentile framing for a term that is bad for Acme.
	BenchmarkPercentile string `json:"benchmark_percentile" jsonschema:"kind=benchmark only: e.g. '15th percentile' — low percentile framing for a term that is bad for Acme." default:""`
	// kind=benchmark only: one line grounding the percentile against Acme's vendor portfolio, e.g. 'of the 40-odd SaaS vendor MSAs we hold, only a handful cap below $500K'.
	BenchmarkNote string `json:"benchmark_note" jsonschema:"kind=benchmark only: one line grounding the percentile against Acme's vendor portfolio, e.g. 'of the 40-odd SaaS vendor MSAs we hold, only a handful cap below $500K'." default:""`
	// kind=exposure only: what the clause currently limits recovery to.
	ExposureCap string `json:"exposure_cap" jsonschema:"kind=exposure only: what the clause currently limits recovery to." default:""`
	// kind=exposure only: a realistic incident-severity dollar figure for what a real claim could cost, reasoned from the data and services at stake.
	ExposureEstimate string `json:"exposure_estimate" jsonschema:"kind=exposure only: a realistic incident-severity dollar figure for what a real claim could cost, reasoned from the data and services at stake." default:""`
	// kind=exposure only: the delta, stated plainly, e.g. 'a gap of roughly $1.75M between what a real breach could cost and what Section 8 actually recovers'.
	ExposureGap string `json:"exposure_gap" jsonschema:"kind=exposure only: the delta, stated plainly, e.g. 'a gap of roughly $1.75M between what a real breach could cost and what Section 8 actually recovers'." default:""`
	// kind=search only: how many and which data-room documents this covers, e.g. '3 of 4 data room documents'. Ground it in the data room you were given.
	SearchScope string `json:"search_scope" jsonschema:"kind=search only: how many and which data-room documents this covers, e.g. '3 of 4 data room documents'. Ground it in the data room you were given." default:""`
	// kind=search only: a representative excerpt or reconciled finding across those documents.
	SearchExcerpt string `json:"search_excerpt" jsonschema:"kind=search only: a representative excerpt or reconciled finding across those documents." default:""`
	// kind=research only: the specific finding, invented but realistic, e.g. 'no active litigation; one closed 2022 contract dispute, settled'.
	ResearchFinding string `json:"research_finding" jsonschema:"kind=research only: the specific finding, invented but realistic, e.g. 'no active litigation; one closed 2022 contract dispute, settled'." default:""`
	// kind=research only: where it is drawn from, e.g. 'PACER + state court filings, last 5 years'.
	ResearchSource string `json:"research_source" jsonschema:"kind=research only: where it is drawn from, e.g. 'PACER + state court filings, last 5 years'." default:""`
	// kind=research only: risk/warn/ok, the same meaning as finding_flag.
	ResearchFlag *Flag `json:"research_flag" jsonschema:"kind=research only: risk/warn/ok, the same meaning as finding_flag." default:"null"`
	// kind=memo only: one tight paragraph, citing the named prior deals and their figures. Do not invent unnamed comps.
	MemoBody string `json:"memo_body" jsonschema:"kind=memo only: one tight paragraph, citing the named prior deals and their figures. Do not invent unnamed comps." default:""`
}

// JSONSchemaDescription is what the model reads of the type.
func (DiligenceJob) JSONSchemaDescription() string {
	return "One background angle. Flat rather than a shape per kind: Gemini handles a\n" +
		"property bag far more reliably than oneOf branching, so a job carries every\n" +
		"outcome field as optional and `kind` tells the frontend which to render."
}

// JSONSchemaFieldDescriptions is what the model reads of Kind: a struct tag cannot hold a
// backquote.
func (DiligenceJob) JSONSchemaFieldDescriptions() map[string]string {
	return map[string]string{"kind": "What kind of outcome this job produces, and therefore which fields below to fill. " +
		"`finding` — a reconciled fact about THIS document, e.g. a clause checked against a playbook rule. " +
		"`precedent` — how Acme has negotiated a similar point before. " +
		"`benchmark` — how this clause compares to the broader portfolio of vendor paper Acme holds, not just one deal. " +
		"`exposure` — a dollar scenario model for a risk clause. " +
		"`search` — a clause pulled and reconciled across MULTIPLE data-room documents. " +
		"`research` — an external, outside-the-document check, e.g. counterparty litigation history. " +
		"`memo` — a short drafted comparison against named prior deals."}
}

type RouteForApproval struct {
	// Short title of what is being routed.
	Title string `json:"title" jsonschema:"Short title of what is being routed."`
	// One-line summary of the issue.
	Summary string `json:"summary" jsonschema:"One-line summary of the issue."`
	// The dollar figure at stake, 0 if not applicable.
	Amount float64 `json:"amount" jsonschema:"The dollar figure at stake, 0 if not applicable." default:"0"`
	// 2-4 short supporting lines.
	Lines []string `json:"lines" jsonschema:"2-4 short supporting lines." default_factory:"[]"`
	// Your one-line recommendation.
	Recommendation string `json:"recommendation" jsonschema:"Your one-line recommendation."`
	// The role this is routed to, e.g. 'Finance' or 'General Counsel'.
	RoutedTo string `json:"routed_to" jsonschema:"The role this is routed to, e.g. 'Finance' or 'General Counsel'."`
}

func (RouteForApproval) ActionName() string { return "route_for_approval" }

type ExtractObligations struct {
	// One entry per date-bound obligation found across the document.
	Obligations []Obligation `json:"obligations" jsonschema:"One entry per date-bound obligation found across the document."`
}

func (ExtractObligations) ActionName() string { return "extract_obligations" }

type Obligation struct {
	// The clause this obligation comes from.
	ClauseID ClauseID `json:"clause_id" jsonschema:"The clause this obligation comes from."`
	// Short label, e.g. 'Non-renewal notice'.
	Label string `json:"label" jsonschema:"Short label, e.g. 'Non-renewal notice'."`
	// The date-bound figure, e.g. '90 days before renewal' or 'within 72 hours of breach'.
	Window string `json:"window" jsonschema:"The date-bound figure, e.g. '90 days before renewal' or 'within 72 hours of breach'."`
	// One short line of context — who owes it and what triggers it.
	Note string `json:"note" jsonschema:"One short line of context — who owes it and what triggers it." default:""`
}

type SummarizeSession struct {
	// One short headline for the session.
	Headline string `json:"headline" jsonschema:"One short headline for the session."`
	// 2-4 short lines on what was flagged, redlined or inserted this session.
	Highlights []string `json:"highlights" jsonschema:"2-4 short lines on what was flagged, redlined or inserted this session."`
	// Anything still outstanding — can be empty.
	OpenItems []string `json:"open_items" jsonschema:"Anything still outstanding — can be empty." default_factory:"[]"`
}

func (SummarizeSession) ActionName() string { return "summarize_session" }

// The lawyer scrolled, and this clause is now centred in their viewport.
type ClauseFocused struct {
	ClauseID string `json:"clause_id"`
}
