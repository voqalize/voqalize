---
title: Copy recordings to your storage
description: A background job copies a session's recordings with the public API; it polls recording_status with backoff, downloads each content_url with resume, checks size and crc32c, then stores the file. One complete Python sample.
---

A background job on your server copies a session's recordings into your own
storage with the [public API](/reference/public-api/) and the agent's `sk_`
key. It needs no person and no MCP client, and it runs in four steps:

1. **Wait** until `recording_status` is no longer `processing`, backing off.
2. **Download** each entry that has a `content_url`, streaming to disk, and
   resume from where it stopped when the connection drops.
3. **Verify** the file against `size_bytes` and `crc32c`.
4. **Store** it in your bucket, archive or database.

Run it from a queue or a scheduled job, never in the request that ended the
call. A recording settles at the latest about an hour after the session ends,
and a `failed` answer is worth checking again for a day.

## When to stop asking

| `recording_status` | The job |
|---|---|
| `processing` | Waits and asks again: 30 seconds, doubling to at most 10 minutes. |
| `ready` | Copies every `completed` file. |
| `partial` | Copies the `completed` files. The others will not change. |
| `failed` | Checks again hourly for a day, because a late upload can turn it `ready`. Then gives up. |
| `off` | Stops. The session was not recorded. |

Every answer, whatever its status, is read entry by entry: an entry is copied
only when its `state` is `completed`. A `failed` or `partial` answer can list an
`unrendered` entry with a partial file; this job skips it, and the comment in
`copy_recordings` says where to change that.

## The job

It needs `httpx` and `google-crc32c` (`pip install httpx google-crc32c`), and
reads the key from `VOQALIZE_SECRET_KEY`. Replace `store` with your own code;
it is the one function you must write.

```python
import base64
import os
import time
from pathlib import Path

import google_crc32c
import httpx

voqalize = httpx.Client(
    base_url="https://api.voqalize.com/v1",
    headers={"Authorization": f"Bearer {os.environ['VOQALIZE_SECRET_KEY']}"},
    follow_redirects=True,  # the content endpoint answers 302; httpx drops the key on the way
    timeout=httpx.Timeout(30, read=120),
)


class Retry(Exception):
    """A response worth retrying: 429 or 5xx."""

    def __init__(self, wait: float):
        self.wait = wait


def check(r: httpx.Response) -> None:
    if r.status_code == 429:
        raise Retry(float(r.headers.get("Retry-After", "10")))
    if r.status_code >= 500:
        raise Retry(10)
    if r.status_code >= 400:
        if r.url.host != "api.voqalize.com":
            # The storage link refused (for example, it expired before the download
            # started). Its body is not ours and not JSON; the next attempt asks the
            # content endpoint for a fresh link.
            raise Retry(5)
        r.read()  # a streamed response has no body until it is read
        try:
            error = r.json()["error"]
            detail = f"{error['code']}: {error['message']} (request {error['request_id']})"
        except (ValueError, KeyError, TypeError):
            detail = f"{r.status_code}: {r.text[:200]}"
        raise RuntimeError(detail)


def list_recordings(session_id: str) -> dict:
    for _ in range(8):
        try:
            r = voqalize.get(f"/sessions/{session_id}/recordings")
            check(r)
            return r.json()
        except Retry as retry:
            time.sleep(retry.wait)
        except httpx.TransportError:
            time.sleep(10)
    raise RuntimeError(f"could not list the recordings of {session_id}")


def wait_until_settled(session_id: str) -> dict:
    delay, failed_since = 30.0, None
    while True:
        body = list_recordings(session_id)
        status = body["recording_status"]
        if status == "processing":
            time.sleep(delay)
            delay = min(delay * 2, 600)
        elif status == "failed":
            # Not final: a late upload can still turn it ready. Check hourly for a day.
            failed_since = failed_since or time.monotonic()
            if time.monotonic() - failed_since > 24 * 3600:
                return body
            time.sleep(3600)
        else:
            return body  # ready, partial or off


def download(entry: dict, path: Path) -> None:
    """Stream entry's file to path, resuming from what is already on disk."""
    size = entry["size_bytes"]
    for _ in range(10):
        have = path.stat().st_size if path.exists() else 0
        if have == size:
            return
        if have > size:
            path.unlink()  # not this file: start over
            have = 0
        # Always through the content endpoint: it hands out a fresh storage link each time.
        headers = {"Range": f"bytes={have}-"} if have else {}
        try:
            with voqalize.stream("GET", entry["content_url"], headers=headers) as r:
                check(r)
                # 206 continues the file; a 200 is the whole file again.
                with path.open("ab" if r.status_code == 206 else "wb") as f:
                    for chunk in r.iter_bytes(1 << 20):
                        f.write(chunk)
        except Retry as retry:
            time.sleep(retry.wait)
        except httpx.TransportError:
            time.sleep(5)  # the connection dropped: resume from what is on disk
    if not (path.exists() and path.stat().st_size == size):
        raise RuntimeError(f"could not download {entry['role']}")


def crc32c_of(path: Path) -> str:
    checksum = google_crc32c.Checksum()
    with path.open("rb") as f:
        for block in iter(lambda: f.read(1 << 20), b""):
            checksum.update(block)
    return base64.b64encode(checksum.digest()).decode()


# ---------------------------------------------------------------------------
# YOUR CODE: write the verified file to your own storage.
# Called once per file, after its size and checksum matched.
def store(session_id: str, entry: dict, path: Path) -> None:
    raise NotImplementedError("upload path to your bucket, archive or database")
# ---------------------------------------------------------------------------


def copy_recordings(session_id: str, workdir: Path) -> list[str]:
    """Copy every finished file of one session. Returns the roles stored."""
    body = wait_until_settled(session_id)
    stored: list[str] = []
    for entry in body["data"]:
        # Finished files only. To keep partial files too, also accept
        # state == "unrendered" when content_url is set, and name those files
        # f"{session_id}-{role}.failed.webm", as the download itself does.
        if entry["state"] != "completed" or not entry["content_url"]:
            continue
        path = workdir / f"{session_id}-{entry['role']}.webm"
        download(entry, path)
        if path.stat().st_size != entry["size_bytes"]:
            raise RuntimeError(f"{entry['role']}: size does not match")
        if entry["crc32c"] and crc32c_of(path) != entry["crc32c"]:
            path.unlink()  # damaged: the next run downloads it again
            raise RuntimeError(f"{entry['role']}: checksum does not match")
        store(session_id, entry, path)
        path.unlink()
        stored.append(entry["role"])
    return stored
```

## What it relies on

- **The key never reaches storage.** The content endpoint answers `302` to a
  short-lived storage link, and httpx drops `Authorization` when it follows a
  redirect to another host. See
  [Download a recording](/reference/public-api/#download-a-recording).
- **Resume goes through the content endpoint.** A storage link is valid for 300
  seconds, so the job never keeps one. Each attempt asks the endpoint again with
  a `Range` header, and the new link answers `206` with the rest of the file.
- **A rerun is safe.** A file already complete on disk is not downloaded again,
  and a damaged one is deleted so the next run fetches it whole. Make `store`
  safe to call twice for the same file, for example by writing to a path named
  after the session and role.
- **A `404` or `409` is not retried.** `check` raises for both; they will not
  change by asking again. Which one means what is in
  [404 or 409](/reference/public-api/#404-or-409).
- **The rate limit is generous for this.** One listing per poll and one request
  per file is far below 300 requests a minute. On a `429` the job waits
  `Retry-After` seconds.

## Read next

- [Voqalize public API](/reference/public-api/): every field, the error codes,
  and the same calls in curl, Node and Go.
- [Recordings](/operate/recordings/): who turns recording on, and what each
  file contains.
- [Camera and screen](/build/video/): reading the `camera` and `screen` files
  and their timeline.
