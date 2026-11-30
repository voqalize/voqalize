---
title: The Site Agent
description: A voice assistant for a website you already run, built by Voqalize from the site's public pages. The whole path in order, from adding the site to a visitor's first call, with the rest of the section in reading order.
---

The Site Agent is a voice assistant for a website you already run. You give
Voqalize the site's address. Voqalize reads its public pages and writes down
what the assistant knows and what it may do on each kind of page. The first
full study goes live on its own; after that, a change that matters waits for a
person on your side to review it before visitors hear it. Visitors reach it through one
script tag. You write no brain and run no server.

A voice agent you build yourself, with your own brain, needs none of this;
start at [How Voqalize works](/build/session/) instead.

```text
  you                              Voqalize                           a visitor
  ───                              ────────                           ─────────
  add the site ──────────────────▶ quick first read
                                     └─▶ starter version, published ─▶ "still learning"
  start the full study ──────────▶ full study
                                     └─▶ new version, published ────▶ the assistant
  paste site.js on your pages ──────────────────────────────────────▶ clicks, talks
  review later versions, publish ▶ each one published ──────────────▶ kept current
```

This page follows that path once, from adding the site to a visitor's first
call. Each later page in this section picks the story up where the one before
left it, and adds what comes after the first call.

## Add the site

An organization owner or admin adds the site in the console's **Add a site**, or a
coding agent does it with `create_site` over [MCP](/reference/mcp/#site-agent-tools).
Both take the site's home page, an `https://` address on one public host, and
the languages the assistant speaks; English when you choose none. Both may
also take the character the assistant shows, which no study then changes, and
a few words about the site that studies read as context, never as fact. The
origin of that address is the site's **primary origin**, and an organization
has one site per primary origin.

The answer carries the **snippet**: the script tag for your pages, with the
site's live key in it. It is shown once. Keep it; you paste it in a later step.

Adding the site also asks you to agree that Voqalize may read pages your
`robots.txt` asks crawlers to skip. In the console, adding the site is the
agreement; over MCP it is a separate argument.
[Bot protection and robots.txt](/build/site-agent/security/#robotstxt) has the
words and how to turn it off.

## The quick first read

Within minutes of adding the site, Voqalize reads its home page and up to 10 key pages (about, pricing, contact, FAQ, policies)
and publishes what it found as the site's first **version**.

A version is one complete, numbered copy of what the assistant knows and may do
on the site. A version is never changed after it is stored; every change makes a
new one. The site **publishes** one version at a time, and that is the one
visitors are served.

This first version's `origin` is `quick_study`, or `starter` when the quick
read fell back to a simpler one. It answers on every page carrying the snippet
and tells visitors it is still learning the site. It is published without
review, it cannot be edited, and once a studied version replaces it, it is
never published again.

## The full study

The quick first read does not count toward the site's monthly studies. The
site's first **study**, the full study, does not start on its own: an owner or
admin starts it once the quick first read has finished, whether or not it
produced a version (`get_site`'s `stage` is no longer `learning`), with
**Run full study** in the console or `start_discovery` with `kind` `initial`
over MCP. It reads the site
in depth, can take up to three hours, and writes a new version from it.

A start is refused with:

| Code | When |
|---|---|
| `quick_study_running` | The quick first read is not done yet. |
| `full_study_running` | Another study of the site (a full study, a refresh or a self study) is running. |
| `full_study_in_review` | A full study's version waits for review; publish or reject it first. |
| `site_paused` | The site is paused. |
| `robots_review_required` | A study's version waits for its robots review. |
| `run_limit_reached` | The site has used its studies for the month ([Limits](/build/site-agent/limits/)). |

A study writes:

- what the assistant always knows, in every call;
- the deeper topics it reads when a question needs one;
- every fact, with the page it came from and the quote on that page;
- a map of the site's kinds of page and how to reach them;
- the **site tools**: actions the assistant may run on your pages, such as
  adding an item to the cart or filling a form, each proven by a run on your
  site before it is kept.

Before the version is stored, Voqalize **checks** it: every fact's quote is on
its page, the page map reads the pages it claims to, and every site tool passed
its proof. A version that passes is `ready_for_review`; one where some checks
failed is `partial`, and lists them.

If your site's bot protection turns the reader away, the version is `blocked`
instead; [Bot protection and robots.txt](/build/site-agent/security/#if-your-site-blocks-automated-visitors)
says how to let it in.

## The first studied version goes live

While the site has published nothing but a quick first read, the first study
Voqalize runs that stores a `ready_for_review` or `partial` version (the full
study, or a refresh after a full study that failed) **publishes itself** as
soon as it is stored, unless the robots agreement was turned off while it ran: visitors get
it on their next page load, with no review. Where the study found two facts
that disagree, the assistant states neither and tells a visitor to ask a
person until an owner or admin chooses between them
([conflicts on the published version](/build/site-agent/refresh/#review-in-full)).
Read what went live with `get_site_version` and `read_site_knowledge`, or in
the console's review.

After that, a refresh publishes itself only when it changes nothing a person
must see, and an edit or a self study always waits for review
([Which versions publish themselves](/build/site-agent/refresh/#which-versions-publish-themselves)).

The published version is now the studied one, and the starter's "still
learning" greeting is gone. This first publish of a studied version also
applies the assistant name, greeting, colours and corner the study chose,
unless a person has already saved their own
([Settings](/build/site-agent/settings/)).

## Paste the tag

Paste the snippet just before `</body>` on every page where the assistant may
appear:

```html
<script async src="https://cdn.voqalize.com/sites/site.js" data-key="pk_live_…"></script>
```

- **It is the same script for every website.** Only the key is yours.
- **The key works only on the site's own origins**, so it need not be kept
  secret.
- **The URL never changes.** Publishing a new version needs no change on your
  pages; visitors get it on their next page load.
- **You can paste it at any point.** Until a version is published the script
  shows nothing.

If your site sends a `Content-Security-Policy`, it needs the sources in
[CSP](/build/site-agent/security/#if-your-site-sets-a-content-security-policy)
before the button can load.

## A visitor talks to it

The script reads the site's settings and shows a button in a corner of the
page. A visitor clicks it and talks. The assistant answers from the published
version and follows the page as the visitor moves through the site: it can
open pages, search, show a section, point at things and, through the site tools
the published version holds, act on the page. It never places an order or
presses a payment control.

Each call is a session in your organization, read back like any other in
[Operate](/operate/) and kept for 30 days.
[What is sent](/build/site-agent/security/#what-is-sent) lists exactly what
crosses during a call.

## What comes next

The site is live. The rest of this section, in reading order:

- [Refreshes and review](/build/site-agent/refresh/): keeping it current,
  which versions publish themselves, and every state a version can be in.
- [Edit the knowledge](/build/site-agent/knowledge/): changing what the
  assistant knows and may do yourself, through a checked draft.
- [Self studies](/build/site-agent/self-study/): running a study with your own
  coding agent over MCP, and the upload it sends.
- [Previews and invites](/build/site-agent/preview/): trying an unpublished
  version on your live site, and letting others try it.
- [Settings](/build/site-agent/settings/): the assistant, avatar, languages,
  look, where the button shows, and what the assistant may do.
- [CSP, bot protection and data](/build/site-agent/security/): what your site
  must allow, and what is sent.
- [Roll back, roles and the console](/build/site-agent/manage/): going back to
  an earlier version, who may do what, and what only the console does.
- [Limits](/build/site-agent/limits/): every bound in one table.
