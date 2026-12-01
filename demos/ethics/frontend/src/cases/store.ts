/**
 * The case store: the seeded past contacts (`data/cases.ts`) plus the records
 * filed in this browser (`localStorage` `ethics-cases-v1`), newest first. The
 * console's status changes are kept per browser too (`ethics-case-actions-v1`).
 * Every storage access is wrapped: a private window or blocked storage leaves
 * the seeds working and keeps filed records for this tab only.
 */
import { useSyncExternalStore } from "react";
import { seedCases } from "../data/cases";
import type { CaseRecord, Kind, Status } from "../data/types";
import { mergeCases, nextRefFrom } from "./filters";
import { STATUS_LABEL } from "./labels";
import { sha256Hex } from "./sha256";

const FILED_KEY = "ethics-cases-v1";
const ACTIONS_KEY = "ethics-case-actions-v1";

/** The officer signed in to the console (fictional). */
export const OFFICER = { name: "Meenakshi Raghavan", role: "Chief Ethics Officer", initials: "MR" };

type Actions = Record<string, { status?: Status; activity?: { when: string; who: string; what: string }[] }>;

function readJson<T>(key: string, fallback: T): T {
  try {
    const raw = globalThis.localStorage?.getItem(key);
    return raw ? (JSON.parse(raw) as T) : fallback;
  } catch {
    return fallback;
  }
}
function writeJson(key: string, v: unknown): void {
  try {
    globalThis.localStorage?.setItem(key, JSON.stringify(v));
  } catch {
    /* storage blocked or full: the in-memory copy still serves this tab */
  }
}

let seeds: CaseRecord[] | null = null;
function getSeeds(): CaseRecord[] {
  if (!seeds) {
    try {
      seeds = seedCases();
    } catch {
      seeds = [];
    }
  }
  return seeds;
}

let filed: CaseRecord[] = readJson<CaseRecord[]>(FILED_KEY, []).filter((c) => c && typeof c.ref === "string");
let actions: Actions = readJson<Actions>(ACTIONS_KEY, {});
let snapshot: CaseRecord[] | null = null;
const listeners = new Set<() => void>();

function build(): CaseRecord[] {
  return mergeCases(getSeeds(), filed).map((c) => {
    const a = actions[c.ref];
    if (!a) return c;
    return { ...c, status: a.status ?? c.status, activity: [...(c.activity ?? []), ...(a.activity ?? [])] };
  });
}
function emit(): void {
  snapshot = null;
  for (const l of listeners) l();
}
function subscribe(l: () => void): () => void {
  listeners.add(l);
  const onStorage = (e: StorageEvent) => {
    if (e.key !== FILED_KEY && e.key !== ACTIONS_KEY) return;
    filed = readJson<CaseRecord[]>(FILED_KEY, []);
    actions = readJson<Actions>(ACTIONS_KEY, {});
    emit();
  };
  globalThis.addEventListener?.("storage", onStorage);
  return () => {
    listeners.delete(l);
    globalThis.removeEventListener?.("storage", onStorage);
  };
}

/** Every record, newest first. Not a hook. */
export function allCases(): CaseRecord[] {
  if (!snapshot) snapshot = build();
  return snapshot;
}

export function useCases(): CaseRecord[] {
  return useSyncExternalStore(subscribe, allCases, allCases);
}

export function caseByRef(ref: string): CaseRecord | undefined {
  const r = ref.trim().toUpperCase();
  return allCases().find((c) => c.ref.toUpperCase() === r);
}

/** File a record made in this browser (the intake's Submit / Noted). */
export function fileCase(rec: CaseRecord): void {
  const now = new Date().toISOString();
  const withLog: CaseRecord = {
    ...rec,
    filed_here: true,
    activity: rec.activity?.length ? rec.activity : [{ when: rec.received || now, who: "Speak-Up helpline", what: "Received" }],
  };
  filed = [...filed.filter((c) => c.ref !== rec.ref), withLog];
  writeJson(FILED_KEY, filed);
  emit();
}

/** The next free reference for a kind: prefix + (highest among seeds and filed) + 1. */
export function nextRef(kind: Kind): string {
  return nextRefFrom(
    [...getSeeds(), ...filed].map((c) => c.ref),
    kind,
  );
}

/** A console action (per browser): move the status and log it in the case's activity. */
export function updateStatus(ref: string, status: Status, who: string = OFFICER.name): void {
  const cur = actions[ref] ?? {};
  actions = {
    ...actions,
    [ref]: {
      status,
      activity: [...(cur.activity ?? []), { when: new Date().toISOString(), who, what: `Status set to ${STATUS_LABEL[status]}` }],
    },
  };
  writeJson(ACTIONS_KEY, actions);
  emit();
}

/** SHA-256 hex of the PIN: WebCrypto where available, else a small pure-JS digest (same output). */
export async function hashPin(pin: string): Promise<string> {
  try {
    const subtle = globalThis.crypto?.subtle;
    if (subtle) {
      const buf = await subtle.digest("SHA-256", new TextEncoder().encode(pin));
      return [...new Uint8Array(buf)].map((b) => b.toString(16).padStart(2, "0")).join("");
    }
  } catch {
    /* fall through: insecure context or no WebCrypto */
  }
  return sha256Hex(pin);
}

/**
 * Evidence previews for files filed in this tab. Files never leave the page and
 * are not stored; the intake can register object URLs here at Submit so the
 * report shows image thumbnails for this session (otherwise an icon).
 */
const evidenceUrls = new Map<string, string>();
export function registerEvidenceUrl(ref: string, name: string, url: string): void {
  evidenceUrls.set(`${ref}|${name}`, url);
}
export function evidenceUrl(ref: string, name: string): string | undefined {
  return evidenceUrls.get(`${ref}|${name}`);
}

/** Tests only: reset the in-memory state from storage. */
export function _reloadForTests(): void {
  seeds = null;
  filed = readJson<CaseRecord[]>(FILED_KEY, []);
  actions = readJson<Actions>(ACTIONS_KEY, {});
  emit();
}
