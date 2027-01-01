---
title: Build the brain
description: A brain is a Brain subclass whose on_user_message yields speech and screen actions; its pages cover speaking, actions, tools, context and the history the user heard.
---

A brain is the code that decides what your agent says and shows. You subclass
`Brain`, implement `on_user_message`, and yield speech; everything else is a
callback you add when you need it, or a method on `session`. Read
[the rules](/rules/) before you write a prompt or a tool: each one is a mistake
a brain has already shipped.

```python
from voqalize.sdk import Brain, SpeechChunk, SpeechEnd, SpeechStart


class Concierge(Brain):
    async def greet(self, session):
        return "Hi, I'm the concierge. What can I do for you?"

    async def on_user_message(self, session, msg):
        yield SpeechStart()
        yield SpeechChunk("You said: " + msg.text)
        yield SpeechEnd()
```

That brain runs. The [Quickstart](/build/quickstart/) takes a call with it.
Every callback and its signature is in the [Brain API](/reference/brain/). These
pages show Python; the [Go](/build/go-sdk/) and [Node.js](/build/node-sdk/) SDKs have
the same callbacks, each with a table of what each name becomes.

**The brain pages**

- [Speaking](/build/brain/speaking/) — Yield SpeechStart, SpeechChunk and SpeechEnd and Voqalize speaks while you generate; it acknowledges the turn for you, so open on the answer
- [Actions](/build/brain/actions/) — An action is a pydantic model your page renders and nobody speaks; call session.dispatch from any callback, and keep each one to one row and one change
- [Tools](/build/brain/tools/) — A tool is an async method on your brain that must return within 20 ms; say a line with the call, mark the reads the model needs now, and prefetch the rest
- [Context and history](/build/brain/context/) — The user's clicks reach the brain as typed app events at on_rtvi; send the act, not the screen, and put ids, not personal data, in session.init
- [Transcripts and heard truth](/build/brain/transcripts/) — Write fin.heard from on_finalize into history, never what you generated; a unit nobody heard leaves history, and a user turn left with no reply joins the next one
- [TypeScript types](/build/brain/typescript/) — Generate TypeScript for your Action and AppEvent classes with `voqalize types`, so the browser half is derived, not copied, and an unhandled action fails the build

**Around the brain**

- [Test the brain](/build/testing/) — Test a brain without a microphone: the SDK drives it over the real wire in text, you assert on what it said, heard and sent the model, and the conformance suite runs in CI
- [Write the brain in Go](/build/go-sdk/) — The Go SDK, voqalize-go, runs a brain on a little over a third of the CPU that Python needs per call and starts in milliseconds; choose it when you host many live calls at once
- [Write the brain in Node.js](/build/node-sdk/) — The Node.js SDK, @voqalize/agent-sdk, runs a brain in TypeScript or JavaScript with the same callbacks, tools and Stage as the Python SDK; choose it when your backend or your team is already in Node
- [Use another agent framework](/build/existing-agent/) — Give an existing agent a voice by calling its streamed runner from on_user_message; history must be what the user heard, and tools must return in 20 ms
- [Designing for voice](/design/) — Voice points and the screen holds the detail; speech has no scrollback and can be interrupted, so design for that. The long argument behind the one-line rules at /rules/
