---
title: Work with a coding agent
description: Add the hosted Voqalize MCP server to your coding agent (Claude Code, Cursor, Codex or any MCP client), and it can build the agent from your code, mint keys, run the brain and read sessions back from your editor.
---

Add the hosted Voqalize MCP server to your coding agent (Claude Code, Cursor,
Codex or any other MCP client) and it can do every step of an integration from
your editor: build the agent from your code, mint its keys, run the brain, and
read back what a session did. It learns the product from these docs.

## Start with `start_build_from_code`

In your app's repository, ask your agent to build a Voqalize agent from the
codebase. It calls `start_build_from_code`, which returns the steps in order:
read the code, choose between a brain you write and a managed agent, build, and
end with a test call on localhost. A client that lists MCP prompts offers the
same request as the `build_agent` prompt. [Build an agent from your codebase](/build/from-your-code/)
is the prompt and every step it takes.

## Connect the MCP server

The server is hosted at `https://app.voqalize.com/mcp/`. There is nothing to
install. In Claude Code:

```bash
claude mcp add --transport http voqalize https://app.voqalize.com/mcp/
```

Or, for everyone working in a repository, add `.mcp.json` at its root:

```json
{
  "mcpServers": {
    "voqalize": {
      "type": "http",
      "url": "https://app.voqalize.com/mcp/"
    }
  }
}
```

Any other MCP client takes the same: a name and that URL over HTTP. The lines
for Cursor, Codex and VS Code are in
[Build an agent from your codebase](/build/from-your-code/#connect-the-mcp-server).
On first use the client opens a browser to sign you in to Voqalize, the way the
console does, and asks you to approve the client. You approve each client every
time it connects. There is no API key or client secret to configure, and you can
see and revoke what you approved on the console's Security page.

## What your agent reads

- **The handshake.** On connect, the server gives your agent a short
  orientation: what an agent and a brain are, what you write against what
  Voqalize runs, and that it calls `whoami`, then `list_organizations`, and passes
  the organization's slug. Then it links, in reading order:
  [How Voqalize works](/how-it-works/), the [Quickstart](/build/quickstart/),
  [the rules](/rules/), [Operate](/operate/) and
  [`/llms.txt`](https://docs.voqalize.com/llms.txt), with one closing line for
  [managed agents](/managed/), and tells your agent to read them with
  `read_docs`.
- **The docs as markdown.** Every page of these docs is also served as raw
  markdown at its URL plus `.md` (for example
  `https://docs.voqalize.com/build/quickstart.md`), and `/llms.txt` indexes
  them, one line each. That is the path for you in a browser.
- **The docs through `read_docs`.** Your agent reads the same pages with the
  `read_docs` tool, which returns a page whole, as markdown, in `markdown`:
  `read_docs(page="build/connect.md")` (`.md` optional, or a full link into
  these docs), and `read_docs()` for `llms.txt`. Some agents' web fetch
  returns a summary of a page; `read_docs` always returns all of it.
- **The tools.** Each tool describes itself, and a refused call comes back with
  a message saying why. [MCP server](/reference/mcp/) lists every tool and its
  arguments.

Every tool but `whoami`, `list_organizations`, `create_organization` and
`read_docs` takes an `organization` slug. Calls are limited to 120 a minute
per organization, and `read_docs` calls to 120 a minute per user
([limits](/reference/mcp/#auth-organizations-and-limits)).

## The flow, end to end

This is the order an agent with these tools takes a project from empty to a
running voice agent by hand. `start_build_from_code` returns the same order,
fitted to the code it reads:

1. **Find the organization.** `whoami`, then `list_organizations`. Choose the
   organization by its `name` and pass its `slug` as `organization` to every
   other tool. An empty list means there is no organization yet: call
   `create_organization`.
2. **Write the brain.** A `Brain` subclass with `greet` and `on_user_message`,
   then the callbacks it needs. Read [the rules](/rules/) first, then
   [Build the brain](/build/brain/).
3. **Test it unattended.** The [conformance harness](/build/testing/) drives the
   brain over the real wire, with no audio, no model and no person.
4. **Create the agent.** `create_agent(organization, name)` returns the agent (with its
   `test_url`) and a `session_key`: an `sk_` key, shown once, for your server.
   An agent named in the console starts as a draft with no key; step 5 gives it one
   ([The draft agent](/build/from-your-code/#the-draft-agent)).
5. **Say how Voqalize reaches the brain.** Locally,
   `create_agent_credentials(organization, agent_id)` puts the agent on the Cortex relay
   and returns `agent_secret` and `cortex_url` for `serve(...)`; no tunnel. In
   production, `update_agent(organization, agent_id, brain_url="wss://…")` points it at
   an inbound route. Until one of these is done, every session is refused with
   `agent_not_configured`. See [Deploy the brain](/build/hosting/).
6. **Talk to it.** Run the brain and open the agent's `test_url`, the console
   Playground.
7. **Put it in the app.** A server route that calls `sessions.connect` with the
   `sk_` key, and your client on `@voqalize/client-transport` in the page. For
   a public page with no login, mint a browser key with
   `create_api_key(organization, agent_id, label, kind="publishable", allowed_origins=[…])`.
   See [Connect your app](/build/connect/).
8. **Read sessions back.** `list_sessions`, then `get_call_record` for what was
   said and heard, and `get_session_logs` for Voqalize's side. See
   [Reading a call back](/operate/reading-a-call/).

## A prompt that works

Name the outcome, where it goes in your app, and how you will check it:

```text
Add a Voqalize voice agent to this app. Read https://docs.voqalize.com/llms.txt
first. Put the brain in backend/voice/brain.py using OpenAIBrain, with a tool
that reads the current order. Run it locally over Cortex, give me the test_url,
and once I confirm it answers, add a "Talk to us" button to the order page that
starts a session through a new /api/voice/start route.
```

Ask for the harness tests in the same request if you want them written before
the agent goes live.

## Stage skills

If your app uses [Stage](/build/stage/), the Voqalize plugin for coding agents
carries these skills for it, in
[`plugins/voqalize/skills/`](https://github.com/voqalize/voqalize/tree/main/plugins/voqalize/skills):

| Skill | Use it to |
|---|---|
| [`stage-author`](https://github.com/voqalize/voqalize/blob/main/plugins/voqalize/skills/stage-author/SKILL.md) | Add Stage to your web app: the spec, the page's performers and the state events. |
| [`stage-move`](https://github.com/voqalize/voqalize/blob/main/plugins/voqalize/skills/stage-move/SKILL.md) | Add or change one move in your Stage Spec, then regenerate and check it. |
| [`stage-debug`](https://github.com/voqalize/voqalize/blob/main/plugins/voqalize/skills/stage-debug/SKILL.md) | Turn a session into a timeline of speech against screen, to find why the page did not move. |
| [`stage-review`](https://github.com/voqalize/voqalize/blob/main/plugins/voqalize/skills/stage-review/SKILL.md) | Review a diff that touches Stage against Stage's rules. |
| [`stage-explorer`](https://github.com/voqalize/voqalize/blob/main/plugins/voqalize/skills/stage-explorer/SKILL.md) | Study a live website you do not control and write its Stage Spec. |

Install the plugin in your coding agent, as the
[repository README](https://github.com/voqalize/voqalize#use-voqalize-from-your-coding-agent)
shows. Every install comes from the repository's `prod` branch. In Claude
Code:

```text
/plugin marketplace add voqalize/voqalize#prod
/plugin install voqalize@voqalize
```

For any other agent, install only the Stage skills into your project:

```bash
npx skills add voqalize/voqalize#prod \
  --skill stage-author --skill stage-move --skill stage-debug \
  --skill stage-review --skill stage-explorer
```

The skills cite the Stage contract and example in the public repository, so
keep a clone beside your project:

```bash
git clone --depth 1 --branch prod https://github.com/voqalize/voqalize ../voqalize
```

## Read next

- [Build an agent from your codebase](/build/from-your-code/): the one prompt, and every step it takes.
- [Quickstart](/build/quickstart/): the same flow, by hand.
- [MCP server](/reference/mcp/): every tool, argument and return value.
- [Reading a call back](/operate/reading-a-call/): debugging a session from your editor.
