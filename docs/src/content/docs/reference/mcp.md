---
title: MCP server
description: The hosted, OAuth-authenticated MCP endpoint and every tool on it, with signatures and defaults. Create agents, mint keys, set brain URLs, read sessions, call records, logs, recordings and usage, manage members, and build and run managed agents.
---

The Voqalize MCP server is the management surface: tools your coding agent
(Claude Code, or any MCP client) calls to create an agent, mint its keys, point
its `brain_url` at your route, and read back what a session did. It is hosted;
there is nothing to install or run.

## Connect

The endpoint is `https://app.voqalize.com/mcp/`, over HTTP, signed in with
Google (OAuth). There is no API key, client ID or secret to configure, and your
first sign-in creates your Voqalize user.
[Work with a coding agent](/build/coding-agent/#connect-the-mcp-server) has the
setup for Claude Code and `.mcp.json`.

## Auth, organizations and limits

- **The token is the credential; `organization` is a selector.** Every scoped tool
  takes a required `organization` slug and checks your membership before it runs.
- **Call `whoami`, then `list_organizations`.** Choose an organization by its
  `name` and pass that row's `slug` as `organization` to every other tool. An
  empty list means you have no organization yet: call `create_organization`.
- **120 tool calls per minute, per organization.** Counted after the membership check,
  and separately from `sessions.connect`, so an agent looping over sessions
  cannot spend the allowance a page needs to start a session. `whoami`,
  `list_organizations` and `create_organization` are not counted. Past the limit a call
  fails with the tool error `Too many requests. Slow down and retry.`; back off
  for a few seconds and call again.

A refused call comes back as a tool error that reads `<message> (code: <code>)`,
followed by `details: {…}` as JSON when the refusal has any (the agent holding
an origin, a draft's current revision, the checks' errors). The message says
why in words; the code is the stable value to branch on, such as
`agent_managed` or `agent_archive_use_pause` ([Error codes](/reference/errors/#managed-and-custom-agents)).
Every tool otherwise returns JSON.

In the signatures below, `organization` is always the slug string from
`list_organizations`. An empty string for an optional argument means *leave it
unchanged* on an update and *no filter* on a list.

## Identity and organization

| Tool | Signature | Does |
|---|---|---|
| `whoami` | `() -> {id, email, name}` | Identify the signed-in developer. **Call first.** |
| `list_organizations` | `() -> {organizations: [{slug, organization_id, name, role, created_at}]}` | Every organization you belong to. `role` is `owner`, `admin` or `member`. |
| `create_organization` | `(about="", display_name="") -> {slug, organization_id, display_name, name, role}` | Create your organization and its first agent, "My first agent", which cannot take a session until you configure it. Idempotent: returns your existing organization if you have one. Call `list_agents` for the agent's id. |

## Agents

Every agent-returning tool returns one record: `id`, `name`, `description`,
`type`, `status` (`active` or `archived`), `stage`, `mode`, `brain_url`,
`recording`, the Playground `test_url`, `last_session_at`, `brain_verified_at`,
`created_at`, `updated_at`.

- `type` is `custom`, an agent running a brain you write and host, or
  `managed`, an agent Voqalize builds from your website and runs
  ([Managed agents](/build/managed-agents/)). `create_agent` makes a custom
  agent; `create_managed_agent`, below, makes a managed one.
- A managed agent's brain is Voqalize's, so its `brain_url` is `null`, and
  its record carries `website`. On a `list_agents` row that is
  `primary_origin`, `status`, `stage`, `published_version`, `preview_version`,
  `latest_version` and `active_run_id`; `get_agent` adds its origins,
  `active_run`, `settings`, `settings_source` and `updated_at`. The
  `website.stage` is `learning` while the quick first read runs, then
  `quick_ready`, `full_running`, `full_ready` or `needs_attention`. A custom
  agent's `website` is `null`.
- On a managed agent, the agent-level `mode` and `stage` below describe
  Voqalize's own brain, not your website: read `website.stage` instead.

- `mode` is `inbound` or `cortex`, or `null` on a custom agent nobody has
  configured.
- `stage` is what you still have to do, not a health signal: `unconfigured` (no
  `brain_url`), `configured` (a `brain_url` is saved and no session has reached
  it), `verified` (a session reached *this* `brain_url` and ended without
  failing) or `embedded` (sessions arrive through an API key, not the console).
- The record carries no voice or language: those are set per session, at
  connect or by the brain.

| Tool | Signature | Does |
|---|---|---|
| `create_agent` | `(organization, name, description="", brain_url="", recording=None) -> {agent, session_key: {value, note}}` | Create an agent. Owner or admin only. `session_key` is an `sk_` secret shown **once**, for your server to start sessions with. A `brain_url` sets `mode="inbound"`. |
| `create_agent_credentials` | `(organization, agent_id, label="") -> {agent_id, agent_secret, cortex_url, key_id, expires, instructions, usage}` | Mint credentials for a brain that dials out over Cortex (local development, serverless, egress-only networks), and switch the agent to `cortex` mode. Custom agents only: on a managed agent it is refused with `agent_brain_managed_by_voqalize`. `agent_secret` is an `sk_` shown once that never expires; `usage` carries the environment variables and the `serve` call to paste. Minting revokes nothing: rotate by minting, redeploying, then `revoke_api_key` on the old one. See [Deploy the brain](/build/hosting/#a-brain-that-dials-out). |
| `get_agent` | `(organization, agent_id, versions_cursor="") -> agent` | One agent. For a managed agent the answer also carries `versions`, its knowledge versions 10 to a page, newest first, each with its `status`, `origin` and check counts; pass `versions_next_cursor` back as `versions_cursor` for older ones. `versions` is `null` on a custom agent. |
| `list_agents` | `(organization, status=None, type=None, limit=20, cursor="") -> {agents, next_cursor}` | Agents of both types. Archived custom agents are included; a managed agent whose website is archived is left out, so a page can be short while `next_cursor` is set. `status` is `active` or `archived`; anything else is refused. `type` is `managed` or `custom`, to list one kind only; an agent stored before the field existed is listed only without it. `limit` is capped at 100; a null `next_cursor` is the last page. |
| `update_agent` | `(organization, agent_id, name="", description="", brain_url="", mode="", recording=None) -> agent` | Owner or admin only. Rename, re-describe, set the `brain_url`, or set the [recording](/operate/recordings/) default (`recording=None` leaves it). A `brain_url` sets `mode="inbound"`; `mode="cortex"` drops the `brain_url`. You rarely pass `mode`. On a managed agent only `name`, `description` and `recording` change, and a new name renames its website too; a `brain_url` or `mode` is refused with `agent_brain_managed_by_voqalize`. |
| `archive_agent` | `(organization, agent_id) -> agent` | Archive a custom agent: refuse new sessions with `agent_archived`, keeping the agent and its history. Sessions in progress continue. New credentials are refused while archived. A managed agent is refused with `agent_archive_use_pause`: pause it with `pause_agent` instead. |
| `unarchive_agent` | `(organization, agent_id) -> agent` | Admit new sessions again, with the existing credentials. |

A `brain_url` must be `wss://` (`ws://` only for `localhost` and `127.0.0.1`).
An agent with neither a `brain_url` nor Cortex credentials refuses every session
with `409 agent_not_configured`. A `brain_url` nothing listens on is accepted,
the user hears the unreachable line, and `stage` stays `configured`.

## Keys

A key row is `id`, `kind`, `purpose`, `label`, `prefix`, `agent_id`,
`agent_name`, `allowed_origins`, `status`, `created_at`, `revoked_at`,
`last_used_at`. The raw value appears only on the response that minted it.

`purpose` is `general` for a key minted here or with an agent, `website_live`
for a managed agent's live key (the one in its snippet), or `website_preview`
for one of its preview keys. A `website_*` key's origins are the website's:
editing them with `update_api_key_origins` edits every key of that agent.

| Tool | Signature | Does |
|---|---|---|
| `create_api_key` | `(organization, agent_id, label, kind="secret", allowed_origins=None) -> key + {value, note}` | Mint another key for one agent: `kind="secret"` (`sk_`, for your server) or `"publishable"` (`pk_`, for a browser page; pass its origins). `value` is shown once. A managed agent takes only the keys Voqalize mints for it, so it is refused with `agent_managed`. |
| `list_api_keys` | `(organization, include_revoked=False, agent_id="") -> {keys}` | Keys, newest first, prefixes only. Not paged. `agent_id` narrows to one agent. |
| `revoke_api_key` | `(organization, key_id) -> {ok, revoked, key}` | Revoke a key. Irreversible. |
| `update_api_key_origins` | `(organization, key_id, allowed_origins) -> key` | Replace a publishable key's origins. Send the **complete** list. |

Which key goes where is [Keys and authentication](/build/keys/).

## Sessions

A session row is `id`, `state`, `agent_id`, `agent_name`, `display_name`,
`created_at`, `started_at`, `ended_at`, `duration_secs`, `end_reason`, `error`.

| `state` | Means |
|---|---|
| `starting` | The session is minted and nobody has connected yet. |
| `active` | The user is connected. |
| `ended` | The session ended cleanly; `end_reason` says why. |
| `failed` | The session ended on a failure; `end_reason` says which. |
| `expired` | Nobody connected before the session token lapsed. |
| `lost` | The session connected and its end was never reported: it was still `active` five minutes past the one-hour cap. |

`end_reason` is set on `ended` and `failed` only. It is one of `user_hung_up`,
`user_dropped` (the user's audio stopped without a hangup), `agent_hung_up`,
`idle_timeout`, `max_duration` (the one-hour cap), `brain_disconnected`,
`brain_unreachable`, `never_connected` or `runtime_error`. A report that arrives
after a session read `expired` or `lost` replaces that state.

| Tool | Signature | Does |
|---|---|---|
| `list_sessions` | `(organization, agent_id="", state=None, since=None, until=None, include_archived=False, limit=20, cursor="") -> {sessions, next_cursor}` | Sessions, newest first. Filter by agent, by one `state`, and by `created_at`: `since` inclusive, `until` exclusive, ISO-8601 with an offset; a `since` in the future is refused. Archived sessions are left out unless `include_archived=True`. `limit` is capped at 100. A page can be short while `next_cursor` is set; only a null `next_cursor` is the last page. |
| `get_session` | `(organization, session_id) -> session` | One session in full: the row above plus `mode`, `started_by`, `source` and `invite_id` (set on a call made through a preview invite), `metadata`, the resolved `config`, `init`, a `recordings` summary (`id`, `role`, `state`, `duration_secs`, `failure_reason`), `video_stats`, and `files`. `files` says what became of the `call_record`, the `logs` and the `recording`; see [Reading a call back](/operate/reading-a-call/#whether-each-file-arrived). It is null until the session ends. `mode` says which key started a managed agent's call: `live` (its live key, served the published version) or `preview` (a [preview](/build/managed-agents/preview/) key, served its `preview_version`); it is null for other sessions and for older ones. |
| `get_call_record` | `(organization, session_id, limit=2000, include_events=False) -> {session_id, record, turns, pace, meta, …}` | **The contract**: what your brain and the user exchanged, turn by turn. `record` is `found`, `missing` or `unavailable`; read it before concluding a session was silent. `include_events=True` adds the raw messages under the turns; `limit` bounds those, never the turns. |
| `get_session_events` | `(organization, session_id) -> {session_id, events: [{occurred_at, event_type, id, actor_id, actor, payload}]}` | Voqalize's milestones (created, connected, ended), written while the session runs, so they answer for a session in progress. `actor` is `{id, email, name}` when a person acted, `null` when Voqalize did. |
| `get_session_logs` | `(organization, session_id, level="INFO", service="", limit=500) -> {session_id, logs, logs_availability, truncated}` | Voqalize's log lines for the session. `level` is a floor (`DEBUG` to `CRITICAL`); `service` matches one process's lines exactly; `limit` is capped at 5000. |
| `get_recordings` | `(organization, session_id, ttl_seconds=1200) -> {session_id, recordings}` | One entry per recorded `role`, each with `state`, `content_type`, `size_bytes`, `started_at`, `ended_at`, `duration_secs`, `failure_reason`, `capture_object`, `timeline` (video lanes only) and, on entries with a file, a signed `download_url` and its `download_url_expires_at`. `ttl_seconds` is 60 to 1200. See [Recordings](/operate/recordings/). |
| `get_usage` | `(organization, period="") -> {organization_id, period, sessions_created, sessions_started, sessions_completed, sessions_failed, duration_secs, agents}` | Counters for one `YYYY-MM` period in UTC (empty is the current month), with `agents` the same numbers per agent, busiest first. See [Usage and limits](/operate/usage/). |
| `update_session` | `(organization, session_id, display_name="", metadata=None) -> session` | Label a session and set your own `metadata`. `metadata` **replaces** the whole map. |
| `archive_session` | `(organization, session_id) -> session` | Take an ended session out of the default list. Its record, events and recordings are kept. A session in progress is refused, and no tool ends one. |

Every read is keyed on a `session_id`, the same id in your connect response, in
`{brain_url}?session_id={session_id}` and in your brain's logs. There is no
free-text log search. The order to read them in is
[Reading a call back](/operate/reading-a-call/).

## Members

A member row is `id`, `user_id`, `email`, `full_name`, `role`, `status`,
`added_by`, `added_by_user`, `added_at`, `updated_at`.

| Role | May |
|---|---|
| `owner`, `admin` | Everything below, plus: create, update, archive and restore agents; mint and revoke keys and Cortex credentials; add, re-role and remove members; read the audit log. |
| `member` | Read agents, sessions, call records, logs, recordings and usage; start sessions from the Playground. |

A member who tries an owner's or admin's action gets the tool error for a role
that is too low, and the console shows the control disabled with the reason.

| Tool | Signature | Does |
|---|---|---|
| `add_member` | `(organization, email, full_name="", role="member") -> member` | A **grant, not an invitation**: nothing is emailed, and whoever signs in with that address reaches every agent, session, recording and key in the organization at once. Tell the person yourself, and grant the narrowest role that works. |
| `list_members` | `(organization, limit=50, cursor="") -> {members, next_cursor}` | The roster, paged. |
| `update_member_role` | `(organization, member_id, role) -> member` | Change one member's role. |
| `remove_member` | `(organization, member_id) -> member` | Take someone off the organization. |

## Audit log

| Tool | Signature | Does |
|---|---|---|
| `list_audit_events` | `(organization, action="", actor_id="", resource_id="", agent_id="", since=None, until=None, limit=20, cursor="") -> {events, next_cursor}` | The organization's audit log, newest first. Owner or admin only. One record per change a member or key made (an agent created or updated, a key minted or revoked, a member added) and per console sign-in (`auth.sign_in`, with the provider and browser in `after`). Each carries `agent_id` where one agent was concerned, `actor_email` and `actor_role` as they were at the time (`actor_label`, the key's label, when a key made the change), `source_ip` (null for a background task), and `before` and `after`. `action`, `actor_id` and `resource_id` match exactly, and `resource_id` gives one thing's history; `actor_id` and `resource_id` cannot be combined; `agent_id` is everything recorded about one agent, a managed agent's website, knowledge, studies, settings and invites included (records from before 2026-11-30 carry none), and combines with `action` only; `since` is inclusive and `until` exclusive. `limit` is capped at 100. Records are kept for 400 days. The console shows the same log under **Settings → Audit log**. |

## Managed agent tools

These tools serve [managed agents](/build/managed-agents/): the agents
Voqalize builds from a website you name and runs for you. A custom agent does
not need them, and every tool here except `create_managed_agent` refuses one
with `409 agent_not_managed`. What a managed agent knows is edited through a
draft, checked, reviewed, then published as a knowledge version. Each tool's
own description, which your coding agent reads, has the arguments in full.

Every tool takes `organization` first and answers with an object. Read a
managed agent with `get_agent` and list them with `list_agents`, above. The
pages under [Managed agents](/build/managed-agents/) explain each step, and who
may take it.

| Tool | Signature | Does |
|---|---|---|
| `create_managed_agent` | `(organization, website_url, robots_acknowledgement_version="", languages=None, default_language="", name="", character="", about="")` | Create a managed agent for a website. Its free quick first read starts at once; the full study does not. Answers with `agent_id`, `website`, `live_key` with its snippet (shown once), `full_study`, what to do next, and `robots_acknowledgement_recorded`. `languages` are [locales](/build/managed-agents/settings/#languages-are-locales), English when left out. `character` is the avatar the person picked, one whose own voice speaks every language: a picked one is final (`character_unknown`, `character_language_unsupported`). Left empty, the agent starts with the first of Emily, Aditya, Javier and Ananya who speaks them all, else another who does, and the quick first read may pick a different character who speaks them. `about` is the person's own description of the website, optional: studies read it as context, never as a fact. One managed agent per website: a second is refused with `site_origin_exists`, whose `details.agent_id` names the agent that has it. See [robots.txt](/build/managed-agents/security/#robotstxt) and [If your website blocks automated visitors](/build/managed-agents/security/#if-your-website-blocks-automated-visitors). |
| `pause_agent` | `(organization, agent_id)` | Pause the agent: its live key stops answering, so the installed button shows nothing, until `resume_agent`. Previews keep working and nothing stored changes. Pausing a paused agent changes nothing. See [Pause the assistant](/build/managed-agents/settings/#pause-the-assistant). |
| `resume_agent` | `(organization, agent_id)` | Answer on the website again. Resuming an agent that is not paused changes nothing; `get_agent`'s `website.status` confirms it. |
| `rotate_live_key` | `(organization, agent_id, grace_hours=24)` | A new live key with the same origins. Answers with `agent_id`, `live_key` (`shown_once`, `key_id`, `prefix` and `snippet`, the raw key only inside the snippet, shown once), `previous_key_id` and `previous_key_expires_at`. The old key works for `grace_hours`, 0 to 168; 0 stops it at once. See [Replace the key](/build/managed-agents/manage/#replace-the-key). |
| `start_study` | `(organization, agent_id, kind="initial")` | Start a study Voqalize runs: `initial` is the full study, `refresh` studies the website again. Answers with the queued `run`. See [The full study](/build/managed-agents/#the-full-study) and [Refresh](/build/managed-agents/refresh/#refresh). |
| `get_knowledge_version` | `(organization, agent_id, version)` | One stored knowledge version: its review state, checks, conflicts and review flags. |
| `update_agent_settings` | `(organization, agent_id, settings, expected_updated_at="")` | Change a managed agent's settings with a JSON merge patch. See [Settings](/build/managed-agents/settings/). |
| `read_knowledge` | `(organization, agent_id, part, version=None, cursor="", limit=None)` | Read one part of a version, a page at a time: 12,000 characters by default, 1,000 to 40,000. `version` defaults to the published one. |
| `start_knowledge_edit` | `(organization, agent_id, base_version=None)` | Open a draft from a stored version, the published one by default. See [Edit the knowledge](/build/managed-agents/knowledge/). |
| `edit_knowledge` | `(organization, agent_id, ops, expected_revision)` | Apply up to 50 operations to the open draft, all or none, and return its checks. |
| `check_knowledge_edit` | `(organization, agent_id)` | Run the open draft's checks again. |
| `get_draft_bundle` | `(organization, agent_id)` | A link to the open draft as a `tar.gz`, valid for ten minutes. |
| `start_test_results_upload` | `(organization, agent_id, sha256)` | A one-time upload link for your kit's `checks/adapter-test.json`, to attach to the draft by its hash. |
| `submit_knowledge_edit` | `(organization, agent_id, owner_tested=False)` | Turn the open draft into a new version, waiting for review. |
| `discard_knowledge_edit` | `(organization, agent_id)` | Throw the open draft away. |
| `review_knowledge_version` | `(organization, agent_id, version, decision=None, resolutions=None, notes="", publish_anyway=None)` | Approve or reject a version, or save its conflict choices; on the published version, saving them publishes a copy with them in. See [Review in full](/build/managed-agents/refresh/#review-in-full). |
| `publish_knowledge_version` | `(organization, agent_id, version, confirm=False, publish_anyway=None)` | Without `confirm`, show what publishing would change; with it, serve the version to every visitor. Publishing a `superseded` version rolls back. |
| `start_self_study` | `(organization, agent_id)` | Start a study that your own coding agent runs. See [Self studies](/build/managed-agents/self-study/). |
| `get_self_study` | `(organization, agent_id, run_id)` | A self study as it stands, with its upload link; after a `kit_unsupported` refusal, also `kit`, a link to the current kit. |
| `submit_self_study` | `(organization, agent_id, run_id, bundle_sha256, kit_version, grader=None, owner_tested=False)` | Check the uploaded bundle and store it as a version, in the background. An unknown or too old `kit_version`, or one sent when no kit is published, is not refused here: `get_self_study` reports it later as `kit_unsupported` in its `refusal`. |
| `cancel_self_study` | `(organization, agent_id, run_id)` | Cancel a self study, freeing the agent for another. |
| `create_preview_invite` | `(organization, agent_id, label, days=14, minutes=60)` | Invite someone outside your organization to try the agent's preview on its website: 1 to 90 days, 1 to 1000 voice minutes. See [Previews and invites](/build/managed-agents/preview/). |
| `list_preview_invites` | `(organization, agent_id)` | An agent's preview invites, newest first, with their use. |
| `revoke_preview_invite` | `(organization, agent_id, invite_id)` | Revoke a preview invite and every preview key made from it. |

## Read next

- [Work with a coding agent](/build/coding-agent/): the end-to-end flow with these tools.
- [Reading a call back](/operate/reading-a-call/): the record first, then the logs.
- [Deploy the brain](/build/hosting/): inbound or Cortex.
