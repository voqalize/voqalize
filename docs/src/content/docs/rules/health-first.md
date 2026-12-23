---
title: Health first
description: When users click join and nothing happens, call get_session_health before reading any log; it counts failed joins, shows them by hour and names the callers who never got in.
---

When users say they clicked join and nothing happened, call the `get_session_health` MCP tool before you look at logs. Your brain's logs and Voqalize's cannot show a join that never reached Voqalize.

**Why:** A failed join is a session your backend created with an `sk_` key that nobody connected to before its token expired. The user clicked to join, and their browser never sent the call request. Voqalize never heard from that browser, so there is no log and no recording for the session, and no brain code ran. Hunting through logs for it finds nothing. The usual cause is on the user's machine: a kiosk or lockdown browser whose allowlist lacks the host named in `webrtcRequestParams.endpoint`, a browser extension, or a corporate filter. `get_session_health` is the one place that counts these.

**How to apply:**

- Call `get_session_health` with your organization's slug. Add `agent_id` (from `list_agents`) to scope it to one agent. `since` and `until` bound a session's `created_at`. With neither, the window is the last day, and it may be at most a week.
- Read `summary` first: a plain sentence to start from.
- Then `joins_failed`, `joins_started` and `failed_share` for the window, and `hours`, the same split by UTC hour.
- `stuck_callers` groups failed joins by the labels your client sent (`metadata`, and the scalar fields of `init`, such as an interview id), and lists each label that failed more than once. `got_in` says whether a later session under that label connected. Failed joins whose session carried no labels are counted in `unlabelled_failed_joins`, so label your sessions to see who they were.
- `truncated` means the window held more sessions than one read scans. Narrow it for exact counts.
- To read one stuck caller, use `get_session` (its `events` say how far it got), or `list_sessions` with `state="expired"` and the same window.

```json
{
  "tool": "get_session_health",
  "arguments": {
    "organization": "your-org",
    "agent_id": "agent_123",
    "since": "2026-12-10T00:00:00Z",
    "until": "2026-12-11T00:00:00Z"
  }
}
```

Sessions minted with a publishable `pk_` key are not joins, since an embed mints a session on page load. Their expiries are `page_load_expired` and are not counted here.

If health is clean and a call still failed, the session reached Voqalize. Then read it back by id ([Reading a call back](/operate/reading-a-call/)).

Related: [Size your brain's host](/rules/size-the-host/) · [On mobile, check the network first](/rules/mobile-network/) · [Troubleshooting](/operate/troubleshooting/) · [MCP reference](/reference/mcp/)
