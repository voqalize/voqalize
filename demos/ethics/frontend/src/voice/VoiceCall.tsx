/**
 * The live call, loaded only when this build carries an agent id and a
 * publishable key. A stock `PipecatClient` over `@voqalize/client-transport`
 * (never kept across page loads: a reload or a closed tab hangs up), the connect
 * request in `src/config.ts`, and the agent's face from `@voqalize/avatar`
 * (character from persona.json), which reads its state off the same client;
 * it mounts only while a call is up, and before that the face is the still
 * photo (`Face`). Stage attaches to this client (`stage/host.ts`); the one
 * plain ui-command, `language_changed`, moves the language toggle.
 *
 * It is mounted only in the intake room after Speak up now (`call.ts`), starts
 * the call it was loaded for at once, and is unmounted (after a hang-up) when
 * the visitor leaves the room. A reload never resumes it.
 */
import { type ComponentProps, useCallback, useEffect, useState } from "react";
import { PipecatClient, RTVIEvent } from "@pipecat-ai/client-js";
import { PipecatClientProvider, useRTVIClientEvent } from "@pipecat-ai/client-react";
import { Avatar } from "@voqalize/avatar/react";
import { createVoqalizeTransport } from "@voqalize/client-transport";
import { type VoqalizeMedia, useVoqalizeMedia } from "@voqalize/demo-kit";
import type { StageClient } from "@voqalize/stage";
import { connectRequest, withRealHeaders } from "../config";
import { useIntake } from "../intake/store";
import { PERSONA } from "../persona";
import { attachCall, useCall } from "../stage/host";
import { type CallActivity, useCallUi } from "./call";
import { CallTile } from "./CallTile";
import { useFakeCall } from "./fake";
import { Face } from "./Face";
import { languageChanged, useLang, useLangLink } from "./lang";

function onSiteCommand(command: string, payload: unknown) {
  if (command === "language_changed") languageChanged(payload);
}

/** The route under the app's base, as the brain reads `init.page`. */
export const currentPage = () => {
  const base = import.meta.env.BASE_URL.replace(/\/$/, "");
  const path = window.location.pathname;
  return (path.startsWith(base) ? path.slice(base.length) : path) || "/";
};

/** `init` (CONTRACT.md "The call"): the surface, the page, the language, and the open workspace if there is one. */
export function initFor(): Record<string, unknown> {
  const s = useIntake.getState();
  const init: Record<string, unknown> = { surface: "ethics-web", page: currentPage(), lang: useLang.getState().lang };
  // Never the typed contact (X9): only the track, the step and the answers.
  if (s.track) init.intake = { track: s.track, step: s.step, answers: s.answers };
  return init;
}

function useLiveCall(media: VoqalizeMedia) {
  const [call] = useState(() => {
    // No keepAcrossPageLoads: a reload never resumes a call (it shows the room's start card).
    const transport = createVoqalizeTransport({ mediaManager: media.manager });
    const client = new PipecatClient({ transport, enableMic: true, enableCam: false });
    return { transport, client, bound: false, attempt: 0 };
  });
  const [error, setError] = useState<string | null>(null);
  useEffect(() => {
    if (call.bound) return;
    call.bound = true;
    media.onClient(call.client);
  }, [call, media]);
  // Stage rides this same client for the whole call (its words segmented in the call's language).
  const lang = useLang((s) => s.lang);
  useEffect(() => {
    const client = call.client as unknown as StageClient;
    useCall.setState({ client });
    const detach = attachCall(client, lang, onSiteCommand);
    return () => {
      detach();
      useCall.setState({ client: null });
    };
  }, [call, lang]);
  // A reload or a closed tab hangs up, so the agent does not talk on to an empty room (the brain's
  // redial is for a dropped network, not a page that has gone).
  useEffect(() => {
    const gone = () => {
      try {
        void call.client.disconnectBot();
      } catch {
        /* not connected */
      }
      void call.client.disconnect();
      void media.manager.disconnect();
    };
    window.addEventListener("pagehide", gone);
    return () => window.removeEventListener("pagehide", gone);
  }, [call, media]);
  const begin = useCallback(async () => {
    const { client, transport } = call;
    if (!["initialized", "disconnected", "error"].includes(client.state)) return;
    setError(null);
    const attempt = ++call.attempt;
    try {
      // Read at the moment the call starts: the page, the language and the workspace then.
      const response = await client.startBot({ ...connectRequest(initFor()) });
      // Hung up (the visitor left the room) while the session was being made: do not connect it.
      if (attempt !== call.attempt) return;
      if (typeof response === "object" && response !== null && "iceConfig" in response) {
        transport.iceServers = (response as { iceConfig: { iceServers: RTCIceServer[] } }).iceConfig.iceServers;
      }
      await client.connect(withRealHeaders(response));
    } catch (err) {
      if (attempt !== call.attempt) return;
      console.error("Connection error:", err);
      setError(`${PERSONA.display_name} could not connect. Check your microphone permission and try again.`);
    }
  }, [call]);
  const end = useCallback(async () => {
    call.attempt += 1;
    try {
      await call.client.disconnectBot();
    } catch {
      /* not connected */
    }
    try {
      await call.client.disconnect();
    } finally {
      // A call hung up while still connecting never reached the transport's own release: free the microphone here.
      await media.manager.disconnect();
    }
  }, [call, media]);
  return { client: call.client, error, begin, end };
}

export default function VoiceCall() {
  const media = useVoqalizeMedia();
  const call = useLiveCall(media);
  return (
    <PipecatClientProvider client={call.client as unknown as ComponentProps<typeof PipecatClientProvider>["client"]}>
      <Dock call={call} />
    </PipecatClientProvider>
  );
}

function Dock({ call }: { call: ReturnType<typeof useLiveCall> }) {
  const [state, setActivity] = useState<CallActivity>("idle");
  const activity: CallActivity = call.error ? "error" : state;
  const [muted, setMuted] = useState(false);
  const fake = useFakeCall();

  useRTVIClientEvent(
    RTVIEvent.BotReady,
    useCallback(() => {
      setActivity("listening");
      useLangLink.setState({ send: (event, payload) => call.client.sendUIEvent(event, payload) });
      call.client.enableMic(true);
    }, [call.client]),
  );
  useRTVIClientEvent(
    RTVIEvent.Disconnected,
    useCallback(() => {
      setActivity("idle");
      setMuted(false);
      useLangLink.setState({ send: null });
    }, []),
  );
  useRTVIClientEvent(RTVIEvent.UserStartedSpeaking, useCallback(() => setActivity("listening"), []));
  useRTVIClientEvent(RTVIEvent.BotLlmStarted, useCallback(() => setActivity("thinking"), []));
  useRTVIClientEvent(RTVIEvent.BotStartedSpeaking, useCallback(() => setActivity("speaking"), []));
  useRTVIClientEvent(RTVIEvent.BotStoppedSpeaking, useCallback(() => setActivity("listening"), []));
  useEffect(() => () => useLangLink.setState({ send: null }), []);

  const on = activity !== "idle" && activity !== "error";
  const talk = useCallback(() => {
    setActivity("connecting");
    void call.begin();
  }, [call]);
  // `?debug=1` can fake a call over the real dock, to see and screenshot it.
  const live = on || fake.on;
  const toggleMute = useCallback(() => {
    if (fake.on && !on) {
      useFakeCall.setState({ muted: !fake.muted });
      return;
    }
    call.client.enableMic(muted);
    setMuted(!muted);
  }, [fake.on, fake.muted, on, muted, call.client]);
  const end = useCallback(() => (on ? void call.end() : useFakeCall.setState({ on: false })), [on, call]);
  const shown: CallActivity = on ? activity : fake.on ? fake.state : activity;
  useEffect(() => {
    if (on) useIntake.getState().markVoice();
    useCall.setState({ live: on, begin: talk });
    useCallUi.setState({
      configured: true,
      live,
      fake: fake.on && !on,
      state: shown,
      muted: on ? muted : fake.muted,
      error: call.error,
      begin: talk,
      end,
      hangUp: () => void call.end(),
      toggleMute,
    });
  }, [on, live, fake.on, fake.muted, shown, muted, call.error, talk, end, toggleMute]);
  // Loaded for a Speak up now click: start that call now.
  useEffect(() => {
    if (!useCallUi.getState().pending) return;
    useCallUi.setState({ pending: false });
    talk();
  }, [talk]);

  return (
    <>
      <CallTile live={live} state={shown === "idle" ? "connecting" : shown} muted={on ? muted : fake.muted} onMute={toggleMute} onEnd={end}>
        {/* Idle: the still photo; the live avatar only once the call is up. */}
        <Face live={on} avatar={() => <Avatar className="dock-avatar" client={call.client} character={PERSONA.avatar_character} aria-label={PERSONA.display_name} />} />
      </CallTile>
    </>
  );
}
