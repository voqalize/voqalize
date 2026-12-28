---
title: Edit a hosted agent's knowledge
description: Correct what a hosted agent knows with a note at once, or with a checked draft that becomes a new version for review.
---

When the assistant has something wrong, or should know or do something a study missed, change it yourself: a **note** corrects it at once, and a **knowledge edit**, a checked draft, becomes a new version for [review](/hosted/review/).

The agent's look, avatar and languages are [settings](/hosted/settings/),
not knowledge.

## What a version holds

A version's knowledge is read part by part with `read_knowledge`:

| Part | Holds | Who may read |
|---|---|---|
| `l1` | What the assistant always knows: it is in every call. | Any member |
| `l2` | The menu of deeper topics, each with when to read it. | Any member |
| `l2:<topic>` | One topic in full. | Any member |
| `report` | The study's report. | Any member |
| `facts` | Each fact, with the page it came from and the quote on that page. | Owner or admin |
| `page_map` | The kinds of page on the website and how to reach them. | Owner or admin |
| `questions` | The questions the study tested the knowledge against. | Owner or admin |
| `stage` | The agent's Stage moves: what the assistant can show on screen. | Owner or admin |

Beside the knowledge, a version holds its website tools: the actions the
assistant may run on your pages, each with its proof.

## Notes

A **note** is one line of plain text from the business, added in the console or over MCP by
an owner or admin, optionally aimed at one fact or one part of what the
assistant always knows. It is not a new version. It is merged into what the
assistant always knows, marked as the business's own words with its date, in
the published and the preview version at once, and it is live on the next
call. Every later version carries it too.

- **An agent keeps at most 50 notes of at most 300 characters each.**
- **A note may not state a price, stock or reviews.** Those are read live from
  the page during a call, never kept.
- **The next study checks it.** Where a page now says otherwise, that study
  shows the two as a conflict for review.
- **Over MCP,** `list_knowledge_notes`, `add_knowledge_note` and `remove_knowledge_note` do the same ([MCP tools](/hosted/mcp/#knowledge-notes)).

## Knowledge edits

A knowledge edit changes a stored version through a draft: open it, apply
operations, read the checks, submit. The submit
makes a new version that waits for
[review](/hosted/review/#review-in-full). Edits run over
[MCP](/hosted/mcp/), by an owner or admin; nothing a draft
holds reaches visitors.

### Read before you edit

`read_knowledge(organization, agent_id, part)` returns one
[part](#what-a-version-holds) a page at a time: 12,000 characters by
default, `limit` from 1,000 to 40,000, and `cursor` for the next page.
`version` defaults to the published version, else the newest.

### The draft lifecycle

- **`start_knowledge_edit(organization, agent_id, base_version=None)`** opens a draft
  from a stored version, the published one by default. A quick first read
  (`origin` `quick_study` or `starter`) cannot be edited: it is refused with
  `starter_base`; run a study first. An agent has one open draft; a second is
  refused with `draft_exists`, naming it. The answer has the `draft` (its
  `revision` starts at 0) and its first `check`.
- **`edit_knowledge(organization, agent_id, ops, expected_revision)`** applies a list
  of operations in order, all or none, and returns the draft and its checks.
  `expected_revision` is the `revision` you last saw; another edit since is
  refused with `draft_changed`. A draft that fails its checks is still saved:
  the errors are the answer.
- **`check_knowledge_edit(organization, agent_id)`** returns the draft and runs its
  checks again.
- **`submit_knowledge_edit(organization, agent_id)`** turns the
  draft into version `latest + 1` with `origin` `knowledge_edit`, makes it the
  agent's preview, and closes the draft. It is never published on its own.
- **`discard_knowledge_edit(organization, agent_id)`** throws the draft away. Stored
  versions are untouched.

A draft expires 7 days after it was started, and an expired draft is gone.

### Operations

Each operation is an object with an `op`. At most 50 per call; an edit that
would make the draft larger than a version may be is refused with
`draft_too_large`.

| `op` | Arguments | Changes |
|---|---|---|
| `replace_l1` | `{text}` | What the assistant always knows, whole. |
| `put_l2_topic` / `remove_l2_topic` | `{id, description, text}` / `{id}` | One deeper topic; `description` says when to read it. |
| `put_fact` / `remove_fact` | `{fact}` / `{id}` | One fact: `id` (`f0001`), `statement`, `url`, `quote` (verbatim text on that page), `used_in`. |
| `put_page` / `remove_page` | `{page}` / `{id}` | One page of the page map, in the shape `part="page_map"` shows. |
| `put_listing` / `remove_listing` | `{listing}` / `{id}` | One listing of the page map. |
| `put_tool` / `remove_tool` | `{tool}` / `{id}` | One website tool, in the shape of a `tools` entry in the draft's `adapter.json`. |
| `put_page_type` / `remove_page_type` | `{page_type}` / `{id}` | One page type, whole, in the shape of a `page_types` entry in the draft's `adapter.json`: `id`, `label` and `match.url_patterns` (JavaScript regexes on the path; anchor each with `^`, or the checks warn) are required; `kind`, `match.requires`, `components` and `reads` are among the optional keys. Put adds it or replaces the one with its `id`. Remove is refused while a website tool's `available_on` or a price location in the draft's `brief.json` names it, and for the last page type; its components go with it. |
| `put_component` / `remove_component` | `{page_type, component}` / `{page_type, id}` | One component of a page type. |
| `set_page_type_reads` | `{page_type, reads}` | What is read on a page type. |
| `set_navigation` | `{navigation}` | How a page move goes, whole: `{router, router_global, settle_ms}`, `router` one of `full_load`, `history_push`, `next`, `react_router`. |
| `replace_stage_spec` | `{spec}` | The agent's Stage Spec (`stage.json`), whole; `null` removes it. |
| `put_stage_move` / `remove_stage_move` | `{move}` / `{id}` | One Stage move, in the shape `part="stage"` shows. |

A Stage move edited here keeps the `class` and `args` the agent's website tools and page
map imply, and changes only its `claims`, `objects`, `verb`, `say`, `doc` and
`notes`. Removing a `site.*` move drops only those changes.

### The checks

Every edit returns `check`:

- **`check.errors`** refuse a submit; **`check.warnings`** do not. Each is
  `{code, path, message}`. Submit when `check.ok` is true.
- **`check.facts`** has a verdict for each new or changed fact:

  | Verdict | Means |
  |---|---|
  | `kept` | The quote is on its page. |
  | `refused` | The page forbids reading, could not be read, or does not carry the quote. |
  | `flagged` | Kept, and shown to the reviewer: the page answered 403 or 429, needs a browser, or the quote is in rendered, PDF or image text. |
  | `unchecked` | Over this call's 20 page reads; the submit checks it. |

- **`check.changed_tools`** and **`check.unproven_tools`** name the website tools
  that are new or changed, and those with no proof
  ([Changed website tools](#changed-website-tools)).
- **Knowledge states the business's facts only.** New or changed `l1` or topic
  text, or a fact's statement, is an error when it addresses the assistant (an
  instruction) or states a price, stock or reviews: those are read live from
  the page during a call, never kept. Text the base version already had is not
  judged again.

### Changed website tools

Voqalize runs no website tool before a knowledge edit's version is stored, so a
new or changed tool is judged on its definition, the same way a
[codebase study](/hosted/from-your-code/#what-ships) judges one:

- **A tool that only looks or navigates ships.** Every element it uses is
  found by a `test_id`, a hand-written `id`, a `data_attr`, or (on a
  one-language site) an aria-label or a role and name, and it passes the
  danger rules. It is listed in the version's `review_flags`: try it on a call.
- **Any other new or changed tool without a proof is left out** of the
  version the agent serves. The version's `review_flags` name it and say why.
  The submit is not refused because of it.
- **A changed navigation** (`set_navigation`) needs no proof.

A tool the base version already had, unchanged, keeps the proof it had.
`get_draft_bundle(organization, agent_id)` gives a link to the draft as a
`tar.gz`, for the current `revision` only, valid for ten minutes: read its
files in the shapes [The knowledge bundle](/hosted/bundle/) gives. Treat the
link as a secret.

### Submit refusals

| Code | Means |
|---|---|
| `draft_not_ready` | A check failed; the errors are in `details`. Every new or changed fact is read from its page at submit. |
| `site_run_active` | A study of the agent's website is running; submit when it ends. |
| `concurrent_update` | An edit landed during the submit; check the draft and submit again. |
