"""What the forge brain is asked, for ``python.json`` (see demos/bin/pytable.py)."""

from __future__ import annotations

import hashlib
import json
from typing import Any

from pytable import Call, Step, call, idle, message, redial, say, tool
from voqalize_demos._loaded.forge import app_events, brain
from voqalize_demos.testing import Reply, reply

from voqalize.sdk import Action

ACCESS = {
    "id": "access",
    "name": "Software Access",
    "category": "ITSM",
    "status": "published",
    "version": 4,
    "trigger": "Asked in Teams",
    "the request context": [{"key": "app", "label": "App", "derived": False, "note": ""}],
    "the blocks": [
        {"id": "s_start", "kind": "start", "label": "Raised", "next": "s_form"},
        {"id": "s_form", "kind": "form", "label": "Details", "next": "s_mgr", "collects": []},
        {"id": "s_mgr", "kind": "approval", "next": "s_done", "rejects to": "s_no", "sla hours": 0},
        {"id": "s_done", "kind": "service", "connector": "okta provision_app", "next": None},
        {"id": "s_no", "kind": "end", "outcome": "Rejected"},
    ],
    "the tests": [{"name": "Approved", "given": "s_mgr"}, {"name": "Rejected"}, {"given": ""}],
    "the open gaps": [],
    "owner": {"team": "IT", "backup": "", "on_call": {}},
    "score": 0.0,
}
LEAVER = {
    "id": "leaver",
    "name": "",
    "category": None,
    "status": "draft",
    "the request context": [],
    "the blocks": [],
    "the tests": [],
    "the open gaps": [],
}
#: All that a page sends. The log test dials again for every value of every call's init, so
#: only one call has this one.
FULL = {"admin": {"name": " Priya "}, "workflows": [ACCESS, LEAVER]}
SMALL: dict[str, Any] = {
    "id": "access",
    "name": "Access",
    "category": "ITSM",
    "status": "published",
    "the request context": [],
    "the blocks": [
        {"id": "s_form", "kind": "form", "next": "s_mgr"},
        {"id": "s_mgr", "next": "s_done", "rejects to": "s_no"},
        {"id": "s_done", "connector": "okta provision_app", "next": None},
        {"id": "s_no"},
    ],
    "the tests": [{"name": "Approved"}, {"name": "Rejected"}, {"given": ""}],
    "the open gaps": [],
}
INIT = {"workflows": [SMALL, LEAVER]}


def event(name: str, **payload: Any) -> Step:
    return message("ui-event", {"event": name, "payload": payload})


def read() -> Step:
    """The model reads the screen, which holds the turn, and then speaks."""
    step = tool("read_screen")
    return say("read_screen", *step.replies, reply("I see."))


def opened(*steps: Step) -> tuple[Step, ...]:
    return (tool("open_workflow", id="access"), *steps)


def then_read(*steps: Step) -> list[Step]:
    return [step for one in steps for step in (one, read())]


def calls(*steps: Step) -> list[Call]:
    """The steps, each with the screen after it, on a workflow that is as the page sent it.
    Eleven to a call: a request holds the whole call so far, so long ones are slow, and the
    log test dials for every value of every init, so many are slow too."""
    return [
        call(*opened(), *then_read(*steps[i : i + 11]), init=INIT) for i in range(0, len(steps), 11)
    ]


ENUM = {"key": "tier", "type": "enum", "enum_values": ["a", "b"]}
CONTEXT = [
    ENUM,
    {"key": "big", "label": "Big?", "type": "boolean", "derived": True, "expr": "ctx.n"},
]
RESULTS = [
    {"name": "Approved", "passed": True, "rested_at": "s_done"},
    {"name": "Rejected", "passed": False},
    {"name": "", "passed": False, "rested_at": "s_no"},
    {"name": "Approved", "passed": False, "rested_at": "s_mgr"},
    {"name": "Gone", "passed": True},
]
GAPS = [
    {"state": "s_mgr", "event": "timeout", "question": "And if nobody answers?"},
    {"state": "s_mgr", "event": "withdrawn"},
    {"state": "s_form", "event": "timeout"},
]


def edits() -> list[Step]:
    """Every tool that is refused while the screen has moved, once."""
    return [
        tool("add_state", kind="form", label="More"),
        tool("insert_gateway", after="s_form", branches=[{"to": "s_no"}]),
        tool("add_branch", gateway="g_a2", guard="ctx.x", to="s_no"),
        tool("set_route", state="s_mgr", next="s_no"),
        tool("update_state", id="s_mgr", label="Manager"),
        tool("remove_state", id="s_mgr"),
        tool("add_context_field", key="n", type="number"),
        tool("add_field", state="s_form", field={"key": "why"}),
        tool("set_code", state="s_done", code="return ctx;"),
        tool("add_test", name="T", given_state="s_mgr", event="approve", expect_state="s_done"),
        tool("resolve_gap", state="s_mgr", event="timeout"),
        tool("run_scenario", persona_label="Contractor"),
        tool("publish_workflow"),
        tool("focus_state", id="s_form"),
        tool("show_code", id="s_form"),
    ]


def shows() -> list[Step]:
    """Every other tool that moves the screen, once."""
    return [
        tool("run_tests"),
        tool("review_coverage"),
        *(tool("set_panel", panel=p) for p in ("flow", "code", "tests", "runtime")),
        tool("create_workflow", name="New", trigger="A form"),
        tool("open_workflow", id="leaver"),
        tool("open_list"),
    ]


def happenings() -> list[Step]:
    """Everything that the page may say, once and with what it may leave out."""
    return [
        event("workflow_opened", id="access"),
        *(event("panel_opened", panel=p) for p in ("flow", "code", "tests", "runtime")),
        event("block_focused", id="s_mgr"),
        event("block_focused", id=""),
        event("code_opened", id="s_done"),
        event("tests_finished", tests=RESULTS),
        event("tests_finished", tests=[]),
        event("tests_finished"),
        event("coverage_scanned", gaps=GAPS),
        event("coverage_scanned", gaps=GAPS[:1]),
        event("coverage_scanned"),
        event("scenario_finished", persona="Contractor", rested_at="s_no"),
        event("scenario_finished"),
        event("workflow_published", id="access", version=5, run_id="REQ-1"),
        event("workflow_published", id="leaver"),
        event("workflow_published", id="unknown", version="7"),
        event("workflow_opened", id="unknown"),
        event("workflow_opened", id="leaver"),
        event("list_opened"),
    ]


CALLS = [
    # Every edit, and the screen after it; then each kind of argument an edit tells apart.
    call(*opened(read(), *then_read(*edits()[:5]), tool("open_list"), read()), init=FULL),
    *calls(*edits()[5:], *shows()),
    *calls(
        tool("add_state", kind="code", label="", id="s_code", after="s_form", code="return 1;"),
        tool("add_state", kind="code", label="No code", after="s_code"),
        tool(
            "add_state",
            kind="service",
            label="Tell",
            after="s_done",
            subtitle="In Teams",
            connector_id="teams",
            action_id="notify",
            sla_hours="4",
        ),
        tool(
            "add_state",
            kind="approval",
            label="VP",
            after="s_mgr",
            next="s_done",
            reject_to="s_no",
            approver="VP",
            connector_id="docusign",
        ),
        tool("add_state", kind="wait", label="Wait", after="nowhere", action_id="send"),
        tool(
            "add_state",
            kind="end",
            label="Over",
            outcome="Over",
            fields=[ENUM, {"label": "Why", "type": "user"}],
        ),
        tool("insert_gateway", after="nowhere", branches=[]),
        tool("insert_gateway", after="s_form", branches=[], otherwise="s_no"),
        tool("add_branch", gateway="s_form", guard="ctx.c", to="s_no"),
        tool("add_branch", gateway="nowhere", guard="ctx.c", to="s_no"),
        tool(
            "insert_gateway",
            after="s_no",
            id="g",
            label="Which?",
            subtitle="By kind",
            branches=[{"label": "A", "guard": "ctx.a", "to": "s_no"}, {}],
        ),
        tool("add_branch", gateway="g", label="B", guard="", to="s_form"),
        tool("add_branch", gateway="g", guard="ctx.c", to="s_no"),
        tool("remove_state", id="s_form"),
        tool("remove_state", id="nowhere"),
        tool("remove_state", id="s_done"),
        tool("remove_state", id="s_no"),
    ),
    *calls(
        tool("insert_gateway", after="s_mgr", id="g", branches=[]),
        tool("set_code", state="g", code="ctx.a"),
        tool("set_route", state="s_mgr", reject_to="s_form", otherwise="s_no"),
        tool("set_route", state="s_mgr"),
        tool("set_route", state="nowhere", next="s_no"),
        tool("update_state", id="s_done", action_id="deprovision_app"),
        tool("update_state", id="s_done", connector_id="entra"),
        tool("update_state", id="s_done", connector_id="jira", action_id="create_issue"),
        tool("update_state", id="s_no", action_id="notify", outcome="Declined"),
        tool("update_state", id="s_mgr", subtitle="Two days", approver="VP", sla_hours=48),
        tool("update_state", id="s_mgr", label="Boss", sla_hours=0),
        tool("update_state", id="nowhere", label="Boss"),
        tool("add_context_field", key="n", label="N", type="string", derived=True, expr="1"),
        tool("add_context_field", key="", type="user", enum_values=["x"], note="from Entra"),
        tool("add_field", state="s_done", field=ENUM),
        tool("add_field", state="nowhere", field=ENUM),
        tool("set_code", state="s_done", code=""),
        tool("set_code", state="nowhere", code="ctx.a"),
        tool("add_test", name="", given_state="", event="", expect_state="", context='{"a": 1}'),
        tool("focus_state", id="nowhere"),
        tool("show_code", id=""),
        tool("run_scenario", persona_label="", context="{}", events=["approve", "reject"]),
    ),
    # The loop of the demo: test, find the gaps, close them. A gap is closed by its pair.
    call(
        *opened(),
        tool("run_tests"),
        event("tests_finished", tests=RESULTS),
        read(),
        tool("review_coverage"),
        event("coverage_scanned", gaps=GAPS),
        read(),
        tool("resolve_gap", state="s_mgr", event="submit"),
        tool("resolve_gap", state="s_mgr", event="timeout"),
        read(),
        tool("publish_workflow"),
        event("workflow_published", id="access", version=5, run_id="REQ-1"),
        read(),
        tool("focus_state", id="s_mgr"),
        read(),
        tool("resolve_gap", state="s_form", event="timeout"),
        read(),
        tool("set_route", state="s_mgr", next="s_no"),
        read(),
        init=INIT,
    ),
    # New workflows, with ids of Ada's own and of the model's, also one that is taken.
    call(
        *then_read(
            tool("create_workflow", name="", trigger=""),
            tool(
                "create_workflow",
                id="access",
                name="Guests",
                description="For guests",
                category="Security",
                trigger="At the desk",
                channels=["Teams"],
                context=CONTEXT,
            ),
            tool("create_workflow", name="Third", category="HR", trigger="By mail"),
            tool("add_state", kind="form", label="First", after="wf-a2_start"),
            tool("insert_gateway", after="wf-a2_start", branches=[{"to": "wf-a2_done"}]),
            tool("remove_state", id="s_a3"),
            tool("add_branch", gateway="g_a4", guard="ctx.a", to="s_a3"),
            tool("open_workflow", id="access"),
            tool("open_workflow", id="unknown"),
            tool("open_workflow", id=""),
            tool("open_list"),
            tool("open_workflow", id="wf-a1"),
        ),
        init=INIT,
    ),
    # What happens without Ada, and the screen after it, with a workflow open and without.
    *calls(*happenings()[1:]),
    call(*happenings()[:1], *then_read(*happenings()[-3:]), init=INIT),
    call(*then_read(*happenings()[1:-3]), init={"workflows": [LEAVER]}),
    # No edit is applied to a screen that has moved; what names nothing on it is.
    call(*opened(event("block_focused", id="s_mgr"), *edits(), read(), *edits()[:2]), init=INIT),
    call(*opened(event("panel_opened", panel="code"), *shows()), init=INIT),
    # With no workflow open, everything is said to have been done.
    call(*edits(), *shows()[:6], read()),
    # Several calls in one reply, and an event that fits nothing.
    call(
        *opened(),
        say(
            "both",
            Reply(
                text="Adding both.",
                calls=(
                    ("add_state", {"id": "s_x", "kind": "wait", "label": "X", "after": "s_form"}),
                    ("focus_state", {"id": "s_x"}),
                ),
            ),
        ),
        event("panel_opened", panel="graph"),
        event("panel_opened", panel=""),
        event("workflow_opened"),
        event("tests_finished", tests=[{"name": "Approved"}]),
        event("workflow_closed"),
        tool("add_state", kind="start", label="X"),
        tool("add_state", kind="", label="X"),
        tool("set_panel", panel="graph"),
        tool("create_workflow", name="X", trigger="Y", category="IT"),
        tool("add_context_field", key="n", type="date"),
        tool("add_field", state="s_form", field={"type": "date"}),
        tool("focus_state"),
        read(),
        init=INIT,
    ),
    # Ada says each line in turn, never one twice in a row; an idle admin hears nothing.
    call(*(tool("open_list") for _ in range(3)), idle(1), tool("publish_workflow")),
    # A redial starts again from the workflows of the page.
    call(
        *opened(tool("remove_state", id="s_mgr"), read(), redial(), read()),
        *opened(read()),
        init=INIT,
    ),
    # What a page may send at the start.
    call(read(), init={"admin": None, "workflows": None}),
    call(read(), init={"admin": "Priya", "workflows": LEAVER}),
    call(
        read(),
        tool("open_workflow", id="7"),
        tool("open_workflow", id="leaver"),
        read(),
        init={
            "workflows": ["x", None, [LEAVER], LEAVER | {"id": 7}, LEAVER, LEAVER | {"name": 2.5}]
        },
    ),
]


# ─── Workflows of any shape ──────────────────────────────────────────────────

MISSING = object()
ROWS = [{"id": "c", "name": "T", "state": "c", "event": "x", "key": "k"}, {"id": "d", "state": "c"}]
#: What a list of the workflow may be instead.
LISTS: list[Any] = [
    MISSING, None, "", "ab", {}, {"a": 1}, 0, 5, True, 1.5, [], [5], [None], ["c"], [[]], [{}],
    ROWS, [ROWS[0], 5], [5, ROWS[0]], [ROWS[1], ROWS[0]], [ROWS[0], ROWS[0]],
    [{"name": []}], [{"name": {}}], [{"name": None}], [{"name": 5}], [ROWS[0], {"name": []}],
]  # fmt: skip
#: What a field of a block may be instead.
FIELDS: list[Any] = [
    MISSING, None, "", "a", "c", "gateway", "code", "x y z", " x", 0, 5, 0.0, True, [], ["c"],
    [{"to": "c"}, "c", {"to": None}, {}, {"to": "a"}], {}, {"to": "c"},
]  # fmt: skip
WHOLE: dict[str, Any] = {
    "id": "w",
    "name": "W",
    "category": "HR",
    "status": "published",
    "the request context": [],
    "the blocks": [
        {"id": "a", "kind": "form", "next": "c"},
        {"id": "b", "kind": "gateway", "branches": [{"to": "c"}, {"to": "a"}], "otherwise": "c"},
        {"id": "c", "kind": "service", "next": "d", "rejects to": "a", "connector": "okta add"},
        {"id": "d", "kind": "end", "nested": [{"no": "", "list": [{"no": None}, 0, []]}, []]},
    ],
    "the tests": [{"name": "T"}, {"given": "c"}],
    "the open gaps": [{"state": "c", "event": "x"}, {"state": "c", "event": "y"}],
}


def _with(row: dict[str, Any], key: str, value: Any) -> dict[str, Any]:
    kept = {k: v for k, v in row.items() if k != key}
    return kept if value is MISSING else row | {key: value}


def _workflows() -> list[dict[str, Any]]:
    out = [WHOLE]
    for key in ("the request context", "the blocks", "the tests", "the open gaps"):
        out += [_with(WHOLE, key, value) for value in LISTS]
    for key in ("name", "category", "status"):
        out += [_with(WHOLE, key, value) for value in (MISSING, None, "Published", ["published"])]
    before, block, after = WHOLE["the blocks"][:2], WHOLE["the blocks"][2], WHOLE["the blocks"][3:]
    for key in ("id", "next", "kind", "rejects to", "connector", "collects", "branches", "code"):
        for value in FIELDS:
            out.append(WHOLE | {"the blocks": [*before, _with(block, key, value), *after]})
    return out


def _moves() -> list[Any]:
    b, e = brain, app_events
    field = b.FormFieldSpec(key="k")
    result = e.TestOutcome(name="T", passed=True, rested_at="d")
    unnamed = e.TestOutcome(name="", passed=False)
    return [
        b.OpenList(),
        b.OpenWorkflow(id="w"),
        b.CreateWorkflow(name="N", trigger="T"),
        b.AddState(kind="form", label="L"),
        b.AddState(kind="form", label="L", after="c"),
        b.AddState(kind="form", label="L", after="c", next="a"),
        b.AddState(kind="form", label="L", after="none"),
        b.InsertGateway(after="c", branches=[]),
        b.InsertGateway(after="c", branches=[], otherwise="a"),
        b.InsertGateway(after="none", branches=[]),
        b.AddBranch(gateway="c", guard="g", to="d"),
        b.AddBranch(gateway="b", guard="g", to="d"),
        b.SetRoute(state="c", next="a", reject_to="b", otherwise="d"),
        b.SetRoute(state="", next="a"),
        b.UpdateState(id="c", label="L"),
        b.UpdateState(id="c", action_id="go"),
        b.UpdateState(id="c", connector_id="jira"),
        *(b.RemoveState(id=i) for i in ("a", "b", "c", "d", "", "none")),
        b.AddContextField(key="k", type="user"),
        b.AddField(state="c", field=field),
        b.SetCode(state="c", code="x"),
        b.AddTest(name="T", given_state="a", event="e", expect_state="b"),
        b.RunTests(),
        b.ReviewCoverage(),
        b.ResolveGap(state="c", event="x"),
        b.ResolveGap(state="", event=""),
        b.RunScenario(persona_label="P"),
        b.PublishWorkflow(),
        b.SetPanel(panel="code"),
        b.FocusState(id="c"),
        b.ShowCode(id="c"),
        e.ListOpened(),
        e.WorkflowOpened(id="w"),
        e.PanelOpened(panel="tests"),
        e.TestsFinished(tests=[result, unnamed]),
        e.TestsFinished(),
        e.CoverageScanned(gaps=[e.GapSpec(state="a", event="b")]),
        e.WorkflowPublished(id="w", version=2, run_id="R"),
    ]


class _Studio(brain.ForgeBrain):
    """The brain without a call: only its picture of the studio."""

    class _Page:
        def dispatch(self, action: Action) -> None: ...

    session = _Page()  # type: ignore[assignment]


def _reads(ada: _Studio) -> str | None:
    """What read_screen says, or ``None`` where it raises. It never waits."""
    try:
        ada.read_screen().send(None)
    except StopIteration as done:
        return done.value
    except KeyError:
        return None
    raise AssertionError("read_screen waited")


def _after(workflow: str, move: Any) -> str:
    """The picture after one move, and whether Python raised, as a digest."""
    ada = _Studio(client=None)  # type: ignore[arg-type]
    ada.catalog = [json.loads(workflow)]
    ada._enter("w")
    raised = False
    try:
        ada._show(move.model_copy()) if isinstance(move, Action) else ada.apply_event(move)
    except (KeyError, TypeError, AttributeError):
        raised = True
    state = (raised, ada._open() is not None, ada.catalog, ada.studio, _reads(ada))
    return hashlib.sha256(repr(state).encode()).hexdigest()[:8]


def tables() -> dict[str, Any]:
    """Every move and event on an open workflow of every shape. ``after`` holds a digest for
    each of ``moves``, in their order."""
    moves = _moves()
    return {
        "moves": [
            {"name": m.__voqal_action__, "args": m.to_payload()}
            if isinstance(m, Action)
            else {"event": type(m).__voqal_event__, "args": m.model_dump(mode="json")}
            for m in moves
        ],
        "workflows": [
            {"workflow": w, "after": " ".join(_after(w, m) for m in moves)}
            for w in map(json.dumps, _workflows())
        ],
    }
