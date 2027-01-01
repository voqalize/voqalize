---
title: Going to production
description: "Work this checklist before real users arrive: keys, an inbound route with redial on, a sized host, tests in text, consent for recording, the one-hour cap and what to read each day."
---

Work down the list before launch. Each line links the page or rule that owns it.

## Keys and access

- [ ] **Start sessions from your server with an `sk_` key.** Use a `pk_` only on
  a public page, and never in a native app, which sends no `Origin`.
  [Connect your app](/build/connect/#choose-who-makes-the-request)
- [ ] **List every production origin on each `pk_`**, and only those.
  [Keys and authentication](/build/keys/#publishable-keys-pk_)
- [ ] **Know how you will rotate a key**: mint, redeploy, then revoke the old
  one. Practise it once. [Rotating a key](/build/keys/#rotating-a-key)
- [ ] **Grant members the narrowest role** on the console's Team page.
  [MCP server](/reference/mcp/#members)

## The brain

- [ ] **Serve an inbound `wss://` route** behind your TLS and load balancer, and
  set it as the agent's `brain_url`. Use Cortex in production only for
  serverless or egress-only brains. [Deploy the brain](/build/hosting/)
- [ ] **Turn redial on before you redeploy.** Without it, a deploy of your brain
  ends every live call. [Redial](/rules/redial/)
- [ ] **Size the host for your concurrency.** A burst of `brain_disconnected`
  on one agent means your brain died first, usually out of memory.
  [Size your brain's host](/rules/size-the-host/)
- [ ] **Verify the brain-connection token**, which `run_session` does by
  default. Never set `allow_unverified=True` outside local development.
  [The brain-connection token](/build/hosting/#the-brain-connection-token)
- [ ] **Pin exact versions** of `voqalize-agent-sdk`, `voqalize-go` or
  `@voqalize/agent-sdk` on your server and `@voqalize/client-transport` in your page.
  [Versions](/build/client/#versions)
- [ ] **Handle `on_error`**, and log `overload` so you know when a queue is
  shedding frames. [Error codes](/reference/errors/#overload)
- [ ] **Run the conformance suite in CI**, plus your own scenarios in text, so a
  broken turn fails a build rather than a session.
  [Test in text, then dial](/rules/test-in-text/) ·
  [Test the brain](/build/testing/#the-built-in-conformance-suite)
- [ ] **Keep secrets away from the model.** Users type sign-ins and spoken
  digits; withhold them before the model sees them.
  [The model never hears a secret](/rules/no-secrets-to-the-model/)

## Data and consent

- [ ] **Decide `record` from the user's consent**, per session, on your server.
  [Recordings](/operate/recordings/)
- [ ] **Send identifiers, not personal data, in `init`**: it is stored on the
  session. [Context and history](/build/brain/context/#sessioninit-send-identifiers-not-personal-data)
- [ ] **Check the region fits your obligations.** Sessions are processed and
  stored in India today.
  [Status and support](/overview/status/#region-and-limits)

## Limits

- [ ] **Plan for the one-hour session cap**: a session ends with `max_duration`
  at the hour. [Usage and limits](/operate/usage/#limits)
- [ ] **Know that a live call cannot be stopped from outside it.** Archiving the
  agent or revoking its key refuses *new* sessions; calls already connected run
  until the caller or your brain ends them, or the hour cap does. To end one
  yourself, close the brain's socket for that session.
- [ ] **Check your plan's number of agents.** Drafts and paused agents count,
  archived ones do not. [Agents per plan](/operate/usage/#agents-per-plan)
- [ ] **Stay inside the API and MCP rate limits** when you poll: read a session
  when something happened to it. [Usage and limits](/operate/usage/#limits)

## After launch

- [ ] **Watch for failed joins.** Voqalize offers no alerting product, so poll
  from your own scheduler: `get_session_health` each hour for `joins_failed`,
  `failed_share` and `stuck_callers`, and `get_usage` each day for the gap
  between `sessions_created` and `sessions_started`. A wide gap is a broken embed.
  [Health first](/rules/health-first/) ·
  [Usage and limits](/operate/usage/#the-gap-that-means-a-broken-embed)
- [ ] **Read a sample of sessions back** each week, the call record first,
  including `never_spoken` units and gaps.
  [Reading a call back](/operate/reading-a-call/)
- [ ] **Log the `session_id` on your side** with `configure_logging` or your own
  loguru format, so both halves of a session join.
  [Reading a call back](/operate/reading-a-call/#your-half-is-still-yours)

## Read next

- [Troubleshooting](/operate/troubleshooting/): when something goes wrong anyway.
- [Usage and limits](/operate/usage/): what is counted.
- [Status and support](/overview/status/): region, versions and support.
