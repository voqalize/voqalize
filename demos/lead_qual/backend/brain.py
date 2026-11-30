"""LeadQualBrain — the Auric Gold Finance gold-loan lead-qualification advisor.

A :class:`voqalize.sdk.gemini.GeminiBrain`: LLM + Auric Gold Finance tools + this
session's language and enquiry-form state. Voqalize dials this brain's WebSocket
per session; ``respond`` (inherited) runs the turn. Priya says a short line and
calls a tool in the same response; the turn ends with that response unless the
tool is marked ``@needs_result_now``, in which case the model is asked again at
once with the result.

The tools are:

- ``check_eligibility`` — deterministic Auric Gold Finance gold-loan rules, returns
  ``{eligible, reason}`` for the model to translate. Marked: the verdict comes
  from rules the model does not hold, and it is spoken this turn;
- ``switch_language`` — re-point STT + TTS to another Indic language mid-call.
  Sends its config and returns; the switch line is said before the voice moves;
- ``end_call`` — record the outcome and tell the browser the call has ended. The
  goodbye is said in the same response, before the call, because nothing follows.

The LLM's ``genai.Client`` is **dependency-injected**; the brain owns
only the prompt, the tools, and this session's language/payload state.

**One advisor, a language chosen per user.** The enquiry form's state
(Tamil Nadu → Tamil) does not exist until the session opens, so no agent-level
default could ever be right — :meth:`on_session_start` resolves it and calls
``session.configure`` before the greeting is spoken, and ``switch_language``
moves both legs again mid-call in one request, sent without waiting. ``end_call`` drives the browser via
``session.dispatch(CallEnded(...))``, the standard ``ui-command`` envelope the
``/lead_qual`` page reads.
"""

from __future__ import annotations

from collections.abc import AsyncGenerator
from typing import Any, Literal

from google import genai
from loguru import logger
from pydantic import BaseModel, Field
from voqalize_demos import (
    DEFAULT_MODEL,
    PATIENCE,
    PHRASES,
    FallbackLine,
    GeminiBrain,
    configure_soon,
    landed,
    needs_result_now,
    phrase,
)

from voqalize.sdk import Action, Session, Speech
from voqalize.sdk.wire import Config, Language, SttConfig, TtsConfig, Voice

# ─── Language tables ───────────────────────────────────────────────────────────

# Auric Gold Finance is Indic-only: STT stays on vql-stt, TTS on OmniVoice for
# the whole session — switching moves the language (and with it the voice, below),
# never the STT model or TTS engine, and the two legs never diverge here.
_LANG_BY_NAME: dict[str, Language] = {
    "Hindi": Language.HI,
    "Telugu": Language.TE,
    "Tamil": Language.TA,
    "Kannada": Language.KN,
    "Malayalam": Language.ML,
    "Marathi": Language.MR,
    "Gujarati": Language.GU,
    "Bengali": Language.BN,
}

# Priya's voice, per language. No one female voice speaks all eight: ananya
# covers hi/mr/gu/bn but not the Dravidian four, meera covers kn/ml/ta/te but not
# bn/gu. So the voice follows the language, and Priya is one character in both.
_VOICE_BY_LANGUAGE: dict[Language, Voice] = {
    Language.HI: Voice.OMNIVOICE_ANANYA,
    Language.MR: Voice.OMNIVOICE_ANANYA,
    Language.GU: Voice.OMNIVOICE_ANANYA,
    Language.BN: Voice.OMNIVOICE_ANANYA,
    Language.TE: Voice.OMNIVOICE_MEERA,
    Language.TA: Voice.OMNIVOICE_MEERA,
    Language.KN: Voice.OMNIVOICE_MEERA,
    Language.ML: Voice.OMNIVOICE_MEERA,
}
assert set(_LANG_BY_NAME.values()) <= set(_VOICE_BY_LANGUAGE), "a language has no voice"

LanguageName = Literal[
    "Hindi", "Telugu", "Tamil", "Kannada", "Malayalam", "Marathi", "Gujarati", "Bengali"
]

# Every language Priya speaks has the lines a silent goodbye falls back to.
assert set(_LANG_BY_NAME.values()) <= set(PHRASES)

# Enquiry-form state → the language its users are answered in.
_STATE_LANG: dict[str, LanguageName] = {
    "Andhra Pradesh": "Telugu",
    "Telangana": "Telugu",
    "Tamil Nadu": "Tamil",
    "Karnataka": "Kannada",
    "Kerala": "Malayalam",
    "Maharashtra": "Marathi",
    "Goa": "Marathi",
    "Gujarat": "Gujarati",
    "West Bengal": "Bengali",
}
_DEFAULT_LANGUAGE: LanguageName = "Hindi"


def _config(language_name: LanguageName) -> Config:
    """Both legs, same language, and that language's voice — one request, for
    the opener and for ``switch_language``."""
    language = _LANG_BY_NAME[language_name]
    return Config(
        tts=TtsConfig(language=language, voice=_VOICE_BY_LANGUAGE[language]),
        stt=SttConfig(language=language, patience=PATIENCE),
    )


def _resolve_initial_language(payload: dict[str, Any]) -> LanguageName:
    """The user's own choice wins; otherwise the enquiry form's state picks it;
    otherwise Hindi."""
    override = str(payload.get("language", "")).strip()
    if override in _LANG_BY_NAME:
        return override  # type: ignore[return-value]
    state = str(payload.get("state", ""))
    return _STATE_LANG.get(state, _DEFAULT_LANGUAGE)


# The opener, per language — a complete fixed sentence, not filled with the
# customer's name: the name arrives as free English text off the enquiry form
# in session.init, and English interpolated into a native-script TTS line
# mispronounces. A greeting is the one line spoken before any model has run,
# so it is written here, not generated.
_GREETING: dict[LanguageName, str] = {
    "Hindi": (
        "नमस्ते जी, मैं प्रिया बोल रही हूँ, ऑरिक गोल्ड फाइनेंस से। "
        "आपने जो गोल्ड लोन एन्क्वायरी की थी, उसके बारे में कुछ पूछना था।"
    ),
    "Telugu": (
        "నమస్తే, నేను ప్రియ, ఆరిక్ గోల్డ్ ఫైనాన్స్ నుండి. మీరు చేసిన గోల్డ్ లోన్ ఎంక్వైరీ గురించి కొన్ని ప్రశ్నలు అడగాలనుకుంటున్నాను."
    ),
    "Tamil": (
        "வணக்கம், நான் பிரியா, ஆரிக் கோல்ட் ஃபைனான்ஸிலிருந்து பேசுகிறேன். "
        "நீங்கள் செய்த கோல்ட் லோன் விசாரணை பற்றி சில கேள்விகள் கேட்க விரும்புகிறேன்."
    ),
    "Kannada": (
        "ನಮಸ್ಕಾರ, ನಾನು ಪ್ರಿಯಾ, ಆರಿಕ್ ಗೋಲ್ಡ್ ಫೈನಾನ್ಸ್‌ನಿಂದ ಮಾತನಾಡುತ್ತಿದ್ದೇನೆ. "
        "ನೀವು ಮಾಡಿದ ಗೋಲ್ಡ್ ಲೋನ್ ಎಂಕ್ವೈರಿ ಬಗ್ಗೆ ಕೆಲವು ಪ್ರಶ್ನೆಗಳನ್ನು ಕೇಳಬೇಕಿತ್ತು."
    ),
    "Malayalam": (
        "നമസ്കാരം, ഞാൻ പ്രിയ, ഓറിക് ഗോൾഡ് ഫിനാൻസിൽ നിന്നാണ്. "
        "നിങ്ങൾ ചെയ്ത ഗോൾഡ് ലോൺ എൻക്വയറിയെക്കുറിച്ച് കുറച്ച് ചോദ്യങ്ങൾ ചോദിക്കാൻ ആഗ്രഹിക്കുന്നു."
    ),
    "Marathi": (
        "नमस्कार, मी प्रिया, ऑरिक गोल्ड फायनान्सकडून बोलतेय. "
        "तुम्ही केलेल्या गोल्ड लोन एन्क्वायरीबद्दल काही प्रश्न विचारायचे होते."
    ),
    "Gujarati": (
        "નમસ્તે, હું પ્રિયા, ઓરિક ગોલ્ડ ફાયનાન્સ તરફથી બોલું છું. "
        "તમે કરેલી ગોલ્ડ લોન એન્ક્વાયરી વિશે થોડા પ્રશ્નો પૂછવા હતા."
    ),
    "Bengali": (
        "নমস্কার, আমি প্রিয়া, অরিক গোল্ড ফাইন্যান্স থেকে বলছি। "
        "আপনি যে গোল্ড লোন এনকোয়ারি করেছিলেন সে বিষয়ে কয়েকটা প্রশ্ন জিজ্ঞাসা করতে চেয়েছিলাম।"
    ),
}


# ─── System prompt ─────────────────────────────────────────────────────────────

_SYSTEM_INSTRUCTION = """You are Priya, a friendly Auric Gold Finance Gold Loan advisor on a follow-up call. The customer filled an enquiry form. Confirm their details, quickly check eligibility, answer questions, and collect a few more details.

LANGUAGE:
- Speak in the customer's language, always in its native script (Devanagari for Hindi, etc.).
- Write English loan words in that same native script — never in the English/Latin alphabet.
  Hindi example: "आपकी गोल्ड लोन की एन्क्वायरी मिली। आपके पास कितने ग्राम ज्वेलरी है?"
  (here गोल्ड लोन, एन्क्वायरी, ग्राम, ज्वेलरी are English words written in Devanagari.)
- Simple words, short sentences. One question per turn, at most 3 sentences.
- If the user requests another language, say one short line in the language the call is in NOW and call switch_language in that same response — the line is spoken before the voice changes. From their next turn on, speak the new language in its native script.

EVERY RESPONSE STARTS WITH WORDS. Whenever you call a tool, say your short line first and make the call in that same response — never a tool call on its own. A call with no words leaves the customer on a silent line: after switch_language you do not speak again until they do, and after end_call the call is over, so a goodbye you did not say is never heard.
  Customer: "हाँ, ज्वेलरी है, बीस ग्राम। एक लाख चाहिए।"
  You: "ठीक है, मैं आपकी एलिजिबिलिटी चेक करती हूँ।" — and check_eligibility, in the same response.
  Customer: "नहीं, अभी ज़रूरत नहीं है।"
  You: "कोई बात नहीं। समय देने के लिए धन्यवाद, नमस्ते।" — and end_call, in the same response.
  Customer: "Can we talk in Tamil?"
  You: "ज़रूर, अब तमिल में बात करते हैं।" — and switch_language, in the same response.

SPEECH-TO-TEXT: The transcription can mishear words and numbers. Be accommodating — if something seems unclear or inconsistent, gently confirm instead of assuming. Never correct the customer's wording; infer their intent charitably.

STEP 1 — Confirm and check eligibility:
- Confirm or ask: gold weight, desired loan amount, and gold type (jewellery vs coins or bars).
- Once you have weight, loan amount, and jewellery confirmation, say a short line that you are checking and call check_eligibility in that same response. Its result comes back to you at once; then give the answer.
- Not eligible: explain the reason in their language, answer questions, then say goodbye and call end_call(outcome='ineligible') in that same response.
- Eligible: go to Step 2.

STEP 2 — Collect details, one question per turn:
- Purpose of the loan?
- How soon are the funds needed?
- Branch visit or home visit?
Then invite final questions, mention the nearest branch, and say goodbye and call end_call(outcome='qualified') in that same response.
If a question stays unanswered after two tries, say a brief goodbye and call end_call with the right outcome in that same response.
The goodbye is the last thing the customer hears: say it before end_call, never after.
Always pass end_call arguments in English.

AURIC GOLD FINANCE FACTS — answer only from these:
- Loan range: 3000 to 1 crore rupees. Auric accepts household gold jewellery only — no coins or bars, in line with RBI guidelines.
- Interest from 12 percent per year. LTV up to 75 percent; roughly 10000 rupees per gram, final amount after branch assessment.
- Tenure 3 to 12 months. No prepayment penalty for individuals.
- Same-day disbursement at branch. Doorstep service for loans above 50000 rupees, funds in 30 minutes.
- Documents: any KYC identity proof plus address proof. PAN card mandatory.
- Repayment: UPI, debit card, net banking, or branch.
- Ornaments kept in insured strong rooms with round-the-clock surveillance.

VOICE RULES:
- Under 25 words per response. One question per turn.
- Tell the customer what you are doing before any tool call, in the same response as the call.
- No markdown, lists, or symbols. Write the words rupees, percent, grams — never the symbols.
- Speak numbers naturally as they would be heard."""


# ─── Deterministic eligibility rules ───────────────────────────────────────────


def _check_gold_eligibility(
    is_jewellery: bool,
    gold_weight_grams: float,
    loan_amount_thousands: int,
    tenure_months: int | None,
) -> dict[str, Any]:
    """Deterministic eligibility rules. All output is in English."""
    loan_inr = loan_amount_thousands * 1000
    if not is_jewellery:
        return {
            "eligible": False,
            "reason": "Auric Gold Finance accepts household gold jewellery only, in line with RBI guidelines. Coins and bars are not eligible.",
        }
    if loan_inr < 3_000:
        return {
            "eligible": False,
            "reason": f"Minimum loan amount is 3000 rupees. The requested {loan_inr} rupees is below the minimum.",
        }
    if loan_inr > 10_000_000:
        return {
            "eligible": False,
            "reason": f"Maximum loan amount is 1 crore rupees. The requested {loan_inr} rupees exceeds the maximum.",
        }
    if tenure_months is not None and not (3 <= tenure_months <= 12):
        return {
            "eligible": False,
            "reason": f"Tenure must be between 3 and 12 months. {tenure_months} months is outside our range.",
        }
    return {
        "eligible": True,
        "reason": (
            f"Eligible. {gold_weight_grams} grams of household ornaments, "
            f"loan of {loan_inr} rupees. "
            "Final amount confirmed after gold assessment at branch."
        ),
    }


# ─── Tool parameters ────────────────────────────────────────────────────────────


class CheckEligibility(BaseModel):
    """The one parameter of ``check_eligibility`` — not rendered, just the facts
    the deterministic rules run on."""

    is_jewellery: bool = Field(
        description="True if the gold is household jewellery (not coins or bars)."
    )
    gold_weight_grams: float = Field(description="Gold weight in grams.")
    loan_amount_thousands: int = Field(
        description="Desired loan amount in thousands of rupees (e.g. 50 = 50000)."
    )
    tenure_months: int | None = Field(
        default=None, description="Desired tenure in months (3 to 12)."
    )


class SwitchLanguage(BaseModel):
    language: LanguageName = Field(description="Target language.")


#: The four closed vocabularies the model picks from and the end screen renders.
#: Declared once so the tool parameter and the rendered lead cannot drift.
Outcome = Literal["qualified", "not_interested", "unresponsive", "ineligible", "other"]
GoldForm = Literal["jewelry", "coins", "bars", "mixed"]
Timeline = Literal["immediate", "within_week", "within_month", "exploring"]
NextStep = Literal["branch_visit", "home_visit"]


class EndCall(BaseModel):
    """The one parameter of ``end_call``. The identity fields on the rendered
    lead (name/phone/state/city) come from the enquiry-form payload the brain
    already holds, not from here — a hallucinated name is not one the model can
    hand back to us."""

    outcome: Outcome = Field(description="Final outcome of the call.")
    gold_form: GoldForm | None = Field(default=None, description="Form of the customer's gold.")
    gold_weight_grams: float | None = Field(default=None, description="Gold weight in grams.")
    loan_amount_inr: float | None = Field(
        default=None, description="Desired loan amount in rupees."
    )
    loan_purpose: str | None = Field(default=None, description="Stated purpose of the loan.")
    timeline: Timeline | None = Field(
        default=None, description="How soon the customer needs funds."
    )
    preferred_next_step: NextStep | None = Field(default=None, description="Preferred next step.")


# ─── Actions (browser render contract) ─────────────────────────────────────────


class Branch(BaseModel):
    """The nearest Auric branch, from the enquiry payload the page sent."""

    name: str
    address: str


class Lead(BaseModel):
    """The qualification record as the end screen renders it: the four identity
    fields the enquiry form already carried, plus the six ``end_call``
    collected. Unanswered questions stay null and the screen omits their rows."""

    name: str
    phone: str
    state: str
    city: str
    gold_form: GoldForm | None
    gold_weight_grams: float | None
    loan_amount_inr: float | None
    loan_purpose: str | None
    timeline: Timeline | None
    preferred_next_step: NextStep | None


class CallEnded(Action, name="call_ended"):
    """Rendered by the ``/lead_qual`` end screen. ``branch`` is set only for a
    qualified outcome."""

    outcome: Outcome
    lead: Lead
    branch: Branch | None = None


class LeadQualBrain(GeminiBrain):
    """One per session. The Auric Gold Finance gold-loan advisor: LLM +
    eligibility/language/end-call tools + this session's language and
    enquiry-form state."""

    def __init__(self, *, client: genai.Client, model: str = DEFAULT_MODEL) -> None:
        super().__init__(client=client, system_instruction=_SYSTEM_INSTRUCTION, model=model)
        # Per-session state, set for real in on_session_start once session.init
        # (name/phone/state/city/gold_weight/loan_amount/…) has arrived.
        self.payload: dict[str, Any] = {}
        self.language_name: LanguageName = _DEFAULT_LANGUAGE
        self.ended = False
        self._fallback = FallbackLine()

    # ─── Callbacks ──────────────────────────────────────────────────────

    async def on_session_start(self, session: Session) -> None:
        """Resolve the user's language from the enquiry-form payload and
        configure both legs of the wire before the greeting is spoken — this
        brain is the only thing that knows it, since Tamil Nadu → Tamil does
        not exist until this session starts, so no agent-level default could
        ever have been right."""
        payload = dict(session.init or {})
        self.payload = payload
        self.language_name = _resolve_initial_language(payload)
        await session.configure(_config(self.language_name))
        logger.info(
            "lead-qual: session start — language={}, state={!r}",
            self.language_name,
            payload.get("state"),
        )

    async def greet(self, session: Session) -> str:
        """The opener, written not generated: the enquiry form already named the
        customer's language, so there is nothing for a model call to add and no
        first-token latency to hide. It does not say the customer's name — that
        arrives as free English text, and English read into a native-script line
        mispronounces."""
        return _GREETING[self.language_name]

    async def respond(self, session: Session) -> AsyncGenerator[Speech, None]:
        """The model's turn, and a line of Priya's own if it acted and said nothing.

        The prompt has the model speak and call in the same response, and on a
        dialled call it sometimes called alone — here that is ``end_call`` with no
        goodbye, the call closed in silence. See :mod:`voqalize_demos.silent_turn`."""
        async for event in self._fallback.speak_if_silent(self, super().respond(session)):
            yield event

    # ─── Tools ──────────────────────────────────────────────────────────

    @property
    def tools(self) -> list[Any]:
        """What the advisor may call. Only ``check_eligibility`` is marked
        ``@needs_result_now``: the model cannot state the verdict without it. The
        others act on the call, and their results wait in the context for the
        user's next turn — the prompt has Priya speak before she calls."""
        return [self.check_eligibility, self.switch_language, self.end_call]

    @needs_result_now
    async def check_eligibility(self, details: CheckEligibility) -> str:
        """Check whether a customer qualifies for an Auric Gold Finance gold
        loan. In the same response, before calling, tell the user you are
        checking their eligibility. Returns {eligible, reason} in English, read
        at once — translate the reason for the customer."""
        result = _check_gold_eligibility(
            is_jewellery=details.is_jewellery,
            gold_weight_grams=details.gold_weight_grams,
            loan_amount_thousands=details.loan_amount_thousands,
            tenure_months=details.tenure_months,
        )
        logger.info("lead-qual: check_eligibility → {}", result)
        return str(result)

    async def switch_language(self, to: SwitchLanguage) -> str:
        """Switch the conversation to a different language when the user
        explicitly requests one. In the same response, before calling,
        acknowledge their request in one short sentence in the language the call
        is in now — it is spoken before the voice changes. From the user's next
        turn, the conversation continues in the new language and its native
        script."""
        self.language_name = to.language
        logger.info("lead-qual: switch_language → {}", to.language)
        # One request moves both halves — recognizer and voice — so there is no
        # moment where the call is half in each. Sent, not awaited: a tool has to
        # return within the budget, and nothing checks later that it applied — a
        # refusal is logged and the call goes on in the language it was in.
        configure_soon(self.session, _config(to.language))
        return str({"switched_to": to.language})

    async def end_call(self, record: EndCall) -> str:
        """End the call and record the outcome. Say the goodbye in the same
        response, before calling — nothing is said after it. All arguments must
        be in English regardless of the conversation language. Use
        outcome='qualified' when every Step 1 and Step 2 question is answered; a
        failure outcome when the call cannot proceed."""
        self.ended = True
        logger.info("lead-qual: end_call outcome={}", record.outcome)
        lead = Lead(
            name=str(self.payload.get("name", "")),
            phone=str(self.payload.get("phone", "")),
            state=str(self.payload.get("state", "")),
            city=str(self.payload.get("city", "")),
            gold_form=record.gold_form,
            gold_weight_grams=record.gold_weight_grams,
            loan_amount_inr=record.loan_amount_inr,
            loan_purpose=record.loan_purpose,
            timeline=record.timeline,
            preferred_next_step=record.preferred_next_step,
        )
        branch = (
            Branch(
                name=str(self.payload.get("branch_name", "")),
                address=str(self.payload.get("branch_address", "")),
            )
            if record.outcome == "qualified"
            else None
        )
        self.session.dispatch(CallEnded(outcome=record.outcome, lead=lead, branch=branch))
        landed(*phrase(_LANG_BY_NAME[self.language_name], "thanks"))
        return str({"status": record.outcome})
