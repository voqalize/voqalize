"""``SttConfig.model`` and ``languages``: a caller who moves between languages.

A brain names a multilingual recognizer and every language the caller may
speak, the primary one first; Voqalize then says, on every ``UserMessage``,
which one each turn was heard in. ``languages`` is the only field the SDK sends
for them: ``language`` is its deprecated spelling, read as a list of one.
"""

from __future__ import annotations

import pytest

from voqalize.conformance import (
    BrainServer,
    DirectConnection,
    VoqalizeDriver,
    generate_keypair,
    mint_voqalize_token,
)
from voqalize.sdk import Brain, SpeechChunk, SpeechEnd, SpeechStart
from voqalize.sdk.wire import (
    Config,
    ConfigError,
    ErrorCode,
    Language,
    SttConfig,
    TtsConfig,
)
from voqalize.sdk.wire import _frames_pb2 as pb
from voqalize.sdk.wire.frames import ConfigureFrame, UserMessageFrame
from voqalize.sdk.wire.serializer import WireSerializer, _dec_configure, _enc_configure

SESSION_ID = "stt-model-test"

MULTI = Config(
    stt=SttConfig(model="audira-multi", languages=["hi", "en"]),
    tts=TtsConfig(language="hi"),
)


class MultilingualBrain(Brain):
    """Asks for a multilingual recognizer before the greeting, and echoes back
    the language each turn was heard in."""

    async def on_session_start(self, session) -> None:
        await session.configure(MULTI)

    async def on_user_message(self, session, msg):
        yield SpeechStart()
        yield SpeechChunk(f"heard={msg.language or '-'}")
        yield SpeechEnd()


async def _open(brain: Brain) -> tuple[VoqalizeDriver, BrainServer]:
    keypair = generate_keypair()
    server = BrainServer(lambda: brain, host="127.0.0.1", port=0, public_keys=keypair.public_pem)
    port = await server.start()
    token = mint_voqalize_token(
        private_key_pem=keypair.private_pem, session_id=SESSION_ID, agent_id="stt-model"
    )
    driver = VoqalizeDriver(
        DirectConnection(f"ws://127.0.0.1:{port}", SESSION_ID, token=token),
        session_id=SESSION_ID,
        default_timeout=10.0,
    )
    await driver.open()
    return driver, server


def _spoken(turn) -> str:
    return "".join(text for unit in turn.units for text in unit.texts)


async def test_the_model_and_languages_reach_voqalize_and_each_turn_says_its_language() -> None:
    driver, server = await _open(MultilingualBrain())
    try:
        await driver.start_session()
        turn = await driver.user_says("haan, balance batao", language="hi")
        english = await driver.user_says("and my last payment?", language="en")
    finally:
        await driver.aclose()
        await server.aclose()

    assert _spoken(turn) == "heard=hi"
    assert _spoken(english) == "heard=en"
    assert [f.config for f in driver.requests] == [MULTI]


async def _round_trip(frame):
    ser = WireSerializer()
    return await ser.deserialize(await ser.serialize(frame))


def _stt_on_the_wire(config: Config) -> pb.SttConfig:
    env = pb.Envelope()
    _enc_configure(ConfigureFrame(request_id=1, config=config), env)
    return env.request.configure.stt


async def test_the_fields_survive_the_wire() -> None:
    back = await _round_trip(ConfigureFrame(request_id=7, config=MULTI))
    assert isinstance(back, ConfigureFrame)
    assert back.config == MULTI
    assert back.config.stt is not None and back.config.stt.languages == ("hi", "en")

    heard = await _round_trip(UserMessageFrame(turn_id=3, text="namaste", language="hi"))
    assert heard == UserMessageFrame(turn_id=3, text="namaste", language="hi")


def test_only_languages_goes_out() -> None:
    # The single-language fields are deprecated on the wire; the SDK never
    # writes them, whichever spelling the brain used.
    for stt in (
        SttConfig(language=Language.TA),
        SttConfig(language="ta"),
        SttConfig(languages=["ta"]),
    ):
        m = _stt_on_the_wire(Config(stt=stt, tts=TtsConfig(language="ta")))
        assert list(m.languages) == ["ta"]
        assert not m.HasField("language") and not m.HasField("language_tag")


def test_a_brain_on_an_older_sdk_is_read_as_a_list_of_one() -> None:
    # The conformance driver decodes what a brain sends; an older SDK names one
    # language in a deprecated field.
    for old in (pb.SttConfig(language_tag="ta"), pb.SttConfig(language=pb.LANGUAGE_TA)):
        req = pb.Request(request_id=1)
        req.configure.stt.CopyFrom(old)
        req.configure.tts.language_tag = "ta"
        frame = _dec_configure(req)
        assert frame.config.stt is not None
        assert frame.config.stt.languages == ("ta",)


def test_language_is_the_primary_one() -> None:
    assert SttConfig(language="hi").languages == ("hi",)
    assert SttConfig(languages=["hi", "en"]).language == "hi"
    assert SttConfig(language="hi", languages=["hi", "en"]) == SttConfig(languages=["hi", "en"])
    with pytest.raises(ConfigError, match=r"stt\.languages starts with 'en'"):
        SttConfig(language="hi", languages=("en", "hi"))


def test_the_list_pairs_with_the_spoken_language() -> None:
    with pytest.raises(ConfigError, match=r"sets stt\.language but not tts\.language"):
        Config(stt=SttConfig(model="audira-multi", languages=("hi", "en")))


def test_a_bare_string_is_not_a_list() -> None:
    # ("en") is "en", and iterating it would ask for the languages "e" and "n".
    with pytest.raises(ConfigError, match="takes a list"):
        SttConfig(languages="hi")  # pyright: ignore[reportArgumentType]


@pytest.mark.parametrize("bad", [{"model": ""}, {"model": "  "}, {"languages": ("hi", "")}])
def test_empty_names_are_refused(bad: dict[str, object]) -> None:
    with pytest.raises(ConfigError, match="empty string"):
        SttConfig(**bad)  # pyright: ignore[reportArgumentType]


def test_a_model_alone_states_no_language() -> None:
    # Choosing the recognizer is not a language change, so the two-legged
    # pairing rule has nothing to say about it.
    config = Config(stt=SttConfig(model="audira"))
    assert config.stt is not None and config.stt.model == "audira" and config.stt.languages == ()


def test_a_field_newer_than_voqalize_has_its_own_code() -> None:
    assert ErrorCode.UNSUPPORTED_FIELD == "unsupported_field"
    assert pb.ERROR_CODE_UNSUPPORTED_FIELD == 10
