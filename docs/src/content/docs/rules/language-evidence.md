---
title: Switch language only on evidence
description: Change the call's language only after whole turns heard in it; short turns keep the call's language, noise can be heard as another one, and a region tag such as es-419 matches only a voice that lists it.
---

Do not switch the call's language on one reading. Wait for a full turn, or for the same new language on two turns in a row, and when you are unsure, ask. Set voice and language together, on both legs.

**Why:** In one demo call, noise heard as English switched the call to Kannada. Short turns are the weak spot: a one-word "haan" says little about the language, so a multilingual recognizer hears a very short turn in the language the call is already on unless it is sure of another. Mixed speech is the other: Hindi with English words in it can arrive in Latin letters and tagged `en`, and a brain that trusts the tag moves a Hindi call into English. Switching is also expensive when wrong, since the voice changes and the user has to ask for the old one back. Spanish has a second hazard. A voice speaks Spanish as a locale such as `es-419`, and for voices a region tag matches only a voice that lists that exact locale: `es-AR` is refused for a voice that lists only `es-419`, while a bare `es` matches any Spanish locale the voice has.

**How to apply:**

- For English and [the languages of India a multilingual model hears](/reference/catalog/#recognizer-models), use `audira-multi` with the languages the caller may speak. Each `UserMessage.language` is then the BCP-47 tag most of that turn was heard in. It is empty when the recognizer did not say, and it can be a language you did not list.
- For any other language, no model follows the caller: `audira` hears one language at a time. Listen in one, and switch when the caller asks for another.
- Compare by the part before the hyphen, so `es-419` and `es` are the same language.
- Before you leave Hindi for English, look at the words: "mera order kahan hai" is Hindi, whatever the tag says.
- Ignore the tag on short turns. Switch when a substantial turn, or two turns in a row, come in the new language.
- Switch with `session.configure` and both legs, TTS and STT, in one `Config`. Await it, so a refusal (`RequestRejected`) reaches your code.
- Ask the catalog which locales a voice lists. Send a bare code unless you need a region the voice lists.

```python
import re

from openai import AsyncOpenAI
from voqalize.sdk import Session, UserMessage
from voqalize.sdk.openai import OpenAIBrain
from voqalize.sdk.wire import Config, SttConfig, TtsConfig

VOICE = "aurivox-1/aditya"  # speaks both languages below
MIN_WORDS = 4
HINDI_WORDS = {"hai", "hain", "nahi", "kya", "kahan", "mera", "mujhe", "aap", "haan", "chahiye"}


def both_legs(language: str, other: str) -> Config:
    return Config(
        stt=SttConfig(model="audira-multi", languages=[language, other]),
        tts=TtsConfig(language=language, voice=VOICE),
    )


def heard_in(msg: UserMessage) -> str:
    tag = msg.language.split("-")[0]
    if tag == "en" and HINDI_WORDS & set(re.findall(r"[a-z]+", msg.text.lower())):
        return "hi"  # Hindi in Latin letters
    return tag


class Desk(OpenAIBrain):
    def __init__(self) -> None:
        super().__init__(
            client=AsyncOpenAI(),
            model="gpt-6.1-terra",
            reasoning="medium",
            system_instruction="You help with orders. Answer in the caller's language, briefly.",
        )
        self._language = "en"
        self._candidate = ""

    async def on_session_start(self, session: Session) -> None:
        await session.configure(both_legs("en", "hi"))

    async def on_user_message(self, session: Session, msg: UserMessage):
        heard = heard_in(msg)
        if heard in ("en", "hi") and heard != self._language and len(msg.text.split()) >= MIN_WORDS:
            if self._candidate == heard:  # the second whole turn in the new language
                await session.configure(both_legs(heard, "hi" if heard == "en" else "en"))
                self._language, self._candidate = heard, ""
            else:
                self._candidate = heard
        elif heard == self._language:
            self._candidate = ""
        async for event in super().on_user_message(session, msg):
            yield event
```

The first turn in the new language is answered in the old one. That is the price of not switching on noise. A caller who asks for a language outright is evidence enough: switch at once.

Related: [Write for the ear](/rules/write-for-the-ear/) · [Voice and language](/build/voice-and-language/#a-caller-who-switches-languages) · [Catalog](/reference/catalog/)
