---
title: Work with a coding agent
description: Add the hosted Voqalize MCP server to your coding agent, and it can create the agent, mint keys, run the brain and read sessions back from your editor.
---

Add the hosted Voqalize MCP server to your coding agent (Claude Code, or any MCP
client) and it can do every step of an integration from your editor: create the
agent, mint its keys, run the brain, and read back what a session did. It learns
the product from these docs.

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

Any other MCP client takes the same: a name and that URL over HTTP.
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
  [managed agents](/managed/).
- **The docs as markdown.** Every page of these docs is also served as raw
  markdown at its URL plus `.md` (for example
  `https://docs.voqalize.com/build/quickstart.md`), and `/llms.txt` indexes
  them, one line each.
- **The tools.** Each tool describes itself, and a refused call comes back with
  a message saying why. [MCP server](/reference/mcp/) lists every tool and its
  arguments.

Every tool but `whoami`, `list_organizations` and `create_organization` takes
an `organization` slug. Calls are limited to 120 a minute per organization.

## The flow, end to end

This is the order an agent with these tools takes a project from empty to a
running voice agent:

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

If your app uses [Stage](/build/stage/), the public repository ships these Claude
Code skills for it in
[`.claude/skills/`](https://github.com/voqalize/voqalize/tree/main/.claude/skills):

| Skill | Use it to |
|---|---|
| `stage-author` | Add Stage to your web app: the spec, the page's performers and the state events. |
| `stage-move` | Add or change one move in your Stage Spec, then regenerate and check it. |
| `stage-debug` | Turn a session into a timeline of speech against screen, to find why the page did not move. |
| `stage-review` | Review a diff that touches Stage against Stage's rules. |
| `stage-explorer` | Study a live website you do not control and write its Stage Spec. |

Copy them into your project, where Claude Code loads project skills from. They
cite the Stage contract and example in the public repository, so keep a clone
beside your project:

```bash
git clone --depth 1 https://github.com/voqalize/voqalize ../voqalize
mkdir -p .claude/skills
cp -r ../voqalize/.claude/skills/stage-* .claude/skills/
```

## Read next

- [Quickstart](/build/quickstart/): the same flow, by hand.
- [MCP server](/reference/mcp/): every tool, argument and return value.
- [Reading a call back](/operate/reading-a-call/): debugging a session from your editor.
