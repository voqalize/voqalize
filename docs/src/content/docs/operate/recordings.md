---
title: Recordings
description: Recording is off unless the agent's default or the connect config.record turns it on, and a publishable key cannot turn it on; get_recordings returns one file per role with a short-lived URL, and your server reads the same with an sk_ key at sessions.get_recordings.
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

A session whose page turned on the camera or shared a screen also has video:

| Role | `content_type` | What it is |
|---|---|---|
| `camera`, `screen` | `video/webm` | Each lane as the browser sent it, VP8. A lane the page never turned on has no entry. |
| `composite` | `video/mp4` | The one to watch: the screen full-frame with the camera inset, or whichever lane the session had, over `audio`. H.264 and AAC. A session with no video has none. |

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
and `screen.webm`, then `composite.mp4`. Only the rendered files are kept: the
raw capture is not stored, so `capture_object` is an empty string for sessions
recorded since 2026-11-26. Older sessions still carry theirs.

## What each state says is in storage

| `state` | What is in storage |
|---|---|
| `completed` | The rendered file. This is the one to play. |
| `unrendered` | No usable rendered file. `failure_reason` says why. |
| `failed` | Nothing. The upload to storage failed. |

A render that produced only a partial file stores it as `{role}.failed.webm`
(`composite.failed.mp4` for the composite), so it is never mistaken for the
rendered file.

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

## Fetching recordings from your server

Your server reads a session's recordings over HTTP with the agent's `sk_` key,
so a background job can copy them into your own storage without a person or an
MCP client:

```
GET https://app.voqalize.com/api/v1/sessions.get_recordings?session_id=<session_id>
Authorization: Bearer sk_…
```

| Query parameter | | |
|---|---|---|
| `session_id` | required | The session, the `session_id` that `sessions.connect` returned. |
| `ttl_seconds` | optional | How long each `download_url` lives: 60 to 1200 seconds, default 1200. |

**Auth: an `sk_` key only.** A key reads only its own agent's sessions.

| Response | When |
|---|---|
| `200` | The session's recordings, below. |
| `401` | No key. |
| `403` | A `pk_` key, with code `secret_key_required`. |
| `404` | No such session, or the session belongs to another agent or another organization. The two are the same answer on purpose. |

The body is what [`get_recordings`](#what-you-get-back) returns, plus
`recording_status` and each entry's `crc32c`:

```json
{
  "session_id": "4f0c…",
  "recording_status": "ready",
  "recordings": [
    {
      "id": "9b1e…",
      "session_id": "4f0c…",
      "role": "camera",
      "state": "completed",
      "duration_secs": 715.16,
      "size_bytes": 231820171,
      "content_type": "video/webm",
      "started_at": "2026-12-15T09:12:04Z",
      "ended_at": "2026-12-15T09:23:59Z",
      "failure_reason": null,
      "capture_object": "",
      "timeline": { … },
      "crc32c": "yZRlqg==",
      "download_url": "https://…",
      "download_url_expires_at": "2026-12-15T10:02:11Z"
    }
  ]
}
```

Every field means what it means above, and the
[download URL is a credential](#the-download-url-is-a-credential) here too.

### `recording_status`: whether to come back

`recording_status` says, for the whole session, whether the recording is done
and what to do next:

| `recording_status` | What it means | What to do |
|---|---|---|
| `processing` | The session has not ended, or its files are not yet settled. | Ask again later, backing off. It settles at the latest about an hour after the session ends. |
| `ready` | Every audio, camera and screen file is `completed`. | Download every `completed` entry. |
| `partial` | At least one file is `completed` and at least one is `failed` or `unrendered`. | Download the `completed` entries. The others are final: asking again does not change them. |
| `failed` | No file is usable now. | Check again occasionally, for example hourly for a day: a recording that reached storage late can still turn `ready`. |
| `off` | The session was not recorded. | Stop. This is final. |

The status covers the audio, camera and screen files. The `composite`, when the
session has one, is listed with the others but does not count towards the
status, and it may still arrive after the status is `ready`. If you want it and
it is not yet `completed`, ask again later.

Whatever the status, read each entry's `state` before you download it. A
`failed` answer can still list entries with a `download_url`: the partial file
of an `unrendered` track, or a composite. Only a `completed` entry is the
rendered file.

The MCP tool [`get_recordings`](/reference/mcp/) returns the same
`recording_status`.

### Checking a download with `crc32c`

`crc32c` is the file's CRC32C checksum, base64-encoded, exactly as Google Cloud
Storage reports it. It is `null` when it could not be read; the `download_url`
is still good, and `size_bytes` is then your only check.

```python
import base64
import google_crc32c  # pip install google-crc32c

def crc32c_of(path: str) -> str:
    checksum = google_crc32c.Checksum()
    with open(path, "rb") as f:
        for block in iter(lambda: f.read(1 << 20), b""):
            checksum.update(block)
    return base64.b64encode(checksum.digest()).decode()

assert crc32c_of("camera.webm") == entry["crc32c"]
```

### A background job that copies a session's recordings

Poll until the status is no longer `processing` (and, on `failed`, keep
checking hourly for a day), download each `completed` entry with resume, check it, and hand it to your own storage. A URL that
expires mid-download is replaced by asking the route again, and the download
resumes where it stopped.

```python
import base64
import os
import time
from pathlib import Path

import google_crc32c
import httpx

API = "https://app.voqalize.com/api/v1/sessions.get_recordings"
AUTH = {"Authorization": f"Bearer {os.environ['VOQALIZE_SECRET_KEY']}"}


def get_recordings(session_id: str) -> dict:
    r = httpx.get(API, params={"session_id": session_id}, headers=AUTH, timeout=30)
    r.raise_for_status()
    return r.json()


def wait_until_settled(session_id: str) -> dict:
    delay, failed_since = 30, None
    while True:
        body = get_recordings(session_id)
        status = body["recording_status"]
        if status == "failed":
            # Not final: a late upload can still turn it ready. Check hourly for a day.
            failed_since = failed_since or time.monotonic()
            if time.monotonic() - failed_since > 24 * 3600:
                return body
            time.sleep(3600)
            continue
        if status != "processing":
            return body  # ready, partial or off
        time.sleep(delay)
        delay = min(delay * 2, 600)


def crc32c_of(path: Path) -> str:
    checksum = google_crc32c.Checksum()
    with path.open("rb") as f:
        for block in iter(lambda: f.read(1 << 20), b""):
            checksum.update(block)
    return base64.b64encode(checksum.digest()).decode()


def download(session_id: str, entry: dict, path: Path) -> None:
    url = entry["download_url"]
    for _ in range(10):
        have = path.stat().st_size if path.exists() else 0
        if have == entry["size_bytes"]:
            return
        headers = {"Range": f"bytes={have}-"} if have else {}
        try:
            with httpx.stream("GET", url, headers=headers, timeout=60) as r:
                if r.status_code in (400, 401, 403):
                    # The URL expired: ask for a fresh one and resume.
                    fresh = get_recordings(session_id)["recordings"]
                    url = next(e for e in fresh if e["id"] == entry["id"])["download_url"]
                    continue
                r.raise_for_status()
                # 206 continues the file; a 200 is the whole file again.
                with path.open("ab" if r.status_code == 206 else "wb") as f:
                    for chunk in r.iter_bytes(1 << 20):
                        f.write(chunk)
        except httpx.TransportError:
            time.sleep(5)  # the connection dropped: resume from what is on disk
    if not (path.exists() and path.stat().st_size == entry["size_bytes"]):
        raise RuntimeError(f"could not download {entry['role']}")


def store_in_my_storage(session_id: str, entry: dict, path: Path) -> None:
    """YOUR CODE: write the file to your own bucket or archive."""
    raise NotImplementedError


def copy_recordings(session_id: str, workdir: Path) -> None:
    body = wait_until_settled(session_id)
    if body["recording_status"] in ("off", "failed"):
        return
    for entry in body["recordings"]:
        if entry["state"] != "completed":
            continue
        path = workdir / f"{session_id}-{entry['role']}"
        download(session_id, entry, path)
        if path.stat().st_size != entry["size_bytes"]:
            raise RuntimeError(f"{entry['role']}: size does not match")
        if entry["crc32c"] and crc32c_of(path) != entry["crc32c"]:
            path.unlink()  # corrupt: the next run downloads it again
            raise RuntimeError(f"{entry['role']}: checksum does not match")
        store_in_my_storage(session_id, entry, path)
```

Run it from a queue or a scheduled job, not in the request that ended the call:
`wait_until_settled` can take as long as the session plus about an hour, and a
day more when the answer is `failed`.

## Which rule decided, after the fact

The call's `session.created` event carries `recording_enabled` and
`recording_source` — `client` when the mint request said so, `agent_default` when
it did not. That is how you answer "why was this call not recorded" without
guessing. See [Reading a call back](/operate/reading-a-call/).

`get_session` also carries the same recordings without URLs, for when you only
need to know whether any exist.

## Read next

- [Reading a call back](/operate/reading-a-call/): the record first, logs second, audio last.
- [Keys and authentication](/build/keys/): why the key you hold changes what you may ask for.
- [Camera and screen](/build/video/): turning the video lanes on, and composing them yourself.
