---
title: A hosted agent from your codebase
description: A codebase study has your coding assistant read the app's own code, mark what the agent may show, and upload the hosted agent's knowledge; test it on localhost, then point it at the public address when the app goes live.
---

A **codebase study** builds a hosted agent from your app's code instead of its
live website: your coding assistant reads the repository, marks the parts of
the page the agent may show, writes the agent's knowledge, and uploads it.
Voqalize then runs the brain, as for any [hosted agent](/hosted/). It works
before the app is public: you test it on `http://localhost:<port>` and give it
the public address when you deploy.

## When to choose it

[Choose hosted or self-hosted](/build/from-your-code/#3-choose-hosted-or-self-hosted)
puts the two kinds side by side, and the choice is yours. A hosted agent fits a
publicly accessible website, and Voqalize runs its brain. A self-hosted agent
fits an app behind a sign-in: your server runs the brain with your own model,
and it can reach your private data, APIs and database
([A self-hosted agent, end to end](/build/from-your-code/#a-self-hosted-agent-end-to-end)).
Choosing a hosted agent does not lock you in: you can build a self-hosted agent for the same app later.

## The flow

```text
  your coding assistant                              Voqalize
  ─────────────────────                              ────────
  start_code_study ────────────────────────────────▶ draft becomes hosted;
                                                      start.json: kit, upload URL, snippet
  read the code, add data-stage-* marks,
  write the bundle, check and pack it with the kit
  upload ─────────────── bundle.tar.gz ────────────▶ stored, not yet checked
  submit_code_study ───────────────────────────────▶ collecting: the checks below
  get_code_study ◀──────────────────────────────────  stored: the first version is live
```

### 1. Start the study

The assistant asks you two things first: the address the app is served from,
and which [character](/reference/catalog/) the agent should be (there is no
default). The address is the app's intended public one (`https://` on one
public host), or `http://localhost:<port>` of your dev server to test before it
is public.

It then calls `start_code_study` with the agent, `url`, `character`, your
languages, and the repository and commit it is reading. On a draft that call
makes it a hosted agent, keeping its id and name; `url` and `character` are
required then. On an agent it already converted it starts another study. It
saves the whole answer as `start.json`: the kit link, the upload target (a
secret: never printed or committed), the steps, and `live_key.snippet`.

### 2. Read the code and write the bundle

The kit is the same study kit a [self study](/hosted/self-study/) uses, and
its `code-study/CODE_STUDY.md` is the manual the assistant follows: which file
of the bundle comes from which part of the code, and the commands. In short:

- **Routes** become the page map, with the home page required. Checkout, cart,
  sign-in and account pages are never mapped.
- **Components the agent may show** get a `data-stage-thing` attribute in your
  markup (an existing `data-testid` works too), and each becomes a region.
  These are edits to your repository, and you ship them with the app.
- **Calls to action** ("Book a visit", "Request a quote") become goals. The
  agent points at one; the visitor presses it.
- **The knowledge** is the business's facts as the app's own copy states them:
  page content, content folders, translation files, the README.

The kit's `check` judges the bundle exactly as Voqalize will, with no network;
then `pack` writes `bundle.tar.gz` and the assistant uploads it.

### 3. Submit and wait

`submit_code_study` with the run's id and the bundle's SHA-256 starts the
checks, and `get_code_study` reports `collecting`, then `stored` or a
`refusal` that lists each problem. A refused upload is fixed, packed and
uploaded again to the new target `get_code_study` gives.

The agent's **first** stored version publishes itself, so it answers at once.
Every later study waits for a person's review, like any version
([Versions and review](/hosted/review/)).

### 4. Paste the snippet and try a call

The assistant pastes `live_key.snippet` into the app's root layout, you run the
app on the local address and talk to it. Another port is
`allow_local_testing(organization, agent, port)`, which answers with the same
snippet.

In production a local address is allowed for **7 days** at a time. After that
a call from it is refused with `403 origin_not_allowed`, whose message names
`allow_local_testing`; calling it again allows the address for another 7 days.
The key itself and public addresses never expire.

### 5. Give it the public address

When the app goes live, `set_website_url(organization, agent, url)` sets its
public `https://` address, claims it for this agent and adds its `www.` twin.
The live key keeps its value, so the same snippet works on the public pages.
Local addresses stay allowed until their 7 days end. A later call replaces one
public address with another, and pages on the old one stop working at once.

## What is checked, and what is not

A codebase study reads no live page, so the checks that need one are not run:

- **Not checked**: there are no quotes of facts from live pages and no test-kit
  runs. `facts.jsonl` is optional; the facts are prose in the knowledge.
- **Still checked**: every schema, the size limits, the required files, no
  instructions to the assistant hidden in the knowledge, the stage against the
  tools that ship, the list of things the agent must never do, and the locator
  lint.
- **Tools ship unproven only when they are harmless.** A tool that only looks or
  navigates, and finds every element by `data_attr` or `test_id`, ships with no
  run; its `proof_source` is `none` and it has no try link, so try it on a call.
  A tool that fills a form, touches a cart, pays, books or signs in still needs
  a proof, so it is left out of a codebase study's version with a note saying
  why. A version with only a page map, regions and goals is fine.

## Read next

- [Self studies](/hosted/self-study/): the same kit, reading a live website.
- [MCP tools for hosted agents](/hosted/mcp/#build-from-your-code): every argument and refusal.
- [Settings](/hosted/settings/): how the assistant looks and behaves.
