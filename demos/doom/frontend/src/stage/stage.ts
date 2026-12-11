/**
 * Stage on the throne room: Doom's looks (chapter, focus, map, camera, mood,
 * refuse) arrive as cues inside his spoken reply and fire as his voice reaches
 * their words. Each performer plays the scene's own action through
 * `window.doom.dispatch`, so the look is the one the typed actions had, and
 * answers with one result.
 *
 * The ring. Stage's spotlight draws a DOM ring round what a move touches; the
 * throne room is one WebGL canvas, where a DOM ring would only box the whole
 * screen. Here the scene's own emphasis is the ring (the hologram rebuilding,
 * the focus glow and its label, the map rising, the shutters), so the
 * spotlight is a `SceneSpotlight`: Stage's ring call still marks the moment
 * before the act (its timings and the conformance check rely on it), but
 * nothing is drawn over the canvas and the move is not held for a beat.
 *
 * One `Moves` for the page, made at load and independent of any call, so
 * `?debug=1` (window.__doomStage) runs the same performers a live call does.
 * `attach` puts Stage on the call's client; `hello` says the page is here.
 * State changes (address, trial, bargain, crown, unmask, dismiss, suggest)
 * stay typed actions and reach the scene through `onSiteCommand`.
 *
 * Cut off, the looks still land. Stage drops every cue not yet performed when
 * the visitor (or the room's noise) talks over Doom, and a cue whose words he
 * never reached waits for them until it goes stale. In a loud room he is cut
 * off often, so the Chronicle would never rise. Every move here is a `look`
 * and harmless, so the page makes them anyway (`rescue`): when the visitor
 * starts speaking, or when Doom has stopped and stayed quiet with cues still
 * waiting for his words. Only the last of each look is made (the last chapter,
 * the last focus...), in the order he wrote them; an earlier one it replaces
 * reports `refused`, why `interrupted`, as Stage would have. A look that is
 * made reports its own outcome with `fired: "end"` and a detail saying it was
 * made when his voice was cut off.
 */

import {
  AFTER_STOP_MS, type ClientHandler, interruptedResult, Moves, type RingOptions, Spotlight, type StageClient, type StageCue,
  type StagePage, stagePage, STALE_MS,
} from '@voqalize/stage';
import { scene } from './scene.gen';

/** The chapters' parts, by the label Doom speaks, as the scene's part ids. */
export const PARTS: Record<string, string> = {
  Village: 'village',
  Mountains: 'mountains',
  Machine: 'machine',
  Flare: 'flare',
  Mask: 'mask',
  Forge: 'forge',
  Castle: 'castle',
  Gate: 'gate',
  Doom: 'doom',
  Rival: 'rival',
  Ring: 'ring',
  Worlds: 'worlds',
};
const LABEL_OF: Record<string, string> = Object.fromEntries(Object.entries(PARTS).map(([label, id]) => [id, label]));

/** Each chapter's two parts, as the scene builds them (scene/timeline.js). */
const CHAPTER_PARTS: Record<string, readonly string[]> = {
  origin: ['village', 'mountains'],
  scar: ['machine', 'flare'],
  mask: ['mask', 'forge'],
  latveria: ['castle', 'gate'],
  rival: ['doom', 'rival'],
  multiverse: ['ring', 'worlds'],
};

/** Doom's moods as the scene's numbers (each 0 to 1). */
export const MOODS = {
  calm: { anger: 0.15, amusement: 0.1, respect: 0.1 },
  amused: { anger: 0.1, amusement: 0.6, respect: 0.1 },
  wrath: { anger: 0.85, amusement: 0, respect: 0 },
  respect: { anger: 0.1, amusement: 0.15, respect: 0.7 },
} as const;

/** How long each camera shot takes to land, as the brain sends them. */
const SHOT_SECONDS = { wide: 2.4, close: 2.4, table: 2.0, orbit: 3.0 } as const;

/** The spotlight for a WebGL scene: Stage's ring moment, no DOM ring and no
 *  held beat; the scene's own emphasis shows what the move touches. */
export class SceneSpotlight extends Spotlight {
  constructor() {
    super({ color: '#c9a46a', beatMs: 0, dwellMs: 0, holdMs: 0 });
  }
  override async ring(_target: Element | Element[], _opts: RingOptions = {}): Promise<void> {}
  override clear(): void {}
}

interface DoomState {
  scene: string | null;
  chapter: string | null;
  focus: string | null;
  map: string;
  mood: { anger: number; amusement: number; respect: number };
}

function doomApi() {
  const d = window.doom;
  if (!d) throw new Error('the throne room is not loaded');
  return d;
}
const state = () => doomApi().state() as unknown as DoomState;
const canvas = () => document.getElementById('gl') ?? document.body;
const play = (action: string, fields: Record<string, unknown>) => doomApi().dispatch({ action, ...fields });

/** "the Mask", "mask", "MASK" -> "mask"; null for none. */
function partOf(spoken: string): string | null | undefined {
  const s = spoken.trim().replace(/^the\s+/i, '').toLowerCase();
  if (s === 'none' || s === '') return null;
  return Object.values(PARTS).find((id) => id === s);
}

export const moves = new Moves(new SceneSpotlight());

scene.registerAll(moves, {
  'doom.chapter': async ({ chapter }, c) => {
    if (!CHAPTER_PARTS[chapter]) return c.refuse('chapter', `no chapter ${chapter}`, Object.keys(CHAPTER_PARTS));
    await c.ring(canvas(), `Chapter: ${chapter}`);
    // the map and the Chronicle share the table: lower it first, as the brain's tool did
    if (state().map !== 'off') play('map', { view: 'off' });
    play('show_chapter', { chapter_id: chapter });
    if (state().chapter !== chapter) throw new Error(`the table did not take chapter ${chapter}`);
    const [a, b] = CHAPTER_PARTS[chapter].map((id) => LABEL_OF[id]);
    return `the table shows ${chapter}; its parts: ${a}, ${b}`;
  },

  'doom.focus': async ({ part }, c) => {
    const id = partOf(part);
    const st = state();
    if (id === null) {
      await c.ring(canvas(), 'Release focus');
      play('focus', { part_id: null });
      return 'focus released';
    }
    if (st.map !== 'off') return c.refuse('part', 'the map of Latveria is on the table, not a chapter', ['none']);
    const here = st.chapter ? CHAPTER_PARTS[st.chapter] : undefined;
    if (!here) return c.refuse('part', 'no chapter is on the table; open one first');
    const labels = here.map((p) => LABEL_OF[p]);
    if (id === undefined || !here.includes(id)) {
      return c.refuse('part', `${part} is not on the table; ${st.chapter} shows ${labels.join(' and ')}`, [...labels, 'none']);
    }
    await c.ring(canvas(), LABEL_OF[id]);
    play('focus', { part_id: id });
    if (state().focus !== id) throw new Error(`the table did not focus ${LABEL_OF[id]}`);
    return `focused on ${LABEL_OF[id]}`;
  },

  'doom.map': async ({ view }, c) => {
    await c.ring(canvas(), view === 'latveria' ? 'Map of Latveria' : 'Map away');
    play('map', { view });
    if (state().map !== view) throw new Error(`the map did not go ${view}`);
    return view === 'latveria' ? 'the map of Latveria is up' : 'the map is away';
  },

  'doom.camera': async ({ shot }, c) => {
    await c.ring(canvas(), `Camera: ${shot}`);
    play('camera', { shot, seconds: SHOT_SECONDS[shot] });
    return `camera ${shot}`;
  },

  'doom.mood': async ({ tone }, c) => {
    const m = MOODS[tone];
    await c.ring(canvas(), `Mood: ${tone}`);
    play('mood', { ...m });
    return `mood ${tone} (anger ${m.anger}, amusement ${m.amusement}, respect ${m.respect})`;
  },

  'doom.refuse': async ({ request }, c) => {
    const what = String(request ?? '').trim().slice(0, 80);
    if (!what) return c.refuse('request', 'say what is refused, in a few words');
    await c.ring(canvas(), `Refused: ${what}`);
    play('refuse', { request: what, reason: '' });
    return `shutters down on ${what}`;
  },
});

/** How long Doom must stay quiet after he stops before cues still waiting for
 *  his words are made: past Stage's own end-of-reply release, with room for
 *  the last spoken text to arrive. */
const CUT_QUIET_MS = AFTER_STOP_MS + 1400;

/** Moves that clear the focus: a focus written before one of these is moot. */
const CLEARS_FOCUS = new Set(['doom.chapter', 'doom.map']);

/** Of the looks cut off, the ones worth making: the last of each move, and no
 *  focus a later chapter or map clears. The rest, with what replaced each. */
export function winners(cues: readonly StageCue[]): { make: StageCue[]; replaced: [StageCue, string][] } {
  const make: StageCue[] = [];
  const replaced: [StageCue, string][] = [];
  cues.forEach((cue, i) => {
    const later = cues.slice(i + 1);
    const by =
      later.find((c) => c.move === cue.move) ??
      (cue.move === 'doom.focus' ? later.find((c) => CLEARS_FOCUS.has(c.move)) : undefined);
    if (by) replaced.push([cue, by.move]);
    else make.push(cue);
  });
  return { make, replaced };
}

/** A client that runs `before` ahead of Stage's own handler of each event
 *  named there; everything else passes straight through. */
function ahead(client: StageClient, before: Record<string, () => void>): StageClient {
  const wrapped = new Map<ClientHandler, ClientHandler>();
  return {
    get state() {
      return client.state;
    },
    on(event, fn) {
      const pre = before[event];
      if (!pre) return client.on(event, fn);
      const w: ClientHandler = (...args) => {
        try {
          pre();
        } finally {
          fn(...args);
        }
      };
      wrapped.set(fn, w);
      return client.on(event, w);
    },
    off(event, fn) {
      const w = wrapped.get(fn);
      wrapped.delete(fn);
      return client.off(event, w ?? fn);
    },
    sendUIEvent: (event, payload) => client.sendUIEvent(event, payload),
  };
}

let page: StagePage | null = null;

/** Put Stage on the call's client; `onSiteCommand` gets every `ui-command`
 *  that is not Stage's (the typed actions). Returns the detach. */
export function attach(client: StageClient, onSiteCommand: (command: string, payload: unknown) => void): () => void {
  page?.detach();
  /** When each cue reached this page, for the timings of one made on a cut. */
  const received = new Map<string, number>();
  let cutTimer: ReturnType<typeof setTimeout> | null = null;
  const cancelCut = () => {
    if (cutTimer) clearTimeout(cutTimer);
    cutTimer = null;
  };

  /** Make the cut-off looks among `cues` (taken off the timeline already);
   *  report the rest as interrupted. */
  const rescue = (p: StagePage, cues: StageCue[]) => {
    const looks = cues.filter((c) => moves.classOf(c.move) === 'look');
    for (const c of cues) if (!looks.includes(c)) p.send(interruptedResult(c));
    const { make, replaced } = winners(looks);
    for (const [c, by] of replaced) {
      received.delete(c.call_ref);
      p.send({ ...interruptedResult(c), detail: `interrupted; a later ${by} replaced it` });
    }
    for (const c of make) {
      const at = received.get(c.call_ref) ?? Date.now();
      received.delete(c.call_ref);
      void moves.run(c.move, c.args, c.call_ref, { receivedAt: at }).then((r) => {
        if (!r) return;
        const made = r.outcome === 'applied' || r.outcome === 'partial';
        p.send({ ...r, fired: 'end', detail: made ? `${r.detail ?? 'done'} (made when his voice was cut off)` : r.detail });
      });
    }
  };

  const p = stagePage(
    ahead(client, {
      // Before Stage drops and refuses what is pending: take it and make it.
      userStartedSpeaking: () => {
        cancelCut();
        const cues = p.timeline.interrupted();
        if (cues.length) rescue(p, cues);
      },
    }),
    moves,
    { lang: 'en', onSiteCommand },
  );

  const onCommand: ClientHandler = ({ command, payload }: { command: string; payload?: { call_ref?: string } }) => {
    if (command !== 'stage_cue' || !payload?.call_ref) return;
    const now = Date.now();
    received.set(payload.call_ref, now);
    for (const [ref, t] of received) if (now - t > STALE_MS * 2) received.delete(ref);
  };
  const onStarted: ClientHandler = () => cancelCut();
  // Doom stopped with cues still waiting for words he never reached: if he
  // stays quiet, make the ones that were waiting when he stopped.
  const onStopped: ClientHandler = () => {
    cancelCut();
    const waiting = new Set(p.timeline.pending().map((c) => c.call_ref));
    if (!waiting.size) return;
    cutTimer = setTimeout(() => {
      cutTimer = null;
      const all = p.timeline.interrupted();
      const cut = all.filter((c) => waiting.has(c.call_ref) && moves.classOf(c.move) === 'look');
      // anything else (a cue for his next words) goes back to wait for them
      for (const c of all) if (!cut.includes(c)) p.timeline.add(c);
      if (cut.length) rescue(p, cut);
    }, CUT_QUIET_MS);
  };
  const mine: [string, ClientHandler][] = [
    ['uiCommand', onCommand],
    ['botStartedSpeaking', onStarted],
    ['botStoppedSpeaking', onStopped],
  ];
  for (const [e, fn] of mine) client.on(e, fn);

  page = p;
  return () => {
    cancelCut();
    for (const [e, fn] of mine) client.off(e, fn);
    p.detach();
    if (page === p) page = null;
  };
}

/** `stage_hello`: the runtime, its contract and this page's address. */
export const hello = () => page?.hello();

if (new URLSearchParams(location.search).get('debug') === '1') {
  // the conformance kit rides along only here, for driving moves the way a cue does
  void import('@voqalize/stage/conformance').then(({ checkRegistry, conformance, observe }) => {
    (window as unknown as { __doomStage?: unknown }).__doomStage = { moves, scene, PARTS, MOODS, attach, hello, winners, checkRegistry, conformance, observe };
  });
}
