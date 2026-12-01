/**
 * The call's state for everything outside the voice layer: the intake room
 * draws its own name line, state and controls around the face. The live call
 * (`VoiceCall.tsx`) or, without one, the placeholder / `?debug=1` fake call
 * publishes here.
 *
 * The call has one home, the intake room (`/speak-up/`), and one way in,
 * **Speak up now**. `startHelplineCall()` is every such button's click (the
 * Contact page, the header, the footer, the room's own start button): it asks
 * for the call and goes to the room. The voice layer, and with it the avatar
 * runtime, loads only once a call has been asked for (`requested`), only while
 * the room is open, and starts the asked-for call as soon as it has loaded
 * (`pending`), so the click is the gesture that allows the microphone.
 *
 * Nothing here survives a page load: `requested` lives in memory, so a reload
 * (of any page) shows the room's start card and never resumes a call, and
 * leaving the room hangs up (`VoiceDock`).
 */
import { create } from "zustand";
import { demo } from "../config";
import { goTo } from "../stage/host";

export type CallActivity = "idle" | "connecting" | "listening" | "thinking" | "speaking" | "error";

export interface CallUi {
  /** This build carries an agent id and key. */
  configured: boolean;
  /** A call (or the debug fake) is up. */
  live: boolean;
  /** Faked from `?debug=1`. */
  fake: boolean;
  state: CallActivity;
  muted: boolean;
  error: string | null;
  begin: (() => void) | null;
  end: (() => void) | null;
  /** Hang up whatever state the call is in (connecting included) and release the microphone. */
  hangUp: (() => void) | null;
  toggleMute: (() => void) | null;
  /** A call was asked for, and the room is still open: the voice layer is (or is being) loaded. */
  requested: boolean;
  /** Asked for and not started yet: the voice layer starts it as soon as it loads. */
  pending: boolean;
}

export const useCallUi = create<CallUi>(() => ({
  // Known from the build, so Speak up now works from a page that has no voice layer mounted.
  configured: Boolean(demo.agentId && demo.publishableKey),
  live: false,
  fake: false,
  state: "idle",
  muted: false,
  error: null,
  begin: null,
  end: null,
  hangUp: null,
  toggleMute: null,
  requested: false,
  pending: false,
}));

/** The intake room's route, with or without the trailing slash static hosting adds. */
export const isRoom = (path: string) => /^\/speak-up\/?$/.test(path);

/** Speak up now: start the helpline call (if voice is on and none is up) and open the intake room. */
export function startHelplineCall(): void {
  const c = useCallUi.getState();
  if (c.configured && !c.live) {
    // Loaded already (the room is open): start in this click. Otherwise the voice layer starts it when it has loaded.
    if (c.requested && c.begin) c.begin();
    else useCallUi.setState({ requested: true, pending: true });
  }
  void goTo("/speak-up");
}

/** The room closed (the visitor left it): hang up, and let the voice layer and the avatar unload. */
export function leaveRoom(): void {
  const c = useCallUi.getState();
  if (!c.requested && !c.live) return;
  c.hangUp?.();
  // The voice layer unmounts with the room, so nothing else will report the call as over.
  useCallUi.setState({ requested: false, pending: false, live: false, fake: false, state: "idle", muted: false, error: null, begin: null, end: null, hangUp: null, toggleMute: null });
}
