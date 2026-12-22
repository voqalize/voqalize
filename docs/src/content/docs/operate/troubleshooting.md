---
title: Troubleshooting
description: Find the symptom, check the cause, apply the fix; rows cover sessions that will not start, every end_reason, a silent agent, wrong words or language, and a screen that does not move.
---

Find the symptom, check the cause, apply the fix. When users click join and
nothing happens, call `get_session_health` before anything else
([Health first](/rules/health-first/)). If no row fits,
[read the session back](#still-stuck-read-the-session-back).

## The session does not start

| Symptom | Usual cause | Fix |
|---|---|---|
| `connect` throws a `TypeError` that does not mention headers | The connect response's `headers` is a plain object, and the transport needs a `Headers` instance. | Add the one line in [Connect your app](/build/connect/#the-one-line-you-write-yourself), and call `connect` rather than `startBotAndConnect`. |
| `403` `origin_not_allowed` | The page's origin is not in the `pk_` key's allowed origins, or the request has no `Origin` at all (a server or a native app). | Add the origin with `update_api_key_origins`, or start the session from your server with an `sk_`. See [Keys and authentication](/build/keys/#publishable-keys-pk_). |
| `401` | The key is wrong, revoked, or for another agent. | Check `last_used_at` in `list_api_keys`. See [Keys and authentication](/build/keys/). |
| `409` `agent_not_configured` | The agent has no `brain_url` and no Cortex credentials. | Set a `brain_url`, or call `create_agent_credentials`. See [Deploy the brain](/build/hosting/). |
| `409` `agent_archived` | The agent is archived. | Unarchive it on its settings page in the console (`get_agent`'s `console_url`). |
| `400` `invalid_config`, `details.code` `unsupported_language` or `unsupported_voice` | The recognizer does not hear `stt.language`, the voice is not served, or the voice does not speak `tts.language`. | Pick values from [the catalog](/reference/catalog/). |
| `400` `recording_not_permitted` | A `pk_` sent `record: true`. | Send it from your server, or set the agent's default. See [Recordings](/operate/recordings/#a-publishable-key-can-turn-recording-off-not-on). |
| `sessions_created` is far above `sessions_started` | The page mints on load, an origin is refused, or `connect` throws before the transport starts. | See [the gap that means a broken embed](/operate/usage/#the-gap-that-means-a-broken-embed). |
| Users click join and nothing happens, and no log exists for the session | The session was minted but the browser never sent the call request to Voqalize: a kiosk or corporate allowlist missing the connect host, an extension, or a filter. | Call `get_session_health` and read `joins_failed` and `stuck_callers`; then check the allowlist on the user's machine. See [Health first](/rules/health-first/). |
| `end_reason` `never_connected` | The browser never completed WebRTC, so no audio flowed. The usual picture is "I connected but it was silent". | Check the network path from the user's machine: UDP and TCP to the media host, and any VPN or firewall. Read the session's logs for the ICE lines. |

## The agent is silent or apologises

| Symptom | Usual cause | Fix |
|---|---|---|
| The user hears "Sorry, I'm having trouble connecting right now", then the session ends | Voqalize could not reach your brain for 10 seconds, and the session ends about six seconds after the apology: the service is down, the `brain_url` is wrong, TLS fails, or the handshake answers `401` or `403`. `end_reason` is `brain_unreachable`. | Check the route and the token. See [Deploy the brain](/build/hosting/) and [what your user hears](/reference/errors/#what-your-user-hears). |
| The session ends at once, with `end_reason` `brain_disconnected` | Your brain closed the socket, often with `4000` after the token failed verification. | See [the brain-connection token](/build/hosting/#the-brain-connection-token). |
| A burst of `brain_disconnected` on one agent | Your brain died first: it ran out of memory or hit its concurrency limit, or you redeployed it. A redeploy ends every live call unless redial is on. | Check your host's memory and restarts at the time of the burst, and size it ([Size your brain's host](/rules/size-the-host/)). Turn redial on before you redeploy ([Redial](/rules/redial/)). |
| `end_reason` `drain_timeout` | Voqalize restarted the voice runtime while the call was running, and the call outlived the restart's wait. | Nothing in your code. Calls that start after the restart are unaffected. |
| `end_reason` `idle_timeout` | Nobody spoke for about five minutes. This is Voqalize's own cutoff and is separate from `on_user_idle`, which only prompts your brain. | Keep the user engaged with `on_user_idle`, or end the call yourself before then. |
| `end_reason` `user_dropped` | The user's audio stopped arriving for 15 seconds without a hang-up: a dropped network, or a tab closed without leaving. | Expected on mobile networks. If it clusters, see [On mobile, check the network first](/rules/mobile-network/). |
| The user hears "Sorry — that's taking longer than I expected." | A turn produced no speech within 15 seconds, or the time the brain set in `Config.late`: the model called a tool and said nothing, or a callback raised. | Say the line in the same response as the tool call ([Speak with every action](/rules/speak-with-the-action/)); filter your brain's logs for `turn:` lines with `speechless=yes`, and for the exception. |
| The greeting plays, then no turn ever speaks, with `brain: turn failed` and a `TypeError` in your logs | A tool is a plain `def`. | Make every tool `async def`. See [Tools](/build/brain/tools/#async-def-is-required). |
| `on_user_idle` never fires | Idle detection is off by default. | Set `idle.timeout_ms`. See [Voice and language](/build/voice-and-language/). |

## The agent says the wrong thing

| Symptom | Usual cause | Fix |
|---|---|---|
| It refers to things the user never heard | History records what the brain generated, not what was heard. | Record `fin.heard` from `on_finalize`. See [Transcripts and heard truth](/build/brain/transcripts/). |
| The user hears "Hmm…" in the middle of their turn, or the avatar nods | The continuer: the user paused, and Voqalize could not yet tell whether they were done. It says "Hmm…" at some of these pauses, not all. It is expected, and the turn stays open. | Nothing to fix. Turning ack off removes the "Hmm…"; the nod comes with the avatar. See [Speaking](/build/brain/speaking/). |
| The user hears Voqalize's acknowledgement, then your brain says the same thing again ("Let me check." then "Let me check that for you.") | Voqalize already acknowledged the turn with a short line matched to what was asked, and your reply opened with its own. | Start the reply with substance, or, if your brain writes its own openers, turn ack off. See [Start with substance](/rules/start-with-substance/) and [Speaking](/build/brain/speaking/#turn-ack-off-when-your-brain-writes-its-own). |
| Right words, wrong accent | Only one language leg was changed, or `tts.language` was never set. | Set both legs every time. See [Voice and language](/build/voice-and-language/). |
| It answers in the wrong language | A short or noisy turn was heard as another language, and the brain switched on it. | Switch language only on evidence, not on one short turn. See [Switch language only on evidence](/rules/language-evidence/). |
| A `configure` raises `RequestRejected` | The voice does not speak that language, or the recognizer does not hear it. | Read `code` and `detail`. See [Error codes](/reference/errors/#a-rejected-request-comes-back-on-the-request). |

## The screen does not do what the agent says

| Symptom | Usual cause | Fix |
|---|---|---|
| The brain's reply was never heard and the screen did not move | The user talked over the turn before your code reached `dispatch`, so the turn was cancelled (`never_spoken` units in the call record). An action already dispatched still arrives. | Expected barge-in behaviour. Dispatch next to the sentence it belongs with. See [Reading a call back](/operate/reading-a-call/#what-the-record-contains). |
| An action never reaches the page's handler | The action class was renamed, so the page listens for the old name. | Rename both sides together. See [Actions](/build/brain/actions/#the-class-name-is-the-wire-name). |
| Actions go missing under load, with an `overload` error | Your SDK shed frames from a full queue. | See [`overload`](/reference/errors/#overload). |
| Speech and screen disagree on a Stage page | A cue was dropped or a move failed. | Run the `stage-debug` skill from the Voqalize plugin for coding agents. See [Stage](/build/stage/). |

## Still stuck: read the session back

Take the `session_id` from your connect response or your brain's logs, and read
it on [the MCP server](/reference/mcp/), in this order:

- `get_call_record`: what was said and heard, turn by turn. Check `record` is
  `found` before concluding the session was silent.
- `get_session_logs`: Voqalize's lines, for why.
- `get_session`: its `events`, how far the session got, even while it runs, and
  its `files`, which say whether the record, logs and recording arrived.

[Reading a call back](/operate/reading-a-call/) explains each. If you still need
us, send the `session_id`, or the `correlation_id` from a refused request.

## Read next

- [Reading a call back](/operate/reading-a-call/): the record, the logs and the milestones.
- [Error codes](/reference/errors/): every code and refusal.
- [Going to production](/operate/production/): avoid these before launch.
