"""KDEM's knowledge base: what Aria may answer from, and how it stays current.

No network: every page and sitemap here is synthetic, served by a fake fetcher.

What is worth pinning:

**Only what a visitor reads.** Theme chrome, popups, per-breakpoint copies, and
any element hidden or moved off-screen by its inline style are dropped with
their whole subtree.

**One URL per topic.** Spelling variants and the duplicate pages fold into the
canonical URL on the allowlist; test and placeholder pages are never pages.

**A refresh reads only what changed.** A moved ``lastmod`` is re-read, a new page
in an auto-add section is added, a new page anywhere else is held for review, a
page gone from the sitemap is dropped, and a failed sitemap read changes nothing.

Run: ``cd demos && uv run pytest tests/test_kdem_knowledge.py``
"""

from __future__ import annotations

import asyncio
import sys
from collections.abc import Callable
from dataclasses import replace
from datetime import UTC, datetime, timedelta
from pathlib import Path

import pytest
from voqalize_demos.discovery import _demos_root, _load_backend_package, discover

discover()
if "voqalize_demos._loaded.kdem" not in sys.modules:  # no routes.py yet: load it directly
    _load_backend_package("kdem", _demos_root() / "kdem" / "backend")

from voqalize_demos._loaded.kdem.knowledge import (  # noqa: E402
    ALLOWLIST,
    CORE,
    Allowlist,
    FetchResult,
    KnowledgeBase,
    KnowledgeService,
    RefreshPolicy,
    SitemapError,
    Snapshot,
    StoredPage,
    extract,
    normalize,
    refresh,
    tokens,
)

SITE = "https://karnatakadigital.in"
# Today, not a fixed date: the service judges how old news is by the real clock, so
# a site dated from a fixed day ages past its news window and these tests fail.
NOW = datetime.now(UTC).replace(microsecond=0)
FILLER = "neutral filler text that no visitor can see"


# ─── Visible text ─────────────────────────────────────────────────────────────


def _page(body: str, *, title: str = "Sample | KDEM") -> str:
    return f"""<!doctype html><html lang="en-US"><head><title>{title}</title>
<style>.x{{color:red}}</style><script>var hidden = "script text";</script></head>
<body class="page-template-default">
<header class="site-header"><nav><a href="/about-us/">About</a> Menu text</nav></header>
<div data-elementor-type="popup" class="elementor-location-popup"><p>Popup text</p></div>
{body}
<footer class="elementor-location-footer"><p>Footer text</p></footer>
</body></html>"""


def test_extract_keeps_the_body_and_drops_the_chrome() -> None:
    html = _page(
        """<main id="main" class="site-main"><article>
        <h1>Talent Accelerator</h1>
        <p>The programme trains <a href="/k-vlsi/">VLSI</a> designers.<br>Second line.</p>
        <form><label>Your name</label><input name="n"></form>
        <noscript>Enable scripts</noscript>
        <div class="elementor-hidden-desktop"><p>Mobile copy</p></div>
        <p class="screen-reader-text">Reader-only text</p>
        <aside>Sidebar text</aside>
        <div class="mec-event-export-module">+ Add to Google Calendar</div>
        <p>Share this event</p>
        <span class="elementor-counter-number" data-to-value="19000">0</span> Startups
        </article></main>"""
    )
    ex = extract(html, url=f"{SITE}/talent-accelerator/")
    assert ex.title == "Talent Accelerator"
    assert "The programme trains VLSI designers." in ex.text
    assert "Second line." in ex.text
    assert "19000" in ex.text
    for gone in (
        "Menu text",
        "Popup text",
        "Footer text",
        "script text",
        "color:red",
        "Your name",
        "Enable scripts",
        "Mobile copy",
        "Reader-only text",
        "Sidebar text",
        "Add to Google Calendar",
        "Share this event",
    ):
        assert gone not in ex.text, gone
    assert f"{SITE}/k-vlsi/" in ex.links
    assert f"{SITE}/about-us/" not in ex.links  # only in the nav


@pytest.mark.parametrize(
    "attrs",
    [
        'style="position:absolute;left:-9999px"',
        'style="position: fixed; top: -4500px; left: -4500px;"',
        'style="position:absolute; right:-80em"',
        'style="text-indent:-10000px"',
        'style="display:none"',
        'style="DISPLAY: none !important"',
        'style="visibility:hidden"',
        'style="opacity:0"',
        'style="font-size:0px"',
        'style="clip:rect(0,0,0,0);position:absolute"',
        'style="height:0;overflow:hidden"',
        'style="width:1px;height:1px;overflow:hidden"',
        "hidden",
        'aria-hidden="true"',
        'style="position:absolute;left:10000px"',
        'style="position:fixed;top:200vh"',
        'style="position:absolute;left:-150%"',
        'style="position:absolute;inset:0 0 0 -9999px"',
        'style="transform:translateX(-9999px)"',
        'style="transform: translate3d(0, -5000px, 0)"',
        'style="margin-left:-9999px"',
        'style="margin:-2000px 0 0 0"',
        'style="max-height:0;overflow:hidden"',
        'style="max-width:0px;overflow-x:hidden"',
        'style="color:transparent"',
        'style="color: rgba(0, 0, 0, 0)"',
    ],
)
def test_hidden_and_offscreen_subtrees_are_dropped(attrs: str) -> None:
    html = _page(
        f"""<main id="main"><article>
        <p>Visible paragraph about the seed fund.</p>
        <div {attrs}><p>{FILLER}</p><div><a href="/elsewhere/">{FILLER}</a></div></div>
        <p>Another visible paragraph.</p>
        </article></main>"""
    )
    ex = extract(html)
    assert FILLER not in ex.text
    assert f"{SITE}/elsewhere/" not in ex.links
    assert "Visible paragraph about the seed fund." in ex.text
    assert "Another visible paragraph." in ex.text


@pytest.mark.parametrize(
    "style",
    [
        "position:relative;left:-20px",
        "position:absolute;left:100px;top:40px",
        "position:fixed;left:50vw",
        "transform:translate(-50%, -50%)",
        "transform:translateX(-100%)",
        "margin-left:-20px",
        "max-height:400px;overflow:hidden",
        "color:rgba(0, 0, 0, 0.8)",
    ],
)
def test_a_small_offset_or_a_visible_style_is_still_visible(style: str) -> None:
    html = _page(f'<main id="main"><div style="{style}">Nudged text</div></main>')
    assert "Nudged text" in extract(html).text


def test_canvas_pages_root_at_the_elementor_document() -> None:
    html = f"""<html><head><title>Beyond Bengaluru - KDEM</title></head><body
    class="page-template-elementor_canvas">
    <div style="position: fixed; top: -3000px; left: -3000px;"><p>{FILLER}</p></div>
    <div data-elementor-type="wp-page" class="elementor elementor-12">
      <section class="elementor-top-section"><h2>Clusters</h2><p>Mysuru and Mangaluru.</p></section>
      <section class="elementor-top-section"><p>Cluster seed fund details.</p></section>
    </div>
    <p>Outside the document</p>
    </body></html>"""
    ex = extract(html)
    assert ex.blocks == ("Clusters\nMysuru and Mangaluru.", "Cluster seed fund details.")
    assert ex.title == "Beyond Bengaluru"  # no h1: the <title>, minus the site name


def test_void_and_unclosed_tags_keep_the_tree_balanced() -> None:
    html = _page(
        """<main id="main"><div><p>One<br>two<img src="a.png"><hr>
        <p>Three<input type="text"><wbr>four
        <ul><li>Alpha<li>Beta</ul>
        <div style="display:none"><meta charset="x"><br><p>{x}</div>
        <p>Five</p></div></main>""".replace("{x}", FILLER)
    )
    ex = extract(html)
    for kept in ("One", "two", "Three", "four", "Alpha", "Beta", "Five"):
        assert kept in ex.text, kept
    assert FILLER not in ex.text


def test_a_document_pasted_into_a_widget_is_read_as_part_of_the_page() -> None:
    html = _page(
        """<div id="content"><div data-elementor-type="wp-page">
        <section><div class="elementor-widget-html"><!DOCTYPE html>
        <html lang="en"><head><meta charset="UTF-8"><title>Widget title</title>
        <style>body{margin:0}</style></head>
        <body><h2>Cohort startups</h2><p>Twelve startups in fintech.</p></body></html>
        </div></section>
        <section><p>After the widget.</p></section>
        </div></div>"""
    )
    ex = extract(html)
    assert "Cohort startups" in ex.text
    assert "Twelve startups in fintech." in ex.text
    assert "After the widget." in ex.text
    assert "Widget title" not in ex.text
    assert "Footer text" not in ex.text


# ─── URLs and the allowlist ───────────────────────────────────────────────────


@pytest.mark.parametrize(
    ("given", "expected"),
    [
        ("https://karnatakadigital.in/resource/", f"{SITE}/resource/"),
        ("http://www.karnatakadigital.in/resource", f"{SITE}/resource/"),
        ("https://KarnatakaDigital.in/resource/?utm=x#top", f"{SITE}/resource/"),
        ("/resource", f"{SITE}/resource/"),
        ("https://karnatakadigital.in", f"{SITE}/"),
        ("/wp-content/uploads/2026/01/policy.pdf", f"{SITE}/wp-content/uploads/2026/01/policy.pdf"),
        ("https://example.com/resource/", None),
        ("mailto:someone@example.com", None),
    ],
)
def test_normalize(given: str, expected: str | None) -> None:
    assert normalize(given) == expected


@pytest.mark.parametrize(
    ("given", "canonical"),
    [
        ("https://karnatakadigital.in/resources/", "/resource/"),
        ("https://karnatakadigital.in/reports", "/resource/"),
        ("https://www.karnatakadigital.in/news-updates1/", "/news-updates/"),
        ("https://karnatakadigital.in/news-updates-2/", "/news-updates/"),
        ("https://karnatakadigital.in/newupdates/", "/news-updates/"),
        ("https://karnatakadigital.in/news/", "/news-updates/"),
        ("https://karnatakadigital.in/innovation-and-startups/", "/innovation-and-startup/"),
        ("https://karnatakadigital.in/innovation-and-startups-old/", "/innovation-and-startup/"),
        ("https://karnatakadigital.in/ourpolicies/?x=1", "/policies/"),
        ("https://karnatakadigital.in/beyond-bengaluru-1/", "/beyond-bengaluru/"),
        ("https://karnatakadigital.in/cohort-1/", "/cohort-1/"),
    ],
)
def test_aliases_fold_into_one_canonical_url(given: str, canonical: str) -> None:
    page = ALLOWLIST.approved(given)
    assert page is not None
    assert page.url == SITE + canonical


@pytest.mark.parametrize(
    "path",
    [
        "/sample-page/",
        "/demo-home/",
        "/demo-page/",
        "/home-1/",
        "/home-2/",
        "/coming-soon/",
        "/design-old/",
        "/apply-now/",
        "/corporate-registration/",
        "/category/esdm/",
        "/2025/03/01/",
    ],
)
def test_test_and_placeholder_pages_are_excluded(path: str) -> None:
    assert ALLOWLIST.approved(SITE + path) is None
    assert ALLOWLIST.is_excluded(SITE + path)


def test_the_allowlist_holds_together() -> None:
    urls = [p.url for p in ALLOWLIST.pages]
    assert len(urls) == len(set(urls))
    assert all(normalize(u) == u for u in urls)
    assert ALLOWLIST.approved(ALLOWLIST.contact_url) is not None
    for p in ALLOWLIST.pages:
        assert ALLOWLIST.sections[p.section].approved
        assert not ALLOWLIST.is_excluded(p.url)
    assert ALLOWLIST.section_of_type("news") == "news"
    assert ALLOWLIST.section_of_type("mec-events") == "events"
    assert ALLOWLIST.section_of_type("post") == "blog-posts"


def test_a_malformed_allowlist_refuses_to_load() -> None:
    doc = _allowlist_doc()
    pages = doc["pages"]
    assert isinstance(pages, list)
    pages.append({"url": f"{SITE}/sample-page/", "title": "x", "section": "core", "aliases": []})
    with pytest.raises(RuntimeError, match=r"kdem: .*excluded"):
        Allowlist.from_json(doc)


# ─── Refresh ──────────────────────────────────────────────────────────────────


def _allowlist_doc() -> dict[str, object]:
    return {
        "site": SITE,
        "sitemap": f"{SITE}/wp-sitemap.xml",
        "contact_url": f"{SITE}/contact-us/",
        "sections": {
            "core": {"approved": True, "auto_add": False, "post_types": ["page"]},
            "programmes": {"approved": True, "auto_add": True, "post_types": ["page"]},
            "news": {"approved": True, "auto_add": True, "post_types": ["news"]},
            "blog": {"approved": False, "auto_add": False, "post_types": ["post"]},
        },
        "pages": [
            {"url": f"{SITE}/contact-us/", "title": "Contact Us", "section": "core"},
            {"url": f"{SITE}/about-us/", "title": "About KDEM", "section": "core"},
            {
                "url": f"{SITE}/programmes/",
                "title": "Programmes",
                "section": "programmes",
                "aliases": [f"{SITE}/our-programmes/"],
                "hub_for": "programmes",
            },
        ],
        "excluded_patterns": [{"pattern": "^/sample-page/$", "why": "test page"}],
        "held_patterns": [{"pattern": "speaker", "why": "about individuals"}],
    }


def _sitemap(entries: dict[str, str]) -> str:
    urls = "".join(
        f"<url><loc>{SITE}{p}</loc><lastmod>{lm}</lastmod></url>" for p, lm in entries.items()
    )
    return (
        '<?xml version="1.0" encoding="UTF-8"?>'
        f'<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">{urls}</urlset>'
    )


def _body(*paragraphs: str, links: tuple[str, ...] = ()) -> str:
    ps = "".join(f"<p>{p}</p>" for p in paragraphs)
    anchors = "".join(f'<p><a href="{href}">Link</a></p>' for href in links)
    return _page(f'<main id="main"><article>{ps}{anchors}</article></main>')


class FakeSite:
    """A WordPress site in a dict: the sitemap by post type, pages by path."""

    def __init__(self) -> None:
        self.sitemaps: dict[str, dict[str, str]] = {}
        self.pages: dict[str, str] = {}
        self.status: dict[str, int] = {}
        self.broken: set[str] = set()
        self.redirects: dict[str, str] = {}
        """Path → where a followed redirect landed (a fetcher that follows)."""
        self.moved: dict[str, str] = {}
        """Path → where a 301 points (the real fetcher, which does not follow)."""
        self.fetched: list[str] = []

    def index(self) -> str:
        subs = "".join(
            f"<sitemap><loc>{SITE}/wp-sitemap-posts-{t}-1.xml</loc></sitemap>"
            for t in self.sitemaps
        )
        tax = f"<sitemap><loc>{SITE}/wp-sitemap-taxonomies-category-1.xml</loc></sitemap>"
        return (
            '<?xml version="1.0" encoding="UTF-8"?>'
            f'<sitemapindex xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">{subs}{tax}'
            "</sitemapindex>"
        )

    async def fetch(self, url: str) -> FetchResult:
        path = url.removeprefix(SITE)
        self.fetched.append(path)
        if path in self.broken:
            raise OSError("timed out")
        if path == "/wp-sitemap.xml":
            return FetchResult(200, url, self.index())
        for t, entries in self.sitemaps.items():
            if path == f"/wp-sitemap-posts-{t}-1.xml":
                return FetchResult(200, url, _sitemap(entries))
        if path in self.moved:
            return FetchResult(301, self.moved[path], "")
        if path in self.redirects:
            return FetchResult(200, self.redirects[path], _body("Another site's page."))
        if path in self.status:
            return FetchResult(self.status[path], url, "")
        if path in self.pages:
            return FetchResult(200, url, self.pages[path])
        return FetchResult(404, url, "")

    def page_reads(self) -> list[str]:
        return [p for p in self.fetched if not p.startswith("/wp-sitemap")]


def _days_ago(n: int) -> str:
    return (NOW - timedelta(days=n)).isoformat(timespec="seconds")


@pytest.fixture
def allowlist() -> Allowlist:
    return Allowlist.from_json(_allowlist_doc())


@pytest.fixture
def site() -> FakeSite:
    s = FakeSite()
    s.sitemaps = {
        "page": {
            "/contact-us/": _days_ago(30),
            "/about-us/": _days_ago(30),
            "/programmes/": _days_ago(30),
            "/our-programmes/": _days_ago(30),  # an alias: never a page of its own
            "/new-programme/": _days_ago(2),  # linked from the hub: added
            "/orphan/": _days_ago(2),  # linked from nowhere: held
            "/event-speakers/": _days_ago(2),  # linked, but a held pattern
            "/sample-page/": _days_ago(2),  # excluded
        },
        "news": {"/news/fresh/": _days_ago(5), "/news/ancient/": _days_ago(400)},
        "post": {"/some-post/": _days_ago(10)},
    }
    s.pages = {
        "/contact-us/": _body("Write to the KDEM team."),
        "/about-us/": _body("KDEM is the knowledge bridge between government and industry."),
        "/programmes/": _body(
            "Our programmes.", links=("/new-programme/", "/event-speakers/", "/sample-page/")
        ),
        "/new-programme/": _page('<main id="main"><h1>New Programme</h1><p>Grants.</p></main>'),
        "/news/fresh/": _page('<main id="main"><h1>Fresh headline</h1><p>May 1</p></main>'),
    }
    return s


async def _refresh(snap: Snapshot, al: Allowlist, site: FakeSite, **policy: object):
    return await refresh(
        snap,
        al,
        site.fetch,
        policy=RefreshPolicy(pause_s=0, **policy),  # type: ignore[arg-type]
        now=NOW,
    )


async def test_first_build_adds_approved_and_auto_sections_and_holds_the_rest(
    allowlist: Allowlist, site: FakeSite
) -> None:
    snap, report = await _refresh(Snapshot(), allowlist, site)
    assert set(snap.pages) == {
        f"{SITE}/contact-us/",
        f"{SITE}/about-us/",
        f"{SITE}/programmes/",
        f"{SITE}/new-programme/",
        f"{SITE}/news/fresh/",
    }
    assert snap.pages[f"{SITE}/about-us/"].title == "About KDEM"  # the allowlist's title
    assert snap.pages[f"{SITE}/new-programme/"].title == "New Programme"
    assert snap.pages[f"{SITE}/new-programme/"].section == "programmes"
    assert snap.pages[f"{SITE}/news/fresh/"].section == "news"
    assert set(snap.pending_review) == {
        f"{SITE}/orphan/",
        f"{SITE}/event-speakers/",
        f"{SITE}/some-post/",
    }
    assert snap.pending_review[f"{SITE}/some-post/"].section == "blog"
    assert sorted(report.held) == sorted(snap.pending_review)
    # Old news is noted, not read; aliases and excluded pages are never read.
    assert f"{SITE}/news/ancient/" in snap.known
    for never in ("/news/ancient/", "/our-programmes/", "/sample-page/", "/orphan/"):
        assert never not in site.page_reads(), never
    assert snap.built_at == NOW.isoformat()


async def test_second_run_reads_only_what_changed(allowlist: Allowlist, site: FakeSite) -> None:
    snap, _ = await _refresh(Snapshot(), allowlist, site)
    site.fetched.clear()

    pages = site.sitemaps["page"]
    news = site.sitemaps["news"]
    pages["/about-us/"] = _days_ago(0)  # changed: re-read
    site.pages["/about-us/"] = _body("KDEM now also runs the cluster seed fund.")
    pages["/contact-us/"] = _days_ago(0)  # bumped, same text: unchanged
    del news["/news/fresh/"]  # gone from the sitemap: dropped
    news["/news/next/"] = _days_ago(400)  # new after the first build: added, however old
    site.pages["/news/next/"] = _page('<main id="main"><h1>Next headline</h1></main>')
    site.sitemaps["post"]["/another-post/"] = _days_ago(1)  # new, unapproved: held
    site.pages["/programmes/"] = _body("Our programmes.", links=("/orphan/",))
    pages["/programmes/"] = _days_ago(0)  # the hub now links to the orphan: added
    site.pages["/orphan/"] = _body("A programme page, now linked.")

    snap2, report = await _refresh(snap, allowlist, site)

    assert sorted(site.page_reads()) == sorted(
        ["/about-us/", "/contact-us/", "/programmes/", "/news/next/", "/orphan/"]
    )
    assert report.updated == [f"{SITE}/about-us/"]
    # Same text, new links: unchanged as text, but the links it now carries count.
    assert report.unchanged == [f"{SITE}/contact-us/", f"{SITE}/programmes/"]
    assert report.dropped == [f"{SITE}/news/fresh/"]
    assert sorted(report.added) == [f"{SITE}/news/next/", f"{SITE}/orphan/"]
    assert report.held == [f"{SITE}/another-post/"]
    assert "cluster seed fund" in "\n".join(snap2.pages[f"{SITE}/about-us/"].blocks)
    assert f"{SITE}/orphan/" not in snap2.pending_review
    assert snap2.pending_review[f"{SITE}/some-post/"].first_seen == NOW.isoformat()
    assert snap2.pages[f"{SITE}/contact-us/"].lastmod == _days_ago(0)


async def test_a_page_that_is_gone_or_now_excluded_is_dropped(
    allowlist: Allowlist, site: FakeSite
) -> None:
    snap, _ = await _refresh(Snapshot(), allowlist, site)
    site.sitemaps["page"]["/about-us/"] = _days_ago(0)
    site.status["/about-us/"] = 410
    del site.sitemaps["page"]["/new-programme/"]
    snap2, report = await _refresh(snap, allowlist, site)
    assert f"{SITE}/about-us/" not in snap2.pages
    assert f"{SITE}/new-programme/" not in snap2.pages
    assert sorted(report.dropped) == [f"{SITE}/about-us/", f"{SITE}/new-programme/"]


async def test_a_page_that_fails_to_load_keeps_its_last_copy(
    allowlist: Allowlist, site: FakeSite
) -> None:
    snap, _ = await _refresh(Snapshot(), allowlist, site)
    site.sitemaps["page"]["/about-us/"] = _days_ago(0)
    site.broken.add("/about-us/")
    snap2, report = await _refresh(snap, allowlist, site)
    assert snap2.pages[f"{SITE}/about-us/"] == snap.pages[f"{SITE}/about-us/"]
    assert report.failed == [f"{SITE}/about-us/"]


async def test_a_failed_sitemap_read_raises_and_changes_nothing(
    allowlist: Allowlist, site: FakeSite
) -> None:
    snap, _ = await _refresh(Snapshot(), allowlist, site)
    site.broken.add("/wp-sitemap-posts-news-1.xml")
    with pytest.raises(OSError):
        await _refresh(snap, allowlist, site)
    site.broken.clear()
    site.sitemaps = {}
    with pytest.raises(SitemapError):
        await _refresh(snap, allowlist, site)


async def test_new_pages_beyond_the_cap_wait_for_the_next_run(
    allowlist: Allowlist, site: FakeSite
) -> None:
    for i in range(4):
        site.sitemaps["news"][f"/news/item-{i}/"] = _days_ago(i + 1)
        site.pages[f"/news/item-{i}/"] = _page(f'<main id="main"><h1>Item {i}</h1></main>')
    snap, report = await _refresh(Snapshot(), allowlist, site, max_new=3)
    assert report.deferred == 3  # new-programme, fresh and four items: six candidates
    assert f"{SITE}/news/item-0/" in snap.pages  # newest first
    _, report2 = await _refresh(snap, allowlist, site, max_new=10)
    assert report2.deferred == 0
    assert len(report2.added) == 3


async def test_force_rereads_an_unchanged_page(allowlist: Allowlist, site: FakeSite) -> None:
    snap, _ = await _refresh(Snapshot(), allowlist, site)
    site.fetched.clear()
    await _refresh(snap, allowlist, site, force=frozenset({f"{SITE}/about-us"}))
    assert site.page_reads() == ["/about-us/"]


# ─── Search ───────────────────────────────────────────────────────────────────


def _stored(path: str, title: str, *blocks: str) -> StoredPage:
    return StoredPage(f"{SITE}{path}", title, "core", "approved", "", "", "", blocks)


SHARED = "Quick links\nConnect with us\nGet in Touch, fill in the form"


def _kb(al: Allowlist = ALLOWLIST) -> KnowledgeBase:
    return KnowledgeBase(
        [
            _stored(
                "/beyond-bengaluru-cluster-seed-fund/",
                "Beyond Bengaluru Cluster Seed Fund",
                "The cluster seed fund supports early-stage startups in Mysuru and Mangaluru.",
                SHARED,
            ),
            _stored(
                "/k-vlsi/",
                "K-VLSI Design Skill Program",
                "A six to nine month VLSI design skill programme with IIIT Bangalore.",
                SHARED,
            ),
            _stored("/contact-us/", "Contact Us", "Write to the KDEM team.", SHARED),
            _stored("/about-us/", "About KDEM", "ಕರ್ನಾಟಕ ಡಿಜಿಟಲ್ ಆರ್ಥಿಕ ಮಿಷನ್ ಬಗ್ಗೆ."),
        ],
        al,
    )


def test_search_finds_the_page_that_answers() -> None:
    hits = _kb().search("Is there a seed fund for startups in Mysuru?", k=2)
    assert hits
    assert hits[0].url == f"{SITE}/beyond-bengaluru-cluster-seed-fund/"
    assert hits[0].title == "Beyond Bengaluru Cluster Seed Fund"
    assert "seed fund" in hits[0].snippet
    assert _kb().search("VLSI training")[0].url == f"{SITE}/k-vlsi/"
    assert _kb().search("quantum teleportation") == []


def test_text_repeated_across_pages_is_not_page_text() -> None:
    kb = _kb()
    page = kb.page(f"{SITE}/k-vlsi")
    assert page is not None
    assert "Quick links" not in page.text
    assert kb.search("fill in the form") == []


def test_search_and_lookup_work_in_any_script_and_through_aliases() -> None:
    assert tokens("ಕರ್ನಾಟಕ ಡಿಜಿಟಲ್") == ["ಕರ್ನಾಟಕ", "ಡಿಜಿಟಲ್"]
    assert tokens("Startups and incubators") == ["startup", "incubator"]
    assert _kb().search("ಡಿಜಿಟಲ್")[0].url == f"{SITE}/about-us/"
    kb = KnowledgeBase([_stored("/resource/", "Resources", "Reports and newsletters.")], ALLOWLIST)
    found = kb.page("https://www.karnatakadigital.in/resources/?ref=menu")
    assert found is not None
    assert found.url == f"{SITE}/resource/"


def test_an_empty_knowledge_base_answers_nothing() -> None:
    kb = KnowledgeBase.empty(ALLOWLIST)
    assert len(kb) == 0
    assert kb.search("seed fund") == []
    assert kb.page(f"{SITE}/about-us/") is None


# ─── The snapshot and the keeper ──────────────────────────────────────────────


async def test_snapshot_round_trips_and_a_new_process_loads_it(
    tmp_path: Path, allowlist: Allowlist, site: FakeSite, monkeypatch: pytest.MonkeyPatch
) -> None:
    # The suite switches the keeper off (conftest); this test is about the keeper.
    monkeypatch.delenv("KDEM_KNOWLEDGE_REFRESH")
    service = KnowledgeService(allowlist, cache_dir=tmp_path, fetch=site.fetch)
    report = await service.refresh_now(policy=RefreshPolicy(pause_s=0))
    assert len(report.added) == 2
    assert service.path.parent == tmp_path
    loaded = Snapshot.load(service.path)
    assert loaded is not None
    assert loaded.pages == service.snapshot.pages
    assert loaded.pending_review == service.snapshot.pending_review

    def failing() -> Callable[[str], object]:
        async def fetch(url: str) -> FetchResult:
            raise OSError("offline")

        return fetch

    fresh = KnowledgeService(allowlist, cache_dir=tmp_path, fetch=failing())  # type: ignore[arg-type]
    fresh.start()
    for _ in range(50):
        if len(fresh.kb):
            break
        await asyncio.sleep(0.02)
    assert len(fresh.kb) == len(loaded.pages)
    assert fresh.kb.search("knowledge bridge")[0].url == f"{SITE}/about-us/"
    await fresh.stop()


async def test_no_snapshot_and_no_network_is_an_empty_knowledge_base(
    tmp_path: Path, allowlist: Allowlist, monkeypatch: pytest.MonkeyPatch
) -> None:
    monkeypatch.delenv("KDEM_KNOWLEDGE_REFRESH")

    async def offline(url: str) -> FetchResult:
        raise OSError("offline")

    service = KnowledgeService(allowlist, cache_dir=tmp_path, fetch=offline)
    service.start()
    await asyncio.sleep(0.05)
    assert len(service.kb) == 0
    assert service.kb.search("seed fund") == []
    with pytest.raises(OSError):
        await service.refresh_now()
    assert not service.path.exists()
    await service.stop()


def test_prime_installs_a_snapshot_and_keeps_the_keeper_off(allowlist: Allowlist) -> None:
    service = KnowledgeService(allowlist)
    service.prime(
        Snapshot(
            "2026-10-06T00:00:00+00:00",
            pages={p.url: p for p in [_stored("/about-us/", "About", "y")]},
        )
    )
    service.start()  # outside a loop, and a no-op once primed
    assert len(service.kb) == 1


# ─── The frozen core ──────────────────────────────────────────────────────────


async def _offline(url: str) -> FetchResult:
    raise OSError("offline")


def test_the_committed_core_is_approved_pages_only() -> None:
    assert CORE is not None
    assert CORE.built_at == "" and not CORE.known
    assert not CORE.pending_review and not CORE.unreadable
    assert {p.section for p in CORE.pages.values()} == {
        "core-pages",
        "focus-areas-programmes",
        "event-landing-pages",
        "policies-resources",
    }
    assert all(p.kind == "page" for p in CORE.pages.values())
    refused = {u: ALLOWLIST.refusal(u, p.origin, p.section) for u, p in CORE.pages.items()}
    assert {u: why for u, why in refused.items() if why is not None} == {}
    # The links stay, so the first refresh finds the PDFs and hub pages from them.
    assert any(p.pdf_links for p in CORE.pages.values())


async def test_the_core_answers_at_once_with_no_snapshot_and_no_network(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    monkeypatch.delenv("KDEM_KNOWLEDGE_REFRESH")
    service = KnowledgeService(ALLOWLIST, cache_dir=tmp_path, fetch=_offline, core=CORE)
    assert CORE is not None and len(service.kb) == len(CORE.pages)
    hits = service.kb.search("cluster seed fund")
    assert hits[0].url == f"{SITE}/beyond-bengaluru-cluster-seed-fund/"
    kan = service.kb.page(f"{SITE}/acceleration-network/")
    assert kan is not None and kan.text
    # Never built: the first refresh is due now, not in a day.
    assert service._due_in() == 0  # pyright: ignore[reportPrivateUsage]
    service.start()
    await asyncio.sleep(0.05)
    # The refresh failed (no network); the core is still what answers.
    assert len(service.kb) == len(CORE.pages)
    assert not service.path.exists()
    await service.stop()


def test_the_core_holds_government_first_and_nipuna_under_the_list_titles() -> None:
    assert CORE is not None
    kb = KnowledgeService(ALLOWLIST, core=CORE).kb
    titles = {
        "/government-first/": "Government First Initiative",
        "/nipuna-karnataka/": "NIPUNA Karnataka",
        "/nipuna-karnataka-guidelines/": "NIPUNA Karnataka Guidelines",
        "/nipuna-karnataka-proposal/": "NIPUNA Karnataka Proposal",
    }
    for path, title in titles.items():
        page = kb.page(f"{SITE}{path}")
        assert page is not None and page.text, path
        assert page.title == title
        assert CORE.pages[f"{SITE}{path}"].origin == "approved"
    hits = kb.search("government first work order")
    assert hits[0].url == f"{SITE}/government-first/"
    hits = kb.search("NIPUNA guidelines")
    assert hits[0].url == f"{SITE}/nipuna-karnataka-guidelines/"


def test_the_programme_page_outranks_its_download_forms(monkeypatch: pytest.MonkeyPatch) -> None:
    """For "NIPUNA Karnataka" the programme's page, not the two download forms
    beside it, whose eighty-odd characters are nearly all title, comes first;
    the form a question names by its document still does."""
    from voqalize_demos._loaded.kdem import knowledge

    assert CORE is not None
    main = f"{SITE}/nipuna-karnataka/"
    forms = {f"{SITE}/nipuna-karnataka-guidelines/", f"{SITE}/nipuna-karnataka-proposal/"}
    with monkeypatch.context() as m:
        m.setattr(knowledge, "_THIN_WEIGHT", 1.0)
        control = KnowledgeService(ALLOWLIST, core=CORE).kb
    assert control.search("NIPUNA Karnataka")[0].url in forms  # the failure, reproduced
    kb = KnowledgeService(ALLOWLIST, core=CORE).kb
    for query in ("NIPUNA Karnataka", "nipuna", "NIPUNA proposal"):
        assert kb.search(query)[0].url == main, query
    assert kb.search("NIPUNA guidelines")[0].url == f"{SITE}/nipuna-karnataka-guidelines/"
    assert f"{SITE}/nipuna-karnataka-proposal/" in {p.url for p in kb.search("NIPUNA proposal")}


async def test_a_snapshot_on_disk_replaces_the_core(
    tmp_path: Path, allowlist: Allowlist, monkeypatch: pytest.MonkeyPatch
) -> None:
    monkeypatch.delenv("KDEM_KNOWLEDGE_REFRESH")
    core = Snapshot(pages={p.url: p for p in [_stored("/about-us/", "About", "core text")]})
    on_disk = Snapshot(
        _iso_now(),
        pages={p.url: p for p in [_stored("/contact-us/", "Contact Us", "Write to us.")]},
    )
    on_disk.save(tmp_path / "snapshot.json")
    service = KnowledgeService(allowlist, cache_dir=tmp_path, fetch=_offline, core=core)
    assert [p.url for p in service.kb.pages] == [f"{SITE}/about-us/"]
    service.start()
    for _ in range(50):
        if service.snapshot.built_at:
            break
        await asyncio.sleep(0.02)
    assert [p.url for p in service.kb.pages] == [f"{SITE}/contact-us/"]
    await service.stop()


async def test_a_refresh_from_the_core_rereads_only_what_moved(
    tmp_path: Path, allowlist: Allowlist, site: FakeSite
) -> None:
    def frozen(path: str, title: str, lastmod: str, text: str) -> StoredPage:
        return replace(_stored(path, title, text), lastmod=lastmod, digest=text)

    core = Snapshot(
        pages={
            p.url: p
            for p in [
                frozen("/about-us/", "About KDEM", _days_ago(60), "The frozen about text."),
                frozen("/contact-us/", "Contact Us", _days_ago(30), "The frozen contact text."),
            ]
        }
    )
    service = KnowledgeService(allowlist, cache_dir=tmp_path, fetch=site.fetch, core=core)
    seen: list[set[str]] = []
    slow = site.fetch

    async def fetch(url: str) -> FetchResult:
        if url.endswith("/news/fresh/"):
            seen.append({p.url for p in service.kb.pages})
        return await slow(url)

    service._fetch = fetch  # pyright: ignore[reportPrivateUsage]
    await service.refresh_now(policy=RefreshPolicy(pause_s=0))
    # The moved page is read again and its new text wins; the other is not read.
    about = service.kb.page(f"{SITE}/about-us/")
    assert about is not None and "knowledge bridge" in about.text
    assert "/contact-us/" not in site.page_reads()
    contact = service.kb.page(f"{SITE}/contact-us/")
    assert contact is not None and "frozen contact" in contact.text
    # Answering while the news is read: every core page is still there.
    assert seen and {f"{SITE}/about-us/", f"{SITE}/contact-us/"} <= seen[0]
    assert f"{SITE}/news/fresh/" in service.snapshot.pages


def _iso_now() -> str:
    return datetime.now(UTC).isoformat(timespec="seconds")


async def test_a_page_that_redirects_off_the_site_is_not_indexed(
    allowlist: Allowlist, site: FakeSite
) -> None:
    snap, _ = await _refresh(Snapshot(), allowlist, site)
    site.sitemaps["page"]["/about-us/"] = _days_ago(0)
    site.redirects["/about-us/"] = "https://example.org/landing/"
    site.sitemaps["news"]["/news/moved/"] = _days_ago(1)
    site.redirects["/news/moved/"] = "https://example.org/story/"
    snap2, report = await _refresh(snap, allowlist, site)
    assert f"{SITE}/about-us/" not in snap2.pages
    assert f"{SITE}/news/moved/" not in snap2.pages
    assert sorted(report.offsite) == [f"{SITE}/about-us/", f"{SITE}/news/moved/"]


async def test_held_patterns_apply_to_flat_pages_not_to_news(
    allowlist: Allowlist, site: FakeSite
) -> None:
    site.sitemaps["news"]["/news/keynote-speaker-named/"] = _days_ago(1)
    site.pages["/news/keynote-speaker-named/"] = _page('<main id="main"><h1>Named</h1></main>')
    snap, _ = await _refresh(Snapshot(), allowlist, site)
    assert f"{SITE}/news/keynote-speaker-named/" in snap.pages
    assert f"{SITE}/event-speakers/" in snap.pending_review


# ─── The list as it is now ────────────────────────────────────────────────────


def _doc_with(**changes: object) -> Allowlist:
    doc = _allowlist_doc()
    sections = doc["sections"]
    assert isinstance(sections, dict)
    for name, fields in changes.items():
        if name == "held":
            held = doc["held_patterns"]
            assert isinstance(held, list)
            held.append(fields)
        else:
            assert isinstance(fields, dict)
            sections[name].update(fields)
    return Allowlist.from_json(doc)


def test_a_snapshot_is_read_against_the_list_as_it_is_now(allowlist: Allowlist) -> None:
    """A page taken off the list, or added in a section since closed, is neither
    found nor linkable, though the snapshot on disk still holds it."""
    pages = [
        StoredPage(f"{SITE}/about-us/", "About", "core", "approved", "", "", "", ("Bridge text.",)),
        StoredPage(
            f"{SITE}/taken-off/", "Gone", "core", "approved", "", "", "", ("Lantern text.",)
        ),
        StoredPage(f"{SITE}/news/x/", "News", "news", "auto", "", "", "", ("Harbour text.",)),
    ]
    kb = KnowledgeBase(pages, allowlist)
    assert kb.page(f"{SITE}/taken-off/") is None
    assert kb.search("lantern") == []
    assert kb.page(f"{SITE}/news/x/") is not None

    closed = KnowledgeBase(pages, _doc_with(news={"approved": False}))
    assert closed.page(f"{SITE}/news/x/") is None
    assert closed.search("harbour") == []
    assert closed.page(f"{SITE}/about-us/") is not None


@pytest.mark.parametrize(
    "change",
    [
        {"news": {"approved": False}},
        {"news": {"auto_add": False}},
        {"held": {"pattern": "^/new-programme/$", "why": "a person checks it"}},
    ],
)
async def test_an_added_page_whose_section_closes_is_dropped_and_held(
    allowlist: Allowlist, site: FakeSite, change: dict[str, object]
) -> None:
    snap, _ = await _refresh(Snapshot(), allowlist, site)
    assert f"{SITE}/news/fresh/" in snap.pages
    assert f"{SITE}/new-programme/" in snap.pages
    closed = _doc_with(**change)
    snap2, report = await _refresh(snap, closed, site)
    gone = [u for u in (f"{SITE}/news/fresh/", f"{SITE}/new-programme/") if u not in snap2.pages]
    assert len(gone) == 1, gone
    assert report.dropped == gone
    assert gone[0] in snap2.pending_review
    assert gone[0] in report.held
    assert KnowledgeBase(snap.pages.values(), closed).page(gone[0]) is None


async def test_a_page_that_redirects_within_the_site_is_not_indexed_under_its_old_url(
    allowlist: Allowlist, site: FakeSite
) -> None:
    """Neither an approved page nor a new one carries another page's text: the
    page it lands on is judged by its own sitemap entry."""
    snap, _ = await _refresh(Snapshot(), allowlist, site)
    site.sitemaps["page"]["/about-us/"] = _days_ago(0)
    site.redirects["/about-us/"] = f"{SITE}/contact-us/"
    site.sitemaps["news"]["/news/old-slug/"] = _days_ago(1)
    site.redirects["/news/old-slug/"] = f"{SITE}/orphan/"
    snap2, report = await _refresh(snap, allowlist, site)
    assert f"{SITE}/about-us/" not in snap2.pages
    assert f"{SITE}/news/old-slug/" not in snap2.pages
    assert f"{SITE}/orphan/" not in snap2.pages
    assert f"{SITE}/orphan/" in snap2.pending_review
    assert sorted(report.moved) == [f"{SITE}/about-us/", f"{SITE}/news/old-slug/"]


async def test_the_pages_already_known_are_handed_over_before_new_ones_are_read(
    allowlist: Allowlist, site: FakeSite
) -> None:
    """On a first build the approved pages can be answered from while the new
    pages are still being read."""
    seen: list[set[str]] = []

    async def progress(partial: Snapshot) -> None:
        seen.append(set(partial.pages))

    snap, _ = await refresh(
        Snapshot(),
        allowlist,
        site.fetch,
        policy=RefreshPolicy(pause_s=0),
        now=NOW,
        on_progress=progress,
    )
    assert seen == [{f"{SITE}/contact-us/", f"{SITE}/about-us/", f"{SITE}/programmes/"}]
    assert f"{SITE}/news/fresh/" in snap.pages


async def test_a_service_answers_from_approved_pages_while_new_ones_load(
    tmp_path: Path, allowlist: Allowlist, site: FakeSite
) -> None:
    service = KnowledgeService(allowlist, cache_dir=tmp_path, fetch=site.fetch)
    sizes: list[int] = []
    slow = site.fetch

    async def fetch(url: str) -> FetchResult:
        if url.endswith("/news/fresh/"):
            sizes.append(len(service.kb))
        return await slow(url)

    service._fetch = fetch  # pyright: ignore[reportPrivateUsage]
    await service.refresh_now(policy=RefreshPolicy(pause_s=0))
    assert sizes == [3]
    assert len(service.kb) == 5


# ─── Ranking: pages over loosely matching PDFs, prose over lists ──────────────
#
# Reproduces what a live test found: thousands of PDF passages swamped the
# site's short pages, and a long directory of training centres (names, codes,
# addresses) won any broad business question on shared words alone.

UPLOADS = f"{SITE}/wp-content/uploads/2026/01"
DIRECTORY = f"{UPLOADS}/sample-centre-directory.pdf"
REPORT = f"{UPLOADS}/sample-annual-report.pdf"
POLICY = f"{UPLOADS}/sample-it-policy.pdf"


def _directory_page(n: int) -> str:
    """A page of a directory: capitalised names, codes and addresses, no prose."""
    rows = []
    for i in range(12):
        k = n * 12 + i
        rows.append(
            f"TC{4100 + k} Sri Lakshmi Institute Of IT Services Business Expansion Policy "
            f"Incentives Cell {k} Main Road Bangalore Urban 5600{k % 90:02d} Karnataka IT ITES"
        )
    return "\n".join(rows)


def _report_page(n: int) -> str:
    return (
        f"Page {n} of the report describes a delegation visit and the KDEM initiatives and "
        "programs discussed with visiting officials during the year. The overview of each "
        "meeting lists the initiatives presented, the programs reviewed and the next steps "
        "agreed. Delegates toured incubators and heard about programs for students."
    )


def _ranking_pages() -> list[StoredPage]:
    def pdf(url: str, title: str, pages: list[str]) -> StoredPage:
        return StoredPage(
            url, title, "policies-resources", "auto", "", "", "", tuple(pages), kind="pdf"
        )

    policy_pages = [
        f"Section {n}. The policy sets out its general provisions and definitions for the "
        "applicants, and the procedure for each claim under the scheme."
        for n in range(1, 60)
    ]
    policy_pages[36] = (
        "Lease rental reimbursement. Eligible IT companies receive a lease rental "
        "reimbursement of fifty percent of the rent paid, up to ten lakh rupees a year, "
        "for three years from the start of operations."
    )
    return [
        StoredPage(
            f"{SITE}/about-us/", "About KDEM", "core-pages", "approved", "", "", "",
            ("Karnataka Digital Economy Mission (KDEM) is the knowledge bridge between the "
             "government and industry. Its initiatives and programs grow the digital economy "
             "across the state, with an overview of every programme on its focus area pages.",),
        ),
        StoredPage(
            f"{SITE}/innovation-and-startup/", "Innovation and Startups",
            "focus-areas-programmes", "approved", "", "", "",
            ("KDEM initiatives and programs help IT services companies expand their "
             "business in Bangalore and beyond, with policy incentives for companies that "
             "set up in Karnataka.",),
        ),
        StoredPage(
            f"{SITE}/software-products-services-including-global-capability-centers-gcc/",
            "IT Products & Services / BPM and GCC Promotion", "focus-areas-programmes",
            "approved", "", "", "",
            ("Promotion of IT services and global capability centres: KDEM supports "
             "companies that expand in Karnataka and explains the policy incentives open "
             "to them.",),
        ),
        StoredPage(
            f"{SITE}/talent-accelerator/", "Talent Accelerator", "focus-areas-programmes",
            "approved", "", "", "",
            ("Talent for IT services businesses across Karnataka's emerging hubs, beyond "
             "Bangalore, through skilling and industry partnerships.",),
        ),
        StoredPage(
            f"{SITE}/resource/", "KDEM Resources and Reports", "policies-resources",
            "approved", "", "", "", ("Reports, policies and directories.",),
            pdf_links=(
                (DIRECTORY, "Sample Centre Directory"),
                (REPORT, "Sample Annual Report"),
                (POLICY, "Sample IT Policy"),
            ),
        ),
        pdf(DIRECTORY, "Sample Centre Directory", [_directory_page(n) for n in range(40)]),
        pdf(REPORT, "Sample Annual Report", [_report_page(n) for n in range(1, 120)]),
        pdf(POLICY, "Sample IT Policy", policy_pages),
    ]  # fmt: skip


@pytest.fixture
def unweighted(monkeypatch: pytest.MonkeyPatch) -> Callable[[], KnowledgeBase]:
    """The index as it was before pages were preferred and lists damped: the
    control that shows the fixtures reproduce the failure."""
    from voqalize_demos._loaded.kdem import knowledge

    def build() -> KnowledgeBase:
        with monkeypatch.context() as m:
            m.setattr(knowledge, "_PDF_WEIGHT", 1.0)
            m.setattr(knowledge, "_LIST_DAMPING", 0.0)
            m.setattr(knowledge, "_LIST_DOCUMENT", 1.0)
            m.setattr(knowledge, "_DIGEST_SECTIONS", {})
            return KnowledgeBase(_ranking_pages(), ALLOWLIST)

    return build


def test_an_overview_question_finds_the_about_and_focus_pages_first(
    unweighted: Callable[[], KnowledgeBase],
) -> None:
    query = "KDEM overview initiatives programs"
    assert unweighted().search(query, 3)[0].url == REPORT  # the failure, reproduced
    hits = KnowledgeBase(_ranking_pages(), ALLOWLIST).search(query, 3)
    assert hits[0].url == f"{SITE}/about-us/"
    assert hits[1].url == f"{SITE}/innovation-and-startup/"  # a focus page before the report


def test_a_business_question_never_returns_the_directory(
    unweighted: Callable[[], KnowledgeBase],
) -> None:
    query = "IT services expand business Bangalore IT policy incentives"
    assert DIRECTORY in {h.url for h in unweighted().search(query, 3)}  # the failure, reproduced
    hits = KnowledgeBase(_ranking_pages(), ALLOWLIST).search(query, 3)
    assert hits[0].url == f"{SITE}/innovation-and-startup/"
    assert DIRECTORY not in {h.url for h in hits}
    assert all(h.kind == "page" for h in hits)


def test_a_policy_detail_still_finds_the_pdf_page_that_says_it() -> None:
    hits = KnowledgeBase(_ranking_pages(), ALLOWLIST).search("lease rental reimbursement", 3)
    assert (hits[0].url, hits[0].page) == (POLICY, 37)
    assert "fifty percent" in hits[0].snippet


def test_one_document_cannot_fill_the_answer() -> None:
    """At most one passage from any PDF, and two from any page; the next best
    fill the rest."""
    kb = KnowledgeBase(_ranking_pages(), ALLOWLIST)
    for query in ("delegation visit initiatives programs report", "training centre institute"):
        hits = kb.search(query, 5)
        pdfs = [h.url for h in hits if h.kind == "pdf"]
        assert len(pdfs) == len(set(pdfs)), query
        assert all([h.url for h in hits].count(u) <= 2 for u in {h.url for h in hits}), query


def test_listness_tells_a_directory_from_prose() -> None:
    from voqalize_demos._loaded.kdem.knowledge import listness

    assert listness(_directory_page(3)) > 0.8
    assert listness(_report_page(3)) < 0.2
    assert listness("Short line.") == 0.0
    assert listness("ಕರ್ನಾಟಕ ಡಿಜಿಟಲ್ ಆರ್ಥಿಕ ಮಿಷನ್ ರಾಜ್ಯದ ಡಿಜಿಟಲ್ ಆರ್ಥಿಕತೆಯನ್ನು ಬೆಳೆಸುತ್ತದೆ. " * 3) < 0.2


def test_ranked_search_stays_inside_the_tool_budget() -> None:
    import time

    from voqalize.sdk.gemini import TOOL_BUDGET_MS

    kb = KnowledgeBase(_ranking_pages(), ALLOWLIST)
    worst = 0.0
    for query in (
        "KDEM overview initiatives programs",
        "IT services expand business Bangalore IT policy incentives",
        "lease rental reimbursement",
    ):
        started = time.perf_counter()
        kb.search(query, 3)
        worst = max(worst, (time.perf_counter() - started) * 1000)
    assert worst < TOOL_BUDGET_MS / 4, f"{worst:.1f} ms"


def test_a_cards_label_and_value_are_not_glued_together() -> None:
    """The seed fund page's card is ``<small>Who it is for</small><strong>…``.
    Extracted, the label ran into the value ("Who it is forPrivate Limited
    Companies"), so a phrase across the two never matched the page."""
    html = _page(
        '<main id="main"><div class="who-card"><small>Who it is for</small>'
        "<strong>Private Limited Companies incorporated in Karnataka.</strong></div></main>"
    )
    text = extract(html).text
    assert "Who it is for Private Limited Companies" in " ".join(text.split())
    assert "forPrivate" not in text
