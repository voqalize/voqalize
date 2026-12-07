---
title: Managed agent CSP, bot protection and data
description: What your website must allow for a managed agent to work, and what crosses when Voqalize reads your website and when a visitor calls. The Content-Security-Policy sources, letting the reader past bot protection, the robots.txt agreement, and exactly what is sent.
---

The earlier pages assumed the snippet loads on your pages and the reader can
reach them ([Managed agents](/build/managed-agents/)). This page covers websites
where one of those needs a change on your side, then lists exactly what is
sent: when Voqalize reads your website, and when a visitor calls.

## If your website sets a Content-Security-Policy

If your website sends a `Content-Security-Policy`, add these sources:

```text
script-src   'wasm-unsafe-eval' https://cdn.voqalize.com
connect-src  https://app.voqalize.com https://signal.voqalize.com https://*.prod.voqalize.com https://cdn.voqalize.com
img-src      https://cdn.voqalize.com
```

- `cdn.voqalize.com` serves `site.js`, the call code it loads on the first
  click, and the avatar and its pictures.
- `app.voqalize.com` is the API: the script reads the agent's settings from it.
- `signal.voqalize.com` is where a call starts: the script asks it for the
  call's voice connection.
- `*.prod.voqalize.com` is where that voice connection is set up; the
  server is chosen when the call starts, so it is a wildcard.
- `'wasm-unsafe-eval'` lets the avatar draw with WebAssembly. It allows
  compiling WebAssembly only: not `eval`, and no other script. Without it the
  page shows the character's still instead of the moving face, and logs a
  warning to the console.

The voice needs no `media-src`: it arrives over the call itself. The avatar
needs no `blob:`: its pictures are decoded without one.

If you added `avatar.voqalize.com`, `blob:` or `media-src blob:` for us
before, those sources keep working and you can remove them.
`avatar.voqalize.com` is another name for `cdn.voqalize.com`. To trial a
change first, send the new policy as `Content-Security-Policy-Report-Only`
beside your current one: the browser reports what it would have refused, and
blocks nothing.

No `style-src` change is needed: the button adds its styles to its own shadow
root as a constructed stylesheet, which `style-src` does not block. A browser
without constructed stylesheets (Safari before 16.4) gets a `<style>` element
instead; to style the button there under a strict `style-src`, add
`'unsafe-inline'`. The voice travels over WebRTC, which a Content-Security-Policy
does not govern.

## If your website blocks automated visitors

Voqalize reads your public pages when a study runs. Bot protection such as
Cloudflare or Akamai may block the reader; the study's version is then
`blocked` and the console says so. The reader sends this user agent:

```text
Mozilla/5.0 (compatible; VoqalizeSiteReader/1.0; +https://voqalize.com/site-reader)
```

Allow requests whose user agent contains `VoqalizeSiteReader/1.0`, then run the
study again.

- **Cloudflare:** add a WAF custom rule where *User Agent* contains
  `VoqalizeSiteReader/1.0`, with the action **Skip** for the features that
  blocked it.
- **Akamai:** add a Bot Manager custom bot definition matching that user agent,
  with the action **Allow**.

An IP allowlist will not work: the reader's addresses change between runs and
are not published.

The reader never signs in, submits a form or buys anything.

If the quick first read is turned away, by an answer of 401, 403, 429 or 503
from `robots.txt` or the home page, the starter version knows nothing about
the website and only says it is still learning. A server error on `robots.txt`
means nothing on the website is read.

## robots.txt

Adding a website in the console shows this notice, and adding the website is
the agreement:

> Adding your site lets Voqalize read all its public pages, including ones
> robots.txt asks crawlers to skip. You can turn this off in Settings.

With that agreement the reader may read pages your `robots.txt` asks crawlers
to skip. Without it, studies obey `robots.txt`, and the reader matches
`robots.txt` groups by its product token, `VoqalizeSiteReader`.

- **Only an organization owner or admin can agree.** The studies of an agent created by
  anyone else obey `robots.txt` until an owner or admin turns reading on in Settings.
- **Over MCP the agreement is opt-in.** `create_managed_agent` takes it as
  `robots_acknowledgement_version`, the version of the wording agreed to; the
  current wording is `2026-10-15-default`. Leave it empty and the agent's studies obey
  `robots.txt`. The answer's `robots_acknowledgement_recorded` says which.
- **An agreement to an older wording counts as none.** Over MCP, an older
  version is refused with `robots_acknowledgement_outdated`.
- **Turning it off and on** is a switch in the console's Settings; there is
  no MCP tool for it. Anyone who may change the agent can turn it off; only an
  owner or admin can turn it back on.
- **Turned off while a study runs**, the study's version must be approved by a
  person, even where it would otherwise have published itself
  ([Which versions publish themselves](/build/managed-agents/refresh/#which-versions-publish-themselves)).

## What is sent

### When Voqalize reads your website

- Public pages only, over the reader above.
- No personal data goes into the knowledge. Reviews and comments your
  customers wrote are left out.

### When a visitor starts a call

The call's start carries the agent, the published version, the page's path with
no query string, the page type, whether it is a preview, and the page's own
language and greeting if it set them. No name, email, account or cookie. The
visitor's voice goes to Voqalize so the assistant can hear it.

### During the call

The assistant follows the page so it can talk about what the visitor sees:

- which page the visitor is on, and its type;
- a short outline of the page: headings, numbered cards and capped text, with
  words searched for in the address masked;
- on an item or listing page, the fields the reviewed version declares, such as
  name, price, options and stock;
- the text of an open dialog, cut short if long;
- on the cart page, the cart's lines: name, quantity and price;
- when the visitor starts speaking, which outline sections and cards are in
  view, what kind of field has focus, and what they just did.

It never receives what a visitor typed into the page. After a form fill it
learns which fields were filled, not their values; after a search, the query's
length. On a visitor's own pages it learns only that the page is private: no
title, no text, and the path cut at the private segment.

### What the assistant can do on the page

It can open pages, search, sort and filter, show a section, open and close a
dialog, choose an option, and point at things. With the agent's `assist`
switches on (the default), and only through website tools a check has proven, it
can also add to the cart, change or remove a cart line, apply a code the
visitor says, switch language, region or currency, type into the website's search
box, and fill a form or a booking up to its final step. A form is sent only
after the visitor has heard its fields read back and said yes. It never
presses payment, checkout or sign-out controls and never places an order.
These limits are enforced by the script on the page, not left to the
assistant's judgment.

### What is kept

Each call is a session in your organization, kept for 30 days like any other: its
events, its transcript and Voqalize's logs. Managed agent calls are not recorded
by default: a managed agent is created with recording off, and the snippet does
not ask for it.
