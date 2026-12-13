"""Build Emily's pre-indexed knowledge of buildings.honeywell.com.

Run once, offline, from a crawl directory (the sitemap's URLs, the pages
fetched from it, and Vidyard's public player metadata):

    uv run python honeywell/backend/knowledge/build.py <crawl-dir>

Writes, beside this file:

- ``pages.tsv``: every /us/en page in the sitemap that a prospect would be
  sent to (products, solutions, industries, brands, campaign pages), with its
  title (the page's own ``<title>`` where it was fetched, else read off its
  slug) and its meta description where there was one;
- ``videos.json``: every video found on the site, the pages it is on, its
  length, its description and, where Vidyard publishes captions, its
  transcript in timestamped chunks, so the brain can start a video at the
  moment that answers a question.

Nothing here runs during a call.
"""

from __future__ import annotations

import csv
import html
import json
import re
import sys
import urllib.request
from pathlib import Path

HERE = Path(__file__).parent
PREFIX = "https://buildings.honeywell.com"
KEEP = (
    "/us/en/products/",
    "/us/en/solutions/",
    "/us/en/industries/",
    "/us/en/brands/",
    "/us/en/lp/",
)
CHUNK_SECONDS = 15


def slug_title(path: str) -> str:
    last = path.rstrip("/").rsplit("/", 1)[-1]
    return re.sub(r"\s+", " ", last.replace("-", " ")).strip().title()


def page_meta(file: Path) -> tuple[str, str]:
    s = file.read_text(errors="ignore")
    t = re.search(r"<title>([^<]*)", s)
    d = re.search(r'name="description"\s+content="([^"]*)"', s)
    title = html.unescape(t.group(1)).split("|")[0].strip() if t else ""
    desc = html.unescape(d.group(1)).strip() if d else ""
    return title, desc


def build_pages(crawl: Path) -> None:
    urls = [u.strip() for u in (crawl / "all_urls.txt").read_text().split() if u.strip()]
    fetched: dict[str, Path] = {}
    for sub in ("crawl", "crawlp"):
        for f in (crawl / sub).glob("*.html"):
            fetched["/us/en/" + f.stem.replace("__", "/")] = f
    rows: list[tuple[str, str, str]] = []
    seen: set[str] = set()
    for u in urls:
        path = u.removeprefix(PREFIX).rstrip("/")
        if not path.startswith(KEEP) or path in seen or path.endswith("-old"):
            continue
        seen.add(path)
        title, desc = page_meta(fetched[path]) if path in fetched else ("", "")
        rows.append((path, title or slug_title(path), desc[:240]))
    with (HERE / "pages.tsv").open("w", newline="") as f:
        w = csv.writer(f, delimiter="\t", lineterminator="\n")
        w.writerow(("path", "title", "description"))
        w.writerows(rows)
    print(f"pages.tsv: {len(rows)} pages")


def fetch(url: str) -> bytes:
    req = urllib.request.Request(url, headers={"User-Agent": "Mozilla/5.0"})
    with urllib.request.urlopen(req, timeout=20) as r:
        return r.read()


def vtt_chunks(vtt: str) -> list[dict[str, object]]:
    """Captions folded into chunks of about CHUNK_SECONDS, each with its start."""
    chunks: list[dict[str, object]] = []
    cur_start: int | None = None
    cur: list[str] = []
    for block in re.split(r"\n\s*\n", vtt):
        m = re.search(r"(\d+):(\d+):(\d+)[.,]\d+\s+-->|(\d+):(\d+)[.,]\d+\s+-->", block)
        if not m:
            continue
        if m.group(1):
            sec = int(m.group(1)) * 3600 + int(m.group(2)) * 60 + int(m.group(3))
        else:
            sec = int(m.group(4)) * 60 + int(m.group(5))
        text = " ".join(line for line in block.splitlines()[1:] if "-->" not in line).strip()
        text = re.sub(r"<[^>]+>", "", text)
        if not text:
            continue
        if cur_start is None:
            cur_start = sec
        cur.append(text)
        if sec - cur_start >= CHUNK_SECONDS:
            chunks.append({"t": cur_start, "text": " ".join(cur)})
            cur_start, cur = None, []
    if cur and cur_start is not None:
        chunks.append({"t": cur_start, "text": " ".join(cur)})
    return chunks


def build_videos(crawl: Path) -> None:
    videos: dict[str, dict[str, object]] = {}
    with (crawl / "videos.tsv").open() as f:
        for row in csv.DictReader(f, delimiter="\t"):
            vid = row["id"]
            v = videos.setdefault(
                vid,
                {
                    "id": vid,
                    "provider": row["provider"],
                    "title": row["title"].strip(),
                    "seconds": row["seconds"],
                    "pages": [],
                },
            )
            path = row["page"].removeprefix(PREFIX).rstrip("/") or "/us/en"
            pages = v["pages"]
            assert isinstance(pages, list)
            if path not in pages:
                pages.append(path)
    for vid, v in videos.items():
        if v["provider"] != "vidyard":
            continue
        meta_file = crawl / "vidyard" / f"{vid}.json"
        try:
            meta = (
                json.loads(meta_file.read_text())
                if meta_file.exists()
                else json.loads(fetch(f"https://play.vidyard.com/player/{vid}.json"))
            )
            ch = meta["payload"]["chapters"][0]
        except Exception as e:
            print(f"  {vid}: no metadata ({e})")
            continue
        v["title"] = (ch.get("name") or v["title"]).strip()
        v["seconds"] = ch.get("seconds") or v["seconds"]
        v["description"] = re.sub(r"\s+", " ", ch.get("description") or "").strip()[:400]
        caps = [
            c for c in ch.get("captions") or [] if c.get("language") == "en" and c.get("vttUrl")
        ]
        if caps:
            try:
                v["transcript"] = vtt_chunks(fetch(caps[0]["vttUrl"]).decode("utf-8", "ignore"))
            except Exception as e:
                print(f"  {vid}: captions failed ({e})")
    out = sorted(videos.values(), key=lambda x: str(x["title"]))
    (HERE / "videos.json").write_text(json.dumps(out, indent=1, ensure_ascii=False))
    print(
        f"videos.json: {len(out)} videos, {sum(1 for v in out if v.get('transcript'))} with transcripts"
    )


if __name__ == "__main__":
    crawl_dir = Path(sys.argv[1])
    build_pages(crawl_dir)
    build_videos(crawl_dir)
