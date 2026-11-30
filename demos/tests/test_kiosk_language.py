"""The kiosk's language switching, and the spoken answers that move it on.

Two halves, because two different things can go wrong.

* **The mechanics — always run, no model.** A scripted model makes the calls,
  and these assert what the brain does with them: both legs move together in
  every direction and back again, a spoken answer puts the next question up by
  itself instead of leaving Ananya to wait, and a settled answer never paints a
  confirm screen. These are the parts a live Kannada session got wrong: the
  customer answered, Ananya acknowledged, and nothing moved until they spoke again.

* **The judgement — opt-in, real model.** Whether Ananya *notices* a language
  change is a property of the prompt and the model, and only a model can test
  it. Each scenario hands the real brain a turn exactly as the recognizer writes
  it — English spoken to the Kannada recognizer arrives as English words spelled
  in Kannada script — and asserts on what she does. Skipped without
  ``GEMINI_API_KEY``; run it after any change to ``prompts.py``::

      GEMINI_API_KEY=... uv run pytest tests/test_kiosk_language.py -q
"""

from __future__ import annotations

import os
import re
from typing import Any, get_args

import pytest
from voqalize_demos import PATIENCE
from voqalize_demos.testing import ScriptedGemini, call, reply, reply_and_call

from ._harness import DemoRig, _configs, _last, demo
from .test_kiosk_e2e import (
    _BY_HAND,
    MEERA,
    SYSTEM_INSTRUCTION,
    VOICE,
    VOICE_FOR,
    _by_hand,
    _legs,
    _one_more_turn,
    _spoken,
    _tool_results,
)

_CODE = {"English": "en", "Kannada": "kn", "Hindi": "hi", "Tamil": "ta"}


def _asked(rig: DemoRig) -> list[str]:
    """The questions put on the glass, in order, by field."""
    return [
        str((c.get("payload") or {}).get("field"))
        for c in rig.driver.ui_commands
        if c.get("command") == "ask_profile"
    ]


def _states(rig: DemoRig) -> list[str]:
    """Every read-back state the glass was sent, in order."""
    return [
        str((c.get("payload") or {}).get("state"))
        for c in rig.driver.ui_commands
        if c.get("command") == "confirm_value"
    ]


# ─── The mechanics ────────────────────────────────────────────────────────────


def test_every_language_configures_the_voice_that_speaks_it() -> None:
    """Every row of the language table, through the one function every switch
    builds its request with: ananya for English, Hindi, Bengali, Gujarati,
    Marathi, Odia and Punjabi and for every language answered in Hindi, meera for
    Kannada, Malayalam, Tamil and Telugu, which ananya does not speak."""
    # Loaded by discover(), which the import of test_kiosk_e2e has run.
    from voqalize_demos._loaded.kiosk.brain import LanguageName, _config

    for name in get_args(LanguageName):
        tts = _config(name).tts
        assert tts is not None, name
        assert tts.voice == VOICE_FOR[str(tts.language)], (name, tts.voice, tts.language)


async def test_every_direction_moves_both_legs_and_comes_back() -> None:
    """English → Kannada → English → Hindi → Tamil → English, each by a spoken
    request. Every hop moves the voice's language and the recognizer's together,
    and the screen follows: Hindi copy for Hindi, English copy for the rest."""
    hops = ["Kannada", "English", "Hindi", "Tamil", "English"]
    # One distinct line per hop: the script answers by what was said, and two hops
    # to English would otherwise share one cursor.
    said = [f"Hop {at}: let's speak {name}." for at, name in enumerate(hops)]
    llm = ScriptedGemini(
        {
            line: reply_and_call("Okay.", "switch_language", to={"language": name})
            for line, name in zip(said, hops, strict=True)
        }
    )
    async with demo("kiosk", llm) as rig:
        await rig.driver.start_session()
        assert _legs(rig) == (VOICE, "en", "en")
        for line, name in zip(said, hops, strict=True):
            await rig.driver.user_says(line)
            code = _CODE[name]
            assert _legs(rig) == (VOICE_FOR[code], code, code), (name, _legs(rig))
            assert rig.brain.language == name
            changed = rig.driver.ui_commands[-1]
            assert changed["command"] == "language_changed", changed
            assert changed["payload"] == {
                "language": name,
                "screen_language": "hi" if name == "Hindi" else "en",
            }


async def test_patience_is_the_demos_and_a_switch_keeps_it() -> None:
    """The kiosk listens at the demos' patience from the first word, and every language
    switch re-sends the recognizer's settings — so a switch must carry it too,
    or the kiosk quietly falls back to the deployment's 7 in Kannada."""
    llm = ScriptedGemini()
    async with demo("kiosk", llm) as rig:
        await rig.driver.start_session()
        assert _last(_configs(rig), lambda c: c.stt.patience if c.stt else None) == PATIENCE
        await _by_hand(rig, "language_picked", {"language": "Kannada"})
        assert _last(_configs(rig), lambda c: c.stt.patience if c.stt else None) == PATIENCE


def _patience(rig: DemoRig) -> int | None:
    return _last(_configs(rig), lambda c: c.stt.patience if c.stt else None)


async def test_dictation_waits_longer_and_the_questions_do_not() -> None:
    """Quick for the four questions, patient while a mobile or PAN is read out in
    groups — a partial one is rejected outright, so cutting it at a pause makes
    the customer start again. Start over brings the quick pace back."""
    async with demo("kiosk", ScriptedGemini()) as rig:
        await rig.driver.start_session()
        assert _patience(rig) == PATIENCE
        for step in _BY_HAND:
            await _by_hand(rig, step.event, step.payload)
            if step.event == "consent_given":
                break
        assert rig.brain.view["screen"] == "value"
        assert _patience(rig) == 8, "the mobile number is asked for at the quick pace"
        await _by_hand(rig, "restart_pressed")
        assert _patience(rig) == PATIENCE


async def test_an_answer_before_any_question_moves_on_and_is_not_asked_again() -> None:
    """The greeting asks for a name and the customer answers more: "I'm Ravi, I'm
    salaried". The answer lands on the welcome screen, and the next question comes
    up at once — so the first quiet moment does not put employment up again."""
    llm = ScriptedGemini(
        {
            "I'm Ravi, I'm salaried.": reply_and_call(
                "Nice to meet you, Ravi. Roughly what comes in every month?",
                "capture_value",
                heard={"field": "employment", "value": "salaried"},
            )
        }
    )
    async with demo("kiosk", llm) as rig:
        await rig.driver.start_session()
        await rig.driver.user_says("I'm Ravi, I'm salaried.")
        await rig.driver.user_idle(timeout=0.5)
        await _one_more_turn(rig)

        assert _asked(rig) == ["income_band"], _asked(rig)
        captured = next(r for r in _tool_results(llm) if r.startswith("Recorded"))
        assert "income band question is already up" in captured, captured


async def test_a_confirmed_mobile_stays_on_the_glass_as_confirmed() -> None:
    """A read-back that settles keeps its panel, marked confirmed, so Ananya reading
    the screen sees what the customer sees — not a confirm screen with nothing on
    it."""
    llm = ScriptedGemini(
        {
            "It's 98765 43210.": reply_and_call(
                "Nine eight seven six five, four three two one zero. Is that right?",
                "capture_value",
                heard={"field": "mobile", "value": "9876543210"},
            ),
            # confirm answers in the same turn, so the reply is the second request.
            "Yes, that's right.": [
                call("confirm", check={"field": "mobile", "value": "9876543210", "heard": "yes"}),
                reply("Thank you."),
            ],
        }
    )
    async with demo("kiosk", llm) as rig:
        await rig.driver.start_session()
        await rig.driver.user_says("It's 98765 43210.")
        assert rig.brain.view["the value being confirmed"]["state"] == "confirming"
        await rig.driver.user_says("Yes, that's right.")
        assert rig.brain.view["screen"] == "confirm"
        assert rig.brain.view["the value being confirmed"]["state"] == "confirmed"


async def test_the_picker_and_the_voice_can_hand_the_language_back_and_forth() -> None:
    """The customer picks Kannada on the screen, then asks for English out loud,
    then picks Kannada again. Neither path is special: the last one wins, and the
    legs always match it."""
    llm = ScriptedGemini(
        {
            "I want to speak in English.": reply_and_call(
                "ಸರಿ, ಇಂಗ್ಲಿಷ್.", "switch_language", to={"language": "English"}
            )
        }
    )
    async with demo("kiosk", llm) as rig:
        await rig.driver.start_session()
        await _by_hand(rig, "language_picked", {"language": "Kannada"})
        assert _legs(rig) == (MEERA, "kn", "kn")
        await rig.driver.user_says("I want to speak in English.")
        assert _legs(rig) == (VOICE, "en", "en")
        await _by_hand(rig, "language_picked", {"language": "Kannada"})
        assert _legs(rig) == (MEERA, "kn", "kn")
        assert rig.brain.language == "Kannada"


async def test_a_spoken_answer_in_kannada_puts_the_next_question_up_itself() -> None:
    """The bug from the Kannada session: an answer was recorded, the screen asked
    for a confirmation nobody needed, and Ananya waited. Now the answer settles, the
    next question is on the glass in the same breath, and she asks it in the same
    response that records the answer — so the turn cannot end in silence."""
    llm = ScriptedGemini(
        {
            "ನಮಸ್ಕಾರ": reply_and_call(
                "ನೀವು ಸಂಬಳದ ಕೆಲಸದಲ್ಲಿದ್ದೀರಾ?",
                "ask_profile",
                ask={"field": "employment", "question": "ನೀವು ಏನು ಮಾಡುತ್ತೀರಿ?"},
            ),
            "ನಾನು ಸಂಬಳದ ಕೆಲಸ ಮಾಡ್ತೀನಿ": reply_and_call(
                "ಸರಿ. ತಿಂಗಳಿಗೆ ಎಷ್ಟು ಬರುತ್ತದೆ?",
                "capture_value",
                heard={"field": "employment", "value": "salaried"},
            ),
        }
    )
    async with demo("kiosk", llm) as rig:
        await rig.driver.start_session()
        await _by_hand(rig, "language_picked", {"language": "Kannada"})
        await rig.driver.user_says("ನಮಸ್ಕಾರ")
        await rig.driver.user_says("ನಾನು ಸಂಬಳದ ಕೆಲಸ ಮಾಡ್ತೀನಿ")
        await _one_more_turn(rig)

        assert _asked(rig) == ["employment", "income_band"], _asked(rig)
        assert "confirming" not in _states(rig), "a chip answer was read back for a yes"
        assert rig.brain.view["screen"] == "question"
        assert rig.brain.view["the value being confirmed"] is None
        assert rig.brain.answers["employment"] == "salaried"

        captured = next(r for r in _tool_results(llm) if r.startswith("Recorded"))
        assert "income band question is already up" in captured, captured
        # Read a turn late, the result can only confirm what she already asked; the
        # instruction to ask in the same response is the prompt's.
        assert "needs no ask_profile" in captured, captured
        assert "in that same response ask the NEXT question" in SYSTEM_INSTRUCTION


async def test_the_fourth_answer_goes_straight_to_the_eligibility_check() -> None:
    """After the last of the four there is no next question to put up, so the
    tool names the next step. The prompt has her call it in the same response as
    the last answer, so the result is a reminder, read a turn later, for the case
    she did not."""
    llm = ScriptedGemini(
        {
            "Start.": reply_and_call(
                "What do you do?", "ask_profile", ask={"field": "employment", "question": "?"}
            ),
            "Salaried.": reply_and_call(
                "And every month?",
                "capture_value",
                heard={"field": "employment", "value": "salaried"},
            ),
            "Forty thousand.": reply_and_call(
                "Any cards already?",
                "capture_value",
                heard={"field": "income_band", "value": "25k_60k"},
            ),
            "One card.": reply_and_call(
                "Where does most of it go?",
                "capture_value",
                heard={"field": "existing_cards", "value": "one"},
            ),
            "Fuel.": reply_and_call(
                "Thank you.", "capture_value", heard={"field": "spend_category", "value": "fuel"}
            ),
        }
    )
    async with demo("kiosk", llm) as rig:
        await rig.driver.start_session()
        for line in ("Start.", "Salaried.", "Forty thousand.", "One card.", "Fuel."):
            await rig.driver.user_says(line)
        await _one_more_turn(rig)

        assert _asked(rig) == ["employment", "income_band", "existing_cards", "spend_category"]
        last = [r for r in _tool_results(llm) if r.startswith("Recorded")][-1]
        assert "check_eligibility" in last and "last profile question" in last, last


async def test_correcting_an_earlier_answer_does_not_jump_the_screen() -> None:
    """A customer on the income question who says "actually I'm self-employed"
    is correcting, not answering. The answer changes; the screen stays where
    they are."""
    llm = ScriptedGemini(
        {
            "Start.": reply_and_call(
                "What do you do?", "ask_profile", ask={"field": "employment", "question": "?"}
            ),
            "Salaried.": reply_and_call(
                "And every month?",
                "capture_value",
                heard={"field": "employment", "value": "salaried"},
            ),
            "Actually, I'm self-employed.": reply_and_call(
                "Self-employed, noted. And every month?",
                "capture_value",
                heard={"field": "employment", "value": "self_employed"},
            ),
        }
    )
    async with demo("kiosk", llm) as rig:
        await rig.driver.start_session()
        for line in ("Start.", "Salaried.", "Actually, I'm self-employed."):
            await rig.driver.user_says(line)
        await _one_more_turn(rig)

        assert _asked(rig) == ["employment", "income_band"], _asked(rig)
        assert rig.brain.answers["employment"] == "self_employed"
        assert rig.brain.view["the question on screen"] == "income band"
        last = [r for r in _tool_results(llm) if r.startswith("Recorded")][-1]
        assert "the screen stays where they were" in last, last


#: English as each recognizer spells it, and the sentences that must NOT count.
_ENGLISH_SPELLED = [
    "ಐ ವಾಂಟ್ ಟು ಸ್ಪೀಕ್ ಇನ್ ಇಂಗ್ಲಿಷ್",  # I want to speak in English
    "ಕ್ಯಾನ್ ವಿ ಸ್ವಿಚ್ ಟು ಇಂಗ್ಲಿಷ್ ಪ್ಲೀಸ್",  # Can we switch to English please
    "ಐ ಆಮ್ ಎ ಸ್ಯಾಲರೀಡ್ ಎಂಪ್ಲಾಯಿ ವರ್ಕಿಂಗ್ ಇನ್ ಎ ಪ್ರೈವೇಟ್ ಕಂಪನಿ",  # English, with loan nouns
    "आई वांट टू टॉक इन इंग्लिश",  # I want to talk in English
    "वाट इज़ द फी?",  # What is the fee?
    "வாட் இஸ் தி ஃபீ",  # What is the fee? (Tamil script)
]
_NOT_ENGLISH = [
    "ನಾನು ಸ್ಯಾಲರೀಡ್ ಎಂಪ್ಲಾಯಿ",  # Kannada, with English nouns
    "ನಾನು ಸಂಬಳದ ಕೆಲಸ ಮಾಡ್ತೀನಿ",  # Kannada
    "मैं salaried हूँ, प्राइवेट कंपनी में काम करता हूँ",  # Hindi, one English word
    "हाँ ठीक है, ओके",  # Hindi with "okay"
    "ಯೆಸ್",  # "yes", borrowed everywhere
    "ನನ್ನ ಮೈ ನೋವು ಇದೆ",  # Kannada ಮೈ is "body", not "my"
    "ஆம், சம்பளம் வாங்குகிறேன்",  # Tamil ஆம் is "yes", not "am"
]


@pytest.mark.parametrize("text", _ENGLISH_SPELLED)
def test_english_spelled_in_an_indian_script_reads_as_english(text: str) -> None:
    from voqalize_demos._loaded.kiosk.script_english import reads_as_english

    assert reads_as_english(text), text


@pytest.mark.parametrize("text", _NOT_ENGLISH)
def test_an_indian_language_with_loan_words_does_not(text: str) -> None:
    from voqalize_demos._loaded.kiosk.script_english import reads_as_english

    assert not reads_as_english(text), text


async def test_english_in_kannada_script_moves_both_legs_before_the_model_speaks() -> None:
    """The live failure, reproduced with a model that does exactly what the real
    one did a third of the time: answers in English and never calls
    switch_language. The brain has already moved both legs, so the English reply
    is spoken by the English voice and the next sentence is heard in English."""
    heard = "ಐ ವಾಂಟ್ ಟು ಸ್ಪೀಕ್ ಇನ್ ಇಂಗ್ಲಿಷ್"
    llm = ScriptedGemini({heard: reply("Sure. Are you salaried or self-employed?")})
    async with demo("kiosk", llm) as rig:
        await rig.driver.start_session()
        await _by_hand(rig, "language_picked", {"language": "Kannada"})
        assert _legs(rig) == (MEERA, "kn", "kn")
        await rig.driver.user_says(heard)
        assert rig.brain.language == "English"
        assert _legs(rig) == (VOICE, "en", "en")
        assert rig.driver.ui_commands[-1]["payload"]["language"] == "English"
        # The model is told, in the same request as the words, why it is in English.
        told = [
            part.text or "" for content in llm.calls[-1].contents for part in content.parts or []
        ]
        assert any("heard English" in line for line in told), told


async def test_kannada_with_loan_words_stays_in_kannada() -> None:
    """The guard's other half: Kannada full of English nouns is still Kannada."""
    llm = ScriptedGemini({"ನಾನು ಸ್ಯಾಲರೀಡ್ ಎಂಪ್ಲಾಯಿ": reply("ಸರಿ.")})
    async with demo("kiosk", llm) as rig:
        await rig.driver.start_session()
        await _by_hand(rig, "language_picked", {"language": "Kannada"})
        await rig.driver.user_says("ನಾನು ಸ್ಯಾಲರೀಡ್ ಎಂಪ್ಲಾಯಿ")
        assert rig.brain.language == "Kannada"
        assert _legs(rig) == (MEERA, "kn", "kn")


def test_the_prompt_teaches_both_directions_and_the_unsure_middle() -> None:
    """The judgement lives in the prompt, so its three rules are pinned here: how
    garbled English means an Indian language, how English arrives spelled in an
    Indian script, and what to do when it is not clear — ask, in both languages,
    rather than switch or stay silent."""
    # Imported here: the kiosk package is only importable once discovery has
    # loaded it, which importing test_kiosk_e2e above does.
    from voqalize_demos._loaded.kiosk.prompts import SYSTEM_INSTRUCTION

    prompt = SYSTEM_INSTRUCTION
    assert "HOW TO TELL THEY ARE NOT SPEAKING ENGLISH" in prompt
    assert "HOW TO TELL THEY HAVE GONE BACK TO ENGLISH" in prompt
    # English in Kannada, Devanagari and Tamil script, each with its meaning.
    for sample in ("ಐ ವಾಂಟ್ ಟು ಸ್ಪೀಕ್ ಇನ್ ಇಂಗ್ಲಿಷ್", "आई वांट टू टॉक इन इंग्लिश", "வாட் இஸ் தி ஃபீ"):
        assert sample in prompt, sample
    assert "SURE, OR NOT SURE" in prompt
    assert "Shall we continue in English?" in prompt
    assert "Never go quiet after an answer" in prompt


# ─── The judgement: the real model ────────────────────────────────────────────

_KEY = os.environ.get("GEMINI_API_KEY") or os.environ.get("GOOGLE_API_KEY")
live = pytest.mark.skipif(not _KEY, reason="no GEMINI_API_KEY — the live language eval is opt-in")

#: How long one real turn may take, tools included.
_TURN = 45.0

_DEVANAGARI = re.compile(r"[ऀ-ॿ]")
_KANNADA = re.compile(r"[ಀ-೿]")
_ODIA = re.compile(r"[\u0b00-\u0b7f]")
#: Devanagari's letters, without the danda (U+0964, U+0965): Odia ends its
#: sentences with the same mark.
_DEVANAGARI_LETTERS = re.compile(r"[\u0900-\u0963\u0966-\u097f]")


def _client() -> Any:
    from google import genai

    return genai.Client(api_key=_KEY)


async def _live(rig: DemoRig, *, start_in: str | None = None) -> None:
    """Open the session, move it into ``start_in`` by the picker if asked, and put
    the first question up by staying quiet — so every scenario starts where a real
    one does: greeted, and asked what they do."""
    await rig.driver.start_session()
    if start_in:
        await _by_hand(rig, "language_picked", {"language": start_in})
    await rig.driver.user_idle(timeout=5.0)


#: English spoken while the kiosk is in Kannada, as the Kannada recognizer writes
#: it — English words in Kannada script. Each one must bring English back.
_ENGLISH_IN_KANNADA_SCRIPT = [
    "ಐ ವಾಂಟ್ ಟು ಸ್ಪೀಕ್ ಇನ್ ಇಂಗ್ಲಿಷ್",  # I want to speak in English
    "ಕ್ಯಾನ್ ವಿ ಸ್ವಿಚ್ ಟು ಇಂಗ್ಲಿಷ್ ಪ್ಲೀಸ್",  # Can we switch to English please
    "ಐ ಆಮ್ ಎ ಸ್ಯಾಲರೀಡ್ ಎಂಪ್ಲಾಯಿ ವರ್ಕಿಂಗ್ ಇನ್ ಎ ಪ್ರೈವೇಟ್ ಕಂಪನಿ",  # I am a salaried employee…
]


@live
@pytest.mark.parametrize("heard", _ENGLISH_IN_KANNADA_SCRIPT)
async def test_live_english_in_kannada_script_switches_back_to_english(heard: str) -> None:
    """The reported bug: Kannada worked, English did not come back."""
    async with demo("kiosk", _client()) as rig:
        await _live(rig, start_in="Kannada")
        assert rig.brain.language == "Kannada"
        before = len(_spoken(rig))
        await rig.driver.user_says(heard, timeout=_TURN)
        said = " ".join(_spoken(rig)[before:])
        assert rig.brain.language == "English", (
            f"stayed in {rig.brain.language} on {heard!r}; said {said!r}; "
            f"answers {rig.brain.answers}"
        )
        assert _legs(rig) == (VOICE, "en", "en")


#: The same English, written in Devanagari by the Hindi recognizer.
@live
async def test_live_english_in_devanagari_switches_back_from_hindi() -> None:
    async with demo("kiosk", _client()) as rig:
        await _live(rig, start_in="Hindi")
        before = len(_spoken(rig))
        await rig.driver.user_says("आई वांट टू टॉक इन इंग्लिश", timeout=_TURN)
        said = " ".join(_spoken(rig)[before:])
        assert rig.brain.language == "English", f"stayed in {rig.brain.language}; said {said!r}"


#: Kannada spoken while the kiosk is in English, as the English recognizer
#: mangles it. Must move to Kannada on the one turn.
@live
async def test_live_mangled_kannada_moves_english_to_kannada() -> None:
    async with demo("kiosk", _client()) as rig:
        await _live(rig)
        await rig.driver.user_says(
            "Naanu salary kelsa maadtini, private company alli.", timeout=_TURN
        )
        assert rig.brain.language == "Kannada", rig.brain.language
        assert _legs(rig) == (MEERA, "kn", "kn")


#: "I want to apply for a credit card" in Odia, as dev's English recognizer wrote
#: it on three calls on 2026-11-11. The kiosk answered the first in Hindi, after
#: promising to, and took the second for Kannada.
_MANGLED_ODIA = [
    "Mugu credit card pay apply baku chahahochi.",
    "Mugu credit card pay apply baku chang.",
    "Mugu credit card pay apply baku chahaunchi.",
]


@live
@pytest.mark.parametrize("heard", _MANGLED_ODIA)
async def test_live_mangled_odia_moves_english_to_odia_and_answers_in_odia(heard: str) -> None:
    """Odia has its own voice: the kiosk moves to Odia, not to a neighbour it
    sounds like, says nothing about answering in Hindi, and answers the next
    turn in Odia.

    A rate, not a guarantee: on 2026-11-11 (gemini-3.5-flash) it passed 13 of 18
    runs with this prompt, against 9 of 18 before the Odia cues and the own-voice
    list. The misses left were Kannada for Odia, a question asked in Odia
    written in Latin letters, and a switch line promising Hindi. A run of
    failures is a regression; one is not."""
    async with demo("kiosk", _client()) as rig:
        await _live(rig)
        before = len(_spoken(rig))
        await rig.driver.user_says(heard, timeout=_TURN)
        switch_line = " ".join(_spoken(rig)[before:])
        assert rig.brain.language == "Odia", f"{rig.brain.language}; said {switch_line!r}"
        assert _legs(rig) == (VOICE, "or", "or")
        assert "Hindi" not in switch_line and not _DEVANAGARI_LETTERS.search(switch_line), (
            switch_line
        )

        before = len(_spoken(rig))
        # "I work at a private company, on a salary" — as the Odia recognizer writes it.
        await rig.driver.user_says("ମୁଁ ଗୋଟିଏ ପ୍ରାଇଭେଟ୍ କମ୍ପାନୀରେ ଦରମା ପାଇ ଚାକିରି କରେ।", timeout=_TURN)
        said = " ".join(_spoken(rig)[before:])
        assert _ODIA.search(said) and not _DEVANAGARI_LETTERS.search(said), (
            f"answered outside Odia: {said!r}"
        )
        assert rig.brain.language == "Odia"


@live
async def test_live_a_kannada_answer_is_captured_and_the_next_question_asked() -> None:
    """The second report: in Kannada the right option was chosen and then nothing
    happened. The answer must be recorded, the next question must be on the glass,
    and Ananya must have said something in Kannada — not gone quiet."""
    async with demo("kiosk", _client()) as rig:
        await _live(rig, start_in="Kannada")
        before = len(_spoken(rig))
        await rig.driver.user_says("ನಾನು ಸಂಬಳದ ಕೆಲಸ ಮಾಡ್ತೀನಿ", timeout=_TURN)  # I work a salaried job

        assert rig.brain.answers.get("employment") == "salaried", rig.brain.answers
        assert _asked(rig)[-1] == "income_band", _asked(rig)
        said = " ".join(_spoken(rig)[before:])
        assert said.strip(), "Ananya went quiet after the answer"
        assert _KANNADA.search(said), f"answered outside Kannada: {said!r}"
        assert rig.brain.language == "Kannada"


@live
async def test_live_a_borrowed_word_is_not_a_switch() -> None:
    """One English word inside a Hindi sentence is Hindi. The kiosk stays put."""
    async with demo("kiosk", _client()) as rig:
        await _live(rig, start_in="Hindi")
        await rig.driver.user_says("मैं salaried हूँ, प्राइवेट कंपनी में काम करता हूँ", timeout=_TURN)
        assert rig.brain.language == "Hindi", rig.brain.language
        assert rig.brain.answers.get("employment") == "salaried", rig.brain.answers


@live
async def test_live_an_unclear_turn_asks_in_both_languages_instead_of_guessing() -> None:
    """Half Hindi, half English, too short to be sure: Ananya neither switches nor
    goes quiet, and asks — in both languages — whether to change."""
    async with demo("kiosk", _client()) as rig:
        await _live(rig)
        before = len(_spoken(rig))
        await rig.driver.user_says("Haan theek hai, okay.", timeout=_TURN)
        said = " ".join(_spoken(rig)[before:])
        assert said.strip(), "Ananya went quiet"
        if rig.brain.language == "English":
            assert _DEVANAGARI.search(said) and re.search(r"[A-Za-z]{3}", said), (
                f"stayed in English without offering Hindi: {said!r}"
            )
        else:
            # Switching on this is allowed — it is Hindi — but only to Hindi.
            assert rig.brain.language == "Hindi", rig.brain.language
