# Changelog

All notable changes to `voqalize-agent-sdk`. This project is pre-1.0 and still
alpha: the package API can break on a minor version, the **wire** does not.

**The numbering restarted at `0.0.1`.** Everything marked *pre-restart* below —
`0.1.0` through the work that would have been `0.4.0` — was never published: the
one host that used the SDK installed it from a path in a sibling checkout.
`0.0.1` is the first version anyone can `pip install`, and starting the public
series at the bottom said plainly that nothing here was promised yet. Those older
entries stay, because the API they describe is the API `0.0.1` ships.

The public series has now caught up to them, so **a heading carrying
`(pre-restart)` is the old series and a bare one is the shipping series.** They
are different releases that happen to share a number; the pre-restart entries are
kept for the history, and nothing installable was ever cut from them.

## Unreleased

## 0.19.0

**`OpenAIBrain` says a reply once.** One OpenAI response can hold several
messages, each labelled with a `phase`: `commentary` on the way to the answer,
`final_answer` for the answer. `gpt-6-luna` often writes its answer as both, and
the caller heard it twice. Commentary is now spoken only when no other message
follows it in the response. It waits until that is known, so a line ahead of a
tool call, and the call, start when the response ends: a few tenths of a second
later. A final answer and a message with no label stream as before. The `phase`
goes back with the message on later requests, as OpenAI asks. Two messages that
are both spoken are now separated by a space.

## 0.18.0

**A caller who switches languages.** `SttConfig` gains `languages` and
`model`: `SttConfig(model="audira-multi", languages=["hi", "en"])` has the
recognizer decide for each turn which of the languages was spoken, and
`UserMessage.language` says which. `languages` is every language the caller may
speak, the primary one first: the one a short opening turn is heard in and
Voqalize's acknowledgements are spoken in. Model names follow the voice
convention: `audira` and `audira-multi` follow the newest version, `audira-1`
and `audira-1-multi` stay on version 1. A model Voqalize does not serve is
refused with the new `ErrorCode.UNSUPPORTED_MODEL`. The conformance driver takes
`user_says(..., language=)`.

**`SttConfig.language` is deprecated.** `SttConfig(language="ta")` still works
and means `SttConfig(languages=["ta"])`; the two compare equal. On the wire,
`SttConfig.language` and `SttConfig.language_tag` are deprecated for
`repeated string languages`, and the SDK sends only `languages`. **This needs a
Voqalize that reads `languages`**: any brain that sets a recognizer language,
one or several, sends it.

**Capabilities are deprecated and frozen.** `SessionStart.capabilities` gains no
new entries, and the `can_*` checks the SDK already makes stay, since every
Voqalize passes them. A field newer than the Voqalize serving the session is now
refused by Voqalize itself with the new `ErrorCode.UNSUPPORTED_FIELD`, and
nothing in that request applies.

## 0.17.0

**Breaking: `Voice` members are named for Aurivox.** Every
`Voice.OMNIVOICE_<NAME>` is now `Voice.AURIVOX_<NAME>`, and its value is the
voice's Aurivox-1 id: `Voice.AURIVOX_EMILY == "aurivox-1/emily"`. The OmniVoice
names are gone from the SDK, with no deprecated aliases. The voices themselves
are unchanged.

> Voqalize voices now come from Aurivox, our in-house speech model, and OmniVoice
> voice ids are being retired. Old `omnivoice/<name>` ids still work and redirect
> to the matching Aurivox voice, but they may stop working from **15 December
> 2026**. Please use `aurivox-1/<name>` (or `aurivox/<name>`) ids from now on.

### Migrate

```python
# before (0.16.0)
TtsConfig(voice=Voice.OMNIVOICE_EMILY, language="en")

# after (0.17.0), either of
TtsConfig(voice=Voice.AURIVOX_EMILY, language="en")
TtsConfig(voice="aurivox-1/emily", language="en")
```

A brain that names its voice as a string needs only the new id.
`aurivox/<name>` is the same voice on the newest Aurivox version (today
Aurivox-1).

### Changed

- **A `Voice` member goes out as its id**, in `TtsConfig.voice_id`, not as the
  enum number. The number would be read back by Voqalize under the deprecated
  OmniVoice name. So a `Voice` member now needs a session whose
  `session.can_configure_strings` is true, as a string always did. Every
  Voqalize session advertises it today. `Language` members are unchanged and
  still travel on the enum field.
- **Decoding:** a `voice_id` that names a catalog voice reads back as its
  `Voice` member, and an enum number reads back as its `AURIVOX_*` member,
  whichever name the far end used.

### The wire

`enum Voice` in `frames.proto` now names each voice twice under one number:
`VOICE_OMNIVOICE_<NAME>`, deprecated and declared first, and its alias
`VOICE_AURIVOX_<NAME>`, whose `(voice_id)` option is `aurivox-1/<name>`. No
number moves, and bytes from an older SDK decode unchanged. The wire version
does not move.

## 0.16.0

**Breaking: the SDK identifies a call by its agent, and no longer exposes the
account.** `session.agent_id` is globally unique, and an agent belongs to
exactly one organization (what Voqalize used to call a tenant). Every
`tenant_id` is removed, and nothing replaces it. Nothing on the wire changes.

### Migrate

```python
# before (0.15.0)
account = session.tenant_id
with session_context(session_id, tenant_id=account):
    ...

# after (0.16.0)
agent = session.agent_id
with session_context(session_id, agent_id=agent):
    ...
```

If your brain needs the organization, keep your own map from agent id to
organization: an agent never moves between organizations.

From the organization switch, the token Voqalize signs carries
`organization_id` and no `tenant_id`. A brain on 0.15.0 or earlier keeps
working, because verifying the token uses no account id, but its
`session.tenant_id` is empty. Upgrade to 0.16.0 and identify calls by
`agent_id`.

### Removed

- **`Session.tenant_id`.** Reading it raises `AttributeError`:
  `Session.tenant_id was removed in 0.16.0: identify calls by session.agent_id`.
- **`session_context(tenant_id=...)`.** Raises `TypeError` with the same
  guidance. It takes `session_id` and `agent_id`.
- **The `tenant_id` log field.** Session log lines carry `service`,
  `session_id` and `agent_id` (`configure_logging(json_logs=True)` promotes
  the ids to the top level). Move any log query or dashboard that filtered on
  `tenant_id` to `agent_id`.
- **The conformance kit's `tenant_id=`** on `run_suite`, `ScenarioContext` and
  `mint_voqalize_token` (now `TypeError` with the same guidance), and
  `ScenarioContext.tenant_id`. The kit has no account parameter: its tokens
  name a fixed internal account the way Voqalize's do (`organization_id`),
  and `mint_voqalize_token` no longer needs one.

## 0.15.0

A call can outlive its brain's socket, and a brain can quiet, delay or reword
Voqalize's line for a slow turn. Both are opt-in `Config` sections, each behind a
capability. The wire version stays 3, and every brain written for 0.14.0 runs
unchanged.

### Added

- **`Config(redial=RedialConfig(enabled=True))`**: when the brain's socket drops
  without a hang-up, Voqalize dials the brain's URL again for the same session,
  with the same session id, init and parameters, and resends every turn the
  brain had not answered. Off by default. Turn it on only when what a session
  needs is stored under its id where every instance behind the URL can read it.
  `Session.can_redial` and `Capability.REDIAL` say whether this Voqalize honours
  it.
- **`Config(late=LateConfig(enabled=..., after_ms=..., text=...))`**: the line
  Voqalize speaks when a caller's turn has produced no audio after `after_ms`
  ("Sorry — that's taking longer than I expected."). Turn it off, wait longer
  (`after_ms` from 5000 to 120000), or give your own words (`text`, up to 200
  characters). Unset is on, 15000 ms and Voqalize's own line; mid-call, unset
  leaves a field alone. `Session.can_late` and `Capability.LATE` say whether
  this Voqalize honours it.
- **`Session.configure` refuses before sending** a `redial` that turns redial on
  without `can_redial`, and any `late` without `can_late`, raising
  `Unsupported`: a Voqalize that predates them would skip the field and answer
  accepted.

## 0.14.0

A brain can say which agent it serves. Nothing on the wire changes, and every
brain written for 0.13.0 runs unchanged.

### Added

- **`run_session(..., expect_agent=...)`**: the agent id this brain serves, or a
  list of them. A connection whose token was signed for any other agent raises
  `SessionRejected`, as a forged token does, and your route closes it with
  `4000`. Voqalize signs a genuine token for every agent it calls, so a brain at
  a public URL without this check also answers an agent in another workspace
  that was pointed at its URL. Pass your `VOQALIZE_AGENT_ID`.
- **`Session.tenant_id` and `Session.agent_id`**: the workspace and agent the
  connection's verified token names. `None` behind Cortex, which already admits
  only your agent's sessions, and under `allow_unverified=True`.
- **`brain_server(..., expect_agent=...)`** in `voqalize.conformance`, the same
  check on the test host.
- **Tokens name their signing key.** `verify_token` tries the key a token's
  `kid` header names first and then the rest, so a token without a `kid`, or
  with one naming a key this build does not hold, verifies exactly as before.
  `voqalize.sdk.session.key_id(pem)` derives a key's id, and
  `mint_voqalize_token` now stamps it.

### Deprecated

- **Leaving `expect_agent` out.** It logs a warning once per process. A future
  release will make it required.

## 0.13.0

The `commerce` kit at 1.2.0: products compared, a product's option picked, and
the cart opened as cues. Nothing on the wire changes, and the wire version stays
3. It pairs with `@voqalize/stage` `0.2.0`, whose stock performers make the two
new cues on `data-stage-*` markup.

### Added

- **`commerce.compare`** (look, cue `{compare: 1 | 3}`): two to four product
  cards of the listing in front, by their place in it counting from 1, ringed
  side by side. Nothing on the page changes. Claims and objects in English and
  Spanish.
- **`commerce.variant`** (reversible, cue `{variant: Option | Value}`): one
  value of an option of the product in front, such as its size or weight,
  picked with the page's own control. Never adds to the cart. Claims and
  objects in English and Spanish.
- **`commerce.cart_show` is a cue, `{cart}`**, which opens the cart; closing it
  is still a tool's (`open: false`). It gains claims in English and Spanish.
  An app that takes `commerce.cart_show` gets the `{cart}` line in its prompt
  once it regenerates, and its performer receives `open` as `null` from a bare
  `{cart}`, so a performer that tests `open === false` keeps opening it.
- **`@voqalize/stage` 0.2.0**: the stock performers `pickPart` (`variant`) and
  `ringCards` (`compare`), bound by verb in `@voqalize/stage/script`, and
  `data-stage-card`, which marks a product card of a listing; `cards()` lists
  the visible ones in order.

## 0.12.0

Stage, Voqalize's own acknowledgement, and the Kokoro voices retired. Additive on
the wire except for the retired voices, and the wire version stays 3. It pairs with
`@voqalize/stage` `0.1.0`, the page half of Stage, released with it.
Two release candidates came first, `0.12.0rc1` and `0.12.0rc2`; this entry is
everything in both.

### Added

- **`voqalize.sdk.stage`: the agent shows and does things on a page while it
  talks.** Not part of `voqalize.sdk.__all__`; import it as `voqalize.sdk.stage`.
  A move's class (`MoveClass`: look, navigate, reversible, confirmed) decides how
  it is delivered; cues in a reply (`{show: Rooms}`) are taken out of its words by
  `Stage.cued` and sent to the page ahead of the voice; every move gets one
  `StageResult`, and a missing one is reported `unknown`. A turn that promises a
  move and never sends it is reported (`Stage.end_turn`). The page's state comes
  back as `StageEvent`s folded into a `Mirror`, read through a tool. Moves, slices
  and state events are declared in a Stage Spec (`StageSpec`, `load_spec`, the
  `commerce` kit), with `stage.schema.json` generated from it.
- **`Stage.send(..., queue=False)` and `Stage.abandon(call_ref, detail=None)`,
  for an app with its own action runner.** `send` both accounts for a move and
  schedules it; an app whose runner already has its own gates, queue and
  timeouts wants only the accounting. With `queue=False` the move is sent now —
  never queued, never refused, so it always returns its `call_ref` (and types as
  `str`) — and is still timed, counted for the turn's promises and matched to
  the page's result. A serial move sent that way becomes the running move, so a
  later queued `send` waits behind it. `abandon` reports one move `unknown` now,
  exactly as `expire` would when its time ran out, and a later answer from the
  page comes back `late`; every other move keeps its time. The default `send`
  is unchanged.
- **The page says only where it is.** `StageHello` carries the page's origin
  and path, and no title: `@voqalize/stage` never sends a page's query string,
  fragment or title in its hello, in a carried move's result, or in the
  extension's `tabs_changed`, because that is where a page keeps tokens, order
  numbers and the visitor's name. `url` and `title` are optional, so a brain
  parses a hello with or without them; `title` is empty unless the page sends
  its own hello. The Stage contract is at 1.
- **`voqalize stage gen | check | schema`** and **`voqalize types --scene`**:
  a spec written out as Python (moves, argument models, the read tool's request),
  TypeScript (`defineScene`) and page JSON; a lint that runs every cue through
  the leaked-call guard.
- **`Config.ack` and `AckConfig`.** Voqalize can say a short acknowledgement
  of its own — "Let me check.", "Sure." — while the brain works on its reply,
  chosen from what the caller said. It is on unless the session turns it off:
  `await session.configure(Config(ack=AckConfig(enabled=False)))` from
  `on_session_start` opts an agent out for every call, and
  `"ack": {"enabled": false}` at `sessions.connect` opts out one call. A brain
  that opens its replies with its own acknowledgement should turn it off, or
  the caller hears two. The wire field is `Config.ack = 4`.

### Removed

- **The Kokoro voices.** `Voice.KOKORO_AVA`, `KOKORO_SARAH`, `KOKORO_NOAH`,
  `KOKORO_LEO`, `KOKORO_EMMA` and `KOKORO_OLIVER` are gone, and their proto
  values (3 to 8) and names are reserved. Kokoro is retired: dev stopped serving
  it when it moved to OmniVoice in Rust, and prod stops with the speech release
  that turns it off. The OmniVoice voices cover American and British English;
  the catalog page lists them. A brain that names `kokoro/…` as a string is
  refused by the speech tier with the voices it does serve.

## 0.11.0

Additive on the wire, and the wire version stays 3: a brain on 0.10.0 is served
exactly as before. `GeminiBrain` behaves as it did; what moved is where its
voice behaviour lives, under *Changed*.

### Added

- **The voice core, `voqalize.sdk.voice`.** `VoiceCore` is everything about a
  voice turn that is not about one model: speech opened lazily on the first
  word, tools run mid-sentence after the words before them, results filed for
  the next request unless the tool is `@needs_result_now`, `max_tool_hops`,
  the leaked-call guard and its one retry, heard truth, the greeting in
  history, unanswered calls dropped after a barge-in, the `TOOL_BUDGET_MS`
  warning and the `turn:` log line. It holds no prompt and imports no vendor.
  A provider layer subclasses it and answers a handful of questions about its
  own types; a brain subclasses the layer.
- **`OpenAIBrain`** (`voqalize.sdk.openai`, extra `[openai]`) on the Responses
  API. The conversation stays in your process (`store=False`, the whole context
  each request) so heard truth can cut it; encrypted reasoning items go back in
  as they came. `reasoning="none" | "low" | "medium" | "high"`, and `options`
  for anything else `responses.create` takes.
- **`LiteLLMBrain`** (`voqalize.sdk.litellm`, extra `[litellm]`) for any model
  LiteLLM reaches, as chat messages. Reasoning is not carried between requests.
  GPT-6 with tools and a reasoning effort needs `"openai/responses/<model>"`.
  The `reasoning` you give is always sent: LiteLLM's `drop_params` would
  otherwise drop it, without a word, for a model its table does not list as
  reasoning, and the model would run at its own default.
- **Tools declared from their signatures** on both: one pydantic model parameter
  is declared flat and validated before the tool runs; plain parameters and no
  parameters work too.
- **Public hooks on every model-backed brain**: `append_note(text)` for a line
  of context without a turn, `say_line(line, remember=False)` for a line the
  brain wrote itself (it takes its own finalize, so the model's next unit is
  paired correctly), and `respond_with(session, tools=ToolChoice.NONE |
  ToolChoice.only(name))` to ask again with the tools limited.
- **What a turn did, on the wire.** `TurnStep` is one piece of work a turn
  did: a model request, a tool, or the brain's own work such as a database
  query. It carries `kind`, `name`, `provider` (the company whose meter ran),
  `start_ms` and `duration_ms` on the turn's timeline, `first_output_ms`, and
  `counts` — how much of what, by open names such as `input_tokens`,
  `cached_input_tokens`, `output_tokens` or `rows`, with an absent name meaning
  not reported. It is the new `TurnStep` envelope arm (16), sent when
  Voqalize advertises `Capability.TURN_STEPS`. Facts about the work, never its
  content, and counts, never prices. Every model-backed brain reports each
  model request and each tool by default; `report_steps=False` keeps the
  numbers in your logs. A brain reports its own work with
  `session.report_step(TurnStep(...))` (`session.can_report_steps` first),
  which places a step reported as it ends on the timeline for you. The
  conformance driver advertises the capability and keeps what arrives in
  `driver.steps`.

### Changed

- **`GeminiBrain` is the voice core plus Gemini's layer.** Its constructor,
  `append_to_context`, `system_instruction`, `tools`, `_turn_config` and `_run`
  are unchanged, and `voqalize.sdk.gemini` still exports `needs_result_now`,
  `TOOL_BUDGET_MS` and `_Unit`. Two things a brain could notice:
  - the turn log line and the tool warnings are now logged by the
    `voqalize.sdk.voice` logger, not `voqalize.sdk.gemini` — a loguru filter on
    the module name needs the new one;
  - the `turn:` line's token counts are now the **sum** over the turn's
    requests, not the last request's, since each request is billed for its
    whole prompt. One-request turns read the same.
- `respond(session)` keeps its signature; limiting the tools is
  `respond_with`, so a brain that overrides `respond` is unaffected.

## 0.10.0

Additive on the wire, and the wire version stays 3: a brain on 0.9.0 is served
exactly as before. One package-API change can break a brain, under *Changed*.

### Added

- **Voice and language as strings.** `TtsConfig(voice="omnivoice/gauri",
  language="en-IN")` and `SttConfig(language="ta")` take the speech tier's
  voice id and a BCP-47 tag, so a voice or language added there needs no new
  SDK. They travel on new fields, `TtsConfig.voice_id = 3`,
  `TtsConfig.language_tag = 4` and `SttConfig.language_tag = 3`, and need a Voqalize
  that advertises the new `Capability.STRING_CONFIG`
  (`session.can_configure_strings`); without it `session.configure` raises
  `Unsupported` before sending, because an older Voqalize would skip the
  fields and answer accepted. An empty string raises `ConfigError`.
- **Caller errors by code.** `ErrorCode` gains `UNSUPPORTED_VOICE`,
  `UNSUPPORTED_LANGUAGE` and `INVALID_REQUEST`, the request's own faults, on
  `Error` and on a rejected `Response`, which gains `code = 4`.
  `RequestRejected.code` carries it, and is `None` from a Voqalize that does
  not send one. The conformance driver advertises the new capability and
  takes `reject_codes`.

### Changed

- **An error code this build does not know reads as `ErrorCode.UNKNOWN`**, not
  `INTERNAL`, so the next code added is not mistaken for Voqalize's own fault.
  A brain that matched `INTERNAL` to catch every unrecognised code must match
  `UNKNOWN` too.

### Deprecated

- **The `Voice` and `Language` catalogs, and the enum fields that carry them.**
  They keep working with every Voqalize, keep their field names and numbers
  (`TtsConfig.voice`, `TtsConfig.language`, `SttConfig.language`), now marked
  deprecated in the proto, and no longer grow. They will be removed after a deprecation window.

## 0.9.0

Additive on the wire and in the package API: thirty new `Voice` values and
nothing else, so a brain on 0.8.0 is served exactly as before, and the wire
version stays 3.

### Added

- **Thirty character voices, on the wire.** `Voice` gains one omnivoice persona
  per Voqalize character, from `OMNIVOICE_EMILY` to `OMNIVOICE_NIKHIL`, each
  named after its character (Oliver Bennett's is `OMNIVOICE_OLIVERBENNETT`, so it
  does not read as the British `KOKORO_OLIVER`). They are fast, upbeat
  support-call voices: American, British, European-accented and Indian English.
  The catalog lists which languages each one speaks.

  Additive on the wire: new enum values only, appended so no existing value
  moves, and a brain built against an older SDK is understood unchanged.

## 0.8.0

Additive on the wire and in the package API: a brain on 0.7.0 is served exactly
as before, and the wire version stays 3.

### Added

- **`await session.cancel_speech(speech_id)` takes speech back.** It stops one
  speech unit where playout has got to, drops the rest, and returns that unit's
  `Finalize` — what the user heard before the cut, accurate to about a word.
  It is the call a guardrail beside your model makes when it flags text already
  sent. The turn stays open, so the brain can open a new unit straight away;
  the cancelled unit needs no `SpeechEnd`, and anything yielded for it
  afterwards is dropped rather than sent. `on_finalize` still fires for it. A
  unit that already finished, or a second cancel, returns the `Finalize` already
  received and sends nothing.
- **`SpeechStart.speech_id`.** The SDK writes the id it minted onto the
  `SpeechStart` you yielded, so you can name the unit later. It is not a
  constructor argument and plays no part in equality.
- **`session.capabilities` and `session.can_cancel_speech`**, from the new
  `SessionStart.capabilities` field: what this Voqalize honours beyond the wire
  version's baseline. `cancel_speech` raises the new **`Unsupported`** before
  sending anything when the capability is absent, because a Voqalize that
  predates the frame would skip it silently. An id the session never opened
  raises `ValueError`; a `Finalize` that never arrives raises `TimeoutError`
  after `REQUEST_TIMEOUT_S`.
- **On the wire:** `SpeechCancel{speech_id}` (envelope tag 15, brain to
  Voqalize), `SessionStart.capabilities` and the `Capability` enum, with
  `SpeechCancelFrame` and `Capability` in `voqalize.sdk.wire`. A unit is now
  closed by `SpeechEnd` or `SpeechCancel`. There is no acknowledgement frame:
  the unit's `Finalize` is the answer.
- **The conformance driver honours `SpeechCancel`** and advertises the
  capability; clear `VoqalizeDriver.capabilities` to play a Voqalize that
  predates it. A new `speech_cancel` scenario cancels mid-unit and speaks again
  on the same turn.

## 0.7.0

Breaking in the package API, not on the wire: a 0.7.0 brain and an older one
are served alike. What changed is when `GeminiBrain`'s model reads a tool's
result, and every brain with tools on it should be re-read against the first
entry below.

### Breaking (package API)

- **`GeminiBrain` no longer asks the model again for a tool's result.** A turn
  is one request. Each function call runs the moment it arrives in the stream,
  after the speech in front of it has gone out, and its result is filed in the
  context directly after the call. The model reads it with the next request,
  which is normally the user's next message. Until now google-genai's automatic
  function calling ran the tools and asked the model again after every response
  that called one — a whole model round trip of silence, sat through by the user
  for an `"ok"` the model had no use for, after it had already said its line.

  **The fix is one line, on the tools whose result the model needs to say this
  reply:**

  ```python
  from voqalize.sdk.gemini import needs_result_now

  @needs_result_now
  async def get_account_balance(self, args: Account) -> dict[str, str]:
      """The balance of one of the user's accounts."""
      return self.accounts[args.number].balance()
  ```

  A response that called a marked tool is followed at once by another request,
  carrying every result that response produced. Mark a tool when it reads data
  the model needs to answer correctly — a balance, a cart, what is on the
  screen — and leave everything else unmarked: actions, screen changes, sign-in
  prompts, language switches, a tool whose result only repeats what the model
  said. **There is no opt-out.** No flag brings the old loop back, because the
  old loop is the dead air this release removes.

  A read you forgot to mark sounds like an agent that says its line, calls the
  tool and goes quiet, then answers a turn late, when the user next speaks. A
  tool called with no speech in front of it now leaves the user in silence until
  they speak again, so tell the model in the prompt to say one short line and
  call in the same response; the `turn:` log line reports `speechless=yes` for
  every turn where it did not.

- **`max_tool_hops` counts marked tools only.** It caps how many times one turn
  asks the model again for a marked tool's result. The default is unchanged, the
  last of those requests may not call a tool — so the model has to answer — and
  `GeminiBrain` logs a warning when a turn reaches it. Unmarked tools never ask
  again, so they never count. `GeminiInteractionsBrain` is unchanged: it asks
  again after every response that made a call, and ignores the mark.

### Added

- **`needs_result_now`**, exported from `voqalize.sdk.gemini`. It sets an
  attribute and nothing else, so it goes on a method or a free function, above
  or below decorators that keep attributes. It is not in `voqalize.sdk`, which
  imports no model vendor.

- **A tool budget, and a watchdog on it.** `TOOL_BUDGET_MS` in
  `voqalize.sdk.gemini` is 20. `GeminiBrain` times every tool from the moment it
  is called to the moment it returns, and one that runs over logs a single
  warning — `tool Desk.get_account_balance took 412ms, over the 20ms budget; the
  user waited for it`. Nothing is cancelled; the warning is the whole
  enforcement. A tool reads memory, dispatches to the screen, starts background
  work if it has any, and returns.

- **The `turn:` log line reports the loop:** `hops=` requests made, `calls=`
  tools run, `awaited=` how many of them were marked, and `speechless=yes|no`.

- **A tool that raises, or a call to a tool not declared this turn, logs
  `tool {name} failed: …`.** The model still reads it as `{'error': …}`, and
  will often tell the user it succeeded; this line is where the failure shows on
  your side.

### Changed

- **A unit of speech is one model response.** Speech before and after an
  unmarked call in the same response is one unit and one `on_finalize`. Speech
  either side of a marked tool is still two, because they come from two
  requests.

- **Context appended while a tool runs reaches the next request.** From inside
  the tool or from `on_rtvi`, `append_to_context` lands after the call and its
  result, never between them, and the context is read again on every request —
  so it is in front of the model for a marked tool's second request as well as
  for the user's next message.

- **The `TypeError` for a synchronous tool gives the reason that now holds:** a
  tool runs in the turn's task on the event loop, and a sync one would block
  every session in the process while it ran.

## 0.6.0

### Added

- **Gautam and Gayatri, on the wire.** `Voice` gains `OMNIVOICE_GAUTAM` (male)
  and `OMNIVOICE_GAYATRI` (female), a second pair of omnivoice personas beside
  Gaurav and Gauri, speaking the same Indian English and Indic languages. The
  speech tier already serves both; the catalog lists which languages each one
  speaks.

  Additive on the wire: new enum values only, so a brain built against an older
  SDK is understood unchanged.

## 0.5.0

### Added

- **`stt.patience`, the turn-end pace.** `SttConfig` gains `patience`, an
  integer from 0 to 10 saying how long the recognizer waits through a pause
  before it decides the caller has finished. Higher waits longer: `0` answers
  as soon as it can and will sometimes cut a slow speaker off mid-thought, `10`
  lets a caller finish a sentence they are still assembling and costs a beat on
  every turn. Left unset it takes the deployment's own calibration, which is
  `7` — so every existing brain keeps the timing it has today.

  ```python
  await session.configure(Config(stt=SttConfig(patience=9)))
  ```

  It applies immediately, to the pause already in progress, unlike
  `stt.language`, which waits for the open turn to commit.

  **It is a scale, not a duration, and that is the point.** What a step of it
  is worth in silence depends on how the recognizer segments audio, which is
  re-tuned without a wire release; the speech tier owns the whole mapping and
  nothing between a brain and it converts the scale to milliseconds or to
  frames. A brain that asks to wait longer for this caller keeps asking
  correctly after the recognizer changes underneath it.

  A value outside 0–10 raises `ConfigError` where it is written, like the
  language-pairing rule. That guard earns its place here for an extra reason:
  the runtime's own control frame carries a bounded field, so an out-of-range
  value is not rejected — the frame is dropped and the request is never
  answered at all.

  Additive on the wire (`optional uint32 patience = 2` on `SttConfig`), so a
  brain built against an older SDK sends no patience and is served exactly as
  before.

## 0.4.0

### Added

- **The kokoro voices, on the wire.** `Voice` gains `KOKORO_AVA`,
  `KOKORO_SARAH`, `KOKORO_NOAH`, `KOKORO_LEO`, `KOKORO_EMMA` and
  `KOKORO_OLIVER` — American and British English beside the Indian-English
  omnivoice personas. The speech tier has been serving them for weeks and no
  client could spell one, which is the whole of what this release fixes.

  The engine is still picked by the voice and by nothing else: the prefix on
  the value (`kokoro/`, `omnivoice/`) *is* the engine selector, and the wire
  keeps no model field.

- **`voice_id`, an enum-value option on `Voice`** (`frames.proto`), carrying
  the id the speech tier routes on. It is the join between the enum and the
  roster the tier publishes at `/voices.json`, and CI compares the two, so a
  voice that is served under an id no value claims is caught before it ships.

  The wire change is additive on both halves — new enum values, a new option —
  so a brain built against an older SDK keeps sending `VOICE_OMNIVOICE_GAURAV`
  and is understood unchanged.

### Changed

- **`Voice` is built from the proto descriptor**, the way `Language` already
  was. `serializer.py` reads each value's `voice_id` instead of a table
  rewritten beside the enum, so a voice the proto declares and the SDK lacks
  raises at import rather than mistranslating one voice on a live call.

- **Which languages a voice speaks is a fact about the voice.** `TtsConfig`
  and the `.proto` said it was a fact about the language, and it never was: a
  cloned persona speaks the languages it has reference clips for, and a voice
  whose accent lives in its checkpoint speaks what that checkpoint was trained
  on. The speech tier publishes the pairing per voice, every service reads it
  at boot, and a pairing the voice cannot speak is refused where it is set —
  at connect, or as a rejected `ResponseFrame` naming what that voice does
  speak. Docstrings and proto comments only; the wire is untouched.

## 0.3.0

### Deprecated

- **`client-message` as a carrier for app events.** `AppEvents.parse` still reads
  `{"t": name, "d": payload}` off `client-message` and still returns the same
  typed event, so a page already built on `client.sendClientMessage` can be picked
  up by a new brain without being rewritten first. That is the only reason it is
  there. It now warns once per process — a `DeprecationWarning` so a suite run
  with `-W error` fails on it, and a log line because that is what anyone watching
  a deployed brain actually sees — and it will be removed.

  The warning fires only on a `client-message` that *resolves to an event*. Your
  app's own requests share that channel and a name this set does not hold is none
  of the SDK's business.

  Migrating is a one-line change on the page and none in the brain:
  `sendClientMessage(name, payload)` → `sendUIEvent(name, payload)`. Both arrive
  at `parse` as the same typed event.

  `RTVIType.CLIENT_MESSAGE` itself is **not** deprecated. It is RTVI's envelope,
  not ours; every pipecat client ships `sendClientMessage()`, and an app is
  entitled to use it for its own messages. What is deprecated is carrying an
  *app event* on it.

### Added

- **`AppEvent` and `AppEvents` — `Action`'s mirror image, browser to brain.**
  Declare what the person can do on screen the way you declare what the brain can
  draw: subclass `AppEvent`, and the fields are the payload, the class name is the
  wire name. `AppEvents(QuantitySet, RowRemoved)` is the vocabulary of one brain
  and the only thing that reads it — `parse(msg)` returns your union, typed, so a
  `match` over it is checked for exhaustiveness. A name it does not know, a
  payload that does not fit, or a message that was never an event are all `None`
  and a log line, never an exception: an app one deploy ahead of its brain must
  not be able to end a call.

  It reads RTVI's own `ui-event` (`client.sendUIEvent(name, payload)`) and, for
  apps written before that, a `client-message` carrying `{"t", "d"}` — the second
  one deprecated on arrival, see below. Nothing on the wire changed.

  The registry is scoped to the set rather than global, deliberately: several
  brains share one process, and two of them are entitled to both call something
  `RowAdded`.

- **`voqalize types` generates both directions from the one module.** The same
  run that emits the `UiAction` union now emits an `AppEvent` union discriminated
  by `event`, an `APP_EVENT_NAMES` array, and a `sendAppEvent(send, event)` helper
  typed against a pipecat client's `sendUIEvent`. New `--event-union-name` flag,
  `AppEvent` by default. Action shapes stay total — `Action` emits every field —
  while event shapes read `required`, because the browser builds those and
  pydantic fills the defaults on arrival.

  A module declaring only events now generates; the "no actions" error became "no
  Action or AppEvent subclasses".

- **`VoqalizeDriver.send_ui_event(event, payload)`** — the conformance driver's
  half of the same envelope, so an e2e test drives a brain the way the shipping
  page does. `send_client_message` stays for the older shape.

### Changed

- **The `state_sync` recipe is retired from every docstring, the README and the
  docs.** Pushing a whole screen on a debounce names no change, so the brain has
  to diff and infer which act produced the difference, and appending it fills a
  model's context with undated copies of itself. `Brain.on_rtvi`,
  `GeminiBrain.append_to_context` and `GeminiInteractionsBrain.append_to_context`
  now teach a named event instead. Nothing was removed from the SDK — `state_sync`
  was only ever a string an app chose.

- **`Chunk` is now `SpeechChunk`, and `Chunk` stays as an alias.** One name, one
  search: `SpeechChunk` finds the proto message, the wire frame, this class,
  every demo that yields one and every recorded event, where `Chunk` found only
  the last of those. It is the same class object — `Chunk is SpeechChunk` — so
  existing brains, `isinstance` checks and `match` statements keep working
  unchanged, and nothing needs a release to adopt it.

### Fixed

- **`GeminiBrain` never speaks a function call the model wrote out as text.** At
  `MINIMAL` thinking a Gemini model sometimes writes its call as words —
  `certain_tool_call "name": "default_api:read_screen" …` — instead of a
  `function_call` part. Automatic function calling sees no call and ends the
  stream, so those words went to TTS and no tool ran. `respond()` now holds back
  the opening of each unit while it could still be a call. An opening that starts
  with a letter, a digit or Devanagari and is not the start of a call marker goes
  out as it arrives. An opening such as `{` or `Tool` waits at most until its hop
  ends. A unit that is a call is never spoken and leaves the context. A hop that
  ends in `MALFORMED_FUNCTION_CALL` counts as the same failure. Either way, the
  turn asks the model once more, with a note sent on that request only and never
  stored.
- **A call written as text after speech has started is cut where it begins.**
  `respond()` watches a speaking unit for a code fence, a call tag,
  `certain_tool_call`, `default_api:` and `{"name":`, including one split across
  chunks. The only text it holds is a tail that could still be the start of one —
  `default` at the end of a chunk, a single backtick — so ordinary speech goes
  out as it arrives, and speech in Devanagari holds nothing. From the marker on,
  nothing is spoken: the speech ends there, the unit keeps exactly the words that
  went out in the context, and a warning is logged without the model's text. The
  turn then asks once more, as it does for a leaked opening, because the words
  before such a call are nearly always the model announcing it, and a turn that
  ends there has promised the user something and done nothing. The note tells the
  model not to repeat what it already said. A unit that also made a real call is
  not asked again. If your brain relies on a phrase such as `default_api:` being
  spoken, it no longer is.

## 0.2.0

**`Finalize` reports the evidence, and the verdict is a comparison.** The wire
stopped carrying `FinalizeReason`: `heard_text` is a verbatim prefix of what the
brain generated for that unit, so equal means it played out, shorter means it was
cut off, and empty against chunks that were sent means nothing reached the ear.
The brain holds the other half of every one of those comparisons, and a copy of a
derivable fact is one more thing that can disagree with the terms it came from.

### Changed

- **`Finalize` gains `generated`, and `interrupted` becomes a property.** The SDK
  records what each open unit put on the wire and hands it back, so
  `fin.interrupted` is `fin.heard != fin.generated` and nothing else. A brain
  reading `fin.interrupted` and `fin.heard` needs no change; one constructing a
  `Finalize` — a test, a fake — must now pass `generated`.
- **The conformance driver answers silent brackets.** Voqalize enrols a unit when
  it opens, not when its first chunk arrives, so a brain is owed exactly one
  finalize per bracket it opened and a bracket that carried no text is not an
  exception. The driver used to drop those, which passed a brain whose finalize
  pairing then ran one behind in production.

### Removed

- **`FinalizeReason`**, from `voqalize.sdk.wire` and from `FinalizeFrame`. Tag 3
  and the name `reason` are reserved in the proto, so an older brain still
  decodes the message and reads the field as unset.

## 0.1.0

**Wire version 3, and it is a break.** The envelope carries no fields, barge-in
is a one-way watermark, and the browser plane is RTVI. A brain built against
version 2 refuses a version 3 session outright — a fatal `Error` then `End`,
before it has greeted — and the same in reverse, so neither end ever guesses.

### Added

- **`voqalize types` — the TypeScript half of your actions, generated.** The
  SDK's first console script:

  ```bash
  uv run voqalize types backend/brain.py -o frontend/src/actions.gen.ts
  ```

  Out comes an interface per `Action`, an interface per nested model, and a
  union discriminated on `command` with an exhaustiveness helper — so adding an
  action fails the browser's build until it is handled, rather than landing on
  `default: break` and quietly not moving the screen. Docstrings and
  `Field(description=...)` carry across as JSDoc; a `Literal` or `Enum` becomes
  a string-literal union.

  No npm package and no runtime: pipecat's `useUICommandHandler` already reads
  the message, so what was missing was only compile-time. Nothing is optional
  and nothing emits zod, because `Action` puts every declared field on the wire
  — the shape is a function of the class, so narrowing on `command` is sound.
  See [TypeScript types](https://docs.voqalize.com/build/brain/typescript/).

### Changed

- **The envelope is one `oneof body` and nothing else.** The two correlation
  scalars are gone from it; every identifier is a field of the message it
  belongs to — `turn_id` on `SessionStart`/`UserMessage`/`UserIdle`/`SpeechStart`,
  `speech_id` on the speech frames and `Finalize`, `request_id` on the
  request/response pair. `WireSerializer.serialize(frame)` takes the frame and
  nothing else; `deserialize_message(payload)` returns one.
- **`epoch` → `turn_id`, and `SessionStart` is turn 1.** Only `UserMessage` and
  `UserIdle` mint further turns, so the first thing the caller says is turn 2.
  The greeting rides the turn `SessionStart` itself minted; there is no turn `0`.
- **Interruption is a watermark, not a reply.** `Interruption` carries
  `through_turn` and travels voice→brain only. Record
  `max(watermark, through_turn)` and stop generating for anything at or below it;
  send nothing back. The echo, the drain barrier and its timeout are gone — a
  repeat is harmless, a missed one is covered by the next, and a newer turn
  simply outranks the watermark.
- **The browser plane is RTVI.** `BrowserMessage`/`BrowserCommand` →
  one `RTVIFrame(type, data, id, turn_id)` in both directions, carrying a pipecat
  RTVI message minus its constant label. `on_browser_message` → `on_rtvi`;
  `session.dispatch(action)` is now sugar over `session.send_rtvi(...)`. `type`
  is a closed whitelist of ten values and which side may originate each is part
  of the type: a brain cannot forge `bot-*` or `llm-*`.
- **The brain leg is dialled at `{brain_url}?session_id={session_id}`.** Your
  path is used verbatim, so a brain is one ordinary WebSocket route rather than a
  wildcard path segment carved out for us.
- **`Error` carries an `ErrorCode`** — `PROTOCOL`, `WIRE_VERSION`, `REJECTED`,
  `OVERLOAD`, `INTERNAL` — alongside the message and `fatal` flag.
- **The inbound socket is the session and is not reconnected.** The runtime
  retries the *first* connect under a short deadline; once you have answered, any
  close ends the call.
- **Conformance:** `InferenceObs` → `SpeechObs`, `EpochObs` → `TurnObs`,
  `.inferences` → `.units`, `.epoch` → `.turn_id`; `send_browser_message` →
  `send_rtvi` / `send_client_message`; scenario ids `two_inferences_one_turn` →
  `two_units_one_turn` and `browser_message_*` → `app_message_*`.
- **`cryptography` is a declared dependency** rather than one borrowed from
  `pyjwt[crypto]`: `voqalize.conformance` imports it directly to mint the keypair
  a scenario signs with. A package you import is a package you declare.
- **The `examples` extra is now `fastapi` + `uvicorn`.** `openai-agents`,
  `python-dotenv` and `google-genai` left with the examples that used them.
- **`py.typed` moved.** `voqalize` is a namespace package, so the marker at its
  root was never read; it now sits in `voqalize/conformance/`, beside the one
  `voqalize/sdk/` already had. Both packages are typed to consumers, which is what
  the root marker was meant to do and did not.

### Removed

- **The internal `adapter_for` and `brain_factory` construction seams are
  private.** A customer hosts a brain with `run_session` or `serve`; the adapter
  and per-session factory are implementation details shared by those two paths
  and the conformance harness, not a third hosting surface.

- **`voqalize.google_adk` is gone**, along with `voqalize._framework` and the
  `[adk]` extra. The adapter never learned version 3 — turns, the RTVI plane and
  the heard-truth write-back all still assumed version 2 — and its suite had been
  switched off at collection since that break, so what shipped was 2,100 lines
  that nothing ran. A test file that is not collected is not a skip: the suite
  reported green the whole time.

  It comes back as a port once the `Brain` surface has settled. The shape it ports
  *to* already exists: `tests/contract/` states the nine clauses once and runs them
  against every engine, so adding an integration is writing an `Engine` and reading
  the failures — not another twenty-two files of its own.
- **`examples/travel` and `examples/travel_adk`.** Both were written against the
  retired `on_interaction` surface. `echo`, `reference` and `fastapi_inbound` are
  on the current one and stay.

## 0.0.3

**No wire change.** The ack below is sent at a different *moment*, not in a
different shape, and a runtime running the old timing is unaffected.

### Fixed

- **A slow callback no longer holds up the caller's next sentence.** The SDK
  acknowledged each inbound frame *after* your handler returned, so the ack
  doubled as "handled". The voice runtime blocks its transmit lane until that
  ack arrives — that is what keeps frames in order — which meant any work your
  callback did was welded onto the runtime's critical path. A brain writing a
  transcript to a database from `on_inference_finalized` charged the candidate's
  *next* question for the previous one's write.

  The ack is now sent when the frame is taken off the inbound queue, before your
  handler runs. It says **"committed to the ordered lane"**, not "handled" —
  which is all the runtime ever needed it to mean, since ordering is settled the
  moment the frame is queued. Measured on a production call, the runtime's own
  share of a turn is now 2–4 ms; it had been carrying seconds that were never
  its own.

  Ordering is unchanged: frames are still handled one at a time, in arrival
  order, on a single lane. Nothing becomes concurrent. But **the lane is still
  yours to keep clear** — a handler that blocks still delays every frame behind
  it, it just no longer stalls the runtime as well. Do slow I/O in a background
  task and drain it at session end.

### Added

- **`AdkBrain` now says what a default thinking budget costs you.** A Gemini
  agent built without an explicit `thinking_config` reasons before its first
  spoken token, and the SDK drops thought parts rather than speaking them — so
  on a voice call that time is silence the caller sits through, with nothing to
  show for it. Building such an agent logs the measurement and the one-line fix.

  Measured against a real screening prompt, median time-to-first-token:
  default **2115 ms**, `thinking_level="low"` **1480 ms**, `thinking_budget=0`
  **1119 ms**.

  It is a notice, not a change: nothing is set on your behalf. An agent that
  passes its own `thinking_config` has made the decision deliberately and stays
  quiet, as does a non-Gemini model or a model instance you constructed
  yourself.

## 0.0.2

**No wire change.**

### Fixed

- **A rejected API key now fails immediately, and says so.** Connecting a
  `CortexAgent` with a key the relay refuses used to retry forever behind
  exponential backoff, and the only evidence was
  `wire: connect attempt 14 failed (InvalidStatus(...)); retrying` — the number
  `401` appeared nowhere, and the process looked alive. The relay rejects a bad
  credential at the *HTTP upgrade*, so there is no websocket close code to read;
  the transport was looking for one, not finding it, and concluding "transient".

  `serve(...)` / `CortexAgent.run()` now raise **`AuthRejected`** on the first
  `401`/`403`, with a message that names the status and what to check. It
  subclasses `PermanentClose`, so code that already catches that keeps working.
  Failures that genuinely *are* transient — the relay down, DNS not yet
  resolving, a network blip — still retry exactly as before.

## 0.0.1

First release published to PyPI: `pip install voqalize-agent-sdk`.

**No wire change.** Every change below is package-API or packaging only; the
frames a brain emits are byte-identical to what the previous release emitted.

### Added

- **Session-scoped logging — your brain's logs join the rest of the call.** Every
  session now runs inside a context that tags each log line with `session_id`,
  and with `tenant_id`/`agent_id` when the connection's verified token carries
  them. A bare `from loguru import logger` anywhere in your brain — including in
  tasks it spawns — picks that up with nothing threaded through your signatures.

  The SDK **only adds fields**; it never touches your logging setup. If you
  already configure loguru, add `{extra}` to your format. If you don't, call
  `voqalize.sdk.configure_logging()` from your entrypoint — `json_logs=True`
  writes one JSON object per line with the identity fields at top level, which is
  the shape a log shipper indexes on.

  `session_context(...)` is exported too, for tagging work you do outside a
  session (a warm-up, a background reconciler).

- **`voqalize.sdk.Action` — typed UI commands.** Declare a command as a pydantic
  model that carries its own wire name and pass an instance where you used to pass
  `(name, args)`:

  ```python
  class AddToCart(Action):          # wire name: "add_to_cart"
      sku: str
      qty: int = 1

  interaction.action(AddToCart(sku="oat-milk", qty=2))
  ```

  The name is `snake_case`d from the class name unless pinned
  (`class AddToCart(Action, name="add_to_cart")`). Serialization is
  `model_dump(by_alias=True, mode="json")`: aliases apply (a `from_` field goes out
  as `from`), `date`/`Enum`/`Decimal`/`UUID` become JSON scalars, nested models and
  lists compose, unknown kwargs are rejected, and **every declared field is emitted
  including `None`** — no `exclude_none`, so the wire shape is a function of the
  class and the browser can declare one total TypeScript interface. A field that
  would serialize to `type`, `action` or `action_id` raises at class definition.
  Accepted by `session.action`, `interaction.action` and `voice().action`, with
  `callback=` unchanged. **The `(name, args)` dict form is unchanged and remains
  first-class** — convert one command at a time. `pydantic` is now a core
  dependency (it was already a transitive one for ADK users).
- **Tools may return pydantic models.** The ADK adapter's new `after_tool_callback`
  dumps a returned model — and models nested in a returned dict/list — with the
  same `by_alias`/JSON-mode rules before the result reaches the model, so the field
  names a tool declares are the field names the model reads, instead of ADK's
  `str()` of a `BaseModel`. A non-dict dump is wrapped as `{"result": ...}`,
  matching ADK's own handling; a result containing no model passes through
  untouched. This is the mirror of the 0.3.0 tool-*argument* coercion.
- **`useUiCommand`** in the former `@voqalize/client-react` package was the
  browser half. That package and its documentation were retired on 2026-08-24.

### Changed

- **`protobuf>=5.29.3,<7`** (was `>=6.30,<7`) — **the SDK no longer drags a host
  application onto protobuf 6.** The old floor came from the committed wire stubs,
  which were generated with protoc v32 and therefore assert a 6.32 runtime at
  import. A protobuf runtime accepts gencode from its own major or an older one,
  so the stubs are now generated with protoc **v29.3**: they run unchanged on
  protobuf 5.29+ *and* on 6.x, and an application already resolved on 5.29 keeps
  its resolution when it adds this SDK. The `.proto` contract is untouched and the
  wire bytes are identical — this is a gencode-target change, not a wire change.
  We test against both majors.

  The generator pin lives in `proto/buf.gen.yaml` and now tracks the **oldest**
  runtime we support, not the newest; raise it only together with the floor here.
- **The `adk` extra now requires `google-adk>=2.3,<3`** (was `>=1.33,<2`). The old
  ceiling held installs on the 1.x line, and 1.x caps two things a host
  application is likely to be ahead of: `starlette<1` (lifted in ADK 2.2) and
  `opentelemetry-*<=1.41.1` (lifted in ADK 2.3). Installing `[adk]` next to a
  modern FastAPI or OTel stack therefore walked those backwards, and dragged in
  the 1.x-only `google-cloud-aiplatform` subtree with them. 2.3 is the first
  release that pins neither. The adapter itself is unchanged — the ADK surfaces
  it uses (`Runner`, `InvocationContext`, callbacks, `types`) are identical
  across the two lines, and the drift canaries pass on 2.3.0 and 2.6.2 alike.

## 0.3.0 (pre-restart)

The ADK adapter grows the seams a real screen-driving agent needed. **No wire
change** — `proto/voqalize/frames/frames.proto` is untouched, so this is a pure
package-API release and any 0.2.0 runtime pairing keeps working.

### Added

- **`AdkBrain.grounding() -> str | None`** — override it to append live context to
  the **fully assembled** system instruction on *every* model call (the root
  agent's and every sub-agent's). Appending after ADK assembles is what makes it
  compose instead of clobber: a plain-string `instruction` keeps ADK's `{state}`
  templating, a client's own `InstructionProvider` still runs, and one
  registration covers the whole agent tree. `None` appends nothing, turn by turn.
  This replaces reaching for an `InstructionProvider` just to re-read state.
- **The `state_sync` browser-snapshot convention.** `on_client_message` now
  handles the `state_sync` message type by default and parks the payload on
  **`self.browser_state`**. It **takes no floor** — a screen change never makes
  the agent talk — and it **replaces** rather than merges (the browser sends a
  complete picture; merging would resurrect rows the user just deleted). Pair it
  with `grounding()`. A subclass that overrides `on_client_message` keeps the
  default by calling `super()`. Convention, not protocol: the wire still carries
  an opaque client message.
- **Tool arguments arrive as the models you annotated.** A parameter typed `Leg`
  or `list[Leg]` (also `Model | None`, `Sequence`/`tuple`/`set` of a model) is
  constructed from the model's raw JSON before the tool runs; every other
  annotation is passed through untouched. `Field(alias=...)` validates **both
  ways** — from the wire's `from` *and* from the schema's `from_` — so a wire key
  that is a Python keyword needs no rename in the body. An argument the model
  shaped wrong comes back to it as a **tool error result** it can retry, not an
  exception that kills the turn. (`voqalize._framework.coerce`, wired at
  `before_tool_callback`.)
- **The sync-tool guard.** A non-`async` tool is rejected when the agent is
  built, with a `ValueError` naming it — ADK dispatches a sync tool on a thread
  pool, where `voice()` is unset and `voice().action(...)` would raise mid-call,
  after the model already spoke. **`allow_sync_tools=True`** opts out for tools
  that never call `voice()`.
- **`AdkBrain.agent`** — the ADK `LlmAgent` this brain drives, for inspection in
  tests.

### Changed

- **The ADK agent is built lazily**, on first need (session start, or the `agent`
  property) and exactly once — never in `__init__`. A subclass can therefore
  assign its per-session state *after* `super().__init__(...)` and still have the
  factory, the instruction and the tools see it. The "build your state before
  `super().__init__`" ordering trap is gone.
- **`ScriptedLlm`** records `captured_system_instructions` (each call's assembled
  system instruction, in call order) alongside `captured_contents`.
- **`call(name, /, ...)` / `reply_and_call(text, name, /, ...)`** take the
  helper's own parameters **positional-only**, so every keyword is unambiguously
  a tool argument — a tool taking `name=` or `text=` no longer collides — plus an
  explicit `args={...}` form for an argument literally named `args`. Mixing the
  two forms raises `TypeError`.

## 0.2.0 (pre-restart)

Breaking changes to the package API. The wire protocol is fully backward
compatible — every change to `proto/voqalize/frames/frames.proto` in this release
is an addition, so a 0.1.0 brain keeps working against the current runtime and a
0.2.0 brain keeps working against an older one (it just never sees the new
frames).

### Breaking (package API)

- **`on_app_event(session, event)` → `on_client_message(session, message)`.**
  `event.name` → `message.type`, `event.data` → `message.data`. The `AppEvent`
  type is gone; `ClientMessage` replaces it and adds `.id` (the browser-supplied
  message id) and `.interaction_id` (minted by Voice for this message).
  Replying is now explicit: touch `message.interaction` to take the floor and
  respond on the pre-minted id, or read the data and return to ingest it
  silently. Messages from an older runtime arrive unstamped
  (`interaction_id == 0`) and degrade to an agent-initiated turn.
- **`inference()` → `say()`.** `session.inference()` → `session.say()` and
  `interaction.inference()` → `interaction.say()`. The bracket is otherwise
  unchanged (`async with … as speech: await speech.speak(text)`), still 1:1 with
  one model call.

### Added

- **`on_user_idle(interaction)`** — the user went silent past the idle timeout
  and the brain holds the floor to re-engage. `interaction.idle` is an
  `IdleInfo(level, idle_ms)`; `level` escalates while the silence persists and
  resets on user speech. Default is a no-op, so the silence just rides.
- **`session.configure_idle(timeout_ms=…)`** — set the silence window mid-call;
  `0` disables idle detection entirely.
- **`InteractionSource`** (`USER` / `IDLE` / `CLIENT_MESSAGE`), readable as
  `interaction.source`.
- **`voqalize.google_adk`** — hand the SDK a native Google ADK agent
  (`AdkBrain` / `adk_brain(...)`) and let it drive the run loop, including the
  heard-truth corrector that reconciles what the user actually heard back into
  ADK's session history. Optional extra: `pip install voqalize-agent-sdk[adk]`.
- **`voqalize.conformance`** — a wire-level driver plus a scenario catalog and
  MUST checks that any brain can be run against
  (`python -m voqalize.conformance`), so protocol compatibility is testable
  without the voice runtime.
- **`voqalize._framework`** — the internal framework-brain machinery the ADK
  adapter is built on (heard-truth readers, greeting resolution, the no-dead-air
  turn runner). Private; not part of the public API.

### Wire (all additive)

- `VqlUserIdle` (`Envelope` body 12) — `interaction_id`, `level`, `idle_ms`.
- `IdleUpdateSettings` (`Envelope` body 38) — JSON idle policy.
- `RTVIClientMessage.interaction_id` (field 4) — the Voice-minted stamp; `0` or
  absent means an older, unstamped sender.

### Migration

```diff
-async with session.inference() as inf:
-    await inf.speak("Hi!")
+async with session.say() as speech:
+    await speech.speak("Hi!")

-async def on_app_event(self, session, event) -> None:
-    if event.name == "state_sync":
-        self.screen = event.data
+async def on_client_message(self, session, message) -> None:
+    if message.type == "state_sync":
+        self.screen = message.data          # silent: no floor taken
+    elif message.type == "photo_upload":
+        async with message.interaction.say() as speech:
+            await speech.speak("Let me look at that.")
```

## 0.1.0 (pre-restart)

Initial release: the pipecat-free `Brain` surface, the inbound (direct) server
and the Cortex agent, the `Vql*` wire vocabulary, and the framework-owned
heard-text conversation record.
