package forge

import (
	"fmt"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// studio is Ada's own picture of the admin's screen. It starts as the workflows the page
// began the call with, and moves with every action she sends (moves.go) and with what happens
// there without her (events.go). The model reads it with read_screen, and it is never put in
// the conversation, where an old one would stay.
type studio struct {
	// workflows are the rows the page sent, and Ada's own new ones before them.
	workflows []*kit.Dict
	// open is one of workflows, so that an edit is seen in both. It is nil on the list screen.
	open *kit.Dict
	view
	// minted counts the ids Ada has given.
	minted int
}

// view is what the studio shows of the open workflow. A pointer is nil when there is no such
// thing on screen, which the model reads as None.
type view struct {
	panel    Panel
	selected *string // the block selected
	code     *string // the block whose code is open
	testRun  *string
	walk     *kit.Dict // the last persona run
	live     *kit.Dict // what is deployed
}

// blank is the view of a workflow that was just opened.
var blank = view{panel: FlowPanel}

// newStudio is the studio at the start of a call. init is the session's, as kit.ParseJSON
// returns it. What is not a workflow in it is passed over.
func newStudio(init any) studio {
	st := studio{view: blank}
	data, ok := init.(*kit.Dict)
	if !ok {
		return st
	}
	sent, _ := orElse(data, "workflows", nil).([]any)
	for _, item := range sent {
		if workflow, ok := item.(*kit.Dict); ok {
			st.workflows = append(st.workflows, workflow)
		}
	}
	return st
}

// workflow is the first workflow with the id, or nil.
func (st *studio) workflow(id string) *kit.Dict {
	if id == "" {
		return nil
	}
	for _, w := range st.workflows {
		if orElse(w, "id", nil) == id {
			return w
		}
	}
	return nil
}

// enter opens a workflow. The studio ignores an id it does not have, and so does this.
func (st *studio) enter(id string) {
	if w := st.workflow(id); w != nil {
		st.open, st.view = w, blank
	}
}

// leave goes back to the list. The rest of the view stays until a workflow is opened.
func (st *studio) leave() { st.open, st.walk = nil, nil }

// block is the first block of the open workflow with the id. It is nil when there is none,
// or no workflow is open.
func (st *studio) block(id string) (*kit.Dict, error) {
	if st.open == nil {
		return nil, nil
	}
	blocks, err := rows(orElse(st.open, "the blocks", nil))
	for _, block := range blocks {
		if orElse(block, "id", nil) == id {
			return block, nil // what comes after it does not matter
		}
	}
	return nil, err
}

// edited marks the open workflow as changed. A published one is a draft again, as in the
// studio, or Ada would go on calling live what the admin has since changed.
func (st *studio) edited() {
	if orElse(st.open, "status", nil) == "published" {
		st.open.Set("status", "draft")
	}
}

// mint is an id of Ada's own. The studio would give one too, but then only the studio would
// know it, and the next edit names a block by its id. The "a" keeps it apart from those the
// studio counts.
func (st *studio) mint(prefix string) string {
	st.minted++
	return fmt.Sprintf("%sa%d", prefix, st.minted)
}

// prose is the studio as the model reads it. Python raises on a workflow without one of the
// fields that the list shows, and so nothing can be read while the page has one.
func (st *studio) prose() (string, error) {
	list := make([]any, len(st.workflows))
	for i, w := range st.workflows {
		var line kit.Dict
		for _, field := range []string{"id", "name", "category", "status"} {
			value, ok := w.Get(field)
			if !ok {
				return "", errOddField
			}
			line.Set(field, value)
		}
		list[i] = line
	}
	where := kit.Dict{{"screen", "workflow list"}, {"the workflows", list}}
	if st.open != nil {
		where.Set("screen", "editor")
		where = append(where, st.fields()...)
		where.Set("the open workflow", trim(*st.open))
	}
	return kit.ScreenProse(where, "admin"), nil
}

// fields is the view as the model reads it.
func (v view) fields() kit.Dict {
	return kit.Dict{
		{"the panel", v.panel},
		{"the block selected", v.selected},
		{"the code block open", v.code},
		{"the last test run", v.testRun},
		{"the last persona run", v.walk},
		{"what is deployed", v.live},
	}
}
