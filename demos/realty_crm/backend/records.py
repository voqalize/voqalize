"""The CRM's two record kinds — leads and properties — and the rules both sides share.

The app owns the records: it holds them, assigns ids and saves. The brain holds a
mirror (``Store``) filled from the app's ``records_loaded`` and ``record_saved``
events, because a tool answers within the SDK's tool budget and cannot wait on a
round trip to the phone. Searching and matching therefore run here, and the app
shows exactly the ids the brain sends.

Validation runs on both sides with the same rules (``CONTRACT.md``, "Saving"), so
the agent can say what is missing before it asks the app to save, and the app
refuses the same form when the person presses Save by hand.

Every choice field's values are the wire values. The app's labels for them live in
the app; the words the agent says for them live in ``LABELS`` here.
"""

from __future__ import annotations

import difflib
import re
from dataclasses import dataclass, field
from datetime import date
from typing import Any, Literal, get_args

Deal = Literal["buy", "rent"]
Listing = Literal["sale", "rent"]
PropertyType = Literal["apartment", "villa", "independent_house", "plot", "commercial"]
Bhk = Literal["1rk", "1bhk", "2bhk", "3bhk", "4bhk", "5bhk_plus"]
City = Literal[
    "bengaluru", "mumbai", "pune", "hyderabad", "chennai", "delhi_ncr", "kolkata", "ahmedabad"
]
Source = Literal[
    "website",
    "99acres",
    "magicbricks",
    "housing",
    "walk_in",
    "referral",
    "facebook",
    "google_ads",
    "channel_partner",
]
LeadStatus = Literal[
    "new",
    "contacted",
    "site_visit_scheduled",
    "site_visit_done",
    "negotiation",
    "booked",
    "lost",
]
Possession = Literal["ready", "under_construction"]
WantedPossession = Literal["ready", "under_construction", "any"]
Purpose = Literal["self_use", "investment"]
Facing = Literal[
    "east", "west", "north", "south", "north_east", "north_west", "south_east", "south_west"
]
Furnishing = Literal["unfurnished", "semi_furnished", "fully_furnished"]
Amenity = Literal[
    "lift",
    "power_backup",
    "covered_parking",
    "gym",
    "swimming_pool",
    "clubhouse",
    "security",
    "play_area",
    "garden",
]
PropertyStatus = Literal["available", "on_hold", "sold", "rented"]
Kind = Literal["lead", "property"]

#: What the agent says for a wire value, where the value itself would read badly.
LABELS: dict[str, str] = {
    "1rk": "1 RK",
    "1bhk": "1 BHK",
    "2bhk": "2 BHK",
    "3bhk": "3 BHK",
    "4bhk": "4 BHK",
    "5bhk_plus": "5+ BHK",
    "independent_house": "independent house",
    "delhi_ncr": "Delhi NCR",
    "99acres": "99acres",
    "magicbricks": "MagicBricks",
    "housing": "Housing.com",
    "walk_in": "walk-in",
    "google_ads": "Google Ads",
    "channel_partner": "channel partner",
    "site_visit_scheduled": "site visit scheduled",
    "site_visit_done": "site visit done",
    "under_construction": "under construction",
    "self_use": "self use",
    "semi_furnished": "semi-furnished",
    "fully_furnished": "fully furnished",
    "on_hold": "on hold",
    "north_east": "north-east",
    "north_west": "north-west",
    "south_east": "south-east",
    "south_west": "south-west",
    "power_backup": "power backup",
    "covered_parking": "covered parking",
    "swimming_pool": "swimming pool",
    "play_area": "play area",
}

#: The fields of each form, in the order the form shows them. The app's form
#: builds from the same names (CONTRACT.md, "Fields").
LEAD_FIELDS: tuple[str, ...] = (
    "name",
    "phone",
    "email",
    "source",
    "status",
    "deal",
    "property_type",
    "bhk",
    "city",
    "localities",
    "budget_min",
    "budget_max",
    "possession",
    "purpose",
    "home_loan",
    "follow_up",
    "notes",
)
PROPERTY_FIELDS: tuple[str, ...] = (
    "listing",
    "property_type",
    "bhk",
    "project",
    "city",
    "locality",
    "carpet_area",
    "floor",
    "total_floors",
    "facing",
    "furnishing",
    "price",
    "rent",
    "deposit",
    "possession",
    "rera",
    "amenities",
    "owner_name",
    "owner_phone",
    "status",
)

_MOBILE = re.compile(r"^[6-9]\d{9}$")


def say(value: Any) -> str:
    """A field value the way the agent should read it."""
    if isinstance(value, bool):
        return "yes" if value else "no"
    if isinstance(value, list):
        return ", ".join(say(v) for v in value)  # pyright: ignore[reportUnknownVariableType]
    text = str(value)
    return LABELS.get(text, text.replace("_", " "))


def rupees(amount: int | None) -> str:
    """₹ in the Indian way: lakh and crore, as an agent would say it."""
    if not amount:
        return ""
    if amount >= 1_00_00_000:
        return f"₹{amount / 1_00_00_000:.2f}".rstrip("0").rstrip(".") + " crore"
    if amount >= 1_00_000:
        return f"₹{amount / 1_00_000:.2f}".rstrip("0").rstrip(".") + " lakh"
    return f"₹{amount:,}"


def mobile(text: str | None) -> str:
    """The ten digits of an Indian mobile number, without +91, spaces or dashes."""
    digits = re.sub(r"\D", "", text or "")
    if len(digits) == 12 and digits.startswith("91"):
        digits = digits[2:]
    if len(digits) == 11 and digits.startswith("0"):
        digits = digits[1:]
    return digits


def problems(kind: Kind, values: dict[str, Any]) -> list[str]:
    """What stops this form saving, in words the agent can say; empty when it saves."""
    out: list[str] = []
    if kind == "lead":
        if not str(values.get("name") or "").strip():
            out.append("the lead's name")
        phone = values.get("phone")
        if not phone:
            out.append("a mobile number")
        elif not _MOBILE.match(mobile(phone)):
            out.append("a valid ten-digit mobile number")
        low, high = values.get("budget_min"), values.get("budget_max")
        if low and high and int(low) > int(high):
            out.append("a minimum budget below the maximum")
        return out
    for name, said in (
        ("listing", "whether it is for sale or rent"),
        ("property_type", "the property type"),
        ("city", "the city"),
        ("locality", "the locality"),
    ):
        if not values.get(name):
            out.append(said)
    if values.get("listing") == "sale" and not values.get("price"):
        out.append("the asking price")
    if values.get("listing") == "rent" and not values.get("rent"):
        out.append("the monthly rent")
    owner = values.get("owner_phone")
    if owner and not _MOBILE.match(mobile(owner)):
        out.append("a valid ten-digit owner mobile number")
    return out


def title(kind: Kind, record: dict[str, Any]) -> str:
    """The one line a list row shows for a record, and the agent says."""
    if kind == "lead":
        return str(record.get("name") or "Unnamed lead")
    parts = [say(record["bhk"])] if record.get("bhk") else []
    parts.append(say(record.get("property_type") or "property"))
    where = record.get("project") or record.get("locality")
    return " ".join(parts) + (f" in {where}" if where else "")


def summary(kind: Kind, record: dict[str, Any]) -> str:
    """The rest of a row: what the agent reads after the title."""
    bits: list[str] = []
    if kind == "lead":
        want = " ".join(say(record[k]) for k in ("bhk", "property_type") if record.get(k))
        if want:
            bits.append(f"wants {want}" + (" to rent" if record.get("deal") == "rent" else ""))
        where = record.get("localities") or (say(record["city"]) if record.get("city") else "")
        if where:
            bits.append(f"in {where}")
        low, high = record.get("budget_min"), record.get("budget_max")
        if high:
            bits.append(f"budget {rupees(low) + ' to ' if low else 'up to '}{rupees(high)}")
        if record.get("status"):
            bits.append(say(record["status"]))
        if record.get("follow_up"):
            bits.append(f"follow up {record['follow_up']}")
        return ", ".join(bits)
    if record.get("listing") == "rent" and record.get("rent"):
        bits.append(f"{rupees(record['rent'])} a month")
    elif record.get("price"):
        bits.append(rupees(record["price"]))
    if record.get("carpet_area"):
        bits.append(f"{record['carpet_area']} sq ft")
    if record.get("city"):
        bits.append(say(record["city"]))
    if record.get("status"):
        bits.append(say(record["status"]))
    return ", ".join(bits)


@dataclass
class LeadQuery:
    """A lead search: every set field must hold."""

    text: str | None = None
    status: str | None = None
    city: str | None = None
    deal: str | None = None
    bhk: str | None = None
    property_type: str | None = None
    source: str | None = None
    follow_up_by: str | None = None


@dataclass
class PropertyQuery:
    """A property search: every set field must hold."""

    text: str | None = None
    listing: str | None = None
    property_type: str | None = None
    bhk: str | None = None
    city: str | None = None
    status: str | None = None
    furnishing: str | None = None
    min_amount: int | None = None
    max_amount: int | None = None
    amenities: list[str] = field(default_factory=list)


_TEXT_FIELDS: dict[Kind, tuple[str, ...]] = {
    "lead": ("name", "phone", "email", "localities", "notes"),
    "property": ("project", "locality", "owner_name", "owner_phone", "rera"),
}


def _has_text(kind: Kind, record: dict[str, Any], text: str | None) -> bool:
    """Every word of ``text`` appears in one of the record's text fields, or a
    word there is spelled close to it: speech to text writes "Belindur" for
    Bellandur, and the agent still means the place."""
    if not text:
        return True
    haystack = " ".join(str(record.get(f) or "") for f in _TEXT_FIELDS[kind]).lower()
    digits = mobile(text)
    if len(digits) >= 4 and digits in re.sub(r"\D", "", haystack):
        return True
    words = re.findall(r"[a-z0-9]+", haystack)
    return all(word in haystack or _near(word, words) for word in text.lower().split())


#: How alike two spellings must be to count as one word (difflib's ratio). At
#: this, Belindur meets Bellandur and Koramangla meets Koramangala, while
#: Whitefield and Whitehall stay apart.
_NEAR = 0.8


def _near(word: str, words: list[str]) -> bool:
    if len(word) < 5:
        return False
    return bool(difflib.get_close_matches(word, words, n=1, cutoff=_NEAR))


def known_localities(*books: dict[str, dict[str, Any]]) -> list[str]:
    """Every locality the records name, as they spell it."""
    seen: dict[str, str] = {}
    for book in books:
        for r in book.values():
            for place in str(r.get("localities") or r.get("locality") or "").split(","):
                if place.strip():
                    seen.setdefault(place.strip().lower(), place.strip())
    return list(seen.values())


def spell_locality(said: str, known: list[str]) -> str:
    """``said`` as the records spell that locality, when one is close; else as said."""
    by_lower = {k.lower(): k for k in known}
    if said.lower() in by_lower:
        return by_lower[said.lower()]
    close = difflib.get_close_matches(said.lower(), list(by_lower), n=1, cutoff=_NEAR)
    return by_lower[close[0]] if close else said


def amount(record: dict[str, Any]) -> int | None:
    """What a property costs in its own terms: the rent for a rental, else the price."""
    value = record.get("rent") if record.get("listing") == "rent" else record.get("price")
    return int(value) if value else None


def find_leads(leads: dict[str, dict[str, Any]], q: LeadQuery) -> list[str]:
    """Lead ids matching ``q``, the soonest follow-up first, then by name."""
    out: list[str] = []
    for lid, r in leads.items():
        if not _has_text("lead", r, q.text):
            continue
        if any(
            want and r.get(name) != want
            for name, want in (
                ("status", q.status),
                ("city", q.city),
                ("deal", q.deal),
                ("bhk", q.bhk),
                ("property_type", q.property_type),
                ("source", q.source),
            )
        ):
            continue
        if q.follow_up_by and not (r.get("follow_up") and r["follow_up"] <= q.follow_up_by):
            continue
        out.append(lid)
    return sorted(out, key=lambda i: (leads[i].get("follow_up") or "9999", title("lead", leads[i])))


def find_properties(props: dict[str, dict[str, Any]], q: PropertyQuery) -> list[str]:
    """Property ids matching ``q``, cheapest first within sale, then rent."""
    out: list[str] = []
    for pid, r in props.items():
        if not _has_text("property", r, q.text):
            continue
        if any(
            want and r.get(name) != want
            for name, want in (
                ("listing", q.listing),
                ("property_type", q.property_type),
                ("bhk", q.bhk),
                ("city", q.city),
                ("status", q.status),
                ("furnishing", q.furnishing),
            )
        ):
            continue
        cost = amount(r)
        if q.min_amount and (cost is None or cost < q.min_amount):
            continue
        if q.max_amount and (cost is None or cost > q.max_amount):
            continue
        if any(a not in (r.get("amenities") or []) for a in q.amenities):
            continue
        out.append(pid)
    return sorted(out, key=lambda i: (props[i].get("listing") != "sale", amount(props[i]) or 0, i))


def matches_for(lead: dict[str, Any], props: dict[str, dict[str, Any]]) -> list[str]:
    """Available properties that fit a lead's requirement (CONTRACT.md, "Matching").

    Unset requirement fields do not filter. The budget band is widened by a tenth
    on each side, the way an agent shows a little over budget."""
    listing = {"buy": "sale", "rent": "rent"}.get(str(lead.get("deal") or ""))
    q = PropertyQuery(
        listing=listing,
        property_type=lead.get("property_type"),
        bhk=lead.get("bhk"),
        city=lead.get("city"),
        status="available",
        min_amount=int(lead["budget_min"] * 0.9) if lead.get("budget_min") else None,
        max_amount=int(lead["budget_max"] * 1.1) if lead.get("budget_max") else None,
    )
    found = find_properties(props, q)
    wanted = possession_wanted(lead)
    if wanted:
        found = [p for p in found if props[p].get("possession") in (wanted, None)]
    places = [p.strip().lower() for p in str(lead.get("localities") or "").split(",") if p.strip()]
    if places:
        # Named localities come first; the rest of the city still shows after them.
        found.sort(key=lambda p: str(props[p].get("locality") or "").lower() not in places)
    return found


def possession_wanted(lead: dict[str, Any]) -> str | None:
    value = lead.get("possession")
    return None if value in (None, "any") else str(value)


def today_ist() -> date:
    from datetime import datetime, timedelta, timezone

    return datetime.now(timezone(timedelta(hours=5, minutes=30))).date()


def choices(kind: type[Any]) -> tuple[str, ...]:
    """The wire values of a ``Literal`` choice type."""
    return tuple(get_args(kind))
