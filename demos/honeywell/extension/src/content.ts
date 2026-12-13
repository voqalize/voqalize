/**
 * Emily on Honeywell Buildings: the page's half of the call.
 *
 * Honeywell's pages are theirs and we change nothing in them. This script is
 * injected into the page's own JavaScript world (the manifest's
 * `"world": "MAIN"`) on buildings.honeywell.com, and starts the shared page
 * host from `@voqalize/stage/extension` with what is Honeywell's: the
 * adapter (`honeywell-actions.ts`), the spotlight in Honeywell red, and
 * Emily's face.
 *
 * The call lives in the holder (`holder.ts`), an offscreen document every
 * Honeywell tab follows, so a full page load changes nothing on the call.
 *
 * Nothing here decides what Emily says or shows. The prompt, the tools and
 * the map of the site live in the brain, `demos/honeywell/backend/`.
 */

import { createAvatar, listCharacters, preloadAvatar } from "@voqalize/avatar";
import { defineSiteExtension } from "@voqalize/stage/extension";

import { honeywellAdapter } from "./honeywell-actions";
import { HONEYWELL, RING } from "./site";

declare const __VOQALIZE__: { apiBase: string; agentId: string; publishableKey: string };

const CHARACTER = "emily";

defineSiteExtension({
  site: HONEYWELL,
  api: __VOQALIZE__,
  adapters: { "buildings.honeywell.com": honeywellAdapter },
  spotlight: { color: RING },
  fixed: ["header.global-header", "header.main"],
  avatar: {
    create: (mount, client) => createAvatar({ mount, client, character: CHARACTER }),
    preload: () => preloadAvatar(CHARACTER),
    still: async () => (await listCharacters()).find((c) => c.name === CHARACTER)?.still ?? null,
  },
  sessionInit: ({ context }) => ({
    surface: "honeywell-ext",
    path: context.path,
    url: context.url,
    title: context.title,
  }),
  // While a call is live, links to the site stay in the tab Emily moves.
  keepLinksInTab: /^https:\/\/buildings\.honeywell\.com(\/|$)/i,
  consoleName: "__voqalizeHoneywell",
});
