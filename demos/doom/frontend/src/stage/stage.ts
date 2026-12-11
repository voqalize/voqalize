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
 */

import { Moves, type RingOptions, Spotlight, type StageClient, type StagePage, stagePage } from '@voqalize/stage';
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

let page: StagePage | null = null;

/** Put Stage on the call's client; `onSiteCommand` gets every `ui-command`
 *  that is not Stage's (the typed actions). Returns the detach. */
export function attach(client: StageClient, onSiteCommand: (command: string, payload: unknown) => void): () => void {
  page?.detach();
  const p = stagePage(client, moves, { lang: 'en', onSiteCommand });
  page = p;
  return () => {
    p.detach();
    if (page === p) page = null;
  };
}

/** `stage_hello`: the runtime, its contract and this page's address. */
export const hello = () => page?.hello();

if (new URLSearchParams(location.search).get('debug') === '1') {
  // the conformance kit rides along only here, for driving moves the way a cue does
  void import('@voqalize/stage/conformance').then(({ checkRegistry, conformance, observe }) => {
    (window as unknown as { __doomStage?: unknown }).__doomStage = { moves, scene, PARTS, MOODS, attach, hello, checkRegistry, conformance, observe };
  });
}
