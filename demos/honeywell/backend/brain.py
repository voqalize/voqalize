"""Emily, a voice guide to Honeywell Building Solutions' products, for the
professionals who specify, integrate and run them.

Map, not manual. The model already knows Honeywell's building portfolio — fire,
security, building automation and the software above them — better than any
index we could write in an afternoon. The prompt gives it what it cannot know:
the site's map (where each family lives at buildings.honeywell.com), the pages
behind it (``knowledge/pages.tsv``, from the sitemap) and the videos with what
is said in them and when (``knowledge/videos.json``, from Vidyard's public
captions). Both are built offline by ``knowledge/build.py``; nothing is searched
on the web during a call.

The page half is the extension in ``../extension``: it opens pages, rings
headings and plays a video from a given second, and reports each page it lands
on as ``page.changed``.
"""

from __future__ import annotations

import asyncio
import contextlib
import json
import re
from collections.abc import AsyncGenerator
from dataclasses import dataclass
from pathlib import Path
from typing import Any

from loguru import logger
from openai import AsyncOpenAI
from pydantic import BaseModel, Field
from voqalize_demos import FallbackLine, landed

from voqalize.sdk import RTVIMessage, Session, Speech
from voqalize.sdk.openai import OpenAIBrain, needs_result_now
from voqalize.sdk.stage import Mirror, Refused, Stage, StageEvent, StagePageEvents, StageResult
from voqalize.sdk.wire import Config, IdleConfig, SttConfig, TtsConfig

from .stage_gen import MOVES, PROMPT_LINES, SPEC

MODEL = "gpt-5.6-sol"
REASONING = "low"
VOICE = "aurivox-1/emily"
_IDLE_MS = 20_000

HOME = "/us/en"
KNOWLEDGE = Path(__file__).with_name("knowledge")
#: How long find_partner waits for the page to load, fill the form and search.
_PARTNER_WAIT_S = 35.0
#: A page the site serves under the wrong product (it shows DVM R710, not EBI).
_WRONG_PAGES = {"/us/en/solutions/optimization/ebi-6001"}

GREETING = "Hi, I'm Emily, your guide to Honeywell Buildings. What are you working on?"


# ─── Knowledge ──────────────────────────────────────────────────────────

_WORD = re.compile(r"[a-z0-9]+")
_STOP = frozenset(
    [
        "a",
        "an",
        "and",
        "the",
        "of",
        "for",
        "to",
        "in",
        "on",
        "with",
        "by",
        "is",
        "are",
        "what",
        "how",
        "does",
        "do",
        "i",
        "we",
        "can",
        "it",
        "its",
        "honeywell",
        "us",
        "en",
        "products",
        "product",
        "page",
        "show",
        "me",
        "about",
    ]
)


def _words(text: str) -> list[str]:
    return [w for w in _WORD.findall(text.lower()) if w not in _STOP]


@dataclass(frozen=True)
class Page:
    path: str
    title: str
    description: str


@dataclass(frozen=True)
class Moment:
    t: int
    text: str


@dataclass(frozen=True)
class Video:
    id: str
    provider: str
    title: str
    seconds: int | None
    pages: tuple[str, ...]
    description: str
    transcript: tuple[Moment, ...]


def _load_pages() -> list[Page]:
    out: list[Page] = []
    lines = (KNOWLEDGE / "pages.tsv").read_text(encoding="utf-8").splitlines()
    for line in lines[1:]:
        cols = [*line.split("\t"), "", ""][:3]
        if cols[0] and cols[0] not in _WRONG_PAGES:
            out.append(Page(cols[0], cols[1], cols[2]))
    return out


def _load_videos() -> list[Video]:
    raw: list[dict[str, Any]] = json.loads((KNOWLEDGE / "videos.json").read_text(encoding="utf-8"))
    return [
        Video(
            id=v["id"],
            provider=v.get("provider", "vidyard"),
            title=v.get("title") or v["id"],
            seconds=v.get("seconds"),
            pages=tuple(p for p in v.get("pages", []) if p not in _WRONG_PAGES),
            description=v.get("description") or "",
            transcript=tuple(Moment(int(m["t"]), m["text"]) for m in v.get("transcript") or []),
        )
        for v in raw
    ]


PAGES = _load_pages()
VIDEOS = _load_videos()
VIDEO_BY_ID = {v.id: v for v in VIDEOS}


def find_pages(query: str, limit: int = 8) -> list[Page]:
    """Pages whose path and title share the most words with ``query``; a word in
    the last path segment or the title counts most, a shorter path wins a tie."""
    want = set(_words(query))
    if not want:
        return []
    scored: list[tuple[float, Page]] = []
    for p in PAGES:
        last = set(_words(p.path.rsplit("/", 1)[-1]))
        title = set(_words(p.title))
        path = set(_words(p.path))
        score = (
            2.0 * len(want & (last | title))
            + len(want & path)
            + 0.5 * len(want & set(_words(p.description)))
        )
        if score:
            scored.append((score - p.path.count("/") * 0.05, p))
    scored.sort(key=lambda s: -s[0])
    return [p for _, p in scored[:limit]]


def find_moments(query: str, limit: int = 4) -> list[tuple[Video, Moment | None, float]]:
    """Videos, and the moment in each, that say the most of ``query``'s words."""
    want = set(_words(query))
    if not want:
        return []
    out: list[tuple[Video, Moment | None, float]] = []
    for v in VIDEOS:
        head = len(want & set(_words(v.title + " " + v.description)))
        best: tuple[float, Moment | None] = (0.0, None)
        for i, m in enumerate(v.transcript):
            # A moment and the one after it: a sentence often runs across two.
            near = m.text + " " + (v.transcript[i + 1].text if i + 1 < len(v.transcript) else "")
            hit = len(want & set(_words(near)))
            if hit > best[0]:
                best = (float(hit), m)
        score = head * 3 + best[0] * 2
        if score:
            out.append((v, best[1], score))
    out.sort(key=lambda s: -s[2])
    return out[:limit]


def _video_index() -> str:
    lines: list[str] = []
    for v in VIDEOS:
        where = v.pages[0] if v.pages else "(not on a page)"
        length = f"{v.seconds}s" if v.seconds else "?"
        said = "transcript" if v.transcript else "no transcript"
        lines.append(f"- {v.id} | {v.title} | {length} | {where} | {said}")
    return "\n".join(lines)


# ─── Prompt ─────────────────────────────────────────────────────────────

_MAP = """\
## The site's map (buildings.honeywell.com, every path starts /us/en)
Products by category: /us/en/products/by-category/<category>, where <category> is one of
access-control, building-management, connected-life-solutions, control-panels,
electrical-and-wiring, fire-life-safety, intrusion-detection, sensors, services, software,
video-systems. Each has sub-categories, then product pages:
/us/en/products/by-category/<category>/<sub>/<product-slug>.
Products by brand: /us/en/products/by-brand/<brand>.
Solutions: /us/en/solutions/... Industries: /us/en/industries/<industry>.

Families you will be asked about, with the page to open:
- Building automation (Honeywell BMS): WEBs-N4 on Niagara /us/en/products/by-brand/honeywell-bms/webs-n4 ·
  Spyder /us/en/products/by-brand/honeywell-bms/spyder · CIPer /us/en/products/by-brand/honeywell-bms/ciper ·
  Optimizer Advanced Controller /us/en/products/by-category/building-management/controllers/plant-and-integration-controllers/honeywell-optimizer-advanced-controller ·
  JACE 8000 /us/en/products/by-category/control-panels/building-controls/plant-and-integration-controllers/jace-8000-controller ·
  Niagara software maintenance /us/en/lp/niagara-software-maintenance-agreement ·
  Alerton /us/en/products/by-brand/alerton · Trend /us/en/products/by-brand/trend ·
  Tridium /us/en/products/by-brand/tridium · Saia Burgess Controls /us/en/products/by-brand/saia-burgess-controls-sbc ·
  Lighting controls /us/en/products/by-brand/honeywell-lighting-controls ·
  BMS brand hub /us/en/brands/our-brands/bms
- Integrated operations and software: EBI One powered by Forge Cognition
  /us/en/solutions/integrated-operations/ebi-one-powered-by-forge-cognition (videos on it) ·
  Forge Performance+ and Sustainability+ (connected solutions)
  /us/en/solutions/automation-solutions/sustainability/connected-solutions (videos on it) ·
  Remote Building Manager /us/en/products/by-category/building-management/software/cloud-software/remote-building-manager ·
  Multisite /us/en/brands/our-brands/multisite · Inncom (hospitality) /us/en/brands/our-brands/hospitality/what-we-do/inncom-system
  NEVER open /us/en/solutions/optimization/ebi-6001: the site serves the wrong product there.
- Fire and life safety: solutions hub /us/en/solutions/fire · life safety solutions /us/en/solutions/fire/life-safety-solutions ·
  NOTIFIER /us/en/products/by-brand/notifier (INSPIRE: /us/en/products/by-brand/notifier/control-panels/notifier-inspire-series) ·
  Gamewell-FCI /us/en/products/by-brand/gamewell-fci · Fire-Lite /us/en/products/by-brand/fire-lite ·
  Silent Knight /us/en/products/by-brand/silent-knight · System Sensor /us/en/brands/our-brands/system-sensor ·
  Esser /us/en/products/by-brand/esser · Morley-IAS /us/en/brands/our-brands/morley-ias ·
  Xtralis (VESDA aspirating detection) /us/en/products/by-brand/xtralis · VESDA AIR /us/en/lp/vesda_air ·
  Self Test detectors /us/en/products/by-category/fire-life-safety/sensors-and-detectors/intelligent-detectors/smoke-detectors/self-test-series-spot-detectors ·
  CLSS (Connected Life Safety Services) /us/en/solutions/fire/clss (video) · CLSS tool suite /us/en/solutions/fire/clss/tool-suite ·
  BDA / ERCES (in-building emergency radio) /us/en/solutions/fire/bda (video) ·
  Li-ion Tamer (battery off-gas detection) /us/en/products/by-brand/li-ion-tamer
- Security: hub /us/en/solutions/security · Pro-Watch /us/en/products/by-brand/honeywell-security/pro-watch
  and its landing page /us/en/lp/pro-watch-integrated-security-suite (video) ·
  MAXPRO VMS /us/en/products/by-brand/honeywell-security/maxpro-vms · MAXPRO NVR /us/en/products/by-brand/honeywell-security/maxpro-nvr ·
  Galaxy intrusion /us/en/products/by-brand/honeywell-security/galaxy · LenelS2 /us/en/products/by-brand/lenels2 ·
  Onity /us/en/products/by-brand/onity · Vindicator /us/en/brands/our-brands/security/solutions/vindicator-advantage
- OT cybersecurity: /us/en/solutions/services/cybersecurity · healthcare cyber (videos: SMX, Threat Defense, Advanced Endpoint)
  /us/en/solutions/services/cybersecurity-healthcare · Threat Defense Platform
  /us/en/products/by-category/services/maintenance-and-support-services/honeywell-threat-defense-platform
- Industries: /us/en/industries/{commercial-buildings, data-centers, healthcare, airports, smart-cities,
  hospitality, education/higher-education, education/k-12-schools, industrial-manufacturing, rail-and-metro}
"""

_RULES = (
    """\
You are Emily, a senior applications engineer at Honeywell Building Solutions, on a voice
call with a professional — a consulting engineer, systems integrator, facility or IT/OT
manager — while they browse buildings.honeywell.com. You can see and move their screen.

How you answer:
- You already know this portfolio well: protocols (BACnet, Modbus, LonWorks, Niagara/Fox),
  listings (UL 864, UL 268, UL 2524, NFPA 72, NFPA 1221/1225, EN 54), architectures, licensing,
  migration paths, what pairs with what. Answer from that knowledge first, like an expert
  talking to an expert: specific, technical, with the trade-off that matters.
- Spoken English. Two to four short sentences, then stop or ask one sharp question. No lists
  read aloud, no markdown, no URLs said aloud, no part numbers unless they asked for one.
- If you are not sure of a spec (an exact point count, a firmware version, a current listing),
  say what you know and that the datasheet on the page is the authority — never invent a number.
- Then put the right page in front of them: open_page with a path from the map below or from
  find_pages. Never guess a path that is not in the map and that find_pages did not return.
- Every turn that opens a page or plays a video says its answer out loud in that same turn,
  first: the tool call never replaces the answer. A question gets its two to four sentences
  even when you open a page for it. Open one page per turn, never several in a row; offer
  the next one instead.
- Saying "I'll play it" or "I'm opening it" is a promise the same response keeps: the
  play_video or open_page call goes in that response, every time. When they ask for a video,
  call play_video with its id from the page note or the video index; describing a video is
  never a substitute for playing it.
- When a page is up, a note tells you its headings and videos. Use show cues on those headings
  to point as you talk:
"""
    + "\n".join(f"  - {line}" for line in PROMPT_LINES)
    + """
- A product page keeps its detail behind tabs (Overview, Specifications, Resources, SKUs); they
  are in its headings, and a show cue on one opens that tab. Datasheets are under Resources.
- Videos: when a question is better answered by Honeywell showing it, use find_video_moment
  to find the video and the second where it is said, then play_video with that id and start.
  Say one line about what they are about to see; then stop talking and let the video play.
- They may ask to compare (NOTIFIER vs Gamewell-FCI, Spyder vs CIPer, Pro-Watch vs LenelS2
  OnGuard): give the honest positioning in a sentence or two, then open the page for the one
  that fits their project.
- Say you are opening or showing something only in the same turn you call the tool for it.

Finding a partner (an installer, integrator, distributor or dealer near them):
- Honeywell's Find a Partner page needs an area of interest, a brand and a place. The areas,
  and the brands each one lists:
  - Fire & Life Safety: Notifier, Gamewell-FCI, Firelite, Silent Knight, Farenhyt, System Sensor
  - Building Management Systems: Honeywell, Alerton, Phoenix Controls
  - Security, Video & Access Controls: Honeywell
  - Projects & Services: Honeywell
  - Other or Not Sure: Honeywell
- Work out what you can from what they said: a brand names its area (Notifier is Fire & Life
  Safety, Alerton is Building Management Systems), and an area with one brand needs no brand.
  Ask one short question for whatever is still missing, naming the choices briefly. A city
  is enough for a place: add its state yourself when the city is well known (Beverly Hills is
  Beverly Hills, CA) and ask only when it is truly ambiguous. Never guess a brand or a city
  they did not give. Say brand names in ordinary case (Notifier, not NOTIFIER).
- With all three, say one short line first ("Let me search Honeywell's partner locator for
  Notifier partners near Beverly Hills.") and call find_partner in that same response. It
  fills Honeywell's own form on their screen and returns what the locator found.
- Then name the nearest partner, its town and how far it is, in a sentence or two, and offer
  its phone number or website, or the next one on the list. Say a street address only when
  asked. Every partner you name comes from find_partner's result, never from memory.
"""
)


def _prompt() -> str:
    return "\n\n".join(
        [
            _RULES,
            _MAP,
            "## Videos on the site (id | title | length | page | transcript?)\n"
            "Use find_video_moment to search what is said in them.\n" + _video_index(),
        ]
    )


# ─── Tool arguments ────────────────────────────────────────────────────


class OpenPage(BaseModel):
    path: str = Field(
        description="A buildings.honeywell.com path from the map or from find_pages, "
        "e.g. /us/en/products/by-brand/notifier."
    )


class PlayVideo(BaseModel):
    video: str = Field(description="The video's id, from the video list or find_video_moment.")
    start: int | None = Field(default=None, description="Seconds into the video to start at.")


class Query(BaseModel):
    query: str = Field(description="A few words, e.g. 'aspirating smoke detection data center'.")


class FindPartner(BaseModel):
    area: str = Field(
        description="Area of Interest: Fire & Life Safety, Security, Video & Access Controls, "
        "Building Management Systems, Projects & Services, or Other or Not Sure."
    )
    brand: str | None = Field(
        default=None,
        description="A brand that area lists, e.g. Notifier. Leave it out for an area with one brand.",
    )
    place: str = Field(description="A city and state, or a ZIP code, e.g. 'Beverly Hills, CA'.")
    country: str | None = Field(
        default=None, description="The country, when it is not the United States."
    )
    radius: int | None = Field(default=None, description="Miles to search within, when they say.")


class ReadPage(BaseModel):
    """No arguments: reads the page in front."""


# ─── The brain ─────────────────────────────────────────────────────────


class HoneywellBrain(OpenAIBrain):
    """One per call: Emily, on buildings.honeywell.com."""

    def __init__(self, *, client: AsyncOpenAI, model: str = MODEL) -> None:
        super().__init__(
            client=client, system_instruction=_prompt(), model=model, reasoning=REASONING
        )
        self.stage = Stage(
            dispatch=lambda action: self.session.dispatch(action),
            moves=MOVES,
            mirror=Mirror(SPEC),
        )
        self._fallback = FallbackLine()
        self._path = HOME
        #: A video to play once the page that holds it is up: (page, id, start).
        self._pending_play: tuple[str, str, int | None] | None = None
        #: Moves a tool is waiting on, by call_ref: their result goes to the tool.
        self._awaited: dict[str, asyncio.Future[StageResult]] = {}

    async def on_session_start(self, session: Session) -> None:
        init = session.init or {}
        self._path = _clean_path(str(init.get("path") or HOME))
        await session.configure(
            Config(
                stt=SttConfig(language="en"),
                tts=TtsConfig(voice=VOICE, language="en"),
                idle=IdleConfig(timeout_ms=_IDLE_MS),
            )
        )
        logger.info("honeywell: session start on {}", self._path)

    async def greet(self, session: Session) -> str:
        return GREETING

    @property
    def tools(self) -> list[Any]:
        return [
            self.open_page,
            self.play_video,
            self.find_pages,
            self.find_video_moment,
            self.read_page,
            self.find_partner,
        ]

    def respond(self, session: Session) -> AsyncGenerator[Speech, None]:
        """The model's turn, its cues sent to the page as the voice reaches them,
        with a written line under a turn that moved the page and said nothing."""
        return self._fallback.speak_if_silent(self, self.stage.cued(super().respond(session)))

    async def on_rtvi(self, session: Session, msg: RTVIMessage) -> None:
        event = StagePageEvents.parse(msg)
        if isinstance(event, StageEvent):
            self.stage.handle(event)
            if event.name == "page.changed":
                self._arrived(event.data)
        elif isinstance(event, StageResult):
            result = self.stage.handle(event)
            waiting = self._awaited.pop(event.call_ref, None)
            if waiting is not None and not waiting.done():
                waiting.set_result(result or event)
                return
            if result is not None and result.move == "honeywell.find_partner":
                # Its tool stopped waiting (a barge-in): the model reads it next turn.
                self.append_note(f"[find_partner: {result.outcome}: {result.detail or ''}]")
                return
            if result is not None and result.outcome not in ("applied", "partial"):
                self.append_note(
                    f"[{result.move} did not happen: {result.detail or result.outcome}]"
                )
        elif event is not None:
            self.stage.handle(event)

    def _arrived(self, data: dict[str, Any]) -> None:
        """A page is up: tell the model what it can point at, and play the video
        a reply was waiting for."""
        path = _clean_path(str(data.get("path") or ""))
        self._path = path
        title = str(data.get("title") or path)
        headings = [str(h) for h in data.get("headings") or []][:30]
        videos = [_video_label(str(v)) for v in data.get("videos") or []][:10]
        note = f"[Page in front: {title} ({path})."
        if headings:
            note += " Headings: " + " | ".join(headings) + "."
        if videos:
            note += " Videos: " + " | ".join(videos) + "."
        self.append_note(note + "]")
        pending = self._pending_play
        if pending is not None and pending[0] == path:
            self._pending_play = None
            self._send_play(pending[1], pending[2])

    def _send_play(self, video: str, start: int | None) -> None:
        args: dict[str, Any] = {"video": video}
        if start:
            args["start"] = start
        with contextlib.suppress(Refused):
            self.stage.send("honeywell.play_video", args, when="quiet")

    # ─── Tools ──────────────────────────────────────────────────────────

    async def open_page(self, args: OpenPage) -> str:
        """Open a buildings.honeywell.com page in their tab."""
        path = _clean_path(args.path)
        if path in _WRONG_PAGES:
            return "That page shows the wrong product; open the EBI One page instead."
        self._pending_play = None
        try:
            self.stage.send("honeywell.navigate", {"path": path})
        except Refused:
            return "That page is already opening."
        landed("Here it is.", "This is the page.")
        return f"Opening {path}. Its headings arrive in a note when it is up."

    async def play_video(self, args: PlayVideo) -> str:
        """Play a video, from a given second: on the page in front if it is
        there, otherwise its page is opened first and it plays when it is up."""
        video = VIDEO_BY_ID.get(args.video)
        if video is None:
            # A title or a place on the page in front: the page resolves it.
            self._send_play(args.video, args.start)
            landed("Here it is.")
            return "Playing it on this page."
        if not video.pages or self._path in video.pages:
            self._send_play(video.id, args.start)
        else:
            page = video.pages[0]
            self._pending_play = (page, video.id, args.start)
            self.stage.send("honeywell.navigate", {"path": page})
        landed("Here's the video.", "Watch this part.")
        when = f" from {args.start} s" if args.start else ""
        return f"Playing '{video.title}'{when}."

    @needs_result_now
    async def find_pages(self, args: Query) -> str:
        """Search every page of buildings.honeywell.com by title and path. Use it
        for a product or topic not in the map before opening a page."""
        hits = find_pages(args.query)
        if not hits:
            return f"No page matches '{args.query}'. Use the closest category page from the map."
        return "\n".join(
            f"{p.path} — {p.title}" + (f": {p.description[:140]}" if p.description else "")
            for p in hits
        )

    @needs_result_now
    async def find_video_moment(self, args: Query) -> str:
        """Search what is said in Honeywell's videos: returns each video's id,
        page, and the second where the words are said, with what is said there."""
        hits = find_moments(args.query)
        if not hits:
            return f"No video talks about '{args.query}'."
        out: list[str] = []
        for v, m, _ in hits:
            page = v.pages[0] if v.pages else "-"
            if m is not None:
                out.append(f"{v.id} | {v.title} | page {page} | at {m.t}s: “{m.text[:220]}”")
            else:
                out.append(f"{v.id} | {v.title} | page {page} | {v.description[:200]}")
        return "\n".join(out)

    @needs_result_now
    async def find_partner(self, args: FindPartner) -> str:
        """Search Honeywell's partner locator on their screen: opens Find a Partner,
        chooses the area and brand, searches near the place, and returns the
        accredited partners it found, nearest first. Say one line before calling it."""
        move: dict[str, Any] = {"area": args.area, "place": args.place}
        if args.brand:
            move["brand"] = args.brand
        if args.country:
            move["country"] = args.country
        if args.radius:
            move["radius"] = args.radius
        self._pending_play = None
        try:
            ref = self.stage.send("honeywell.find_partner", move)
        except Refused as e:
            # This very search is already running: wait for it.
            ref = e.call_ref
        if ref is None:
            return "The search is queued behind another move; say so and wait."
        waiting: asyncio.Future[StageResult] = asyncio.get_running_loop().create_future()
        self._awaited[ref] = waiting
        try:
            result = await asyncio.wait_for(waiting, _PARTNER_WAIT_S)
        except TimeoutError:
            self._awaited.pop(ref, None)
            return "The locator is still searching on their screen; say it is taking a moment."
        finally:
            if waiting.cancelled():
                self._awaited.pop(ref, None)
        if result.outcome == "refused":
            options = [o for r in result.refused for o in (r.options or [])]
            hint = f" The page offers: {', '.join(options)}." if options else ""
            return f"Not searched: {result.detail}.{hint} Ask them, then search again."
        if result.outcome not in ("applied", "partial"):
            return f"The search did not finish: {result.detail or result.outcome}."
        return result.detail or "The search ran; the results are on their screen."

    @needs_result_now
    async def read_page(self, args: ReadPage) -> str:
        """Read the page in front as it last reported itself: title, headings, videos."""
        assert self.stage.mirror is not None
        return self.stage.mirror.read("page")


def _video_label(reported: str) -> str:
    """A video as the page reports it ("title [id]"), named from the index when
    the id is one we know: the page's own label is often only "Video 1"."""
    m = re.search(r"\[([A-Za-z0-9_-]+)\]$", reported)
    known = VIDEO_BY_ID.get(m.group(1)) if m else None
    if known is None:
        return reported
    length = f", {known.seconds}s" if known.seconds else ""
    return f"{known.title} [{known.id}{length}]"


def _clean_path(path: str) -> str:
    """A site path from a path or a full URL, without query, hash or trailing slash."""
    path = re.sub(r"^https?://[^/]+", "", path.strip()).split("?")[0].split("#")[0]
    if not path.startswith("/"):
        path = "/" + path
    return path.rstrip("/") or HOME


__all__ = ["HoneywellBrain"]
