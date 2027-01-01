---
title: Voqalize
description: Voqalize puts an agent in your app that users talk to. You write its brain, one WebSocket endpoint that turns each user turn into speech and screen actions, and Voqalize runs the rest of the conversation.
template: splash
head:
  - tag: title
    content: Voqalize — voice mode for your app
hero:
  tagline: Voice mode for your app. Users talk to your agent; it answers and acts on the screen beside them. You write its brain, and Voqalize runs the conversation.
  actions:
    - text: Quickstart
      link: /build/quickstart/
      icon: right-arrow
      variant: primary
    - text: How Voqalize works
      link: /how-it-works/
      icon: open-book
      variant: minimal
    - text: Rules for a voice brain
      link: /rules/
      icon: open-book
      variant: minimal
    - text: View on GitHub
      link: https://github.com/voqalize/voqalize
      icon: external
      variant: minimal
---

Voqalize puts an agent in your web or mobile app that users talk to. Every
agent has a **brain**: one WebSocket endpoint that receives each finished user
turn as text and returns what to say and what to show on screen. You write it on
our Python, [Go](/build/go-sdk/) or [Node.js](/build/node-sdk/) SDK, with your own model,
prompts, tools and data. Voqalize runs everything between the microphone and that text.

## Who does what

| | You write | Voqalize runs |
|---|---|---|
| **Your server** | The brain: prompts, model, tools, data, and what the user may commit | The connection that dials the brain, one per session |
| **Your page** | One request for the connect params, then your client on [`@voqalize/client-transport`](/build/client/) | WebRTC to the browser, and the data channel that carries actions and transcripts |
| **Between them** | Nothing | Listening, speaking, turn-taking, interruption, acknowledgements, the avatar and recording |

Your code never touches audio, and Voqalize never sees your model credentials.

## Start here

- [Use Voqalize from your coding agent](/build/coding-agent/) — Install the Voqalize MCP server and skills in your coding agent (Claude Code, Claude, Codex, Cursor, Windsurf, Antigravity, Gemini CLI, GitHub Copilot, opencode or any other), sign in, and ask it to build a voice agent from your code
- [How Voqalize works](/how-it-works/) — Every agent has a brain you write — one WebSocket endpoint that gets each user turn as text and streams back speech and screen actions — and Voqalize runs the rest of the conversation
- [Quickstart](/build/quickstart/) — Hear an agent you wrote in about ten minutes. Write a brain in one Python file, create an agent, run the brain on your laptop with no tunnel, and talk to it in the console Playground. Then put it in your page
- [Build an agent from your codebase](/build/from-your-code/) — Connect the Voqalize MCP server to the coding assistant in your repository and give it one prompt; it reads your code, asks you to choose hosted or self-hosted, builds the agent and ends with a test call on localhost
- [Rules for a voice brain](/rules/) — What production taught us about voice brains, one line per rule. Read it before you write a prompt or a tool; each line links to the rule, why it exists and how to apply it
- [Examples](/overview/examples/) — Every demo, grouped by the pattern it shows (screen actions, Stage, background work, init, rules in code, forms, multilingual, the avatar), each with a live link and its Python brain source

## Then

- [Build an agent](/build/) — Write the brain, test it, deploy it, create the agent, then connect your page; each step is one page below
- [Designing for voice](/design/) — Voice points and the screen holds the detail; speech has no scrollback and can be interrupted, so design for that. The long argument behind the one-line rules at /rules/
- [Add capabilities](/build/voice-and-language/) — Voice, language and turn-taking are set per session, always on both legs: at connect or from the brain with Config. Switch mid-call, listen for a caller who mixes languages, tune patience, idle and ack
- [Operate](/operate/) — When users click join and nothing happens, call get_session_health first; then read a call back by session_id, check usage and limits, and work the production checklist
- [Reference](/reference/) — Look up signatures, frame fields, codes, catalog values and tools; each line below names the contract and what it settles
- [Status and support](/overview/status/) — What Voqalize fits and does not do today, the current SDK, client and avatar versions, the clients and platforms supported, where the brain runs, the region and what is stored

## Hosted agents

- [Hosted agents](/hosted/) — A hosted agent is a voice agent whose brain Voqalize runs from a knowledge base your coding agent writes and uploads, from your app's code or your public website, installed with one script tag; this chapter is self-contained
