---
title: Managed agent self studies
description: A self study has your own coding agent teach a managed agent the whole website on your machine and upload the result; the agent's first self study publishes itself, and later ones wait for review.
---

A **self study** is how a managed agent learns the whole website after its quick first read: every page, forms, website tools and many more facts. Your own coding agent runs
the study on your machine, with your own model account, using Voqalize's study
kit. Voqalize checks the result and stores it as a `self_study` version. While
the agent has published nothing but its quick first read, that version
**publishes itself** as it is stored; every later self study waits for review
([Versions and review](/managed/review/)). Voqalize no longer studies websites
in its own cloud, so this is also how the agent learns the website again when
it changes. For one wrong fact, [edit the knowledge](/managed/knowledge/)
instead.

```text
  your coding agent                                  Voqalize
  ─────────────────                                  ────────
  start_self_study ────────────────────────────────▶ start.json: kit, upload URL
  run the kit's explorer, then finalize.py
  upload.py ──────────── bundle.tar.gz ────────────▶ stored, not yet checked
  submit_self_study ───────────────────────────────▶ collecting: checks every quote,
                                                       page and website tool
  get_self_study ◀──────────────────────────────────  stored: a new version (the first
                                                      goes live, later ones wait)
                                                    or refused: reasons, a new URL
```

## What the machine needs

A shell, Python 3.12 or newer, Node, a headless Chromium and open internet. On
Windows, use WSL2. The kit's preflight says in plain words what is missing.

## The run, over MCP

An owner or admin's coding agent, connected to the
[MCP server](/managed/mcp/):

- **Calls `start_self_study(organization, agent_id)`** once `get_agent` shows
  `website.stage` `quick_ready`. It is refused with `run_in_progress` while any
  other study of the agent runs. The study is `refresh` when the agent has a
  study version to start from, else `initial`, and it expires 24 hours after
  it starts.
- **To re-check chosen website tools**, passes `focus_actions`: up to 10 website
  tools of the published version, each `tool:<id>`. To say what a visitor hit
  that did not work, passes `feedback`, up to 500 characters. Both reach the
  kit in `input.focus`.
- **Saves the whole answer as `start.json`** in a new working directory. It
  holds `run_id`; `kit` (a signed link and its `version`); `input`, the
  explorer's first message; `outcome` and `rubric`, which the optional grader
  grades against; `previous`, a refresh's previous files behind signed links;
  `upload` (`method`, `url`, `headers`, `max_bytes`); and `steps`, these steps
  in order. Every URL in it is a secret until its `expires_at`.
- **Downloads and unpacks the kit**, reads its `README.md` or `AGENTS.md`, runs
  its preflight, then its setup.
- **On a refresh, fetches the previous files** with the kit's
  `fetch_previous.py`.
- **Runs the explorer** in a fresh context, with `input` as its first message,
  until the kit's `finalize.py` writes `bundle.tar.gz`.
- **Optionally grades the bundle** with the kit's grader in a separate fresh
  context, for up to 3 revision rounds.
- **Uploads `bundle.tar.gz`** with the kit's `upload.py`.
- **Calls `submit_self_study`** with the bundle's SHA-256 (`bundle.sha256`), the
  kit's `VERSION`, the grader record `{ran, rounds}`, and `owner_tested: true`
  when a website tool proven only by this run is new or changed.
- **Polls `get_self_study`** until the study is `stored` or the upload is
  refused.

The kit link lasts one hour; `get_draft_bundle` and `start_knowledge_edit` hand
out a fresh one.

## The kit's commands

The kit is also a Claude Code plugin, `voqalize-study`. Start Claude Code with
`claude --plugin-dir <kit>`, with the Voqalize MCP server connected, and run
`/study <organization> <agent_id>` for a self study or
`/knowledge-edit <organization> <agent_id>` for a
[knowledge edit](/managed/knowledge/#knowledge-edits).
To find the agent id, call `list_agents` with no filter and take a row whose
`type` is `managed`. Other coding agents follow the kit's `AGENTS.md`.

When `start.json`'s `kit.version` is not the `VERSION` of the kit you have,
download `kit.url` and use that kit instead. Kits from before 2026-11-30,
whose commands were `/site-study` and `/site-edit` and named the website
rather than the agent, are no longer accepted.

## The upload

- One `PUT` of `bundle.tar.gz` to `upload.url`, with every header in
  `upload.headers`, at most `upload.max_bytes` (50 MiB).
- A bundle holds at most 2,000 entries and 40 screenshots of at most 500 KiB
  each.
- The URL takes one upload. A second `PUT` to it fails; a refused upload comes
  with a new URL.
- `kit_version` must be a released kit no older than the oldest Voqalize still
  accepts. An unknown or older kit's upload is refused after submit with
  `kit_unsupported` in `get_self_study`'s `refusal`, and that answer then
  carries `kit`, a signed link to the current kit. Download and unpack it, use
  it in place of the old one (in Claude Code, restart with `--plugin-dir` on
  the new directory) and study again with it. Then save `get_self_study`'s
  latest answer as `target.json` and upload with the kit's `upload.py --target
  target.json`: the upload URL in `start.json` took its one upload.
- While no kit is published, there is no link. `start_self_study` is refused
  with `kit_unavailable`, and a submit is refused with `kit_unsupported` saying
  no kit can be checked. Try again later, or contact Voqalize support if it
  lasts.

## What the checks refuse

After `submit_self_study` the study is `collecting`: Voqalize reads every fact's
page, the page map and every website tool's proof. Any one of these refuses the
whole upload, and no version is stored from it:

- a quote that is not on its page;
- a page the reader may not read;
- a website tool that is unproven or dangerous;
- an error in the website tools' definitions;
- a bundle that does not validate.

`get_self_study` then lists each reason as `{code, path, message}` and gives the
next upload URL. Fix, upload again, and submit again.

## States

| `state` | Means |
|---|---|
| `running` | Takes an upload. |
| `collecting` | An upload is being checked. |
| `stored` | `result_version` is the new version: live if it is the agent's first study, else waiting for review. |
| `canceled` | Canceled, or `expired`; `detail` says which. |

`cancel_self_study` frees the agent for another study. Versions already stored
stay; the upload URL stops taking uploads.

## What the reviewer sees

The version records the grader's rounds, and each website tool your kit proved is
listed in its `review_flags`: its requests were reported by your run, not
watched by Voqalize's, so the reviewer confirms them before
[approving](/managed/review/#review-in-full). The agent's first self study is
live already, so read its flags with `get_knowledge_version` after it goes live.
