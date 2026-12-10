// Generated from doom/backend/brain.py by `voqalize types`. Do not edit — regenerate with:
//   voqalize types doom/backend/brain.py -o doom/frontend/src/actions.gen.ts
//
// Every field of an action is present on the wire, `null` included, so nothing
// there is optional and no runtime validation is needed to narrow on `command`.

/** A cinematic transition to one of the six scenes. */
export interface EnterScene {
  scene: 'summons' | 'throne' | 'chronicle' | 'trial' | 'verdict' | 'unmask';
}

/** A camera move over `seconds`. */
export interface Camera {
  shot: 'wide' | 'close' | 'table' | 'orbit';

  seconds: number;
}

/**
 * The plate reading how Doom will address the visitor; also used on the
 * crest and the leaderboard.
 */
export interface SetAddress {
  address_as: string;
}

/** One chapter of the Chronicle on the hologram. */
export interface ShowChapter {
  chapter_id: 'origin' | 'scar' | 'mask' | 'latveria' | 'rival' | 'multiverse';
}

/** Focus one part of the chapter on the hologram; `null` releases it. */
export interface Focus {
  part_id: string | null;
}

/** The map of Latveria, or off. */
export interface ShowMap {
  view: 'latveria' | 'off';
}

/** Shutters and Denied: Doom refuses a request. */
export interface Refuse {
  request: string;

  reason: string;
}

/** Doom's mood, each 0 to 1. */
export interface Mood {
  anger: number;

  amusement: number;

  respect: number;
}

/** A Trial question: the rune gauge counts `seconds` down. */
export interface AskQuestion {
  question_id: string;

  text: string;

  seconds: number;

  number: number;

  total: number;
}

/**
 * The verdict on one question. `doombot_step` is the strike count (0 to 3);
 * `correct_answer` is null when the visitor was right.
 */
export interface JudgeAnswer {
  question_id: string;

  verdict: 'right' | 'wrong' | 'partial' | 'timeout';

  doombot_step: number;

  correct_answer: string | null;
}

/**
 * The contract scroll: Doom's price for a hint. Reveal `hint` only once
 * the bargain is accepted.
 */
export interface OfferBargain {
  price: string;

  hint: string;
}

/**
 * The scroll is settled: accepted (show the hint) or declined (roll it up).
 * Sent for a voice answer, a tap (echoed, so the page has one source of truth)
 * and a question judged while the scroll was still open (declined).
 */
export interface CloseBargain {
  accepted: boolean;
}

/** The Verdict: the forged crest with the address, title and score. */
export interface Crown {
  title: string;

  address_as: string;

  score: number;

  total: number;
}

/** A line for the crowd window only. */
export interface CrowdAnnounce {
  text: string;

  address_as: string | null;
}

/** The room peels away and the page replays this session from its own log. */
export type Unmask = Record<string, never>;

/** The session is over: back to the storm and the attract loop. */
export type Dismiss = Record<string, never>;

/**
 * Up to three short phrases the visitor can say next, shown as on-screen
 * hints. Each is something the current act's tools handle; an empty list hides
 * the hints.
 */
export interface Suggest {
  phrases: string[];
}

/** The countdown ran out on screen with no answer. */
export interface QuestionTimedOut {
  question_id: string;
}

/** The visitor tapped accept or decline on the scroll. */
export interface BargainAnswered {
  accepted: boolean;
}

/** The visitor muted or unmuted their microphone. */
export interface MicMuted {
  muted: boolean;
}

/** The host ended the session (long-press on the sigil, or the key). */
export type HostReset = Record<string, never>;

/** Everything the brain can put on screen, discriminated by `command`. */
export type UiAction =
  | { command: 'enter_scene'; payload: EnterScene }
  | { command: 'camera'; payload: Camera }
  | { command: 'set_address'; payload: SetAddress }
  | { command: 'show_chapter'; payload: ShowChapter }
  | { command: 'focus'; payload: Focus }
  | { command: 'map'; payload: ShowMap }
  | { command: 'refuse'; payload: Refuse }
  | { command: 'mood'; payload: Mood }
  | { command: 'ask_question'; payload: AskQuestion }
  | { command: 'judge_answer'; payload: JudgeAnswer }
  | { command: 'offer_bargain'; payload: OfferBargain }
  | { command: 'close_bargain'; payload: CloseBargain }
  | { command: 'crown'; payload: Crown }
  | { command: 'crowd_announce'; payload: CrowdAnnounce }
  | { command: 'unmask'; payload: Unmask }
  | { command: 'dismiss'; payload: Dismiss }
  | { command: 'suggest'; payload: Suggest };

export type UiActionCommand = UiAction['command'];

export const UI_ACTION_COMMANDS: readonly UiActionCommand[] = [
  'enter_scene',
  'camera',
  'set_address',
  'show_chapter',
  'focus',
  'map',
  'refuse',
  'mood',
  'ask_question',
  'judge_answer',
  'offer_bargain',
  'close_bargain',
  'crown',
  'crowd_announce',
  'unmask',
  'dismiss',
  'suggest',
];

const _known = new Set<string>(UI_ACTION_COMMANDS);

/**
 * Narrow a `ui-command` off the wire. Returns null for a command this file
 * does not declare — a page and a brain ship separately, and an older page
 * receiving a newer action should ignore it, not throw.
 */
export function asUiAction(command: string, payload: unknown): UiAction | null {
  return _known.has(command) ? ({ command, payload } as UiAction) : null;
}

/**
 * Call this in a `switch`'s default arm. Adding an action then fails to
 * compile here until the new case is handled — which is the whole point of
 * generating this file.
 */
export function unhandledUiAction(action: never): never {
  throw new Error(`Unhandled action: ${JSON.stringify(action)}`);
}

/** Everything the person can do on screen, discriminated by `event`. */
export type AppEvent =
  | { event: 'question_timed_out'; payload: QuestionTimedOut }
  | { event: 'bargain_answered'; payload: BargainAnswered }
  | { event: 'mic_muted'; payload: MicMuted }
  | { event: 'host_reset'; payload: HostReset };

export type AppEventName = AppEvent['event'];

export const APP_EVENT_NAMES: readonly AppEventName[] = [
  'question_timed_out',
  'bargain_answered',
  'mic_muted',
  'host_reset',
];

/**
 * Send one thing the person did. `send` is a pipecat client's `sendUIEvent`,
 * or null before the call connects — a gesture made off-call is dropped,
 * which is right: there is no brain that missed it.
 *
 * The name picks the payload type, so a field renamed in Python stops
 * compiling here rather than arriving as a shape the brain discards.
 */
export function sendAppEvent(
  send: ((event: string, payload?: unknown) => void) | null | undefined,
  event: AppEvent,
): void {
  send?.(event.event, event.payload);
}
