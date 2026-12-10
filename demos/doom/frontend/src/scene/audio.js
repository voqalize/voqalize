// Synthesized sound for Iron and Emerald. Web Audio only, created inside the gate gesture.
// Every method is a no-op until start() succeeds, and always when ?mute=1 (no context is made).
//
// Mix: four buses -> glue compressor -> brick-wall limiter -> out.
//   music  drone + mood layers (anger tritone, respect fifth, amusement shimmer)   ducked
//   amb    hologram hum, thunder, whooshes, swells                               ducked
//   ui     plate lock, rail tick, focus ping, etch ticks, chime, alarm
//   fx     refuse slam, glitch, shatter, Doombot step
// Each bus has a dry path and a send into one shared hall reverb (generated impulse).
// duck(true) dips music + amb by DUCK_DB while a Doom caption is being revealed (his voice),
// and recovers after. Peak levels per sound were measured offline (OfflineAudioContext).

const DUCK_DB = -8;
const db = (d) => Math.pow(10, d / 20);

export function createAudio(muted) {
  let ctx = null, master, glue, limiter, verbIn;
  const bus = {};
  let drone = null, hum = null, noiseBuf = null;
  let mood = { anger: 0, amusement: 0, respect: 0 };
  let ducked = false;

  // bus trims (dB): the one place to rebalance the mix
  const TRIM = { music: -9, amb: -7, ui: -10, fx: -2 };
  const SEND = { music: 0.55, amb: 0.5, ui: 0.22, fx: 0.32 };

  function makeImpulse(seconds, decay) {
    const len = Math.floor(ctx.sampleRate * seconds);
    const b = ctx.createBuffer(2, len, ctx.sampleRate);
    for (let c = 0; c < 2; c++) {
      const d = b.getChannelData(c);
      // short pre-delay, a few early reflections, then a dark-ish diffuse tail: a big stone hall
      const pre = Math.floor(ctx.sampleRate * 0.018);
      let lp = 0;
      for (let i = pre; i < len; i++) {
        const t = (i - pre) / (len - pre);
        lp += ((Math.random() * 2 - 1) - lp) * (0.55 - 0.35 * t);
        d[i] = lp * Math.pow(1 - t, decay);
      }
      for (const [ms, a] of [[23, 0.5], [37, 0.35], [53, 0.3], [71, 0.22]]) {
        const k = Math.floor(ctx.sampleRate * (ms + c * 3) / 1000); if (k < len) d[k] += a * (c ? -1 : 1);
      }
    }
    return b;
  }

  function noise() {
    const s = ctx.createBufferSource();
    s.buffer = noiseBuf; s.loop = true; s.loopStart = Math.random();
    return s;
  }

  function makeBus(name) {
    const dry = ctx.createGain(), wet = ctx.createGain(), duckD = ctx.createGain(), duckW = ctx.createGain();
    dry.gain.value = db(TRIM[name]); wet.gain.value = db(TRIM[name]) * SEND[name];
    dry.connect(duckD); duckD.connect(master);
    wet.connect(duckW); duckW.connect(verbIn);
    bus[name] = { dry, wet, duck: [duckD.gain, duckW.gain] };
  }

  // route a source node to a bus; `wet` scales that sound's own reverb send (0..1+)
  function out(node, wet = 0.5, b = "ui") {
    const B = bus[b] || bus.ui;
    node.connect(B.dry);
    if (wet > 0) { const g = ctx.createGain(); g.gain.value = wet; node.connect(g); g.connect(B.wet); }
  }

  function env(g, t, a, peak, d, sustain = 0.0001) {
    g.gain.cancelScheduledValues(t);
    g.gain.setValueAtTime(0.0001, t);
    g.gain.exponentialRampToValueAtTime(Math.max(0.0002, peak), t + a);
    g.gain.exponentialRampToValueAtTime(sustain, t + a + d);
  }

  function start() {
    if (muted) return;
    if (ctx) { if (ctx.state === "suspended") ctx.resume(); return; }
    try { ctx = new (window.AudioContext || window.webkitAudioContext)(); } catch { ctx = null; return; }
    if (ctx.state === "suspended" && ctx.resume) ctx.resume();
    build();
  }

  function build() {
    master = ctx.createGain(); master.gain.value = 0.0001;
    glue = ctx.createDynamicsCompressor();
    glue.threshold.value = -18; glue.knee.value = 8; glue.ratio.value = 3; glue.attack.value = 0.01; glue.release.value = 0.3;
    limiter = ctx.createDynamicsCompressor();
    limiter.threshold.value = -2; limiter.knee.value = 0; limiter.ratio.value = 20; limiter.attack.value = 0.001; limiter.release.value = 0.1;
    const outGain = ctx.createGain(); outGain.gain.value = db(-1);
    master.connect(glue); glue.connect(limiter); limiter.connect(outGain); outGain.connect(ctx.destination);
    const verb = ctx.createConvolver(); verb.buffer = makeImpulse(3.8, 2.8);
    verbIn = ctx.createGain(); verbIn.gain.value = 0.8;
    const verbHp = ctx.createBiquadFilter(); verbHp.type = "highpass"; verbHp.frequency.value = 90;   // keep the low end dry and tight
    verbIn.connect(verbHp); verbHp.connect(verb); verb.connect(master);
    for (const n of ["music", "amb", "ui", "fx"]) makeBus(n);
    const len = ctx.sampleRate * 3;
    noiseBuf = ctx.createBuffer(1, len, ctx.sampleRate);
    const nd = noiseBuf.getChannelData(0);
    for (let i = 0; i < len; i++) nd[i] = Math.random() * 2 - 1;
    master.gain.exponentialRampToValueAtTime(1, ctx.currentTime + 2.5);
    buildDrone();
    buildHum();
    applyMood();
  }

  function buildDrone() {
    const t = ctx.currentTime;
    const lp = ctx.createBiquadFilter(); lp.type = "lowpass"; lp.frequency.value = 220; lp.Q.value = 1.4;
    const g = ctx.createGain(); g.gain.value = 0.0001; g.gain.exponentialRampToValueAtTime(0.2, t + 4);
    lp.connect(g); out(g, 0.6, "music");
    const mk = (type, f, det, gain, dest) => { const o = ctx.createOscillator(); o.type = type; o.frequency.value = f; o.detune.value = det; const og = ctx.createGain(); og.gain.value = gain; o.connect(og); og.connect(dest); o.start(); return { o, g: og }; };
    const base = [mk("sawtooth", 55, -7, 0.32, lp), mk("sawtooth", 55, 6, 0.32, lp), mk("sine", 27.5, 0, 0.8, lp), mk("triangle", 110, 3, 0.12, lp)];
    // anger: a tritone, driven
    const shaper = ctx.createWaveShaper();
    const curve = new Float32Array(1024); for (let i = 0; i < 1024; i++) { const x = i / 512 - 1; curve[i] = Math.tanh(x * 4); }
    shaper.curve = curve;
    const angerG = ctx.createGain(); angerG.gain.value = 0;
    const angerLp = ctx.createBiquadFilter(); angerLp.type = "lowpass"; angerLp.frequency.value = 900;
    shaper.connect(angerLp); angerLp.connect(angerG); out(angerG, 0.5, "music");
    mk("sawtooth", 77.78, 0, 0.4, shaper); mk("sawtooth", 38.89, 4, 0.4, shaper);
    // respect: an open fifth, warm (royal)
    const respG = ctx.createGain(); respG.gain.value = 0; out(respG, 0.8, "music");
    mk("sine", 82.41, 0, 0.5, respG); mk("sine", 164.8, 2, 0.25, respG); mk("triangle", 110, -3, 0.25, respG);
    // amusement: a slow, high shimmer
    const amuseG = ctx.createGain(); amuseG.gain.value = 0;
    const trem = ctx.createGain(); trem.gain.value = 0.6; amuseG.connect(trem); out(trem, 1, "music");
    const tl = ctx.createOscillator(); tl.frequency.value = 0.35; const tlg = ctx.createGain(); tlg.gain.value = 0.4; tl.connect(tlg); tlg.connect(trem.gain); tl.start();
    mk("sine", 659.3, 0, 0.3, amuseG); mk("sine", 880, 5, 0.2, amuseG);
    const lfo = ctx.createOscillator(); lfo.frequency.value = 0.07; const lfoG = ctx.createGain(); lfoG.gain.value = 60; lfo.connect(lfoG); lfoG.connect(lp.frequency); lfo.start();
    drone = { lp, g, angerG, angerLp, respG, amuseG, base };
  }

  function buildHum() {
    const bp = ctx.createBiquadFilter(); bp.type = "bandpass"; bp.frequency.value = 180; bp.Q.value = 0.8;
    const g = ctx.createGain(); g.gain.value = 0.0001;
    const trem = ctx.createGain(); trem.gain.value = 0.7;
    const lfo = ctx.createOscillator(); lfo.frequency.value = 6.5; const lg = ctx.createGain(); lg.gain.value = 0.3; lfo.connect(lg); lg.connect(trem.gain); lfo.start();
    bp.connect(trem); trem.connect(g); out(g, 0.35, "amb");
    for (const [f, a] of [[98, 0.6], [196, 0.35], [294, 0.18], [392.5, 0.08]]) { const o = ctx.createOscillator(); o.frequency.value = f; const og = ctx.createGain(); og.gain.value = a; o.connect(og); og.connect(bp); o.start(); }
    hum = { g };
  }

  function applyMood() {
    if (!ctx || !drone) return;
    const t = ctx.currentTime, { anger, amusement, respect } = mood;
    drone.lp.frequency.setTargetAtTime(160 + anger * 520 + respect * 80, t, 1.2);
    drone.angerG.gain.setTargetAtTime(Math.max(0, anger - 0.15) * 0.08, t, 1.0);
    drone.angerLp.frequency.setTargetAtTime(500 + anger * 1400, t, 1.0);
    drone.respG.gain.setTargetAtTime(respect * 0.07, t, 1.5);
    drone.amuseG.gain.setTargetAtTime(amusement * 0.016, t, 1.5);
    for (const b of drone.base) b.o.detune.setTargetAtTime(b.o.detune.value * 0.5 + (Math.random() - 0.5) * anger * 18, t, 2);
  }

  // short metallic strike: the shared voice of every forged plate locking into place
  function strike(level, pitch, b = "ui", wet = 0.3) {
    const t = ctx.currentTime;
    for (const [f, a, d] of [[820, 0.18, 0.22], [1313, 0.12, 0.16], [2147, 0.07, 0.1], [3380, 0.04, 0.06], [410, 0.12, 0.3]]) {
      const o = ctx.createOscillator(); o.type = "sine"; o.frequency.value = f * pitch;
      const g = ctx.createGain(); env(g, t, 0.002, a * level, d); o.connect(g); out(g, wet, b); o.start(t); o.stop(t + d + 0.05);
    }
    const n = noise(); const bp = ctx.createBiquadFilter(); bp.type = "bandpass"; bp.frequency.value = 3500 * pitch; bp.Q.value = 1.2;
    const ng = ctx.createGain(); env(ng, t, 0.001, 0.3 * level, 0.03); n.connect(bp); bp.connect(ng); out(ng, wet * 0.7, b); n.start(t); n.stop(t + 0.08);
    const th = ctx.createOscillator(); th.frequency.setValueAtTime(140 * Math.sqrt(pitch), t); th.frequency.exponentialRampToValueAtTime(60, t + 0.12);
    const tg = ctx.createGain(); env(tg, t, 0.002, 0.28 * level, 0.14); th.connect(tg); out(tg, 0.1, b); th.start(t); th.stop(t + 0.2);
  }

  const api = {
    get on() { return !!ctx; },
    start,
    setMood(m) { mood = { ...m }; applyMood(); },
    setHolo(level) { if (ctx && hum) hum.g.gain.setTargetAtTime(0.0001 + level * 0.05, ctx.currentTime, 0.4); },
    // Doom is speaking (caption reveal): dip music + ambience, recover after
    duck(on) {
      on = !!on;
      if (on === ducked) return;
      ducked = on;
      if (!ctx) return;
      const t = ctx.currentTime, v = on ? db(DUCK_DB) : 1;
      for (const n of ["music", "amb"]) for (const p of bus[n].duck) { p.cancelScheduledValues(t); p.setTargetAtTime(v, t, on ? 0.08 : 0.45); }
    },
    get ducked() { return ducked; },
    thunder(intensity = 1, delay = 0.6) {
      if (!ctx) return;
      const t = ctx.currentTime + delay;
      const n = noise(); const lp = ctx.createBiquadFilter(); lp.type = "lowpass"; lp.frequency.setValueAtTime(900 * intensity + 200, t); lp.frequency.exponentialRampToValueAtTime(60, t + 4);
      const g = ctx.createGain(); env(g, t, 0.06, 0.5 * intensity, 4.5);
      n.connect(lp); lp.connect(g); out(g, 0.6, "amb"); n.start(t); n.stop(t + 5);
      const o = ctx.createOscillator(); o.type = "sine"; o.frequency.setValueAtTime(48, t); o.frequency.exponentialRampToValueAtTime(26, t + 3);
      const og = ctx.createGain(); env(og, t, 0.2, 0.3 * intensity, 3.2); o.connect(og); out(og, 0.3, "amb"); o.start(t); o.stop(t + 3.6);
      if (intensity > 0.8) {
        const c = noise(); const hp = ctx.createBiquadFilter(); hp.type = "highpass"; hp.frequency.value = 1800;
        const cg = ctx.createGain(); env(cg, t, 0.005, 0.22, 0.35); c.connect(hp); hp.connect(cg); out(cg, 0.8, "amb"); c.start(t); c.stop(t + 0.5);
      }
    },
    // UI family, matched levels (see header)
    lock(pitch = 1) { if (ctx) strike(0.85, pitch, "ui", 0.35); },        // a plate slides home
    clank(level = 1, pitch = 1) { if (ctx) strike(level, pitch, "ui", 0.3); },
    railTick() {                                                          // chapter rail advances
      if (!ctx) return;
      const t = ctx.currentTime;
      for (const [dt, f] of [[0, 2400], [0.07, 3100]]) {
        const o = ctx.createOscillator(); o.type = "triangle"; o.frequency.value = f;
        const g = ctx.createGain(); env(g, t + dt, 0.001, 0.15, 0.05); o.connect(g); out(g, 0.25, "ui"); o.start(t + dt); o.stop(t + dt + 0.1);
      }
      strike(0.6, 1.6, "ui", 0.2);
    },
    ping() {                                                              // focus tag clamps on
      if (!ctx) return;
      const t = ctx.currentTime;
      for (const [f, a, d] of [[1568, 0.1, 0.9], [2349, 0.05, 0.6]]) {
        const o = ctx.createOscillator(); o.type = "sine"; o.frequency.value = f;
        const g = ctx.createGain(); env(g, t, 0.003, a, d); o.connect(g); out(g, 0.7, "ui"); o.start(t); o.stop(t + d + 0.1);
      }
      strike(0.65, 1.25, "ui", 0.2);
    },
    tick(level = 0.5) {
      if (!ctx) return;
      const t = ctx.currentTime;
      const n = noise(); const bp = ctx.createBiquadFilter(); bp.type = "bandpass"; bp.frequency.value = 5200 + Math.random() * 1200; bp.Q.value = 3;
      const g = ctx.createGain(); env(g, t, 0.001, 0.06 * level, 0.025); n.connect(bp); bp.connect(g); out(g, 0.15, "ui"); n.start(t); n.stop(t + 0.05);
    },
    whoosh(seconds = 2.5, level = 1) {
      if (!ctx) return;
      const t = ctx.currentTime;
      const n = noise(); const bp = ctx.createBiquadFilter(); bp.type = "bandpass"; bp.Q.value = 0.9;
      bp.frequency.setValueAtTime(180, t); bp.frequency.exponentialRampToValueAtTime(700, t + seconds * 0.5); bp.frequency.exponentialRampToValueAtTime(150, t + seconds);
      const g = ctx.createGain(); g.gain.setValueAtTime(0.0001, t); g.gain.exponentialRampToValueAtTime(0.2 * level, t + seconds * 0.45); g.gain.exponentialRampToValueAtTime(0.0001, t + seconds);
      n.connect(bp); bp.connect(g); out(g, 0.5, "amb"); n.start(t); n.stop(t + seconds + 0.1);
    },
    build(level = 1) {
      if (!ctx) return;
      const t = ctx.currentTime;
      const n = noise(); const bp = ctx.createBiquadFilter(); bp.type = "bandpass"; bp.Q.value = 6;
      bp.frequency.setValueAtTime(300, t); bp.frequency.exponentialRampToValueAtTime(2400, t + 1.4);
      const g = ctx.createGain(); g.gain.setValueAtTime(0.0001, t); g.gain.exponentialRampToValueAtTime(0.2 * level, t + 1.0); g.gain.exponentialRampToValueAtTime(0.0001, t + 1.8);
      n.connect(bp); bp.connect(g); out(g, 0.5, "amb"); n.start(t); n.stop(t + 2);
      const o = ctx.createOscillator(); o.type = "triangle"; o.frequency.setValueAtTime(196, t); o.frequency.exponentialRampToValueAtTime(392, t + 1.4);
      const og = ctx.createGain(); env(og, t, 0.4, 0.07 * level, 1.4); o.connect(og); out(og, 0.6, "amb"); o.start(t); o.stop(t + 2);
    },
    glitch(seconds = 0.9) {
      if (!ctx) return;
      const t = ctx.currentTime;
      const o = ctx.createOscillator(); o.type = "square"; o.frequency.setValueAtTime(90, t);
      for (let i = 0; i < 14; i++) o.frequency.setValueAtTime(60 + Math.random() * 900, t + (i / 14) * seconds);
      const g = ctx.createGain(); g.gain.setValueAtTime(0.0001, t); g.gain.exponentialRampToValueAtTime(0.06, t + 0.05); g.gain.setValueAtTime(0.06, t + seconds - 0.05); g.gain.exponentialRampToValueAtTime(0.0001, t + seconds);
      const bp = ctx.createBiquadFilter(); bp.type = "bandpass"; bp.frequency.value = 1400; bp.Q.value = 0.7;
      o.connect(bp); bp.connect(g); out(g, 0.2, "fx"); o.start(t); o.stop(t + seconds + 0.05);
    },
    slam(delay = 0) { // grinding shutters, then the sigil strikes: the loudest moment in the piece
      if (!ctx) return;
      const t0 = ctx.currentTime, t = t0 + delay;
      const n = noise(); const bp = ctx.createBiquadFilter(); bp.type = "bandpass"; bp.frequency.setValueAtTime(260, t0); bp.frequency.linearRampToValueAtTime(520, t); bp.Q.value = 2.5;
      const am = ctx.createGain(); am.gain.value = 0.5; const saw = ctx.createOscillator(); saw.type = "sawtooth"; saw.frequency.value = 34; const sg = ctx.createGain(); sg.gain.value = 0.5; saw.connect(sg); sg.connect(am.gain); saw.start(t0); saw.stop(t + 0.05);
      const g = ctx.createGain(); g.gain.setValueAtTime(0.0001, t0); g.gain.exponentialRampToValueAtTime(0.3, t - 0.02); g.gain.exponentialRampToValueAtTime(0.0001, t + 0.06);
      n.connect(bp); bp.connect(am); am.connect(g); out(g, 0.3, "fx"); n.start(t0); n.stop(t + 0.1);
      const b = ctx.createOscillator(); b.type = "sine"; b.frequency.setValueAtTime(90, t); b.frequency.exponentialRampToValueAtTime(26, t + 0.9);
      const bg = ctx.createGain(); env(bg, t, 0.004, 0.8, 1.8); b.connect(bg); out(bg, 0.25, "fx"); b.start(t); b.stop(t + 2);
      for (const [f, a, d] of [[196, 0.2, 2.4], [311, 0.15, 1.9], [467, 0.1, 1.6], [733, 0.07, 1.1], [1291, 0.05, 0.7]]) {
        const o = ctx.createOscillator(); o.type = "sine"; o.frequency.value = f; const og = ctx.createGain(); env(og, t, 0.003, a, d); o.connect(og); out(og, 0.7, "fx"); o.start(t); o.stop(t + d + 0.1);
      }
      const c = noise(); const lp = ctx.createBiquadFilter(); lp.type = "lowpass"; lp.frequency.value = 2500; const cg = ctx.createGain(); env(cg, t, 0.002, 0.5, 0.25); c.connect(lp); lp.connect(cg); out(cg, 0.5, "fx"); c.start(t); c.stop(t + 0.4);
    },
    shatter() {
      if (!ctx) return;
      const t = ctx.currentTime;
      const n = noise(); const hp = ctx.createBiquadFilter(); hp.type = "highpass"; hp.frequency.value = 2200;
      const g = ctx.createGain(); env(g, t, 0.003, 0.32, 0.7); n.connect(hp); hp.connect(g); out(g, 0.6, "fx"); n.start(t); n.stop(t + 0.9);
      for (let i = 0; i < 12; i++) {
        const tt = t + Math.random() * 0.5; const o = ctx.createOscillator(); o.frequency.value = 1800 + Math.random() * 4200;
        const og = ctx.createGain(); env(og, tt, 0.001, 0.03 + Math.random() * 0.03, 0.15 + Math.random() * 0.3); o.connect(og); out(og, 0.6, "fx"); o.start(tt); o.stop(tt + 0.6);
      }
      const b = ctx.createOscillator(); b.type = "sawtooth"; b.frequency.setValueAtTime(110, t); b.frequency.exponentialRampToValueAtTime(40, t + 0.6);
      const lp = ctx.createBiquadFilter(); lp.type = "lowpass"; lp.frequency.value = 400; const bg = ctx.createGain(); env(bg, t, 0.005, 0.3, 0.8); b.connect(lp); lp.connect(bg); out(bg, 0.4, "fx"); b.start(t); b.stop(t + 1);
    },
    step(level = 1) { // Doombot footfall
      if (!ctx) return;
      const t = ctx.currentTime;
      const o = ctx.createOscillator(); o.frequency.setValueAtTime(70, t); o.frequency.exponentialRampToValueAtTime(30, t + 0.4);
      const g = ctx.createGain(); env(g, t, 0.003, 0.42 * level, 0.6); o.connect(g); out(g, 0.4, "fx"); o.start(t); o.stop(t + 0.7);
      strike(0.4 * level, 0.55, "fx", 0.4);
    },
    alarm() {
      if (!ctx) return;
      const t = ctx.currentTime;
      for (let i = 0; i < 2; i++) {
        const o = ctx.createOscillator(); o.type = "sawtooth"; o.frequency.setValueAtTime(220, t + i * 0.42); o.frequency.linearRampToValueAtTime(207, t + i * 0.42 + 0.35);
        const lp = ctx.createBiquadFilter(); lp.type = "lowpass"; lp.frequency.value = 1100;
        const g = ctx.createGain(); env(g, t + i * 0.42, 0.02, 0.22, 0.35); o.connect(lp); lp.connect(g); out(g, 0.5, "ui"); o.start(t + i * 0.42); o.stop(t + i * 0.42 + 0.45);
      }
    },
    chime(gold = false) {
      if (!ctx) return;
      const t = ctx.currentTime;
      const fs = gold ? [523.3, 659.3, 784] : [392, 587.3];
      fs.forEach((f, i) => { const o = ctx.createOscillator(); o.type = "sine"; o.frequency.value = f; const g = ctx.createGain(); env(g, t + i * 0.06, 0.01, 0.11, 2.2); o.connect(g); out(g, 0.8, "ui"); o.start(t + i * 0.06); o.stop(t + 2.5); });
    },
  };
  return api;
}
