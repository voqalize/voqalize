# Realty CRM: the Android app

A real-estate CRM for India, run by voice. It has a list and a capture form
for leads (buyers and tenants: budget, configuration, localities, possession,
home loan, follow-up) and for properties (listing type, configuration, carpet
area, floor, facing, furnishing, price or rent and deposit, RERA number,
amenities, owner). Tap **Ask Priya** and talk; her face stays on screen while
you move around the app.

It is a Flutter app on the published `voqalize` and `voqalize_avatar`
packages. Its brain is beside it in [`../backend/`](../backend/), and
[`../CONTRACT.md`](../CONTRACT.md) lists every message the app and the brain
exchange. Android only for now.

## Run it

An app never holds a Voqalize key. A backend keeps the key and mints a session
per call; the app POSTs to it and connects with the answer.

To try the app on a phone against our dev agent, point it at the dev brains
host, which runs that backend beside the brain
([`routes.py`](../backend/routes.py)).
It works on any network, with nothing running on your machine:

```sh
flutter run --dart-define=MINT_URL=https://brain.dev.voqalize.com/realty_crm/session
```

To run it against an agent of your own, run the mint server from this folder:

```sh
VOQALIZE_SECRET_KEY=sk_... VOQALIZE_AGENT_ID=<your realty_crm agent> \
  dart run tool/mint_server.dart
```

It calls Voqalize's `sessions.connect` unless `VOQALIZE_API` names another, and listens on
`127.0.0.1:8787`, which the Android emulator reaches as `10.0.2.2:8787`: the
app's default. A phone on USB reaches it after `adb reverse tcp:8787 tcp:8787`,
with `--dart-define=MINT_URL=http://127.0.0.1:8787/session`. Over Wi-Fi, start
the server with `HOST=0.0.0.0` and use `http://<your machine>:8787/session`;
many routers keep one client from reaching another, so prefer USB.

```sh
flutter run
```

For a demo build with no server, give the app a publishable key instead: a
`pk_` for the agent, whose allowed origins include the origin the app sends.
Put them in `voqalize.local.json` (ignored by git; never commit a key):

```json
{
  "VOQALIZE_PUBLISHABLE_KEY": "pk_live_...",
  "VOQALIZE_AGENT_ID": "<your realty_crm agent>",
  "VOQALIZE_ORIGIN": "https://<an origin on the key's list>"
}
```

```sh
flutter run --dart-define-from-file=voqalize.local.json
```

Anyone with the APK has that key, so keep such builds to demos.

## Things to say

- "Show me leads looking in Whitefield under a crore."
- "Whose follow-ups are due?"
- "Open Vikram Singh."
- "New lead: Arjun Mehta, 98450 12345, wants a 3 BHK in Baner, budget 1.2 to
  1.5 crore, ready to move, needs a home loan." Then "save it".
- "Add a property: 2 BHK for rent in Powai, Hiranandani Gardens, 850 square
  feet, 55,000 a month, three months deposit, semi furnished."
- "Which properties match this lead?"
- "Go to properties."
- "What's on my plate today?": the day's site visits, overdue and due
  follow-ups, and missed calls from leads.
- "Any missed calls?" and "Add the last caller as a lead.": read from the
  phone's call log, once the app has been allowed it.
- After a call of yours with a lead, come back to the app and tap **Log it**,
  then say how it went: Priya writes the note, moves the status and sets the
  next follow-up.

Whatever you type or tap is reported to Priya too, so she knows what is on
screen.
