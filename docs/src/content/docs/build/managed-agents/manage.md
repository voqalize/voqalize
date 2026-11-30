---
title: Managed agent rollback, roles and the console
description: Running a managed agent day to day. Going back to an earlier version, replacing a lost key, who in your organization may do what, and which steps the console takes that MCP does not.
---

The agent is live, kept current and set up the way you want
([Settings](/build/managed-agents/settings/)). This page is what you reach for
afterwards: going back when a version turns out wrong, replacing the key, who
on your team may do each step, and where each step can be taken.

## Roll back

Publish an earlier `superseded` version with `publish_knowledge_version`. It needs
no new approval, and goes through the same `confirm` step as any publish
([Publish in full](/build/managed-agents/refresh/#publish-in-full)). A rollback to
a `partial` version needs `publish_anyway` again. A quick first read
(`origin` `quick_study` or `starter`) cannot be rolled back to.

Visitors get the earlier version on their next page load. The version you
rolled back from becomes `superseded` in turn, so you can publish it again
later.

## Replace the key

The snippet's live key is shown once, when the agent is created; the console then
lists only its prefix. If you lose it, or it leaks, **Rotate key** on the
console's Install page, or `rotate_live_key(organization, agent_id,
grace_hours=24)` over MCP, makes a new key with the same origins and a new
snippet. The snippet is shown once and is the only place the new key appears.
The previous key keeps working for `grace_hours` (0 to 168, 24 by default; 0
stops it at once), until the answer's `previous_key_expires_at`, while you
update your pages.

## Pause, not archive

A managed agent is paused, never archived: `archive_agent` on one is refused
with `agent_archive_use_pause`. Pausing, with `pause_agent` or **Pause** in the
console, stops visitor calls and keeps the snippet, its versions and its
settings; `resume_agent` or **Resume** puts it back
([Pause the assistant](/build/managed-agents/settings/#pause-the-assistant)).

Its keys come with it, too. The live key and the preview keys behind
[invites](/build/managed-agents/preview/) are the only keys a managed agent
takes: `create_api_key` on one is refused with `agent_managed`. Replace the
live key with `rotate_live_key`, and give someone a preview with
`create_preview_invite`.

## Who may do what

| Role | May |
|---|---|
| Owner or admin | Everything: create a managed agent, rename it, edit, add notes, review, publish, change settings and goals, pause, rotate the key, manage invites, try a website tool live, and agree to the robots notice. |
| Member | Read managed agents, versions and the member parts of the [knowledge](/build/managed-agents/knowledge/#what-a-version-holds), and preview an agent in their own browser. |

Voqalize staff may act on a managed agent as an admin does, except that only your
owner or admin can agree to the robots notice for your website
([robots.txt](/build/managed-agents/security/#robotstxt)).

## Console and MCP

Every step in this section can be taken in the console. A coding agent
connected to the [MCP server](/reference/mcp/#managed-agent-tools) can create
a managed agent, rename it, start the full study or a refresh, read and edit
knowledge, run a self study, review, publish, change settings, pause and resume
it, rotate its live key and manage client invites. These are in the console
only:

- re-checking chosen website tools;
- previewing in your own browser (a member invite);
- notes that correct what the assistant knows;
- the agent's goals;
- turning the robots agreement off or on;
- **Try it live**, running one proven website tool on your website.
