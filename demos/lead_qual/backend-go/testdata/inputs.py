"""What the lead_qual brain is asked, for ``python.json`` (see demos/bin/pytable.py)."""

from __future__ import annotations

import itertools
import random
from typing import Any

from pytable import around, call, idle, message, redial, say, texts, tool
from voqalize_demos._loaded.lead_qual import brain
from voqalize_demos.testing import Reply

FORM = {
    "name": "Rajesh",
    "phone": "9820012345",
    "state": "Rajasthan",
    "city": "Jaipur",
    "gold_weight": 40,
    "branch_name": "Auric MI Road",
    "branch_address": "12 MI Road, Jaipur",
}
ODD = {
    "name": None,
    "phone": 9820012345,
    "state": ["Goa"],
    "city": 1.0,
    "language": {"it's": True},
    "branch_name": False,
    "branch_address": {"line": 'MI "Road"', "pin": [302001, 2.50, 1e22, None]},
}

WEIGHTS_AND_LOANS: list[tuple[Any, Any]] = [
    (0.1 + 0.2, 3), (1e16, "3"), ("1e-5", 10_000), (-2, 10_000.0), (True, 10_001),
    ("20 grams", 50), (None, 50), (20, 2.5), (20, None), (20, "1,000"),
]  # fmt: skip
WEIGHTS_AND_RUPEES: list[tuple[Any, Any]] = [
    (0, 0), (-0.5, 1e22), ("20.5", "200000"), (None, None), (1e-7, 123456789012.345), ("twenty", 1),
]  # fmt: skip
LOAN = "loan_amount_thousands"
CALLS = [
    call(
        tool(
            "check_eligibility", is_jewellery=True, gold_weight_grams=40, loan_amount_thousands=200
        ),
        tool(
            "check_eligibility",
            is_jewellery=True,
            gold_weight_grams=20.5,
            loan_amount_thousands=2,
            tenure_months=None,
        ),
        # The model's types are read leniently.
        tool(
            "check_eligibility",
            is_jewellery="yes",
            gold_weight_grams="7",
            loan_amount_thousands=50.0,
            tenure_months="13",
        ),
        tool("check_eligibility", is_jewellery=False),
        tool("end_call", outcome="ineligible"),
        tool("switch_language", language="Klingon"),
        tool("end_call", outcome="lost"),
        message("ui-event", {"event": "opened", "payload": {}}),
        idle(1),
        say("हाँ?", Reply("जी।")),
        init=FORM,
    ),
    # Every language, by switching, and its goodbye when the model said none.
    call(
        *itertools.chain.from_iterable(
            (tool("switch_language", language=name), tool("end_call", outcome=outcome))
            for name, outcome in zip(
                brain._LANG_BY_NAME, itertools.cycle(brain.Outcome.__args__), strict=False
            )
        ),
        init=FORM,
    ),
    # Every value of the record, and a form with nothing in it.
    call(
        *(tool("end_call", outcome="qualified", gold_form=v) for v in brain.GoldForm.__args__),
        *(tool("end_call", outcome="other", timeline=v) for v in brain.Timeline.__args__),
        *(
            tool("end_call", outcome="qualified", preferred_next_step=v)
            for v in brain.NextStep.__args__
        ),
        tool(
            "end_call",
            outcome="qualified",
            gold_form="mixed",
            gold_weight_grams=20.5,
            loan_amount_inr=200000,
            loan_purpose="",
            timeline="exploring",
            preferred_next_step="home_visit",
        ),
    ),
    call(tool("end_call", outcome="qualified", loan_purpose="wedding"), init=ODD),
    # Numbers a model writes in another way, and what is no number.
    call(
        *(
            tool("check_eligibility", is_jewellery=True, gold_weight_grams=grams, **{LOAN: loan})
            for grams, loan in WEIGHTS_AND_LOANS
        ),
        *(
            tool("end_call", outcome="other", gold_weight_grams=grams, loan_amount_inr=rupees)
            for grams, rupees in WEIGHTS_AND_RUPEES
        ),
        tool("end_call", outcome="Qualified"),
        tool("end_call", outcome="other", gold_form="", timeline=None),
        tool("switch_language", language=" Tamil"),
        tool("switch_language", language="Tamil"),
        tool("end_call", outcome="other"),
        # A new brain reads the form again: the switch is forgotten.
        redial(),
        tool("end_call", outcome="other", loan_purpose='It\'s "mine"\n\\ ढ़'),
        init={**FORM, "state": "Kerala"},
    ),
    # A field that is null reads "None", and one that is missing reads nothing.
    call(
        tool("end_call", outcome="qualified"),
        init={"name": "", "phone": 0, "state": None, "branch_name": [], "branch_address": {}},
    ),
    # Every opening.
    *(call(init={"language": name, "state": "Goa"}) for name in brain._LANG_BY_NAME),
]

CHOICES = ["", None, "Hindi", " Tamil\n", "\x1cTamil\x1f", "tamil", "ta", 0, ["Tamil"]]
STATES = [*brain._STATE_LANG, "", None, "goa", " Goa", "Rajasthan", 7]


def tables() -> dict[str, Any]:
    forms: list[dict[str, Any]] = [
        {},
        *({"language": c} for c in CHOICES),
        *({"language": c, "state": s} for c in CHOICES for s in STATES),
    ]
    questions = [
        *itertools.product(
            (True,), (20,), (-1, 0, 2, 3, 9999, 10000, 10001, 10**17), (None, -3, 0, 2, 3, 12, 13)
        ),
        *itertools.product((True, False), (0, 0.1, 1e-5, 1e16), (3, 10001), (None, 13)),
    ]
    return {
        "languages": [
            {"form": form, "language": brain._resolve_initial_language(form)} for form in forms
        ],
        "eligibility": [
            {
                "is_jewellery": jewellery,
                "gold_weight_grams": grams,
                "loan_amount_thousands": loan,
                "tenure_months": tenure,
                "verdict": str(
                    brain._check_gold_eligibility(jewellery, float(grams), loan, tenure)
                ),
            }
            for jewellery, grams, loan, tenure in questions
        ],
    }


def edges() -> dict[str, list[Any]]:
    rng = random.Random(7)
    names = texts(rng, brain._LANG_BY_NAME, 450)
    states = texts(rng, brain._STATE_LANG, 350)
    forms = [
        *({"language": n} for n in names),
        *({"state": s} for s in states),
        # The choice wins, but for one she does not speak.
        *({"language": rng.choice(names), "state": rng.choice(states)} for _ in range(100)),
    ]

    loans = [n for n in around(3, 10_000, 10**12) if isinstance(n, int)]
    months = [None, *(n for n in around(3, 12, 10**12) if isinstance(n, int))]
    grams = [
        *(float(n) for n in around(20, 1e16, 1e-4)),
        *(rng.uniform(0, 100) for _ in range(40)),
        *(round(rng.uniform(0, 1000), 2) for _ in range(20)),
        0.1 + 0.2, 1e22, 1e-5, 9999999999999998.0, 5e-324, 1.7976931348623157e308,
    ]  # fmt: skip
    asked: list[tuple[bool, float, int, int | None]] = [
        *((True, 20.0, loan, month) for loan in loans for month in months),
        *((False, 20.0, loan, month) for loan in (2, 3, 10_001) for month in (2, 3, 13)),
        *((True, g, 3, None) for g in grams),
    ]
    return {
        "language": [[form, brain._resolve_initial_language(form)] for form in forms],
        "eligibility": [[*a, str(brain._check_gold_eligibility(*a))] for a in asked],
    }
