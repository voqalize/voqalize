---
title: Status and support
description: What Voqalize fits and does not do today, the current SDK, client and avatar versions, the clients and platforms supported, where the brain runs, the region and what is stored.
---

Voqalize runs the voice for an app that has a screen and users, in India only, and
this page says what else is available today. PyPI's
[`voqalize-agent-sdk`](https://pypi.org/project/voqalize-agent-sdk/) page and the
`@voqalize/client-transport`
[CHANGELOG](https://github.com/voqalize/voqalize-client-transport/blob/main/CHANGELOG.md)
are the upstream records for the SDK surfaces.

## What Voqalize fits

Voqalize fits an app that already has a screen and users, and wants them to talk
to an agent that acts on that screen: a store, a bank's support flow, a booking
form, an internal console. You keep the agent's logic, model and data in your own
backend; Voqalize runs the voice. [Examples](/overview/examples/) shows the
patterns.

Today it does not place or answer phone (PSTN) calls, it does not host your
agent's model, and it runs in India only.

## Brain SDKs

The published Python SDK is `voqalize-agent-sdk==0.18.0`, for Python 3.12 or
later. Pin the version you build against: releases before 1.0 may change the
brain API.

| Extra | Brain it ships |
|---|---|
| `gemini` | `GeminiBrain` (recommended), and `GeminiInteractionsBrain` (experimental; see [the shipped adapters](/reference/brain/#the-shipped-adapters)) |
| `openai` | `OpenAIBrain` |
| `litellm` | `LiteLLMBrain` |

The published Go SDK is `github.com/voqalize/voqalize-go` v0.4.0, for Go 1.26 or
later. It matches the Python SDK 0.18.0 and ships `GeminiBrain` and `OpenAIBrain`.
Choose it to host many live calls on less CPU:
[Write the brain in Go](/build/go-sdk/).

The published Node.js SDK is `@voqalize/agent-sdk` 0.1.0, for Node.js 26.15.1 or
later. It matches the Python SDK 0.19.0 and ships `GeminiBrain` and `OpenAIBrain`.
Choose it when your backend or your team is already in Node:
[Write the brain in Node.js](/build/node-sdk/).

Another framework or language connects through the published protobuf
[wire](/reference/wire/), checked by the conformance harness.
[Use another agent framework](/build/existing-agent/) shows how.

## App clients

The page side is your client on `@voqalize/client-transport@0.5.0`, which
handles the media. See [Client libraries](/build/client/). The talking-head
avatar is `@voqalize/avatar@0.9.5` on npm; see [The avatar](/build/avatar/).

| Environment | Client | Voqalize example |
|---|---|---|
| Web | `@pipecat-ai/client-js` with `@voqalize/client-transport` | Yes |
| React web app | `@pipecat-ai/client-react` with `@voqalize/client-transport` | Yes |

### Mobile apps

| Environment | Client | Voqalize example |
|---|---|---|
| Native Android | `com.voqalize:voqalize-android` | Yes |
| Flutter on Android | `voqalize` | Yes |
| Flutter on iOS, native iOS | Not yet | No |
| React Native | Not yet | No |

A native app starts sessions from your backend with an `sk_` key, because a
`pk_` key works only from a browser page
([Android and Flutter apps](/build/mobile/)).

## Where the brain runs

Both connections are supported and run the same brain code. An inbound
WebSocket route in your app is the production default. The outbound
[Cortex](/how-it-works/#glossary) relay is the local-development default, and
suits serverless and egress-only networks. See
[Deploy the brain](/build/hosting/).

## Region and limits

There is one Voqalize environment, `app.voqalize.com`, and you use it for local
development and testing as well as for production.

Sessions are processed and stored in India today. A United States region is
planned and cannot be selected yet.

A session lasts at most one hour. Every other limit, and what happens at it, is
in [Usage and limits](/operate/usage/#limits).

## What Voqalize stores

| Data | Stored by Voqalize |
|---|---|
| Session record and `init` | Yes |
| Lifecycle and wire events | Yes |
| Transcripts | Yes, as part of the wire-event record |
| Voqalize logs | Yes |
| Audio, and camera and screen video | Only when the session records; video only for a lane the page turned on |
| Your brain's model history and logs | No; they stay in your environment |

Logs are kept according to our data policy. Send identifiers rather than
personal data in `init`, and resolve them against your own store.

## Pricing and support

Pricing, plans and support commitments are on the
[pricing page](https://voqalize.com/pricing). Your brain's model usage stays on
your own model-provider account.

## Read next

- [Build an agent](/build/): every step, in order.
- [Quickstart](/build/quickstart/): hear your first agent.
- [Going to production](/operate/production/): the checklist before launch.
