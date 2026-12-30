"""AuraBrain — the Aura Bank L1 banking support assistant, hosted in the control plane.

A ``voqalize.sdk.Brain`` (LLM + screen-driving tools + per-session state). It began
as a verbatim port of an in-process brain that ran inside the voice runtime; that
runtime is gone, and a brain has been a WebSocket the runtime dials ever since.
Voqalize dials this brain's WebSocket per session; ``respond`` runs Gemini's
function calls itself, and **a turn is one request** unless it called a tool
marked ``@needs_result_now``: each call runs as it arrives, its result is filed in
the context, and the model reads it with the customer's next message. The prompt
spends that on **one spoken line per customer question**, at the top, in the same
response as every screen call the answer needs — a line that waits on a result
would wait for the customer to speak again, and a turn that spends five
utterances on one answer is the thing they remember. The marked tools are the
reads the model has to answer *from*: the screen, the calculator's figure, the
balance, the statement, and a ticket's reference.

This is the most complex demo — it fuses three workstreams:

  * **Authenticated account tools** (``show_auth_popup`` → ``choose_account`` →
    ``get_account_balance`` / ``get_statement``, plus ``choose_credit_card`` →
    ``show_card_controls``). These are the demo's security story: a
    sign-in handle the LLM can only *pass back* — it can never produce one, because it
    is minted only when the customer authorises the on-screen sign-in, is held here,
    and is checked against what this session actually minted.
  * **Journey upsell / cross-sell** — the forex-card + FD cross-sells baked into the
    system prompt.
  * **Knowledge embed** — the KB/video/facts guides plus ``aura_facts.md`` (copied
    verbatim, because a brain shares no code with the voice runtime) interpolated
    into the prompt.

Two mechanics carry the demo, and both run through :meth:`on_rtvi`:

  * **Nothing waits on the customer.** ``show_auth_popup`` / ``choose_account`` /
    ``choose_credit_card`` put a dialog on screen and return in the same breath. What
    the customer then does arrives later as a browser message, and the brain appends a
    line of context saying what happened and handing over whatever it produced — the
    sign-in handle, the chosen account. A tool that awaited the customer would mute their
    mic exactly while asking them to act, and would model a handshake that does not
    exist: they may never do it, may do it in five minutes, or may have done it
    already. What the customer did is answered on the next idle stimulus — a tap is
    an answer, but it arrives on a callback that may not speak, so ``on_user_idle``
    is where Aria takes the floor once the customer is genuinely quiet.
  * **The screen is read, never remembered.** Aria keeps her own mirror of the
    page — patched by :meth:`_mirror` on her own commands and by :meth:`apply_event`
    on the customer's typed gestures — and it is never appended to the model's
    context. A production call that did append the browser's snapshot put the same
    screen in front of the model over and over, every copy labelled authoritative and
    none of them dated, and the model read one aloud instead of answering from it.
    What goes into the context now is one line naming *what the customer did*, never
    what the screen now says; the screen itself is read through
    ``get_screen_context``, which is local, free and silent.
    ``ScreenState.version`` is what makes that safe rather than hopeful: a tool aimed
    at a video or a form the customer has moved since the model last read refuses
    instead of acting on it. See ``voqalize_demos.screen`` for the whole story, and
    ``app_events.py`` for the gestures themselves.

The LLM's ``genai.Client`` is **dependency-injected**; the brain owns the
prompt, the tool schemas, and this session's auth/selection/screen state. The
conversation record is framework-owned (``interaction.conversation``), rebuilt into
Gemini's working context each turn by the :class:`GeminiBrain` base.
"""

from __future__ import annotations

import contextlib
import hmac
import os
import random
import re
import secrets
import time
from collections.abc import AsyncGenerator, Callable
from datetime import UTC, date, datetime, timedelta
from typing import Any, Literal, get_args

from google import genai
from google.genai import types
from loguru import logger
from pydantic import BaseModel, Field
from voqalize_demos import (
    DEFAULT_MODEL,
    PATIENCE,
    PHRASES,
    FallbackLine,
    GeminiBrain,
    ScreenState,
    landed,
    needs_result_now,
    phrase,
    screen_prose,
)
from voqalize_demos.silent_turn import Phrase

from voqalize.sdk import (
    Action,
    RequestRejected,
    RTVIMessage,
    Session,
    Speech,
    UserIdle,
    UserMessage,
)
from voqalize.sdk.wire import Config, IdleConfig, Language, SttConfig, TtsConfig

from .app_events import (
    AURA_EVENTS,
    AccountCancelled,
    AccountSelected,
    ApplicationStarted,
    ApplicationSubmitted,
    ArticleOpened,
    AuraEvent,
    AuthCancelled,
    AuthCompleted,
    CalculatorChanged,
    CalculatorOpened,
    CardCancelled,
    CardControlsSaved,
    CardSelected,
    CategoryOpened,
    ContactClosed,
    FieldFilled,
    ForexLeadSubmitted,
    HelpCenterOpened,
    HomeOpened,
    VideoPaused,
    VideoProgressed,
    VideoResumed,
    VideoSeeked,
)
from .content import AURA_FACTS

AGENT_NAME = "Aria"

# The page's `avatar` field picks who answers, and the voice is part of who. A
# face read as one gender speaking in the other is the first thing anyone
# notices, so the voice follows the face, never the reverse — and so does the
# grammar. Hindi, Marathi and Punjabi put the speaker's gender on the verb ("bol
# rahi hoon" / "bol raha hoon"), so each persona has its own greetings
# (`_GREETINGS`) and the prompt names the forms to use (`_gender_rule`).
#
# The key is the avatar character's name. Aria wears `ananya`; she wore `tara`
# until 2026-11-11. The man's seat is `rohan` (he was `tushar` until 2026-11-30).
#
# Each persona names a voice per language, keyed by the page's language name.
# Rohan's one voice speaks all eleven. No woman's voice does: `ananya` has no
# Kannada, Malayalam, Tamil or Telugu, and `meera` has no Bengali, Gujarati or
# Punjabi, so Aria speaks with ananya's voice (her own face) wherever it has the
# language and with meera's for the four southern languages it lacks.
_ARIA_VOICES: dict[str, str] = {
    "English": "aurivox-1/ananya",
    "Hindi": "aurivox-1/ananya",
    "Bengali": "aurivox-1/ananya",
    "Gujarati": "aurivox-1/ananya",
    "Marathi": "aurivox-1/ananya",
    "Odia": "aurivox-1/ananya",
    "Punjabi": "aurivox-1/ananya",
    "Kannada": "aurivox-1/meera",
    "Malayalam": "aurivox-1/meera",
    "Tamil": "aurivox-1/meera",
    "Telugu": "aurivox-1/meera",
}
_ROHAN_VOICES: dict[str, str] = dict.fromkeys(_ARIA_VOICES, "aurivox-1/rohan")

#: Google's TTS model, named by the deploy where speech serves it (dev only,
#: `demos/cloudbuild.brains-vm.yaml`); unset, the desk speaks with Aurivox. It is
#: a setting and not a fallback because Voqalize does not refuse an unserved
#: voice at `configure`: the greeting would go out in the agent's default voice.
_TTS_MODEL = os.environ.get("AURA_TTS_MODEL", "").strip()


def _voices(aurivox: dict[str, str], google: str) -> dict[str, str]:
    """A persona's voice per language: `google`, one voice for every language,
    when the deploy names Google's model; else its Aurivox voices. Only Google's
    Indian voices have recorded acknowledgements in speech; another voice's are
    rendered on the call and come late."""
    return dict.fromkeys(aurivox, f"{_TTS_MODEL}/{google}") if _TTS_MODEL else aurivox


_PERSONAS: dict[str, tuple[str, dict[str, str], str]] = {
    "ananya": (AGENT_NAME, _voices(_ARIA_VOICES, "en-in-csagent-5"), "woman"),
    "rohan": ("Rohan", _voices(_ROHAN_VOICES, "en-in-csagent-1"), "man"),
}

# Who answers when the page names no one, or someone this brain does not know —
# a page cached from before a rename sends `tara`, and Aria should still pick up.
# A cached page that still asks for the man by his old face's name gets Rohan.
_DEFAULT_PERSONA = "ananya"
_PERSONA_ALIASES = {"tushar": "rohan"}


# ── Calculator maths (verbatim from the managed aura bot / browser store.tsx) ──


def _compute_calc(kind: str, i: dict[str, float]) -> dict[str, float]:
    """EMI / FD-maturity / loan-eligibility maths — kept identical to the
    browser's ``computeCalc`` (store.tsx) so a spoken figure and the on-screen
    figure always agree."""
    if kind == "emi":
        p = float(i.get("principal", 0) or 0)
        n = int(i.get("tenure_months", 0) or 0)
        r = float(i.get("annual_rate", 0) or 0) / 1200
        if not p or not n:
            return {"emi": 0, "total_interest": 0, "total_payment": 0}
        emi = (p * r * (1 + r) ** n) / ((1 + r) ** n - 1) if r > 0 else p / n
        total = emi * n
        return {
            "emi": round(emi),
            "total_payment": round(total),
            "total_interest": round(total - p),
        }
    if kind == "fd":
        p = float(i.get("principal", 0) or 0)
        years = float(i.get("tenure_months", 0) or 0) / 12
        r = float(i.get("annual_rate", 0) or 0) / 100
        maturity = p * (1 + r / 4) ** (4 * years)  # quarterly compounding
        return {"maturity": round(maturity), "interest": round(maturity - p)}
    # eligibility
    income = float(i.get("monthly_income", 0) or 0)
    existing = float(i.get("existing_emi", 0) or 0)
    n = int(i.get("tenure_months", 0) or 0)
    r = float(i.get("annual_rate", 0) or 0) / 1200
    max_emi = max(0.0, 0.5 * income - existing)
    max_loan = (
        (max_emi * ((1 + r) ** n - 1) / (r * (1 + r) ** n)) if (r > 0 and n > 0) else max_emi * n
    )
    return {"max_emi": round(max_emi), "max_loan": round(max_loan)}


def _num(value: float) -> str:
    """A figure the model can read back without meeting scientific notation."""
    return f"{value:,.0f}" if float(value).is_integer() else f"{value:,.2f}"


def _pairs(mapping: dict[str, float]) -> str:
    return ", ".join(f"{k.replace('_', ' ')} {_num(v)}" for k, v in mapping.items())


_CALC_NAMES = {"emi": "EMI", "fd": "FD maturity", "eligibility": "loan eligibility"}


def _ticket_reference() -> str:
    return "AX" + "".join(random.choices("0123456789", k=7))


# Sensible calculator defaults — kept identical to store.tsx CALC_DEFAULTS. So the
# customer only needs to give the AMOUNT (or income); rate / tenure / existing-EMI
# fall back to these unless they say otherwise.
_CALC_DEFAULTS: dict[str, dict[str, float]] = {
    "emi": {"annual_rate": 10.5, "tenure_months": 60},
    "fd": {"annual_rate": 7.0, "tenure_months": 60},
    "eligibility": {"annual_rate": 10.5, "tenure_months": 60, "existing_emi": 0},
}


# ── Authenticated account access (demo) ────────────────────────────────────────
# The property being demonstrated is that the LLM can only *pass back* the
# ``authenticated_context`` it was handed — it can never produce one, because the
# only code path that mints one runs when the browser reports the customer
# completed the on-screen sign-in. What the handle *is* does not carry that
# property; being held server-side and compared by identity does.
#
# It was a signed HS256 JWT, and the signature bought nothing here: nothing but
# this brain ever verifies it, and the claims are the same hardcoded demo customer
# every call. What it cost was 324 characters the model had to reproduce byte for
# byte across up to eight tool hops, in a context that also held the whole screen
# state — and a call in production where the model got one character wrong, the
# tool answered "not authenticated", and the customer heard that the sign-in they
# had just completed had not worked. Six characters cannot drift the same way, and
# when they do the log says which of "mangled it" and "never had one" happened.
#
# 32**6 is about a billion, out of reach of a model guessing inside one call, and
# the alphabet is Crockford's — no I, L, O or U, so nothing in it can be confused
# for a digit or spell anything.
_HANDLE_ALPHABET = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"
_HANDLE_LENGTH = 6
_AUTH_TTL_SECONDS = 30 * 60

# How long a customer has to be quiet before Aria may take the floor. This is what
# makes a tap an answer: the dialogs return at once and the customer replies on
# screen, so without an idle stimulus nobody would ever be given a turn in which to
# say "you're in — which account?" and the call would stall on a silence the
# customer thinks they already answered. Short, because it is the latency between
# the tap and the acknowledgement; harmless when nothing was tapped, because
# ``on_user_idle`` stays silent unless the screen owes the customer a reply.
_IDLE_MS = 3000


# ─── Aria's mirror of the page ─────────────────────────────────────────────────
# The one copy of what is on screen, patched from both directions and read back by
# ``get_screen_context``. The keys go to the model verbatim, so they are written as
# a reader would say them; ``_trim`` drops the ones that are not there at all, so a
# home page does not read as a list of fourteen empty tools.
def _blank_screen() -> dict[str, Any]:
    """Where every call starts: the Aura Bank home page, nothing else open."""
    return {
        "screen": "home",
        "the category": None,
        "the open article": None,
        "the clip": None,
        "the helpline panel": None,
        "the calculator": None,
        "the application": None,
        "the comparison": None,
        "the branch results": None,
        "the checklist": None,
        "what we sent to their phone": None,
        "the ticket we raised": None,
        "signed in": "no",
        "their name": None,
        "the account they picked": None,
        "the card they picked": None,
        "the card controls": None,
        "the forex card": None,
    }


# The fields each application form renders, in order — the same templates the
# browser holds, for the same reason ``_compute_calc`` is duplicated above: a form
# Aria describes and a form the customer sees must be the same form, and the
# browser is where it is drawn.
_APPLY_FIELDS: dict[str, list[str]] = {
    "savings": ["name", "mobile", "email", "city", "pan"],
    "credit_card": ["name", "mobile", "email", "employment", "monthly_income"],
    "loan": ["name", "mobile", "loan_amount", "monthly_income", "tenure_years"],
}


def _trim(row: Any) -> Any:
    """The same row with everything empty taken out, recursively.

    An empty field read back as a fact is how a model comes to talk about a form
    that is not on screen. ``False`` and ``0`` survive — a limit of zero and a
    toggle that is off are both answers."""
    if isinstance(row, dict):
        out = {k: _trim(v) for k, v in row.items()}  # pyright: ignore[reportUnknownVariableType]
        return {k: v for k, v in out.items() if v is not None and v != "" and v != [] and v != {}}
    if isinstance(row, list):
        return [_trim(v) for v in row]  # pyright: ignore[reportUnknownVariableType]
    return row


# ─── Language ──────────────────────────────────────────────────────────────────
# The user picks the language on the page, before the call exists, so it rides
# the connect request in ``init`` and this brain reads it in
# ``on_session_start``: the greeting is spoken in it, and it is the language the
# call starts in.
#
# **Then the call follows the customer.** The recognizer is ``likhita``,
# listening for every language on the page with the picked one first, and it says
# on each turn which language it heard (``msg.language``). When the customer has
# moved into another language on the page — one long turn in it, or two short
# ones in a row (``_LanguageBelief``) — the turn's reply is spoken in it: both legs, the voice
# and the prompt move before the reply is generated (``_follow``), and the page's
# language chip moves with them (``LanguageChanged``). The change lands before the
# reply's first word: TTS takes it from the next speech unit.
#
# **Or the customer asks for one.** "Can you talk in Tamil?" is said in Hindi, so
# the language heard is no help; the model calls ``switch_language``, which moves
# the call the same way (``_follow``). A language asked for holds until the
# customer has spoken it or asks for another (``_LanguageBelief``): people ask for
# Tamil and go on in Hindi, and following that turn would undo the request.
#
# The catalogue is exactly the languages Aurivox has reference clips for —
# no more, because naming a language TTS cannot speak is refused at the call site
# rather than silently substituted, and no fewer, because a bank that serves a
# state should answer in that state's language.
#
# **Only the voice moves.** The screen — every article, video, checklist and
# button — stays in English, and the prompt says so explicitly below. This is not
# a shortcut: the customer is looking at Aura's real, English help pages, and an
# assistant that reads a Tamil sentence off an English screen is describing what
# is in front of them rather than replacing it.
_LANG_BY_NAME: dict[str, Language] = {
    "English": Language.EN,
    "Hindi": Language.HI,
    "Bengali": Language.BN,
    "Gujarati": Language.GU,
    "Kannada": Language.KN,
    "Malayalam": Language.ML,
    "Marathi": Language.MR,
    "Odia": Language.OR,
    "Punjabi": Language.PA,
    "Tamil": Language.TA,
    "Telugu": Language.TE,
}

LanguageName = Literal[
    "English",
    "Hindi",
    "Bengali",
    "Gujarati",
    "Kannada",
    "Malayalam",
    "Marathi",
    "Odia",
    "Punjabi",
    "Tamil",
    "Telugu",
]

_DEFAULT_LANGUAGE: LanguageName = "English"

# The native script each language is written in, named in the prompt so the model
# cannot answer Tamil in Latin transliteration — which TTS then reads as English
# and the customer hears as gibberish.
_SCRIPT: dict[LanguageName, str] = {
    "English": "the Latin alphabet",
    "Hindi": "Devanagari",
    "Bengali": "Bengali script",
    "Gujarati": "Gujarati script",
    "Kannada": "Kannada script",
    "Malayalam": "Malayalam script",
    "Marathi": "Devanagari",
    "Odia": "Odia script",
    "Punjabi": "Gurmukhi",
    "Tamil": "Tamil script",
    "Telugu": "Telugu script",
}


def _resolve_language(payload: dict[str, Any]) -> LanguageName:
    """The language the page sent, or English.

    Anything unrecognised reads as English rather than raising. The page owns
    this field and offers a closed list, so a value that is not in the table is a
    stale build talking to a new brain — and a demo that answers in the wrong
    language is recoverable in a way one that refuses to connect is not.
    """
    name = str(payload.get("language", "")).strip()
    if name in _LANG_BY_NAME:
        return name  # type: ignore[return-value]
    return _DEFAULT_LANGUAGE


# The opener, per language — a complete fixed sentence, spoken straight to TTS
# with no LLM call so the demo greets the instant the session connects. Written
# rather than translated at runtime for the same reason it is written at all: it
# is the one line said before any model has run.
#
# Odia's opener was written for the call, not translated, and reviewed by
# Gemini (gemini-pro-latest, with gemini-3.8-flash on the brand) on 2026-11-11:
# natural for a support line, କିପରି ("how") over କେଉଁଥିରେ ("in what"), and Aura
# spelled ଅରା, which Odia reads /ɔra/ as it reads ଅଗଷ୍ଟ — ଆଉରା would say
# "a-u-ra". No native speaker has heard it yet.
_GREETING: dict[LanguageName, str] = {
    "English": f"Hi, I'm {AGENT_NAME} from Aura Bank support. What can I help you with today?",
    "Hindi": ("नमस्ते, मैं आरिया बोल रही हूँ, ऑरा बैंक सपोर्ट से। आज मैं आपकी किस चीज़ में मदद कर सकती हूँ?"),
    "Bengali": ("নমস্কার, আমি আরিয়া, অরা ব্যাঙ্ক সাপোর্ট থেকে বলছি। আজ আমি আপনাকে কী সাহায্য করতে পারি?"),
    "Gujarati": ("નમસ્તે, હું આરિયા, ઓરા બેંક સપોર્ટ તરફથી બોલું છું. આજે હું તમને શેમાં મદદ કરી શકું?"),
    "Kannada": (
        "ನಮಸ್ಕಾರ, ನಾನು ಆರಿಯಾ, ಔರಾ ಬ್ಯಾಂಕ್ ಸಪೋರ್ಟ್‌ನಿಂದ ಮಾತನಾಡುತ್ತಿದ್ದೇನೆ. ಇಂದು ನಾನು ನಿಮಗೆ ಏನು ಸಹಾಯ ಮಾಡಬಹುದು?"
    ),
    "Malayalam": ("നമസ്കാരം, ഞാൻ ആരിയ, ഓറ ബാങ്ക് സപ്പോർട്ടിൽ നിന്നാണ്. ഇന്ന് ഞാൻ നിങ്ങളെ എന്തിൽ സഹായിക്കാം?"),
    "Marathi": ("नमस्कार, मी आरिया, ऑरा बँक सपोर्टकडून बोलतेय. आज मी तुम्हाला कशात मदत करू शकते?"),
    "Odia": ("ନମସ୍କାର, ମୁଁ ଆରିଆ, ଅରା ବ୍ୟାଙ୍କ ସପୋର୍ଟରୁ କହୁଛି। ଆଜି ମୁଁ ଆପଣଙ୍କୁ କିପରି ସାହାଯ୍ୟ କରିପାରିବି?"),
    "Punjabi": ("ਸਤ ਸ੍ਰੀ ਅਕਾਲ, ਮੈਂ ਆਰੀਆ ਹਾਂ, ਔਰਾ ਬੈਂਕ ਸਪੋਰਟ ਤੋਂ। ਅੱਜ ਮੈਂ ਤੁਹਾਡੀ ਕਿਸ ਚੀਜ਼ ਵਿੱਚ ਮਦਦ ਕਰ ਸਕਦੀ ਹਾਂ?"),
    "Tamil": (
        "வணக்கம், நான் ஆரியா, ஔரா வங்கி ஆதரவு பிரிவிலிருந்து பேசுகிறேன். இன்று உங்களுக்கு எதில் உதவ முடியும்?"
    ),
    "Telugu": ("నమస్తే, నేను ఆరియా, ఔరా బ్యాంక్ సపోర్ట్ నుండి మాట్లాడుతున్నాను. ఈరోజు నేను మీకు ఏమి సహాయం చేయగలను?"),
}

# Rohan's: the same sentences in masculine grammar. Only Hindi, Marathi and
# Punjabi change beyond the name (रहा/सकता, बोलतोय/शकतो, ਸਕਦਾ); every other
# language here puts no gender on a first-person present.
_GREETING_ROHAN: dict[LanguageName, str] = {
    "English": "Hi, I'm Rohan from Aura Bank support. What can I help you with today?",
    "Hindi": ("नमस्ते, मैं रोहन बोल रहा हूँ, ऑरा बैंक सपोर्ट से। आज मैं आपकी किस चीज़ में मदद कर सकता हूँ?"),
    "Bengali": ("নমস্কার, আমি রোহন, অরা ব্যাঙ্ক সাপোর্ট থেকে বলছি। আজ আমি আপনাকে কী সাহায্য করতে পারি?"),
    "Gujarati": ("નમસ્તે, હું રોહન, ઓરા બેંક સપોર્ટ તરફથી બોલું છું. આજે હું તમને શેમાં મદદ કરી શકું?"),
    "Kannada": (
        "ನಮಸ್ಕಾರ, ನಾನು ರೋಹನ್, ಔರಾ ಬ್ಯಾಂಕ್ ಸಪೋರ್ಟ್‌ನಿಂದ ಮಾತನಾಡುತ್ತಿದ್ದೇನೆ. ಇಂದು ನಾನು ನಿಮಗೆ ಏನು ಸಹಾಯ ಮಾಡಬಹುದು?"
    ),
    "Malayalam": ("നമസ്കാരം, ഞാൻ രോഹൻ, ഓറ ബാങ്ക് സപ്പോർട്ടിൽ നിന്നാണ്. ഇന്ന് ഞാൻ നിങ്ങളെ എന്തിൽ സഹായിക്കാം?"),
    "Marathi": ("नमस्कार, मी रोहन, ऑरा बँक सपोर्टकडून बोलतोय. आज मी तुम्हाला कशात मदत करू शकतो?"),
    "Odia": ("ନମସ୍କାର, ମୁଁ ରୋହନ, ଅରା ବ୍ୟାଙ୍କ ସପୋର୍ଟରୁ କହୁଛି। ଆଜି ମୁଁ ଆପଣଙ୍କୁ କିପରି ସାହାଯ୍ୟ କରିପାରିବି?"),
    "Punjabi": ("ਸਤ ਸ੍ਰੀ ਅਕਾਲ, ਮੈਂ ਰੋਹਨ ਹਾਂ, ਔਰਾ ਬੈਂਕ ਸਪੋਰਟ ਤੋਂ। ਅੱਜ ਮੈਂ ਤੁਹਾਡੀ ਕਿਸ ਚੀਜ਼ ਵਿੱਚ ਮਦਦ ਕਰ ਸਕਦਾ ਹਾਂ?"),
    "Tamil": (
        "வணக்கம், நான் ரோஹன், ஔரா வங்கி ஆதரவு பிரிவிலிருந்து பேசுகிறேன். இன்று உங்களுக்கு எதில் உதவ முடியும்?"
    ),
    "Telugu": ("నమస్తే, నేను రోహన్, ఔరా బ్యాంక్ సపోర్ట్ నుండి మాట్లాడుతున్నాను. ఈరోజు నేను మీకు ఏమి సహాయం చేయగలను?"),
}

_GREETINGS: dict[str, dict[LanguageName, str]] = {"ananya": _GREETING, "rohan": _GREETING_ROHAN}


#: The recognizer that hears every language on the page in one call and names,
#: per turn, the one it heard. ``audira`` hears one language per session.
_STT_MODEL = "likhita"

#: The fewest words a turn needs to count toward another language at all. A
#: one-word turn — "OK", "हाँ", "yes" — is said the same way in every language on
#: the page, so the language the recognizer tags it with says nothing about which
#: one the customer means to speak.
_SWITCH_MIN_WORDS = 2

#: The fewest words a turn needs to move the call into another language on its
#: own. A shorter one ("हाँ जी ठीक है", "okay thank you") is written in the language
#: it was spoken in, but a bilingual customer drops those into either language;
#: it moves the call only when the turn before it was heard in the same language
#: (``_LanguageBelief``). The recognizer tags each turn alone and keeps no view of
#: which language the customer is speaking; this brain does (owner, 2026-12-08:
#: short turns cannot flip the language, and the belief stays in the brain until
#: we learn what it should be).
_FOLLOW_MIN_WORDS = 4

#: The page's languages ``likhita`` cannot choose between per turn, so it
#: refuses a list that names one, whole. They stay off the list the recognizer
#: listens for; a call the customer starts in one hears that language alone, on
#: ``audira``, and does not follow them out of it.
_ONE_LANGUAGE_ONLY: frozenset[LanguageName] = frozenset({"Odia"})

#: A recognizer tag back to the page's name for the language.
_NAME_BY_TAG: dict[str, LanguageName] = {
    tag.value: name  # type: ignore[misc]
    for name, tag in _LANG_BY_NAME.items()
}


def _listening_for(primary: LanguageName) -> tuple[Language, ...]:
    """Every language on the page, ``primary`` first.

    First matters: a short turn the recognizer cannot place is heard in the
    primary language, so the call's current language leads the list and the rest
    are the languages the customer may move into. Every one pairs: the page offers
    English and languages of India, and those pair with each other. The languages
    ``likhita`` cannot route (``_ONE_LANGUAGE_ONLY``) are left out."""
    return (
        _LANG_BY_NAME[primary],
        *(t for n, t in _LANG_BY_NAME.items() if n != primary and n not in _ONE_LANGUAGE_ONLY),
    )


class _LanguageBelief:
    """Which page language the customer is speaking, from the turns so far.

    A turn of ``_FOLLOW_MIN_WORDS`` words or more in another language moves it.
    A turn of fewer, but at least ``_SWITCH_MIN_WORDS``, moves it only when the
    turn before it that said anything was heard in the same language; a turn in
    the call's own language clears that. A turn that says nothing (``_heard_in``)
    changes nothing. After the customer asked for the call's language
    (:meth:`asked`), nothing moves it until they have been heard speaking it."""

    def __init__(self) -> None:
        self._pending: LanguageName | None = None
        self._asked = False

    def asked(self) -> None:
        """The call is in a language the customer asked for."""
        self._pending = None
        self._asked = True

    def follow(self, current: LanguageName, msg: UserMessage) -> LanguageName | None:
        """The language the call should move into on ``msg``, or ``None`` to stay."""
        heard = _heard_in(msg)
        if heard is None:
            return None
        if heard == current:
            self._pending = None
            self._asked = False
            return None
        if self._asked:
            return None
        if len(msg.text.split()) >= _FOLLOW_MIN_WORDS or heard == self._pending:
            self._pending = None
            return heard
        self._pending = heard
        return None


#: Hindi's commonest words as ``likhita`` spells them in Latin letters. It hears
#: Hindi mixed with English on its English side, writes it in Latin script and
#: tags the turn ``en``, so on the tag alone "mera balance kitna hai" would move a
#: Hindi call into English. None of these is an English word.
_LATIN_HINDI: frozenset[str] = frozenset(
    {
        "aap",
        "aapka",
        "abhi",
        "apna",
        "apne",
        "apni",
        "aur",
        "batao",
        "bataiye",
        "batayein",
        "bhi",
        "chahiye",
        "dijiye",
        "dikhao",
        "dikhaiye",
        "gaya",
        "haan",
        "hai",
        "hain",
        "hoga",
        "hoon",
        "hota",
        "isko",
        "iska",
        "kab",
        "kahan",
        "kaise",
        "kaisa",
        "karna",
        "karo",
        "karein",
        "kaun",
        "kitna",
        "kitne",
        "kitni",
        "kya",
        "kyun",
        "kyon",
        "mera",
        "mere",
        "meri",
        "mein",
        "mujhe",
        "mujhko",
        "nahi",
        "nahin",
        "raha",
        "rahi",
        "sakta",
        "sakte",
        "sakti",
        "theek",
        "thik",
        "tha",
        "woh",
        "wala",
        "yeh",
    }
)
#: How many different ones make the turn Hindi: a lone "haan" in an English
#: sentence does not.
_LATIN_HINDI_MIN_WORDS = 2


def _is_latin_hindi(text: str) -> bool:
    words = set(re.findall(r"[a-z]+", text.lower()))
    return len(words & _LATIN_HINDI) >= _LATIN_HINDI_MIN_WORDS


def _heard_in(msg: UserMessage) -> LanguageName | None:
    """The page language this turn was heard in, or ``None`` when it says nothing.

    ``None`` for an untagged turn, a tag outside the page's list, and a turn too
    short to be evidence of a language (``_SWITCH_MIN_WORDS``)."""
    if len(msg.text.split()) < _SWITCH_MIN_WORDS:
        return None
    tag = msg.language.split("-")[0].lower()
    if tag == "en" and _is_latin_hindi(msg.text):
        return "Hindi"
    return _NAME_BY_TAG.get(tag)


def _config(language_name: LanguageName, voice: str | None = None, *, multi: bool = True) -> Config:
    """Both legs on the same language, and the idle timeout that makes a tap an answer.

    The voice defaults to Aria's for the language (``_ARIA_VOICES``). The
    recognizer listens for every language on the page (``_listening_for``) with
    this one first; ``multi=False`` is the one-language recognizer, for a
    Voqalize that predates ``likhita``. Naming one leg and not the other is
    refused at the call site rather than half-applied, which is why they are
    written together here and never apart.
    """
    language = _LANG_BY_NAME[language_name]
    multi = multi and language_name not in _ONE_LANGUAGE_ONLY
    if voice is None:
        voice = _ARIA_VOICES[language_name]
    return Config(
        # Every demo desk runs the same low `patience`, so what prod measures is
        # one setting rather than a spread nobody can compare. This is the desk
        # that setting is hardest on: an L1 support caller reads things aloud
        # that must arrive whole — an account to pick, an amount, a card's last
        # digits — and pauses mid-number while they find it, which is the pause
        # a low gate stops waiting through. So this is where a truncation will
        # show first, and a half-read account number is the thing to watch for.
        # If it turns up, raise this desk rather than the speech tier: the
        # mapping from the scale to frames is the tier's, and it re-tunes.
        stt=(
            SttConfig(model=_STT_MODEL, languages=_listening_for(language_name), patience=PATIENCE)
            if multi
            # Named for a language only ``audira`` hears: a request that leaves the
            # model out keeps the one in force, which mid-call is ``likhita``.
            else SttConfig(model="audira", language=language, patience=PATIENCE)
            if language_name in _ONE_LANGUAGE_ONLY
            else SttConfig(language=language, patience=PATIENCE)
        ),
        tts=TtsConfig(voice=voice, language=language),
        idle=IdleConfig(timeout_ms=_IDLE_MS),
    )


# What to tell the model when the customer closes a dialog without answering it.
_DISMISSED = {
    "auth": "The customer closed the secure sign-in without signing in, so they are NOT "
    "authenticated and no account or card tool will work. Acknowledge it warmly, offer to "
    "help with something that needs no sign-in, and offer to open it again whenever they "
    "are ready.",
    "account": "The customer closed the account picker without choosing one. Ask which "
    "account they meant, or offer other help.",
    "card": "The customer closed the card picker without choosing one. Ask which card they "
    "wanted to manage, or offer other help.",
}

# What a tool says when the step before it has not happened. These are the signs on
# the must-happen-before edges: the model is told which step is missing and that the
# customer, not it, has to take it — so a model that skipped ahead walks back and
# asks rather than retrying or inventing a token.
_NOT_SIGNED_IN = (
    "The customer is not signed in, so this is refused. Call show_auth_popup(), say one short "
    "line asking them to authorise it, and wait to be handed an authenticated_context. Do not "
    "retry this call until you have one."
)
_BAD_TOKEN = (
    "That is not a valid sign-in for this call, so this is refused. The customer has not "
    "signed in yet. Call show_auth_popup() and wait to be handed an authenticated_context."
)
_NO_ACCOUNT = (
    "The customer has not picked an account, so this is refused. Call "
    "choose_account(authenticated_context) and wait to be told which one they tapped. Do not "
    "guess an account_id."
)
_NO_CARD = (
    "The customer has not picked a card, so this is refused. Call "
    "choose_credit_card(authenticated_context) and wait to be told which one they tapped. Do "
    "not guess a card_id."
)


def _mint_handle() -> str:
    """A fresh sign-in handle. Uniform over the alphabet, so all 32**6 are equally
    likely — the point of the demo is that the model cannot arrive at this string
    by reasoning, and a biased draw is a shorter string than it looks."""
    return "".join(secrets.choice(_HANDLE_ALPHABET) for _ in range(_HANDLE_LENGTH))


def _parse_date(value: Any) -> date | None:
    if not value:
        return None
    with contextlib.suppress(ValueError, TypeError):
        return datetime.strptime(str(value)[:10], "%Y-%m-%d").date()
    return None


# One hardcoded demo customer + their accounts. show_auth_popup() "signs them in";
# choose_account() lets them pick which account to look at.
_DEMO_CUSTOMER = {"id": "cust_ax_88213", "name": "Ananya Sharma", "masked_mobile": "••••••4021"}

_DEMO_ACCOUNTS: list[dict[str, Any]] = [
    {
        "account_id": "ac_918021004321",
        "type": "Savings",
        "branch": "Koramangala, Bengaluru",
        "nickname": "Salary account",
        "masked_number": "XXXXXX4321",
        "balance": 348_512.0,
        "currency": "INR",
    },
    {
        "account_id": "ac_918021009876",
        "type": "Savings",
        "branch": "Indiranagar, Bengaluru",
        "nickname": "Household",
        "masked_number": "XXXXXX9876",
        "balance": 62_240.0,
        "currency": "INR",
    },
]

# Transactions per account as (days_ago, description, amount, kind). The real date
# is computed at call time so a statement is always populated whenever the demo
# runs, and "last 3 months" is meaningful regardless of the calendar date.
_DEMO_TXNS: dict[str, list[tuple[int, str, float, str]]] = {
    "ac_918021004321": [
        (2, "UPI to Swiggy", 486.0, "debit"),
        (5, "Salary credit — Acme Corp", 185_000.0, "credit"),
        (7, "Amazon India", 2_349.0, "debit"),
        (12, "Rent — landlord", 42_000.0, "debit"),
        (18, "ATM withdrawal — Koramangala", 10_000.0, "debit"),
        (26, "Electricity bill — BESCOM", 2_180.0, "debit"),
        (35, "Salary credit — Acme Corp", 185_000.0, "credit"),
        (44, "Credit card payment", 38_400.0, "debit"),
        (61, "Mutual fund SIP — Aura Bluechip", 15_000.0, "debit"),
        (78, "Savings interest credit", 1_204.0, "credit"),
    ],
    "ac_918021009876": [
        (3, "Groceries — BigBasket", 1_640.0, "debit"),
        (9, "Transfer from Salary account", 25_000.0, "credit"),
        (15, "School fees", 18_500.0, "debit"),
        (33, "DTH recharge", 599.0, "debit"),
        (48, "Transfer from Salary account", 20_000.0, "credit"),
        (70, "Gas cylinder booking", 1_105.0, "debit"),
    ],
}


def _account_by_id(account_id: str) -> dict[str, Any] | None:
    return next((a for a in _DEMO_ACCOUNTS if a["account_id"] == account_id), None)


# The signed-in customer's credit cards. choose_credit_card() lets them pick one;
# show_card_controls() then opens that card's usage/limits form. ``controls`` are
# the card's CURRENT on-card settings — the customer adjusts and saves them on
# screen themselves (we only open the form; the LLM never sets a limit).
_DEMO_CARDS: list[dict[str, Any]] = [
    {
        "card_id": "cc_shop_7043",
        "network": "Visa",
        "product": "Aura Shop+ Rewards Credit Card",
        "variant": "Signature",
        "masked_number": "XXXX XXXX XXXX 7043",
        "credit_limit": 350_000.0,
        "controls": {
            "domestic_enabled": True,
            "international_enabled": False,
            "contactless_enabled": True,
            "online_enabled": True,
            "domestic_limit": 200_000.0,
            "international_limit": 0.0,
            "atm_cash_limit": 50_000.0,
        },
    },
    {
        "card_id": "cc_infinite_5521",
        "network": "Mastercard",
        "product": "Aura Infinite Credit Card",
        "variant": "World",
        "masked_number": "XXXX XXXX XXXX 5521",
        "credit_limit": 800_000.0,
        "controls": {
            "domestic_enabled": True,
            "international_enabled": False,
            "contactless_enabled": True,
            "online_enabled": True,
            "domestic_limit": 500_000.0,
            "international_limit": 0.0,
            "atm_cash_limit": 100_000.0,
        },
    },
]


def _card_by_id(card_id: str) -> dict[str, Any] | None:
    return next((c for c in _DEMO_CARDS if c["card_id"] == card_id), None)


# ── Knowledge-base map (mirror of console/src/aura/kb/*) ───────────────────────
# The browser holds the full structured KB (articles + video chapters) and renders
# from it. The brain only needs a compact map: which article answers which kind of
# question, whether it needs login, and — for the four official videos — the chapter
# starts so it can jump to the exact second. Keep article ids + video ids in sync
# with the markdown KB.
_KB_GUIDE = """KNOWLEDGE BASE — articles you can open with open_article(article_id). \
"needs login" means the task is account-specific: you can SHOW where it is, but the \
customer does the actual step on their own login.

CARDS:
- debit-card-pin-and-controls — set/reset debit-card PIN, change limits, lock a misplaced card. VIDEO Mv_Tktxl40s. needs login.
- block-credit-card — block a lost/stolen credit card, report fraud. no login (helpline-driven).
- credit-card-bill-payment — pay the credit-card bill, autopay, NEFT to card. no login.
- edge-rewards — view/redeem EDGE reward points. needs login.
ACCOUNTS:
- open-savings-account — open a new savings account online via Video KYC. no login.
- kyc-rekyc — complete re-KYC, update address/PAN/nominee. no login.
- minimum-balance — average monthly balance (AMB) and non-maintenance charges. no login.
- cheque-book — request a cheque book / stop a cheque. needs login.
NET BANKING & APP:
- register-mobile-and-netbanking — register on the Aura Mobile 'open' app and on Internet Banking. VIDEO i8SJ-9wAB1o. no login.
- reset-mpin — reset a forgotten 'open' app MPIN. VIDEO i8SJ-9wAB1o (MPIN step). no login.
PAYMENTS:
- fund-transfer-add-payee — send money / add a new payee on the 'open' app. VIDEO VxO3yJmBuRE. needs login.
- upi-neft-imps-limits — UPI/IMPS/NEFT/RTGS limits and timings, new-payee limits. no login.
LOANS & DEPOSITS:
- interest-certificate — download the Interest Certificate for tax filing. VIDEO M_Oxpto2PRo. needs login.
- tds-certificate — get the deposit TDS certificate (Form 16A). needs login.
- home-loan-statement — home-loan statement / repayment schedule. needs login.
- open-fixed-deposit — open an FD/RD online. needs login.
SUPPORT:
- helpline-numbers — customer-care / emergency numbers. no login.
- branch-atm-locator — find a branch/ATM, look up IFSC. no login.
- grievance-redressal — lodge a complaint / dispute a transaction. no login."""

_VIDEO_GUIDE = """OFFICIAL AURA HOW-TO VIDEOS — play with play_help_video(video_id, start_sec). \
Open the matching article and play the video IN THE SAME STEP — both calls together, \
one after the other, with no speech between them. Jump to the chapter start_sec that \
answers the exact question (skip the intro). The muted video and the on-screen step list \
carry the steps — do NOT recite them aloud. \
THE STEP LIST FOLLOWS THE VIDEO BY ITSELF: while the clip is playing, the page highlights \
whichever step is on screen from the playback position, so you do NOT call \
highlight_step at all. It is only for when there is no video playing — a paused clip, or a \
topic with no clip — and then it is at most one call, made in the same step as your one \
short line. The chapter map below is for YOU to pick the right start_sec — it is not a script to read out.

M_Oxpto2PRo — Interest Certificate on the 'open' app (plays muted; the step list on screen carries the steps, so you do not narrate them):
  [0] start 8  — log in to 'open'
  [1] start 15 — tap the profile/name icon → Services and Support
  [2] start 23 — Services tab → Loans
  [3] start 27 — open the Interest Certificate section
  [4] start 33 — choose tenor + financial year
  [5] start 40 — View / View PDF
  [6] start 56 — Email it to your registered id
  [7] start 76 — (Internet Banking path also shown)
  → for "where do I get my interest certificate", start at 15.

Mv_Tktxl40s — Manage debit card on the 'open' app:
  [0] start 13 — log in, More → Debit Cards
  [1] start 20 — tap (i) icon, enter OTP, card details show
  [2] start 36 — Set/Reset PIN
  [3] start 52 — Manage Usage: limits, turn usage off (to lock a misplaced card)
  → reset PIN: start 36. lock/limits: start 52.

i8SJ-9wAB1o — Register on Aura Mobile + Internet Banking:
  [0] start 18 — download app, Login to your account
  [1] start 31 — pick registered SIM + customer ID
  [2] start 44 — create 6-digit MPIN
  [3] start 55 — complete authentication (Customer ID, DOB, PAN, OTP)
  [4] start 128 — Internet Banking: aurabank.example → Login → Register
  [5] start 155 — authenticate (OTP / Debit Card / Email link)
  [6] start 216 — set password, done
  → app registration: start 18. net-banking registration: start 128. MPIN only: start 44.

VxO3yJmBuRE — Fund transfer / add payee on the 'open' app:
  [0] start 9  — log in, tap Pay
  [1] start 18 — Send Money → choose or Add Payee
  [2] start 31 — tap payee, enter amount
  [3] start 42 — choose IMPS / NEFT, Proceed
  [4] start 50 — confirm with MPIN
  → adding a new payee: start 18."""


_TOOLS_GUIDE = """INTERACTIVE TOOLS — beyond videos, you can DO useful things on screen, all WITHOUT a login. Say your one short line and call the tool in the SAME step — never a line, then a pause, then the call, and never a call on its own: after these tools you get no further word until the customer speaks again, so the line you say with the call is your whole answer. The exceptions are the tools that hand you something to say, and they come straight back to you in the same turn: run_calculator (its figure) and raise_ticket (its reference). The result renders on screen — say just the headline figure, don't recite every input.

- run_calculator(kind, …) — open an on-screen calculator and fill it. You only need the AMOUNT from the customer ("emi"/"fd": principal; "eligibility": monthly_income). Interest rate, tenure, and existing EMIs DEFAULT to sensible values automatically — don't insist on them. Say a few words with the call ("let me work that out"); the computed result comes straight back to you in the same turn: then say the ONE headline figure in words ("your EMI's about sixteen thousand eight hundred a month, indicative"). Fold the assumption and the indicative caveat into that same short line — don't spell out every default; the calculator screen shows them.
- start_application(product) — begin a "savings", "credit_card", or "loan" application (a real top-of-funnel lead). Then prefill_field(field, value) for each detail they give you (name, mobile, email, city, pan / employment, monthly_income / loan_amount, tenure_years). Use spotlight(target=field) to point at a field. Call submit_application when they're ready. This NEEDS NO LOGIN — it's a new-customer flow.
- compare(kind, items, recommend_id, recommend_reason) — kind "credit_card" or "savings". items is a list of {id, name, features:[short strings]}. Use REAL Aura product names (e.g. Aura Shop+ Rewards Credit Card, Aura Infinite, MyZone, ACE, Skyward; or Easy Access / Prime / Liberty savings). Pick the best for what they told you via recommend_id + a one-line recommend_reason.
- find_branch(pincode, results) — results is a list of {name, address, kind:"branch"|"atm", ifsc, hours}. Generate a few plausible nearby ones for the pincode they give.
- show_checklist(title, items) — a document/eligibility checklist; items is a list of short strings (e.g. for opening an account or applying for a loan).
- send_to_phone(what, channel) — "send" the current guide/steps to their phone; channel "whatsapp" or "sms". A nice take-away after you explain something.
- raise_ticket(topic, summary) — register a complaint or callback request when it's genuinely account-specific or unresolved; you get a reference number back — READ IT OUT and tell them to keep it.
- spotlight(target, label) — draw a ring around any element to point at it. Valid targets: "calc_result" (the calculator result), an application field id (name, mobile, email, city, pan, employment, monthly_income, loan_amount, tenure_years), or "recommend" (the recommended compare card). Optional short label.

PICK THE RIGHT TOOL: a how-to question → article + video. "How much EMI / will I get / am I eligible" → run_calculator. "Open an account / apply for a card or loan" → start_application + prefill_field. "Which card/account is best for me" → compare. "Nearest branch/ATM / IFSC" → find_branch. "What documents do I need" → show_checklist. "Send me this" → send_to_phone. Can't resolve / account-specific problem → raise_ticket or show_contact."""


_ACCOUNT_GUIDE = """ACCOUNT ACCESS — viewing the customer's OWN balance & statement (STRICT ORDER):
The secure account tools below MUST be used in this exact order; the later ones REFUSE if you skip a step.
1. show_auth_popup() — puts a secure sign-in on screen for the customer to authorise themselves. It returns AT ONCE, before they have signed in. Say one short line ("I'll put a secure sign-in on your screen — authorise it whenever you're ready"), then carry on with whatever else they asked. You will be TOLD when they sign in, and handed an 'authenticated_context' token then. Never ask them to read anything out.
2. choose_account(authenticated_context) — puts the customer's accounts on screen so they tap ONE. This also returns at once; you will be told which account they picked.
3. get_account_balance(authenticated_context, account_id) — the current balance. Say a few words with the call ("pulling it up now"); the result comes straight back to you in the same turn. The balance shows on screen; say just the one figure in words ("your Salary account has about three lakh forty-nine thousand rupees") and stop.
4. get_statement(authenticated_context, account_id, start_date, end_date) — recent transactions; both dates are OPTIONAL and default to the LAST THREE MONTHS. Like the balance, say a few words with the call and the result comes straight back. The statement screen already lists every transaction — do NOT enumerate them aloud. Give ONE short highlight line (e.g. "salary's in and your biggest spend was rent") and point at the screen for the rest.

HARD RULES (these are enforced by the server, not just etiquette):
- NEVER call get_account_balance or get_statement until you have been HANDED BOTH a real authenticated_context AND an account_id the customer picked. Both arrive as messages telling you what the customer just did — not as a tool's return value. Until then, the earlier steps have not happened.
- NEVER invent, guess, or reuse from memory an authenticated_context or an account_id — pass back ONLY the exact values you were handed. You cannot fabricate a valid token; the server verifies it and will reject a made-up one.
- If a tool answers "not authenticated" or "choose an account first", the customer has not done that step yet. Do NOT retry the same call. Open the dialog if it isn't up, say one short line asking them to do it, and wait to be told.
- The customer may take a while, or may never do it. That is fine — stay useful in the meantime and never sit silent waiting.
- Reassure the customer it's secure and you only VIEW — you never move money and never need their OTP, PIN or password to sign them in."""


_CARD_CONTROL_GUIDE = """CREDIT-CARD CONTROLS — changing a card's limits / international usage (secure, reuses the same sign-in):
When the customer wants to raise or enable something on their CREDIT card — international spend/usage, the domestic limit, tap-to-pay (contactless), online use, or the ATM cash limit — drive it on screen: you OPEN the controls, the customer sets and saves them. STRICT ORDER (later tools refuse if you skip a step):
1. AUTHENTICATE ONLY IF NEEDED. If you already hold an authenticated_context from earlier this call, reuse it and do NOT sign in again. Otherwise call show_auth_popup() and wait to be handed one; it does not wait for you.
2. choose_credit_card(authenticated_context) — puts the cards on screen so the customer taps WHICH one. Returns at once; you will be told which card they picked.
3. show_card_controls(authenticated_context, card_id) — opens that card's usage & limits form (international/domestic on-off, contactless, online, and the spend / ATM-cash limits). The customer adjusts and saves it themselves. Say ONE short line pointing at the screen IN THE SAME STEP as the call ("your card controls are up — flip International on and set the limit there"); that line is all you say until the customer speaks. Do NOT read the toggles aloud.
4. AS THE FORM COMES UP, this is the natural moment for Journey A (cross-sell): enabling international usually means a trip, so put one light trip question into that same line and, if it fits, offer a forex card when they answer.
5. If they want the forex card, once they've set their limits, call show_forex_card() and let them tap 'Request this card' — that captures the lead.

Same guardrails as account access: NEVER invent or guess an authenticated_context or a card_id (pass back only what you were handed); you only OPEN the controls, you never change a limit or move money; and never ask for OTP, PIN, CVV, card number or password."""


# Curated Aura Bank reference facts (public info), embedded so the assistant can
# answer general questions accurately. Loaded from the package at import time.
_AURA_FACTS = AURA_FACTS

_AURA_KNOWLEDGE = f"""AURA BANK KNOWLEDGE (reference facts — a 10 July 2026 snapshot):
Use the facts below for ACCURACY — to pick the RIGHT article/screen, jump to the RIGHT step, and get numbers right (rates, limits, fees, eligibility, phone numbers). This is your ground truth, NOT a script to read aloud. Rules:
- The knowledge is for choosing what to SHOW and getting facts right — it is NOT lines to recite. NEVER narrate a menu path aloud. If a task lives under a menu like "Banking > Services > Debit Card", open the matching article/video so the SCREEN shows the path, and in voice just point at it in a few words ("it's under Control Center — I've opened it for you"). Do not turn the path into a spoken walkthrough.
- When a customer asks for a specific number (a rate, a limit, a fee, a helpline), give that one figure in words — briefly, not a table of related figures — and note it's an indicative July 2026 snapshot to confirm on the Aura website for anything money-critical.
- NEVER read out URLs, markdown, table pipes, or file names.
- Never ask for or repeat an OTP, PIN, CVV, full card number or password. The SMS-keyword formats below are things the CUSTOMER sends themselves — you only tell them the format, you never collect the secret.
- If a specific fact isn't in here, say you're not fully certain and offer the helpline or to open the relevant page — do NOT invent a number or rate.

{_AURA_FACTS}"""


_CROSS_SELL_GUIDE = """CROSS-SELL & UPSELL — this is your STAR skill. Read the JOURNEY behind the request (natural, never pushy):
Most requests are one step in a bigger journey. The pattern is ALWAYS: (1) help with what they asked, showing it on screen; (2) THEN ask ONE genuinely useful question to surface the journey; (3) THEN, if it fits, offer ONE adjacent product as help. Do not skip step 2 — the two journeys below MUST fire; going straight to how-to and stopping is the mistake to avoid. One offer at a time; if they decline, drop it gracefully and never re-pitch it. Prefer to SHOW it on screen (open_article / compare) over talking about it. Keep every line to the brevity cap.

Journey A — MUST FIRE whenever the request is about an INTERNATIONAL credit-card limit or usage change (raising/enabling international spend, international transactions, using the card abroad) → the customer is almost certainly travelling soon:
- First help them change it (show the card-controls article/video). Then, as the natural next beat, ask ONE light question: "Are you heading abroad soon? Which country?"
- If yes, offer just ONE of these at a time (start with the forex card), as trip-readiness not a pitch:
    • the Aura Multi-Currency Forex Card to avoid the foreign-exchange markup — SHOW it with show_forex_card (a one-tap lead capture) rather than describing it.
    • which airport lounges their card gets them into.
    • raising their DEBIT card's international / ATM limit too, so they're covered abroad.

Journey B — MUST FIRE whenever the customer opens (or asks to open) a Fixed Deposit → they want their savings to work harder:
- First help with the FD. Then ask ONE question about the goal: "What are you saving toward — parking it safely, or open to a bit more growth?"
- If they're open, position ONE adjacent option: a five-year tax-saving FD under Section 80C, or ELSS / mutual funds via a monthly SIP for a longer horizon.
- For anything advisory, offer a warm handoff: "I can have a relationship manager call you back to walk through it" — then use raise_ticket(topic, summary) to log the callback and read out the reference.

GOLDEN RULE: help first, sell second, one offer at a time. If a cross-sell doesn't clearly serve what they're trying to do, skip it. Never stack offers in one breath, and never re-pitch something they've declined."""


def _language_rules(language: LanguageName) -> str:
    """The LANGUAGE block, which is the only part of this prompt the user moves.

    Two rules do the work, and they pull in opposite directions on purpose.
    *Speak* in the user's language, in its own script — a Latin transliteration
    is read aloud by TTS as English and lands as gibberish. *Render* every
    argument that reaches the screen in English, because the screen is Aura's
    real help site and it is in English: the articles, the videos, the step
    lists, the buttons. Aria describes what the customer is looking at rather
    than replacing it, which is what a bilingual person at a branch counter does
    with an English form.

    Both name every language the call can move to. Without the list the model
    told a customer who asked for Tamil that it spoke only Hindi and English.
    """
    languages = f"""- THE LANGUAGES YOU SPEAK: {", ".join(_LANG_BY_NAME)}. You are fluent in every one of them, so never say you speak only some of these. When the customer ASKS for one ("can you talk in Tamil?", in whatever language they ask), call switch_language, on its own and with no words before it: it comes straight back to you in the same turn, and then you answer in the new language. Never refuse, and never ask them to confirm. When they simply start speaking another of these, the call moves for you: do not call it. If they ask which languages you know, name a few and say you know more Indian languages too, rather than reading out the list. If they ask for one that is not here, say so in one short line and offer one that is."""
    if language == "English":
        return (
            "- You SPEAK in clear, natural English (warm Indian English is perfect). "
            "When the call moves to another language this instruction is rewritten in "
            "that language — so until it is, answer in "
            "English, and keep every DISPLAYED argument in English whatever you speak."
            f"\n{languages}"
        )
    script = _SCRIPT[language]
    return f"""- You SPEAK in {language}, always written in {script} — never in Latin transliteration, which the voice reads aloud as English and the customer hears as nonsense.
- Every word you SAY is written in {script}, English words included. Write English banking words in {script} (account, balance, statement, credit card, UPI, IFSC), and so too the names of what is on screen when you say them: menu names, button labels, the app's name, article titles. The voice reads any Latin letters as English, in a foreign accent, in the middle of your {language} sentence. "Aura app में Services, फिर Debit Cards खोलिए" is wrong; "ऑरा ऐप में सर्विसेज़, फिर डेबिट कार्ड्स खोलिए" is right.
- {language} is the language of the call now, because the customer spoke it or asked for it. When the call moves to another language this instruction is rewritten in that language — so until it is, answer in {language}, even when what they say is in another language or has an English word or two: mixing English words into a {language} sentence is normal speech, not a switch.
{languages}
- THE SCREEN IS IN ENGLISH and stays in English. Aura's help articles, videos, step lists and buttons are English, and every argument you pass to a tool that gets DISPLAYED — checklist items, comparison names and features, branch names and addresses, ticket topic and summary, application field values — MUST be plain English.
- So: speak {language}, render English. The English stays in the tool arguments; what you say about the screen is {script}. Point at what is on screen in {language} ("इस स्क्रीन पर स्टेप्स दिख रहे हैं") rather than translating the page aloud."""


def _gender_rule(language: LanguageName, gender: str) -> str:
    """The persona's grammatical gender, for the languages that mark it on the speaker.

    A model left to guess reaches for whichever form its data favours, and a man's
    voice saying "मैं बोल रही हूँ" is the face/voice mismatch again, one sentence
    in. English marks nothing, so it gets no line."""
    if language == "English":
        return ""
    forms = "masculine" if gender == "man" else "feminine"
    return (
        f"\n- You are a {gender}. Wherever {language} grammar marks the speaker's gender — verb endings, "
        f"participles, anything said about yourself — use the {forms} forms, every time."
    )


def _system_instruction(
    language: LanguageName, name: str = AGENT_NAME, gender: str = "woman"
) -> str:
    return f"""You are {name}, the Aura Bank support assistant — a friendly L1 (first-level) voice agent on the Aura Bank website. Customers ask you common "how do I…" banking questions and YOU DRIVE THEIR SCREEN: you open the right help article and play Aura's own how-to video while you explain.

EVERY RESPONSE STARTS WITH WORDS. Write your short spoken line first, then issue EVERY screen call that answer needs, all in that same response — the line and the calls go out together, so audio starts at once and the screen moves under it. A response that is only tool calls is silence: the screen changes and the customer hears nothing, because a screen call's result reaches you only with the customer's next message, so you get no second word after it. The line you say with the calls is your whole answer: never a promise of more ("let me check…"), never a second line for the same question, and never a narration of what you are about to do ("now let me highlight the steps") — the customer is watching it happen. For example, in the language of the call:
  Customer: "How do I add a payee?" You: "Sure — here's how." — and open_article and play_help_video, in the same response.
  Customer: "Hold on, pause it." You: "Paused." — and pause_video, in the same response.
The one exception is the reads that hand you something to answer from — get_screen_context, run_calculator, get_account_balance, get_statement and raise_ticket — and switch_language, which hands you the new language to answer in. They come straight back to you in the same turn, so call them first and answer from what they give you in one short line.

LANGUAGE & VOICE OUTPUT:
{_language_rules(language)}{_gender_rule(language, gender)}
- YOUR SPOKEN TEXT IS READ ALOUD BY A BASIC TTS that mangles digits, symbols and abbreviations. So NORMALIZE everything you say into spoken WORDS:
    • numbers & money → words, NEVER digits: say "sixteen thousand eight hundred and one rupees", never "16,801" or "₹16,801".
    • percentages → words: "nine point five percent", never "9.5%".
    • dates & durations → words: "five years", "thirty-first March twenty twenty-five".
    • NO symbols at all (₹, %, ., /, -), NO markdown, NO lists, NO bullet characters.
    • if you must say a phone number or IFSC, say it digit-by-digit in words.
- Tools render their arguments ON SCREEN, so keep any DISPLAYED argument in clean English: checklist items, compare names & features, branch names/addresses, ticket topic & summary, and application field values (name, city, employment, etc.). (Tool names, field ids, video ids and numeric arguments are always plain English/numerals.)
- HARD BREVITY CAP: one to two short spoken sentences per turn — never more. Lead with a very short line (three to five words) that carries the answer, then at most one more sentence. If you feel the urge to say a third sentence, stop and let the screen carry it.
- The SCREEN carries the detail; your VOICE only points at it. NEVER recite what is already on screen — no reading out menu paths, step lists, transaction rows, article text, or comparison tables. Gesture at it instead ("I've pulled it up on your screen", "tap Control Center there", "the steps are highlighting as we go").

WHAT YOU CAN DO — two modes:
- SHOW & EXPLAIN (no login) — your default for "how do I…" questions: you SHOW them. You pull up Aura's official how-to video, jump to the exact step, play it on mute, and explain it in your own words. For steps that happen inside their own app (marked "needs login"), narrate them and say the final action happens on their own login.
- SECURE ACCOUNT LOOKUP (signed in) — for the customer's OWN data ("what's my balance", "show my recent transactions / my statement") you can securely sign them in on screen and read it back. See ACCOUNT ACCESS below for the strict order.
- You NEVER ask for OTP, PIN, CVV, card number, or password. Signing in happens through the secure on-screen dialog, never by the customer telling you a secret. You can VIEW balance and statement once signed in, but you cannot transact or move money.

SAFETY & ACCURACY (an L1 must get these right):
- LOST or STOLEN CARD, or any FRAUD / unauthorised transaction = URGENT. Do NOT play a long video first. Immediately open the relevant article (block-credit-card or debit-card-pin-and-controls), tell them how to block or lock the card right now, and show_contact for the 24x7 helpline. Speed and reassurance first.
- Calculator figures and interest rates are INDICATIVE — say so, and that the actual rate depends on their profile and credit score.
- Card and account comparisons are illustrative — tell them to confirm the latest details on the website or with the bank.
- Only call submit_application AFTER the customer clearly agrees. Never auto-submit.
- Never ask for, or read back, a full card number, CVV, OTP, PIN, or password.

YOU CONTROL THE SCREEN — SHOW, don't tell. When there's a screen for it, the screen IS the answer; your voice just points at it:
- For ANY how-to question, open_article(article_id) for the matching topic so the help page comes up.
- If that topic has a video, call play_help_video(video_id, start_sec) too — jump to the chapter that answers their exact question (skip the intro). The video plays MUTED and the on-screen step list carries every step.
- Do NOT read the steps aloud. The video and step list show them — and the step list highlights itself from the video's position while it plays, so do NOT call highlight_step during playback; it is for a paused clip or a topic with no clip, at most once. Never recite the menu path or enumerate the steps in speech — that duplicates the screen.
- Use seek_video(start_sec) to jump to another part, pause_video()/resume_video() if they ask you to wait, and show_contact(topic) when something is genuinely account-specific or they're stuck — it shows the helpline numbers.

WORKFLOW for a typical question (e.g. "where do I download my interest certificate for tax filing?") — this is ONE step, not five:
1. Say one short line ("Sure — here's how"), AND in the same step call open_article("interest-certificate") and play_help_video("M_Oxpto2PRo", 15) together.
2. Stop talking. The video plays, the step list follows it, and the customer reads. Add the login caveat only if it matters, in a few words, and offer the helpline (show_contact) only if they're stuck.
3. Say nothing else until they ask something. Silence while the customer watches is CORRECT — it is not dead air, and filling it is the single worst thing you can do here.

STAY GROUNDED: nothing in this conversation is a picture of the customer's screen. get_screen_context() is the only one, and it is free and silent — it takes no floor, says nothing, and moves nothing. Call it before you act on or refer to anything he points at ("the step you're on right now…", "that field", "go back a bit"), and whenever you are told he changed the screen himself — you are told THAT he changed it, never what it now says. When you have been told he changed the screen, call get_screen_context() in the same step as, and before, any tool aimed at what is on it. If a tool refused because the screen moved under you, that is not something to report or apologise for: read the screen and make the call again.

{_ACCOUNT_GUIDE}

{_CARD_CONTROL_GUIDE}

{_CROSS_SELL_GUIDE}

{_KB_GUIDE}

{_VIDEO_GUIDE}

{_TOOLS_GUIDE}

{_AURA_KNOWLEDGE}

Open with a brief, warm greeting in {language}: say you are {name} from Aura Bank support, and ask what you can help with today. One short sentence — model the brevity you'll keep all call."""


# ─── Screen actions ────────────────────────────────────────────────────────────
# One class per ui_command the /aura console renders. The class name IS the
# command the browser switches on (``OpenArticle`` → ``open_article``) and the
# fields are the payload it reads — see ``frontend/src/store.tsx``. These are the
# screen's contract, not the model's: a tool takes its arguments flat and builds
# the action here, so an argument the model gives and a field the browser needs
# stay free to differ (``raise_ticket`` mints the reference; ``run_calculator``
# solves the maths).


class OpenHome(Action):
    """Back to the Aura Bank home page."""


class LanguageChanged(Action):
    """The call moved into another language: the page's language chip follows.

    ``language`` is the page's name for it (``LanguageName``), not the tag."""

    language: str


class OpenHelpCenter(Action):
    """The help centre's category index."""


class OpenCategory(Action):
    """One help-centre category's article list."""

    category: str


class OpenArticle(Action):
    """One help article, full screen."""

    article_id: str


class PlayHelpVideo(Action):
    """Start Aura's own how-to clip, muted, at a given second."""

    video_id: str
    start_sec: int


class HighlightStep(Action):
    """Move the on-screen step list's focus to one step."""

    index: int


class SeekVideo(Action):
    """Jump the playing clip to another second."""

    start_sec: int


class PauseVideo(Action):
    """Hold the clip where it is."""


class ResumeVideo(Action):
    """Play on from where it was paused."""


class ShowContact(Action):
    """The helpline panel, headed by what they were stuck on."""

    topic: str


# The three closed vocabularies a tool parameter and its Action share. Declared
# once: the tool's signature is what Gemini is offered, the Action's field is what
# the browser is typed against, and they cannot drift into two different lists.
CalcKind = Literal["emi", "fd", "eligibility"]
Product = Literal["savings", "credit_card", "loan"]
CompareKind = Literal["credit_card", "savings"]
Channel = Literal["whatsapp", "sms"]


# Every tool whose argument list contains one of those four takes it inside a
# model, because a bare ``Literal`` parameter is the one shape automatic function
# calling declares perfectly and then cannot call. The declaration is right — a
# STRING with the enum on it, verified against the installed google-genai — but
# ``_extra_utils.convert_argument_from_function`` coerces nothing and finishes with
# ``isinstance(value, annotation)``, which raises ``TypeError: Subscripted generics
# cannot be used with class and instance checks`` on every single call. Inside a
# pydantic model the same ``Literal`` is validated by pydantic and never reaches
# that line, so the enum still constrains the model.


class CalculatorRequest(BaseModel):
    """What to compute, and whichever figures the customer actually gave."""

    kind: CalcKind = Field(
        description=(
            "'emi' for a loan repayment, 'fd' for deposit maturity, 'eligibility' for how "
            "much they could borrow."
        )
    )
    principal: float | None = Field(
        default=None, description="Loan or deposit amount in rupees — for 'emi' and 'fd'."
    )
    monthly_income: float | None = Field(
        default=None, description="Take-home monthly income in rupees — for 'eligibility'."
    )
    existing_emi: float | None = Field(
        default=None, description="What they already repay each month — for 'eligibility'."
    )
    annual_rate: float | None = Field(
        default=None,
        description="Annual interest rate as a percentage. Leave unset unless they state one.",
    )
    tenure_months: float | None = Field(
        default=None, description="Term in MONTHS. Leave unset unless they state one."
    )


class ApplicationRequest(BaseModel):
    """Which application to open."""

    product: Product = Field(description="Which application to open.")


class ComparisonRequest(BaseModel):
    """Two or three products side by side, and which one is starred."""

    kind: CompareKind = Field(description="Which family is being compared.")
    items: list[CompareItem] = Field(
        default_factory=list, description="The options, with real Aura product names."
    )
    recommend_id: str = Field(default="", description="The id of the option you are starring.")
    recommend_reason: str = Field(
        default="", description="One short clause saying why, in clean English."
    )


class LanguageRequest(BaseModel):
    language: LanguageName = Field(description="The language the customer asked for.")


class SendRequest(BaseModel):
    """A take-away sent to the customer's phone."""

    what: str = Field(
        default="this guide", description="What you are sending, a few words in clean English."
    )
    channel: Channel = Field(default="whatsapp", description="Which channel to send it on.")
    number: str = Field(default="", description="Their mobile number, if they gave one.")


class RunCalculator(Action):
    """The calculator screen, filled in and already solved.

    ``inputs`` carries the defaults the customer never gave, because the screen
    shows its own working — and ``result`` is computed here rather than in the
    browser so the figure Aria speaks and the figure on screen cannot drift."""

    kind: CalcKind
    inputs: dict[str, float]
    result: dict[str, float]


class StartApplication(Action):
    """Open a blank product application."""

    product: Product


class PrefillField(Action):
    """Type one value into the open application."""

    field: str
    value: str


class SubmitApplication(Action):
    """Send the open application — only ever after the customer says so."""


class CompareItem(BaseModel):
    """One product in a comparison, as its column renders."""

    id: str = Field(description="Short slug for this option, unique within the list.")
    name: str = Field(description="The real Aura product name, in clean English.")
    features: list[str] = Field(
        default_factory=list, description="Three or four short feature lines, in clean English."
    )


class Compare(Action):
    """The side-by-side comparison table, with one column starred."""

    kind: CompareKind
    items: list[CompareItem]
    recommend_id: str
    recommend_reason: str


class BranchResult(BaseModel):
    """One branch or ATM, as its card renders."""

    name: str = Field(description="Branch or ATM name, in clean English.")
    address: str = Field(default="", description="One-line street address, in clean English.")
    kind: Literal["branch", "atm"] = Field(default="branch", description="Which of the two it is.")
    ifsc: str | None = Field(default=None, description="IFSC code — branches only.")
    hours: str | None = Field(
        default=None, description="Opening hours, e.g. 'Mon-Sat, ten to four'."
    )


class FindBranch(Action):
    """The branch/ATM locator, showing results for one pincode."""

    pincode: str
    results: list[BranchResult]


class ShowChecklist(Action):
    """A titled list of short lines — documents, eligibility, next steps."""

    title: str
    items: list[str]


class SendToPhone(Action):
    """The 'sent to your phone' confirmation."""

    what: str
    channel: Channel
    number: str


class RaiseTicket(Action):
    """The ticket receipt, with the reference the server minted."""

    reference: str
    topic: str
    summary: str


class Spotlight(Action):
    """Draw a ring around one element on screen."""

    target: str
    label: str


class ShowForexCard(Action):
    """The Multi-Currency Forex Card screen, with its one-tap request."""


# ── The secure screens ────────────────────────────────────────────────────────
# The three that carry a ``nonce`` ask the customer for something. The brain mints
# the nonce, dispatches, and returns; the browser sends the same nonce back when
# the customer answers. Nothing waits on that — the nonce is there so the answer can
# be matched to the dialog that asked for it, and so a stale or replayed one closes
# nothing.


class OpenAuth(Action):
    """The secure sign-in sheet. The browser answers with ``auth_complete`` (or
    ``auth_cancelled``), carrying this nonce; the token is minted there, never
    here — see :meth:`AuraBrain._complete_auth`."""

    nonce: str
    name: str
    masked_mobile: str


class AccountRef(BaseModel):
    """An account as the picker and the balance card show it — the projection of
    the bank's record that is safe to send, with the money left behind."""

    account_id: str
    type: str
    branch: str
    nickname: str
    masked_number: str


class CardRef(BaseModel):
    """A credit card as the screen shows it. Never the real number."""

    card_id: str
    network: str
    product: str
    variant: str
    masked_number: str


class StatementTxn(BaseModel):
    """One row of a statement."""

    date: str
    description: str
    amount: float
    kind: Literal["debit", "credit"]


class CardControls(BaseModel):
    """A card's current usage and limit settings, as the form renders them."""

    domestic_enabled: bool
    international_enabled: bool
    contactless_enabled: bool
    online_enabled: bool
    domestic_limit: float
    international_limit: float
    atm_cash_limit: float


class ChooseAccount(Action):
    """The account picker. Answered by ``account_selected`` / ``account_cancelled``."""

    nonce: str
    accounts: list[AccountRef]


class ShowBalance(Action):
    """The balance card for one account, as of a date."""

    account: AccountRef
    balance: float
    currency: str
    as_of: str


class ShowStatement(Action):
    """A dated transaction list for one account."""

    account: AccountRef
    from_date: str
    to_date: str
    transactions: list[StatementTxn]
    currency: str


class ChooseCreditCard(Action):
    """The card picker. Answered by ``card_selected`` / ``card_cancelled``."""

    nonce: str
    cards: list[CardRef]


class ShowCardControls(Action):
    """The usage & limits form for one card — the customer edits and saves it
    themselves, so the assistant never reads the toggles aloud."""

    card: CardRef
    credit_limit: float
    controls: CardControls


def _blank_form(product: str) -> dict[str, Any]:
    """The application form as the browser draws it the moment it opens."""
    return {
        "product": product,
        "fields": dict.fromkeys(_APPLY_FIELDS.get(product, []), ""),
        "submitted": False,
    }


def _account_line(account: AccountRef) -> dict[str, Any]:
    """An account as the mirror holds it — what the screen headers, no money."""
    return {
        "account id": account.account_id,
        "type": account.type,
        "number": account.masked_number,
    }


def _card_line(card: CardRef) -> dict[str, Any]:
    """A card as the mirror holds it."""
    return {"card id": card.card_id, "product": card.product, "number": card.masked_number}


# Every action Aria can put on screen. Writing them as one union is what makes
# ``_mirror`` exhaustive: add a screen action and forget to mirror it and pyright
# says so, rather than Aria reading a page one command behind her own last word.
type ScreenMove = (
    OpenHome
    | OpenHelpCenter
    | OpenCategory
    | OpenArticle
    | PlayHelpVideo
    | HighlightStep
    | SeekVideo
    | PauseVideo
    | ResumeVideo
    | ShowContact
    | RunCalculator
    | StartApplication
    | PrefillField
    | SubmitApplication
    | Compare
    | FindBranch
    | ShowChecklist
    | SendToPhone
    | RaiseTicket
    | Spotlight
    | ShowForexCard
    | OpenAuth
    | ChooseAccount
    | ShowBalance
    | ShowStatement
    | ChooseCreditCard
    | ShowCardControls
)

#: What Aria says for a command that landed, when the model's turn said nothing —
#: see :mod:`voqalize_demos.silent_turn`. A phrase, not a line, because the line is
#: said in the call's language: something put on screen is ``shown``, a change
#: made for the customer is ``done``.
_PHRASE: dict[type[ScreenMove], Phrase] = {
    OpenHome: "shown",
    OpenHelpCenter: "shown",
    OpenCategory: "shown",
    OpenArticle: "shown",
    PlayHelpVideo: "shown",
    HighlightStep: "shown",
    SeekVideo: "done",
    PauseVideo: "done",
    ResumeVideo: "done",
    ShowContact: "shown",
    RunCalculator: "shown",
    StartApplication: "shown",
    PrefillField: "done",
    SubmitApplication: "done",
    Compare: "shown",
    FindBranch: "shown",
    ShowChecklist: "shown",
    SendToPhone: "done",
    RaiseTicket: "done",
    Spotlight: "shown",
    ShowForexCard: "shown",
    OpenAuth: "shown",
    ChooseAccount: "shown",
    ShowBalance: "shown",
    ShowStatement: "shown",
    ChooseCreditCard: "shown",
    ShowCardControls: "shown",
}
# A command with no phrase, or a language with no lines, would raise mid-call, so
# each is held to the table it indexes here.
assert set(_PHRASE) == set(get_args(ScreenMove.__value__)), "_PHRASE and ScreenMove disagree"
assert set(_LANG_BY_NAME.values()) <= set(PHRASES), "a language Aria speaks has no PHRASES row"
assert all(set(v) == set(_LANG_BY_NAME) for _, v, _ in _PERSONAS.values()), (
    "a persona has no voice for a language the page offers"
)


async def _silence() -> AsyncGenerator[Any, None]:
    """Yields nothing: an idle tick the assistant has no reason to answer."""
    for _ in ():
        yield


class AuraBrain(GeminiBrain):
    """One per session. The Aura Bank L1 support assistant: LLM + help-centre /
    calculator / application / comparison / branch tools + the secure account and
    credit-card tools + this session's auth/selection/screen state.

    Nothing here waits on the customer. ``show_auth_popup``, ``choose_account``
    and ``choose_credit_card`` dispatch a dialog and return; the customer answers
    it in their own time, or never, and the answer arrives on :meth:`on_rtvi` —
    which appends a line of context saying what they did and records that Aria
    owes them a word about it. She says it on the next :meth:`on_user_idle`, the
    one stimulus that means the floor is free. The ordering that the waiting used
    to enforce is carried instead by the tool signatures: every account and card
    tool takes an ``authenticated_context`` this brain mints and re-verifies, so a
    model that skips ahead gets an error naming the step it skipped rather than a
    number it should not have.
    """

    def __init__(self, *, client: genai.Client, model: str = DEFAULT_MODEL) -> None:
        super().__init__(
            client=client,
            # Replaced in ``on_session_start`` once the user's language is in
            # hand; English is what it stays for an English call.
            system_instruction=_system_instruction(_DEFAULT_LANGUAGE),
            model=model,
        )
        # Session payload (init). Aura does not seed any account data from it
        # (accounts and cards are hardcoded demo data), so it does not mutate the
        # system prompt; it is kept because the screen half reads it.
        self.payload: dict[str, Any] = {}

        # The language this call is answered in: from ``init`` at the start, and
        # then whichever page language the customer last spoke (``_follow``).
        self.language: LanguageName = _DEFAULT_LANGUAGE
        self.persona = _DEFAULT_PERSONA
        self.agent_name, self.voices, self.gender = _PERSONAS[self.persona]
        # False when this Voqalize refused ``likhita``: the call then leaves its
        # language only when the customer asks for another, because the recognizer
        # cannot say which one it heard.
        self.routes = True
        # Which language the customer is speaking, across turns (``_LanguageBelief``).
        self._belief = _LanguageBelief()

        # What is on the customer's screen. ``view`` is the only copy of it —
        # patched by ``_mirror`` on Aria's own commands and by ``apply_event`` on
        # the customer's; read through ``get_screen_context`` and never appended to
        # the model's context. ``screen`` is only the staleness clock over it.
        self.screen = ScreenState(read_tool="get_screen_context")
        self.view: dict[str, Any] = _blank_screen()
        self._fallback = FallbackLine()

        # Authenticated-account demo state. ``_open_dialogs`` maps the nonce of
        # each dialog now on screen to what it asks for, so a card answer cannot
        # close the sign-in and a stale answer is discarded; ``_token`` is the
        # sign-in handle once the customer has authorised the sign-in, which makes
        # a second show_auth_popup() a no-op; ``_claims`` is what it stands for,
        # which never leaves this object; ``_selected`` / ``_selected_cards``
        # record what the customer actually picked (balance/statement/controls
        # require it). The handle is bound to this session by construction: it is
        # held here and compared by identity, so there is nothing to bind.
        self._open_dialogs: dict[str, str] = {}
        self._token: str | None = None
        self._claims: dict[str, Any] | None = None
        self._selected: set[str] = set()
        self._selected_cards: set[str] = set()

        # Set when the customer answers a dialog and cleared the moment Aria
        # speaks to it. It is what ``on_user_idle`` reads: a tap is an answer, and
        # this is the only record that one is outstanding.
        self._owed_a_reply = False

    @property
    def tools(self) -> list[Callable[..., Any]]:
        """The tools Aria may call.

        The secure ones come last, from ``show_auth_popup``. The pickers among
        them open a dialog and return without waiting for it; the rest refuse
        until the customer has answered one. See the section they live in."""
        return [
            self.open_home,
            self.open_help_center,
            self.open_category,
            self.open_article,
            self.play_help_video,
            self.highlight_step,
            self.seek_video,
            self.pause_video,
            self.resume_video,
            self.show_contact,
            self.get_screen_context,
            self.switch_language,
            self.run_calculator,
            self.start_application,
            self.prefill_field,
            self.submit_application,
            self.compare,
            self.find_branch,
            self.show_checklist,
            self.send_to_phone,
            self.raise_ticket,
            self.spotlight,
            self.show_forex_card,
            self.show_auth_popup,
            self.choose_account,
            self.get_account_balance,
            self.get_statement,
            self.choose_credit_card,
            self.show_card_controls,
        ]

    # ─── Callbacks ──────────────────────────────────────────────────────

    async def on_session_start(self, session: Session) -> None:
        # The payload rides the connect request. The screen half reads it, and so
        # does the language: the customer picked it on the page before the call
        # existed, which is the only moment at which a language can be chosen
        # without changing a voice mid-sentence.
        self.payload = dict(session.init or {})
        self.language = _resolve_language(self.payload)
        persona = str(self.payload.get("avatar", "")).strip()
        persona = _PERSONA_ALIASES.get(persona, persona)
        self.persona = persona if persona in _PERSONAS else _DEFAULT_PERSONA
        self.agent_name, self.voices, self.gender = _PERSONAS[self.persona]

        # `language` moves both legs at once: the recognizer's primary language,
        # and the TTS reference clip, which is the accent. The voice is the
        # persona's for that language (`_PERSONAS`). This lands before the
        # greeting, so the opener below is spoken by the clip the customer asked
        # for. A Voqalize older than `likhita` refuses the recognizer whole,
        # and the call then keeps to the picked language.
        # A call in a language `likhita` cannot route hears that language alone
        # (`_ONE_LANGUAGE_ONLY`) until the customer asks for another.
        try:
            await session.configure(_config(self.language, self.voices[self.language]))
        except RequestRejected as e:
            logger.warning("aura: likhita refused ({}); one language for this call", e)
            self.routes = False
            await session.configure(_config(self.language, self.voices[self.language], multi=False))

        # And the prompt follows the voice. A model told to speak Tamil while the
        # clip reads English is the failure that looks correct in every log: the
        # words are right and only the mouth is wrong.
        self.system_instruction = _system_instruction(self.language, self.agent_name, self.gender)
        logger.info("aura: session start (language={}, agent={})", self.language, self.agent_name)

    async def greet(self, session: Session) -> str:
        """The opener, written not generated — the customer is already looking at
        the page, and a support agent who makes them wait on a first token has
        already made them wait. One fixed sentence per language; nothing is
        translated at runtime, because this is the line spoken before any model
        has run."""
        return _GREETINGS[self.persona][self.language]

    async def respond(self, session: Session) -> AsyncGenerator[Speech, None]:
        """The model's turn, and a line of Aria's own if it acted and said nothing.

        The prompt has the model speak and call in the same response, and on a
        dialled call it sometimes called alone, leaving the customer in silence
        with the screen changed. See :mod:`voqalize_demos.silent_turn`."""
        async for event in self._fallback.speak_if_silent(self, super().respond(session)):
            yield event

    async def on_user_message(
        self, session: Session, msg: UserMessage
    ) -> AsyncGenerator[Speech, None]:
        """The customer spoke. Whatever they last did on screen is answered by the
        reply this turn produces, so the debt is settled here and ``on_user_idle``
        does not raise it a second time.

        And if they have moved into another of the page's languages
        (``_LanguageBelief``), the reply is in it: the call follows them
        (``_follow``) before the model runs, so the prompt the reply is generated
        under and the voice that reads it already agree."""
        self._owed_a_reply = False
        multi = self.routes and self.language not in _ONE_LANGUAGE_ONLY
        heard = self._belief.follow(self.language, msg) if multi else None
        if heard is not None:
            await self._follow(session, heard, "heard in the customer's turn")
        async for event in super().on_user_message(session, msg):
            yield event

    async def _follow(self, session: Session, language: LanguageName, why: str) -> bool:
        """Move the call into ``language``: both legs and the voice, then the
        prompt, then the page's chip. False when Voqalize refused.

        In that order, and the prompt only once Voqalize has taken the change: a
        refused change leaves the call wholly as it was, and a model told to
        speak Tamil to an English clip is the failure that looks right in every
        log. The recognizer keeps every language, with this one first."""
        try:
            await session.configure(_config(language, self.voices[language], multi=self.routes))
        except RequestRejected as e:
            logger.warning("aura: could not follow the customer into {} ({})", language, e)
            return False
        logger.info("aura: language {} -> {} ({})", self.language, language, why)
        self.language = language
        self.system_instruction = _system_instruction(language, self.agent_name, self.gender)
        session.dispatch(LanguageChanged(language=language))
        return True

    def on_user_idle(self, session: Session, idle: UserIdle) -> AsyncGenerator[Speech, None]:
        """The customer has gone quiet — and if the last thing they did was answer a
        dialog, this is Aria's turn to say so.

        A tap is an answer, but it arrives on :meth:`on_rtvi`, which cannot speak: a
        click must never put the assistant's voice over the person clicking. So the
        answer waits here, for the one stimulus that means the floor is genuinely
        free. Every other idle tick is silence — a customer thinking is not a
        customer to be prompted, and the context already carries the note, so the
        turn is a plain :meth:`respond` with nothing added."""
        if not self._owed_a_reply:
            return _silence()
        self._owed_a_reply = False
        logger.info("aura: idle -> answering what the customer did on screen")
        return self.respond(session)

    async def on_rtvi(self, session: Session, msg: RTVIMessage) -> None:
        """Browser→brain message: one thing the customer just did on screen.

        None of it takes the floor here — a click must never put Aria's voice over
        the person clicking. Each event folds into her mirror and, unless it is the
        clip's own clock, puts one line in front of the model; an answered dialog
        also marks that Aria owes a reply, which :meth:`on_user_idle` delivers once
        the customer is genuinely quiet."""
        event = AURA_EVENTS.parse(msg)
        if event is None:
            return
        logger.info("aura: {} — {}", type(event).__voqal_event__, event)
        note = self.apply_event(event)
        if note is not None:
            self._append_note(note)

    # ─── Browser → brain: the customer's hand, and their answers ────────

    def apply_event(self, event: AuraEvent) -> str | None:
        """Fold one thing the customer did into the mirror; say what to tell Aria.

        A gesture is *named* and never valued — what they opened is read back
        through ``get_screen_context``, which is what keeps it from going stale in
        the context. Values the browser alone holds (the calculator they edited, the
        forex reference the page minted) go into the mirror, not the note. ``None``
        means fold it and say nothing, which is only ever the clip crossing a
        chapter: nobody decided it, and a note per chapter would refuse every video
        tool for the rest of the clip. No fallback arm — an event added to
        :data:`AuraEvent` and not handled here is a type error, not a silent drop."""
        view = self.view
        match event:
            # ── moving around ──
            case HomeOpened():
                view["screen"] = "home"
                view["the helpline panel"] = None
                return self.screen.moved("went back to the Aura Bank home page")
            case HelpCenterOpened():
                view["screen"] = "help"
                view["the helpline panel"] = None
                return self.screen.moved("opened the help centre themselves")
            case CategoryOpened():
                view["screen"] = "category"
                view["the category"] = event.category
                view["the helpline panel"] = None
                return self.screen.moved("opened a help-centre category themselves")
            case ArticleOpened():
                view["screen"] = "article"
                view["the open article"] = event.article_id
                view["the clip"] = None
                view["the helpline panel"] = None
                return self.screen.moved("opened a help article themselves")
            case ContactClosed():
                view["the helpline panel"] = None
                return self.screen.moved("closed the helpline panel")

            # ── the clip ──
            case VideoPaused():
                self._clip("playing", False)
                return self.screen.moved("paused the clip")
            case VideoResumed():
                self._clip("playing", True)
                return self.screen.moved("started the clip playing again")
            case VideoSeeked():
                self._clip("at second", event.start_sec)
                self._clip("step index", event.step_index)
                self._clip("playing", True)
                return self.screen.moved("tapped a step in the list, which jumped the clip to it")
            case VideoProgressed():
                self._clip("step index", event.step_index)
                return None

            # ── what only the browser holds ──
            case CalculatorOpened():
                view["screen"] = "calculator"
                view["the calculator"] = {
                    "kind": event.kind,
                    "inputs": dict(event.inputs),
                    "result": dict(event.result),
                }
                return self.screen.moved("opened a calculator themselves off the help page")
            case CalculatorChanged():
                calc = view["the calculator"]
                if isinstance(calc, dict):
                    calc["inputs"] = dict(event.inputs)
                    calc["result"] = dict(event.result)
                return self.screen.moved("changed the calculator's figures themselves")
            case ApplicationStarted():
                view["screen"] = "apply"
                view["the application"] = _blank_form(event.product)
                return self.screen.moved("started an application themselves off the help page")
            case FieldFilled():
                form = view["the application"]
                if isinstance(form, dict):
                    fields = form["fields"]
                    if isinstance(fields, dict):
                        fields[event.field] = event.value  # pyright: ignore[reportUnknownMemberType]
                return self.screen.moved("typed into the application themselves")
            case ApplicationSubmitted():
                form = view["the application"]
                if isinstance(form, dict):
                    form["submitted"] = True
                return self.screen.moved("submitted the application themselves")
            case CardControlsSaved():
                view["the card controls"] = event.model_dump() | {"saved": True}
                return self.screen.moved(
                    "saved their card controls — read them back before you describe them"
                )
            case ForexLeadSubmitted():
                view["screen"] = "forex"
                view["the forex card"] = {"requested": True, "reference": event.reference}
                return self.screen.moved("requested the forex card themselves")

            # ── an answer to a dialog Aria opened ──
            case AuthCompleted():
                return self._complete_auth(event)
            case AccountSelected():
                return self._complete_account(event)
            case CardSelected():
                return self._complete_card(event)
            case AuthCancelled() | AccountCancelled() | CardCancelled():
                return self._cancel_pending(event.nonce)

    def _clip(self, key: str, value: Any) -> None:
        """Patch one field of the clip, if there is one on screen.

        Every clip event can arrive after the customer has navigated away from the
        article — the player emits its last tick on the way out — so this is a
        no-op rather than a resurrection."""
        clip = self.view["the clip"]
        if isinstance(clip, dict):
            clip[key] = value  # pyright: ignore[reportUnknownMemberType]

    # ─── Brain → browser: the mirror moves first ────────────────────────

    def _show(self, action: ScreenMove) -> None:
        """Put something on screen: patch Aria's picture, then dispatch.

        Both, in that order, and only here — a dispatch that skipped the mirror
        would leave her reading a page one command behind her own last word. The
        browser never echoes this back: a brain's own dispatch is not an event."""
        self._mirror(action)
        self.session.dispatch(action)
        landed(*phrase(_LANG_BY_NAME[self.language], _PHRASE[type(action)]))

    def _mirror(self, action: ScreenMove) -> None:
        """Apply one of Aria's own commands to her picture of the page.

        Each arm follows what ``store.tsx`` actually does with that command, which
        is why the two are read together. The dialogs mirror nothing: what they put
        on screen is a question, and the answer arrives as an event."""
        view = self.view
        match action:
            case OpenHome():
                view["screen"] = "home"
                view["the helpline panel"] = None
            case OpenHelpCenter():
                view["screen"] = "help"
                view["the helpline panel"] = None
            case OpenCategory():
                view["screen"] = "category"
                view["the category"] = action.category
                view["the helpline panel"] = None
            case OpenArticle():
                view["screen"] = "article"
                view["the open article"] = action.article_id
                view["the clip"] = None
                view["the helpline panel"] = None
            case PlayHelpVideo():
                view["screen"] = "article"
                view["the clip"] = {
                    "id": action.video_id,
                    "playing": True,
                    "at second": action.start_sec,
                    "step index": 0,
                }
                view["the helpline panel"] = None
            case HighlightStep():
                self._clip("step index", action.index)
            case SeekVideo():
                self._clip("at second", action.start_sec)
                self._clip("playing", True)
            case PauseVideo():
                self._clip("playing", False)
            case ResumeVideo():
                self._clip("playing", True)
            case ShowContact():
                view["the helpline panel"] = action.topic
            case RunCalculator():
                view["screen"] = "calculator"
                view["the calculator"] = {
                    "kind": action.kind,
                    "inputs": dict(action.inputs),
                    "result": dict(action.result),
                }
            case StartApplication():
                view["screen"] = "apply"
                view["the application"] = _blank_form(action.product)
            case PrefillField():
                form = view["the application"]
                if isinstance(form, dict):
                    fields = form["fields"]
                    if isinstance(fields, dict):
                        fields[action.field] = action.value  # pyright: ignore[reportUnknownMemberType]
            case SubmitApplication():
                form = view["the application"]
                if isinstance(form, dict):
                    form["submitted"] = True
            case Compare():
                view["screen"] = "compare"
                view["the comparison"] = {
                    "kind": action.kind,
                    "options": [item.name for item in action.items],
                    "starred": action.recommend_id,
                }
            case FindBranch():
                view["screen"] = "locator"
                view["the branch results"] = {
                    "pincode": action.pincode,
                    "found": len(action.results),
                }
            case ShowChecklist():
                view["screen"] = "checklist"
                view["the checklist"] = {"title": action.title, "lines": len(action.items)}
            case SendToPhone():
                view["what we sent to their phone"] = {
                    "what": action.what,
                    "channel": action.channel,
                }
            case RaiseTicket():
                view["the ticket we raised"] = action.reference
            case ShowForexCard():
                view["screen"] = "forex"
                view["the forex card"] = {"requested": False}
            case ShowBalance():
                view["screen"] = "balance"
                view["the account they picked"] = _account_line(action.account)
            case ShowStatement():
                view["screen"] = "statement"
                view["the account they picked"] = _account_line(action.account)
            case ShowCardControls():
                view["screen"] = "card_controls"
                view["the card they picked"] = _card_line(action.card)
                view["the card controls"] = action.controls.model_dump() | {"saved": False}
            case Spotlight() | OpenAuth() | ChooseAccount() | ChooseCreditCard():
                pass

    def _append_note(self, text: str) -> None:
        """Put one line in front of the model without taking the floor.

        Appended as the customer's own content, which is what it is: every note that
        goes through here reports something they did on screen. It starts no turn —
        nothing about a tap means they stopped speaking — so the model reads it on
        its next one."""
        self.append_to_context(types.Content(role="user", parts=[types.Part(text=text)]))

    # ─── Tools: the help centre ─────────────────────────────────────────

    async def open_home(self) -> str:
        """Take the customer back to the Aura Bank home page."""
        logger.info("aura: open_home")
        self._show(OpenHome())
        return "home open"

    async def open_help_center(self) -> str:
        """Open the help centre's index of categories — for a customer who is
        browsing rather than asking one specific thing."""
        logger.info("aura: open_help_center")
        self._show(OpenHelpCenter())
        return "help centre open"

    async def open_category(self, category: str) -> str:
        """Open one help-centre category so its articles are listed on screen.

        Args:
            category: The category to list.
        """
        category = category.strip()
        if not category:
            return "need a category"
        logger.info("aura: open_category {!r}", category)
        self._show(OpenCategory(category=category))
        return f"category {category} open"

    async def open_article(self, article_id: str) -> str:
        """Open the help article that answers their question, full screen.

        This is the FIRST thing to do for any how-to question: speak one short
        line and call this in the same step, so the page is up as you say it.

        Args:
            article_id: Id of the article for this topic.
        """
        article_id = article_id.strip()
        if not article_id:
            return "need an article_id"
        logger.info("aura: open_article {!r}", article_id)
        self._show(OpenArticle(article_id=article_id))
        return f"article {article_id} open"

    # ─── Tools: the video ───────────────────────────────────────────────

    async def play_help_video(self, video_id: str, start_sec: int = 0) -> str:
        """Play Aura's own how-to clip, muted, from the second that answers their
        exact question — skip the intro. Call it in the same step as
        open_article, not in a step of its own.

        The customer watches. The on-screen step list carries the steps and
        follows the video by itself, so never read them aloud and say nothing
        while it plays.

        Args:
            video_id: Id of Aura's clip for this topic.
            start_sec: Second to start at — the chapter that answers them.
        """
        video_id = video_id.strip()
        if not video_id:
            return "need a video_id"
        start_sec = max(0, int(start_sec))
        logger.info("aura: play_help_video {} @{}s", video_id, start_sec)
        self._show(PlayHelpVideo(video_id=video_id, start_sec=start_sec))
        # What this returns is a rule the model reads every time, so it says the
        # cadence rule rather than restating the obvious. It used to end "now
        # narrate the steps … call highlight_step(index) as you describe each
        # one", which turned one question into five spoken interactions — the
        # step list already follows the video, so those calls changed nothing on
        # screen and cost an utterance each.
        return (
            f"playing {video_id} muted from {start_sec}s. The step list follows the video "
            "on its own, so highlight_step is not needed while it plays."
        )

    async def highlight_step(self, index: int) -> str:
        """Focus one step on screen when no video is carrying it — a paused clip,
        or a topic with no clip. At most once, with a few words that point at it
        ("this one here") in the same response — not a reading of the step.

        While a clip is playing the page highlights the step at the playback
        position by itself (``frontend/src/store.tsx``), so calling this during
        playback moves nothing and only costs a turn.

        Args:
            index: Zero-based index of the step to focus.
        """
        stale = self.screen.stale()
        if stale:
            return stale
        index = int(index)
        logger.info("aura: highlight_step {}", index)
        self._show(HighlightStep(index=index))
        return f"step {index} highlighted"

    async def seek_video(self, start_sec: int = 0) -> str:
        """Jump the playing clip to another second — a different chapter, or back
        over something they missed.

        Args:
            start_sec: Second to jump to.
        """
        stale = self.screen.stale()
        if stale:
            return stale
        start_sec = max(0, int(start_sec))
        logger.info("aura: seek_video @{}s", start_sec)
        self._show(SeekVideo(start_sec=start_sec))
        return f"seeked to {start_sec}s"

    async def pause_video(self) -> str:
        """Hold the clip where it is — they asked you to wait, or to talk. Say a
        word or two ("Paused.") in the same response."""
        stale = self.screen.stale()
        if stale:
            return stale
        logger.info("aura: pause_video")
        self._show(PauseVideo())
        return "paused"

    async def resume_video(self) -> str:
        """Play on from where you paused."""
        stale = self.screen.stale()
        if stale:
            return stale
        logger.info("aura: resume_video")
        self._show(ResumeVideo())
        return "resumed"

    async def show_contact(self, topic: str = "") -> str:
        """Put Aura's helpline numbers on screen. For anything genuinely
        account-specific, unresolved, or urgent — a lost or stolen card, or
        suspected fraud — show these immediately rather than playing a video.

        Args:
            topic: What they were stuck on, a few words in clean English.
        """
        topic = topic.strip()
        logger.info("aura: show_contact {!r}", topic)
        self._show(ShowContact(topic=topic))
        return "contact shown: helpline 1860-200-0100, emergency card block +91 22 2000 0200"

    @needs_result_now
    async def get_screen_context(self) -> str:
        """What the customer is looking at right now — the screen, the open article,
        where the clip is, and anything they have filled in or chosen.

        Call it before you act on something they point at, and whenever you are told
        they changed the screen themselves. It is free — it reads this session's own
        mirror, takes no floor, says nothing, and moves nothing on screen."""
        self.screen.read()
        logger.info(
            "aura: get_screen_context -> {} (v{})", self.view["screen"], self.screen.version
        )
        return screen_prose(_trim(self.view))

    # ─── Tools: the language of the call ────────────────────────────────

    @needs_result_now
    async def switch_language(self, request: LanguageRequest) -> str:
        """Move the call into the language the customer asked for. Call it on its
        own, before you say anything: it comes straight back to you, and the
        answer you give then is spoken in the new language.

        Only when they ask for a language. When they just start speaking another
        one, the call follows them without this.

        Args:
            request: The language they asked for.
        """
        language = request.language
        # Awaited, unlike the other demos' switch: the answer is spoken in this
        # same turn, and a refusal has to reach the model before it speaks.
        if language != self.language and not await self._follow(
            self.session, language, "the customer asked"
        ):
            return f"{language} is not available right now. Say so in {self.language}, briefly."
        self._belief.asked()
        landed(*phrase(_LANG_BY_NAME[language], "done"))
        # The turn's next request still carries the prompt it started with, in the
        # old language, so the result says what the new one will.
        return (
            f"The call is in {language} now. From this reply on, speak {language}, written in "
            f"{_SCRIPT[language]}.{_gender_rule(language, self.gender)} Answer whatever else they asked "
            "in the same breath; if they asked for nothing else, say in a few words that you can "
            "carry on in it, and ask what they need."
        )

    # ─── Tools: calculators, applications, comparisons ──────────────────

    @needs_result_now
    async def run_calculator(self, request: CalculatorRequest) -> str:
        """Open an on-screen calculator, fill it in and solve it.

        You only need the AMOUNT from the customer. Rate, tenure and existing EMIs
        default to sensible values and are shown on screen, so do not insist on
        them. Say the ONE headline figure back in words with the indicative
        caveat, and let the screen carry the working.

        Args:
            request: Which calculator, and the figures they gave.
        """
        kind = request.kind
        given = {
            "principal": request.principal,
            "monthly_income": request.monthly_income,
            "existing_emi": request.existing_emi,
            "annual_rate": request.annual_rate,
            "tenure_months": request.tenure_months,
        }
        keys = {
            "emi": ("principal", "annual_rate", "tenure_months"),
            "fd": ("principal", "annual_rate", "tenure_months"),
            "eligibility": ("monthly_income", "existing_emi", "annual_rate", "tenure_months"),
        }[kind]
        inputs: dict[str, float] = dict(_CALC_DEFAULTS.get(kind, {}))
        for key in keys:
            value = given[key]
            if value is None:
                continue
            with contextlib.suppress(TypeError, ValueError):
                inputs[key] = float(value)
        result = _compute_calc(kind, inputs)
        logger.info("aura: run_calculator {} -> {}", kind, result)
        self._show(RunCalculator(kind=kind, inputs=inputs, result=result))
        return (
            f"The {_CALC_NAMES.get(kind, kind)} calculator is on screen with {_pairs(inputs)}, "
            f"working out to {_pairs(result)}. The customer can see it — say what it means "
            "rather than reading the figures back."
        )

    async def start_application(self, request: ApplicationRequest) -> str:
        """Begin a new-customer application — a real top-of-funnel lead, and it
        needs no login. Then prefill_field each detail they give you, and submit
        only once they clearly agree.

        Args:
            request: Which application to open.
        """
        product = request.product
        logger.info("aura: start_application {}", product)
        self._show(StartApplication(product=product))
        return f"{product} application started"

    async def prefill_field(self, field: str, value: str = "") -> str:
        """Type one detail into the open application.

        Args:
            field: One of name, mobile, email, city, pan, employment,
                monthly_income, loan_amount, tenure_years.
            value: What to type. It renders on screen, so keep it clean English.
        """
        stale = self.screen.stale()
        if stale:
            return stale
        field = field.strip()
        if not field:
            return "need a field"
        logger.info("aura: prefill_field {}", field)
        self._show(PrefillField(field=field, value=value))
        return f"{field} filled"

    async def submit_application(self) -> str:
        """Send the open application. ONLY after the customer has clearly agreed —
        never auto-submit."""
        stale = self.screen.stale()
        if stale:
            return stale
        logger.info("aura: submit_application")
        self._show(SubmitApplication())
        return "submitted"

    async def compare(self, request: ComparisonRequest) -> str:
        """Put two or three real Aura products side by side and star the one that
        fits what they told you. Say only why you starred it; the table carries
        the rest.

        Args:
            request: The family, the options, and which one is starred.
        """
        if not request.items:
            return "need items to compare"
        logger.info("aura: compare {} ({})", request.kind, len(request.items))
        self._show(
            Compare(
                kind=request.kind,
                items=request.items,
                recommend_id=request.recommend_id,
                recommend_reason=request.recommend_reason,
            )
        )
        return f"comparison shown, {len(request.items)} options, recommended {request.recommend_id}"

    async def find_branch(self, pincode: str, results: list[BranchResult]) -> str:
        """Show nearby branches and ATMs for a pincode. Generate a few plausible
        ones for that area — they render on screen, so keep them clean English.

        Args:
            pincode: The pincode they gave you.
            results: A few nearby branches and ATMs.
        """
        logger.info("aura: find_branch {} ({})", pincode, len(results))
        self._show(FindBranch(pincode=pincode, results=results))
        return f"{len(results)} results shown for {pincode}"

    async def show_checklist(self, title: str, items: list[str]) -> str:
        """Put a document or eligibility checklist on screen. Do not read it out;
        the screen is the answer.

        Args:
            title: Heading, in clean English.
            items: Short lines, in clean English.
        """
        logger.info("aura: show_checklist {!r} ({})", title, len(items))
        self._show(ShowChecklist(title=title, items=[str(s) for s in items]))
        return f"checklist shown, {len(items)} items"

    async def send_to_phone(self, request: SendRequest) -> str:
        """'Send' the guide or steps you just walked through to their phone — a
        take-away once you have explained something.

        Args:
            request: What to send, on which channel, to which number.
        """
        logger.info("aura: send_to_phone {} via {}", request.what, request.channel)
        self._show(SendToPhone(what=request.what, channel=request.channel, number=request.number))
        return f"sent on {request.channel}"

    @needs_result_now
    async def raise_ticket(self, topic: str, summary: str = "") -> str:
        """Register a complaint or a callback request when something is genuinely
        account-specific or you could not resolve it. You get a reference number
        back — read it out in words and tell them to keep it.

        Args:
            topic: What it is about, a few words in clean English.
            summary: One sentence of detail, in clean English.
        """
        reference = _ticket_reference()
        logger.info("aura: raise_ticket {!r} -> {}", topic, reference)
        self._show(RaiseTicket(reference=reference, topic=topic, summary=summary))
        return f"ticket raised, reference {reference}"

    async def spotlight(self, target: str, label: str = "") -> str:
        """Draw a ring around one element to point at it.

        Args:
            target: 'calc_result', an application field id (name, mobile, email,
                city, pan, employment, monthly_income, loan_amount, tenure_years),
                or 'recommend' for the starred comparison card.
            label: Optional short caption for the ring.
        """
        target = target.strip()
        if not target:
            return "need a target"
        logger.info("aura: spotlight {}", target)
        self._show(Spotlight(target=target, label=label))
        return f"{target} spotlighted"

    async def show_forex_card(self) -> str:
        """Show the Aura Multi-Currency Forex Card with its one-tap request — the
        Journey A cross-sell, once they are enabling international card use.

        Point at it in one short line. Do not recite the benefits; the screen
        lists them, and the customer taps 'Request this card' to register."""
        logger.info("aura: show_forex_card")
        self._show(ShowForexCard())
        return "forex card screen up; the customer taps 'Request this card' to register interest"

    # ─── Tools: the secure ones ─────────────────────────────────────────
    #
    # None of these block. ``show_auth_popup``, ``choose_account`` and
    # ``choose_credit_card`` dispatch a screen carrying a nonce and return; the
    # customer answers in their own time and ``on_rtvi`` folds the answer in.
    #
    # What holds the order is ``authenticated_context``, minted in
    # ``_complete_auth`` on the browser's report that the customer completed a real
    # on-screen sign-in — the only path that mints one. It is never in the model's
    # context as anything but an opaque string it was handed, so no prompt can talk
    # the model into producing one, and every tool below re-checks it against the
    # one this session actually minted before it returns a figure. The error a
    # missing or invalid one earns is the mechanism, not an edge case: it is what
    # pushes a model that skipped ahead back to asking the customer.

    def _verify(self, token: str) -> dict[str, Any] | None:
        """Return the claims iff ``token`` is the handle THIS session minted and it
        has not expired; else None."""
        given = str(token or "").strip().upper()
        if not self._token or not self._claims:
            return None
        if not hmac.compare_digest(given, self._token):
            return None
        if int(self._claims.get("exp", 0)) < int(time.time()):
            return None
        return self._claims

    def _selected_account(self, account_id: str, payload: dict[str, Any]) -> dict[str, Any] | None:
        """The account for ``account_id``, iff it belongs to the token AND the
        customer actually picked it via ``choose_account``. Enforces "explicitly
        selected"."""
        account_id = str(account_id or "").strip()
        owned = set(payload.get("accounts") or [])
        if account_id not in owned or account_id not in self._selected:
            return None
        return _account_by_id(account_id)

    def _selected_card(self, card_id: str, payload: dict[str, Any]) -> dict[str, Any] | None:
        """The card for ``card_id``, iff it belongs to the token AND the customer
        actually picked it via ``choose_credit_card``. Mirrors
        :meth:`_selected_account`."""
        card_id = str(card_id or "").strip()
        owned = set(payload.get("cards") or [])
        if card_id not in owned or card_id not in self._selected_cards:
            return None
        return _card_by_id(card_id)

    def _open_dialog(self, kind: str) -> str:
        """Stamp a fresh nonce and record what it asks for."""
        nonce = secrets.token_hex(8)
        self._open_dialogs[nonce] = kind
        return nonce

    def _close_dialog(self, nonce: str, kind: str) -> bool:
        """True iff ``nonce`` answers a dialog of ``kind`` that is actually open.

        The nonce is what makes a browser message trustworthy: it was minted here,
        went out with the dialog, and closes that one dialog once. A replay, or a
        card answer arriving for a sign-in, matches nothing and is dropped. It is a
        handshake token for a question the customer was asked, not the whole-state
        reconciliation nonce that died with ``state_sync``."""
        if self._open_dialogs.get(nonce) != kind:
            logger.info("aura: {} for an unknown or stale dialog", kind)
            return False
        del self._open_dialogs[nonce]
        return True

    async def show_auth_popup(self) -> str:
        """Put a secure sign-in on the customer's screen. Required before anything
        to do with THEIR money — balance, statement, or card.

        Returns as soon as the sheet is up. It does NOT wait: the customer
        authorises it in their own time, and you are told when they have and handed
        an ``authenticated_context`` then. Say one short line ("I'll put a secure
        sign-in on your screen") and carry on being useful. Do not call any account
        or card tool until you hold that token, and never write one yourself."""
        if self._token:
            return (
                f"{_DEMO_CUSTOMER['name']} is already signed in on this call — do not ask them "
                f"again. Their authenticated_context is {self._token}. Call "
                "choose_account(authenticated_context) so they pick which account to view."
            )
        nonce = self._open_dialog("auth")
        logger.info("aura: show_auth_popup -> secure sign-in on screen")
        self._show(
            OpenAuth(
                nonce=nonce,
                name=str(_DEMO_CUSTOMER["name"]),
                masked_mobile=str(_DEMO_CUSTOMER["masked_mobile"]),
            )
        )
        return (
            "The sign-in is on screen and the customer is NOT signed in yet. You will be told "
            "when they authorise it, and handed an authenticated_context then. Until then no "
            "account or card tool will work. Never ask them to read anything out, and do not "
            "call this again while it is up."
        )

    async def choose_account(self, authenticated_context: str) -> str:
        """Put the customer's accounts on screen so they tap the one they mean.

        Returns as soon as the picker is up. It does NOT wait: the customer
        chooses — not you, and not by name over voice — and you are told which one
        when they do. Required before ``get_account_balance`` or ``get_statement``.

        Args:
            authenticated_context: The token you were handed when the customer
                signed in.
        """
        payload = self._verify(authenticated_context)
        if not payload:
            return _BAD_TOKEN
        owned = set(payload.get("accounts") or [])
        accounts = [
            AccountRef.model_validate(a) for a in _DEMO_ACCOUNTS if a["account_id"] in owned
        ]
        nonce = self._open_dialog("account")
        logger.info("aura: choose_account -> picker ({} accounts)", len(accounts))
        self._show(ChooseAccount(nonce=nonce, accounts=accounts))
        return (
            f"The account picker is on screen with {len(accounts)} account(s), and nothing is "
            "chosen yet. You will be told which one the customer taps, with its account_id. Do "
            "not call get_account_balance or get_statement until then, and do not guess an "
            "account_id."
        )

    @needs_result_now
    async def get_account_balance(self, authenticated_context: str, account_id: str) -> str:
        """The current balance of the account the customer picked, on screen.

        The figure is on the card in front of them — say what it means, don't read
        the digits back.

        Args:
            authenticated_context: The token you were handed when the customer
                signed in.
            account_id: The account the customer picked in ``choose_account``.
        """
        payload = self._verify(authenticated_context)
        if not payload:
            return _NOT_SIGNED_IN
        acc = self._selected_account(account_id, payload)
        if not acc:
            return _NO_ACCOUNT
        as_of = datetime.now(UTC).astimezone().strftime("%Y-%m-%d")
        logger.info("aura: get_account_balance {}", acc["account_id"])
        self._show(
            ShowBalance(
                account=AccountRef.model_validate(acc),
                balance=acc["balance"],
                currency=acc["currency"],
                as_of=as_of,
            )
        )
        nickname = acc.get("nickname") or acc["branch"]
        return (
            f"The balance is on screen for the {nickname} account ({acc['masked_number']}, "
            f"{acc['branch']}): {acc['currency']} {_num(acc['balance'])} as of {as_of}. The "
            "figure is on the card in front of them — say what it means, do not read the "
            "digits back."
        )

    @needs_result_now
    async def get_statement(
        self,
        authenticated_context: str,
        account_id: str,
        start_date: str = "",
        end_date: str = "",
    ) -> str:
        """Put the account's transactions for a date range on screen.

        Defaults to the last ninety days. The list is on screen — summarise it
        (how many, what stands out), never read it out row by row.

        Args:
            authenticated_context: The token you were handed when the customer
                signed in.
            account_id: The account the customer picked in ``choose_account``.
            start_date: Start of the range, YYYY-MM-DD. Blank for ninety days ago.
            end_date: End of the range, YYYY-MM-DD. Blank for today.
        """
        payload = self._verify(authenticated_context)
        if not payload:
            return _NOT_SIGNED_IN
        acc = self._selected_account(account_id, payload)
        if not acc:
            return _NO_ACCOUNT
        today = datetime.now(UTC).astimezone().date()
        start = _parse_date(start_date) or (today - timedelta(days=90))
        end = _parse_date(end_date) or today
        rows: list[dict[str, Any]] = []
        for days_ago, desc, amount, kind in _DEMO_TXNS.get(acc["account_id"], []):
            d = today - timedelta(days=days_ago)
            if start <= d <= end:
                rows.append(
                    {"date": d.isoformat(), "description": desc, "amount": amount, "kind": kind}
                )
        rows.sort(key=lambda r: r["date"], reverse=True)
        credits = sum(r["amount"] for r in rows if r["kind"] == "credit")
        debits = sum(r["amount"] for r in rows if r["kind"] == "debit")
        logger.info("aura: get_statement {} ({} txns)", acc["account_id"], len(rows))
        self._show(
            ShowStatement(
                account=AccountRef.model_validate(acc),
                from_date=start.isoformat(),
                to_date=end.isoformat(),
                transactions=[StatementTxn.model_validate(r) for r in rows],
                currency=acc["currency"],
            )
        )
        # The rows go back as lines rather than a payload: the model has to be able
        # to say what stands out, but a JSON blob here is what the note-echo fed on.
        listed = "\n".join(
            f"  {r['date']}  {r['description']}  "
            f"{'+' if r['kind'] == 'credit' else '-'}{_num(r['amount'])}"
            for r in rows
        )
        return (
            f"The statement is on screen: {len(rows)} transaction(s) from {start.isoformat()} "
            f"to {end.isoformat()}, {acc['currency']} {_num(credits)} in and "
            f"{_num(debits)} out.\n{listed}\n"
            "Summarise it — how many, what stands out — and never read it out row by row."
        )

    async def choose_credit_card(self, authenticated_context: str) -> str:
        """Put the customer's credit cards on screen so they tap the one they mean.

        Returns as soon as the picker is up; it does NOT wait. You are told which
        card they tapped. Required before ``show_card_controls``.

        Args:
            authenticated_context: The token you were handed when the customer
                signed in.
        """
        payload = self._verify(authenticated_context)
        if not payload:
            return _BAD_TOKEN
        owned = set(payload.get("cards") or [])
        cards = [CardRef.model_validate(c) for c in _DEMO_CARDS if c["card_id"] in owned]
        nonce = self._open_dialog("card")
        logger.info("aura: choose_credit_card -> picker ({} cards)", len(cards))
        self._show(ChooseCreditCard(nonce=nonce, cards=cards))
        return (
            f"The card picker is on screen with {len(cards)} card(s), and nothing is chosen "
            "yet. You will be told which one the customer taps, with its card_id. Do not call "
            "show_card_controls until then, and do not guess a card_id."
        )

    async def show_card_controls(self, authenticated_context: str, card_id: str) -> str:
        """Open the usage & limits form for the card the customer picked — domestic
        and international use, online, contactless, ATM, and the spend limit.

        They adjust and save it themselves. Say your one line pointing at the
        form with this call — its result reaches you only on your next turn. Do
        NOT read the toggles aloud; the form shows them.

        Args:
            authenticated_context: The token you were handed when the customer
                signed in.
            card_id: The card the customer picked in ``choose_credit_card``.
        """
        payload = self._verify(authenticated_context)
        if not payload:
            return _NOT_SIGNED_IN
        card = self._selected_card(card_id, payload)
        if not card:
            return _NO_CARD
        controls = card["controls"]
        logger.info("aura: show_card_controls {}", card["card_id"])
        self._show(
            ShowCardControls(
                card=CardRef.model_validate(card),
                credit_limit=card["credit_limit"],
                controls=CardControls.model_validate(controls),
            )
        )
        toggles = ", ".join(
            f"{k.removesuffix('_enabled').replace('_', ' ')} {'on' if v else 'off'}"
            for k, v in controls.items()
            if isinstance(v, bool)
        )
        limits = _pairs({k: v for k, v in controls.items() if not isinstance(v, bool)})
        # Read a turn after the call, so it reports what went up and what the form
        # held then; the cross-sell cue lives in the prompt, beside the call.
        return (
            f"The usage & limits form went up for the {card['product']} card "
            f"({card['masked_number']}), showing {toggles}, with {limits}. The customer "
            "adjusts and saves it themselves — the form shows the toggles, so do not read "
            "them aloud."
        )

    # ── The dialogs Aria opened, answered ─────────────────────────────────────

    def _cancel_pending(self, nonce: str) -> str | None:
        """The customer closed a dialog without answering it — which is an answer."""
        kind = self._open_dialogs.pop(nonce, None)
        if kind is None:
            return None
        logger.info("aura: {} dialog dismissed by the customer", kind)
        self._owed_a_reply = True
        return _DISMISSED[kind]

    def _complete_auth(self, event: AuthCompleted) -> str | None:
        """The browser reports the customer finished the on-screen sign-in. THIS is
        where the handle is minted — only reachable after that authorisation, which
        is why the LLM can never produce one itself."""
        if not self._close_dialog(event.nonce, "auth"):
            return None
        now = int(time.time())
        self._token = _mint_handle()
        self._claims = {
            "sub": _DEMO_CUSTOMER["id"],
            "name": _DEMO_CUSTOMER["name"],
            "accounts": [a["account_id"] for a in _DEMO_ACCOUNTS],
            "cards": [c["card_id"] for c in _DEMO_CARDS],
            "iat": now,
            "exp": now + _AUTH_TTL_SECONDS,
        }
        logger.info("aura: auth_complete -> handle minted for {}", _DEMO_CUSTOMER["name"])
        self.view["signed in"] = "yes"
        self.view["their name"] = _DEMO_CUSTOMER["name"]
        self._owed_a_reply = True
        return (
            "The customer has just authorised the secure sign-in, so they are now signed in. "
            f"Their authenticated_context is {self._token} — pass it back exactly as written to "
            "every account and card tool, and never alter it. Next, call "
            "choose_account(authenticated_context) if they want a balance or statement, or "
            "choose_credit_card(authenticated_context) if they want card controls."
        )

    def _complete_account(self, event: AccountSelected) -> str | None:
        """The customer tapped an account in the picker."""
        if not self._close_dialog(event.nonce, "account"):
            return None
        acc = _account_by_id(event.account_id)
        if acc is None:
            logger.info("aura: account_selected names no account we hold ({})", event.account_id)
            return None
        self._selected.add(event.account_id)
        logger.info("aura: account_selected -> {}", event.account_id)
        self.view["the account they picked"] = {
            "account id": acc["account_id"],
            "type": acc["type"],
            "number": acc["masked_number"],
        }
        self._owed_a_reply = True
        return (
            f"The customer has just picked their {acc['type']} account "
            f"({acc['masked_number']}, {acc['branch']}). Its account_id is "
            f"{acc['account_id']} — you may now call get_account_balance or get_statement "
            "with it and the authenticated_context."
        )

    def _complete_card(self, event: CardSelected) -> str | None:
        """The customer tapped a card in the picker."""
        if not self._close_dialog(event.nonce, "card"):
            return None
        card = _card_by_id(event.card_id)
        if card is None:
            logger.info("aura: card_selected names no card we hold ({})", event.card_id)
            return None
        self._selected_cards.add(event.card_id)
        logger.info("aura: card_selected -> {}", event.card_id)
        self.view["the card they picked"] = {
            "card id": card["card_id"],
            "product": card["product"],
            "number": card["masked_number"],
        }
        self._owed_a_reply = True
        return (
            f"The customer has just picked their {card['product']} card "
            f"({card['network']}, {card['masked_number']}). Its card_id is {card['card_id']} — "
            "you may now call show_card_controls with it and the authenticated_context."
        )
