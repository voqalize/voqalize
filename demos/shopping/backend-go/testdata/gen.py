"""Writes ``python.json``: what the Python brain answers, for the Go one to match.

    cd demos && uv run --frozen --python 3.12 python shopping/backend-go/testdata/gen.py

It holds the prompt, the greeting, every phone, a table of searches, the tool
declarations as Google's client writes them, and what every tool does with each kind
of argument. Python is the reference until the Python brain is gone; after that the
file is what the port was held to, and stays as it is.
"""

from __future__ import annotations

import asyncio
import itertools
import json
import random
from importlib import import_module
from pathlib import Path
from typing import Any

from google.genai import types
from voqalize_demos import silent_turn
from voqalize_demos.discovery import discover
from voqalize_demos.testing import ScriptedGemini

from voqalize.sdk import Action

discover()
shopping = import_module("voqalize_demos._loaded.shopping.brain")
catalog = import_module("voqalize_demos._loaded.shopping.catalog")

SEARCHES = [
    dict(zip(("query", "brand", "category", "min_price", "max_price"), values, strict=True))
    for values in itertools.product(
        ("", "camera", "  SMALL pocketable phone ", "5x", "foldable"),
        (None, "", "samsung", "Google", "Nokia"),
        (None, "", "budget", "FLAGSHIP", "luxury"),
        (None, 0, 600),
        (None, 0, 799),
    )
]

# Every tool, with each kind of argument it tells apart. One brain takes them all in
# order, so the counts carry over.
CALLS: list[tuple[str, dict[str, Any]]] = [
    ("search_products", {}),
    ("search_products", {"query": "Samsung", "brand": "Samsung", "max_price": 60000}),
    ("search_products", {"query": "", "category": "flagship", "sort_by": "price_low"}),
    ("search_products", {"query": "x", "category": "luxury", "sort_by": "weight"}),
    ("search_products", {"brand": "", "max_price": 0, "sort_by": "rating"}),
    ("open_product", {"product_id": "pixel-8-pro"}),
    ("open_product", {"product_id": "nokia-3310"}),
    ("open_product", {"product_id": "it's"}),
    ("apply_filters", {}),
    ("apply_filters", {"brand": "google", "min_price": 600, "max_price": 800}),
    ("apply_filters", {"category": "budget"}),
    ("apply_filters", {"category": "premium"}),
    ("clear_filters", {}),
    ("go_home", {}),
    *(
        ("highlight_feature", {"product_id": "galaxy-s24", "feature": feature})
        for feature in shopping.Feature.__args__
    ),
    ("highlight_feature", {"product_id": "nokia-3310", "feature": "battery"}),
    ("compare_products", {"product_ids": ["galaxy-s24", "pixel-8-pro"]}),
    ("compare_products", {"product_ids": ["nokia-3310", "galaxy-s24"]}),
    ("compare_products", {"product_ids": ["nokia-3310"]}),
    ("compare_products", {"product_ids": []}),
    ("add_to_cart", {"product_id": "galaxy-s24"}),
    ("add_to_cart", {"product_id": "nokia-3310"}),
    ("add_to_cart", {"product_id": "galaxy-s24"}),
    ("add_to_cart", {"product_id": "pixel-8"}),
    *(("sort_results", {"sort_by": key}) for key in catalog.VALID_SORTS),
    ("add_to_wishlist", {"product_id": "pixel-8"}),
    ("add_to_wishlist", {"product_id": "nokia-3310"}),
    ("add_to_wishlist", {"product_id": "pixel-8"}),
    ("add_to_wishlist", {"product_id": "galaxy-s24"}),
    ("open_faq", {}),
    *(("open_faq", {"topic": topic}) for topic in shopping.FaqTopic.__args__),
]


class Page:
    """The session a tool sees: it keeps what was put on screen."""

    def __init__(self) -> None:
        self.shown: list[dict[str, Any]] = []

    def dispatch(self, action: Action) -> None:
        self.shown.append(
            {"command": type(action).__voqal_action__, "payload": action.to_payload()}
        )


async def main() -> None:
    page = Page()

    class Brain(shopping.ShoppingBrain):
        @property
        def session(self) -> Any:
            return page

    brain = Brain(client=ScriptedGemini({}))  # pyright: ignore[reportArgumentType]
    tools = {tool.__name__: tool for tool in brain.tools}
    declared = {
        name: types.FunctionDeclaration.from_callable_with_api_option(
            callable=tool, use_json_schema=True
        ).model_dump(mode="json", exclude_none=True, by_alias=True)
        for name, tool in tools.items()
    }

    calls: list[dict[str, Any]] = []
    for name, fields in CALLS:
        parameters = list(shopping.ShoppingBrain.__dict__[name].__annotations__.items())
        arguments = [
            getattr(shopping, kind)(**fields) for param, kind in parameters if param != "return"
        ]
        page.shown = []
        record: list[tuple[str, ...]] = []
        token = silent_turn._LANDED.set(record)
        result = await tools[name](*arguments)
        silent_turn._LANDED.reset(token)
        assert len(record) <= 1
        assert len(page.shown) <= 1
        calls.append(
            {
                "tool": name,
                "args": fields,
                "shown": page.shown,
                "landed": list(record[0]) if record else [],
                "result": result,
            }
        )

    chosen = random.Random(41).sample(SEARCHES, 200)
    out = {
        "prompt": shopping._SYSTEM_INSTRUCTION,
        "greeting": shopping._GREETING,
        "phones": [str(p) for p in catalog.CATALOG],
        "searches": [
            {**s, "found": [p["id"] for p in catalog.search_catalog(**s)]} for s in chosen
        ],
        "declarations": list(declared.values()),
        "calls": calls,
    }
    path = Path(__file__).with_name("python.json")
    path.write_text(json.dumps(out, ensure_ascii=False, indent=1) + "\n", encoding="utf-8")


asyncio.run(main())
