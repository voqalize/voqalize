<picture>
  <source media="(prefers-color-scheme: dark)" srcset="https://docs.voqalize.com/logo-dark-256.png">
  <img src="https://docs.voqalize.com/logo-light-256.png" alt="" width="76" height="76">
</picture>

# Voqalize

**A voice operator that lives inside your app.** You write the *brain* — an agent
that receives the user's words and drives two channels back, **speech** and
**actions that drive the screen** — and Voqalize runs the voice stack: WebRTC, VAD,
speech-to-text, text-to-speech, interruption handling, recording. Your code never
touches audio.

This repository is the **public developer surface** for Voqalize: the wire
contract, the SDKs you build a brain with, runnable demo applications, and the
developer documentation. Voqalize itself — the hosted voice runtime — is a
managed service, and everything you need to build against it is here.

> `voqalize-agent-sdk` 0.19.0 is published on PyPI with the `Brain`,
> `run_session`, and `serve` API documented here. **Pin the version you build
> against**, because pre-1.0 releases may change the brain callbacks.
>
> **`@voqalize/client-react` is deprecated (2026-08-24), takes no replacement,
> and its source is no longer in this repo.** The browser half of a call is
> [pipecat](https://docs.pipecat.ai)'s client plus one `fetch`, with
> `@voqalize/client-transport` handling the media, and the server answers in the
> shape pipecat's transport connects with — so there is no client wrapper of ours
> to learn. The published 0.1.x remains installable for anything
> already built against it. See
> [Connections and the handshake](https://docs.voqalize.com/build/connect/).

## What's here

| Path | What it is |
|---|---|
| [`proto/`](proto/) | **The wire contract of record** — the message set both sides speak. Everything else is generated from or written against this. |
| [`sdk/python/`](sdk/python/) | Python brain SDK — subclass `Brain`, implement a couple of callbacks. Pipecat-free. |
| [`demos/`](demos/) | Complete, runnable voice apps (a brain + a UI each). These are real example code, the live demos on our site, and our integration tests — all at once. |
| [`docs/`](docs/) | The developer documentation site (`docs.voqalize.com`). |

The Go brain SDK lives in its own repository,
[`voqalize/voqalize-go`](https://github.com/voqalize/voqalize-go). Choose it to host
many live calls on less CPU: [Write the brain in Go](https://docs.voqalize.com/build/go-sdk/).
The wire is language-neutral: [`proto/`](proto/) is the contract, and
[the wire](docs/src/content/docs/reference/wire.md) documents it in full.

## Getting started

The fastest on-ramp is the **hosted MCP server**. Connect it
([Use Voqalize from your coding agent](#use-voqalize-from-your-coding-agent)) and your
editor's agent is handed the model on the first call plus links into
[the docs](https://docs.voqalize.com), every page of which is also served as raw
markdown at the same URL plus `.md`, indexed at
[`/llms.txt`](https://docs.voqalize.com/llms.txt). It walks from an empty
project to a running voice agent: write a brain → create an agent → get a
`brain_url` → wire a browser UI. Prefer to read code first? Start from
[`sdk/python/examples/echo`](sdk/python/examples/echo) (the smallest complete
brain) or [`demos/travel/backend`](demos/travel/backend) (a fuller
one), and [Connections and the handshake](docs/src/content/docs/build/connect.md)
for the browser side.

## Use Voqalize from your coding agent

The Voqalize plugin for coding agents lives in its own repo,
[github.com/voqalize/plugin](https://github.com/voqalize/plugin), which every
install below uses (this repo keeps only a root `.claude-plugin/marketplace.json`
pointing at it, for installs made from `voqalize/voqalize`). It gives your
agent the Voqalize skills (the playbooks and the Stage skills) and connects the Voqalize MCP server at
`https://app.voqalize.com/mcp/`. You sign in to Voqalize in your browser;
there is no API key.

The full guide, with how to check each install worked, is
[Use Voqalize from your coding agent](https://docs.voqalize.com/build/coding-agent/).

**Claude Code.** Install the plugin, then run `/mcp`, choose
`plugin:voqalize:voqalize` and choose Authenticate. `claude mcp list` shows
it as `plugin:voqalize:voqalize`:

```
/plugin marketplace add voqalize/plugin
/plugin install voqalize@voqalize
```

Run `/voqalize:build-voice-agent` in your project, or
`/voqalize:build-voice-agent voice-sales` to start from a playbook.

**Claude (web, desktop, mobile).** Add the Voqalize connector from Claude's
connector directory:
[Voqalize in Claude](https://claude.ai/plugins/id/plugin_01Cu4PLAYiLXpz8fBoYo693f).

**Codex.** Add the server, sign in, then install the skills in your project.
Run `codex mcp list` to check it is there:

```sh
codex mcp add voqalize --url https://app.voqalize.com/mcp/
codex mcp login voqalize
npx skills add voqalize/plugin -a codex
```

Or install the plugin, then type `/mcp` in Codex to sign in:

```sh
codex plugin marketplace add voqalize/plugin
codex plugin add voqalize@voqalize
```

**Cursor.** Add the server to `~/.cursor/mcp.json` (on Windows,
`%USERPROFILE%\.cursor\mcp.json`), save the file and restart Cursor, or use the
[Add to Cursor link](https://docs.voqalize.com/build/coding-agent/#cursor):

```json
{"mcpServers": {"voqalize": {
  "url": "https://app.voqalize.com/mcp/"
}}}
```

Install the skills with `npx skills add voqalize/plugin -a cursor`. To
sign in, open Customize in the sidebar, click MCPs, find voqalize and follow the
sign-in prompt.

**Windsurf** (now Devin Desktop). Add the server to
`~/.config/devin/mcp_config.json` (on Windows,
`%APPDATA%\devin\mcp_config.json`):

```json
{"mcpServers": {"voqalize": {
  "url": "https://app.voqalize.com/mcp/"
}}}
```

Install the skills with `npx skills add voqalize/plugin`; when it asks
which agent, choose Windsurf (or Devin). To sign in, open Customize in the
agent sidebar, click MCPs, find voqalize under This
computer and click Authenticate, or run `devin mcp login voqalize` in the
Devin CLI.

**Antigravity.** Add the server to `~/.gemini/config/mcp_config.json` (on
Windows, `%USERPROFILE%\.gemini\config\mcp_config.json`), then install the
skills:

```json
{"mcpServers": {"voqalize": {
  "serverUrl": "https://app.voqalize.com/mcp/"
}}}
```

```sh
npx skills add voqalize/plugin -a antigravity
```

To sign in, in the app open Plugins, then Installed, and click Authenticate
next to voqalize under MCP Servers; sign in, copy the code, paste it and click
Submit. Never send that code to anyone, because it gives access to your
account. In the CLI, run `/mcp`, choose voqalize, then Authenticate.

**Gemini CLI.** Install the extension, then run `/mcp auth voqalize` in a
session to sign in:

```sh
gemini extensions install https://github.com/voqalize/plugin
```

Installed it from `voqalize/voqalize` before? Run
`gemini extensions uninstall voqalize`, then the install line above.

**GitHub Copilot.** In Copilot CLI, the same marketplace works:

```sh
copilot plugin marketplace add voqalize/plugin
copilot plugin install voqalize@voqalize
```

In VS Code with GitHub Copilot, add the server, then install the skills in
your project. VS Code asks you to sign in when it first starts the server.

```sh
code --add-mcp '{"name":"voqalize","type":"http","url":"https://app.voqalize.com/mcp/"}'
npx skills add voqalize/plugin -a github-copilot
```

On Windows, add the server with `MCP: Add Server` in VS Code's Command Palette
instead: PowerShell can strip the quotes from the `code --add-mcp` line.

**opencode.** Add the server, sign in, then install the skills in your
project:

```sh
opencode mcp add voqalize --url https://app.voqalize.com/mcp/
opencode mcp auth voqalize
npx skills add voqalize/plugin -a opencode
```

**Any other agent.** Add a remote MCP server named `voqalize` at
`https://app.voqalize.com/mcp/` (streamable HTTP, OAuth sign-in), then install
the skills:

```sh
npx skills add voqalize/plugin
```

Installed the skills from `voqalize/voqalize` before January 2027? Run your
`npx skills add voqalize/plugin ...` line again: the skills now come from
voqalize/plugin, and that repository no longer has them.

**Try the development version.** It may change without notice. Add `#dev` to
the marketplace and skills commands, and `--ref dev` to the Gemini CLI command:

```
/plugin marketplace add voqalize/plugin#dev
npx skills add voqalize/plugin#dev
gemini extensions install https://github.com/voqalize/plugin --ref dev
```

### Install the SDK

The plugin does not install anything. Your brain uses the Python SDK
`voqalize-agent-sdk`, and your web page uses `@voqalize/client-transport` (and
`@voqalize/stage` if you add Stage). Install them yourself, at these exact
versions and checksums.

Python: save this as `requirements-voqalize.txt`. Each `--hash` is the PyPI
SHA-256 of one file of 0.19.0 (the wheel, then the source archive).

```
voqalize-agent-sdk==0.19.0 \
    --hash=sha256:4b82942ca4a460068d83f77b41bc692b783ecadf56be27287da05e6a24a81adf \
    --hash=sha256:00bf991b3cf14ffc8da9c97c4bf9a22602ce843b5ef4d1a4ec128b5e6445fea1
```

Then install it in two steps, with pip or with uv. The first installs only the
SDK's own file, checked against those hashes; `--no-deps` keeps hash-checking
mode from asking for a hash for every dependency:

```sh
pip install --no-deps --require-hashes -r requirements-voqalize.txt
uv pip install --no-deps --require-hashes -r requirements-voqalize.txt
```

The second installs the SDK's dependencies. The SDK itself is already installed
at 0.19.0, so it is not fetched again:

```sh
pip install voqalize-agent-sdk==0.19.0
uv pip install voqalize-agent-sdk==0.19.0
```

The hashes pin the SDK only. Its dependencies are resolved from its own version
ranges when you install, not fixed here; pin them in your own lock file if you
need them fixed too.

Browser:

```sh
npm install --save-exact @voqalize/client-transport@0.6.0 @voqalize/stage@0.2.0
```

Your lockfile must then show these `integrity` values:

| Package | Integrity (sha512) |
|---|---|
| `@voqalize/client-transport@0.6.0` | `sha512-zH7L4JGh1TULPu4+Uc5Jyfj7LNDjPOg5X2GKRfd0Tm3iUawzCgya+Q+ZsQd9HUroyFErP3oOzLFh6HEMTYMn0w==` |
| `@voqalize/stage@0.2.0` | `sha512-J9h6Hw7Xl85X2HmhQ2kWFU8qbpvyNMPufQdLblRlLPlw++IaEX7q597l8ADYbtLHZFNmLVA4Jo3YOCdvZyDifg==` |

To check against the registry, run `npm view @voqalize/client-transport@0.6.0 dist.integrity`
and `npm view @voqalize/stage@0.2.0 dist.integrity`. Their dependencies are
resolved when you install.

## The shape of a Voqalize app

A brain is a single WebSocket URL. Voqalize dials `{brain_url}?session_id={session_id}`,
one connection per session, opened when a call starts and torn down when it ends.
Where that URL points is up to you:

- **Your own inbound server** — you expose one authenticated WebSocket route
  (the same way you already run REST APIs). This is the path to build toward.
- **A Cortex relay** — for brains that can't accept inbound connections
  (serverless, laptops behind NAT, egress-only networks): your brain dials *out*.

Same brain code either way; you only pick who dials whom.

## Layout & tooling

A polyglot monorepo, split by toolchain:

- **Python** (`sdk/python`, `demos`) — one `uv` workspace; the demos'
  shared backend depends on the SDK by path.
- **JS/TS** (`docs`) — one `pnpm` workspace, one member. Each demo UI
  (`demos/<name>/frontend`) is a self-contained app *outside* the workspace, built
  standalone.
- **proto** (`proto/`) — `buf`; regenerates the Python stub the SDK consumes.

## License

[Apache License 2.0](LICENSE).
