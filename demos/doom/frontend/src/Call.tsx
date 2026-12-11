/**
 * The call: the one React part of the page. The throne room (`scene/`) is plain
 * DOM and WebGL and draws everything; this file holds the session and bridges it.
 *
 * - The gate's Enter (the scene's) asks for a call; `PipecatAppBase` connects on
 *   mount, so nothing opens the microphone before Enter, and the consent line
 *   (demo-kit's own wording, rendered into the gate) must be ticked first.
 * - Brain -> screen: Doom's looks (chapter, focus, map, camera, mood, refuse) are
 *   Stage cues in his reply, fired as his voice reaches them (`stage/stage.ts`);
 *   every other `ui-command` is narrowed by the generated union and handed to
 *   `window.doom.dispatch` in the look-dev's `{ action, ...fields }`.
 * - Captions: Doom's words from the call's spoken-text events, the visitor's from
 *   their transcript. Doom's speaking state from the call's own events; the visitor
 *   starting to speak dims the "Try saying" strip.
 * - Screen -> brain: the scene's gestures arrive on the bus as typed `AppEvent`s
 *   and leave over `ui-event`. Muting also turns the microphone off here.
 * - Emily (the stand-in for Doom's own face) mounts in the scrying glass.
 * - The scene's `ended` (dismiss, host reset, the time cap) hangs up.
 */

import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { preloadAvatar } from '@voqalize/avatar';
import { Avatar } from '@voqalize/avatar/react';
import type { BotOutputData, BotTTSTextData, PipecatClient, TranscriptData } from '@pipecat-ai/client-js';
import { RTVIEvent } from '@pipecat-ai/client-js';
import { usePipecatClient, usePipecatClientTransportState, useRTVIClientEvent } from '@pipecat-ai/client-react';
import { PipecatAppBase } from '@pipecat-ai/voice-ui-kit';
import { CONSENT, FOOTNOTE, useVoqalizeMedia } from '@voqalize/demo-kit';
import { asUiAction, sendAppEvent, type AppEvent } from './actions';
import { on } from './bus';
import { connectRequest, withRealHeaders } from './config';
import { consent } from './consent';
import { sessionLog } from './sessionLog';
import type { StageClient } from '@voqalize/stage';
import { attach as attachStage, hello as stageHello } from './stage/stage';

/** The face standing in for Doom until his own lands: one name to change. */
// The face (and, through init.avatar, the voice the brain picks): a build setting,
// emily when unset.
export const CHARACTER = (import.meta.env.VITE_CHARACTER as string | undefined) || 'emily';

/** What the page tells the brain before the call exists. */
const INIT: Record<string, unknown> = { surface: 'doom-audience', avatar: CHARACTER };

/** After a dismiss, how long Doom's goodbye may run before the call is ended anyway. */
const GOODBYE_MS = 8000;
/** What the gate says when a call cannot start or drops: the visitor's words, not the client's. */
const CALL_FAILED = 'Doom could not be reached. Press Enter to try again.';
const CALL_DROPPED = 'The audience was cut short. Press Enter to try again.';

const doom = () => window.doom;

export function CallApp() {
  const [session, setSession] = useState(0);
  // inSession: the visitor is in the room. onAir: a call is mounted, which outlives the
  // session by Doom's goodbye after a dismiss.
  const [inSession, setInSession] = useState(false);
  const [onAir, setOnAir] = useState(false);
  const [agreed, setAgreed] = useState(false);

  useEffect(() => {
    consent.set(agreed);
  }, [agreed]);

  useEffect(() => {
    const offEnter = on('enter', () => {
      setSession((n) => n + 1);
      setInSession(true);
      setOnAir(true);
    });
    const offEnded = on('ended', () => {
      setInSession(false);
      setAgreed(false);
    });
    return () => {
      offEnter();
      offEnded();
    };
  }, []);

  // The face builds while the visitor reads the gate; the tile takes it at Enter.
  useEffect(() => {
    if (!inSession && !onAir) preloadAvatar(CHARACTER);
  }, [inSession, onAir]);
  const hungUp = useCallback(() => setOnAir(false), []);

  const consentSlot = document.getElementById('gate-consent');
  return (
    <>
      {consentSlot && !inSession
        ? createPortal(
            <>
              <label className="gc">
                <input type="checkbox" checked={agreed} onChange={(e) => setAgreed(e.target.checked)} />
                <span>{CONSENT}</span>
              </label>
              <p className="gc-foot">{FOOTNOTE}</p>
            </>,
            consentSlot,
          )
        : null}
      {onAir ? <CallSession key={session} onHungUp={hungUp} /> : null}
    </>
  );
}

function CallSession({ onHungUp }: { onHungUp: () => void }) {
  // Frozen for the session: a fresh object each render would re-mint the call.
  const params = useMemo(() => connectRequest(INIT), []);
  const media = useVoqalizeMedia();
  return (
    <PipecatAppBase
      transportType="smallwebrtc"
      transportOptions={media.transportOptions}
      onClient={media.onClient}
      noAudioOutput
      connectOnMount
      noThemeProvider
      startBotParams={params}
      startBotResponseTransformer={withRealHeaders}
    >
      {({ error }) => <LiveDoom error={error ?? null} onHungUp={onHungUp} />}
    </PipecatAppBase>
  );
}

/**
 * Doom's spoken words reach the page as `bot-output` (word or sentence) and, from
 * some voices, `bot-tts-text` (word). One source per call, the first word-level one
 * seen, so a word is never captioned twice; sentences are used until a word-level
 * source shows up, and only while Doom is audibly speaking.
 */
function useCaptionSource() {
  const source = useRef<'output-word' | 'tts' | null>(null);
  const speaking = useRef(false);
  const pending = useRef<string[]>([]);
  return useMemo(
    () => ({
      output(d: BotOutputData) {
        if (!d?.text || d.spoken === false || d.will_be_spoken === false) return;
        if (d.aggregated_by === 'word') {
          source.current ??= 'output-word';
          if (source.current === 'output-word') doom()?.live.botText(d.text);
          return;
        }
        if (source.current) return;
        if (speaking.current) doom()?.live.botText(d.text);
        else pending.current.push(d.text);
      },
      tts(d: BotTTSTextData) {
        if (!d?.text) return;
        source.current ??= 'tts';
        if (source.current === 'tts') doom()?.live.botText(d.text);
      },
      started() {
        speaking.current = true;
        if (!source.current) for (const t of pending.current.splice(0)) doom()?.live.botText(t);
        pending.current = [];
      },
      stopped() {
        speaking.current = false;
      },
    }),
    [],
  );
}

/** Inside `PipecatAppBase`'s provider, so every hook here sees the client. */
function LiveDoom({ error, onHungUp }: { error: string | null; onHungUp: () => void }) {
  const client = usePipecatClient();
  const transportState = usePipecatClientTransportState();
  const captions = useCaptionSource();
  const isConnected = transportState === 'connected' || transportState === 'ready';
  const wasConnected = useRef(false);
  const hungUp = useRef(false);
  /** Set by a dismiss: hang up at Doom's next BotStoppedSpeaking. */
  const afterGoodbye = useRef<(() => void) | null>(null);

  // Screen <- Doom. Stage takes its cues (Doom's looks, fired as his voice reaches
  // their words) and answers each with one result; every other `ui-command` is a
  // typed state change, narrowed by the generated union and handed to the scene.
  useEffect(() => {
    if (!client) return;
    return attachStage(client as unknown as StageClient, (command, payload) => {
      const a = asUiAction(command, payload);
      if (!a) {
        console.warn('[doom] unknown command', command);
        return;
      }
      doom()?.dispatch({ action: a.command, ...(a.payload as Record<string, unknown>) });
    });
  }, [client]);
  // The brain hears the page is here (Stage's runtime and contract) once the call is up.
  useRTVIClientEvent(RTVIEvent.BotReady, useCallback(() => stageHello(), []));

  // Captions and Doom's voice.
  useRTVIClientEvent(RTVIEvent.BotOutput, useCallback((d: BotOutputData) => captions.output(d), [captions]));
  useRTVIClientEvent(RTVIEvent.BotTtsText, useCallback((d: BotTTSTextData) => captions.tts(d), [captions]));
  useRTVIClientEvent(
    RTVIEvent.BotStartedSpeaking,
    useCallback(() => {
      doom()?.live.speaking(true);
      captions.started();
    }, [captions]),
  );
  useRTVIClientEvent(
    RTVIEvent.BotStoppedSpeaking,
    useCallback(() => {
      captions.stopped();
      doom()?.live.speaking(false);
      afterGoodbye.current?.();
    }, [captions]),
  );
  useRTVIClientEvent(
    RTVIEvent.UserTranscript,
    useCallback((d: TranscriptData) => doom()?.live.userText(d.text, d.final), []),
  );
  useRTVIClientEvent(RTVIEvent.UserStartedSpeaking, useCallback(() => doom()?.live.userStarted(), []));
  useRTVIClientEvent(RTVIEvent.UserStoppedSpeaking, useCallback(() => sessionLog.youStopped(), []));

  // Screen -> Doom: the visitor's gestures, typed.
  useEffect(() => {
    if (!client) return;
    return on('app-event', (ev: AppEvent) => {
      if (ev.event === 'mic_muted') client.enableMic(!ev.payload.muted);
      try {
        sendAppEvent((name, payload) => client.sendUIEvent(name, payload), ev);
      } catch (e) {
        // before the call is ready there is no brain to have missed it
        console.info('[doom] event not sent', ev.event, e);
      }
    });
  }, [client]);

  // Once live: the microphone follows the visitor's mute key.
  useEffect(() => {
    if (!isConnected || !client) return;
    wasConnected.current = true;
    client.enableMic(!(doom()?.live.micMuted ?? false));
    doom()?.live.connected();
  }, [isConnected, client]);

  // The scene ended the audience. After a dismiss the call stays up for Doom's goodbye
  // and ends when he stops speaking (or after GOODBYE_MS); host reset, the time cap and a
  // dead call end it at once.
  useEffect(() => {
    if (!client) return;
    const finish = () => {
      if (hungUp.current) return;
      hungUp.current = true;
      afterGoodbye.current = null;
      void hangUp(client).finally(onHungUp);
    };
    const off = on('ended', ({ reason }) => {
      if (reason !== 'dismiss') return finish();
      const timer = window.setTimeout(finish, GOODBYE_MS);
      afterGoodbye.current = () => {
        window.clearTimeout(timer);
        finish();
      };
    });
    return () => {
      off();
      // a new visitor's call replaced this one mid-goodbye
      if (!hungUp.current) {
        hungUp.current = true;
        void hangUp(client);
      }
    };
  }, [client, onHungUp]);

  // A call that could not start, or dropped on its own, sends the scene back to the gate.
  const reported = useRef<string | null>(null);
  useEffect(() => {
    if (error && reported.current !== error) {
      reported.current = error;
      console.warn('[doom] call failed:', error);
      doom()?.live.failed(CALL_FAILED);
    }
  }, [error]);
  useEffect(() => {
    if (transportState === 'disconnected' && wasConnected.current && !hungUp.current) {
      wasConnected.current = false;
      doom()?.live.failed(CALL_DROPPED);
    }
  }, [transportState]);

  return <AvatarInGlass client={client ?? null} />;
}

async function hangUp(client: PipecatClient) {
  try {
    await client.disconnectBot();
  } catch {
    /* already gone */
  }
  try {
    await client.disconnect();
  } catch {
    /* already gone */
  }
}

/**
 * Emily inside the forged frame. The runtime draws on its own background, so the
 * face sits in the scrying glass as it is, under the glass's sheen.
 */
function AvatarInGlass({ client }: { client: PipecatClient | null }) {
  const mount = document.getElementById('avatar-mount');
  useEffect(() => {
    const slot = document.getElementById('avatar-slot');
    if (!client || !slot) return;
    slot.classList.add('has-avatar');
    return () => slot.classList.remove('has-avatar');
  }, [client]);
  if (!mount || !client) return null;
  return createPortal(<Avatar client={client} character={CHARACTER} aria-label="Doom" />, mount);
}
