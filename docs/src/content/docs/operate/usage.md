---
title: Usage and limits
description: get_usage counts sessions and duration per month; the limits the code enforces are the plan's number of agents, the one-hour session, 120 MCP calls a minute and the metadata bounds; a wide created-to-started gap means a broken embed.
---

`get_usage(organization, period="")` on [the MCP server](/reference/mcp/) returns one
organization's counters for one billing period. `period` is `YYYY-MM` in UTC; empty
means the current month, and a period with no sessions returns zeros.

| Field | What it counts |
|---|---|
| `sessions_created` | Sessions minted by `sessions.connect`. |
| `sessions_started` | Sessions a user connected to. |
| `sessions_completed`, `sessions_failed` | Started sessions that ended cleanly, or on a failure. The rest of `sessions_started` are in progress or were never reported. |
| `duration_secs` | The usage quantity. |
| `agents` | The same numbers per agent, busiest first. |

## How duration is measured

`duration_secs` is Voqalize's own measurement of each session: from the moment
the user connected to the moment the session ended. A session nobody joined
counts zero. Silence inside a session counts, because the session is still
open; a user who stops talking has not ended it. The same span is what a
[recording](/operate/recordings/) runs for, so the counted time is the length of
the audio you can play back.

Your LLM is billed separately by its provider. Plans and rates are on the
[pricing page](https://voqalize.com/pricing).

## The gap that means a broken embed

`sessions_created` minus `sessions_started` is the sessions **nobody joined**.

A few are normal: someone opened the page and left. A wide gap is a broken embed
rather than a broken agent. The usual causes:

- The page mints a session on load instead of on click.
- The `pk_` key's allowed origins reject the page's origin.
- The page's `connect` throws before the transport starts.
- The user's browser never reaches Voqalize: a kiosk or corporate allowlist, or
  an extension, blocks the host in the connect response.

For sessions your server minted with an `sk_`, `get_session_health` gives the
failed joins directly, by hour and by the labels you sent. See
[Health first](/rules/health-first/). `list_sessions` with `state="expired"` shows
the sessions behind the gap, and [Reading a call back](/operate/reading-a-call/)
shows how far each one got.

## Limits

| Limit | Value | What happens |
|---|---|---|
| Agents in an organization | Free: 5. Starter, Growth and Enterprise: unlimited | Creating or restoring one more is refused with `409 agent_limit_reached`. See [Agents per plan](#agents-per-plan). |
| Session length | 1 hour | The session ends with `end_reason` `max_duration`. A session still `active` five minutes past the hour reads `lost`. |
| MCP tool calls | About 120 per minute, per organization | The call fails with the tool error `Too many requests. Slow down and retry.` Back off and call again. |
| API requests, including `sessions.connect` | Rate limited per organization | A `429` `rate_limited` with a `Retry-After` header, in seconds. Wait that long and retry. |
| `metadata` on a session | 10 keys, 256 characters per value | The request is refused. |

Poll with care: read a session when something happened to it, by its
`session_id`, rather than reading every session on a timer.

### Agents per plan

Hosted and self-hosted agents count together. Drafts and paused agents count;
archived agents do not.

At the limit, `create_agent`, `create_hosted_agent`, restoring an archived
agent, and a `start_build_from_code` that would create a draft are refused with
`409 agent_limit_reached`. Archive an agent you no longer need, with
**Archive agent** in its menu in the console, or upgrade your plan.

The agents you already have keep working when you are over the limit, for
example after a move from a paid plan to Free. You cannot add another until you
are back under it.

## Read next

- [Going to production](/operate/production/): the checklist before launch.
- [Reading a call back](/operate/reading-a-call/): the sessions behind the counters.
- [MCP server](/reference/mcp/): `get_usage` and `list_sessions` in full.
