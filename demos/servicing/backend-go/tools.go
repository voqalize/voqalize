package servicing

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/voice"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// tools are what the model may call. A tool's description and its arguments' tags are
// part of the prompt.
//
// Only get_advisor_context is NeedsResultNow: an answer about the console has to be said from
// it. Every other tool shows what the model itself wrote, so the line it says with the call
// is its whole reply, and it reads the result with the advisor's next words.
func (b *brain) tools() []voice.Tool {
	return []voice.Tool{
		voice.NewTool("open_board", `Show the advisor's case board (the worklist of all their cases).`, b.openBoard),
		kit.Takes("action", voice.NewTool("open_case", `Open a case by its reference and make it the active case on screen.
Use when the advisor says 'open Cho's case' or 'pull up MS-1057'.`, b.openCase)),
		kit.Takes("action", voice.NewTool("set_tab", `Switch the tab within the open case so the advisor sees the right panel.`, b.setTab)),
		voice.NeedsResultNow(voice.NewTool("get_advisor_context", `Read where the advisor is right now — which case and tab is on screen,
that case in full, the board, and any pending approvals.

Call it before you reference or act on anything on screen, and whenever you
are told the advisor moved it themselves. It is free — it reads this
session's own state, takes no floor, says nothing, and moves nothing — and
what it returns comes straight back to you in the same turn.`, b.getAdvisorContext)),
		kit.Takes("action", voice.NewTool("assign_case", `Route a case to a person or a department (Jira-style assignment). Use
when the advisor says 'assign it to <person>' or 'send it to
<department>'. Assigning to a department moves the card to the 'with
department' stage.`, b.assignCase)),
		kit.Takes("action", voice.NewTool("move_case", `Move a case card to a different stage on the board.`, b.moveCase)),
		kit.Takes("action", voice.NewTool("add_comment", `Leave an authored note on a case — handoff context the next desk
needs. Use when the advisor says 'make a note that…', 'add a comment…',
or when you route a case to another department and want to capture WHY
so the receiving team has the context. If the note accompanies a
routing, pass the department in 'dept' (it tags the note; route
separately with assign_case if the case should actually move). Notes are
not approvals — they are free-text context.`, b.addComment)),
		kit.Takes("action", voice.NewTool("prepare_case", `Run a full WORKUP on a case IN THE BACKGROUND while the advisor stays
on whatever they have open. Kicks off the listed prep jobs (which run
and complete on their own) and, when they finish, reveals everything at
once: your findings (the cross-system assembly + reconciliations), any
blocker you caught, the regulated packet you filled, and the drafts in
the 'Needs your approval' queue. Use this for a case the advisor asks
you to 'get ready' / 'take' / 'work up' — never pull them off their
current screen for it. This is the heavy lifting: do the legwork they'd
otherwise do by hand. Say your line with this call — that it is under
way, and any blocker you caught — since its result reaches you only on
your next turn.`, b.prepareCase)),
		kit.Takes("action", voice.NewTool("post_workup", `Attach a workup to the case the advisor has OPEN ON SCREEN right now
(no background animation) — the findings you assembled and any blocker
you caught. Use this when you are co-working a case with the advisor
and want to show your reconciliation (e.g. Cho's true net saving after
fees, or an eligibility flag) immediately.`, b.postWorkup)),
		kit.Takes("action", voice.NewTool("lookup_precedent", `Search the case ARCHIVE (closed/past cases, not in the advisor's
current queue) for precedent — how the team handled a similar situation
before. Use when the advisor asks 'have we done this before?' / 'how
did we handle X?'. This is a server-side lookup that reaches beyond
what's on screen. Generate 2-3 believable past cases, and name the most
useful one in the line you say with this call.`, b.lookupPrecedent)),
		kit.Takes("action", voice.NewTool("update_packet_field", `Change one field of a case's packet (form) — e.g. when the advisor
says 'set the payoff date to month-end'. Pass the recomputed value
yourself (regenerate any figure that depends on it, like accrued
interest, and update those fields too).`, b.updatePacketField)),
		kit.Takes("action", voice.NewTool("resolve_blocker", `Mark a case's blocker as cleared — e.g. once you confirm Legal has
subordinated the lien. This unlocks any draft or packet section the
blocker was gating so the advisor can approve and submit. Only call
this when the blocking issue is genuinely resolved.`, b.resolveBlocker)),
		kit.Takes("action", voice.NewTool("submit_packet", `Submit a case's regulated packet to the handling department (a
server-side action with consequences). Maker-checker: this only goes
through AFTER the advisor has approved the drafts and any blocker is
cleared — if something is still pending or blocked, the submission is
refused. Confirm the advisor wants to submit before calling.`, b.submitPacket)),
		kit.Takes("action", voice.NewTool("draft_approval", `Drop a single draft into a case's 'Needs your approval' queue
immediately — for a case you are co-working on screen with the advisor
(e.g. a rate offer for Cho). The advisor approves or declines it. You
never execute it yourself.`, b.draftApproval)),
		kit.Takes("action", voice.NewTool("highlight", `Scroll to and briefly highlight one section of the open case so the
advisor's eye follows you.`, b.highlight)),
	}
}

// getAdvisorContext gives the model the console as it is now, and from then on lets it act
// on it.
func (b *brain) getAdvisorContext(ctx context.Context, _ *voqalize.Session, _ struct{}) (string, error) {
	b.mu.Lock()
	version, prose := b.screen.Version(), b.console.prose()
	b.mu.Unlock()
	slog.InfoContext(ctx, "servicing: read the console", "version", version)
	return prose, b.gets(ctx, version)
}

// gets counts a version of the console as read, unless it has moved since. It is the last thing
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

// move is one thing the desk does to the console.
type move struct {
	action voqalize.Action
	// result is what the model reads of it.
	result string
	// says are lines for a turn in which the model said nothing. Each says that the thing is
	// done, because by then it is.
	says []string
	// aimed is for a move at something the model has read. It is refused while the advisor
	// has moved the console since.
	aimed bool
	// missing is what the model left out, "" for nothing. The move is refused with it, but a
	// console that moved is the first thing the model is told, as in Python.
	missing string
}

// show makes a move, on the console and in the brain's picture of it, in one step. It returns
// what the model reads: the move's result, or why it was refused.
func (b *brain) show(ctx context.Context, s *voqalize.Session, m move) (string, error) {
	refused, err := b.make(s, m)
	if refused != "" || err != nil {
		return refused, err
	}
	kit.Landed(ctx, m.says...)
	return m.result, nil
}

// make is the part of show under the lock.
func (b *brain) make(s *voqalize.Session, m move) (refused string, err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if m.aimed {
		if stale := b.screen.Stale(); stale != "" {
			return stale, nil
		}
	}
	if m.missing != "" {
		return m.missing, nil
	}
	if err := b.console.deskDid(m.action); err != nil {
		// Not as an error: the SDK would log it with all the call's arguments.
		return "error: " + err.Error(), nil
	}
	return "", s.Dispatch(m.action)
}

func (b *brain) openBoard(ctx context.Context, s *voqalize.Session, _ struct{}) (string, error) {
	return b.show(ctx, s, move{action: OpenBoard{}, result: "board open", says: []string{"Here's the board.", "Back on the board."}})
}

// openCase opens a case that is not on the board too, as Python's does.
func (b *brain) openCase(ctx context.Context, s *voqalize.Session, open OpenCase) (string, error) {
	open.Ref = caseRef(open.Ref)
	return b.show(ctx, s, move{action: open, result: "opened " + open.Ref, says: []string{"The case is open.", "Here's the case."}})
}

func (b *brain) setTab(ctx context.Context, s *voqalize.Session, set SetTab) (string, error) {
	return b.show(ctx, s, move{action: set, result: "showing " + string(set.Tab), says: []string{"It's on screen.", "Here it is."}})
}

func (b *brain) assignCase(ctx context.Context, s *voqalize.Session, assign AssignCase) (string, error) {
	assign.Ref = caseRef(assign.Ref)
	to := assign.Assignee
	if assign.AssigneeKind == ToDepartment {
		to = department(to)
	}
	return b.show(ctx, s, move{action: assign, result: "assigned " + assign.Ref + " to " + to, says: []string{"It's routed.", "Assigned."}})
}

func (b *brain) moveCase(ctx context.Context, s *voqalize.Session, to MoveCase) (string, error) {
	to.Ref = caseRef(to.Ref)
	return b.show(ctx, s, move{
		action: to, aimed: true,
		result: "moved " + to.Ref + " to " + string(to.Stage),
		says:   []string{"The card's moved.", "Moved."},
	})
}

func (b *brain) addComment(ctx context.Context, s *voqalize.Session, note AddComment) (string, error) {
	note.Ref = caseRef(note.Ref)
	note.Dept = kit.Lower(kit.Strip(note.Dept))
	m := move{action: note, result: "noted on " + note.Ref, says: []string{"Noted on the case.", "The note's in."}}
	if note.Dept != "" {
		m.result += " (" + department(note.Dept) + ")"
	}
	if note.Ref == "" || kit.Strip(note.Text) == "" {
		m.missing = "need a case ref and note text"
	}
	return b.show(ctx, s, m)
}

func (b *brain) prepareCase(ctx context.Context, s *voqalize.Session, prepare PrepareCase) (string, error) {
	prepare.Ref = caseRef(prepare.Ref)
	for i := range prepare.Jobs {
		number(&prepare.Jobs[i].ID, "j", i)
	}
	numberFindings(prepare.Findings)
	for i := range prepare.Approvals {
		number(&prepare.Approvals[i].ID, "a", i)
	}
	m := move{
		action: prepare,
		// The model reads this on its next turn. So it says what was begun, and does not ask
		// for a line about it: the prompt has Emily say that with the call.
		result: "preparing " + prepare.Ref + " in the background" + blockerNote(prepare.Blocker) +
			"; the workup shows on the case when the prep finishes",
		says: []string{"Prep is under way in the background.", "I've started the prep."},
	}
	if prepare.Ref == "" || len(prepare.Jobs) == 0 {
		m.missing = "need a case ref and at least one job"
	}
	return b.show(ctx, s, m)
}

func (b *brain) postWorkup(ctx context.Context, s *voqalize.Session, workup PostWorkup) (string, error) {
	workup.Ref = caseRef(workup.Ref)
	numberFindings(workup.Findings)
	m := move{
		action: workup,
		result: "workup posted on " + workup.Ref + blockerNote(workup.Blocker),
		says:   []string{"The workup is on screen.", "The findings are up."},
	}
	if workup.Ref == "" || len(workup.Findings) == 0 {
		m.missing = "need a case ref and at least one finding"
	}
	return b.show(ctx, s, m)
}

func (b *brain) lookupPrecedent(ctx context.Context, s *voqalize.Session, lookup LookupPrecedent) (string, error) {
	for i := range lookup.Results {
		number(&lookup.Results[i].ID, "p", i)
	}
	return b.show(ctx, s, move{
		action: lookup,
		result: fmt.Sprintf("searched the archive — %d precedent(s) found", len(lookup.Results)),
		says:   []string{"Past cases are on screen.", "Here's how we've handled it before."},
	})
}

func (b *brain) updatePacketField(ctx context.Context, s *voqalize.Session, update UpdatePacketField) (string, error) {
	update.Ref = caseRef(update.Ref)
	m := move{
		action: update, aimed: true,
		result: "set " + update.Field + " to " + kit.PyRepr(update.Value) + " on " + update.Ref,
		says:   []string{"The packet's updated.", "Updated."},
	}
	if update.Ref == "" || kit.Strip(update.Section) == "" || kit.Strip(update.Field) == "" {
		m.missing = "need ref, section and field"
	}
	return b.show(ctx, s, m)
}

func (b *brain) resolveBlocker(ctx context.Context, s *voqalize.Session, resolve ResolveBlocker) (string, error) {
	resolve.Ref = caseRef(resolve.Ref)
	return b.show(ctx, s, move{
		action: resolve, aimed: true, missing: needRef(resolve.Ref),
		result: "blocker cleared on " + resolve.Ref,
		says:   []string{"The blocker's cleared."},
	})
}

// submitPacket has a line that says more than is known, as Python's has: the console may yet
// refuse the packet.
func (b *brain) submitPacket(ctx context.Context, s *voqalize.Session, submit SubmitPacket) (string, error) {
	submit.Ref = caseRef(submit.Ref)
	return b.show(ctx, s, move{
		action: submit, aimed: true, missing: needRef(submit.Ref),
		result: "submit requested for " + submit.Ref + " — the console will only submit if " +
			"the advisor has approved the drafts and no blocker is open",
		says: []string{"The packet is submitted."},
	})
}

func (b *brain) draftApproval(ctx context.Context, s *voqalize.Session, draft DraftApproval) (string, error) {
	draft.Ref = caseRef(draft.Ref)
	number(&draft.Approval.ID, "a", 0)
	return b.show(ctx, s, move{
		action: draft, aimed: true, missing: needRef(draft.Ref),
		result: "drafted '" + draft.Approval.Title + "' for approval on " + draft.Ref,
		says:   []string{"Drafted — it's waiting for your approval."},
	})
}

func (b *brain) highlight(ctx context.Context, s *voqalize.Session, at Highlight) (string, error) {
	return b.show(ctx, s, move{action: at, result: "highlighted " + string(at.Section), says: []string{"Right there.", "There."}})
}

func needRef(ref string) (missing string) {
	if ref == "" {
		return "need a case ref"
	}
	return ""
}

// blockerNote is what a result says of the blocker that the model found.
func blockerNote(blocker *BlockerSpec) string {
	if blocker == nil {
		return ""
	}
	return "; blocker: " + blocker.Title
}

// number gives the i-th row an id when the model gave it none.
func number(id *string, prefix string, i int) {
	if kit.Strip(*id) == "" {
		*id = fmt.Sprint(prefix, i+1)
	}
}

func numberFindings(findings []FindingSpec) {
	for i := range findings {
		number(&findings[i].ID, "f", i)
	}
}
