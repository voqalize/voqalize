---
name: build-voice-agent
description: Build a Voqalize voice agent from this codebase with the Voqalize MCP server. Use when the user asks to add a Voqalize voice agent to their app, optionally for a scenario such as voice-sales or voice-website-guide.
---

# Build a Voqalize voice agent

1. Load the `voice-agent-design` playbook skill first.
2. If the user named a scenario (in their request, or as ARGUMENTS below), such
   as `voice-sales` or `voice-website-guide`, load that playbook skill too.
3. Do the developer interview step from the playbooks with the user before you
   build anything.
4. Call the `whoami` tool of the `voqalize` MCP server to see who is signed in.
5. Call `list_organizations`. Ask the user which organization to build in, by
   name. Pass that organization's slug as `organization` from here on.
6. Call `start_build_from_code` with that organization. Only an organization
   owner or admin can call it. Pass the id of a draft agent the user already
   made, or a `name` for a new one, and your own name as `client`. Follow the
   steps it returns, in order.

If the `voqalize` MCP server is not connected, ask the user to connect it:
`https://app.voqalize.com/mcp/` over HTTP.
