---
title: Build an agent from your codebase
description: Connect the Voqalize MCP server to the coding assistant in your repository (Claude Code, Cursor, Codex or any MCP client) and give it one prompt; it reads your code, asks you to choose hosted or self-hosted, builds the agent and ends with a test call on localhost.
---

Your coding assistant already reads your codebase, so it can build the agent
from it: connect the Voqalize MCP server, give it one prompt, and it reads your
routes, components and APIs, writes a brain that calls them, wires the page, and
ends with a call you make on localhost. This page is what it does and why, step
by step, with a link to the page that holds the detail for each.

## Connect the MCP server

The server is hosted at `https://app.voqalize.com/mcp/`, over HTTP. There is
nothing to install, and no key or client secret to configure: on first use your
client opens a browser to sign you in to Voqalize and approve it.

| Client | Add it with |
|---|---|
| Claude Code | `claude mcp add --transport http voqalize https://app.voqalize.com/mcp/`, or `.mcp.json` ([Work with a coding agent](/build/coding-agent/#connect-the-mcp-server)) |
| Cursor | `.cursor/mcp.json` in the repository: `{"mcpServers": {"voqalize": {"url": "https://app.voqalize.com/mcp/"}}}` |
| Codex | `codex mcp add voqalize --url https://app.voqalize.com/mcp/`, then `codex mcp login voqalize` to sign in |
| VS Code | `.vscode/mcp.json`: `{"servers": {"voqalize": {"type": "http", "url": "https://app.voqalize.com/mcp/"}}}` |
| Any other | A server named `voqalize` at that URL, over streamable HTTP. The client must support MCP's OAuth sign-in. |

Open the assistant in the repository of the app the agent goes into.

## Give it one prompt

```text
Build a Voqalize voice agent from this codebase. Use the voqalize MCP server:
call whoami and list_organizations, use the organization "Acme", then call
start_build_from_code with the name "Support" and follow the steps it returns,
in order.
```

In the console, naming a new agent opens **Build it from your code**, which
shows the same prompt with that agent's id in it: the assistant passes it as
`agent` and builds that agent rather than making a new one. A client that lists
MCP prompts also offers it as `build_agent` (in Claude Code,
`/mcp__voqalize__build_agent`).

`start_build_from_code` is for an organization's owners and admins. It records
that a build started, which the console shows on the agent, and returns the
steps, the rule for choosing a path and the pages below. Its arguments are in
[MCP server](/reference/mcp/#agents).

## What the assistant does

### 1. Finds the codebase

It works in the repository it was opened in. If that is not the app's
repository, it asks you for the path. It never scrapes your live website when it
has the code: the code says what the site cannot, such as what a signed-in user
sees and which API each button calls.

### 2. Reads it

The README, the routes and pages, the components and forms, the API calls, how
a user signs in, and the deploy config. It notes what the app does for a
signed-in user and what it calls to do it.

### 3. Choose hosted or self-hosted

The assistant tells you what it found and asks you which kind of agent to
build. Both are built from your code by your coding agent; the choice is who
runs the brain.

| | Hosted agent (`hosted`) | Self-hosted agent (`self_hosted`) |
|---|---|---|
| Who runs the brain | Voqalize, from the knowledge base your coding agent uploads | Your server, with your own model |
| What it can reach | What your public pages show and do | Your private data, APIs, MCP tools and database |
| Fits | A publicly accessible website | An app behind a sign-in |
| Price | 6 credits a minute | 4 credits a minute |

Choosing a hosted agent does not lock you in: you can build a self-hosted agent for the same app later.
[How Voqalize works](/how-it-works/) says what each side owns. Hosted agent was
called `managed agent`, and self-hosted agent was called `custom agent`, until
2026-12-21 ([Retired names](/reference/retired-names/)).

## A self-hosted agent, end to end

### Install the SDK in your backend

The brain is Python, so it goes in your backend or beside it. The install line,
with the version to pin, is in the [Quickstart](/build/quickstart/#1-install-the-sdk).
If the backend already runs an agent framework, the brain calls it instead
([Use another agent framework](/build/existing-agent/)).

### Write the brain from the code

The brain's prompt says what your app does, in the words its pages use. What it
read becomes what the agent can do:

| In your code | In the brain |
|---|---|
| An API endpoint or service function the user's request needs | A [tool](/build/brain/tools/) that calls it, scoped to the signed-in user ([identity comes from init](/rules/identity-from-init/)) |
| A route or page | A move that takes the user there, declared in the [Stage Spec](/build/stage/#declare-moves-once-in-a-stage-spec) |
| A form, filter or button | A move that fills or presses it on the page, as the agent speaks |

It follows [the rules](/rules/) as it writes: a tool returns in
[20 ms](/rules/tool-budget/), the model never hears a secret, and state comes
from your backend. [Write the brain](/build/brain/) is the full surface, and
[Test the brain](/build/testing/) drives it in text before anyone talks to it.

### Run it locally over Cortex

`create_agent_credentials` with the agent's id mints its `sk_` key, puts it on
the Cortex relay and makes the draft an agent whose brain you run. The brain
then dials out with `serve(...)` and the `cortex_url` it returned: no tunnel, no
public route ([Deploy the brain](/build/hosting/#local-development)).

### Wire the page

The frontend gets your client on `@voqalize/client-transport`
([Connect your app](/build/connect/#connect-the-page)) and `@voqalize/stage`,
with `data-stage-*` attributes on the elements the agent may show or press
([Attach Stage to the page](/build/stage/#attach-stage-to-the-page)). For Stage
the assistant follows the
[`stage-author` skill](https://github.com/voqalize/voqalize/blob/main/plugins/voqalize/skills/stage-author/SKILL.md),
and the
[`stage-debug` skill](https://github.com/voqalize/voqalize/blob/main/plugins/voqalize/skills/stage-debug/SKILL.md)
when the page does not move.

Where the session starts depends on whether the app has signed-in users or
private data:

- **With signed-in users or private data**, sessions start from your server.
  The assistant adds a route behind your existing login that calls
  `sessions.connect` with the agent's `sk_` and puts the signed-in user's id in
  `init`, so the brain knows who it is talking to
  ([From your server](/build/connect/#from-your-server-with-an-sk_-key),
  [identity comes from init](/rules/identity-from-init/)). The route relays
  the `sessions.connect` response unchanged, and the page connects with it as
  [Connect the page](/build/connect/#connect-the-page) shows. It works the
  same on localhost and in production.
- **A public page with no sign-in** may start sessions from the browser with a
  publishable key for your dev server's origin: `create_api_key` with
  `kind="publishable"` and `allowed_origins=["http://localhost:5173"]` (your
  port), or `update_api_key_origins` on a `pk_` you have. Once anything decides
  who may have a session, move the request to your server with the `sk_`
  ([Keys and authentication](/build/keys/#publishable-keys-pk_)).

### Test a call on localhost

You open the page on localhost and talk to it. `get_agent` shows `stage`
`verified` once a call reached the brain and ended cleanly. When one did not,
the assistant reads it back with `get_call_record` and `get_session_logs`
([Reading a call back](/operate/reading-a-call/)).

### Deploy

When you deploy the app, the brain can stay on Cortex, with nothing to change.
Or it exposes one WebSocket route Voqalize dials and the assistant calls
`update_agent` with its `brain_url`, which is the better choice wherever your
backend can take an inbound connection ([Deploy the brain](/build/hosting/)).
A public page's `pk_` also needs the production origin;
`update_api_key_origins` takes the complete list.
[Going to production](/operate/production/) is the checklist.

## A hosted agent

When you choose **hosted**, the assistant runs a codebase study: it reads
the code, marks what the agent may show, and uploads the agent's knowledge, and
Voqalize runs the brain. You test it on localhost before the app is public.
[A hosted agent from your codebase](/hosted/from-your-code/) is every step.

## The draft agent

An agent named in the console, or made by `start_build_from_code` or
`create_agent(draft=True)`, starts as a **draft**: a name and a description, no
brain and no key. A draft counts towards your
[plan's agents](/operate/usage/#agents-per-plan). Its `type` is `draft` and its `stage` is `unconfigured`, and a
session for it is refused with `409 agent_not_configured`, whose message says it
is not built yet.

It becomes an agent whose brain you run at the first call that gives it a brain
or a key: `create_agent_credentials`, `update_agent` with a `brain_url`, or
`create_api_key`. It becomes a hosted agent at `start_code_study`, or at
`create_hosted_agent` with its id as `agent`. Nothing else converts it, and a
rename leaves it a draft. Other hosted-agent tools refuse a draft with
`agent_is_draft`.

## Read next

- [Work with a coding agent](/build/coding-agent/): every tool your assistant has, and the Stage skills.
- [Quickstart](/build/quickstart/): the same brain, by hand, in ten minutes.
- [Rules for a voice brain](/rules/): what the assistant follows as it writes.
