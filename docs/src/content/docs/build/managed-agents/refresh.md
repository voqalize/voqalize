---
title: Managed agent refreshes and review
description: Keeping a managed agent current after its first version. Refreshes, which versions publish themselves, every state a version can be in, the published, preview and latest versions, and review and publish in full.
---

Your managed agent is live on its first studied version
([Managed agents](/build/managed-agents/)). Your website will change after that. This
page is how the assistant keeps up: a refresh writes a new version, and a
review decides whether visitors get it. Along the way it names every state a
version can be in.

## Refresh

A **refresh** is a study run again for an agent that already has a studied
version. Voqalize runs it on its servers, as it ran the first, and stores a
new version.

- **Start one with Refresh** in the console, or with
  `start_study(organization, agent_id, kind="refresh")` over
  [MCP](/reference/mcp/#managed-agent-tools). It starts from the published
  version unless that is a quick first read, else from the newest stored
  version; when that too is a quick first read, it is refused with
  `no_version_to_refresh`. Your coding agent can also run a
  [self study](/build/managed-agents/self-study/) instead.
- **Re-check** on chosen website tools in the console is a shorter refresh that
  proves just those again, in about 10 minutes.
- **An agent may run 4 such studies a calendar month**, the full study,
  refreshes and re-checks included. The quick first read does not count. Past
  that a start is refused with `run_limit_reached`.
- **One study of an agent runs at a time**, whoever runs it. Another start is
  refused with `run_in_progress`.

A refresh is compared with the published version, and that comparison decides
what happens to it next.

## Which versions publish themselves

**The first full study publishes itself.** While every version the agent has
published is a quick read (`origin` `quick_study` or `starter`), or it has
published none, the first study Voqalize runs that stores a usable version goes
live as soon as it is stored, with no review: the full study, or a refresh
after a full study that failed. That holds for a `ready_for_review` version and
for a `partial` one, open conflicts included: until a person chooses, the
assistant states neither of two conflicting facts and tells a visitor to ask a
person. Choose afterwards by
[saving conflict choices on the published version](#review-in-full). Such a
version records `approved_by` `system:first_full_study`.

An `invalid` or `blocked` version never publishes itself. A version that ran
while the robots agreement was turned off
([robots.txt](/build/managed-agents/security/#robotstxt)), a knowledge edit and a
self study wait for review, first or not.

Once a studied version has been published, a refresh waits for review when it:

- adds, removes or changes a fact that what the assistant always knows (`l1`)
  states;
- adds or changes a website tool that changes the page or sends a form, or raises
  what any website tool may do;
- changes the agent's [Stage](/build/stage/) moves, the things the assistant can
  show on the visitor's screen;
- carries a conflict between facts, or did not pass every check;
- ran while the robots agreement was turned off
  ([robots.txt](/build/managed-agents/security/#robotstxt)).

A refresh that does none of these is approved and published on its own, and
visitors get it on their next page load. That includes a refresh that rewords
what the assistant always knows without changing the facts it states, changes
the deeper topics or the page map, or removes a website tool.

This is on for every managed agent, and neither the console nor MCP turns it off.
Edits and self studies are never published on their own.

## Every state a version can be in

Each version has a `status`:

| `status` | Means |
|---|---|
| `ready_for_review` | Passed its checks; waiting for a person. |
| `partial` | Stored, but some checks failed; `partial_failures` lists them. Approving and publishing it needs every one named. |
| `approved` | A person approved it. Visitors do not get it until it is published. |
| `published` | What visitors are served now. |
| `superseded` | Was published, then replaced. Publishing it again is a [rollback](/build/managed-agents/manage/#roll-back). |
| `rejected` | A person rejected it. A fix is a new version. |
| `invalid` | The study's output failed validation. It cannot be approved. |
| `blocked` | The website turned the reader away; see [bot protection](/build/managed-agents/security/#if-your-website-blocks-automated-visitors). It cannot be approved. |

Each version also records its `origin`, what wrote it:

| `origin` | Written by |
|---|---|
| `quick_study` | The quick first read, a few minutes after the agent is created. Published at once. |
| `starter` | A simpler first read, made when the quick study ends without a version; also the first version of an agent created before the quick study existed. Published at once. |
| `managed_study` | A study Voqalize ran: the first, a refresh or a re-check. |
| `knowledge_edit` | A draft someone submitted ([Edit the knowledge](/build/managed-agents/knowledge/)). |
| `self_study` | A study your own coding agent ran ([Self studies](/build/managed-agents/self-study/)). |
| `conflict_resolution` | Conflict choices saved on the published version: a copy of it with the choices in, published at once. `based_on_version` names the version it copied. |

## Published, preview and latest

A managed agent points at its versions by role, each a field of the `website`
object `get_agent` shows:

- **`published_version`** is what visitors are served.
- **`preview_version`** is what a [preview](/build/managed-agents/preview/) and the
  console's preview show: the newest version that is waiting for review,
  approved or published. A new version becomes the preview as soon as it is
  stored, unless it is `invalid` or `blocked`. Rejecting the preview sends it
  back to the published version.
- **`latest_version`** is the newest stored, whatever its status. The next
  version is numbered `latest_version + 1`.

## Review in full

Review is open to an organization owner or admin, in the console or over
[MCP](/reference/mcp/#managed-agent-tools).

`get_knowledge_version(organization, agent_id, version)` returns the version with its
review state, its checks, its conflicts and its `review_flags`: what the checks
kept but want a person to look at. Read the knowledge itself with
`read_knowledge` ([parts](/build/managed-agents/knowledge/#what-a-version-holds)),
or try it on your live website with a [preview](/build/managed-agents/preview/).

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
  person's approval of its own, even where it would otherwise have published
  itself.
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
  publish with `reproof_needed`; a refresh proves it again.

On success the version is `published`, the one before it is `superseded`, and
visitors get it on their next page load.
