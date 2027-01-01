---
title: Build an agent
description: Write the brain, test it, deploy it, create the agent, then connect your page; each step is one page below.
---

Write the brain, test it, deploy it, create the agent, connect your page: that
is the order. The [Quickstart](/build/quickstart/) runs all of it once in ten
minutes, and [How Voqalize works](/how-it-works/) says which part is yours.
Read [the rules](/rules/) before the brain pages: each is something that failed
in production.

**Build the brain**
- [Build an agent from your codebase](/build/from-your-code/) — Connect the Voqalize MCP server to the coding assistant in your repository and give it one prompt; it reads your code, asks you to choose hosted or self-hosted, builds the agent and ends with a test call on localhost
- [Write the brain](/build/brain/) — A brain is a Brain subclass whose on_user_message yields speech and screen actions; its pages cover speaking, actions, tools, context and the history the user heard
- [Test the brain](/build/testing/) — Test a brain without a microphone: the SDK drives it over the real wire in text, you assert on what it said, heard and sent the model, and the conformance suite runs in CI
- [Write the brain in Go](/build/go-sdk/) — The Go SDK, voqalize-go, runs a brain on a little over a third of the CPU that Python needs per call and starts in milliseconds; choose it when you host many live calls at once
- [Write the brain in Node.js](/build/node-sdk/) — The Node.js SDK, @voqalize/agent-sdk, runs a brain in TypeScript or JavaScript with the same callbacks, tools and Stage as the Python SDK; choose it when your backend or your team is already in Node
- [Use another agent framework](/build/existing-agent/) — Give an existing agent a voice by calling its streamed runner from on_user_message; history must be what the user heard, and tools must return in 20 ms
- [Designing for voice](/design/) — Voice points and the screen holds the detail; speech has no scrollback and can be interrupted, so design for that. The long argument behind the one-line rules at /rules/

**Ship it**
- [Deploy the brain](/build/hosting/) — In production, expose one inbound wss:// route that Voqalize dials; from a laptop or an outbound-only host, dial out to Cortex instead. The brain code is the same either way
- [Keys and authentication](/build/keys/) — Use an sk_ key on your server and for the brain's Cortex connection; use a pk_ key only on a public page, locked to origins. Each names one agent and never expires
- [Connect your app](/build/connect/) — Start a session with one sessions.connect request from your server (sk_) or your page (pk_), then pass the response, unchanged, to the client's connect
- [Client libraries](/build/client/) — In the browser, install `@pipecat-ai/client-js` and `@voqalize/client-transport`, which bundles the WebRTC transport and owns the microphone, camera and audio
- [Android and Flutter apps](/build/mobile/) — Android and Flutter apps call a Voqalize agent with one VoqalizeClient, from a session your backend starts with an sk_ key; iOS is not supported yet
- [Use Voqalize from your coding agent](/build/coding-agent/) — Install the Voqalize MCP server and skills in your coding agent (Claude Code, Claude, Codex, Cursor, Windsurf, Antigravity, Gemini CLI, GitHub Copilot, opencode or any other), sign in, and ask it to build a voice agent from your code

**Add capabilities**
- [Voice and language](/build/voice-and-language/) — Voice, language and turn-taking are set per session, always on both legs: at connect or from the brain with Config. Switch mid-call, listen for a caller who mixes languages, tune patience, idle and ack
- [Stage](/build/stage/) — Stage lets the agent act on a page as it speaks: declare moves once in a Stage Spec, and cues in the reply fire as the voice reaches their words, each ringed and answered with one result
- [The avatar](/build/avatar/) — An animated character drawn in the user's browser and lip-synced to the agent from the session's own data channel; one package and your client add it, and a strict CSP must allow wasm-unsafe-eval
- [Camera and screen](/build/video/) — A recorded session can carry the user's camera and screen; turn each lane on with enableCam and enableScreenShare, and read the files back on the audio's timeline

This section builds a self-hosted agent: your server runs the brain. For an agent whose brain Voqalize runs, see [hosted agents](/hosted/).
