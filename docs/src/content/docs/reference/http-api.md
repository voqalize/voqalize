---
title: HTTP API
description: Two routes take an sk_ key, sessions.connect to start a session and sessions.get_recordings to read its recordings; catalog.get is public; everything else is on the MCP server.
---

`sessions.connect` takes an API key, and it starts a session:

```
POST https://signal.voqalize.com/api/v1/sessions.connect
Authorization: Bearer sk_…
Content-Type: application/json
```

[`sessions.get_recordings`](#recordings-sessionsget_recordings) takes an `sk_`
key and reads a session's recordings, for your server to copy them. One more
route is public and takes no key at all:
[`catalog.get`](#the-catalog-catalogget), the values a session's `config`
accepts. Everything else (creating an agent, setting its `brain_url`, minting
and revoking keys, reading sessions, logs and usage) is on
[the MCP server](/reference/mcp/), authenticated as a person, with approval of each client.

## The request body

The body is **strict**: an undeclared top-level key is a `422` naming it.

| Field | | |
|---|---|---|
| `agent_id` | required | Which agent answers. The key is scoped to it. |
| `init` | optional | An opaque JSON object your brain reads as `session.init`. It is stored on the session, so send identifiers, not personal data; see [Context and history](/build/brain/context/). |
| `config` | optional | This session's `tts`, `stt`, `idle`, `ack`, `redial` and `late`, plus `record`. Parsed as canonical proto3 JSON; the values are in [the catalog](/reference/catalog/). |
| `display_name` | optional | A label for your own console and lists. |
| `metadata` | optional | A flat string map for correlating the session with your systems. At most **10 keys**, each value at most **256 characters**. |

- **`redial`** is `{"enabled": bool}`. Off unless set: a dropped brain socket ends
  the call. On, Voqalize dials `brain_url` again. See
  [Surviving a redeploy](/build/hosting/#surviving-a-redeploy).
- **`late`** is `{"enabled": bool, "after_ms": 5000–120000, "text": string}`: the
  line spoken when a turn has produced no audio for `after_ms`. On by default,
  15000 ms, and `text` is at most 200 characters.
- **`ack`** is `{"enabled": bool}`, on by default. **`idle`** is
  `{"timeout_ms": n}`, and `0` turns idle detection off.

Which key to hold, and what a `pk_` may and may not set, is in
[Connect your app](/build/connect/) and [Recordings](/operate/recordings/).

## The response

The client's connect params, and nothing else:

| Field | |
|---|---|
| `webrtc_request_params` | Where and how the transport sends its offer. |
| `session_id` | The session, the same id your brain is dialled with. |
| `ice_config` | The relay servers for this session, when there are any. |

Pass it to the client's `connect` with the one `Headers` line in
[Connect your app](/build/connect/#the-one-line-you-write-yourself), not to
`startBotAndConnect`, which leaves nowhere to add that line. To read the session
afterwards, use `get_session` on the MCP server.

## How a session ends

`sessions.connect` does not report the end. Read it later with `get_session`:
`end_reason` is one of `user_hung_up`, `user_dropped`, `agent_hung_up`,
`idle_timeout`, `max_duration` (the one-hour cap), `brain_disconnected`,
`brain_unreachable`, `never_connected`, `runtime_error` and `drain_timeout` (the
voice node was restarting and the call outlasted the drain).

## Errors and the rate limit

Every error is one envelope, `{error: {code, message, details}, info,
correlation_id}`. The codes `sessions.connect` returns are in
[Connect your app](/build/connect/#when-it-fails) and
[Error codes](/reference/errors/#refused-before-your-brain-is-dialled). Quote the
`correlation_id` when you ask us about one.

`sessions.connect` is rate limited per organization. A refused request is a `429` with a
`Retry-After` header in seconds: wait that long and send it again.

## Recordings: `sessions.get_recordings`

```
GET https://app.voqalize.com/api/v1/sessions.get_recordings?session_id=<session_id>
Authorization: Bearer sk_…
```

**Auth: an `sk_` key only**, and it reads only its own agent's sessions. A `pk_`
is a `403` with code `secret_key_required`; another agent's session is a `404`,
the same as a missing one. The response is every recorded file with a
short-lived `download_url`, its `crc32c`, and a `recording_status` that says
whether to come back. The parameters, the statuses and a copy job are in
[Fetching recordings from your server](/operate/recordings/#fetching-recordings-from-your-server).

## The catalog: `catalog.get`

```
GET https://app.voqalize.com/api/v1/catalog.get
```

**Auth: none.** It is public, answers the same document to everyone, and may be
cached for 60 seconds. It is what Voqalize serves right now:

| Field | |
|---|---|
| `voices` | Each voice's `id` (what `tts.voice` takes), `name`, `display`, `engine` and the `languages` it speaks. |
| `open` | Prefixes under which any voice id is accepted. |
| `rules` | How ids and language tags are matched, in words, or `null`. |
| `languages` | The languages the recognizer hears: `name`, `code`, `display_name`. |
| `characters` | The avatar characters: `name`, `gender`, `age`, `ethnicity`, `tags`, `suggested_voices`, `languages`. |
| `avatar_package` | The `@voqalize/avatar` release those characters belong to. |
| `stale` | `{voices, languages}`, `true` while that list is being re-read. |

Every field, and the tables rendered from it, is in
[the catalog](/reference/catalog/#the-live-catalog).

## Management is on MCP, by design

Every API key names one agent, so no key can create an agent or mint another
key. Management therefore runs on [the MCP server](/reference/mcp/), where your
coding agent signs in as a person, you approve each client, and no long-lived organization-wide credential sits in
an environment variable.

If your integration cannot hold an OAuth client (a CI job that provisions
agents, or a product creating organizations for its own customers), **ask us**:
HTTP access to the operations you need can be enabled for your account.

## Read next

- [Connect your app](/build/connect/): the request, and which key to hold.
- [The MCP server](/reference/mcp/): the management surface, tool by tool.
- [The catalog](/reference/catalog/): every voice, language and character, live.
- [Keys and authentication](/build/keys/): `sk_` and `pk_`, and rotation.
