"""Per-frame serializer round-trip: serialize(deserialize) == input."""

from __future__ import annotations

import pytest

from voqalize.sdk.wire import (
    WIRE_VERSION,
    AckConfig,
    CancelFrame,
    Capability,
    Config,
    ConfigureFrame,
    EndFrame,
    ErrorCode,
    ErrorFrame,
    FinalizeFrame,
    Frame,
    IdleConfig,
    InterruptionFrame,
    Language,
    LateConfig,
    RedialConfig,
    ResponseFrame,
    RTVIFrame,
    RTVIType,
    SessionStartFrame,
    SpeechCancelFrame,
    SpeechChunkFrame,
    SpeechEndFrame,
    SpeechStartFrame,
    SttConfig,
    TtsConfig,
    TurnStepFrame,
    UserIdleFrame,
    UserMessageFrame,
    Voice,
    WireSerializer,
)


def _frames() -> list[Frame]:
    return [
        SessionStartFrame(
            turn_id=1,
            session_id="sess-123",
            init={"greet": "hello", "n": 7, "deep": {"k": [1, 2, 3]}},
        ),
        SessionStartFrame(
            turn_id=1,
            session_id="sess-456",
            capabilities=frozenset({Capability.SPEECH_CANCEL}),
        ),
        UserMessageFrame(turn_id=4, text="hello there"),
        UserMessageFrame(turn_id=5, text="hello", language="en", confidence=0.25),
        UserMessageFrame(turn_id=6, text="hi", confidence=0.0),
        UserIdleFrame(turn_id=5, level=2, idle_ms=30000),
        InterruptionFrame(through_turn=9),
        FinalizeFrame(speech_id=3, heard_text="ok, scheduled"),
        FinalizeFrame(speech_id=4, heard_text="partial..."),
        SpeechStartFrame(speech_id=7, turn_id=4),
        SpeechChunkFrame(speech_id=7, text="hi"),
        SpeechChunkFrame(speech_id=7, text=" world"),
        SpeechEndFrame(speech_id=7),
        SpeechCancelFrame(speech_id=7),
        TurnStepFrame(
            turn_id=4,
            kind="model",
            name="gpt-6-sol",
            provider="openai",
            start_ms=12,
            duration_ms=2400,
            first_output_ms=830,
            counts={
                "input_tokens": 5123,
                "cached_input_tokens": 4096,
                "cache_write_tokens": 0,
                "output_tokens": 41,
                "reasoning_tokens": 12,
            },
        ),
        # What was not reported stays out: no first output, no counts, and a
        # zero count present is still a zero.
        TurnStepFrame(turn_id=5, kind="database", name="orders", duration_ms=7),
        TurnStepFrame(turn_id=5, kind="tool", name="ping", counts={"rows": 0}),
        RTVIFrame(
            type=RTVIType.UI_COMMAND,
            data={"command": "open_panel", "payload": {"panel": "orders"}},
            turn_id=4,
        ),
        RTVIFrame(type=RTVIType.CLIENT_MESSAGE, data={"t": "tap", "d": {"id": 3}}, id="req-1"),
        ConfigureFrame(
            request_id=1,
            config=Config(
                tts=TtsConfig(voice=Voice.AURIVOX_GAURI, language=Language.HI),
                stt=SttConfig(language=Language.HI),
                idle=IdleConfig(timeout_ms=0),
            ),
        ),
        # The legs differ on purpose: Assamese is understood, and there is no Assamese
        # clip to speak it with, so the call is spoken with the Hindi one.
        ConfigureFrame(
            request_id=2,
            config=Config(stt=SttConfig(language=Language.AS), tts=TtsConfig(language=Language.HI)),
        ),
        ConfigureFrame(request_id=3, config=Config(tts=TtsConfig(voice=Voice.AURIVOX_GAURAV))),
        # off must survive as off rather than as "unset", which is on.
        ConfigureFrame(request_id=7, config=Config(ack=AckConfig(enabled=False))),
        ConfigureFrame(request_id=8, config=Config(ack=AckConfig(enabled=True))),
        ConfigureFrame(request_id=9, config=Config(redial=RedialConfig(enabled=True))),
        ConfigureFrame(request_id=10, config=Config(redial=RedialConfig(enabled=False))),
        ConfigureFrame(request_id=11, config=Config(redial=RedialConfig())),
        ConfigureFrame(request_id=12, config=Config(late=LateConfig(enabled=False))),
        ConfigureFrame(
            request_id=13,
            config=Config(late=LateConfig(enabled=True, after_ms=20000, text="One moment.")),
        ),
        # "" goes back to Voqalize's own line, so it must survive as "" and not as unset.
        ConfigureFrame(request_id=14, config=Config(late=LateConfig(text=""))),
        ConfigureFrame(request_id=15, config=Config(late=LateConfig())),
        # patience alone, with no language on either leg — the pairing rule does
        # not apply to it, and 0 must survive as 0 rather than as "unset".
        ConfigureFrame(request_id=4, config=Config(stt=SttConfig(patience=0))),
        ConfigureFrame(request_id=5, config=Config(stt=SttConfig(patience=10))),
        ConfigureFrame(
            request_id=6,
            config=Config(
                stt=SttConfig(language=Language.TA, patience=3),
                tts=TtsConfig(language=Language.TA),
            ),
        ),
        ResponseFrame(request_id=3, accepted=True),
        ResponseFrame(request_id=4, accepted=False, detail="no recognizer for language 'sat'"),
        EndFrame(),
        CancelFrame(reason="user_left"),
        CancelFrame(),  # reason=None → empty string on wire
        ErrorFrame(code=ErrorCode.OVERLOAD, message="upstream timeout", fatal=False),
        ErrorFrame(code=ErrorCode.WIRE_VERSION, message="bad wire", fatal=True),
    ]


_FIELDS: dict[type[Frame], tuple[str, ...]] = {
    SessionStartFrame: ("turn_id", "session_id", "init", "wire_version", "capabilities"),
    UserMessageFrame: ("turn_id", "text", "language", "confidence"),
    UserIdleFrame: ("turn_id", "level", "idle_ms"),
    InterruptionFrame: ("through_turn",),
    FinalizeFrame: ("speech_id", "heard_text"),
    SpeechStartFrame: ("speech_id", "turn_id"),
    SpeechChunkFrame: ("speech_id", "text"),
    SpeechEndFrame: ("speech_id",),
    SpeechCancelFrame: ("speech_id",),
    TurnStepFrame: (
        "turn_id",
        "kind",
        "name",
        "provider",
        "start_ms",
        "duration_ms",
        "first_output_ms",
        "counts",
    ),
    RTVIFrame: ("type", "data", "id", "turn_id"),
    ConfigureFrame: ("request_id", "config"),
    ResponseFrame: ("request_id", "accepted", "detail"),
    ErrorFrame: ("code", "message", "fatal"),
    # Field-less frames round-trip to their own type and nothing more.
    EndFrame: (),
}


@pytest.mark.parametrize("frame", _frames(), ids=lambda f: type(f).__name__)
async def test_roundtrip(frame: Frame) -> None:
    ser = WireSerializer()
    payload = await ser.serialize(frame)
    assert isinstance(payload, bytes)

    out = await ser.deserialize(payload)
    assert type(out) is type(frame)

    if isinstance(frame, CancelFrame):
        # CancelFrame.reason: None on input may come back as None or "" — we
        # canonicalize "" → None on decode, so this round-trips.
        assert out.reason == frame.reason
        return

    for field in _FIELDS[type(frame)]:
        assert getattr(out, field) == getattr(frame, field), (
            f"{type(frame).__name__}.{field} differs: "
            f"{getattr(out, field)!r} != {getattr(frame, field)!r}"
        )


async def test_session_start_carries_the_wire_version() -> None:
    """The version is stamped on the session's first frame and nowhere else."""
    ser = WireSerializer()
    out = await ser.deserialize(await ser.serialize(SessionStartFrame(turn_id=1, session_id="s")))
    assert isinstance(out, SessionStartFrame)
    assert out.wire_version == WIRE_VERSION


async def test_a_capability_this_build_does_not_know_is_dropped() -> None:
    """A newer Voqalize may advertise something this SDK has no name for. It is
    one this brain cannot use, so it is dropped — refusing the session over it
    would make every capability a breaking change."""
    from voqalize.sdk.wire import _frames_pb2 as pb

    env = pb.Envelope()
    env.session_start.session_id = "s"
    env.session_start.turn_id = 1
    env.session_start.capabilities.extend([pb.CAPABILITY_SPEECH_CANCEL, 999])
    out = await WireSerializer().deserialize(env.SerializeToString())
    assert isinstance(out, SessionStartFrame)
    assert out.capabilities == frozenset({Capability.SPEECH_CANCEL})


async def test_the_redial_capability_decodes() -> None:
    from voqalize.sdk.wire import _frames_pb2 as pb

    env = pb.Envelope()
    env.session_start.session_id = "s"
    env.session_start.turn_id = 1
    env.session_start.capabilities.extend([pb.CAPABILITY_REDIAL])
    out = await WireSerializer().deserialize(env.SerializeToString())
    assert isinstance(out, SessionStartFrame)
    assert out.capabilities == frozenset({Capability.REDIAL})


async def test_no_capabilities_decodes_as_none() -> None:
    """A Voqalize that predates capabilities sends none, and that reads as the
    empty set — the brain then refuses an optional frame rather than send it into
    a skip."""
    ser = WireSerializer()
    out = await ser.deserialize(await ser.serialize(SessionStartFrame(turn_id=1, session_id="s")))
    assert isinstance(out, SessionStartFrame)
    assert out.capabilities == frozenset()


async def test_rtvi_turn_id_is_absent_when_unset() -> None:
    """``turn_id`` on the RTVI plane annotates traces. Unset means unset — it
    must not decode as turn 0, which is a turn nobody minted."""
    ser = WireSerializer()
    out = await ser.deserialize(
        await ser.serialize(RTVIFrame(type=RTVIType.SERVER_MESSAGE, data={"a": 1}))
    )
    assert isinstance(out, RTVIFrame)
    assert out.turn_id is None
    assert out.id is None


async def test_an_empty_delta_still_names_its_op() -> None:
    """A request that changes nothing is a legal no-op the far side answers — so
    the op must survive the trip even when no section is set. Encode it as a bare
    envelope and it would arrive as an unknown operation instead."""
    ser = WireSerializer()
    out = await ser.deserialize(await ser.serialize(ConfigureFrame(request_id=9)))
    assert isinstance(out, ConfigureFrame)
    assert out.config == Config()


async def test_an_unset_section_stays_unset() -> None:
    """Unset means *leave it alone*, and there is no value that says so — an
    IdleConfig that decoded as ``timeout_ms=0`` would disable idle detection on
    every request that never mentioned it."""
    ser = WireSerializer()
    out = await ser.deserialize(
        await ser.serialize(
            ConfigureFrame(request_id=9, config=Config(tts=TtsConfig(voice=Voice.AURIVOX_GAURI)))
        )
    )
    assert isinstance(out, ConfigureFrame)
    assert out.config.idle is None
    assert out.config.ack is None
    assert out.config.stt is None
    assert out.config.tts is not None
    assert out.config.tts.language is None


async def test_a_user_message_without_confidence_has_none() -> None:
    """No opinion is not zero confidence: a message from a recognizer that
    gave none, or from a runtime that predates the field, decodes as None."""
    ser = WireSerializer()
    out = await ser.deserialize(await ser.serialize(UserMessageFrame(turn_id=4, text="hi")))
    assert isinstance(out, UserMessageFrame)
    assert out.confidence is None
