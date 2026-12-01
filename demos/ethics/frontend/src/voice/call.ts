/**
 * The call's state for everything outside the voice layer: the intake room
 * draws its own name line, state and controls around the face, and the
 * Contact page's "Speak up" button starts the call. The live call
 * (`VoiceCall.tsx`) or, without one, the placeholder / `?debug=1` fake call
 * publishes here.
 *
 * **For the Contact page:** `startHelplineCall()` starts the call (when this
 * build has voice) and goes to `/speak-up`, where the call is presented as the
 * intake room. Call it from the Speak up button's click; it is safe to call
 * when voice is off (it only navigates) or a call is already up.
 */
import { create } from "zustand";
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
  toggleMute: (() => void) | null;
}

export const useCallUi = create<CallUi>(() => ({
  configured: false,
  live: false,
  fake: false,
  state: "idle",
  muted: false,
  error: null,
  begin: null,
  end: null,
  toggleMute: null,
}));

/** Start the helpline call (if voice is on and none is up) and open the intake room. */
export function startHelplineCall(): void {
  const c = useCallUi.getState();
  if (c.configured && !c.live && c.begin) c.begin();
  void goTo("/speak-up");
}
