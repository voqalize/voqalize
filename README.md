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

> `voqalize-agent-sdk` 0.18.0 is published on PyPI with the `Brain`,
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

> The Go SDK was removed while the Python surface is moving fast, and will
> return once it stabilizes. The wire itself stays language-neutral —
> [`proto/`](proto/) is the contract a future Go (or any other language) SDK
> would build against, and [the wire](docs/src/content/docs/reference/wire.md)
> documents it in full.

## Getting started

The fastest on-ramp is the **hosted MCP server**. Connect it
(`claude mcp add --transport http voqalize https://app.voqalize.com/mcp/`) and your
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

The Voqalize plugin for coding agents lives in
[`plugins/voqalize/`](plugins/voqalize/). It gives your agent nine skills (the
Voqalize playbooks and the Stage skills) and connects the Voqalize MCP server
at `https://app.voqalize.com/mcp/`. The server asks you to sign in on first
use. Every install comes from the `prod` branch, the released plugin; `main`
is development.

In Claude Code:

```
/plugin marketplace add voqalize/voqalize#prod
/plugin install voqalize@voqalize
```

Then run `/mcp` and sign in to `voqalize`. Run `/voqalize:build-voice-agent` in
your project, or `/voqalize:build-voice-agent voice-sales` to start from a
playbook.

In Codex, the same marketplace works. Codex lists the server as not logged in
until you sign in on first use.

```sh
codex plugin marketplace add voqalize/voqalize --ref prod
codex plugin add voqalize@voqalize
```

In Gemini CLI, install the extension from `prod`, then run `/mcp auth voqalize`
in a session to sign in:

```sh
gemini extensions install https://github.com/voqalize/voqalize --ref prod
```

Keep `--ref prod`: without it, Gemini CLI installs this repository's latest
GitHub release, which is a Python SDK release and not the plugin.

In GitHub Copilot CLI, the same marketplace works:

```sh
copilot plugin marketplace add voqalize/voqalize#prod
copilot plugin install voqalize@voqalize
```

In VS Code with GitHub Copilot, add the server, then install the skills in
your project. VS Code asks you to sign in when it first starts the server.

```sh
code --add-mcp '{"name":"voqalize","type":"http","url":"https://app.voqalize.com/mcp/"}'
npx skills add voqalize/voqalize#prod -a github-copilot
```

In opencode, add the server, sign in, then install the skills in your project:

```sh
opencode mcp add voqalize --url https://app.voqalize.com/mcp/
opencode mcp auth voqalize
npx skills add voqalize/voqalize#prod -a opencode
```

In Antigravity, add the server to its MCP config (`mcp_config.json`) through
`mcp-remote`, then install the skills in your project:

```json
{
  "mcpServers": {
    "voqalize": {
      "command": "npx",
      "args": ["-y", "mcp-remote", "https://app.voqalize.com/mcp/"]
    }
  }
}
```

```sh
npx skills add voqalize/voqalize#prod -a antigravity
```

Cursor support is coming soon.

For other coding agents, install the skills with:

```sh
npx skills add voqalize/voqalize#prod
```

Any other MCP client can connect the server directly. It speaks HTTP at
`https://app.voqalize.com/mcp/`.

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
