/**
 * The site's own ordering, in one place.
 *
 * Two things need it and they must not drift: Starlight's sidebar (the human
 * reading the site) and `llms.txt` (the agent reading the tree). It lives here
 * rather than inline in `astro.config.mjs` so that adding a page is one edit,
 * not two — a second copy of a table of contents is a second thing to forget.
 *
 * Plain `.mjs` on purpose: `astro.config.mjs` and a `src/pages/` endpoint both
 * import it, and neither has to think about how the other's toolchain handles
 * TypeScript.
 *
 * Each section owns its URLs
 *
 * **A URL is navigation that survives being copied.** Until 2026-08-25 ours did
 * not: pages grouped under "Build" lived at `/deploy/`, `/client/`, `/brain/`
 * and `/operate/`, so the path predicted nothing about the section and the
 * section predicted nothing about the path. A human reading the sidebar never
 * noticed. An agent reading `llms.txt` has no sidebar — the path is the only
 * structure it sees, and we had made the path lie.
 *
 * So each section has its own namespace, and its name describes the reader's
 * next decision.
 *
 *   (root)   /how-it-works/ the one conceptual page: brain, Voqalize, the call
 *   Rules    /rules/      what production taught us, one rule per page
 *   Overview /overview/   examples, support and current status
 *   Build    /build/      everything you write, from ten minutes to the whole
 *                         SDK surface — including the capabilities you add to
 *                         an agent that already works (voice and language,
 *                         Stage, the avatar, video), which the sidebar groups
 *                         as "Add capabilities" without a namespace of their own
 *   Design   /design/     what changes when the output is spoken
 *   Operate  /operate/    keeping it working: troubleshooting, production
 *   Reference /reference/ the contracts, consulted from every section
 *   Hosted   /hosted/     agents whose brain Voqalize runs; a chapter of its
 *                         own, last in the list and linked once from the apex
 *
 * 2026-12-11 (owner): the tree was rebuilt top-down for a coding agent reading
 * from the MCP handshake. `build/session` became `how-it-works` at the root,
 * the rules got their own section, and managed agents moved to `/managed/` (renamed hosted agents at `/hosted/`
 * on 2026-12-21) as
 * a self-contained chapter at the end. Every index page (the apex, each hub,
 * `/rules/`) is a list of one-line entries whose hook is the point itself;
 * every leaf opens with its point. A page's `description:` is its index line,
 * and it is what `llms.txt` prints.
 *
 * 2026-11-04: "Start here" leads with the concept page (`build/session`, "How
 * Voqalize works") and the quickstart, so the first two clicks are the model
 * and a working call; Stage moved to `build/stage` because it is a capability
 * added to an agent, not a chapter of writing a brain.
 *
 * `Start` was dissolved into Build on the same day. Its three pages were the
 * prologue of the next section — the Build hub opened by sending the reader back
 * out to two of them — and the site was telling one story four times at four
 * lengths. `what-voqalize-is` merged into the apex; the other two are
 * `build/session` and `build/client` (then `build/pipecat`).
 *
 * **The IA is built top-down from the MCP handshake.** L0 is the paragraph the
 * MCP server hands a coding agent; L1 is the apex; L2 is evaluation plus the
 * four task-oriented hubs; L3 is what they link to. Task sections therefore
 * answer at `/{section}.md`. Overview is deliberately a decision page rather
 * than another hub.
 *
 * Diátaxis governs how a page is *written* and is declared per page. It is
 * deliberately not the navigation: the reader would have to classify their own
 * problem before they could move.
 *
 * ── Naming rules, earned the hard way ───────────────────────────────────────
 *
 * **A slug may not name an internal service.** `pygato` and `vql-stt` are ours
 * and appear nowhere a customer reads. `cortex` is the one exception and it is
 * a deliberate one — `design/lexicon.yaml` carries **Cortex** as sanctioned
 * vocabulary for the relay, because a reader has to name the thing they dial —
 * but it still loses as a *slug*, because a slug is read by someone who has met
 * the concept and not the name.
 * `/deploy/cortex` became `/build/outbound` because an agent that has read only
 * the handshake has met the concept and never the name. It is now a section of
 * `/build/hosting`, which is where the choice between the two paths is made.
 *
 * **A slug is read without its page.** In `llms.txt` it is a path and one line.
 * `/client/handshake` lost to `/build/connect` because "handshake" is three
 * different things here — WebRTC's, TLS's, and the MCP paragraph's own word for
 * itself.
 *
 * ── What is still missing ───────────────────────────────────────────────────
 *
 * Sections arrive as their pages do; a `slug` here must resolve or the build
 * fails. **A page that is an outline carries a `:::note[Scaffold]` aside**, and
 * that is a rule a reader and a checker can both apply — the marker was on
 * three of nine outlines until 2026-08-25, which made it mean nothing, and
 * `design/facts.yaml` now counts it.
 *
 * **No page carries it today.** `reference/management-api` was the last, and
 * it was held open on a product decision rather than on effort: it described a
 * bearer-key HTTP API the control plane does not have. That decision was taken
 * on 2026-08-26 — MCP is the programmatic management surface and the console is
 * the interactive one. The page then stayed titled after the absence and
 * opening with it, which is a page that answers a question before establishing
 * that anyone asked it; on 2026-09-21 it became `reference/http-api` and now
 * opens with the route that does exist, `sessions.connect`. The `ak_` reasoning
 * is still there, under "Why management is MCP and not a bearer key".
 *
 * `build/quickstart` left the list on 2026-08-25; the other eight —
 * `build/brain/{speaking,actions,tools,context,transcripts}`,
 * `build/existing-agent`, `reference/brain` and `reference/errors` — were
 * written from source and verified against it on 2026-08-26.
 *
 * The avatar is one page, `build/avatar`. A character is a name the runtime
 * fetches, so there is no faces page and no authoring page to write: there is
 * nothing on the customer's side to author.
 *
 * No version appears in that page, and none should. The number lives once in
 * `design/facts.yaml` as `avatar.npm.version`, and the package README is the
 * reference that moves with it.
 *
 * ── Design is one page, and that is deliberate ──────────────────────────────
 *
 * It had seven under it until 2026-09-20. They were one argument seen from
 * seven sides — the two channels, the turn budget, heard truth, reversal,
 * parallelism, the prompt, the tool — and every one of them opened by restating
 * the other six before it could start, because none of them stands up alone.
 * Splitting an argument across seven URLs made the sidebar look like a
 * curriculum and made the writing repeat itself. So the section is one page
 * with a heading for each, each old URL redirects to the heading it became
 * (`src/redirects.mjs`), and the sidebar entry is the page rather than a hub
 * over pages.
 *
 * This is not the rule for the other sections. Build and Reference are lookup:
 * a reader arrives knowing which page they want and a URL per topic is what
 * they need. Design is read once, in order, by someone who does not yet know
 * what they are looking for.
 */
export const sidebar = [
  {
    label: "Start here",
    items: [
      { label: "How Voqalize works", slug: "how-it-works" },
      { label: "Quickstart", slug: "build/quickstart" },
      { label: "Build from your codebase", slug: "build/from-your-code" },
      { label: "Use a coding agent", slug: "build/coding-agent" },
      { label: "Examples", slug: "overview/examples" },
    ],
  },
  {
    label: "Rules for a voice brain",
    collapsed: true,
    items: [
      { label: "All the rules", slug: "rules" },
      { label: "Speak with every action", slug: "rules/speak-with-the-action" },
      { label: "Cover a turn that came back silent", slug: "rules/silent-turn" },
      { label: "Start with substance", slug: "rules/start-with-substance" },
      { label: "The greeting is a fixed line", slug: "rules/fixed-greeting" },
      { label: "Write for the ear", slug: "rules/write-for-the-ear" },
      { label: "Answer first, then stop", slug: "rules/answer-first" },
      { label: "Tools return in 20 ms", slug: "rules/tool-budget" },
      { label: "Identity comes from init", slug: "rules/identity-from-init" },
      { label: "A read the user waits on owes an answer", slug: "rules/needs-result-now" },
      { label: "The tool result is the script", slug: "rules/result-is-the-script" },
      { label: "Short handles, never tokens", slug: "rules/short-handles" },
      { label: "The model never hears a secret", slug: "rules/no-secrets-to-the-model" },
      { label: "State comes from your backend", slug: "rules/state-from-backend" },
      { label: "Read the screen, don't remember it", slug: "rules/read-the-screen" },
      { label: "Never block on the UI or a person", slug: "rules/never-block" },
      { label: "Actions are small and repeatable", slug: "rules/small-actions" },
      { label: "Survive a cancelled turn", slug: "rules/cancel-safe" },
      { label: "History is what the user heard", slug: "rules/history-is-heard" },
      { label: "Expect false interruptions", slug: "rules/false-interruptions" },
      { label: "Patience is a trade-off", slug: "rules/patience" },
      { label: "Switch language only on evidence", slug: "rules/language-evidence" },
      { label: "End only after goodbye", slug: "rules/end-on-goodbye" },
      { label: "Reasoning changes what the agent does", slug: "rules/model-reasoning" },
      { label: "Size your brain's host", slug: "rules/size-the-host" },
      { label: "Turn on redial before you redeploy", slug: "rules/redial" },
      { label: "Health first", slug: "rules/health-first" },
      { label: "Test in text, then dial", slug: "rules/test-in-text" },
      { label: "On mobile, check the network first", slug: "rules/mobile-network" },
    ],
  },
  {
    label: "Build an agent",
    items: [
      { label: "Overview", slug: "build" },
      {
        label: "The brain",
        items: [
          { label: "Overview", slug: "build/brain" },
          { label: "Speaking", slug: "build/brain/speaking" },
          { label: "Actions", slug: "build/brain/actions" },
          { label: "Tools", slug: "build/brain/tools" },
          { label: "Context and history", slug: "build/brain/context" },
          { label: "Transcripts and heard truth", slug: "build/brain/transcripts" },
          { label: "TypeScript types", slug: "build/brain/typescript" },
        ],
      },
      { label: "Test the brain", slug: "build/testing" },
      { label: "Write the brain in Go", slug: "build/go-sdk" },
      { label: "Write the brain in Node.js", slug: "build/node-sdk" },
      { label: "Use another agent framework", slug: "build/existing-agent" },
      { label: "Designing for voice", slug: "design" },
      {
        label: "Ship it",
        items: [
          { label: "Deploy the brain", slug: "build/hosting" },
          { label: "Keys and authentication", slug: "build/keys" },
          { label: "Connect your app", slug: "build/connect" },
          { label: "Client libraries", slug: "build/client" },
          { label: "Android and Flutter apps", slug: "build/mobile" },
        ],
      },
    ],
  },
  {
    label: "Add capabilities",
    items: [
      { label: "Voice and language", slug: "build/voice-and-language" },
      { label: "Stage", slug: "build/stage" },
      { label: "The avatar", slug: "build/avatar" },
      { label: "Camera and screen", slug: "build/video" },
    ],
  },
  {
    label: "Operate",
    items: [
      { label: "Overview", slug: "operate" },
      { label: "Troubleshooting", slug: "operate/troubleshooting" },
      { label: "Reading a call back", slug: "operate/reading-a-call" },
      { label: "Recordings", slug: "operate/recordings" },
      { label: "Copy recordings to your storage", slug: "operate/copy-recordings" },
      { label: "Going to production", slug: "operate/production" },
      { label: "Usage and limits", slug: "operate/usage" },
    ],
  },
  {
    label: "Reference",
    items: [
      { label: "Overview", slug: "reference" },
      { label: "Brain API", slug: "reference/brain" },
      { label: "The wire", slug: "reference/wire" },
      { label: "RTVI messages", slug: "reference/rtvi" },
      { label: "Voice, language and character catalog", slug: "reference/catalog" },
      { label: "Error codes", slug: "reference/errors" },
      { label: "Voqalize public API", slug: "reference/public-api" },
      { label: "HTTP API", slug: "reference/http-api" },
      { label: "MCP server", slug: "reference/mcp" },
      { label: "Retired names", slug: "reference/retired-names" },
      { label: "Status and support", slug: "overview/status" },
    ],
  },
  {
    label: "Hosted agents",
    collapsed: true,
    items: [
      { label: "Overview", slug: "hosted" },
      { label: "First call, end to end", slug: "hosted/first-call" },
      { label: "Versions and review", slug: "hosted/review" },
      { label: "Edit the knowledge", slug: "hosted/knowledge" },
      { label: "From your codebase", slug: "hosted/from-your-code" },
      { label: "The knowledge bundle", slug: "hosted/bundle" },
      { label: "Previews and invites", slug: "hosted/preview" },
      { label: "Settings", slug: "hosted/settings" },
      { label: "CSP, bot protection and data", slug: "hosted/security" },
      { label: "Roll back, roles and the console", slug: "hosted/manage" },
      { label: "Limits", slug: "hosted/limits" },
      { label: "MCP tools for hosted agents", slug: "hosted/mcp" },
    ],
  },
];
