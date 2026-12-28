---
title: Hosted agents
description: A hosted agent is a voice agent whose brain Voqalize runs from a knowledge base your coding agent writes and uploads, from your app's code or your public website, installed with one script tag; this chapter is self-contained.
---

A hosted agent is one whose brain Voqalize runs for you, from a knowledge base
your coding agent writes: it reads your app's code, or your public website, and
uploads what it learned. A person on your side reviews what matters, and
visitors reach the agent through one script tag. You write no brain and run no
server. A self-hosted agent, whose brain your server runs with your own model,
is in the [main docs](/how-it-works/); [Choose hosted or self-hosted](/build/from-your-code/#3-choose-hosted-or-self-hosted)
puts the two side by side. An organization has one hosted agent per website,
and its plan sets how many agents it can have, both kinds counted together
([Agents per plan](/operate/usage/#agents-per-plan)).

Hosted agent was called `managed agent` until 2026-12-21
([Retired names](/reference/retired-names/)).

**The path**

- [From creating the agent to a visitor's first call](/hosted/first-call/) — Create the agent, let its quick first read go live, paste the script tag, and teach it more with knowledge edits; a visitor can then talk to it
- [Versions and review](/hosted/review/) — Each study or edit writes a new version and a review decides whether visitors get it; this page says which versions publish themselves and names every state a version can be in
- [Edit the knowledge](/hosted/knowledge/) — Correct what a hosted agent knows with a note at once, or with a checked draft that becomes a new version for review
- [A hosted agent from your codebase](/hosted/from-your-code/) — A codebase study has your coding assistant read the app's own code, write the hosted agent's knowledge bundle, check it with check_code_study and upload it; test it on localhost, then point it at the public address when the app goes live
- [The knowledge bundle](/hosted/bundle/) — A hosted agent's version is built from a bundle: a gzip tar of a fixed set of JSON and markdown files. Every file, its schema, what a codebase study must write, the limits, how to pack it and its SHA-256, and what the server checks
- [Previews and invites](/hosted/preview/) — A preview lets a person try an unpublished version on your live website through the Voqalize Preview extension, with no sign-in

**Running it**

- [Settings](/hosted/settings/) — Settings change how the assistant looks and behaves, not what it knows: every key, its default, and how a save goes live on the next page load
- [CSP, bot protection and data](/hosted/security/) — Add the Content-Security-Policy sources, let the reader past bot protection, agree to the robots.txt notice, and see exactly what is sent
- [Roll back, roles and the console](/hosted/manage/) — Roll back by publishing an earlier version, replace a lost live key, and see who may do what and which steps only the console takes
- [Limits](/hosted/limits/) — Every bound on hosted agents, studies, uploads, drafts, knowledge, settings and preview invites, and what happens past it
- [MCP tools for hosted agents](/hosted/mcp/) — The tools that create and run a hosted agent over MCP: create it, teach it with your coding agent, edit its knowledge, share previews, change settings, and the error codes they return
