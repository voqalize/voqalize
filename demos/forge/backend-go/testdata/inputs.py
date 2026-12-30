"""What the forge brain is asked, for ``python.json`` (see demos/bin/pytable.py)."""

from __future__ import annotations

import hashlib
import json
import random
from typing import Any

from google.genai import _extra_utils, errors
from pytable import Call, Step, around, call, idle, message, redial, say, texts, tool
from voqalize_demos._loaded.forge import app_events, brain
from voqalize_demos.testing import Reply, reply

from voqalize.sdk import Action, RTVIMessage
from voqalize.sdk.gemini import _ready
from voqalize.sdk.wire import RTVIType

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


# ─── Many moves on one studio, and arguments at their edges ──────────────────

#: Ids of blocks and workflows: there, not there, Ada's own, and one letter in its two forms.
IDS = ("a", "b", "c", "d", "", "none", "A", "\xe9", "e\u0301", "g_a1", "s_a1", "s_a2", "wf-a1", "wf-a1_start", "w")  # fmt: skip
WORDS = ("", " ", "L", "it's", "x y", "a_b", "0", "\xe9", "e\u0301")
NAMES = ("T", "Test", "", "it's", "\xe9", "e\u0301", "t")


class _Ada(_Studio):
    """The brain without a call, asked as the model and the page ask it."""

    def __init__(self, workflows: list[Any]) -> None:
        super().__init__(client=None)  # type: ignore[arg-type]
        self.catalog = workflows
        self.sent: list[dict[str, Any]] = []
        self.session = self  # type: ignore[assignment]

    def dispatch(self, action: Action) -> None:
        self.sent.append(action.to_payload())

    def does(self, name: str, args: dict[str, Any]) -> str | None:
        """What a tool returns, called as the SDK calls it, or what an event tells the model.
        ``None`` where Python raises, and for an event that it does not take."""
        method = next((t for t in self.tools if t.__name__ == name), None)
        try:
            if method is None:
                data = {"event": name, "payload": args}
                heard = app_events.FORGE_EVENTS.parse(
                    RTVIMessage(type=RTVIType.UI_EVENT, data=data)
                )
                return None if heard is None else self.apply_event(heard)
            fields = {"action": args} if "action" in method.__annotations__ else {}
            fields = _extra_utils.convert_number_values_for_dict_function_call_args(fields)
            _extra_utils.invoke_function_from_dict_args_async(fields, _ready(method)).send(None)
        except StopIteration as done:  # no tool waits for anything
            return done.value
        except (KeyError, TypeError, AttributeError):  # an event, on a workflow of another shape
            return None
        except (errors.UnknownFunctionCallArgumentError, errors.FunctionInvocationError):
            return None
        raise AssertionError(f"{name} waited")

    def looks(self) -> str | None:
        """What read_screen would say, without the screen counting as read."""
        read = self.screen.read
        self.screen.read = lambda: None  # type: ignore[method-assign]
        try:
            return self.does("read_screen", {})
        finally:
            self.screen.read = read  # type: ignore[method-assign]

    def digest(self, told: str | None) -> str:
        """The studio after a move that told the model this."""
        stale, there = bool(self.screen.stale()), self._open() is not None
        state = (told, stale, there, self.catalog, self.studio, self.looks())
        return hashlib.sha256(repr(state).encode()).hexdigest()[:8]


def _asked(rng: random.Random) -> list[tuple[str, dict[str, Any]]]:
    """Every tool and event, with ids, texts and results drawn from the lists above."""
    i, w = (lambda: rng.choice(IDS)), (lambda: rng.choice(WORDS))

    def field() -> dict[str, Any]:
        return {"key": w(), "label": w(), "enum_values": rng.choice(([], [""], ["a", "a"]))}

    def branch() -> dict[str, Any]:
        return {"label": w(), "guard": w(), "to": i()}

    def hours() -> Any:
        return rng.choice((0, 0, 4, -4, 48.0, "7"))

    kinds = ("form", "approval", "service", "wait", "code", "end")
    out: list[tuple[str, dict[str, Any]]] = []
    for n in range(6):
        out += [
            ("open_workflow", {"id": rng.choice(("w", "wf-a1", "\xe9", "e\u0301", "none"))}),
            (
                "create_workflow",
                {
                    "id": rng.choice(("", "", "w", "\xe9")),
                    "name": w(),
                    "trigger": w(),
                    "context": [field()],
                },
            ),
            *(
                (
                    "add_state",
                    {
                        "kind": kind,
                        "label": w(),
                        "id": rng.choice(("", "", i())),
                        "after": i(),
                        "next": rng.choice(("", i())),
                    }
                    | {
                        "connector_id": w(),
                        "action_id": w(),
                        "sla_hours": hours(),
                        "code": w(),
                        "fields": [field()],
                    },
                )
                for kind in kinds[n % 3 :: 3]
            ),
            (
                "insert_gateway",
                {
                    "id": rng.choice(("", i())),
                    "after": i(),
                    "branches": [branch(), branch()],
                    "otherwise": rng.choice(("", i())),
                    "label": w(),
                },
            ),
            ("add_branch", {"gateway": rng.choice(("b", "g_a1", i()))} | branch()),
            ("set_route", {"state": i(), "next": i(), "reject_to": i(), "otherwise": i()}),
            (
                "update_state",
                {
                    "id": i(),
                    "label": w(),
                    "connector_id": w(),
                    "action_id": w(),
                    "sla_hours": hours(),
                },
            ),
            ("update_state", {"id": rng.choice("abcd"), "action_id": "go", "outcome": w()}),
            ("remove_state", {"id": i()}),
            ("remove_state", {"id": rng.choice("abcd")}),
            ("add_context_field", field() | {"type": "enum", "derived": n % 2 == 0}),
            ("add_field", {"state": i(), "field": field()}),
            ("set_code", {"state": i(), "code": w()}),
            (
                "add_test",
                {"name": rng.choice(NAMES), "given_state": i(), "event": w(), "expect_state": i()},
            ),
            ("resolve_gap", {"state": rng.choice("ac"), "event": rng.choice(("x", "y", "X"))}),
            ("run_scenario", {"persona_label": w()}),
            ("focus_state", {"id": i()}),
            ("show_code", {"id": i()}),
            ("block_focused", {"id": i()}),
            (
                "tests_finished",
                {
                    "tests": [
                        {"name": rng.choice(NAMES), "passed": rng.random() < 0.6, "rested_at": i()}
                        for _ in range(n)
                    ]
                },
            ),
            (
                "coverage_scanned",
                {
                    "gaps": [
                        {"state": rng.choice("acc"), "event": rng.choice("xxy")} for _ in range(n)
                    ]
                },
            ),
            ("scenario_finished", {"persona": w(), "rested_at": w()}),
            (
                "workflow_published",
                {"id": rng.choice(("w", "wf-a1", "none")), "version": n, "run_id": w()},
            ),
        ]
    out += [
        (name, {})
        for name in ("open_list", "run_tests", "review_coverage", "publish_workflow", "list_opened")
    ]
    out += [
        ("workflow_opened", {"id": "w"}),
        ("set_panel", {"panel": "tests"}),
        ("panel_opened", {"panel": "code"}),
    ]
    out += [("remove_state", {"id": ""})] * 5  # a branch to nowhere goes with it
    return out


def _shapes(rng: random.Random, count: int) -> list[str]:
    """What the page's workflow may be: sound, with one letter in two forms and a branch to
    nowhere, with two blocks of one id, and ``count`` that are not sound."""
    accent = WHOLE | {
        "the blocks": [
            {"id": "e\u0301", "next": "\xe9", "branches": [{"to": ""}, {}]},
            *WHOLE["the blocks"],
            {"id": "\xe9", "next": "a"},
        ]
    }
    twice = WHOLE | {"the blocks": [*WHOLE["the blocks"], {"id": "c", "next": "b", "second": True}]}
    odd = [w for w in _workflows() if "category" in w and "name" in w and "status" in w]
    return [json.dumps(w) for w in (WHOLE, accent, twice, *rng.sample(odd, count))]


def _walks(rng: random.Random, asked: list[Any], shapes: list[str], count: int) -> list[Any]:
    """The place of a shape, the moves made on it in turn, and a digest of what each one left."""
    read = len(asked)  # the place of read_screen, which is asked after most events
    out: list[Any] = []
    for n in range(count):
        shape = n % 4 if n % 4 < 3 else rng.randrange(3, len(shapes))
        ada = _Ada([json.loads(shapes[shape])])
        ada.does("open_workflow", {"id": "w"})
        made: list[int] = []
        after: list[str] = []
        while len(made) < 10:
            stale = ada.screen.stale() and rng.random() < 0.8
            made.append(read if stale else rng.randrange(len(asked)))
            if n == 1 and len(made) == 1:  # on the shape with a branch to nowhere
                made[0] = asked.index(("remove_state", {"id": ""}))
            name, args = ("read_screen", {}) if stale else asked[made[-1]]
            told = ada.does(name, args)
            after.append(ada.digest(told))
        out.append([shape, made, " ".join(after)])
    return out


def _arguments(rng: random.Random) -> list[tuple[str, dict[str, Any]]]:
    """One argument at a time at its edges: whole numbers in every spelling, what is no text,
    no list or no choice, and texts."""
    numbers: list[Any] = [
        *around(4, 1e10, 2**53 - 1), 4.000001, "4", "4.0", "4.5", " 4 ", "+4", "-4", "04", "4.", "1_000", "1e3",
        "", "٤", "0x4", True, False, None, [], {},
    ]  # fmt: skip
    out: list[tuple[str, dict[str, Any]]] = []
    for n in numbers:
        out.append(("add_state", {"id": "s", "kind": "wait", "label": "L", "sla_hours": n}))
        out.append(("update_state", {"id": "c", "sla_hours": n}))
        out.append(("workflow_published", {"id": "w", "version": n, "run_id": "R"}))
    for v in (None, 5, 2.5, 1.0, 0, True, [], {}, ["a"], [5], [None], [{}], "yes", "FALSE", "on", "form", "enum", "Form", " "):  # fmt: skip
        for key in ("kind", "fields", "label", "extra"):
            out.append(("add_state", {"id": "s", "kind": "wait", "label": "L"} | {key: v}))
        for key in ("type", "enum_values", "derived", "note"):
            out.append(("add_context_field", {"key": "k", "type": "user"} | {key: v}))
        for key in ("category", "channels", "context", "trigger"):
            out.append(("create_workflow", {"id": "n", "name": "N", "trigger": "T"} | {key: v}))
        for key in ("name", "passed", "rested_at", "extra"):
            out.append(("tests_finished", {"tests": [{"name": "T", "passed": True} | {key: v}]}))
        out.append(("tests_finished", {"tests": v}))
        out.append(("coverage_scanned", {"gaps": v}))
        out.append(("run_scenario", {"persona_label": "P", "events": v}))
    for t in texts(rng, ["Contractor", "it's"], 130):
        out.append(("run_scenario", {"persona_label": t}))
        out.append(("scenario_finished", {"persona": t, "rested_at": t}))
        out.append(("add_state", {"id": "s", "kind": "end", "label": t}))
    return out


def edges() -> dict[str, list[Any]]:
    rng = random.Random(29)
    asked = _asked(rng)
    single: list[Any] = []
    for name, args in _arguments(rng):
        ada = _Ada([json.loads(json.dumps(WHOLE))])
        ada.does("open_workflow", {"id": "w"})
        ada.sent.clear()
        told = ada.does(name, args)
        single.append([name, args, told, ada.sent[0] if ada.sent else None, ada.digest(told)])
    shapes = _shapes(rng, 50)
    return {
        "shapes": [[shape] for shape in shapes],
        "moves": [*(list(m) for m in asked), ["read_screen", {}]],
        "walks": _walks(rng, asked, shapes, 500),
        "arguments": single,
    }
