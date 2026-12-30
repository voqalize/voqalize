package servicing

import (
	"errors"
	"fmt"

	"golang.org/x/text/cases"
	"golang.org/x/text/language"

	"github.com/voqalize/voqalize-go"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// departments are the queues a case can be routed to, by the key the model writes.
// frontend/src/data.ts has the same.
var departments = map[string]string{
	"pricing":    "Pricing",
	"closures":   "Closures & Payoffs",
	"legal":      "Legal & Custody",
	"insurance":  "Insurance & Escrow",
	"compliance": "Compliance",
}

// department is the queue with a key, in any case, and the key itself when there is none.
func department(key string) string {
	if name, ok := departments[kit.Lower(key)]; ok {
		return name
	}
	return key
}

// console is the brain's own picture of the advisor's screen. It starts as the board the
// page began the call with, and moves with every action and with what the advisor does by
// hand. The model reads it with get_advisor_context, and it is never put in the
// conversation, where an old one would stay.
//
// It says what was asked of the page and not what the page made of it: the page may still be
// running a case's prep, or refuse a packet, when the picture already has it. Python's is
// the same.
type console struct {
	view, tab, filter string
	// open is the reference of the case on screen, "" with isOpen false for none. It may be
	// one the board does not have.
	open   string
	isOpen bool
	// cases are the page's own rows, whatever it put in them, and changed in place.
	cases []*kit.Dict
	// search is the last precedent search, a kit.Dict, nil before one and once it is closed.
	search any
}

// newConsole is the console at the start of a call. cases is what the page sent as such: what
// is not a row in it is left out.
func newConsole(cases any) console {
	c := console{view: "board", tab: string(Overview), filter: "all"}
	rows, _ := cases.([]any)
	for _, row := range rows {
		if row, ok := row.(*kit.Dict); ok {
			c.cases = append(c.cases, row)
		}
	}
	return c
}

// prose is the console as the model reads it, with the open case whole.
func (c *console) prose() string {
	var open any
	if row := c.find(c.open); c.isOpen && row != nil {
		open = row
	}
	return kit.ScreenProse(kit.Dict{
		{"screen", c.view},
		{"the view they are on", c.view},
		{"the tab", c.tab},
		{"the board filter", c.filter},
		{"the open case", open},
		{"the cases", c.cases},
		{"the last precedent search", c.search},
	}, "advisor")
}

// caseRef is a case's reference as the console writes it. The model writes one the way it
// heard it.
func caseRef(s string) string { return upper(kit.Strip(s)) }

// upper is Python's s.upper(), which strings.ToUpper is not: ß is SS.
func upper(s string) string {
	return cases.Upper(language.Und).String(s) // a Caser is not for two goroutines
}

// find returns the row of a case, and nil when the board has none.
func (c *console) find(ref string) *kit.Dict {
	ref = caseRef(ref)
	for _, row := range c.cases {
		v, ok := row.Get("ref")
		if !ok {
			v = ""
		}
		if upper(kit.PyStr(v)) == ref {
			return row
		}
	}
	return nil
}

func (c *console) toBoard() { c.view, c.open, c.isOpen = "board", "", false }

func (c *console) toCase(ref string) {
	c.view, c.open, c.isOpen, c.tab = "case", ref, true, string(Overview)
}

// errNotRow is for a case that the page sent in a shape nothing can be written in. Python
// raises there too, and shows nothing.
var errNotRow = errors.New("a case of the board is not in the shape the desk writes in")

// add puts v at the end of the list a row has under key, or begins one.
func add(row *kit.Dict, key string, v any) error {
	was, ok := row.Get(key)
	if !ok {
		was = []any{}
	}
	list, ok := was.([]any)
	if !ok {
		return errNotRow
	}
	row.Set(key, append(list, v))
	return nil
}

// withDepartment moves a case to the column of those a department has, unless it is done.
func withDepartment(row *kit.Dict) {
	if stage, _ := row.Get("stage"); stage != string(Done) {
		row.Set("stage", string(WithDept))
	}
}

// part is the packet or the blocker of a case, and nil where there is none.
func (c *console) part(ref, name string) *kit.Dict {
	row := c.find(ref)
	if row == nil {
		return nil
	}
	v, _ := row.Get(name)
	part, _ := v.(*kit.Dict)
	return part
}

// without is a row's titles but for one. What is not a list is gone through as Python goes
// through it, which is a bug of its: a text by its characters, and a dict by
// its keys.
func without(titles any, title string) ([]any, error) {
	left := []any{}
	if !kit.Truthy(titles) {
		return left, nil
	}
	var all []any
	switch t := titles.(type) {
	case []any:
		all = t
	case string:
		for _, char := range t {
			all = append(all, string(char))
		}
	case *kit.Dict:
		for _, item := range *t {
			all = append(all, item.Key)
		}
	default:
		return nil, errNotRow
	}
	for _, t := range all {
		if t != any(title) {
			left = append(left, t)
		}
	}
	return left, nil
}

// ─── What the desk does ──────────────────────────────────────────────────────

// deskDid puts an action in the picture. A case the board does not have changes nothing, and
// the page is told all the same, as in Python. After an error the page is not told.
func (c *console) deskDid(action voqalize.Action) error {
	switch a := action.(type) {
	case OpenBoard:
		c.toBoard()
	case OpenCase:
		c.toCase(a.Ref)
	case SetTab:
		c.tab = string(a.Tab)
	case LookupPrecedent:
		c.search = kit.Dict{{"query", a.Query}, {"results", len(a.Results)}}
	case Highlight: // where the eye is pointed, not what anyone decided
	case AssignCase:
		if row := c.find(a.Ref); row != nil {
			row.Set("assignee", department(a.Assignee))
			if a.AssigneeKind == ToDepartment {
				withDepartment(row)
			}
		}
	case MoveCase:
		if row := c.find(a.Ref); row != nil {
			row.Set("stage", string(a.Stage))
		}
	case AddComment:
		return c.note(a.Ref, agentName, a.Text)
	case PrepareCase:
		if row := c.find(a.Ref); row != nil {
			row.Set("findings", labels(a.Findings))
			row.Set("blocker", openBlocker(a.Blocker))
			if a.Packet != nil {
				row.Set("packet", &kit.Dict{{"title", a.Packet.Title}, {"status", "draft"}})
			}
			row.Set("pending_approvals", titles(a.Approvals))
		}
	case PostWorkup:
		if row := c.find(a.Ref); row != nil {
			row.Set("findings", labels(a.Findings))
			if a.Blocker != nil {
				row.Set("blocker", openBlocker(a.Blocker))
			}
		}
	case DraftApproval:
		if row := c.find(a.Ref); row != nil {
			return add(row, "pending_approvals", a.Approval.Title)
		}
	case UpdatePacketField:
		if packet := c.part(a.Ref, "packet"); packet != nil {
			return add(packet, "fields set", a.Field)
		}
	case ResolveBlocker:
		if blocker := c.part(a.Ref, "blocker"); blocker != nil {
			blocker.Set("status", "resolved")
		}
	case SubmitPacket:
		// Only that it was asked for. The page decides: the advisor has to have approved the
		// drafts.
		if packet := c.part(a.Ref, "packet"); packet != nil {
			packet.Set("status", "submitting")
		}
	default:
		return fmt.Errorf("servicing: the console has no %T", action)
	}
	return nil
}

// note writes a note on a case.
func (c *console) note(ref, author, text string) error {
	if row := c.find(ref); row != nil {
		return add(row, "notes", &kit.Dict{{"author", author}, {"text", text}})
	}
	return nil
}

func labels(findings []FindingSpec) []any {
	all := make([]any, len(findings))
	for i, f := range findings {
		all[i] = f.Label
	}
	return all
}

func titles(drafts []ApprovalSpec) []any {
	all := make([]any, len(drafts))
	for i, d := range drafts {
		all[i] = d.Title
	}
	return all
}

// openBlocker is a blocker as a row has it, and nil for none.
func openBlocker(b *BlockerSpec) any {
	if b == nil {
		return nil
	}
	return &kit.Dict{{"title", b.Title}, {"status", "open"}}
}

// ─── What the advisor does ───────────────────────────────────────────────────

// advisorDid puts what the advisor did by hand in the picture. what completes "The advisor …"
// for the model; it names the act, and what came of it is to be read. advisor is their name,
// for their notes.
func (c *console) advisorDid(event voqalize.AppEvent, advisor string) (what string, err error) {
	switch e := event.(type) {
	case BoardOpened:
		c.toBoard()
		return "went back to the case board", nil
	case CaseOpened:
		ref := caseRef(e.Ref)
		c.toCase(ref)
		return "opened " + ref + " himself", nil
	case TabOpened:
		c.tab = string(e.Tab)
		return "switched to the " + c.tab + " tab", nil
	case BoardFiltered:
		c.view, c.filter = "board", e.Showing // the case they had open stays so
		return "filtered the board to " + e.Showing, nil
	case CaseRouted:
		if row := c.find(e.Ref); row != nil {
			row.Set("assignee", e.To)
			withDepartment(row)
		}
		return "routed " + caseRef(e.Ref) + " to another queue himself", nil
	case NoteAdded:
		if err := c.note(e.Ref, advisor, e.Text); err != nil {
			return "", err
		}
		if row := c.find(e.Ref); row != nil && e.Dept != "" {
			withDepartment(row)
		}
		return "wrote a note on " + caseRef(e.Ref), nil
	case ApprovalDecided:
		if row := c.find(e.Ref); row != nil {
			pending, _ := row.Get("pending_approvals")
			left, err := without(pending, e.Title)
			if err != nil {
				return "", err
			}
			row.Set("pending_approvals", left)
			if err := add(row, "signed off", string(e.Decision)+": "+e.Title); err != nil {
				return "", err
			}
		}
		return string(e.Decision) + " a draft on " + caseRef(e.Ref) + " himself — his call, never yours", nil
	case PacketSubmitted:
		if row := c.find(e.Ref); row != nil {
			if packet := c.part(e.Ref, "packet"); packet != nil {
				packet.Set("status", "submitted")
			}
			row.Set("stage", string(WithDept)) // a done case too
		}
		return "submitted the packet on " + caseRef(e.Ref) + " himself", nil
	case SearchDismissed:
		c.search = nil
		return "closed the precedent search", nil
	}
	return "", fmt.Errorf("servicing: the console has no %T", event)
}
