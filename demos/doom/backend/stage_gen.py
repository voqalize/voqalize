# Generated from doom/frontend/src/stage/scene.json by `voqalize stage gen`. Do not edit — regenerate with:
#   voqalize stage gen doom/frontend/src/stage/scene.json --py doom/backend/stage_gen.py --ts doom/frontend/src/stage/scene.gen.ts
"""The moves of doom, from its Stage Spec."""

from __future__ import annotations

from typing import Literal

from pydantic import BaseModel

from voqalize.sdk.stage import Move, MoveClass, MoveSet, StageSpec, load_spec

#: The spec itself, carried here so the brain never reads the JSON at run
#: time (and a deploy that ships this file ships the spec with it).
SPEC: StageSpec = load_spec(
    '{"id":"doom","languages":["en"],"moves":[{"args":[{"doc":"The Chronicle chapter the hologram rebuilds as.","enum":["origin","scar","mask","latveria","rival","multiverse"],"name":"chapter"}],"class":"look","doc":"Rebuild the Chronicle hologram as one chapter.","id":"doom.chapter","say":"{chapter: mask} at the start of the sentence that begins telling that chapter; the table\'s hologram rebuilds as it.","verb":"chapter"},{"args":[{"doc":"A part of the chapter on the table, by its spoken label: Machine, Flare, Mask, Forge, Castle, Gate, Village, Mountains, Doom, Rival, Ring, Worlds. Release with: none.","name":"part"}],"class":"look","doc":"Push in on one part of the current chapter, or release the focus.","id":"doom.focus","say":"{focus: Mask} right before the sentence about that part; the camera pushes in and labels it. {focus: none} releases it.","verb":"focus"},{"args":[{"doc":"Show the map of Latveria, or put it away.","enum":["latveria","off"],"name":"view"}],"class":"look","doc":"Raise the terrain map of Latveria with its three markers, or lower it.","id":"doom.map","say":"{map: latveria} as Doom begins to describe his country; {map: off} when he returns to the Chronicle.","verb":"map"},{"args":[{"doc":"The camera shot.","enum":["wide","close","table","orbit"],"name":"shot"}],"class":"look","doc":"Move the camera to one shot.","id":"doom.camera","say":"{camera: close} before a line Doom delivers to the visitor\'s face; {camera: wide} to take in the hall.","verb":"camera"},{"args":[{"doc":"Doom\'s mood, which the whole hall takes on: light, storm, music.","enum":["calm","amused","wrath","respect"],"name":"tone"}],"class":"look","doc":"Shift the hall to one of Doom\'s moods.","id":"doom.mood","say":"{mood: wrath} at the start of a sentence spoken in anger; {mood: amused} when the visitor entertains him.","verb":"mood"},{"args":[{"doc":"What the visitor asked to see that Doom refuses, in a few words: Reed Richards.","name":"request"}],"class":"look","doc":"Slam the shutters on a request Doom will not grant.","id":"doom.refuse","say":"{refuse: Reed Richards} at the start of the sentence in which Doom refuses; iron shutters slam over the hologram.","verb":"refuse"}],"stage":1}'
)
#: The spec's hash: a page reading another spec reports a different one.
SPEC_SHA256 = "f54c22f59055321f07469f0f6b68c190ab116be3ec73553bf6eac849d344ad32"


class ChapterArgs(BaseModel):
    """The arguments of ``doom.chapter``."""

    chapter: Literal["origin", "scar", "mask", "latveria", "rival", "multiverse"]
    """The Chronicle chapter the hologram rebuilds as."""


class FocusArgs(BaseModel):
    """The arguments of ``doom.focus``."""

    part: str
    """A part of the chapter on the table, by its spoken label: Machine, Flare, Mask, Forge, Castle, Gate, Village, Mountains, Doom, Rival, Ring, Worlds. Release with: none."""


class MapArgs(BaseModel):
    """The arguments of ``doom.map``."""

    view: Literal["latveria", "off"]
    """Show the map of Latveria, or put it away."""


class CameraArgs(BaseModel):
    """The arguments of ``doom.camera``."""

    shot: Literal["wide", "close", "table", "orbit"]
    """The camera shot."""


class MoodArgs(BaseModel):
    """The arguments of ``doom.mood``."""

    tone: Literal["calm", "amused", "wrath", "respect"]
    """Doom's mood, which the whole hall takes on: light, storm, music."""


class RefuseArgs(BaseModel):
    """The arguments of ``doom.refuse``."""

    request: str
    """What the visitor asked to see that Doom refuses, in a few words: Reed Richards."""


CHAPTER = Move(
    id="doom.chapter",
    verb="chapter",
    cls=MoveClass.LOOK,
    args=("chapter",),
    say="{chapter: mask} at the start of the sentence that begins telling that chapter; the table's hologram rebuilds as it.",
)
"""Rebuild the Chronicle hologram as one chapter."""

FOCUS = Move(
    id="doom.focus",
    verb="focus",
    cls=MoveClass.LOOK,
    args=("part",),
    say="{focus: Mask} right before the sentence about that part; the camera pushes in and labels it. {focus: none} releases it.",
)
"""Push in on one part of the current chapter, or release the focus."""

MAP = Move(
    id="doom.map",
    verb="map",
    cls=MoveClass.LOOK,
    args=("view",),
    say="{map: latveria} as Doom begins to describe his country; {map: off} when he returns to the Chronicle.",
)
"""Raise the terrain map of Latveria with its three markers, or lower it."""

CAMERA = Move(
    id="doom.camera",
    verb="camera",
    cls=MoveClass.LOOK,
    args=("shot",),
    say="{camera: close} before a line Doom delivers to the visitor's face; {camera: wide} to take in the hall.",
)
"""Move the camera to one shot."""

MOOD = Move(
    id="doom.mood",
    verb="mood",
    cls=MoveClass.LOOK,
    args=("tone",),
    say="{mood: wrath} at the start of a sentence spoken in anger; {mood: amused} when the visitor entertains him.",
)
"""Shift the hall to one of Doom's moods."""

REFUSE = Move(
    id="doom.refuse",
    verb="refuse",
    cls=MoveClass.LOOK,
    args=("request",),
    say="{refuse: Reed Richards} at the start of the sentence in which Doom refuses; iron shutters slam over the hologram.",
)
"""Slam the shutters on a request Doom will not grant."""

MOVES = MoveSet(
    (
        CHAPTER,
        FOCUS,
        MAP,
        CAMERA,
        MOOD,
        REFUSE,
    )
)

#: The line each cue is taught with, in the spec's order.
PROMPT_LINES: tuple[str, ...] = (
    "{chapter: mask} at the start of the sentence that begins telling that chapter; the table's hologram rebuilds as it.",
    "{focus: Mask} right before the sentence about that part; the camera pushes in and labels it. {focus: none} releases it.",
    "{map: latveria} as Doom begins to describe his country; {map: off} when he returns to the Chronicle.",
    "{camera: close} before a line Doom delivers to the visitor's face; {camera: wide} to take in the hall.",
    "{mood: wrath} at the start of a sentence spoken in anger; {mood: amused} when the visitor entertains him.",
    "{refuse: Reed Richards} at the start of the sentence in which Doom refuses; iron shutters slam over the hologram.",
)
