---
title: Hosted agent limits
description: Every bound on hosted agents, studies, uploads, drafts, knowledge, settings and preview invites, and what happens past it.
---

These are the bounds on hosted agents: each limit, where it applies and what
happens past it. The page that explains the feature is linked from each group.

## Agents and keys

| Limit | Value | Past it |
|---|---|---|
| Agents in an organization, hosted and self-hosted together | Set by your plan: 5 on Free, unlimited on paid plans ([Agents per plan](/operate/usage/#agents-per-plan)) | `agent_limit_reached` |
| Hosted agents per primary origin, per organization | One, not counting archived agents | `site_origin_exists`, naming the agent that has it. |
| Previous live key after **Rotate key** or `rotate_live_key` | Works for `grace_hours`: 0 to 168, 24 by default | Refused. |

See [Roll back, roles and the console](/hosted/manage/#replace-the-key).

## Studies

| Limit | Value | Past it |
|---|---|---|
| Studies running at once, per agent | One | `run_in_progress` |
| Quick first read | The home page and up to 10 key pages, within minutes | |
| Self study lifetime | 24 hours from its start | `canceled`, `detail` `expired` |
| Website tools re-checked by one self study (`focus_actions`) | 10 | `invalid_focus_actions` |
| Self study `feedback` | 500 characters | `feedback_too_long` |
| Upload size | 50 MiB | Refused |
| Bundle entries | 2,000 | Refused |
| Screenshots in a bundle | 40, at most 500 KiB each | Refused |
| Uploads per upload URL | One; a refusal issues a new URL | The second `PUT` fails. |
| Grader revision rounds | 3 | Recorded only, never a gate. |
| Study kit link | One hour | Fetch a new one. |

See [Teach it again](/hosted/review/#teach-it-again) and [Self studies](/hosted/self-study/).

## Drafts and knowledge

| Limit | Value | Past it |
|---|---|---|
| Open drafts per agent | One | `draft_exists` |
| Draft lifetime | 7 days from its start | The draft is gone. |
| Operations per `edit_knowledge` call | 50 | Refused |
| Draft size | What a version may hold | `draft_too_large` |
| Fact pages read per edit or check | 20 | The rest are `unchecked` until submit. |
| Draft bundle link | Ten minutes, current revision only | Fetch a new one. |
| What the assistant always knows (`l1`) | 5,500 tokens, estimated as characters ÷ 4 | Refused |
| Deeper topics (`l2`) | 30 | Refused |
| Website tools per agent | 48 | Refused |
| `read_knowledge` page | 12,000 characters by default, 1,000 to 40,000 | Smaller asks are raised to the floor. |

See [Edit the knowledge](/hosted/knowledge/).

## Settings and notes

| Limit | Value |
|---|---|
| `assistant_name` | 40 characters |
| `greeting` setting | 160 characters |
| Greeting set by a page (`data-greeting`, `window.VoqalizeSite`) | 280 characters; a longer one is ignored |
| `voice.instructions`, per language | 500 characters |
| Notes | 50, of at most 300 characters each |

See [Settings](/hosted/settings/) and [Notes](/hosted/knowledge/#notes).

## Previews

| Limit | Value |
|---|---|
| Client invite label | 1 to 80 characters |
| Client invite length | 1 to 90 days, default 14 |
| Client invite voice minutes | 1 to 1000, default 60; checked when a call starts, never cutting one short |
| Member invite | 30 days, no minute budget |
| Preview key | 24 hours, refreshed from the invite until it ends |
| **Try it live** token | 10 minutes, one use |

See [Previews and invites](/hosted/preview/).

## MCP reads

| Limit | Value |
|---|---|
| `list_agents` `limit` | At most 100 |
| Versions per `get_agent` page | 10 |

Calls count towards the MCP server's per-organization rate limit; see
[MCP server](/reference/mcp/#auth-organizations-and-limits).
