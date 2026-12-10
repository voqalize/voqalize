"""The frame vocabulary carried over the wire.

These are the Python representations; the protobuf encoding lives next door in
``_frames_pb2.py`` and is plumbed by ``serializer.py``. Brains deal in these
dataclasses, never in protobuf objects.

**Pipecat-free.** Every frame is a plain ``@dataclass`` rooted at the local
:class:`Frame` marker, so the SDK carries no pipecat dependency. Only protobuf
``Envelope`` bytes cross the wire; Python class identity never does.

The wire has two planes. The voice plane — turns, speech units, what the user
heard, the control leg — is Voqalize's own. The RTVI plane is a tunnel:
:class:`RTVIFrame` carries one whitelisted pipecat RTVI message verbatim.

Every identifier lives on the frame that mints or names it. Nothing rides
alongside.
"""

from __future__ import annotations

from dataclasses import dataclass, field
from enum import StrEnum
from typing import Any

# The wire version this build speaks. The runtime stamps it on the session's first
# frame and a brain that speaks a different one refuses the session — see
# :meth:`voqalize.sdk.brain._BrainAdapter._start`. The rule for when it moves is
# in frames.proto.
WIRE_VERSION = 3


class Frame:
    """Marker base for every wire frame."""


class ErrorCode(StrEnum):
    """What kind of error an :class:`ErrorFrame` or a rejected
    :class:`ResponseFrame` reports.

    ``UNSUPPORTED_VOICE``, ``UNSUPPORTED_LANGUAGE``, ``UNSUPPORTED_MODEL`` and
    ``INVALID_REQUEST`` are the caller's mistakes: something the brain asked for that cannot be served,
    and that asking differently fixes. ``UNSUPPORTED_FIELD`` means the request
    carried a field this Voqalize does not read: the SDK is newer than the
    runtime, and nothing applied. ``INTERNAL`` is Voqalize's own fault.
    ``UNKNOWN`` is never sent: it is what a code this build does not know reads
    as, so a code added after this SDK shipped is not mistaken for any of the
    others.
    """

    PROTOCOL = "protocol"
    WIRE_VERSION = "wire_version"
    REJECTED = "rejected"
    OVERLOAD = "overload"
    INTERNAL = "internal"
    UNSUPPORTED_VOICE = "unsupported_voice"
    UNSUPPORTED_LANGUAGE = "unsupported_language"
    INVALID_REQUEST = "invalid_request"
    UNSUPPORTED_MODEL = "unsupported_model"
    UNSUPPORTED_FIELD = "unsupported_field"
    UNKNOWN = "unknown"


class RTVIType(StrEnum):
    """The RTVI message types that cross the wire, by their RTVI names.

    A type absent here does not cross in either direction. ``bot-*`` and
    ``llm-*`` are the runtime's own assertions about the media and the model,
    and a brain must not be able to forge them.
    """

    SERVER_MESSAGE = "server-message"
    SERVER_RESPONSE = "server-response"
    ERROR_RESPONSE = "error-response"
    UI_COMMAND = "ui-command"
    UI_JOB_GROUP = "ui-job-group"

    CLIENT_MESSAGE = "client-message"
    SEND_TEXT = "send-text"
    UI_EVENT = "ui-event"
    UI_SNAPSHOT = "ui-snapshot"
    UI_CANCEL_JOB_GROUP = "ui-cancel-job-group"


#: RTVI types a brain may send. The app is the only end that originates the
#: others, and the runtime rejects one arriving from a brain.
RTVI_TO_APP = frozenset(
    {
        RTVIType.SERVER_MESSAGE,
        RTVIType.SERVER_RESPONSE,
        RTVIType.ERROR_RESPONSE,
        RTVIType.UI_COMMAND,
        RTVIType.UI_JOB_GROUP,
    }
)

#: RTVI types a brain may receive.
RTVI_TO_BRAIN = frozenset(
    {
        RTVIType.CLIENT_MESSAGE,
        RTVIType.SEND_TEXT,
        RTVIType.UI_EVENT,
        RTVIType.UI_SNAPSHOT,
        RTVIType.UI_CANCEL_JOB_GROUP,
    }
)


class Capability(StrEnum):
    """Something Voqalize does beyond the wire version's baseline, advertised on
    :class:`SessionStartFrame`.

    Deprecated, and frozen: no capability is added. Every Voqalize advertises
    the ones below, which released SDKs check before sending. A newer field is
    found out by sending it: Voqalize refuses a request carrying a field it does
    not read with :attr:`ErrorCode.UNSUPPORTED_FIELD`.
    """

    #: Voqalize honours :class:`SpeechCancelFrame`.
    SPEECH_CANCEL = "speech_cancel"

    #: Voqalize reads a voice or language given as a string — a voice id such
    #: as ``"aurivox-1/ananya"``, a BCP-47 tag such as ``"en-IN"`` — rather than
    #: only the :class:`Voice` and :class:`Language` catalogs.
    STRING_CONFIG = "string_config"

    #: Voqalize records :class:`TurnStepFrame`.
    TURN_STEPS = "turn_steps"

    #: Voqalize honours :class:`RedialConfig`.
    REDIAL = "redial"

    #: Voqalize honours :class:`LateConfig`.
    LATE = "late"


# ─── Voqalize → Brain ────────────────────────────────────────────────────────────


@dataclass
class SessionStartFrame(Frame):
    """First frame of a session, and the session's first turn. ``init`` is
    opaque customer init data; ``capabilities`` is what this Voqalize honours
    beyond the wire version's baseline. A capability this build does not know is
    dropped on decode rather than refused."""

    session_id: str = ""
    turn_id: int = 0
    init: dict[str, Any] = field(default_factory=dict)
    wire_version: int = WIRE_VERSION
    capabilities: frozenset[Capability] = frozenset()


@dataclass
class UserMessageFrame(Frame):
    """A committed user stimulus, on a turn of its own. Text-only today."""

    turn_id: int = 0
    text: str = ""
    #: The BCP-47 tag the recognizer heard this utterance in; empty when unknown.
    language: str = ""
    #: How sure the recognizer is that this is the caller speaking clearly to
    #: the call, 0 to 1; None when it gave no opinion.
    confidence: float | None = None


@dataclass
class UserIdleFrame(Frame):
    """The user went silent past the idle timeout and the runtime handed the
    brain the floor to re-engage. ``level`` counts consecutive escalations
    without intervening speech (1 = first nudge); ``idle_ms`` is the silence
    elapsed when it fired."""

    turn_id: int = 0
    level: int = 1
    idle_ms: int = 0


@dataclass
class InterruptionFrame(Frame):
    """The barge-in watermark: everything through ``through_turn`` is dead, so
    the brain stops generating for it. Monotone and unacknowledged — a brain
    that misses one is corrected by the next."""

    through_turn: int = 0


@dataclass
class FinalizeFrame(Frame):
    """What the user actually heard of one speech unit — never a cross-unit
    concatenation.

    ``heard_text`` is a verbatim prefix of the text this unit generated, which is
    why the frame carries nothing else: equal means it played out, shorter means
    it was cut off, and the brain is the end that holds the other half of the
    comparison. :class:`voqalize.sdk.Finalize` makes it for you.
    """

    speech_id: int = 0
    heard_text: str = ""


# ─── Brain → Voqalize ────────────────────────────────────────────────────────────


@dataclass
class SpeechStartFrame(Frame):
    """Opens one speech unit and binds it to the turn it answers."""

    speech_id: int = 0
    turn_id: int = 0


@dataclass
class SpeechChunkFrame(Frame):
    """One chunk of text within a speech unit."""

    speech_id: int = 0
    text: str = ""


@dataclass
class SpeechEndFrame(Frame):
    """Closes one speech unit."""

    speech_id: int = 0


@dataclass
class SpeechCancelFrame(Frame):
    """Stops one speech unit now and closes it in place of its
    :class:`SpeechEndFrame`. Nothing is acknowledged: the unit's
    :class:`FinalizeFrame` is the answer, carrying what the user heard before the
    cut. The turn stays open. Honoured only when the session advertised
    :attr:`Capability.SPEECH_CANCEL`."""

    speech_id: int = 0


@dataclass
class TurnStepFrame(Frame):
    """One piece of work the brain did for a turn — a model call, a tool, a
    query — sent when it ends and never acknowledged. A turn is every step that
    names it. ``kind`` and the keys of ``counts`` are open words, documented in
    the wire reference; a count that was not reported is absent, not zero. Facts
    about the work, never its content, and counts, never prices. Recorded only
    when the session advertised :attr:`Capability.TURN_STEPS`."""

    turn_id: int = 0
    kind: str = ""
    name: str = ""
    provider: str = ""
    start_ms: int = 0
    duration_ms: int = 0
    first_output_ms: int | None = None
    counts: dict[str, int] = field(default_factory=lambda: dict[str, int]())


# ─── The control leg ──────────────────────────────────────────────────────────
#
# One request out, exactly one response back. ``request_id`` names that pair and
# nothing else.
#
# The surface is deliberately narrow — voice and language, and nothing else. The
# recognizer's thresholds are not settable from here; they keep the runtime's own
# defaults. A knob is far easier to add than to take back.


class Voice(StrEnum):
    """A fixed catalog of the voices a session can speak in.

    Superseded by naming the voice as a string — its id, such as
    ``"aurivox-1/ananya"`` — which reaches every voice the speech tier serves,
    including those added after this SDK shipped. The catalog still works and
    is still understood by every Voqalize, but it no longer grows and it will
    be removed. Each member's value is the same string.

    The value is the voice's Aurivox-1 id, and that id is what goes on the
    wire, so naming a member needs a Voqalize that advertises
    :attr:`Capability.STRING_CONFIG`, as a string does. An id's prefix names
    the speech model and its version — there is no separate model field, here
    or on the wire. 0.17.0 renamed every ``OMNIVOICE_<NAME>`` member to
    ``AURIVOX_<NAME>``; the older ``omnivoice/<name>`` ids still work but may
    stop working from 15 December 2026.

    Which languages a voice speaks is not written down here. A cloned persona
    speaks the languages it has reference clips for; a voice whose accent comes
    from its checkpoint speaks only what that checkpoint was trained on. The
    speech tier publishes that per voice and the runtime reads it at boot, so a
    pairing the voice cannot speak is refused at connect or by a rejected
    :class:`ResponseFrame` — never from a stale copy of the roster kept here.
    """

    #: Retired 2026-11-30, kept for old brains: the speech tier serves it as
    #: emily in English, ananya in hi, bn, gu, mr, or and pa, meera in ta, te,
    #: kn and ml. Name one of those instead.
    AURIVOX_GAURI = "aurivox-1/gauri"
    #: Retired 2026-11-30, kept for old brains: the speech tier serves it as
    #: aditya, and rohan in ml and or. Name one of those instead.
    AURIVOX_GAURAV = "aurivox-1/gaurav"
    #: Retired 2026-11-30, kept for old brains: the speech tier serves it as
    #: aditya, and rohan in ml and or. Name one of those instead.
    AURIVOX_GAUTAM = "aurivox-1/gautam"
    #: Retired 2026-11-30, kept for old brains: the speech tier serves it as
    #: emily in English, ananya in hi, bn, gu, mr, or and pa, meera in ta, te,
    #: kn and ml. Name one of those instead.
    AURIVOX_GAYATRI = "aurivox-1/gayatri"
    #: Female, American English. The voice of the character Emily Carter.
    AURIVOX_EMILY = "aurivox-1/emily"
    #: Female, American English. The voice of the character Jasmine Brooks.
    AURIVOX_JASMINE = "aurivox-1/jasmine"
    #: Female, American English. The voice of the character Sofia Ramirez.
    AURIVOX_SOFIA = "aurivox-1/sofia"
    #: Female, American English. The voice of the character Madison Hayes.
    AURIVOX_MADISON = "aurivox-1/madison"
    #: Female, American English. The voice of the character Aaliyah Johnson.
    AURIVOX_AALIYAH = "aurivox-1/aaliyah"
    #: Male, American English. The voice of the character Ryan Mitchell.
    AURIVOX_RYAN = "aurivox-1/ryan"
    #: Male, American English. The voice of the character Marcus Williams.
    AURIVOX_MARCUS = "aurivox-1/marcus"
    #: Male, American English. The voice of the character Daniel Reyes.
    AURIVOX_DANIEL = "aurivox-1/daniel"
    #: Male, American English. The voice of the character Tyler Morgan.
    AURIVOX_TYLER = "aurivox-1/tyler"
    #: Male, American English. The voice of the character Jordan Ellis.
    AURIVOX_JORDAN = "aurivox-1/jordan"
    #: Female, European-accented English. The voice of the character Freya Lindqvist.
    AURIVOX_FREYA = "aurivox-1/freya"
    #: Female, European-accented English. The voice of the character Chiara Romano.
    AURIVOX_CHIARA = "aurivox-1/chiara"
    #: Female, European-accented English. The voice of the character Élodie Martin.
    AURIVOX_ELODIE = "aurivox-1/elodie"
    #: Female, British English. The voice of the character Amara Mensah.
    AURIVOX_AMARA = "aurivox-1/amara"
    #: Female, European-accented English. The voice of the character Kasia Nowak.
    AURIVOX_KASIA = "aurivox-1/kasia"
    #: Male, European-accented English. The voice of the character Lukas Becker.
    AURIVOX_LUKAS = "aurivox-1/lukas"
    #: Male, neutral Latin American accent, in English and Spanish, and Brazilian
    #: Portuguese (``pt``). The voice of the character Javier Morales.
    AURIVOX_JAVIER = "aurivox-1/javier"
    #: Male, British English. The voice of the character Oliver Bennett.
    AURIVOX_OLIVERBENNETT = "aurivox-1/oliverbennett"
    #: Male, British English. The voice of the character Samuel Adeyemi.
    AURIVOX_SAMUEL = "aurivox-1/samuel"
    #: Male, European-accented English. The voice of the character Andrei Popescu.
    AURIVOX_ANDREI = "aurivox-1/andrei"
    #: Female, Indian English. The voice of the character Ananya Sharma.
    AURIVOX_ANANYA = "aurivox-1/ananya"
    #: Female, Indian English. The voice of the character Meera Iyer.
    AURIVOX_MEERA = "aurivox-1/meera"
    #: Female, Indian English. The voice of the character Priya Nair.
    AURIVOX_PRIYA = "aurivox-1/priya"
    #: Female, Indian English. The voice of the character Riya Kapoor.
    AURIVOX_RIYA = "aurivox-1/riya"
    #: Female, Indian English. The voice of the character Kavya Reddy.
    AURIVOX_KAVYA = "aurivox-1/kavya"
    #: Male, Indian English. The voice of the character Arjun Mehta.
    AURIVOX_ARJUN = "aurivox-1/arjun"
    #: Male, Indian English. The voice of the character Karthik Rao.
    AURIVOX_KARTHIK = "aurivox-1/karthik"
    #: Male, Indian English. The voice of the character Rohan Malhotra.
    AURIVOX_ROHAN = "aurivox-1/rohan"
    #: Male, Indian English. The voice of the character Aditya Verma.
    AURIVOX_ADITYA = "aurivox-1/aditya"
    #: Male, Indian English. The voice of the character Nikhil Joshi.
    AURIVOX_NIKHIL = "aurivox-1/nikhil"


class Language(StrEnum):
    """A fixed catalog of the languages a session can be conducted in.

    Superseded by naming the language as a BCP-47 tag string, such as ``"ta"``
    or ``"en-IN"``. The catalog still works and is still understood by every
    Voqalize, but it no longer grows and it will be removed. Each member's
    value is the same tag.

    The value is the code the speech tier wants. It is ISO 639-1 where a
    two-letter code exists and 639-3 where none does — six of these have no
    two-letter code, so the set is not uniform and the *name* is the language,
    not the code.

    Enumerated rather than free strings so a language we do not serve cannot be
    named at all. It used to be nameable, and an unserved one fell back to the
    English recognizer instead of failing.
    """

    EN = "en"
    AS = "as"
    BN = "bn"
    BRX = "brx"
    DOI = "doi"
    GU = "gu"
    HI = "hi"
    KN = "kn"
    KOK = "kok"
    KS = "ks"
    MAI = "mai"
    ML = "ml"
    MNI = "mni"
    MR = "mr"
    NE = "ne"
    OR = "or"
    PA = "pa"
    SA = "sa"
    SAT = "sat"
    SD = "sd"
    TA = "ta"
    TE = "te"
    UR = "ur"


class ConfigError(ValueError):
    """A configuration the runtime would refuse, refused here instead.

    Raised where the brain wrote it rather than one round trip later, because a
    rejected request costs a turn to find out about.
    """


def _check_named(where: str, value: str | None) -> None:
    # Whether the speech tier serves a voice or speaks a language is its own
    # answer, and comes back as a rejected Response. All that is decidable here
    # is that something was named at all: an empty string would read as unset
    # at one end and as a name at the other.
    if value is not None and not value.strip():
        raise ConfigError(
            f"{where} is an empty string. Leave it as None to keep the current "
            f"setting, or name one."
        )


@dataclass(frozen=True)
class TtsConfig:
    """How the session speaks. Applies to the next speech unit, never
    mid-utterance.

    ``language`` is the language the voice reads in, and not every voice reads
    every language — see :class:`Voice`. Which voice speaks what is the speech
    tier's business and it moves as voices are added, so a pairing it cannot
    speak comes back as a rejected :class:`ResponseFrame` saying which
    languages that voice does speak, rather than being refused here from a
    stale copy of the roster.

    Each takes a string — ``voice="aurivox-1/ananya"``, ``language="hi"`` — or
    a member of the older :class:`Voice` and :class:`Language` catalogs. A
    string, or a :class:`Voice` member (sent as its id), needs a Voqalize that
    advertises :attr:`Capability.STRING_CONFIG`; a :class:`Language` member is
    understood by every one.
    """

    voice: Voice | str | None = None
    language: Language | str | None = None

    def __post_init__(self) -> None:
        _check_named("tts.voice", self.voice)
        _check_named("tts.language", self.language)


#: The bounds of :attr:`SttConfig.patience`. The scale is the contract; what a
#: step of it is worth in silence belongs to the speech tier and moves with it.
PATIENCE_MIN = 0
PATIENCE_MAX = 10


@dataclass(frozen=True)
class SttConfig:
    """How the session listens.

    ``languages`` is every language the caller may speak, the primary one
    first, as BCP-47 tag strings such as ``"ta"`` (or members of the older
    :class:`Language` catalog)::

        SttConfig(languages=["ta"])                                 # one language
        SttConfig(model="audira-multi", languages=["hi", "en"])    # a caller who switches

    The primary language is the one a short opening turn is heard in, and the
    one Voqalize's own acknowledgements are spoken in. ``languages`` and
    ``model`` apply once the open turn commits, never mid-utterance.
    ``patience`` applies immediately, to the pause already in progress.
    """

    #: Deprecated: use ``languages``. ``language="ta"`` is ``languages=["ta"]``.
    #: Once built, it reads as the primary language, the first of ``languages``;
    #: given with ``languages``, it must be that first one.
    language: Language | str | None = None

    #: Which recognizer model listens. ``"audira"`` hears one language and is
    #: the default. ``"audira-multi"`` hears every one in ``languages`` and
    #: decides for each turn which was spoken. A bare name floats to the newest version; ``"audira-1"`` and
    #: ``"audira-1-multi"`` stay on version 1. The catalog lists the models
    #: served, and one Voqalize does not serve is refused with
    #: :attr:`ErrorCode.UNSUPPORTED_MODEL`.
    model: str | None = None

    #: Every language the caller may speak, the primary one first. More than one
    #: needs a multilingual model. A request that names languages replaces the
    #: whole list. An Indic language pairs with English and with other Indic
    #: languages only.
    languages: tuple[Language | str, ...] = ()

    #: How long the recognizer waits through a pause it is not sure about before
    #: deciding the caller has finished, from ``PATIENCE_MIN`` to
    #: ``PATIENCE_MAX``. Higher waits longer: ``0`` will sometimes cut a slow
    #: speaker off mid-thought; ``10`` lets a caller finish a sentence they are
    #: still assembling. Left unset, the deployment's own calibration applies.
    #:
    #: It is a scale, not a duration, and nothing between here and the
    #: recognizer converts it to one. What that scale is worth in milliseconds
    #: depends on how the recognizer segments audio, which is re-tuned without a
    #: wire release — so a brain that wants "wait longer for this caller" says
    #: exactly that and keeps saying it correctly.
    patience: int | None = None

    def __post_init__(self) -> None:
        _check_named("stt.language", self.language)
        if isinstance(self.languages, str):
            raise ConfigError(
                f"stt.languages is the string {self.languages!r}; it takes a list "
                f"of languages, such as ({self.languages!r},)."
            )
        # Frozen, but a list is the natural thing to pass; keep a tuple so the
        # config stays hashable and cannot be changed behind the request.
        object.__setattr__(self, "languages", tuple(self.languages))
        for each in self.languages:
            _check_named("stt.languages", each)
        # One setting, two spellings: keep both filled, so a config built
        # either way, and the one read back off the wire, compare equal.
        if self.language is None:
            if self.languages:
                object.__setattr__(self, "language", self.languages[0])
        elif not self.languages:
            object.__setattr__(self, "languages", (self.language,))
        elif self.languages[0] != self.language:
            raise ConfigError(
                f"stt.language is {self.language!r} but stt.languages starts with "
                f"{self.languages[0]!r}. stt.language is the deprecated spelling of the "
                f"primary language, the first of stt.languages: give stt.languages alone."
            )
        _check_named("stt.model", self.model)
        if self.patience is None:
            return
        if not PATIENCE_MIN <= self.patience <= PATIENCE_MAX:
            raise ConfigError(
                f"stt.patience is {self.patience}, outside the range {PATIENCE_MIN} to {PATIENCE_MAX}. "
                f"It is a scale, not a duration in milliseconds or frames: "
                f"{PATIENCE_MIN} answers as soon as it can and {PATIENCE_MAX} waits "
                f"longest. Unset takes the deployment's calibration, which is 3."
            )


@dataclass(frozen=True)
class IdleConfig:
    """When the brain gets the floor back. ``timeout_ms == 0`` disables idle
    detection."""

    timeout_ms: int | None = None


@dataclass(frozen=True)
class AckConfig:
    """Whether Voqalize acknowledges the caller while the brain thinks: a short
    line such as "Let me check." or "Sure.", said when the caller's turn ends
    and before the brain's reply begins, chosen from what the caller said. It is
    said only in the languages Voqalize has a vocabulary for.

    On unless a session turns it off. A brain that opens its replies with its
    own acknowledgement should set ``enabled=False``, or the caller hears two.
    A change applies from the next turn."""

    enabled: bool | None = None


@dataclass(frozen=True)
class RedialConfig:
    """Whether the call survives the brain's socket dropping.

    On, Voqalize redials the brain's URL when the socket fails with no close
    frame or closes with 1001, 1011, 1012, 1013, 1014 or an unassigned code.
    :class:`EndFrame`, and any other close (1000, a protocol or policy code,
    3000-4999), still ends the call. Voqalize opens the new socket exactly as it
    opened the first: the same session
    id, init and parameters. Nothing says it is a redial. The brain tells a new
    call from a rejoined one by the session id, from state it keeps itself, and
    every turn it had not answered is sent again in order.

    Off by default, because a brain that keeps a session in the memory of one
    connection takes a redial for a new call. Turn it on only when what a
    session needs is stored under its id, somewhere every instance behind the
    URL can read it. It applies at once, to the next drop, and only on a
    Voqalize that advertises :attr:`Capability.REDIAL`."""

    enabled: bool | None = None


@dataclass(frozen=True)
class LateConfig:
    """What Voqalize says when the brain is slow to answer a turn.

    A caller's turn that has produced no audio after ``after_ms`` hears
    Voqalize's own line ("Sorry — that's taking longer than I expected." in the
    voice's language), and the brain is not told. Your answer, when it comes,
    plays after it as usual. Voqalize keeps it rare whatever is set here: once a
    turn at most, never for a turn it read as owing no answer (a noise, a nod, a
    goodbye), and not again within a couple of minutes of the last one.

    Turn it off, or raise ``after_ms``, if your brain sometimes stays quiet on
    purpose or takes long over a turn as a matter of course; set ``text`` for
    your own words. ``text`` is spoken as given, whatever language the session
    is speaking, so a brain that changes language changes it too.

    At session creation, unset is on, 15000 ms and Voqalize's own line. In a
    mid-call request, unset leaves a field alone, and ``text=""`` goes back to
    Voqalize's own line. ``after_ms`` runs from 5000 to 120000 and ``text`` to
    200 characters; outside them the request is rejected. Applies from the next
    turn, only on a Voqalize that advertises :attr:`Capability.LATE`."""

    enabled: bool | None = None
    after_ms: int | None = None
    text: str | None = None


@dataclass(frozen=True)
class Config:
    """One configuration, in optional sections.

    The same shape ``sessions.connect`` accepts immediately before the call
    starts. The agent record does not store it; that record holds the brain URL
    and a recording default.

    At session creation, unset means *take Voqalize's default*. In a mid-call
    request, unset means *leave it alone*. A section left ``None`` is untouched;
    a field left ``None`` inside a section it is present in is untouched too.

    Both legs carry their own language, and that is not duplication. Fewer
    languages can be spoken than understood, so understanding Assamese while
    speaking with the Hindi clip is a real configuration and needs two fields to
    say. The guard is therefore not that they agree, it is that you **stated
    both**::

        Config(
            stt=SttConfig(language=Language.AS),   # listen in Assamese
            tts=TtsConfig(language=Language.HI),   # speak with the Hindi clip
        )

    Naming a language on one leg and not the other raises :class:`ConfigError`.
    Changing only the voice touches no language field and is unaffected.
    """

    tts: TtsConfig | None = None
    stt: SttConfig | None = None
    idle: IdleConfig | None = None
    ack: AckConfig | None = None
    redial: RedialConfig | None = None
    late: LateConfig | None = None

    def __post_init__(self) -> None:
        spoken = self.tts.language if self.tts is not None else None
        # stt.language is the primary language however the config was built.
        heard = self.stt.language if self.stt is not None else None
        if (spoken is None) != (heard is None):
            named, missing = ("tts", "stt") if spoken is not None else ("stt", "tts")
            raise ConfigError(
                f"This configuration sets {named}.language but not {missing}.language. "
                f"A language has two legs — the recognizer and the recorded speaker — "
                f"and moving one without the other is silent: the words stay right and "
                f"only the voice is wrong. Set both, even when they differ."
            )


@dataclass
class ConfigureFrame(Frame):
    """Override the session's configuration mid-call. Brain → Voqalize.

    The session already starts from the configuration supplied at connect,
    resolved over Voqalize's defaults. This request may change it at any time.
    """

    request_id: int = 0
    config: Config = field(default_factory=Config)


@dataclass
class ResponseFrame(Frame):
    """Voqalize's answer to one request. ``detail`` is empty on acceptance.

    ``code`` says why a request was rejected, by kind. It is ``None`` on
    acceptance, and from a Voqalize that predates it.
    """

    request_id: int = 0
    accepted: bool = True
    detail: str = ""
    code: ErrorCode | None = None


#: Every frame that carries a request. Each has a ``request_id``, and exactly one
#: :class:`ResponseFrame` names it back.
ConfigureRequest = ConfigureFrame


# ─── The RTVI plane ───────────────────────────────────────────────────────────


@dataclass
class RTVIFrame(Frame):
    """One RTVI message, tunnelled. ``data`` is the RTVI payload and travels
    opaque; ``id`` is RTVI's own correlation id, present on requests and the
    responses that name them.

    ``turn_id`` annotates traces only. The brain may set it on what it sends;
    the runtime never sets it inbound and never passes it on to the app.
    """

    type: RTVIType = RTVIType.SERVER_MESSAGE
    data: Any = None
    id: str | None = None
    turn_id: int | None = None


# ─── Lifecycle ────────────────────────────────────────────────────────────────


@dataclass
class EndFrame(Frame):
    """Graceful end-of-session. Rides the bulk lane, draining behind data."""


@dataclass
class CancelFrame(Frame):
    """Abrupt session cancel."""

    reason: str | None = None


@dataclass
class ErrorFrame(Frame):
    """Non-fatal or fatal error surfaced to the peer. The SDK emits this on
    bulk-lane overflow as a drop-newest congestion signal."""

    code: ErrorCode = ErrorCode.INTERNAL
    message: str = ""
    fatal: bool = False


# ─── Lane routing ─────────────────────────────────────────────────────────────
#
# Two orthogonal questions. **Priority** is about ordering: the priority lane
# carries session control that must bypass queued data, and nothing on it has an
# ordering relationship with what it overtakes. **Droppability** is about
# backpressure: only the two unbounded flows — speech chunks and the RTVI
# tunnel — are shed when a lane fills. Everything else is bounded by turns taken
# and units spoken, so it is queued however deep the backlog runs.
#
# ``End`` is on neither list: it rides the bulk lane in order, so a session tears
# down only after its queued data drains.

_PRIORITY_FRAMES: tuple[type, ...] = (SessionStartFrame, InterruptionFrame, CancelFrame)

_DROPPABLE_FRAMES: tuple[type, ...] = (SpeechChunkFrame, RTVIFrame)


def is_priority(frame: Frame) -> bool:
    """True for frames that ride the priority lane, ahead of queued data."""
    return isinstance(frame, _PRIORITY_FRAMES)


def is_droppable(frame: Frame) -> bool:
    """True for frames a full bulk lane may shed."""
    return isinstance(frame, _DROPPABLE_FRAMES)


# ─── Registry (used by the serializer's completeness check) ───────────────────

WIRE_FRAME_CLASSES: tuple[type[Frame], ...] = (
    SessionStartFrame,
    UserMessageFrame,
    UserIdleFrame,
    InterruptionFrame,
    FinalizeFrame,
    SpeechStartFrame,
    SpeechChunkFrame,
    SpeechEndFrame,
    SpeechCancelFrame,
    TurnStepFrame,
    ConfigureFrame,
    ResponseFrame,
    RTVIFrame,
    EndFrame,
    CancelFrame,
    ErrorFrame,
)
