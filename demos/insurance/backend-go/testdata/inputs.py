"""What the insurance brain is asked, for ``python.json`` (see demos/bin/pytable.py)."""

# ruff: noqa: RUF001 - digits of other scripts are part of what this asks about.

from __future__ import annotations

import json
import random
from datetime import date
from typing import Any

from pytable import (
    MOMENTS,
    Call,
    Step,
    around,
    at,
    call,
    idle,
    message,
    redial,
    say,
    texts,
    tool,
)
from voqalize_demos._loaded.insurance import (
    amounts,
    brain,
    claims,
    persona,
    policies,
    quotes,
    rating,
    store,
)
from voqalize_demos.testing import Reply

# Now is Tuesday 8 December 2026, 10:30 in India.
CLAIM: dict[str, Any] = {"landing": "/claim"}
HINDI: dict[str, Any] = {"lang": "hi"}
BANK: dict[str, str] = {
    "account_holder": "Rohan Kulkarni",
    "bank_name": "Meridian Bank",
    "account_number": "50100417234821",
    "ifsc": "mrdn 0000417",
}
MOTOR: dict[str, str] = {
    "incident_kind": "vandalism",
    "incident_date": "2026-12-01",
    "incident_time": "9:30",
    "incident_city": "Pune",
    "incident_location": "Baner Road",
    "description": "Scratched",
    "vehicle_drivable": "yes",
    "police_reported": "no",
    "garage_id": "Baner AutoCare Works",
    "vehicle_location": "at home",
}
HEALTH: dict[str, str] = {
    "patient_member": "Meera Kulkarni",
    "claim_mode": "reimbursement",
    "hospital_id": "other",
    "hospital_other_name": "Sahyog, Nashik",
    "admission_date": "2026-11-05",
    "ailment": "Dengue",
    "treatment_kind": "medical",
    "treating_doctor": "Dr Niharika",
    "claim_amount": "48,250",
}
CAR: dict[str, str] = {
    "vehicle_class": "SUV",
    "fuel": "diesel",
    "registration_year": "2022",
    "ex_showroom": "14.5 lakh",
    "city": "Pune",
    "claim_free_years": "2",
}


def listed(fields: dict[str, str]) -> list[dict[str, str]]:
    return [{"field": f, "value": v} for f, v in fields.items()]


def event(name: str, payload: dict[str, Any], *replies: Reply) -> Step:
    return message("ui-event", {"event": name, "payload": payload}, *replies)


def changed(name: str, by: str | None = "visitor", /, **data: Any) -> Step:
    """The page reports a change of its state."""
    who = {"by": by} if by else {}
    return event("stage_event", {"name": name, **who, "data": data})


def answered(ref: int, move: str, outcome: str, **more: Any) -> Step:
    """The page says what became of the brain's ref-th move."""
    return event("stage_result", {"call_ref": f"c{ref}", "move": move, "outcome": outcome, **more})


def hello(url: str | None) -> Step:
    page = {} if url is None else {"url": url}
    return event("stage_hello", {"runtime": "1", "contract": 1, **page})


def quote(product: str, answers: dict[str, str] | None = None, /, **more: Any) -> Step:
    return tool("update_quote", product=product, answers=listed(answers or {}), **more)


def fill(**fields: str) -> Step:
    return tool("fill_claim", answers=listed(fields))


def start(kind: str, policy: str | None = None, /, **fields: str) -> Step:
    more: dict[str, Any] = {"answers": listed(fields)} if fields else {}
    if policy is not None:
        more["policy_id"] = policy
    return tool("start_claim", claim_type=kind, **more)


def section(name: str) -> Step:
    return tool("show_claim_section", section=name)


def toggle(language: Any, by: str | None = "visitor") -> Step:
    return changed("site.language_chosen", by, language=language)


def uploaded(*documents: str, field: str | None = None) -> Step:
    return changed(
        "claim.document_uploaded", field=field or documents[-1], documents=list(documents)
    )


HM = say("Hm.")

CALLS: list[Call] = [
    # The quote of each product: what is asked, what is refused, the add-ons.
    call(
        quote("car"),
        quote("car", CAR),
        quote("car", addons_on=["engine_protect", "rsa", "sunroof", "it's", "rsa"]),
        quote("car", addons_off=["rsa", "pa_owner", "pa_owner", "sunroof"]),
        quote("car", {"registration_year": "2019"}, addons_on=["zero_dep", "return_to_invoice"]),
        quote("car", {"registration_year": "2024"}, addons_on=["zero_dep", "ncb_protect"]),
        quote("car", {"registration_year": "2015", "claim_free_years": "none, 0"}),
        quote("car", {"fuel": "Electric", "voluntary_deductible": "five thousand"}),
        quote("car", {"claim_free_years": "eight, so 8", "voluntary_deductible": "₹2,500"}),
        quote(
            "car",
            {
                "vehicle_class": "lorry",
                "fuel": " ",
                "registration_year": "1999",
                "ex_showroom": "5 crore",
                "city": "Timbuktu",
                "claim_free_years": "many",
                "make_model": " Tarang's Vega ",
                "colour": "red",
            },
        ),
        quote("car", {"registration_year": "२०२०", "ex_showroom": "no idea"}),
        quote("car", {"registration_year": "2027", "ex_showroom": "2 lakh"}),
        quote("car", {"ex_showroom": "9" * 330}),
        quote("car", {"voluntary_deductible": "9" * 330}),
        HM,
        init={"landing": "/quote/car"},
    ),
    call(
        quote("bike", {"bike_type": "scooter", "engine_cc": "Up to 150 cc"}),
        quote("bike", {"registration_year": "2026", "ex_showroom": "95k", "claim_free_years": "0"}),
        quote("bike", {"city": "Kochi"}),
        quote("bike", {"engine_cc": "above", "fuel": "electric"}, addons_on=["zero_dep"]),
        quote("bike", {"engine_cc": "150_350", "registration_year": "2018"}),
        quote(
            "travel",
            {"region": "Asia", "trip_days": "9", "travellers": "3 of us", "eldest_age": "38"},
        ),
        quote("travel", {"plan": "Plus"}, addons_on=["trip_cancellation", "adventure_sports"]),
        quote("travel", {"region": "worldwide", "trip_days": "91", "eldest_age": "78"}),
        quote("travel", {"travellers": "1", "trip_days": "1", "region": "asia"}),
        init={"landing": "/quote"},
    ),
    call(
        quote("health", {"cover_type": "family", "adults": "2", "eldest_age": "38"}),
        quote("health", {"sum_insured": "ten lakh", "city": "pune", "pre_existing": "yes"}),
        quote("health", {"voluntary_copay": "10%"}, addons_on=["maternity", "critical_illness"]),
        quote("health", {"cover_type": "individual"}),
        quote("health", {"adults": "1", "children": "0", "eldest_age": "52", "city": "Nagpur"}),
        quote("health", {"adults": "3"}, addons_on=["maternity", "opd_cover", "room_rent_waiver"]),
        quote("term", {"age": "38", "gender": "male", "smoker": "no", "cover_amount": "1.5 crore"}),
        quote("term", {"cover_till_age": "65"}, addons_on=["critical_illness_rider"]),
        quote("term", {"age": "58"}),
        quote("term", {"age": "45", "gender": "female", "smoker": "yes", "cover_till_age": "75"}),
        quote("term", {"cover_amount": "1 crore"}, addons_on=["waiver_of_premium"]),
        quote("term", {"cover_amount": "fifty lakh"}),
        init={"landing": "/insurance/health/x"},
    ),
    call(
        quote("home", {"ownership": "owner", "property_type": "apartment", "building_age": "8"}),
        quote(
            "home", {"building_value": "65 lakh", "contents_value": "8 lakh", "city": "Bangalore"}
        ),
        quote("home", {"security_system": "yes"}, addons_on=["earthquake", "rent_loss"]),
        quote("home", {"building_age": "26", "property_type": "independent house"}),
        quote("home", {"ownership": "tenant"}),
        quote("home", {"building_value": "0", "city": "indore"}, addons_on=["valuables"]),
        quote("home", {"building_value": "paune 0", "contents_value": "zero"}),
        quote("car"),
        tool("open_policy", policy_id="home-2026"),
        quote("car", {"vehicle_class": "sedan"}),
        init=HINDI | {"landing": "https://x.example/demos/insurance/quote/home/"},
    ),
    # A turn that speaks before its tool, after it, or not at all; and moves twice.
    call(
        say("Quote.", Reply("Here.", calls=(("update_quote", {"product": "car"}),)), Reply("")),
        say("Quote.", Reply(calls=(("update_quote", {"product": "bike"}),)), Reply("Which one?")),
        say("Go.", Reply("Off we go.", calls=(("go_to", {"page": "claim"}),)), Reply("")),
        say("Go.", Reply("Off we go.", calls=(("go_to", {"page": "home"}),)), Reply("What now?")),
        say(
            "Mark and go.",
            Reply(
                calls=(
                    ("go_to", {"page": "quote"}),
                    ("update_quote", {"product": "car"}),
                    ("open_policy", {"policy_id": "car-2026"}),
                )
            ),
        ),
        say("Open it.", Reply("I'm opening your policy now. It's \"here\".")),
        say("Well?", Reply("Taking you to the review! Shall I be opening the quote?")),
        HM,
    ),
    # The policies.
    call(
        tool("search_policy", question="Am I covered if my engine floods?"),
        tool("search_policy", question="Is a cataract surgery covered?", policy_id="health-2026"),
        tool("search_policy", question="earthquake", policy_id="travel-2026"),
        tool("search_policy", question="dragons", policy_id="car-2026"),
        tool("search_policy", question="dragons"),
        tool("search_policy", question="Am I covered?", policy_id="boat-2026"),
        tool("search_policy", question="THEFT of a parked càr", policy_id=None),
        tool("mark_clause", policy_id="car-2026", clause_id="2.3", verdict="covered"),
        tool("mark_clause", policy_id="car-2026", clause_id="99", verdict="depends"),
        tool("mark_clause", policy_id="boat's", clause_id="1", verdict="not_covered"),
        tool("mark_clause", policy_id="car-2026", clause_id="2.3", verdict="maybe"),
        *(tool("open_policy", policy_id=pid) for pid in store.POLICIES),
        tool("open_policy", policy_id="health-2026", section="s3"),
        tool("open_policy", policy_id="health-2026", section=""),
        tool("open_policy", policy_id="boat"),
        changed("policy.viewed", policy_id="travel-2026", section="s1"),
        changed("policy.viewed", None),
        changed("policy.viewed", "agent", policy_id="car-2026"),
        HM,
        init={"landing": "/my-policies"},
    ),
    # Every page, and those there are not.
    call(
        *(tool("go_to", page=page) for page in store.pages()),
        *(tool("go_to", page=page) for page in ("", "/", "/claim/", "quote/boat", "it's")),
        *(
            hello(url)
            for url in (
                None,
                "",
                "https://x.example/demos/insurance/quote/car",
                "https://x.example/demos/insurance/insurance/home?x=1",
                "https://x.example/demos/insurance",
                "/demos/insurance/my-policies/car-2026/",
                "/claimed",
                "/quotes",
                "/nowhere/quote",
            )
        ),
        HM,
        quote("home"),
    ),
    *(
        call(HM, quote("car"), init=init)
        for init in (
            {},
            {"landing": None, "lang": None},
            {"landing": 7, "lang": 7},
            {"lang": " HI-in ", "landing": "/insurance/car"},
            {"lang": "hindi", "landing": "/my-policies/"},
            {"lang": "fr", "landing": "quote"},
            {"lang": "h", "landing": "/demos/insurance/claim/demos/insurance/quote"},
        )
    ),
    # A motor claim, to its end.
    call(
        tool("fill_claim", answers=[]),
        tool("review_claim"),
        start("motor"),
        start("motor", "health-2026"),
        start("motor", ""),
        start("motor", incident_kind="accident"),
        start("motor", "car-2026"),
        fill(),
        fill(driver_name="Asha", driver_is_policyholder="Someone else was"),
        fill(incident_kind="fire", garage_other_name="Raju, Aundh"),
        fill(garage_id="other", garage_other_name="Raju, Aundh"),
        fill(incident_kind="accident", other_vehicle_number="MH 12", other_party_involved="Yes"),
        fill(other_vehicle_number="MH 12", injuries="No one", colour="red", ailment="flu"),
        fill(estimate_amount="around 25 thousand"),
        fill(estimate_amount="ten to twenty thousand"),
        fill(estimate_amount="499"),
        fill(estimate_amount="500"),
        fill(estimate_amount="12.5 crore"),
        fill(estimate_amount="10 crore", incident_city="Pune"),
        fill(estimate_amount="dunno", incident_city="Pune"),
        fill(estimate_amount="it is too large", incident_city="Pune"),
        fill(estimate_amount="5", incident_kind="it is too odd"),
        fill(estimate_amount="9" * 330),
        fill(incident_kind="theft"),
        section("driver"),
        section("incident"),
        section("documents"),
        section("review"),
        section("kitchen's"),
        tool("review_claim"),
        init=CLAIM,
    ),
    call(
        fill(incident_date="2026-12-01"),
        start("motor", "bike-2026", incident_date="2026-12-08"),
        *(
            fill(incident_date=value)
            for value in (
                "2026-12-08",
                "2026-12-09",
                "2026-02-30",
                "0000-01-01",
                "0202-01-05",
                "२०२६-०१-०५",
                "5 November",
                " 2026-11-05\n",
                "",
            )
        ),
        *(
            fill(incident_time=value)
            for value in ("9:05", "09:05", "24:00", "23:59", "19:60", "9.30", "९:३०", "7:5")
        ),
        *(
            fill(ifsc=value)
            for value in ("MRDN0000417", "mrdn 0000 417", "MRDN1000417", "ﬁdn0000417", "X", "ı")
        ),
        *(
            fill(garage_id=value)
            for value in ("OTHER", "aundh motor", "g-wakad-wheelhouse", "garage", "nobody's")
        ),
        init=CLAIM,
    ),
    call(
        start("motor", "car-2026", **MOTOR),
        section("bank"),
        fill(account_holder="Rohan Kulkarni"),
        fill(bank_name="Meridian Bank"),
        fill(**BANK),
        fill(incident_kind="glass"),
        fill(driver_is_policyholder="yes", driver_licence="MH12"),
        fill(police_reported="yes"),
        fill(police_station="Baner", fir_number="412"),
        section("documents"),
        section("police"),
        uploaded("rc_copy"),
        idle(1),
        answered(1, "claim.start", "applied"),
        answered(40, "claim.review", "refused"),
        uploaded("rc_copy", "damage_photos", "driving_licence", "fir_copy"),
        idle(1),
        section("documents"),
        tool("review_claim"),
        fill(description="Broken glass"),
        changed("claim.submitted", reference="CLM-M-1"),
        idle(1, Reply("Thank you. It is CLM-M-1.")),
        idle(1),
        HM,
        init=CLAIM,
    ),
    # A health claim, in both languages.
    *(
        call(
            start("health"),
            start("health", None, patient_member="aarav"),
            start("health", "health-2026", **HEALTH),
            fill(claim_amount="1.5"),
            fill(claim_amount="1,000"),
            fill(claim_amount="99,750"),
            fill(claim_amount="डेढ़ लाख", discharge_date="2026-11-07"),
            fill(claim_amount="one point two five lakh", ailment=" "),
            fill(incident_kind="fire"),
            section("treatment"),
            fill(**BANK),
            uploaded("id_proof"),
            changed("claim.submitted", None, reference="CLM-H-1"),
            idle(1),
            idle(1, Reply("धन्यवाद।")),
            fill(claim_mode="cashless"),
            uploaded("id_proof", field="reports"),
            idle(1),
            changed("claim.submitted"),
            idle(1, Reply("Done.")),
            start("motor", "car-2026"),
            start("health", "health-2026"),
            init=CLAIM | init,
        )
        for init in ({}, HINDI)
    ),
    # Another kind of claim, and back: the first one's answers and uploads are gone.
    call(
        start("motor", "car-2026"),
        uploaded("rc_copy"),
        section("documents"),
        start("health"),
        changed("claim.submitted", reference="CLM-H-2"),
        idle(1, Reply("Thank you.")),
        HM,
        start("motor", "car-2026"),
        section("documents"),
        init=CLAIM,
    ),
    # The review opened with no claim, and is refused when there is one.
    call(
        section("documents"),
        start("motor", "car-2026"),
        answered(2, "claim.review", "refused"),
        idle(1, Reply("It needs more.")),
        HM,
        init=CLAIM,
    ),
    # What the customer does by hand.
    call(
        changed("claim.changed", None, claim_type="boat", policy_id="car-2026"),
        changed("claim.changed", claim_type="motor", field="incident_kind"),
        changed(
            "claim.changed",
            policy_id="bike-2026",
            field="incident_kind",
            filled=["policy_id", "incident_kind", "incident_date"],
            missing=["incident_time"],
        ),
        changed("claim.changed", "agent", field="x", filled=None, missing=None),
        HM,
        section("incident"),
        section("garage"),
        tool("review_claim"),
        fill(incident_time="10:00"),
        changed("claim.changed", filled=[]),
        fill(incident_time="10:00"),
        changed("claim.changed", claim_type="motor", policy_id="", filled=["incident_kind"]),
        changed("claim.changed", claim_type="health", policy_id="health-2026", field="policy_id"),
        fill(patient_member="Rohan Kulkarni"),
        changed("claim.document_uploaded", documents=None),
        changed("claim.document_uploaded", "agent", field="id_proof", documents=["id_proof"]),
        HM,
        init=CLAIM,
    ),
    call(
        changed(
            "quote.changed",
            product="car",
            field="fuel",
            answers=[
                *listed({"vehicle_class": "suv", "fuel": "", "registration_year": "2022"}),
                {"field": "ex_showroom", "value": 1450000},
                {"field": "city", "value": None},
                "odd",
            ],
            addons=["rsa"],
            missing=["fuel"],
            total=None,
        ),
        changed("quote.changed", product="car", total=31395, addons=[], answers=None),
        changed("quote.changed", None, product="car", field="fuel", total=1234567.5),
        changed("quote.changed", "agent", product="bike", field="fuel", addons=["rsa"]),
        changed("quote.changed", product="boat", total=-1234),
        changed("quote.changed", total="many"),
        HM,
        quote("bike"),
        quote("car", {"fuel": "cng", "city": "Delhi", "claim_free_years": "1"}),
        changed("page.exploded", why="?"),
        event(
            "stage_progress", {"call_ref": "c1", "move": "quote.open", "phase": "loading", "ms": 9}
        ),
        event("confetti", {}),
        message("client-message", {"t": "x", "d": 1}),
        HM,
    ),
    # A section and an upload before there is a claim.
    call(
        section("documents"),
        section("driver"),
        section("policy"),
        uploaded("rc_copy"),
        idle(1),
        changed("claim.submitted", field="x"),
        idle(2, Reply("Thanks.")),
        idle(2),
        HM,
    ),
    # Moves that did not land.
    call(
        tool("go_to", page="quote"),
        answered(1, "site.go", "applied"),
        answered(1, "site.go", "refused"),
        tool("go_to", page="quote"),
        answered(2, "site.go", "refused", moved=True),
        answered(2, "site.go", "partial"),
        tool("go_to", page="quote"),
        answered(3, "site.go", "undone", detail="They went back"),
        tool("go_to", page="quote"),
        answered(4, "site.go", "unknown", detail="?"),
        tool("go_to", page="quote"),
        answered(
            5,
            "site.go",
            "refused",
            refused=[
                {"arg": "page", "why": "no link", "options": ["a", "b"]},
                {"arg": "x", "why": "y"},
            ],
        ),
        idle(1, Reply("It did not open.")),
        tool("go_to", page="quote"),
        answered(
            6, "site.go", "failed", detail="it did not load", refused=[{"arg": "x", "why": "y"}]
        ),
        idle(1),
        tool("go_to", page="quote"),
        answered(7, "site.go", "failed"),
        HM,
        idle(1),
        answered(8, "site.go", "splendid"),
        quote("car", {"fuel": "diesel"}),
        answered(9, "quote.fill", "refused", detail="no builder"),
        answered(8, "claim.review", "refused", detail="no builder"),
        HM,
    ),
    call(
        start("motor", "car-2026", **MOTOR, **BANK),
        answered(16, "claim.section", "applied"),
        tool("review_claim"),
        uploaded("rc_copy", "damage_photos"),
        answered(18, "claim.review", "refused", detail="photos are missing"),
        idle(1),
        idle(1, Reply("Please add the photos.")),
        uploaded("rc_copy", "damage_photos"),
        uploaded("rc_copy"),
        answered(19, "claim.review", "refused"),
        idle(1),
        HM,
        init=CLAIM,
    ),
    # Languages.
    call(
        tool("set_language", language="en"),
        tool("set_language", language="hi"),
        tool("set_language", language="hi"),
        tool("set_language", language="Hindi"),
        say("How much?", Reply(chunks=("कवर ₹1", ".25 करो", "ड़ का, 99.75 ", "लाख।"))),
        say("How much?", Reply("₹13.6 लाख।")),
        toggle("hi"),
        toggle("en", "agent"),
        toggle("en", None),
        idle(1),
        toggle("en"),
        toggle("fr"),
        toggle(None),
        toggle("hi"),
        toggle("en"),
        idle(1),
        say("How much?", Reply(chunks=("It is 1.5 la", "kh, 2,500 crore, ", "and ₹5"))),
        say("How much?", Reply("₹1.25 crore or 1.25 crore. 1,50,000")),
        say(
            "Hindi.",
            Reply(calls=(("set_language", {"language": "hi"}), ("go_to", {"page": "claim"}))),
            Reply("1.5 lakh. ठीक है।"),
        ),
        HM,
    ),
    *(
        call(say(text, Reply("1.5 lakh.")), HM)
        for text in (
            "Mera naam kya hai?",
            "hai hai hai",
            "Chai ka cup",
            "aapka naam",
            "KYA HAI",
            "kya_hai kya-hai",
            "हाँ",
            "I said ।",
            "se \u0301ki",
        )
    ),
    call(say("मेरी गाड़ी।", Reply("ठीक है।")), start("motor"), say("English please."), init=CLAIM),
    # What waits for a quiet spell is dropped when the customer speaks.
    call(toggle("hi"), HM, idle(1), changed("claim.submitted", reference="R"), HM, idle(1)),
    call(
        changed("claim.submitted", reference="R"),
        toggle("hi"),
        idle(1),
        idle(1, Reply("आपका रेफ़रेंस R है।")),
        idle(1),
    ),
    call(
        say("Claim.", Reply(calls=(("start_claim", {"claim_type": "motor"}),)), Reply(error="no")),
        idle(1),
        HM,
    ),
    # A socket that drops, once in a call. After a second drop the Python brain sends its
    # moves to the socket of the first, and the page gets none; see redial_test.go.
    call(
        start("health", "health-2026", patient_member="aarav"),
        toggle("hi"),
        redial(),
        idle(1),
        fill(claim_mode="cashless"),
        say("What did I say?", Reply("आरव।")),
        init=CLAIM,
    ),
    call(
        quote("car", CAR),
        hello("/my-policies"),
        redial(),
        quote("car", addons_on=["rsa"]),
        HM,
        init={"landing": "/quote"},
    ),
    call(redial(), HM, init=HINDI | CLAIM),
]


def random_quotes() -> list[Any]:
    """Quotes with every field filled in, or most, and what they come to."""
    rng = random.Random(1)
    rows: list[Any] = []
    for product, spec in rating.PRODUCTS.items():
        for _ in range(150):
            answers: dict[str, str] = {}
            for f in spec["fields"]:
                if rng.random() < 0.02:
                    continue
                if options := quotes.field_options(f):
                    answers[f["id"]] = rng.choice(options)[0]
                elif f["type"] != "text":
                    answers[f["id"]] = str(rng.randint(f["min"], f["max"]))
            if answers.get("cover_type") == "individual" and rng.random() < 0.8:
                answers |= {"adults": "1", "children": "0"}
            if answers.get("ownership") == "tenant" and rng.random() < 0.8:
                answers["building_value"] = "0"
            addons = [a["id"] for a in spec["addons"] if rng.random() < 0.6]
            rng.shuffle(addons)
            q = rating.quote(product, answers, addons)
            rows.append([product, answers, addons, json.dumps(q.as_json(), ensure_ascii=False)])
    return rows


def searches() -> list[Any]:
    """Questions out of the words of the policies, and the clauses they find."""
    rng = random.Random(2)
    text = " ".join(
        f"{c['title']} {c['text']} {c['plain']} {' '.join(c['tags'])}"
        for pid in store.POLICIES
        for _, c in store.clauses(pid)
    ).split()
    asked = [
        "",
        "me",
        "Ünïcode ﬁre",
        "flood's",
        "गाड़ी चोरी",
        "THEFTS stolen _",
        "bus uses useds",
        *(" ".join(rng.choices(text, k=rng.randint(1, 7))) for _ in range(250)),
    ]
    return [
        [
            q,
            " ".join(policies.terms(q)),
            pid or "",
            " ".join(f"{p}:{c['id']}" for p, _, c, _ in policies.search(q, pid)),
        ]
        for q in asked
        for pid in (None, rng.choice(list(store.POLICIES)))
    ]


def readings() -> list[Any]:
    """What each field of each form makes of the same few answers."""
    said = [
        "yes",
        "No",
        "two",
        "3",
        "-4",
        "10 lakh",
        "Pune",
        "other",
        "accident",
        "2026-12-01",
        "\u0130",
    ]
    rows: list[Any] = []
    for product, spec in rating.PRODUCTS.items():
        for f in spec["fields"]:
            for text in said:
                value, why = quotes.normalise(product, f["id"], text)
                rows.append([product, f["id"], text, value or "", why])
    for kind in claims.TYPES:
        state = claims.ClaimState()
        state.start(kind, None)
        for name, value in (MOTOR if kind == "motor" else HEALTH).items():
            state.values[name] = value
        for field in [*claims.FIELDS, "colour"]:
            for text in said:
                value, why = claims.normalise(field, text, state, date(2026, 12, 8))
                rows.append([f"{kind} claim", field, text, value or "", why])
    return rows


def tables() -> dict[str, Any]:
    return {
        "quotes": random_quotes(),
        "searches": searches(),
        "readings": readings(),
        "rupees": [
            [n, rating.inr(n)]
            for n in (
                0,
                0.4,
                0.5,
                1.5,
                2.5,
                999.5,
                1000,
                99999,
                100000,
                1234567.49,
                12345678,
                -1.5,
                -0.2,
            )
        ],
        "hindi": [
            [brain.sounds_hindi(f"{a} {b}"), f"{a} {b}"]
            for a in sorted(brain._HINDI_WORDS)
            for b in ("cup", "Hai", "KI,", a, "ki2")
        ],
        "languages": [
            [tag, persona.language_of(tag)]
            for tag in ("hi", "HI", " hi", "hin", "h", "", "en", "english", "\u0130n", "fr", "hi\n")
        ],
        "motor": MOTOR,
        "health": HEALTH,
    }


# ─── The edges ───────────────────────────────────────────────────────────────

#: Amounts as a customer says them, with ड़ and ढ़ as one character and as two.
AMOUNTS = (
    "\u0921\u0947\u095d लाख",  # डेढ़ लाख
    "साढ\u093cे तीन लाख",
    "ढाई हज\u093cार",
    "दो करो\u095c",
    "about 1.5 lakh",
    "₹1,50,000",
    "1 to 1.5 lakh",
    "15k",
)


def premiums() -> list[list[Any]]:
    """One number at a time over all it may be, or at its limits and beside them, with every
    add-on: what it comes to, what is refused, and why an add-on is not to be had."""
    rows: list[list[Any]] = []
    done: set[tuple[str, str]] = set()
    for product, answers, _ in rating.CASES:
        spec = rating.PRODUCTS[product]
        addons = [a["id"] for a in spec["addons"]]
        for f in spec["fields"]:
            if f["type"] not in ("integer", "money") or (product, f["id"]) in done:
                continue
            if rating.quote(product, answers, addons).error:
                continue
            done.add((product, f["id"]))
            low, high = f["min"], f["max"]
            values = range(low, high + 1)
            if len(values) > 100:
                values = [n for n in around(low, high) if isinstance(n, int) and low <= n <= high]
            for n in values:
                asked = answers | {f["id"]: str(n)}
                q = rating.quote(product, asked, addons)
                rows.append([product, asked, addons, q.net, q.total, q.error, q.unavailable])
    # The eldest of two adults on one cover, for whom maternity ends.
    couple = {"cover_type": "family_floater", "adults": "2", "children": "0"}
    health = next(a for p, a, _ in rating.CASES if p == "health") | couple
    for age in (18, 44, 45, 46):
        asked = health | {"eldest_age": str(age)}
        q = rating.quote("health", asked, ["maternity"])
        rows.append(["health", asked, ["maternity"], q.net, q.total, q.error, q.unavailable])
    # The years a term cover runs: one less than the fewest, the fewest, and one more.
    term = next(a for p, a, _ in rating.CASES if p == "term")
    fewest = rating.PRODUCTS["term"]["tables"]["min_term_years"]
    for till in (60, 65, 75):
        for years in (fewest - 1, fewest, fewest + 1):
            asked = term | {"age": str(till - years), "cover_till_age": str(till)}
            q = rating.quote("term", asked, [])
            rows.append(["term", asked, [], q.net, q.total, q.error, q.unavailable])
    return rows


def edges() -> dict[str, list[Any]]:
    rng = random.Random(7)
    today: list[Any] = []
    for moment in MOMENTS:
        with at(moment):
            now = brain.InsuranceBrain(client=None).today  # type: ignore[arg-type]
        claim = claims.ClaimState()
        claim.start("motor", None)
        near = [str(date.fromordinal(now.toordinal() + n)) for n in (-1, 0, 1)]
        dated = [[d, *claims.normalise("incident_date", d, claim, now)] for d in near]
        today.append([moment, str(now), dated])
    heard: list[Any] = []
    spoken: list[Any] = []
    for text in texts(rng, AMOUNTS, 700):
        spoken.append([text, amounts.speakable(text, "hi"), amounts.speakable(text, "en")])
        try:
            amount = amounts.parse(text)
        except (OverflowError, ValueError):
            continue  # phrases.json has what is no number
        heard.append(
            [
                text,
                amount and [amount.rupees, amount.low, amount.approx],
                *claims.money("claim_amount", text),
            ]
        )
    return {"premiums": premiums(), "today": today, "heard": heard, "spoken": spoken}
