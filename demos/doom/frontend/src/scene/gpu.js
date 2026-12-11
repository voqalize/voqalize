// Device profile: what this GPU can do, proven before the hall is built.
//
//  1. probe     what the context reports: WebGL2, MAX_SAMPLES, float colour buffers, limits, the
//               renderer string, plus devicePixelRatio, memory, cores, touch.
//  2. classify  the renderer string against a small local table (no dependency, no network).
//  3. tier      ultra / high / medium / low / minimal from the class, memory, cores and limits.
//  4. self-test the tier's render-target route is drawn for real, a few ms per step: an opaque
//               quad (control) and hologram-like quads with the holograms' own MAX blending into
//               a target configured like the composer's (MSAA N, half-float or 8-bit), resolved,
//               sampled and read back. The first step of the ladder whose pixels come out right
//               is the route the hall renders with.
//  5. real-frame once the hall is compiled, world.js draws the real chapter surfaces through the
//               route and the MSAA-free routes (frameGreen below) and drops MSAA if it lost them;
//               a renderer caught that way is remembered, and runs without MSAA from the start.
//
// A tier that wanted MSAA and runs without it gets pixel ratio 1 and the quarter-size bloom
// (noMsaaLook): without MSAA, full bloom turns crawling edges into flicker.
//
// OS and user-agent hints only seed the first guess where the context cannot say: the power
// preference (needed before a context exists) and the iOS memory limit (no probe sees it).
import * as THREE from "three";
import { MAXBLEND } from "./holo.js";

export const TIER_ORDER = ["minimal", "low", "medium", "high", "ultra"];

// What each tier spends. prCap: pixel-ratio cap (adaptive resolution scales it further).
// msaa: samples on the composer target (capped by MAX_SAMPLES and the self-test). bloom: full
// (the half-resolution chain), half (a quarter-resolution chain) or off. haze: the full set of
// shafts and mist cards or the light profile's subset. lights: the braziers whose light is
// evaluated in every lit material (the fake-light count is these plus 5 rims/fill/holo/key).
export const TIERS = {
  ultra:   { prCap: 1.5,  msaa: 4, bloom: "full", haze: "full", dust: 2600, ember: 700, shadow: true,  lights: [2, 3, 4, 5, 8, 9, 10, 11], texture: 1024, holoDetail: 2, low: false },
  high:    { prCap: 1.25, msaa: 4, bloom: "full", haze: "full", dust: 2600, ember: 700, shadow: true,  lights: [2, 3, 4, 5, 8, 9, 10, 11], texture: 1024, holoDetail: 2, low: false },
  medium:  { prCap: 1,    msaa: 2, bloom: "half", haze: "full", dust: 1600, ember: 420, shadow: true,  lights: [2, 3, 4, 5, 10, 11],       texture: 1024, holoDetail: 1, low: false },
  low:     { prCap: 1,    msaa: 0, bloom: "off",  haze: "low",  dust: 700,  ember: 160, shadow: false, lights: [2, 3, 10, 11],             texture: 512,  holoDetail: 0, low: true },
  minimal: { prCap: 0.75, msaa: 0, bloom: "off",  haze: "low",  dust: 400,  ember: 100, shadow: false, lights: [10, 11],                   texture: 512,  holoDetail: 0, low: true },
};

// Renderer-string patterns, first match wins. tier = where the class starts before memory,
// cores, limits and the self-test have their say.
const GPU_TABLE = [
  { re: /swiftshader|llvmpipe|softpipe|software|basic render/i, cls: "software", tier: "medium" },
  { re: /apple m\d+ (pro|max|ultra)|apple m[2-9]/i, cls: "apple-silicon-pro", tier: "ultra" },
  { re: /apple m\d/i, cls: "apple-silicon", tier: "high" },
  { re: /apple a\d+/i, cls: "apple-mobile", tier: "medium" },
  // Safari masks every Apple GPU as "Apple GPU": a Mac or an iPhone, the hints decide (below)
  { re: /apple gpu|apple paravirtual/i, cls: "apple-gpu", tier: "high" },
  { re: /rtx|gtx (1[06-9]|16)\d\d|radeon (rx|pro) |radeon\(tm\) rx|quadro rtx|nvidia a\d{3,4}/i, cls: "discrete", tier: "ultra" },
  { re: /nvidia|geforce|quadro|tesla/i, cls: "discrete-older", tier: "high" },
  { re: /intel.*arc/i, cls: "intel-arc", tier: "high" },
  { re: /radeon|amd/i, cls: "amd-integrated", tier: "medium" },
  { re: /iris/i, cls: "intel-iris", tier: "high" },
  { re: /intel|mesa dri intel/i, cls: "intel-uhd", tier: "medium" },
  { re: /adreno[^\d]*(6[4-9]\d|[7-9]\d\d)/i, cls: "adreno-high", tier: "medium" },
  { re: /adreno/i, cls: "adreno-low", tier: "low" },
  { re: /immortalis|mali-g(7\d|[6-9][12]\d)\b/i, cls: "mali-high", tier: "medium" },
  { re: /mali/i, cls: "mali-low", tier: "low" },
  { re: /powervr|imagination|videocore|vivante/i, cls: "mobile-other", tier: "low" },
];

// Known driver bugs, matched on the renderer string the context reports (the way browsers keep
// their own GPU driver bug lists). Each entry names what it turns off and why.
//  - Apple GPUs behind ANGLE's Metal backend (Chrome, Edge, Safari on a Mac): with a
//    multisampled target the MAX-blended hologram surfaces vanish. Seen on real M1, M4 and M4
//    Pro Macs in Chrome (on the M4 Pro the whole hologram table went black); all three passed
//    the synthetic self-test and the real-frame check at MSAA, and all three render with MSAA
//    off. The tier is capped at medium too: ?msaa=0&quality=medium is the setup confirmed on
//    the M4 Pro (no flicker), so these GPUs get exactly that.
//  - Qualcomm Adreno (Android): the same symptom on an Adreno 825 in Edge for Android, again
//    passing both checks at MSAA 2 and rendering with ?msaa=0. Only MSAA goes; the tier stays.
const DRIVER_QUIRKS = [
  { re: /apple/i, noMsaa: true, maxTier: "medium", why: "known driver issue (Apple GPU): MSAA breaks the holograms; medium, no MSAA" },
  { re: /adreno/i, noMsaa: true, why: "known driver issue (Adreno): MSAA breaks the holograms" },
];
export function driverQuirks(renderer) { return DRIVER_QUIRKS.filter(q => q.re.test(renderer || "")); }

/** The OS hints: used only where no probe can tell (see the header). */
export function platformHints() {
  const ua = navigator.userAgent || "", plat = `${navigator.userAgentData?.platform || ""} ${navigator.platform || ""}`;
  const macLike = /mac/i.test(plat) || /Macintosh/.test(ua);
  // every browser on iPhone/iPad is WebKit; iPadOS reports itself as a Mac with touch
  const ios = /iPad|iPhone|iPod/.test(ua) || (macLike && navigator.maxTouchPoints > 1);
  const mobile = ios || navigator.userAgentData?.mobile === true || /Android|Mobile/.test(ua);
  return { ios, mac: macLike && !ios, mobile, touch: (navigator.maxTouchPoints || 0) > 0 };
}

/** What the context and the page report. Reads the renderer's own context (no second context). */
export function probeGpu(gl) {
  const p = {
    webgl2: false, renderer: "", vendor: "", maxSamples: 0, halfFloat: false, floatBuffer: false, floatLinear: false,
    parallelCompile: false, maxTexture: 0, maxFragUniforms: 0,
    dpr: window.devicePixelRatio || 1, memory: navigator.deviceMemory ?? null, cores: navigator.hardwareConcurrency ?? null,
  };
  try {
    p.webgl2 = typeof WebGL2RenderingContext !== "undefined" && gl instanceof WebGL2RenderingContext;
    const dbg = gl.getExtension("WEBGL_debug_renderer_info");
    p.renderer = String(dbg ? gl.getParameter(dbg.UNMASKED_RENDERER_WEBGL) : gl.getParameter(gl.RENDERER));
    p.vendor = String(dbg ? gl.getParameter(dbg.UNMASKED_VENDOR_WEBGL) : gl.getParameter(gl.VENDOR));
    p.maxSamples = p.webgl2 ? gl.getParameter(gl.MAX_SAMPLES) || 0 : 0;
    p.floatBuffer = !!gl.getExtension("EXT_color_buffer_float");
    // in WebGL2 either extension makes RGBA16F colour-renderable
    p.halfFloat = p.floatBuffer || !!gl.getExtension("EXT_color_buffer_half_float");
    p.floatLinear = !!gl.getExtension("OES_texture_float_linear");
    p.parallelCompile = !!gl.getExtension("KHR_parallel_shader_compile");
    p.maxTexture = gl.getParameter(gl.MAX_TEXTURE_SIZE) || 0;
    p.maxFragUniforms = gl.getParameter(gl.MAX_FRAGMENT_UNIFORM_VECTORS) || 0;
  } catch {}
  return p;
}

export function classifyGpu(renderer, hints) {
  const hit = GPU_TABLE.find(r => r.re.test(renderer));
  if (!hit) return { cls: "unknown", tier: hints.mobile ? "low" : "medium" };
  if (hit.cls === "apple-gpu" && hints.ios) return { cls: "apple-mobile", tier: "medium" };
  return { cls: hit.cls, tier: hit.tier };
}

const lower = (a, b) => (TIER_ORDER.indexOf(a) <= TIER_ORDER.indexOf(b) ? a : b);

/** The tier the device can afford, and why. forced (a tier name) wins over everything but the self-test. */
export function chooseTier(probe, hints, gpuClass, forced) {
  if (forced && TIERS[forced]) return { tier: forced, why: [`forced quality=${forced}`] };
  let tier = gpuClass.tier;
  const why = [`${gpuClass.cls} starts at ${tier}`];
  const cap = (t, reason) => { const n = lower(tier, t); if (n !== tier) { tier = n; why.push(`${reason} -> ${t}`); } };
  if (gpuClass.cls === "software") return { tier, why: ["software rasteriser: fixed reduced resolution"] };
  if (hints.mobile) cap("medium", "mobile");
  if (probe.memory != null && probe.memory <= 2) cap("low", `deviceMemory ${probe.memory} GB`);
  else if (probe.memory != null && probe.memory <= 4) cap("medium", `deviceMemory ${probe.memory} GB`);
  if (probe.cores != null && probe.cores <= 2) cap("low", `${probe.cores} cores`);
  else if (probe.cores != null && probe.cores <= 4) cap("medium", `${probe.cores} cores`);
  if (probe.maxTexture && probe.maxTexture < 4096) cap("low", `MAX_TEXTURE_SIZE ${probe.maxTexture}`);
  if (probe.maxFragUniforms && probe.maxFragUniforms < 256) cap("low", `MAX_FRAGMENT_UNIFORM_VECTORS ${probe.maxFragUniforms}`);
  return { tier, why };
}

// ---------------------------------------------------------------- self-test
// 32x8 target in four columns, cleared to black:
//   col 0: opaque quad only                  -> OPAQUE            (the control)
//   col 1: opaque, then hologram A (MAX)     -> max(OPAQUE, A)
//   col 2: hologram A over the clear         -> A                 (invisible holograms read black here)
//   col 3: holograms A then B (MAX)          -> max(A, B)         (additive would read A + B)
const OPAQUE = [0.1, 0.3, 0.5], HA = [0.5, 0.2, 0.1], HB = [0.2, 0.6, 0.3];
const vmax = (a, b) => a.map((v, i) => Math.max(v, b[i])), vadd = (a, b) => a.map((v, i) => v + b[i]);
const EXPECT = {
  max: [OPAQUE, vmax(OPAQUE, HA), HA, vmax(HA, HB)],
  additive: [OPAQUE, vadd(OPAQUE, HA), HA, vadd(HA, HB)],
};
const TOL = 0.06;
const QUAD_V = `uniform vec2 uX; void main(){ gl_Position = vec4(mix(uX.x, uX.y, position.x * 0.5 + 0.5), position.y, 0.0, 1.0); }`;
const COL_F = `uniform vec3 uC; void main(){ gl_FragColor = vec4(uC, 1.0); }`;
const COPY_V = `varying vec2 vUv; void main(){ vUv = position.xy * 0.5 + 0.5; gl_Position = vec4(position.xy, 0.0, 1.0); }`;
const COPY_F = `uniform sampler2D tSrc; varying vec2 vUv; void main(){ gl_FragColor = texture2D(tSrc, vUv); }`;

export function candidateName(c) { return `msaa${c.samples}/${c.type === THREE.HalfFloatType ? "half-float" : "8-bit"}/${c.blend}`; }

/** The fallback ladder, best first, within the MSAA cap and what the context supports. */
export function buildLadder(msaaCap, probe) {
  const HF = THREE.HalfFloatType, UB = THREE.UnsignedByteType, out = [];
  if (probe.halfFloat) for (const s of [4, 2]) if (s <= msaaCap) out.push({ samples: s, type: HF, blend: "max" });
  if (probe.halfFloat) out.push({ samples: 0, type: HF, blend: "max" });
  out.push({ samples: 0, type: UB, blend: "max" });
  if (probe.halfFloat) out.push({ samples: 0, type: HF, blend: "additive" });
  out.push({ samples: 0, type: UB, blend: "additive" });
  return out;
}

/** Draw each candidate for real and read it back; returns { chosen, steps, controlFailed }. */
export function runSelfTest(renderer, ladder) {
  const W = 32, H = 8;
  const gl = renderer.getContext();
  const prevRT = renderer.getRenderTarget(), prevCol = renderer.getClearColor(new THREE.Color()), prevA = renderer.getClearAlpha(), prevAuto = renderer.autoClear;
  const cam = new THREE.Camera(), quad = new THREE.PlaneGeometry(2, 2), mats = [], steps = [];
  const mk = (x0, x1, col, blend, order) => {
    const m = new THREE.ShaderMaterial({
      uniforms: { uX: { value: new THREE.Vector2(x0, x1) }, uC: { value: new THREE.Color(...col) } }, vertexShader: QUAD_V, fragmentShader: COL_F,
      ...(blend === "opaque" ? {} : blend === "max" ? { transparent: true, depthWrite: false, side: THREE.DoubleSide, ...MAXBLEND } : { transparent: true, depthWrite: false, side: THREE.DoubleSide, blending: THREE.AdditiveBlending }),
    });
    mats.push(m);
    const mesh = new THREE.Mesh(quad, m); mesh.frustumCulled = false; mesh.renderOrder = order; return mesh;
  };
  const scenes = {};
  for (const blend of ["max", "additive"]) {
    const s = new THREE.Scene();
    s.add(mk(-1, 0, OPAQUE, "opaque", 0), mk(-0.5, 1, HA, blend, 1), mk(0.5, 1, HB, blend, 2));
    scenes[blend] = s;
  }
  const copyMat = new THREE.ShaderMaterial({ uniforms: { tSrc: { value: null } }, vertexShader: COPY_V, fragmentShader: COPY_F, depthTest: false, depthWrite: false });
  mats.push(copyMat);
  const copyScene = new THREE.Scene(); const cm = new THREE.Mesh(quad, copyMat); cm.frustumCulled = false; copyScene.add(cm);
  const readRT = new THREE.WebGLRenderTarget(W, H, { type: THREE.UnsignedByteType, depthBuffer: false });
  const px = new Uint8Array(4);
  let chosen = null, controlOk = false;
  try {
    renderer.autoClear = false;
    renderer.setClearColor(0x000000, 1);
    for (const c of ladder) {
      const t0 = performance.now();
      const name = candidateName(c);
      const rt = new THREE.WebGLRenderTarget(W, H, { type: c.type, samples: c.samples });
      let pass = false, detail = "";
      try {
        renderer.setRenderTarget(rt);
        const status = gl.checkFramebufferStatus(gl.FRAMEBUFFER);
        if (status !== gl.FRAMEBUFFER_COMPLETE) detail = `framebuffer incomplete 0x${status.toString(16)}`;
        else {
          renderer.clear();
          renderer.render(scenes[c.blend], cam);            // ends with the MSAA resolve, like the composer
          copyMat.uniforms.tSrc.value = rt.texture;
          renderer.setRenderTarget(readRT); renderer.clear(); renderer.render(copyScene, cam);
          const want = EXPECT[c.blend], got = [];
          for (let col = 0; col < 4; col++) {
            renderer.readRenderTargetPixels(readRT, Math.floor((col + 0.5) * W / 4), H / 2, 1, 1, px);
            got.push([px[0] / 255, px[1] / 255, px[2] / 255]);
          }
          const ok = got.map((g, i) => g.every((v, k) => Math.abs(v - want[i][k]) <= TOL));
          const fmt = (v) => v.map(x => x.toFixed(2)).join(",");
          if (ok[0]) controlOk = true;
          pass = ok.every(Boolean);
          if (!ok[0]) detail = `control got ${fmt(got[0])} want ${fmt(want[0])}`;
          else if (!pass) { const i = ok.indexOf(false); detail = `${c.blend} col${i} got ${fmt(got[i])} want ${fmt(want[i])}`; }
        }
      } catch (e) { detail = `threw ${e?.message || e}`; }
      rt.dispose();
      steps.push({ name, pass, detail, ms: +(performance.now() - t0).toFixed(1) });
      if (pass) { chosen = c; break; }
    }
  } finally {
    renderer.setRenderTarget(prevRT); renderer.setClearColor(prevCol, prevA); renderer.autoClear = prevAuto;
    readRT.dispose(); quad.dispose(); for (const m of mats) m.dispose();
  }
  return { chosen, steps, controlFailed: !controlOk };
}

/**
 * The whole decision. opts: { forced: tier|null, msaa: number|null (?msaa=), selfTest: false to
 * take the ladder's first step untested (diagnostics only) }.
 */
export function buildProfile(renderer, hints, opts = {}) {
  const t0 = performance.now();
  const probe = probeGpu(renderer.getContext());
  const gpuClass = classifyGpu(probe.renderer, hints);
  const soft = gpuClass.cls === "software";
  let { tier, why } = chooseTier(probe, hints, gpuClass, opts.forced);
  const quirks = driverQuirks(probe.renderer);
  for (const q of quirks) if (q.maxTier && !opts.forced && !soft) { const t = lower(tier, q.maxTier); if (t !== tier) { tier = t; why.push(`${q.why} -> ${t}`); } }
  let base = TIERS[tier];
  // pixel ratio: the tier's cap. iOS: 1 at most, because WebKit loses the context under GPU
  // memory pressure and no probe can see that limit (the one OS hint kept, with the power
  // preference). Software rasterisers render at a fixed 0.6 so a frame stays near a second.
  let pixelRatio = soft ? 0.6 : Math.min(probe.dpr, base.prCap, hints.ios ? 1 : Infinity);
  let msaaCap = Math.min(base.msaa, probe.maxSamples);
  if (tier !== "ultra" && pixelRatio > 1.2) msaaCap = Math.min(msaaCap, 2);
  if (hints.ios && msaaCap > 0) { msaaCap = 0; why.push("iOS: no multisampled targets (memory)"); }
  if (soft) msaaCap = 0;
  // a GPU the real-frame check (world.js) once caught losing the holograms through MSAA: remembered
  // per renderer string, so later visits start on the route that worked
  for (const q of quirks) if (q.noMsaa && msaaCap > 0) { msaaCap = 0; if (!q.maxTier) why.push(q.why); }
  if (msaaCap > 0 && rememberedNoMsaa(probe.renderer)) { msaaCap = 0; why.push("real-frame check on an earlier visit: no MSAA"); }
  if (opts.msaa != null && Number.isFinite(opts.msaa)) { msaaCap = Math.min(Math.max(0, opts.msaa | 0), probe.maxSamples); why.push(`msaa=${msaaCap} forced`); }
  const ladder = buildLadder(msaaCap, probe);
  let test;
  if (opts.selfTest === false) test = { chosen: ladder[0], steps: [{ name: candidateName(ladder[0]), pass: true, detail: "untested (selftest=0)", ms: 0 }], controlFailed: false };
  else test = runSelfTest(renderer, ladder);
  let route = test.chosen;
  if (!route || test.controlFailed) {
    why.push(test.controlFailed ? "self-test control failed: minimal" : "no route passed: minimal");
    tier = opts.forced || "minimal"; base = TIERS[tier];
    pixelRatio = Math.min(pixelRatio, base.prCap);
    route = { samples: 0, type: THREE.UnsignedByteType, blend: "max" };
  } else {
    if (route.samples < ladder[0].samples) why.push(`msaa ${ladder[0].samples} failed the self-test`);
    if (route.type !== THREE.HalfFloatType && probe.halfFloat) why.push("half-float target failed the self-test");
    if (!probe.halfFloat) why.push("no float colour buffer: 8-bit target");
    if (route.blend === "additive") why.push("MAX blending failed: holograms blend additively");
  }
  // Without MSAA, hard hologram edges crawl from frame to frame, and the full bloom chain spreads
  // that into visible flicker (seen on an M4 Mac at ultra). A tier that wanted MSAA and lost it
  // renders the way the medium tier does there: pixel ratio 1 at most, the quarter-size bloom.
  let calm = null;
  if (route.samples === 0 && base.msaa > 0 && !soft) calm = noMsaaLook(base, pixelRatio);
  if (calm) { pixelRatio = calm.pixelRatio; why.push("no MSAA: pixel ratio 1 and half bloom (less edge flicker)"); }
  const settings = {
    ...base, ...(calm ? { bloom: calm.bloom } : {}), pixelRatio: +pixelRatio.toFixed(3), msaa: route.samples, target: route.type === THREE.HalfFloatType ? "half-float" : "8-bit",
    targetType: route.type, holoBlend: route.blend,
  };
  // software GL keeps the look the headless verifier was approved with (unless a tier was forced)
  if (soft && !opts.forced) Object.assign(settings, { bloom: "full", dust: 2600, ember: 700, shadow: false, lights: [2, 3, 4, 5, 10, 11], holoDetail: 1, low: false });
  delete settings.prCap;
  return { tier, forced: !!opts.forced, soft, gpuClass: gpuClass.cls, probe, hints, selfTest: test.steps, settings, why, ms: +(performance.now() - t0).toFixed(1) };
}

/** The one startup line. */
export function describeProfile(p, powerPreference) {
  const pr = p.probe, s = p.settings;
  return `[doom/gpu] renderer=${JSON.stringify(pr.renderer)} vendor=${JSON.stringify(pr.vendor)} class=${p.gpuClass} webgl2=${pr.webgl2 ? "yes" : "no"} ` +
    `maxSamples=${pr.maxSamples} halfFloat=${pr.halfFloat ? "yes" : "no"} floatLinear=${pr.floatLinear ? "yes" : "no"} parallelCompile=${pr.parallelCompile ? "yes" : "no"} ` +
    `maxTexture=${pr.maxTexture} maxFragmentUniformVectors=${pr.maxFragUniforms} dpr=${pr.dpr} memory=${pr.memory ?? "?"} cores=${pr.cores ?? "?"} ` +
    `hints=${["ios", "mac", "mobile", "touch"].filter(k => p.hints[k]).join("+") || "none"} power=${powerPreference} | ` +
    `selftest ${p.selfTest.map(t => `${t.name}=${t.pass ? "pass" : "fail"}${t.detail ? `(${t.detail})` : ""} ${t.ms}ms`).join(", ")} | ` +
    `tier=${p.tier}${p.forced ? " (forced)" : ""}${p.soft ? " soft" : ""} pixelRatio=${s.pixelRatio} msaa=${s.msaa} target=${s.target} holoBlend=${s.holoBlend} ` +
    `bloom=${s.bloom} haze=${s.haze} particles=${s.dust}/${s.ember} shadow=${s.shadow ? "on" : "off"} fakeLights=${s.lights.length + 5} | ` +
    `why: ${p.why.join("; ")} | ${p.ms}ms`;
}

// ---------------------------------------------------------------- real-frame check
// The self-test draws synthetic quads, and a GPU can pass it and still lose the real holograms
// (an M4 Mac in Chrome passed msaa4 and drew no village). So once the hall is compiled the
// world draws the REAL scene, with a real chapter built, through each route below, and compares
// how much emerald each one shows. greenOf: the mean green channel (0..1) of the frame drawn
// through { samples, type }, resolved and copied to 8 bits like the composer's output.
export function frameGreen(renderer, scene, camera, routes, size = 96) {
  const prevRT = renderer.getRenderTarget(), prevCol = renderer.getClearColor(new THREE.Color()), prevA = renderer.getClearAlpha();
  const quad = new THREE.PlaneGeometry(2, 2);
  const copyMat = new THREE.ShaderMaterial({ uniforms: { tSrc: { value: null } }, vertexShader: COPY_V, fragmentShader: COPY_F, depthTest: false, depthWrite: false });
  const copyScene = new THREE.Scene(); const cm = new THREE.Mesh(quad, copyMat); cm.frustumCulled = false; copyScene.add(cm);
  const cam = new THREE.Camera();
  const readRT = new THREE.WebGLRenderTarget(size, size, { type: THREE.UnsignedByteType, depthBuffer: false });
  const px = new Uint8Array(size * size * 4);
  const out = [];
  try {
    renderer.setClearColor(0x000000, 1);
    for (const r of routes) {
      const rt = new THREE.WebGLRenderTarget(size, size, { type: r.type, samples: r.samples });
      try {
        renderer.setRenderTarget(rt); renderer.clear(); renderer.render(scene, camera);
        copyMat.uniforms.tSrc.value = rt.texture;
        renderer.setRenderTarget(readRT); renderer.clear(); renderer.render(copyScene, cam);
        renderer.readRenderTargetPixels(readRT, 0, 0, size, size, px);
        let g = 0; for (let i = 1; i < px.length; i += 4) g += px[i];
        out.push(g / (255 * size * size));
      } catch { out.push(NaN); }
      rt.dispose();
    }
  } finally {
    renderer.setRenderTarget(prevRT); renderer.setClearColor(prevCol, prevA);
    readRT.dispose(); quad.dispose(); copyMat.dispose();
  }
  return out;
}

/** The calmer look a tier gets when it runs without MSAA (see buildProfile). */
export function noMsaaLook(base, pixelRatio) {
  return { pixelRatio: Math.min(pixelRatio, 1), bloom: base.bloom === "full" ? "half" : base.bloom };
}

const routeKey = (renderer) => `doom.noMsaa:${renderer}`;
export function rememberedNoMsaa(renderer) { try { return localStorage.getItem(routeKey(renderer)) === "1"; } catch { return false; } }
export function rememberNoMsaa(renderer) { try { localStorage.setItem(routeKey(renderer), "1"); } catch {} }
