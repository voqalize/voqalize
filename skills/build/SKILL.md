---
name: build
description: Build a Voqalize voice agent from this codebase with the Voqalize MCP server. Use when the user asks to add a Voqalize voice agent to their app, optionally for a scenario such as sales or website-guide.
---

# Build a Voqalize voice agent

Scenario: $ARGUMENTS

1. If a scenario is named above (for example `sales` or `website-guide`), load
   the playbook skill of that name first. Do its developer interview step with
   the user before you build anything. With no scenario, skip this step.
2. Call the `whoami` tool of the `voqalize` MCP server to see who is signed in.
3. Call `list_organizations`. Ask the user which organization to build in, by
   name. Pass that organization's slug as `organization` from here on.
4. Call `start_build_from_code` with that organization. Pass the id of a
   draft agent the user already made, or a `name` for a new one, and your own
   name as `client`. Follow the steps it returns, in order.

If the `voqalize` MCP server is not connected, ask the user to connect it:
`https://app.voqalize.com/mcp/` over HTTP.
