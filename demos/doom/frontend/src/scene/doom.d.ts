/** The scene's public face: `bootDoom` and the `window.doom` API it installs. */

export interface DoomLive {
  /** Words Doom spoke, as they were heard. */
  botText(text: string): void;
  /** The visitor's transcript: interim, then final. */
  userText(text: string, final: boolean): void;
  /** Doom's audio started or stopped. */
  speaking(on: boolean): void;
  /** The visitor started speaking (dims the "Try saying" strip). */
  userStarted(): void;
  /** The call could not start, or dropped: the scene goes back to the gate and says so. */
  failed(message: string): void;
  connected(): void;
  readonly micMuted: boolean;
}

export interface DoomApi {
  ready: Promise<boolean>;
  /** One action, in the look-dev's shape: `{ action: name, ...fields }`. */
  dispatch(action: { action: string } & Record<string, unknown>, opts?: { instant?: boolean }): void;
  state(): Record<string, unknown>;
  play(): void;
  seek(beat: string): void;
  beats: readonly string[];
  mode: 'live' | 'preview';
  live: DoomLive;
  log(): readonly unknown[];
}

declare global {
  interface Window {
    doom?: DoomApi;
  }
}

export function bootDoom(opts?: { mode?: 'live' | 'preview'; canEnter?: () => boolean }): Promise<void>;
