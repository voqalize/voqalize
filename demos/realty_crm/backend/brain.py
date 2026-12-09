"""Realty CRM: Priya runs a brokerage's CRM on a phone, by voice.

The app is the Flutter example in ``voqalize-flutter/example``. It has leads and
properties, each with a list and a capture form. The screen contract is in
``CONTRACT.md``, beside this folder's ``backend/``.

The person on the call is the brokerage's own sales agent, not a buyer. Priya
finds records, fills forms as the agent talks, saves them, and matches a lead to
the listings that fit. The app owns the records. The brain mirrors them from the
app's events, so every tool answers from memory, inside the tool budget.

Sales agents in India talk in English, Hindi and the mix of the two. The
recognizer listens for both on every turn and says which it heard; when the
agent has moved into Hindi, Priya's voice and the prompt move with them before
the reply (``_follow``), and back again for English.
"""

from __future__ import annotations

import re
from collections.abc import AsyncGenerator
from dataclasses import dataclass, field
from datetime import date, datetime, timedelta
from typing import Any, Literal

from loguru import logger
from openai import AsyncOpenAI
from pydantic import BaseModel, Field
from voqalize_demos import PATIENCE, FallbackLine, ScreenState, landed, screen_prose

from voqalize.sdk import (
    Action,
    AppEvent,
    AppEvents,
    RequestRejected,
    RTVIMessage,
    Session,
    Speech,
    UserMessage,
)
from voqalize.sdk.openai import OpenAIBrain
from voqalize.sdk.voice import needs_result_now
from voqalize.sdk.wire import Config, IdleConfig, Language, SttConfig, TtsConfig

from . import records as rec
from .records import (
    Amenity,
    Bhk,
    City,
    Deal,
    Facing,
    Furnishing,
    Kind,
    LeadStatus,
    Listing,
    Possession,
    PropertyStatus,
    PropertyType,
    Purpose,
    Source,
    WantedPossession,
)

MODEL = "gpt-6.1-terra"
#: Every reasoning token is silence on a voice turn. Low is what Emily runs on
#: the website (marketing-website/brain/evals/MODELS.md); medium put about four
#: seconds in front of each request on this CRM.
REASONING = "low"
#: Priya's voice; her face is the one the app shows. Her English is Indian
#: English (en-IN is the only English she speaks), and she speaks Hindi.
VOICE = "aurivox-1/priya"
#: The recognizer that hears English and Hindi in one call and names, per turn,
#: the one it heard. English first: a short turn it cannot place is English.
STT_MODEL = "audira-multi"
LISTENING_FOR = (Language.EN, Language.HI)
#: The fewest words a turn needs to count as evidence of a language: "ok",
#: "haan", "theek hai" are said the same way in both.
_SWITCH_MIN_WORDS = 2
#: The fewest words that move the call on their own; a shorter turn moves it
#: only when the one before it was heard in the same language.
_FOLLOW_MIN_WORDS = 4
#: An agent on the call is often typing or reading, not talking: a long quiet is
#: normal here, so the idle prompt waits a minute.
_IDLE_MS = 60_000
#: How many rows of a list the screen read and a search result name. The list
#: on screen holds every match; the agent hears the top of it.
_ROWS_READ = 6

GREETING = (
    "Hi, I'm Priya. I can pull up a lead or a property, or take down a new one. What do you need?"
)

Screen = Literal["leads", "lead", "properties", "property"]


# ─── Brain → app ──────────────────────────────────────────────────────────────


class GoTo(Action):
    screen: Literal["leads", "properties"]


class ShowLeads(Action):
    ids: list[str]
    label: str


class ShowProperties(Action):
    ids: list[str]
    label: str


class OpenRecord(Action):
    kind: Kind
    id: str


class NewRecord(Action):
    kind: Kind
    values: dict[str, Any]


class SetFields(Action):
    kind: Kind
    values: dict[str, Any]


class SaveForm(Action):
    kind: Kind


class EndCall(Action):
    """Hang up once Priya's goodbye has played."""


class UpdateRecord(Action):
    """Change a saved record and save it, without opening its form."""

    kind: Kind
    id: str
    values: dict[str, Any]


# ─── App → brain ──────────────────────────────────────────────────────────────


class RecordsLoaded(AppEvent):
    leads: list[dict[str, Any]]
    properties: list[dict[str, Any]]


class ScreenShown(AppEvent):
    screen: Screen
    record_id: str | None = None


class ScreenSynced(AppEvent):
    """What the app shows as the call connects, or reconnects: the screen, the
    open form's values as they stand, and each list's filter. Nobody did
    anything, so the model is not told; the mirror just starts from it."""

    screen: Screen
    record_id: str | None = None
    values: dict[str, Any] | None = None
    dirty: bool = False
    #: Per kind, the chip and ids the brain last put on that list, if one stands.
    shown: dict[str, dict[str, Any] | None] = Field(default_factory=dict)


class ListSearched(AppEvent):
    kind: Kind
    text: str


class FieldEdited(AppEvent):
    kind: Kind
    field: str
    value: Any = None


class RecordSaved(AppEvent):
    kind: Kind
    record: dict[str, Any]


class SaveRefused(AppEvent):
    kind: Kind
    missing: list[str]


class RecordUpdated(AppEvent):
    """The app's answer to ``update_record``: the record as it now stands."""

    kind: Kind
    record: dict[str, Any]


class CallsLoaded(AppEvent):
    """The phone's latest calls, newest first, as the call connects. Each call is
    ``phone``, ``name`` (from the phone's contacts, or null), ``direction``
    (incoming, outgoing, missed or rejected), ``at`` (local ISO time) and
    ``seconds``. ``allowed`` is false when the agent has not let the app read
    the call log."""

    calls: list[dict[str, Any]] = Field(default_factory=list)
    allowed: bool = True


class CallToLog(AppEvent):
    """The agent tapped "Log it" on a call that just ended."""

    call: dict[str, Any]


CRM_EVENTS = AppEvents(
    RecordsLoaded,
    ScreenShown,
    ScreenSynced,
    ListSearched,
    FieldEdited,
    RecordSaved,
    SaveRefused,
    RecordUpdated,
    CallsLoaded,
    CallToLog,
)


# ─── Tool parameters ──────────────────────────────────────────────────────────

_AMOUNT = "Whole rupees: 80 lakh is 8000000, 1.2 crore is 12000000, 35 thousand is 35000."


class LeadSearch(BaseModel):
    text: str | None = Field(None, description="Words from a name, phone, email, locality or note.")
    status: LeadStatus | None = None
    city: City | None = None
    deal: Deal | None = None
    bhk: Bhk | None = None
    property_type: PropertyType | None = None
    source: Source | None = None
    follow_up_by: str | None = Field(
        None, description="ISO date: leads whose follow-up is due on or before it."
    )


class PropertySearch(BaseModel):
    text: str | None = Field(
        None, description="Words from a project, locality, owner or RERA number."
    )
    listing: Listing | None = None
    property_type: PropertyType | None = None
    bhk: Bhk | None = None
    city: City | None = None
    status: PropertyStatus | None = None
    furnishing: Furnishing | None = None
    min_amount: int | None = Field(
        None, description=f"Price, or monthly rent for rentals. {_AMOUNT}"
    )
    max_amount: int | None = Field(
        None, description=f"Price, or monthly rent for rentals. {_AMOUNT}"
    )
    amenities: list[Amenity] = Field(default_factory=list)


class RecordRef(BaseModel):
    kind: Kind
    id: str = Field(description="The record's id, as a search or the screen gave it, like L-1003.")


class LeadRef(BaseModel):
    lead_id: str | None = Field(None, description="Omit for the lead open on screen.")


class Place(BaseModel):
    screen: Literal["leads", "properties"]


class CallsQuery(BaseModel):
    missed_only: bool = Field(False, description="Only the calls the agent missed.")


class CallPick(BaseModel):
    phone: str | None = Field(
        None, description="The number the agent named. Omit for the call they just had."
    )


class CallNote(BaseModel):
    lead_id: str | None = Field(
        None,
        description="Omit for the lead open on screen, or else the lead of the latest call.",
    )
    note: str = Field(description="What came of the call, short, in the agent's words.")
    status: LeadStatus | None = None
    follow_up: str | None = Field(None, description="ISO date of the next follow-up.")


class LeadUpdate(BaseModel):
    lead_id: str
    status: LeadStatus | None = None
    follow_up: str | None = Field(None, description="ISO date.")
    note: str | None = Field(None, description="A line to add to the lead's notes.")


class LeadFields(BaseModel):
    """Only what the agent said. Leave every other field out."""

    name: str | None = None
    phone: str | None = Field(None, description="The mobile number's ten digits.")
    email: str | None = None
    source: Source | None = None
    status: LeadStatus | None = None
    deal: Deal | None = None
    property_type: PropertyType | None = None
    bhk: Bhk | None = None
    city: City | None = None
    localities: str | None = Field(None, description="Comma separated, as said.")
    budget_min: int | None = Field(None, description=_AMOUNT)
    budget_max: int | None = Field(None, description=_AMOUNT)
    possession: WantedPossession | None = None
    purpose: Purpose | None = None
    home_loan: bool | None = None
    follow_up: str | None = Field(None, description="ISO date.")
    notes: str | None = None
    clear: list[str] = Field(default_factory=list, description="Field names to empty.")


class PropertyFields(BaseModel):
    """Only what the agent said. Leave every other field out."""

    listing: Listing | None = None
    property_type: PropertyType | None = None
    bhk: Bhk | None = None
    project: str | None = Field(None, description="The project or society name.")
    city: City | None = None
    locality: str | None = None
    carpet_area: int | None = Field(None, description="Square feet.")
    floor: int | None = Field(None, description="0 is the ground floor.")
    total_floors: int | None = None
    facing: Facing | None = None
    furnishing: Furnishing | None = None
    price: int | None = Field(None, description=f"Asking price, for sale. {_AMOUNT}")
    rent: int | None = Field(None, description=f"Monthly rent. {_AMOUNT}")
    deposit: int | None = Field(None, description=f"Security deposit, for rent. {_AMOUNT}")
    possession: Possession | None = None
    rera: str | None = Field(None, description="The RERA registration number.")
    amenities: list[Amenity] | None = Field(
        None, description="The whole list; replaces the old one."
    )
    owner_name: str | None = None
    owner_phone: str | None = Field(None, description="The mobile number's ten digits.")
    status: PropertyStatus | None = None
    clear: list[str] = Field(default_factory=list, description="Field names to empty.")


# ─── The mirror ───────────────────────────────────────────────────────────────


@dataclass
class Form:
    """The capture form on screen: its kind, the record it edits (None until a
    new one is saved), and what each field holds now."""

    kind: Kind
    id: str | None
    values: dict[str, Any] = field(default_factory=dict)
    #: Changed since the last save, by either side.
    dirty: bool = False


_ENGLISH = """\
Language: the agent is speaking English, so you speak Indian English. If they drop in a
Hindi word or two, understand it and carry on in English.
"""

_HINDI = """\
Language: the agent is speaking Hindi or Hinglish, so you reply in the same easy Hinglish
a Delhi or Mumbai sales team uses: Hindi sentences with the everyday English words kept
(lead, property, BHK, budget, site visit, follow-up, save, locality). Write your reply
in Devanagari, the English words too ("लीड", "प्रॉपर्टी", "सेव"), because the voice reads
Devanagari. Say numbers the Indian way ("अस्सी लाख", "एक करोड़ बीस लाख").
Tool arguments are different: write every name, locality and note in English letters,
spelled the way the records spell them, never in Devanagari.
"""


def _prompt(language: Language = Language.EN) -> str:
    today = rec.today_ist()
    spoken = _HINDI if language == Language.HI else _ENGLISH
    return f"""\
You are Priya, the voice assistant inside a real-estate CRM app used by a brokerage in India.
The person talking to you is one of the brokerage's sales agents, on their phone, not a buyer.
You speak for them to the app: you find leads and properties, open them, fill the capture
forms as they talk, save, and match a lead to the listings that fit.

Today is {today:%A, %d %B %Y} (India time).

How you talk:
- Short, spoken sentences. One or two per turn. No lists, no markdown, no reading of ids
  unless asked.
- Every turn that calls a tool also says a short line in the same response, such as
  "Pulling those up." or "Got it.", so the agent never sits in silence.
- Say money the Indian way: lakh and crore, not millions. Say BHK as "two BHK".
- Never read the screen aloud. Answer the question from it.

How you work:
- The app's records are the truth. Before you say anything about a record, find it or read
  the screen. Never invent a lead, a property, an id or a number.
- When the agent describes a new lead or property, open the form with new_lead or
  new_property and the fields they gave, then keep filling with fill_lead or fill_property
  as they say more. Put in only what they said; never guess a field.
- Convert as you fill: "80 lakh" is 8000000, "1.2 crore" is 12000000, "next Monday" is a
  date. A mobile number is ten digits; drop +91 and spaces.
- Save only when the agent asks, with save. If it says something is missing, ask for that
  one thing.
- "Show me", "find", "any leads who" mean a search. "Which properties suit her" means
  match_properties for that lead.
- Moving to another screen drops unsaved changes on the open form. If the form has unsaved
  changes, ask whether to save first.
- If the agent changes something by hand, you will be told. Call read_screen before you act
  on the form or a list after that. Otherwise you already know the screen: act straight away.
- When the agent says goodbye or asks to end the call, say a short goodbye and call end_call.

The phone: the app reads the phone's call log and contacts.
- "Add the person I just spoke to", "save that caller": add_caller. It fills the name and
  number from the phone and opens the lead, or opens the existing lead if the number is one.
  Then ask what they are looking for and fill the rest as the agent talks.
- "Log that call", or the agent telling you how a call went: log_call, with the outcome as
  the note, and the status and next follow-up if they said them. It saves straight away.
- "Who called?", "any missed calls?": recent_calls.
- "What's on today?", "brief me", "my plan": briefing. Open with one sentence on the shape
  of the day (the site visits, the follow-ups due, the missed calls), then take the agent
  through it one lead at a time, site visits first, a sentence each. When they say "done", "move it to
  Friday" or "she's not interested", call update_lead and go on to the next.

{spoken}"""


def _config(language: Language) -> Config:
    """Both legs: the recognizer hearing English and Hindi, with ``language``
    first, and Priya's voice reading ``language``. Written together, never apart:
    a voice moved without its recognizer is the bug no transcript shows."""
    listening = (language, *(lang for lang in LISTENING_FOR if lang != language))
    return Config(
        stt=SttConfig(model=STT_MODEL, languages=listening, patience=PATIENCE),
        tts=TtsConfig(voice=VOICE, language=language),
        idle=IdleConfig(timeout_ms=_IDLE_MS),
    )


class RealtyCrmBrain(OpenAIBrain):
    """Priya, on the CRM's phone app."""

    def __init__(self, *, client: AsyncOpenAI) -> None:
        super().__init__(
            client=client,
            system_instruction=_prompt(),
            model=MODEL,
            reasoning=REASONING,
            # One key for every request of every call: the prompt and the
            # tools are the same prefix each time, so OpenAI routes the
            # requests to the same cache.
            options={"prompt_cache_key": "realty_crm"},
        )
        self.leads: dict[str, dict[str, Any]] = {}
        self.properties: dict[str, dict[str, Any]] = {}
        self.loaded = False
        self.screen: Screen = "leads"
        self.form: Form | None = None
        #: The filter each list shows: its label and ids, or None for the whole list.
        self.shown: dict[Kind, tuple[str, list[str]] | None] = {"lead": None, "property": None}
        self.screen_state = ScreenState(read_tool="read_screen", actor="sales agent")
        self._fallback = FallbackLine()
        self._last_said = ""
        #: The language Priya speaks in now; the recognizer hears both.
        self.language: Language = Language.EN
        #: A short turn heard in the other language, waiting for a second.
        self._pending: Language | None = None
        #: The phone's latest calls, newest first; None until the app says.
        self.calls: list[dict[str, Any]] = []
        self.calls_allowed: bool | None = None

    # ─── Callbacks ──────────────────────────────────────────────────────

    async def on_session_start(self, session: Session) -> None:
        await session.configure(_config(Language.EN))

    async def greet(self, session: Session) -> str:
        return GREETING

    async def on_user_message(
        self, session: Session, msg: UserMessage
    ) -> AsyncGenerator[Speech, None]:
        self._last_said = msg.text
        if (heard := self._follows(msg)) is not None:
            await self._follow(session, heard)
        async for event in super().on_user_message(session, msg):
            yield event

    def _follows(self, msg: UserMessage) -> Language | None:
        """The language the call should move into on ``msg``, or ``None`` to stay.

        A turn of ``_FOLLOW_MIN_WORDS`` words or more in the other language moves
        it; a shorter one (but at least ``_SWITCH_MIN_WORDS``) moves it only when
        the turn before it was heard in that language too, since an agent drops
        "haan theek hai" or "okay done" into either."""
        words = len(msg.text.split())
        tag = msg.language.split("-")[0].lower()
        heard = next((lang for lang in LISTENING_FOR if lang.value == tag), None)
        if heard is None or words < _SWITCH_MIN_WORDS:
            return None
        if heard == self.language:
            self._pending = None
            return None
        if words >= _FOLLOW_MIN_WORDS or heard == self._pending:
            self._pending = None
            return heard
        self._pending = heard
        return None

    async def _follow(self, session: Session, language: Language) -> None:
        """Move Priya's voice, then the prompt, into ``language``.

        The prompt only once Voqalize has taken the change: a refused change
        leaves the call as it was, and a prompt in Hindi read by the English
        clip is the failure that looks right in every log."""
        try:
            await session.configure(_config(language))
        except RequestRejected as e:
            logger.warning("realty_crm: could not follow the agent into {} ({})", language.value, e)
            return
        logger.info("realty_crm: language {} -> {}", self.language.value, language.value)
        self.language = language
        self.system_instruction = _prompt(language)

    async def respond(self, session: Session) -> AsyncGenerator[Speech, None]:
        async for event in self._fallback.speak_if_silent(self, super().respond(session)):
            yield event

    async def on_rtvi(self, session: Session, msg: RTVIMessage) -> None:
        """The app's events, folded into the mirror. No floor taken, no turn."""
        event = CRM_EVENTS.parse(msg)
        if event is None:
            return
        logger.info("realty_crm: {}", type(event).__voqal_event__)
        if (note := self.apply_event(event)) is not None:
            self.append_note(note)

    def apply_event(self, event: AppEvent) -> str | None:
        """Fold one app event into the mirror; return the note for the model, if any."""
        match event:
            case RecordsLoaded():
                # A message from the app is capped at 64 KB, so a large book
                # arrives in parts, and each part adds to the mirror.
                self.leads |= {str(r["id"]): r for r in event.leads}
                self.properties |= {str(r["id"]): r for r in event.properties}
                self.loaded = True
                return None
            case ScreenSynced():
                self._sync(event)
                return None
            case ScreenShown():
                same_form = self.form is not None and self.form.id == event.record_id
                if event.screen == self.screen and (event.record_id is None or same_form):
                    # Already what the mirror holds: nothing moved.
                    return None
                self.screen = event.screen
                if event.screen in ("lead", "property"):
                    kind: Kind = "lead" if event.screen == "lead" else "property"
                    record = self._records(kind).get(event.record_id or "")
                    self.form = Form(kind, event.record_id, dict(record or {}))
                    what = "opened a lead" if kind == "lead" else "opened a property"
                    if record is None:
                        what = f"started a new {kind}"
                    return self.screen_state.moved(what)
                self.form = None
                return self.screen_state.moved(f"went to the {event.screen} list")
            case ListSearched():
                self.shown[event.kind] = (
                    (f"“{event.text}”", self._typed(event.kind, event.text)) if event.text else None
                )
                where = "leads" if event.kind == "lead" else "properties"
                if not event.text:
                    return self.screen_state.moved(f"cleared the filter on {where}")
                return self.screen_state.moved(f"searched the {where} list by hand")
            case FieldEdited():
                if self.form is None or self.form.kind != event.kind:
                    return None
                if event.value in (None, "", []):
                    self.form.values.pop(event.field, None)
                else:
                    self.form.values[event.field] = event.value
                self.form.dirty = True
                return self.screen_state.moved(
                    f"changed {rec.say(event.field)} on the {event.kind} form"
                )
            case RecordSaved():
                rid = str(event.record["id"])
                self._records(event.kind)[rid] = event.record
                if self.form is not None and self.form.kind == event.kind:
                    self.form = Form(event.kind, rid, dict(event.record))
                # The saved record is what the mirror already held, so this
                # names the id and asks for no read.
                return f"The {event.kind} {rec.title(event.kind, event.record)} was saved as {rid}."
            case SaveRefused():
                if self.form is not None and self.form.kind == event.kind:
                    self.form.dirty = True
                return f"The {event.kind} did not save. It still needs: {', '.join(event.missing)}."
            case RecordUpdated():
                # What update_lead already put in the mirror, as the app saved it.
                self._records(event.kind)[str(event.record["id"])] = event.record
                return None
            case CallsLoaded():
                self.calls = list(event.calls)
                self.calls_allowed = event.allowed
                return None
            case CallToLog():
                call = event.call
                if not any(_same_call(call, c) for c in self.calls):
                    self.calls.insert(0, call)
                who = self._who(call)
                lid = self._lead_for(call.get("phone"))
                then = "log it with log_call" if lid else "offer to add them as a lead"
                return (
                    f"The agent tapped Log it on their call: {self._call_line(call)}. "
                    f"Ask how it went with {who} if they have not said, then {then}."
                )
            case _:
                return None

    def _records(self, kind: Kind) -> dict[str, dict[str, Any]]:
        return self.leads if kind == "lead" else self.properties

    def _sync(self, event: ScreenSynced) -> None:
        self.screen = event.screen
        self.form = None
        if event.screen in ("lead", "property"):
            kind: Kind = "lead" if event.screen == "lead" else "property"
            saved = self._records(kind).get(event.record_id or "")
            values = event.values if event.values is not None else dict(saved or {})
            self.form = Form(kind, event.record_id, dict(values), dirty=event.dirty)
        for kind in ("lead", "property"):
            shown = event.shown.get(kind)
            if shown and isinstance(shown.get("ids"), list):
                self.shown[kind] = (str(shown.get("label") or ""), [str(i) for i in shown["ids"]])
            else:
                self.shown[kind] = None

    def _typed(self, kind: Kind, text: str) -> list[str]:
        """The rows the app's own search box keeps for ``text``."""
        if kind == "lead":
            return rec.find_leads(self.leads, rec.LeadQuery(text=text))
        return rec.find_properties(self.properties, rec.PropertyQuery(text=text))

    # ─── Tools ──────────────────────────────────────────────────────────

    @property
    def tools(self) -> list[Any]:
        return [
            self.read_screen,
            self.find_leads,
            self.find_properties,
            self.match_properties,
            self.open_record,
            self.new_lead,
            self.fill_lead,
            self.new_property,
            self.fill_property,
            self.save,
            self.go_to,
            self.recent_calls,
            self.add_caller,
            self.log_call,
            self.briefing,
            self.update_lead,
            self.end_call,
        ]

    @needs_result_now
    async def read_screen(self) -> str:
        """What the agent's screen shows now: the list and its top rows, or the open
        form's fields and what it still needs to save."""
        self.screen_state.read()
        return screen_prose(self._where(), actor="sales agent")

    def _where(self) -> dict[str, Any]:
        if self.form is not None:
            kind = self.form.kind
            where: dict[str, Any] = {
                "screen": f"{kind} form",
                "record": self.form.id or "new, not saved yet",
                "unsaved changes": "yes" if self.form.dirty else "no",
            }
            fields = rec.LEAD_FIELDS if kind == "lead" else rec.PROPERTY_FIELDS
            filled = {
                rec.say(f): self._spoken(f, self.form.values[f])
                for f in fields
                if self.form.values.get(f) not in (None, "", [])
            }
            where["fields"] = filled or "all empty"
            missing = rec.problems(kind, self.form.values)
            where["still needed to save"] = ", ".join(missing) if missing else "nothing"
            return where
        kind = "lead" if self.screen == "leads" else "property"
        shown = self.shown[kind]
        ids = list(self._records(kind)) if shown is None or not shown[1] else shown[1]
        return {
            "screen": f"{self.screen} list",
            "filter": shown[0] if shown else "none, the whole list",
            "top rows": self._rows(kind, ids) or "none",
        }

    @staticmethod
    def _spoken(name: str, value: Any) -> str:
        if name in ("budget_min", "budget_max", "price", "rent", "deposit"):
            return rec.rupees(int(value))
        return rec.say(value)

    def _rows(self, kind: Kind, ids: list[str]) -> list[str]:
        records = self._records(kind)
        return [
            f"{i}: {rec.title(kind, records[i])}, {rec.summary(kind, records[i])}"
            for i in ids[:_ROWS_READ]
            if i in records
        ]

    def _result(self, kind: Kind, label: str, ids: list[str]) -> str:
        if not ids:
            return f"No {kind}s match {label}. The list on screen is empty."
        rows = "\n".join(self._rows(kind, ids))
        more = len(ids) - min(len(ids), _ROWS_READ)
        tail = f"\n…and {more} more on screen." if more else ""
        return f"On screen now, {label}: {len(ids)} found.\n{rows}{tail}"

    def _not_loaded(self) -> str | None:
        if self.loaded:
            return None
        return "The app has not sent its records yet. Say you are still loading and try again."

    @needs_result_now
    async def find_leads(self, q: LeadSearch) -> str:
        """Search the leads and show the matches on the agent's screen. Every field
        given must hold. Returns the top matches to answer from."""
        if (why := self._not_loaded()) is not None:
            return why
        ids = rec.find_leads(
            self.leads,
            rec.LeadQuery(**q.model_dump(exclude_none=True)),
        )
        label = _label(q.model_dump(exclude_none=True), "leads")
        dropped = self._show("lead", label, ids)
        return self._result("lead", label, ids) + dropped

    @needs_result_now
    async def find_properties(self, q: PropertySearch) -> str:
        """Search the properties and show the matches on the agent's screen. Every
        field given must hold. Returns the top matches to answer from."""
        if (why := self._not_loaded()) is not None:
            return why
        values = q.model_dump(exclude_none=True)
        ids = rec.find_properties(self.properties, rec.PropertyQuery(**values))
        label = _label(values, "properties")
        dropped = self._show("property", label, ids)
        return self._result("property", label, ids) + dropped

    @needs_result_now
    async def match_properties(self, ref: LeadRef) -> str:
        """Show the available properties that fit a lead's requirement: deal, type,
        BHK, city, possession and budget, with the lead's localities first."""
        if (why := self._not_loaded()) is not None:
            return why
        lead_id = ref.lead_id
        lead: dict[str, Any] | None
        on_form = self.form is not None and self.form.kind == "lead"
        if on_form and lead_id in (None, self.form.id):  # type: ignore[union-attr]
            # The form as it stands, saved or not: what the agent just said counts.
            lead = self.form.values  # type: ignore[union-attr]
            lead_id = self.form.id  # type: ignore[union-attr]
        else:
            lead = self.leads.get(lead_id or "")
        if lead is None:
            return "Which lead? Find it first, or open it."
        ids = rec.matches_for(lead, self.properties)
        label = f"matches for {lead.get('name') or lead_id or 'this lead'}"
        dropped = self._show("property", label, ids)
        return self._result("property", label, ids) + dropped

    def _show(self, kind: Kind, label: str, ids: list[str]) -> str:
        dropped = self._drop_form()
        self.shown[kind] = (label, ids)
        self.screen = "leads" if kind == "lead" else "properties"
        action = ShowLeads if kind == "lead" else ShowProperties
        self.session.dispatch(action(ids=ids, label=label))
        landed("Here they are.", "These are on your screen.")
        return dropped

    def _drop_form(self) -> str:
        """Close the open form; say so if that lost unsaved changes."""
        dropped = self.form is not None and self.form.dirty
        self.form = None
        return " The open form's unsaved changes were dropped." if dropped else ""

    async def open_record(self, ref: RecordRef) -> str:
        """Open one lead or property on the agent's screen, in its form."""
        record = self._records(ref.kind).get(ref.id)
        if record is None:
            return f"There is no {ref.kind} {ref.id}. Search for it first."
        dropped = self._drop_form()
        self.screen = ref.kind
        self.form = Form(ref.kind, ref.id, dict(record))
        self.session.dispatch(OpenRecord(kind=ref.kind, id=ref.id))
        landed("It's open.", "Here it is.")
        summary = f"{rec.title(ref.kind, record)}, {rec.summary(ref.kind, record)}"
        return f"{ref.id} is open: {summary}.{dropped}"

    async def new_lead(self, fields: LeadFields) -> str:
        """Open a blank lead capture form, filled with what the agent has said so far."""
        return self._new("lead", fields)

    async def new_property(self, fields: PropertyFields) -> str:
        """Open a blank property capture form, filled with what the agent has said so far."""
        return self._new("property", fields)

    async def fill_lead(self, fields: LeadFields) -> str:
        """Set fields on the open lead form. Opens a new lead if no lead form is open."""
        return self._fill("lead", fields)

    async def fill_property(self, fields: PropertyFields) -> str:
        """Set fields on the open property form. Opens a new property if none is open."""
        return self._fill("property", fields)

    def _new(self, kind: Kind, fields: LeadFields | PropertyFields) -> str:
        values = self._values(fields)
        dropped = self._drop_form()
        self.screen = kind
        # The app opens a new form with its default status; the mirror does too.
        defaults = {"status": "new" if kind == "lead" else "available"}
        self.form = Form(kind, None, defaults | values, dirty=bool(values))
        self.session.dispatch(NewRecord(kind=kind, values=values))
        landed("I've started it.", "It's on your screen.")
        return self._form_result() + dropped

    def _fill(self, kind: Kind, fields: LeadFields | PropertyFields) -> str:
        if self.form is None or self.form.kind != kind:
            return self._new(kind, fields)
        values = self._values(fields)
        for name in fields.clear:
            values[name] = None
        if not values:
            return "Nothing to set."
        for name, value in values.items():
            if value is None:
                self.form.values.pop(name, None)
            else:
                self.form.values[name] = value
        self.form.dirty = True
        self.session.dispatch(SetFields(kind=kind, values=values))
        landed("Done.", "Updated.")
        return self._form_result()

    def _form_result(self) -> str:
        assert self.form is not None
        missing = rec.problems(self.form.kind, self.form.values)
        need = f" To save it still needs {', '.join(missing)}." if missing else " It can be saved."
        return f"The {self.form.kind} form is filled in as said.{need}"

    @needs_result_now
    async def save(self) -> str:
        """Save the open form. Says what is missing instead, if it cannot save."""
        if self.form is None:
            return "No form is open."
        # No stale check here: saving takes what is on screen, whoever typed
        # it, and the app validates it again and answers with the outcome.
        missing = rec.problems(self.form.kind, self.form.values)
        if missing:
            return f"Not saved. It still needs {', '.join(missing)}."
        self.form.dirty = False
        self.session.dispatch(SaveForm(kind=self.form.kind))
        landed("Saved.", "That's saved.")
        return "Saving. The app will confirm with the record's id."

    async def go_to(self, place: Place) -> str:
        """Show the whole leads or properties list. Drops unsaved form changes."""
        dropped = self._drop_form()
        self.screen = place.screen
        self.shown["lead" if place.screen == "leads" else "property"] = None
        self.session.dispatch(GoTo(screen=place.screen))
        landed("Here you go.")
        return f"The {place.screen} list is on screen.{dropped}"

    # ─── The phone ──────────────────────────────────────────────────────

    def _no_calls(self) -> str | None:
        if self.calls_allowed is False:
            return (
                "The app cannot read the call log: the agent has not allowed it. "
                "Ask them to allow Call logs for this app in the phone's settings."
            )
        if not self.calls:
            return "There are no recent calls on the phone."
        return None

    def _lead_for(self, phone: Any) -> str | None:
        """The lead whose mobile is ``phone``, compared on its last ten digits."""
        digits = rec.mobile(str(phone or ""))[-10:]
        if len(digits) < 10:
            return None
        for lid, lead in self.leads.items():
            if rec.mobile(str(lead.get("phone") or ""))[-10:] == digits:
                return lid
        return None

    def _who(self, call: dict[str, Any]) -> str:
        lid = self._lead_for(call.get("phone"))
        if lid is not None:
            return f"{rec.title('lead', self.leads[lid])} ({lid})"
        return str(call.get("name") or _spaced(str(call.get("phone") or "an unknown number")))

    def _call_line(self, call: dict[str, Any]) -> str:
        """One call, the way the agent would say it."""
        direction = str(call.get("direction") or "")
        line = f"{_when(call.get('at'))}, {direction or 'call'}"
        if direction in ("incoming", "outgoing"):
            line += f", {_duration(int(call.get('seconds') or 0))}"
        lid = self._lead_for(call.get("phone"))
        if lid is not None:
            lead = self.leads[lid]
            return f"{line}: {rec.title('lead', lead)}, lead {lid}, {rec.summary('lead', lead)}"
        number = _spaced(rec.mobile(str(call.get("phone") or "")) or "a hidden number")
        if call.get("name"):
            return f"{line}: {number}, in contacts as {call['name']}, not a lead"
        return f"{line}: {number}, not in contacts, not a lead"

    def _pick_call(self, phone: str | None) -> dict[str, Any] | None:
        """The call with ``phone``, or else the latest one the agent actually spoke on."""
        if phone:
            digits = rec.mobile(phone)[-10:]
            return next(
                (c for c in self.calls if rec.mobile(str(c.get("phone") or ""))[-10:] == digits),
                None,
            )
        spoken = (c for c in self.calls if int(c.get("seconds") or 0) > 0)
        return next(spoken, self.calls[0] if self.calls else None)

    @needs_result_now
    async def recent_calls(self, q: CallsQuery) -> str:
        """The agent's latest phone calls, newest first, each with the lead it belongs
        to. Missed calls from leads also show on screen."""
        if (why := self._no_calls()) is not None:
            return why
        calls = [c for c in self.calls if not q.missed_only or c.get("direction") in _MISSED][
            :_CALLS_READ
        ]
        if not calls:
            return "No missed calls." if q.missed_only else "There are no recent calls."
        if q.missed_only:
            ids = list(dict.fromkeys(i for c in calls if (i := self._lead_for(c.get("phone")))))
            if ids:
                self._show("lead", "missed calls", ids)
        return "\n".join(self._call_line(c) for c in calls)

    async def add_caller(self, pick: CallPick) -> str:
        """Start a new lead from a phone call: the person the agent just spoke to, or
        the number they name, with the name from the phone's contacts. If the number
        is already a lead, opens that lead instead."""
        if (why := self._no_calls()) is not None:
            return why
        call = self._pick_call(pick.phone)
        if call is None:
            return f"No recent call from {pick.phone}."
        lid = self._lead_for(call.get("phone"))
        if lid is not None:
            opened = await self.open_record(RecordRef(kind="lead", id=lid))
            return f"That number is already a lead, so it is open instead. {opened}"
        fields = LeadFields.model_validate(
            {
                "name": str(call["name"]) if call.get("name") else None,
                "phone": rec.mobile(str(call.get("phone") or "")) or None,
                "notes": f"First call {_short_date(call.get('at'))}, {call.get('direction') or 'call'}.",
            }
        )
        result = self._new("lead", fields)
        name = "The name is from the phone's contacts." if fields.name else "Ask for their name."
        return f"New lead from the call {self._call_line(call)}. {name} {result}"

    async def log_call(self, entry: CallNote) -> str:
        """Log how a phone call went on its lead: adds a dated line to the notes, sets
        the status and next follow-up if given, and saves."""
        lid = entry.lead_id
        if lid is None and self.form is not None and self.form.kind == "lead" and self.form.id:
            lid = self.form.id
        call = None
        if lid is None:
            call = self._pick_call(None)
            lid = self._lead_for(call.get("phone")) if call else None
            if lid is None:
                if call is None:
                    return "Which lead was the call with?"
                return (
                    f"The latest call was {self._call_line(call)}. "
                    "Offer to add them as a lead with add_caller first."
                )
        lead = self.leads.get(lid)
        if lead is None:
            return f"There is no lead {lid}."
        if call is None:
            call = self._pick_call(str(lead.get("phone") or ""))
        head = f"{rec.today_ist():%d %b}"
        if call is not None:
            direction = str(call.get("direction") or "call")
            head = f"{_short_date(call.get('at'))}, {direction} call"
            if direction in ("incoming", "outgoing"):
                head += f", {_duration(int(call.get('seconds') or 0))}"
        values = entry.model_dump(exclude_none=True, include={"status", "follow_up"})
        return self._update(lid, values, f"{head}: {entry.note}")

    async def update_lead(self, change: LeadUpdate) -> str:
        """Change a lead's status or follow-up date, or add a note, and save, without
        leaving the screen the agent is on. For going through the day's plan."""
        if change.lead_id not in self.leads:
            return f"There is no lead {change.lead_id}. Search for it first."
        values = change.model_dump(exclude_none=True, include={"status", "follow_up"})
        line = f"{rec.today_ist():%d %b}: {change.note}" if change.note else None
        if not values and not line:
            return "Nothing to change."
        return self._update(change.lead_id, values, line)

    def _update(self, lid: str, values: dict[str, Any], line: str | None) -> str:
        lead = self.leads[lid]
        if line:
            values["notes"] = "\n".join(p for p in (str(lead.get("notes") or ""), line) if p)
        self.leads[lid] = lead | values
        if self.form is not None and self.form.kind == "lead" and self.form.id == lid:
            self.form.values |= values
        self.session.dispatch(UpdateRecord(kind="lead", id=lid, values=values))
        landed("Noted.", "Logged.")
        said = [f"status {rec.say(values['status'])}"] if "status" in values else []
        if "follow_up" in values:
            said.append(f"follow-up {values['follow_up']}")
        if line:
            said.append("the note added")
        return f"Saved on {rec.title('lead', self.leads[lid])}: {', '.join(said)}."

    @needs_result_now
    async def briefing(self) -> str:
        """The agent's day: site visits today, follow-ups overdue and due today, and
        missed calls from leads. Shows those leads on screen, in that order."""
        if (why := self._not_loaded()) is not None:
            return why
        today = rec.today_ist().isoformat()
        active = {
            lid: r for lid, r in self.leads.items() if r.get("status") not in ("booked", "lost")
        }
        visits = [
            i
            for i, r in active.items()
            if r.get("status") == "site_visit_scheduled" and r.get("follow_up") == today
        ]
        overdue = [i for i, r in active.items() if r.get("follow_up") and r["follow_up"] < today]
        due = [i for i, r in active.items() if r.get("follow_up") == today and i not in visits]
        since = datetime.combine(rec.today_ist() - timedelta(days=1), datetime.min.time())
        missed = [
            c for c in self.calls if c.get("direction") in _MISSED and _at(c.get("at")) >= since
        ]
        missed_leads = [i for c in missed if (i := self._lead_for(c.get("phone")))]
        overdue.sort(key=lambda i: active[i]["follow_up"])
        ids = list(dict.fromkeys(visits + overdue + due + missed_leads))
        parts: list[str] = []
        for name, group in (
            ("Site visits today", visits),
            ("Follow-ups overdue", overdue),
            ("Follow-ups due today", due),
        ):
            if group:
                parts.append(f"{name}:\n" + "\n".join(self._rows("lead", group)))
        if missed:
            parts.append(
                "Missed calls since yesterday:\n" + "\n".join(map(self._call_line, missed))
            )
        elif self.calls_allowed is False:
            parts.append("Missed calls: unknown, the app may not read the call log.")
        if not parts:
            return "Nothing due today: no site visits, no follow-ups, no missed calls."
        if ids:
            self._show("lead", "today's plan", ids)
        return "\n\n".join(parts)

    async def end_call(self) -> str:
        """Hang up, only when the agent says goodbye or asks to end the call. Say your
        goodbye in the same reply."""
        if not _GOODBYE.search(self._last_said):
            logger.warning(
                "realty_crm: end_call refused; the agent said {!r}", self._last_said[:120]
            )
            return "Not ended: the agent did not say goodbye or ask to end. Keep helping."
        self.session.dispatch(EndCall())
        landed("Bye for now.")
        return "Ending the call after your goodbye."

    def _values(self, fields: LeadFields | PropertyFields) -> dict[str, Any]:
        """The fields the model set: mobile numbers down to their ten digits, and
        each locality spelled as the book already spells it."""
        values = fields.model_dump(exclude_none=True, exclude={"clear"})
        for name in ("phone", "owner_phone"):
            if name in values:
                values[name] = rec.mobile(values[name])
        known = rec.known_localities(self.leads, self.properties)
        if "locality" in values:
            values["locality"] = rec.spell_locality(values["locality"], known)
        if "localities" in values:
            values["localities"] = ", ".join(
                rec.spell_locality(p.strip(), known)
                for p in str(values["localities"]).split(",")
                if p.strip()
            )
        return values


#: What the agent says when they want the call over. end_call is refused unless
#: their last words match: a model left to judge alone has hung up mid-call.
_GOODBYE = re.compile(
    r"\b(bye|goodbye|good night|see you|talk (to you )?later|gotta go|got to go|have to go|"
    r"need to go|i'?m done|that'?s all|that'?s it|end (the |this )?call|hang up|disconnect|"
    r"alvida|call (kaat|band) (do|karo))\b|बाय|अलविदा|बस इतना ही|कॉल (काट|बंद) (दो|करो)",
    re.IGNORECASE,
)


#: How many calls recent_calls reads out.
_CALLS_READ = 8
_MISSED = ("missed", "rejected")


def _same_call(a: dict[str, Any], b: dict[str, Any]) -> bool:
    return a.get("at") == b.get("at") and a.get("phone") == b.get("phone")


def _at(value: Any) -> datetime:
    try:
        return datetime.fromisoformat(str(value)).replace(tzinfo=None)
    except ValueError:
        return datetime.min


def _when(value: Any) -> str:
    """A call's time as the agent would say it: "today 10:42", "yesterday 18:05"."""
    at = _at(value)
    if at == datetime.min:
        return "at an unknown time"
    day: date = at.date()
    today = rec.today_ist()
    if day == today:
        return f"today {at:%H:%M}"
    if day == today - timedelta(days=1):
        return f"yesterday {at:%H:%M}"
    return f"{at:%a %d %b %H:%M}"


def _short_date(value: Any) -> str:
    at = _at(value)
    return f"{(at.date() if at != datetime.min else rec.today_ist()):%d %b}"


def _duration(seconds: int) -> str:
    if seconds < 60:
        return f"{seconds} sec"
    return f"{round(seconds / 60)} min"


def _spaced(number: str) -> str:
    """A ten-digit mobile the way it is read: 98765 43210."""
    return f"{number[:5]} {number[5:]}" if len(number) == 10 and number.isdigit() else number


def _label(query: dict[str, Any], noun: str) -> str:
    """The chip the app shows over a filtered list, in the agent's words."""
    bits: list[str] = []
    for key in ("status", "bhk", "furnishing", "property_type"):
        if key in query:
            bits.append(rec.say(query[key]))
    if "deal" in query:
        bits.append("to buy" if query["deal"] == "buy" else "to rent")
    if "listing" in query:
        bits.append("for sale" if query["listing"] == "sale" else "for rent")
    if "city" in query:
        bits.append(f"in {rec.say(query['city'])}")
    if "source" in query:
        bits.append(f"from {rec.say(query['source'])}")
    if "max_amount" in query:
        bits.append(f"up to {rec.rupees(query['max_amount'])}")
    if "min_amount" in query:
        bits.append(f"from {rec.rupees(query['min_amount'])}")
    if query.get("amenities"):
        bits.append(f"with {rec.say(query['amenities'])}")
    if "follow_up_by" in query:
        bits.append(f"follow-up by {query['follow_up_by']}")
    if "text" in query:
        bits.append(f"“{query['text']}”")
    return f"{noun} " + " ".join(bits) if bits else f"all {noun}"
