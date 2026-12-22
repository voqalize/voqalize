---
title: MCP tools for hosted agents
description: "The tools that create and run a hosted agent over MCP: create it, teach it with your coding agent, edit its knowledge, share previews, change settings, and the error codes they return."
---

A hosted agent is created and run with these tools on the same server and
sign-in as the [other tools](/reference/mcp/). Every tool takes `organization`
first, answers with an object, and refuses an agent that is not hosted with
`409 agent_not_hosted`, except `create_hosted_agent`. Each tool's own
description, which your coding agent reads, has its arguments in full; the pages
of this chapter explain each step and who may take it.

## The hosted agent's record

The tools in the main reference work on hosted agents too, with these
differences:

- `get_agent` and `list_agents` carry `type: "hosted"` and a `website` object. A
  hosted agent's brain is Voqalize's, so its `brain_url` is `null`, and its
  agent-level `mode` and `stage` describe that brain, not your website: read
  `website.stage` instead.
- `website.stage` is `learning` while the quick first read runs, then
  `quick_ready`, `full_running`, `full_ready` or `needs_attention`.
- On a `list_agents` row, `website` is `primary_origin`, `status`, `stage`,
  `published_version`, `preview_version`, `latest_version` and `active_run_id`.
  `get_agent` adds the origins, `active_run`, `settings`, `settings_source`,
  `built_from`, `local_origins_expire_at` and `updated_at`, and `versions`: the knowledge versions, 10 to a page, newest
  first, each with its `status`, `origin` and check counts. Pass
  `versions_next_cursor` back as `versions_cursor` for older ones.
- `website.built_from` is `codebase` for an agent built by a
  [codebase study](/hosted/from-your-code/). `local_origins_expire_at` maps
  each `http://localhost` address it allows to when that allowance ends (empty
  where local addresses have no time limit).
- `list_agents` leaves out a hosted agent whose website is archived, so a page can be
  short while `next_cursor` is set.
- `update_agent` changes only `name`, `description` and `recording`, and a new
  name renames the website too. A `brain_url` or `mode` is refused with
  `agent_brain_hosted_by_voqalize`, as is `create_agent_credentials`.
- `archive_agent` also takes the agent off its website and frees the website's
  address for a new hosted agent. `unarchive_agent` brings it back, paused if it
  was paused, and is refused with `site_origin_exists` if another hosted agent
  has taken the address ([Pause or archive](/hosted/manage/#pause-or-archive)).
- `create_api_key` is refused with `agent_hosted`. The agent takes only the keys
  Voqalize mints for it: its live key (`purpose` `website_live`, the one in its
  snippet) and its preview keys (`website_preview`). Their origins are the
  website's, so `update_api_key_origins` on one edits every key of that agent.
- A call made through a live key has `mode` `live` on `get_session`, served the
  published version. One made through a [preview](/hosted/preview/) key has
  `mode` `preview`, served its `preview_version`, and `invite_id` names the invite.

## Create, pause and replace the key

| Tool | Signature | Does |
|---|---|---|
| `create_hosted_agent` | `(organization, website_url, character, robots_acknowledgement_version="", languages=None, default_language="", name="", about="", agent="")` | Create a hosted agent for a website. Its free quick first read starts at once; your coding agent teaches it the rest with `start_self_study`. Answers with `agent_id`, `website`, `live_key` with its snippet (shown once), `next`, how to teach it the whole website, and `robots_acknowledgement_recorded`. `character` is **required**: the avatar the person picked, one whose own voice speaks every language, and it is final. Empty is refused with `character_required`, an unknown one with `character_unknown`, a retired one with `character_retired`, and one with no voice for every language with `character_language_unsupported`. Ask the person; there is no default. `languages` are [locales](/hosted/settings/#languages-are-locales), `en-US` when left out. `about` is the person's own description of the website, optional: studies read it as context, never as a fact. One hosted agent per website: a second is refused with `site_origin_exists`, whose `details.agent_id` names the agent that has it. Archived agents do not hold their website. Past your plan's number of agents it is refused with `agent_limit_reached`. `agent` is a draft's id, to make that draft this hosted agent, keeping its id and name; anything but a draft with no brain and no key is refused with `agent_kind_set`. See [robots.txt](/hosted/security/#robotstxt) and [If your website blocks automated visitors](/hosted/security/#if-your-website-blocks-automated-visitors). |
| `pause_agent` | `(organization, agent_id)` | Pause the agent: its live key stops answering, so the installed button shows nothing, until `resume_agent`. Previews keep working and nothing stored changes. Pausing a paused agent changes nothing. See [Pause the assistant](/hosted/settings/#pause-the-assistant). |
| `resume_agent` | `(organization, agent_id)` | Answer on the website again. Resuming an agent that is not paused changes nothing; `get_agent`'s `website.status` confirms it. |
| `rotate_live_key` | `(organization, agent_id, grace_hours=24)` | A new live key with the same origins. Answers with `agent_id`, `live_key` (`shown_once`, `key_id`, `prefix` and `snippet`, the raw key only inside the snippet, shown once), `previous_key_id` and `previous_key_expires_at`. The old key works for `grace_hours`, 0 to 168; 0 stops it at once. See [Replace the key](/hosted/manage/#replace-the-key). |

## Settings

| Tool | Signature | Does |
|---|---|---|
| `update_agent_settings` | `(organization, agent_id, settings, expected_updated_at="")` | Change the agent's settings with a JSON merge patch. Live on the next page load, with no version and no review. See [Settings](/hosted/settings/). |
| `update_agent_voice` | `(organization, agent_id, languages, character, default_language="")` | Set the languages and the on-screen character, and nothing else of the look. It does not make the look yours, as `update_agent_settings` does: a quick first read that has not finished still takes the corner and colors from the website. Use it while the agent is still learning. The character is final. Refused: `languages_required`, `language_unsupported`, `default_language_not_offered`, `language_set_unvoiced`, `character_retired`, `character_unknown`, `character_language_unsupported`. |

## Studies

| Tool | Signature | Does |
|---|---|---|
| `start_study` | `(organization, agent_id, kind="quick")` | Start the quick first read again, when the website turned the reader away and you have since let it in (robots.txt, a firewall): about three minutes, free. Allowed only while the first version read nothing; otherwise refused with `quick_study_not_needed`, `quick_study_running`, `run_in_progress`, `site_paused` or `site_archived`. `kind` is `quick`, the only kind. Answers with the queued `run`. |
| `start_self_study` | `(organization, agent_id, focus_actions=None, feedback=None)` | Start a study that your own coding agent runs: how an agent learns the whole website, and learns it again when the website changes. `focus_actions` (up to 10, each `tool:<id>`) re-checks chosen website tools of the published version first; `feedback` (up to 500 characters) says what a visitor hit that did not work. See [Self studies](/hosted/self-study/) and [Teach it again](/hosted/review/#teach-it-again). |
| `get_self_study` | `(organization, agent_id, run_id)` | A self study as it stands, with its upload link; after a `kit_unsupported` refusal, also `kit`, a link to the current kit. |
| `submit_self_study` | `(organization, agent_id, run_id, bundle_sha256, kit_version, grader=None, owner_tested=False)` | Check the uploaded bundle and store it as a version, in the background. While the agent has published nothing but its quick first read, that version publishes itself; later ones wait for review. An unknown or too old `kit_version`, or one sent when no kit is published, is not refused here: `get_self_study` reports it later as `kit_unsupported` in its `refusal`. |
| `cancel_self_study` | `(organization, agent_id, run_id)` | Cancel a self study, freeing the agent for another. |

## Build from your code

The tools of a [codebase study](/hosted/from-your-code/). Each is for an
owner or admin.

| Tool | Signature | Does |
|---|---|---|
| `start_code_study` | `(organization, agent, url="", repo="", commit="", character="", languages=None, default_language="")` | Make a draft a hosted agent built from its code, then start a codebase study; on an agent it already converted, start another. For a draft, `url` (the public `https://` address, or `http://localhost:<port>` to test first) and `character` are required: `url_required`, `character_required`. A `url` other than the agent's own on a later call is `url_already_set`. Answers with `run_id`, `kit`, `bundle`, `upload` (a secret until `expires_at`), `steps`, `agent` (its origins and `converted_from_draft`), `live_key.snippet` and `local_testing` (its local origins and when each expires). One study at a time (`run_in_progress`); it expires after 24 hours. |
| `submit_code_study` | `(organization, run_id, bundle_sha256, repo="", commit="", paths=None, kit_version="")` | Check the uploaded bundle and store it as a version, in the background. `paths` are the folders and files read, at most 200. No upload is `upload_missing`. The first stored version publishes itself; later ones wait for review. |
| `get_code_study` | `(organization, run_id)` | The study as it stands: `state` is `running`, `collecting`, `stored` (with `result_version`) or `canceled`; `refusal` lists each problem as `{code, path, message}`, and `upload` is the next attempt's target. |
| `allow_local_testing` | `(organization, agent, port)` | Allow `http://localhost:<port>`. Answers with `origin`, `expires_at` (7 days on, in production; `null` where local addresses have no limit), `live_key.snippet` and `website`. Calling it again renews the 7 days. |
| `set_website_url` | `(organization, agent, url)` | Set the public `https://` address of an agent built from code, or replace one public address with another. Claimed for this agent (`site_origin_exists` if another has it), with its `www.` twin. The live key and snippet stay the same; local addresses stay until their 7 days end. |

## Knowledge versions and edits

| Tool | Signature | Does |
|---|---|---|
| `get_knowledge_version` | `(organization, agent_id, version)` | One stored version: its review state, checks, conflicts and review flags. |
| `read_knowledge` | `(organization, agent_id, part, version=None, cursor="", limit=None)` | Read one part of a version, a page at a time: 12,000 characters by default, 1,000 to 40,000. `version` defaults to the published one. |
| `start_knowledge_edit` | `(organization, agent_id, base_version=None)` | Open a draft from a stored version, the published one by default. See [Edit the knowledge](/hosted/knowledge/). |
| `edit_knowledge` | `(organization, agent_id, ops, expected_revision)` | Apply up to 50 operations to the open draft, all or none, and return its checks. |
| `check_knowledge_edit` | `(organization, agent_id)` | Run the open draft's checks again. |
| `get_draft_bundle` | `(organization, agent_id)` | A link to the open draft as a `tar.gz`, valid for ten minutes. |
| `start_test_results_upload` | `(organization, agent_id, sha256)` | A one-time upload link for your kit's `checks/adapter-test.json`, to attach to the draft by its hash. |
| `submit_knowledge_edit` | `(organization, agent_id, owner_tested=False)` | Turn the open draft into a new version, waiting for review. |
| `discard_knowledge_edit` | `(organization, agent_id)` | Throw the open draft away. |
| `review_knowledge_version` | `(organization, agent_id, version, decision=None, resolutions=None, notes="", publish_anyway=None)` | Approve or reject a version, or save its conflict choices; on the published version, saving them publishes a copy with them in. See [Review in full](/hosted/review/#review-in-full). |
| `publish_knowledge_version` | `(organization, agent_id, version, confirm=False, publish_anyway=None)` | Without `confirm`, show what publishing would change; with it, serve the version to every visitor. Publishing a `superseded` version rolls back. |

## Knowledge notes

A note is one line in the business's own words, used from the next call on. It
makes no version and needs no review ([Notes](/hosted/knowledge/#notes)).

| Tool | Signature | Does |
|---|---|---|
| `list_knowledge_notes` | `(organization, agent_id)` | The notes, oldest first, each with `id`, `text`, `target`, `author` and `created_at`. Any member may list. |
| `add_knowledge_note` | `(organization, agent_id, text, target=None)` | Add one note, 1 to 300 characters of plain text. `target` aims it at a fact, a topic or a section of what the assistant always knows: `{"kind": "fact" \| "topic" \| "section", "ref": …}`; left out, it is a general note. Answers with every note. |
| `remove_knowledge_note` | `(organization, agent_id, note_id)` | Remove one note, by the `id` from `list_knowledge_notes`. |

## Previews and invites

| Tool | Signature | Does |
|---|---|---|
| `create_preview_invite` | `(organization, agent_id, label, days=14, minutes=60)` | Invite someone outside your organization to try the agent's preview on its website: 1 to 90 days, 1 to 1000 voice minutes. See [Previews and invites](/hosted/preview/). |
| `list_preview_invites` | `(organization, agent_id)` | An agent's preview invites, newest first, with their use. |
| `revoke_preview_invite` | `(organization, agent_id, invite_id)` | Revoke a preview invite and every preview key made from it. |

## Error codes

These come back from the tools above and the console. Each is `409` unless
noted, and none touches a session in progress.

| `code` | Cause | Fix |
|---|---|---|
| `agent_not_hosted` | A call that needs a hosted agent (knowledge, studies, previews, website settings) named an agent whose brain you write. | Name the hosted agent, or create one with `create_hosted_agent`. |
| `agent_brain_hosted_by_voqalize` | A change to a hosted agent's brain: its `brain_url`, its connection mode, or Cortex credentials. | Change only its name, description or recording default. |
| `agent_hosted` | A key minted for a hosted agent with `create_api_key`. | Use the snippet's key, and replace it with `rotate_live_key` or **Install** in the console. Give someone a preview with `create_preview_invite`. |
| `agent_limit_reached` | `create_hosted_agent` or `unarchive_agent` when the organization has all the agents its plan allows. | Archive an agent with `archive_agent`, or upgrade ([Agents per plan](/operate/usage/#agents-per-plan)). |
| `character_required` | `create_hosted_agent` with no `character`. | Ask the person which character; there is no default. |
| `character_unknown` | No character by that name. | Pick one from the [catalog](/reference/catalog/). |
| `character_retired` | The character is retired and no longer offered. | Pick another. |
| `character_language_unsupported` | No voice of that character speaks every one of the agent's languages. | Pick another character, or fewer languages. |
| `language_unsupported`, `language_set_unvoiced`, `languages_required`, `default_language_not_offered` | A language Voqalize does not know, a set no one voice speaks together, none given, or a default that is not among them. | See [Languages are locales](/hosted/settings/#languages-are-locales). |
| `agent_is_draft` | A hosted-agent tool on a draft, other than `start_code_study` and `create_hosted_agent` with `agent`. | Build it first ([Build an agent from your codebase](/build/from-your-code/)). |
| `agent_kind_set` | `start_code_study` or `create_hosted_agent` with `agent` on an agent that is not a draft, or a draft that already has a brain or a key. | Use a new draft, or `start_code_study` on the agent it already converted. |
| `url_required` | `start_code_study` on a draft with no `url`. `422`. | Ask the person for the app's public address, or use `http://localhost:<port>` to test first. |
| `url_already_set` | `start_code_study` with a `url` other than the agent's own. | Leave `url` out; change the address with `set_website_url`, or add a port with `allow_local_testing`. |
| `website_url_fixed` | `set_website_url` or `allow_local_testing` on an agent that learned from its live website. | Its address stays: add another with `update_api_key_origins`, or try an unpublished version with a [preview invite](/hosted/preview/). |
| `site_origin_exists` | Another hosted agent in your organization already answers on that website: on a create, or on an `unarchive_agent` after another agent took the address. `details` names the agent. | Use that agent, or archive it to free the address. |
| `site_run_active` | A study of the agent's website is running, so a knowledge edit cannot be submitted and conflict choices on the published version cannot be saved. | Try again when the study ends. |
| `site_changed` | The agent's website changed after the `expected_updated_at` you sent: any write to it moves that time, not only a settings save. Nothing was saved. | Read the agent again and send the patch again. |
| `site_archived` | The agent is archived, so it takes no changes: settings, studies, notes, origins and its key. | Restore it with `unarchive_agent`. |
| `site_paused` | The agent is paused, so the quick first read cannot run again and no preview invite can be made. | Resume it with `resume_agent` or **Resume** in the console. |
| `cloud_study_off` | A study Voqalize would run in its own cloud: the full study, a refresh, or a re-check of chosen website tools. Voqalize no longer studies websites in its cloud. | Teach the agent with your own coding agent: `start_self_study`, with `focus_actions` to re-check chosen website tools and `feedback` for what did not work ([Self studies](/hosted/self-study/)). |
| `robots_acknowledgement_outdated` | `create_hosted_agent` with an older robots wording. | Pass the current version ([robots.txt](/hosted/security/#robotstxt)). |
| `note_refused`, `too_many_notes`, `l1_too_large` | A note that states a price, stock or reviews; more than 50 notes; a note the core knowledge cannot hold. | [Notes](/hosted/knowledge/#notes). |

The codes beginning `site_` keep the names they shipped with, so code that
matches on them keeps working. The study, draft and invite refusals are on the
page for each step: [Limits](/hosted/limits/) gathers them.

## Read next

- [From creating the agent to a visitor's first call](/hosted/first-call/): the path in order.
- [MCP server](/reference/mcp/): the tools every agent uses.
