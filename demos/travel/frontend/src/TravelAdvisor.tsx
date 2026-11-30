/**
 * The "Travel Desk" voice layer — the desk as a property of the whole portal,
 * not a widget parked in the corner.
 *
 * There is no panel and no launcher. The agent's state is the page itself: the
 * shared `AmbientPresence` ring from `@voqalize/demo-kit` glows around the
 * viewport in Trip Studio's vermilion, shifting to itinerary gold while the desk
 * reasons, and firing a short beam at whatever section the agent just moved the
 * travel agent's eye to. The only affordance is one small control handed up into
 * the portal's own top bar (via the `children` render-prop, so the portal keeps
 * ownership of its chrome): begin, then mute-toggle, plus a quiet "end".
 *
 * The session itself is stock pipecat: `PipecatAppBase` mints the client and
 * connects/disconnects it, already wrapped in its own `PipecatClientProvider`.
 * `TravelSession` below runs inside that provider and adds the two bridges that
 * tie the call to the on-screen portal:
 *   - the agent's `ui-command` server messages replay onto the shared travel
 *     store, so the agent drives the portal;
 *   - the travel agent's own edits leave as typed `ui-event`s, one at a time, so
 *     the AI hears what a human changed rather than diffing a whole itinerary.
 *
 * Mounted once inside the `TravelProvider`, without `connectOnMount` — the call
 * only opens once a visitor has passed the `DemoGate` below, so the demo's own
 * control only ever appears to someone who has already consented.
 */

import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { RTVIEvent, type PipecatClient, type UICommandData } from "@pipecat-ai/client-js";
import {
  useRTVIClientEvent,
  usePipecatClient,
  usePipecatClientMicControl,
  usePipecatClientTransportState,
} from "@pipecat-ai/client-react";
import { PipecatAppBase, usePipecatConnectionState } from "@pipecat-ai/voice-ui-kit";
import { Loader2, Mic, MicOff, PhoneOff } from "lucide-react";
import { Avatar } from "@voqalize/avatar/react";
import {
  AmbientPresence,
  DemoGate,
  type AmbientPresenceActivity,
  type AmbientPresencePalette,
  useVoqalizeMedia,
} from "@voqalize/demo-kit";
import { draftsOf, useTravel } from "./store";
import { connectRequest, withRealHeaders } from "./config";

// A connection can also be in the state PipecatAppBase's own `error` prop
// carries, which `usePipecatConnectionState`'s three states have no slot for —
// the presence control needs all four.
type PresenceConnectionState = "disconnected" | "connecting" | "connected" | "error";

// Trip Studio's reading of the shared presence ring, straight off the portal's own
// tokens: `--vermilion` (#E24E2A) is the live/agent colour everywhere in this demo,
// so it carries idle / listening / speaking. Thinking shifts to the five-star gold
// used for hotel ratings (`.tv-stars`, #C9A227) — a warm but unmistakably different
// hue, readable at the edge of vision while the travel agent is scanning fares.
// Offline is `--warm-300`, the same faint paper tone as the portal's card borders,
// so a dead session reads as a hairline seam rather than a signal. The beam that
// travels to a highlighted section is vermilion: the desk reaching into the page.
const PRESENCE: Partial<AmbientPresencePalette> = {
  idle: "#E24E2A",
  listening: "#E24E2A",
  thinking: "#C9A227",
  speaking: "#E24E2A",
  offline: "#D2C6B2",
  beam: "#E24E2A",
};

// The mic stays open once live, so `idle` is still "listening" to the user.
const STATE_LABEL: Record<AmbientPresenceActivity, string> = {
  idle: "Listening",
  listening: "Listening",
  thinking: "Thinking",
  speaking: "Speaking",
};

// ── Top-bar presence control ──────────────────────────────────────────────────
// Not connected / connecting / failed: one invitation, one button.
function BeginControl({
  connectionState,
  error,
  onBegin,
}: {
  connectionState: PresenceConnectionState;
  error: string;
  onBegin: () => void;
}) {
  const connecting = connectionState === "connecting";
  const label = connecting
    ? "Connecting…"
    : connectionState === "error"
      ? error || "Connection issue"
      : "Ask Emily";
  return (
    <div className="tv-presence">
      <span className="tv-presence-label" title={label}>
        {label}
      </span>
      {connecting ? (
        <button className="tv-presence-btn is-connecting" disabled title="Connecting…">
          <Loader2 size={16} className="tv-presence-spin" />
        </button>
      ) : (
        <button
          className="tv-presence-btn"
          onClick={onBegin}
          title={connectionState === "error" ? "Try again" : "Talk to Emily"}
        >
          <Mic size={16} />
        </button>
      )}
    </div>
  );
}

// Live: the mic doubles as a mute toggle; a small secondary control ends the call.
function LiveControls({ activity, onEnd }: { activity: AmbientPresenceActivity; onEnd: () => void }) {
  const { isMicEnabled, enableMic } = usePipecatClientMicControl();
  return (
    <div className="tv-presence">
      <span className="tv-presence-label">{isMicEnabled ? STATE_LABEL[activity] : "Muted"}</span>
      <button
        className={`tv-presence-btn is-live pstate-${activity} ${isMicEnabled ? "" : "is-muted"}`}
        onClick={() => enableMic(!isMicEnabled)}
        title={isMicEnabled ? "Mute" : "Unmute"}
      >
        {isMicEnabled ? <Mic size={16} /> : <MicOff size={16} />}
      </button>
      <button className="tv-presence-end" onClick={onEnd} title="End call">
        <PhoneOff size={13} />
      </button>
    </div>
  );
}

// The control lives inside `.tv-root`, so it can just read the portal's own
// design tokens (`--action`, `--vermilion`, …) instead of restating hexes.
const PRESENCE_STYLES = `
.tv-presence{display:flex;align-items:center;gap:9px;flex:0 0 auto}
.tv-presence-label{font-size:12px;font-weight:600;color:var(--muted-foreground);
  white-space:nowrap;overflow:hidden;text-overflow:ellipsis;max-width:170px;text-align:right}
.tv-presence-btn{display:flex;align-items:center;justify-content:center;flex:0 0 36px;
  width:36px;height:36px;border-radius:50%;border:1.5px solid var(--action);
  background:var(--action);color:var(--on-action);cursor:pointer;
  transition:transform .15s,box-shadow .25s,background .15s}
.tv-presence-btn:hover{transform:scale(1.05)}
.tv-presence-btn:active{transform:scale(.97)}
.tv-presence-btn.is-connecting{background:transparent;color:var(--vermilion-text);cursor:default}
.tv-presence-btn.is-connecting:hover{transform:none}
.tv-presence-btn.is-live{box-shadow:0 0 0 4px rgba(226,78,42,.16)}
.tv-presence-btn.is-live.pstate-thinking{background:#A8861F;border-color:#A8861F;
  box-shadow:0 0 0 4px rgba(201,162,39,.26)}
.tv-presence-btn.is-live.pstate-speaking{box-shadow:0 0 0 5px rgba(226,78,42,.30)}
.tv-presence-btn.is-muted{background:var(--card);border-color:var(--border-strong);
  color:var(--muted-foreground);box-shadow:none}
.tv-presence-end{display:flex;align-items:center;justify-content:center;flex:0 0 26px;
  width:26px;height:26px;border-radius:50%;border:none;background:transparent;
  color:var(--warm-400);cursor:pointer;transition:color .15s,background .15s}
.tv-presence-end:hover{color:var(--vermilion-text);background:var(--muted)}
.tv-presence-spin{animation:tv-spin .9s linear infinite}

/* Emily's tile: bottom-right, on the portal's paper, ringed in the live vermilion.
   It renders beside \`.tv-root\`, not inside it, so it spells the portal's tokens out. */
.tv-emily{position:fixed;right:20px;bottom:20px;z-index:40;width:200px;border-radius:14px;
  overflow:hidden;background:#FFFDFA;border:1px solid #8C7E6A;
  box-shadow:0 12px 32px rgba(60,40,20,.18);transition:border-color .2s,box-shadow .2s}
.tv-emily.pstate-speaking{border-color:#E24E2A;
  box-shadow:0 12px 32px rgba(60,40,20,.18),0 0 0 3px rgba(226,78,42,.22)}
.tv-emily.pstate-thinking{border-color:#C9A227}
.tv-emily-stage{position:relative;aspect-ratio:1;background:radial-gradient(circle at 50% 40%,#FBF3E6,#EADFCB 75%)}
.tv-emily-face{position:absolute;inset:0}
/* Mounted before the call and kept out of sight until it is live (\`TessTile\`).
   \`visibility\`, not \`display\`: the tile keeps its size, so the face is built and
   drawn at the size she will be seen at, and the avatar draws only while its tile
   is on screen, which a hidden tile still is. */
.tv-emily[data-live="false"]{visibility:hidden}
.tv-emily-caption{display:flex;align-items:baseline;justify-content:space-between;gap:8px;
  padding:8px 12px;font-size:12px;color:#6E665C;font-family:system-ui,sans-serif}
.tv-emily-caption strong{color:#1A1613;font-size:13px;font-weight:600}

@media(max-width:640px){
  .tv-presence{gap:7px}
  .tv-presence-label{font-size:11.5px;max-width:120px}
  .tv-presence-btn{flex:0 0 34px;width:34px;height:34px}
  .tv-presence-end{flex:0 0 24px;width:24px;height:24px}
  .tv-emily{right:12px;bottom:12px;width:128px}
  .tv-emily-caption{padding:6px 10px}
  .tv-emily-caption span{display:none}
}
`;

// ── Emily, on screen ───────────────────────────────────────────────────────────
// She sits bottom-right over the portal, the way a meeting tile does, and lip-syncs
// to the bot's own audio track. The tile mounts as soon as there is a client, while
// the visitor is still reading the gate, and stays hidden until the call is live.
// Mounted on connect instead, the face's first frame — a new GPU context and every
// shader compiled — landed on her greeting and held the page's main thread through
// the visitor's first interruption.
function TessTile({ client, activity, live }: { client: PipecatClient; activity: AmbientPresenceActivity; live: boolean }) {
  return (
    <aside className={`tv-emily pstate-${activity}`} data-live={live} aria-label="Emily">
      <div className="tv-emily-stage">
        <Avatar client={client} character="emily" className="tv-emily-face" aria-label="Emily" />
      </div>
      <div className="tv-emily-caption">
        <strong>Emily</strong>
        <span>{STATE_LABEL[activity]}</span>
      </div>
    </aside>
  );
}

// ── Session bridge ────────────────────────────────────────────────────────────
// Runs inside PipecatAppBase's render-prop children, already wrapped in its own
// PipecatClientProvider — the hooks below need nothing more from us.
function TravelSession({
  error,
  handleConnect,
  handleDisconnect,
  gate,
  children,
}: {
  error: string | null;
  handleConnect?: () => void | Promise<void>;
  handleDisconnect?: () => void | Promise<void>;
  gate: GateState;
  children: (presence: ReactNode) => ReactNode;
}) {
  const { handleUiCommand, registerAgentSend, highlighted } = useTravel();
  const client = usePipecatClient();
  const transportState = usePipecatClientTransportState();

  // Track what the agent is doing off pipecat's own events — the derivation the
  // shared `AmbientPresence` component's own doc comment prescribes.
  const [activity, setActivity] = useState<AmbientPresenceActivity>("idle");
  useRTVIClientEvent(RTVIEvent.UserStartedSpeaking, useCallback(() => setActivity("listening"), []));
  useRTVIClientEvent(RTVIEvent.BotLlmStarted, useCallback(() => setActivity("thinking"), []));
  useRTVIClientEvent(RTVIEvent.BotStartedSpeaking, useCallback(() => setActivity("speaking"), []));
  useRTVIClientEvent(RTVIEvent.BotStoppedSpeaking, useCallback(() => setActivity("idle"), []));

  const { state, isConnected, isConnecting } = usePipecatConnectionState();
  const connectionState: PresenceConnectionState =
    error && !isConnected && !isConnecting ? "error" : state;

  // The agent drives the screen: every `ui-command` goes to the store, which
  // narrows it against the generated action union.
  useRTVIClientEvent(
    RTVIEvent.UICommand,
    useCallback(
      ({ command, payload }: UICommandData) => handleUiCommand(command, payload),
      [handleUiCommand],
    ),
  );

  // Register the store's channel back to Emily and open the mic once live. The
  // store sends one message per gesture, so there is no push loop here to debounce
  // — nothing is on a timer, and nothing goes out that the agent did not do.
  useEffect(() => {
    if (!isConnected || !client) return;
    client.enableMic(true);
    registerAgentSend((event, payload) => client.sendUIEvent(event, payload));
    return () => registerAgentSend(null);
  }, [isConnected, client, registerAgentSend]);

  // Dev-only: expose the live client for driving the flow without a mic in tests.
  useEffect(() => {
    if (!import.meta.env.DEV || !client) return;
    (window as unknown as { __travelDesk?: unknown }).__travelDesk = client;
    return () => {
      delete (window as unknown as { __travelDesk?: unknown }).__travelDesk;
    };
  }, [client]);

  // A hung-up session leaves a stale client behind; clear it before redialling.
  const begin = async () => {
    if (connectionState === "disconnected") await handleDisconnect?.();
    await handleConnect?.();
  };

  const presence = isConnected ? (
    <LiveControls activity={activity} onEnd={() => handleDisconnect?.()} />
  ) : (
    <BeginControl connectionState={connectionState} error={error ?? ""} onBegin={begin} />
  );

  return (
    <>
      <DemoGate
        open={!gate.joined}
        title="Talk to Emily"
        blurb="Emily is the copilot on this travel desk. Plan a group trip out loud — say where it's going, who's travelling and when — and watch her build the itinerary on screen."
        accent={PRESENCE.listening}
        agreed={gate.agreed}
        onAgreedChange={gate.setAgreed}
        ready={handleConnect !== undefined}
        busy={connectionState === "connecting"}
        error={connectionState === "error" ? error || "Connection issue" : null}
        onJoin={async () => {
          await begin();
          gate.setJoined(true);
        }}
      />
      <AmbientPresence
        activity={activity}
        transportState={transportState}
        palette={PRESENCE}
        // The desk points at the section it just moved the agent's eye to.
        beam={highlighted ? { id: highlighted.nonce, targetId: `tv-sec-${highlighted.section}` } : null}
      />
      <style dangerouslySetInnerHTML={{ __html: PRESENCE_STYLES }} />
      {children(presence)}
      {client ? <TessTile client={client} activity={activity} live={isConnected} /> : null}
    </>
  );
}

// Nothing opens a microphone until the visitor has read the notice and joined.
// The gate is the first thing on screen; `begin` runs from inside it, so the
// demo's own control only ever appears to someone who has already consented.
//
// Its state is held by `TravelAdvisor`, above `PipecatAppBase`, because
// everything below that remounts once, when the client arrives — and on a cold
// load a visitor has ticked the box by then.
interface GateState {
  joined: boolean;
  setJoined: (joined: boolean) => void;
  agreed: boolean;
  setAgreed: (agreed: boolean) => void;
}

// ── Session owner ─────────────────────────────────────────────────────────────
export function TravelAdvisor({ children }: { children: (presence: ReactNode) => ReactNode }) {
  const [joined, setJoined] = useState(false);
  const [agreed, setAgreed] = useState(false);
  const gate = useMemo(() => ({ joined, setJoined, agreed, setAgreed }), [joined, agreed]);

  // No pipeline override: this agent's voice and language are declared on its
  // brain (backend/brain_gemini.py), which is the only place they belong.
  //
  // The saved drafts ride `init`: they live in this browser, so it is the only
  // way the brain learns which exist and their ids — the way forge's page hands
  // over its workflows. A getter, not a memo on the list: PipecatAppBase rebuilds
  // its client, dropping a live call, whenever `startBotParams` changes identity,
  // and pipecat serializes `requestData` only when the request goes out — so the
  // brain gets the drafts as they are at connect, including last call's.
  const { itineraries } = useTravel();
  const latest = useRef(itineraries);
  useEffect(() => {
    latest.current = itineraries;
  }, [itineraries]);
  const params = useMemo(
    () =>
      connectRequest({
        surface: "travel-web",
        get drafts() {
          return draftsOf(latest.current);
        },
      }),
    [],
  );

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
        <TravelSession
          error={error ?? null}
          handleConnect={handleConnect}
          handleDisconnect={handleDisconnect}
          gate={gate}
        >
          {children}
        </TravelSession>
      )}
    </PipecatAppBase>
  );
}
