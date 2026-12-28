# demos — runnable Voqalize apps

Each demo is a complete voice app, **co-located in one folder** so a client
developer (or their coding agent) can read one demo end-to-end without hopping
across the tree:

```
demos/<name>/
  frontend/   # a self-contained Vite app — its own package.json, lockfile, build
  backend/    # a thin brain: brain.py (a voqalize.sdk.Brain) + a one-line routes.py
```

Every demo is example code, a live demo on our site, and an integration test.

## Brains run on the voice-runtime node, UIs ship to the apex

A demo's halves deploy to different places, and that split is the whole
architecture:

- **The backend brains** build into **one container** and deploy onto the
  **voice node**, fronted by Caddy at `brain.voqalize.com`
  (`brain.dev.voqalize.com` for dev). A single umbrella FastAPI app
  (`voqalize_demos/umbrella.py`) discovers every co-located backend and hosts
  its brain WebSocket at `/{name}?session_id=…`. That's *all* this container
  does — it's brains only. See `Dockerfile` + `cloudbuild.brains-vm.yaml`.
- **The frontend UIs** (plus the docs) build into a versioned **web artifact**
  (`cloudbuild.web.yaml`) that the voqalize.com site's own build downloads and lays under
  the **apex domain** (`voqalize.com` / `dev.voqalize.com`) at `/demos/{name}`.
  There the browser mints a session same-origin — the apex's Firebase Hosting
  rewrites `/api/*` to the control plane — so nothing about session bootstrap
  touches the brain container.

The **UI path** (`{apex}/demos/{name}`) and the **brain path**
(`wss://brain.voqalize.com/{name}`) are independent: the brain socket lives
on the voice node because Voqalize dials it **server-side**, regardless of where
the browser loads the UI. So a demo's `brain_url` is `wss://brain.voqalize.com/{name}`
— and moving the UI to the apex needed no agent re-provisioning at all.

| Path | Serves | Where |
|---|---|---|
| `{apex}/demos/{name}` | the demo's UI (its own independent Vite build) | apex (Firebase Hosting) |
| `{apex}/api/*` | session bootstrap → control plane (Hosting rewrite) | apex |
| `wss://brain.<env>.voqalize.com/{name}` | the brain WebSocket (Voqalize dials here) | voice node (brains container, behind Caddy) |

## Structure

```
demos/
  manifest.json          # the demo directory: name + title + tagline per demo;
                         #   shipped inside the web artifact next to the demo UIs
  build.mjs              # builds every UI → assembles demos/dist/demos/<name>/
  public/                # the gallery's shared static assets — today, the favicon.
                         #   Every frontend points `publicDir` here, so each demo
                         #   still SHIPS its own copy under /demos/<name>/ while
                         #   there is one file in the tree to keep current.
  Dockerfile                # brains-only Python image (no Node stage)
  cloudbuild.brains-vm.yaml # Build A: brains image → voice node (public repo trigger)
  cloudbuild.web.yaml       # Build B: UIs + docs → versioned web artifact in GCS
  pyproject.toml         # ONE shared backend package (uv) for all demos
  voqalize_demos/        # the shared backend spine
    umbrella.py           # the single FastAPI app: discovers + mounts brain routers
    discovery.py          # scans demos/*/backend, loads each router from source
    session.py            # the shared per-session WebSocket handler (make_brain_router,
                          #   make_openai_brain_router)
    __init__.py           # re-exports GeminiBrain and needs_result_now from voqalize.sdk.gemini
    configure.py          # configure_soon: a config change from a tool, without waiting on the answer
    greeting.py           # hello_for: a one-word hello per demo language
    screen.py             # ScreenState, screen_prose: the screen is read, never remembered
    silent_turn.py        # landed, FallbackLine, PHRASES: a turn that acted and said nothing gets a line of the brain's own
    testing.py            # ScriptedGemini, ScriptedOpenAI: fake model clients for the tests
  <name>/
    frontend/             # the demo UI — a standalone Vite app, built at base /demos/<name>/
      package.json         #   stock @pipecat-ai/client-react + @voqalize/demo-kit: "file:../../shared"
      vite.config.ts       #   base: "/demos/<name>/", dev proxy /api → control plane
      src/config.ts        #   this demo's wiring: organization + agent id + pk (NO voice/language)
      src/…                #   the app
    backend/
      brain.py             # the demo's Brain (an OpenAIBrain for a new demo; GeminiBrain for the rest)
      routes.py            # one line: router = make_brain_router("<name>", lambda llm: <Name>Brain(llm=llm))
      __init__.py          # re-exports NAME, build, router
```

Each **frontend** is fully self-contained (its own `package.json` + lockfile +
`node_modules`); it depends on `@pipecat-ai/client-react`, `@voqalize/client-transport` for the
media, and `@voqalize/demo-kit` (`demos/shared`, the pre-call gate and ambient
ring shared across the gallery).
Each **backend** is thin and
shares the one `voqalize_demos` package; the umbrella discovers routers by
scanning `demos/*/backend`, so nothing binds names in a central registry.

## Adding a demo

`manifest.json` is the demo directory (cards for the `/demos` index) — the runtime
discovers backends and each frontend declares its own connection wiring. To add
`demos/<name>/`:

1. **Backend** — `demos/<name>/backend/`. **A new demo starts on OpenAI**:
   its brain subclasses `voqalize.sdk.openai.OpenAIBrain`. The existing demos stay
   on `GeminiBrain` by decision (2026-10-21); do not move one over as part of
   other work. Run it at `reasoning="medium"`: at `"low"`, GPT-6 Sol skipped
   screen actions it had just promised in our tests.
   - `brain.py`: an `OpenAIBrain` subclass taking `client: AsyncOpenAI`. Every tool returns at once — it reads memory,
     dispatches to the screen and returns — and only the ones that read data the
     model must answer from carry `needs_result_now`; the prompt tells the model
     to say one short line and call in the same response. The rule and the why
     are [Tools](../docs/src/content/docs/build/brain/tools.md).
   - `routes.py`: `NAME = "<name>"`, `def build(client: AsyncOpenAI): return <Name>Brain(client=client)`,
     `router = make_openai_brain_router(NAME, build)`. The host builds one shared
     `AsyncOpenAI` from `OPENAI_API_KEY` the first time a session needs it. (A
     Gemini demo's is the same with `genai.Client` and `make_brain_router`.)
   - `__init__.py`: `from .routes import NAME, build, router`.
   - `demos/tests/test_<name>_e2e.py`: drive it with `ScriptedOpenAI` from
     `voqalize_demos.testing`, in the same `reply` / `call` / `reply_and_call`
     script as `ScriptedGemini`. One difference: `OpenAIBrain` declares a tool's
     pydantic parameter flat, so a scripted call passes its fields
     (`call("open_room", room_id="sea-view")`), not `action={…}`.
     `tests/test_openai_host.py` is a worked example.
   Discovery asserts `NAME` equals the folder name.
2. **Frontend** — `demos/<name>/frontend/`: a standalone Vite app. Copy an
   existing demo's `package.json` / `vite.config.ts` (set `base: "/demos/<name>/"`
   and a unique dev `port`; keep `publicDir: "../../public"`, which is where the
   gallery's favicon lives) / `tsconfig.json` / `index.html` / `.env.example`, and
   a `src/config.ts` declaring only the connection wiring. **Voice and language do
   not live here** — the agent record carries the default and the brain overrides
   it per user (`await session.configure(Config(stt=…, tts=…))`), because that is
   the only place the STT and TTS legs move together. Setting one leg from the page is the
   half-applied-pair bug, and it is silent: the words stay right and only the
   speaker is wrong.
3. **Env** — `VITE_AGENT_ID` / `VITE_PUBLISHABLE_KEY` (this app's
   `.env.example`). For a deploy, add the demo's `VITE_<NAME>_AGENT` /
   `VITE_<NAME>_PK` to `cloudbuild.web.yaml` substitutions (`build.mjs` maps them
   onto the app-local names).
4. **Card** — add an entry (`name`, `title`, `tagline`) to `manifest.json` so it
   shows on the `/demos` index.
5. **Provisioning** — create the agent and point its `brain_url` at
   `wss://{host}/<name>`.

### When the page lives somewhere else

`qween` is the exception the checklist does not cover, and it is deliberate:
its page is someone else's site. The agent is a jewellery consultant on www.qween.com, a design partner's
live shop, and the widget reaches that page through the browser extension in
`qween/extension/` rather than a frontend here — so it has no `frontend/` and is
not in `manifest.json`. The extension carries the site adapter that turns
each of the brain's Actions into a move on Qween's own page; their types are
generated from `qween/backend/brain.py` with `pnpm gen`, and the extension warns
on load about any Action the adapter cannot perform. The catalogue the brain quotes from is Qween's public product feed, read
by `qween/backend/catalog.py` and never quoted once it is a day old.

`kdem` is the same exception again. The agent is Aria, on karnatakadigital.in,
and the page reaches her through a snippet pasted into that site
(`kdem/embed/`), so there is no `frontend/` and no `manifest.json` entry. The pages
she answers from are an approved list in `kdem/backend/knowledge/`, kept fresh
from the site's sitemap by `kdem/backend/knowledge.py`. See `kdem/README.md`.

`avatar`'s brain serves two pages: its own demo at `/demos/avatar`, and the avatar's
documentation page, `/build/avatar/` on the docs site. The docs page's live session is
`docs/src/scripts/avatar-live.ts`, bundled into the docs build by
`docs/src/components/Head.astro` on that page only, with the agent's wiring passed to the
docs step of `cloudbuild.web.yaml` (`_AVATAR_AGENT` and `_AVATAR_PK`, read as
`PUBLIC_AVATAR_AGENT_ID` and `PUBLIC_AVATAR_PK`); the demo reads the same pair as
`VITE_AVATAR_*`. The connect request's `init.surface` tells the brain which page it is
on: the docs page sends `avatar-docs` and gets the avatar explaining itself; anything
else is the demo, a Harry Potter chat with any of thirty characters in any locale its
voice speaks (`avatar/backend/potter.py`). `bin/regen-actions.sh` regenerates both
pages' `actions.gen.ts` from it. `avatar/` stays a demo even though the docs have their
own avatar page (owner, 2026-11-04): one brain and one agent serve both, so its prompt
stays neutral about which page it is on except where `init.surface` says.

`forge` is Flowforge, a voice workflow studio; its design is in
[`forge/README.md`](forge/README.md).

## Rules every demo follows

### Voice on a screen

When an agent drives a screen, the screen carries the detail (menu paths, tables,
steps, balances) and the voice stays short: one or two sentences that point at
what is shown and add the human touch. Never read the screen aloud, and never
cover one answer three ways (speech, an article and a video). A cross-sell is one
natural, optional offer. The knowledge base is for getting the fact right, not
for reciting. **Why:** the listener already sees the screen; a voice that
repeats it is slower than reading and buries the one thing only the voice adds.

### Indian-market demos

The voice is Hindi; the whole screen is English in Latin script, with no
Devanagari anywhere, including push nudges and presenter hints (write those as
romanised Hinglish, e.g. "Volini de do"). Devanagari appears only in speech text
that never renders. Keep LLM tool arguments English-only: orderdesk's brain
rejects a non-ASCII tool argument and makes the model call again
(`orderdesk/backend/brain.py`, "The English-only guard"). **Why:** users in the
trade prefer English on screen and Hindi when talking; that split is the
product insight, and a tool argument in Devanagari is one the catalogue cannot
match.

### A ref-backed store needs its tick in the Provider's memo deps

A store that keeps state in a ref and bumps a `tick` on commit, with the
Provider value in `useMemo(…, [])` and stable children, lets React skip the
subtree, so the screen never updates. Put `tick` (and any React state the value
carries) in the deps, as `forge/frontend/src/store.tsx` does.

### No side effects in a `useState` initializer or a render body

React's StrictMode runs both twice in development, so a side effect there (a
connection opened, a timer started, a module-level flag set) happens twice, or
leaves state the second run trips over. Put it in an effect with a cleanup.
**Why:** the failure shows only in development, so it looks like a broken local
setup rather than a bug, and can go unnoticed for a long time.

### One broken brain can break every demo

`discover()` (`voqalize_demos/discovery.py`) loads every `demos/<name>/backend/`
in one pass, and the umbrella app and every demo test go through it. A backend
whose imports do not resolve is skipped with a warning and drops out of
`/_healthz`'s `demos` list; any other failure while loading it (a syntax error, a
missing `NAME`/`router`/`build`, a `NAME` that disagrees with the folder) raises,
so the umbrella app does not start and no demo test is collected. The brains
deploy would then ship a container that cannot boot, and because the SDK release
runs the demo suite (`release-python-sdk.yml` calls `ci.yml`), a red demo also
blocks the PyPI publish. Before deleting an SDK module, check that no demo
imports it.

## Running it

`pm2 start ecosystem.config.cjs` from the repo root is the supervised path: the
brains umbrella at `brain.local.voqalize.com` and every UI at
`local.voqalize.com/demos/<name>` — the same apex layout production serves, so a
demo mints its session same-origin exactly as it does deployed. Ports are
declared in that file and nowhere else.

Standalone, one demo at a time, no nginx: each demo UI runs on its own Vite dev
server; the backend runs once and serves every brain.

```bash
# Backend (umbrella FastAPI): brains only. No built UIs, no /api proxy in dev.
cd demos && uv run uvicorn voqalize_demos.umbrella:app --reload --port 8080

# A demo UI in dev — standalone, hot reload (proxies /api to the control plane):
cd demos/travel/frontend
cp .env.example .env          # fill in VITE_AGENT_ID / VITE_PUBLISHABLE_KEY
pnpm install --ignore-workspace
pnpm dev                      # open the URL it prints, at /demos/travel/
```

To build and assemble every UI the way the web artifact ships them:

```bash
node demos/build.mjs          # builds the SDK + every UI → demos/dist/demos/<name>/
```

In a deploy `cloudbuild.web.yaml` runs `build.mjs`, tars `demos/dist` + the built
docs + `manifest.json` into a versioned artifact, and the voqalize.com site's build
lays it under the apex. The brains image (`Dockerfile` / `cloudbuild.brains-vm.yaml`)
ships separately, onto the voice node.

## Status

`travel` — the **Travel Advisor** — is the reference demo: a `voqalize.sdk.Brain`
(`demos/travel/backend/`) driven over the inbound path, and a standalone Vite UI
(`demos/travel/frontend/`) built on pipecat (`@pipecat-ai/client-react`) with
`@voqalize/client-transport`, plus `@voqalize/demo-kit`. The remaining demos follow this same shape.

**Every demo has an end-to-end test** (`demos/tests/test_<name>_e2e.py`): the real
brain on a real `brain_server` socket, driven by the conformance `VoqalizeDriver`,
with only the *model* faked — `ScriptedGemini` (`demos/voqalize_demos/testing.py`)
for every demo today, `ScriptedOpenAI` for the OpenAI demos to come; ADK and its `ScriptedLlm` are gone from the repo. Plus
`test_demo_voice_contract.py`, a cross-demo sweep that asserts every demo puts a
**matched** voice/language pair on both legs before its first audio — the one
defect no transcript, log or WER score can see.

```bash
cd demos && uv run pytest tests/
```
