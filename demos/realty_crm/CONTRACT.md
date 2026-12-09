# Realty CRM — the screen contract

A real-estate CRM for an Indian brokerage, on a phone. There is no web frontend:
the app is the Flutter example in `voqalize-flutter/example`, and this demo is
its brain. Priya is the voice and the face.

The app has these screens:

- **Leads**: the list of enquiries, with a search box and filter chips.
- **Lead**: the capture form for one lead, new or existing.
- **Properties**: the list of listings, with a search box and filter chips.
- **Property**: the capture form for one listing, new or existing.

## Who owns what

The app owns the records. It holds them, assigns ids and saves them, and it
works without a call. When a call connects it sends its records with
`records_loaded`, split over as many messages as the app-message size cap (64 KB)
needs; each one adds to what the brain holds. After that it sends one `record_saved` for each save. The brain keeps a mirror of
the records from those events, because a tool answers within the SDK's tool budget
and cannot wait on a round trip to the phone. Searching and matching run in the
brain, and the app shows exactly the ids it is sent.

The brain owns nothing on screen. Each move is an `Action`. The app reports what
the user does by hand as an `AppEvent`, and never echoes a move the brain made.

## Brain → app (`ui-command`)

| command | payload | the app |
|---|---|---|
| `go_to` | `screen`: `leads` or `properties` | shows that list and clears its filter |
| `show_leads` | `ids`, `label` | shows the Leads list with only `ids`, in that order, and `label` as a removable chip |
| `show_properties` | `ids`, `label` | the same, on Properties |
| `open_record` | `kind`, `id` | opens that record's form |
| `new_record` | `kind`, `values` | opens a blank form of that kind, with `values` filled in |
| `set_fields` | `kind`, `values` | sets `values` on the open form, and highlights each changed field briefly |
| `save_form` | `kind` | saves the open form, then replies `record_saved` or `save_refused` |
| `update_record` | `kind`, `id`, `values` | sets `values` on that saved record and saves it, without opening its form, then replies `record_updated`; if its form is open, the form shows them too |
| `end_call` | | hangs up once Priya's goodbye has finished playing |

`kind` is `lead` or `property`. `values` maps field names to wire values. A field
set to `null` is cleared.

## App → brain (`ui-event`)

| event | payload | sent when |
|---|---|---|
| `records_loaded` | `leads`, `properties`: lists of records | the call connects, in parts if large |
| `screen_synced` | `screen`, `record_id`, `values`, `dirty`, `shown` | the call connects or reconnects: where the app stands, so the brain starts from it without telling the model anything moved |
| `screen_shown` | `screen`, `record_id` | the user changes screen by hand |
| `list_searched` | `kind`, `text` | the user types in a list's search box or clears a chip |
| `field_edited` | `kind`, `field`, `value` | the user changes a form field by hand |
| `record_saved` | `kind`, `record` | a save succeeds, either by hand or after `save_form` |
| `save_refused` | `kind`, `missing` | a save fails validation |
| `record_updated` | `kind`, `record` | an `update_record` is saved |
| `calls_loaded` | `calls`, `allowed` | the call connects, and again when the app comes back to the front |
| `call_to_log` | `call` | the user taps "Log it" on a phone call that just ended |

`screen` is `leads`, `lead`, `properties` or `property`. `record_id` is null on
a new, unsaved form.
In `screen_synced`, `values` is the open form's fields as they stand (null with
no form open), and `shown` maps `lead` and `property` to the chip the brain last
put on that list, `{label, ids}`, or null.

## The phone

The app reads the phone's call log and contacts, with the user's permission. It
sends the latest calls of the last week, newest first, in `calls_loaded`; each
call is `phone`, `name` (the contact's name, or null), `direction` (`incoming`,
`outgoing`, `missed` or `rejected`), `at` (local ISO time) and `seconds`.
`allowed` is false when the user has not given the permission, and `calls` is
then empty. The brain matches a call to a lead by the last ten digits of the
number.

When the app comes back to the front after a call with a known number or a
call longer than half a minute, it offers a card above the "Ask Priya" button
to log that call. Tapping it starts Priya if she is not on the call, and sends
`call_to_log` with that call.

## Fields

The names and values are the ones in `backend/records.py`, and the app's form
uses the same names. Amounts are whole rupees: 80 lakh is `8000000`. Dates are
ISO (`2026-12-05`). Mobile numbers are the ten digits, without `+91`.

**Lead**: `name`, `phone`, `email`, `source`, `status`, `deal` (buy or rent),
`property_type`, `bhk`, `city`, `localities` (free text, comma separated),
`budget_min`, `budget_max`, `possession` (ready, under construction or any),
`purpose` (self use or investment), `home_loan` (bool), `follow_up` (date),
`notes`.

**Property**: `listing` (sale or rent), `property_type`, `bhk`, `project`,
`city`, `locality`, `carpet_area` (sq ft), `floor`, `total_floors`, `facing`,
`furnishing`, `price` (sale), `rent` and `deposit` (rent), `possession`, `rera`,
`amenities` (list), `owner_name`, `owner_phone`, `status`.

## Saving

Both sides apply the same rules (`records.problems`):

- A lead needs a name and a valid mobile number (ten digits, starting 6 to 9).
  A minimum budget must not exceed the maximum.
- A property needs a listing type, a property type, a city and a locality, plus
  a price when it is for sale or a rent when it is for rent. An owner mobile, if
  given, must be valid.

## Matching

`records.matches_for(lead)` gives the available properties that fit a lead. These
filters apply: buy or rent, property type, BHK, city, possession, and the budget
band widened by a tenth on each side. A field the lead left unset does not
filter. Properties in the lead's named localities come first.
