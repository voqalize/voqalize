---
title: Reading a call back
description: "Read a call back by session_id: get_session_health if nobody connected, then the call record for what happened, the logs for why, and the events for how far it got."
---

Read the call record first, then the logs, then the events, and check that each
file arrived before concluding a call was silent. If users clicked join and no
session ever connected, start with `get_session_health` instead. The reads are
different kinds of thing, and the order matters.

## Is it just you? Start with health

`get_session_health(organization, agent_id="", since=None, until=None)` answers
for a whole window, by default the last day and at most a week. A **failed join**
is a session your server created with an `sk_` key that nobody connected to
before its token expired. Voqalize never heard from that browser, so there is no
log and no recording for it.

- `joins_failed`, `joins_started` and `failed_share` cover the window, and
  `hours` breaks them down by UTC hour.
- `stuck_callers` groups failed joins by the labels your client sent (`metadata`
  and the scalar fields of `init`) and says whether a later session under the
  label got in. Failed joins with no labels are `unlabelled_failed_joins`, so
  label your sessions.
- Sessions minted with a `pk_` are not joins, because an embed mints on page
  load; their expiries count as `page_load_expired`.
- `truncated` means the window held more sessions than one read scans; narrow it.

The usual cause is on the user's machine: a lockdown or kiosk browser whose
allowlist misses the connect host, an extension, or a corporate filter. Read
a stuck caller's sessions with `get_session`, whose `events` say how far each got.
[Health first](/rules/health-first/) says why this comes before the logs.

**`get_call_record` is the contract.** Versioned, additive-only, organization-scoped,
safe to assert on in a test. It answers *what happened*: what was said, what the
user actually heard, and where the wire was quiet.

**`get_session_logs` is the evidence.** Voqalize's own lines, free to change at
any release. It answers *why*.

**`get_session`'s `events` are the milestones.** Created, connected, ended, written
*while the call runs*. It answers *how far the call got*,
and it is the one read that answers for a call still in progress.

Read the record first.

All of them are on [the MCP server](/reference/mcp/), and each takes the
`session_id` you already have — the same string that was in your connect params,
in `{brain_url}?session_id={session_id}`, and in every line your own brain logged.
It is the join key across both sides of the call.

## What the record contains

A **turn** is one question handed to your brain and everything your brain sent
back. Each carries:

- **`asked`** and **`asked_at`** — the question, verbatim, and when it was handed
  over. Empty on a greeting, or any turn your brain opened on its own; that is a
  real answer and is not filled in from the transcript.
- **`units`** — each stretch of speech your brain opened, with what it
  `generated`, what the user actually `heard`, and an `outcome`:

  | Outcome | Meaning |
  |---|---|
  | `spoken` | They heard all of it. |
  | `cut_short` | They heard the start and cut in. |
  | `never_spoken` | Your brain answered a turn they had already talked past, so not one word was said. |
  | `unknown` | The session ended before the unit settled. |

  `cut_short` and `never_spoken` are barge-in working, not faults. `never_spoken`
  is the **wasted work**, and the usual explanation for **"my brain replied and
  the user heard nothing."** See
  [interruption and heard truth](/design/#interruption-and-heard-truth).
- **`gaps`** — stretches where your brain sent nothing. Named for what a record
  can see: a gap may be a model thinking, a tool running or a socket stalled, and
  nothing here tells them apart. It is *the wire was quiet*, never *the brain was
  slow*.
- **`marks`** — published measurements, each placed independently on the turn's
  own zero. `acked_at` is a protocol reflex and is not a response time.

A turn's **steps** — each model request with its tokens by kind, each tool,
and anything else the brain reported, on one timeline — come from the brain
itself, as [`TurnStep`](/reference/wire/#what-a-turn-did). The SDK's
model-backed brains send them by default; build one with `report_steps=False` to
keep the numbers in your own logs. A brain reports its own work, such as a
database query, with `session.report_step`.

`pace` is each measurement's spread across the session, with the number of turns
it was computed over. `meta` is what is true of the file itself, including
`closed_by`: `recovery` means the record was salvaged after the session's voice
died and may be incomplete.

`unturned` counts the raw records that carry no turn. It is usually most of
them, because recognition, synthesis and transport records are not stamped with
a turn; it is not an error.

`include_events=True` adds the raw records underneath the turns — every message
in both directions, which is a lot of them. `limit` bounds those and never the
turns. [The wire](/reference/wire/) names every message.

## What the milestones contain

The `events` on `get_session` are Voqalize's own account of what it did: created,
something connected, it ended. None is ever dropped. The payloads on
`session.created` answer most of "the call connected and nothing I expected
happened":

- **`recording_enabled` and `recording_source`** — whether this call was recorded
  and which rule decided. See [recordings](/operate/recordings/).

Each event carries `actor_id` — the raw id of what caused it — and `actor`, that
person as `{id, email, name}` when a person did it (archiving the session in the console, say)
and `null` when Voqalize itself did.

Because they are written during the call, the milestones are the cheap answer to
"how far did this call get" — and the only answer while it is still running.

## Check availability before you conclude anything

The record and the logs are each uploaded **when the call ends**. There is no
tail of a live call. So a read can come back empty for more than one reason,
and the response says which — `record` on `get_call_record`, `logs_availability`
on `get_session_logs`:

| Value | What it means |
|---|---|
| `found` | The file was read. |
| `missing` | No file at all — the call is still running, the upload has not finished, or it failed. `files` on `get_session` says which. |
| `unavailable` | The store itself could not be read, or, for the record, the file is a version Voqalize cannot read, which `detail` names. |

**An empty list is not the same fact as any of those**, and treating it as "the
call was silent" is the mistake this field exists to prevent. When the record is
`missing`, read the milestones: they say whether anything ever connected.

## Whether each file arrived

`get_session` carries `files` once the session ends — one entry each for
`call_record`, `logs` and `recording`:

| `status` | What it means |
|---|---|
| `expected` | Voqalize owes this file and has not yet said what became of it. |
| `uploaded` | The file is in storage; `size_bytes` is its size. A recording rebuilt after the session was interrupted carries a `reason`: it may end early. |
| `failed` | There is no usable file: the upload did not succeed, or nothing recorded could be read. `reason` says which. |
| `skipped` | There was never going to be a file — recording was off, or nothing connected; `reason` says which. |
| `lost` | An hour after the session ended, nothing had reported the file and storage did not hold it. |

The overall `status` is `pending` while any file is `expected`, `complete` when
every file is `uploaded` or `skipped`, and `incomplete` when one is `failed` or
`lost`. `deadline_at` is when an `expected` file is looked up in storage;
`settled_at` is when the last file settled. A report that arrives after that
lookup replaces what it inferred.

## Reading the logs

`get_session_logs` returns Voqalize's timeline for the call: WebRTC and ICE,
speech in and out, the brain WebSocket, teardown.

`level` is a floor — start at `INFO`, drop to `DEBUG` once you know roughly where
the problem is. `service` narrows to one surface; take its value from a line you
have read rather than hard-coding it, because the names can change.

To find a turn that said nothing, look in your brain's own logs for the `turn:`
lines and filter for `speechless=yes`: the model acted and sent no speech. That
is the turn behind the "taking longer than I expected" line.

Do not write assertions against their wording. That is what the record is
for.

## There is no general log search

No free-text query and no arbitrary time range: every read starts from a
session you are authorized to see. Find the session with `list_sessions` first.

## Your half is still yours

These are Voqalize's records of the call. Your brain runs in your environment and
logs where you put it. `session.id` is the same string on both sides, so joining
them is a grep — and your side is where `on_finalize` recorded what the user
actually heard.

The join only works if your lines carry the id, and **the SDK has already put it
there**: both entry points wrap every session in a logging context, so a bare
`from loguru import logger` anywhere in your brain — and in any task it spawns —
logs with the call attached. You thread nothing through.

What is left to you is one line at your own entrypoint, because a library has no
business replacing your process's log handlers:

```python
from voqalize.sdk import configure_logging

configure_logging(json_logs=True)     # only if you have no loguru setup of your own
```

Without a sink that prints those fields, they are computed and thrown away. If
you already configure loguru, add `{extra}` to your format instead. Signatures and the rest are in
the [Brain API](/reference/brain/#logging).

**Log ids whole.** A truncated id matches nothing on Voqalize's side.

## Read next

- [Troubleshooting](/operate/troubleshooting/): symptoms, causes and fixes.
- [Recordings](/operate/recordings/): when the events and the logs both look right and the call still sounded wrong.
- [MCP server](/reference/mcp/): every tool's signature.
