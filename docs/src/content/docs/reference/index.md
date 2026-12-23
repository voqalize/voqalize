---
title: API and protocol reference
description: Look up signatures, frame fields, codes, catalog values and tools; each line below names the contract and what it settles.
---

Look up exact signatures, fields, codes and tools here. For guidance on building,
start with [Build an agent](/build/) or [Troubleshooting](/operate/troubleshooting/).

**The brain and the wire**
- [Brain API](/reference/brain/) — Every Brain callback and Session method in voqalize-agent-sdk 0.18.0, with signatures: only on_user_message is required, and it and on_user_idle are the generators
- [The wire](/reference/wire/) — One WebSocket per session carries protobuf envelopes between Voqalize and your brain; every message, in the order a call uses them, with the tables at the end
- [RTVI messages](/reference/rtvi/) — Only whitelisted RTVI message types cross between your brain and your page, verbatim; everything else is dropped, and that exclusion is the security property

**Values and errors**
- [Voice, language and character catalog](/reference/catalog/) — Every voice, recognizer language and model, avatar character and turn-taking default a session accepts, live at GET /api/v1/catalog.get; read it there rather than from a copy
- [Error codes](/reference/errors/) — Each error code on the wire and whether the call survives it, the exceptions the SDK raises, the refusals at sessions.connect, and the lines your user hears when your brain fails

**Platform**
- [Voqalize public API](/reference/public-api/) — A REST API at https://app.voqalize.com/v1 that your server calls with an sk_ key; today it lists a session's recordings and downloads each file. Auth, rate limit, errors, every endpoint, calls in curl, Python, Node and Go
- [HTTP API](/reference/http-api/) — sessions.connect starts a session with an API key, and catalog.get is public; reading recordings is the public API, and management is on the MCP server
- [MCP server](/reference/mcp/) — The hosted MCP endpoint your coding agent uses to create an agent, mint keys, set its brain URL and read back sessions, call records, logs and usage. Every tool, with signatures, and what moved to the console.
- [Retired names](/reference/retired-names/) — On 2026-12-21 managed and custom agents became hosted and self-hosted agents; every retired word, tool, type value, error code and URL beside its replacement
