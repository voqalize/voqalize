/**
 * Every URL this site has ever published that no longer exists, and where it
 * went. One map, two consumers.
 *
 * `astro.config.mjs` turns each entry into a redirect for the browser.
 * `src/pages/[...slug].md.ts` turns the same entry into a markdown stub at the
 * old path plus `.md`, because **Astro's static redirects are meta-refresh
 * HTML** — the twin route never runs for them, so an agent that follows
 * `/deploy/inbound.md` out of an `llms.txt` it fetched last week gets a 404
 * where a human gets a working page. Verified in `dist/` on 2026-08-25: the
 * pre-existing `/client/react` redirect emitted `client/react/index.html` and
 * no `client/react.md` at all.
 *
 * On 2026-08-25 the tree went to four sections whose names are their
 * namespaces, which moved sixteen of the twenty-six pages that had shipped. A
 * URL is navigation that survives being copied; these are the copies.
 *
 * Plain `.mjs` for the same reason `sidebar.mjs` is: the Astro config and a
 * `src/pages/` endpoint both import it and neither should have to care how the
 * other's toolchain handles TypeScript.
 */
export const redirects = {
  // Stage is a capability you add, not a chapter of the brain.
  "/build/brain/stage": "/build/stage",

  // Start dissolved into Build — it was the prologue of the next section.
  "/start/session-end-to-end": "/how-it-works",
  "/start/pipecat": "/build/client",
  "/start/what-voqalize-is": "/",

  // Eight namespaces became four. `deploy` described our verb, not the
  // reader's; `client` and `brain` were component names, not places.
  "/deploy/brain-url": "/build/hosting",
  "/deploy/inbound": "/build/hosting#a-route-voqalize-dials",
  "/deploy/cortex": "/build/hosting#a-brain-that-dials-out",
  "/client/handshake": "/build/connect",
  "/client/avatar": "/build/avatar",
  "/brain/testing": "/build/testing",
  "/operate/keys": "/build/keys",
  "/develop": "/design",

  // `@voqalize/client-react` was deprecated 2026-08-24 and its page deleted
  // rather than rewritten. The replacement has since moved too, so this
  // repoints at where it landed rather than chaining through a second hop.
  "/client/react": "/build/connect",

  // Slugs that read wrong without their page open.
  "/operate/logs": "/operate/reading-a-call",

  // The seven Design pages became seven sections of the one page they were
  // always arguing with each other across, on 2026-09-20. Each redirect names
  // the heading it became, so a copied link still lands on the paragraph it was
  // copied for. `voice-points-screen-holds` and `the-turn-budget` are older
  // renames of two of those pages; they now point at the section directly
  // rather than chaining through a hop that no longer exists.
  "/design/voice-points-screen-holds": "/design#voice-points-the-screen-holds",
  "/design/speech-vs-screen": "/design#voice-points-the-screen-holds",
  "/design/the-turn-budget": "/design#the-turn-budget",
  "/design/turn-budget": "/design#the-turn-budget",
  "/design/interruption-and-heard-truth": "/design#interruption-and-heard-truth",
  "/design/misunderstanding-and-reversal": "/design#misunderstanding-and-reversal",
  "/design/parallel-workstreams": "/design#parallel-workstreams",
  "/design/prompt-design": "/design#prompt-design-for-voice",
  "/design/tool-design": "/design#tool-design-for-voice",

  // Folded into the page it was arguing with.
  "/reference/no-provider-slot": "/reference/catalog",

  // The hosting trio became one page on 2026-09-21. `hosting` was a chooser
  // with nothing on it but a comparison table, and each of the other two opened
  // by restating that same choice against the other — so the reader met the
  // decision three times before reading a line about either path. Each redirect
  // names the section it became.
  "/build/inbound": "/build/hosting#a-route-voqalize-dials",
  "/build/outbound": "/build/hosting#a-brain-that-dials-out",

  // `management-api` was a page titled after a thing we do not have, and it
  // opened by saying so. What it actually owns is the one route that takes a
  // key — `sessions.connect` — so it is now `/reference/http-api` and leads
  // with that. The `ak_` reasoning survives on it, further down, as the answer
  // to the question the title used to be.
  "/reference/management-api": "/reference/http-api",

  // The browser side is documented from `@voqalize/client-transport`'s side
  // since 2026-11-04, so the page is named for the reader's client rather than
  // for the library under it. `/start/pipecat` above points straight here
  // rather than chaining through this hop.
  "/build/pipecat": "/build/client",

  // Customers see agents only, of two types, since Part 2 of "Agents for
  // customers" (2026-11-30): the Site Agent became the managed agent, the one
  // Voqalize builds from your website, and the word "site" left the public
  // surface. Each page kept its slug under the new section.
  "/build/site-agent": "/hosted",
  "/build/site-agent/refresh": "/hosted/review",
  "/build/site-agent/knowledge": "/hosted/knowledge",
  "/build/site-agent/self-study": "/hosted/from-your-code",
  "/build/site-agent/preview": "/hosted/preview",
  "/build/site-agent/settings": "/hosted/settings",
  "/build/site-agent/security": "/hosted/security",
  "/build/site-agent/manage": "/hosted/manage",
  "/build/site-agent/limits": "/hosted/limits",
  // 2026-12-11 (owner): the docs were rebuilt top-down for a coding agent.
  // The concept page moved to the root, and managed agents became a chapter of
  // their own at /managed/, outside the build section about agents whose brain
  // you write. Each managed page kept its slug.
  "/build/session": "/how-it-works",
  "/build/managed-agents": "/hosted",
  "/build/managed-agents/refresh": "/hosted/review",
  "/build/managed-agents/knowledge": "/hosted/knowledge",
  "/build/managed-agents/self-study": "/hosted/from-your-code",
  "/build/managed-agents/preview": "/hosted/preview",
  "/build/managed-agents/settings": "/hosted/settings",
  "/build/managed-agents/security": "/hosted/security",
  "/build/managed-agents/manage": "/hosted/manage",
  "/build/managed-agents/limits": "/hosted/limits",
  // 2026-12-21 (founder, platform#642): Voqalize stopped studying websites in
  // its own cloud, so the full study and the refresh left the docs. What was
  // left of the refresh page is versions and review, under its own name.
  "/managed/refresh": "/hosted/review",
  // 2026-12-21 (founder): managed agents are hosted agents, and custom agents
  // self-hosted agents. The chapter moved from /managed/ to /hosted/, each
  // page keeping its slug.
  "/managed": "/hosted",
  "/managed/first-call": "/hosted/first-call",
  "/managed/from-your-code": "/hosted/from-your-code",
  "/managed/knowledge": "/hosted/knowledge",
  "/managed/limits": "/hosted/limits",
  "/managed/manage": "/hosted/manage",
  "/managed/mcp": "/hosted/mcp",
  "/managed/preview": "/hosted/preview",
  "/managed/review": "/hosted/review",
  "/managed/security": "/hosted/security",
  "/managed/self-study": "/hosted/from-your-code",
  "/managed/settings": "/hosted/settings",
  // 2026-12-28 (owner): self studies left the MCP tools with the study kit; a
  // hosted agent is taught from its code (a codebase study) or by knowledge
  // edits. The page went with them.
  "/hosted/self-study": "/hosted/from-your-code",
};
