# Voqalize plugin

Build Voqalize voice agents from your coding agent. The plugin adds nine skills
and connects the Voqalize MCP server at `https://app.voqalize.com/mcp/`.

- `build-voice-agent` builds a voice agent from your codebase through the MCP
  server's `start_build_from_code` steps.
- `voice-agent-design`, `voice-sales` and `voice-website-guide` are playbooks:
  what to ask, how to design the agent, what to avoid.
- `stage-author`, `stage-debug`, `stage-explorer`, `stage-move` and
  `stage-review` add Stage to your web app, so the agent can show and do things
  on screen while it talks.

The MCP server asks you to sign in on first use.

In Claude Code, from the `prod` branch (the released plugin; `main` is
development):

```
/plugin marketplace add voqalize/voqalize#prod
/plugin install voqalize@voqalize
```

Install commands for every other coding agent are in the
[repository README](https://github.com/voqalize/voqalize#use-voqalize-from-your-coding-agent).
Documentation: [docs.voqalize.com](https://docs.voqalize.com).

Licensed under the [Apache License 2.0](LICENSE).
