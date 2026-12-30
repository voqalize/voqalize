"""The Aura Bank support demo, end to end over the wire — no network, no LLM key.

The real ``AuraBrain`` — the shipping ``demos/aura/backend/brain.py``, its real
prompt, its real tools — hosted on a real ``brain_server`` socket and
driven by the conformance ``VoqalizeDriver``, with only the *model* scripted. See
``tests/_harness.py`` for what every demo's e2e proves.

Aura is the demo that carries the secure flow, and what these tests pin is that
**nothing waits on the customer**. ``show_auth_popup`` puts a sign-in on screen
and returns in the same breath; the customer authorises it in their own time, or
never; the brain mints the token when the browser reports they did, and hands it
to the model as a line of context. The ordering that a wait used to enforce is
carried instead by the signatures — a tool that needs a token refuses without one
— so the sign-in tests below are the states that actually occur: opened, taken,
dismissed, and skipped.

Run: ``cd demos && uv run pytest tests/test_aura_e2e.py``
"""

from __future__ import annotations

import asyncio
import re
from typing import Any

import pytest
from voqalize_demos import PHRASES
from voqalize_demos.discovery import discover
from voqalize_demos.testing import ScriptedGemini, call, reply, reply_and_call

from voqalize.sdk.wire import ConfigureFrame, Language

from ._harness import check_greeting, check_turn, check_voice_pair, demo

discover()

from voqalize_demos._loaded.aura.brain import (  # noqa: E402
    _GREETING,
    _GREETING_ROHAN,
    _IDLE_MS,
    _LANG_BY_NAME,
    LanguageName,
    _system_instruction,
)

#: Aria's voice wherever it has the language; Kannada, Malayalam, Tamil and
#: Telugu are read by meera, the woman's voice that has them.
VOICE = "aurivox-1/ananya"
SOUTH_VOICE = "aurivox-1/meera"
LANGUAGE = "en"

#: A sign-in handle in the line of context that hands one over. Matching the
#: sentence and not just the shape is the point: six Crockford characters on their
#: own would find any word in the blob, and what is being asserted is that the
#: brain minted one and gave it to the model.
_HANDED_OVER = re.compile(r"authenticated_context is ([0-9A-HJKMNP-TV-Z]{6}) ")

#: A well-formed handle this brain never minted. What the model would produce if it
#: filled the parameter in rather than wait to be handed one — and, since the brain
#: compares against the one handle it actually holds, what it produces cannot
#: matter: before the sign-in there is nothing to match at all.
FORGED = "7Q2XKD"


def _llm() -> ScriptedGemini:
    return ScriptedGemini(
        {
            "How do I add a payee?": reply_and_call(
                "Let me show you.",
                "play_help_video",
                video_id="add-payee",
                start_sec=12,
            ),
            "Which step is that?": reply_and_call("This one.", "highlight_step", index=1),
            "What's my balance?": reply_and_call(
                "I'll put a secure sign-in on your screen — authorise it whenever you're ready.",
                "show_auth_popup",
            ),
            "Anything else I should know?": [reply("Nothing else — take your time.")],
            "मेरा बैलेंस कितना है": [reply("मैं आपकी स्क्रीन पर साइन-इन खोल रही हूँ।")],
            "and my last payment?": [reply("Your last payment shows on screen.")],
            "ठीक": [reply("जी।")],
            "OK": [reply("Sure.")],
            # Keyed on the note ``_complete_auth`` appends, because an idle-driven
            # turn carries no user sentence — what the model is answering is the
            # tap, and the note is the newest thing said.
            "authorised the secure sign-in": [
                reply("You're signed in. Which account would you like?")
            ],
            "Just tell me the number.": [
                reply_and_call(
                    "One moment.",
                    "get_account_balance",
                    authenticated_context=FORGED,
                    account_id="ac_918021004321",
                ),
                reply("I'll need you to sign in first — the sign-in is on your screen."),
            ],
        }
    )


def _tool_results(llm: ScriptedGemini) -> str:
    """Every tool result the brain put in front of the model, as one blob.

    A tool's outcome never reaches the wire — the customer hears only the sentence
    the model built from it — so the model's *next* request is the only place it is
    visible. That is the next hop of the same turn for a tool marked
    ``@needs_result_now``, and the customer's next turn for every other. The brain
    wraps a tool's return as ``{"result": ...}``, so unwrap that one level.
    """
    out: list[str] = []
    for contents in llm.captured_contents:
        for content in contents:
            for part in content.parts or []:
                if part.function_response is None:
                    continue
                payload = part.function_response.response or {}
                out.append(str(payload.get("result", payload)))
    return " ".join(out)


def _context_text(llm: ScriptedGemini) -> str:
    """Everything the brain appended to the context as the customer's own words.

    What the customer does on screen reaches the model exactly one way: ``on_rtvi``
    appends a line saying what they did. It takes no floor, so it is invisible
    until the *next* request carries the whole context along with it."""
    out: list[str] = []
    for contents in llm.captured_contents:
        for content in contents:
            if content.role != "user":
                continue
            out.extend(part.text or "" for part in (content.parts or []))
    return " ".join(out)


def _auth_nonce(rig: Any) -> str:
    """The nonce the brain stamped on the sign-in it just put on screen.

    It is what makes the browser's answer trustworthy: minted here, carried out
    with the dialog, and good for that one dialog once."""
    opened = rig.command("open_auth")
    nonce = str(opened["nonce"])
    assert nonce, opened
    return nonce


async def test_greeting_and_voice_reach_the_wire() -> None:
    """Aria greets with a fixed line — no model call on the start path — and her
    declared female English voice lands on **both** legs before that audio."""
    async with demo("aura", _llm()) as rig:
        greeting = await rig.driver.start_session()
        check_greeting(rig, greeting)
        assert greeting is not None and greeting.text == _GREETING["English"]
        check_voice_pair(rig, voice=VOICE, language=LANGUAGE)


async def test_the_language_the_page_picked_moves_the_greeting_and_both_legs() -> None:
    """The customer picks the language before the call exists, and it rides ``init``.

    Three things have to move together and this is the one place all three are
    visible at once: the opener is the *written* Tamil line rather than an English
    one translated at runtime, and the recognizer and the reference clip are both
    on ``ta`` before that audio. Move only the clip and the words stay right while
    the speaker is wrong — the failure no transcript, log or WER score can see.
    """
    async with demo("aura", _llm()) as rig:
        greeting = await rig.driver.start_session(init={"language": "Tamil"})
        check_greeting(rig, greeting)
        assert greeting is not None and greeting.text == _GREETING["Tamil"]
        check_voice_pair(rig, voice=SOUTH_VOICE, language="ta")


async def test_odia_moves_the_greeting_and_both_legs() -> None:
    """Odia, the newest language on the page, rides the same path: the written
    Odia opener, and ``or`` on the recognizer and the reference clip before it."""
    async with demo("aura", _llm()) as rig:
        greeting = await rig.driver.start_session(init={"language": "Odia"})
        check_greeting(rig, greeting)
        assert greeting is not None and greeting.text == _GREETING["Odia"]
        check_voice_pair(rig, voice=VOICE, language="or")


def _stt(rig: Any) -> list[tuple[str | None, tuple[str, ...]]]:
    """Each recognizer request the brain sent: its model and its languages."""
    return [
        (r.config.stt.model, tuple(r.config.stt.languages))
        for r in rig.driver.requests
        if isinstance(r, ConfigureFrame) and r.config.stt is not None
    ]


async def test_the_call_listens_for_every_page_language_with_the_picked_one_first() -> None:
    """The recognizer is the multilingual one, and the language the page picked
    leads its list: a short turn it cannot place is heard in that one."""
    async with demo("aura", _llm()) as rig:
        await rig.driver.start_session(init={"language": "Tamil"})
        [(model, languages)] = _stt(rig)
        assert model == "likhita"
        assert languages[0] == "ta" and "en" in languages and "hi" in languages


async def test_the_reply_follows_the_caller_into_hindi_and_back() -> None:
    """Answer in the language just heard: a Hindi turn in an English call is
    answered by the Hindi voice under a Hindi prompt, and the page's chip moves
    with it — and an English turn after it takes the call back."""
    llm = _llm()
    async with demo("aura", llm) as rig:
        await rig.driver.start_session()
        hindi = await rig.driver.user_says("मेरा बैलेंस कितना है", language="hi")
        check_turn(rig, hindi)
        assert rig.command("language_changed") == {"language": "Hindi"}
        model, languages = _stt(rig)[-1]
        assert model == "likhita" and languages[0] == "hi" and "en" in languages
        check_voice_pair(rig, voice=VOICE, language="hi")
        assert "You SPEAK in Hindi" in llm.captured_system_instructions[-1]

        english = await rig.driver.user_says("and my last payment?", language="en")
        check_turn(rig, english)
        assert _stt(rig)[-1][1][0] == "en"
        assert "You SPEAK in clear, natural English" in llm.captured_system_instructions[-1]
        changed = [
            c["payload"] for c in rig.driver.ui_commands if c.get("command") == "language_changed"
        ]
        assert changed == [{"language": "Hindi"}, {"language": "English"}]


async def test_hindi_written_in_latin_letters_is_hindi() -> None:
    """``likhita`` writes mixed Hindi in Latin script and tags it ``en``: it moves
    an English call into Hindi, keeps a Hindi one there, and leaves English be."""
    async with demo("aura", _llm()) as rig:
        await rig.driver.start_session()
        await rig.driver.user_says("mera account balance kitna hai", language="en")
        assert rig.command("language_changed") == {"language": "Hindi"}
        await rig.driver.user_says("credit card block karna hai mujhe", language="en")
        assert len(_stt(rig)) == 2
        await rig.driver.user_says("show me my last payment please", language="en")
        assert _stt(rig)[-1][1][0] == "en"


async def test_a_one_word_turn_does_not_move_the_call() -> None:
    """ "OK" and "ठीक" are said in every language on the page, so the tag on a
    one-word turn is no evidence of which one the customer means to speak."""
    async with demo("aura", _llm()) as rig:
        await rig.driver.start_session(init={"language": "Hindi"})
        await rig.driver.user_says("OK", language="en")
        await rig.driver.user_says("ठीक", language="hi")
        assert len(_stt(rig)) == 1
        assert "language_changed" not in rig.actions()


async def test_a_short_turn_moves_the_call_only_after_another_like_it() -> None:
    """A bilingual customer drops "okay thank you" into a Hindi call without
    meaning to leave Hindi; two short turns in a row in English mean it. A turn
    in the call's own language between them starts the count again."""
    async with demo("aura", _llm()) as rig:
        await rig.driver.start_session(init={"language": "Hindi"})
        await rig.driver.user_says("okay thank you", language="en")
        await rig.driver.user_says("मेरा बैलेंस कितना है", language="hi")
        await rig.driver.user_says("okay sure", language="en")
        assert "language_changed" not in rig.actions()
        await rig.driver.user_says("in English please", language="en")
        assert rig.command("language_changed") == {"language": "English"}


async def test_asking_for_a_language_moves_the_call_and_the_same_turn_answers_in_it() -> None:
    """ "Can you talk in Tamil?" is said in Hindi, so the language heard cannot
    move the call; the tool does — voice, recognizer, prompt and the page's chip —
    and the answer to that very question is in Tamil."""
    llm = ScriptedGemini(
        {
            "क्या आप तमिल में बात कर सकती हैं": [
                call("switch_language", request={"language": "Tamil"}),
                reply("சரி, தமிழில் பேசலாம்."),
            ],
            "मेरा बैलेंस कितना है": [reply("திரையில் பாருங்கள்.")],
            "என் கணக்கில் எவ்வளவு இருக்கிறது": [reply("திரையில் பாருங்கள்.")],
        }
    )
    async with demo("aura", llm) as rig:
        await rig.driver.start_session(init={"language": "Hindi"})
        turn = await rig.driver.user_says("क्या आप तमिल में बात कर सकती हैं", language="hi")
        check_turn(rig, turn)
        assert [u.text for u in turn.units] == ["சரி, தமிழில் பேசலாம்."]
        assert rig.command("language_changed") == {"language": "Tamil"}
        model, languages = _stt(rig)[-1]
        assert model == "likhita" and languages[0] == "ta" and "hi" in languages
        check_voice_pair(rig, voice=SOUTH_VOICE, language="ta")
        assert "speak Tamil, written in Tamil script" in _tool_results(llm)

        # Still asking in Hindi: the language they asked for holds.
        await rig.driver.user_says("मेरा बैलेंस कितना है", language="hi")
        assert _stt(rig)[-1][1][0] == "ta"
        assert "You SPEAK in Tamil" in llm.captured_system_instructions[-1]

        # Once they have spoken it, the call follows them again.
        await rig.driver.user_says("என் கணக்கில் எவ்வளவு இருக்கிறது", language="ta")
        await rig.driver.user_says("मेरा बैलेंस कितना है", language="hi")
        assert _stt(rig)[-1][1][0] == "hi"


async def test_asking_for_odia_and_back_changes_the_recognizer() -> None:
    """Odia is heard by the one-language recognizer, so asking for it names that
    model — leaving it out would keep ``likhita``, which refuses Odia — and asking
    for Hindi brings ``likhita`` back."""
    llm = ScriptedGemini(
        {
            "Can we talk in Odia?": [
                call("switch_language", request={"language": "Odia"}),
                reply("ହଁ, କୁହନ୍ତୁ।"),
            ],
            "ହିନ୍ଦୀରେ କୁହନ୍ତୁ": [
                call("switch_language", request={"language": "Hindi"}),
                reply("जी, बताइए।"),
            ],
        }
    )
    async with demo("aura", llm) as rig:
        await rig.driver.start_session()
        await rig.driver.user_says("Can we talk in Odia?", language="en")
        assert _stt(rig)[-1] == ("audira", ("or",))
        await rig.driver.user_says("ହିନ୍ଦୀରେ କୁହନ୍ତୁ", language="or")
        model, languages = _stt(rig)[-1]
        assert model == "likhita" and languages[0] == "hi"


@pytest.mark.parametrize("language", _LANG_BY_NAME)
def test_the_prompt_names_every_language_in_every_language(language: LanguageName) -> None:
    prompt = _system_instruction(language)
    assert f"THE LANGUAGES YOU SPEAK: {', '.join(_LANG_BY_NAME)}." in prompt


async def test_a_turn_in_the_calls_own_language_configures_nothing() -> None:
    async with demo("aura", _llm()) as rig:
        await rig.driver.start_session()
        await rig.driver.user_says("and my last payment?", language="en")
        assert len(_stt(rig)) == 1
        assert "language_changed" not in rig.actions()


async def test_a_face_the_brain_does_not_know_is_still_aria() -> None:
    """A page cached from before Aria changed faces sends ``avatar: tara``. The
    brain does not know that key any more, and answers as Aria — her name, her
    voice — rather than refusing the call."""
    async with demo("aura", _llm()) as rig:
        greeting = await rig.driver.start_session(init={"avatar": "tara"})
        check_greeting(rig, greeting)
        assert greeting is not None and greeting.text == _GREETING["English"]
        check_voice_pair(rig, voice=VOICE, language=LANGUAGE)


async def test_the_man_on_the_page_is_rohan_in_every_language() -> None:
    """``?avatar=rohan`` puts the man in the tile, and the brain answers as him:
    his own written opener in masculine grammar, and his one voice on both legs —
    Tamil included, which Aria hands to another voice."""
    async with demo("aura", _llm()) as rig:
        greeting = await rig.driver.start_session(init={"avatar": "rohan", "language": "Hindi"})
        check_greeting(rig, greeting)
        assert greeting is not None and greeting.text == _GREETING_ROHAN["Hindi"]
        check_voice_pair(rig, voice="aurivox-1/rohan", language="hi")
    async with demo("aura", _llm()) as rig:
        greeting = await rig.driver.start_session(init={"avatar": "rohan", "language": "Tamil"})
        assert greeting is not None and greeting.text == _GREETING_ROHAN["Tamil"]
        check_voice_pair(rig, voice="aurivox-1/rohan", language="ta")


async def test_a_page_cached_with_the_mans_old_face_gets_rohan() -> None:
    """A page cached from before the man's seat changed faces sends ``avatar:
    tushar``; he is still a man on that page, so Rohan answers, not Aria."""
    async with demo("aura", _llm()) as rig:
        greeting = await rig.driver.start_session(init={"avatar": "tushar"})
        assert greeting is not None and greeting.text == _GREETING_ROHAN["English"]
        check_voice_pair(rig, voice="aurivox-1/rohan", language=LANGUAGE)


async def test_narrating_a_help_video_drives_the_screen() -> None:
    """One line, and the clip goes up under it: the line and the call are one
    response, and the turn ends with it — the step list follows the video by
    itself, so there is nothing left to say. A step is pointed at on a later
    question, again with its line. The ``start_sec`` is the one the console seeks
    to, so it has to survive as an int rather than the model's string."""
    async with demo("aura", _llm()) as rig:
        await rig.driver.start_session()

        turn = await rig.driver.user_says("How do I add a payee?")
        check_turn(rig, turn, units=1)
        assert rig.actions() == ["play_help_video"], rig.actions()

        turn = await rig.driver.user_says("Which step is that?")
        check_turn(rig, turn, units=1)

        assert rig.actions() == ["play_help_video", "highlight_step"], rig.actions()
        video = rig.command("play_help_video")
        assert video["video_id"] == "add-payee"
        assert video["start_sec"] == 12
        assert rig.command("highlight_step")["index"] == 1


async def test_what_he_did_on_screen_is_named_and_the_screen_itself_is_never_dumped() -> None:
    """A gesture is named in the context; the screen it produced is not.

    A production call appended the whole browser snapshot on every change, each
    copy prefixed *authoritative* and none of them dated, and the model streamed
    one to the customer as speech instead of answering from it. There is now
    nothing to stream: the browser sends ``article_opened``, and the context gets
    one line saying he opened an article and to go read the screen. Both halves
    are asserted — a note carrying the article id would be the old dump again,
    arriving one fact at a time."""
    llm = _llm()
    async with demo("aura", llm) as rig:
        await rig.driver.start_session()
        before = len(rig.driver.ui_commands)

        await rig.driver.send_ui_event("article_opened", {"article_id": "block-card"})
        turn = await rig.driver.user_says("What am I looking at?")
        check_turn(rig, turn, units=1)
        assert len(rig.driver.ui_commands) == before, "a gesture drove the screen"

    context = _context_text(llm)
    assert "opened a help article themselves" in context
    assert "get_screen_context" in context
    assert "block-card" not in context, "the change note is carrying the screen"
    assert "CURRENT SCREEN STATE" not in context, "the screen dump is back"


async def test_a_tool_aimed_at_a_screen_he_moved_is_refused_until_it_is_read() -> None:
    """The version gate, which is what makes read-don't-remember enforceable.

    Prompt discipline is a request; a model that skips the read is seeking in a clip
    that is no longer the one on screen. So the tool refuses instead of acting, and
    the refusal is retriable: read, then act. The scripted model here does exactly
    the wrong thing first. The seek is not marked, so the refusal reaches the model
    with the customer's next message; the read is, so it and the retried seek
    share that next turn.

    The other half is that the brain's own dispatches must *not* trip it. That
    used to need a flag, because the browser echoed every command back as a
    snapshot indistinguishable from the customer moving the screen himself. Now it
    needs nothing: a dispatch is not a gesture, so the browser sends no event for
    one, and the two ``seek_video`` calls the brain makes below cost the model no
    hop at all."""
    llm = ScriptedGemini(
        {
            "Show me how to add a payee.": reply_and_call(
                "Here you go.", "play_help_video", video_id="add-payee"
            ),
            "Start from the beginning.": reply_and_call("Sure.", "seek_video", start_sec=0),
            # Stale — he has moved since, and the model skips the read.
            "Go back a bit.": reply_and_call("Sure.", "seek_video", start_sec=12),
            "It didn't move.": [
                call("get_screen_context"),
                reply_and_call("Back a bit now.", "seek_video", start_sec=12),
            ],
        }
    )
    async with demo("aura", llm) as rig:
        await rig.driver.start_session()

        await rig.driver.user_says("Show me how to add a payee.")

        # The screen moved, but the brain moved it — so this costs no read.
        await rig.driver.user_says("Start from the beginning.")
        assert rig.command("seek_video")["start_sec"] == 0
        assert not _seek_refused(llm), "the brain's own dispatch bumped the version"

        # Now the customer navigates away himself.
        await rig.driver.send_ui_event("article_opened", {"article_id": "block-card"})
        await rig.driver.user_says("Go back a bit.")
        assert _seeks(rig) == [0], "a stale seek moved the clip"

        # The refusal rides the next request; the read continues that turn, and
        # the seek after it goes through.
        turn = await rig.driver.user_says("It didn't move.")
        check_turn(rig, turn, units=1)
        assert _seeks(rig) == [0, 12], _seeks(rig)

    assert _seek_refused(llm)


def _seeks(rig: Any) -> list[int]:
    return [
        c["payload"]["start_sec"] for c in rig.driver.ui_commands if c["command"] == "seek_video"
    ]


def _seek_refused(llm: ScriptedGemini) -> bool:
    return "the screen moved since you last read it" in _tool_results(llm)


async def test_the_signin_goes_up_and_the_turn_finishes_without_it() -> None:
    """The turn completes with the sign-in still untouched on screen.

    This is the whole point of the shape. The old tool awaited the browser, which
    meant the customer sat mic-muted for as long as they took to read a sheet —
    gagged precisely while being asked to act. Now the tool announces and returns:
    the customer keeps the floor, keeps the call, and can answer the sheet in a
    minute or not at all."""
    llm = _llm()
    async with demo("aura", llm) as rig:
        await rig.driver.start_session()

        turn = await rig.driver.user_says("What's my balance?")
        check_turn(rig, turn, units=1)

        assert rig.actions() == ["open_auth"], rig.actions()
        assert _auth_nonce(rig)

        # One more turn, so the turn above's tool results are in the context being
        # asserted: the sign-in is not marked, so its result is first carried by the
        # request the customer's next message makes.
        await rig.driver.user_says("Anything else I should know?")

    results = _tool_results(llm)
    assert "the customer is NOT signed in yet" in results
    # Nothing was minted. The result talks *about* an authenticated_context — it is
    # telling the model to wait for one — but no token exists, because the customer
    # has not signed in and the brain is the only thing that can sign.
    assert not _HANDED_OVER.search(results)


async def test_signing_in_hands_the_model_a_token_it_could_not_have_written() -> None:
    """The browser reports the sign-in, and the handle appears in the *context*.

    The brain — not the model — mints it, in ``_complete_auth``, on the browser's
    report that the customer completed a real on-screen authorisation. That is the
    property the whole design rests on: one path mints one, and it does not run
    through the model. What the model gets is an opaque string it was handed, in a
    line of context describing what the customer did."""
    llm = _llm()
    async with demo("aura", llm) as rig:
        await rig.driver.start_session()
        await rig.driver.user_says("What's my balance?")

        await rig.driver.send_ui_event("auth_completed", {"nonce": _auth_nonce(rig)})
        # `send_ui_event` returns once the frame is sent, not once `on_rtvi` has
        # run it (it takes no floor, so there is nothing to await) — give the
        # append a beat before the next turn's prompt is built.
        await asyncio.sleep(0.1)

        turn = await rig.driver.user_says("Anything else I should know?")
        check_turn(rig, turn, units=1)

    context = _context_text(llm)
    assert "authorised the secure sign-in" in context
    assert _HANDED_OVER.search(context)


async def test_a_dismissed_signin_tells_the_model_so_instead_of_stalling() -> None:
    """The customer closing the sheet is an answer, and it reaches the model.

    Nothing is waiting on it any more, so the failure this guards is quieter than
    the old one: not a bot muted for ninety seconds, but a bot that goes on
    believing a sign-in is pending and asks the customer to authorise a sheet that
    is no longer there."""
    llm = _llm()
    async with demo("aura", llm) as rig:
        await rig.driver.start_session()
        await rig.driver.user_says("What's my balance?")

        await rig.driver.send_ui_event("auth_cancelled", {"nonce": _auth_nonce(rig)})
        await asyncio.sleep(0.1)

        turn = await rig.driver.user_says("Anything else I should know?")
        check_turn(rig, turn, units=1)

    context = _context_text(llm)
    assert "closed the secure sign-in without signing in" in context
    assert not _HANDED_OVER.search(context)


async def test_a_forged_token_is_refused_and_the_model_is_sent_back_a_step() -> None:
    """The must-happen-before edge, exercised by skipping it.

    With nothing blocking, a model is perfectly able to call ``get_account_balance``
    the moment it sees the sign-in go up, filling in a plausible-looking token. The
    handle is what stops it: the parameter is mandatory, the brain checks it against
    the one this session minted — before the sign-in, none — and a forgery earns an
    error naming the step that has not happened. The failure path *is* the enforcement — so it is asserted as
    a completed, speaking turn, not merely as a status string. The balance read is
    marked ``@needs_result_now``, so the refusal comes back inside the same turn and
    the model's second line answers from it."""
    llm = _llm()
    async with demo("aura", llm) as rig:
        await rig.driver.start_session()
        await rig.driver.user_says("What's my balance?")

        turn = await rig.driver.user_says("Just tell me the number.")
        check_turn(rig, turn, units=2)

    results = _tool_results(llm)
    refusal = "the customer is not signed in, so this is refused"
    assert refusal in results.lower()
    assert "call show_auth_popup()" in results.lower()
    # No balance leaked past the guard.
    assert "balance" not in results.lower().split(refusal)[1]


async def test_the_calculator_figure_is_answered_in_the_same_turn() -> None:
    """The calculator is the one screen tool whose result the model has to say.

    It is marked ``@needs_result_now``, so the line that goes out with it is
    followed in the same turn by the figure it computed — the customer asked for a
    number, and a turn that ended on "let me work that out" would leave them
    waiting for one until they spoke again. The second request carries the
    brain's own maths, not anything the model supplied."""
    llm = ScriptedGemini(
        {
            "What's the EMI on ten lakh?": [
                reply_and_call(
                    "Let me work that out.",
                    "run_calculator",
                    request={"kind": "emi", "principal": 1_000_000},
                ),
                reply("About twenty thousand a month, indicative."),
            ],
        }
    )
    async with demo("aura", llm) as rig:
        await rig.driver.start_session()

        turn = await rig.driver.user_says("What's the EMI on ten lakh?")
        check_turn(rig, turn, units=2)
        assert rig.actions() == ["run_calculator"], rig.actions()

    assert "calculator is on screen" in _tool_results(llm)


async def test_a_silent_call_ends_in_a_line_of_arias_own() -> None:
    """The prompt has the model speak with every call; this is the turn where it
    did not. The article still opens, the brain says one written line in the same
    single request, and the line never reaches the context, which holds only the
    model's own words."""
    llm = ScriptedGemini(
        {
            "Where's my interest certificate?": call(
                "open_article", article_id="interest-certificate"
            ),
            "Thanks.": reply("You're welcome."),
        }
    )
    async with demo("aura", llm) as rig:
        await rig.driver.start_session()

        turn = await rig.driver.user_says("Where's my interest certificate?")
        check_turn(rig, turn, units=1)
        (line,) = (u.text for u in turn.units)
        assert line in PHRASES[Language.EN]["shown"], line
        assert rig.actions() == ["open_article"], rig.actions()
        assert len(llm.captured_contents) == 1, "a silent turn asked the model again"

        await rig.driver.user_says("Thanks.")
        spoken = " ".join(
            part.text or ""
            for content in llm.captured_contents[-1]
            if content.role == "model"
            for part in content.parts or []
        )
        assert line not in spoken, f"Aria's line {line!r} reached the context"


async def test_the_idle_window_reaches_the_wire() -> None:
    """Aria asks Voqalize to tell her when the customer goes quiet.

    Idle detection is off unless a brain asks for it, and without it the three
    tests below could never happen in a real call: a tap is answered on the next
    idle stimulus, and a session that gets no idle stimulus never answers one."""
    async with demo("aura", _llm()) as rig:
        await rig.driver.start_session()

    configs = [r.config for r in rig.driver.requests if isinstance(r, ConfigureFrame)]
    timeouts = [c.idle.timeout_ms for c in configs if c.idle is not None]
    assert timeouts == [_IDLE_MS], configs


async def test_a_tap_is_answered_on_the_next_idle() -> None:
    """The dead stop this closes: the customer taps *Authorise* and hears nothing.

    A tap arrives on ``on_rtvi``, which cannot speak — a click must never put the
    assistant's voice over the person clicking — and appending a line of context
    starts no turn. So the customer's answer sits unremarked until they say
    something, and a customer who has just answered on screen has no reason to.
    ``on_user_idle`` is the one stimulus that means the floor is genuinely free,
    and it is where Aria says what the tap earned."""
    llm = _llm()
    async with demo("aura", llm) as rig:
        await rig.driver.start_session()
        await rig.driver.user_says("What's my balance?")

        await rig.driver.send_ui_event("auth_completed", {"nonce": _auth_nonce(rig)})
        await asyncio.sleep(0.1)

        # The customer says nothing at all from here on.
        turn = await rig.driver.user_idle(level=1, idle_ms=_IDLE_MS)
        check_turn(rig, turn, units=1)

    # She is answering the tap, not a sentence: the newest thing in the context is
    # the note the tap wrote, and it carries the token she was handed.
    context = _context_text(llm)
    assert "authorised the secure sign-in" in context
    assert _HANDED_OVER.search(context)


async def test_a_quiet_customer_with_nothing_pending_is_left_alone() -> None:
    """Silence is the default, and it is what makes the hook safe to arm.

    A customer thinking is not a customer to be prompted. Aria takes the floor on
    an idle tick only when the screen owes them a reply — every other tick she
    says nothing, however many times Voqalize raises one."""
    async with demo("aura", _llm()) as rig:
        await rig.driver.start_session()
        await rig.driver.user_says("What's my balance?")

        for level in (1, 2, 3):
            turn = await rig.driver.user_idle(level=level, idle_ms=_IDLE_MS, timeout=1.0)
            assert turn.units == [], f"level {level} spoke: {[u.text for u in turn.units]}"


async def test_answering_out_loud_settles_the_debt() -> None:
    """A tap the customer then talks over is already answered.

    The reply to a spoken turn is the reply to whatever they last did on screen —
    the note is right there in the same context — so raising it again on the next
    idle would have Aria announce the sign-in twice."""
    async with demo("aura", _llm()) as rig:
        await rig.driver.start_session()
        await rig.driver.user_says("What's my balance?")

        await rig.driver.send_ui_event("auth_completed", {"nonce": _auth_nonce(rig)})
        await asyncio.sleep(0.1)

        turn = await rig.driver.user_says("Anything else I should know?")
        check_turn(rig, turn, units=1)

        idle = await rig.driver.user_idle(level=1, idle_ms=_IDLE_MS, timeout=1.0)
        assert idle.units == [], [u.text for u in idle.units]
