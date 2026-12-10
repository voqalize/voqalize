"""Every demo, one check: the voice and the language reach the wire as a pair.

The per-demo e2e files each drive their own demo's conversation. This one is the
sweep — it opens a session against **every** demo and asserts only the thing
that has broken repeatedly and that nothing else can see:

* both halves of the language landed (TTS ``language`` *and* STT ``language_hint``),
  agreeing, before the greeting audio;
* every value is one vql-speech actually serves;
* and where the *page* settles the language instead — it knows the user's
  choice before the call exists, so it rides the connect request — that the brain
  configured nothing, so one layer owns the answer rather than two.

A brain says it by calling ``session.configure`` from ``on_session_start``, which
runs before the greeting. It used to be a pair of class attributes the SDK applied
for you; those are gone, and every demo now makes the call itself — or, where the
page settles the language first, sends it with the connect request and configures
nothing.

Why this needs its own file rather than a line in each demo's tests: the failures
it catches are **silent**. A demo speaking Devanagari through the English
reference clip transcribes perfectly — the words are right and only the speaker is
wrong — so WER, logs, and every automated score stay green while the user hears
a foreign accent. And a value naming an engine that was deleted a release ago is
not a soft failure at all: it is an HTTP 403 at connect. Both have shipped to
production, from three different owners of one field. This file is the guard for
the rule that replaced them: one layer owns a demo's language, named here, and it
is checked for every demo at once, so a new demo cannot quietly opt out.

Run: ``cd demos && uv run pytest tests/test_demo_voice_contract.py``
"""

from __future__ import annotations

from collections.abc import Callable
from dataclasses import dataclass, field
from typing import Any, Literal

import pytest
from voqalize_demos.discovery import discover
from voqalize_demos.testing import ScriptedGemini, ScriptedOpenAI

from voqalize.conformance import ConformanceError
from voqalize.sdk import Brain

from ._harness import (
    check_configured_at_connect,
    check_greeting,
    check_voice_pair,
    demo,
    demo_from,
)

discover()


@dataclass(frozen=True)
class Expected:
    """One demo's declared voice/language, and the payload that resolves it.

    ``payload`` matters for the demos that pick a language per user — which is
    the whole reason the value lives in the brain and not on the agent record: one
    record holds one language, and Tamil Nadu wants Tamil while Gujarat wants
    Gujarati.

    ``at_connect`` is the other shape: the page knew the answer before the call
    existed and sent it with the connect request, so the brain configures nothing
    and the check inverts. A row states one or the other, never both — that is
    what makes "which layer owns this demo's language" a written-down answer
    rather than something read off whichever file you happen to open.

    ``provider`` names the model the demo's factory is handed, so the sweep hands
    it the matching scripted fake.
    """

    voice: str | None = None
    language: str | None = None
    at_connect: bool = False
    payload: dict[str, Any] = field(default_factory=dict)
    build: Callable[[], Brain] | None = None
    provider: Literal["gemini", "openai"] = "gemini"

    def __post_init__(self) -> None:
        stated = self.voice is not None and self.language is not None
        if stated == self.at_connect:
            raise ValueError(
                "state either the voice/language pair this demo speaks or "
                "at_connect=True, and exactly one of them"
            )


# The full demo set. Keep this table in step with ``demos/manifest.json`` — the
# test below fails if a demo is discovered and not listed here, so adding a demo
# without declaring its voice is a red suite, not a silent gap.
DEMOS: dict[str, Expected] = {
    # Javier, Agroplanet's parts adviser on www.agroplanet.cl: the store is
    # Chilean, so he opens in Spanish unless the toggle said English, and moves
    # both legs for the toggle or for English heard — javier in both. Not a
    # gallery card (the page is Agroplanet's own store). Asserted in
    # test_agroplanet_e2e.py.
    "agroplanet": Expected(voice="aurivox-1/javier", language="es-419", provider="openai"),
    # The avatar demo takes its face and locale from the connect request and
    # voices the face in its own voice, so a face and a voice are one choice.
    # This sweep sends no `init`, so what is checked here is the demo's default
    # pair: `emily`, in American English. The picked case, and the docs page's
    # surface, are asserted in test_avatar_e2e.py.
    "avatar": Expected(voice="aurivox-1/emily", language="en-US"),
    # Aria takes the language from the connect request's ``init`` and configures
    # both legs from it, so the brain still owns the answer — nothing in the
    # payload ⇒ English. The per-user case is asserted below.
    "aura": Expected(voice="aurivox-1/ananya", language="en"),
    # Javier, Cannon Home's guide on cannonhome.cl, opens in Spanish (the
    # store's language) unless the page's toggle said English, and moves both
    # legs for the toggle or for English heard — javier in both. Not a gallery
    # card (the page is Cannon Home's own store). Asserted in
    # test_cannonhome_e2e.py.
    "cannonhome": Expected(voice="aurivox-1/javier", language="es-419", provider="openai"),
    # Javier, Clini's guide on www.clini.cl and its booking, opens in Spanish
    # (the site's language) unless the page's toggle said English, and moves
    # both legs for the toggle or for English heard — javier in both. Not a
    # gallery card (the page is Clini's own site), so it is not in manifest.json.
    # The switch is asserted in test_clini_e2e.py.
    "clini": Expected(voice="aurivox-1/javier", language="es-419", provider="openai"),
    # Javier again, as Colegio Everest's guide on colegioeverest.cl: the site
    # is Chilean, so he opens in Spanish unless the toggle said English, and
    # moves both legs for the toggle or for English heard — javier in both.
    # Asserted in test_colegioeverest_e2e.py.
    "colegioeverest": Expected(voice="aurivox-1/javier", language="es-419", provider="openai"),
    # Javier, Enveedo's guide on enveedo.com: the site is English first, so he
    # opens in English unless the toggle said Spanish or the call starts on an
    # /es/ page, and moves both legs for the toggle or for Spanish heard —
    # javier in both. Asserted in test_enveedo_e2e.py.
    "enveedo": Expected(voice="aurivox-1/javier", language="en", provider="openai"),
    # Javier, Explora's guide on explora.com and its booking site — SendPotion's
    # Javier — opens in English unless the page's toggle said Spanish, and moves
    # both legs for the toggle or for Spanish heard. Asserted in
    # test_explora_e2e.py.
    "explora": Expected(voice="aurivox-1/javier", language="en", provider="openai"),
    # Javier again, as Figurella Chile's guide on figurella.cl: the site is
    # Chilean, so he opens in Spanish unless the toggle said English, and moves
    # both legs for the toggle or for English heard — javier in both. Asserted
    # in test_figurella_e2e.py.
    "figurella": Expected(voice="aurivox-1/javier", language="es-419", provider="openai"),
    # Fernhollow's front of house (fernhollow/persona.json: Emily, the `emily`
    # avatar and her voice): English only, on every landing page. Asserted in
    # test_fernhollow_e2e.py, which reads the persona file.
    "fernhollow": Expected(voice="aurivox-1/emily", language="en"),
    "forge": Expected(voice="aurivox-1/emily", language="en"),
    "interview_bot": Expected(voice="aurivox-1/emily", language="en"),
    # Aria on karnatakadigital.in opens in English and moves both legs to Kannada
    # when the visitor asks or speaks it — one woman in two languages, so the
    # voice stays meera. Not a gallery card (the page is KDEM's own site), so it
    # is not in manifest.json. The switch is asserted in test_kdem_e2e.py.
    "kdem": Expected(voice="aurivox-1/meera", language="en"),
    # Ananya greets a walk-in at a branch totem in English, and moves both legs
    # when the customer asks for another language. No single female voice speaks
    # all eleven Indian languages, so the voice follows the language: ananya for
    # en/hi/bn/gu/mr/or/pa (and everything answered in Hindi), meera for
    # kn/ml/ta/te; the face stays Ananya's. The totem's own toggle can settle the
    # language before the call exists, but it sends only the *name*: the brain
    # resolves it, because the same choice also picks which hand-written greeting
    # is spoken. Those switches, and the voice for each, are asserted in
    # test_kiosk_e2e.py and test_kiosk_language.py.
    "kiosk": Expected(voice="aurivox-1/ananya", language="en"),
    # Doctor Doom, for now in Emily's voice and face (aurivox-1/emily): the
    # character's own avatar and voice replace both in one place when they land.
    # English only.
    "doom": Expected(voice="aurivox-1/emily", language="en"),
    # Docket speaks with Emily's American English voice and wears her face, in
    # the dock: a Delaware-law MSA read in US commercial-contract
    # register, where a cloned Indian-English persona was the accent of nobody in
    # the scene. English only, the language this desk is in.
    "legal": Expected(voice="aurivox-1/emily", language="en"),
    # Auric opens in the language of the enquiry form's state; nothing in the
    # payload ⇒ the Hindi default.
    "lead_qual": Expected(voice="aurivox-1/ananya", language="hi"),
    "orderdesk": Expected(voice="aurivox-1/ananya", language="hi"),
    # Javier, PC Factory's tech advisor on www.pcfactory.cl: the store is
    # Chilean, so he opens in Spanish unless the toggle said English, and moves
    # both legs for the toggle or for English heard — javier in both. Not a
    # gallery card (the page is pcFactory's own store). Asserted in
    # test_pcfactory_e2e.py.
    "pcfactory": Expected(voice="aurivox-1/javier", language="es-419", provider="openai"),
    "petwell": Expected(voice="aurivox-1/rohan", language="en"),
    # Ananya, Qween's jewellery consultant, opens a shopper's call in English and
    # moves both legs to Hindi for Hindi or Hinglish — one woman in two
    # languages, so the voice stays ananya. Asserted in test_qween_e2e.py.
    "qween": Expected(voice="aurivox-1/ananya", language="en"),
    # Sunny, Saatvik's solar advisor, opens in English unless the page's toggle
    # said Hindi, and moves both legs for the toggle or for Hindi heard — ananya
    # in both. Asserted in test_saatvik_e2e.py.
    # Priya runs a brokerage's CRM on a phone (the Flutter example app); she
    # opens in Indian English, hears Hindi too, and moves both legs into Hindi
    # when the agent does. Asserted in test_realty_crm_e2e.py.
    "realty_crm": Expected(voice="aurivox-1/priya", language="en", provider="openai"),
    "saatvik": Expected(voice="aurivox-1/ananya", language="en", provider="openai"),
    # Javier again, as Saint George's College's guide on saintgeorge.cl: the
    # site is Chilean, so he opens in Spanish unless the toggle said English,
    # and moves both legs for the toggle or for English heard — javier in both.
    # Asserted in test_saintgeorge_e2e.py.
    "saintgeorge": Expected(voice="aurivox-1/javier", language="es-419", provider="openai"),
    # Javier, SendPotion's guide on sendpotion.com and its blog, opens in
    # English unless the page's toggle said Spanish, and moves both legs for the
    # toggle or for Spanish heard — javier in both. Asserted in
    # test_sendpotion_e2e.py.
    "sendpotion": Expected(voice="aurivox-1/javier", language="en", provider="openai"),
    # Javier again, as Santander Arena's guide on santanderarena.cl: the site is
    # Chilean, so with no `lang` in the payload he opens in Spanish, and moves
    # both legs for the toggle or for English heard — javier in both. Asserted
    # in test_santanderarena_e2e.py.
    "santanderarena": Expected(voice="aurivox-1/javier", language="es-419", provider="openai"),
    # Javier again, as Ssilva's guide on ssilva.cl: the site is Chilean, so he
    # opens in Spanish unless the toggle said English, and moves both legs for
    # the toggle or for English heard. Asserted in test_ssilva_e2e.py.
    "ssilva": Expected(voice="aurivox-1/javier", language="es-419", provider="openai"),
    "servicing": Expected(voice="aurivox-1/emily", language="en"),
    "shopping": Expected(voice="aurivox-1/aditya", language="en"),
    # The patient picks sugar's language on the page, before the call exists, so
    # it rides the connect request and this brain configures nothing. What the
    # page sends is checked where it is built
    # (``demos/sugar/frontend/src/data.ts``, which builds both legs from one
    # toggle); what is checkable from here is that no brain-side default has
    # grown back beside it.
    "sugar": Expected(at_connect=True),
    "support": Expected(voice="aurivox-1/aditya", language="en"),
    "travel": Expected(voice="aurivox-1/emily", language="en"),
    "uahurtado": Expected(voice="aurivox-1/javier", language="es-419", provider="openai"),
    # Javier as Uno Salud Dental's guide on www.unosalud.cl and its booking: a
    # Chilean site, so he opens in Spanish unless the toggle said English, and
    # moves both legs for the toggle or for English heard — javier in both. Not
    # a gallery card (the page is Uno Salud's own site). Asserted in
    # test_unosalud_e2e.py.
    "unosalud": Expected(voice="aurivox-1/javier", language="es-419", provider="openai"),
    # Paynora's two demos read their character from demos/<name>/persona.json;
    # these rows name the voice outright, so a persona edit that changes it is
    # seen here (round 2, R4: the site's character became Aditya). Both open in
    # English, the default, and speak en and hi; the Hindi toggle is asserted in
    # test_payroll_site_e2e.py / test_payroll_app_e2e.py.
    "payroll_site": Expected(voice="aurivox-1/aditya", language="en", provider="openai"),
    "payroll_app": Expected(voice="aurivox-1/priya", language="en", provider="openai"),
    # Arjun, Global Bank's assistant (a fictional bank): the visitor picks English
    # or Hindi on the page's toggle and it rides `init`; with none, English. Both
    # legs move together on the toggle or set_language. The character and his
    # voice live in demos/bank/persona.json. Asserted in test_bank_e2e.py.
    "bank": Expected(voice="aurivox-1/arjun", language="en", provider="openai"),
    # Ananya, Chhatri Insurance's guide (persona.json): opens in English unless
    # the page's toggle said Hindi, and moves both legs for the toggle, for
    # set_language or for Hindi heard — ananya in both. Asserted in
    # test_insurance_e2e.py.
    "insurance": Expected(voice="aurivox-1/ananya", language="en", provider="openai"),
    # Meera, Dantika Dental's front desk (demos/dental/persona.json): the page's
    # EN / Hindi toggle rides `init.lang` and the brain configures both legs from
    # it; nothing in the payload means English. Hindi, and the toggle mid-call,
    # are asserted in test_dental_e2e.py.
    "dental": Expected(voice="aurivox-1/meera", language="en", provider="openai"),
    # Varenya University's course advisor and admissions counsellor: the
    # voice per language lives in demos/university/persona.json. With no `lang`
    # in the payload it opens in English, and moves both legs to Hindi for the
    # toggle, for Hindi heard or when asked — the same voice in both. Asserted in
    # test_university_e2e.py.
    "university": Expected(voice="aurivox-1/aditya", language="en", provider="openai"),
    # Wanderloom's trip planner (character, name and voice in
    # holidays/persona.json): English only, Kasia's voice, whatever the page
    # asks. Asserted in test_holidays_e2e.py.
    "holidays": Expected(voice="aurivox-1/kasia", language="en", provider="openai"),
    # Karthik, Kosha Homes' property guide and visit booker: the persona file
    # (demos/property/persona.json) names his voice and languages; with no `lang`
    # in the payload he opens in its default, English, and the toggle or the
    # visitor's Hindi moves both legs — karthik in both. Asserted in
    # test_property_e2e.py.
    "property": Expected(voice="aurivox-1/karthik", language="en", provider="openai"),
    # Fashio's one agent (today Riya) across its six jobs: the persona file
    # (demos/fashio/persona.json) names the voice and languages; with no `lang`
    # in the payload it opens in its default, English, and the toggle or the
    # shopper's Hindi moves both legs — the same voice in both. Asserted in
    # test_fashio_e2e.py.
    "fashio": Expected(voice="aurivox-1/riya", language="en", provider="openai"),
    # Hotel Belmonte's concierge (character, name and voice in
    # belmonte/persona.json): English only, Kasia's voice, whatever the page
    # asks. Asserted in test_belmonte_e2e.py.
    "belmonte": Expected(voice="aurivox-1/kasia", language="en", provider="openai"),
    # Sutrava's Speak-Up helpline agent (character, name and voices in
    # demos/ethics/persona.json): opens in English unless `init.lang` says Hindi,
    # and moves both legs for the toggle, set_language or Hindi heard — the same
    # voice in both. Asserted in test_ethics_e2e.py.
    "ethics": Expected(voice="aurivox-1/priya", language="en", provider="openai"),
}


def _open(name: str, expected: Expected):
    """The rig for one demo — through the umbrella's own factory where the demo
    takes the injected provider, directly where it builds its own model."""
    if expected.build is not None:
        return demo_from(name, expected.build)
    return demo(name, ScriptedOpenAI() if expected.provider == "openai" else ScriptedGemini())


def test_every_discovered_demo_has_a_row() -> None:
    """A demo dropped into ``demos/`` is registered by existing; this table is not.
    Fail loudly rather than skipping the new demo's voice silently."""
    discovered = {d.name for d in discover()}
    assert discovered == set(DEMOS), (
        f"undeclared: {sorted(discovered - set(DEMOS))}; stale: {sorted(set(DEMOS) - discovered)}"
    )


@pytest.mark.parametrize("name", sorted(DEMOS))
async def test_demo_puts_a_complete_voice_pair_on_the_wire(name: str) -> None:
    """Open a real session against the demo and read the settings frames.

    This is the whole contract: the user heard *something*, and the recognizer
    and the reference clip were told the same language before they did."""
    expected = DEMOS[name]
    async with _open(name, expected) as rig:
        greeting = await rig.driver.start_session(init=expected.payload)
        check_greeting(rig, greeting)
        if expected.at_connect:
            check_configured_at_connect(rig)
            return
        assert expected.voice is not None and expected.language is not None
        check_voice_pair(rig, voice=expected.voice, language=expected.language)


async def test_a_language_in_the_payload_is_not_a_second_authority() -> None:
    """Sugar's patient picks the language, and ``init`` carries it — but only so the
    coach knows which language to *write* in. The wire was moved by the ``config``
    the page sent beside it.

    So the payload naming Hindi must not make this brain configure anything. Two
    layers both answering "which language" is how they drift: edit one and the
    coach writes Devanagari that an English reference clip reads aloud, correct on
    paper and foreign in the ear — which is exactly what shipped."""
    async with demo("sugar", ScriptedGemini()) as rig:
        await rig.driver.start_session(init={"language": "Hindi", "scenario": {}})
        check_configured_at_connect(rig)


async def test_a_per_caller_language_follows_the_enquiry_state() -> None:
    """Auric resolves the user's language from the enquiry form's state — one
    agent, nine languages, which no single agent-record field could hold."""
    async with demo("lead_qual", ScriptedGemini()) as rig:
        await rig.driver.start_session(init={"name": "Meera", "state": "Tamil Nadu"})
        check_voice_pair(rig, voice="aurivox-1/meera", language="ta")


async def test_aura_answers_in_the_language_the_page_offered() -> None:
    """The customer picks the language on Aura's page before the call exists.

    Unlike sugar — where the page sends the ``config`` itself and the brain
    configures nothing — aura sends only the *name* and the brain resolves it,
    because the same choice also has to move the prompt: a model told to speak
    Tamil while the reference clip reads English is the failure that is green in
    every log, correct on paper and wrong in the ear. One layer owns it, and it
    is this one.
    """
    async with demo("aura", ScriptedGemini()) as rig:
        await rig.driver.start_session(init={"language": "Tamil"})
        check_voice_pair(rig, voice="aurivox-1/meera", language="ta")


async def test_an_unknown_language_falls_back_rather_than_refusing() -> None:
    """A stale page against a new brain answers in English, and answers.

    The page offers a closed list, so a name outside it is a version skew rather
    than a user's choice. A demo that greets in the wrong language is
    recoverable in front of a room; one that refuses to connect is not.
    """
    async with demo("aura", ScriptedGemini()) as rig:
        await rig.driver.start_session(init={"language": "Klingon"})
        check_voice_pair(rig, voice="aurivox-1/ananya", language="en")


async def test_the_check_fails_when_a_half_is_wrong() -> None:
    """The negative control: this suite's own probe must be able to fail.

    A green check against a session that never sent the frames — or sent a
    mismatched pair — would be worse than no check, because it reads as proof. So
    assert against a real, correctly-configured session that the *wrong*
    expectation is rejected, on each half independently."""
    async with demo("legal", ScriptedGemini()) as rig:
        await rig.driver.start_session()
        # The session really is en/`aurivox-1/emily` — so each of these must raise, and
        # each is wrong in exactly one half, or a passing assertion would not say
        # which half the probe can see.
        with pytest.raises(ConformanceError, match="TTS language"):
            check_voice_pair(rig, voice="aurivox-1/emily", language="hi")
        with pytest.raises(ConformanceError, match="TTS voice"):
            check_voice_pair(rig, voice="aurivox-1/madison", language="en")
