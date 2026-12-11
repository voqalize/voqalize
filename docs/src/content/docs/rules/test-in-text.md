---
title: Test in text, then dial
description: Drive your brain in text with the SDK's VoqalizeDriver, put a negative control on every check, assert on what the model was sent, wait 0.1 s after a page event, then make one real call.
---

Test every change in text, with `VoqalizeDriver` from `voqalize.conformance`, before you dial. Give each check a negative control, assert on what your model was sent rather than only on what it said, and finish with one real call.

**Why:** Offline suites pass things that live calls fail, so a green run is evidence only if the probe could have failed. A check on a reply can pass because the model happened to say the right thing, while the brain never told it about the click. Checks that sit on one side of a property (the cart is shown, the line was said) pass for the wrong reason unless a second run shows them failing when the property is absent. A live call is still where a call that passed offline turns out to fail, and the gap becomes the next scenario.

**How to apply:**

- Host your real brain with `brain_server` and drive it with `VoqalizeDriver`. It signs a real brain-connection token, so verification runs for real. Inject a fake model that records every request.
- Assert on what the model was sent: the history, notes and tool results it saw. That is the contract your brain keeps with the model.
- Give every probe a negative control: a second run, with the cause removed, that must fail the same assertion.
- After `send_ui_event`, wait 0.1 s with `asyncio.sleep`. `on_rtvi` takes no floor and opens no turn, so the driver has nothing to await.
- Check heard truth with `barge_in`. See [History is what the user heard](/rules/history-is-heard/).
- Then make one real call, because the text driver cannot hear the network, the microphone or the voice. Dial the call to verify, and when it fails where the suite passed, add that scenario.

```python
import asyncio

from voqalize.conformance import (
    DirectConnection, VoqalizeDriver, brain_server, generate_keypair, mint_voqalize_token,
)
from voqalize.sdk import Brain, RTVIMessage, Session, SpeechChunk, SpeechEnd, SpeechStart, UserMessage


class FakeModel:
    """Stands in for the model: records exactly what it was sent."""

    def __init__(self) -> None:
        self.sent: list[list[str]] = []

    async def reply(self, lines: list[str]) -> str:
        self.sent.append(list(lines))
        return "Done."


class Cart(Brain):
    def __init__(self, model: FakeModel) -> None:
        self.model = model
        self.lines: list[str] = []

    async def on_rtvi(self, session: Session, msg: RTVIMessage) -> None:
        if msg.data.get("event") == "row_removed":
            self.lines.append("The user removed the row " + msg.data["payload"]["row"] + ".")

    async def on_user_message(self, session: Session, msg: UserMessage):
        self.lines.append("User: " + msg.text)
        text = await self.model.reply(self.lines)
        yield SpeechStart()
        yield SpeechChunk(text)
        yield SpeechEnd()


async def run(remove_row: bool) -> list[list[str]]:
    model = FakeModel()
    keypair = generate_keypair()
    async with brain_server(lambda: Cart(model), public_keys=keypair.public_pem) as server:
        token = mint_voqalize_token(private_key_pem=keypair.private_pem, session_id="s1", agent_id="agent_test")
        driver = VoqalizeDriver(DirectConnection(server.url, "s1", token=token), session_id="s1", default_timeout=10.0)
        await driver.open()
        await driver.start_session()
        if remove_row:
            await driver.send_ui_event("row_removed", {"row": "li3"})
            await asyncio.sleep(0.1)  # on_rtvi takes no floor, so there is nothing to await
        turn = await driver.user_says("What is in my cart?")
        assert turn.completed
        await driver.end_session()
        await driver.aclose()
    return model.sent


async def test_the_model_is_told_about_the_click() -> None:
    sent = await run(remove_row=True)
    assert any("removed the row li3" in line for line in sent[-1])


async def test_negative_control() -> None:
    # Without the event, the same probe must find nothing. If it still passed,
    # the check above would prove nothing.
    sent = await run(remove_row=False)
    assert not any("removed the row li3" in line for line in sent[-1])
```

The fake model here keeps the example small. With `OpenAIBrain`, hand it a client that answers from a script and keeps every request it receives, and assert on those requests the same way.

Related: [History is what the user heard](/rules/history-is-heard/) · [Survive a cancelled turn](/rules/cancel-safe/) · [Health first](/rules/health-first/) · [Test the brain](/build/testing/) · [Reading a call back](/operate/reading-a-call/)
