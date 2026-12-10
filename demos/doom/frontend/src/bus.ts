/**
 * The seam between the scene (plain modules under `scene/`) and the call (React,
 * `Call.tsx`). The scene never imports the client and the call never touches the
 * HUD: the scene says what the visitor did, the call says what the brain did, and
 * both go through `window.doom` and this bus.
 */

import type { AppEvent } from './actions';

export interface BusEvents {
  /** The visitor pressed Enter on the gate: start a call. */
  enter: undefined;
  /** One gesture for the brain, as its typed event. */
  'app-event': AppEvent;
  /** The session is over on screen (dismiss, host reset, a dead call): end the call. */
  ended: { reason: string };
}

const target = new EventTarget();

export function emit<K extends keyof BusEvents>(name: K, detail: BusEvents[K]): void {
  target.dispatchEvent(new CustomEvent(name, { detail }));
}

export function on<K extends keyof BusEvents>(name: K, fn: (detail: BusEvents[K]) => void): () => void {
  const h = (e: Event) => fn((e as CustomEvent<BusEvents[K]>).detail);
  target.addEventListener(name, h);
  return () => target.removeEventListener(name, h);
}
