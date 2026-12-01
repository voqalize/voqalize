# Generated from demos/ethics/frontend/src/stage/scene.json by `voqalize stage gen`. Do not edit — regenerate with:
#   voqalize stage gen demos/ethics/frontend/src/stage/scene.json --py demos/ethics/backend/stage_gen.py --ts demos/ethics/frontend/src/stage/scene.gen.ts
"""The moves of ethics, from its Stage Spec."""

from __future__ import annotations

from typing import Literal

from pydantic import BaseModel, Field

from voqalize.sdk.stage import Move, MoveClass, MoveSet, StageSpec, load_spec

#: The spec itself, carried here so the brain never reads the JSON at run
#: time (and a deploy that ships this file ships the spec with it).
SPEC: StageSpec = load_spec(
    '{"events":[{"id":"screen.viewed","note":"{by} opened {page}","op":"set","react":"silent","slice":"screen"},{"id":"intake.opened","note":"{by} opened the {track} workspace","react":"silent","slice":"intake"},{"id":"intake.step_opened","note":"{by} opened the step {step}","react":"silent","slice":"intake"},{"id":"intake.changed","note":"{by} set {field}: {label}","slice":"intake"},{"id":"person.changed","note":"{by} changed the people: {label}","slice":"intake"},{"id":"evidence.changed","note":"{by} changed the evidence: {label}","slice":"intake"},{"id":"contact.changed","note":"{by} {label}","slice":"intake"},{"id":"case.submitted","note":"{by} submitted the report: {label}","slice":"intake"},{"id":"case.noted","note":"the {kind} note was filed: {label}","slice":"intake"}],"id":"ethics","languages":["en","hi"],"moves":[{"args":[{"doc":"contact: the Contact Us page with the helpline section. speakup: the Speak-Up intake room.","enum":["contact","speakup"],"name":"page"}],"claims":["taking you to","opening the"],"class":"navigate","doc":"Go to a page of the site, ringing the link that leads there first.","id":"site.go","objects":["contact page","helpline","speak-up"]},{"args":[{"doc":"A step or a thing in the workspace by its id: a field id (when, where, people, evidence, anonymity, description, category, or a category question such as posh_nature), review, submit, reference, pin, danger.","name":"target"}],"class":"look","doc":"Scroll to a step or thing in the workspace and ring it. Changes nothing.","id":"intake.show","say":"{show: evidence} at the start of the sentence about one step or thing in the workspace, to ring it.","verb":"show"},{"args":[{"doc":"ethics: a genuine ethics or whistleblower concern. danger: someone is in danger right now (shows the call-112 banner, priority critical). service: a customer-service matter. hr: an HR request with no misconduct.","enum":["ethics","danger","service","hr"],"name":"track"}],"claims":["opening your report","starting a report","let me note this"],"class":"reversible","doc":"Open the case workspace for a track: the call moves to the right rail and the first step of the track opens on the left. Calling it again switches the track and keeps what was filled.","id":"intake.begin","objects":["report","workspace","case"]},{"args":[{"doc":"A step id of the open track: description, category, relationship, anonymity, a category question id (posh_role, brib_form…), when, where, people, how_known, reported_before, evidence, retaliation_fear, outcome, service_kind, order_ref, store, hr_kind, hr_unit, review.","name":"step"}],"claims":["moving to","next, the"],"class":"navigate","doc":"Open one step of the workspace and ring it. A step the track does not have is refused with the steps it has.","id":"intake.step","objects":["step","question"]},{"args":[{"enum":["posh","bribery","fraud","coi","safety","labour","harassment","data","retaliation","product","conduct"],"name":"category"},{"doc":"Issue type ids within the category from data/intake.json issue_types: kickbacks, false_expense_claims, child_labour…","name":"issue_types","optional":true,"type":"array"}],"claims":["noting this as","marking this as"],"class":"reversible","doc":"Set what the concern is about on the category step (ringed), which adds that category\'s questions to the steps.","id":"intake.category","objects":["category","type of concern"]},{"args":[{"doc":"A choice or multi-choice field id: relationship, posh_nature, brib_form, safety_injury, how_known, service_kind…","name":"field"},{"doc":"Option ids from the field\'s options; one for a single choice, the full set for a multi choice. prefer_not_to_say on any choice the caller declines. Field people with options [none] records \'no one else\'.","name":"options","type":"array"}],"claims":["noting that","selecting","ticking"],"class":"reversible","doc":"Open the field\'s step if needed, ring and select the options. A multi choice is set to exactly the given options.","id":"intake.choose","objects":["answer","option"]},{"args":[{"doc":"A text field id (or evidence_note: evidence that exists but is not uploaded): description, brib_linked, fraud_systems, coi_relationship, coi_beneficiary, labour_ages, data_how, ret_earlier, prod_item, reported_outcome, outcome, order_ref.","name":"field"},{"doc":"The text in the reporter\'s words, neutral, first person kept as said.","name":"text"},{"default":"replace","enum":["replace","append"],"name":"mode"}],"claims":["writing that down","noting that down","adding that"],"class":"reversible","doc":"Write into a text field (ringed), replacing or appending. The visitor can always edit it.","id":"intake.text","objects":["description","note","details"]},{"args":[{"doc":"A number or amount field id: brib_amount, fraud_amount, coi_value (rupees), safety_exposed, labour_workers, data_count (people).","name":"field"},{"doc":"The number; for an amount, whole rupees (1.5 lakh is 150000).","name":"value","type":"integer"},{"default":true,"doc":"Shown as \'about\' when the reporter guessed.","name":"approx","type":"boolean"}],"claims":["noting the amount","noting about"],"class":"reversible","doc":"Set a number or rupee amount field (ringed).","id":"intake.number","objects":["amount","number"]},{"args":[{"enum":["date","period","ongoing","unsure"],"name":"kind"},{"doc":"YYYY-MM-DD, or YYYY-MM for a month. The date, or the start of the period or of what is ongoing.","name":"start","optional":true},{"doc":"YYYY-MM-DD or YYYY-MM, the end of a period.","name":"end","optional":true},{"doc":"As said, when it is vague: \'around Diwali\', \'last two weeks of October\'.","name":"note","optional":true}],"claims":["noting the date","noting when"],"class":"reversible","doc":"Fill the When step (ringed).","id":"intake.when","objects":["date","period"]},{"args":[{"doc":"A unit, store, warehouse or vendor code from data/company.json: FAC-PNY, ST-BLR-07, WH-BHW, JW-TUP-03.","name":"unit_code","optional":true},{"default":"where","doc":"Which place field.","enum":["where","store","hr_unit"],"name":"field"},{"name":"city","optional":true},{"doc":"Six-digit PIN code, if they know it.","name":"pin","optional":true},{"doc":"Where exactly, as said: \'cutting floor, line 4\', \'the trial rooms\'.","name":"note","optional":true}],"claims":["noting the place","noting where"],"class":"reversible","doc":"Fill a place step (ringed): pick the unit by code, or a city and note when no unit fits.","id":"intake.where","objects":["place","unit","store","location"]},{"args":[{"enum":["subject","witness","affected"],"name":"kind"},{"doc":"Their role as said: \'line supervisor\', \'store manager\', \'purchase executive\'.","name":"role"},{"doc":"Only if the reporter said it.","name":"name","optional":true},{"name":"unit_code","optional":true},{"name":"note","optional":true}],"claims":["adding","noting them as"],"class":"reversible","doc":"Add a person card to the People step (ringed). The same name and role again updates the card.","id":"intake.person","objects":["person","witness","people"]},{"args":[{"enum":["named","confidential","anonymous"],"name":"mode"}],"claims":["noting that you want","keeping this"],"class":"reversible","doc":"Ring and pick the anonymity card. For named or confidential the visitor types their own name and contact; the agent never fills them.","id":"intake.anonymity","objects":["anonymity","identity","name"]},{"args":[{"doc":"A neutral one-line case title, no names: \'Kickbacks on fabric purchase orders at the Peenya unit\'.","name":"title"},{"doc":"The executive summary for the investigating officer, 3 to 6 sentences, neutral and factual, only what was said, people by role (names only as the reporter gave them, never the reporter\'s own if not named).","name":"summary"},{"doc":"Events in order, each \'when | what\': \'12 Oct 2026 | Supervisor asked for ₹2,000 to approve leave\'.","name":"timeline","type":"array"},{"doc":"Up to three key statements in the reporter\'s own words, verbatim.","name":"statements","optional":true,"type":"array"},{"doc":"Why this is a genuine concern: specificity, corroboration signals (documents, witnesses, a pattern), each one sentence.","name":"triage","type":"array"},{"doc":"Suggested next steps for the investigation, each one sentence.","name":"next_steps","type":"array"},{"doc":"Questions the investigator should answer, each one sentence.","name":"questions","type":"array"}],"claims":["writing up your report","putting your report together","here\'s the summary"],"class":"reversible","doc":"Open the Review step with the agent\'s polished write-up beside every field. The visitor presses Submit.","id":"intake.review","objects":["review","summary","report"]},{"args":[{"doc":"One or two neutral sentences of what the customer or employee needs.","name":"summary"},{"doc":"An order number exactly as said, SUT-…","name":"order_ref","optional":true}],"claims":["I\'ve noted this","passing this to the team"],"class":"reversible","doc":"Service and HR tracks: show the \'Noted\' card and file the record for customer care or HR (the page gives it a reference). The call can then end.","id":"intake.noted","objects":["note","team"]}],"slices":[{"doc":"the page in front of the visitor","fields":[{"name":"path"},{"name":"page"}],"id":"screen"},{"doc":"the intake workspace: the last change, by field id","fields":[{"name":"track","optional":true},{"name":"step","optional":true},{"name":"field","optional":true},{"name":"value","optional":true},{"name":"values","optional":true,"type":"array"},{"name":"count","optional":true,"type":"integer"},{"name":"names","optional":true,"type":"array"},{"name":"ref","optional":true},{"name":"pin","optional":true},{"name":"kind","optional":true},{"name":"label","optional":true}],"id":"intake"}],"stage":1}'
)
#: The spec's hash: a page reading another spec reports a different one.
SPEC_SHA256 = "12a479c73b21744d07ce72cdd3e0b8fcd5d2080f393fca4d4bb08553ad7de43f"


class GoArgs(BaseModel):
    """The arguments of ``site.go``."""

    page: Literal["contact", "speakup"]
    """contact: the Contact Us page with the helpline section. speakup: the Speak-Up intake room."""


class ShowArgs(BaseModel):
    """The arguments of ``intake.show``."""

    target: str
    """A step or a thing in the workspace by its id: a field id (when, where, people, evidence, anonymity, description, category, or a category question such as posh_nature), review, submit, reference, pin, danger."""


class BeginArgs(BaseModel):
    """The arguments of ``intake.begin``."""

    track: Literal["ethics", "danger", "service", "hr"]
    """ethics: a genuine ethics or whistleblower concern. danger: someone is in danger right now (shows the call-112 banner, priority critical). service: a customer-service matter. hr: an HR request with no misconduct."""


class StepArgs(BaseModel):
    """The arguments of ``intake.step``."""

    step: str
    """A step id of the open track: description, category, relationship, anonymity, a category question id (posh_role, brib_form…), when, where, people, how_known, reported_before, evidence, retaliation_fear, outcome, service_kind, order_ref, store, hr_kind, hr_unit, review."""


class CategoryArgs(BaseModel):
    """The arguments of ``intake.category``."""

    category: Literal[
        "posh",
        "bribery",
        "fraud",
        "coi",
        "safety",
        "labour",
        "harassment",
        "data",
        "retaliation",
        "product",
        "conduct",
    ]
    issue_types: list[str] | None = None
    """Issue type ids within the category from data/intake.json issue_types: kickbacks, false_expense_claims, child_labour…"""


class ChooseArgs(BaseModel):
    """The arguments of ``intake.choose``."""

    field: str
    """A choice or multi-choice field id: relationship, posh_nature, brib_form, safety_injury, how_known, service_kind…"""
    options: list[str]
    """Option ids from the field's options; one for a single choice, the full set for a multi choice. prefer_not_to_say on any choice the caller declines. Field people with options [none] records 'no one else'."""


class TextArgs(BaseModel):
    """The arguments of ``intake.text``."""

    field: str
    """A text field id (or evidence_note: evidence that exists but is not uploaded): description, brib_linked, fraud_systems, coi_relationship, coi_beneficiary, labour_ages, data_how, ret_earlier, prod_item, reported_outcome, outcome, order_ref."""
    text: str
    """The text in the reporter's words, neutral, first person kept as said."""
    mode: Literal["replace", "append"] = "replace"


class NumberArgs(BaseModel):
    """The arguments of ``intake.number``."""

    field: str
    """A number or amount field id: brib_amount, fraud_amount, coi_value (rupees), safety_exposed, labour_workers, data_count (people)."""
    value: int
    """The number; for an amount, whole rupees (1.5 lakh is 150000)."""
    approx: bool = True
    """Shown as 'about' when the reporter guessed."""


class WhenArgs(BaseModel):
    """The arguments of ``intake.when``."""

    kind: Literal["date", "period", "ongoing", "unsure"]
    start: str | None = None
    """YYYY-MM-DD, or YYYY-MM for a month. The date, or the start of the period or of what is ongoing."""
    end: str | None = None
    """YYYY-MM-DD or YYYY-MM, the end of a period."""
    note: str | None = None
    """As said, when it is vague: 'around Diwali', 'last two weeks of October'."""


class WhereArgs(BaseModel):
    """The arguments of ``intake.where``."""

    unit_code: str | None = None
    """A unit, store, warehouse or vendor code from data/company.json: FAC-PNY, ST-BLR-07, WH-BHW, JW-TUP-03."""
    field: Literal["where", "store", "hr_unit"] = "where"
    """Which place field."""
    city: str | None = None
    pin: str | None = None
    """Six-digit PIN code, if they know it."""
    note: str | None = None
    """Where exactly, as said: 'cutting floor, line 4', 'the trial rooms'."""


class PersonArgs(BaseModel):
    """The arguments of ``intake.person``."""

    kind: Literal["subject", "witness", "affected"]
    role: str
    """Their role as said: 'line supervisor', 'store manager', 'purchase executive'."""
    name: str | None = None
    """Only if the reporter said it."""
    unit_code: str | None = None
    note: str | None = None


class AnonymityArgs(BaseModel):
    """The arguments of ``intake.anonymity``."""

    mode: Literal["named", "confidential", "anonymous"]


class ReviewArgs(BaseModel):
    """The arguments of ``intake.review``."""

    title: str
    """A neutral one-line case title, no names: 'Kickbacks on fabric purchase orders at the Peenya unit'."""
    summary: str
    """The executive summary for the investigating officer, 3 to 6 sentences, neutral and factual, only what was said, people by role (names only as the reporter gave them, never the reporter's own if not named)."""
    timeline: list[str]
    """Events in order, each 'when | what': '12 Oct 2026 | Supervisor asked for ₹2,000 to approve leave'."""
    statements: list[str] | None = None
    """Up to three key statements in the reporter's own words, verbatim."""
    triage: list[str]
    """Why this is a genuine concern: specificity, corroboration signals (documents, witnesses, a pattern), each one sentence."""
    next_steps: list[str]
    """Suggested next steps for the investigation, each one sentence."""
    questions: list[str]
    """Questions the investigator should answer, each one sentence."""


class NotedArgs(BaseModel):
    """The arguments of ``intake.noted``."""

    summary: str
    """One or two neutral sentences of what the customer or employee needs."""
    order_ref: str | None = None
    """An order number exactly as said, SUT-…"""


GO = Move(
    id="site.go",
    verb=None,
    cls=MoveClass.NAVIGATE,
    args=("page",),
    claims=(
        "taking you to",
        "opening the",
    ),
    objects=(
        "contact page",
        "helpline",
        "speak-up",
    ),
)
"""Go to a page of the site, ringing the link that leads there first."""

SHOW = Move(
    id="intake.show",
    verb="show",
    cls=MoveClass.LOOK,
    args=("target",),
    say="{show: evidence} at the start of the sentence about one step or thing in the workspace, to ring it.",
)
"""Scroll to a step or thing in the workspace and ring it. Changes nothing."""

BEGIN = Move(
    id="intake.begin",
    verb=None,
    cls=MoveClass.REVERSIBLE,
    args=("track",),
    claims=(
        "opening your report",
        "starting a report",
        "let me note this",
    ),
    objects=(
        "report",
        "workspace",
        "case",
    ),
)
"""Open the case workspace for a track: the call moves to the right rail and the first step of the track opens on the left. Calling it again switches the track and keeps what was filled."""

STEP = Move(
    id="intake.step",
    verb=None,
    cls=MoveClass.NAVIGATE,
    args=("step",),
    claims=(
        "moving to",
        "next, the",
    ),
    objects=(
        "step",
        "question",
    ),
)
"""Open one step of the workspace and ring it. A step the track does not have is refused with the steps it has."""

CATEGORY = Move(
    id="intake.category",
    verb=None,
    cls=MoveClass.REVERSIBLE,
    args=(
        "category",
        "issue_types",
    ),
    claims=(
        "noting this as",
        "marking this as",
    ),
    objects=(
        "category",
        "type of concern",
    ),
)
"""Set what the concern is about on the category step (ringed), which adds that category's questions to the steps."""

CHOOSE = Move(
    id="intake.choose",
    verb=None,
    cls=MoveClass.REVERSIBLE,
    args=(
        "field",
        "options",
    ),
    claims=(
        "noting that",
        "selecting",
        "ticking",
    ),
    objects=(
        "answer",
        "option",
    ),
)
"""Open the field's step if needed, ring and select the options. A multi choice is set to exactly the given options."""

TEXT = Move(
    id="intake.text",
    verb=None,
    cls=MoveClass.REVERSIBLE,
    args=(
        "field",
        "text",
        "mode",
    ),
    claims=(
        "writing that down",
        "noting that down",
        "adding that",
    ),
    objects=(
        "description",
        "note",
        "details",
    ),
)
"""Write into a text field (ringed), replacing or appending. The visitor can always edit it."""

NUMBER = Move(
    id="intake.number",
    verb=None,
    cls=MoveClass.REVERSIBLE,
    args=(
        "field",
        "value",
        "approx",
    ),
    claims=(
        "noting the amount",
        "noting about",
    ),
    objects=(
        "amount",
        "number",
    ),
)
"""Set a number or rupee amount field (ringed)."""

WHEN = Move(
    id="intake.when",
    verb=None,
    cls=MoveClass.REVERSIBLE,
    args=(
        "kind",
        "start",
        "end",
        "note",
    ),
    claims=(
        "noting the date",
        "noting when",
    ),
    objects=(
        "date",
        "period",
    ),
)
"""Fill the When step (ringed)."""

WHERE = Move(
    id="intake.where",
    verb=None,
    cls=MoveClass.REVERSIBLE,
    args=(
        "unit_code",
        "field",
        "city",
        "pin",
        "note",
    ),
    claims=(
        "noting the place",
        "noting where",
    ),
    objects=(
        "place",
        "unit",
        "store",
        "location",
    ),
)
"""Fill a place step (ringed): pick the unit by code, or a city and note when no unit fits."""

PERSON = Move(
    id="intake.person",
    verb=None,
    cls=MoveClass.REVERSIBLE,
    args=(
        "kind",
        "role",
        "name",
        "unit_code",
        "note",
    ),
    claims=(
        "adding",
        "noting them as",
    ),
    objects=(
        "person",
        "witness",
        "people",
    ),
)
"""Add a person card to the People step (ringed). The same name and role again updates the card."""

ANONYMITY = Move(
    id="intake.anonymity",
    verb=None,
    cls=MoveClass.REVERSIBLE,
    args=("mode",),
    claims=(
        "noting that you want",
        "keeping this",
    ),
    objects=(
        "anonymity",
        "identity",
        "name",
    ),
)
"""Ring and pick the anonymity card. For named or confidential the visitor types their own name and contact; the agent never fills them."""

REVIEW = Move(
    id="intake.review",
    verb=None,
    cls=MoveClass.REVERSIBLE,
    args=(
        "title",
        "summary",
        "timeline",
        "statements",
        "triage",
        "next_steps",
        "questions",
    ),
    claims=(
        "writing up your report",
        "putting your report together",
        "here's the summary",
    ),
    objects=(
        "review",
        "summary",
        "report",
    ),
)
"""Open the Review step with the agent's polished write-up beside every field. The visitor presses Submit."""

NOTED = Move(
    id="intake.noted",
    verb=None,
    cls=MoveClass.REVERSIBLE,
    args=(
        "summary",
        "order_ref",
    ),
    claims=(
        "I've noted this",
        "passing this to the team",
    ),
    objects=(
        "note",
        "team",
    ),
)
"""Service and HR tracks: show the 'Noted' card and file the record for customer care or HR (the page gives it a reference). The call can then end."""

MOVES = MoveSet(
    (
        GO,
        SHOW,
        BEGIN,
        STEP,
        CATEGORY,
        CHOOSE,
        TEXT,
        NUMBER,
        WHEN,
        WHERE,
        PERSON,
        ANONYMITY,
        REVIEW,
        NOTED,
    )
)

#: The line each cue is taught with, in the spec's order.
PROMPT_LINES: tuple[str, ...] = (
    "{show: evidence} at the start of the sentence about one step or thing in the workspace, to ring it.",
)

#: The slices of the page's state a read may name.
SliceId = Literal["screen", "intake"]


class ReadRequest(BaseModel):
    """What the read tool takes: the slice to read, from the brain's mirror."""

    slice: SliceId = Field(
        description="Which part of their screen to read. screen: the page in front of the visitor; intake: the intake workspace: the last change, by field id."
    )
