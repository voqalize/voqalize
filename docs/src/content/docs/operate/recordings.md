---
title: Recordings
description: Recording is off unless the agent's default or the connect config.record turns it on, and a publishable key cannot turn it on; get_recordings returns one file per role with a short-lived URL, and your server downloads them with the public API.
---

Recording is **off unless the agent's default or the connect `config.record`
turns it on**, and it is decided for each call, at the moment the session is
minted. Most calls have none, and an empty list from `get_recordings`
is a real answer rather than a missing one.

## Who decides

The `record` value in `sessions.connect`'s `config` takes precedence over the
agent default, so your server can apply the user's consent for each session.

| `config.record` | What happens |
|---|---|
| `record: true` | Recorded |
| `record: false` | Not recorded, whatever the agent's default says |
| omitted | The agent's configured default, which itself defaults to off |

## A publishable key can turn recording off, not on

:::caution[`record: true` with a `pk_` is refused]
A `pk_` ships in page source, so it may honour an opt-out but cannot authorize
storing new audio or video. `record: true` from a `pk_` is a `400` with code
`recording_not_permitted`, and no session starts. Send it from your server with
the `sk_` instead.
:::

A `pk_` embed that wants recording sets the **agent's** default, which its owner
controls: `update_agent(recording=true)` over
[the MCP server](/reference/mcp/), or the same switch in the console.

See [keys and authentication](/build/keys/).

## What you get back

`get_recordings(organization, session_id)` returns one entry **per role**. Every
recorded session has the audio roles: `user_audio` (the user's microphone),
`agent_audio` (what was spoken back) and `audio` (those mixed). Each reports an
entry whatever happened to it, so you can tell "the agent never spoke" from "the
agent was not recorded".

A session whose page turned on the camera or shared a screen also has a video
file for each lane:

| Role | `content_type` | What it is |
|---|---|---|
| `camera`, `screen` | `video/webm` | Each lane as the browser sent it, VP8. A lane the page never turned on has no entry. |

So a recording is the audio files, plus a camera file and a screen file when
the page turned those lanes on.

`camera` and `screen` also carry a `timeline`: when the lane was on, when its
picture froze and why, its resolution over time, and whether it is in sync with
the audio. It is `null` on every other role and on a lane whose render failed.
[Camera and screen](/build/video/#the-timeline-off-is-not-frozen) turns the
lanes on, and reads the timeline field by field.

**`audio` is the one to play back.** Inspect the separate tracks when you need
the channels apart. `audio` is mixed from both, so it renders only when both
did.

Every file, video included, carries the same `started_at`, `ended_at` and
`duration_secs` and runs from the moment the session connected to the moment it
ended, gaps padded with silence. So a moment in the session's events is the same
offset in every file, and an audio track is as long as the
[usage](/operate/usage/) counted. Each entry also carries its `state`,
`size_bytes`, `content_type` and any `failure_reason`.

## Recording is captured, then rendered

During the session Voqalize captures each recorded track raw; when it ends, it
renders `user_audio.webm`, `agent_audio.webm`, `audio.webm`, any `camera.webm`
and `screen.webm`. Only the rendered files are kept: the raw capture is not
stored, so `capture_object` is an empty string for sessions recorded since
2026-11-26. Older sessions still carry theirs.

## What each state says is in storage

| `state` | What is in storage |
|---|---|
| `completed` | The rendered file. This is the one to play. |
| `unrendered` | No usable rendered file. `failure_reason` says why. |
| `failed` | Nothing. The upload to storage failed. |

A render that produced only a partial file stores it as `{role}.failed.webm`,
so it is never mistaken for the rendered file.

## Whether the recording arrived

```python
get_session(organization, session_id)["files"]["recording"]
# {"status": "uploaded", "reason": null, "size_bytes": 412331, "updated_at": "…"}
```

Read this before concluding that an empty `get_recordings` list means the
call was not recorded. An `uploaded` recording with a `reason` was rebuilt
after an interruption: it plays, and it may end before the session did. Every
status and when it settles: [Whether each file arrived](/operate/reading-a-call/#whether-each-file-arrived).

## The download URL is a credential

An entry in state `completed` carries a `download_url`: a short-lived signed URL
you fetch with a plain unauthenticated `GET`. An `unrendered` entry carries one
only when the render left a `{role}.failed.*` file behind, and that file is the
partial one rather than the rendered file.

It carries its own credential, so treat it as a secret. Do not write it anywhere
durable: not a ticket, a log line or a spreadsheet.

| `ttl_seconds` | |
|---|---|
| Range | 60 to 1200 seconds |
| Default | 1200 (twenty minutes) |

A download that starts before the URL expires runs to the end. Ask for a fresh
URL rather than holding one, including to resume a download.

Download a file you need to keep, and store it in your own system.

## From your server: the public API

A job on your server reads the same recordings with the agent's `sk_` key,
without a person or an MCP client:

```
GET https://api.voqalize.com/v1/sessions/{session_id}/recordings
Authorization: Bearer sk_…
```

Each entry carries a `content_url` on the same API, which redirects to a
short-lived storage link for the file, a `crc32c` checksum to verify the
download, and the answer carries a `recording_status` that says whether to come
back later. Every field, status and error is in
[the Voqalize public API](/reference/public-api/#recordings), and a complete
job that copies a session's files into your own storage is in
[Copy recordings to your storage](/operate/copy-recordings/).

## Which rule decided, after the fact

The call's `session.created` event carries `recording_enabled` and
`recording_source` — `client` when the mint request said so, `agent_default` when
it did not. That is how you answer "why was this call not recorded" without
guessing. See [Reading a call back](/operate/reading-a-call/).

`get_session` also carries the same recordings without URLs, for when you only
need to know whether any exist.

## Read next

- [Copy recordings to your storage](/operate/copy-recordings/): download, verify and keep each file from your server.

- [Reading a call back](/operate/reading-a-call/): the record first, logs second, audio last.
- [Keys and authentication](/build/keys/): why the key you hold changes what you may ask for.
- [Camera and screen](/build/video/): turning the video lanes on, and composing them yourself.
