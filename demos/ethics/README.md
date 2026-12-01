# Sutrava Speak-Up — an ethics and whistleblower helpline

Sutrava is a fictional Indian menswear company (two factories, a central warehouse, 124 stores, franchise
stores, a website and an app, vendors and job-work units). Listed companies publish a vigil-mechanism / ethics
helpline, and most of the calls it gets are really customer-service complaints. This demo puts a Voqalize agent on
that line: she talks to the caller like a person, quietly closes service and HR matters ("Okay, I've noted this.
I'll pass it to the team."), and for a genuine concern (sexual harassment, bribery, fraud, conflict of interest,
safety, labour rights, harassment, data misuse, retaliation, product tampering) asks the right case-specific
questions one at a time, takes evidence and files a case report the investigating officer can work from.

Everything here is fictional: the company, its units, people, numbers and cases.

## Pages

| Route | What |
|---|---|
| `/demos/ethics/` | **Contact Us**: customer care, stores, corporate office, press, careers, the Grievance Officer, and the Ethics & Speak-Up Helpline section. "Speak up now" (also in the header and footer) opens the intake room and starts the call in the same click. There is no agent widget on this page. |
| `/demos/ethics/speak-up` | **The intake room**. Landing here directly shows her card with "Speak up now". A video call with the agent centred; once she knows what it is about she moves to a right rail and the case workspace opens beside her, one step at a time, filled as the caller speaks and editable by typing and clicking. Review, then the caller presses Submit and gets a case reference and a follow-up PIN. |
| `/demos/ethics/cases` | **Investigator console** (no agent): KPIs, charts, segments for ethics cases, redirected service complaints and HR grievances, filters, a dense case table. |
| `/demos/ethics/cases/case?ref=…` | **Case report** for the investigating officer (or the short record of a redirected complaint). Print / Save as PDF. |

Reports filed in the demo are kept in **that browser's** `localStorage` on top of the 40 seeded contacts, so you can
file a case and then open `/cases` to see it as a report. Another browser does not see it.

## The conversation graph

`data/intake.json` is the one source for what the agent asks and what the workspace shows, read by the brain and the
page: stages (open, triage, reporter, details, facts, review, done), tracks (ethics, danger, service, hr), eleven
categories each with its own question set and guidance, every field's step type, options, skip rules and whether it
is required, and the priority and routing rules. `CONTRACT.md` is the page ↔ brain agreement.

## The agent

The character lives in **`persona.json`** and nowhere else (avatar character, display name, the voice per language,
the Hindi verb forms, the role label per page). **To change the character**, edit `avatar_character`,
`display_name`, `voices` and `hindi_forms` there and put the still photo at
`frontend/src/characters/<avatar_character>.webp` (256 px). For example, Rohan: `rohan`, `Rohan`,
`omnivoice/rohan` for both languages, `masculine`. **To add a language**, add it to `languages` and `voices`
(the voice must speak it: `GET /api/v1/catalog.get`) and give the brain its written lines in `backend/lines.py`.

English and Hindi today; the visitor picks on the toggle before or during the call, and the brain sets both legs.

## Run it

```sh
cd demos/ethics/frontend
pnpm install --ignore-workspace
pnpm dev --port <port>     # http://localhost:<port>/demos/ethics/
```

Without `VITE_AGENT_ID` / `VITE_PUBLISHABLE_KEY` (see `.env.example`) the start button says voice is off. `?debug=1` opens a console that fires any Stage move by hand and can fake a call.

Brain: `demos/ethics/backend` (an `OpenAIBrain`), served by the demos host at `/ethics`. Tests:

```sh
cd demos && uv run pytest tests/test_ethics_e2e.py -q
cd demos/ethics/frontend && pnpm test
```
