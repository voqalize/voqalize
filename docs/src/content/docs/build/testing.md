---
title: Test the brain
description: "Test a brain without a microphone: the SDK drives it over the real wire in text, you assert on what it said, heard and sent the model, and the conformance suite runs in CI."
---

You can test every change to a brain without a microphone. The SDK ships
**`voqalize.conformance`**: a fake Voqalize that speaks
[the wire](/reference/wire/). It hosts your real `Brain` on a real WebSocket,
mints a real [brain-connection token](/build/hosting/#the-brain-connection-token),
and models playout and heard-truth the way
Voqalize does — and lets you drive it in **text mode**. `user_says("…")` in, a `Turn` with
`.text` out.

That makes a voice agent testable like any other service, and it is the eval
primitive: a scenario is a conversation script plus assertions. Keep a scenario file
per use case in your repo and run it in CI.

The Go SDK ships the same harness for `go test`:
[Write the brain in Go](/build/go-sdk/#test-it). So does the Node.js SDK, for any test
runner: [Write the brain in Node.js](/build/node-sdk/#test-it).

## Set it up

```python
from voqalize.conformance import (
    DirectConnection, VoqalizeDriver, brain_server, generate_keypair, mint_voqalize_token,
)
from mybrain import MyBrain

keypair = generate_keypair()

async with brain_server(MyBrain, public_keys=keypair.public_pem) as server:
    token = mint_voqalize_token(
        private_key_pem=keypair.private_pem,
        session_id="s1", agent_id="agent_test",
    )
    driver = VoqalizeDriver(
        DirectConnection(server.url, "s1", token=token),
        session_id="s1", default_timeout=10.0,
    )
    await driver.open()
```

`brain_server` binds an ephemeral port, so tests never collide, and closes on the
way out whatever the test did. It is a *test* server — production hosting is
`run_session` in your own web framework's route (see
[Deploy the brain](/build/hosting/#a-route-voqalize-dials)); the SDK owns no server.

The brain verifies against the public half of the keypair and the driver signs with
the private half, so **token verification runs for real** rather than being switched
off.

## Drive it

| Call | Drives | Returns |
|---|---|---|
| `start_session(init={…})` | `SessionStart`, which *is* turn 1; plays out the greeting. `init` reaches the brain as `session.init`. | `Turn \| None` |
| `user_says("…")` | One user turn, played out and finalized. | `Turn` |
| `barge_in("…")` | Start a turn, let the brain speak, interrupt, finalize the cut with partial heard-truth. | `Turn` |
| `user_idle(level=1, idle_ms=30000)` | An idle trigger; plays out `on_user_idle`. | `Turn` |
| `send_ui_event(event, payload)` / `send_rtvi(type, data)` | One app→brain RTVI message, delivered to `on_rtvi`. That callback cannot speak and opens no turn, so there is nothing to wait for. | — |
| `collect_ui_commands(min_count=1)` | Waits for and returns the `ui-command` bodies the brain fired — `{"command": …, "payload": {…}}`. | `list[dict]` |
| `end_session()` / `send_cancel()` / `aclose()` | `End`, `Cancel`, teardown. | — |

## Assert on it

A `Turn` carries `.turn_id`, `.text` (everything spoken this turn), `.completed`,
`.interrupted`, `.heard` (for a barge-in: the partial the user actually heard), and
`.units` — one entry per speech unit, each with `.speech_id`, `.text`, `.spoke` and
`.ended`.

`.completed` is the most valuable single assertion — a false there usually means the
brain hung or raised.

```python
async def test_answers(driver):
    await driver.start_session()
    turn = await driver.user_says("Add two oat milks to my cart.")
    assert turn.completed
    assert "oat milk" in turn.text.lower()

    cmds = await driver.collect_ui_commands(min_count=1)
    add = next(c for c in cmds if c["command"] == "add_to_cart")
    assert add["payload"] == {"sku": "oat-milk", "qty": 2}
```

## What the driver records

The driver accumulates what the brain did, so each of these is an assertion rather
than a listening exercise. *"Did the brain switch to Hindi when asked?"* is an
assertion on `driver.requests`.

| Attribute | Holds |
|---|---|
| `ui_commands` | Every `ui-command` body the brain fired, in order. |
| `errors` | Every `Error` frame the brain sent. |
| `requests` | Every `configure_*` the brain made, in wire order. |
| `steps` | Every `TurnStep` the brain reported: each model request and tool, in wire order. |
| `cancels` | Every `SpeechCancel` the brain sent, honored or not. |
| `turns` | Every turn observed, by `turn_id`, with its speech units. |
| `capabilities` | What `SessionStart` advertises. Clear or edit it before `start_session` to play a Voqalize that predates a capability. |
| `close_code` | The code the brain closed the socket with, once it has. |

These knobs make Voqalize misbehave on purpose:

- `driver.reject[op] = "reason"` makes Voqalize refuse that configure op.
- `driver.reject_codes[op] = ErrorCode.…` names the kind of refusal, beside the reason.
- `driver.withhold.add(op)` makes it never answer that op.
- `driver.heard_on_cancel = lambda unit: unit.text[:10]` sets the heard text a
  cancelled unit is finalized with. The default is everything that arrived, so set a
  shorter prefix to play a cut mid-playout.

`user_says("…", language="hi")` sends the turn with the tag the recognizer would
report, so a language test needs no audio. `send_client_message(t, d)` sends one
`client-message` as a stock client would. `dump_conversation()` asks a brain built
to cooperate (see below) to echo its committed history; the wire never carries
that record, so this is the only way to read it.

:::tip[Determinism]
The driver *is* Voqalize, so it dictates the timing a real call can't reproduce:
exactly when a barge-in lands (`speak_delay`, `wait_for_speech`, `wait_for_complete`)
and exactly what heard-truth the brain is told (`heard_prefix=`). Use those instead
of sleeping and hoping.
:::

If the brain calls a real LLM, tests get slow and flaky for the usual reasons. Inject
a scripted fake (`brain=lambda: MyBrain(llm=FakeLLM())`) and keep one slow
test against the real model as a smoke check.

## The built-in conformance suite

Beyond your own scenarios, the harness ships a catalog (`voqalize.conformance.CATALOG`): the bar a
brain must clear to be wire-compatible. It covers the greeting, turn- and speech-id monotonicity,
bracket integrity, the barge-in watermark, heard-truth reconciliation across
multiple interruptions, action-outcome correlation, RTVI delivery, idle
re-engagement, and bad-token rejection.

```bash
# Point it at any brain that speaks the wire.
python -m voqalize.conformance --brain-url ws://127.0.0.1:8787 --private-key ./voqalize_dev.pem

# Prove the harness itself: host the bundled reference brain, run everything.
python -m voqalize.conformance --self-test
```

Add `--no-auth` instead of `--private-key` if the brain runs `allow_unverified`;
the auth scenarios are then skipped, because an unverified brain has no bad token
to reject.

Most of them need a *cooperating* brain — one that speaks a private
command grammar (`say banana`, `count slowly`) and echoes its committed state back,
which is what `voqalize.conformance.reference.ConformanceBrain` is for. Yours
doesn't, and shouldn't. The suite probes for that grammar on connect and **skips**
what can't apply, naming the reason and qualifying the verdict:

```
  [PASS] greeting                     (299 ms)
  [PASS] single_turn                  (299 ms)
  [PASS] multi_turn                   (300 ms)
  [SKIP] two_units_one_turn
  [SKIP] barge_in
  …
  [PASS] reject_bad_token             (86 ms)
  …

  M skipped: needs the reference command grammar — this brain answered the probe with its own words, which is what any real brain does

  N passed, 0 failed, M skipped — CONFORMANT on what ran (see the skips above)
```

The totals vary with the catalog, so the sample leaves them as N and M.

That is the honest result for an ordinary brain: the wire-level tier is what the
suite can prove about it, and the verdict says so rather than claiming more. Force
the probe either way with `--reference` / `--no-reference` if you need to.

`--only name1,name2` restricts the run; the exit code is 0 iff nothing **failed**
— skips don't fail a build, so this is safe in CI. Programmatically it's
`run_suite(brain_url, private_key_pem=…)` → a `Report` with `.ok`, `.passed`,
`.failed`, `.skipped`, `.summary()`.

The deep tier is worth reaching for once your own scenarios are in place: to run
it, your brain needs a test mode that answers the grammar and answers a
`client-message` named by `voqalize.conformance.CONFORMANCE_DUMP_EVENT` with its
conversation. Read
`ConformanceBrain` for the shape — the cooperation is small, and it buys you
heard-truth reconciliation across multiple interruptions.

## Practices that make a check mean something

- **Run a negative control on every check.** Break the thing the assertion guards
  (a brain that stays silent, a tool that raises) and watch the check fail. A check
  that cannot fail proves nothing.
- **Assert on what the model was sent, not only on what it said.** A model can say
  the right words from the wrong context. Wrap the client so each request is
  recorded, then assert on the history and instructions it carried:

  ```python
  from openai import AsyncOpenAI

  from voqalize.sdk.openai import OpenAIBrain


  class RecordingClient:
      """Records every request, then forwards it to the real client."""

      def __init__(self, real: AsyncOpenAI) -> None:
          self.real = real
          self.sent: list[dict] = []
          self.responses = self

      async def create(self, **kwargs):
          self.sent.append(kwargs)
          return await self.real.responses.create(**kwargs)


  class Concierge(OpenAIBrain):
      def __init__(self, client=None) -> None:
          super().__init__(
              client=client or AsyncOpenAI(),
              model="gpt-6.1-terra",
              reasoning="medium",
              system_instruction="You are a bakery's voice.",
          )
  ```

  Build the brain with `brain=lambda: Concierge(client=recorder)` and assert on
  `recorder.sent[-1]["input"]`. After a `barge_in`, the last assistant item should
  be the heard prefix, not the generated reply.
- **Wait 0.1 s after a page event.** `send_ui_event` returns before the brain has
  handled it, and the next turn can race it. `await asyncio.sleep(0.1)` before the
  turn that depends on it.
- **Then dial one real call.** Text proves the brain; it cannot prove listening,
  timing or the page. Make one call from the Playground before you ship.

[Test in text, then dial](/rules/test-in-text/) is the rule in short.

## When a live call misbehaves

Read it back as [Reading a call back](/operate/reading-a-call/) shows: the call record
(what was said and heard, turn by turn), then the logs. When a live call fails in
a way the offline suite passed, that gap is the next scenario: reproduce it here
first, then fix it.

## Read next

- [Interruption and heard truth](/design/#interruption-and-heard-truth): what
  the harness models when it replays a barge-in.
- [Deploy the brain](/build/hosting/): put the tested brain where Voqalize can reach it.
- [Reading a call back](/operate/reading-a-call/): the record, logs and events of a real call.
