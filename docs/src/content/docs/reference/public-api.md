---
title: Voqalize public API
description: A REST API at https://app.voqalize.com/v1 that your server calls with an sk_ key; today it lists a session's recordings and downloads each file. Auth, rate limit, errors, every endpoint, calls in curl, Python, Node and Go.
---

The Voqalize public API is a REST API your server calls with the agent's `sk_`
key. It is served on the console's host, `app.voqalize.com`, under the `/v1`
path. Today it has one resource, a session's [recordings](#recordings): list
them, then download each file.

| | |
|---|---|
| Base URL | `https://app.voqalize.com/v1` |
| Auth | `Authorization: Bearer sk_…`, from your server only |
| Format | JSON responses; a download is a `302` to the file |
| Rate limit | 300 requests a minute per secret key, currently |
| OpenAPI | [`https://app.voqalize.com/v1/openapi.json`](#the-openapi-document) |

Every request is a read. Nothing in this API changes your agent, its sessions or
its recordings.

## Authentication

Send the agent's secret key as a bearer token on every request:

```
Authorization: Bearer sk_live_…
```

**Call it from your server only, never from a browser.** An `sk_` key is a
secret; a page that holds one gives it to every visitor. A publishable `pk_` key
is refused with `403` `forbidden`.

A key names one agent in one organization, and reads only that agent's
sessions. A session of another agent, or of another organization, is `404`
`not_found`: the same answer as a session that does not exist.

| You send | You get |
|---|---|
| No `Authorization` header, or one that is not `Bearer <key>` | `401` `unauthorized` |
| A key Voqalize does not know, or one that was revoked | `401` `unauthorized` |
| A `pk_` key | `403` `forbidden` |
| A key of an organization that is paused | `403` `forbidden` |

Cookies are never read. Mint, rotate and revoke keys as
[Keys and authentication](/build/keys/) describes.

## Rate limit

The current limit is **300 requests a minute for each secret key**. It is a
limit we enforce today, not a guarantee, so write your client to handle a `429`
whatever the number is.

Over the limit, a request is refused with `429` `rate_limited` and a
`Retry-After` header in seconds. Wait that long and send it again.

The limit counts requests under `/v1` only. The download from the
storage link a [content request](#download-a-recording) redirects to does not
count, and neither does anything your agent does with
[`sessions.connect`](/reference/http-api/).

## Errors

Every error response has the same body:

```json
{
  "error": {
    "code": "not_found",
    "message": "Session 4f0c8e2a-… not found.",
    "details": {},
    "request_id": "6f1d2c9e-8a47-4b0e-9d8f-3c2a1e5b7f40"
  }
}
```

Branch on `code`, which is stable. `message` is a sentence for a person and may
change. `details` holds more about some errors; a request whose parameters are
invalid carries `details.fields`, naming each field that was wrong.

| `code` | Status | What it means | What to do |
|---|---|---|---|
| `invalid_request` | `400` | A parameter is invalid, such as an unknown recording `role`. | Fix the request. `details.fields` says which part. |
| `unauthorized` | `401` | The key is missing, malformed, unknown or revoked. | Send a live `sk_` key. |
| `forbidden` | `403` | The key is a `pk_`, or the key's organization is paused. | Call from your server with the `sk_` key. A paused organization's keys are refused until it is resumed; contact us. |
| `not_found` | `404` | The session does not exist or belongs to another agent, or it has no entry for that role. | Check the `session_id` and the key's agent. |
| `not_ready` | `409` | The recording entry exists, but there is no file to download. | Read the entry's `state`; see [404 or 409](#404-or-409). |
| `rate_limited` | `429` | Over the [rate limit](#rate-limit). | Wait `Retry-After` seconds and retry. |
| `internal` | `500` | Something failed on our side. | Retry with backoff. If it persists, contact us with the `request_id`. |

An error body never contains a storage link or a file's location.

## The request id

Every response of the public API carries an `X-Request-Id` header: a success,
a `302` redirect and an error alike. An error also carries the same value in its
body as `request_id`. Log it beside the request. When you contact us about a
response, quote its request id; it is how we find that request.

## The OpenAPI document

```
GET https://app.voqalize.com/v1/openapi.json
```

An OpenAPI 3.1 document describing this API and nothing else: every endpoint
with its `operationId`, every response status with its schema, the `Error`
schema, the `302` with its `Location` header, and the bearer scheme. Its
`servers` entry is `https://app.voqalize.com`, and the paths start with `/v1`.

**It is public and needs no key.** Generate a typed client from it, or load it
into an API tool:

```sh
curl -sS https://app.voqalize.com/v1/openapi.json -o voqalize-openapi.json
```

## Recordings

A recorded session has one entry per **role**: the audio files, and a camera or
screen file when the page turned that lane on. Who decides whether a session is
recorded, and what each file contains, is in [Recordings](/operate/recordings/).
For a complete job that copies a session's files into your own storage, see
[Copy recordings to your storage](/operate/copy-recordings/).

| Role | `content_type` | What it is |
|---|---|---|
| `audio` | `audio/webm` | Both sides mixed. The one to play back. |
| `user_audio` | `audio/webm` | The user's microphone. |
| `agent_audio` | `audio/webm` | What the agent said. |
| `camera` | `video/webm` | The user's camera lane, VP8, as the browser sent it. |
| `screen` | `video/webm` | The user's shared screen, VP8, as the browser sent it. |

The two endpoints:

| Endpoint | `operationId` | |
|---|---|---|
| `GET /v1/sessions/{session_id}/recordings` | `listSessionRecordings` | [List a session's recordings](#list-a-sessions-recordings) |
| `GET /v1/sessions/{session_id}/recordings/{role}/content` | `getRecordingContent` | [Download a recording](#download-a-recording) |

### List a session's recordings

```
GET https://app.voqalize.com/v1/sessions/{session_id}/recordings
```

| Path parameter | |
|---|---|
| `session_id` | The session, the `session_id` that `sessions.connect` returned. |

There are no query parameters and no pages: the answer lists every file the
session has.

#### Call it

```sh
curl -sS "https://app.voqalize.com/v1/sessions/$SESSION_ID/recordings" \
  -H "Authorization: Bearer $VOQALIZE_SECRET_KEY"
```

```python
import os

import httpx

voqalize = httpx.Client(
    base_url="https://app.voqalize.com/v1",
    headers={"Authorization": f"Bearer {os.environ['VOQALIZE_SECRET_KEY']}"},
    follow_redirects=True,
    timeout=30,
)

r = voqalize.get(f"/sessions/{session_id}/recordings")
r.raise_for_status()
body = r.json()
print(body["recording_status"], [entry["role"] for entry in body["data"]])
```

```js
const res = await fetch(
  `https://app.voqalize.com/v1/sessions/${encodeURIComponent(sessionId)}/recordings`,
  { headers: { Authorization: `Bearer ${process.env.VOQALIZE_SECRET_KEY}` } },
);
if (!res.ok) throw new Error(`${res.status} ${await res.text()}`);
const body = await res.json();
console.log(body.recording_status, body.data.map((entry) => entry.role));
```

```go
type Recording struct {
	Role          string  `json:"role"`
	State         string  `json:"state"`
	ContentType   string  `json:"content_type"`
	SizeBytes     *int64  `json:"size_bytes"`
	FailureReason *string `json:"failure_reason"`
	CRC32C        *string `json:"crc32c"`
	ContentURL    *string `json:"content_url"`
}

type Recordings struct {
	SessionID       string      `json:"session_id"`
	RecordingStatus string      `json:"recording_status"`
	Data            []Recording `json:"data"`
}

func listRecordings(ctx context.Context, sessionID string) (*Recordings, error) {
	endpoint := "https://app.voqalize.com/v1/sessions/" + url.PathEscape(sessionID) + "/recordings"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+os.Getenv("VOQALIZE_SECRET_KEY"))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("%s: %s", resp.Status, msg)
	}
	var out Recordings
	return &out, json.NewDecoder(resp.Body).Decode(&out)
}
```

#### The response

```json
{
  "session_id": "4f0c8e2a-…",
  "recording_status": "ready",
  "data": [
    {
      "role": "camera",
      "state": "completed",
      "content_type": "video/webm",
      "size_bytes": 231820171,
      "duration_secs": 715.16,
      "started_at": "2026-12-15T09:12:04Z",
      "ended_at": "2026-12-15T09:23:59Z",
      "failure_reason": null,
      "timeline": {"episodes": [], "freezes": [], "resolutions": [], "sync": "sr", "truncated": false},
      "crc32c": "yZRlqg==",
      "content_url": "https://app.voqalize.com/v1/sessions/4f0c8e2a-…/recordings/camera/content"
    },
    {
      "role": "audio",
      "state": "completed",
      "content_type": "audio/webm",
      "size_bytes": 5730114,
      "duration_secs": 715.16,
      "started_at": "2026-12-15T09:12:04Z",
      "ended_at": "2026-12-15T09:23:59Z",
      "failure_reason": null,
      "timeline": null,
      "crc32c": "3Rk0Vw==",
      "content_url": "https://app.voqalize.com/v1/sessions/4f0c8e2a-…/recordings/audio/content"
    }
  ]
}
```

| Field | |
|---|---|
| `session_id` | The session you asked for. |
| `recording_status` | Whether the session's recording is settled, and what to do next. See [below](#recording_status-what-to-do-next). |
| `data` | One entry per role the session has. A session that was not recorded has an empty list. |

Each entry in `data`:

| Field | |
|---|---|
| `role` | `audio`, `user_audio`, `agent_audio`, `camera` or `screen`. |
| `state` | `completed`, `unrendered` or `failed`; see [Recordings](/operate/recordings/#what-each-state-says-is-in-storage). Only `completed` is the finished file. |
| `content_type` | The file's media type. |
| `size_bytes` | The file's size in bytes. Check the download against it. |
| `duration_secs` | The file's length in seconds. Every file runs the whole session. |
| `started_at`, `ended_at` | When the file starts and ends: the session's connect and end, the same for every file. |
| `failure_reason` | Why the file is not `completed`, or `null`. |
| `timeline` | On `camera` and `screen` only: when the lane was on, when its picture froze and why, and its resolution over time. `null` on the audio roles. Read field by field in [Camera and screen](/build/video/#the-timeline-off-is-not-frozen). |
| `crc32c` | The file's CRC32C checksum, base64. `null` when there is no file to download, or when it could not be read for this answer. See [Verify a download](#verify-a-download). |
| `content_url` | Where to [download](#download-a-recording) this file, with the same key. `null` when there is nothing to download. |

`content_url` is set when the file can be downloaded: on every `completed`
entry, and on an `unrendered` entry whose render left a partial file behind.
That partial file is not the finished recording; read `state` before you treat
a download as complete.

#### `recording_status`: what to do next

`recording_status` is computed for the whole session each time you ask. It
covers the audio, camera and screen files.

| `recording_status` | What it means | What to do |
|---|---|---|
| `processing` | The session is still live, or its files are not settled yet. It settles at the latest about an hour after the session ends. | Ask again later, with backoff. |
| `ready` | Every file is `completed`. | Download them all. |
| `partial` | Some files are `completed`, the others are not. | Download the `completed` ones. The others will not change: asking again does not help. |
| `failed` | No file is usable now. | Nothing to download as finished files. Check again occasionally, for example hourly for a day: a file that reached storage late turns the answer `ready`. |
| `off` | The session was not recorded. | Stop. |

Whatever the status, **read each entry's `state`**. A `failed` answer can still
list an entry with a `content_url`: the partial file of an `unrendered` track.
Download it if a partial file is useful to you, and do not mistake it for the
finished one.

### Download a recording

```
GET https://app.voqalize.com/v1/sessions/{session_id}/recordings/{role}/content
```

| Path parameter | |
|---|---|
| `session_id` | The session. |
| `role` | `audio`, `user_audio`, `agent_audio`, `camera` or `screen`. Anything else is `400` `invalid_request`. |

You rarely build this URL: it is the entry's `content_url`.

**The answer is a `302 Found`** with an empty body. Its `Location` is a
short-lived storage link for that one file, valid for 15 minutes. Like every
response of this API, it carries `Cache-Control: private, no-store`, so no
cache in between keeps it.

The file downloads with a `Content-Disposition: attachment` filename:
`{session_id}-{role}.webm` for a finished file, and
`{session_id}-{role}.failed.webm` for the partial file of an `unrendered`
entry, so the two are never mistaken for each other.

- **Follow the redirect.** Every client below does.
- **Never send your key to the storage link.** It carries its own credential,
  and your `Authorization` header must stay on `app.voqalize.com`. The standard
  clients drop `Authorization` when a redirect goes to another host: curl, httpx,
  Go's `net/http` and Node's `fetch` (Node 20 or later) all do. If yours does
  not, turn redirects off, read `Location`, and fetch it with no `Authorization` header.
- **Do not store the link.** It is a credential and expires in 15 minutes.
  Ask the content endpoint again whenever you need it.
- **A download that starts in time runs to the end**, however long it takes.
  The 15 minutes limit when a download may start, not how long it may run.

#### Call it

```sh
curl -fL -o camera.webm \
  "https://app.voqalize.com/v1/sessions/$SESSION_ID/recordings/camera/content" \
  -H "Authorization: Bearer $VOQALIZE_SECRET_KEY"
```

```python
# `voqalize` is the client from the list example: follow_redirects=True.
with voqalize.stream("GET", entry["content_url"]) as r:
    r.raise_for_status()
    with open(f"{session_id}-{entry['role']}.webm", "wb") as f:
        for chunk in r.iter_bytes(1 << 20):
            f.write(chunk)
```

```js
import { createWriteStream } from "node:fs";
import { Readable } from "node:stream";
import { pipeline } from "node:stream/promises";

const res = await fetch(entry.content_url, {
  headers: { Authorization: `Bearer ${process.env.VOQALIZE_SECRET_KEY}` },
});
if (!res.ok) throw new Error(`${res.status} ${await res.text()}`);
await pipeline(Readable.fromWeb(res.body), createWriteStream(`${sessionId}-${entry.role}.webm`));
```

```go
func download(ctx context.Context, contentURL, path string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, contentURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+os.Getenv("VOQALIZE_SECRET_KEY"))
	resp, err := http.DefaultClient.Do(req) // follows the 302 and drops Authorization
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("%s: %s", resp.Status, msg)
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
```

#### Resume an interrupted download

Call the content endpoint again with a `Range` header from the bytes you
already have. The header travels with the redirect, and the storage link answers
`206 Partial Content` with the rest of the file:

```sh
curl -fL -C - -o camera.webm \
  "https://app.voqalize.com/v1/sessions/$SESSION_ID/recordings/camera/content" \
  -H "Authorization: Bearer $VOQALIZE_SECRET_KEY"
```

A `200` instead of a `206` is the whole file again: start the file over. Do
not ask for a range when you already have `size_bytes` bytes; the file is
complete. Always resume through the content endpoint, never through a storage
link you kept: the link may have expired. The
[copy job](/operate/copy-recordings/) does this in Python.

#### 404 or 409

| Status | When | What to do |
|---|---|---|
| `404` `not_found` | The session does not exist, belongs to another agent, or has no entry for this role. A lane the page never turned on has no entry. | Stop asking for this role. |
| `409` `not_ready` | The entry exists, but it has no file to download: its `state` is `failed`, or `unrendered` with no partial file. | Read [`recording_status`](#recording_status-what-to-do-next) from the list endpoint and act on it. |

### Verify a download

`crc32c` is the file's CRC32C (Castagnoli) checksum: four bytes, big-endian,
base64-encoded. Compute the same over the file you downloaded and compare.
Check `size_bytes` too, and when `crc32c` is `null`, the size is your only
check.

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

```go
func crc32cOf(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := crc32.New(crc32.MakeTable(crc32.Castagnoli))
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(h.Sum(nil)), nil // Sum is big-endian
}
```

In Node, use any CRC32C package and base64-encode the four bytes big-endian.
A mismatch means the file is damaged: delete it and download it again.

## Read next

- [Copy recordings to your storage](/operate/copy-recordings/): a complete job
  that polls, downloads with resume, verifies and stores each file.
- [Recordings](/operate/recordings/): who turns recording on, and what each
  file and state contains.
- [Keys and authentication](/build/keys/): minting and rotating the `sk_` key.
- [HTTP API](/reference/http-api/): `sessions.connect`, the route that starts a
  session.
