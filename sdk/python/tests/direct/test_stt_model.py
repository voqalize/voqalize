"""``SttConfig.model`` and ``other_languages``: a caller who moves between languages.

A brain names a multilingual recognizer and the languages the caller may speak;
Voqalize then says, on every ``UserMessage``, which one each turn was heard in.
Both fields are read only by a Voqalize advertising ``Capability.STT_MODEL``,
and one that predates it would skip them and answer accepted, so the SDK
refuses them first rather than let the brain believe a call is multilingual
when it is not.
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
from voqalize.sdk import Brain, SpeechChunk, SpeechEnd, SpeechStart, Unsupported
from voqalize.sdk.wire import (
    Capability,
    Config,
    ConfigError,
    Language,
    SttConfig,
    TtsConfig,
)
from voqalize.sdk.wire.frames import ConfigureFrame, UserMessageFrame
from voqalize.sdk.wire.serializer import WireSerializer

SESSION_ID = "stt-model-test"

MULTI = Config(
    stt=SttConfig(model="audira-multi", language="hi", other_languages=["en"]),
    tts=TtsConfig(language="hi"),
)


class MultilingualBrain(Brain):
    """Asks for a multilingual recognizer before the greeting, and echoes back
    the language each turn was heard in."""

    def __init__(self) -> None:
        super().__init__()
        self.outcome = ""

    async def on_session_start(self, session) -> None:
        try:
            await session.configure(MULTI)
            self.outcome = f"accepted can_choose_stt_model={session.can_choose_stt_model}"
        except Unsupported as exc:
            self.outcome = f"unsupported {exc.capability}"

    async def on_user_message(self, session, msg):
        yield SpeechStart()
        yield SpeechChunk(f"{self.outcome} heard={msg.language or '-'}")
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

    assert _spoken(turn) == "accepted can_choose_stt_model=True heard=hi"
    assert _spoken(english).endswith("heard=en")
    assert [f.config for f in driver.requests] == [MULTI]


async def test_refused_here_when_voqalize_does_not_read_them() -> None:
    # An older Voqalize skips both fields and answers accepted: the call would
    # stay in one language while the brain believed it was multilingual.
    driver, server = await _open(MultilingualBrain())
    driver.capabilities.discard(Capability.STT_MODEL)
    try:
        await driver.start_session()
        turn = await driver.user_says("hello")
    finally:
        await driver.aclose()
        await server.aclose()

    assert _spoken(turn) == f"unsupported {Capability.STT_MODEL} heard=-"
    assert driver.requests == []


async def _round_trip(frame):
    ser = WireSerializer()
    return await ser.deserialize(await ser.serialize(frame))


async def test_the_fields_survive_the_wire() -> None:
    frame = ConfigureFrame(request_id=7, config=MULTI)
    back = await _round_trip(frame)
    assert isinstance(back, ConfigureFrame)
    assert back.config == MULTI
    assert back.config.stt is not None and back.config.stt.other_languages == ("en",)

    heard = await _round_trip(UserMessageFrame(turn_id=3, text="namaste", language="hi"))
    assert heard == UserMessageFrame(turn_id=3, text="namaste", language="hi")


async def test_a_language_member_goes_out_as_its_tag() -> None:
    config = Config(
        stt=SttConfig(model="audira-1-multi", language=Language.TA, other_languages=(Language.EN,)),
        tts=TtsConfig(language=Language.TA),
    )
    back = await _round_trip(ConfigureFrame(request_id=1, config=config))
    assert isinstance(back, ConfigureFrame) and back.config.stt is not None
    assert back.config.stt.other_languages == ("en",)


def test_other_languages_need_the_primary_language() -> None:
    with pytest.raises(ConfigError, match=r"stt\.other_languages is set but stt\.language is not"):
        SttConfig(model="audira-multi", other_languages=("en",))


def test_a_bare_string_is_not_a_list() -> None:
    # ("en") is "en", and iterating it would ask for the languages "e" and "n".
    with pytest.raises(ConfigError, match="takes a list"):
        SttConfig(language="hi", other_languages="en")  # pyright: ignore[reportArgumentType]


@pytest.mark.parametrize(
    "bad", [{"model": ""}, {"model": "  "}, {"language": "hi", "other_languages": ("",)}]
)
def test_empty_names_are_refused(bad: dict[str, object]) -> None:
    with pytest.raises(ConfigError, match="empty string"):
        SttConfig(**bad)  # pyright: ignore[reportArgumentType]


def test_a_model_alone_states_no_language() -> None:
    # Choosing the recognizer is not a language change, so the two-legged
    # pairing rule has nothing to say about it.
    config = Config(stt=SttConfig(model="audira"))
    assert config.stt is not None and config.stt.model == "audira"
