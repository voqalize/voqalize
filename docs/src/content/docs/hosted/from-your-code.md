---
title: A hosted agent from your codebase
description: A codebase study has your coding assistant read the app's own code, write the hosted agent's knowledge bundle, check it with check_code_study and upload it; test it on localhost, then point it at the public address when the app goes live.
---

A **codebase study** builds a hosted agent from your app's code instead of its
live website. Your coding assistant reads the repository, writes the agent's
[knowledge bundle](/hosted/bundle/), marks the parts of the page the agent may
show where the code has no fixed hook, checks the bundle with Voqalize, and
uploads it. Voqalize then runs the brain, as for any [hosted agent](/hosted/).
It works before the app is public: you test it on `http://localhost:<port>`
and give it the public address when you deploy.

Everything the assistant needs is on this page and
[The knowledge bundle](/hosted/bundle/). It needs a shell, standard tools
(`grep`, `tar`, `sha256sum`, `curl`) and the Voqalize MCP tools. No browser,
and the app's dev server need not run. Voqalize hands out no program to run.

## When to choose it

[Choose hosted or self-hosted](/build/from-your-code/#3-choose-hosted-or-self-hosted)
puts the two kinds side by side, and the choice is yours. A hosted agent fits a
publicly accessible website, and Voqalize runs its brain. A self-hosted agent
fits an app behind a sign-in: your server runs the brain with your own model,
and it can reach your private data, APIs and database
([A self-hosted agent, end to end](/build/from-your-code/#a-self-hosted-agent-end-to-end)).
Choosing a hosted agent does not lock you in: you can build a self-hosted agent for the same app later.

## The flow

```text
  your coding assistant                              Voqalize
  ─────────────────────                              ────────
  start_code_study ────────────────────────────────▶ draft becomes hosted;
                                                      start.json: bundle, upload URL, snippet
  read the code, add data-stage-* marks,
  write the bundle, pack it, take its SHA-256
  upload ─────────────── bundle.tar.gz ────────────▶ stored, not yet checked
  check_code_study ────────────────────────────────▶ problems, or ok
  submit_code_study ───────────────────────────────▶ collecting: the same checks
  get_code_study ◀──────────────────────────────────  stored: the first version is live
```

## 1. Start the study

The assistant asks you two things first: the address the app is served from,
and which [character](/reference/catalog/) the agent should be (there is no
default). The address is the app's intended public one (`https://` on one
public host), or `http://localhost:<port>` of your dev server to test before it
is public.

It then calls `start_code_study` with the agent, `url`, `character`, your
languages, and the repository and commit it is reading. On a draft that call
makes it a hosted agent, keeping its id and name; `url` and `character` are
required then. On an agent it already converted it starts another study. The
study expires 24 hours after it starts.

The assistant saves the whole answer as `start.json` in a working folder
outside the repository. Its keys:

- `run_id`: the study.
- `bundle`: who the bundle is for (`site_id`, `run_id`, `origins`, `name`,
  `languages`); the manifest copies it.
- `upload`: where the packed bundle goes (`attempt`, `method`, `url`,
  `headers`, `max_bytes`, `expires_at`). The URL is a secret: never print, log
  or commit it.
- `format`: the link to [The knowledge bundle](/hosted/bundle/).
- `steps`: the steps of this page, in short.
- `agent`: its `id`, `converted_from_draft`, `primary_origin`, `origins` and
  `built_from`.
- `live_key`: `prefix` and `snippet`, the one script tag that puts the agent
  on the app's pages.
- `local_testing`: the `http://localhost:<port>` origins the agent answers on,
  and when each expires.

Never commit `start.json`, the upload URL or the bundle into the repository.

## 2. Read the code

Work from the source, in this order: what the site is for and its main calls
to action, its routes, its copy, then the components behind each page.

**Good first sources:**

- A **FAQ**: a `faq.mdx`, a FAQ data file, a FAQ section's array. Usually the
  best single source of facts.
- **About, pricing, plans and policy** pages or data files
  (`pricing-data.js`, `content/privacy.md`).
- **Route lists** the app keeps for itself: a `routes.ts`, a sitemap
  generator, an `llms.txt` generator. Often the whole page map in one read.
- The **navigation and footer** components: the site's own words for its main
  pages and calls to action.
- The repository's README or `AGENTS.md`: how the site is built and which
  folders are content.

**Where the routes are:**

| Built with | Routes come from |
|---|---|
| Next.js app router | `app/**/page.tsx` (`app/[locale]/about/page.tsx` is `/about`; `(group)` folders add nothing; `[slug]` is a page type, not a page) |
| Next.js pages router | `pages/**` (`pages/pricing.tsx` is `/pricing`; `_app`, `_document` and `api/` are not pages) |
| Gatsby | `src/pages/**`, plus the pages `gatsby-node` creates (one page type per template) |
| React Router, Vue Router, other client routers | The route table (`createBrowserRouter`, `<Route path=...>`, `routes: [...]`) |
| Static generators (Hugo, Jekyll, Eleventy, Astro) | The template or content files, and the generator's render code for special cases |
| Server frameworks (Rails, Django, Laravel, Express) | The routes file (`routes.rb`, `urls.py`, `routes/web.php`, `app.get(...)`) |
| Any | A sitemap generator or `public/sitemap.xml`, and redirects (`next.config`, `vercel.json`, `_redirects`) |

Map public pages only. Never map checkout, payment, cart edits, sign-in,
account or other private pages, an admin or editor, or an API route.

**Where the copy is:**

- **In the markup**: JSX text, template text, `aria-label="..."`.
- **Translation catalogues**: `messages/<locale>.json`,
  `locales/<locale>/*.json`, `*.ftl`, `*.po`, `config/locales/*.yml`. The
  markup then holds a key (`t("applyNow")`). Read the default language's
  catalogue, the first of `start.json`'s `bundle.languages`. When the loader
  merges several files for one locale, the file merged last wins.
- **Content folders**: `content/`, `posts/`, `*.md`, `*.mdx`. Docs, blogs
  and handbooks are pages the agent can open, not knowledge to copy whole.
- **Data files**: arrays of plans, features, FAQs or team members.

**Content loaded at run time** (a product list from an API, events from a
CMS, a version number from a release server) is not in the repository. Never
invent it or fill it in from memory. Say in L1 that it is on the page, route
its questions to `["live:page"]`, and name it in `report.md`.

**Languages.** Write L1, L2 and the questions in the default language, as the
site's own copy says it. `brief.json` and `stage.json` take language codes
(`en`), never names. A page-map path is one path: on a site whose locales live
under a prefix (`/es/...`), map the default language's path. Map the
languages `start.json` lists, even when the code has catalogues for more.

## 3. Write the bundle

[The knowledge bundle](/hosted/bundle/) has every file, its schema and a
complete example. From what you read:

- **Routes** become the page map (`pages[]`), and each kind of page a page
  type. The home page `/` is required.
- **Sections worth showing** (a pricing table, tabs, an FAQ, a form) become
  regions: components of their page type, each with a short `label` in the
  site's words. A part the visitor only looks at is a region, never a tool.
- **Calls to action** ("Book a visit", "Request a quote", "Start free")
  become goals. The assistant points at one; the visitor presses it. A
  payment, checkout or sign-in control is never a goal.
- **The business's facts** become `knowledge/L1.md` and, for topics visitors
  ask about in depth, L2 topics.
- **The questions visitors ask** become `questions.json`, each routed to its
  answer.
- **What the site is for**, its visitors and each one's next step become
  `brief.json`.
- **The words for each move** become `stage.json`.
- **Your notes for the reviewer** become `report.md`.
- `manifest.json`, `discovery.json` and the two knowledge stubs are copied
  from the bundle page, with the start answer's values.

## 4. Find each element

Regions, goals and tools find their elements by locators. Change the app's
code only when you must. Take the **first** of these that fits:

1. **An existing `data-testid`** (also `data-test`, `data-qa`):
   `{"test_id": "pricing-table"}`.
2. **A hand-written, unique HTML `id`**: `{"id": "pricing"}`, written in the
   source as `id="pricing"` or from a constant. An id rendered by `.map()`
   from a list a person typed in a file (`{slug: "use-cases"}` then
   `<section id={s.slug}>`) counts. Never an id built from a counter or an
   index (`` id={`card-${i}`} ``), from API or CMS data, from `useId()`, or
   made by a UI library (`radix-…`, `headlessui-…`, `mui-12`).
3. **An `aria-label`, or a role and its accessible name**, only when the site
   has **one language**: `{"role": "button", "name": "Book a visit"}`. The
   words are the site's own and fixed: written in the markup, or the default
   language's text of a translation key. Give the whole label.
4. **Only when none fits, add a mark** to the markup:
   `data-stage-thing="<value>"` on the element itself, found by
   `{"data_attr": {"name": "data-stage-thing", "value": "<value>"}}`. Not in
   a component a page renders many times. A responsive copy of the same
   button may carry the same mark. These are edits to your repository, and
   you ship them with the app.

### Each marker appears once

Voqalize never sees your repository, so the assistant checks this itself:
**every `test_id`, `id` and `data_attr` value the adapter uses is written
exactly once in the source** (a responsive copy aside). A value that is
missing finds nothing on the page; one written twice, or inside a loop, finds
several elements. For example:

```sh
grep -rn --include='*.tsx' --include='*.jsx' --include='*.html' \
  -e 'data-stage-thing="treatment-faq"' -e "data-stage-thing='treatment-faq'" src/ app/
grep -rnw --include='*.tsx' -e 'id="appointment-form"' -e "id={\"appointment-form\"}" src/ app/
```

Adapt the file types and folders to the app. Read each hit: a value inside a
`.map(`, `{{#each}}` or `{% for %}` loop, or in a component a page renders
twice, is not unique on the page. For an aria-label or role name, find the
words in the markup or in the default language's catalogue.

## 5. Decide the website tools

A tool is a click or a fill the agent makes so the visitor can go on: open a
tab whose panel holds cards, filter, sort or page a listing, load more, fill a
form. **When in doubt, leave the tool out**: the agent still opens pages and
shows regions, and a version with only a page map, regions and goals is fine.

**Read what each click does.** Before you write a tool that clicks, open the
handler of every control it clicks (its `onClick`, the link's `href`, the
form's `onSubmit` or `action`) and follow it to what it changes. Keep the tool
only when every click:

- **looks**: opens, expands, scrolls, shows a tab or a dialog; or
- **navigates**: goes to a page, or changes a filter, sort or page of a
  listing.

Leave the tool out when a click **commits** the visitor (books, pays, submits
their details, signs in or up, subscribes, posts, votes) or **changes what
they own** (the cart, a wishlist, saved items, settings). Make that control a
goal. Write each tool's classification in `report.md`, with the file and line
of the handler you read.

**Forms.** A form of the app's own code may get a `fill_form` tool: the agent
types the details the visitor gives and reads them back; **the visitor
presses Send**. It needs:

- the form and every field in the app's own code: not an iframe, a HubSpot,
  Salesforce, Typeform, Google Forms, Calendly or Tally form, or a script that
  draws the form at run time;
- a `form` component whose root and every typed field are found as above,
  each field with its `fields` entry (`label`, `type`, `purpose`, `required`,
  `max_length`);
- no secret field: never a password, card, security code, sign-in code or
  national id number;
- consent controls in `consent_parts`, never ticked, and the send button in
  `point_only_parts` and a goal;
- the title `Fill in a form` or `Fill in a form: <the form's name>` and the
  fixed description of the bundle example;
- steps that only type (`type_text`, and `choose_option` for a select) and
  look: no click, key press or page load;
- not a sign-in, sign-up, account, early-access, waitlist or newsletter form.

Never write a `submit_form` tool.

### What ships

Voqalize runs no tool against your app before it ships, so it judges each
tool on its definition:

- **A tool ships** when every element it uses is found by a `test_id`, a
  hand-written `id`, a `data_attr`, or (on a one-language site) an aria-label
  or a role and name, and it passes the danger rules: no guarded template but
  `fill_form`, no `undo`, no click on a send button, consent control or
  point-only part, and no label, id or URL that pays, checks out, logs out,
  commits the visitor, adds to the cart, answers a consent banner or acts on
  what the visitor owns.
- **A tool that does not** is taken out of the version, with a review note
  naming it and why. It is not a refusal. A `site.<tool id>` move in
  `stage.json` for that tool is, so add such a move only for a tool that
  ships.
- **Every tool that ships is flagged for review**: try it on a call. A form
  fill is flagged "not tried on the live site yet; test it once".
- The page's script still judges every request a tool makes during a call.

## 6. Pack, upload and check

Pack the bundle as one gzip tar of its files and take the SHA-256 of the
`.tar.gz` ([Pack it](/hosted/bundle/#pack-it)), then `PUT` it to
`upload.url` with every header in `upload.headers`
([Upload it](/hosted/bundle/#upload-it)).

Then call `check_code_study(organization, run_id, bundle_sha256)`. It checks
the upload exactly as the submit will, and stores nothing. It answers
`{ok, problems, upload}`:

- **`ok` false**: each problem is `{code, path, message}`. Fix the files, pack
  again, upload to the `upload` it gives (each URL takes one upload), and
  check again. After `upload_missing` (nothing arrived) that is the same
  attempt's target; after any other problem it is a new one.
- **`ok` true**: `upload` is `null`; submit with the same `bundle_sha256`.

[What the server checks](/hosted/bundle/#what-the-server-checks) lists the
checks and their codes.

## 7. Submit and wait

`submit_code_study(organization, run_id, bundle_sha256, repo, commit, paths)`
starts the same checks in the background. `paths` are the repository files
you changed to add marks, then the folders you read (`["app/", "messages/"]`),
at most 200.

`get_code_study(organization, run_id)` reports `collecting`, then `stored`
with `result_version`, or a `refusal` that lists each problem and the next
`upload`. A refused upload is fixed, packed, uploaded and submitted again.

The agent's **first** stored version publishes itself, so it answers at once.
Every later study waits for a person's review, like any version
([Versions and review](/hosted/review/)). Coverage below its target stores the
version as `partial`, which still publishes.

## 8. Paste the snippet and try a call

The assistant pastes `live_key.snippet` into the app's root layout, keeping
the key in the app's config rather than in a commit. You run the app on the
local address and talk to it. Try each tool that shipped once, every form fill
above all. Another port is `allow_local_testing(organization, agent, port)`,
which answers with the same snippet.

In production a local address is allowed for **7 days** at a time. After that
a call from it is refused with `403 origin_not_allowed`, whose message names
`allow_local_testing`; calling it again allows the address for another 7 days.
The key itself and public addresses never expire.

The assistant ends by telling you which files it changed (the marks you ship
with the app), which tools ship and which do not and why, and whether the
version went live.

## 9. Give it the public address

When the app goes live, `set_website_url(organization, agent, url)` sets its
public `https://` address, claims it for this agent and adds its `www.` twin.
The live key keeps its value, so the same snippet works on the public pages.
Local addresses stay allowed until their 7 days end. A later call replaces one
public address with another, and pages on the old one stop working at once.

## What is checked, and what is not

A codebase study reads no live page, so the checks that need one are not run:

- **Not checked**: no fact is matched against a page, and no tool is run.
  `facts.jsonl` is optional; the facts are prose in the knowledge. Whether
  each marker is in your source is yours to check (above).
- **Checked**: the upload's safety, every schema, the size limits, the
  required files, no instructions to the assistant in the knowledge, the
  stage against the tools that ship, the list of things the agent must never
  do, and the locator lint.

## Teach it again

When the app changes, run another codebase study the same way: on an agent it
already converted, `start_code_study` starts a new one, and its version waits
for review. For one wrong fact, a [note](/hosted/knowledge/#notes) or a
[knowledge edit](/hosted/knowledge/#knowledge-edits) is quicker.

## Read next

- [The knowledge bundle](/hosted/bundle/): every file, the limits, packing and the checks.
- [MCP tools for hosted agents](/hosted/mcp/#build-from-your-code): every argument and refusal.
- [Settings](/hosted/settings/): how the assistant looks and behaves.
