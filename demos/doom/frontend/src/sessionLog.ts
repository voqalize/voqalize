/**
 * This page's own record of one audience, for the Unmasking: what the visitor
 * said, what Doom said, every action the brain sent and every event the page
 * sent, each with its time from Enter, and how long each reply took.
 *
 * Nothing here leaves the page. The replay reads it; `reset` clears it when the
 * next visitor presses Enter.
 */

export type LogKind = 'you' | 'doom' | 'action' | 'event' | 'call';

export interface LogEntry {
  /** Seconds since the visitor pressed Enter. */
  t: number;
  kind: LogKind;
  /** Speech, an action or event name, or a call state. */
  text: string;
  /** An action's or event's fields. */
  data?: Record<string, unknown>;
  /** For `doom`: seconds from the end of the visitor's turn to Doom's first sound. */
  latency?: number;
}

let t0 = performance.now();
let entries: LogEntry[] = [];
let userEndedAt: number | null = null;
let doomOpen: LogEntry | null = null;

const now = () => (performance.now() - t0) / 1000;

export const sessionLog = {
  reset(): void {
    t0 = performance.now();
    entries = [];
    userEndedAt = null;
    doomOpen = null;
  },
  entries(): readonly LogEntry[] {
    return entries;
  },
  /** A final transcript of the visitor's turn. */
  you(text: string): void {
    const s = text.trim();
    if (!s) return;
    entries.push({ t: now(), kind: 'you', text: s });
    doomOpen = null;
  },
  /** The visitor stopped speaking: Doom's response time is measured from here. */
  youStopped(): void {
    userEndedAt = performance.now();
  },
  /** Doom started making sound. */
  doomStarted(): void {
    const latency = userEndedAt == null ? undefined : (performance.now() - userEndedAt) / 1000;
    userEndedAt = null;
    doomOpen = { t: now(), kind: 'doom', text: '', latency };
    entries.push(doomOpen);
  },
  /** Words Doom spoke, as they were heard. */
  doomSaid(text: string): void {
    const s = text.trim();
    if (!s) return;
    if (!doomOpen) {
      doomOpen = { t: now(), kind: 'doom', text: '' };
      entries.push(doomOpen);
    }
    doomOpen.text = `${doomOpen.text} ${s}`.replace(/\s+/g, ' ').trim();
  },
  doomStopped(): void {
    if (doomOpen && !doomOpen.text) entries = entries.filter((e) => e !== doomOpen);
    doomOpen = null;
  },
  action(name: string, data: Record<string, unknown>): void {
    entries.push({ t: now(), kind: 'action', text: name, data });
  },
  event(name: string, data: Record<string, unknown>): void {
    entries.push({ t: now(), kind: 'event', text: name, data });
  },
  call(state: string): void {
    entries.push({ t: now(), kind: 'call', text: state });
  },
};
