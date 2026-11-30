---
title: Managed agents
description: A voice agent for a website you already run, built by Voqalize from the website's public pages. Managed and custom agents, then the whole path in order, from creating the agent to a visitor's first call, with the rest of the section in reading order.
---

Every agent in your organization has a `type`:

- **A custom agent** runs a brain you write and host. You give it a
  `brain_url` or Cortex credentials and start its sessions from your own app.
  The rest of [Build](/build/) is about custom agents; start at
  [How Voqalize works](/build/session/).
- **A managed agent** is a voice assistant for a website you already run.
  You give Voqalize the website's address. Voqalize reads its public pages
  and writes down what the assistant knows and what it may do on each kind of
  page. The first full study goes live on its own; after that, a change that
  matters waits for a person on your side to review it before visitors hear
  it. Visitors reach it through one script tag. You write no brain and run no
  server.

This section is about managed agents. A managed agent's brain is Voqalize's:
you may rename it, re-describe it and set its recording default, and its
brain, connection mode and credentials are not yours to change. Everything
else about it, its knowledge, studies, previews and settings, is on these
pages. An organization has one managed agent per website.

```text
  you                              Voqalize                           a visitor
  ───                              ────────                           ─────────
  create the agent ──────────────▶ quick first read
                                     └─▶ starter version, published ─▶ "still learning"
  start the full study ──────────▶ full study
                                     └─▶ new version, published ────▶ the assistant
  paste site.js on your pages ──────────────────────────────────────▶ clicks, talks
  review later versions, publish ▶ each one published ──────────────▶ kept current
```

This page follows that path once, from creating the agent to a visitor's first
call. Each later page in this section picks the story up where the one before
left it, and adds what comes after the first call.

## Create the agent

An organization owner or admin creates a managed agent in the console's **Add
a website**, or a coding agent does it with `create_managed_agent` over
[MCP](/reference/mcp/#managed-agent-tools). Both take the website's home page,
an `https://` address on one public host, and the languages the assistant
speaks; English when you choose none. Both may also take the character the
assistant shows, which no study then changes, and a few words about the
website that studies read as context, never as fact. The origin of that
address is the agent's **primary origin**, and an organization has one managed agent per
primary origin.

The answer carries the **snippet**: the script tag for your pages, with the
agent's live key in it. It is shown once. Keep it; you paste it in a later
step.

Creating the agent also asks you to agree that Voqalize may read pages your
`robots.txt` asks crawlers to skip. In the console, adding the website is the
agreement; over MCP it is a separate argument.
[Bot protection and robots.txt](/build/managed-agents/security/#robotstxt) has
the words and how to turn it off.

The new agent's record, from `get_agent`, has `type` `managed`, a `brain_url`
of `null`, and a `website` object: its origins, its `stage`, its published,
preview and latest versions, any study in progress and its
[settings](/build/managed-agents/settings/). Beside it, `versions` lists its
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

## The full study

The quick first read does not count toward the agent's monthly studies. The
agent's first **study**, the full study, does not start on its own: an owner
or admin starts it once the quick first read has finished, whether or not it
produced a version (the `website`'s `stage` on `get_agent` is no longer
`learning`), with **Run full study** in the console or `start_study` with
`kind` `initial` over MCP. It reads the website in depth, can take up to three
hours, and writes a new version from it.

A start is refused with:

| Code | When |
|---|---|
| `quick_study_running` | The quick first read is not done yet. |
| `full_study_running` | Another study of the agent (a full study, a refresh or a self study) is running. |
| `full_study_in_review` | A full study's version waits for review; publish or reject it first. |
| `site_paused` | The agent is paused. |
| `robots_review_required` | A study's version waits for its robots review. |
| `run_limit_reached` | The agent has used its studies for the month ([Limits](/build/managed-agents/limits/)). |

A study writes:

- what the assistant always knows, in every call;
- the deeper topics it reads when a question needs one;
- every fact, with the page it came from and the quote on that page;
- a map of the website's kinds of page and how to reach them;
- the **website tools**: actions the assistant may run on your pages, such as
  adding an item to the cart or filling a form, each proven by a run on your
  website before it is kept.

Before the version is stored, Voqalize **checks** it: every fact's quote is on
its page, the page map reads the pages it claims to, and every website tool
passed its proof. A version that passes is `ready_for_review`; one where some
checks failed is `partial`, and lists them.

If your website's bot protection turns the reader away, the version is
`blocked` instead;
[Bot protection and robots.txt](/build/managed-agents/security/#if-your-website-blocks-automated-visitors)
says how to let it in.

## The first studied version goes live

While the agent has published nothing but a quick first read, the first study
Voqalize runs that stores a `ready_for_review` or `partial` version (the full
study, or a refresh after a full study that failed) **publishes itself** as
soon as it is stored, unless the robots agreement was turned off while it ran:
visitors get it on their next page load, with no review. Where the study found
two facts that disagree, the assistant states neither and tells a visitor to
ask a person until an owner or admin chooses between them
([conflicts on the published version](/build/managed-agents/refresh/#review-in-full)).
Read what went live with `get_knowledge_version` and `read_knowledge`, or in
the console's review.

After that, a refresh publishes itself only when it changes nothing a person
must see, and an edit or a self study always waits for review
([Which versions publish themselves](/build/managed-agents/refresh/#which-versions-publish-themselves)).

The published version is now the studied one, and the starter's "still
learning" greeting is gone. This first publish of a studied version also
applies the assistant name, greeting, colours and corner the study chose,
unless a person has already saved their own
([Settings](/build/managed-agents/settings/)).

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
[CSP](/build/managed-agents/security/#if-your-website-sets-a-content-security-policy)
before the button can load.

## A visitor talks to it

The script reads the agent's settings and shows a button in a corner of the
page. A visitor clicks it and talks. The assistant answers from the published
version and follows the page as the visitor moves through the website: it can
open pages, search, show a section, point at things and, through the website
tools the published version holds, act on the page. It never places an order or
presses a payment control.

Each call is a session of the agent, read back like any other in
[Operate](/operate/) and kept for 30 days. Its `mode` is `live`; a call made
through a [preview](/build/managed-agents/preview/) runs on the same agent with
`mode` `preview`. [What is sent](/build/managed-agents/security/#what-is-sent)
lists exactly what crosses during a call.

## What comes next

The agent is live. The rest of this section, in reading order:

- [Refreshes and review](/build/managed-agents/refresh/): keeping it current,
  which versions publish themselves, and every state a version can be in.
- [Edit the knowledge](/build/managed-agents/knowledge/): changing what the
  assistant knows and may do yourself, through a checked draft.
- [Self studies](/build/managed-agents/self-study/): running a study with your
  own coding agent over MCP, and the upload it sends.
- [Previews and invites](/build/managed-agents/preview/): trying an unpublished
  version on your live website, and letting others try it.
- [Settings](/build/managed-agents/settings/): the assistant, avatar,
  languages, look, where the button shows, and what the assistant may do.
- [CSP, bot protection and data](/build/managed-agents/security/): what your
  website must allow, and what is sent.
- [Roll back, roles and the console](/build/managed-agents/manage/): going back
  to an earlier version, who may do what, and what only the console does.
- [Limits](/build/managed-agents/limits/): every bound in one table.
