---
title: Operate
description: When users click join and nothing happens, call get_session_health first; then read a call back by session_id, check usage and limits, and work the production checklist.
---

When users click join and nothing happens, call the `get_session_health` MCP
tool first: it counts failed joins over a window and names who was stuck, before
any log exists. Every other read starts from a `session_id`, the same string in
your connect response, in the URL Voqalize dials your brain at, and in your
brain's logs.

**Something is wrong now**
- [Health first](/rules/health-first/) — When users click join and nothing happens, call get_session_health before reading any log; it counts failed joins, shows them by hour and names the callers who never got in
- [Troubleshooting](/operate/troubleshooting/) — Find the symptom, check the cause, apply the fix; rows cover sessions that will not start, every end_reason, a silent agent, wrong words or language, and a screen that does not move
- [Reading a call back](/operate/reading-a-call/) — Read a call back by session_id: get_session_health if nobody connected, then the call record for what happened, the logs for why, and the events for how far it got

**Before and after launch**
- [Going to production](/operate/production/) — Work this checklist before real users arrive: keys, an inbound route with redial on, a sized host, tests in text, consent for recording, the one-hour cap and what to read each day
- [Usage and limits](/operate/usage/) — get_usage counts sessions and duration per month; the limits the code enforces are the plan's number of agents, the one-hour session, 120 MCP calls a minute and the metadata bounds; a wide created-to-started gap means a broken embed
- [Recordings](/operate/recordings/) — Recording is off unless the agent's default or the connect config.record turns it on, and a publishable key cannot turn it on; there is one file per role, played on the session's page in the console and downloaded by your server with the public API
- [Copy recordings to your storage](/operate/copy-recordings/) — A background job copies a session's recordings with the public API; it polls recording_status with backoff, downloads each content_url with resume, checks size and crc32c, then stores the file. One complete Python sample

**Reference**
- [Voqalize public API](/reference/public-api/) — A REST API at https://app.voqalize.com/v1 that your server calls with an sk_ key; today it lists a session's recordings and downloads each file. Auth, rate limit, errors, every endpoint, calls in curl, Python, Node and Go
- [MCP server](/reference/mcp/) — The hosted MCP endpoint your coding agent uses to create an agent, mint keys, set its brain URL and read back sessions, call records, logs and usage. Every tool, with signatures, and what moved to the console.
- [Error codes](/reference/errors/) — Each error code on the wire and whether the call survives it, the exceptions the SDK raises, the refusals at sessions.connect, and the lines your user hears when your brain fails
- [Status and support](/overview/status/) — What Voqalize fits and does not do today, the current SDK, client and avatar versions, the clients and platforms supported, where the brain runs, the region and what is stored
