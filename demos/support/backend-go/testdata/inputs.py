"""What the support brain is asked, for ``python.json`` (see demos/bin/pytable.py)."""

from __future__ import annotations

import base64
import random
from typing import Any

from google.genai import types
from pytable import Step, call, idle, message, redial, say, texts, tool
from voqalize_demos._loaded.support import app_events, brain, catalog
from voqalize_demos.testing import fail, reply

ORDER, ITEM = "VQ-10588", "bt-mic-pro"
PNG = "data:image/png;base64,iVBORw0KGgo="


def event(name: str, **payload: Any) -> Step:
    return message("ui-event", {"event": name, "payload": payload})


def verdict() -> Step:
    """The silence after a photo or a submit, in which the brain answers it."""
    return idle(1, reply("One moment."))


# What repr() and a format turn on.
WORDS = [
    "it's",
    'say "hi"',
    """it's "x\"""",
    "a\\b",
    "two\nlines\r\t",
    "100% %s {0} {x}",
    "\xa0\u200b\x1f\x7f",
    "\u095d \u0922\u093c 😀",
    "\u2028<b>&",
]
NUMBERS = [0, -1, 2.0, -0.0, 1e3, 10**12, "007", " 3 ", "+4", "2.0", "1_0", "\u0663", "", "x", True]
ANSWERS = [0, 1, 1.0, 2, "true", "FALSE", "yes", "off", "1", "t", "", " true", "maybe"]

CALLS = [
    # Every tool, with what each may leave out and each refusal.
    call(
        tool("open_orders"),
        *(tool("open_order", order_id=o) for o in [*catalog.VALID_ORDER_IDS, "VQ-1", "it's", ""]),
        *(
            tool("highlight_item", order_id=ORDER, item_id=i)
            for i in [*catalog.VALID_ITEM_IDS, "nokia-3310", ""]
        ),
        tool(
            "start_diagnostics", order_id=ORDER, item_id=ITEM, steps=["Charged", " LED on ", "it's"]
        ),
        tool(
            "start_diagnostics",
            order_id=ORDER,
            item_id=ITEM,
            steps=["", "Charged", " \x1c\u3000", "Paired"],
        ),
        tool("start_diagnostics", order_id=ORDER, item_id=ITEM, steps=[]),
        tool("start_diagnostics", order_id=ORDER, item_id=ITEM, steps=["", "  "]),
        tool("start_diagnostics", order_id="VQ-1", item_id=ITEM, steps=["Charged"]),
        tool("start_diagnostics", order_id=ORDER, item_id="nokia-3310", steps=["Charged"]),
        tool("record_diagnostic", step=1, summary="Charged."),
        tool("record_diagnostic", step=2, summary="", result="issue"),
        tool("record_diagnostic", step="3", summary="As text.", result="ok"),
        tool("complete_diagnostics", resolved=True),
        tool("complete_diagnostics", resolved=False, reason="Won't pair"),
        tool("start_return", order_id=ORDER, item_id=ITEM, reason="It's “dead”, isn't it"),
        tool("start_return", order_id="VQ-10301", item_id=ITEM, reason="Not in that order."),
        tool("start_return", order_id="VQ-1", item_id=ITEM, reason="No such order."),
        tool("start_return", order_id=ORDER, item_id="nokia-3310", reason="No such item."),
        tool("request_photo"),
        *(
            tool("set_photo_check", matches=matches, box_present=box)
            for matches in (True, False)
            for box in (True, False)
        ),
        tool("set_photo_check", matches=True, box_present=True, note="Seal intact."),
        tool("fill_return_form", reason="Dead."),
        tool(
            "fill_return_form",
            reason="Dead.",
            condition="Sealed",
            refund_method="store_credit",
            notes="Leave at the door.",
        ),
        # Refused: what is told differs, that nothing is shown does not.
        tool("open_order"),
        tool("open_order", order_id=ORDER, page=2),
        tool("record_diagnostic", step=1, summary="x", result="maybe"),
        tool("record_diagnostic", step=1.5, summary="x"),
        tool("fill_return_form", reason="Dead.", refund_method="cash"),
        idle(1),
        idle(2),
    ),
    # A photo, of an item it names or of the one being returned, and what the next silence
    # or the next words make of it.
    call(
        idle(1),
        event("photo_uploaded", image=PNG),
        verdict(),
        idle(2),
        event("photo_uploaded", image=PNG, item_id="galaxy-a55"),
        verdict(),
        event("photo_uploaded", image=PNG, item_id="nokia-3310"),
        verdict(),
        tool("start_return", order_id=ORDER, item_id="buds-sonic", reason="Cuts out."),
        event("photo_uploaded", image=PNG, item_id=""),
        verdict(),
        tool("start_diagnostics", order_id=ORDER, item_id=ITEM, steps=["Charged"]),
        tool("start_return", order_id="VQ-1", item_id="galaxy-a55", reason="Refused."),
        event("photo_uploaded", image=PNG),
        event("photo_uploaded", image=PNG, item_id="pixel-8-pro"),
        verdict(),
        idle(2),
        event("photo_uploaded", image=PNG),
        say("Is it fine?", reply("It is.")),
        idle(1),
        # A verdict that fails is not owed any more.
        event("photo_uploaded", image=PNG),
        idle(1, fail()),
        idle(2),
        # A silent verdict, which the brain has a line for.
        event("photo_uploaded", image=PNG),
        idle(
            3,
            tool("set_photo_check", matches=True, box_present=True).replies[0],
        ),
        event("photo_uploaded", image=PNG),
        say("Thanks.", reply("Anytime.")),  # pytable reads a tool's results from the next request
        event("photo_uploaded", image=PNG),
        redial(),
        idle(1),
        event("photo_uploaded", image=PNG),
        verdict(),
    ),
    # The submit, and messages that say nothing the brain can use.
    call(
        event("return_submitted", order_id=ORDER, item_id=ITEM, rma="RMA-48213"),
        verdict(),
        idle(2),
        event("return_submitted"),
        verdict(),
        event("return_submitted", rma=7),
        event("return_submitted", rma=None),
        event("return_submitted", rma="RMA-1", total=79),
        event("photo_uploaded"),
        event("photo_uploaded", image=None),
        event("photo_uploaded", image="data:image/png;base64,"),
        event("photo_uploaded", image="data:image/png;base64,A"),
        event("photo_uploaded", image="iVBORw0KGgo="),
        event("page_changed", page="orders"),
        message("ui-event", {"event": "photo_uploaded"}),
        idle(1),
        message("client-message", {"t": "return_submitted", "d": {"rma": "RMA-2"}}),
        verdict(),
        init={"orders": [], "language": "hi"},
    ),
    # What repr() turns on, in everything that a tool gives back or a note says.
    call(
        *(tool("open_order", order_id=o) for o in [*WORDS, "vq-10588", " VQ-10588"]),
        *(tool("highlight_item", order_id=ORDER, item_id=w) for w in WORDS),
        tool("start_diagnostics", order_id=ORDER, item_id=ITEM, steps=WORDS),
        *(tool("start_return", order_id=ORDER, item_id=ITEM, reason=w) for w in WORDS),
        *(step for w in WORDS for step in (event("return_submitted", rma=w), verdict())),
        # Whatever else counts as a number or a yes for pydantic, and what does not.
        *(tool("record_diagnostic", step=n, summary="x") for n in NUMBERS),
        *(tool("complete_diagnostics", resolved=v) for v in ANSWERS),
        tool("complete_diagnostics", resolved=True, reason=None),
        tool("start_return", order_id=ORDER, item_id=ITEM, reason=7),
        tool("start_diagnostics", order_id=ORDER, item_id=ITEM, steps="Charged"),
        tool("start_diagnostics", order_id=ORDER, item_id=ITEM, steps=["Charged", None]),
    ),
    # What a photo is of. To point at an item, or to be refused, begins no return.
    call(
        tool("highlight_item", order_id=ORDER, item_id="charger-65w"),
        event("photo_uploaded", image=PNG),
        verdict(),
        tool("start_diagnostics", order_id=ORDER, item_id="charger-65w", steps=[" "]),
        tool("start_diagnostics", order_id="VQ-1", item_id="charger-65w", steps=["Charged"]),
        event("photo_uploaded", image=PNG),
        verdict(),
        tool("start_return", order_id=ORDER, item_id="buds-sonic", reason="Cuts out."),
        tool("start_return", order_id=ORDER, item_id="nokia-3310", reason="Refused."),
        tool("complete_diagnostics", resolved=True),
        *(
            step
            for i in ("", " ", "GALAXY-A55", "galaxy-a55 ", "Samsung Galaxy A55")
            for step in (event("photo_uploaded", image=PNG, item_id=i), verdict())
        ),
        # A photo of no bytes is shown all the same. One that cannot be read is not, and
        # leaves what was owed before it.
        event("photo_uploaded", image="data:image/png;base64,===="),
        event("photo_uploaded", image="data:image/png;base64,A"),
        idle(4, reply("One moment.")),
        event("return_submitted", rma="RMA-1"),
        event("photo_uploaded"),
        verdict(),
        event("return_submitted", rma="RMA-1"),
        say("", reply("Yes?")),
        idle(1),
    ),
]


HEADERS = [
    "data:image/png;base64",
    "data:image/webp",
    "data:;base64",
    "data:;",
    "data:",
    "",
    "image/png;base64",
    "DATA:image/png;base64",
    " data:image/png;base64",
    "data:image/png;charset=x;base64",
    "data:text/plain; x",
]
TAILS = ["iVBORw0KGgo=", "", ",", "iVBORw0KGgo=,iVBORw0KGgo=", "A", "????"]


def _texts() -> list[str]:
    """Base64 as it should be and as it should not: short ones, so that every place of a
    digit, a pad and a stray character comes up."""
    rng = random.Random(41)
    texts = ["".join(rng.choices("AQgz9+/", k=n)) for n in range(1, 14)]
    for _ in range(700):
        alphabet = rng.choice(
            ("AQgz9+/=", "Aq/==", "AZaz09+/=-_? \n%\x00\x7f", "Az==\u00e9", "Az=\u0141\U0001f600")
        )
        texts.append("".join(rng.choices(alphabet, k=rng.randint(1, 13))))
    return list(dict.fromkeys(texts))


def _photo(image: str) -> dict[str, Any]:
    """What the model is shown of a photo; nothing when the brain drops it."""
    shown: list[types.Content] = []
    b = brain.SupportBrain(client=None)  # pyright: ignore[reportArgumentType]
    b.append_to_context = shown.append
    b.apply_event(app_events.PhotoUploaded(image=image))
    if not shown:
        return {"image": image, "mime": "", "bytes": None}
    blob = (shown[0].parts or [])[0].inline_data
    assert blob is not None
    assert blob.data is not None
    return {"image": image, "mime": blob.mime_type, "bytes": base64.b64encode(blob.data).decode()}


def tables() -> dict[str, Any]:
    more: catalog.Order = {
        **catalog.ORDERS[0],
        "lines": [{"item_id": ITEM, "qty": 3}, {"item_id": "buds-sonic", "qty": 2}],
    }
    return {
        # The shopper has one of each, which says nothing about how a total is made.
        "more": str(catalog.order_detail(more)),
        "photos": [_photo(f"{h},{t}") for h in HEADERS for t in TAILS]
        + [_photo(t) for t in ("", "x", PNG)]
        + [_photo(f"data:image/png;base64,{t}") for t in _texts()],
    }


def edges() -> dict[str, list[Any]]:
    rng = random.Random(7)
    urls = texts(rng, [f"{h},iVBORw0KGgo=" for h in HEADERS], 900)
    digits = [*"AQgz9+/=\n -_"]
    urls += ["data:x;," + "".join(rng.choices(digits, k=rng.randint(14, 60))) for _ in range(300)]
    return {"photos": [[*_photo(url).values()] for url in dict.fromkeys(urls)]}
