---
title: Hosted agent rollback, roles and the console
description: Roll back by publishing an earlier version, replace a lost live key, and see who may do what and which steps only the console takes.
---

Publish an earlier version to go back, rotate the key to replace a lost one, pause or archive an agent, and know who may do what. The steps below are for an agent that is already live ([Settings](/hosted/settings/)).

## Roll back

Publish an earlier `superseded` version with `publish_knowledge_version`. It needs
no new approval, and goes through the same `confirm` step as any publish
([Publish in full](/hosted/review/#publish-in-full)). A rollback to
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

## Pause or archive

Pause an agent to stop it for a while. Archive it when you are done with it, or
to make room for another.

| | Pause | Archive |
|---|---|---|
| Tool | `pause_agent`, undone by `resume_agent` | `archive_agent`, undone by `unarchive_agent` |
| New visitor calls | Stop | Stop |
| A call in progress | Runs to its end | Runs to its end |
| On your website | The button does not show | The button does not show |
| History, settings and knowledge | Kept | Kept |
| Counts towards your [plan's agents](/operate/usage/#agents-per-plan) | Yes | No |
| Its website address | Stays with the agent | Free for a new hosted agent |

Both are also in the console, in the agent's menu: **Pause agent** and
**Archive agent**
([Pause the assistant](/hosted/settings/#pause-the-assistant)).

Restoring an archived agent brings it back as it was: an agent that was paused
when you archived it is still paused. Its [preview invites](/hosted/preview/) end
when you archive it and do not come back; create new ones. Restoring is refused
with:

- `site_origin_exists`, when another hosted agent has taken its website. Archive
  that one first.
- `agent_limit_reached`, when your plan has no room for it. Archive another
  agent, or upgrade.

## The keys it takes

A hosted agent's keys come with it. The live key and the preview keys behind
[invites](/hosted/preview/) are the only keys a hosted agent
takes: `create_api_key` on one is refused with `agent_hosted`. Replace the
live key with `rotate_live_key`, and give someone a preview with
`create_preview_invite`.

## Who may do what

| Role | May |
|---|---|
| Owner or admin | Everything: create a hosted agent, rename it, edit, add notes, review, publish, change settings and goals, pause, archive and restore, rotate the key, manage invites, try a website tool live, and agree to the robots notice. |
| Member | Read hosted agents, versions and the member parts of the [knowledge](/hosted/knowledge/#what-a-version-holds), and preview an agent in their own browser. |

Voqalize staff may act on a hosted agent as an admin does, except that only your
owner or admin can agree to the robots notice for your website
([robots.txt](/hosted/security/#robotstxt)).

## Console and MCP

Every step in this section can be taken in the console. A coding agent
connected to the [MCP server](/hosted/mcp/) can create
a hosted agent, rename it, teach it with a self study or a codebase study
(re-checking chosen website tools included), read and edit knowledge, add
notes, review, publish, change settings, pause and resume
it, archive and restore it, rotate its live key and manage client invites. These are in the console
only:

- previewing in your own browser (a member invite);
- the agent's goals;
- turning the robots agreement off or on;
- **Try it live**, running one proven website tool on your website.
