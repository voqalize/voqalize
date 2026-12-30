"""``bin/pytable.py``, which records the Python brains for the Go ports' tests, against a
small brain: what no real demo's ``inputs.py`` shows alone.

Run: ``cd demos && uv run pytest tests/test_pytable.py``
"""

from __future__ import annotations

import importlib.util
import sys
from collections.abc import Callable
from pathlib import Path
from types import ModuleType
from typing import Any

import pytest
from google.genai import types
from voqalize_demos import GeminiBrain

from voqalize.sdk import RTVIMessage, Session


@pytest.fixture(scope="module")
def pytable() -> ModuleType:
    path = Path(__file__).resolve().parents[1] / "bin" / "pytable.py"
    spec = importlib.util.spec_from_file_location("pytable", path)
    assert spec is not None
    assert spec.loader is not None
    module = importlib.util.module_from_spec(spec)
    sys.modules["pytable"] = module  # its dataclasses look themselves up there
    spec.loader.exec_module(module)
    return module


class _Camera(GeminiBrain):
    """It has one tool, and puts each picture the page sends in the context."""

    def __init__(self, client: Any) -> None:
        super().__init__(client=client, system_instruction="Be brief.")

    @property
    def tools(self) -> list[Any]:
        return [self.zoom]

    async def zoom(self) -> str:
        """Zoom in."""
        return "zoomed"

    async def on_rtvi(self, session: Session, msg: RTVIMessage) -> None:
        picture = types.Part.from_bytes(data=msg.data["bytes"].encode(), mime_type="image/png")
        self.append_to_context(
            types.Content(role="user", parts=[picture, types.Part(text="Look.")])
        )


async def _steps(
    pytable: ModuleType, *steps: Any, build: Callable[[Any], Any] = _Camera
) -> list[dict[str, Any]]:
    recorded = await pytable._play(build, pytable._Gemini(), pytable.call(*steps), "call")
    return recorded["steps"]


async def test_a_call_right_before_a_redial_has_no_results(pytable: ModuleType) -> None:
    before, redial, after, _ = await _steps(
        pytable, pytable.tool("zoom"), pytable.redial(), pytable.tool("zoom")
    )
    assert "results" not in before, "the new brain's conversation is a new one"
    assert redial["redial"] is True
    assert after["results"] == ["zoomed"]


async def test_a_brain_that_goes_on_after_a_redial_still_says(pytable: ModuleType) -> None:
    kept: list[Any] = []

    def build(model: Any) -> _Camera:
        brain = _Camera(model)
        if kept:
            brain._history = kept[-1]._history
        kept.append(brain)
        return brain

    before, _, _ = await _steps(pytable, pytable.tool("zoom"), pytable.redial(), build=build)
    assert before["results"] == ["zoomed"]


async def test_two_pictures_read_apart(pytable: ModuleType) -> None:
    async def read(data: str) -> list[str]:
        steps = await _steps(pytable, pytable.message("ui-event", {"bytes": data}))
        return steps[-1]["read"]

    one, two = await read("one"), await read("two")
    # The same in Go: demotest's TestTheModelReadsAPicture.
    assert one == ["[image/png, 3 bytes, sha256 7692c3ad3540bb80]Look.", "Goodbye."]
    assert two != one


def test_openai_pictures_read_as_gemini_ones(pytable: ModuleType) -> None:
    part = {"type": "input_image", "image_url": "data:image/png;base64,b25l"}
    item = {"role": "user", "content": [part, {"type": "input_text", "text": "Look."}]}
    assert pytable._OpenAI.text(item) == "[image/png, 3 bytes, sha256 7692c3ad3540bb80]Look."
