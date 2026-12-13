# Generated from honeywell/scene.json by `voqalize stage gen`. Do not edit — regenerate with:
#   voqalize stage gen honeywell/scene.json --py honeywell/backend/stage_gen.py --ts honeywell/extension/src/scene.gen.ts
"""The moves of honeywell, from its Stage Spec."""

from __future__ import annotations

from typing import Literal

from pydantic import BaseModel, Field

from voqalize.sdk.stage import Move, MoveClass, MoveSet, StageSpec, load_spec

#: The spec itself, carried here so the brain never reads the JSON at run
#: time (and a deploy that ships this file ships the spec with it).
SPEC: StageSpec = load_spec(
    '{"events":[{"doc":"The tab in front loaded a page, or came to the front. Folded in silence.","id":"page.changed","op":"set","slice":"page"}],"id":"honeywell","languages":["en"],"moves":[{"args":[{"doc":"A heading on the page in front, as the page writes it, or words on it.","name":"target"}],"class":"look","doc":"Scroll to a heading, or ring words, on the page in front.","id":"core.show","say":"{show: Heading} scrolls to a heading on the page in front and rings it. Use a heading exactly as the page\'s headings list spells it; words that are not a heading ring those words (a product name, a feature).","verb":"show"},{"args":[{"doc":"A buildings.honeywell.com path, such as /us/en/products/by-category/...","name":"path"}],"class":"navigate","doc":"Open a buildings.honeywell.com page in the tab in front: a full page load. The page reports page.changed.","id":"honeywell.navigate"},{"args":[{"doc":"The video\'s title as the page lists it, or its place on the page (1 for the first).","name":"video","optional":true},{"doc":"Seconds into the video to start from.","name":"start","optional":true,"type":"integer"}],"class":"look","doc":"On the page in front, scroll to a video, ring it and play it, from ``start`` seconds when given.","id":"honeywell.play_video"},{"args":[{"doc":"Area of Interest, as the partner page lists it: Fire & Life Safety, Security, Video & Access Controls, Building Management Systems, Projects & Services, Other or Not Sure.","name":"area"},{"doc":"Brand, as the partner page lists it for that area (Notifier, Gamewell-FCI, Alerton, ...). Areas with one brand take it on their own.","name":"brand","optional":true},{"doc":"Where: a city and state, or a ZIP code, such as Beverly Hills, CA.","name":"place"},{"doc":"The country, when the locator asks for one; United States when not given.","name":"country","optional":true},{"doc":"Miles from the place to search within.","name":"radius","optional":true,"type":"integer"}],"class":"navigate","doc":"On Find a Partner (/us/en/support/find-partner, opened first if it is not in front), choose the area of interest and the brand, then search Honeywell\'s partner locator near a place. Its result names the accredited partners it found, nearest first.","id":"honeywell.find_partner"}],"slices":[{"doc":"the page in front: its title, its section headings and its videos","fields":[{"name":"url","optional":true},{"name":"path"},{"name":"title","optional":true},{"doc":"The section headings, in order: what a show cue takes.","name":"headings","optional":true,"type":"array"},{"doc":"The videos on the page, by title, in order.","name":"videos","optional":true,"type":"array"}],"id":"page","window":60}],"stage":1}'
)
#: The spec's hash: a page reading another spec reports a different one.
SPEC_SHA256 = "4de55f6323c21db4388454cf5ad92c83a84add18fc9eb9b609fc12f21a79b16b"


class ShowArgs(BaseModel):
    """The arguments of ``core.show``."""

    target: str
    """A heading on the page in front, as the page writes it, or words on it."""


class NavigateArgs(BaseModel):
    """The arguments of ``honeywell.navigate``."""

    path: str
    """A buildings.honeywell.com path, such as /us/en/products/by-category/..."""


class PlayVideoArgs(BaseModel):
    """The arguments of ``honeywell.play_video``."""

    video: str | None = None
    """The video's title as the page lists it, or its place on the page (1 for the first)."""
    start: int | None = None
    """Seconds into the video to start from."""


class FindPartnerArgs(BaseModel):
    """The arguments of ``honeywell.find_partner``."""

    area: str
    """Area of Interest, as the partner page lists it: Fire & Life Safety, Security, Video & Access Controls, Building Management Systems, Projects & Services, Other or Not Sure."""
    brand: str | None = None
    """Brand, as the partner page lists it for that area (Notifier, Gamewell-FCI, Alerton, ...). Areas with one brand take it on their own."""
    place: str
    """Where: a city and state, or a ZIP code, such as Beverly Hills, CA."""
    country: str | None = None
    """The country, when the locator asks for one; United States when not given."""
    radius: int | None = None
    """Miles from the place to search within."""


SHOW = Move(
    id="core.show",
    verb="show",
    cls=MoveClass.LOOK,
    args=("target",),
    say="{show: Heading} scrolls to a heading on the page in front and rings it. Use a heading exactly as the page's headings list spells it; words that are not a heading ring those words (a product name, a feature).",
)
"""Scroll to a heading, or ring words, on the page in front."""

NAVIGATE = Move(
    id="honeywell.navigate",
    verb=None,
    cls=MoveClass.NAVIGATE,
    args=("path",),
)
"""Open a buildings.honeywell.com page in the tab in front: a full page load. The page reports page.changed."""

PLAY_VIDEO = Move(
    id="honeywell.play_video",
    verb=None,
    cls=MoveClass.LOOK,
    args=(
        "video",
        "start",
    ),
)
"""On the page in front, scroll to a video, ring it and play it, from ``start`` seconds when given."""

FIND_PARTNER = Move(
    id="honeywell.find_partner",
    verb=None,
    cls=MoveClass.NAVIGATE,
    args=(
        "area",
        "brand",
        "place",
        "country",
        "radius",
    ),
)
"""On Find a Partner (/us/en/support/find-partner, opened first if it is not in front), choose the area of interest and the brand, then search Honeywell's partner locator near a place. Its result names the accredited partners it found, nearest first."""

MOVES = MoveSet(
    (
        SHOW,
        NAVIGATE,
        PLAY_VIDEO,
        FIND_PARTNER,
    )
)

#: The line each cue is taught with, in the spec's order.
PROMPT_LINES: tuple[str, ...] = ("{show: Heading} scrolls to a heading on the page in front and rings it. Use a heading exactly as the page's headings list spells it; words that are not a heading ring those words (a product name, a feature).",)

#: The slices of the page's state a read may name.
SliceId = Literal["page"]


class ReadRequest(BaseModel):
    """What the read tool takes: the slice to read, from the brain's mirror."""

    slice: SliceId = Field(
        description="Which part of their screen to read. page: the page in front: its title, its section headings and its videos."
    )
