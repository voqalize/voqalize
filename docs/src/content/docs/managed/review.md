---
title: Managed agent versions and review
description: Each study or edit writes a new version and a review decides whether visitors get it; this page says which versions publish themselves and names every state a version can be in.
---

Each study or edit writes a new version, and a review decides whether visitors get it. Your website changes after the first version ([the first call](/managed/first-call/)); this is how the assistant keeps up. It also names every state a version can be in.

## Teach it again

When your website changes, your coding agent runs a
[self study](/managed/self-study/) again over [MCP](/managed/mcp/). Voqalize no
longer studies websites in its own cloud.

- **Start one with `start_self_study(organization, agent_id)`.** The study is
  `refresh` when the agent has a study version to start from, else `initial`.
  The new version waits for review, unless it is the agent's first
  ([Which versions publish themselves](#which-versions-publish-themselves)).
- **Re-check chosen website tools** with `focus_actions`: up to 10 website tools
  of the published version, each `tool:<id>`. One the published version lacks
  is refused with `tool_not_declared`, and before any version is published with
  `no_version_to_focus`.
- **Say what did not work** with `feedback`: up to 500 characters on what a
  visitor hit.
- **One study of an agent runs at a time**, whoever runs it. Another start is
  refused with `run_in_progress`.
- **For one wrong fact, you need no study.** A [note](/managed/knowledge/#notes)
  corrects it on the next call, and a
  [knowledge edit](/managed/knowledge/#knowledge-edits) changes a version
  through a draft.

## Which versions publish themselves

- **A quick first read** (`origin` `quick_study` or `starter`) is published at
  once.
- **The first [self study](/managed/self-study/)** publishes itself when it is
  `ready_for_review` or `partial`, while the agent has published nothing but
  its quick first read: it replaces the quick read as it is stored. Later self
  studies wait for review.
- **The first version of a [codebase study](/managed/from-your-code/)**
  publishes itself when it is `ready_for_review` or `partial`, so the agent
  answers in the app at once. Later codebase studies wait for review.
- **Conflict choices saved on the published version** publish a copy of it at
  once ([Review in full](#review-in-full)).
- **A knowledge edit always waits for review**, first or not.
- **A version that ran while the robots agreement was turned off** waits for
  review, first or not.
- **An `invalid` or `blocked` version** never publishes itself.

A first study that published itself records `approved_by`
`system:first_full_study`. Older agents may also hold a `managed_study`
version, from when Voqalize studied websites in its own cloud; the first of
those published itself the same way.

## Every state a version can be in

Each version has a `status`:

| `status` | Means |
|---|---|
| `ready_for_review` | Passed its checks; waiting for a person. |
| `partial` | Stored, but some checks failed; `partial_failures` lists them. Approving and publishing it needs every one named. |
| `approved` | A person approved it. Visitors do not get it until it is published. |
| `published` | What visitors are served now. |
| `superseded` | Was published, then replaced. Publishing it again is a [rollback](/managed/manage/#roll-back). |
| `rejected` | A person rejected it. A fix is a new version. |
| `invalid` | The study's output failed validation. It cannot be approved. |
| `blocked` | The website turned the reader away; see [bot protection](/managed/security/#if-your-website-blocks-automated-visitors). It cannot be approved. |

Each version also records its `origin`, what wrote it:

| `origin` | Written by |
|---|---|
| `quick_study` | The quick first read, a few minutes after the agent is created. Published at once. |
| `starter` | A simpler first read, made when the quick study ends without a version; also the first version of an agent created before the quick study existed. Published at once. |
| `managed_study` | A study Voqalize ran in its own cloud: the full study, a refresh or a re-check. That study is switched off, so no new ones are written. |
| `knowledge_edit` | A draft someone submitted ([Edit the knowledge](/managed/knowledge/)). |
| `self_study` | A study your own coding agent ran ([Self studies](/managed/self-study/)). |
| `codebase_study` | A study your coding agent ran on the app's own code ([A managed agent from your codebase](/managed/from-your-code/)). |
| `conflict_resolution` | Conflict choices saved on the published version: a copy of it with the choices in, published at once. `based_on_version` names the version it copied. |

## Published, preview and latest

A managed agent points at its versions by role, each a field of the `website`
object `get_agent` shows:

- **`published_version`** is what visitors are served.
- **`preview_version`** is what a [preview](/managed/preview/) and the
  console's preview show: the newest version that is waiting for review,
  approved or published. A new version becomes the preview as soon as it is
  stored, unless it is `invalid` or `blocked`. Rejecting the preview sends it
  back to the published version.
- **`latest_version`** is the newest stored, whatever its status. The next
  version is numbered `latest_version + 1`.

## Review in full

Review is open to an organization owner or admin, in the console or over
[MCP](/managed/mcp/).

`get_knowledge_version(organization, agent_id, version)` returns the version with its
review state, its checks, its conflicts and its `review_flags`: what the checks
kept but want a person to look at. Read the knowledge itself with
`read_knowledge` ([parts](/managed/knowledge/#what-a-version-holds)),
or try it on your live website with a [preview](/managed/preview/).

`review_knowledge_version(organization, agent_id, version, decision=None, resolutions=None, notes="", publish_anyway=None)`,
with `decision` `approve` or `reject`:

- **Only a version waiting for review can be approved**: `ready_for_review` or
  `partial`. Approving changes nothing visitors get.
- **Conflicts.** Where a study found two facts that disagree, approving needs a
  choice for each. `resolutions` is the version's complete list,
  `{conflict_id, chosen_fact_id}`, with `chosen_fact_id` one of the conflict's
  fact ids or `"neither"`. It replaces what is stored, and is saved even if the
  approval is then refused. `resolutions` with no `decision` saves the choices
  and nothing else.
- **Conflicts on the published version.** Send `resolutions` with no
  `decision`. Saving them publishes version `latest_version + 1` at once: a
  copy of the published version with your choices in, `origin`
  `conflict_resolution`, `based_on_version` the version you sent. The version
  live before it becomes `superseded`. While a study of the agent's website
  runs this is refused with `site_run_active`; with a `decision` it is refused
  with `decision_not_allowed`. Saving the choices already stored makes no new
  version. Choices on a published quick first read are refused with
  `starter_base`: it has no conflicts.
- **Partial versions.** A `partial` version also needs `publish_anyway`
  naming every `id` in its `partial_failures`.
- **A version that ran while the robots agreement was turned off** needs a
  person's approval of its own.
- **Notes.** `notes` is kept on the version as `review_notes`.
- **Reject** takes a version in review, or one approved and never published.

## Publish in full

`publish_knowledge_version(organization, agent_id, version, confirm=False, publish_anyway=None)`.

- **Without `confirm: true` nothing is published.** The answer is
  `published: false` and `changes`: what this version would change against the
  live one, in the facts the assistant states, its website tools and its pages.
  Show those to the person and call again with `confirm: true` once they say
  yes.
- **The version must be `approved`**, or `superseded` (a rollback). A
  quick read (`quick_study` or `starter`) is never published again.
- **A `partial` version** needs `publish_anyway` naming every
  `partial_failures` id again.
- **A website tool nobody has proven on its current definition** refuses the
  publish with `reproof_needed`; a self study proves it again (name it in
  `focus_actions`).

On success the version is `published`, the one before it is `superseded`, and
visitors get it on their next page load.
