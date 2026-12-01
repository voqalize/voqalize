# Sutrava Speak-Up — UI ↔ brain contract

Sutrava (Sutrava Apparel Ltd) is a fictional Indian menswear company that makes, sells in its own stores and
sells online. This demo is its **Ethics & Speak-Up Helpline**: one agent (character, name, voices and languages
in `persona.json`; today Priya, English and Hindi) answers the helpline, quietly closes customer-service and HR
matters, and for a genuine ethics or whistleblower concern takes a careful, case-specific intake step by step and
files a case report the investigating officer can work from. `/cases` is the company's ethics-office console.
Both sides build against this file; change it only in the same PR as the code.

## The company (fictional; nothing real)

Sutrava Apparel Ltd, listed menswear maker since 1994. Corporate office: Sutrava House, 42 Old Airport Road,
Bengaluru 560017. Shirts, suits, trousers, denim, knits, ethnic wear. Two factories, a central warehouse,
124 company stores, franchise stores, sutrava.in and the Sutrava app, vendors and contractors.

**Unit codes** (both sides and the seeds use exactly these; `data/company.json` has the full list):

| Code | What |
|---|---|
| `CORP-BLR` | Corporate office, Bengaluru (incl. e-commerce team, design, buying, finance) |
| `FAC-PNY` | Peenya shirting and suiting factory, Peenya Industrial Area, Bengaluru 560058 |
| `FAC-TUP` | Tiruppur denim and knits factory, Tiruppur, Tamil Nadu 641604 |
| `WH-BHW` | Central warehouse, Bhiwandi, Maharashtra 421302 |
| `ECOM` | sutrava.in and the Sutrava app (customer orders) |
| `ST-<CITY>-<NN>` | Company stores, e.g. `ST-BLR-07` Indiranagar, `ST-MUM-03`, `ST-DEL-11`, `ST-HYD-02`, `ST-CHE-05`, `ST-PUN-04`, `ST-KOL-02`, `ST-AMD-01` |
| `FR-<CITY>-<NN>` | Franchise stores, e.g. `FR-LKO-01`, `FR-IDR-02` |
| `VN-<NN>` | Vendors: fabric mills, trims, packaging |
| `JW-<CITY>-<NN>` | Job-work and CMT units, e.g. `JW-TUP-03` |
| `LP-<NN>` | Logistics partners |
| `SC-<NN>` | Security and housekeeping contractors |
| `MA-<NN>` | Manpower agencies (contract labour) |

## Data (`data/`, read by brain and page)

- `intake.json` — **the conversation graph** (stages, tracks, reporter types, anonymity, categories with their
  question sets, every field with its step type, options, `when`/`unless` skip rules and `required`, the
  priority and routing rules, teams). Authored; the `_about` key explains it.
- `company.json` — `{company, helpline, contact, units: [{code, kind (corporate|factory|warehouse|ecom|store|
  franchise|vendor|jobwork|logistics|contractor|agency), name, city, state, pin, region?, head_role?}]}`.
  `helpline`: hours ("24x7"), languages, email, postal address, Ethics Office (no phone number: the way in is Speak up now). `contact`: customer care,
  corporate, press, careers, Grievance Officer (DPDP), Company Secretary. All numbers fictional (use the
  1800-XXX-XXXX toll-free shape and `@sutrava.in` emails; `sutrava.in` is fictional here).
- `cases.json` — `{cases: CaseRecord[]}`: 40 seeded past contacts (about 26 service redirected, 4 HR grievances,
  10 genuine ethics cases across the categories, various priorities and statuses). Fictional people only.
- `rules_cases.json` — written by `backend/intake.py write_cases()` (the e2e keeps it current); the page's vitest
  runs the same cases through `frontend/src/intake/rules.ts`.

### Dates in seeds

Seeds never carry absolute dates. Any string in `cases.json` may contain `{{d-N}}` (the date N days before today,
shown `DD MMM YYYY`, e.g. `14 Nov 2026`) or `{{m-N}}` (the month N months back, `November 2026`); `received`
is `{days_ago, time: "HH:MM"}`. The loader (`frontend/src/data/cases.ts`) renders them against today (IST), so
the console always looks current. Newest seed: 1 day ago; oldest: about 75 days ago.

### `CaseRecord` (the shape the console, the report page, the intake's submit and the seeds share)

```ts
type Kind = "ethics" | "service" | "hr";
type Status = "new" | "triaged" | "investigating" | "closed";
type Priority = "critical" | "high" | "medium" | "low";
interface CaseRecord {
  ref: string;              // ethics SPK-24nnn, service CC-61nnn, HR HRG-13nnn
  kind: Kind;
  track?: "ethics" | "danger" | "service" | "hr";
  received: string;         // ISO datetime (the loader renders seeds' {days_ago,time} into this)
  status: Status;
  assigned_team: string;    // a team id from intake.json teams, or "customer_care" / "hr_ops"
  title: string;            // neutral, no names
  category?: string;        // intake.json category id (ethics only)
  issue_types?: string[];
  priority?: Priority;      // ethics; service/hr have none
  priority_reasons?: string[];
  unit_code?: string;       // where it happened
  location?: { city?: string; state?: string; pin?: string; note?: string };
  reporter: {
    relationship: string;   // reporter_types id
    anonymity: "named" | "confidential" | "anonymous";
    name?: string; email?: string; phone?: string;   // only when named/confidential, typed by the visitor
  };
  summary: string;          // executive summary (service/hr: what they need, 1-2 sentences)
  allegations?: { text: string; category: string; policy: string }[];
  timeline?: { when: string; what: string }[];
  people?: { kind: "subject" | "witness" | "affected"; role: string; name?: string; unit_code?: string; note?: string }[];
  evidence?: { name: string; size: number; type: string; note?: string }[];
  evidence_described?: string;   // evidence that exists but was not uploaded
  triage?: string[];        // why it is genuine: specificity, corroboration signals
  routing?: string[];       // team ids, in order
  routing_note?: string;
  next_steps?: string[];
  questions?: string[];     // for the investigation
  statements?: string[];    // verbatim
  answers?: Record<string, unknown>;  // raw intake field values by field id
  when?: { kind: "date" | "period" | "ongoing" | "unsure"; start?: string; end?: string; note?: string };
  service?: { need: string; order_ref?: string; store_code?: string };   // service only
  hr?: { topic: string; unit_code?: string };                            // hr only
  intake: { language: "en" | "hi"; duration_s: number; channel: "voice" | "web"; started: string };
  tags?: string[];
  activity?: { when: string; who: string; what: string }[];   // console history (seeds; a filed case gets "Received")
  pin_hash?: string;        // never the PIN itself
  filed_here?: boolean;     // filed in this browser
}
```

### `answers` (the raw field values, by field id; the rules read this, `rules_cases.json` inputs use it)

`category`: the id string (issue types live in the top-level `issue_types`); a choice: the option id string; a
multi: a list of option ids; text: a string; amount/number: an integer; `when`: `{kind, start?, end?, note?}`;
`where` / `store` / `hr_unit`: `{unit_code?, city?, pin?, note?}`; `people`: a list of person objects (and
`people_none: true` for "no one else"); `evidence`: a list of file names; `anonymity`: the mode id. The rules also
read `track` (passed beside the answers).

## Rules (implemented twice: `backend/intake.py` and `frontend/src/intake/rules.ts`; same answers)

- **Visible steps** of a track: `tracks[t].steps` with `@category` replaced by the chosen category's `questions`;
  a field is dropped when its `when` fails (each listed field's answer must include one of the listed values; a
  missing answer fails) or its `unless` holds (`category` and `track` are testable keys). `reported_outcome` is
  shown inline in the `reported_before` step.
- **Ready for review** when every visible `required` field has an answer. A choice answered "don't know" /
  "prefer not to say" counts. `people` is answered with one person or an explicit "no one else" (`people: []`
  with `people_none: true`). `when` with kind `unsure` counts.
- **Priority** = the highest of the category's `default_priority` and every matching `priority_rules` entry
  (critical > high > medium > low). A rule matches when every key holds: a field key → the answer (string or list)
  includes one of the values; `track`, `category`; `amount_at_least` → the largest of `brib_amount`,
  `fraud_amount`, `coi_value` ≥ n; `data_count_at_least` → `data_count` ≥ n. `priority_reasons` = the reasons of
  the matching rules at the resulting level, else `"<Category short> concerns are <priority> by default"`.
- **Routing** = the category's `routing`, then each matching `routing_rules[].add`, de-duplicated, in order.
  `routing_note` = the first team's `note`.
- **Allegations** = one per chosen issue type (or one for the category when none): text = the issue type label
  + " — " + the case title's subject; category; policy = the category's `policy`.
- **Reference and PIN** (page, at Submit/noted): ref = prefix + (the highest number among seeds and this browser's
  filed cases + 1). PIN = 6 random digits, shown once and stored only as `pin_hash` (SHA-256 hex).

## Routes (React Router, base `/demos/ethics/`)

| Route | Page | Agent |
|---|---|---|
| `/` | **Contact Us** (customer care, store locator teaser, corporate office, press, careers, grievance officer, and the **Ethics & Speak-Up Helpline** section) | none: no widget or dock; the section's **Speak up now** (and the header's and footer's Speak up) opens `/speak-up` and starts the call in the same click |
| `/speak-up` | **The intake room** | the call presented large (role `roles.speakup`), the workspace |
| `/cases` | **Investigator console** | none (no widget on `/cases*`) |
| `/cases/case?ref=<ref>` (logical `/cases/<ref>`; `/cases/<ref>` also opens and moves to the query form) | **Case report** | none |

The call lives only on `/speak-up/`: Speak up now goes there and starts it; leaving the route (a link, back) hangs up and unloads the voice layer and the avatar; a reload of any page never resumes a call (the room shows its start card, and the page hangs up on `pagehide`). The landing page never hosts a call; its helpline section is `#ethics` (the old `#speak-up` link lands there too). The brand header and footer are on every route; on
`/speak-up` the header is the thin brand bar and the room below it is quiet and focused.

### The intake room (`/speak-up`)

- **Before the workspace opens**: a video call, the agent large and centred, the language toggle (EN / हिंदी),
  mute, end, and one confidentiality line under her. Before the call (someone landing on `/speak-up` directly, or
  after a call ended): her still photo, the toggle and **Speak up now**. There is no written-report path: the one
  way in is the call. The voice layer and the avatar runtime load only once Speak up now is pressed.
- **`intake.begin`** (or the visitor picking a track by click) animates the call to a right rail (~30%) and opens
  the workspace (~70%) on the left: a compact progress rail of steps captured (each clickable to edit), the
  **current step only** (one at a time), and Back / Continue. Service and HR tracks are short and end on the
  "Noted" card.
- **Step types** (`fields[].step`): `text` (textarea; the agent fills, the visitor edits), `category` (cards by
  category, then issue-type chips), `choice` / `multi` (cards or chips), `amount` (₹ input, Indian grouping),
  `number`, `date` (date / period / ongoing / unsure; month precision allowed), `place` (search units from
  `company.json` by name, city or code, or a city + note), `people` (person cards: name optional, role, unit;
  subject / witness / affected; add, edit, remove; "no one else"), `evidence` (drag-drop and pick; files stay in
  the browser; thumbnails for images, icon + name/size/type otherwise; remove), `anonymity` (three cards; for
  named/confidential, typed name, email, phone fields — the agent never fills them), `review`, `noted`.
- **Review**: the agent's write-up (title, executive summary, timeline, statements, triage notes, next steps)
  above every captured field with an Edit link each, the computed priority and routing, and **Submit** (only the
  visitor presses it). Without a call, the page composes a plain summary from the fields so Submit still works.
- **Submitted**: the reference and the 6-digit PIN large (with copy), "note these down", what happens next
  (routing in general terms, follow-up by reference + PIN), and a link to see the record in `/cases`.
- **Phone width**: the call becomes a top strip (face circle, name, state, controls); the workspace below.
- A reload starts the room afresh (the intake is cleared on load; nothing resumes).
- Filed records go to `localStorage` (`ethics-cases-v1`, try/catch) through `fileCase`; the console shows them
  on top of the seed, per browser.

## Brain → page: Stage moves

`frontend/src/stage/scene.json` (generated to `backend/stage_gen.py` and `frontend/src/stage/scene.gen.ts`
with `uv run --project demos voqalize stage gen demos/ethics/frontend/src/stage/scene.json --py
demos/ethics/backend/stage_gen.py --ts demos/ethics/frontend/src/stage/scene.gen.ts`):
`site.go {page}`, `intake.show {target}` (cue `{show: evidence}`), `intake.begin {track}`, `intake.step {step}`,
`intake.category {category, issue_types?}`, `intake.choose {field, options}`, `intake.text {field, text, mode}`,
`intake.number {field, value, approx}`, `intake.when {kind, start?, end?, note?}`, `intake.where {unit_code?,
field, city?, pin?, note?}`, `intake.person {kind, role, name?, unit_code?, note?}`, `intake.anonymity {mode}`,
`intake.review {title, summary, timeline, statements?, triage, next_steps, questions}`, `intake.noted {summary,
order_ref?}`. Each performer opens the step it touches (the workspace opens first if needed, with the track the
brain set), scrolls it fully into view (X1), rings before it changes anything, calls the same store function a
click calls, refuses with the offered ids for an unknown field/option/unit, and returns one short line.
**No move presses Submit or fills the reporter's name, email or phone.**
A declined required choice takes the option `prefer_not_to_say` (the page shows a quiet "Prefer not to say" on
every required choice); `intake.choose {field: "people", options: ["none"]}` records "no one else";
`intake.text {field: "evidence_note"}` writes the evidence that exists but is not uploaded.

Markup: `data-stage-thing="step:<step id>"` on each step's panel, `rail:<step id>` on the progress rail items,
`option:<field>:<option id>`, `category:<id>`, `issue:<id>`, `person:<index>`, `evidence:drop`,
`evidence:file:<index>`, `anonymity:<mode>`, `review`, `submit`, `reference`, `pin`, `danger`, `noted`,
`nav:<page>` (header links, the Speak up button), `call` (the call presentation).

## Page → brain: Stage events (slice `intake`)

Sent with `by: "visitor"` for the visitor's own clicks and typing (`by: "agent"` inside a move): `screen.viewed
{path, page}` (silent), `intake.opened {track}` (silent), `intake.step_opened {step}` (silent),
`intake.changed {field, value, values?, label}` (value: an option id, text, number or ISO date; `values` for a
multi; `label` the human words), `person.changed {count, label}`, `evidence.changed {count, names, label}`
(file names, types and sizes only; contents never leave the page), `contact.changed {label}` (only "gave a
name and contact" / "cleared their contact": what was typed never leaves the page, X9), `case.submitted {ref,
pin, kind, label}` (the brain speaks the reference and PIN in a written line in the next quiet moment),
`case.noted {ref, kind, label}`.

Plain app event (as Fashio): `language_requested {language}` from the toggle; site command
`language_changed {language}` moves the toggle.

## The call

`init = {surface: "ethics-web", page: <route>, lang: "en"|"hi", intake?: {track, step, answers}}` (`intake` only
when a workspace is already open in this tab, after an earlier call in the same page view). The brain configures both legs from `persona.json` voices in
`on_session_start`, greets (never asks identity first) and runs the graph.

## Redial (SDK 0.15.0)

On a voice runtime that offers it, `on_session_start` turns redial on in the same configure as the voice; each
live brain is held by session id (`backend/rejoin.py`) while its socket is up and two minutes after. A redial on
the same process adopts the call as it was (track, category, answers, people, evidence names, anonymity, step,
language, the review, history, the Stage director) and does not greet again. Redial is for a dropped network only: the page
never rejoins across a page load (a reload hangs up and starts the room afresh).
