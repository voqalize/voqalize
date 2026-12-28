---
title: From creating a hosted agent to a visitor's first call
description: Create the agent, let its quick first read go live, paste the script tag, and teach it more with knowledge edits; a visitor can then talk to it.
---

You create the agent with a website address, Voqalize reads the main pages, a visitor talks to it through one script tag, and you teach it more as you go. A hosted agent's brain is Voqalize's: you may rename it, re-describe it and set its recording default, and its brain, connection mode and credentials are not yours to change.

```text
  you and your coding agent        Voqalize                           a visitor
  ─────────────────────────        ────────                           ─────────
  create the agent ──────────────▶ quick first read
                                     └─▶ starter version, published ─▶ "still learning"
  paste site.js on your pages ──────────────────────────────────────▶ clicks, talks
  knowledge edits and notes ─────▶ review, publish ─────────────────▶ kept current
```

This page follows that path once. Each later page in this chapter picks the story up where the one before left it.

## Create the agent

An organization owner or admin creates a hosted agent in the console's **Add
a website**, or a coding agent does it with `create_hosted_agent` over
[MCP](/hosted/mcp/). Both take the website's home page,
an `https://` address on one public host, and the languages the assistant
speaks; English when you choose none. Both take the character the
assistant shows, which is required and which no study then changes, and may take a few words about the
website that studies read as context, never as fact. The origin of that
address is the agent's **primary origin**, and an organization has one hosted agent per
primary origin, archived ones left out. The new agent counts towards your
[plan's agents](/operate/usage/#agents-per-plan).

The answer carries the **snippet**: the script tag for your pages, with the
agent's live key in it. It is shown once. Keep it; you paste it in a later
step.

Creating the agent also asks you to agree that Voqalize may read pages your
`robots.txt` asks crawlers to skip. In the console, adding the website is the
agreement; over MCP it is a separate argument.
[Bot protection and robots.txt](/hosted/security/#robotstxt) has
the words and how to turn it off.

The new agent's record, from `get_agent`, has `type` `hosted`, a `brain_url`
of `null`, and a `website` object: its origins, its `stage`, its published,
preview and latest versions, any study in progress and its
[settings](/hosted/settings/). Beside it, `versions` lists its
knowledge versions.

## The quick first read

Within minutes of creating the agent, Voqalize reads the website's home page
and up to 10 key pages (about, pricing, contact, FAQ, policies) and publishes
what it found as the agent's first **version**.

A version is one complete, numbered copy of what the assistant knows and may do
on the website. A version is never changed after it is stored; every change
makes a new one. The agent **publishes** one version at a time, and that is
the one visitors are served.

This first version's `origin` is `quick_study`, or `starter` when the quick
read fell back to a simpler one. It answers on every page carrying the snippet
and tells visitors it is still learning the website. It is published
without review, it cannot be edited, and once a studied version replaces it,
it is never published again.

## Teach it more

The quick first read is free and automatic, and it is all Voqalize reads of
the website on its own. To teach the agent more, an owner or admin, or their
coding agent over [MCP](/hosted/mcp/), changes what it knows:

- **A [note](/hosted/knowledge/#notes)** corrects or adds one line, live on
  the next call, with no review.
- **A [knowledge edit](/hosted/knowledge/#knowledge-edits)** opens a draft
  from a stored version and changes it: what the assistant always knows, its
  deeper topics, facts with the page and the quote they came from, the page
  map, regions and website tools. Voqalize checks the draft, reading each new
  fact's page for its quote, and the submit stores a new version that waits for
  [review](/hosted/review/). A draft starts from a studied version; a quick
  first read cannot be edited (`starter_base`), so an agent that has only its
  quick first read takes notes until it has one.
- **For an app whose code you have**, a [codebase study](/hosted/from-your-code/)
  builds the whole agent from the code, and its first version publishes
  itself. It starts from a draft agent rather than from one created here.

If your website's bot protection turns the reader away,
[Bot protection and robots.txt](/hosted/security/#if-your-website-blocks-automated-visitors)
says how to let it in.

## Paste the tag

Paste the snippet just before `</body>` on every page where the assistant may
appear:

```html
<script async src="https://cdn.voqalize.com/sites/site.js" data-key="pk_live_…"></script>
```

- **It is the same script for every website.** Only the key is yours.
- **The key works only on the website's own origins**, so it need not be kept
  secret.
- **The URL never changes.** Publishing a new version needs no change on your
  pages; visitors get it on their next page load.
- **You can paste it at any point.** Until a version is published the script
  shows nothing.

If your website sends a `Content-Security-Policy`, it needs the sources in
[CSP](/hosted/security/#if-your-website-sets-a-content-security-policy)
before the button can load.

## A visitor talks to it

The script reads the agent's settings and shows a button in a corner of the
page. A visitor clicks it and talks. The assistant answers from the published
version and follows the page as the visitor moves through the website: it can
open pages, search, show a section, point at things and, through the website
tools the published version holds, act on the page. It never places an order or
presses a payment control.

Each call is a session of the agent, read back like any other in
[Operate](/operate/). Its `mode` is `live`; a call made
through a [preview](/hosted/preview/) runs on the same agent with
`mode` `preview`. [What is sent](/hosted/security/#what-is-sent)
lists exactly what crosses during a call.

## What comes next

The agent is live. The rest of the chapter is on the [index](/hosted/):
