/**
 * The "Servicing Desk" voice layer for the Meridian Servicing Console.
 *
 * Not a docked chat widget: the desk is ambient. The shared `AmbientPresence`
 * ring paints the whole viewport in Meridian's teal, so the desk's state
 * (listening / thinking / speaking) is legible peripherally while the advisor
 * keeps working the case queue. The only chrome is one small control in the
 * console's own top bar — a label, a mic button, and a quiet "end" — handed to
 * the app through a render-prop so `pages.tsx` keeps ownership of its header.
 *
 * The whole session lifecycle — mint against the control plane, WebRTC
 * transport, mic control — is stock pipecat's `PipecatAppBase`; this file is
 * just that plus two bridges that tie the call to the on-screen console:
 *   - the assistant's `ui-command` server messages (`{ command, payload }`)
 *     replay onto the shared servicing store, so the assistant drives the
 *     console;
 *   - the advisor's own gestures go the other way as typed `ui-event`s — he
 *     opened a case, decided a draft, submitted a packet — each named rather
 *     than inferred from a re-sent workspace. The store's `byHand` decides
 *     which of the two moved the screen; this file only carries the message.
 *
 * Once the call is live, Emily — the `emily` character from `@voqalize/avatar` —
 * sits in a small tile in the console's corner. She is driven entirely by the
 * `avatar` messages Voqalize sends on the data channel the call already has, so
 * the tile is the live client and a character name and nothing else; the brain
 * gives the desk her voice (`omnivoice/emily`) to match.
 *
 * This is exactly the surface an external developer embeds: one `fetch` for
 * `sessions.connect`, handed to `PipecatAppBase`, driven by a publishable
 * (`pk_`) key. Mounted once inside the `ServicingProvider`, so the call
 * survives screen changes. The logged-in advisor is passed into the session's
 * `init` payload so the desk greets them by name.
 */

import { useCallback, useEffect, useMemo, useState, type ReactNode } from "react";
import {
  usePipecatClient,
  usePipecatClientMicControl,
  usePipecatClientTransportState,
  useRTVIClientEvent,
} from "@pipecat-ai/client-react";
import { PipecatAppBase, usePipecatConnectionState } from "@pipecat-ai/voice-ui-kit";
import { RTVIEvent, type PipecatClient, type UICommandData } from "@pipecat-ai/client-js";
import { Avatar } from "@voqalize/avatar/react";
import { Loader2, Mic, MicOff, PhoneOff } from "lucide-react";
import {
  AmbientPresence,
  DemoGate,
  type AmbientPresenceActivity,
  type AmbientPresencePalette,
  useVoqalizeMedia,
} from "@voqalize/demo-kit";
import { useServicing } from "./store";
import { ADVISOR, boardSeed } from "./data";
import { connectRequest, withRealHeaders } from "./config";

// Meridian's reading of the shared presence ring: the console's own "Blueprint"
// palette — deep teal at rest, its brighter teal while the desk hears and
// answers, and the console's signal-orange (the same hue that marks "needs your
// approval") the moment the desk is reasoning, so a working desk is unmistakable
// from the corner of the eye. Offline is the console's hairline border colour, so
// a dead session reads as ordinary window trim.
const PRESENCE: Partial<AmbientPresencePalette> = {
  idle: "#0F766E",
  listening: "#14B8A6",
  thinking: "#EA580C",
  speaking: "#14B8A6",
  offline: "#D3E0DD",
};

type Status = "idle" | "connecting" | "live" | "error";

const STATE_LABEL: Record<AmbientPresenceActivity, string> = {
  idle: "Live",
  listening: "Listening",
  thinking: "Thinking",
  speaking: "Speaking",
};

// ── Top-bar presence control ──────────────────────────────────────────────────
// One affordance, sitting in the console's own header. Idle: click to begin.

function BeginControl({
  status,
  error,
  onBegin,
}: {
  status: Status;
  error: string;
  onBegin: () => void;
}) {
  const connecting = status === "connecting";
  return (
    <div className="svc-presence">
      <span className="svc-presence-label">
        {connecting
          ? "Connecting…"
          : status === "error"
            ? error || "Connection issue"
            : "Ask Emily"}
      </span>
      {connecting ? (
        <button className="svc-presence-btn is-connecting" disabled title="Connecting…">
          <Loader2 size={16} className="svc-presence-spin" />
        </button>
      ) : (
        <button className="svc-presence-btn" onClick={onBegin} title="Talk to Emily">
          <Mic size={16} />
        </button>
      )}
    </div>
  );
}

// Live: the mic doubles as a mute toggle; a small secondary control ends the call.
function LiveControls({
  activity,
  onEnd,
}: {
  activity: AmbientPresenceActivity;
  onEnd: () => void;
}) {
  const { isMicEnabled, enableMic } = usePipecatClientMicControl();
  return (
    <div className="svc-presence">
      <span className="svc-presence-label">{isMicEnabled ? STATE_LABEL[activity] : "Muted"}</span>
      <button
        className={`svc-presence-btn is-live pstate-${activity} ${isMicEnabled ? "" : "is-muted"}`}
        onClick={() => enableMic(!isMicEnabled)}
        title={isMicEnabled ? "Mute" : "Unmute"}
      >
        {isMicEnabled ? <Mic size={16} /> : <MicOff size={16} />}
      </button>
      <button className="svc-presence-end" onClick={onEnd} title="End call">
        <PhoneOff size={13} />
      </button>
    </div>
  );
}

// ── Emily ──────────────────────────────────────────────────────────────────────
// The tile mounts as soon as there is a client, while the advisor is still reading
// the gate, and stays hidden until the call is live. Mounted on connect instead,
// the face's first frame — a new GPU context and every shader compiled — landed on
// her greeting and held the page's main thread through the first interruption.
// Until she arrives the tile shows its own ground, which is what it shows behind
// her anyway.

function TessTile({ client, activity, live }: { client: PipecatClient; activity: AmbientPresenceActivity; live: boolean }) {
  return (
    <aside className={`svc-emily pstate-${activity}`} data-live={live} aria-label="Emily">
      <div className="svc-emily-stage">
        <Avatar client={client} character="emily" className="svc-emily-face" aria-label="Emily" />
      </div>
      <div className="svc-emily-caption">
        <strong>Emily</strong>
        <span>{STATE_LABEL[activity]}</span>
      </div>
    </aside>
  );
}

// ── Session owner ─────────────────────────────────────────────────────────────

export function ServicingDesk({ children }: { children: (presence: ReactNode) => ReactNode }) {
  // The logged-in advisor and their board ride the session's `init` payload —
  // the desk greets them by name and starts the call already holding the
  // worklist. No `config`: this agent's voice and language are declared on its
  // brain (backend/brain.py), which is the only place they belong.
  const init = useMemo(
    () => ({
      surface: "servicing-web",
      advisor: { name: ADVISOR.name, role: ADVISOR.role },
      cases: boardSeed(),
    }),
    [],
  );
  const params = useMemo(() => connectRequest(init), [init]);
  const [joined, setJoined] = useState(false);
  const [agreed, setAgreed] = useState(false);
  const gate = useMemo(() => ({ joined, setJoined, agreed, setAgreed }), [joined, agreed]);

  const media = useVoqalizeMedia();
  return (
    <PipecatAppBase
      transportType="smallwebrtc"
      transportOptions={media.transportOptions}
      onClient={media.onClient}
      noAudioOutput
      noThemeProvider
      startBotParams={params}
      startBotResponseTransformer={withRealHeaders}
    >
      {({ error, handleConnect, handleDisconnect }) => (
        <ServicingSession
          error={error ?? null}
          onConnect={handleConnect ?? (async () => {})}
          onDisconnect={handleDisconnect ?? (async () => {})}
          ready={handleConnect !== undefined}
          gate={gate}
        >
          {children}
        </ServicingSession>
      )}
    </PipecatAppBase>
  );
}

// Nothing opens a microphone until the visitor has read the notice and joined.
// The gate's state is held above `PipecatAppBase`, because everything below it
// remounts once, when the client arrives — and on a cold load a visitor has
// ticked the box by then.
interface GateState {
  joined: boolean;
  setJoined: (joined: boolean) => void;
  agreed: boolean;
  setAgreed: (agreed: boolean) => void;
}

// Rendered inside `PipecatAppBase`'s own `PipecatClientProvider`, so every
// pipecat hook below sees the live client the moment one exists.
function ServicingSession({
  error,
  onConnect,
  onDisconnect,
  ready,
  gate,
  children,
}: {
  error: string | null;
  onConnect: () => void | Promise<void>;
  onDisconnect: () => void | Promise<void>;
  /** False until `PipecatAppBase` has a client, and `onConnect` is a no-op. */
  ready: boolean;
  gate: GateState;
  children: (presence: ReactNode) => ReactNode;
}) {
  const { handleUiCommand, registerAgentSend } = useServicing();
  const client = usePipecatClient();
  const transportState = usePipecatClientTransportState();
  const { isConnected, isConnecting } = usePipecatConnectionState();
  const { enableMic } = usePipecatClientMicControl();

  // The SDK hook used to report `connected`/`disconnected` directly; the
  // control's own vocabulary is the shorter one below, folded from pipecat's.
  const status: Status = isConnecting ? "connecting" : isConnected ? "live" : error ? "error" : "idle";

  // Ambient ring activity: derived straight from pipecat's own turn-taking
  // events, exactly as `AmbientPresence`'s own doc prescribes.
  const [activity, setActivity] = useState<AmbientPresenceActivity>("idle");
  useRTVIClientEvent(RTVIEvent.UserStartedSpeaking, useCallback(() => setActivity("listening"), []));
  useRTVIClientEvent(RTVIEvent.UserStoppedSpeaking, useCallback(() => setActivity("idle"), []));
  useRTVIClientEvent(RTVIEvent.BotLlmStarted, useCallback(() => setActivity("thinking"), []));
  useRTVIClientEvent(RTVIEvent.BotStartedSpeaking, useCallback(() => setActivity("speaking"), []));
  useRTVIClientEvent(RTVIEvent.BotStoppedSpeaking, useCallback(() => setActivity("idle"), []));

  // The assistant's ui-command server messages replay onto the shared store.
  useRTVIClientEvent(
    RTVIEvent.UICommand,
    useCallback(
      (msg: UICommandData) => {
        handleUiCommand(msg.command, msg.payload);
      },
      [handleUiCommand],
    ),
  );

  // Register the store's agent-send channel and open the mic once live.
  useEffect(() => {
    if (!isConnected || !client) return;
    enableMic(true);
    registerAgentSend((event, payload) => client.sendUIEvent(event, payload));
    return () => registerAgentSend(null);
  }, [isConnected, client, enableMic, registerAgentSend]);

  // Dev-only: expose the live client for driving the flow without a mic in tests.
  useEffect(() => {
    if (!import.meta.env.DEV || !client) return;
    (window as unknown as { __servicingDesk?: unknown }).__servicingDesk = client;
    return () => {
      delete (window as unknown as { __servicingDesk?: unknown }).__servicingDesk;
    };
  }, [client]);

  const presence = isConnected ? (
    <LiveControls activity={activity} onEnd={onDisconnect} />
  ) : (
    <BeginControl status={status} error={error ?? ""} onBegin={onConnect} />
  );

  return (
    <>
      <DemoGate
        open={!gate.joined}
        title="Talk to Emily"
        blurb="Emily is the servicing copilot on this console. Ask her to work a case — a payoff, a rate review, a payment relief request — and watch her drive the screen."
        accent={PRESENCE.listening}
        agreed={gate.agreed}
        onAgreedChange={gate.setAgreed}
        ready={ready}
        busy={isConnecting}
        error={status === "error" ? error || "Connection issue" : null}
        onJoin={async () => {
          await onConnect();
          gate.setJoined(true);
        }}
      />
      {/* The desk as a property of the whole console — a calm, slightly thinner
          ring than the house default, because this screen is dense with work. */}
      <AmbientPresence
        activity={activity}
        transportState={transportState}
        palette={PRESENCE}
        weight={0.9}
        tempo={1.15}
      />
      {children(presence)}
      {client ? <TessTile client={client} activity={activity} live={isConnected} /> : null}
      <PresenceStyles />
    </>
  );
}

// The control sits on the console's dark-teal header, so it is styled against
// that bar rather than the page.
function PresenceStyles() {
  return <style dangerouslySetInnerHTML={{ __html: PRESENCE_STYLES }} />;
}

const PRESENCE_STYLES = `
.svc-presence{ display:flex; align-items:center; gap:9px; flex:0 0 auto;
  font-family:'Archivo',system-ui,sans-serif; }
.svc-presence-label{ font-size:12px; font-weight:600; color:#9FD4CD; letter-spacing:.2px;
  white-space:nowrap; max-width:190px; overflow:hidden; text-overflow:ellipsis; text-align:right; }
.svc-presence-btn{ display:flex; align-items:center; justify-content:center; width:34px; height:34px;
  border-radius:50%; border:1px solid #7fe6da55; color:#04211E; cursor:pointer; flex:0 0 auto;
  background:linear-gradient(135deg,#14B8A6,#0F766E);
  transition:transform .15s ease, box-shadow .15s ease, background .15s ease; }
.svc-presence-btn:hover{ transform:scale(1.05); }
.svc-presence-btn:active{ transform:scale(.97); }
.svc-presence-btn.is-connecting{ background:transparent; border-color:#ffffff2e; color:#9FD4CD; cursor:default; }
.svc-presence-btn.is-connecting:hover{ transform:none; }
.svc-presence-btn.is-live{ box-shadow:0 0 0 3px #14b8a633; }
.svc-presence-btn.is-live.pstate-thinking{ background:linear-gradient(135deg,#FB923C,#EA580C); color:#3a1402;
  border-color:#fdba7455; box-shadow:0 0 0 4px #ea580c33; }
.svc-presence-btn.is-live.pstate-speaking{ box-shadow:0 0 0 5px #14b8a640; }
.svc-presence-btn.is-muted{ background:#ffffff14; border-color:#ffffff2e; color:#9FD4CD; box-shadow:none; }
.svc-presence-end{ display:flex; align-items:center; justify-content:center; width:26px; height:26px;
  border-radius:50%; border:none; background:transparent; color:#7FA9A4; cursor:pointer; flex:0 0 auto;
  transition:color .15s ease, background .15s ease; }
.svc-presence-end:hover{ color:#EAF6F4; background:#ffffff1f; }
.svc-presence-spin{ animation:svc-presence-spin .9s linear infinite; }
@keyframes svc-presence-spin{ to{ transform:rotate(360deg); } }

/* Emily's tile: bottom-right, over the console, the way a meeting tile sits. */
.svc-emily{ position:fixed; right:20px; bottom:20px; z-index:40; width:200px;
  border-radius:14px; overflow:hidden; background:#0B2E2B; border:1px solid #14b8a655;
  box-shadow:0 12px 32px #04211e59; font-family:'Archivo',system-ui,sans-serif;
  transition:border-color .2s ease, box-shadow .2s ease; }
.svc-emily.pstate-speaking{ border-color:#14B8A6; box-shadow:0 12px 32px #04211e59, 0 0 0 3px #14b8a640; }
.svc-emily.pstate-thinking{ border-color:#EA580C; }
.svc-emily-stage{ position:relative; aspect-ratio:1; background:radial-gradient(circle at 50% 40%,#1A4A45,#0B2E2B 70%); }
.svc-emily-face{ position:absolute; inset:0; }
/* Mounted before the call and kept out of sight until it is live (TessTile).
   visibility, not display: the tile keeps its size, so the face is built and drawn
   at the size she will be seen at, and the avatar draws only while its tile is on
   screen, which a hidden tile still is. */
.svc-emily[data-live="false"]{ visibility:hidden; }
.svc-emily-caption{ display:flex; align-items:baseline; justify-content:space-between; gap:8px;
  padding:8px 12px; font-size:12px; color:#9FD4CD; }
.svc-emily-caption strong{ color:#EAF6F4; font-size:13px; font-weight:600; }

/* Phone: the ring carries the state, so the label steps aside and only the
   affordances stay. */
@media (max-width:640px){
  .svc-presence{ gap:6px; }
  .svc-presence-label{ display:none; }
  .svc-presence-btn{ width:32px; height:32px; }
  .svc-emily{ right:12px; bottom:12px; width:128px; }
  .svc-emily-caption{ padding:6px 10px; }
  .svc-emily-caption span{ display:none; }
}
`;
