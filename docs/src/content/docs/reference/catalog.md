---
title: Voice, language and character catalog
description: Every voice, recognizer language and model, avatar character and turn-taking default a session accepts, live at GET /api/v1/catalog.get; read it there rather than from a copy.
---

The catalog lists the values a session's `Config` accepts (recognizer models and
languages, voices, turn-taking settings) and the avatar characters you can mount
beside them, live at `GET /api/v1/catalog.get`. How to choose them, at connect or
from your brain, is [Voice and language](/build/voice-and-language/).

## The live catalog

Voices, languages and characters are published live at:

```
GET https://app.voqalize.com/api/v1/catalog.get
```

It is public JSON: no key, no sign-in, and it may be cached for 60 seconds. The
tables on this page are read from it when the page loads, so none of them is a
copy that has gone stale. To read the catalog from code, fetch that URL.

| Field | Meaning |
|---|---|
| `voices` | Every voice served by id. Each has `id`, `name`, `display`, `engine`, `languages`, `locales` and `default_locale`; see [Voice](#voice-ttsvoice). |
| `open` | Prefixes under which any id is accepted, each with `prefix`, `engine` and `languages`. The engine behind the prefix judges the rest of the id. Often empty. |
| `rules` | In words, how a voice id and a language tag are matched, or `null`. Read it before you send a region tag. |
| `languages` | The languages the recognizer hears, each with `name`, `code`, `display_name` and `stt`; see [Language](#languages-sttlanguages). |
| `characters` | The avatar characters, each with `name`, `gender`, `age`, `ethnicity`, `tags`, `suggested_voices`, `languages`, `locales` and `website_locales`; see [Characters](#avatar-characters). |
| `avatar_package` | The `@voqalize/avatar` release whose characters `characters` lists. |
| `stale` | `{voices, languages}`, each `true` while that list is being re-read. A stale list may be empty or out of date; read it again shortly rather than treating it as the truth. |

A session with no configuration runs in English on both legs, with ack on and
idle detection off.

:::caution[Set both legs of a language, always]
Name a language on `stt` and you must name one on `tts`, or the SDK raises
`ConfigError`. A half-applied language is silent: the words stay right and only
the speaker is wrong. [Voice and language](/build/voice-and-language/#always-set-both-legs)
shows how; [why both halves matter](#why-both-halves-matter) shows what each
half does wrong.
:::

Voices and languages are strings: a voice by its id, a language by its BCP-47
tag. The older `Voice` and `Language` enums still parse, and are deprecated and
frozen: a voice or language added since has no member. A string needs a session
whose `session.can_configure_strings` is true; every Voqalize session
advertises it today.

## Recognizer models

`stt.model` picks the recognizer. The catalog has no `models` field, so this
table is the list, and `SttConfig.model` in the SDK takes these names. Leave it
unset for `audira`.

| `stt.model` | Hears | Pinned spelling |
|---|---|---|
| `audira` (default) | One language for the call, any on the catalog's [`languages` list](#languages-sttlanguages) | `audira-1` |
| `audira-multi` | A caller who moves between English and the languages of India named below | `audira-1-multi` |
| `likhita` | The same languages as `audira-multi`, in the same way | `likhita-1` |

A bare name follows the newest version; a pinned one stays on its version.

**The multilingual models hear** English (`en`), Bengali (`bn`), Gujarati (`gu`),
Hindi (`hi`), Kannada (`kn`), Malayalam (`ml`), Marathi (`mr`), Punjabi (`pa`),
Tamil (`ta`) and Telugu (`te`), and no other language. Spanish, Odia and Urdu,
for example, are heard only by `audira`, one at a time. See
[a caller who switches languages](/build/voice-and-language/#a-caller-who-switches-languages).

## Turn-taking settings

| Setting | Values | Default |
|---|---|---|
| `stt.patience` | `0` (wait least through a pause the turn model is unsure about) to `10` (wait longest) | `3` when unset |
| `idle.timeout_ms` | `0` (off) to `300000` | `0`, so `on_user_idle` never fires until you set it |
| `ack.enabled` | `true` or `false` | on |
| `late.enabled`, `late.after_ms` | on or off; `5000` to `120000` ms | on, `15000` |

A value off the scale is refused. What each one does and when a change lands is
in [the wire reference](/reference/wire/#config--tts-stt-idle-ack-redial-and-late-in-one-message).

## Speech-to-text

### Languages (`stt.languages`)

A language is a BCP-47 tag, such as `es`, `es-MX` or `ta`. The recognizer
matches it by the part before the first hyphen, ignoring case, so `es-MX` is
heard as Spanish. The catalog's `languages` list is what `audira` hears, and the
only complete list: read it there, because the set changes. The
[multilingual models](#recognizer-models) hear fewer. A
language the recognizer hears may have no voice that speaks it, so a session in
it hears no reply until you set a `tts` language a voice does speak. Each entry
has:

| Field | Meaning |
|---|---|
| `code` | The tag to send in `stt.languages`, such as `hi`. |
| `display_name` | The language's English name, such as `Hindi`; a language without one shows its code. |
| `stt` | `true` for a language the recognizer hears. |
| `name` | The deprecated `Language` enum member for it, such as `LANGUAGE_HI`, where one exists; otherwise the code. The enum is frozen, so a newer language is a string only. |

<div id="language-catalog" class="catalog-live not-content">
  <p>Loading the languages from <a href="https://app.voqalize.com/api/v1/catalog.get">app.voqalize.com/api/v1/catalog.get</a>…</p>
</div>

**A language the recognizer does not hear is refused, never substituted.** At
`sessions.connect` it is a `400` `invalid_config` whose `details.code` is
`unsupported_language`, and the message lists the languages the recognizer does
hear. From your brain it is a rejected `configure`. See
[error codes](/reference/errors/#refused-before-your-brain-is-dialled).

A language change applies at the **next end of turn**, never mid-utterance. More
than one language needs a [multilingual model](#recognizer-models), and every
language in the list must be one that model hears.

## Text-to-speech

### Voice (`tts.voice`)

Every voice comes from Aurivox, our own speech model. The name joins the Latin
*auris* (ear) and *vox* (voice): the link between hearing and speaking. Its
versions are numbered, and the current one is Aurivox-1.

A voice id names the model version and the voice:

- `aurivox-1/aditya` is pinned to Aurivox-1. This is the form the catalog
  lists and the one to send when the voice must not change under you.
- `aurivox/aditya` always speaks with the newest version, which today is
  Aurivox-1.

The voices Voqalize serves are the catalog's `voices` list, voice by voice.
Each entry has these fields:

| Field | Meaning |
|---|---|
| `id` | What you send as `tts.voice`, such as `aurivox-1/aditya`. Matched without regard to case. The part before the `/` names the model and its version; there is no other model selector. |
| `name` | The deprecated `Voice` enum member for it, where one exists; otherwise the `id`. Send the `id`. |
| `display` | A human name for the voice, and whether it sounds male or female. |
| `languages` | The languages this voice speaks, as bare codes. |
| `locales` | The locales it speaks, each with `locale` (such as `es-419`), `language`, `display_name`, `accent` and `primary`. |
| `default_locale` | The locale used when `tts.language` is empty. |
| `engine` | The engine behind the voice. |

A tag with a region matches only a voice that lists that exact locale: `es-AR` is
refused for a voice that lists `es-419`, and no other region of the language
stands in. A bare code (`es`) takes the language's default region when the voice has that
locale, else the voice's `primary` locale for the language. A voice with no `locales` matches by the part before the
first hyphen. The catalog's `rules` says the same in full.

<div id="voice-catalog" class="catalog-live not-content">
  <p>Loading the voices from <a href="https://app.voqalize.com/api/v1/catalog.get">app.voqalize.com/api/v1/catalog.get</a>…</p>
</div>

### Language (`tts.language`)

What `tts.language` means depends on the voice, which is why the table states it
per voice:

- Most voices are **cloned** from a reference recording, one per language they
  speak. `aurivox-1/aditya` speaking `hi` and `aurivox-1/aditya` speaking `en`
  read from different recordings.
- A voice whose accent comes from its model (its **checkpoint**) speaks only
  the language that model was trained on.

**A pairing the voice cannot speak is rejected**, not served in the wrong
language. The rejection names the languages that voice does speak.

The legs may differ on purpose. An Assamese call answered in the voice's Hindi
recording is a configuration you write down:

```python
from voqalize.sdk.wire import Config, SttConfig, TtsConfig

Config(
    stt=SttConfig(languages=["as"]),   # understood in Assamese
    tts=TtsConfig(language="hi"),   # spoken in Hindi
)
```

## Avatar characters

The characters [the avatar](/build/avatar/) mounts are the catalog's
`characters` list, for the `@voqalize/avatar` release `avatar_package` names.
Pass a `name` as the avatar's `character`.

| Field | Meaning |
|---|---|
| `name` | What you pass as `character`, such as `emily`. |
| `gender` | The character's presented gender. |
| `age` | `{min, max}`, the age range the face reads as. |
| `ethnicity` | A list of words from a closed vocabulary. |
| `tags` | A list of words from a closed vocabulary, such as `formal`. |
| `suggested_voices` | Voice ids that suit the face, best first. Advice only: nothing checks the voice a session sets against the face it shows. |
| `languages` | The languages the first suggested voice speaks. |
| `locales` | The locales the character's first suggested voice speaks, as for a voice. |
| `website_locales` | The locales the character can be given on a [hosted agent](/hosted/). |

A face and a voice are chosen separately: set the session's voice and language
yourself, on both legs, as [Voice and language](/build/voice-and-language/)
shows. Each name below opens that character on the avatar page.

<div id="character-catalog" class="catalog-live not-content">
  <p>Loading the characters from <a href="https://app.voqalize.com/api/v1/catalog.get">app.voqalize.com/api/v1/catalog.get</a>…</p>
</div>
<script src="/voice-catalog.js" type="module"></script>

## Why both halves matter

Each half fails on its own, quietly, in a different way:

| Half wrong | What you get | How you find out |
|---|---|---|
| `tts.language` | The right words in the wrong speaker: Hindi read by the voice's English recording sounds like a non-native accent | **By ear only.** The words are correct, so transcription-based scoring is blind to it |
| `stt.languages` | What the user says is transcribed in the wrong language | Garbled transcripts, blamed on the model |

Voqalize never substitutes for either: a language the chosen voice does not
speak is refused at connect, or as a rejected `configure` from your brain.

Voqalize runs recognition and synthesis itself, so there is no speech provider
to configure and no provider key in your deployment.

## Read next

- [Voice and language](/build/voice-and-language/): set these per session, and switch mid-call.
- [The wire](/reference/wire/#the-control-leg): the `Config` fields and when each change lands.
- [Error codes](/reference/errors/): what a refused configuration looks like.
- [The avatar](/build/avatar/): mount a character beside the call.
