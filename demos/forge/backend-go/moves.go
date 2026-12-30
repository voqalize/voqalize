package forge

import (
	"cmp"
	"strings"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// move is an action that changes the studio, and what goes with sending it. That every
// action has all of it is the compiler's to check.
type move interface {
	ActionName() string
	// change makes the picture what the action makes the studio, by the studio's own rules:
	// where the two differ, every later edit names a block that is not there. An edit of
	// something the studio does not have changes nothing. After an error nothing is sent.
	change(*studio) error
	// landed is what Ada may say when the model sent the action and said nothing.
	landed() []string
}

// maker is a move that makes something new. named gives it an id of Ada's own if the model
// gave none.
type maker interface {
	named(*studio) move
}

// apply makes a move in the picture, and returns it as it is to be sent.
//
// Python looks up the open workflow's blocks before each move, whatever it is. So when that
// workflow has no such field every move fails, the way back to the list too.
func (st *studio) apply(m move) (move, error) {
	if made, ok := m.(maker); ok {
		m = made.named(st)
	}
	if st.open != nil {
		if _, ok := st.open.Get("the blocks"); !ok {
			return nil, errOddField
		}
	}
	return m, m.change(st)
}

func (OpenList) change(st *studio) error {
	st.leave()
	return nil
}

func (a OpenWorkflow) change(st *studio) error {
	st.enter(a.ID)
	return nil
}

func (a CreateWorkflow) named(st *studio) move {
	if a.ID == "" {
		a.ID = st.mint("wf-")
	}
	return a
}

// change adds the workflow that the studio will build, with the start and the end it gives
// every new one: Ada's next edit routes through them.
func (a CreateWorkflow) change(st *studio) error {
	trigger := cmp.Or(a.Trigger, "A request is raised")
	fields := make([]any, len(a.Context))
	for i, field := range a.Context {
		fields[i] = field.row()
	}
	made := &kit.Dict{
		{"id", a.ID},
		{"name", cmp.Or(a.Name, "Untitled workflow")},
		{"category", string(a.Category)},
		{"status", "draft"},
		{"version", 1},
		{"trigger", trigger},
		{"the request context", fields},
		{"the blocks", []any{
			&kit.Dict{{"id", a.ID + "_start"}, {"kind", "start"}, {"label", trigger}, {"next", a.ID + "_done"}},
			&kit.Dict{{"id", a.ID + "_done"}, {"kind", "end"}, {"label", "Done"}, {"outcome", "Complete"}},
		}},
		{"the tests", []any{}},
		{"the open gaps", []any{}},
	}
	st.workflows = append([]*kit.Dict{made}, st.workflows...)
	st.enter(a.ID)
	return nil
}

func (a AddState) named(st *studio) move {
	if a.ID == "" {
		a.ID = st.mint("s_")
	}
	return a
}

// change adds the step after another one, whose next step becomes the new one's unless the
// model gave it one.
func (a AddState) change(st *studio) error {
	if st.open == nil {
		return nil
	}
	next := any(a.Next)
	if a.After != "" {
		before, err := st.block(a.After)
		if err != nil {
			return err
		}
		if before != nil {
			if a.Next == "" {
				next = orElse(before, "next", "")
			}
			before.Set("next", a.ID)
		}
	}
	collects := make([]any, len(a.Fields))
	for i, field := range a.Fields {
		collects[i] = field.row()
	}
	err := add(st.open, "the blocks", &kit.Dict{
		{"id", a.ID},
		{"kind", string(a.Kind)},
		{"label", cmp.Or(a.Label, "Step")},
		{"subtitle", a.Subtitle},
		{"next", next},
		{"rejects to", a.RejectTo},
		{"approver", a.Approver},
		{"connector", connector(a.ConnectorID, a.ActionID)},
		{"collects", collects},
		{"code", a.Code},
		{"sla hours", a.SLAHours},
		{"outcome", a.Outcome},
	})
	if err != nil {
		return err
	}
	st.selected = &a.ID
	if a.Kind == CodeStep && a.Code != "" {
		st.code = &a.ID
	}
	st.edited()
	return nil
}

func (a InsertGateway) named(st *studio) move {
	if a.ID == "" {
		a.ID = st.mint("g_")
	}
	return a
}

// change puts the gateway after a block. What came next there is now the default path.
func (a InsertGateway) change(st *studio) error {
	before, err := st.block(a.After)
	if before == nil {
		return err
	}
	branches := make([]any, len(a.Branches))
	for i, b := range a.Branches {
		branches[i] = b.row()
	}
	otherwise := any(a.Otherwise)
	if a.Otherwise == "" {
		otherwise = orElse(before, "next", "")
	}
	err = add(st.open, "the blocks", &kit.Dict{
		{"id", a.ID},
		{"kind", "gateway"},
		{"label", cmp.Or(a.Label, "Branch")},
		{"subtitle", a.Subtitle},
		{"branches", branches},
		{"otherwise", otherwise},
	})
	if err != nil {
		return err
	}
	before.Set("next", a.ID)
	st.selected = &a.ID
	st.edited()
	return nil
}

func (a AddBranch) change(st *studio) error {
	gate, err := st.block(a.Gateway)
	if gate == nil || orElse(gate, "kind", nil) != "gateway" {
		return err
	}
	if err := addToNew(gate, "branches", BranchSpec{Label: a.Label, Guard: a.Guard, To: a.To}.row()); err != nil {
		return err
	}
	st.selected = &a.Gateway
	st.edited()
	return nil
}

func (a SetRoute) change(st *studio) error {
	block, err := st.block(a.State)
	if block == nil {
		return err
	}
	fill(block, kit.Dict{{"next", a.Next}, {"rejects to", a.RejectTo}, {"otherwise", a.Otherwise}})
	st.edited()
	return nil
}

func (a UpdateState) change(st *studio) error {
	block, err := st.block(a.ID)
	if block == nil {
		return err
	}
	fill(block, kit.Dict{
		{"label", a.Label},
		{"subtitle", a.Subtitle},
		{"approver", a.Approver},
		{"outcome", a.Outcome},
		{"sla hours", a.SLAHours},
	})
	if a.ConnectorID != "" || a.ActionID != "" {
		now, _, _ := strings.Cut(kit.PyStr(orElse(block, "connector", "")), " ")
		// An action alone keeps the connector, but a connector alone drops the action, as
		// in Python: Ada then reads a step that does nothing.
		block.Set("connector", connector(cmp.Or(a.ConnectorID, now), a.ActionID))
	}
	st.selected = &a.ID
	st.edited()
	return nil
}

// change takes the block out, and leads what led to it on to what came after it. A branch to
// it goes with it.
func (a RemoveState) change(st *studio) error {
	gone, err := st.block(a.ID)
	if err != nil || st.open == nil {
		return err
	}
	heir := ""
	if gone != nil {
		heir = kit.PyStr(orElse(gone, "next", "")) // a null reads "None", as in Python
	}
	blocks, err := rows(orElse(st.open, "the blocks", nil))
	left := []any{}
	for _, block := range blocks {
		for _, exit := range []string{"next", "rejects to", "otherwise"} {
			if orElse(block, exit, nil) == a.ID {
				block.Set(exit, heir)
			}
		}
		if branches, ok := orElse(block, "branches", nil).([]any); ok {
			kept := []any{}
			for _, branch := range branches {
				if b, ok := branch.(*kit.Dict); !ok || orElse(b, "to", nil) != a.ID {
					kept = append(kept, branch)
				}
			}
			block.Set("branches", kept)
		}
		if orElse(block, "id", nil) != a.ID {
			left = append(left, block)
		}
	}
	if err != nil {
		return err
	}
	st.open.Set("the blocks", left)
	st.selected = nil
	st.edited()
	return nil
}

func (a AddContextField) change(st *studio) error {
	if st.open == nil {
		return nil
	}
	if err := add(st.open, "the request context", ContextFieldSpec(a).row()); err != nil {
		return err
	}
	st.edited()
	return nil
}

func (a AddField) change(st *studio) error {
	block, err := st.block(a.State)
	if block == nil {
		return err
	}
	if err := addToNew(block, "collects", a.Field.row()); err != nil {
		return err
	}
	st.selected = &a.State
	st.edited()
	return nil
}

// change makes any block but a gateway a code block, since that is what runs code.
func (a SetCode) change(st *studio) error {
	block, err := st.block(a.State)
	if block == nil {
		return err
	}
	block.Set("code", a.Code)
	if kind := orElse(block, "kind", nil); kind != "code" && kind != "gateway" {
		block.Set("kind", "code")
	}
	st.selected, st.code, st.panel = &a.State, &a.State, CodePanel
	st.edited()
	return nil
}

func (a AddTest) change(st *studio) error {
	if st.open == nil {
		return nil
	}
	err := add(st.open, "the tests", &kit.Dict{
		{"name", cmp.Or(a.Name, "Test")},
		{"given", a.GivenState},
		{"event", a.Event},
		{"expect", a.ExpectState},
		{"status", "idle"},
	})
	if err != nil {
		return err
	}
	st.panel = TestsPanel
	st.edited()
	return nil
}

// change says that the tests are running. How they went is the studio's to find out, and
// comes back in TestsFinished: until then the last run's results are not to be read.
func (RunTests) change(st *studio) error {
	if st.open != nil {
		tests, err := rows(orElse(st.open, "the tests", nil))
		for _, test := range tests {
			test.Set("status", "running")
			test.Set("actual", "")
		}
		if err != nil {
			return err
		}
	}
	st.panel, st.testRun = TestsPanel, new("running")
	return nil
}

// change clears the gaps. The new ones come back in CoverageScanned.
func (ReviewCoverage) change(st *studio) error {
	if st.open != nil {
		st.open.Set("the open gaps", []any{})
	}
	st.panel = TestsPanel
	return nil
}

func (a ResolveGap) change(st *studio) error {
	if st.open == nil {
		return nil
	}
	gaps, err := rows(orElse(st.open, "the open gaps", nil))
	if err != nil {
		return err
	}
	left := []any{}
	for _, gap := range gaps {
		state, ok := gap.Get("state")
		if !ok {
			return errOddField
		}
		if state == a.State {
			event, ok := gap.Get("event")
			if !ok {
				return errOddField
			}
			if event == a.Event {
				continue
			}
		}
		left = append(left, gap)
	}
	st.open.Set("the open gaps", left)
	return nil
}

func (a RunScenario) change(st *studio) error {
	st.panel, st.selected = FlowPanel, nil
	st.walk = &kit.Dict{{"persona", a.PersonaLabel}, {"rested at", "still walking"}}
	return nil
}

// change only turns to the panel: the version and the run id are the studio's to give, and
// come back in WorkflowPublished.
func (PublishWorkflow) change(st *studio) error {
	st.panel = RuntimePanel
	return nil
}

func (a SetPanel) change(st *studio) error {
	st.panel = a.Panel
	return nil
}

func (a FocusState) change(st *studio) error {
	st.selected = &a.ID
	return nil
}

func (a ShowCode) change(st *studio) error {
	st.code, st.panel = &a.ID, CodePanel
	return nil
}

func (f ContextFieldSpec) row() *kit.Dict {
	return &kit.Dict{
		{"key", f.Key},
		{"label", cmp.Or(f.Label, f.Key)},
		{"type", string(f.Type)},
		{"one of", f.EnumValues},
		{"derived", f.Derived},
		{"expr", f.Expr},
		{"note", f.Note},
	}
}

func (f FormFieldSpec) row() *kit.Dict {
	return &kit.Dict{{"key", f.Key}, {"label", cmp.Or(f.Label, f.Key)}, {"type", string(f.Type)}, {"one of", f.EnumValues}}
}

func (b BranchSpec) row() *kit.Dict {
	return &kit.Dict{{"label", cmp.Or(b.Label, "Branch")}, {"guard", cmp.Or(b.Guard, "true")}, {"to", b.To}}
}

// connector is how a block names what it calls: the connector and its action.
func connector(id, action string) string {
	if id == "" || action == "" {
		return id + action
	}
	return id + " " + action
}
