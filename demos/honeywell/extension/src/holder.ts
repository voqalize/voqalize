/**
 * The holder: Emily's call, in an offscreen document of the extension
 * (`call.html`), so it lives through every page load on
 * buildings.honeywell.com. The shared holder from `@voqalize/stage/extension`
 * does the call, the tabs, the relay to her face and Stage; what is
 * Honeywell's is the pacing of a page load against her voice, and the words
 * for a call that did not start.
 */

import { type HolderApi, type Job, QUIET_WAIT_MS, startHolder } from "@voqalize/stage/extension";

import { makeClient, micState, testHooks } from "./call-client";
import { HOME, HONEYWELL, MOVE, type NavigateArgs, SITE } from "./site";

/** A `navigate` goes at once: her voice plays here through the load. Any
 *  other move that waits for quiet gets it, briefly. */
async function pace(job: Job, when: "now" | "quiet" | null, api: HolderApi): Promise<void> {
  if (job.kind !== "stage" || job.move === MOVE.navigate) return;
  if (when === "quiet") await api.settle(QUIET_WAIT_MS, false);
}

/** The first page of a new tab, when no Honeywell tab is open: the page
 *  `navigate` names, else the home page. */
function firstPage(job: Job): string {
  const path = job.kind === "stage" ? (job.args as Partial<NavigateArgs> | null)?.path : null;
  if (job.kind === "stage" && job.move === MOVE.navigate && typeof path === "string" && path) {
    try {
      return new URL(path, SITE).href;
    } catch {
      /* Not a path: the home page, where the move fails in words. */
    }
  }
  return HOME;
}

const MIC_WORDS: Record<string, string> = {
  permissions: "Emily can't hear you: Chrome blocks the microphone for the extension. Allow it, then start again.",
  "in-use": "Emily can't hear you: another app is using the microphone.",
  "not-found": "Emily can't hear you: no microphone was found.",
  other: "Emily can't hear you: the microphone did not open.",
};

startHolder(HONEYWELL, {
  makeClient,
  micState,
  pace: (job, move, api) => pace(job, move?.when ?? null, api),
  firstPage,
  micFailure: (type) => MIC_WORDS[type] ?? MIC_WORDS.other!,
  failure: (text) => (text.trim() ? `Could not start the call: ${text}` : "Could not start the call."),
  testHooks,
});
