/**
 * The call's state for everything outside the voice layer: the intake room
 * draws its own name line, state and controls around the face. The live call
 * (`VoiceCall.tsx`) or, without one, the placeholder / `?debug=1` fake call
 * publishes here.
 *
 * There is one way in (owner, 1 Dec): **Speak up now**. `startHelplineCall()`
 * is every such button's click (the Contact page, the header, the footer, the
 * room's own start button): it asks for the call and goes to `/speak-up`. The
 * voice layer, and with it the avatar runtime, loads only once a call has been
 * asked for (`requested`); the asked-for call starts as soon as it has loaded
 * (`pending`), so the click is the gesture that allows the microphone and the
 * agent starts talking at once. `requested` is kept for the tab in
 * sessionStorage, so a reload mid-call loads the voice layer again and rejoins.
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
  /** A call was asked for in this tab: the voice layer is (or is being) loaded. */
  requested: boolean;
  /** Asked for and not started yet: the voice layer starts it as soon as it loads. */
  pending: boolean;
}

const KEY = "ethics-call-requested";
function wasRequested(): boolean {
  try {
    return sessionStorage.getItem(KEY) === "1";
  } catch {
    return false;
  }
}
function remember(on: boolean) {
  try {
    if (on) sessionStorage.setItem(KEY, "1");
    else sessionStorage.removeItem(KEY);
  } catch {
    /* storage unavailable: a reload mid-call shows the start button again */
  }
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
  requested: wasRequested(),
  pending: false,
}));

/** The call ended: the next Speak up now starts a new one; a reload no longer loads the voice layer. */
export function callEnded(): void {
  remember(false);
}

/** Speak up now: start the helpline call (if voice is on and none is up) and open the intake room. */
export function startHelplineCall(): void {
  const c = useCallUi.getState();
  if (c.configured && !c.live) {
    remember(true);
    // Loaded already: start in this click. Otherwise the voice layer starts it when it has loaded.
    if (c.requested && c.begin) c.begin();
    else useCallUi.setState({ requested: true, pending: true });
  }
  void goTo("/speak-up");
}
