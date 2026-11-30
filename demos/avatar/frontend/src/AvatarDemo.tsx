/**
 * The avatar demo: pick one of our characters and a language, then talk Harry
 * Potter with them.
 *
 * Two views on one page. **The picker** shows every character the demo offers,
 * each with its still, name and gender, filterable by gender and by the
 * language you want to speak. **The stage** is the picked character's live face
 * at full size, with the language-and-accent menu (every locale that
 * character's voice speaks), the call controls and the captions.
 *
 * The browser half of a call is a stock `PipecatClient` over the transport from
 * `@voqalize/client-transport`; the only Voqalize-specific code is the request
 * that starts the call and the one line over its answer (`src/config.ts`). The
 * face is `@voqalize/avatar`, handed that same client and a character name.
 *
 * **The face and the language are chosen before the call, never during it.**
 * They ride the connect request's `init`, and the brain configures the face's
 * own voice in that locale before its opener (`backend/potter.py`), so the
 * first word is already in the right voice and accent. Both menus lock while
 * the call is up.
 */

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { PipecatClient, RTVIEvent, type UICommandData } from "@pipecat-ai/client-js";
import { type AvatarInstance, createAvatar } from "@voqalize/avatar";
import { createVoqalizeTransport } from "@voqalize/client-transport";
import { FOOTNOTE, useVoqalizeMedia, type VoqalizeMedia } from "@voqalize/demo-kit";
import { ArrowLeft, Mic, MicOff, PhoneOff, Sparkles } from "lucide-react";
import logoDark from "./assets/voqalize-logo-dark.png";
import logoLight from "./assets/voqalize-logo-light.png";
import { asUiAction, sendAppEvent } from "./actions.gen";
import { connectRequest, demo, withRealHeaders } from "./config";
import {
  byLanguage,
  type Character,
  languageName,
  type Locale,
  loadRoster,
  pickLocale,
} from "./roster";
import "./styles.css";

/** The call's length. The brain enforces it; the page only shows it. */
const LIMIT_S = 180;

/** Things to say, for a visitor who has never met a voice demo. */
const IDEAS = [
  "Ask me a trivia question.",
  "Was Snape a hero or a villain?",
  "Give me a riddle to solve.",
  "Which house would you sort me into?",
];

type Phase = "idle" | "connecting" | "live" | "ended";
type Activity = "listening" | "thinking" | "speaking";

const ACTIVITY_LABEL: Record<Activity, string> = {
  listening: "Listening",
  thinking: "Thinking",
  speaking: "Speaking",
};

// ── The call ────────────────────────────────────────────────────────────────

/** One client for the page's life, so the face can be mounted on it before
 *  the call exists. Nothing opens a microphone until the visitor starts. */
function useCall(media: VoqalizeMedia) {
  const [call] = useState(() => {
    const transport = createVoqalizeTransport({ mediaManager: media.manager });
    const client = new PipecatClient({ transport, enableMic: true, enableCam: false });
    return { transport, client, bound: false };
  });
  const [phase, setPhase] = useState<Phase>("idle");
  const [error, setError] = useState<string | null>(null);
  const [endReason, setEndReason] = useState<string | null>(null);

  useEffect(() => {
    // Not from the initializer: StrictMode would bind the media to a client it
    // then throws away.
    if (call.bound) return;
    call.bound = true;
    media.onClient(call.client);
  }, [call, media]);

  useEffect(() => {
    const client = call.client;
    const onConnected = () => setPhase("live");
    const onDisconnected = () => setPhase((p) => (p === "idle" ? p : "ended"));
    const onCommand = ({ command, payload }: UICommandData) => {
      const action = asUiAction(command, payload);
      if (action?.command === "show_end_card") setEndReason(action.payload.reason);
    };
    client.on(RTVIEvent.Connected, onConnected);
    client.on(RTVIEvent.Disconnected, onDisconnected);
    client.on(RTVIEvent.UICommand, onCommand);
    return () => {
      client.off(RTVIEvent.Connected, onConnected);
      client.off(RTVIEvent.Disconnected, onDisconnected);
      client.off(RTVIEvent.UICommand, onCommand);
    };
  }, [call]);

  const begin = useCallback(
    async (init: Record<string, unknown>) => {
      const { client, transport } = call;
      if (!["initialized", "disconnected", "error"].includes(client.state)) return;
      setError(null);
      setEndReason(null);
      setPhase("connecting");
      try {
        const response = await client.startBot(connectRequest(init));
        if (typeof response === "object" && response !== null && "iceConfig" in response) {
          transport.iceServers = (response as { iceConfig: { iceServers: RTCIceServer[] } }).iceConfig.iceServers;
        }
        await client.connect(withRealHeaders(response));
      } catch (err) {
        console.error("Connection error:", err);
        setPhase("idle");
        setError(
          err instanceof Error && /permission|notallowed/i.test(`${err.name} ${err.message}`)
            ? "The call needs your microphone. Allow it in the browser, then try again."
            : "The call did not start. Please try again in a moment.",
        );
      }
    },
    [call],
  );

  const end = useCallback(async () => {
    try {
      await call.client.disconnectBot();
    } catch {
      // Not connected: nothing to end on the server's side.
    }
    await call.client.disconnect();
    setPhase((p) => (p === "idle" ? p : "ended"));
  }, [call]);

  const reset = useCallback(() => {
    setPhase("idle");
    setEndReason(null);
  }, []);

  return { client: call.client, phase, error, endReason, begin, end, reset };
}

// ── The face ────────────────────────────────────────────────────────────────

/**
 * The live face in its 4:3 frame. The still covers the wait and goes once the
 * runtime has drawn into the mount, so the photo's edges never show behind
 * the face.
 */
function Face({ character, client }: { character: Character; client: PipecatClient }) {
  const mount = useRef<HTMLDivElement>(null);
  const [drawn, setDrawn] = useState(false);

  useEffect(() => {
    const el = mount.current;
    if (!el) return;
    setDrawn(false);
    let avatar: AvatarInstance | null = null;
    // The runtime inserts its canvas hidden and shows it once the first frame
    // is drawn, so "drawn" is a visible canvas with a size, not merely one.
    const check = () => {
      const canvas = el.querySelector<HTMLElement>("canvas, img, video");
      if (!canvas || canvas.getBoundingClientRect().width === 0) return;
      const style = getComputedStyle(canvas);
      if (style.visibility === "hidden" || style.display === "none" || style.opacity === "0") return;
      requestAnimationFrame(() => setDrawn(true));
      watch.disconnect();
      clearInterval(poll);
    };
    const watch = new MutationObserver(check);
    watch.observe(el, { childList: true, subtree: true, attributes: true });
    // A style change made through a stylesheet class is not a mutation here.
    const poll = window.setInterval(check, 250);
    try {
      avatar = createAvatar({ mount: el, client, character: character.face });
      check();
    } catch (err) {
      console.error("avatar", err);
    }
    return () => {
      watch.disconnect();
      clearInterval(poll);
      avatar?.destroy();
    };
  }, [character.face, client]);

  return (
    <>
      <img
        className={`pt-still${drawn ? " is-gone" : ""}`}
        src={character.still}
        alt=""
        aria-hidden
      />
      <div className="pt-mount" ref={mount} aria-label={`${character.name}, live`} />
    </>
  );
}

// ── Captions ────────────────────────────────────────────────────────────────

/** What the character is saying, as it is spoken, and the visitor's last words
 *  under it, so a half-heard sentence can be read back. */
function Captions({ client, name }: { client: PipecatClient; name: string }) {
  const [bot, setBot] = useState("");
  const [user, setUser] = useState("");
  const fresh = useRef(true);

  useEffect(() => {
    const onBot = (data: { text: string }) => {
      if (!data.text) return;
      setBot((prev) => (fresh.current ? data.text : `${prev} ${data.text}`).replace(/\s+/g, " ").trim());
      fresh.current = false;
    };
    const onStop = () => {
      fresh.current = true;
    };
    const onUser = (data: { text: string; final: boolean }) => {
      if (data.text) setUser(data.text);
    };
    client.on(RTVIEvent.BotTtsText, onBot);
    client.on(RTVIEvent.BotStoppedSpeaking, onStop);
    client.on(RTVIEvent.UserTranscript, onUser);
    return () => {
      client.off(RTVIEvent.BotTtsText, onBot);
      client.off(RTVIEvent.BotStoppedSpeaking, onStop);
      client.off(RTVIEvent.UserTranscript, onUser);
    };
  }, [client]);

  return (
    <div className="pt-captions" aria-live="polite">
      <p className="pt-cap-bot">
        {bot ? (
          <>
            <span className="pt-cap-who">{name}</span>
            {bot}
          </>
        ) : (
          <span className="pt-cap-wait">{name} will say hello in a moment.</span>
        )}
      </p>
      {user ? (
        <p className="pt-cap-user">
          <span className="pt-cap-who">You</span>
          {user}
        </p>
      ) : null}
    </div>
  );
}

// ── The picker ──────────────────────────────────────────────────────────────

function Picker({
  roster,
  language,
  onLanguage,
  onPick,
}: {
  roster: Character[];
  language: string;
  onLanguage: (code: string) => void;
  onPick: (c: Character) => void;
}) {
  const [gender, setGender] = useState<"all" | "female" | "male">("all");

  const languages = useMemo(() => {
    const counts = new Map<string, number>();
    for (const c of roster) for (const code of new Set(c.locales.map((l) => l.language))) counts.set(code, (counts.get(code) ?? 0) + 1);
    return [...counts.keys()].map((code) => ({ code, name: languageName(code) })).sort((a, b) => a.name.localeCompare(b.name));
  }, [roster]);
  const localeCount = useMemo(() => new Set(roster.flatMap((c) => c.locales.map((l) => l.tag))).size, [roster]);

  const shown = roster.filter(
    (c) => (gender === "all" || c.gender === gender) && (!language || c.locales.some((l) => l.language === language)),
  );

  return (
    <section className="pt-picker" aria-labelledby="pick-title">
      <div className="pt-hero">
        <p className="pt-eyebrow">
          <span className="pt-live-dot" aria-hidden /> Live voice demo
        </p>
        <h1 id="pick-title">
          Talk <span className="pt-mark">Harry Potter</span> with one of our characters
        </h1>
        <p className="pt-lede">
          Pick a character and a language, then start a three-minute voice call. Trade trivia, argue
          fan theories, or try to stump them with a riddle.
        </p>
      </div>

      <div className="pt-filters" role="group" aria-label="Filter characters">
        <div className="pt-seg" role="radiogroup" aria-label="Gender">
          {(["all", "female", "male"] as const).map((g) => (
            <button
              key={g}
              type="button"
              role="radio"
              aria-checked={gender === g}
              className={gender === g ? "is-on" : ""}
              onClick={() => setGender(g)}
            >
              {g === "all" ? "Everyone" : g === "female" ? "Female" : "Male"}
            </button>
          ))}
        </div>
        <label className="pt-select-wrap">
          <span>Speaks</span>
          <select value={language} onChange={(e) => onLanguage(e.target.value)}>
            <option value="">Any language</option>
            {languages.map((l) => (
              <option key={l.code} value={l.code}>
                {l.name}
              </option>
            ))}
          </select>
        </label>
        <p className="pt-count">
          {shown.length} of {roster.length} characters · {localeCount} languages and accents
        </p>
      </div>

      <ul className="pt-grid">
        {shown.map((c) => {
          const langs = new Set(c.locales.map((l) => l.language)).size;
          return (
            <li key={c.face}>
              <button type="button" className="pt-card" onClick={() => onPick(c)}>
                <span className="pt-card-img">
                  <img src={c.still} alt="" loading="lazy" decoding="async" />
                </span>
                <span className="pt-card-body">
                  <span className="pt-card-name">{c.name}</span>
                  <span className="pt-card-meta">
                    {c.gender === "female" ? "Female" : c.gender === "male" ? "Male" : c.gender} ·{" "}
                    {langs === 1 ? "1 language" : `${langs} languages`}
                  </span>
                </span>
              </button>
            </li>
          );
        })}
      </ul>
      {shown.length === 0 ? <p className="pt-empty">No character matches those filters.</p> : null}
    </section>
  );
}

// ── The stage ───────────────────────────────────────────────────────────────

function Stage({
  character,
  locale,
  onLocale,
  onBack,
  call,
}: {
  character: Character;
  locale: Locale;
  onLocale: (tag: string) => void;
  onBack: () => void;
  call: ReturnType<typeof useCall>;
}) {
  const { client, phase } = call;
  const [activity, setActivity] = useState<Activity>("listening");
  const [mic, setMic] = useState(true);
  const [left, setLeft] = useState(LIMIT_S);
  const live = phase === "live";
  const busy = phase === "connecting" || live;

  useEffect(() => {
    const on = (a: Activity) => () => setActivity(a);
    const listening = on("listening");
    const thinking = on("thinking");
    const speaking = on("speaking");
    client.on(RTVIEvent.UserStartedSpeaking, listening);
    client.on(RTVIEvent.BotLlmStarted, thinking);
    client.on(RTVIEvent.BotStartedSpeaking, speaking);
    client.on(RTVIEvent.BotStoppedSpeaking, listening);
    return () => {
      client.off(RTVIEvent.UserStartedSpeaking, listening);
      client.off(RTVIEvent.BotLlmStarted, thinking);
      client.off(RTVIEvent.BotStartedSpeaking, speaking);
      client.off(RTVIEvent.BotStoppedSpeaking, listening);
    };
  }, [client]);

  // Live: the microphone opens, the clock starts, and the brain is told the
  // page is listening (its opening wave waits for that).
  useEffect(() => {
    if (!live) return;
    client.enableMic(true);
    setMic(true);
    setActivity("listening");
    sendAppEvent((event, payload) => client.sendUIEvent(event, payload), { event: "ready", payload: {} });
    const started = Date.now();
    setLeft(LIMIT_S);
    const tick = setInterval(() => setLeft(Math.max(0, LIMIT_S - Math.round((Date.now() - started) / 1000))), 1000);
    return () => clearInterval(tick);
  }, [live, client]);

  const toggleMic = () => {
    const next = !mic;
    client.enableMic(next);
    setMic(next);
  };

  const start = () =>
    void call.begin({
      surface: "avatar-chat",
      avatar: character.face,
      voice: character.voice,
      locale: locale.tag,
      language_name: locale.label,
    });

  const groups = byLanguage(character.locales);
  const clock = `${Math.floor(left / 60)}:${String(left % 60).padStart(2, "0")}`;

  return (
    <section className="pt-stage" aria-label={`Call with ${character.name}`}>
      <div className="pt-stage-top">
        <button type="button" className="pt-back" onClick={onBack} disabled={busy}>
          <ArrowLeft size={16} aria-hidden /> All characters
        </button>
      </div>

      <div className="pt-stage-grid">
        <div className="pt-stage-main">
          <div className={`pt-frame${live ? " is-live" : ""}`}>
            <Face character={character} client={client} />
            {live ? (
              <div className={`pt-chip is-${mic ? activity : "muted"}`}>
                <span className="pt-chip-dot" aria-hidden />
                <span>{mic ? ACTIVITY_LABEL[activity] : "Muted"}</span>
                <span className="pt-chip-clock">{clock}</span>
              </div>
            ) : null}
            {phase === "ended" ? (
              <div className="pt-ended">
                <h2>{call.endReason === "time_limit" ? "That’s the three minutes." : "Call ended."}</h2>
                <p>Thanks for talking with {character.name}.</p>
                <div className="pt-ended-actions">
                  <button type="button" className="pt-btn pt-btn-primary" onClick={call.reset}>
                    Talk again
                  </button>
                  <button type="button" className="pt-btn" onClick={onBack}>
                    Pick someone else
                  </button>
                </div>
              </div>
            ) : null}
          </div>
          {live ? <Captions client={client} name={character.name} /> : null}
        </div>

        <aside className="pt-panel">
          <div className="pt-who">
            <h1>{character.name}</h1>
            <p>
              {character.gender === "female" ? "Female" : character.gender === "male" ? "Male" : character.gender}{" "}
              · Voqalize character · Harry Potter fan
            </p>
          </div>

          <label className="pt-field">
            <span>Language and accent</span>
            <select value={locale.tag} onChange={(e) => onLocale(e.target.value)} disabled={busy}>
              {groups.map((g) =>
                g.locales.length === 1 ? (
                  <option key={g.language} value={g.locales[0].tag}>
                    {g.locales[0].label}
                  </option>
                ) : (
                  <optgroup key={g.language} label={g.name}>
                    {g.locales.map((l) => (
                      <option key={l.tag} value={l.tag}>
                        {l.label}
                      </option>
                    ))}
                  </optgroup>
                ),
              )}
            </select>
            <small>
              {character.name} speaks {character.locales.length === 1 ? "one language" : `${character.locales.length} languages and accents`}.
              {busy ? " Set for this call." : " The whole call is in the one you pick."}
            </small>
          </label>

          {live ? (
            <div className="pt-controls">
              <button type="button" className={`pt-btn pt-btn-round${mic ? "" : " is-off"}`} onClick={toggleMic} aria-pressed={!mic}>
                {mic ? <Mic size={18} aria-hidden /> : <MicOff size={18} aria-hidden />}
                {mic ? "Mute" : "Unmute"}
              </button>
              <button type="button" className="pt-btn pt-btn-end" onClick={() => void call.end()}>
                <PhoneOff size={18} aria-hidden /> End call
              </button>
            </div>
          ) : phase !== "ended" ? (
            <div className="pt-start">
              <button type="button" className="pt-btn pt-btn-primary pt-btn-big" onClick={start} disabled={phase === "connecting"}>
                {phase === "connecting" ? "Connecting…" : `Start the call with ${character.name}`}
              </button>
              <p className="pt-foot">{FOOTNOTE}</p>
            </div>
          ) : null}

          {call.error ? (
            <p className="pt-error" role="alert">
              {call.error}
            </p>
          ) : null}

          <div className="pt-ideas">
            <p>
              <Sparkles size={14} aria-hidden /> Things to try
            </p>
            <ul>
              {IDEAS.map((idea) => (
                <li key={idea}>“{idea}”</li>
              ))}
            </ul>
            <small>Say them in the language you picked.</small>
          </div>
        </aside>
      </div>
    </section>
  );
}

// ── The page ────────────────────────────────────────────────────────────────

function readUrl() {
  const q = new URLSearchParams(window.location.search);
  return { face: q.get("avatar")?.toLowerCase() ?? null, locale: q.get("locale"), language: q.get("language") ?? "" };
}

function writeUrl(face: string | null, locale: string | null, language: string) {
  const url = new URL(window.location.href);
  const set = (k: string, v: string | null) => (v ? url.searchParams.set(k, v) : url.searchParams.delete(k));
  set("avatar", face);
  set("locale", face ? locale : null);
  set("language", face ? null : language || null);
  if (url.href !== window.location.href) window.history.replaceState(window.history.state, "", url);
}

export function AvatarDemo() {
  const media = useVoqalizeMedia();
  const call = useCall(media);
  const initial = useRef(readUrl()).current;

  const [roster, setRoster] = useState<Character[] | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [face, setFace] = useState<string | null>(initial.face);
  const [localeTag, setLocaleTag] = useState<string | null>(initial.locale);
  const [language, setLanguage] = useState(initial.language);

  const load = useCallback(() => {
    setLoadError(null);
    loadRoster().then(setRoster, (err: unknown) => {
      console.error(err);
      setLoadError("The characters did not load. Check your connection and try again.");
    });
  }, []);
  useEffect(load, [load]);

  const character = roster?.find((c) => c.face === face) ?? null;
  const locale = character ? pickLocale(character, localeTag, language) : null;

  useEffect(() => {
    if (roster) writeUrl(character?.face ?? null, locale?.tag ?? null, language);
  }, [roster, character, locale, language]);

  const pick = (c: Character) => {
    setFace(c.face);
    setLocaleTag(pickLocale(c, null, language).tag);
    window.scrollTo({ top: 0 });
  };
  const back = () => {
    call.reset();
    setFace(null);
    window.scrollTo({ top: 0 });
  };

  const unprovisioned = !demo.agentId || !demo.publishableKey;

  return (
    <div className="pt-root">
      <header className="pt-head">
        <a className="pt-logo" href="/" aria-label="Voqalize home">
          <picture>
            <source srcSet={logoDark} media="(prefers-color-scheme: dark)" />
            <img src={logoLight} alt="Voqalize" width={96} height={32} />
          </picture>
        </a>
        <nav className="pt-nav">
          <a href="/demos/">All demos</a>
        </nav>
      </header>

      <main className="pt-main">
        {unprovisioned ? (
          <p className="pt-error">This demo is not provisioned: no agent id or publishable key was set at build.</p>
        ) : null}
        {loadError ? (
          <div className="pt-error">
            {loadError}{" "}
            <button type="button" className="pt-link" onClick={load}>
              Try again
            </button>
          </div>
        ) : !roster ? (
          <div className="pt-loading" aria-busy>
            <span className="pt-spinner" aria-hidden /> Loading the characters…
          </div>
        ) : character && locale ? (
          <Stage character={character} locale={locale} onLocale={setLocaleTag} onBack={back} call={call} />
        ) : (
          <Picker roster={roster} language={language} onLanguage={setLanguage} onPick={pick} />
        )}
      </main>

      <footer className="pt-footer">
        <p>
          A Voqalize demo. The characters are Voqalize’s own; Harry Potter is a fan topic here, and this
          demo is not affiliated with or endorsed by its author, publishers or studios.
        </p>
      </footer>
    </div>
  );
}
