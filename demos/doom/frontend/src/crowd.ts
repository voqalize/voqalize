/**
 * The crowd window: a second window of this page (`#crowd`), on a screen the
 * queue can see. It shows who is before the throne now, Doom's announcements
 * (`crowd_announce`) and a leaderboard of this device's audiences.
 *
 * Same browser, so the two windows talk over a BroadcastChannel and the board
 * lives in this device's localStorage. Nothing leaves the device. The crowd
 * window draws no 3D: the GPU belongs to the throne room.
 */

import { sigilSVG } from './scene/sigil.js';

export interface BoardEntry {
  address_as: string;
  title: string;
  score: number;
  total: number;
  /** ms since epoch, when crowned */
  at: number;
}

type CrowdMsg =
  | { type: 'board' }
  | { type: 'announce'; text: string; address_as: string | null }
  | { type: 'now'; address_as: string | null; live: boolean }
  | { type: 'hello' };

const CHANNEL = 'doom-crowd';
const KEY = 'doom.board';
const MAX = 60;

const channel: BroadcastChannel | null = typeof BroadcastChannel === 'function' ? new BroadcastChannel(CHANNEL) : null;
let lastNow: Extract<CrowdMsg, { type: 'now' }> = { type: 'now', address_as: null, live: false };

function post(msg: CrowdMsg): void {
  try {
    channel?.postMessage(msg);
  } catch {
    /* a closed channel is a crowd window that is not there */
  }
}

export function readBoard(): BoardEntry[] {
  try {
    const raw = JSON.parse(localStorage.getItem(KEY) ?? '[]') as unknown;
    return Array.isArray(raw) ? (raw as BoardEntry[]).filter((e) => e && typeof e.address_as === 'string') : [];
  } catch {
    return [];
  }
}

export function ranked(board: readonly BoardEntry[]): BoardEntry[] {
  return [...board].sort((a, b) => b.score / Math.max(1, b.total) - a.score / Math.max(1, a.total) || b.score - a.score || a.at - b.at);
}

/** Called by the throne room. */
export const crowd = {
  crowned(e: Omit<BoardEntry, 'at'>): void {
    const board = readBoard();
    board.push({ ...e, at: Date.now() });
    try {
      localStorage.setItem(KEY, JSON.stringify(board.slice(-MAX)));
    } catch {
      /* private mode: the board lives only as long as the message */
    }
    post({ type: 'board' });
  },
  announce(text: string, address_as: string | null): void {
    post({ type: 'announce', text, address_as });
  },
  now(address_as: string | null, live: boolean): void {
    lastNow = { type: 'now', address_as, live };
    post(lastNow);
  },
  clearBoard(): void {
    try {
      localStorage.removeItem(KEY);
    } catch {
      /* nothing to clear */
    }
    post({ type: 'board' });
  },
};

// a crowd window opened late asks who is on the throne
channel?.addEventListener('message', (e: MessageEvent<CrowdMsg>) => {
  if (e.data?.type === 'hello') post(lastNow);
});

const esc = (s: string) => s.replace(/[&<>"']/g, (c) => `&#${c.charCodeAt(0)};`);
const ROMAN = ['I', 'II', 'III', 'IV', 'V', 'VI', 'VII', 'VIII', 'IX', 'X'];

/** Render the crowd window into the page. */
export function bootCrowd(): void {
  document.title = 'An Audience with Doom: the court';
  document.body.classList.add('crowd-mode');
  const root = document.createElement('div');
  root.id = 'crowd';
  root.innerHTML = `
    <header class="cr-head">
      <div class="cr-sigil">${sigilSVG({ stroke: 'currentColor', knockColor: '#020403' })}</div>
      <div>
        <div class="eyebrow">Latveria · the court</div>
        <h1>An Audience with Doom</h1>
      </div>
    </header>
    <section class="cr-now plate big"><div class="seam"></div>
      <div class="eyebrow">Before the throne</div>
      <div id="cr-now-name">The throne awaits</div>
    </section>
    <section class="cr-announce plate big" id="cr-announce"><div class="seam"></div>
      <div class="eyebrow gold">Doom proclaims</div>
      <p id="cr-announce-text"></p>
      <div class="rivets"></div>
    </section>
    <section class="cr-board plate big"><div class="seam"></div>
      <div class="eyebrow">The worthy</div>
      <ol id="cr-rows"></ol>
      <div class="rivets"></div>
    </section>`;
  document.body.appendChild(root);

  const rows = root.querySelector<HTMLOListElement>('#cr-rows')!;
  const nowName = root.querySelector<HTMLElement>('#cr-now-name')!;
  const ann = root.querySelector<HTMLElement>('#cr-announce')!;
  const annText = root.querySelector<HTMLElement>('#cr-announce-text')!;
  let annTimer = 0;

  const fit = () => {
    const s = Math.min(window.innerWidth / 1920, window.innerHeight / 1080);
    root.style.setProperty('--s', String(s));
  };
  fit();
  window.addEventListener('resize', fit);

  function renderBoard() {
    const top = ranked(readBoard()).slice(0, 10);
    rows.innerHTML = top.length
      ? top
          .map(
            (e, i) =>
              `<li class="${i === 0 ? 'first' : ''}"><span class="rk">${ROMAN[i]}</span><span class="nm">${esc(e.address_as)}</span><span class="tt">${esc(e.title)}</span><span class="sc">${e.score}<small> of ${e.total}</small></span></li>`,
          )
          .join('')
      : `<li class="empty">No one has yet proven worthy.</li>`;
  }
  function renderNow(m: Extract<CrowdMsg, { type: 'now' }>) {
    nowName.textContent = m.live ? m.address_as || 'A new supplicant' : 'The throne awaits';
    nowName.classList.toggle('live', m.live);
  }
  function announce(text: string) {
    annText.textContent = text;
    ann.classList.remove('on');
    void ann.offsetWidth;
    ann.classList.add('on');
    clearTimeout(annTimer);
    annTimer = window.setTimeout(() => ann.classList.remove('on'), 14000);
  }

  renderBoard();
  channel?.addEventListener('message', (e: MessageEvent<CrowdMsg>) => {
    const m = e.data;
    if (!m) return;
    if (m.type === 'board') renderBoard();
    else if (m.type === 'announce') announce(m.text);
    else if (m.type === 'now') renderNow(m);
  });
  // the board also changes in another window's storage
  window.addEventListener('storage', (e) => {
    if (e.key === KEY) renderBoard();
  });
  post({ type: 'hello' });
  // for tests: drive the window without a throne room
  (window as unknown as { crowdTest: unknown }).crowdTest = { announce, renderNow, renderBoard };
}
