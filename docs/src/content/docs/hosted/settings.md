---
title: Hosted agent settings
description: "Settings change how the assistant looks and behaves, not what it knows: every key, its default, and how a save goes live on the next page load."
---

How the assistant looks and behaves on your pages is set in the agent's **settings**, separately from what it knows, which is in versions. The first studied publish filled them in for you ([the first call](/hosted/first-call/#the-first-studied-version-goes-live)).

Settings belong to the agent, not to a version: a save is live on the next
page load, with no new version and no review. An owner or admin changes them
in the console or with `update_agent_settings` over
[MCP](/hosted/mcp/).

## Change settings over MCP

`update_agent_settings(organization, agent_id, settings, expected_updated_at="")`.

- **`settings` is a JSON merge patch** over `website.settings` as `get_agent` shows
  it. Name only what changes: an object merges key by key, `null` puts a key
  back to its default, and a list (such as `voice.languages` or
  `assist.tools_off`) is replaced whole.
- **Pass the `website.updated_at` you read** as `expected_updated_at`. If the
  agent's website changed since (any write to it moves that time, not only a
  settings save), nothing is saved and the call is refused with
  `site_changed`; read the agent and send the patch again.

The agent's name and description are not settings. Change them, and its
[recording](/operate/recordings/) default, with `update_agent`, as for any
agent; a hosted agent takes no other change there
([Hosted agents](/hosted/first-call/)).

## Keys

| Key | Default | Sets |
|---|---|---|
| `assistant_name` | `Assistant` | The name on the button and in the call; at most 40 characters. |
| `greeting` | none | The assistant's first words; at most 160 characters. A page can override it ([tag options](#options-on-the-tag)). |
| `avatar.enabled` | `true` | Whether the call shows an animated character. |
| `avatar.character` | none: required | Which character; the [catalog](/reference/catalog/) lists them. Every agent stores one: creating an agent without a character is refused (`character_required`), and there is no default face or voice. The console preselects one, but the choice is saved explicitly. A character picked when the agent is created is final. |
| `voice.languages` | English | The languages the assistant speaks, each a [locale](#languages-are-locales), such as `en-IN`, `hi-IN`, `es-MX` or `es-419`. |
| `voice.default_language` | the first language chosen when the agent is created | The one calls start in; one of `voice.languages`. |
| `voice.instructions` | none | Per language, plain text the assistant follows when it speaks that language, such as the currency to say prices in: `{"hi-IN": "…"}`. Each key one of `voice.languages`, spelled as it is stored there; each text at most 500 characters. |
| `colours.accent`, `.background`, `.text` | derived | The button's colors, each `#rrggbb`. |
| `position` | `bottom-right` | `bottom-right` or `bottom-left`. |
| `show_on.include` | `["/**"]` | Path globs where the button shows. |
| `show_on.exclude` | `[]` | Path globs where it never shows; these always win. |
| `hours` | none (always) | `{timezone, weekly: [{day, open, close}]}`, `day` `mon` to `sun`, times `HH:MM`. Outside them the button is hidden. `timezone` defaults to `Asia/Kolkata`. |
| `human_contact` | from the study | `{phone, email, whatsapp, url}`: how the assistant tells a visitor to reach a person. |
| `assist` | all on | What the assistant may do; below. |
| `idle` | none (off) | What the assistant does when a visitor goes quiet, step by step, and when it ends the call; [below](#when-a-visitor-goes-quiet-idle). |

The first publish of a studied version sets `assistant_name`, `greeting`,
`colours` and `position` to what the study chose, unless a person has saved
settings by then. Any save counts, of any key, and keeps the study's choices
out of every one of those keys. No later study changes them.

Path globs match the path only, not the query: `**` matches across `/`, `*`
within one segment, `?` one character, and a trailing `/**` also matches the
folder itself.

### The voice follows the character

Each character speaks in its own voice, so the voice is not a setting: it is
set from `avatar.character`, whatever the patch says. With the avatar off the
agent keeps the voice it had. A character none of whose voices speaks every
one of the agent's languages is refused.

Pick a character who speaks all the agent's languages: Emily for `en-US` with
`es-MX` or `pt-BR`, Aditya for `en-IN` with `hi-IN`, Javier for `es-ES`.

### Retired characters and voices

Some faces and voices are retired: they are no longer offered, and naming one
is refused (`character_retired`). An agent that stored one before it was
retired is served with a replacement of the same gender, which speaks every one
of its languages, and its voice follows the new character.

### Languages are locales

Each of the agent's languages is a **locale**: a language and a region,
written `ll-RR` (`en-IN`, `pt-BR`) or `ll-NNN` (`es-419`, Latin America). Each
locale is its own language: `es-ES`, `es-419` and `es-MX` are three, and
`en-GB`, `en-US` and `en-FR` (English with a French accent) are three. A
locale is read in any case and with `_` for `-`, and stored in its normal
form: `es_mx` is `es-MX`.

A bare code (`hi`) or a language name (`hindi`, `english`) is still read:

- **When the agent is created** (`create_hosted_agent`, the console's Add a
  website), it is stored as the locale the agent's character speaks it in:
  `english` is `en-IN` for Aditya and `en-US` for Emily. Languages left out
  are English in the same way: `en-US`, or the picked character's English
  (`en-IN` for Aditya).
- **In a settings save**, it is stored as sent. A call then speaks it in the
  locale the agent's voice has for it: the language's usual region when the
  voice has it (`en-US`, `es-ES`, `pt-PT`, `fr-FR`, `-IN` for the languages of
  India), else the voice's first locale for that language. Agents saved before
  locales keep their names, read the same way.

The locales an agent can be created with, each spoken by at least one
character; `create_hosted_agent` refuses any other with
`language_set_unvoiced`. A settings save checks less: only that each value
names a language Voqalize knows and, with the avatar on, that the character is
one offered for those languages.

| Language | Locales |
|---|---|
| English | `en-US`, `en-GB`, `en-IN`; with an accent: `en-DE`, `en-ES`, `en-FR`, `en-IT`, `en-MX`, `en-PL`, `en-RO` |
| Spanish | `es-ES`, `es-419`, `es-MX` |
| Portuguese | `pt-BR`, `pt-PT` |
| Languages of India | `hi-IN`, `bn-IN`, `gu-IN`, `kn-IN`, `ml-IN`, `mr-IN`, `or-IN`, `pa-IN`, `ta-IN`, `te-IN` |
| European languages | `bg-BG`, `cs-CZ`, `da-DK`, `de-DE`, `el-GR`, `fi-FI`, `fr-FR`, `hr-HR`, `hu-HU`, `it-IT`, `nl-NL`, `pl-PL`, `ro-RO`, `ru-RU`, `sk-SK`, `sv-SE`, `uk-UA` |

A call never changes voice, so one character's own voice must speak every one
of the agent's languages. Which locales each character can be given is
`website_locales` on each of `characters` in the [catalog](/reference/catalog/),
the list to trust where it and this table differ.

Both say what a character can speak, not what the assistant can understand. It
understands a visitor only in a language on the catalog's
[`languages` list](/reference/catalog/#languages-sttlanguages), which has fewer
of the European languages. Check yours is there before you create the agent:
creating it does not check.

### What the assistant may do: `assist`

Each switch is on unless turned off.

| Switch | Turns off |
|---|---|
| `forms` | Filling forms the study declared, and sending one after the visitor confirms. |
| `search_box` | Typing into the website's search box. |
| `account_pages` | The button on visitors' own pages, where the assistant only points at a section. |
| `cart_pages` | The button on cart, checkout and payment pages, where the assistant only looks. |
| `cart_edits` | Changing a cart line's quantity or removing it. |
| `coupon` | Applying a code the visitor says. |
| `switchers` | Switching language, region or currency. |
| `bookings` | Filling a booking flow up to its confirm step. |
| `rating` | Saying an item's live rating. |
| `site_tools` | Every website tool. |
| `open_actions` | Website tools that change something on the page reversibly. |

`assist.tools_off` lists website tools turned off one by one.

### When a visitor goes quiet: `idle`

Off unless you set it: with no `idle`, the assistant waits quietly and never
ends a call because of silence. Set it, and the assistant takes steps while a
visitor says nothing, in order:

```json
{"idle": {"levels": [
  {"after_s": 30, "intent": "Gently check whether they have any other question about what you were just discussing."},
  {"after_s": 15, "intent": "Ask whether they are still there, and say you cannot hear them."},
  {"after_s": 15, "intent": "Say you will wait a few more seconds, and then you will have to end the call."},
  {"after_s": 10, "intent": "Thank them for visiting, say goodbye politely and end the call.", "end_call": true}
]}}
```

| Field | Rule |
|---|---|
| `levels` | 1 to 6 steps, run in order. |
| `after_s` | 5 to 300: seconds of silence before this step, counted from when the assistant last spoke, so the steps above run after 30, 45, 60 and 70 seconds. |
| `intent` | 1 to 300 characters: what the assistant should do at this step, in your words. |
| `end_call` | `true` on the last step only: the assistant says that step's line, then ends the call. Without it, the assistant stays quiet after the last step and the call goes on. |

How it behaves:

- **The words are the assistant's, not yours.** Each intent is an instruction,
  never a line read out: the assistant writes its own sentence from it, in the
  language of the call, from what the visitor was talking about and what it
  knows about your business.
- **Back to step 1** whenever the visitor speaks or opens another page, so a
  visitor reading or clicking around is never hung up on.
- **Words only.** At a silence step the assistant only speaks; it opens no
  page and uses no tool.
- **Interrupting the goodbye keeps the call.** If the visitor speaks during the
  last step's line, the call goes on and the steps start again.
- Live from the next call. The intents are never sent to your pages.

**Keep every intent general.** A step can come during any conversation (a
product, a refund, opening hours), so an intent that names one thing is out of
place in all the others:

| Instead of | Write |
|---|---|
| "Add the blue sofa to their cart." | "Offer help with the next step of what they were doing." |
| "Tell them about our refund policy." | "Gently check whether they have any other question about what you were just discussing." |
| "Open the contact page." | "Ask whether they are still there, and say you cannot hear them." |

More intents that fit any call: "Briefly sum up where you left off and ask if
they would like to carry on.", "Say you may not be hearing them and suggest
they check their microphone.", "Say goodbye warmly and tell them they can start
a new call any time."

`"idle": null` turns it off. In the console it is **Settings → When a user
goes quiet**, with these examples one click away.

## Refusals

Nothing is saved when a patch is refused:

| Code | Means |
|---|---|
| `language_unsupported` | A value that is not a locale, code or name of a language Voqalize knows. |
| `character_language_unsupported` | No voice of that character speaks every one of the agent's languages. |
| `character_required` | The agent is created without a character. Every agent stores one; there is no default. |
| `character_retired` | That character is retired and no longer offered. |
| `accent_low_contrast` | The accent color is hidden by the background; the message names one to use. |
| `site_archived` | The agent is archived, and takes no changes until you restore it in the console. |
| `site_changed` | The agent's website changed since `expected_updated_at`. |

## Options on the tag

A page can set a few options for itself on the snippet's tag:

| Attribute | Does |
|---|---|
| `data-language="hi-IN"` | The language a call on this page starts in. It must be one of the agent's `voice.languages` or its `voice.default_language`, spelled as stored there (a locale on an agent created with locales, a name such as `hindi` on an older one), in any case; any other value is ignored. |
| `data-greeting="…"` | The assistant's first words on this page. Plain text of at most 280 characters; tags and invisible characters are removed, and a longer value is ignored. |
| `data-hide="1"` | Hide the button on this page. `true`, `yes` and an empty value also count. |

## Options from your page's code

A page your website builds without a full reload can set the same options in
script, before or after `site.js` loads:

```html
<script>
  window.VoqalizeSite = { greeting: "Looking for a gift? I can help.", language: "en-IN" };
  // after site.js has loaded:
  // window.VoqalizeSite.configure({ hide: true });
</script>
```

The keys are `hide`, `greeting`, `language` and `pageType`. `language`
follows the same rule as `data-language`. `pageType` names
one of the website's page types (letters, digits, `_` and `-`) when the address
alone does not say which kind of page this is. A value set in code beats the
tag, a later value beats an earlier one, and an invalid value falls through to
the tag and then to the agent's settings. Reassigning `window.VoqalizeSite` and
calling `configure` both take effect at once.

## Where the button shows

The button shows where `show_on` allows and inside `hours`. On top of that:

- **Your visitors' own pages** (account, orders, addresses and the like): the
  button shows unless `assist.account_pages` is off. The assistant reads
  nothing there and can only point at a section and help the visitor leave.
- **Cart, checkout and payment pages:** the button shows unless
  `assist.cart_pages` is off. The assistant only looks; on the cart page it
  reads the cart's lines.
- **Pages that change state by being opened** (sign-out, account deletion,
  emptying the cart): never.

Your own `show_on` exclusions always win.

## Pause the assistant

**Pause** in the console turns the agent's live key off: the button no longer shows on your pages and
no visitor call starts, while the snippet stays where it is. Nothing stored
changes. [Previews](/hosted/preview/) still work; the quick first read cannot run
again and no new preview invite can be made. **Resume** turns it back on.
Pausing a paused agent, or resuming one that is not paused, changes nothing.

A paused agent still counts towards your plan's agents and keeps its website
address. To free both, archive it: [Pause or archive](/hosted/manage/#pause-or-archive).

## In the console only

- **Pause and resume:** see [Pause the assistant](#pause-the-assistant).
- **Goals:** what the assistant leads visitors towards. A patch over MCP never
  changes them.
- **The robots agreement:** whether the reader may read pages `robots.txt`
  asks crawlers to skip ([robots.txt](/hosted/security/#robotstxt)).
