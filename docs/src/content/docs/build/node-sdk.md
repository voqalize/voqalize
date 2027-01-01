---
title: Write the brain in Node.js
description: The Node.js SDK, @voqalize/agent-sdk, runs a brain in TypeScript or JavaScript with the same callbacks, tools and Stage as the Python SDK; choose it when your backend or your team is already in Node
---

`@voqalize/agent-sdk` is the Node.js SDK for brains, written in TypeScript. It
speaks the same [wire](/reference/wire/) as the Python SDK and offers the same
callbacks, actions, Stage and test harness, so these docs hold in Node too, apart
from the differences [listed below](#python-names-in-nodejs).

## When to choose Node.js

| Choose | When |
|---|---|
| **Node.js** | Your backend or your team is already in TypeScript, or you want to share the types of actions and events with your page |
| **Python** | You want the shortest path to a first agent, use `LiteLLMBrain`, or build on a Python agent framework |
| **[Go](/build/go-sdk/)** | You host hundreds of live calls and pay for CPU per instance |

Like Python, one Node process runs all its calls on one thread, so code that
computes for long delays every call on it.

## Install

You need Node.js 26.15.1 or later.

```bash
npm init -y && npm pkg set type=module
npm install @voqalize/agent-sdk@0.1.0
```

Pin the version: releases before 1.0 may change the API. The Node SDK has its own
version numbers; 0.1.0 matches `voqalize-agent-sdk` 0.19.0.

## Write the brain

Only `onUserMessage` is required.

```ts
// concierge.ts
import { Brain, SpeechChunk, SpeechEnd, SpeechStart, type Session, type UserMessage } from "@voqalize/agent-sdk";

export class Concierge extends Brain {
  override greet() {
    return "Hi, I'm the concierge. What can I do for you?";
  }

  override async *onUserMessage(_session: Session, msg: UserMessage) {
    yield new SpeechStart();
    yield new SpeechChunk(`You said: ${msg.text}`);
    yield new SpeechEnd();
  }
}
```

Node runs a `.ts` file as it is; there is nothing to compile. Yield a
`SpeechChunk` for each piece your model streams.

## Host it

**In production, serve an inbound route.** `attach` adds the route to the HTTP
server you already run. It reads `session_id`, verifies the [brain-connection
token](/build/hosting/#the-brain-connection-token) and runs one session per
connection.

```ts
// server.ts
import { createServer } from "node:http";
import { attach } from "@voqalize/agent-sdk";
import { Concierge } from "./concierge.ts";

const expectAgent = process.env.VOQALIZE_AGENT_ID;
if (!expectAgent) throw new Error("set VOQALIZE_AGENT_ID to the agent this route serves");

const server = createServer((_request, response) => response.end("ok"));
attach(server, { path: "/voice", brain: () => new Concierge(), expectAgent });
server.listen(8080);
```

Put it behind your TLS and load balancer, and set the agent's `brain_url` to the
public `wss://` address of the route. If you accept the WebSocket yourself, pass
it to `runSession` instead.

**On a laptop, dial out through Cortex.** This needs no tunnel. Get both values
from [`create_agent_credentials`](/build/hosting/#a-brain-that-dials-out).

```ts
// cortex.ts
import { serve } from "@voqalize/agent-sdk";
import { Concierge } from "./concierge.ts";

await serve(() => new Concierge(), {
  version: "0.1.0",
  cortexUrl: process.env.VOQALIZE_CORTEX_URL ?? "",
  apiKey: process.env.VOQALIZE_AGENT_SECRET ?? "",
});
```

Start either one with `node server.ts` or `node cortex.ts`. [Deploy the
brain](/build/hosting/) covers the rest, and it is the same for every language.

## Use a model

`GeminiBrain` and `OpenAIBrain` are Python's: they stream speech, run tools and
keep history as the user heard it. Each needs its provider's package.

```bash
npm install @google/genai zod    # or: openai zod
```

```ts
// model.ts
import { GoogleGenAI } from "@google/genai";
import { defineAction } from "@voqalize/agent-sdk";
import { GeminiBrain, tool } from "@voqalize/agent-sdk/gemini";
import { z } from "zod";

const Booking = z.object({ date: z.string().describe("The day to book, as YYYY-MM-DD") });
// An action: the page receives it as open_booking.
const OpenBooking = defineAction("open_booking", Booking);

// One client for the process: it reuses its connections.
const client = new GoogleGenAI({ apiKey: process.env.GEMINI_API_KEY ?? "", apiVersion: "v1beta" });

export class Concierge extends GeminiBrain {
  constructor() {
    super({ client, systemInstruction: "You are a hotel concierge. Answer in one or two short sentences." });
  }

  override greet() {
    return "Hi, I'm the concierge. What can I do for you?";
  }

  override get tools() {
    return [this.openBooking];
  }

  openBooking = tool({
    name: "open_booking",
    description: "Put the booking form on screen.",
    input: Booking,
    run: ({ date }) => {
      this.session.dispatch(OpenBooking({ date }));
      return "The booking form is on screen.";
    },
  });
}
```

`OpenAIBrain` takes the same tools from `@voqalize/agent-sdk/openai`, and needs a
`model`. Tools keep the [20 ms budget](/rules/tool-budget/), and `needsResultNow:
true` marks one whose result the model must read before it finishes its reply.
There is no `LiteLLMBrain` in Node; extend `VoiceCore` from
`@voqalize/agent-sdk/voice` for another model.

## Test it

`@voqalize/agent-sdk/conformance` is the [same harness](/build/testing/), for any
test runner. It hosts your brain on a real socket and drives it in text:

```ts
// concierge.test.ts
import assert from "node:assert/strict";
import { test } from "node:test";
import { brainServer, generateKeypair, runSuite, ScenarioContext } from "@voqalize/agent-sdk/conformance";
import { Concierge } from "./concierge.ts";

test("the concierge", async () => {
  const { privatePem, publicPem } = generateKeypair();
  await using server = await brainServer(() => new Concierge(), { publicKeys: publicPem, expectAgent: "agent_conformance" });

  // The built-in suite.
  const report = await runSuite(server.url, { privateKeyPem: privatePem });
  assert.ok(report.ok, report.summary());

  // A scenario of your own.
  await using calls = new ScenarioContext(server.url, { privateKeyPem: privatePem });
  const call = await calls.connect();
  await call.startSession();
  const turn = await call.userSays("A table for two");
  assert.match(turn.text, /table for two/);
});
```

Run it with `node --test`. As in Python, the suite skips the scenarios that need
its reference brain. From the command line it is `npx voqalize conformance`.

## Python names in Node.js

These docs show Python. Read them with this table:

| Python | Node.js |
|---|---|
| `class MyBrain(Brain)` | `class MyBrain extends Brain` |
| `greet`, `on_session_start`, `on_session_end` | `greet`, `onSessionStart`, `onSessionEnd` |
| `on_user_idle`, `on_rtvi`, `on_finalize`, `on_error` | `onUserIdle`, `onRtvi`, `onFinalize`, `onError` |
| `yield SpeechStart()`, `SpeechChunk(t)`, `SpeechEnd()` | `yield new SpeechStart()`, `new SpeechChunk(t)`, `new SpeechEnd()` |
| `session.dispatch(action)`, `session.end(reason=…)` | `session.dispatch(action)`, `session.end(reason)` |
| `await session.configure(Config(…))` | `await session.configure({ … })`, a plain object |
| `session.id`, `session.init`, `session.agent_id` | `session.id`, `session.init`, `session.agentId` |
| `class OpenBooking(Action)`, `class QuantitySet(AppEvent)` | `defineAction("open_booking", schema)`, `defineEvent("quantity_set", schema)`, with zod or another Standard Schema library |
| a method with a docstring, `@needs_result_now` | `tool({ name, description, input, run, needsResultNow })` |
| `run_session`, `serve` | `runSession` or `attach`, `serve` |
| `voqalize.sdk.stage` | `@voqalize/agent-sdk/stage` |
| `voqalize types`, `voqalize stage`, `python -m voqalize.conformance` | `npx voqalize types`, `npx voqalize stage`, `npx voqalize conformance` |

**What to watch for when you port a brain:**

- **An interruption does not stop your code.** Python cancels a turn's task at its
  next `await`. In Node, speech stops at once and `turn.signal` aborts, but your
  code goes on. Pass that signal to every model, database and HTTP call (the turn
  is the third argument of `onUserMessage`), and call `signal.throwIfAborted()`
  before you change something after a wait.
- **Give a factory, not a class.** `brain: () => new Concierge()`. It is told
  which agent the call is for: `({ agentId }) => …`. That is null behind Cortex.
- **`expectAgent` is required** wherever a token is checked.
- **A promise that fails with nobody waiting for it ends the process**, and every
  call in it. Give work beside a call to `session.background(promise)`.
- **Send long ids as text.** JavaScript rounds whole numbers above 2^53.
- **Schemas are strict.** `"5"` is not a number unless your schema coerces it.

## Read next

- [Deploy the brain](/build/hosting/): the route, redial and serverless settings.
- [Rules for a voice brain](/rules/): they hold in every language.
- [`voqalize-node` on GitHub](https://github.com/voqalize/voqalize-node): guides,
  source and releases.
