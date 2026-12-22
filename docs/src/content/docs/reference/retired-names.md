---
title: Retired names
description: On 2026-12-21 managed and custom agents became hosted and self-hosted agents; every retired word, tool, type value, error code and URL beside its replacement.
---

Hosted agent was called `managed agent`, and self-hosted agent was called
`custom agent`, until 2026-12-21. The old names are retired; use the new ones.
A prompt, a script or a page written before then may still use them: read each
old name below as its replacement.

| Retired | Use | Where |
|---|---|---|
| `managed agent` | hosted agent | Prose: an agent whose brain Voqalize runs, from a knowledge base your coding agent uploads ([Hosted agents](/hosted/)). |
| `custom agent` | self-hosted agent | Prose: an agent whose brain your server runs, with your own model ([Build an agent](/build/)). |
| `create_managed_agent` | `create_hosted_agent` | MCP tool. The old name is no longer listed, but still answers for one release. |
| `type` `managed` | `type` `hosted` | An agent's record, and the `type` filter of `list_agents`. |
| `type` `custom` | `type` `self_hosted` | An agent's record, and the `type` filter of `list_agents`. |
| `decision.managed`, `decision.custom` | `decision.hosted`, `decision.self_hosted` | The paths `start_build_from_code` returns, with `hosted.available` and `hosted.why_not`. |
| `docs.managed_from_your_code` | `docs.hosted_from_your_code` | The page link `start_build_from_code` returns. |
| `build.path` `managed`, `custom` | `build.path` `hosted`, `self_hosted` | An agent's record, once it is no longer a draft. |
| `agent_brain_managed_by_voqalize` | `agent_brain_hosted_by_voqalize` | Error code: a change to a hosted agent's brain, connection mode or Cortex credentials. |
| `agent_managed` | `agent_hosted` | Error code: `create_api_key` on a hosted agent. |
| `agent_not_managed` | `agent_not_hosted` | Error code: a hosted-agent tool named an agent that is not hosted. |
| `agent_is_managed` | `agent_is_hosted` | Error code. |
| `/managed/…` | `/hosted/…` | These docs. Every old URL redirects to its new one. |

For one release, `list_agents` still accepts `type=managed` and `type=custom` as
filters, and the old type values are still read; every record is written with
the new ones.

Error codes not in this table keep their names, so code that matches on them
keeps working, among them the codes beginning `site_`. One is gone:
`agent_archive_use_pause`, because `archive_agent` now archives a hosted agent too
([Pause or archive](/hosted/manage/#pause-or-archive)).

## Read next

- [Choose hosted or self-hosted](/build/from-your-code/#3-choose-hosted-or-self-hosted): the two kinds side by side.
- [MCP tools for hosted agents](/hosted/mcp/): the tools and error codes of a hosted agent.
