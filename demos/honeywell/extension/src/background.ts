/**
 * The extension's service worker: the shared one (it makes the holder, opens
 * and focuses tabs, keeps each tab's move for its next page).
 */

import { startBackground } from "@voqalize/stage/extension";

import { HONEYWELL } from "./site";

startBackground(HONEYWELL, {
  // Where a tab Emily opens may point: buildings.honeywell.com, nothing else.
  openable: [/^https:\/\/buildings\.honeywell\.com(\/|$)/i],
  justification: "Holds the voice call with Emily across Honeywell's page loads: the microphone, the WebRTC connection and her voice.",
});
