/**
 * The voice layer's mount point in the Shell. There is no dock and no agent
 * button anywhere (owner, 1 Dec): the one way in is **Speak up now**
 * (`startHelplineCall` in `call.ts`), which opens the intake room and asks for
 * the call. Until then only the room shows the agent, as a still photo on its
 * start card; the live call (`VoiceCall`, which carries the avatar runtime) is
 * loaded only once a call has been asked for in this tab, and starts at once.
 * In the room the call is the room itself (`CallTile` stage mode); off it, the
 * face exists only while a call is up.
 *
 * Without an agent in this build the start button says voice is off, and
 * `?debug=1` can fake a call (`useFakeCall`) for screenshots.
 */
import { Suspense, lazy, useEffect } from "react";
import { demo } from "../config";
import { startHelplineCall, useCallUi } from "./call";
import { CallTile } from "./CallTile";
import { Face } from "./Face";
import { useFakeCall } from "./fake";

const VoiceCall = lazy(() => import("./VoiceCall"));
export const voiceConfigured = Boolean(demo.agentId && demo.publishableKey);

export function VoiceDock() {
  const requested = useCallUi((s) => s.requested);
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
