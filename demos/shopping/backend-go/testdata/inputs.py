"""What the shopping brain is asked, for ``python.json`` (see demos/bin/pytable.py)."""

from __future__ import annotations

import itertools
import random
from typing import Any

from pytable import call, tool
from voqalize_demos._loaded.shopping import brain, catalog

# Every tool, with each kind of argument it tells apart. One brain takes them all in
# order, so the counts carry over.
CALLS = [
    call(
        tool("search_products"),
        tool("search_products", query="Samsung", brand="Samsung", max_price=60000),
        tool("search_products", query="", category="flagship", sort_by="price_low"),
        tool("search_products", query="x", category="luxury", sort_by="weight"),
        tool("search_products", brand="", max_price=0, sort_by="rating"),
        tool("open_product", product_id="pixel-8-pro"),
        tool("open_product", product_id="nokia-3310"),
        tool("open_product", product_id="it's"),
        tool("apply_filters"),
        tool("apply_filters", brand="google", min_price=600, max_price=800),
        tool("apply_filters", category="budget"),
        tool("apply_filters", category="premium"),
        tool("clear_filters"),
        tool("go_home"),
        *(
            tool("highlight_feature", product_id="galaxy-s24", feature=feature)
            for feature in brain.Feature.__args__
        ),
        tool("highlight_feature", product_id="nokia-3310", feature="battery"),
        tool("compare_products", product_ids=["galaxy-s24", "pixel-8-pro"]),
        tool("compare_products", product_ids=["nokia-3310", "galaxy-s24"]),
        tool("compare_products", product_ids=["nokia-3310"]),
        tool("compare_products", product_ids=[]),
        tool("add_to_cart", product_id="galaxy-s24"),
        tool("add_to_cart", product_id="nokia-3310"),
        tool("add_to_cart", product_id="galaxy-s24"),
        tool("add_to_cart", product_id="pixel-8"),
        *(tool("sort_results", sort_by=key) for key in catalog.VALID_SORTS),
        tool("add_to_wishlist", product_id="pixel-8"),
        tool("add_to_wishlist", product_id="nokia-3310"),
        tool("add_to_wishlist", product_id="pixel-8"),
        tool("add_to_wishlist", product_id="galaxy-s24"),
        tool("open_faq"),
        *(tool("open_faq", topic=topic) for topic in brain.FaqTopic.__args__),
    )
]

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

# Where Go's strings.ToLower, TrimSpace and Fields would answer otherwise.
SEARCHES_ONLY_KIT_GETS_RIGHT: list[dict[str, Any]] = [
    {"query": "\x1c \x1f"},
    {"query": "zzz\x1dcamera"},
    {"query": "\u0130phone"},
    {"brand": "X\u0130aomi"},
    {"category": "m\u0130d-range"},
]


def tables() -> dict[str, Any]:
    return {
        "phones": [str(p) for p in catalog.CATALOG],
        "searches": [
            {**s, "found": [p["id"] for p in catalog.search_catalog(**s)]}
            for s in random.Random(41).sample(SEARCHES, 200) + SEARCHES_ONLY_KIT_GETS_RIGHT
        ],
    }
