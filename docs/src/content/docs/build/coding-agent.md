---
title: Use Voqalize from your coding agent
description: Install the Voqalize MCP server and skills in your coding agent (Claude Code, Claude, Codex, Cursor, Windsurf, Antigravity, Gemini CLI, GitHub Copilot, opencode or any other), sign in, and ask it to build a voice agent from your code.
---

Your coding agent gets two things: the Voqalize MCP server, whose tools build
an agent, mint its keys and read its sessions back, and the Voqalize skills,
which are the playbooks and the [Stage](/build/stage/) skills. Install both in
one step where your tool takes our plugin, then sign in and ask for a voice
agent.

The server is hosted at `https://app.voqalize.com/mcp/`. You sign in to
Voqalize in your browser, the way you do to the console. There is no API key
or client secret to configure. Every plugin and skills install below comes
from [voqalize/plugin](https://github.com/voqalize/plugin), the released
plugin.

## Pick your tool

- [Claude Code](#claude-code)
- [Claude (web, desktop, mobile)](#claude-web-desktop-mobile)
- [Codex](#codex)
- [Cursor](#cursor)
- [Windsurf](#windsurf)
- [Antigravity](#antigravity)
- [Gemini CLI](#gemini-cli)
- [GitHub Copilot (CLI and VS Code)](#github-copilot-cli-and-vs-code)
- [opencode](#opencode)
- [Any other agent](#any-other-agent)

Three tools keep the server in a config file, and its path is different on
Windows. Create the file, and its folder, if it is not there:

| Tool | macOS and Linux | Windows |
|---|---|---|
| Cursor | `~/.cursor/mcp.json` | `%USERPROFILE%\.cursor\mcp.json` |
| Windsurf (Devin Desktop) | `~/.config/devin/mcp_config.json` | `%APPDATA%\devin\mcp_config.json` |
| Antigravity | `~/.gemini/config/mcp_config.json` | `%USERPROFILE%\.gemini\config\mcp_config.json` |

On Windows, type `%APPDATA%` or `%USERPROFILE%` into File Explorer's address bar
to open that folder.

Where a tool has no check of its own below, ask it:

```text
Call the voqalize whoami tool and tell me who I am signed in as.
```

It answers with your Voqalize user when the server is connected and you are
signed in.

### Claude Code

Install the plugin. It adds the skills and the server:

```text
/plugin marketplace add voqalize/plugin
/plugin install voqalize@voqalize
```

Sign in. Claude Code names a server that comes from a plugin
`plugin:voqalize:voqalize`. Type `/mcp`, choose `plugin:voqalize:voqalize`,
press Enter, then choose `Authenticate` and press Enter.

Check it worked. In a terminal, run:

```bash
claude mcp list
```

Look for `plugin:voqalize:voqalize`. If it says "Needs authentication", sign
in again.

To add only the server and not the skills, run this in a terminal. It
connects the server in every folder, as `voqalize`:

```bash
claude mcp add --scope user --transport http voqalize https://app.voqalize.com/mcp/
claude mcp login voqalize
```

Then `claude mcp list` shows `voqalize`. If it says "Needs authentication",
run `claude mcp login voqalize` again.

### Claude (web, desktop, mobile)

Add the Voqalize connector from Claude's connector directory:
[Voqalize in Claude](https://claude.ai/plugins/id/plugin_01Cu4PLAYiLXpz8fBoYo693f).
Claude opens a browser window to sign you in to Voqalize. Then check it with
the `whoami` prompt above.

### Codex

Add the server and install the skills in your project:

```bash
codex mcp add voqalize --url https://app.voqalize.com/mcp/
npx skills add voqalize/plugin -a codex
```

Sign in. In a terminal:

```bash
codex mcp login voqalize
```

Or inside Codex, type `/mcp login voqalize`.

Check it worked:

```bash
codex mcp list
```

If `voqalize` is missing, run the `codex mcp add` line above. If it is there,
sign in again.

Or install the plugin from the same marketplace, which adds the skills and
the server in one step:

```bash
codex plugin marketplace add voqalize/plugin
codex plugin add voqalize@voqalize
```

Codex lists the plugin's server as not logged in until you sign in. Type
`/mcp` in Codex and sign in to it there.

### Cursor

Add the server. Open this link with Cursor installed:
[Add voqalize to Cursor](cursor://anysphere.cursor-deeplink/mcp/install?name=voqalize&config=eyJ1cmwiOiJodHRwczovL2FwcC52b3FhbGl6ZS5jb20vbWNwLyJ9).
Or put this in `~/.cursor/mcp.json` (on Windows,
`%USERPROFILE%\.cursor\mcp.json`), save the file and restart Cursor:

```json
{"mcpServers": {"voqalize": {
  "url": "https://app.voqalize.com/mcp/"
}}}
```

Install the skills in your project:

```bash
npx skills add voqalize/plugin -a cursor
```

Sign in. Open Customize in the sidebar, click MCPs and find `voqalize`, then
follow the sign-in prompt.

Check it worked. Open Customize, then MCPs. If `voqalize` is not in the list,
add it again and restart Cursor.

### Windsurf

Windsurf is now Devin Desktop. Add the server to
`~/.config/devin/mcp_config.json`. On Windows the file is
`%APPDATA%\devin\mcp_config.json`; Devin does not read `.config\devin` there:

```json
{"mcpServers": {"voqalize": {
  "url": "https://app.voqalize.com/mcp/"
}}}
```

Install the skills in your project. When it asks which agent, choose
Windsurf (or Devin):

```bash
npx skills add voqalize/plugin
```

Sign in. Open Customize in the agent sidebar, click MCPs and find `voqalize`
under This computer, then click Authenticate. If you use the Devin CLI, run
this instead:

```bash
devin mcp login voqalize
```

Check it worked. Open Customize, then MCPs. If `voqalize` says "Needs
authentication", click Authenticate again.

### Antigravity

Add the server to `~/.gemini/config/mcp_config.json` (on Windows,
`%USERPROFILE%\.gemini\config\mcp_config.json`):

```json
{"mcpServers": {"voqalize": {
  "serverUrl": "https://app.voqalize.com/mcp/"
}}}
```

Install the skills in your project:

```bash
npx skills add voqalize/plugin -a antigravity
```

Sign in. In the Antigravity app, open Plugins, then Installed. Under MCP
Servers, click Authenticate next to `voqalize`. Sign in, copy the code, paste
it and click Submit. Never send that code to anyone: it gives access to your
account. In the Antigravity CLI, type `/mcp`, choose `voqalize`, press Enter,
then choose `Authenticate` and press Enter.

Check it worked. Open Plugins, then Installed. If `voqalize` is not under MCP
Servers, add it again.

### Gemini CLI

Install the extension. It adds the skills and the server:

```bash
gemini extensions install https://github.com/voqalize/plugin
```

If you installed it from `voqalize/voqalize` before, reinstall it from
voqalize/plugin: run `gemini extensions uninstall voqalize`, then the install
line above.

Sign in. In a Gemini CLI session, type `/mcp auth voqalize`.

Check it worked with the `whoami` prompt above.

### GitHub Copilot (CLI and VS Code)

In Copilot CLI, install the plugin from the same marketplace. It adds the
skills and the server, and asks you to sign in on first use:

```bash
copilot plugin marketplace add voqalize/plugin
copilot plugin install voqalize@voqalize
```

In VS Code with GitHub Copilot, add the server, then install the skills in
your project. VS Code asks you to sign in when it first starts the server.

```bash
code --add-mcp '{"name":"voqalize","type":"http","url":"https://app.voqalize.com/mcp/"}'
npx skills add voqalize/plugin -a github-copilot
```

On Windows, PowerShell can strip the quotes from the `code --add-mcp` line. Add
the server inside VS Code instead: open the Command Palette, run
`MCP: Add Server`, choose HTTP, enter `https://app.voqalize.com/mcp/` and name
it `voqalize`.

Check it worked with the `whoami` prompt above.

### opencode

Add the server, sign in, then install the skills in your project:

```bash
opencode mcp add voqalize --url https://app.voqalize.com/mcp/
opencode mcp auth voqalize
npx skills add voqalize/plugin -a opencode
```

Check it worked with the `whoami` prompt above.

### Any other agent

Add a remote MCP server named `voqalize` at this URL, over streamable HTTP:

```text
https://app.voqalize.com/mcp/
```

Install the skills in your project:

```bash
npx skills add voqalize/plugin
```

Sign in. Choose OAuth if your agent asks how to sign in, then follow its
sign-in prompt. Your agent must support MCP's OAuth sign-in.

Check it worked. Look for `voqalize` in your agent's list of MCP servers, then
sign in again if it is not connected. Or use the `whoami` prompt above.

Installed the skills from `voqalize/voqalize` before January 2027? Run your
`npx skills add voqalize/plugin ...` line again: the skills now come from
voqalize/plugin, and that repository no longer has them.

### Try the development version

The installs above give you the released plugin. To try the development
version, which may change without notice, add `#dev` to the marketplace and
skills commands, and `--ref dev` to the Gemini CLI command:

```text
/plugin marketplace add voqalize/plugin#dev
npx skills add voqalize/plugin#dev
gemini extensions install https://github.com/voqalize/plugin --ref dev
```

### Signing in and approvals

Your first sign-in creates your Voqalize user. You approve each client every
time it connects, and you can see and revoke what you approved on the
console's Security page.

## Your first prompt

Open your coding agent in your app's repository and ask:

```text
Build a Voqalize voice agent for this app.
```

It calls `start_build_from_code`, which returns the steps in order: read the
code, ask you to choose a hosted agent or a self-hosted agent, build, and end
with a test call on localhost. With the plugin in Claude Code, the
`/voqalize:build-voice-agent` command starts the same build. A client that
lists MCP prompts offers it as the `build_agent` prompt.
[Build an agent from your codebase](/build/from-your-code/) is every step it
takes.

## What your agent reads

- **The handshake.** On connect, the server gives your agent a short
  orientation and tells it to call `whoami`, then `list_organizations`, and
  pass the organization's slug. It links, in reading order,
  [How Voqalize works](/how-it-works/), the [Quickstart](/build/quickstart/),
  [the rules](/rules/), [Operate](/operate/) and
  [`/llms.txt`](https://docs.voqalize.com/llms.txt), with one closing line for
  [hosted agents](/hosted/).
- **The docs, through `read_docs`.** It returns a page whole, as markdown:
  `read_docs(page="build/connect.md")`, or `read_docs()` for `llms.txt`. Some
  agents' web fetch returns a summary of a page; `read_docs` always returns all
  of it. In a browser, every page is also served as markdown at its URL plus
  `.md`.
- **The tools.** Each tool describes itself, and a refused call says why.
  [MCP server](/reference/mcp/) lists every tool and its arguments.

Every tool but `whoami`, `list_organizations`, `create_organization` and
`read_docs` takes an `organization` slug. Calls are limited to 120 a minute
per organization, and `read_docs` calls to 120 a minute per user
([limits](/reference/mcp/#auth-organizations-and-limits)).

## The flow, end to end

This is the order an agent with these tools takes a self-hosted agent from
empty to running. `start_build_from_code` returns the same order, fitted to
the code it reads:

1. **Find the organization.** `whoami`, then `list_organizations`. Choose by
   `name` and pass its `slug` as `organization`. An empty list means there is
   no organization yet: call `create_organization`.
2. **Write the brain.** A `Brain` subclass with `greet` and `on_user_message`.
   Read [the rules](/rules/) first, then [Write the brain](/build/brain/).
3. **Test it unattended.** The [conformance harness](/build/testing/) drives
   the brain over the real wire, with no audio, no model and no person.
4. **Create the agent.** `create_agent(organization, name)` returns the agent,
   with its `test_url`, and an `sk_` key, shown once, for your server. An agent
   named in the console starts as a
   [draft](/build/from-your-code/#the-draft-agent) with no key.
5. **Say how Voqalize reaches the brain.** Locally,
   `create_agent_credentials(organization, agent_id)` puts the agent on the
   Cortex relay, with no tunnel. In production,
   `update_agent(organization, agent_id, brain_url="wss://…")`. Until one is
   done, every session is refused with `agent_not_configured`
   ([Deploy the brain](/build/hosting/)).
6. **Talk to it.** Run the brain and open the agent's `test_url`, the console
   Playground.
7. **Put it in the app.** A server route that calls `sessions.connect` with
   the `sk_` key, and your client on `@voqalize/client-transport` in the page
   ([Connect your app](/build/connect/)).
8. **Read sessions back.** `list_sessions`, then `get_call_record` and
   `get_session_logs` ([Reading a call back](/operate/reading-a-call/)).

## Stage skills

If your app uses [Stage](/build/stage/), the plugin carries these skills for
it, in
[`skills/`](https://github.com/voqalize/plugin/tree/main/skills):

| Skill | Use it to |
|---|---|
| [`stage-author`](https://github.com/voqalize/plugin/blob/main/skills/stage-author/SKILL.md) | Add Stage to your web app: the spec, the page's performers and the state events. |
| [`stage-move`](https://github.com/voqalize/plugin/blob/main/skills/stage-move/SKILL.md) | Add or change one move in your Stage Spec, then regenerate and check it. |
| [`stage-debug`](https://github.com/voqalize/plugin/blob/main/skills/stage-debug/SKILL.md) | Turn a session into a timeline of speech against screen, to find why the page did not move. |
| [`stage-review`](https://github.com/voqalize/plugin/blob/main/skills/stage-review/SKILL.md) | Review a diff that touches Stage against Stage's rules. |
| [`stage-explorer`](https://github.com/voqalize/plugin/blob/main/skills/stage-explorer/SKILL.md) | Study a live website you do not control and write its Stage Spec. |

To install only the Stage skills in your project:

```bash
npx skills add voqalize/plugin --skill stage-author --skill stage-move --skill stage-debug --skill stage-review --skill stage-explorer
```

The skills read the [Stage](/build/stage/) page for the spec, the performers
and the rules, so there is nothing to clone. Their source is in
[voqalize/plugin](https://github.com/voqalize/plugin/tree/main/skills).

## Read next

- [Build an agent from your codebase](/build/from-your-code/): the one prompt, and every step it takes.
- [Quickstart](/build/quickstart/): the same flow, by hand.
- [MCP server](/reference/mcp/): every tool, argument and return value.
- [Reading a call back](/operate/reading-a-call/): debugging a session from your editor.
