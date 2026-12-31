"""AuraBrain — the Aura Bank L1 banking support assistant.

A caller asks a "how do I…" question; Aria says one short line and puts the
answer on their screen. This desk is built for speed, and four choices carry it:

  * **One request per turn.** A tool call that needs its result back costs a
    second trip to the model, more than a second of silence. Only
    :meth:`AuraBrain.calculate` does (the model cannot do the sum itself); every
    other tool's result waits for the customer's next message.
  * **No silent call.** The prompt has the model speak before it calls, except
    for the sum and the customer's own account, whose lines are written: asked to
    announce a sum it has said "I'm working it out" and made no call. When it calls
    first, :meth:`AuraBrain._model_stream` puts a written line in front of
    the call (``_LINES``), so the customer hears something as the screen moves.
  * **The screen goes with the question.** What is on screen now is added to the
    end of each request and never kept (:meth:`AuraBrain._arguments`), so the
    model never spends a trip reading it, never sees an old copy, and every
    request before it stays a prefix OpenAI has cached.
  * **One prompt.** It does not change with the language or the screen, for the
    same cache.

**Language is not a setting.** The recognizer hears every language on the page
and the model answers in the customer's. The voice follows the text: the script
of a reply's first words says which language it is in, and both legs move there
before the first word is spoken (:meth:`AuraBrain._speak_in`). They move once
before the model runs too, to the language the customer just spoke, so that
Voqalize's own acknowledgement is in it.

**The secure screens** are run by this file, not by the model. The model can ask
for a balance, a statement or a card's controls (:meth:`AuraBrain.show_account`);
what opens is whichever step the customer has not done yet — the sign-in, then
the picker, then the thing itself — and each answer opens the next step at once.
The model is never handed a sign-in, an account id or a card id, so there is
nothing it could invent or repeat wrongly. Nothing waits on the customer: a
dialog returns at once, and what they tapped is answered when they are next
quiet (:meth:`AuraBrain.on_user_idle`).
"""

from __future__ import annotations

import asyncio
import os
import random
import re
import secrets
import time
from collections.abc import AsyncGenerator, AsyncIterator, Callable
from dataclasses import dataclass
from datetime import UTC, datetime, timedelta
from typing import Any, Literal, get_args

from loguru import logger
from openai import AsyncOpenAI
from pydantic import BaseModel, Field
from voqalize_demos import PATIENCE, PHRASES, say_line, screen_prose

from voqalize.sdk import (
    Action,
    RequestRejected,
    RTVIMessage,
    Session,
    Speech,
    UserIdle,
    UserMessage,
)
from voqalize.sdk._portable import Request, Turn, arguments
from voqalize.sdk.openai import OpenAIBrain
from voqalize.sdk.voice import ModelChunk, ModelPart, needs_result_now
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

#: Fetching and pointing, not reasoning: the small model is enough here (owner,
#: 2026-12-30).
MODEL = "gpt-6-luna"
#: Every reasoning token is silence before the first word.
REASONING = "none"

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


# How long the customer is quiet before a tap is answered. A tap cannot be
# answered where it arrives (`on_rtvi` never speaks), so this is the wait between
# the tap and the word about it. An idle tick with nothing to answer is silence.
_IDLE_MS = 1500

# How long a sign-in lasts.
_SIGNED_IN_SECONDS = 30 * 60


# ─── Aria's mirror of the page ─────────────────────────────────────────────────
# The one copy of what is on screen, patched from both directions and sent with
# each request. The keys go to the model verbatim, so they are written as a
# reader would say them; ``_trim`` drops the empty ones.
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
        "waiting for them to": None,
        "signed in as": None,
        "the account they picked": None,
        "the card they picked": None,
        "the card controls": None,
        "the forex card": None,
        "the last thing they did on screen themselves": None,
    }


#: What each screen shows, by its key in the mirror. The mirror keeps the last of
#: each, as the page does; the model is told only about the one that is up.
_ON_SCREEN: dict[str, str] = {
    "the category": "category",
    "the open article": "article",
    "the clip": "article",
    "the calculator": "calculator",
    "the comparison": "compare",
    "the branch results": "locator",
    "the checklist": "checklist",
    "the card controls": "card_controls",
    "the forex card": "forex",
}


def _on_screen(view: dict[str, Any]) -> dict[str, Any]:
    """The mirror without the screens that are not up, and without what is empty. An
    application stays: it is still open, half filled, on another page."""
    here = view["screen"]
    return _trim({k: v for k, v in view.items() if _ON_SCREEN.get(k, here) == here})


# The fields each application form renders, in order — the same templates the
# browser holds, for the same reason ``_compute_calc`` is duplicated above: a form
# Aria describes and a form the customer sees must be the same form.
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
# The page sends the language to greet in and the one spoken where the visitor
# is; both only decide how the call starts. From then on the model answers in the
# customer's language and the voice follows what it wrote (``_speak_in``).
#
# **Only the voice moves.** The screen stays in English: the customer is looking
# at Aura's real, English help pages, and an assistant that reads a Tamil sentence
# off an English screen is describing what is in front of them.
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


#: The recognizer that hears every language on the page in one call.
#: ``audira`` hears one language per session.
_STT_MODEL = "likhita"

#: The page's languages ``likhita`` cannot choose between per turn, so it
#: refuses a list that names one, whole. They stay off the list, and a call in
#: one hears that language alone, on ``audira``.
_ONE_LANGUAGE_ONLY: frozenset[LanguageName] = frozenset({"Odia"})

#: The Unicode block each script is written in. Devanagari is Hindi's and
#: Marathi's both, so it is told apart by what the customer last spoke.
_BLOCKS: tuple[tuple[int, int, LanguageName], ...] = (
    (0x0900, 0x097F, "Hindi"),
    (0x0980, 0x09FF, "Bengali"),
    (0x0A00, 0x0A7F, "Punjabi"),
    (0x0A80, 0x0AFF, "Gujarati"),
    (0x0B00, 0x0B7F, "Odia"),
    (0x0B80, 0x0BFF, "Tamil"),
    (0x0C00, 0x0C7F, "Telugu"),
    (0x0C80, 0x0CFF, "Kannada"),
    (0x0D00, 0x0D7F, "Malayalam"),
)

#: Whole Latin words a reply may open with before it is taken to be English. An
#: Indian-language reply that opens on a name the model left in Latin ("UPI लिमिट…")
#: shows its own script within these.
_LATIN_WORDS = 3

#: Words a customer's turn needs before it moves the voice ahead of the reply.
#: Shorter ones ("okay", "haan ji") are said inside every language here.
_MOVING_WORDS = 3


def _script_language(text: str) -> LanguageName | None:
    """The page language whose script appears in ``text``; None when none does."""
    for ch in text:
        point = ord(ch)
        # The danda is in Devanagari's block and ends sentences in the others too.
        if 0x0964 <= point <= 0x0965:
            continue
        for low, high, name in _BLOCKS:
            if low <= point <= high:
                return name
    return None


def _listening_for(
    primary: LanguageName, region: LanguageName | None = None
) -> tuple[Language, ...]:
    """Every language ``likhita`` routes, the likeliest first: the call's own (a
    turn it cannot place is heard in the first), then English, Hindi and the one
    spoken where the visitor is, then the rest."""
    order: list[LanguageName] = [primary, "English", "Hindi"]
    if region is not None:
        order.append(region)
    order += get_args(LanguageName)
    return tuple(_LANG_BY_NAME[n] for n in dict.fromkeys(order) if n not in _ONE_LANGUAGE_ONLY)


def _config(
    language_name: LanguageName,
    voice: str | None = None,
    *,
    region: LanguageName | None = None,
    multi: bool = True,
) -> Config:
    """Both legs on the same language, and the idle timeout that makes a tap an answer.

    The voice defaults to Aria's. ``multi=False`` is the one-language recognizer,
    for a Voqalize that predates ``likhita``. Naming one leg and not the other is
    refused at the call site, which is why they are written together here."""
    language = _LANG_BY_NAME[language_name]
    if language_name in _ONE_LANGUAGE_ONLY:
        # Named: a request that leaves the model out keeps the one in force.
        stt = SttConfig(model="audira", language=language, patience=PATIENCE)
    elif multi:
        stt = SttConfig(
            model=_STT_MODEL, languages=_listening_for(language_name, region), patience=PATIENCE
        )
    else:
        stt = SttConfig(language=language, patience=PATIENCE)
    return Config(
        # Every demo desk runs the same low `patience`, so what prod measures is
        # one setting. This is the desk it is hardest on: a caller reads out
        # digits and pauses while they find them. A half-heard number is the
        # thing to watch for.
        stt=stt,
        tts=TtsConfig(voice=voice or _ARIA_VOICES[language_name], language=language),
        idle=IdleConfig(timeout_ms=_IDLE_MS),
    )


# ─── The lines this file says itself ───────────────────────────────────────────
#: What is said for a call the model made without a word. ``shown`` and ``done``
#: are the demos' shared lines; the rest are this desk's.
Line = Literal["shown", "done", "working", "approve", "pick"]

_LINES: dict[LanguageName, dict[Literal["working", "approve", "pick"], str]] = {
    "English": {
        "working": "Let me work that out.",
        "approve": "Please approve the sign-in on your screen.",
        "pick": "Please pick one on your screen.",
    },
    "Hindi": {
        "working": "चलिए, हिसाब देखते हैं।",
        "approve": "स्क्रीन पर साइन-इन अप्रूव कर दीजिए।",
        "pick": "स्क्रीन पर एक चुन लीजिए।",
    },
    "Bengali": {
        "working": "চলুন, হিসাবটা দেখি।",
        "approve": "স্ক্রিনে সাইন-ইনটা অ্যাপ্রুভ করে দিন।",
        "pick": "স্ক্রিনে একটা বেছে নিন।",
    },
    "Gujarati": {
        "working": "ચાલો, હિસાબ જોઈએ.",
        "approve": "સ્ક્રીન પર સાઇન-ઇન અપ્રૂવ કરી દો.",
        "pick": "સ્ક્રીન પર એક પસંદ કરી લો.",
    },
    "Kannada": {
        "working": "ಬನ್ನಿ, ಲೆಕ್ಕ ನೋಡೋಣ.",
        "approve": "ಸ್ಕ್ರೀನ್ ಮೇಲೆ ಸೈನ್-ಇನ್ ಅಪ್ರೂವ್ ಮಾಡಿ.",
        "pick": "ಸ್ಕ್ರೀನ್ ಮೇಲೆ ಒಂದನ್ನು ಆರಿಸಿ.",
    },
    "Malayalam": {
        "working": "കണക്ക് നോക്കാം.",
        "approve": "സ്ക്രീനിൽ സൈൻ-ഇൻ അപ്രൂവ് ചെയ്യൂ.",
        "pick": "സ്ക്രീനിൽ ഒരെണ്ണം തിരഞ്ഞെടുക്കൂ.",
    },
    "Marathi": {
        "working": "चला, हिशेब पाहूया.",
        "approve": "स्क्रीनवर साइन-इन अप्रूव्ह करा.",
        "pick": "स्क्रीनवर एक निवडा.",
    },
    # Not yet heard by a native speaker.
    "Odia": {
        "working": "ଆସନ୍ତୁ, ହିସାବ ଦେଖିବା।",
        "approve": "ସ୍କ୍ରିନରେ ସାଇନ୍-ଇନ୍ ଆପ୍ରୁଭ୍ କରିଦିଅନ୍ତୁ।",
        "pick": "ସ୍କ୍ରିନରେ ଗୋଟିଏ ବାଛନ୍ତୁ।",
    },
    "Punjabi": {
        "working": "ਚਲੋ, ਹਿਸਾਬ ਦੇਖਦੇ ਹਾਂ।",
        "approve": "ਸਕ੍ਰੀਨ ਤੇ ਸਾਈਨ-ਇਨ ਅਪਰੂਵ ਕਰ ਦਿਓ।",
        "pick": "ਸਕ੍ਰੀਨ ਤੇ ਇੱਕ ਚੁਣ ਲਓ।",
    },
    "Tamil": {
        "working": "கணக்கு பார்க்கலாம்.",
        "approve": "ஸ்கிரீனில் சைன்-இன் அப்ரூவ் செய்யுங்கள்.",
        "pick": "ஸ்கிரீனில் ஒன்றைத் தேர்ந்தெடுங்கள்.",
    },
    "Telugu": {
        "working": "లెక్క చూద్దాం.",
        "approve": "స్క్రీన్ మీద సైన్-ఇన్ అప్రూవ్ చేయండి.",
        "pick": "స్క్రీన్ మీద ఒకటి ఎంచుకోండి.",
    },
}


def _line(language: LanguageName, what: Line) -> str:
    if what == "shown" or what == "done":
        return random.choice(PHRASES[_LANG_BY_NAME[language]][what])
    return _LINES[language][what]


# ─── The demo customer ─────────────────────────────────────────────────────────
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


# What the model is told when the customer closes a dialog without answering it.
_DISMISSED = {
    "auth": "(The customer closed the secure sign-in without signing in. Offer to open it again "
    "whenever they like, or to help with something else.)",
    "account": "(The customer closed the account picker without choosing. Ask if they still want "
    "it, or offer other help.)",
    "card": "(The customer closed the card picker without choosing. Ask if they still want it, "
    "or offer other help.)",
}


# ─── What Aria can put on screen ───────────────────────────────────────────────
# The browser holds the articles and the clips and draws them. This is the map from
# what a customer asks for to the article, the clip and the second in it that
# answers them, so the model picks a topic and never an id or a timestamp. Keep the
# ids, and the chapters below, in step with ``frontend/src/kb``.
@dataclass(frozen=True)
class _Topic:
    article: str
    title: str
    video: str = ""
    start: int = 0
    #: A card is lost or money is gone: the helpline comes up with the article.
    urgent: bool = False


#: Where each chapter of each clip starts, in seconds: the clip's step list.
_CHAPTERS: dict[str, tuple[int, ...]] = {
    "M_Oxpto2PRo": (8, 15, 23, 27, 33, 40, 56, 76),
    "Mv_Tktxl40s": (13, 20, 36, 52),
    "i8SJ-9wAB1o": (18, 31, 44, 55, 128, 155, 216),
    "VxO3yJmBuRE": (9, 18, 31, 42, 50),
}

_DEBIT_CARD = "debit-card-pin-and-controls"
_REGISTER = "register-mobile-and-netbanking"
_TRANSFER = "fund-transfer-add-payee"

_ARTICLES: dict[str, _Topic] = {
    "debit-card-pin": _Topic(_DEBIT_CARD, "debit card PIN", "Mv_Tktxl40s", 36),
    "debit-card-limits": _Topic(_DEBIT_CARD, "debit card limits", "Mv_Tktxl40s", 52),
    "lock-debit-card": _Topic(_DEBIT_CARD, "locking a debit card", "Mv_Tktxl40s", 52, urgent=True),
    "block-credit-card": _Topic("block-credit-card", "blocking a credit card", urgent=True),
    "credit-card-bill-payment": _Topic("credit-card-bill-payment", "credit card bill payment"),
    "edge-rewards": _Topic("edge-rewards", "EDGE rewards"),
    "open-savings-account": _Topic("open-savings-account", "opening a savings account"),
    "kyc-rekyc": _Topic("kyc-rekyc", "re-KYC and updating details"),
    "minimum-balance": _Topic("minimum-balance", "minimum balance"),
    "cheque-book": _Topic("cheque-book", "cheque book"),
    "register-mobile-app": _Topic(_REGISTER, "registering on the app", "i8SJ-9wAB1o", 18),
    "register-net-banking": _Topic(_REGISTER, "registering for net banking", "i8SJ-9wAB1o", 128),
    "reset-mpin": _Topic("reset-mpin", "resetting the MPIN", "i8SJ-9wAB1o", 44),
    "send-money": _Topic(_TRANSFER, "sending money", "VxO3yJmBuRE", 9),
    "add-payee": _Topic(_TRANSFER, "adding a payee", "VxO3yJmBuRE", 18),
    "transfer-limits-and-timings": _Topic("upi-neft-imps-limits", "transfer limits and timings"),
    "interest-certificate": _Topic(
        "interest-certificate", "interest certificate", "M_Oxpto2PRo", 15
    ),
    "tds-certificate": _Topic("tds-certificate", "TDS certificate"),
    "home-loan-statement": _Topic("home-loan-statement", "home loan statement"),
    "open-fixed-deposit": _Topic("open-fixed-deposit", "opening a fixed deposit"),
    "complaints": _Topic("grievance-redressal", "complaints and disputes"),
}

_KYC_DOCUMENTS = ("PAN card", "Aadhaar or another address proof", "A recent photo")
_CHECKLISTS: dict[str, tuple[str, tuple[str, ...]]] = {
    "documents-savings-account": (
        "Documents to open a savings account",
        (*_KYC_DOCUMENTS, "Your mobile number linked to Aadhaar"),
    ),
    "documents-credit-card": (
        "Documents to apply for a credit card",
        (*_KYC_DOCUMENTS, "Recent salary slips or your latest ITR"),
    ),
    "documents-personal-loan": (
        "Documents to apply for a personal loan",
        (*_KYC_DOCUMENTS, "Recent salary slips", "Bank statements for the last 6 months"),
    ),
    "documents-home-loan": (
        "Documents to apply for a home loan",
        (
            *_KYC_DOCUMENTS,
            "Salary slips and Form 16, or ITR and financial statements if self-employed",
            "Bank statements for the last 6 months",
            "Property documents",
        ),
    ),
}

Topic = Literal[
    "home",
    "help-center",
    "helpline",
    "forex-card",
    "debit-card-pin",
    "debit-card-limits",
    "lock-debit-card",
    "block-credit-card",
    "credit-card-bill-payment",
    "edge-rewards",
    "open-savings-account",
    "kyc-rekyc",
    "minimum-balance",
    "cheque-book",
    "register-mobile-app",
    "register-net-banking",
    "reset-mpin",
    "send-money",
    "add-payee",
    "transfer-limits-and-timings",
    "interest-certificate",
    "tds-certificate",
    "home-loan-statement",
    "open-fixed-deposit",
    "complaints",
    "documents-savings-account",
    "documents-credit-card",
    "documents-personal-loan",
    "documents-home-loan",
]
_PAGES = {"home", "help-center", "helpline", "forex-card"}
assert set(get_args(Topic)) == _PAGES | set(_ARTICLES) | set(_CHECKLISTS), (
    "Topic and the tables behind it disagree"
)


# ─── The prompt ────────────────────────────────────────────────────────────────


def _system_instruction(name: str = AGENT_NAME, gender: str = "woman") -> str:
    """The one prompt of a call. Nothing in it moves with the language or the
    screen, so OpenAI has it cached from the first request to the last."""
    forms = "masculine" if gender == "man" else "feminine"
    return f"""You are {name}, who looks after customers on the Aura Bank website. You talk with them by voice, and you control the page they are looking at. On every turn, answer them in a short line and put the right thing on their screen.

YOUR REPLY
- Answer their last message in one or two short sentences, starting with the answer itself. Say each thing once.
- When they ask for something a screen can show, write your line first and then call the tool, in the same reply. The screen is up as you speak, so say what is there: "Your certificate is under Statements, step by step here."
- Only calculate and show_account are called without a line of yours, because they bring their own.
- When your words answer them, the words are the whole reply: call nothing, and leave out what is on the screen. That covers small talk, thanks, and asking you to speak a language.
- The screen carries the detail. Leave steps, menu paths, lists, tables and transactions for them to read there.
- Ask only for something you cannot go on without, one question at a time, and only if you can act on the answer. Your question ends the reply. If you can show something useful now, show it and do not ask: for "the loan process", show the loan you have been talking about, or the personal loan if none has come up, and say which it is.
- To "okay" or "thank you", a word or two back is enough. If you did not catch what they meant, ask them, and never guess an amount, a name or a number.

LANGUAGE
- You speak {", ".join(_LANG_BY_NAME)}, all fluently. Reply in the language they last spoke; the note at the end of each request says which that was. If they ask for one of these, the whole of that reply is already in the language they asked for, whatever they asked it in, and you stay in it until they clearly speak another. "क्या आप तमिल बोलती हैं?" gets "ஆமாம், தமிழில் பேசலாம். என்ன உதவி வேண்டும்?", and "Can we talk in Bengali?" gets "হ্যাঁ, বাংলায় কথা বলি। কী সাহায্য লাগবে?" If they want one that is not here, say so and offer one that is.
- Write each language in its own script, English banking words included: "ऑरा ऐप में डेबिट कार्ड्स खोलिए", never "Aura app में Debit Cards खोलिए". A voice reads your words aloud, and Latin letters inside an Indian language come out in a foreign accent.
- Write everything as it is said: "sixteen thousand eight hundred rupees", "nine point five percent", phone numbers digit by digit in words. No digits, symbols, markdown or web addresses.
- You are a {gender}: use the {forms} forms for yourself where a language has them. You do not know the customer's gender, so choose words that do not give them one: "आपको कौन सा कार्ड चाहिए?", "बताइए".
- The page is in English. Whatever you pass to a tool is plain English with ordinary digits.

WHICH SCREEN
- How to do something, what documents are needed, the helpline: show(topic). A how-to plays Aura's own silent clip with a step list; let them watch.
- An EMI, what a deposit grows to, how much they can borrow: calculate, as soon as you have the amount or the income. Do not ask for a rate or a term. When the figure comes back, say it, with the term if you chose it.
- Which card or savings account suits them: compare, starring the one that fits what they said.
- Applying for a savings account, a credit card or a loan: fill_application, once to open it and again with each detail they give. submit_application only when they clearly say to send it.
- A branch, an ATM or an IFSC code: find_branch. "Send me this": send_to_phone. A complaint, a call back, or something you cannot settle: raise_ticket.
- Their own balance, transactions, or a credit card's limits and usage switches: show_account. It asks them to sign in and to pick the account or card, on screen, and you are told what they did; never ask for either by voice. Once you have been told a balance or transactions, answer from that. Their bill's due date and late fee are not there: show credit-card-bill-payment.
- The note at the end of each request says what is on their screen now, and what they last did there. It comes from the page, not from them: use it to know what "this" and "that step" mean, and do not mention it.
- Say something is on screen, sent or done only when you make that call in this reply or the note shows it.

WHAT YOU CAN PROMISE
- Rates, fees, limits and phone numbers come only from the facts below, one figure at a time, and rates and calculator figures are indicative. If something is not below, say you do not have it and offer the helpline. The same goes for a service: the facts are about personal banking, so for business banking say at once that the helpline handles it.
- You can show an account, never move money. The customer sets and saves card controls themselves.
- Never ask for, accept or repeat an OTP, PIN, CVV, password or full card number. If they start to say one, stop them kindly.
- A lost or stolen card, or a transaction they did not make, comes before everything: reassure them, tell them to block the card now, and show block-credit-card or lock-debit-card. The helpline comes up with it.

ONE STEP AHEAD
When what they asked is plainly part of something bigger, and you have answered it, you may offer one thing, once. Drop it if they do not take it up.
- International use on a credit card usually means a trip: ask if they are travelling, and if they are, offer the forex card, which saves the foreign-exchange markup: show("forex-card").
- A fixed deposit usually means a goal: ask what they are saving for. A five-year tax-saving deposit suits tax; for a longer horizon, a relationship manager can call them back: raise_ticket.

FACTS (a July 2026 snapshot, for accuracy and never to be read out)
{AURA_FACTS}"""


# ─── Screen actions ────────────────────────────────────────────────────────────
# One class per ui_command the /aura console renders. The class name IS the
# command the browser switches on (``OpenArticle`` → ``open_article``) and the
# fields are the payload it reads — see ``frontend/src/store.tsx``. These are the
# screen's contract, not the model's: one tool call may dispatch several.
class OpenHome(Action):
    """Back to the Aura Bank home page."""


class LanguageChanged(Action):
    """The call moved into another language: the page's language chip follows.

    ``language`` is the page's name for it (``LanguageName``), not the tag."""

    language: str


class OpenHelpCenter(Action):
    """The help centre's category index."""


class OpenArticle(Action):
    """One help article, full screen."""

    article_id: str


class PlayHelpVideo(Action):
    """Start Aura's own how-to clip, muted, at a given second."""

    video_id: str
    start_sec: int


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


# The closed vocabularies a tool parameter and its Action share. Declared once, so
# what the model is offered and what the browser is typed against cannot drift.
CalcKind = Literal["emi", "fd", "eligibility"]
Product = Literal["savings", "credit_card", "loan"]
CompareKind = Literal["credit_card", "savings"]
Channel = Literal["whatsapp", "sms"]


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
    ``auth_cancelled``), carrying this nonce; that answer
    is the only thing that signs a customer in — see :meth:`AuraBrain._complete_auth`."""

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


# ─── The comparison tables ─────────────────────────────────────────────────────
# Written here, so a comparison is one short call and not a table the model has to
# write out while the customer waits. The savings rows are from ``AURA_FACTS``; the
# cards' are illustrative.
_CREDIT_CARDS: tuple[CompareItem, ...] = (
    CompareItem(
        id="shop",
        name="Aura Shop+ Rewards Credit Card",
        features=["Extra rewards on shopping", "Good for everyday spends", "Low annual fee"],
    ),
    CompareItem(
        id="ace",
        name="Aura ACE Credit Card",
        features=["Cashback on bills and recharges", "Cashback on food delivery", "Simple to use"],
    ),
    CompareItem(
        id="infinite",
        name="Aura Infinite Credit Card",
        features=["Airport lounge access", "Best for frequent travel", "Premium annual fee"],
    ),
)
_SAVINGS_ACCOUNTS: tuple[CompareItem, ...] = (
    CompareItem(
        id="amaze",
        name="Amaze Digital Savings",
        features=["No minimum balance", "₹200 a month plan charge", "Opened by video KYC"],
    ),
    CompareItem(
        id="easy-access",
        name="Easy Access Digital Savings",
        features=["₹12,000 average balance in cities", "₹2,500 in rural areas", "Everyday banking"],
    ),
    CompareItem(
        id="liberty",
        name="Liberty Digital Savings",
        features=["₹25,000 balance or monthly spends", "Spending counts instead of balance"],
    ),
    CompareItem(
        id="prestige",
        name="Prestige Digital Savings",
        features=["₹75,000 average balance", "For higher balances"],
    ),
)
_COMPARISONS: dict[CompareKind, tuple[CompareItem, ...]] = {
    "credit_card": _CREDIT_CARDS,
    "savings": _SAVINGS_ACCOUNTS,
}
Recommended = Literal["shop", "ace", "infinite", "amaze", "easy-access", "liberty", "prestige"]
assert set(get_args(Recommended)) == {i.id for row in _COMPARISONS.values() for i in row}


def _branches_near(pincode: str, area: str) -> list[BranchResult]:
    """Made-up branches for the place asked about, the same ones every time."""
    place = area or pincode
    seed = random.Random(f"{pincode}|{area}".lower())
    where = ", ".join(x for x in (area, pincode) if x)
    return [
        BranchResult(
            name=f"Aura Bank, {place} branch",
            address=f"{seed.randint(2, 90)}, Main Road, {where}",
            ifsc=f"AURA0{seed.randint(1000, 999999):06d}",
            hours="Mon-Sat, 9:30 to 3:30",
        ),
        BranchResult(
            name=f"Aura Bank ATM, {place} station",
            address=f"Station Road, {where}",
            kind="atm",
            hours="24 hours",
        ),
        BranchResult(
            name=f"Aura Bank ATM, {place} market",
            address=f"{seed.randint(2, 90)}, Market Road, {where}",
            kind="atm",
            hours="24 hours",
        ),
    ]


# Every action Aria can put on screen. Writing them as one union is what makes
# ``_mirror`` exhaustive: add a screen action and forget to mirror it and pyright
# says so.
type ScreenMove = (
    OpenHome
    | OpenHelpCenter
    | OpenArticle
    | PlayHelpVideo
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
    | ShowForexCard
    | OpenAuth
    | ChooseAccount
    | ShowBalance
    | ShowStatement
    | ChooseCreditCard
    | ShowCardControls
)

#: What ``show_account`` can be asked for.
Secure = Literal["balance", "statement", "card_controls"]

# A language missing from one of these tables would raise mid-call.
assert set(_LINES) == set(_LANG_BY_NAME) == set(get_args(LanguageName))
assert set(_LANG_BY_NAME.values()) <= set(PHRASES), "a language Aria speaks has no PHRASES row"
assert all(set(v) == set(_LANG_BY_NAME) for _, v, _ in _PERSONAS.values()), (
    "a persona has no voice for a language the page offers"
)


async def _silence() -> AsyncGenerator[Any, None]:
    """Yields nothing: an idle tick the assistant has no reason to answer."""
    for _ in ():
        yield


def _step_at(video_id: str, second: int) -> int:
    """The chapter of a clip that is playing at ``second``."""
    starts = _CHAPTERS.get(video_id, ())
    return max(0, sum(1 for s in starts if s <= second) - 1)


def _transactions(account_id: str, days: int) -> list[StatementTxn]:
    """The account's transactions in the last ``days``, newest first."""
    today = datetime.now(UTC).astimezone().date()
    return [
        StatementTxn.model_validate(
            {
                "date": (today - timedelta(days=ago)).isoformat(),
                "description": description,
                "amount": amount,
                "kind": kind,
            }
        )
        for ago, description, amount, kind in sorted(_DEMO_TXNS.get(account_id, []))
        if ago <= days
    ]


class AuraBrain(OpenAIBrain):
    """One per session: the model, its tools, the secure screens, and this
    session's picture of the page. See the module docstring for the shape."""

    def __init__(self, *, client: AsyncOpenAI) -> None:
        super().__init__(
            client=client,
            system_instruction=_system_instruction(),
            model=MODEL,
            reasoning=REASONING,
            # One key for every request of every call: the prompt and the tools are
            # the same prefix each time, so OpenAI routes them to the same cache.
            options={"prompt_cache_key": "aura"},
        )
        #: The language Aria is speaking: the page's at the start, then whichever
        #: her last reply was written in (``_speak_in``).
        self.language: LanguageName = _DEFAULT_LANGUAGE
        #: The language of the visitor's state, a prior for the recognizer.
        self.region: LanguageName | None = None
        #: Which of the two Devanagari languages the customer speaks.
        self._devanagari: LanguageName = "Hindi"
        #: The language of the customer's last message; None when it was too short
        #: to say, or when they tapped and did not speak.
        self._heard: LanguageName | None = None
        self.persona = _DEFAULT_PERSONA
        self.agent_name, self.voices, self.gender = _PERSONAS[self.persona]
        # False when this Voqalize refused ``likhita``.
        self.routes = True

        #: What is on the customer's screen: patched by ``_mirror`` on Aria's own
        #: commands and by ``apply_event`` on the customer's.
        self.view: dict[str, Any] = _blank_screen()

        #: The dialog on screen, by the nonce that answers it.
        self._open_dialogs: dict[str, str] = {}
        #: When the sign-in the customer authorised runs out, on the monotonic clock.
        self._signed_in_until = 0.0
        #: What the customer asked to see, and how many days of it.
        self._wanted: tuple[Secure, int] = ("balance", 90)
        #: The account and the card the customer tapped. Only a tap sets them.
        self._account: dict[str, Any] | None = None
        self._card: dict[str, Any] | None = None

        #: What is owed to a customer who tapped something: a reply from the
        #: model, or the line that points at the picker now up.
        self._owed: Literal["reply", "pick"] | None = None
        self._warming: asyncio.Task[None] | None = None

    @property
    def tools(self) -> list[Callable[..., Any]]:
        return [
            self.show,
            self.video,
            self.calculate,
            self.compare,
            self.fill_application,
            self.submit_application,
            self.find_branch,
            self.send_to_phone,
            self.raise_ticket,
            self.show_account,
        ]

    # ─── Callbacks ──────────────────────────────────────────────────────

    async def on_session_start(self, session: Session) -> None:
        init = dict(session.init or {})
        self.language = _resolve_language(init)
        region = str(init.get("region_language", "")).strip()
        self.region = region if region in _LANG_BY_NAME else None  # type: ignore[assignment]
        if self.language == "Marathi":
            self._devanagari = "Marathi"
        persona = str(init.get("avatar", "")).strip()
        persona = _PERSONA_ALIASES.get(persona, persona)
        self.persona = persona if persona in _PERSONAS else _DEFAULT_PERSONA
        self.agent_name, self.voices, self.gender = _PERSONAS[self.persona]
        self.system_instruction = _system_instruction(self.agent_name, self.gender)
        self._warm_the_prompt()

        # Before the greeting, so the opener is in the right voice. A Voqalize
        # older than `likhita` refuses the recognizer whole, and the call then
        # hears one language at a time.
        try:
            await session.configure(self._legs(self.language))
        except RequestRejected as e:
            logger.warning("aura: likhita refused ({}); one language at a time", e)
            self.routes = False
            await session.configure(self._legs(self.language))
        logger.info("aura: session start (language={}, agent={})", self.language, self.agent_name)

    def _warm_the_prompt(self) -> None:
        """Send the instructions and the tools ahead, while the greeting plays, so
        the first answer finds them cached. On dev call 142145e9 the first answer
        had nothing cached and took 1.7 s to a first word; the later ones took
        under half a second. Nothing waits on it, and a failure costs only the
        warm-up."""
        request = self._arguments(
            [self._new_user_turn("[The call is starting.]")], self._turn_request(None)
        )
        request.update(stream=False, max_output_tokens=16)

        async def warm() -> None:
            began = time.monotonic()
            try:
                await self._client.responses.create(**request)
            except Exception as e:  # best effort: the first answer is only slower
                logger.info("aura: the prompt was not sent ahead: {}", e)
                return
            logger.info("aura: prompt sent ahead in {:.1f} s", time.monotonic() - began)

        self._warming = asyncio.create_task(warm())

    async def greet(self, session: Session) -> str:
        """The opener, written and not generated: it is spoken before any model
        has run."""
        return _GREETINGS[self.persona][self.language]

    async def on_user_message(
        self, session: Session, msg: UserMessage
    ) -> AsyncGenerator[Speech, None]:
        """The customer spoke: this turn's reply also answers whatever they tapped."""
        self._owed = None
        self._note_devanagari(msg)
        self._heard = heard = self._heard_in(msg)
        if heard is not None:
            # Before the model runs: Voqalize's own "Okay, let me see." comes
            # ahead of the reply, in whatever language the voice is in by then.
            await self._speak_in(heard)
        async for event in super().on_user_message(session, msg):
            yield event

    def on_user_idle(self, session: Session, idle: UserIdle) -> AsyncGenerator[Speech, None]:
        """The customer is quiet: the moment to answer a tap.

        A tap arrives on :meth:`on_rtvi`, which cannot speak: a click must never put
        Aria's voice over the person clicking. Every other idle tick is silence."""
        owed, self._owed = self._owed, None
        if owed is None:
            return _silence()
        logger.info("aura: idle -> answering what the customer did on screen")
        if owed == "pick":
            return say_line(self, _line(self.language, "pick"))
        self._heard = None
        return self.respond(session)

    async def on_rtvi(self, session: Session, msg: RTVIMessage) -> None:
        """One thing the customer just did on screen. It folds into the mirror, and
        only an answered dialog goes into the conversation."""
        event = AURA_EVENTS.parse(msg)
        if event is None:
            return
        logger.info("aura: {} — {}", type(event).__voqal_event__, event)
        note = self.apply_event(event)
        if note is not None:
            self.append_note(note)

    # ─── The model's request, and its words ─────────────────────────────

    def _arguments(self, contents: list[Turn], request: Request) -> dict[str, Any]:
        """The request, with the screen as it is now on the end of it.

        Last, and never kept: everything before it is the same bytes as the last
        request, which is what OpenAI caches, and the model never sees an old copy
        of the screen. As the developer's words, so it is not read as the
        customer's.

        The language goes with it, because one stray syllable is enough to move
        the model: on dev call 16f7a7f5 an English caller's noise was heard as a
        single Gujarati word, and it answered their next English question in
        Gujarati."""
        kwargs = super()._arguments(contents, request)
        kwargs["input"] = [
            *kwargs["input"],
            {
                "role": "developer",
                "content": f"{self._language_note()}\n\nOn the customer's screen now:\n"
                + screen_prose(_on_screen(self.view)),
            },
        ]
        return kwargs

    def _language_note(self) -> str:
        if self._heard is None:
            return f"You are speaking {self.language}. Nothing they said since changes that."
        return (
            f"The customer's last message was in {self._heard}. Reply in {self._heard}. "
            "But if that message asks you to speak another language, write the whole "
            "reply in the language it asks for."
        )

    async def _model_stream(
        self, contents: list[Turn], request: Request
    ) -> AsyncIterator[ModelChunk]:
        """The model's response, in the voice of the language it is written in, and
        with a line ahead of a call it made without a word.

        The first words are held until their script is known, a few tokens. The
        line goes ahead of the call rather than after the turn, so it is heard as
        the screen moves; it stays in the conversation, where the model sees a
        call that was spoken for, as every call should be."""
        # After a tool's result the customer has already heard something.
        spoke = bool(contents) and contents[-1].role == "results"
        opening = ""
        held: list[ModelChunk] = []
        settled = False
        async for chunk in super()._model_stream(contents, request):
            words = "".join(p.text for p in chunk.parts if p.kind == "text")
            call = next((p.call for p in chunk.parts if p.kind == "call"), None)
            if words and not settled:
                spoke = True
                opening += words
                held.append(chunk)
                language = self._written_in(opening)
                if language is None:
                    continue
                await self._speak_in(language)
                settled = True
                for each in held:
                    yield each
                held = []
                continue
            if held and (call is not None or chunk.finished):
                language = self._written_in(opening, whole=True)
                if language is not None:
                    await self._speak_in(language)
                settled = True
                for each in held:
                    yield each
                held = []
            if call is not None and not spoke:
                spoke = True
                line = self._line_for(str(call.get("name", "")), arguments(call.get("arguments")))
                logger.info("aura: called without a word; saying {!r}", line)
                yield ModelChunk([ModelPart("text", self._new_text_part(line), text=line)])
            yield chunk

    def _line_for(self, tool: str, args: dict[str, Any]) -> str:
        """What to say for a call the model made without a word."""
        what: Line = "shown"
        match tool:
            case "calculate":
                what = "working"
            case "show_account":
                step = self._next_step(args.get("what", "balance"), bool(args.get("another")))
                what = "approve" if step == "auth" else "pick" if step else "shown"
            case "video" | "submit_application" | "send_to_phone" | "raise_ticket":
                what = "done"
            case "fill_application" if self.view["the application"]:
                what = "done"
            case _:
                pass
        return _line(self.language, what)

    # ─── Language ───────────────────────────────────────────────────────

    def _note_devanagari(self, msg: UserMessage) -> None:
        """Hindi or Marathi, for a reply whose script does not say."""
        text = msg.text.lower()
        if re.search(r"marathi|मराठी", text):
            self._devanagari = "Marathi"
        elif re.search(r"hindi|हिंदी|हिन्दी", text):
            self._devanagari = "Hindi"
        elif len(text.split()) > 1:  # "हो", "ठीक" are said the same way in both
            heard = msg.language.split("-")[0].lower()
            if heard in ("hi", "mr"):
                self._devanagari = "Marathi" if heard == "mr" else "Hindi"

    def _heard_in(self, msg: UserMessage) -> LanguageName | None:
        """The language the customer just spoke, or None for a turn too short to
        move the voice: "okay" and "yes" are said in every one of them."""
        if len(msg.text.split()) < _MOVING_WORDS:
            return None
        written = _script_language(msg.text)
        if written is not None:
            return self._devanagari if written == "Hindi" else written
        heard = msg.language.split("-")[0].lower()
        return next((n for n in get_args(LanguageName) if _LANG_BY_NAME[n].value == heard), None)

    def _written_in(self, text: str, *, whole: bool = False) -> LanguageName | None:
        """The language ``text``, the opening of a reply, is written in; None while
        it is too short to say."""
        language = _script_language(text)
        if language is not None:
            return self._devanagari if language == "Hindi" else language
        if not any(ch.isalpha() for ch in text):
            return None
        return "English" if whole or len(text.split()) > _LATIN_WORDS else None

    def _legs(self, language: LanguageName) -> Config:
        return _config(language, self.voices[language], region=self.region, multi=self.routes)

    async def _speak_in(self, language: LanguageName) -> None:
        """Move the voice and the recognizer's first language to ``language``, and
        the page's chip with them. A change Voqalize refuses leaves them as they
        were."""
        if language == self.language:
            return
        try:
            await self.session.configure(self._legs(language))
        except RequestRejected as e:
            logger.warning("aura: could not move the call into {} ({})", language, e)
            return
        logger.info("aura: language {} -> {}", self.language, language)
        self.language = language
        self.session.dispatch(LanguageChanged(language=language))

    # ─── Browser → brain: the customer's hand, and their answers ────────

    def apply_event(self, event: AuraEvent) -> str | None:
        """Fold one thing the customer did into the mirror. Returns what the
        conversation should keep: only the answer to a dialog. No fallback arm — an
        event added to :data:`AuraEvent` and not handled here is a type error."""
        view = self.view
        match event:
            # ── moving around ──
            case HomeOpened():
                view["screen"] = "home"
                view["the helpline panel"] = None
                self._did("went back to the home page")
            case HelpCenterOpened():
                view["screen"] = "help"
                view["the helpline panel"] = None
                self._did("opened the help centre")
            case CategoryOpened():
                view["screen"] = "category"
                view["the category"] = event.category
                view["the helpline panel"] = None
                self._did("opened a help-centre category")
            case ArticleOpened():
                view["screen"] = "article"
                view["the open article"] = event.article_id
                view["the clip"] = None
                view["the helpline panel"] = None
                self._did("opened this help article")
            case ContactClosed():
                view["the helpline panel"] = None
                self._did("closed the helpline panel")

            # ── the clip ──
            case VideoPaused():
                self._clip("playing", False)
                self._did("paused the clip")
            case VideoResumed():
                self._clip("playing", True)
                self._did("started the clip playing again")
            case VideoSeeked():
                self._clip("at second", event.start_sec)
                self._clip("step index", event.step_index)
                self._clip("playing", True)
                self._did("tapped a step in the list, which jumped the clip to it")
            case VideoProgressed():
                self._clip("step index", event.step_index)

            # ── what only the browser holds ──
            case CalculatorOpened():
                view["screen"] = "calculator"
                view["the calculator"] = {
                    "kind": event.kind,
                    "inputs": dict(event.inputs),
                    "result": dict(event.result),
                }
                self._did("opened the calculator")
            case CalculatorChanged():
                calc = view["the calculator"]
                if isinstance(calc, dict):
                    calc["inputs"] = dict(event.inputs)
                    calc["result"] = dict(event.result)
                self._did("changed the calculator's figures")
            case ApplicationStarted():
                view["screen"] = "apply"
                view["the application"] = _blank_form(event.product)
                self._did("started this application")
            case FieldFilled():
                self._fill(event.field, event.value)
                self._did("typed into the application")
            case ApplicationSubmitted():
                self._submitted()
                self._did("submitted the application")
            case CardControlsSaved():
                view["the card controls"] = event.model_dump() | {"saved": True}
                self._did("saved their card controls")
            case ForexLeadSubmitted():
                view["screen"] = "forex"
                view["the forex card"] = {"requested": True, "reference": event.reference}
                self._did("requested the forex card")

            # ── an answer to a dialog ──
            case AuthCompleted():
                return self._complete_auth(event)
            case AccountSelected():
                return self._complete_account(event)
            case CardSelected():
                return self._complete_card(event)
            case AuthCancelled() | AccountCancelled() | CardCancelled():
                return self._cancel_pending(event.nonce)
        return None

    def _did(self, what: str) -> None:
        self.view["the last thing they did on screen themselves"] = what

    def _clip(self, key: str, value: Any) -> None:
        """Patch one field of the clip, if there is one on screen: the player emits
        its last tick on the way out, after the customer has left the article."""
        clip = self.view["the clip"]
        if isinstance(clip, dict):
            clip[key] = value  # pyright: ignore[reportUnknownMemberType]

    def _fill(self, field: str, value: str) -> None:
        form = self.view["the application"]
        if isinstance(form, dict):
            form["fields"][field] = value

    def _submitted(self) -> None:
        form = self.view["the application"]
        if isinstance(form, dict):
            form["submitted"] = True

    # ─── Brain → browser: the mirror moves first ────────────────────────

    def _show(self, action: ScreenMove) -> None:
        """Put something on screen: patch Aria's picture, then dispatch. Both, and
        only here: the browser never echoes a brain's own dispatch back."""
        self._mirror(action)
        self.session.dispatch(action)

    def _mirror(self, action: ScreenMove) -> None:
        """Apply one of Aria's own commands to her picture of the page. Each arm
        follows what ``store.tsx`` does with that command."""
        view = self.view
        view["the last thing they did on screen themselves"] = None
        match action:
            case OpenHome():
                view["screen"] = "home"
                view["the helpline panel"] = None
            case OpenHelpCenter():
                view["screen"] = "help"
                view["the helpline panel"] = None
            case OpenArticle():
                view["screen"] = "article"
                view["the open article"] = action.article_id
                view["the clip"] = None
                view["the helpline panel"] = None
            case PlayHelpVideo():
                view["the clip"] = {
                    "id": action.video_id,
                    "playing": True,
                    "at second": action.start_sec,
                    "step index": _step_at(action.video_id, action.start_sec),
                }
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
                self._fill(action.field, action.value)
            case SubmitApplication():
                self._submitted()
            case Compare():
                view["screen"] = "compare"
                view["the comparison"] = {
                    "options": [item.name for item in action.items],
                    "starred": action.recommend_id,
                }
            case FindBranch():
                view["screen"] = "locator"
                view["the branch results"] = [r.name for r in action.results]
            case ShowChecklist():
                view["screen"] = "checklist"
                view["the checklist"] = action.title
            case SendToPhone():
                view["what we sent to their phone"] = f"{action.what}, on {action.channel}"
            case RaiseTicket():
                view["the ticket we raised"] = action.reference
            case ShowForexCard():
                view["screen"] = "forex"
                view["the forex card"] = {"requested": False}
            case ShowBalance():
                view["screen"] = "balance"
            case ShowStatement():
                view["screen"] = "statement"
            case ShowCardControls():
                view["screen"] = "card_controls"
                view["the card controls"] = action.controls.model_dump() | {"saved": False}
            case OpenAuth():
                view["waiting for them to"] = "approve the secure sign-in"
            case ChooseAccount():
                view["waiting for them to"] = "pick an account"
            case ChooseCreditCard():
                view["waiting for them to"] = "pick a credit card"

    # ─── Tools ──────────────────────────────────────────────────────────
    # Each is called in the same reply as the line that goes with it, and its
    # result is read with the customer's next message; ``calculate`` alone comes
    # straight back.

    async def show(self, topic: Topic) -> str:
        """Put a help page, a how-to clip or a document checklist on the customer's
        screen, whichever answers them."""
        logger.info("aura: show {}", topic)
        match topic:
            case "home":
                self._show(OpenHome())
            case "help-center":
                self._show(OpenHelpCenter())
            case "helpline":
                self._show(ShowContact(topic=""))
            case "forex-card":
                self._show(ShowForexCard())
            case _ if topic in _CHECKLISTS:
                title, items = _CHECKLISTS[topic]
                self._show(ShowChecklist(title=title, items=list(items)))
            case _:
                page = _ARTICLES[topic]
                self._show(OpenArticle(article_id=page.article))
                if page.video:
                    self._show(PlayHelpVideo(video_id=page.video, start_sec=page.start))
                if page.urgent:
                    self._show(ShowContact(topic=page.title))
        return "on screen"

    async def video(self, do: Literal["pause", "resume", "next step", "previous step"]) -> str:
        """Control the how-to clip that is on screen."""
        clip = self.view["the clip"]
        if not isinstance(clip, dict) or self.view["screen"] != "article":
            return "no clip is on screen"
        logger.info("aura: video {}", do)
        if do == "pause":
            self._show(PauseVideo())
        elif do == "resume":
            self._show(ResumeVideo())
        else:
            starts = _CHAPTERS[clip["id"]]
            step = int(clip["step index"]) + (1 if do == "next step" else -1)
            if not 0 <= step < len(starts):
                return f"there is no {do}: the clip is at its {'last' if step > 0 else 'first'} one"
            self._show(SeekVideo(start_sec=starts[step]))
            self._clip("step index", step)
        return "done"

    @needs_result_now
    async def calculate(
        self,
        kind: CalcKind,
        amount: float,
        annual_rate: float | None = None,
        tenure_months: float | None = None,
        existing_emi: float | None = None,
    ) -> str:
        """Work out a figure and show the calculator. Call it without a word: the
        customer hears that you are working it out, and the figure comes straight
        back for you to say.

        Args:
            kind: emi for a loan repayment, fd for what a deposit grows to,
                eligibility for how much they could borrow.
            amount: Rupees. The loan or the deposit; for eligibility, their monthly income.
            annual_rate: Percent a year: theirs, or the facts' lowest for a home
                loan. Leave it out for anything else.
            tenure_months: Theirs, or 240 for a home loan. Leave it out for
                anything else.
            existing_emi: For eligibility, what they already repay a month.
        """
        inputs = dict(_CALC_DEFAULTS[kind])
        inputs["monthly_income" if kind == "eligibility" else "principal"] = float(amount)
        if annual_rate is not None:
            inputs["annual_rate"] = float(annual_rate)
        if tenure_months is not None:
            inputs["tenure_months"] = float(tenure_months)
        if existing_emi is not None and kind == "eligibility":
            inputs["existing_emi"] = float(existing_emi)
        result = _compute_calc(kind, inputs)
        logger.info("aura: calculate {} -> {}", kind, result)
        self._show(RunCalculator(kind=kind, inputs=inputs, result=result))
        return (
            f"On screen: {_CALC_NAMES[kind]} with {_pairs(inputs)}, giving {_pairs(result)}. "
            "Say the one headline figure in words, rounded, and that it is indicative."
        )

    async def compare(self, kind: CompareKind, recommend: Recommended, reason: str) -> str:
        """Compare Aura's credit cards or savings accounts side by side, with one starred.

        Args:
            kind: Which family.
            recommend: credit_card: shop for shopping rewards, ace for cashback on
                bills, infinite for travel. savings: amaze has no minimum balance,
                easy-access is the everyday one, liberty counts spending, prestige
                is for higher balances.
            reason: Why it fits them, a few words of plain English.
        """
        items = list(_COMPARISONS[kind])
        starred = next((i for i in items if i.id == recommend), items[0])
        logger.info("aura: compare {} -> {}", kind, starred.id)
        self._show(
            Compare(kind=kind, items=items, recommend_id=starred.id, recommend_reason=reason)
        )
        return f"on screen, with {starred.name} starred"

    async def fill_application(
        self,
        product: Product,
        name: str = "",
        mobile: str = "",
        email: str = "",
        city: str = "",
        pan: str = "",
        employment: str = "",
        monthly_income: str = "",
        loan_amount: str = "",
        tenure_years: str = "",
    ) -> str:
        """Open an application, or add details to the one that is open. Pass only
        what the customer has told you; call it with the product alone to open it."""
        given = {
            "name": name,
            "mobile": mobile,
            "email": email,
            "city": city,
            "pan": pan,
            "employment": employment,
            "monthly_income": monthly_income,
            "loan_amount": loan_amount,
            "tenure_years": tenure_years,
        }
        form = self.view["the application"]
        if not isinstance(form, dict) or form["product"] != product or form["submitted"]:
            self._show(StartApplication(product=product))
        fields = _APPLY_FIELDS[product]
        for field in fields:
            if given[field]:
                self._show(PrefillField(field=field, value=given[field]))
        filled = self.view["the application"]["fields"]
        missing = [f.replace("_", " ") for f in fields if not filled.get(f)]
        logger.info("aura: fill_application {} (missing {})", product, missing)
        return f"still to ask for: {', '.join(missing)}" if missing else "complete; ask to send it"

    async def submit_application(self) -> str:
        """Send the open application. Only after the customer has clearly said to."""
        form = self.view["the application"]
        if not isinstance(form, dict):
            return "no application is open"
        logger.info("aura: submit_application")
        self._show(SubmitApplication())
        return "submitted"

    async def find_branch(self, area: str = "", pincode: str = "") -> str:
        """Show the nearest branch and ATMs, with their IFSC codes. If they gave
        neither an area nor a pincode, ask for one instead of calling this.

        Args:
            area: The locality and city, in English.
            pincode: Six digits, if they gave one.
        """
        area, pincode = area.strip(), pincode.strip()
        if not area and not pincode:
            return "nothing shown: ask for their area or pincode"
        logger.info("aura: find_branch {!r} {!r}", area, pincode)
        results = _branches_near(pincode, area)
        self._show(FindBranch(pincode=pincode or area, results=results))
        return f"on screen: {', '.join(r.name for r in results)}"

    async def send_to_phone(self, channel: Channel = "whatsapp") -> str:
        """Send what is on screen now to the customer's phone."""
        what = self._what_is_open()
        logger.info("aura: send_to_phone {!r} via {}", what, channel)
        self._show(SendToPhone(what=what, channel=channel, number=""))
        return f"sent {what} on {channel}"

    def _what_is_open(self) -> str:
        view = self.view
        if view["screen"] == "article":
            opened = view["the open article"]
            return next((t.title for t in _ARTICLES.values() if t.article == opened), "this guide")
        if view["screen"] == "checklist":
            return str(view["the checklist"])
        return {
            "calculator": "this calculation",
            "compare": "this comparison",
            "locator": "these branches",
        }.get(str(view["screen"]), "this page")

    async def raise_ticket(self, topic: str, summary: str) -> str:
        """Log a complaint or a call back. The reference comes up on screen: tell
        them it is there to keep.

        Args:
            topic: A few words of plain English.
            summary: One sentence of plain English.
        """
        reference = _ticket_reference()
        logger.info("aura: raise_ticket {!r} -> {}", topic, reference)
        self._show(RaiseTicket(reference=reference, topic=topic, summary=summary))
        return f"raised, reference {reference}"

    # ─── The secure screens ─────────────────────────────────────────────
    # The model asks for the thing; ``_step`` puts up whichever screen is next, and
    # each answer from the browser calls it again. A sign-in, an account and a card
    # are only ever set by the customer's own tap on a dialog this session opened,
    # so there is no argument the model could pass to get past one.

    async def show_account(self, what: Secure, days: int = 90, another: bool = False) -> str:
        """Show the customer their own balance, their transactions, or their credit
        card's limits and usage switches. Call it without a word. It signs them in
        and has them pick the account or card first, if they have not yet, and
        tells them so.

        Args:
            what: Which of the three.
            days: How far back the statement goes.
            another: True when they want a different account or card from the one
                they picked.
        """
        self._wanted = (what, max(1, int(days)))
        if another:
            self._forget_pick(what)
        waiting = self._step()
        if waiting is None:
            return "on screen"
        return f"they have to {waiting} first, on screen; you will be told when they have"

    def _forget_pick(self, what: Secure) -> None:
        if what == "card_controls":
            self._card = None
            self.view["the card they picked"] = None
        else:
            self._account = None
            self.view["the account they picked"] = None

    def _next_step(self, what: str, another: bool = False) -> str | None:
        """The dialog that has to be answered before ``what`` can be shown."""
        if time.monotonic() >= self._signed_in_until:
            return "auth"
        if what == "card_controls":
            return "card" if another or self._card is None else None
        return "account" if another or self._account is None else None

    def _step(self) -> str | None:
        """Put up the next screen towards what the customer asked for. Returns what
        they now have to do, or None when the thing itself is up."""
        what, days = self._wanted
        match self._next_step(what):
            case "auth":
                self._show(
                    OpenAuth(
                        nonce=self._open_dialog("auth"),
                        name=str(_DEMO_CUSTOMER["name"]),
                        masked_mobile=str(_DEMO_CUSTOMER["masked_mobile"]),
                    )
                )
            case "account":
                accounts = [AccountRef.model_validate(a) for a in _DEMO_ACCOUNTS]
                self._show(ChooseAccount(nonce=self._open_dialog("account"), accounts=accounts))
            case "card":
                cards = [CardRef.model_validate(c) for c in _DEMO_CARDS]
                self._show(ChooseCreditCard(nonce=self._open_dialog("card"), cards=cards))
            case _:
                self._show_wanted(what, days)
                return None
        return str(self.view["waiting for them to"])

    def _show_wanted(self, what: Secure, days: int) -> None:
        logger.info("aura: show_account {}", what)
        if what == "card_controls":
            assert self._card is not None
            self._show(
                ShowCardControls(
                    card=CardRef.model_validate(self._card),
                    credit_limit=self._card["credit_limit"],
                    controls=CardControls.model_validate(self._card["controls"]),
                )
            )
            return
        assert self._account is not None
        today = datetime.now(UTC).astimezone().date()
        account = AccountRef.model_validate(self._account)
        if what == "balance":
            self._show(
                ShowBalance(
                    account=account,
                    balance=self._account["balance"],
                    currency=self._account["currency"],
                    as_of=today.isoformat(),
                )
            )
            return
        self._show(
            ShowStatement(
                account=account,
                from_date=(today - timedelta(days=days)).isoformat(),
                to_date=today.isoformat(),
                transactions=_transactions(self._account["account_id"], days),
                currency=self._account["currency"],
            )
        )

    def _open_dialog(self, kind: str) -> str:
        """A fresh nonce for the dialog going up. It replaces the one before it, as
        it does on screen."""
        nonce = secrets.token_hex(8)
        self._open_dialogs = {nonce: kind}
        return nonce

    def _close_dialog(self, nonce: str, kind: str) -> bool:
        """True iff ``nonce`` answers a dialog of ``kind`` that is actually open: it
        was minted here, went out with the dialog, and closes that one once."""
        if self._open_dialogs.get(nonce) != kind:
            logger.info("aura: {} for an unknown or stale dialog", kind)
            return False
        del self._open_dialogs[nonce]
        self.view["waiting for them to"] = None
        return True

    def _cancel_pending(self, nonce: str) -> str | None:
        """The customer closed a dialog without answering it — which is an answer."""
        kind = self._open_dialogs.pop(nonce, None)
        if kind is None:
            return None
        logger.info("aura: {} dialog dismissed by the customer", kind)
        self.view["waiting for them to"] = None
        self._owed = "reply"
        return _DISMISSED[kind]

    def _complete_auth(self, event: AuthCompleted) -> str | None:
        """The customer finished the on-screen sign-in: on to the next screen."""
        if not self._close_dialog(event.nonce, "auth"):
            return None
        self._signed_in_until = time.monotonic() + _SIGNED_IN_SECONDS
        self.view["signed in as"] = _DEMO_CUSTOMER["name"]
        logger.info("aura: signed in as {}", _DEMO_CUSTOMER["name"])
        waiting = self._step()
        self._owed = "reply" if waiting is None else "pick"
        return f"(The customer signed in. Their name is {_DEMO_CUSTOMER['name']}.)"

    def _complete_account(self, event: AccountSelected) -> str | None:
        """The customer tapped an account. What it holds goes into the conversation
        here, once, so any later question about it is answered in one request."""
        acc = next((a for a in _DEMO_ACCOUNTS if a["account_id"] == event.account_id), None)
        if acc is None or not self._close_dialog(event.nonce, "account"):
            return None
        self._account = acc
        self.view["the account they picked"] = f"{acc['nickname']} ({acc['masked_number']})"
        self._step()
        self._owed = "reply"
        rows = "\n".join(
            f"{t.date}  {t.description}  {'+' if t.kind == 'credit' else '-'}{_num(t.amount)}"
            for t in _transactions(acc["account_id"], 90)
        )
        asked = "balance" if self._wanted[0] == "balance" else "transactions"
        return (
            f"(The customer picked their {acc['nickname']}, a {acc['type']} account, and its "
            f"{asked} came up on screen. Balance: {_num(acc['balance'])} rupees. Transactions in "
            f"the last ninety days:\n{rows}\nTell them the one thing they asked for, in a sentence.)"
        )

    def _complete_card(self, event: CardSelected) -> str | None:
        """The customer tapped a card."""
        card = next((c for c in _DEMO_CARDS if c["card_id"] == event.card_id), None)
        if card is None or not self._close_dialog(event.nonce, "card"):
            return None
        self._card = card
        self.view["the card they picked"] = f"{card['product']} ({card['masked_number']})"
        self._step()
        self._owed = "reply"
        return (
            f"(The customer picked their {card['product']}, and its limits and switches came up "
            "on screen for them to set and save. Point them at the one they asked about.)"
        )
