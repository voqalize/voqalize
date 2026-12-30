"""What the servicing brain is asked, for ``python.json`` (see demos/bin/pytable.py).

Rows in which the desk cannot write are not here: Python's error is about its own types, and
the SDK logs the arguments with it. brain_test.go has them."""

from __future__ import annotations

import contextlib
import copy
import hashlib
import json
import random
from typing import Any

from google.genai import _extra_utils, errors
from pytable import Step, around, call, idle, message, redial, say, texts, tool
from voqalize_demos._loaded.servicing import app_events, brain
from voqalize_demos.testing import reply

from voqalize.sdk import Action
from voqalize.sdk.gemini import _ready

CHO, WHITMORE = "MS-1042", "MS-1057"
CASES: list[Any] = [
    {
        "ref": CHO,
        "customer": "Daniel Cho",
        "rate": 7.0,
        "stage": "new",
        "assignee": None,
        "pending_approvals": [],
        "notes": [{"author": "Marcus Bell", "text": "Quote attached.", "dept": None}],
    },
    "MS-1",
    {"ref": "ms-1057", "customer": "Eleanor Whitmore", "stage": "done", "tags": ["a", ["b"], {}]},
    None,
    {"ref": "straße", "packet": {"title": "Old", "status": "draft"}, "blocker": {"title": "Lien"}},
    {"ref": 77, "packet": "none", "blocker": None, "pending_approvals": None},
    {"customer": "No reference", "vip": True},
]
INIT = {"advisor": {"name": " Priya Raman ", "role": "Lead"}, "cases": CASES}


def board(*places: int) -> dict[str, Any]:
    """A call with some of the cases. The log's test dials again for each value of an init."""
    return {"advisor": {"name": "Priya"}, "cases": [CASES[i] for i in places]}


FINDING = {"label": "Payoff", "value": "286,400", "flag": "warn"}
LIEN = {"title": "Open second lien", "detail": "Still open.", "severity": "block"}
PACKET = {
    "id": "closure",
    "title": "Early-closure packet",
    "sections": [
        {"title": "Payoff figures", "fields": [{"label": "Payoff date", "value": "30 June"}]},
        {"id": "release", "title": "Release", "blocked": True, "blocked_reason": "Lien"},
    ],
}
DRAFT = {"title": "Settlement letter", "summary": "Payoff of 286,400."}


def did(name: str, **payload: Any) -> Step:
    return message("ui-event", {"event": name, "payload": payload})


def read() -> Step:
    """The model reads the console, which holds the turn, and then speaks."""
    step = tool("get_advisor_context")
    return say("get_advisor_context", *step.replies, reply("I see."))


def prepare(ref: str, **more: Any) -> Step:
    return tool("prepare_case", **({"ref": ref, "jobs": [{"label": "Pull payoff"}]} | more))


def aimed(ref: str) -> list[Step]:
    """Every tool that is refused while the advisor has moved the console."""
    return [
        tool("move_case", ref=ref, stage="in_progress"),
        tool("update_packet_field", ref=ref, section="payoff", field="Payoff date", value="it's"),
        tool("resolve_blocker", ref=ref),
        tool("submit_packet", ref=ref),
        tool("draft_approval", ref=ref, approval=DRAFT),
    ]


def moves(ref: str) -> list[Step]:
    """Every tool that moves the console, once."""
    return [
        tool("open_case", ref=ref),
        tool("set_tab", tab="payments"),
        tool("assign_case", ref=ref, assignee_kind="department", assignee="Legal"),
        tool("add_comment", ref=ref, text="A lien."),
        prepare(ref, findings=[FINDING], blocker=LIEN, packet=PACKET, approvals=[DRAFT, DRAFT]),
        tool("post_workup", ref=ref, findings=[FINDING]),
        tool("lookup_precedent", query="open lien", results=[]),
        *aimed(ref),
        tool("highlight", section="summary"),
        tool("open_board"),
    ]


CALLS = [
    # Every tool on every kind of case, and the console after each.
    *(
        call(
            read(),
            *(step for move in moves(ref) for step in (move, read())),
            *(step for move in aimed(ref) for step in (move, read())),
            idle(1),
            idle(2),
            init=init,
        )
        for ref, init in ((CHO, INIT), (" ms-1057 ", board(2)), ("Straße", board(4)))
    ),
    call(*moves("77"), read(), *moves("MS-9999"), read(), init=board(5)),
    # What each tool may leave out, and what it refuses.
    call(
        *(tool("set_tab", tab=t) for t in ("overview", "payments", "documents", "activity")),
        *(tool("move_case", ref=CHO, stage=s) for s in brain.STAGES),
        *(
            tool("highlight", section=s)
            for s in ("summary", "loan", "payments", "documents", "approvals", "notes", "activity")
        ),
        init=board(0, 2),
    ),
    call(
        *(
            tool("assign_case", ref=CHO, assignee_kind=kind, assignee=to)
            for kind in ("person", "department")
            for to in (*brain.DEPARTMENTS, "LEGAL", " legal", "Marcus Bell", "")
        ),
        read(),
        *(
            tool("add_comment", ref=CHO, text="Noted.", dept=d)
            for d in (*brain.DEPARTMENTS, " Legal ", "Treasury", " ")
        ),
        init=board(0, 2),
    ),
    call(
        tool("add_comment", ref=" ", text="x"),
        tool("add_comment", ref=CHO, text=" \x1c"),
        prepare(""),
        prepare(CHO, jobs=[]),
        prepare(CHO),
        read(),
        prepare(
            WHITMORE,
            summary="Closure",
            jobs=[
                {"id": "x", "label": "One", "detail": "Done"},
                {"id": " ", "label": "Two"},
                {"label": "Three"},
            ],
            findings=[
                {"label": "A", "value": "1"},
                {"id": "f9", "label": "B", "value": "2", "flag": "info"},
                {"label": "C", "value": "3", "flag": "ok"},
            ],
            blocker=LIEN | {"severity": "warn", "suggested_route": "Legal & Custody"},
            packet={"title": "Bare"},
            approvals=[
                DRAFT
                | {
                    "kind": "fee_waiver",
                    "amount": 1200.5,
                    "lines": ["a", "b"],
                    "recommendation": "Waive",
                    "blocked": True,
                    "blocked_reason": "Lien",
                },
                *(
                    DRAFT | {"kind": kind}
                    for kind in (
                        "settlement_letter",
                        "rate_offer",
                        "document_release",
                        "escrow_change",
                        "other",
                    )
                ),
            ],
        ),
        prepare(WHITMORE, packet=PACKET | {"summary": "All of it"}),
        read(),
        init=board(0, 2),
    ),
    call(
        tool("post_workup", ref="", findings=[FINDING]),
        tool("post_workup", ref=CHO, findings=[]),
        tool("post_workup", ref=CHO, findings=[FINDING, FINDING], blocker=LIEN),
        tool(
            "lookup_precedent",
            query="it's",
            results=[
                {"ref": "MS-0907", "resolution": "Released."},
                {
                    "id": "k",
                    "ref": "ms-1",
                    "customer": "A",
                    "summary": "b",
                    "resolution": "c",
                    "days": 12,
                },
                {"ref": "MS-2", "resolution": "d", "days": 2.5},
            ],
        ),
        read(),
        init=board(0, 2),
    ),
    call(
        *(
            tool(
                "update_packet_field",
                **({"ref": CHO, "section": "s", "field": "f", "value": "v"} | x),
            )
            for x in (
                {"ref": " "},
                {"section": " "},
                {"field": ""},
                {"value": ""},
                {"value": 'it\'s "so"\n', "note": "why"},
            )
        ),
        tool("resolve_blocker", ref=""),
        tool("resolve_blocker", ref=CHO, note="Subordinated."),
        tool("submit_packet", ref=" "),
        tool("draft_approval", ref="", approval=DRAFT),
        tool("draft_approval", ref=CHO, approval=DRAFT | {"id": "mine", "amount": 3840}),
        read(),
        init=board(0, 2),
    ),
    call(
        # Refused: what is told differs, that nothing is shown does not.
        tool("open_case"),
        tool("set_tab", tab="notes"),
        tool("move_case", ref=CHO, stage="closed"),
        tool("post_workup", ref=CHO, findings=[{"label": "x"}]),
        tool("post_workup", ref=CHO, findings=[FINDING | {"flag": "bad"}]),
        tool("draft_approval", ref=CHO, approval={"title": "x"}),
        read(),
        init=board(0, 2),
    ),
    # Everything the advisor does by hand, on each kind of case; what is aimed at the console
    # is refused until the model has read it, and the rest is not.
    *(
        call(
            did("case_opened", ref=ref),
            read(),
            *(did("tab_opened", tab=t) for t in ("overview", "payments", "documents", "activity")),
            read(),
            did("board_filtered", showing="with_dept"),
            read(),
            did("case_routed", ref=ref, to="Pricing"),
            read(),
            tool("draft_approval", ref=ref, approval=DRAFT),
            tool("draft_approval", ref=ref, approval=DRAFT | {"title": "Other"}),
            did("note_added", ref=ref),
            read(),
            did("note_added", ref=ref, text="By hand.", dept="legal"),
            read(),
            did("approval_decided", ref=ref, approval_id="a1", decision="approved", title="Other"),
            read(),
            did("approval_decided", ref=ref, approval_id="a2", decision="declined"),
            tool("move_case", ref=ref, stage="done"),
            read(),
            tool("move_case", ref=ref, stage="done"),
            did("case_routed", ref=ref, to="Legal"),
            did("note_added", ref=ref, text="x", dept="legal"),
            read(),
            did("packet_submitted", ref=ref),
            *moves(ref),
            read(),
            tool("submit_packet", ref=ref),
            did("packet_submitted", ref=ref),
            read(),
            tool("lookup_precedent", query="q", results=[]),
            did("search_dismissed"),
            read(),
            tool("open_case", ref=ref),
            did("board_filtered", showing="mine"),
            read(),
            did("board_opened"),
            did("search_dismissed"),
            tool("submit_packet", ref=""),
            tool("update_packet_field", ref="", section="", field="", value=""),
            say("Well?", reply("All read.")),
            read(),
            redial(),
            read(),
            init=init,
        )
        for ref, init in (
            (" ms-1042", board(0)),
            (WHITMORE, board(2)),
            ("Straße", board(4)),
            ("MS-9999", board(6)),
        )
    ),
    # What the page may not send, and in the older envelope.
    call(
        did("case_opened"),
        did("tab_opened", tab="notes"),
        did("tab_opened", tab=""),
        did("approval_decided", ref=CHO, approval_id="a", decision="maybe"),
        did("approval_decided", ref=CHO, decision="approved"),
        did("board_opened", x=1),
        did("console_opened"),
        did("case_opened", ref=7),
        message("client-message", {"t": "case_opened", "d": {"ref": CHO}}),
        read(),
        did("case_opened", ref=""),
        read(),
        init=board(0, 6),
    ),
    # What the page may send for the advisor and the board.
    *(
        call(
            read(),
            did("note_added", ref=CHO, text="Whose?"),
            tool("open_case", ref=""),
            read(),
            init=init,
        )
        for init in (
            {},
            {"advisor": None, "cases": None},
            {"advisor": "Priya", "cases": {"ref": CHO}},
            {"advisor": {"name": "  "}, "cases": [{"ref": CHO}]},
            {"advisor": {"name": 0}, "cases": [{"ref": CHO}, {"ref": CHO, "second": True}]},
            {"advisor": {"name": 7.0}, "cases": [[], 1, {"ref": None}, {"ref": CHO, "notes": []}]},
            {"advisor": {"name": ["a"]}, "cases": [{}, {"ref": f" {CHO}"}]},
        )
    ),
]
# The brain writes in the page's rows, and each call has to start from rows of its own.
CALLS = copy.deepcopy(CALLS)


def tables() -> dict[str, Any]:
    rng = random.Random(41)
    every = [chr(c) for c in range(0x110000) if not 0xD800 <= c < 0xE000]
    odd = [c for c in every if len(c.upper()) > 1]
    plain = rng.sample([c for c in every if c.upper() != c and len(c.upper()) == 1], 300)
    words = ["ms-1042", "straße", "ŉ ﬁn", "ὀδυσσεύς", "ıi", "ǆ", ""]  # noqa: RUF001
    return {"upper": [{"text": t, "upper": t.upper()} for t in [*words, *odd, *plain]]}


# ─── Boards of any shape, and arguments at their edges ───────────────────────

MISSING = object()
#: What a field of a row may be: what the desk writes in, and what it cannot.
ROW: dict[str, list[Any]] = {
    "ref": [MISSING, None, "MS-1", " ms-1", "ms-1", "stra\xdfe", "STRASSE", "", 7, 7.0, True, "none"],
    "stage": [MISSING, None, "new", "done", "Done", "with_dept", ["done"]],
    "notes": [MISSING, None, "none", [], [{"author": "A", "text": "b"}], {}, 0],
    "pending_approvals": [
        MISSING, None, "", 0, 0.0, False, [], {}, ["Letter"], ["Letter", "Letter", "Waiver", 5, None], ["letter", "Letter ", "Letter"],
        [["Letter"], {"Letter": 1}], "Letter", "a\u0301b😀", {"Letter": 1, "Waiver": 2, "3": 3}, 5, 2.5, True,
    ],
    "signed off": [MISSING, MISSING, MISSING, [], ["approved: Letter"], None, "x"],
    "packet": [MISSING, None, "none", {}, {"status": "draft"}, {"fields set": ["f"]}, {"fields set": None}],
    "blocker": [MISSING, None, "Lien", {}, {"status": "open", "title": "Lien"}, []],
    "rate": [MISSING, 7, 7.0, -0.0, 1e16, 123456789012345678901234567890, 0.1, 1e-7, 286400.005],
    "it's_a": [MISSING, "two\nlines", ["a", ["b_c", {}], []], {"x_y": {"z": None}}],
}  # fmt: skip
REFS = ("MS-1", "ms-1 ", "Stra\xdfe", "7", "7.0", "true", "none", "", "MS-9")


class _Desk(brain.ServicingBrain):
    """The brain without a call: its picture of the console, and what it sends."""

    class _Page:
        def __init__(self) -> None:
            self.sent: list[dict[str, Any]] = []

        def dispatch(self, action: Action) -> None:
            self.sent.append(action.to_payload())

    session: Any = None

    def __init__(self, rows: list[Any]) -> None:
        super().__init__(client=None)  # type: ignore[arg-type]
        self.session = self._Page()
        self.advisor_name = "Priya"
        self.workspace["the cases"] = rows

    def does(self, name: str, args: dict[str, Any]) -> str | None:
        """What a tool returns, called as the SDK calls it, or what an event tells the
        model. ``None`` where Python raises."""
        try:
            if name in EVENTS:
                return self.apply_event(EVENTS[name].model_validate(args))
            method = next(t for t in self.tools if t.__name__ == name)
            wrapped = {} if name in ("open_board", "get_advisor_context") else {"action": args}
            args = _extra_utils.convert_number_values_for_dict_function_call_args(wrapped)
            _extra_utils.invoke_function_from_dict_args_async(args, _ready(method)).send(None)
        except StopIteration as done:  # no tool waits for anything
            return done.value
        except (AttributeError, TypeError):  # an event on a row of another shape
            return None
        except (errors.UnknownFunctionCallArgumentError, errors.FunctionInvocationError):
            return None
        raise AssertionError(f"{name} waited")

    def looks(self) -> str | None:
        """What get_advisor_context would say, without the console counting as read."""
        read = self.screen.read
        self.screen.read = lambda: None  # type: ignore[method-assign]
        try:
            return self.does("get_advisor_context", {})
        finally:
            self.screen.read = read  # type: ignore[method-assign]


EVENTS: dict[str, Any] = {
    kind.__voqal_event__: kind
    for kind in (getattr(app_events, n) for n in app_events.__all__)
    if hasattr(kind, "__voqal_event__") and kind.__name__ != "AppEvent"
}


def _moves(rng: random.Random) -> list[tuple[str, dict[str, Any]]]:
    """Tools and events, on every reference and with what a row is told apart by."""
    out: list[tuple[str, dict[str, Any]]] = [("open_board", {}), ("get_advisor_context", {})]
    letter = DRAFT | {"title": "Letter"}
    for ref in REFS:
        out += [
            ("open_case", {"ref": ref}),
            *(
                ("assign_case", {"ref": ref, "assignee_kind": kind, "assignee": to})
                for kind, to in (
                    ("person", "LEGAL"),
                    ("department", "Pr\u0130cing"),
                    ("department", "closures"),
                )
            ),
            *(("move_case", {"ref": ref, "stage": s}) for s in ("done", "new")),
            ("add_comment", {"ref": ref, "text": "it's_so", "dept": " LEGAL"}),
            ("prepare_case", {"ref": ref, "jobs": [{"label": "J"}]}),
            (
                "prepare_case",
                {"ref": ref, "jobs": [{"label": "J"}], "findings": [FINDING, FINDING]}
                | {"blocker": LIEN, "packet": PACKET, "approvals": [letter, DRAFT, letter]},
            ),
            ("post_workup", {"ref": ref, "findings": [FINDING]}),
            ("post_workup", {"ref": ref, "findings": [FINDING], "blocker": LIEN}),
            ("update_packet_field", {"ref": ref, "section": "s", "field": "f_g", "value": "'\\"}),
            ("resolve_blocker", {"ref": ref}),
            ("submit_packet", {"ref": ref}),
            ("draft_approval", {"ref": ref, "approval": letter}),
            ("case_opened", {"ref": ref}),
            ("case_routed", {"ref": ref, "to": "Legal & Custody"}),
            ("note_added", {"ref": ref, "text": "x", "dept": rng.choice(("", " ", "legal"))}),
            *(
                ("approval_decided", {"ref": ref, "approval_id": "a", "decision": d, "title": t})
                for d, t in (("approved", "Letter"), ("declined", ""), ("approved", "a"))
            ),
            ("packet_submitted", {"ref": ref}),
        ]
    out += [("lookup_precedent", {"query": "q_r", "results": []}), ("search_dismissed", {})]
    out += [("tab_opened", {"tab": "payments"}), ("set_tab", {"tab": "activity"})]
    out += [
        ("board_filtered", {"showing": "a_b"}),
        ("board_opened", {}),
        ("board_filtered", {"showing": ""}),
    ]
    return out


def _boards(rng: random.Random, moves: list[Any], count: int) -> list[Any]:
    """Boards, the moves made on each in turn, and a digest of what every move left."""
    out: list[Any] = []
    for _ in range(count):
        rows: list[Any] = []
        for _ in range(rng.randint(1, 3)):
            fields = {key: rng.choice(values) for key, values in ROW.items()}
            if rng.random() < 0.6:
                fields["ref"] = "MS-1"
            kept = [k for k, v in fields.items() if v is not MISSING]
            rng.shuffle(kept)
            rows.append({k: fields[k] for k in kept})
        board = json.dumps(rows)
        aimed = [
            i for i, (_, args) in enumerate(moves) if args.get("ref", "MS-1") in ("MS-1", "ms-1 ")
        ]
        made = [
            rng.choice(aimed) if rng.random() < 0.8 else rng.randrange(len(moves)) for _ in range(8)
        ]
        desk = _Desk(json.loads(board))
        after: list[str] = []
        for i in made:
            result = desk.does(*moves[i])
            stale = bool(desk.screen.stale())
            state = (result, desk.workspace["the cases"], desk.looks(), stale)
            after.append(hashlib.sha256(repr(state).encode()).hexdigest()[:8])
        out.append([board, made, " ".join(after)])
    return out


def _arguments(rng: random.Random) -> list[tuple[str, dict[str, Any]]]:
    """One argument at a time at its edges: money, numbers as text, and texts."""
    numbers: list[Any] = [
        *around(286400, 1e15, 2**53), 0.005, 1.005, 2.675, 0.1 + 0.2, -1210.5, 1e21, 1e-7, 123456789012.345,
        "1200.50", " 1200 ", "1,200", "$5", "1e3", "", "1_000", "٣", "0x10", ".5", "5.", "+5", True, None, [], {},
    ]  # fmt: skip
    out: list[tuple[str, dict[str, Any]]] = []
    for n in numbers:
        out.append(("draft_approval", {"ref": "MS-1", "approval": DRAFT | {"amount": n}}))
        past = {"ref": "MS-0", "resolution": "r", "days": n}
        out.append(("lookup_precedent", {"query": "q", "results": [past]}))
    odd: list[Any] = [
        None, 5, 2.5, True, [], {}, ["a"], [5], [None], "yes", "TRUE", 1, 0, "on", "x",
    ]  # fmt: skip
    for v in odd:
        out += [
            ("draft_approval", {"ref": "MS-1", "approval": DRAFT | {k: v}})
            for k in ("title", "lines", "blocked", "kind", "id")
        ]
        out += [
            ("prepare_case", {"ref": "MS-1", "jobs": [{"label": "J"}], k: v})
            for k in ("jobs", "findings", "packet", "blocker", "summary", "extra")
        ]
    many = [{"id": i, "label": "J"} for i in ("", " ", "j1", "\x1c", "\u200b", *[""] * 8)]
    out.append(("prepare_case", {"ref": "MS-1", "jobs": many}))
    keys = [*brain.DEPARTMENTS, "Closures & Payoffs"]
    for t in texts(rng, keys, 90):
        out.append(("add_comment", {"ref": "MS-1", "text": "x", "dept": t}))
        out.append(("assign_case", {"ref": "MS-1", "assignee_kind": "department", "assignee": t}))
    for t in texts(rng, ["ms-1042", "stra\xdfe"], 80):
        out.append(("submit_packet", {"ref": t}))
        out.append(("add_comment", {"ref": "MS-1", "text": t}))
    for t in texts(rng, ["it's", 'say "so"', "30 June"], 90):
        out.append(("update_packet_field", {"ref": "MS-1", "section": "s", "field": t, "value": t}))
    return out


def edges() -> dict[str, list[Any]]:
    rng = random.Random(23)
    moves = _moves(rng)
    sent: list[Any] = []
    for name, args in _arguments(rng):
        desk = _Desk([])
        result = desk.does(name, args)
        sent.append([name, args, result, desk.session.sent[0] if desk.session.sent else None])
    names = [None, False, 0, -0.0, 7, 7.0, [], ["it's"], {}, {"a": None}]
    names += texts(rng, ["Priya", "there"], 60)
    return {
        "moves": [list(m) for m in moves],
        "boards": _boards(rng, moves, 300),
        "sent": sent,
        "names": [[n, _named(n)] for n in names],
    }


def _named(name: Any) -> str:
    """Who writes the advisor's notes, when the page says that this is their name."""
    desk = _Desk([])
    desk.session.init = {"advisor": {"name": name}}
    with contextlib.suppress(AttributeError):  # the page has no configure(), which comes after
        desk.on_session_start(desk.session).send(None)
    return desk.advisor_name
