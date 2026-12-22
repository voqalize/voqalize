---
title: From creating a hosted agent to a visitor's first call
description: Create the agent, let its quick first read go live, have your coding agent teach it the whole website, paste the script tag; a visitor can then talk to it.
---

You create the agent with a website address, Voqalize reads the main pages, your coding agent teaches it the rest, and a visitor talks to it through
one script tag. A hosted agent's brain is Voqalize's: you may rename it, re-describe it and set its recording default, and its brain, connection mode and credentials are not yours to change.

```text
  you and your coding agent        Voqalize                           a visitor
  ─────────────────────────        ────────                           ─────────
  create the agent ──────────────▶ quick first read
                                     └─▶ starter version, published ─▶ "still learning"
  self study: start, upload ─────▶ checks the upload
                                     └─▶ first taught version, published ▶ the assistant
  paste site.js on your pages ──────────────────────────────────────▶ clicks, talks
  teach it again as pages change ▶ review later versions, publish ──▶ kept current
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

## Teach it the whole website

The quick first read is free and automatic, and it is all Voqalize reads on its
own. Your own coding agent teaches the agent the rest of the website (every
page, forms, website tools, many more facts) with a
[self study](/hosted/self-study/) over [MCP](/hosted/mcp/): it calls
`start_self_study` once `get_agent` shows `website.stage` `quick_ready`, runs
Voqalize's study kit on your machine with your own model account, uploads the
result, and calls `submit_self_study`. The `next` field of
`create_hosted_agent`'s answer says the same.

A study writes:

- what the assistant always knows, in every call;
- the deeper topics it reads when a question needs one;
- every fact, with the page it came from and the quote on that page;
- a map of the website's kinds of page and how to reach them;
- the **website tools**: actions the assistant may run on your pages, such as
  adding an item to the cart or filling a form, each proven by a run on your
  website before it is kept.

When the upload lands, Voqalize **checks** it: every fact's quote is on its
page, the page map reads the pages it claims to, and every website tool passed
its proof. Any failed check refuses the whole upload with its reasons, and your
coding agent fixes it and uploads again. An upload that passes is stored as a
new version.

If your website's bot protection turns the reader away,
[Bot protection and robots.txt](/hosted/security/#if-your-website-blocks-automated-visitors)
says how to let it in.

## The taught version goes live

While the agent has published nothing but its quick first read, the first self
study that stores a `ready_for_review` or `partial` version **publishes
itself** as soon as it is stored, unless the robots agreement was turned off
while it ran: visitors get it on their next page load, with no review. Read
what went live with `get_knowledge_version` and `read_knowledge`, or in the
console's review.

After that, every self study and every knowledge edit waits for review: try it
on your website with a [preview](/hosted/preview/), approve it with
`review_knowledge_version` and publish it with `publish_knowledge_version`
([Review in full](/hosted/review/#review-in-full)).

The published version is now the studied one, and the starter's "still
learning" greeting is gone. This first publish of a studied version also
applies the assistant name, greeting, colors and corner the study chose,
unless a person has already saved their own
([Settings](/hosted/settings/)).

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
