/**
 * The voice layer's mount point in the Shell. There is no dock and no agent
 * button anywhere: the one way in is **Speak up now** (`startHelplineCall` in
 * `call.ts`), and the call lives only in the intake room (`/speak-up/`). The
 * live call (`VoiceCall`, which carries the avatar runtime) is mounted only
 * while the room is open and a call has been asked for; leaving the room (a
 * link, the back button) hangs up and unmounts it, which releases the
 * microphone and unloads the avatar. Before a call the room shows the agent's
 * still photo on its start card.
 *
 * Without an agent in this build the start button says voice is off, and
 * `?debug=1` can fake a call (`useFakeCall`) for screenshots.
 */
import { Suspense, lazy, useEffect } from "react";
import { useLocation } from "react-router-dom";
import { isRoom, leaveRoom, startHelplineCall, useCallUi } from "./call";
import { CallTile } from "./CallTile";
import { Face } from "./Face";
import { useFakeCall } from "./fake";

const VoiceCall = lazy(() => import("./VoiceCall"));
export const voiceConfigured = useCallUi.getState().configured;

export function VoiceDock() {
  const requested = useCallUi((s) => s.requested);
  const room = isRoom(useLocation().pathname);
  // Off the room there is no call: leaving it hangs up (and the fake call ends too).
  useEffect(() => {
    if (room) return;
    leaveRoom();
    useFakeCall.setState({ on: false });
  }, [room]);
  if (!room) return null;
  if (!voiceConfigured || !requested) return <CallPlaceholder />;
  return (
    <Suspense fallback={<CallPlaceholder loading />}>
      <VoiceCall />
    </Suspense>
  );
}

/** Before a call is asked for (or with no voice in this build): the still face in the room, and the debug fake call. */
function CallPlaceholder({ loading = false }: { loading?: boolean }) {
  const fake = useFakeCall();
  useEffect(() => {
    useCallUi.setState({
      configured: voiceConfigured,
      live: fake.on,
      fake: fake.on,
      state: fake.on ? fake.state : loading ? "connecting" : "idle",
      muted: fake.muted,
      error: null,
      begin: voiceConfigured ? startHelplineCall : null,
      end: () => useFakeCall.setState({ on: false }),
      hangUp: null,
      toggleMute: () => useFakeCall.setState((f) => ({ muted: !f.muted })),
    });
  }, [fake.on, fake.state, fake.muted, loading]);
  return (
    <CallTile
      live={fake.on}
      state={fake.on ? fake.state : "connecting"}
      muted={fake.muted}
      onMute={() => useFakeCall.setState({ muted: !fake.muted })}
      onEnd={() => useFakeCall.setState({ on: false })}
    >
      <Face live={false} avatar={() => null} />
    </CallTile>
  );
}
