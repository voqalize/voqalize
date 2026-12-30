"""What the shopping brain is asked, for ``python.json`` (see demos/bin/pytable.py)."""

from __future__ import annotations

import itertools
import random
from typing import Any

from pytable import around, call, redial, texts, tool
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
    ),
    # A price the model writes in another way, and one that is no price.
    call(
        *(
            tool("search_products", brand="Google", max_price=price)
            for price in ("699", 699.0, " 699 ", "699.0", 698, -1, 10**12, None, 699.5, "1,000")
        ),
        tool("apply_filters", min_price=699, max_price=699),
        tool("apply_filters", min_price=800, max_price=700),
        tool("search_products", query=None),
        tool("search_products", category="Budget", sort_by="Rating"),
        tool("compare_products", product_ids=["pixel-8", "nokia-3310", "pixel-8"]),
        tool("open_product", product_id="Pixel-8"),
        tool("open_product", product_id='"it\'s"\n\\'),
        tool("open_faq", topic=None),
        tool("open_faq", topic=""),
    ),
    # The cart and the wishlist are two lists, and a new brain begins with none.
    call(
        tool("add_to_cart", product_id="pixel-8"),
        tool("add_to_cart", product_id="galaxy-s24"),
        tool("add_to_wishlist", product_id="pixel-8"),
        redial(),
        tool("add_to_cart", product_id="galaxy-s24"),
        tool("add_to_wishlist", product_id="galaxy-s24"),
    ),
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


def edges() -> dict[str, list[Any]]:
    rng = random.Random(7)
    phones = catalog.CATALOG
    # Every word of every field, so also those of the fields a search does not read.
    words = {w for p in phones for v in p.values() for w in str(v).split()}
    queries = [*sorted(words), *texts(rng, ["iPhone", "small camera", "Pixel 8", "zoom"], 400)]
    searches: list[dict[str, Any]] = [{"query": q} for q in queries]
    searches += [{"brand": b} for b in _words(rng, catalog.VALID_BRANDS)]
    searches += [{"category": c} for c in _words(rng, catalog.VALID_CATEGORIES)]
    prices = [n for n in around(*{p["price"] for p in phones}, 10**12) if isinstance(n, int)]
    searches += [{limit: n} for limit in ("min_price", "max_price") for n in prices]
    names = ("query", "brand", "category", "min_price", "max_price")
    place = {p["id"]: i for i, p in enumerate(phones)}

    # Phones that tie in one number and not in the others.
    lists: list[list[list[float]]] = [
        [
            [rng.choice((0, 499, 500)), rng.choice((4.4, 4.5)), rng.choice((9, 10)), 2023 + i % 2]
            for i in range(n)
        ]
        for n in (0, 1, 2, 3, 8, 20, 40)
    ]
    keys = [*catalog.VALID_SORTS, "", "Rating"]
    return {
        "search": [
            [
                *(s.get(n, "" if n == "query" else None) for n in names),
                [place[p["id"]] for p in catalog.search_catalog(**s)],
            ]
            for s in searches
        ],
        "sort": [[key, rows, _order(rows, key)] for rows in lists for key in keys],
        "known": [
            [w, catalog.as_category(w), catalog.as_sort_key(w)]
            for w in texts(rng, [*catalog.VALID_CATEGORIES, *catalog.VALID_SORTS], 250)
        ],
    }


def _words(rng: random.Random, words: list[str]) -> list[str]:
    """The words in many forms, also with the long s, which lower() leaves as it is."""
    return [*texts(rng, words, 250), *(w.replace("s", "\u017f") for w in words)]


def _order(rows: list[list[float]], key: str) -> list[int]:
    """Where each row was before sort_catalog."""
    fields = ("price", "rating", "review_count", "release_year")
    phones: list[Any] = [
        {**dict(zip(fields, row, strict=True)), "id": i} for i, row in enumerate(rows)
    ]
    return [p["id"] for p in catalog.sort_catalog(phones, key)]
