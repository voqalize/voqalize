package forge

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/voice"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// tools are what the model may call. A tool's description and its arguments' tags are part of
// the prompt.
//
// Only read_screen is NeedsResultNow: it is the one tool whose answer Ada needs before she
// can say her reply. Every other one does what the model itself wrote, so the line it says
// with the call is its whole reply, and it reads the result with the admin's next words.
func (b *brain) tools() []voice.Tool {
	return []voice.Tool{
		voice.NeedsResultNow(voice.NewTool("read_screen", `What is on the admin's studio screen right now — the open workflow with
its blocks AND THEIR IDS, its tests, and its open gaps.

Call it before you edit anything you did not just put there yourself, and
whenever you are told the admin changed the screen themselves. It reads
this session's own state, says nothing, and moves nothing; you get its
answer straight away, and make your edits in the reply after it.`, b.readScreen)),
		voice.NewTool("open_list", `Return to the list of all Service Request Workflows.`, b.openList),
		kit.Takes("action", voice.NewTool("open_workflow", `Open a workflow by id to edit it.`, b.openWorkflow)),
		kit.Takes("action", voice.NewTool("create_workflow", `Author a NEW workflow from scratch — creates a draft with a trigger
and an end, then build it up.`, b.createWorkflow)),
		kit.Takes("action", voice.NewTool("add_state", `Add a block into the linear spine after `+"`after`"+` (rewires the flow).
For service blocks pass connector_id+action_id; for approval pass
approver; for form pass fields; for code pass code.`, b.addState)),
		kit.Takes("action", voice.NewTool("insert_gateway", `Splice an exclusive branch (gateway) in after `+"`after`"+`. The block that
came next becomes the default path; each branch guards a route to
another block.`, b.insertGateway)),
		kit.Takes("action", voice.NewTool("add_branch", `Append one guarded branch to an existing gateway.`, b.addBranch)),
		kit.Takes("action", voice.NewTool("set_route", `Rewire a block's transitions.`, b.setRoute)),
		kit.Takes("action", voice.NewTool("update_state", `Edit a block's label / connector / approver / SLA / outcome.`, b.updateState)),
		kit.Takes("action", voice.NewTool("remove_state", `Delete a block and heal the flow around it.`, b.removeState)),
		kit.Takes("action", voice.NewTool("add_context_field", `Add a field to the request context. Set derived+expr for a
JS-computed field.`, b.addContextField)),
		kit.Takes("action", voice.NewTool("add_field", `Add one field to a form block.`, b.addField)),
		kit.Takes("action", voice.NewTool("set_code", `Set the JavaScript on a code block (the escape hatch).`, b.setCode)),
		kit.Takes("action", voice.NewTool("add_test", `Add a transition test: in given_state, on event, expect expect_state.
`+"`context`"+` is a JSON object string of field values.`, b.addTest)),
		voice.NewTool("run_tests", `Run all tests for the open workflow (executes the real JS guards).`, b.runTests),
		voice.NewTool("review_coverage", `Scan for unhandled (state, event) pairs and surface them as gap
questions.`, b.reviewCoverage),
		kit.Takes("action", voice.NewTool("resolve_gap", `Mark a coverage gap handled AFTER you've wired a real handler for it
(a route, step, branch, or code block). Identify it by its id, or by
the state+event pair it flagged.`, b.resolveGap)),
		kit.Takes("action", voice.NewTool("run_scenario", `THE FINALE: walk a persona through the live flow from the trigger,
lighting the path. `+"`context`"+` is a JSON object string; `+"`events`"+` are the
ordered events the persona fires.`, b.runScenario)),
		voice.NewTool("publish_workflow", `Publish the open workflow — makes this version live and durable.`, b.publishWorkflow),
		kit.Takes("action", voice.NewTool("set_panel", `Switch the right panel.`, b.setPanel)),
		kit.Takes("action", voice.NewTool("focus_state", `Highlight/select one block on screen.`, b.focusState)),
		kit.Takes("action", voice.NewTool("show_code", `Open the Code panel and reveal the JavaScript behind one block (a
decision's guards or a code step). Show the rigor; don't read it
aloud.`, b.showCode)),
	}
}

// readScreen gives the model the studio as it is now, and from then on lets it edit it. As in
// Python, the studio counts as read also when it holds a workflow that cannot be listed.
func (b *brain) readScreen(ctx context.Context, _ *voqalize.Session, _ struct{}) (string, error) {
	b.mu.Lock()
	version, open := b.screen.Version(), b.studio.open != nil
	prose, err := b.studio.prose()
	b.mu.Unlock()
	slog.InfoContext(ctx, "forge: read screen", "version", version, "open", open)
	if cut := b.gets(ctx, version); cut != nil {
		return "", cut
	}
	if err != nil {
		return failed(ctx, err)
	}
	return prose, nil
}

// gets counts a version of the studio as read, unless it has moved since. It is the last thing
// before the model gets it, and a turn that was cut does not count: the SDK drops its result.
func (b *brain) gets(ctx context.Context, version int) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if b.screen.Version() == version {
		b.screen.Read()
	}
	return nil
}

// failed tells the model that a call did nothing. It is a result and not an error, since the
// SDK logs the arguments of a call that returns an error: here the admin's own words. Python
// raises there, and the model reads the exception.
func failed(ctx context.Context, err error) (string, error) {
	slog.WarnContext(ctx, "forge: a tool call failed")
	return "error: " + err.Error(), nil
}

// show sends an action that names nothing on screen that could have moved. result is what
// the model reads.
func (b *brain) show(ctx context.Context, s *voqalize.Session, m move, result string) (string, error) {
	return b.send(ctx, s, m, result, false)
}

// edit sends an action that names a block by an id the model read off the screen, or that is
// meant for the workflow it saw there. It is refused while the model has not read what has
// changed since: the edit could rewire something else.
//
// With no workflow open, the page is still sent the edit, and the model told that it was
// made, "published" too, as in Python.
func (b *brain) edit(ctx context.Context, s *voqalize.Session, m move, result string) (string, error) {
	return b.send(ctx, s, m, result, true)
}

func (b *brain) send(ctx context.Context, s *voqalize.Session, m move, result string, aimed bool) (string, error) {
	refused, err := b.move(s, m, aimed)
	if err != nil {
		return failed(ctx, err)
	}
	if refused != "" {
		return "not applied: " + refused, nil
	}
	kit.Landed(ctx, m.landed()...)
	return result, nil
}

// move is the part of send under the lock: the picture and the page change in one step.
func (b *brain) move(s *voqalize.Session, m move, aimed bool) (refused string, err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if aimed {
		if stale := b.screen.Stale(); stale != "" {
			return stale, nil
		}
	}
	m, err = b.studio.apply(m)
	if err != nil {
		return "", err
	}
	return "", s.Dispatch(m)
}

func (b *brain) openList(ctx context.Context, s *voqalize.Session, _ struct{}) (string, error) {
	return b.show(ctx, s, OpenList{}, "done")
}

// openWorkflow says that it is open also when the studio has no such workflow, as in Python.
func (b *brain) openWorkflow(ctx context.Context, s *voqalize.Session, a OpenWorkflow) (string, error) {
	return b.show(ctx, s, a, "opened "+a.ID)
}

func (b *brain) createWorkflow(ctx context.Context, s *voqalize.Session, a CreateWorkflow) (string, error) {
	return b.show(ctx, s, a, fmt.Sprintf("created draft '%s'", a.Name))
}

func (b *brain) addState(ctx context.Context, s *voqalize.Session, a AddState) (string, error) {
	return b.edit(ctx, s, a, fmt.Sprintf("added %s '%s'", a.Kind, a.Label))
}

func (b *brain) insertGateway(ctx context.Context, s *voqalize.Session, a InsertGateway) (string, error) {
	return b.edit(ctx, s, a, "branch inserted")
}

func (b *brain) addBranch(ctx context.Context, s *voqalize.Session, a AddBranch) (string, error) {
	return b.edit(ctx, s, a, "done")
}

func (b *brain) setRoute(ctx context.Context, s *voqalize.Session, a SetRoute) (string, error) {
	return b.edit(ctx, s, a, "done")
}

func (b *brain) updateState(ctx context.Context, s *voqalize.Session, a UpdateState) (string, error) {
	return b.edit(ctx, s, a, "done")
}

func (b *brain) removeState(ctx context.Context, s *voqalize.Session, a RemoveState) (string, error) {
	return b.edit(ctx, s, a, "done")
}

func (b *brain) addContextField(ctx context.Context, s *voqalize.Session, a AddContextField) (string, error) {
	return b.edit(ctx, s, a, "done")
}

func (b *brain) addField(ctx context.Context, s *voqalize.Session, a AddField) (string, error) {
	return b.edit(ctx, s, a, "done")
}

func (b *brain) setCode(ctx context.Context, s *voqalize.Session, a SetCode) (string, error) {
	return b.edit(ctx, s, a, "done")
}

func (b *brain) addTest(ctx context.Context, s *voqalize.Session, a AddTest) (string, error) {
	return b.edit(ctx, s, a, "done")
}

func (b *brain) runTests(ctx context.Context, s *voqalize.Session, _ struct{}) (string, error) {
	return b.show(ctx, s, RunTests{}, "tests running on screen")
}

func (b *brain) reviewCoverage(ctx context.Context, s *voqalize.Session, _ struct{}) (string, error) {
	return b.show(ctx, s, ReviewCoverage{}, "coverage scanned — the gaps are on screen")
}

func (b *brain) resolveGap(ctx context.Context, s *voqalize.Session, a ResolveGap) (string, error) {
	return b.edit(ctx, s, a, "gap cleared")
}

func (b *brain) runScenario(ctx context.Context, s *voqalize.Session, a RunScenario) (string, error) {
	return b.edit(ctx, s, a, fmt.Sprintf("walking %s through the flow", cmp.Or(a.PersonaLabel, "the persona")))
}

func (b *brain) publishWorkflow(ctx context.Context, s *voqalize.Session, _ struct{}) (string, error) {
	return b.edit(ctx, s, PublishWorkflow{}, "published — now live and durable")
}

func (b *brain) setPanel(ctx context.Context, s *voqalize.Session, a SetPanel) (string, error) {
	return b.show(ctx, s, a, "done")
}

func (b *brain) focusState(ctx context.Context, s *voqalize.Session, a FocusState) (string, error) {
	return b.edit(ctx, s, a, "done")
}

func (b *brain) showCode(ctx context.Context, s *voqalize.Session, a ShowCode) (string, error) {
	return b.edit(ctx, s, a, "done")
}
