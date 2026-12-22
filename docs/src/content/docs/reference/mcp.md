---
title: MCP server
description: The hosted MCP endpoint your coding agent uses to create an agent, mint keys, set its brain URL and read back sessions, call records, logs, recordings and usage. Every tool, with signatures.
---

Your coding agent calls these tools to create an agent, mint its keys, point
its `brain_url` at your route, and read back what a session did. The server is
hosted; there is nothing to install or run. The tools for
[hosted agents](/hosted/) are on [their own page](/hosted/mcp/).

## Connect

The endpoint is `https://app.voqalize.com/mcp/`, over HTTP. It is Voqalize's own
OAuth server: you sign in the way you do to the console, and you approve each
client every time it connects. There is no API key, client ID or secret to
configure, and your first sign-in creates your Voqalize user. Your approvals are
listed, and can be revoked, on the console's Security page.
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
  `list_organizations` and `create_organization` are not counted, and `read_docs`
  is counted per user, at the same rate, as it takes no organization. Past the limit a call
  fails with the tool error `Too many requests. Slow down and retry.`; back off
  for a few seconds and call again.

A refused call comes back as a tool error that reads `<message> (code: <code>)`,
followed by `details: {…}` as JSON when the refusal has any (the agent holding
an origin, a draft's current revision, the checks' errors). The message says
why in words; the code is the stable value to branch on, such as
`agent_not_configured` ([Error codes](/reference/errors/)). Every tool otherwise
returns JSON.

In the signatures below, `organization` is always the slug string from
`list_organizations`. An empty string for an optional argument means *leave it
unchanged* on an update and *no filter* on a list.

## Identity, organizations and docs

| Tool | Signature | Does |
|---|---|---|
| `whoami` | `() -> {id, email, name}` | Identify the signed-in developer. **Call first.** |
| `list_organizations` | `() -> {organizations: [{slug, organization_id, name, role, created_at}]}` | Every organization you belong to. `role` is `owner`, `admin` or `member`. |
| `create_organization` | `(about="", display_name="") -> {slug, organization_id, display_name, name, role}` | Create your organization. It starts with no agents: call `create_agent` next. Idempotent: returns your existing organization if you have one. |
| `read_docs` | `(page="") -> {page, url, markdown}` | One page of these docs, whole: `markdown` is the page verbatim. `page` is its path, such as `rules.md` or `build/connect.md` (`.md` optional), or a full link into these docs; empty reads `llms.txt`, the index of every page. The answer's `page` is the page's name (`rules.md`, `llms.txt`) and `url` where it was read. Takes no `organization`. A path that is not a page path is refused with `invalid_docs_page`, a page that does not exist with `docs_page_not_found` (call with no page for the list), and a read that fails with `docs_unavailable` or `docs_page_too_large`. |

## Agents

Every agent-returning tool returns one record: `id`, `name`, `description`,
`type`, `status` (`active` or `archived`), `stage`, `mode`, `brain_url`,
`recording`, the Playground `test_url`, `last_session_at`, `brain_verified_at`,
`build`, `created_at`, `updated_at`.

- `type` is `self_hosted`, a [self-hosted agent](/build/from-your-code/#3-choose-hosted-or-self-hosted):
  your server runs the brain, with your own model; or `hosted`, a
  [hosted agent](/hosted/): Voqalize runs the brain from knowledge your coding
  agent uploads; or `draft`, a name waiting to be built: no
  brain, no key, and every session refused with `agent_not_configured`.
  `create_agent` makes the first kind, or a draft with `draft=True`. The tools
  below work on every kind unless a row says otherwise; the hosted record's
  extra fields are on [MCP tools for hosted agents](/hosted/mcp/).
- A draft becomes `self_hosted` at the first call that gives it a brain or a key:
  `create_agent_credentials`, `update_agent` with a `brain_url` (or
  `mode="cortex"`), or `create_api_key`. A rename leaves it a draft, and a
  hosted agent's website tools refuse it with `agent_is_draft`
  ([The draft agent](/build/from-your-code/#the-draft-agent)).
- `build` is `null` unless `start_build_from_code` was called for the agent.
  Then it is `started_at` (the first call), `client` (the coding agent that
  called it), `path` (the `type` once it is no longer a draft),
  `brain_online_at` (the first time its brain dialled in to Cortex; a brain
  behind a `brain_url` never sets it) and `knowledge_ready_at` (when the first
  version of a [codebase study](/hosted/from-your-code/) published itself).
- `mode` is `inbound` or `cortex`, or `null` on an agent nobody has
  configured. Inbound means Voqalize dials your `wss://` route; Cortex is the
  relay your brain dials out to.
- `stage` is what you still have to do, not a health signal: `unconfigured` (no
  `brain_url`), `configured` (a `brain_url` is saved and no session has reached
  it), `verified` (a session reached *this* `brain_url` and ended without
  failing) or `embedded` (sessions arrive through an API key, not the console).
- The record carries no voice or language: those are set per session, at
  connect or by the brain.

| Tool | Signature | Does |
|---|---|---|
| `create_agent` | `(organization, name, description="", brain_url="", recording=None, draft=False) -> {agent, session_key: {value, note}}` | Create an agent. Owner or admin only. `session_key` is an `sk_` secret shown **once**, for your server to start sessions with. A `brain_url` sets `mode="inbound"`. `draft=True` makes a draft: a name and description only, `session_key` `null`, and `brain_url` and `recording` refused. Refused with `agent_limit_reached` past your plan's number of agents ([Agents per plan](/operate/usage/#agents-per-plan)). |
| `start_build_from_code` | `(organization, agent="", name="", client="") -> {agent: {id, name, type}, build, steps, decision, docs}` | Start building an agent from the codebase your coding agent is in. Owner or admin only. `agent` is the id of the agent to build; leave it empty and pass `name` to create a draft, which counts towards your plan's agents (`agent_limit_reached` when it is full). `client` is your agent's own name (`claude-code`, `cursor`, `codex`), shown in the console; empty takes the name your MCP client sent. Records `build.started_at` (a second call keeps the first time). `steps` are done first, in order; `decision` holds each path (`self_hosted`, `hosted`) with that path's own `steps`, and `hosted.available` says whether it can be built from code yet; `docs` links the pages the steps point at. See [Build an agent from your codebase](/build/from-your-code/). |
| `create_agent_credentials` | `(organization, agent_id, label="") -> {agent_id, agent_secret, cortex_url, key_id, expires, instructions, usage}` | Mint credentials for a brain that dials out over Cortex (local development, serverless, egress-only networks), and switch the agent to `cortex` mode. Refused on a hosted agent with `agent_brain_hosted_by_voqalize`. `agent_secret` is an `sk_` shown once that never expires; `usage` carries the environment variables and the `serve` call to paste. Minting revokes nothing: rotate by minting, redeploying, then `revoke_api_key` on the old one. See [Deploy the brain](/build/hosting/#a-brain-that-dials-out). |
| `get_agent` | `(organization, agent_id, versions_cursor="") -> agent` | One agent. `versions_cursor` pages a hosted agent's versions ([MCP tools for hosted agents](/hosted/mcp/)). |
| `list_agents` | `(organization, status=None, type=None, limit=20, cursor="") -> {agents, next_cursor}` | Agents of every type. `status` is `active` or `archived`; anything else is refused. `type` is `hosted`, `self_hosted` or `draft`, to list one kind only. `limit` is capped at 100; a null `next_cursor` is the last page, and a page can be short while `next_cursor` is set. |
| `update_agent` | `(organization, agent_id, name="", description="", brain_url="", mode="", recording=None) -> agent` | Owner or admin only. Rename, re-describe, set the `brain_url`, or set the [recording](/operate/recordings/) default (`recording=None` leaves it). A `brain_url` sets `mode="inbound"`; `mode="cortex"` drops the `brain_url`. You rarely pass `mode`. |
| `update_agent_voice` | `(organization, agent_id, languages, character, default_language="")` | Hosted agents only: see [MCP tools for hosted agents](/hosted/mcp/). A voice and language for an agent you write the brain for are set per session, not here. |
| `archive_agent` | `(organization, agent_id) -> agent` | Archive an agent, hosted or self-hosted: refuse new sessions with `agent_archived`, keeping the agent and its history. Sessions in progress continue. New credentials are refused while archived. An archived agent does not count towards your plan's agents. A hosted agent also leaves its website and frees the address ([Pause or archive](/hosted/manage/#pause-or-archive)). |
| `unarchive_agent` | `(organization, agent_id) -> agent` | Admit new sessions again, with the existing credentials. Refused with `agent_limit_reached` when your plan has no room, and, on a hosted agent, with `site_origin_exists` when another has taken its website. |

A `brain_url` must be `wss://` (`ws://` only for `localhost` and `127.0.0.1`).
An agent with neither a `brain_url` nor Cortex credentials refuses every session
with `409 agent_not_configured`. A `brain_url` nothing listens on is accepted,
the user hears the unreachable line, and `stage` stays `configured`.

## The `build_agent` prompt

The server also offers one MCP prompt, `build_agent(agent_id="")`. It asks your
coding agent to find the organization, call `start_build_from_code` (for that
agent, or a new one it names with you) and follow the steps it returns. Clients
that list MCP prompts show it; Claude Code names it `/mcp__voqalize__build_agent`.

## Keys

A key row is `id`, `kind`, `purpose`, `label`, `prefix`, `key`, `agent_id`,
`agent_name`, `allowed_origins`, `status`, `created_at`, `revoked_at`,
`last_used_at`. The raw value of a secret key appears only on the response that
minted it. `key` is the full value of an active publishable key (`pk_`), which
is public by construction, and empty on every other row.

`purpose` is `general` for a key minted here or with an agent. A hosted
agent's keys carry `website_live` and `website_preview`
([MCP tools for hosted agents](/hosted/mcp/)).

| Tool | Signature | Does |
|---|---|---|
| `create_api_key` | `(organization, agent_id, label, kind="secret", allowed_origins=None) -> key + {value, note}` | Mint another key for one agent: `kind="secret"` (`sk_`, for your server) or `"publishable"` (`pk_`, for a browser page; pass its origins). `value` is shown once. A key for a draft makes it `custom`. |
| `list_api_keys` | `(organization, include_revoked=False, agent_id="") -> {keys}` | Keys, newest first. Not paged. `agent_id` narrows to one agent. |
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
`brain_unreachable`, `never_connected`, `runtime_error` or `drain_timeout` (the node was restarting and the call outlived the drain). A report that arrives
after a session read `expired` or `lost` replaces that state.

| Tool | Signature | Does |
|---|---|---|
| `list_sessions` | `(organization, agent_id="", state=None, since=None, until=None, include_archived=False, limit=20, cursor="") -> {sessions, next_cursor}` | Sessions, newest first. Filter by agent, by one `state`, and by `created_at`: `since` inclusive, `until` exclusive, ISO-8601 with an offset; a `since` in the future is refused. Archived sessions are left out unless `include_archived=True`. `limit` is capped at 100. A page can be short while `next_cursor` is set; only a null `next_cursor` is the last page. |
| `get_session_health` | `(organization, agent_id="", since=None, until=None) -> {summary, joins_failed, joins_started, failed_share, hours, stuck_callers, …}` | How joins fared over a window (the last day by default, a week at most). A failed join is a session your backend created with an `sk_` key that nobody connected to before its token expired, so Voqalize has no log or recording for it. `stuck_callers` groups failed joins by the labels your client sent (`metadata` and scalar `init` fields) and says whether a later session got in. Read the sessions behind it with `get_session`, or list them with `list_sessions(state="expired")`. |
| `get_session` | `(organization, session_id) -> session` | One session in full: the row above plus `mode`, `started_by`, `source`, `metadata`, the resolved `config`, `init`, a `recordings` summary (`id`, `role`, `state`, `duration_secs`, `failure_reason`), `video_stats`, and `files`. `files` says what became of the `call_record`, the `logs` and the `recording`; see [Reading a call back](/operate/reading-a-call/#whether-each-file-arrived). It is null until the session ends. `mode` is set only on a hosted agent's calls ([MCP tools for hosted agents](/hosted/mcp/)); it is null on yours. |
| `get_call_record` | `(organization, session_id, limit=2000, include_events=False) -> {session_id, record, turns, pace, meta, …}` | **The contract**: what your brain and the user exchanged, turn by turn. `record` is `found`, `missing` or `unavailable`; read it before concluding a session was silent. `include_events=True` adds the raw messages under the turns; `limit` bounds those, never the turns. |
| `get_session_events` | `(organization, session_id) -> {session_id, events: [{occurred_at, event_type, id, actor_id, actor, payload}]}` | Voqalize's milestones (created, connected, ended), written while the session runs, so they answer for a session in progress. `actor` is `{id, email, name}` when a person acted, `null` when Voqalize did. |
| `get_session_logs` | `(organization, session_id, level="INFO", service="", limit=500) -> {session_id, logs, logs_availability, truncated}` | Voqalize's log lines for the session. `level` is a floor (`DEBUG` to `CRITICAL`); `service` matches one process's lines exactly; `limit` is capped at 5000. |
| `get_recordings` | `(organization, session_id, ttl_seconds=1200) -> {session_id, recordings}` | One entry per recorded `role`, each with `state`, `content_type`, `size_bytes`, `started_at`, `ended_at`, `duration_secs`, `failure_reason`, `capture_object` (empty for sessions recorded since 2026-11-26), `timeline` (video lanes only) and, on entries with a file, a signed `download_url` and its `download_url_expires_at`. `ttl_seconds` is 60 to 1200. See [Recordings](/operate/recordings/). |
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
| `owner`, `admin` | Everything below, plus: create, update, archive and unarchive agents; mint and revoke keys and Cortex credentials; add, re-role and remove members; read the audit log. |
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
| `list_audit_events` | `(organization, action="", actor_id="", resource_id="", agent_id="", since=None, until=None, limit=20, cursor="") -> {events, next_cursor}` | The organization's audit log, newest first. Owner or admin only. One record per change a member or key made (an agent created or updated, a key minted or revoked, a member added) and per console sign-in (`auth.sign_in`, with the provider and browser in `after`). Each carries `agent_id` where one agent was concerned, `actor_email` and `actor_role` as they were at the time (`actor_label`, the key's label, when a key made the change), `source_ip` (null for a background task), and `before` and `after`. `action`, `actor_id` and `resource_id` match exactly, and `resource_id` gives one thing's history; `actor_id` and `resource_id` cannot be combined; `agent_id` is everything recorded about one agent, a hosted agent's website, knowledge, studies, settings and invites included (records from before 2026-11-30 carry none), and combines with `action` only; `since` is inclusive and `until` exclusive. `limit` is capped at 100. The console shows the same log under **Settings → Audit log**. |

## Read next

- [Work with a coding agent](/build/coding-agent/): the end-to-end flow with these tools.
- [Reading a call back](/operate/reading-a-call/): the record first, then the logs.
- [Deploy the brain](/build/hosting/): inbound or Cortex.
- [MCP tools for hosted agents](/hosted/mcp/): the tools for an agent Voqalize builds from a website.
