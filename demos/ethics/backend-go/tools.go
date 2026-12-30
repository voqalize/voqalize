package ethics

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/stage"
	"github.com/voqalize/voqalize-go/voice"

	"github.com/voqalize/voqalize/go/brainkit/kit"

	"github.com/voqalize/voqalize/demos/ethics/backend-go/scene"
	"github.com/voqalize/voqalize/demos/ethics/backend-go/spoken"
)

// tools are what the model may call. A tool's description and its arguments' tags are
// part of the prompt.
//
// Each tool runs as one step of the call ([oneStep]), but for set_language, whose
// configuration has an order of its own.
func (c *call) tools() []voice.Tool {
	return []voice.Tool{
		voice.NewTool("begin", `Open the case workspace for a track (the call moves aside and the first
step opens) and fill what is already clear: the description and category
of a concern, or the kind of a service or HR matter. In the same response,
also fill everything else they already said. Calling it again switches the
track and keeps what was filled. For danger, say nothing first: it says the
call-112 line itself.`, oneStep(c, c.begin)),
		voice.NewTool("set_category", `Set what the concern is about (and its issue types), which adds that
category's questions to the steps.`, oneStep(c, c.setCategory)),
		voice.NewTool("choose", `Select the option(s) of a choice or multi field from what they said.`, oneStep(c, c.choose)),
		voice.NewTool("write", `Write into a text field (the description in their words, a detail);
append when they add to it.`, oneStep(c, c.write)),
		voice.NewTool("set_number", `Set an amount in rupees or a count of people.`, oneStep(c, c.setNumber)),
		voice.NewTool("set_when", `Fill when it happened: a date, a period, ongoing, or not sure.`, oneStep(c, c.setWhen)),
		voice.NewTool("set_place", `Fill a place step from the place as they said it: the brain finds the
unit (factory, store, warehouse, vendor) in the company's list.`, oneStep(c, c.setPlace)),
		voice.NewTool("add_person", `Add a person to the People step: a subject (the person reported), a
witness or the affected person, by role, with a name only if they said one.`, oneStep(c, c.addPerson)),
		voice.NewTool("no_one_else", `They say no one else was involved or saw it.`, oneStep(c, c.noOneElse)),
		voice.NewTool("set_anonymity", `Pick how they want to be identified. For named or confidential they type
their own name and contact on the card; never ask them to say it.`, oneStep(c, c.setAnonymity)),
		voice.NewTool("go_to_step", `Open one step of the workspace (to offer the evidence upload, or to go
back and change something).`, oneStep(c, c.goToStep)),
		voice.NewTool("describe_evidence", `Note evidence that exists but they cannot upload (it goes in the report).`, oneStep(c, c.describeEvidence)),
		voice.NewTool("skip", `They don't know or would rather not answer this step: move on. A
required step is recorded as not known or not said.`, oneStep(c, c.skip)),
		voice.NewTool("review", `Write the case up on the Review step once every required step is
answered; it reads your short version back and asks them to press Submit.
Say only a few words before calling it.`, oneStep(c, c.review)),
		voice.NewTool("close_noted", `Service and HR: show the Noted card and file it for customer care or HR;
it says the close itself. Say nothing before it beyond a few words.`, oneStep(c, c.closeNoted)),
		voice.NewTool("end_call", `Hang up, after your goodbye in the same response, once they are done.`, oneStep(c, c.endCall)),
		voice.NewTool("set_language", `Speak and listen in another language for the rest of the call.`, c.setLanguage),
		// The model has to say something of what it reads.
		voice.NeedsResultNow(voice.NewTool("read_report", `Read the report as it stands: what is filled, what is still needed, the
computed priority and routing.`, oneStep(c, c.readReport))),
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

// NoArgs is what a tool without arguments takes.
type NoArgs struct{ voice.EmptyModel }

// done is what a tool that fills a step returns: what it did, and what to ask next.
func (c *call) done(what string) string {
	if next := c.report.next(); len(next) > 0 {
		return what + " Next: " + next[0] + " — ask: " + kit.PyRepr(c.question(next[0])) + "."
	}
	if c.report.ready() {
		return what + " Ready for review."
	}
	return what
}

// answer takes in the answer to a field and makes the move that shows it.
func (c *call) answer(ctx context.Context, field string, value any, move stage.Move, args ...stage.ToolArg) error {
	c.report.give(field, value)
	if err := c.send(move, args...); err != nil {
		return err
	}
	landedNoted.show(ctx)
	return nil
}

// orEmpty is what an optional argument holds, and the zero value when it was left out.
func orEmpty[T any](p *T) (v T) {
	if p != nil {
		v = *p
	}
	return v
}

// BeginRequest is what begin takes.
type BeginRequest struct {
	Track       Track                   `json:"track" jsonschema:"ethics: a genuine ethics or whistleblower concern. danger: someone is in danger right now. service: a customer-service matter. hr: an HR request with no misconduct."`
	Description *string                 `json:"description" default:"null" jsonschema:"ethics or danger: what happened, in their words, neutral, first person kept."`
	Category    *scene.CategoryCategory `json:"category" default:"null" jsonschema:"ethics or danger: the category, if it is already clear."`
	IssueTypes  *[]string               `json:"issue_types" default:"null" jsonschema:"Issue type ids of that category."`
	Kind        *string                 `json:"kind" default:"null" jsonschema:"service: the service_kind option id (delayed, not_delivered, …); hr: the hr_kind option id (salary, leave, …)."`
}

func (c *call) begin(ctx context.Context, s *voqalize.Session, q BeginRequest) (string, error) {
	r := &c.report
	if r.filed || r.noted {
		return "This contact is already filed; nothing more to open.", nil
	}
	head := "Opened"
	if r.track != "" && r.track != q.Track {
		head = "Switched to"
	}
	r.track, c.openedAt = q.Track, c.turns
	if err := c.send(scene.Begin, arg("track", string(q.Track))); err != nil {
		return "", err
	}
	r.step = r.steps()[0]

	// What is already clear goes through the tools that fill it.
	var results []string
	also := func(result string, err error) error {
		result, _, _ = strings.Cut(result, " Next:")
		results = append(results, result)
		return err
	}
	var err error
	if q.Track.isConcern() {
		if text := orEmpty(q.Description); text != "" {
			err = also(c.write(ctx, s, WriteRequest{Field: "description", Text: text, Mode: scene.TextModeReplace}))
		}
		if err == nil && q.Category != nil {
			err = also(c.setCategory(ctx, s, CategoryRequest{Category: *q.Category, IssueTypes: q.IssueTypes}))
		}
	} else if kind := orEmpty(q.Kind); kind != "" {
		err = also(c.choose(ctx, s, ChooseRequest{Field: string(q.Track) + "_kind", Options: []string{kind}}))
	}
	if err != nil {
		return "", err
	}
	if q.Track == Danger {
		// Known bug, kept as in Python: the line asks where it is, also when they just said.
		endWith(ctx, dangerLine[c.lang])
	} else {
		landedBegin.show(ctx)
	}
	head += " the " + string(q.Track) + " track. Steps: " + strings.Join(r.steps(), ", ") + "."
	if !q.Track.isConcern() {
		head += " Ask at most one detail if useful, then call close_noted on their next turn (or now, if there is nothing to ask)."
	}
	return c.done(strings.Join(append([]string{head}, results...), " ")), nil
}

// CategoryRequest is what set_category takes.
type CategoryRequest struct {
	Category   scene.CategoryCategory `json:"category"`
	IssueTypes *[]string              `json:"issue_types" default:"null" jsonschema:"Issue type ids of that category: kickbacks, bribery, theft…"`
}

func (c *call) setCategory(ctx context.Context, _ *voqalize.Session, q CategoryRequest) (string, error) {
	r := &c.report
	if why := r.notOpen(); why != "" {
		return why, nil
	}
	if !r.track.isConcern() {
		return "Categories are for a genuine concern: call begin with ethics first.", nil
	}
	chosen := categoryOf(string(q.Category))
	var issues, others []string
	for _, id := range orEmpty(q.IssueTypes) {
		if slices.Contains(chosen.IssueTypes, id) {
			issues = append(issues, id)
		} else {
			others = append(others, id)
		}
	}
	// Known bug, kept as in Python: a skipped category stays among the skipped steps.
	r.answers.set("category", chosen.ID)
	r.answers.set("issue_types", list(issues))
	args := []stage.ToolArg{arg("category", chosen.ID)}
	if issues != nil {
		args = append(args, arg("issue_types", issues))
	}
	if err := c.send(scene.Category, args...); err != nil {
		return "", err
	}
	landedNoted.show(ctx)
	result := "Category " + chosen.Label + "; its questions: " + strings.Join(chosen.Questions, ", ") + "."
	if others != nil {
		result += " Not in this category, dropped: " + strings.Join(others, ", ") + "."
	}
	return c.done(result), nil
}

// ChooseRequest is what choose takes.
type ChooseRequest struct {
	Field   string   `json:"field" jsonschema:"A choice or multi field id: relationship, posh_nature, …"`
	Options []string `json:"options" jsonschema:"Option ids; one for a choice, the full set for a multi."`
}

func (c *call) choose(ctx context.Context, _ *voqalize.Session, q ChooseRequest) (string, error) {
	if why := c.report.refuses(q.Field); why != "" {
		return why, nil
	}
	kind := graph.Fields.of[q.Field].Step
	if kind != "choice" && kind != "multi" {
		return q.Field + " is a " + kind + " step, not a choice.", nil
	}
	options := optionsOf(q.Field)
	picked := q.Options
	if len(picked) == 0 || slices.ContainsFunc(picked, func(id string) bool { return !hasOption(options, id) }) {
		var ids []string
		for _, o := range options {
			ids = append(ids, o.ID)
		}
		slices.Sort(ids)
		return "Unknown option for " + q.Field + ". Options: " + strings.Join(ids, ", ") + ".", nil
	}
	var answer any = list(picked)
	if kind == "choice" {
		picked = picked[:1]
		answer = picked[0]
	}
	if err := c.answer(ctx, q.Field, answer, scene.Choose, arg("field", q.Field), arg("options", picked)); err != nil {
		return "", err
	}
	var labels []string
	for _, id := range picked {
		at := slices.IndexFunc(options, func(o option) bool { return o.ID == id })
		labels = append(labels, options[at].Label)
	}
	return c.done(q.Field + ": " + strings.Join(labels, ", ") + "."), nil
}

// WriteRequest is what write takes.
type WriteRequest struct {
	Field string         `json:"field" jsonschema:"A text field id: description, brib_linked, data_how, outcome…"`
	Text  string         `json:"text" jsonschema:"In their words, neutral, first person kept as said."`
	Mode  scene.TextMode `json:"mode" default:"replace"`
}

func (c *call) write(ctx context.Context, _ *voqalize.Session, q WriteRequest) (string, error) {
	if why := c.report.refuses(q.Field); why != "" {
		return why, nil
	}
	if kind := graph.Fields.of[q.Field].Step; kind != "text" {
		return q.Field + " is a " + kind + " step, not text.", nil
	}
	added := kit.Strip(q.Text)
	whole := added
	if q.Mode == scene.TextModeAppend {
		before := text(c.report.answers.get(q.Field))
		if strings.Contains(before, added) {
			return c.done(q.Field + " already has that."), nil
		}
		whole = kit.Strip(before + " " + added)
	}
	err := c.answer(ctx, q.Field, whole, scene.Text, arg("field", q.Field), arg("text", added), arg("mode", string(q.Mode)))
	if err != nil {
		return "", err
	}
	return c.done(q.Field + " written."), nil
}

// NumberRequest is what set_number takes.
type NumberRequest struct {
	Field  string `json:"field" jsonschema:"brib_amount, fraud_amount, coi_value (rupees), safety_exposed, labour_workers, data_count (people)."`
	Value  int    `json:"value" jsonschema:"Whole rupees for an amount (dedh lakh is 150000), else a count."`
	Approx bool   `json:"approx" default:"true" jsonschema:"They guessed or said roughly."`
}

func (c *call) setNumber(ctx context.Context, _ *voqalize.Session, q NumberRequest) (string, error) {
	if why := c.report.refuses(q.Field); why != "" {
		return why, nil
	}
	value, shown, corrected := q.Value, strconv.Itoa(q.Value), ""
	switch graph.Fields.of[q.Field].Step {
	case "amount":
		newestFirst := slices.Clone(c.heard)
		slices.Reverse(newestFirst)
		value, corrected = spoken.Reconcile(q.Value, newestFirst)
		shown = kit.Rupees(float64(value))
	case "number":
	default:
		return q.Field + " is not a number.", nil
	}
	err := c.answer(ctx, q.Field, value, scene.Number, arg("field", q.Field), arg("value", value), arg("approx", q.Approx))
	if err != nil {
		return "", err
	}
	result := q.Field + ": "
	if q.Approx {
		result += "about "
	}
	result += shown + "."
	if corrected != "" {
		result += " " + corrected
	}
	return c.done(result), nil
}

// WhenRequest is what set_when takes.
type WhenRequest struct {
	Kind  scene.WhenKind `json:"kind"`
	Start *string        `json:"start" default:"null" jsonschema:"YYYY-MM-DD or YYYY-MM."`
	End   *string        `json:"end" default:"null" jsonschema:"YYYY-MM-DD or YYYY-MM, a period's end."`
	Note  *string        `json:"note" default:"null" jsonschema:"As said when vague: 'around Diwali'."`
}

func (c *call) setWhen(ctx context.Context, _ *voqalize.Session, q WhenRequest) (string, error) {
	if why := c.report.refuses("when"); why != "" {
		return why, nil
	}
	when, args := given("kind", string(q.Kind), "start", q.Start, "end", q.End, "note", q.Note)
	if err := c.answer(ctx, "when", when, scene.When, args...); err != nil {
		return "", err
	}
	return c.done("when: " + short(when) + "."), nil
}

// given is names and values by turns, those that are not nil, as an answer and as the
// arguments of a move. A value is a string or a *string.
func given(pairs ...any) (*kit.Dict, []stage.ToolArg) {
	answer := &kit.Dict{}
	var args []stage.ToolArg
	for pair := range slices.Chunk(pairs, 2) {
		value, isText := pair[1].(string)
		if p, ok := pair[1].(*string); ok && p != nil {
			value, isText = *p, true
		}
		if isText {
			answer.Set(pair[0], value)
			args = append(args, arg(pair[0].(string), value))
		}
	}
	return answer, args
}

// PlaceRequest is what set_place takes.
type PlaceRequest struct {
	Place string           `json:"place" jsonschema:"The place as they said it ('the Peenya factory', 'Indiranagar store', 'ST-BLR-07'), or empty when only a city is known."`
	Field scene.WhereField `json:"field" default:"where"`
	City  *string          `json:"city" default:"null"`
	Pin   *string          `json:"pin" default:"null" jsonschema:"Six-digit PIN code, if they said it."`
	Note  *string          `json:"note" default:"null" jsonschema:"Where exactly: 'cutting floor, line 4'."`
}

func (c *call) setPlace(ctx context.Context, _ *voqalize.Session, q PlaceRequest) (string, error) {
	field := string(q.Field)
	if why := c.report.refuses(field); why != "" {
		return why, nil
	}
	found := findUnits(q.Place)
	var code *string
	city, note := q.City, q.Note
	var result string
	if len(found) == 1 {
		code, city = &found[0].Code, &found[0].City
		result = found[0].String() + "."
	} else {
		if orEmpty(city) == "" {
			city = nil
			if len(found) > 0 && !slices.ContainsFunc(found, func(u unit) bool { return u.City != found[0].City }) {
				city = &found[0].City
			}
		}
		if orEmpty(note) == "" {
			note = nil
			if q.Place != "" {
				note = &q.Place
			}
		}
		result = "No unit of the company matches; recorded the city and their words."
		if len(found) > 0 {
			var lines []string
			for _, u := range found[:min(6, len(found))] {
				lines = append(lines, u.String())
			}
			result = "Not sure which unit; recorded the city and their words. Ask which one: " + strings.Join(lines, "; ") + "."
		}
	}
	place, args := given("pin", q.Pin, "note", note, "unit_code", code, "city", city)
	if err := c.answer(ctx, field, place, scene.Where, append([]stage.ToolArg{arg("field", field)}, args...)...); err != nil {
		return "", err
	}
	return c.done(field + ": " + result), nil
}

// PersonRequest is what add_person takes.
type PersonRequest struct {
	Kind scene.PersonKind `json:"kind" jsonschema:"subject: the person reported; witness; affected: the person it happened to."`
	Role string           `json:"role" jsonschema:"Their role as said: 'line supervisor', 'store manager'."`
	Name *string          `json:"name" default:"null" jsonschema:"Only if the caller said it."`
	Unit *string          `json:"unit" default:"null" jsonschema:"Their unit or place, as said."`
	Note *string          `json:"note" default:"null"`
}

func (c *call) addPerson(ctx context.Context, _ *voqalize.Session, q PersonRequest) (string, error) {
	r := &c.report
	if why := r.refuses("people"); why != "" {
		return why, nil
	}
	var code *string
	if found := findUnits(orEmpty(q.Unit)); len(found) == 1 {
		code = &found[0].Code
	}
	person, args := given("kind", string(q.Kind), "role", q.Role, "name", orNil(q.Name), "unit_code", code, "note", orNil(q.Note))
	people := r.answers.people()
	// The same role and name again is more about the same person.
	name, _ := person.Get("name")
	same := slices.IndexFunc(people, func(p any) bool { return in(p, "role") == any(q.Role) && in(p, "name") == name })
	if same < 0 {
		people = append(people, person)
	} else {
		people[same] = person
	}
	r.setPeople(people)
	if err := c.send(scene.Person, args...); err != nil {
		return "", err
	}
	landedNoted.show(ctx)
	return c.done(fmt.Sprintf("People: %d (%s).", len(people), short(people))), nil
}

// orNil is an optional text, nil also when it is empty.
func orNil(p *string) *string {
	if orEmpty(p) == "" {
		return nil
	}
	return p
}

func (c *call) noOneElse(ctx context.Context, _ *voqalize.Session, _ NoArgs) (string, error) {
	if why := c.report.refuses("people"); why != "" {
		return why, nil
	}
	if !c.report.answers.has("people") {
		if err := c.nobody(); err != nil {
			return "", err
		}
	}
	c.report.passed["people"] = true
	landedNoted.show(ctx)
	return c.done("People: no one else."), nil
}

// nobody records that no one else was involved.
func (c *call) nobody() error {
	c.report.answers.set("people_none", true)
	return c.send(scene.Choose, arg("field", "people"), arg("options", []string{"none"}))
}

// AnonymityRequest is what set_anonymity takes.
type AnonymityRequest struct {
	Mode scene.AnonymityMode `json:"mode"`
}

func (c *call) setAnonymity(ctx context.Context, _ *voqalize.Session, q AnonymityRequest) (string, error) {
	if why := c.report.refuses("anonymity"); why != "" {
		return why, nil
	}
	mode := string(q.Mode)
	if err := c.answer(ctx, "anonymity", mode, scene.Anonymity, arg("mode", mode)); err != nil {
		return "", err
	}
	then := " They type their name and contact on the card themselves; do not ask them to say it."
	if q.Mode == scene.AnonymityModeAnonymous {
		then = " Never ask for their name or contact."
	}
	return c.done("anonymity: " + mode + "." + then), nil
}

// StepRequest is what go_to_step takes.
type StepRequest struct {
	Step string `json:"step" jsonschema:"A step id of the open track: evidence, when, people, review…"`
}

func (c *call) goToStep(ctx context.Context, _ *voqalize.Session, q StepRequest) (string, error) {
	r := &c.report
	if why := r.notOpen(); why != "" {
		return why, nil
	}
	if steps := r.steps(); !slices.Contains(steps, q.Step) {
		return "Not a step now. Steps: " + strings.Join(steps, ", ") + ".", nil
	}
	r.step = q.Step
	if err := c.send(scene.Step, arg("step", q.Step)); err != nil {
		return "", err
	}
	if q.Step == "evidence" {
		landedEvidence.show(ctx)
	} else {
		landedStep.show(ctx)
	}
	// Known bug, kept as in Python: the question is the English one in a Hindi call too.
	return "Opened " + q.Step + ". Its question: " + kit.PyRepr(graph.Fields.of[q.Step].Ask) + ".", nil
}

// EvidenceRequest is what describe_evidence takes.
type EvidenceRequest struct {
	Text string `json:"text" jsonschema:"The evidence that exists but is not uploaded, as they said it."`
}

func (c *call) describeEvidence(ctx context.Context, _ *voqalize.Session, q EvidenceRequest) (string, error) {
	r := &c.report
	if why := r.refuses("evidence"); why != "" {
		return why, nil
	}
	r.evidenceNote = kit.Strip(q.Text)
	r.passed["evidence"] = true
	if err := c.send(scene.Text, arg("field", "evidence_note"), arg("text", r.evidenceNote), arg("mode", "replace")); err != nil {
		return "", err
	}
	landedNoted.show(ctx)
	return c.done("Evidence described; it goes in the write-up."), nil
}

// SkipRequest is what skip takes.
type SkipRequest struct {
	Step string `json:"step" jsonschema:"The step they don't know or would rather not answer."`
}

func (c *call) skip(ctx context.Context, _ *voqalize.Session, q SkipRequest) (string, error) {
	r := &c.report
	if why := r.refuses(q.Step); why != "" {
		return why, nil
	}
	r.passed[q.Step] = true
	if graph.Fields.of[q.Step].Required && !r.answered(q.Step) {
		if err := c.notSaid(q.Step); err != nil {
			return "", err
		}
	}
	landedNoted.show(ctx)
	return c.done(q.Step + " skipped."), nil
}

// notSaid gives a required step the answer that says there is none.
//
// Known bug, kept as in Python: the category and the anonymity have no such answer. They
// are then never asked again and still required, so the report cannot be reviewed.
func (c *call) notSaid(step string) error {
	const notKnown, notSaid = "Not known to the reporter.", "Not said"
	answers := &c.report.answers
	switch kind := graph.Fields.of[step].Step; kind {
	case "people":
		return c.nobody()
	case "choice", "multi":
		pick := "prefer_not_to_say"
		for _, id := range []string{"unsure", "unknown"} { // the last one there wins
			if hasOption(optionsOf(step), id) {
				pick = id
			}
		}
		answers.set(step, pick)
		if kind == "multi" {
			answers.set(step, []any{pick})
		}
		return c.send(scene.Choose, arg("field", step), arg("options", []string{pick}))
	case "text":
		answers.set(step, notKnown)
		return c.send(scene.Text, arg("field", step), arg("text", notKnown), arg("mode", "replace"))
	case "date":
		answers.set(step, &kit.Dict{{"kind", "unsure"}})
		return c.send(scene.When, arg("kind", "unsure"))
	case "place":
		answers.set(step, &kit.Dict{{"note", notSaid}})
		return c.send(scene.Where, arg("field", step), arg("note", notSaid))
	}
	return nil
}

// SpokenLanguage is a language the call can move to, by the name the model uses.
type SpokenLanguage string

const (
	English SpokenLanguage = "english"
	Hindi   SpokenLanguage = "hindi"
)

// JSONSchemaEnum lists the languages, for the model.
func (SpokenLanguage) JSONSchemaEnum() []any { return []any{English, Hindi} }

// LanguageRequest is what set_language takes.
type LanguageRequest struct {
	Language SpokenLanguage `json:"language"`
}

// Known bug, kept as in Python: the voice changes at once, so the last words the model
// said before the call, which are held back for an amount, are in the new language's voice.
func (c *call) setLanguage(ctx context.Context, s *voqalize.Session, q LanguageRequest) (string, error) {
	lang := persona.tag(string(q.Language))
	if err := c.speak(ctx, s, lang, soon(s)); err != nil {
		return "", err
	}
	return "the call is now in " + persona.languageName(lang), nil
}

func (c *call) readReport(context.Context, *voqalize.Session, NoArgs) (string, error) {
	return c.note(), nil
}
