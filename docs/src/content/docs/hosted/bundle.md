---
title: The knowledge bundle
description: "A hosted agent's version is built from a bundle: a gzip tar of a fixed set of JSON and markdown files. Every file, its schema, what a codebase study must write, the limits, how to pack it and its SHA-256, and what the server checks."
---

A **bundle** is the set of files a hosted agent's version is built from: what
the assistant knows, the map of the website, the parts of the page it may show
and the actions it may take. It is plain data, JSON and markdown in a fixed
tree, packed as one gzip tar. Nothing in it runs.

Your coding agent writes one in a [codebase study](/hosted/from-your-code/)
and uploads it. A [knowledge edit](/hosted/knowledge/#knowledge-edits) changes
the same files through operations, and `get_draft_bundle` hands its draft back
as a bundle you can read.

**Why this page exists:** the bundle is the whole contract between your coding
agent and Voqalize. The server checks every upload against it, so a bundle
written to this page passes. The tools only link here; they do not restate it.

## The file tree

```text
manifest.json             who the bundle is for, and its status
discovery.json            how the website was found (a small fixed stub in a codebase study)
brief.json                what the website is for, its visitors and their next steps
adapter.json              the page map, page types, regions, goals and website tools
questions.json            the questions visitors ask, each routed to its answer
stage.json                the words the assistant says as it opens a page or points
report.md                 notes for the person who reviews the version
knowledge/L1.md           what the assistant always knows, in every call
knowledge/l2/topics.json  the menu of deeper topics
knowledge/l2/<topic>.md   one deeper topic, read whole when a question needs it
knowledge/questions.md    a stub; the questions live in questions.json
knowledge/coverage.md     written by Voqalize on upload from questions.json; leave it out
facts.jsonl               one fact per line, with its page and quote (a website study's; optional here)
settings.json             the assistant's look (leave it out; settings are set apart)
checks/*.json             check reports (leave them out; Voqalize writes its own)
```

Paths are relative to the bundle's folder. Each path segment uses only
letters, digits, `_`, `.` and `-`, and starts with a letter, a digit or `_`.

## Each file

The schema of each JSON file is published at
`https://docs.voqalize.com/schemas/site/<name>.schema.json`. A stock JSON
Schema validator reads them a little more loosely than the server does, so a
file that passes one can still draw a `schema` problem from the server; the
message names the field.

| File | Schema | Codebase study |
|---|---|---|
| `manifest.json` | [manifest](/schemas/site/manifest.schema.json) | Required. Written from the start answer (below). |
| `discovery.json` | [discovery](/schemas/site/discovery.schema.json) | Required. The fixed stub below. |
| `brief.json` | [brief](/schemas/site/brief.schema.json) | Required. |
| `adapter.json` | [adapter](/schemas/site/adapter.schema.json) | Required. |
| `questions.json` | [questions](/schemas/site/questions.schema.json) | Required: 20 to 120 questions. |
| `knowledge/L1.md` | Markdown, sections below | Required. |
| `knowledge/l2/topics.json` | [l2-topics](/schemas/site/l2-topics.schema.json) | Required; `[]` when there are no topics. |
| `knowledge/l2/<topic>.md` | Markdown | One per entry of `topics.json`, and no others. |
| `report.md` | Markdown | Required. |
| `knowledge/questions.md` | Markdown | Required; a one-line stub. |
| `knowledge/coverage.md` | Markdown | Leave it out; Voqalize writes it from `questions.json`. |
| `stage.json` | Stage Spec, below | Recommended; without it, a warning. |
| `facts.jsonl` | [fact](/schemas/site/fact.schema.json), one per line | Optional; leave it out. |
| `settings.json` | [settings](/schemas/site/settings.schema.json) | Leave it out. |
| `checks/*.json` | [check-report](/schemas/site/check-report.schema.json), [adapter-test](/schemas/site/adapter-test.schema.json) | Leave them out. |

A bundle may not hold scripts: a `scripts/` folder, or a step that runs code,
is refused with `script_removed`.

### manifest.json

Who the bundle is for. Copy `site_id`, `run_id`, `origins`, `name` and
`languages` from the `bundle` object of `start_code_study`'s answer; set
`platform` (`nextjs`, `react_spa`, `static`, `wordpress`, `shopify`,
`woocommerce`, `magento`, `custom` or `unknown`) and `compiled_at` (an RFC 3339
time). Keep the rest as shown.

```json
{
  "schema_version": "2",
  "site": {
    "site_id": "<bundle.site_id>",
    "origins": ["https://www.sahyadridental.example"],
    "name": "Sahyadri Dental Care",
    "languages": ["en-US"]
  },
  "run_id": "<bundle.run_id>",
  "status": "ready_for_review",
  "platform": "nextjs",
  "compiled_at": "2026-12-28T10:00:00Z",
  "coverage": {"questions": 0, "l1_or_live_pct": 0.0, "one_lookup_pct": 0.0, "unanswered": []},
  "conflicts": [],
  "checks": {
    "validate": {"status": "pass", "passed": 0, "failed": 0, "notes": "codebase study"},
    "lint": {"status": "pass", "passed": 0, "failed": 0, "notes": "codebase study"},
    "facts": {"status": "skipped", "passed": 0, "failed": 0, "notes": "not run: codebase study"},
    "adapter": {"status": "skipped", "passed": 0, "failed": 0, "notes": "not run: codebase study"},
    "coverage": {"status": "skipped", "passed": 0, "failed": 0, "notes": "computed by Voqalize"}
  },
  "network": {"blocked_hosts": []},
  "cost": {"list_cost_cents": null}
}
```

- **`site.site_id` must be this agent's.** Another value is the problem
  `validate`. Voqalize writes this study's `run_id` over yours, so copy it for
  tidiness; a stale one is not refused.
- **Voqalize writes over** `status`, `coverage`, `checks`, `cost` and
  `site.languages` on upload: the status and coverage are recomputed from your
  files, and the languages are the agent's own at that moment. What you write
  there only has to fit the schema.
- **`status` `blocked` is refused.** A codebase study reads code, never the
  live website, so nothing can block it.

### discovery.json

How a website study found the website. A codebase study writes this stub, with
the same `platform` as the manifest:

```json
{"schema_version": "2", "platform": "nextjs", "blocked": false, "protocols": []}
```

### knowledge/questions.md

Must exist. A one-line stub is enough, for example `# Visitor questions` and
`See questions.json.`: the questions live in `questions.json`.
`knowledge/coverage.md` is not yours to write: Voqalize writes it from
`questions.json` on upload.

### adapter.json

The page map, the kinds of page, the parts of each page the assistant may show,
the calls to action and the website tools. A complete small example, for a
dental clinic's Next.js site in one language:

```json
{
  "schema_version": "2",
  "site": {"origins": ["https://www.sahyadridental.example"], "platform": "nextjs"},
  "navigation": {"router": "next", "settle_ms": 800},
  "page_types": [
    {
      "id": "home", "label": "Home", "kind": "home",
      "match": {"url_patterns": ["^/$"]},
      "components": [
        {"id": "hours", "hint": "section", "label": "Clinic hours",
         "root": {"any_of": [{"id": "hours"}]}}
      ]
    },
    {
      "id": "treatment", "label": "Treatment", "kind": "article",
      "match": {"url_patterns": ["^/treatments/[^/]+/?$"]},
      "components": [
        {"id": "cost-factors", "hint": "section", "label": "Cost factors",
         "root": {"any_of": [{"test_id": "cost-factors"}]}},
        {"id": "faq", "hint": "accordion", "label": "Questions",
         "root": {"any_of": [{"data_attr": {"name": "data-stage-thing", "value": "treatment-faq"}}]}}
      ]
    },
    {
      "id": "dentists", "label": "Our dentists", "kind": "other",
      "match": {"url_patterns": ["^/our-dentists/?$"]}
    },
    {
      "id": "contact", "label": "Contact", "kind": "contact",
      "match": {"url_patterns": ["^/contact/?$"]},
      "components": [
        {
          "id": "appointment", "hint": "form", "label": "Appointment request",
          "root": {"any_of": [{"id": "appointment-form"}]},
          "parts": {
            "name": {"any_of": [{"id": "appointment-name"}]},
            "phone": {"any_of": [{"id": "appointment-phone"}]},
            "message": {"any_of": [{"id": "appointment-message"}]},
            "send": {"any_of": [{"role": "button", "name": "Request an appointment"}]}
          },
          "typing_parts": ["name", "phone", "message"],
          "fields": {
            "name": {"label": "Your name", "type": "text", "purpose": "name", "required": true, "max_length": 80},
            "phone": {"label": "Phone", "type": "tel", "purpose": "phone", "required": true, "max_length": 20},
            "message": {"label": "What do you need?", "type": "textarea", "purpose": "message", "required": false, "max_length": 1000}
          },
          "point_only_parts": [{"part": "send", "label": "Request an appointment"}]
        }
      ]
    }
  ],
  "pages": [
    {"id": "home", "label": "Home", "path": "/"},
    {"id": "dentists", "label": "Our dentists", "path": "/our-dentists/"},
    {"id": "emergency", "label": "Emergency dental care", "path": "/emergency-dental-care/"},
    {"id": "contact", "label": "Contact and directions", "path": "/contact/"}
  ],
  "goals": [
    {
      "id": "request-appointment", "label": "Request an appointment", "kind": "book",
      "page": "contact",
      "locator": {"any_of": [{"role": "button", "name": "Request an appointment"}]},
      "next_step": "The visitor presses Request an appointment; the clinic calls back to fix a time."
    }
  ],
  "tools": [
    {
      "id": "fill_appointment",
      "title": "Fill in a form: Appointment request",
      "description": "Types the visitor's details into the form's declared fields and reads them back for the visitor to confirm.",
      "template": "fill_form",
      "available_on": ["contact"],
      "args": [
        {"name": "details", "kind": "map", "keys": ["name", "phone", "message"], "max_length": 1000, "required": true}
      ],
      "steps": [
        {"type": "type_text", "target": {"component": "appointment", "part": "name"}, "arg": "details"},
        {"type": "type_text", "target": {"component": "appointment", "part": "phone"}, "arg": "details"},
        {"type": "type_text", "target": {"component": "appointment", "part": "message"}, "arg": "details"}
      ],
      "read_back": [{"what": "item"}],
      "ends": "same_page"
    }
  ]
}
```

- **`site.origins`** are the start answer's `bundle.origins`. `site.platform`
  names the framework.
- **`navigation`**: `router` is `next` for Next.js, `react_router` for React
  Router, `history_push` for any other client router, `full_load` for
  server-rendered and static sites. `settle_ms` is 0 to 5,000; about 500 to
  1,500 suits most sites.
- **`page_types[]`**: one per kind of page. `id` is lowercase letters, digits,
  `_` and `-`. `kind` is `home`, `listing`, `item`, `article`, `contact`,
  `policy` or `other`. `match.url_patterns` are JavaScript regular expressions
  on the path, each anchored with `^`, each at most 200 characters.
- **`pages[]`**: each page a visitor would be sent to, with `label` in the
  site's own words and `path` starting with `/`. **The home page `/` is
  required.** `listings[]` takes the same shape, for collections a visitor
  browses.
- **`components[]`** are the regions: `id`, `hint` (`section`, `accordion`,
  `tabs`, `form`, `item_detail`, `listing_grid`, ...), `label` (at most 80
  characters, a short name the assistant can say) and `root`, a locator.
  `parts` name elements inside the root.
- **`goals[]`** are the calls to action: `id`, `label` exactly as the site
  shows it, `kind` (`book`, `buy`, `demo`, `quote`, `contact`, `signup`,
  `other`), `page`, `locator` and `next_step` (at most 200 characters). The
  assistant points at a goal; the visitor presses it.
- **`tools[]`** are the website tools: `id`, `title` (at most 60 characters),
  `description` (at most 200), `template`, `available_on` (page type ids),
  `args` (at most 4), `steps` (1 to 20), `read_back` and `ends` (`same_page`,
  `returns` or `navigates`). Templates and step types are listed in the
  schema's `Tool` and step definitions.

#### Locators

A locator is `{"any_of": [ ... ]}` with one to four strategies, tried in
order, and an optional `within` that narrows it to another locator. The
strategies a codebase study may use, in the order to prefer them:

| Strategy | Example | When |
|---|---|---|
| `test_id` | `{"test_id": "pricing-table"}` | The code already has a `data-testid` (or `data-test`, `data-qa`). |
| `id` | `{"id": "pricing"}` | A hand-written, unique HTML `id` in the code. |
| `aria_label`, `role` and `name` | `{"role": "button", "name": "Book a visit"}` | Only on a site with one language; the whole label, `match` `exact` or `casefold`, never `prefix`. |
| `data_attr` | `{"data_attr": {"name": "data-stage-thing", "value": "treatment-faq"}}` | A mark your coding agent adds to the markup when none of the above fits. |

Class selectors, `nth`, XPath, generated ids (React's `:r1:`, `radix-…`,
`headlessui-…`, `mui-12`, all digits, a UUID, a hash) and utility-class
selectors are refused by the locator lint on any locator. Other strategies
(`label_text`, `form_name`, `css_stable`) are allowed on a region or a goal,
but a website tool that uses one is left out of a codebase study's version.

### brief.json

What the website is for, who comes to it and where each visitor goes next.

```json
{
  "schema_version": "2",
  "purpose": "A neighbourhood dental clinic's site: it explains the treatments the clinic offers and gets people to book a visit, or to come in the same day when they are in pain.",
  "visitors": [
    {"id": "new-patient", "label": "Someone looking for a dentist for a check-up or a treatment"},
    {"id": "in-pain", "label": "Someone with tooth pain, swelling or a broken tooth today"}
  ],
  "intents": [
    {
      "id": "book-visit", "visitor": "new-patient",
      "want": "Find out whether the clinic does the treatment they need and book a first visit",
      "next_step": {"goal": "request-appointment", "page": "contact", "how": "Fill in the appointment request; the clinic calls back to fix a time"}
    },
    {
      "id": "same-day", "visitor": "in-pain", "want": "Be seen today",
      "next_step": {"page": "emergency", "how": "Call the clinic during clinic hours for a same-day emergency appointment"}
    }
  ],
  "persona": {
    "role": "The clinic's front-desk assistant, who knows every treatment and how booking works",
    "tone": "Calm, reassuring and plain-spoken; short sentences, no dental jargon without explaining it"
  },
  "languages": ["en"],
  "price_locations": [
    {"id": "treatment-costs", "label": "What a treatment's cost depends on", "page_type": "treatment", "region": "cost-factors", "scale": "few"}
  ]
}
```

- Each intent's `next_step` names a `page` or `listing` of `adapter.json`, a
  `goal`, or both, and `how` in the visitor's words. A name that is not in
  `adapter.json` is a `schema` problem.
- `languages` are language codes (`en`, `es`, `pt-BR`), never names.
- `price_locations` lists every page or region where the site shows prices,
  with `scale` `few` (a handful of plans or fees) or `catalogue` (a price per
  product). Write `[]` when the site shows none.

### knowledge/L1.md

What the assistant always knows. Three header lines, then seven sections, in
this order and spelled so:

```markdown
# Sahyadri Dental Care — what the assistant knows
Compiled 2026-12-28 from the site's code (pages, FAQ data, contact page).
Every fact here is the business's own. NOT here, on purpose: appointment slots — these come from a person.

## Identity
- Sahyadri Dental Care: a dental clinic in Kothrud, Pune, for adults and children.

## Offerings
- Orthodontics: metal braces, ceramic braces and clear aligners. Details: l2 orthodontics.

## Facts by topic
- Appointments: booked by phone or the appointment request on the contact page; the clinic calls back to fix a time.

## Numbers with their source
- 10:00 to 13:30 and 17:00 to 21:00, Monday to Saturday — contact page.

## How to read this
- "RCT" means root canal treatment.

## Common questions and objections
- Do you bill insurers?: no; the clinic gives an itemised invoice to claim.

## Reaching a person
- Phone: as published on the contact page.
```

- `Details: l2 <topic>.` ends a line whose topic has an L2 file.
- `## Reaching a person` holds contact lines only, or
  `- The site publishes no contact details.`
- When two pages disagree, write `the site gives two different figures; ask a
  person` and name both places in `report.md`.

### knowledge/l2/

`topics.json` is the menu, at most 30 topics, each with an `id` (the file name
without `.md`) and a `description` that says when to read it:

```json
[{"id": "orthodontics", "description": "when they ask about braces or aligners: kinds, how long, how to start"}]
```

`knowledge/l2/orthodontics.md` is then the whole topic, organised by what a
visitor asks:

```markdown
Answers: which braces do you offer, how long do aligners take, how do I start.

# Orthodontics

## Which kinds
Metal braces, ceramic braces and clear aligners.

## What is not here
Appointment slots: a person at the clinic.
```

### What knowledge may say

These hold for `L1.md`, every L2 topic and every fact:

- **The business's facts only, in its own words.** Nothing about how the
  assistant should behave: text that addresses the assistant is refused with
  `instructions_in_knowledge`.
- **No catalogue prices, stock, availability or reviews.** The assistant reads
  those live from the page. A site with a few offers (plans, tiers, fees) may
  state those prices as its code writes them. A price where none may be is
  `price_in_knowledge`.
- **No individual people's details** and no medical advice. Units in full
  words: kilowatt, not kW.
- **The visitor's own acts stay theirs.** Knowledge says how the visitor
  books, buys or applies, never that the assistant does.
- **No conflict markers** without a matching `facts.jsonl`; a codebase study
  names disagreements in `report.md` instead.

### questions.json

The questions visitors ask, in their words, each routed to where it is
answered. The example shows three to show the shapes; a real
`questions.json` needs **at least 20**, or it is a `validate` problem:

```json
{"schema_version": "1", "questions": [
  {"id": "q001", "text": "What are your timings?", "topic": "contact", "on_page_type": null,
   "answered_by": ["L1"], "evidence": "10:00 to 13:30 and 17:00 to 21:00"},
  {"id": "q002", "text": "How long do aligners take?", "topic": "orthodontics",
   "answered_by": ["l2/orthodontics"], "evidence": "Which kinds"},
  {"id": "q003", "text": "How much is a root canal?", "topic": "price",
   "on_page_type": "treatment", "answered_by": ["live:page"], "needs_live": true}
]}
```

- 20 to 120 questions; aim for 25 to 40, across every page, region and intent
  of the brief, the awkward ones included.
- `answered_by` is `["L1"]`, `["l2/<topic>"]`, `["live:page"]` (read on the
  page during a call) or `[]` (not answered: leave it so rather than invent).
  A target that does not exist is `question_target`.
- `evidence` is a short piece copied from the answering file.
- `follow_up_in: "l2/<topic>"` with `["L1"]` marks a question L1 answers as
  asked and L2 follows up; it counts as answered in L1.
- **Coverage**: at least 80 % answered in L1 or live, and 98 % in at most one
  lookup. Below either, the version is stored as `partial`: it still
  publishes, and it is never a refusal.

### stage.json

The words the assistant says as it makes a move. `site.page` opens a page of
the page map (class `navigate`), `site.show` points at a region (class
`look`):

```json
{
  "stage": 1,
  "id": "site",
  "languages": ["en"],
  "moves": [
    {
      "id": "site.page", "class": "navigate",
      "claims": ["taking you to", "i'll take you to", "opening"],
      "objects": ["Home", "Our dentists", "Contact and directions"],
      "say": "{page: Our dentists} as you take the visitor to a page of the site."
    },
    {
      "id": "site.show", "class": "look",
      "claims": ["here is", "let me show you"],
      "objects": ["Clinic hours", "Cost factors", "Appointment request"],
      "say": "{show: Clinic hours} as you point at a part of the page."
    },
    {
      "id": "site.fill_appointment", "class": "confirmed",
      "claims": ["i'll fill in", "filling in", "let me fill in"],
      "say": "as you type the visitor's details into the appointment request; the visitor presses Send."
    }
  ]
}
```

- `id` is `site` and `stage` is `1`. Each move keeps its `class`.
- `site.page`'s `objects` are labels of `pages[]`; `site.show`'s are region
  labels.
- `languages` lists every site language as a primary code (`en`, `es`), and
  each move's `claims` holds phrases in all of them.
- **Each website tool that ships gets a `site.<tool id>` move** with its
  `claims`, in the class the tool implies (`confirmed` for a `fill_form` tool).
  A tool with no move draws a `stage_check` warning.
- A `site.<tool id>` move is allowed only for a website tool that ships. A move
  for a tool that is left out is the problem `stage_tool_missing`.

### report.md

Notes for the person who reviews the version, in markdown. A codebase study
writes these sections:

- `## Tools`: each website tool, and for each click, the file and line of the
  handler you read and whether it looks or navigates; each tool you left out
  and why.
- `## Not offered`: controls kept out (payments, donate, sign-in, third-party
  forms) and why.
- `## Read live`: content the code loads at run time, and from where.
- `## Disagreements`: where two pages say different things.
- `## Marks`: the files you changed.

## Limits

| What | Limit | Past it |
|---|---|---|
| `knowledge/L1.md` | 5,500 tokens, counted as characters ÷ 4; aim for 5,000 | `l1_too_large`; over the aim, the warning `l1_over_target` |
| One L2 topic | 1,300 tokens, the whole file | `l2_too_large` |
| L2 topics | 30 | `schema` |
| Questions | 20 to 120 | `schema` |
| Goals | 12; a goal's `next_step` 200 characters | `schema` |
| Brief | `purpose` 600 characters; 8 visitors, 12 intents, 8 languages, 12 price locations | `schema` |
| Components on one page type | 24; 12 parts and 16 states each; a `label` 80 characters | `schema` |
| Website tools | 48 on the site; 20 on one page type, the assistant's own included | `schema`, lint |
| A tool | 20 steps, 4 arguments, `title` 60 and `description` 200 characters | `schema`, lint |
| Strategies in one locator's `any_of` | 4 | `schema` |
| A regular expression | 200 characters | `regex_unsafe` |
| Site name | 120 characters | `schema` |
| The bundle | 50 MiB unpacked and 2,000 files | `bundle_too_large` |
| Screenshots | 40, at most 500 KiB each | `screenshots` |
| The compiled version | 5 MiB | `pack` |

## Pack it

The upload is one gzip-compressed tar of the bundle's files:

- **Paths relative to the bundle's folder**: `manifest.json`,
  `knowledge/L1.md`. Not `bundle/manifest.json`, not an absolute path, no
  `..`.
- **Regular files only**: no links, devices or special files. Folder entries
  are optional, but the folder `.` itself is refused, so do not pack with
  `tar -C bundle .`; list the files instead.
- **No path twice**, and no path that is both a file and a folder.
- **At most 50 MiB and 2,000 files.**

With GNU tar, from inside the bundle's folder (adapt it to your tools):

```sh
cd bundle
find . -type f ! -name 'bundle.tar.gz' | sed 's|^\./||' | LC_ALL=C sort > ../files.txt
tar --owner=0 --group=0 --numeric-owner --mtime='@0' -czf ../bundle.tar.gz -T ../files.txt
cd ..
sha256sum bundle.tar.gz
```

The hex digest `sha256sum` prints is `bundle_sha256`: the SHA-256 of the
`.tar.gz` file's bytes, 64 lowercase hex characters. On macOS,
`shasum -a 256 bundle.tar.gz` prints the same. The fixed owner and time are
not required; they make the same files pack to the same bytes.

## Upload it

The start answer's `upload` is `{attempt, method, url, headers, max_bytes,
expires_at}`. Send the file's bytes with `method` (`PUT`) to `url`, with every
header in `headers` exactly as given. The URL is a secret until `expires_at`:
never print, log or commit it.

```sh
jq -r '.upload.headers | to_entries[] | "\(.key): \(.value)"' start.json > upload-headers.txt
curl --fail --silent --show-error -X PUT -H @upload-headers.txt \
  --upload-file bundle.tar.gz "$(jq -r .upload.url start.json)"
```

Each URL takes **one** upload; a second `PUT` to it fails. A check that finds
problems in an upload hands out the next URL.

## What the server checks

`check_code_study(organization, run_id, bundle_sha256)` reads the uploaded
file and checks it exactly as `submit_code_study` will, and stores nothing. In
order:

1. **The upload**: it exists, it is at most `max_bytes`, and its bytes hash to
   `bundle_sha256`.
2. **The tar**: the packing rules above.
3. **The manifest**: it reads, it names this agent's `site_id`, and its status
   is not `blocked`.
4. **The website tools**: each tool that may not ship without a test run is
   taken out of `adapter.json` before the next checks, and named for the
   reviewer ([What ships](/hosted/from-your-code/#what-ships)).
5. **Every file**: the required files, each schema, the limits, the knowledge
   rules, the questions' targets, the locator lint, `stage.json` against the
   tools that ship, and the version compiles.

The answer is `{ok, problems, upload}`, and each problem is
`{code, path, message}`.

- **`ok` true**: `upload` is `null`, and `submit_code_study` with the same
  `bundle_sha256` takes the current upload.
- **`ok` false with `upload_missing`**: nothing reached this attempt's URL. The
  same attempt's `upload` comes back: upload to it and check again.
- **`ok` false with any other problem**: `upload` is a fresh target for the
  next attempt. Fix the files, pack again, upload to the new URL and check
  again.

`code` says which stage found the problem. For `validate` and `lint`, the
message starts with the rule that failed (`schema:`, `file_missing:`,
`question_target:`, `css_class:` ...), and `path` names the file, with the
field inside it after a `:` where there is one (`adapter.json:$.tools[1]`).

| `code` | `path` | Means |
|---|---|---|
| `upload_missing` | `bundle.tar.gz` | Nothing was uploaded to this attempt's URL. |
| `upload_mismatch` | `bundle.tar.gz` | The uploaded bytes do not hash to `bundle_sha256`. Upload the file again, and name its own hash. |
| `bundle_too_large` | `bundle.tar.gz` | Over 50 MiB or 2,000 files. |
| `bundle_invalid` | `bundle.tar.gz` or `manifest.json` | The tar does not read or breaks a packing rule, or `manifest.json` is missing or does not read. |
| `blocked` | `manifest.json` | The manifest's `status` is `blocked`. |
| `validate` | The file, such as `brief.json` or `knowledge/L1.md` | A file is missing, does not parse or fit its schema, is over a limit, or breaks a knowledge rule ([What knowledge may say](#what-knowledge-may-say)); a question routed to nothing; a script in the bundle; the manifest names another agent. The message names the rule: `file_missing`, `json_invalid`, `schema`, `l1_too_large`, `l2_too_large`, `l2_topic_files`, `instructions_in_knowledge`, `price_in_knowledge`, `conflict_marker`, `question_target`, `script_removed`. |
| `lint` | `adapter.json:$.…` | A locator or pattern the lint refuses; the message names the rule, such as `css_class` or `regex_unsafe`. |
| `stage_tool_missing` | `stage.json:$.…` | A `site.<tool id>` move for a tool that does not ship, or a move that is neither a site move nor one the site performs. |
| `stage_invalid`, `stage_class_mismatch`, `stage_args_mismatch`, `stage_text_arg`, `stage_check` | `stage.json:$.…` | `stage.json` does not load, or a move's class or arguments differ from its tool's; `stage_check` is usually a warning. |
| `pack` | `pack.json` | The version does not compile. |

## The same files in a knowledge edit

A [knowledge edit](/hosted/knowledge/#knowledge-edits) changes a stored version
through operations rather than an upload. `get_draft_bundle(organization,
agent_id)` returns a link to the draft as a `.tar.gz` of this tree, so your
coding agent can read every file in the shapes above before it writes an
operation.

## Read next

- [A hosted agent from your codebase](/hosted/from-your-code/): reading the code into these files, step by step.
- [Edit the knowledge](/hosted/knowledge/): changing a stored version.
- [Limits](/hosted/limits/): every other bound on hosted agents.
