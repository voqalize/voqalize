package payrollsite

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

	"github.com/voqalize/voqalize/demos/payroll_site/backend-go/scene"
	"github.com/voqalize/voqalize/demos/payroll_site/backend-go/spoken"
)

// tools are what the model may call. A tool's description and its arguments' tags are
// part of the prompt.
//
// NeedsResultNow are the tools whose result the model has to say something of: a price, a
// free slot, a field of the card that was refused.
//
// Each tool runs as one step of the call ([oneStep]), but for set_language, whose
// configuration has an order of its own.
func (c *call) tools() []voice.Tool {
	return []voice.Tool{
		voice.NeedsResultNow(voice.NewTool("update_lead", `Put what the visitor told you on the lead card: each field fills on
screen in turn, the modules that fit their pains are marked, and the
suggested plan follows. Pass only what is new.`, oneStep(c, c.updateLead))),
		voice.NewTool("mark_modules", `Mark module cards as a fit for them (replaces the marked set).`, oneStep(c, c.markModules)),
		voice.NewTool("open_page", `Open another page of the site.`, oneStep(c, c.openPage)),
		voice.NeedsResultNow(voice.NewTool("price_plan", `Work out their plan and price: sets the pricing calculator on screen
control by control (opening the pricing page if needed) and gives you
every line of the maths.`, oneStep(c, c.pricePlan))),
		voice.NeedsResultNow(voice.NewTool("demo_slots", `The free 30-minute demo slots, in IST. With a day, shows that day on
the calendar (opening the booking page if needed) and lists its slots.`, oneStep(c, c.demoSlots))),
		voice.NeedsResultNow(voice.NewTool("hold_slot", `Pick one free slot on the calendar and fill the booking form, before
they confirm. Then ask them to confirm in plain words; their yes books it.`, oneStep(c, c.holdSlot))),
		voice.NewTool("confirm_booking", `Confirm the held demo. Only after the visitor just said yes to it.`, oneStep(c, c.confirmBooking)),
		voice.NewTool("set_language", `Speak and listen in another language for the rest of the call.`, c.setLanguage),
		voice.NeedsResultNow(voice.NewTool("read_screen", `Read part of their screen as the page last reported it.`, oneStep(c, c.readScreen))),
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

// landed records the lines that say a move landed, for a turn in which the model says
// nothing. Call it in a step.
func (c *call) landed(ctx context.Context, move string) {
	kit.Landed(ctx, landedLines[move][c.lang]...)
}

// Tool is how a team runs payroll today: an id of lead.current_tools in content/site.json.
type Tool string

const (
	Spreadsheets  Tool = "spreadsheets"
	CAAccountant  Tool = "ca_accountant"
	OtherSoftware Tool = "other_software"
	InHouse       Tool = "in_house"
)

// JSONSchemaEnum lists them, for the model.
func (Tool) JSONSchemaEnum() []any {
	return []any{Spreadsheets, CAAccountant, OtherSoftware, InHouse}
}

// LeadUpdate is what update_lead takes.
type LeadUpdate struct {
	Company        *string   `json:"company" default:"null" jsonschema:"Their company's name."`
	Name           *string   `json:"name" default:"null" jsonschema:"Their name."`
	Headcount      *int      `json:"headcount" default:"null" jsonschema:"How many employees they pay."`
	States         *[]string `json:"states" default:"null" jsonschema:"Every Indian state they have employees in, by name."`
	CurrentTool    *Tool     `json:"current_tool" default:"null" jsonschema:"How they run payroll today."`
	Pains          *[]string `json:"pains" default:"null" jsonschema:"Every pain they have mentioned so far, by id: payroll_errors, tax_proofs, statutory, leave, reimbursements, payslip_queries, multi_entity, integrations."`
	Email          *string   `json:"email" default:"null" jsonschema:"Their work email, as they spelled it."`
	EmailConfirmed bool      `json:"email_confirmed" default:"false" jsonschema:"True only after you read the email back and they said yes."`
}

// JSONSchemaDescription is what the model reads of the type.
func (LeadUpdate) JSONSchemaDescription() string {
	return "What the visitor just told you. Only what is new; the rest stays on the card."
}

// change is a field of the lead card to fill: name is value for one value, and items for
// a list.
type change struct {
	field scene.LeadFillField
	name  string
	value stage.ArgValue
}

func (c *call) updateLead(ctx context.Context, _ *voqalize.Session, r LeadUpdate) (string, error) {
	lead := &c.lead
	var changes []change
	var notes []string
	one := func(field scene.LeadFillField, value string) {
		changes = append(changes, change{field, "value", value})
	}
	all := func(field scene.LeadFillField, items []string) {
		changes = append(changes, change{field, "items", items})
	}

	if setText(&lead.company, r.Company) {
		one(scene.LeadFillFieldCompany, *lead.company)
	}
	if setText(&lead.name, r.Name) {
		one(scene.LeadFillFieldName, *lead.name)
	}
	if r.Headcount != nil {
		wrong := c.droppedScale(*r.Headcount)
		switch {
		case wrong != "":
			notes = append(notes, strings.Replace(wrong, "Not done:", "Headcount not added:", 1))
		case *r.Headcount <= 0:
			notes = append(notes, "A headcount must be a positive number.")
		case *r.Headcount != lead.headcount:
			lead.headcount = *r.Headcount
			one(scene.LeadFillFieldHeadcount, strconv.Itoa(lead.headcount))
		}
	}
	if said := orEmpty(r.States); len(said) > 0 {
		states := knownStates(said)
		if len(states) < len(said) {
			notes = append(notes, "States the card knows: "+strings.Join(site.Lead.States, ", ")+".")
		}
		if merged := union(lead.states, states); !slices.Equal(merged, lead.states) {
			lead.states = merged
			all(scene.LeadFillFieldStates, merged)
		}
	}
	if said := string(orEmpty(r.CurrentTool)); said != "" && said != lead.currentTool {
		lead.currentTool = said
		one(scene.LeadFillFieldCurrentTool, said)
	}
	painsChanged := false
	if said := orEmpty(r.Pains); len(said) > 0 {
		pains, unknown := knownPains(said)
		for _, p := range unknown {
			notes = append(notes, fmt.Sprintf("Unknown pain %s; pains are %s.", kit.PyRepr(p), strings.Join(painIDs, ", ")))
		}
		if merged := union(lead.pains, pains); !slices.Equal(merged, lead.pains) {
			lead.pains = merged
			painsChanged = true
			all(scene.LeadFillFieldPains, merged)
		}
	}
	if said := orEmpty(r.Email); said != "" {
		email := kit.Lower(kit.Strip(said))
		email = strings.ReplaceAll(strings.ReplaceAll(email, " at ", "@"), " dot ", ".")
		switch {
		case !isEmail(email):
			notes = append(notes, kit.PyRepr(said)+" is not an email address; ask them to spell it.")
		case !r.EmailConfirmed:
			notes = append(notes, "Email not added: read "+email+" back to them and add it once they say yes.")
		default:
			lead.hasEmail = true
			one(scene.LeadFillFieldEmail, email)
		}
	}
	modules := modulesFor(lead.pains)
	var suggested string
	var why []string
	if lead.headcount != 0 {
		suggested, why = choosePlan(lead.headcount, modules, false)
		if suggested != "" && suggested != lead.plan {
			lead.plan = suggested
			one(scene.LeadFillFieldRecommendedPlan, suggested)
		}
	}

	for _, ch := range changes {
		if _, err := c.send(scene.LeadFill, arg("field", string(ch.field)), arg(ch.name, ch.value)); err != nil {
			return "", err
		}
	}
	if painsChanged && len(modules) > 0 {
		if _, err := c.send(scene.Highlight, arg("ids", modules)); err != nil {
			return "", err
		}
	}
	if len(changes) > 0 {
		c.landed(ctx, "lead")
	}
	return strings.Join(append(leadSummary(*lead, modules, suggested, why), notes...), " "), nil
}

// setText puts what the model wrote in a text of the lead card, and says whether that
// changed it.
//
// Known bug, kept as in Python: once the page has reported the text as empty (nil), a blank
// one is a change, and the page is sent a move that fills in nothing.
func setText(text **string, said *string) (changed bool) {
	if orEmpty(said) == "" {
		return false
	}
	now := kit.Strip(*said)
	if *text != nil && **text == now {
		return false
	}
	*text = &now
	return true
}

// leadSummary is the card as update_lead returns it to the model, a sentence each.
func leadSummary(l lead, modules []string, suggested string, why []string) []string {
	card := l.String()
	if card == "" {
		card = "empty"
	}
	out := []string{"Lead card: " + card + "."}
	if len(modules) > 0 {
		named := ids(modules, func(m string) string { return moduleOf(m).Name + " (" + m + ")" })
		out = append(out, "Modules that fit, marked on screen: "+strings.Join(named, ", ")+".")
	}
	if suggested != "" {
		because := ""
		if len(why) > 0 {
			because = " because " + strings.Join(why, "; ")
		}
		out = append(out, "Suggested plan: "+planOf(suggested).Name+because+".")
	} else if l.headcount > 1000 {
		out = append(out, "Above 1,000 employees: a custom price; offer a demo.")
	}
	if empty := l.empty(); len(empty) > 0 {
		out = append(out, "Still empty: "+strings.Join(empty, ", ")+".")
	}
	return out
}

// droppedScale is what the model must do first when a headcount lost its scale on the way
// ("one and a half thousand" passed as 15), or "".
func (c *call) droppedScale(headcount int) string {
	newestFirst := slices.Clone(c.heard)
	slices.Reverse(newestFirst)
	return spoken.DroppedScale(headcount, newestFirst)
}

func knownStates(said []string) (states []string) {
	for _, s := range said {
		if state, ok := stage.MatchLabel(s, site.Lead.States); ok {
			states = append(states, state)
		}
	}
	return states
}

// knownPains are the ids of the pains said by id or by label.
func knownPains(said []string) (pains, unknown []string) {
	labels := ids(site.Lead.Pains, func(p pain) string { return p.Label })
	for _, s := range said {
		if id := kit.Lower(kit.Strip(s)); slices.Contains(painIDs, id) {
			pains = append(pains, id)
		} else if label, ok := stage.MatchLabel(s, labels); ok {
			pains = append(pains, painIDs[slices.Index(labels, label)])
		} else {
			unknown = append(unknown, s)
		}
	}
	return pains, unknown
}

// modulesFor are the modules that fit the pains.
func modulesFor(pains []string) (modules []string) {
	for _, id := range pains {
		if i := slices.Index(painIDs, id); i >= 0 {
			modules = union(modules, site.Lead.Pains[i].Modules)
		}
	}
	return modules
}

// union is a new list of a and then b, each item once.
func union(a, b []string) []string {
	var out []string
	for _, item := range slices.Concat(a, b) {
		if !slices.Contains(out, item) {
			out = append(out, item)
		}
	}
	return out
}

// orEmpty is what an optional argument holds, and the zero value when it was left out.
func orEmpty[T any](p *T) (v T) {
	if p != nil {
		v = *p
	}
	return v
}

// ModulesRequest is what mark_modules takes.
type ModulesRequest struct {
	IDs []string `json:"ids" jsonschema:"Module ids to mark as a fit, in order."`
}

func (c *call) markModules(ctx context.Context, _ *voqalize.Session, r ModulesRequest) (string, error) {
	var modules []string
	for _, id := range r.IDs {
		if id := kit.Lower(kit.Strip(id)); isModule(id) {
			modules = append(modules, id)
		}
	}
	if modules == nil {
		return "No such modules. Modules: " + strings.Join(moduleIDs, ", ") + ".", nil
	}
	if _, err := c.send(scene.Highlight, arg("ids", modules)); err != nil {
		return "", err
	}
	c.landed(ctx, "modules")
	return "marked " + strings.Join(modules, ", "), nil
}

// PageRequest is what open_page takes.
type PageRequest struct {
	Page string `json:"page" jsonschema:"/, /modules, /modules/<module id>, /tax, /customers, /pricing or /book-demo."`
}

func (c *call) openPage(ctx context.Context, _ *voqalize.Session, r PageRequest) (string, error) {
	page := r.Page
	if !strings.HasPrefix(page, "/") {
		page = "/" + page
	}
	page = canonical(page)
	if _, ok := pages.Get(page); !ok && !isModulePage(page) {
		paths := ids(pages, func(p struct{ Key, Value any }) string { return kit.PyStr(p.Key) })
		return "Not a page here. Pages: " + strings.Join(paths, ", ") + ", /modules/<module id>.", nil
	}
	if _, err := c.send(scene.Go, arg("path", page)); err != nil {
		return "", err
	}
	c.landed(ctx, "open")
	return "opening " + page, nil
}

// PriceRequest is what price_plan takes.
type PriceRequest struct {
	Headcount int      `json:"headcount" jsonschema:"Employees on payroll."`
	Modules   []string `json:"modules" default_factory:"[]" jsonschema:"Extra modules they need: reimbursements, declarations, multi_entity, api."`
	Billing   Billing  `json:"billing" default:"monthly"`
	Filing    bool     `json:"filing" default:"false" jsonschema:"The statutory filing service add-on."`
}

func (c *call) pricePlan(ctx context.Context, _ *voqalize.Session, r PriceRequest) (string, error) {
	if r.Headcount <= 0 {
		return "Ask for their headcount first.", nil
	}
	if wrong := c.droppedScale(r.Headcount); wrong != "" {
		return wrong, nil
	}
	q := newQuote(r.Headcount, r.Modules, r.Billing, r.Filing)
	extra := []string{} // the page ticks these; every plan has the others
	for _, m := range q.modules {
		if moduleOf(m).MinPlan != planIDs[0] {
			extra = append(extra, m)
		}
	}
	_, err := c.send(scene.Set, arg("headcount", r.Headcount), arg("modules", extra), arg("billing", string(r.Billing)), arg("filing", r.Filing))
	if err != nil {
		return "", err
	}
	c.landed(ctx, "pricing")
	c.price = &calculator{
		headcount: &r.Headcount,
		modules:   extra,
		billing:   new(string(r.Billing)),
		filing:    r.Filing,
		plan:      &q.plan,
		monthly:   &q.monthly,
	}
	out := q.String()
	if unknown := slices.DeleteFunc(slices.Clone(r.Modules), isModule); len(unknown) > 0 {
		out += " Unknown modules ignored: " + strings.Join(unknown, ", ") + "."
	}
	return out, nil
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

func (c *call) setLanguage(ctx context.Context, s *voqalize.Session, r LanguageRequest) (string, error) {
	lang := persona.tag(string(r.Language))
	if err := c.speak(ctx, s, lang, soon(s)); err != nil {
		return "", err
	}
	return "the call is now in " + persona.languageName(lang), nil
}

// ReadRequest is what read_screen takes. The scene's own type of this name has everything
// but the description Python's has.
type ReadRequest struct{ scene.ReadRequest }

// JSONSchemaDescription is what the model reads of the type.
func (ReadRequest) JSONSchemaDescription() string {
	return "What the read tool takes: the slice to read, from the brain's mirror."
}

func (c *call) readScreen(_ context.Context, _ *voqalize.Session, r ReadRequest) (string, error) {
	return c.stage.Mirror().Read(string(r.Slice)), nil
}

// resolve lets a {module: …} cue through when it names a module, by id or by name, and
// every other cue as it is.
func resolve(move stage.Move, args []string) ([]string, bool) {
	if move.ID != scene.ModulesShow.ID || len(args) == 0 {
		return args, true
	}
	if id := strings.ReplaceAll(kit.Lower(kit.Strip(args[0])), " ", "_"); isModule(id) {
		return []string{id}, true
	}
	names := ids(product.Modules, func(m module) string { return m.Name })
	name, ok := stage.MatchLabel(args[0], names)
	if !ok {
		return nil, false
	}
	return []string{moduleIDs[slices.Index(names, name)]}, true
}
