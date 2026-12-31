"""The Aura Bank support demo, end to end over the wire — no network, no LLM key.

The real ``AuraBrain`` on a real ``brain_server`` socket, driven by the conformance
``VoqalizeDriver``, with only the *model* scripted. See ``tests/_harness.py`` for
what every demo's e2e proves. What is particular to Aura, and pinned here:

* **the call follows the reply's language** — nothing asks for a switch; the script
  the model writes in moves the voice, the recognizer and the page's chip;
* **no call is silent** — a call the model made without a word gets a line of ours
  ahead of it;
* **only the customer's tap opens anything secure** — the model has no argument
  that could, and nothing waits on the customer while a dialog is up.

Run: ``cd demos && uv run pytest tests/test_aura_e2e.py``
"""

from __future__ import annotations

import asyncio
import json
from typing import Any, get_args

import pytest
from voqalize_demos import PHRASES
from voqalize_demos.discovery import discover
from voqalize_demos.testing import ScriptedOpenAI, call, reply, reply_and_call

from voqalize.sdk.wire import ConfigureFrame, Language

from ._harness import check_greeting, check_turn, check_voice_pair, demo

discover()

from voqalize_demos._loaded.aura.brain import (  # noqa: E402
    _ARTICLES,
    _GREETING,
    _GREETING_ROHAN,
    _IDLE_MS,
    _LANG_BY_NAME,
    Topic,
    _system_instruction,
)

#: Aria's voice wherever it has the language; Kannada, Malayalam, Tamil and
#: Telugu are read by meera, the woman's voice that has them.
VOICE = "aurivox-1/ananya"
SOUTH_VOICE = "aurivox-1/meera"
LANGUAGE = "en"


def _llm(**more: Any) -> ScriptedOpenAI:
    script: dict[str, Any] = {
        "What's my balance?": reply_and_call(
            "Please approve the sign-in on your screen.", "show_account", what="balance"
        ),
        "Anything else I should know?": [reply("Nothing else, take your time.")] * 2,
        "मेरा बैलेंस कितना है": reply("मैं आपकी स्क्रीन पर साइन-इन खोल रही हूँ।"),
        "and my last payment?": reply("Your last payment shows on screen."),
        "picked their": reply("You have a healthy balance."),
        "closed the secure sign-in": reply("No problem. Anything else?"),
    }
    return ScriptedOpenAI(script | more)


def _items(llm: ScriptedOpenAI) -> str:
    """The last request's conversation, without the screen that rides on its end."""
    return json.dumps(llm.captured_inputs[-1][:-1], ensure_ascii=False)


def _screen(llm: ScriptedOpenAI) -> str:
    """The screen the last request carried."""
    last = llm.captured_inputs[-1][-1]
    assert last["role"] == "developer", last
    return str(last["content"])


def _nonce(rig: Any, command: str) -> str:
    """The nonce the brain stamped on the dialog it just put on screen."""
    nonce = str(rig.command(command)["nonce"])
    assert nonce
    return nonce


async def _tap(rig: Any, event: str, **data: Any) -> None:
    """Something the customer does on screen. ``send_ui_event`` returns once the
    frame is sent and ``on_rtvi`` takes no floor, so there is nothing to await."""
    await rig.driver.send_ui_event(event, data)
    await asyncio.sleep(0.1)


def _stt(rig: Any) -> list[tuple[str | None, tuple[str, ...]]]:
    """Each recognizer request the brain sent: its model and its languages."""
    return [
        (r.config.stt.model, tuple(r.config.stt.languages))
        for r in rig.driver.requests
        if isinstance(r, ConfigureFrame) and r.config.stt is not None
    ]


# ─── The start of the call ──────────────────────────────────────────────


async def test_greeting_and_voice_reach_the_wire() -> None:
    """Aria greets with a fixed line — no model call on the start path — and her
    voice lands on **both** legs before that audio."""
    llm = _llm()
    async with demo("aura", llm) as rig:
        greeting = await rig.driver.start_session()
        check_greeting(rig, greeting)
        assert greeting is not None and greeting.text == _GREETING["English"]
        check_voice_pair(rig, voice=VOICE, language=LANGUAGE)
        assert llm.requests == []


@pytest.mark.parametrize(
    ("language", "voice", "tag"), [("Tamil", SOUTH_VOICE, "ta"), ("Odia", VOICE, "or")]
)
async def test_the_language_the_page_picked_moves_the_greeting_and_both_legs(
    language: Any, voice: str, tag: str
) -> None:
    """The written opener in that language, and the recognizer and the voice both on
    it before the audio. Move only the voice and the words stay right while the
    speaker is wrong — the failure no transcript shows."""
    async with demo("aura", _llm()) as rig:
        greeting = await rig.driver.start_session(init={"language": language})
        check_greeting(rig, greeting)
        assert greeting is not None and greeting.text == _GREETING[language]
        check_voice_pair(rig, voice=voice, language=tag)


async def test_the_prompt_goes_ahead_of_the_first_question() -> None:
    """What the first request opens with has to be the same bytes, or nothing is
    cached and the first answer is the slowest of the call."""
    llm = _llm()
    async with demo("aura", llm) as rig:
        await rig.driver.start_session(init={"avatar": "rohan"})
        await rig.driver.user_says("What's my balance?")
    [ahead], first = llm.warmups, llm.requests[0]
    for part in ("model", "instructions", "tools", "reasoning", "prompt_cache_key"):
        assert ahead[part] == first[part], part


async def test_the_call_listens_for_every_page_language_with_the_picked_one_first() -> None:
    async with demo("aura", _llm()) as rig:
        await rig.driver.start_session(init={"language": "Tamil"})
        [(model, languages)] = _stt(rig)
        assert model == "likhita"
        assert languages[0] == "ta" and "en" in languages and "hi" in languages


async def test_the_visitors_state_puts_its_language_next_after_the_likeliest() -> None:
    """English on the page, opened in Tamil Nadu: English, Hindi and Tamil are the
    languages to expect, ahead of the rest."""
    async with demo("aura", _llm()) as rig:
        greeting = await rig.driver.start_session(
            init={"language": "English", "region_language": "Tamil"}
        )
        assert greeting is not None and greeting.text == _GREETING["English"]
        [(_, languages)] = _stt(rig)
        assert languages[0] == "en" and set(languages[:3]) == {"en", "hi", "ta"}


async def test_a_region_the_page_has_no_language_for_is_ignored() -> None:
    async with demo("aura", _llm()) as rig:
        await rig.driver.start_session(init={"region_language": "Klingon"})
        [(_, languages)] = _stt(rig)
        assert set(languages[:2]) == {"en", "hi"}


async def test_an_old_face_on_a_cached_page_still_gets_the_right_person() -> None:
    """``tara`` is Aria's old face and ``tushar`` Rohan's: a page cached from before
    they changed still gets the voice that matches it."""
    async with demo("aura", _llm()) as rig:
        greeting = await rig.driver.start_session(init={"avatar": "tara"})
        assert greeting is not None and greeting.text == _GREETING["English"]
        check_voice_pair(rig, voice=VOICE, language=LANGUAGE)
    async with demo("aura", _llm()) as rig:
        greeting = await rig.driver.start_session(init={"avatar": "tushar"})
        assert greeting is not None and greeting.text == _GREETING_ROHAN["English"]
        check_voice_pair(rig, voice="aurivox-1/rohan", language=LANGUAGE)


@pytest.mark.parametrize(("language", "tag"), [("Hindi", "hi"), ("Tamil", "ta")])
async def test_the_man_on_the_page_is_rohan_in_every_language(language: Any, tag: str) -> None:
    """His own opener in masculine grammar, and his one voice, Tamil included."""
    async with demo("aura", _llm()) as rig:
        greeting = await rig.driver.start_session(init={"avatar": "rohan", "language": language})
        assert greeting is not None and greeting.text == _GREETING_ROHAN[language]
        check_voice_pair(rig, voice="aurivox-1/rohan", language=tag)


# ─── Language ───────────────────────────────────────────────────────────


async def test_the_voice_follows_the_language_of_the_reply_and_back() -> None:
    """The words decide: a reply written in Hindi is read by the Hindi voice, and
    the recognizer and the page's chip move with it."""
    llm = _llm()
    async with demo("aura", llm) as rig:
        await rig.driver.start_session()
        turn = await rig.driver.user_says("मेरा बैलेंस कितना है", language="hi")
        check_turn(rig, turn)
        assert rig.command("language_changed") == {"language": "Hindi"}
        model, languages = _stt(rig)[-1]
        assert model == "likhita" and languages[0] == "hi" and "en" in languages
        check_voice_pair(rig, voice=VOICE, language="hi")

        turn = await rig.driver.user_says("and my last payment?", language="en")
        check_turn(rig, turn)
        assert _stt(rig)[-1][1][0] == "en"
        moves = [c["payload"] for c in rig.driver.ui_commands if c["command"] == "language_changed"]
        assert moves == [{"language": "Hindi"}, {"language": "English"}]
        # The prompt is the same bytes throughout, which is what makes it cacheable.
        assert len(set(llm.captured_instructions)) == 1


async def test_the_voice_moves_as_the_customer_does_ahead_of_the_model() -> None:
    """The acknowledgement is spoken before the reply is written, in the language
    the voice is in by then. A short turn moves nothing: "okay" is every language's."""
    llm = _llm(**{"என் பேலன்ஸ் எவ்வளவு?": reply("Here it is.")})
    async with demo("aura", llm) as rig:
        await rig.driver.start_session()
        await rig.driver.user_says("ठीक है", language="hi")
        assert "language_changed" not in rig.actions()
        await rig.driver.user_says("என் பேலன்ஸ் எவ்வளவு?", language="ta")
        moves = [c["payload"] for c in rig.driver.ui_commands if c["command"] == "language_changed"]
        assert moves == [{"language": "Tamil"}, {"language": "English"}]


async def test_asking_for_a_language_is_answered_in_it_in_one_request() -> None:
    """ "Can you talk in Tamil?", asked in Hindi. No tool and no second request:
    the model answers in Tamil, and the call follows."""
    llm = _llm(**{"क्या आप तमिल में बात कर सकती हैं": reply("சரி, தமிழில் பேசலாம்.")})
    async with demo("aura", llm) as rig:
        await rig.driver.start_session(init={"language": "Hindi"})
        turn = await rig.driver.user_says("क्या आप तमिल में बात कर सकती हैं", language="hi")
        check_turn(rig, turn, units=1)
        assert rig.command("language_changed") == {"language": "Tamil"}
        assert _stt(rig)[-1][1][0] == "ta"
        check_voice_pair(rig, voice=SOUTH_VOICE, language="ta")
        assert len(llm.requests) == 1


async def test_an_english_name_opening_a_hindi_reply_does_not_move_the_call() -> None:
    """ "Aura Amaze में…" opens in Latin letters and is Hindi. The pieces arrive a
    word at a time, as they do from the model."""
    llm = _llm(**{"कौन सा खाता अच्छा है": reply(chunks=("Aura Amaze में ", "कोई न्यूनतम बैलेंस नहीं है।"))})
    async with demo("aura", llm) as rig:
        await rig.driver.start_session(init={"language": "Hindi"})
        turn = await rig.driver.user_says("कौन सा खाता अच्छा है", language="hi")
        check_turn(rig, turn)
        assert "language_changed" not in rig.actions()
        assert "Aura Amaze" in " ".join(u.text for u in turn.units)


async def test_a_devanagari_reply_to_a_marathi_customer_is_marathi() -> None:
    """Hindi and Marathi share a script, so the customer's own language decides."""
    llm = _llm(**{"माझं कार्ड हरवलं आहे": reply("मी मदत करते.")})
    async with demo("aura", llm) as rig:
        await rig.driver.start_session()
        await rig.driver.user_says("माझं कार्ड हरवलं आहे", language="mr")
        assert rig.command("language_changed") == {"language": "Marathi"}


async def test_odia_and_back_changes_the_recognizer() -> None:
    """Odia is heard by the one-language recognizer, so the call names that model —
    leaving it out would keep ``likhita``, which refuses Odia."""
    llm = _llm(
        **{
            "Can we talk in Odia?": reply("ହଁ, କୁହନ୍ତୁ।"),
            "ହିନ୍ଦୀରେ କୁହନ୍ତୁ": reply("जी, बताइए।"),
        }
    )
    async with demo("aura", llm) as rig:
        await rig.driver.start_session()
        await rig.driver.user_says("Can we talk in Odia?", language="en")
        assert _stt(rig)[-1] == ("audira", ("or",))
        await rig.driver.user_says("ହିନ୍ଦୀରେ କୁହନ୍ତୁ", language="or")
        model, languages = _stt(rig)[-1]
        assert model == "likhita" and languages[0] == "hi"


async def test_a_reply_in_the_calls_own_language_configures_nothing() -> None:
    async with demo("aura", _llm()) as rig:
        await rig.driver.start_session()
        await rig.driver.user_says("and my last payment?", language="en")
        assert len(_stt(rig)) == 1
        assert "language_changed" not in rig.actions()


async def test_one_stray_word_does_not_move_the_call_to_another_language() -> None:
    """Noise heard as a single Gujarati word: the model is told the call is still in
    English, and after a whole sentence it is told what that was in."""
    llm = _llm(છે=reply("Sorry, could you say that again?"))
    async with demo("aura", llm) as rig:
        await rig.driver.start_session()
        await rig.driver.user_says("છે", language="gu")
        assert "You are speaking English." in _screen(llm)
        await rig.driver.user_says("मेरा बैलेंस कितना है", language="hi")
        assert "last message was in Hindi." in _screen(llm)
        assert "last message was in" not in _items(llm)


def test_the_prompt_names_every_language() -> None:
    prompt = _system_instruction()
    for language in _LANG_BY_NAME:
        assert language in prompt


# ─── The screen ─────────────────────────────────────────────────────────


async def test_showing_a_topic_opens_its_page_and_plays_its_clip() -> None:
    """One request: the line and the call, and the screen moves under the line."""
    page = _ARTICLES["debit-card-pin"]
    llm = _llm(
        **{
            "How do I set my card PIN?": reply_and_call(
                "Here's how.", "show", topic="debit-card-pin"
            ),
            "Next step please.": reply_and_call("Sure.", "video", do="next step"),
        }
    )
    async with demo("aura", llm) as rig:
        await rig.driver.start_session()
        turn = await rig.driver.user_says("How do I set my card PIN?")
        check_turn(rig, turn, units=1)
        assert rig.actions() == ["open_article", "play_help_video"]
        assert rig.command("play_help_video")["start_sec"] == page.start
        assert len(llm.requests) == 1

        await rig.driver.user_says("Next step please.")
        assert rig.command("seek_video")["start_sec"] > page.start


async def test_a_lost_card_brings_up_the_helpline() -> None:
    llm = _llm(
        **{"I lost my card": reply_and_call("Let's lock it.", "show", topic="lock-debit-card")}
    )
    async with demo("aura", llm) as rig:
        await rig.driver.start_session()
        await rig.driver.user_says("I lost my card")
        assert "show_contact" in rig.actions()


async def test_every_topic_the_model_can_ask_for_puts_something_up() -> None:
    topics = get_args(Topic)
    llm = _llm(**{f"page {t}.": reply_and_call("Here.", "show", topic=t) for t in topics})
    async with demo("aura", llm) as rig:
        await rig.driver.start_session()
        for topic in topics:
            before = len(rig.driver.ui_commands)
            await rig.driver.user_says(f"page {topic}.")
            assert len(rig.driver.ui_commands) > before, topic


async def test_the_model_sees_the_screen_as_it_is_and_never_as_it_was() -> None:
    """What the customer opened is in the request that answers them, as the
    developer's words, once: a copy kept in the conversation would be a stale
    screen on the next turn, and would change the bytes OpenAI caches."""
    llm = _llm()
    async with demo("aura", llm) as rig:
        await rig.driver.start_session()
        await _tap(rig, "article_opened", article_id="block-credit-card")
        await rig.driver.user_says("Anything else I should know?")
        assert "block-credit-card" in _screen(llm)
        assert "opened this help article" in _screen(llm)
        assert "block-credit-card" not in _items(llm)
        assert "open_article" not in rig.actions(), "a gesture drove the screen"

        await _tap(rig, "home_opened")
        await rig.driver.user_says("Anything else I should know?")
        assert "block-credit-card" not in json.dumps(llm.captured_inputs[-1])


async def test_the_calculator_figure_is_answered_in_the_same_turn() -> None:
    """The one tool whose result the model has to say, so the one that comes
    straight back; the figure is the brain's own maths."""
    llm = _llm(
        **{
            "What's the EMI on ten lakh?": [
                reply_and_call("Let me work that out.", "calculate", kind="emi", amount=1_000_000),
                reply("About twenty thousand a month, indicative."),
            ]
        }
    )
    async with demo("aura", llm) as rig:
        await rig.driver.start_session()
        turn = await rig.driver.user_says("What's the EMI on ten lakh?")
        check_turn(rig, turn, units=2)
        assert rig.command("run_calculator")["inputs"]["principal"] == 1_000_000
    assert "Say the one headline figure" in _items(llm)


async def test_an_application_fills_as_they_talk_and_goes_when_they_say() -> None:
    llm = _llm(
        **{
            "I want a personal loan, I'm Asha": reply_and_call(
                "Started it.", "fill_application", product="loan", name="Asha"
            ),
            "I need five lakh": reply_and_call(
                "Added.", "fill_application", product="loan", loan_amount="500000"
            ),
            "Send it": reply_and_call("Sending it.", "submit_application"),
        }
    )
    async with demo("aura", llm) as rig:
        await rig.driver.start_session()
        await rig.driver.user_says("I want a personal loan, I'm Asha")
        await rig.driver.user_says("I need five lakh")
        await rig.driver.user_says("Send it")
        assert rig.actions() == [
            "start_application",
            "prefill_field",
            "prefill_field",
            "submit_application",
        ]
        assert "still to ask for" in _items(llm)


# ─── No silent call ─────────────────────────────────────────────────────


async def test_a_silent_call_gets_a_line_ahead_of_it() -> None:
    """The prompt has the model speak with every call; this is the turn where it did
    not. One request, and the line stays in the conversation as hers."""
    llm = _llm(**{"Where's my interest certificate?": call("show", topic="interest-certificate")})
    async with demo("aura", llm) as rig:
        await rig.driver.start_session()
        turn = await rig.driver.user_says("Where's my interest certificate?")
        check_turn(rig, turn, units=1)
        (line,) = (u.text for u in turn.units)
        assert line in PHRASES[Language.EN]["shown"], line
        assert "open_article" in rig.actions()
        assert len(llm.requests) == 1, "a silent turn asked the model again"
        await rig.driver.user_says("Anything else I should know?")
        assert line in _items(llm)


async def test_a_silent_calculation_is_covered_while_it_is_worked_out() -> None:
    llm = _llm(
        **{
            "EMI on five lakh?": [
                call("calculate", kind="emi", amount=500_000),
                reply("About ten thousand a month."),
            ]
        }
    )
    async with demo("aura", llm) as rig:
        await rig.driver.start_session()
        turn = await rig.driver.user_says("EMI on five lakh?")
        check_turn(rig, turn, units=2)


async def test_a_silent_sign_in_says_to_approve_it_in_the_calls_language() -> None:
    llm = _llm(**{"बैलेंस बताइए": call("show_account", what="balance")})
    async with demo("aura", llm) as rig:
        await rig.driver.start_session(init={"language": "Hindi"})
        turn = await rig.driver.user_says("बैलेंस बताइए", language="hi")
        check_turn(rig, turn, units=1)
        assert any("\u0900" <= ch <= "\u097f" for ch in turn.units[0].text)
        assert rig.actions() == ["open_auth"]


# ─── The secure screens ─────────────────────────────────────────────────


async def test_the_signin_goes_up_and_the_turn_finishes_without_it() -> None:
    """The turn completes with the sign-in untouched: the customer keeps the floor,
    and can answer the sheet in a minute or not at all."""
    llm = _llm()
    async with demo("aura", llm) as rig:
        await rig.driver.start_session()
        turn = await rig.driver.user_says("What's my balance?")
        check_turn(rig, turn, units=1)
        assert rig.actions() == ["open_auth"]
        await rig.driver.user_says("Anything else I should know?")
        assert "you will be told when they have" in _items(llm)
        assert "approve the secure sign-in" in _screen(llm)


async def test_two_taps_reach_the_balance_with_one_request() -> None:
    """Sign-in, picker, balance: each tap brings up the next screen by itself. The
    picker is announced by a written line, and the model speaks once, about the
    balance it has just been given."""
    llm = _llm()
    async with demo("aura", llm) as rig:
        await rig.driver.start_session()
        await rig.driver.user_says("What's my balance?")
        asked = len(llm.requests)

        await _tap(rig, "auth_completed", nonce=_nonce(rig, "open_auth"))
        assert rig.actions()[-1] == "choose_account"
        turn = await rig.driver.user_idle(level=1, idle_ms=_IDLE_MS)
        check_turn(rig, turn, units=1)
        assert len(llm.requests) == asked, "the picker's line cost a model call"

        picker = rig.command("choose_account")
        account = picker["accounts"][0]["account_id"]
        await _tap(rig, "account_selected", nonce=picker["nonce"], account_id=account)
        assert rig.actions()[-1] == "show_balance"
        turn = await rig.driver.user_idle(level=1, idle_ms=_IDLE_MS)
        check_turn(rig, turn, units=1)
        assert len(llm.requests) == asked + 1
        assert "Balance:" in _items(llm)
        # The model has no id to pass, and never sees one.
        assert account not in json.dumps(llm.captured_inputs)


async def test_signed_in_once_the_next_thing_opens_at_once() -> None:
    llm = _llm(
        **{
            "Show my statement": reply_and_call("Here.", "show_account", what="statement"),
            "My other account": reply_and_call(
                "Pick it.", "show_account", what="balance", another=True
            ),
        }
    )
    async with demo("aura", llm) as rig:
        await rig.driver.start_session()
        await rig.driver.user_says("What's my balance?")
        await _tap(rig, "auth_completed", nonce=_nonce(rig, "open_auth"))
        picker = rig.command("choose_account")
        await _tap(
            rig,
            "account_selected",
            nonce=picker["nonce"],
            account_id=picker["accounts"][0]["account_id"],
        )
        await rig.driver.user_says("Show my statement")
        assert rig.actions()[-1] == "show_statement"
        await rig.driver.user_says("My other account")
        assert rig.actions()[-1] == "choose_account"


@pytest.mark.parametrize("nonce", ["", "deadbeefdeadbeef"])
async def test_an_answer_to_no_dialog_opens_nothing(nonce: str) -> None:
    """Only the nonce that went out with the dialog answers it, and only once."""
    llm = _llm()
    async with demo("aura", llm) as rig:
        await rig.driver.start_session()
        await rig.driver.user_says("What's my balance?")
        await _tap(rig, "auth_completed", nonce=nonce)
        await _tap(rig, "account_selected", nonce=nonce, account_id="ac_918021004321")
        assert rig.actions() == ["open_auth"]

        good = _nonce(rig, "open_auth")
        await _tap(rig, "auth_completed", nonce=good)
        await _tap(rig, "auth_completed", nonce=good)
        assert rig.actions() == ["open_auth", "choose_account"]


async def test_a_dismissed_signin_is_answered() -> None:
    """Closing the sheet is an answer: she must not go on asking them to approve one
    that is no longer there."""
    llm = _llm()
    async with demo("aura", llm) as rig:
        await rig.driver.start_session()
        await rig.driver.user_says("What's my balance?")
        await _tap(rig, "auth_cancelled", nonce=_nonce(rig, "open_auth"))
        turn = await rig.driver.user_idle(level=1, idle_ms=_IDLE_MS)
        check_turn(rig, turn, units=1)
        assert "closed the secure sign-in without signing in" in _items(llm)
        assert "approve the secure sign-in" not in _screen(llm)


# ─── Quiet ──────────────────────────────────────────────────────────────


async def test_the_idle_window_reaches_the_wire() -> None:
    """Idle detection is off unless a brain asks for it, and a tap is answered on the
    next idle."""
    async with demo("aura", _llm()) as rig:
        await rig.driver.start_session()
    configs = [r.config for r in rig.driver.requests if isinstance(r, ConfigureFrame)]
    assert [c.idle.timeout_ms for c in configs if c.idle is not None] == [_IDLE_MS]


async def test_a_quiet_customer_with_nothing_pending_is_left_alone() -> None:
    async with demo("aura", _llm()) as rig:
        await rig.driver.start_session()
        await rig.driver.user_says("What's my balance?")
        for level in (1, 2, 3):
            turn = await rig.driver.user_idle(level=level, idle_ms=_IDLE_MS, timeout=1.0)
            assert turn.units == [], f"level {level} spoke: {[u.text for u in turn.units]}"


async def test_answering_out_loud_settles_the_debt() -> None:
    """A tap the customer then talks over is answered by that turn's reply."""
    async with demo("aura", _llm()) as rig:
        await rig.driver.start_session()
        await rig.driver.user_says("What's my balance?")
        await _tap(rig, "auth_completed", nonce=_nonce(rig, "open_auth"))
        turn = await rig.driver.user_says("Anything else I should know?")
        check_turn(rig, turn, units=1)
        idle = await rig.driver.user_idle(level=1, idle_ms=_IDLE_MS, timeout=1.0)
        assert idle.units == [], [u.text for u in idle.units]
