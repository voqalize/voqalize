"""The Speak-Up graph and its rules: ``data/intake.json`` and ``data/company.json``.

Everything the brain knows about what to ask, in which order, what may be
skipped, when a report is ready for review, and how a case is prioritised and
routed comes from those two files. The rules are CONTRACT.md "Rules", and the
page implements them a second time (``frontend/src/intake/rules.ts``);
``data/rules_cases.json``, written by :func:`write_cases`, holds both to one
answer (the e2e keeps it current, and the page's vitest replays it).

``answers`` is the intake as field id → value, the shape the page keeps and
``CaseRecord.answers`` carries: a choice is its option id, a multi choice a list
of ids, an amount or number an int, a text a string, ``when`` a dict (``kind``,
``start``, ``end``, ``note``), a place a dict (``unit_code``, ``city``, ``pin``,
``note``), ``people`` a list of person dicts (``people_none: true`` for an
explicit "no one else"), ``category`` the category id and ``issue_types`` its
issue type ids, ``anonymity`` the mode.
"""

from __future__ import annotations

import json
import re
from dataclasses import dataclass
from pathlib import Path
from typing import Any

ROOT = Path(__file__).resolve().parent.parent
GRAPH: dict[str, Any] = json.loads((ROOT / "data" / "intake.json").read_text(encoding="utf-8"))
COMPANY: dict[str, Any] = json.loads((ROOT / "data" / "company.json").read_text(encoding="utf-8"))

FIELDS: dict[str, dict[str, Any]] = GRAPH["fields"]
CATEGORIES: dict[str, dict[str, Any]] = {c["id"]: c for c in GRAPH["categories"]}
TRACKS: dict[str, dict[str, Any]] = GRAPH["tracks"]
TEAMS: dict[str, dict[str, Any]] = GRAPH["teams"]
ISSUE_TYPES: dict[str, str] = GRAPH["issue_types"]
UNITS: list[dict[str, Any]] = COMPANY["units"]
UNIT_BY_CODE: dict[str, dict[str, Any]] = {u["code"]: u for u in UNITS}

#: Steps that are not questions: the end of a track.
END_STEPS = frozenset({"review", "noted"})
#: The fields that hold rupees (``amount_at_least`` reads the largest of them).
AMOUNT_FIELDS = ("brib_amount", "fraud_amount", "coi_value")
PRIORITY_ORDER = ("critical", "high", "medium", "low")
_RANK = {p: i for i, p in enumerate(PRIORITY_ORDER)}


# ─── The graph ────────────────────────────────────────────────────────────────


def field(field_id: str) -> dict[str, Any] | None:
    return FIELDS.get(field_id)


def options(field_id: str) -> list[dict[str, str]]:
    """A choice field's options, ``[{id, label}]`` (``options_from`` resolved)."""
    f = FIELDS.get(field_id) or {}
    if "options" in f:
        return [{"id": o["id"], "label": o["label"]} for o in f["options"]]
    source = f.get("options_from")
    if source:
        return [{"id": o["id"], "label": o["label"]} for o in GRAPH[source]]
    return []


def option_label(field_id: str, option_id: str) -> str:
    return next((o["label"] for o in options(field_id) if o["id"] == option_id), option_id)


def is_set(value: Any) -> bool:
    """An answer is there: not missing, not empty."""
    return value not in (None, "", [], {})


def _context(track: str | None, answers: dict[str, Any]) -> dict[str, Any]:
    return {**answers, "track": track}


def _includes(answer: Any, values: list[Any]) -> bool:
    """The answer (an id, a list of ids, or a dict with a ``kind``) includes one of ``values``."""
    if not is_set(answer):
        return False
    if isinstance(answer, list):
        return any(a in values for a in answer)
    if isinstance(answer, dict):
        return answer.get("kind") in values or answer.get("unit_code") in values
    return answer in values


def _holds(cond: dict[str, list[Any]], ctx: dict[str, Any]) -> bool:
    return all(_includes(ctx.get(key), values) for key, values in cond.items())


def shown(field_id: str, track: str | None, answers: dict[str, Any]) -> bool:
    """A field's ``when`` holds and its ``unless`` does not."""
    f = FIELDS.get(field_id) or {}
    ctx = _context(track, answers)
    if (when := f.get("when")) and not _holds(when, ctx):
        return False
    return not ((unless := f.get("unless")) and _holds(unless, ctx))


def visible_steps(track: str | None, answers: dict[str, Any]) -> list[str]:
    """The steps of ``track``, ``@category`` replaced by the chosen category's
    questions, each dropped when its ``when`` fails or its ``unless`` holds."""
    if track not in TRACKS:
        return []
    out: list[str] = []
    for step in TRACKS[track]["steps"]:
        if step == "@category":
            cat = CATEGORIES.get(str(answers.get("category") or ""))
            out.extend(q for q in (cat["questions"] if cat else []) if shown(q, track, answers))
        elif shown(step, track, answers):
            out.append(step)
    return out


def answered(field_id: str, answers: dict[str, Any]) -> bool:
    """A field has an answer. ``people`` is answered with one person or an
    explicit "no one else"; any choice, "don't know" included, counts."""
    if field_id == "people":
        return bool(answers.get("people")) or bool(answers.get("people_none"))
    if field_id == "when":
        w = answers.get("when")
        return (isinstance(w, dict) and bool(w.get("kind"))) or (isinstance(w, str) and bool(w))
    return is_set(answers.get(field_id))


def missing(track: str | None, answers: dict[str, Any]) -> list[str]:
    """The visible required fields without an answer, in step order."""
    return [
        s
        for s in visible_steps(track, answers)
        if s not in END_STEPS and (FIELDS.get(s) or {}).get("required") and not answered(s, answers)
    ]


def ready(track: str | None, answers: dict[str, Any]) -> bool:
    """Ready for review: every visible required field has an answer."""
    return track in ("ethics", "danger") and not missing(track, answers)


def next_steps(
    track: str | None, answers: dict[str, Any], passed: set[str] | frozenset[str] = frozenset()
) -> list[str]:
    """The questions still to ask, in order: every visible step with no answer
    that was not passed over (an optional one they skipped or declined), with a
    ``detail_field`` (``reported_outcome``) right after the step it belongs to."""
    out: list[str] = []
    for s in visible_steps(track, answers):
        if s in END_STEPS:
            continue
        if not answered(s, answers) and s not in passed:
            out.append(s)
        detail = (FIELDS.get(s) or {}).get("detail_field")
        if (
            detail
            and answered(s, answers)
            and shown(detail, track, answers)
            and not answered(detail, answers)
            and detail not in passed
        ):
            out.append(detail)
    return out


# ─── Priority and routing ─────────────────────────────────────────────────────


def _rule_holds(cond: dict[str, Any], track: str | None, answers: dict[str, Any]) -> bool:
    ctx = _context(track, answers)
    for key, want in cond.items():
        if key == "amount_at_least":
            amounts = [int(answers[f]) for f in AMOUNT_FIELDS if _number(answers.get(f))]
            if not amounts or max(amounts) < int(want):
                return False
        elif key == "data_count_at_least":
            if not _number(answers.get("data_count")) or int(answers["data_count"]) < int(want):
                return False
        elif not _includes(ctx.get(key), list(want)):
            return False
    return True


def _number(value: Any) -> bool:
    return isinstance(value, (int, float)) and not isinstance(value, bool)


@dataclass(frozen=True)
class Triage:
    priority: str | None
    reasons: list[str]
    routing: list[str]
    routing_note: str | None


def priority(track: str | None, answers: dict[str, Any]) -> tuple[str | None, list[str]]:
    """The highest of the category's ``default_priority`` and every matching
    ``priority_rules`` entry, and the reasons at that level. Service and HR
    matters have none."""
    if track not in ("ethics", "danger"):
        return None, []
    cat = CATEGORIES.get(str(answers.get("category") or ""))
    matched = [r for r in GRAPH["priority_rules"] if _rule_holds(r["if"], track, answers)]
    levels = [r["priority"] for r in matched]
    if cat is not None:
        levels.append(cat["default_priority"])
    if not levels:
        return None, []
    best = min(levels, key=lambda p: _RANK[p])
    reasons = [r["reason"] for r in matched if r["priority"] == best]
    if not reasons and cat is not None:
        reasons = [f"{cat['short']} concerns are {best} by default"]
    return best, reasons


def routing(track: str | None, answers: dict[str, Any]) -> tuple[list[str], str | None]:
    """The category's teams, then each matching ``routing_rules`` addition,
    de-duplicated in order; the note of the first team."""
    if track not in ("ethics", "danger"):
        return [], None
    cat = CATEGORIES.get(str(answers.get("category") or ""))
    teams: list[str] = list(cat["routing"]) if cat else []
    for rule in GRAPH["routing_rules"]:
        if _rule_holds(rule["if"], track, answers):
            teams.extend(rule["add"])
    out = list(dict.fromkeys(teams))
    note = TEAMS.get(out[0], {}).get("note") if out else None
    return out, note


def triage(track: str | None, answers: dict[str, Any]) -> Triage:
    p, reasons = priority(track, answers)
    teams, note = routing(track, answers)
    return Triage(p, reasons, teams, note)


def team_label(team_id: str) -> str:
    return str(TEAMS.get(team_id, {}).get("label") or team_id)


# ─── Places ───────────────────────────────────────────────────────────────────

#: What people call a kind of unit.
_KIND_WORDS: dict[str, tuple[str, ...]] = {
    "corporate": ("office", "corporate", "head", "hq", "headquarters", "corporate office"),
    "factory": ("factory", "plant", "unit", "mill", "fabrication"),
    "warehouse": ("warehouse", "godown", "depot", "dc"),
    "ecom": ("website", "online", "app", "ecommerce", "e-commerce", "site"),
    "store": ("store", "shop", "showroom", "outlet", "branch"),
    "franchise": ("franchise", "store", "shop", "showroom", "outlet"),
    "vendor": ("vendor", "supplier", "mill", "mills"),
    "jobwork": ("jobwork", "job-work", "cmt", "workshop", "unit"),
    "logistics": ("logistics", "courier", "transport", "delivery"),
    "contractor": ("security", "housekeeping", "contractor"),
    "agency": ("agency", "manpower", "staffing", "contractor"),
}
#: Old and other names of cities.
_CITY_ALIASES = {
    "bangalore": "bengaluru",
    "bombay": "mumbai",
    "gurgaon": "gurugram",
    "madras": "chennai",
    "calcutta": "kolkata",
    "mysore": "mysuru",
    "cochin": "kochi",
    "vizag": "visakhapatnam",
    "poona": "pune",
    "baroda": "vadodara",
}
_STOP = frozenset(
    {"the", "a", "an", "at", "in", "on", "our", "your", "of", "near", "sutrava", "from", "to"}
    | {"by", "and", "it", "its"}
)


def _tokens(text: str) -> list[str]:
    words: list[str] = re.findall(r"[a-z0-9]+", text.lower().replace("'s", ""))
    return [_CITY_ALIASES.get(w, w) for w in words if w not in _STOP]


def _code_key(text: str) -> str:
    return re.sub(r"[^a-z0-9]", "", text.lower())


def find_units(query: str) -> list[dict[str, Any]]:
    """The units that best fit what was said ("Peenya factory" → FAC-PNY,
    "Indiranagar store" → ST-BLR-07, "st blr 07" → ST-BLR-07): one when it is
    clear, several when it is not, none when nothing fits."""
    key = _code_key(query)
    for u in UNITS:
        if key and key == _code_key(u["code"]):
            return [u]
    words = _tokens(query)
    if not words:
        return []
    scored: list[tuple[int, int, dict[str, Any]]] = []
    for u in UNITS:
        name = set(_tokens(u["name"]))
        city = set(_tokens(str(u.get("city") or "")))
        kind = set(_KIND_WORDS.get(u["kind"], ()))
        named = sum(1 for w in words if w in name and w not in kind)
        score = sum(
            (3 if w in name and w not in kind else 0)
            + (1 if w in city else 0)
            + (1 if w in kind else 0)
            for w in words
        )
        if score:
            scored.append((score, named, u))
    if not scored:
        return []
    top = max(s for s, _, _ in scored)
    best = [u for s, _, u in scored if s == top]
    return best


def unit_line(u: dict[str, Any]) -> str:
    return f"{u['code']} {u['name']}, {u.get('city', '')}".strip().rstrip(",")


# ─── The page's twin ──────────────────────────────────────────────────────────

_PERSON = {"kind": "subject", "role": "Line supervisor"}


def _cases() -> list[tuple[str, str, dict[str, Any]]]:
    """(name, track, answers): every rule the page must agree on, at least once."""
    base = {
        "description": "What happened, in the reporter's words.",
        "relationship": "employee_factory",
        "anonymity": "anonymous",
        "when": {"kind": "period", "start": "2026-09", "end": "2026-11"},
        "where": {"unit_code": "FAC-PNY"},
        "people": [_PERSON],
        "how_known": "saw",
        "reported_before": "no",
    }
    posh = {
        **base,
        "category": "posh",
        "issue_types": ["sexual_harassment"],
        "posh_role": "affected",
        "posh_relation": "manager",
        "posh_nature": ["verbal", "online"],
        "safe_now": "yes",
    }
    bribery = {
        **base,
        "category": "bribery",
        "issue_types": ["kickbacks"],
        "brib_direction": "employee_received",
        "brib_official": "no",
        "brib_form": ["cash"],
        "brib_amount": 150000,
    }
    return [
        ("nothing yet, ethics", "ethics", {}),
        ("ethics, no category yet", "ethics", {"description": "x", "relationship": "customer"}),
        ("posh, complete, affected person (how_known hidden)", "ethics", posh),
        ("posh, physical contact is high", "ethics", {**posh, "posh_nature": ["physical"]}),
        ("posh, not safe now is critical", "ethics", {**posh, "safe_now": "no"}),
        (
            "posh, witness, customer reporter (how_known shown, hr_head added)",
            "ethics",
            {**posh, "posh_role": "witness", "relationship": "customer", "how_known": None},
        ),
        ("posh, missing nature", "ethics", {k: v for k, v in posh.items() if k != "posh_nature"}),
        ("bribery, medium by default", "ethics", bribery),
        (
            "bribery, government official: high, legal added",
            "ethics",
            {**bribery, "brib_official": "yes"},
        ),
        ("bribery, 12 lakh: high by value", "ethics", {**bribery, "brib_amount": 1200000}),
        (
            "bribery, vendor reporter: supplier compliance added",
            "ethics",
            {**bribery, "relationship": "vendor"},
        ),
        (
            "fraud, 25 lakh expenses",
            "ethics",
            {
                **base,
                "category": "fraud",
                "issue_types": ["false_expense_claims"],
                "fraud_kind": ["expenses"],
                "fraud_amount": 2500000,
            },
        ),
        (
            "coi, vendor selection",
            "ethics",
            {
                **base,
                "category": "coi",
                "coi_relationship": "Brother-in-law owns the mill",
                "coi_decision": "vendor",
            },
        ),
        (
            "safety now with a serious injury: critical, hr_head added",
            "ethics",
            {
                **base,
                "category": "safety",
                "safety_now": "yes",
                "safety_hazard": ["machine"],
                "safety_injury": "serious",
            },
        ),
        (
            "safety now, nobody hurt: high",
            "ethics",
            {
                **base,
                "category": "safety",
                "safety_now": "yes",
                "safety_hazard": ["exits"],
                "safety_injury": "none",
            },
        ),
        (
            "danger track: critical, ehs added",
            "danger",
            {
                "description": "Fire on the cutting floor",
                "category": "safety",
                "safety_now": "yes",
                "safety_hazard": ["fire"],
            },
        ),
        ("danger track, no category yet", "danger", {"description": "Someone is hurt"}),
        (
            "labour, child labour: critical, ages asked",
            "ethics",
            {**base, "category": "labour", "labour_kind": ["child", "hours"]},
        ),
        (
            "labour, wages only: ages hidden",
            "ethics",
            {**base, "category": "labour", "labour_kind": ["wages"], "labour_workers": 40},
        ),
        (
            "harassment, discrimination asks the ground",
            "ethics",
            {**base, "category": "harassment", "har_kind": ["discrimination"]},
        ),
        (
            "harassment, assault: high",
            "ethics",
            {**base, "category": "harassment", "har_kind": ["assault"], "har_ground": None},
        ),
        (
            "data, employees' records, 1,200 people: high, hr_head added",
            "ethics",
            {
                **base,
                "category": "data",
                "data_whose": "employees",
                "data_what": ["hr"],
                "data_how": "Emailed to a personal address",
                "data_count": 1200,
            },
        ),
        (
            "data, UPSI: high, compliance officer added, count hidden",
            "ethics",
            {
                **base,
                "category": "data",
                "data_whose": "company",
                "data_what": ["upsi"],
                "data_how": "Shared in a chat group",
            },
        ),
        (
            "retaliation: high, retaliation_fear hidden",
            "ethics",
            {
                **base,
                "category": "retaliation",
                "ret_earlier": "Reported in August",
                "ret_action": ["transfer"],
            },
        ),
        (
            "reported before to HR: the outcome is asked inline",
            "ethics",
            {
                **base,
                "category": "product",
                "prod_kind": "tampered",
                "reported_before": "hr",
            },
        ),
        (
            "conduct, no one else involved, date unsure",
            "ethics",
            {
                **base,
                "category": "conduct",
                "conduct_kind": ["substance"],
                "people": [],
                "people_none": True,
                "when": {"kind": "unsure"},
            },
        ),
        ("service, delayed order", "service", {"service_kind": "delayed"}),
        ("service, store exchange asks the store", "service", {"service_kind": "exchange"}),
        ("hr, salary", "hr", {"hr_kind": "salary", "hr_unit": {"unit_code": "ST-BLR-07"}}),
    ]


def write_cases() -> Path:
    """Write ``data/rules_cases.json``: each input with the answers the rules
    give (the page's vitest runs the same inputs through ``rules.ts``)."""
    cases: list[dict[str, Any]] = []
    for name, track, raw in _cases():
        answers = {k: v for k, v in raw.items() if v is not None}
        t = triage(track, answers)
        cases.append(
            {
                "name": name,
                "track": track,
                "answers": answers,
                "steps": visible_steps(track, answers),
                "missing": missing(track, answers),
                "next": next_steps(track, answers),
                "ready": ready(track, answers),
                "priority": t.priority,
                "priority_reasons": t.reasons,
                "routing": t.routing,
                "routing_note": t.routing_note,
            }
        )
    doc = {
        "_about": (
            "Written by backend/intake.py write_cases() (test_ethics_e2e.py keeps it current). "
            "Each case is a track and the intake answers; steps, missing, next, ready, priority, "
            "priority_reasons, routing and routing_note are what the rules in CONTRACT.md give. "
            "frontend/src/intake/rules.ts must give the same."
        ),
        "cases": cases,
    }
    out = ROOT / "data" / "rules_cases.json"
    out.write_text(json.dumps(doc, indent=1, ensure_ascii=False) + "\n", encoding="utf-8")
    return out
