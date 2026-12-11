// The trial: a forged arcane gauge (concentric iron rings engraved with emerald runes, a draining
// countdown ring) and the Doombot, a king-engineer's war machine, on a track of three forged plates.
import { gsap } from "gsap";
import * as THREE from "three";
import { mergeGeometries } from "three/addons/utils/BufferGeometryUtils.js";
import { EMERALD, GOLD, bindVisibility, setOwn } from "./holo.js";

// the light profile (fewer sparks and fragments): from the device profile at createTrial, and
// from world.setLow at runtime
let LOW = false;
const TAU = Math.PI * 2;
const V3 = (x, y, z) => new THREE.Vector3(x, y, z);
const clamp = (v, a, b) => Math.max(a, Math.min(b, v));
const smooth = (f) => f * f * (3 - 2 * f);
const hash = (n) => { const s = Math.sin(n * 127.1) * 43758.5453; return s - Math.floor(s); };
const now = () => performance.now() / 1000;
const HOT_WHITE = new THREE.Color(1.0, 0.74, 0.42);
const HOT_RED = new THREE.Color(1.0, 0.13, 0.04);
const WARN = new THREE.Color(1.0, 0.035, 0.02);   // deeper than RED so tone mapping keeps it red, not orange

// ------------------------------------------------------------------ gauge shading
// Iron rings (MeshStandardMaterial) with procedural engraving injected as emissive light:
// rune glyphs per cell, tick marks, edge grooves, a core sigil, plus cracks and heat for the break.
const GAUGE_VH = `attribute vec2 aPlane;\nvarying vec2 vPlane;\nvarying float vFront;\n`;
const GAUGE_FH = `
uniform float uKind, uR0, uR1, uCells, uSeed, uHeat, uCrack, uGlow, uFlash;
uniform vec3 uCol, uHot, uRim;
varying vec2 vPlane; varying float vFront;
float gh(float n){ return fract(sin(n * 127.1) * 43758.5453); }
float gseg(vec2 p, vec2 a, vec2 b){ vec2 pa = p - a, ba = b - a; float h = clamp(dot(pa, ba) / dot(ba, ba), 0.0, 1.0); return length(pa - ba * h); }
float gnoise(vec2 p){ vec2 i = floor(p), f = fract(p); f = f * f * (3.0 - 2.0 * f); float n = dot(i, vec2(1.0, 57.0));
  return mix(mix(gh(n), gh(n + 1.0), f.x), mix(gh(n + 57.0), gh(n + 58.0), f.x), f.y); }
float runeD(vec2 q, float id){
  float h1 = gh(id * 3.7 + uSeed), h2 = gh(id * 9.1 + uSeed * 1.3), h3 = gh(id * 5.3 + uSeed * 2.1), h4 = gh(id * 1.9 + uSeed * 0.7);
  float d = gseg(q, vec2(0.5, 0.2), vec2(0.5, 0.8));
  d = min(d, gseg(q, vec2(0.5, 0.58), h1 > 0.5 ? vec2(0.22, 0.8) : vec2(0.78, 0.8)));
  if (h2 > 0.3) d = min(d, gseg(q, vec2(0.5, 0.42), h2 > 0.65 ? vec2(0.78, 0.2) : vec2(0.22, 0.2)));
  if (h3 > 0.62) d = min(d, gseg(q, vec2(0.28, 0.5), vec2(0.72, 0.5)));
  else if (h3 > 0.3) d = min(d, abs(length(q - vec2(0.5, 0.5)) - 0.13));
  if (h4 > 0.55) d = min(d, gseg(q, vec2(0.5, 0.8), vec2(h1 > 0.5 ? 0.76 : 0.24, 0.64)));
  return d;
}
vec3 gaugeGlow(vec3 n, vec3 vv){
  float rad = length(vPlane);
  float ang = atan(vPlane.y, vPlane.x) / 6.28318 + 0.5;
  float bandH = max(uR1 - uR0, 0.05);
  float v = (rad - uR0) / bandH;
  float dW = 1.0;   // distance to an engraved line, world units
  if (uKind < 0.5) {            // bezel: graduated ticks
    float cu = ang * 72.0; float k = floor(cu);
    float x = abs(fract(cu) - 0.5) * 6.28318 * rad / 72.0;
    float y0 = mod(k, 6.0) < 0.5 ? 0.2 : 0.48;
    float yy = v < y0 ? (y0 - v) * bandH : (v > 0.8 ? (v - 0.8) * bandH : 0.0);
    dW = length(vec2(x, yy));
    dW = min(dW, abs(v - 0.9) * bandH);
  } else if (uKind < 1.5) {     // rune ring
    float cu = ang * uCells; float id = floor(cu);
    float qx = (fract(cu) - 0.5) * (6.28318 * rad / uCells) / bandH + 0.5;
    dW = runeD(vec2(qx, v), id) * bandH;
    dW = min(dW, min(abs(v - 0.06), abs(v - 0.94)) * bandH);
  } else {                      // core sigil: a crowned blade
    vec2 p = vPlane / uR1;
    float d = gseg(p, vec2(0.0, -0.62), vec2(0.0, 0.36));
    d = min(d, gseg(p, vec2(-0.24, -0.22), vec2(0.24, -0.22)));
    d = min(d, gseg(p, vec2(-0.36, 0.14), vec2(-0.2, 0.5)));
    d = min(d, gseg(p, vec2(-0.2, 0.5), vec2(0.0, 0.3)));
    d = min(d, gseg(p, vec2(0.0, 0.3), vec2(0.2, 0.5)));
    d = min(d, gseg(p, vec2(0.2, 0.5), vec2(0.36, 0.14)));
    d = min(d, abs(length(p) - 0.82));
    dW = d * uR1;
  }
  float w = 0.017 * (1.0 + uCrack * 1.1);
  float line = smoothstep(w, w * 0.35, dW);
  float halo = exp(-dW * 70.0) * 0.45;
  // cracks: noise isolines that open up as uCrack rises, hugging the engraving
  vec2 P = vPlane * 4.5 + uSeed;
  float nn = gnoise(P) * 0.65 + gnoise(P * 2.7) * 0.35;
  float reveal = step(gnoise(vPlane * 2.1 + 7.0 + uSeed), uCrack * 1.15);
  float cr = smoothstep(0.03, 0.0, abs(nn - 0.5)) * reveal * uCrack;
  float fr = step(0.5, vFront);
  vec3 col = mix(uCol, mix(vec3(1.0, 0.2, 0.05), uHot, 0.5), clamp(uHeat * 1.6, 0.0, 1.0));
  vec3 e = col * (line * (0.7 + uFlash * 2.6) + halo * (0.12 + uFlash * 0.5)) * uGlow * fr;
  e += uHot * cr * 3.2 * fr + vec3(0.9, 0.09, 0.02) * uHeat * (0.07 + halo * 0.5);
  e += uRim * pow(1.0 - clamp(dot(n, normalize(vv)), 0.0, 1.0), 3.0);
  return e;
}
`;

const PLANE_V = `varying vec2 vUv; void main(){ vUv = uv; gl_Position = projectionMatrix * modelViewMatrix * vec4(position, 1.0); }`;
// countdown ring: 60 cells that drain anticlockwise toward the top; bright head; second ticks outside
const RING_F = `
uniform float uProg, uA, uPulse, uTicks; uniform vec3 uCol;
varying vec2 vUv;
void main(){
  vec2 p = (vUv - 0.5) * 3.9;
  float r = length(p);
  float ang = fract(atan(p.x, p.y) / 6.28318 + 1.0);
  float band = smoothstep(1.555, 1.57, r) * smoothstep(1.67, 1.655, r);
  float cf = fract(ang * 60.0);
  float cell = smoothstep(0.0, 0.1, cf) * smoothstep(1.0, 0.9, cf);
  float on = step(ang, uProg);
  float head = exp(-abs(ang - uProg) * 140.0) * band * step(0.001, uProg);
  float hair = smoothstep(0.007, 0.0, abs(r - 1.515)) * 0.3;
  float tf = fract(ang * uTicks);
  float tick = smoothstep(1.71, 1.715, r) * smoothstep(1.79, 1.785, r) * step(0.82, tf) * step(tf, 0.97);
  float a = band * cell * (on * (0.95 + uPulse * 0.8) + 0.07) + hair + tick * (0.25 + on * 0.0) + head * 2.2;
  gl_FragColor = vec4(uCol * (0.85 + head * 2.5 + uPulse * on * band), clamp(a, 0.0, 1.0) * uA);
}`;
const GLOW_F = `uniform vec3 uCol; uniform float uA; varying vec2 vUv;
void main(){ float r = length(vUv - 0.5) * 2.0; float a = smoothstep(1.0, 0.2, r) * 0.05 + smoothstep(0.9, 0.78, r) * smoothstep(0.66, 0.78, r) * 0.04; gl_FragColor = vec4(uCol, a * uA); }`;
const PT_V = `attribute float aLife; attribute float aSize; uniform float uPR; varying float vLife;
void main(){ vLife = aLife; vec4 mv = modelViewMatrix * vec4(position, 1.0); gl_Position = projectionMatrix * mv;
  gl_PointSize = aLife > 0.0 ? aSize * uPR * 300.0 / max(0.5, -mv.z) : 0.0; }`;
const SPARK_F = `uniform vec3 uA, uB; varying float vLife;
void main(){ float d = length(gl_PointCoord - 0.5); float a = smoothstep(0.5, 0.0, d); a *= a; if (vLife <= 0.0) discard;
  gl_FragColor = vec4(mix(uB, uA, vLife * vLife) * 2.6, a * min(1.0, vLife * 2.5)); }`;
const DUST_F = `uniform vec3 uCol; varying float vLife;
void main(){ float d = length(gl_PointCoord - 0.5); float a = smoothstep(0.5, 0.08, d); if (vLife <= 0.0) discard;
  float fade = smoothstep(0.0, 0.35, vLife) * smoothstep(1.0, 0.9, vLife); gl_FragColor = vec4(uCol, a * fade * 0.42); }`;
const SHADOW_F = `varying vec2 vUv; uniform float uA; void main(){ float r = length(vUv - 0.5) * 2.0; gl_FragColor = vec4(0.0, 0.0, 0.0, smoothstep(1.0, 0.15, r) * 0.7 * uA); }`;

// ------------------------------------------------------------------ geometry helpers
const bb = (w, h, d, b = 0.03) => {
  b = Math.min(b, w / 3, h / 3, d / 3);
  const sh = new THREE.Shape(); const x = w / 2 - b, y = h / 2 - b;
  sh.moveTo(-x, -y); sh.lineTo(x, -y); sh.lineTo(x, y); sh.lineTo(-x, y); sh.closePath();
  const g = new THREE.ExtrudeGeometry(sh, { depth: Math.max(0.001, d - 2 * b), bevelEnabled: true, bevelThickness: b, bevelSize: b, bevelSegments: 1 });
  g.translate(0, 0, -(d - 2 * b) / 2); return g;
};
const poly = (pts, d, b = 0.02) => {
  const sh = new THREE.Shape(); pts.forEach(([x, y], i) => (i ? sh.lineTo(x, y) : sh.moveTo(x, y))); sh.closePath();
  const g = new THREE.ExtrudeGeometry(sh, { depth: Math.max(0.001, d - 2 * b), bevelEnabled: b > 0, bevelThickness: b, bevelSize: b, bevelSegments: 1 });
  g.translate(0, 0, -(d - 2 * b) / 2); return g;
};
const mirror = (pts) => pts.map(([x, y]) => [-x, y]).reverse();
const prism = (rt, rb, h, n = 6) => new THREE.CylinderGeometry(rt, rb, h, n);
const ball = (r) => new THREE.IcosahedronGeometry(r, 1);
// a thick curved plate: an annular arc in the XY plane, extruded along Z
const shell = (r, t, a0, a1, depth, b = 0.012) => {
  const sh = new THREE.Shape(); const n = Math.max(4, Math.ceil(Math.abs(a1 - a0) / 0.18));
  for (let k = 0; k <= n; k++) { const a = a0 + (a1 - a0) * k / n; const p = [Math.cos(a) * (r + t), Math.sin(a) * (r + t)]; k ? sh.lineTo(...p) : sh.moveTo(...p); }
  for (let k = n; k >= 0; k--) { const a = a0 + (a1 - a0) * k / n; sh.lineTo(Math.cos(a) * r, Math.sin(a) * r); }
  sh.closePath();
  const g = new THREE.ExtrudeGeometry(sh, { depth: depth - 2 * b, bevelEnabled: true, bevelThickness: b, bevelSize: b, bevelSegments: 1 });
  g.translate(0, 0, -(depth - 2 * b) / 2); return g;
};
// rigid skinning: the many small parts hung on many moving Object3Ds (limbs, plates) are drawn as
// ONE SkinnedMesh per material; every limb / plate stays its own animated object (a bone).
function makeSkin() {
  const items = [];
  const m4 = new THREE.Matrix4(), q = new THREE.Quaternion(), e = new THREE.Euler(), s = V3(1, 1, 1), p = V3(0, 0, 0);
  const clean = (geo) => {
    const g = geo.index ? geo.toNonIndexed() : geo.clone();
    for (const k of Object.keys(g.attributes)) if (!["position", "normal", "uv"].includes(k)) g.deleteAttribute(k);
    if (!g.getAttribute("uv")) g.setAttribute("uv", new THREE.BufferAttribute(new Float32Array(g.getAttribute("position").count * 2), 2));
    g.clearGroups(); return g;
  };
  const skin = {
    kit() {
      const list = [];
      const k = {
        add(geo, mat, pos = [0, 0, 0], rot = [0, 0, 0], scl = [1, 1, 1]) {
          const g = clean(geo); g.applyMatrix4(m4.compose(p.set(...pos), q.setFromEuler(e.set(...rot)), s.set(...scl)));
          list.push({ g, mat }); return k;
        },
        build(bone) { for (const it of list) items.push({ ...it, bone }); list.length = 0; return bone; },
      };
      return k;
    },
    // a geometry already placed in the bone's frame (its own transform given by `local`)
    put(geo, mat, bone, local = null) { const g = clean(geo); if (local) { local.updateMatrix(); g.applyMatrix4(local.matrix); } items.push({ g, mat, bone }); },
    // bake everything into `owner` space; bones = explicit order (index = skinIndex) or first use
    finish(owner, bones = null) {
      owner.updateMatrixWorld(true);
      bones = bones || [...new Set(items.map(i => i.bone))];
      const inv = new THREE.Matrix4().copy(owner.matrixWorld).invert(), M = new THREE.Matrix4();
      const byMat = new Map();
      for (const it of items) {
        const bi = bones.indexOf(it.bone); if (bi < 0) throw new Error("trial: unknown bone");
        it.g.applyMatrix4(M.multiplyMatrices(inv, it.bone.matrixWorld));
        const n = it.g.getAttribute("position").count, si = new Uint16Array(n * 4), sw = new Float32Array(n * 4);
        for (let i = 0; i < n; i++) { si[i * 4] = bi; sw[i * 4] = 1; }
        it.g.setAttribute("skinIndex", new THREE.Uint16BufferAttribute(si, 4)); it.g.setAttribute("skinWeight", new THREE.BufferAttribute(sw, 4));
        if (!byMat.has(it.mat)) byMat.set(it.mat, []);
        byMat.get(it.mat).push(it.g);
      }
      const skeleton = new THREE.Skeleton(bones);
      const meshes = new Map();
      for (const [mat, gs] of byMat) {
        const geo = mergeGeometries(gs, false); if (!geo) throw new Error("trial: merge failed");
        const mesh = new THREE.SkinnedMesh(geo, mat); mesh.frustumCulled = false;
        owner.add(mesh); mesh.updateMatrixWorld(true); mesh.bind(skeleton, mesh.matrixWorld);
        meshes.set(mat, mesh);
      }
      items.length = 0;
      return { skeleton, meshes, bones };
    },
  };
  return skin;
}

// The trial's three red point lights (plate glow, the Doombot's front glow and its back light)
// are evaluated only inside the trial's own materials (same physical shading, no scene-wide
// light cost), and as an additive light pool on the hall floor around the track.
const VL_N = 3;
const VL_DECL = `uniform vec3 uVLP[${VL_N}]; uniform vec3 uVLC[${VL_N}]; uniform float uVLD[${VL_N}];\n`;
const VL_CODE = `
#if defined( RE_Direct )
  for (int vi = 0; vi < ${VL_N}; vi++) {
    vec3 lv = uVLP[vi] - geometryPosition; float ld = length(lv);
    IncidentLight vl; vl.direction = lv / max(ld, 1e-4); vl.color = uVLC[vi] * getDistanceAttenuation(ld, uVLD[vi], 2.0); vl.visible = true;
    RE_Direct(vl, geometryPosition, geometryNormal, geometryViewDir, geometryClearcoatNormal, material, reflectedLight);
  }
#endif`;
const POOL_V = `varying vec3 vW;
#include <fog_pars_vertex>
void main(){ vec4 w = modelMatrix * vec4(position, 1.0); vW = w.xyz; vec4 mvPosition = viewMatrix * w; gl_Position = projectionMatrix * mvPosition;
#include <fog_vertex>
}`;
const POOL_F = `uniform vec3 uLW[${VL_N}]; uniform vec3 uLC[${VL_N}]; uniform float uLD[${VL_N}]; uniform float uK;
varying vec3 vW;
#include <common>
#include <fog_pars_fragment>
void main(){
  vec3 c = vec3(0.0);
  for (int i = 0; i < ${VL_N}; i++) {
    vec3 lv = uLW[i] - vW; float d = length(lv);
    float att = (1.0 / max(d * d, 0.01)) * pow2(saturate(1.0 - pow4(d / uLD[i])));
    c += uLC[i] * att * saturate(lv.y / max(d, 1e-4));
  }
  gl_FragColor = vec4(c * uK, 1.0);
#include <fog_fragment>
}`;
// the plate flares (were six sprites): camera-facing quads in one draw; per-plate rise and glow
// index 4 = the soft red glow the Doombot's back light threw on the hall behind it
const FLARE_V = `uniform float uPY[5]; uniform float uOp[5]; uniform vec3 uGlowP;
attribute vec3 aCenter; attribute vec2 aCorner; attribute float aPl;
varying vec2 vUv; varying float vOp; varying float vG;
#include <fog_pars_vertex>
void main(){ int i = int(aPl + 0.5); vOp = uOp[i]; vUv = aCorner + 0.5; vG = step(3.5, aPl);
  vec3 c = vG > 0.5 ? uGlowP : aCenter + vec3(0.0, uPY[i], 0.0);
  vec4 mvPosition = modelViewMatrix * vec4(c, 1.0);
  mvPosition.xy += aCorner * (vG > 0.5 ? 2.6 : 0.9);
  gl_Position = projectionMatrix * mvPosition;
#include <fog_vertex>
}`;
const FLARE_F = `uniform vec3 uCol; varying vec2 vUv; varying float vOp; varying float vG;
#include <fog_pars_fragment>
void main(){ float r = length(vUv - 0.5) * 2.0;
  float a = r < 0.2 ? mix(1.0, 0.5, r / 0.2) : mix(0.5, 0.0, clamp((r - 0.2) / 0.8, 0.0, 1.0));
  if (vG > 0.5) { float q = clamp(1.0 - r, 0.0, 1.0); a = q * q * q; }
  gl_FragColor = vec4(uCol, a * vOp);
#include <fog_fragment>
}`;

export function createTrial(scene, root, ironMat, pr, { low = false } = {}) {
  LOW = !!low;
  const ptsPR = { value: pr };
  const rimMats = [];
  // virtual lights: view-space positions, colour x intensity, cut-off distances (decay 2)
  const VL = { uVLP: { value: [V3(0, 0, 0), V3(0, 0, 0), V3(0, 0, 0)] }, uVLC: { value: [new THREE.Color(0, 0, 0), new THREE.Color(0, 0, 0), new THREE.Color(0, 0, 0)] }, uVLD: { value: [6.5, 6, 6] } };
  const vlWorld = [V3(0, 0, 0), V3(0, 0, 0), V3(0, 0, 0)];
  const lit = (m, key, o = {}) => {
    m.onBeforeCompile = (sh) => {
      Object.assign(sh.uniforms, VL);
      if (o.rim) sh.uniforms.uRim = o.rim;
      if (o.lit) { sh.uniforms.uLit = o.lit; sh.vertexShader = "uniform float uLit[5];\nvarying float vLit;\n" + sh.vertexShader.replace("#include <skinning_vertex>", "#include <skinning_vertex>\n vLit = uLit[int(skinIndex.x + 0.5)];"); }
      let f = sh.fragmentShader.replace("#include <lights_fragment_begin>", "#include <lights_fragment_begin>\n" + VL_CODE);
      if (o.rim) f = f.replace("#include <emissivemap_fragment>", "#include <emissivemap_fragment>\n totalEmissiveRadiance += uRim * pow(1.0 - clamp(dot(normal, normalize(vViewPosition)), 0.0, 1.0), 3.0);");
      if (o.lit) f = f.replace("#include <emissivemap_fragment>", "#include <emissivemap_fragment>\n totalEmissiveRadiance *= vLit;");
      sh.fragmentShader = (o.rim ? "uniform vec3 uRim;\n" : "") + (o.lit ? "varying float vLit;\n" : "") + VL_DECL + f;
    };
    m.customProgramCacheKey = () => key;
    if (o.rim) rimMats.push(m);
    return m;
  };
  const withRim = (m, rim, key) => lit(m, key + "-vl", { rim });

  // ================================================================== the gauge
  const rune = new THREE.Group();
  const RUNE_Y = 3.45;
  const RUNE_X = -0.3, RUNE_S = 0.84;
  rune.position.set(RUNE_X, RUNE_Y, -6); rune.scale.setScalar(RUNE_S);
  rune.visible = false; rune.userData.perf = "trial-gauge";
  scene.add(rune);
  const gauge = new THREE.Group(); rune.add(gauge);
  const GU = { uHeat: { value: 0 }, uCrack: { value: 0 }, uHot: { value: HOT_WHITE.clone() }, uRim: { value: new THREE.Color(0.1, 0.16, 0.2) } };
  const SPECS = [
    { kind: 0, r0: 1.26, r1: 1.44, segs: 6, depth: 0.2, z: 0.0, cells: 1, seed: 1.3, teeth: 48, spin: 0.035, iron: 0x2c3236 },
    { kind: 1, r0: 0.96, r1: 1.2, segs: 5, depth: 0.15, z: 0.05, cells: 14, seed: 7.1, spin: 0, iron: 0x22272b },
    { kind: 1, r0: 0.62, r1: 0.9, segs: 4, depth: 0.15, z: 0.1, cells: 9, seed: 13.7, spin: -0.15, iron: 0x2a3034 },
    { kind: 2, r0: 0.0, r1: 0.55, segs: 3, depth: 0.24, z: 0.15, cells: 1, seed: 21.3, spin: 0, iron: 0x30363a },
  ];
  const gaugeMat = (spec) => {
    const u = { uKind: { value: spec.kind }, uR0: { value: spec.r0 }, uR1: { value: spec.r1 }, uCells: { value: spec.cells }, uSeed: { value: spec.seed },
      uGlow: { value: 1 }, uFlash: { value: 0 }, uCol: { value: EMERALD.clone() }, ...GU };
    const m = new THREE.MeshStandardMaterial({ color: spec.iron, metalness: 0.84, roughness: 0.34, transparent: true });
    m.onBeforeCompile = (sh) => {
      Object.assign(sh.uniforms, u);
      sh.vertexShader = GAUGE_VH + sh.vertexShader.replace("#include <begin_vertex>", "#include <begin_vertex>\n vPlane = aPlane; vFront = objectNormal.z;");
      sh.fragmentShader = GAUGE_FH + sh.fragmentShader.replace("#include <emissivemap_fragment>", "#include <emissivemap_fragment>\n totalEmissiveRadiance += gaugeGlow(normal, vViewPosition);");
    };
    m.customProgramCacheKey = () => "trial-gauge";
    if (ironMat.envMap) m.envMap = ironMat.envMap;
    m.userData.u = u;
    return m;
  };
  const polar = (a, r) => [Math.cos(a) * r, Math.sin(a) * r];
  function segGeo(spec, a0, a1) {
    const pts = [];
    if (spec.teeth) {
      const half = TAU / spec.teeth / 2;
      const marks = [a0]; for (let k = Math.floor(a0 / half) + 1; k * half < a1; k++) marks.push(k * half); marks.push(a1);
      for (let i = 0; i < marks.length - 1; i++) {
        const up = Math.floor((marks[i] + marks[i + 1]) / 2 / half) % 2 === 0;
        const r = up ? spec.r1 + 0.045 : spec.r1;
        pts.push(polar(marks[i], r), polar(marks[i + 1], r));
      }
    } else {
      const n = Math.max(3, Math.ceil((a1 - a0) / 0.07));
      for (let k = 0; k <= n; k++) pts.push(polar(a0 + (a1 - a0) * k / n, spec.r1));
    }
    if (spec.r0 > 0) { const n = Math.max(3, Math.ceil((a1 - a0) / 0.07)); for (let k = n; k >= 0; k--) pts.push(polar(a0 + (a1 - a0) * k / n, spec.r0)); }
    else pts.push([0, 0]);
    const sh = new THREE.Shape(); sh.moveTo(...pts[0]); for (let i = 1; i < pts.length; i++) sh.lineTo(...pts[i]); sh.closePath();
    const g = new THREE.ExtrudeGeometry(sh, { depth: spec.depth, bevelEnabled: true, bevelThickness: 0.022, bevelSize: 0.016, bevelSegments: 1 });
    g.translate(0, 0, -spec.depth / 2);
    const p = g.getAttribute("position"); const plane = new Float32Array(p.count * 2);
    for (let i = 0; i < p.count; i++) { plane[i * 2] = p.getX(i); plane[i * 2 + 1] = p.getY(i); }
    g.setAttribute("aPlane", new THREE.BufferAttribute(plane, 2));
    const am = (a0 + a1) / 2, rm = spec.r0 > 0 ? (spec.r0 + spec.r1) / 2 : spec.r1 * 0.42;
    const c = V3(Math.cos(am) * rm, Math.sin(am) * rm, 0);
    g.translate(-c.x, -c.y, 0);
    return { g, c };
  }
  const pieces = [];
  const rings = SPECS.map((spec, ri) => {
    const grp = new THREE.Group(); grp.position.z = spec.z; gauge.add(grp);
    const mat = gaugeMat(spec);
    const gap = spec.r0 > 0 ? 0.03 / ((spec.r0 + spec.r1) / 2) : 0.05;
    const off = 0.4 + ri * 0.61;
    // intact: the ring's segments merged into one mesh; the separate fragments only show to break
    const segGs = [];
    for (let i = 0; i < spec.segs; i++) {
      const a0 = off + (i / spec.segs) * TAU + gap / 2, a1 = off + ((i + 1) / spec.segs) * TAU - gap / 2;
      const { g, c } = segGeo(spec, a0, a1);
      const mesh = new THREE.Mesh(g, mat); mesh.position.copy(c); mesh.visible = false; mesh.userData.selfVis = true; grp.add(mesh);
      segGs.push(g.clone().translate(c.x, c.y, c.z));
      pieces.push({ mesh, grp, home: c, vel: V3(0, 0, 0), spin: V3(0, 0, 0), live: false, hit: 0, heavy: ri === 0 ? 0.8 : 1 });
    }
    const intact = new THREE.Mesh(mergeGeometries(segGs, false), mat); grp.add(intact);
    return { grp, spec, mat, intact, u: mat.userData.u, rot: 0, tick: 0, as: { v: 1 } };
  });
  // backing glow and the countdown ring
  const glowU = { uCol: { value: EMERALD.clone() }, uA: { value: 0 } };
  const glow = new THREE.Mesh(new THREE.PlaneGeometry(4.6, 4.6), new THREE.ShaderMaterial({ uniforms: glowU, vertexShader: PLANE_V, fragmentShader: GLOW_F, transparent: true, depthWrite: false, blending: THREE.AdditiveBlending }));
  glow.position.z = -0.3; rune.add(glow);
  const ringU = { uProg: { value: 1 }, uA: { value: 0 }, uPulse: { value: 0 }, uTicks: { value: 15 }, uCol: { value: EMERALD.clone().multiplyScalar(1.5) } };
  const ring = new THREE.Mesh(new THREE.PlaneGeometry(3.9, 3.9), new THREE.ShaderMaterial({ uniforms: ringU, vertexShader: PLANE_V, fragmentShader: RING_F, transparent: true, depthWrite: false, blending: THREE.AdditiveBlending, side: THREE.DoubleSide }));
  ring.position.z = 0.02; rune.add(ring);

  // ================================================================== particles (world space)
  function makePool(n, frag, blending, uniforms) {
    const geo = new THREE.BufferGeometry();
    const pos = new Float32Array(n * 3), life = new Float32Array(n), size = new Float32Array(n);
    const aPos = new THREE.BufferAttribute(pos, 3).setUsage(THREE.DynamicDrawUsage);
    const aLife = new THREE.BufferAttribute(life, 1).setUsage(THREE.DynamicDrawUsage);
    const aSize = new THREE.BufferAttribute(size, 1).setUsage(THREE.DynamicDrawUsage);
    geo.setAttribute("position", aPos); geo.setAttribute("aLife", aLife); geo.setAttribute("aSize", aSize);
    const pts = new THREE.Points(geo, new THREE.ShaderMaterial({ uniforms: { uPR: ptsPR, ...uniforms }, vertexShader: PT_V, fragmentShader: frag, transparent: true, depthWrite: false, blending }));
    pts.frustumCulled = false; pts.visible = false; pts.userData.perf = "trial-fx"; scene.add(pts);
    const vel = new Float32Array(n * 3), age = new Float32Array(n), max = new Float32Array(n), s0 = new Float32Array(n), grow = new Float32Array(n);
    let head = 0;
    return {
      pts,
      spawn(x, y, z, vx, vy, vz, lifeS, sz, gr = 0) {
        const i = head; head = (head + 1) % n;
        pos[i * 3] = x; pos[i * 3 + 1] = y; pos[i * 3 + 2] = z; vel[i * 3] = vx; vel[i * 3 + 1] = vy; vel[i * 3 + 2] = vz;
        age[i] = 0; max[i] = lifeS; s0[i] = sz; grow[i] = gr; life[i] = 1; size[i] = sz; pts.visible = true;
      },
      update(dt, g, drag, floorY) {
        if (!pts.visible) return;
        let any = false; const dk = Math.exp(-drag * dt);
        for (let i = 0; i < n; i++) {
          if (life[i] <= 0) continue;
          age[i] += dt; const k = 1 - age[i] / max[i];
          if (k <= 0) { life[i] = 0; size[i] = 0; continue; }
          any = true; life[i] = k;
          vel[i * 3] *= dk; vel[i * 3 + 2] *= dk; vel[i * 3 + 1] = vel[i * 3 + 1] * dk - g * dt;
          pos[i * 3] += vel[i * 3] * dt; pos[i * 3 + 1] += vel[i * 3 + 1] * dt; pos[i * 3 + 2] += vel[i * 3 + 2] * dt;
          if (pos[i * 3 + 1] < floorY) { pos[i * 3 + 1] = floorY; vel[i * 3 + 1] *= -0.3; vel[i * 3] *= 0.6; vel[i * 3 + 2] *= 0.6; }
          size[i] = s0[i] * (1 + grow[i] * (1 - k));
        }
        aPos.needsUpdate = aLife.needsUpdate = aSize.needsUpdate = true;
        pts.visible = any;
      },
      clear() { life.fill(0); size.fill(0); aLife.needsUpdate = aSize.needsUpdate = true; pts.visible = false; },
    };
  }
  const sparks = makePool(LOW ? 60 : 160, SPARK_F, THREE.AdditiveBlending, { uA: { value: new THREE.Color(1.0, 0.85, 0.55) }, uB: { value: new THREE.Color(1.0, 0.12, 0.03) } });
  const dust = makePool(LOW ? 40 : 120, DUST_F, THREE.NormalBlending, { uCol: { value: new THREE.Color(0.36, 0.33, 0.34) } });

  // ================================================================== the track
  const track = new THREE.Group(); track.userData.perf = "trial-track";
  scene.add(track);
  track.visible = false;
  // step 0 is the Doombot's station; steps 1..3 are the forged plates leading toward the viewer
  const STEPS = [V3(8.7, 0, -16.6), V3(8.45, 0, -13.9), V3(8.2, 0, -11.2), V3(7.95, 0, -8.5)];
  const TOPY = 0.15;
  const dirT = STEPS[3].clone().sub(STEPS[0]).normalize();
  const trackYaw = Math.atan2(dirT.x, dirT.z);
  const darkIron = withRim(new THREE.MeshStandardMaterial({ color: 0x1b1f22, metalness: 0.85, roughness: 0.5 }), { value: new THREE.Color(0.05, 0.06, 0.08) }, "trial-rim");
  // the plates' own copy of the hall iron, so the virtual red lights reach it too
  const plateIron = lit(ironMat.clone(), "trial-iron-vl");
  // one red inlay material for every plate and the rails: per-plate glow from uLit[bone]
  const litU = { value: [0.1, 0.1, 0.1, 0.1, 0.35] };
  const plateRed = lit(new THREE.MeshStandardMaterial({ color: 0x0c0303, emissive: new THREE.Color(1, 0.08, 0.03), emissiveIntensity: 1, roughness: 0.5 }), "trial-red-vl", { lit: litU });
  const redProxy = (i) => ({ get emissiveIntensity() { return litU.value[i]; }, set emissiveIntensity(v) { litU.value[i] = v; } });
  const plates = [];
  const plateSkin = makeSkin();
  const flareGeo = { c: [], k: [], pl: [] };
  STEPS.forEach((p, i) => {
    const g = new THREE.Group(); g.position.copy(p); g.rotation.y = trackYaw; track.add(g);
    const red = plateRed;
    const flares = [];
    const k = plateSkin.kit();
    if (i === 0) {
      // the station: an octagonal iron plinth with a dim red ring
      k.add(prism(1.3, 1.42, 0.15, 8), darkIron, [0, 0.075, 0]);
      k.add(prism(1.12, 1.12, 0.03, 8), plateIron, [0, 0.16, 0]);
      k.add(new THREE.TorusGeometry(0.98, 0.022, 4, 40), red, [0, 0.17, 0], [Math.PI / 2, 0, 0]);
      for (let n = 0; n < 8; n++) { const a = (n / 8) * TAU + Math.PI / 8; k.add(prism(0.04, 0.045, 0.04, 6), plateIron, [Math.cos(a) * 1.2, 0.17, Math.sin(a) * 1.2]); }
    } else {
      const W = 1.84, D = 2.3;
      k.add(bb(W, 0.13, D, 0.03), plateIron, [0, 0.065, 0]);
      // raised frame and inset
      k.add(bb(W, 0.05, 0.14, 0.015), darkIron, [0, 0.15, D / 2 - 0.07]);
      k.add(bb(W, 0.05, 0.14, 0.015), darkIron, [0, 0.15, -D / 2 + 0.07]);
      for (const s of [-1, 1]) k.add(bb(0.14, 0.05, D, 0.015), darkIron, [s * (W / 2 - 0.07), 0.15, 0]);
      k.add(bb(1.3, 0.02, 1.66, 0.008), darkIron, [0, 0.14, 0]);
      // rivets
      const riv = prism(0.03, 0.035, 0.03, 6);
      for (let r = 0; r < 6; r++) for (const s of [-1, 1]) k.add(riv, plateIron, [s * (W / 2 - 0.07), 0.185, -D / 2 + 0.25 + r * ((D - 0.5) / 5)]);
      for (let r = 0; r < 4; r++) for (const s of [-1, 1]) k.add(riv, plateIron, [-W / 2 + 0.35 + r * ((W - 0.7) / 3), 0.185, s * (D / 2 - 0.07)]);
      // red inlay: chevron pointing at the viewer, step notches, edge strips
      for (const s of [-1, 1]) k.add(bb(0.07, 0.02, 0.62, 0.008), red, [s * 0.2, 0.16, 0.12], [0, s * 0.75, 0]);
      for (const s of [-1, 1]) k.add(bb(0.07, 0.02, 0.62, 0.008), red, [s * 0.2, 0.16, -0.4], [0, s * 0.75, 0]);
      for (let n = 0; n < i; n++) k.add(bb(0.06, 0.02, 0.22, 0.008), red, [(n - (i - 1) / 2) * 0.14, 0.16, -0.75]);
      for (const s of [-1, 1]) k.add(bb(1.5, 0.02, 0.04, 0.008), red, [0, 0.135, s * (D / 2 - 0.17)]);
      // pylons at the front corners with lamp heads
      for (const s of [-1, 1]) {
        k.add(prism(0.085, 0.115, 1.36, 6), darkIron, [s * 1.04, 0.68, D / 2 - 0.15]);
        k.add(bb(0.24, 0.1, 0.24, 0.02), darkIron, [s * 1.04, 0.05, D / 2 - 0.15]);
        k.add(bb(0.2, 0.05, 0.2, 0.015), darkIron, [s * 1.04, 1.33, D / 2 - 0.15]);
        k.add(bb(0.15, 0.16, 0.15, 0.02), red, [s * 1.04, 1.44, D / 2 - 0.15]);
        k.add(new THREE.ConeGeometry(0.14, 0.18, 4), darkIron, [s * 1.04, 1.61, D / 2 - 0.15], [0, Math.PI / 4, 0]);
        g.updateMatrix(); const fc = V3(s * 1.04, 1.44, D / 2 - 0.15).applyMatrix4(g.matrix);
        for (const [cx, cy] of [[-0.5, -0.5], [0.5, -0.5], [0.5, 0.5], [-0.5, -0.5], [0.5, 0.5], [-0.5, 0.5]]) { flareGeo.c.push(fc.x, fc.y, fc.z); flareGeo.k.push(cx, cy); flareGeo.pl.push(i); }
        flares.push(i);
      }
    }
    k.build(g);
    plates.push({ g, red: redProxy(i), flares, lit: { v: 0.1 }, shake: 0, rise: { v: 1 } });
  });
  // side rails from the station to the last plate
  {
    const len = STEPS[0].distanceTo(STEPS[3]) + 1.2;
    const mid = STEPS[0].clone().add(STEPS[3]).multiplyScalar(0.5);
    const g = new THREE.Group(); g.position.copy(mid); g.rotation.y = trackYaw; track.add(g);
    const k = plateSkin.kit();
    for (const s of [-1, 1]) { k.add(bb(0.12, 0.06, len, 0.015), darkIron, [s * 1.3, 0.03, 0]); k.add(bb(0.03, 0.02, len, 0.006), plateRed, [s * 1.3, 0.065, 0]); }
    k.build(g);
    plates.rail = redProxy(4);
    plates.railG = g;
  }
  plateSkin.finish(track, [...plates.map(p => p.g), plates.railG]);
  // the six lamp flares in one draw
  for (const [cx, cy] of [[-0.5, -0.5], [0.5, -0.5], [0.5, 0.5], [-0.5, -0.5], [0.5, 0.5], [-0.5, 0.5]]) { flareGeo.c.push(0, 0, 0); flareGeo.k.push(cx, cy); flareGeo.pl.push(4); }
  const flareU = { uPY: { value: [0, 0, 0, 0, 0] }, uOp: { value: [0, 0, 0, 0, 0] }, uGlowP: { value: vlWorld[2] }, uCol: { value: new THREE.Color(1, 0.12, 0.04) }, ...THREE.UniformsUtils.clone(THREE.UniformsLib.fog) };
  {
    const fg = new THREE.BufferGeometry(), n = flareGeo.pl.length;
    fg.setAttribute("position", new THREE.BufferAttribute(new Float32Array(n * 3), 3));
    fg.setAttribute("aCenter", new THREE.BufferAttribute(new Float32Array(flareGeo.c), 3));
    fg.setAttribute("aCorner", new THREE.BufferAttribute(new Float32Array(flareGeo.k), 2));
    fg.setAttribute("aPl", new THREE.BufferAttribute(new Float32Array(flareGeo.pl), 1));
    const fm = new THREE.Mesh(fg, new THREE.ShaderMaterial({ uniforms: flareU, vertexShader: FLARE_V, fragmentShader: FLARE_F, fog: true, transparent: true, depthWrite: false, blending: THREE.AdditiveBlending }));
    fm.frustumCulled = false; track.add(fm);
  }
  // the red light pool the plate / Doombot lights used to throw on the hall floor
  const poolU = { uLW: { value: vlWorld }, uLC: { value: VL.uVLC.value }, uLD: VL.uVLD, uK: { value: 0.03 }, ...THREE.UniformsUtils.clone(THREE.UniformsLib.fog) };
  {
    const pg = new THREE.PlaneGeometry(13, 22); pg.rotateX(-Math.PI / 2);
    const pool = new THREE.Mesh(pg, new THREE.ShaderMaterial({ uniforms: poolU, vertexShader: POOL_V, fragmentShader: POOL_F, fog: true, transparent: true, depthWrite: false, blending: THREE.AdditiveBlending }));
    pool.position.set((STEPS[0].x + STEPS[3].x) / 2, 0.012, (STEPS[0].z + STEPS[3].z) / 2); pool.renderOrder = -1; pool.frustumCulled = false;
    track.add(pool);
  }

  // ================================================================== the Doombot
  const rimU = { value: new THREE.Color(0.3, 0.4, 0.55) };
  const armour = withRim(new THREE.MeshStandardMaterial({ color: 0x48515a, metalness: 0.86, roughness: 0.32, flatShading: true, envMapIntensity: 1.1 }), rimU, "trial-rim");
  const darkPlate = withRim(new THREE.MeshStandardMaterial({ color: 0x23292e, metalness: 0.85, roughness: 0.38, flatShading: true, envMapIntensity: 1.0 }), rimU, "trial-rim");
  const jointMat = withRim(new THREE.MeshStandardMaterial({ color: 0x15181b, metalness: 1.0, roughness: 0.28, flatShading: true, envMapIntensity: 1.2 }), rimU, "trial-rim");
  const steel = withRim(new THREE.MeshStandardMaterial({ color: 0x8b969f, metalness: 1.0, roughness: 0.22, envMapIntensity: 1.3 }), rimU, "trial-rim");
  const cloth = lit(new THREE.MeshStandardMaterial({ color: 0x07090b, roughness: 1.0, side: THREE.DoubleSide }), "trial-cloth-vl");
  if (ironMat.envMap) for (const m of [armour, darkPlate, jointMat, steel]) m.envMap = ironMat.envMap;
  const botSkin = makeSkin();
  const eyeMat = new THREE.MeshBasicMaterial({ color: new THREE.Color(1, 0.08, 0.04).multiplyScalar(5) });
  const coreMat = new THREE.MeshBasicMaterial({ color: new THREE.Color(1, 0.1, 0.05).multiplyScalar(2.5) });

  const BOT_S = 1.25, L1 = 0.6, L2 = 0.6, ANK = 0.11, HIPJ = 0.04;
  const bot = new THREE.Group(); bot.scale.setScalar(BOT_S);
  const hips = new THREE.Group(); bot.add(hips);
  const waist = new THREE.Group(); waist.position.y = 0.16; hips.add(waist);
  const chest = new THREE.Group(); chest.position.y = 0.34; waist.add(chest);
  const neck = new THREE.Group(); neck.position.set(0, 0.84, 0.03); chest.add(neck);
  const head = new THREE.Group(); head.position.y = 0.12; head.scale.setScalar(1.14); neck.add(head);

  // pelvis, belt, rear fauld, hip balls
  botSkin.kit()
    .add(prism(0.26, 0.2, 0.26, 6), darkPlate, [0, -0.02, 0])
    .add(bb(0.64, 0.1, 0.42), armour, [0, 0.1, 0])
    .add(poly([[-0.12, 0.07], [0.12, 0.07], [0.09, -0.09], [0, -0.15], [-0.09, -0.09]], 0.05, 0.012), darkPlate, [0, 0.1, 0.22])
    .add(bb(0.5, 0.24, 0.06), armour, [0, -0.08, -0.2], [0.25, 0, 0])
    .add(ball(0.12), jointMat, [0.2, -HIPJ, 0]).add(ball(0.12), jointMat, [-0.2, -HIPJ, 0])
    .build(hips);
  // tassets over the hips (follow the thighs a little)
  const tassets = [-1, 1].map((s) => {
    const g = new THREE.Group(); g.position.set(s * 0.3, 0.07, 0); g.rotation.z = s * 0.2; hips.add(g);
    botSkin.kit().add(bb(0.06, 0.32, 0.38), armour, [s * 0.05, -0.16, 0.02]).add(bb(0.055, 0.16, 0.33), darkPlate, [s * 0.07, -0.37, 0.02]).build(g);
    return g;
  });
  // tabard: heavy cloth panel hanging from the belt, pushed by the forward leg
  const tabard = new THREE.Group(); tabard.position.set(0, 0.06, 0.23); hips.add(tabard);
  {
    const sh = new THREE.Shape(); sh.moveTo(-0.16, 0); sh.lineTo(0.16, 0); sh.lineTo(0.15, -0.72); sh.lineTo(0, -0.86); sh.lineTo(-0.15, -0.72); sh.closePath();
    const g = new THREE.ShapeGeometry(sh);
    const p = g.getAttribute("position"); for (let i = 0; i < p.count; i++) { const y = p.getY(i); p.setZ(i, 0.04 + Math.sin(p.getX(i) * 9) * 0.015 * -y); }
    g.computeVertexNormals();
    botSkin.put(g, cloth, tabard);
    botSkin.kit().add(bb(0.38, 0.05, 0.05), darkPlate, [0, 0, 0.04]).add(bb(0.03, 0.7, 0.012, 0.004), darkPlate, [0.13, -0.36, 0.05]).add(bb(0.03, 0.7, 0.012, 0.004), darkPlate, [-0.13, -0.36, 0.05]).build(tabard);
  }
  // waist: spine core and tapered abdominal lames
  botSkin.kit()
    .add(prism(0.15, 0.17, 0.38, 8), jointMat, [0, 0.15, 0])
    .add(bb(0.42, 0.1, 0.3, 0.025), darkPlate, [0, 0.04, 0.04])
    .add(bb(0.48, 0.1, 0.32, 0.025), armour, [0, 0.14, 0.05])
    .add(bb(0.56, 0.1, 0.35, 0.025), darkPlate, [0, 0.24, 0.05])
    .build(waist);
  // chest: broad keel breastplate, pectoral plates, recessed core, standing collar, layered pauldrons
  {
    const k = botSkin.kit();
    const breast = [[-0.3, 0], [0.3, 0], [0.5, 0.28], [0.6, 0.54], [0.44, 0.74], [0.17, 0.82], [-0.17, 0.82], [-0.44, 0.74], [-0.6, 0.54], [-0.5, 0.28]];
    k.add(poly(breast, 0.48, 0.05), armour);
    k.add(poly([[0, -0.06], [0.22, 0.42], [0.13, 0.62], [-0.13, 0.62], [-0.22, 0.42]], 0.08, 0.025), darkPlate, [0, 0.05, 0.25]);
    const pec = [[0.08, 0.42], [0.52, 0.5], [0.55, 0.66], [0.12, 0.74]];
    k.add(poly(pec, 0.06, 0.015), armour, [0, 0, 0.255], [0, 0, 0]);
    k.add(poly(mirror(pec), 0.06, 0.015), armour, [0, 0, 0.255]);
    k.add(new THREE.TorusGeometry(0.1, 0.03, 4, 8), jointMat, [0, 0.46, 0.3]);
    k.add(bb(0.9, 0.6, 0.1), darkPlate, [0, 0.42, -0.25]);
    k.add(bb(0.09, 0.72, 0.08), armour, [0, 0.42, -0.3]);
    k.add(prism(0.2, 0.28, 0.14, 6), darkPlate, [0, 0.84, 0]);
    // standing collar behind the neck (a king's mantle in iron)
    const collar = shell(0.3, 0.05, 0.12 * Math.PI, 0.88 * Math.PI, 0.36);
    collar.rotateX(-Math.PI / 2);
    k.add(collar, darkPlate, [0, 0.98, 0.02], [-0.18, 0, 0]);
    // pauldrons: three shingled lames each side, broad and flared
    for (const s of [-1, 1]) {
      // shingled lames on one centre: each lower lame is wider and sits further down the arm
      for (let li = 0; li < 4; li++) {
        const r = 0.2 + li * 0.04, a0 = -0.55 - li * 0.08, a1 = 1.62 - li * 0.3;
        const A0 = s > 0 ? a0 : Math.PI - a1, A1 = s > 0 ? a1 : Math.PI - a0;
        k.add(shell(r, 0.06, A0, A1, 0.62 - li * 0.05), li % 2 ? darkPlate : armour, [s * (0.64 + li * 0.015), 0.62 - li * 0.085, 0.01]);
      }
    }
    k.build(chest);
    const core = new THREE.Object3D(); core.position.set(0, 0.46, 0.31); core.scale.set(1, 1.4, 0.6);
    botSkin.put(new THREE.OctahedronGeometry(0.075, 0), coreMat, chest, core);
  }
  // cloak from the shoulders, falling and flaring behind
  const cloak = new THREE.Group(); cloak.position.set(0, 0.74, -0.3); chest.add(cloak);
  {
    const g = new THREE.PlaneGeometry(1.4, 2.4, 10, 10); const p = g.getAttribute("position");
    for (let i = 0; i < p.count; i++) {
      const x = p.getX(i), y = p.getY(i); const down = (1.2 - y) / 2.4;
      p.setY(i, -down * 2.4);
      p.setX(i, x * (1 + down * 0.5));
      p.setZ(i, -Math.abs(Math.sin(x * 8)) * 0.08 * down - down * down * 0.42 + Math.pow(Math.abs(x) / 0.7, 2) * 0.3 * (1 - down) * (1 - down));
    }
    g.computeVertexNormals();
    botSkin.put(g, cloth, cloak);
  }
  // neck and head: a tall faceted helm, a single visor slit, a crest and a crown of three blades
  botSkin.kit().add(prism(0.12, 0.14, 0.1, 8), jointMat, [0, 0, 0]).add(prism(0.1, 0.12, 0.08, 8), jointMat, [0, 0.08, 0]).build(neck);
  {
    const k = botSkin.kit();
    k.add(prism(0.165, 0.21, 0.38, 6), armour, [0, 0.2, 0]);
    k.add(poly([[-0.17, 0.12], [0.17, 0.12], [0.16, -0.04], [0.07, -0.17], [-0.07, -0.17], [-0.16, -0.04]], 0.05, 0.012), darkPlate, [0, 0.15, 0.17]);
    k.add(bb(0.42, 0.055, 0.13, 0.015), armour, [0, 0.29, 0.15], [-0.15, 0, 0]);
    k.add(bb(0.035, 0.11, 0.44, 0.01), darkPlate, [0, 0.42, -0.02]);
    k.add(poly([[-0.04, 0], [0.04, 0], [0, 0.32]], 0.035, 0.006), armour, [0, 0.36, 0.06]);
    for (const s of [-1, 1]) {
      k.add(poly([[-0.03, 0], [0.03, 0], [0, 0.22]], 0.03, 0.006), armour, [s * 0.11, 0.34, 0.04], [0, 0, -s * 0.38]);
      k.add(bb(0.04, 0.22, 0.2, 0.01), armour, [s * 0.18, 0.12, 0.06], [0, s * 0.4, 0]);
    }
    k.add(new THREE.CylinderGeometry(0.27, 0.34, 0.5, 10, 1, true, Math.PI * 0.55, Math.PI * 0.9), cloth, [0, 0.17, -0.02]);
    k.build(head);
    const visor = new THREE.Object3D(); visor.position.set(0, 0.235, 0.205);
    botSkin.put(bb(0.29, 0.03, 0.03, 0.008), eyeMat, head, visor);
  }
  // arms: shoulder ball, rerebrace, elbow ball + couter, flared vambrace, wrist ball, clawed gauntlet
  const arms = [], legs = [], pistons = [];
  const anchor = (parent, x, y, z) => { const o = new THREE.Object3D(); o.position.set(x, y, z); parent.add(o); return o; };
  const housingGeo = prism(0.036, 0.036, 0.22, 6), rodGeo = prism(0.017, 0.017, 0.26, 6);
  const piston = (a, b) => { const h = new THREE.Object3D(), r = new THREE.Object3D(); bot.add(h, r); botSkin.put(housingGeo, jointMat, h); botSkin.put(rodGeo, steel, r); pistons.push({ a, b, h, r }); };
  for (const s of [-1, 1]) {
    const sh = new THREE.Group(); sh.position.set(s * 0.68, 0.56, 0); sh.rotation.z = s * 0.15; chest.add(sh);
    botSkin.kit()
      .add(ball(0.14), jointMat)
      .add(prism(0.11, 0.095, 0.42, 6), darkPlate, [0, -0.3, 0])
      .add(bb(0.2, 0.3, 0.06, 0.015), armour, [0, -0.28, 0.09])
      .build(sh);
    const el = new THREE.Group(); el.position.y = -0.6; sh.add(el);
    botSkin.kit()
      .add(ball(0.1), jointMat)
      .add(new THREE.ConeGeometry(0.12, 0.2, 5), armour, [0, 0, -0.1], [-Math.PI / 2, 0, 0])
      .add(bb(0.04, 0.2, 0.18, 0.01), darkPlate, [s * 0.11, 0.02, -0.02])
      .add(prism(0.1, 0.13, 0.42, 6), armour, [0, -0.28, 0])
      .add(bb(0.05, 0.34, 0.2, 0.015), darkPlate, [s * 0.12, -0.3, 0])
      .add(ball(0.065), jointMat, [0, -0.52, 0])
      .build(el);
    const hand = new THREE.Group(); hand.position.y = -0.56; el.add(hand);
    {
      const k = botSkin.kit().add(bb(0.18, 0.18, 0.14), darkPlate, [0, -0.08, 0]).add(bb(0.2, 0.06, 0.16, 0.015), armour, [0, -0.17, 0.01]);
      for (let f = -1; f <= 1; f++) {
        k.add(bb(0.045, 0.14, 0.05, 0.01), darkPlate, [f * 0.06, -0.26, 0.03], [-0.3, 0, 0]);
        k.add(new THREE.ConeGeometry(0.024, 0.15, 4), armour, [f * 0.06, -0.37, 0.07], [Math.PI - 0.45, 0, 0]);
      }
      k.add(bb(0.04, 0.12, 0.05, 0.01), darkPlate, [-s * 0.1, -0.19, 0.06], [0, 0, s * 0.5]);
      k.build(hand);
    }
    piston(anchor(sh, 0, -0.36, 0.12), anchor(el, 0, -0.2, 0.12));
    arms.push({ sh, el, s });
    // legs: hip ball, thigh + cuisse, knee ball + poleyn, greave, ankle ball, layered sabaton
    const hip = new THREE.Group(); hip.position.set(s * 0.2, -HIPJ, 0); hips.add(hip);
    botSkin.kit()
      .add(prism(0.15, 0.12, 0.46, 6), darkPlate, [0, -0.28, 0])
      .add(poly([[-0.13, 0.2], [0.13, 0.2], [0.11, -0.2], [0, -0.25], [-0.11, -0.2]], 0.06, 0.015), armour, [0, -0.28, 0.12], [-0.05, 0, 0])
      .add(bb(0.05, 0.36, 0.22, 0.015), armour, [s * 0.15, -0.26, 0])
      .build(hip);
    const knee = new THREE.Group(); knee.position.y = -L1; hip.add(knee);
    botSkin.kit()
      .add(ball(0.11), jointMat)
      .add(prism(0.13, 0.09, 0.46, 6), darkPlate, [0, -0.28, 0])
      .add(poly([[-0.12, 0.22], [0.12, 0.22], [0.08, -0.24], [0, -0.28], [-0.08, -0.24]], 0.07, 0.018), armour, [0, -0.27, 0.1])
      .add(bb(0.2, 0.26, 0.12), armour, [0, -0.2, -0.1])
      .build(knee);
    const cap = new THREE.Group(); cap.position.y = -L1; hip.add(cap);
    botSkin.kit()
      .add(new THREE.OctahedronGeometry(0.12, 0), armour, [0, 0.01, 0.13], [0, 0, 0], [1, 1.25, 0.6])
      .add(bb(0.03, 0.2, 0.17, 0.008), darkPlate, [0.13, 0, 0.04], [0.3, 0, 0])
      .add(bb(0.03, 0.2, 0.17, 0.008), darkPlate, [-0.13, 0, 0.04], [0.3, 0, 0])
      .build(cap);
    const ankle = new THREE.Group(); ankle.position.y = -L2; knee.add(ankle);
    botSkin.kit()
      .add(ball(0.075), jointMat)
      .add(bb(0.22, 0.08, 0.42, 0.02), darkPlate, [0, -0.07, 0.08])
      .add(new THREE.ConeGeometry(0.11, 0.24, 4), armour, [0, -0.07, 0.36], [Math.PI / 2, Math.PI / 4, 0], [1, 1, 0.55])
      .add(bb(0.2, 0.05, 0.15, 0.015), armour, [0, -0.01, 0.11])
      .add(bb(0.18, 0.05, 0.12, 0.015), darkPlate, [0, -0.02, 0.24], [0.2, 0, 0])
      .add(new THREE.ConeGeometry(0.05, 0.14, 4), armour, [0, -0.07, -0.15], [-Math.PI / 2, 0, 0])
      .build(ankle);
    piston(anchor(hip, 0, -0.38, -0.13), anchor(knee, 0, -0.16, -0.15));
    legs.push({ hip, knee, cap, ankle, s });
  }
  const botS = botSkin.finish(bot);
  // contact shadow
  const shadowU = { uA: { value: 1 } };
  const shadow = new THREE.Mesh(new THREE.PlaneGeometry(2.0, 2.0), new THREE.ShaderMaterial({ uniforms: shadowU, vertexShader: PLANE_V, fragmentShader: SHADOW_F, transparent: true, depthWrite: false }));
  shadow.rotation.x = -Math.PI / 2; shadow.position.y = 0.012; bot.add(shadow);
  // (virtual) red lights: plate glow, the Doombot's front glow and its back light
  const VLC = [new THREE.Color(0xff2a12), new THREE.Color(0xff2210), new THREE.Color(0xff2a14)];
  const VLI = [0, 0, 0];
  const VLLocal = [null, V3(0, 1.5, 2.3), V3(0, 2.3, -1.0)];
  const plateLightPos = V3(STEPS[1].x, 0.9, STEPS[1].z);
  track.add(bot);

  // virtual lights to view space, once per rendered frame, before the trial's lit draws
  const vlInv = new THREE.Matrix4();
  let vlStamp = -1;
  const vlView = (renderer, sc, camera) => {
    const f = renderer.info.render.frame; if (f === vlStamp) return; vlStamp = f;
    vlInv.copy(camera.matrixWorldInverse);
    for (let i = 0; i < 3; i++) VL.uVLP.value[i].copy(vlWorld[i]).applyMatrix4(vlInv);
  };
  for (const m of track.children.concat(bot.children)) if (m.isSkinnedMesh) m.onBeforeRender = vlView;
  // hidden gauge / track = visible false on every draw under them (fragments, particles manage their own)
  bindVisibility(rune);
  bindVisibility(track);

  // ================================================================== state
  const st = {
    step: 0, countdown: null, frozen: null, lastTick: -1, verdict: null,
    power: { v: 1 }, eye: { v: 1 }, impact: 0, headYaw: 0, headPitch: 0,
    walk: null, botPos: STEPS[0].clone(), breakT: -1, fade: { v: 1 }, shud: { v: 0 }, hotK: { v: 0 }, ringFade: { v: 1 },
    gaugeTl: null, cdColor: EMERALD.clone(), locked: false,
  };
  const tweened = () => [st.power, st.eye, st.fade, st.shud, st.hotK, st.ringFade, ringU.uProg, ringU.uA, glowU.uA, GU.uHeat, GU.uCrack, ...rings.map(r => r.as), ...rings, ...rings.map(r => r.u.uFlash), ...plates.map(p => p.lit), ...plates.map(p => p.rise)];

  function setStepLights(step, inst) {
    plates.forEach((p, i) => {
      const v = i === 0 ? (step === 0 ? 0.9 : 0.2) : i <= step ? (i === step ? 2.6 : 1.2) : 0.1;
      if (inst) p.lit.v = v; else gsap.fromTo(p.lit, { v: i === step ? 6 : p.lit.v }, { v, duration: i === step ? 1.2 : 0.6, ease: "power2.out" });
    });
    const at = STEPS[step];
    plateLightPos.set(at.x, 0.9, at.z);
    plates.rail.emissiveIntensity = 0.25 + step * 0.15;
  }

  function restorePieces() {
    for (const p of pieces) {
      p.grp.add(p.mesh); p.mesh.position.copy(p.home); p.mesh.rotation.set(0, 0, 0); p.mesh.visible = false; p.live = false; p.hit = 0;
    }
    for (const r of rings) setOwn(r.intact, true);
    st.breakT = -1;
  }
  function killGauge() {
    if (st.gaugeTl) { st.gaugeTl.kill(); st.gaugeTl = null; }
    gsap.killTweensOf([st.fade, st.shud, st.hotK, st.ringFade, ringU.uProg, ringU.uA, glowU.uA, GU.uHeat, GU.uCrack, ...rings.map(r => r.as), ...rings, ...rings.map(r => r.u.uFlash)]);
  }
  function gaugeColor(col, mul = 1) { rings.forEach(r => r.u.uCol.value.copy(col).multiplyScalar(mul)); glowU.uCol.value.copy(col); }
  function resetGaugeLook() {
    GU.uHeat.value = 0; GU.uCrack.value = 0; GU.uHot.value.copy(HOT_WHITE); st.hotK.v = 0;
    st.fade.v = 1; st.shud.v = 0; st.ringFade.v = 1;
    gaugeColor(EMERALD);
    rings.forEach(r => { r.u.uGlow.value = 1; r.u.uFlash.value = 0; r.as.v = 1; r.rot = 0; r.tick = 0; r.mat.opacity = 1; });
    st.cdColor.copy(EMERALD);
  }

  function breakGauge(fx) {
    st.breakT = 0;
    rune.updateMatrixWorld(true);
    const center = rune.getWorldPosition(V3(0, 0, 0));
    const fwd = V3(0, 0, 1).applyQuaternion(rune.getWorldQuaternion(new THREE.Quaternion()));
    for (const r of rings) setOwn(r.intact, false);
    for (const p of pieces) {
      p.mesh.visible = true;
      const wp = p.mesh.getWorldPosition(V3(0, 0, 0));
      scene.attach(p.mesh);
      const out = wp.clone().sub(center); out.y *= 0.6; if (out.lengthSq() < 1e-4) out.set(Math.random() - 0.5, 0.2, 0); out.normalize();
      const sp = (1.1 + Math.random() * 1.3) * p.heavy;
      p.vel.copy(out).multiplyScalar(sp).addScaledVector(fwd, 0.4 + Math.random() * 1.0); p.vel.y += 1.0 + Math.random() * 1.1;
      p.spin.set((Math.random() - 0.5) * 7, (Math.random() - 0.5) * 7, (Math.random() - 0.5) * 9).multiplyScalar(p.heavy);
      p.live = true; p.hit = 0;
    }
    // sparks burst from the crack lines
    const n = LOW ? 40 : 110;
    for (let i = 0; i < n; i++) {
      const a = Math.random() * TAU, r = 0.5 + Math.random() * 0.95;
      const lp = V3(Math.cos(a) * r, Math.sin(a) * r, 0.1).applyMatrix4(rune.matrixWorld);
      const o = lp.clone().sub(center).normalize();
      const s = 2 + Math.random() * 4.5;
      sparks.spawn(lp.x, lp.y, lp.z, o.x * s + fwd.x * 1.5, o.y * s + 1.2 + Math.random() * 2, o.z * s + fwd.z * 1.5, 0.45 + Math.random() * 0.6, 0.16 + Math.random() * 0.16);
    }
    fx.shatter && fx.shatter();
  }
  function updatePieces(dt) {
    if (st.breakT < 0) return;
    st.breakT += dt;
    for (const p of pieces) {
      if (!p.live) continue;
      const m = p.mesh;
      p.vel.y -= 8.5 * dt;
      m.position.addScaledVector(p.vel, dt);
      m.rotation.x += p.spin.x * dt; m.rotation.y += p.spin.y * dt; m.rotation.z += p.spin.z * dt;
      const dx = m.position.x - root.position.x, dz = m.position.z - root.position.z;
      const onTable = dx * dx + dz * dz < 3.0 * 3.0;
      const floorY = onTable ? 1.52 : 0.18;
      if (m.position.y < floorY && p.vel.y < 0) {
        m.position.y = floorY; p.vel.y *= -0.22; p.vel.x *= 0.5; p.vel.z *= 0.5; p.spin.multiplyScalar(0.45);
        if (p.hit++ === 0 && !LOW) for (let i = 0; i < 5; i++) sparks.spawn(m.position.x, floorY + 0.05, m.position.z, (Math.random() - 0.5) * 3, 1 + Math.random() * 1.5, (Math.random() - 0.5) * 3, 0.3 + Math.random() * 0.3, 0.12);
      }
    }
  }

  // ---------------------------------------------------------------- walking
  // A move from one station to the next = anticipation, then 2P+1 footfalls (start half-stride,
  // full strides, closing half-stride). Hip height comes from the stance leg, so the body rises
  // over the planted foot and drops onto each impact.
  const T_ANT = 0.38, T_START = 0.52, T_FULL = 0.62, T_END = 0.5;
  function makeWalk(from, to, target, fx) {
    const P = Math.max(1, Math.abs(target - from));
    const D = STEPS[from].distanceTo(STEPS[to]);
    const n = 2 * P + 1;
    const phases = [];
    for (let i = 0; i < n; i++) phases.push({ type: i === 0 ? "start" : i === n - 1 ? "end" : "full", swing: i % 2 === 0 ? 1 : 0, dur: i === 0 ? T_START : i === n - 1 ? T_END : T_FULL, units: i === 0 || i === n - 1 ? 0.5 : 1 });
    const theta = Math.asin(clamp(D / (2 * P * 2 * (L1 + L2) * BOT_S * 0.97), 0.05, 0.7));
    let acc = T_ANT; for (const ph of phases) { ph.t0 = acc; acc += ph.dur; }
    return { from: STEPS[from].clone(), to: STEPS[to].clone(), target, fx, phases, theta, units: 2 * P, t0: now(), total: acc, fired: 0 };
  }
  const POSE = { th: [0, 0], kn: [0, 0], toe: [0, 0], sh: [0, 0], el: [0, 0], lean: 0, roll: 0, twist: 0, hipY: 0, prog: 0, cloak: 0 };
  const REST_TH = -0.06, REST_KN = 0.17;
  function idlePose(t) {
    const P = POSE;
    const sway = Math.sin(t * 0.8) * 0.012 + Math.sin(t * 2.9) * 0.003;
    P.th[0] = REST_TH + sway * 0.6; P.th[1] = REST_TH - sway * 0.6; P.kn[0] = P.kn[1] = REST_KN; P.toe[0] = P.toe[1] = 0;
    P.sh[0] = -0.1 + Math.sin(t * 1.1) * 0.012; P.sh[1] = -0.1 + Math.sin(t * 1.1 + 2) * 0.012;
    P.el[0] = -0.55 + Math.sin(t * 0.9 + 1) * 0.02; P.el[1] = -0.55 + Math.sin(t * 0.9 + 3) * 0.02;
    P.lean = 0.13 + Math.sin(t * 0.7) * 0.01; P.roll = sway; P.twist = Math.sin(t * 0.45 + 1) * 0.02; P.prog = 0; P.cloak = Math.sin(t * 0.6) * 0.015;
  }
  function walkPose(w, tt, t) {
    const P = POSE;
    idlePose(t);
    if (tt < T_ANT) {   // anticipation: sink, rear back, arms draw
      const c = Math.sin((tt / T_ANT) * Math.PI * 0.5);
      for (let i = 0; i < 2; i++) { P.th[i] -= 0.14 * c; P.kn[i] += 0.32 * c; P.sh[i] += 0.12 * c; }
      P.lean = 0.13 - 0.08 * c; P.prog = 0; return;
    }
    const n = w.phases.length;
    let i = 0; while (i < n - 1 && tt >= w.phases[i].t0 + w.phases[i].dur) i++;
    const ph = w.phases[i];
    const f = clamp((tt - ph.t0) / ph.dur, 0, 1), e = smooth(f), th = w.theta;
    const sw = ph.swing, stn = 1 - sw;
    const a0s = ph.type === "start" ? REST_TH : th, a1s = ph.type === "end" ? REST_TH : -th;
    const a0p = ph.type === "start" ? REST_TH : -th, a1p = ph.type === "end" ? REST_TH : th;
    P.th[sw] = a0s + (a1s - a0s) * e;
    P.th[stn] = a0p + (a1p - a0p) * e;
    const lift = ph.type === "full" ? 1.0 : 0.7;
    P.kn[sw] = REST_KN + lift * Math.pow(Math.sin(Math.PI * f), 1.2);
    P.kn[stn] = REST_KN + 0.06 * Math.sin(Math.PI * f) + (ph.type === "start" ? 0.32 * (1 - e) : 0);
    P.toe[sw] = 0.35 * Math.sin(Math.PI * f);
    if (ph.type === "start") P.th[stn] -= 0.14 * (1 - e);
    for (let k = 0; k < 2; k++) { P.sh[k] = -0.1 - 0.5 * P.th[1 - k] * 0.9; P.el[k] = -0.55 - Math.max(0, -P.sh[k]) * 0.5; }
    P.lean = 0.17 + 0.03 * Math.sin(Math.PI * f);
    P.roll = (sw === 1 ? -1 : 1) * 0.045 * Math.sin(Math.PI * f);
    P.twist = (P.th[1] - P.th[0]) * 0.12;
    P.cloak = 0.08 + 0.05 * Math.sin(Math.PI * f);
    let u = 0; for (let k = 0; k < i; k++) u += w.phases[k].units;
    u += ph.units * e;
    P.prog = u / w.units;
  }
  function applyPose(P, t) {
    // hip height from the leg carrying the weight
    const reach = (i) => ANK + L1 * Math.cos(P.th[i]) + L2 * Math.cos(P.th[i] + P.kn[i]);
    const h = st.walk && st.walk.stance != null ? reach(st.walk.stance) : Math.max(reach(0), reach(1));
    hips.position.y = h + HIPJ - st.impact * 0.07;
    hips.rotation.set(0, (P.th[1] - P.th[0]) * 0.05, P.roll * 0.6);
    waist.rotation.set(P.lean * 0.45 + st.impact * 0.03, P.twist * 0.5, -P.roll * 0.35);
    chest.rotation.set(P.lean * 0.55 + st.impact * 0.04, P.twist * 0.5, -P.roll * 0.25);
    for (let i = 0; i < 2; i++) {
      const L = legs[i];
      L.hip.rotation.x = P.th[i]; L.knee.rotation.x = P.kn[i]; L.cap.rotation.x = P.kn[i] * 0.5;
      L.ankle.rotation.x = -(P.th[i] + P.kn[i]) + P.toe[i];
      tassets[i].rotation.x = Math.min(0, P.th[i]) * 0.55;
      const A = arms[i];
      A.sh.rotation.x = P.sh[i] + st.impact * 0.06; A.el.rotation.x = P.el[i] - st.impact * 0.05;
    }
    tabard.rotation.x = Math.min(P.th[0], P.th[1]) * 0.9 - 0.04 + st.impact * 0.05;
    cloak.rotation.x = 0.05 + P.cloak + st.impact * 0.04;
  }
  const tmpA = V3(0, 0, 0), tmpB = V3(0, 0, 0), tmpD = V3(0, 0, 0), UP = V3(0, 1, 0);
  function updatePistons() {
    bot.updateMatrixWorld(true);
    for (const p of pistons) {
      bot.worldToLocal(p.a.getWorldPosition(tmpA)); bot.worldToLocal(p.b.getWorldPosition(tmpB));
      tmpD.copy(tmpB).sub(tmpA); const len = tmpD.length(); tmpD.divideScalar(len || 1);
      p.h.quaternion.setFromUnitVectors(UP, tmpD); p.r.quaternion.copy(p.h.quaternion);
      p.h.position.copy(tmpA).addScaledVector(tmpD, 0.11);
      p.r.position.copy(tmpB).addScaledVector(tmpD, -0.13);
    }
  }
  function footfall(w, phaseIdx) {
    const ph = w.phases[phaseIdx]; const last = phaseIdx === w.phases.length - 1;
    const foot = legs[ph.swing].ankle.getWorldPosition(V3(0, 0, 0));
    st.impact = last ? 1.0 : 0.75;
    // dust kicked out along the floor plate
    const nD = LOW ? (last ? 12 : 7) : last ? 30 : 18;
    for (let i = 0; i < nD; i++) {
      const a = Math.random() * TAU, s = 0.9 + Math.random() * (last ? 2.4 : 1.6);
      dust.spawn(foot.x + Math.cos(a) * 0.2, TOPY + 0.08, foot.z + Math.sin(a) * 0.2, Math.cos(a) * s, 0.25 + Math.random() * 0.6, Math.sin(a) * s, 0.9 + Math.random() * 0.7, 0.9 + Math.random() * 0.8, 1.8);
    }
    if (!LOW) for (let i = 0; i < (last ? 8 : 4); i++) sparks.spawn(foot.x, TOPY + 0.05, foot.z, (Math.random() - 0.5) * 3, 0.8 + Math.random() * 1.5, (Math.random() - 0.5) * 3, 0.25 + Math.random() * 0.3, 0.1);
    // shake the plate under the foot
    let best = 0, bd = 1e9; STEPS.forEach((s, i) => { const d = (s.x - foot.x) ** 2 + (s.z - foot.z) ** 2; if (d < bd) { bd = d; best = i; } });
    plates[best].shake = last ? 1 : 0.6;
    if (!last && best > 0 && plates[best].lit.v < 1) gsap.fromTo(plates[best].lit, { v: 1.6 }, { v: plates[best].lit.v, duration: 0.5 });
    w.fx.step && w.fx.step(last);
    if (last) { setStepLights(w.target, false); gsap.fromTo(st.eye, { v: 3.5 }, { v: 1, duration: 1.4, ease: "power2.out" }); }
  }
  function finishWalk() {
    const w = st.walk; if (!w) return;
    st.walk = null; st.botPos.copy(w.to); if (w.fired < w.phases.length) setStepLights(w.target, true);
  }

  // ================================================================== API
  const api = {
    rune, ring, track, bot, STEPS, pieces,
    reset() {
      killGauge();
      gsap.killTweensOf(tweened());
      restorePieces(); sparks.clear(); dust.clear();
      rune.visible = false; track.visible = false;
      resetGaugeLook();
      ringU.uA.value = 0; ringU.uProg.value = 1; glowU.uA.value = 0;
      st.countdown = null; st.frozen = null; st.verdict = null; st.step = 0; st.paused = null; st.walk = null; st.botPos.copy(STEPS[0]);
      st.power.v = 1; st.eye.v = 1; st.impact = 0; st.locked = false;
      plates.forEach(p => { p.rise.v = 1; p.g.position.y = 0; p.shake = 0; });
      setStepLights(0, true);
    },
    showTrack(on, inst) {
      track.visible = on;
      if (!on) return;
      gsap.killTweensOf([st.power, ...plates.map(p => p.rise)]);
      if (inst) { plates.forEach(p => (p.rise.v = 1)); st.power.v = 1; return; }
      // the plates rise out of the floor one by one; the machine powers up as the key light finds it
      plates.forEach((p, i) => { if (i === 0) return; p.rise.v = 0; gsap.to(p.rise, { v: 1, duration: 1.0, ease: "back.out(1.2)", delay: 0.7 + i * 0.3 }); });
      st.power.v = 0;
      gsap.to(st.power, { v: 1, duration: 1.3, ease: "power1.inOut", delay: 1.7 });
    },
    ask(seconds, inst, onLock) {
      killGauge(); restorePieces(); resetGaugeLook();
      rune.visible = true; st.verdict = null; st.frozen = null; st.lastTick = -1; st.paused = null;
      const dur = Math.max(1, +seconds || 15);
      ringU.uTicks.value = Math.min(60, dur);
      rune.quaternion.copy(st.camQ || rune.quaternion);
      if (inst) {
        st.countdown = { start: now(), dur }; st.locked = true;
        ringU.uA.value = 1; ringU.uProg.value = 1; glowU.uA.value = 1; return;
      }
      // assembly: the rings spin in from depth at different speeds and lock with an overshoot
      st.locked = false;
      st.countdown = { start: now() + 1.45, dur };
      ringU.uA.value = 0; glowU.uA.value = 0;
      rings.forEach((r, i) => {
        r.as.v = 0;
        gsap.to(r.as, { v: 1, duration: 0.6, ease: "back.out(2.6)", delay: 0.05 + i * 0.2, onComplete: () => {
          gsap.fromTo(r.u.uFlash, { value: 1.2 }, { value: 0, duration: 0.6, ease: "power2.out" });
          onLock && onLock(i);
          if (i === rings.length - 1) st.locked = true;
        } });
      });
      gsap.to(glowU.uA, { value: 1, duration: 0.9, delay: 0.2 });
      gsap.fromTo(ringU.uProg, { value: 0 }, { value: 1, duration: 0.45, ease: "power2.inOut", delay: 1.0 });
      gsap.to(ringU.uA, { value: 1, duration: 0.3, delay: 0.95 });
    },
    judge(verdict, step, inst, fx = {}) {
      const left = api.countdownLeft();
      st.countdown = null; st.verdict = verdict;
      const target = Math.max(0, Math.min(3, step | 0));
      killGauge();
      if (verdict === "wrong") {
        st.frozen = 0;
        if (inst || !rune.visible) {
          restorePieces(); rune.visible = false; ringU.uA.value = 0; ringU.uProg.value = 0; glowU.uA.value = 0;
        } else {
          // crack along the rune lines, glow red-hot, shudder, then break into heavy fragments
          rings.forEach(r => (r.as.v = 1));
          st.cdColor.copy(WARN);
          const tl = gsap.timeline(); st.gaugeTl = tl;
          tl.to(ringU.uProg, { value: 0, duration: 0.24, ease: "power2.in" }, 0);
          tl.to(GU.uCrack, { value: 1, duration: 0.38, ease: "power2.in" }, 0.02);
          tl.to(GU.uHeat, { value: 1, duration: 0.36, ease: "power1.in" }, 0);
          tl.to(st.shud, { v: 1, duration: 0.36, ease: "power2.in" }, 0);
          tl.call(() => { st.shud.v = 0; breakGauge(fx); }, null, 0.4);
          tl.to(ringU.uA, { value: 0, duration: 0.25 }, 0.4);
          tl.to(glowU.uA, { value: 0, duration: 0.45 }, 0.4);
          tl.to(st.hotK, { v: 1, duration: 0.7, ease: "power1.out" }, 0.4);
          tl.to(GU.uHeat, { value: 0.45, duration: 1.1, ease: "power1.out" }, 0.45);
          tl.to(st.fade, { v: 0, duration: 0.4, ease: "power1.in" }, 1.15);
          tl.call(() => { rune.visible = false; restorePieces(); }, null, 1.6);
        }
      } else {
        st.frozen = left;
        const col = verdict === "right" ? GOLD : EMERALD;
        st.cdColor.copy(col);
        if (inst) {
          rings.forEach(r => { r.as.v = 1; r.u.uFlash.value = verdict === "right" ? 0.35 : 0; });
          gaugeColor(col, verdict === "right" ? 1.25 : 1); ringU.uA.value = verdict === "right" ? 0.9 : 0.4; ringU.uProg.value = verdict === "right" ? 1 : ringU.uProg.value;
        } else if (verdict === "right") {
          // gold flare; every ring snaps to its rest angle and locks
          gaugeColor(col, 1.25);
          rings.forEach((r, i) => {
            gsap.to(r, { rot: Math.round(r.rot / (TAU / r.spec.segs)) * (TAU / r.spec.segs), tick: 0, duration: 0.55, ease: "back.out(3)", delay: i * 0.06 });
            gsap.fromTo(r.u.uFlash, { value: 2.2 }, { value: 0.35, duration: 1.6, ease: "power2.out", delay: i * 0.06 });
          });
          gsap.to(ringU.uProg, { value: 1, duration: 0.5, ease: "power2.out" });
          gsap.fromTo(glowU.uA, { value: 2.4 }, { value: 1.1, duration: 1.6 });
        } else {
          rings.forEach(r => gsap.fromTo(r.u.uFlash, { value: 1 }, { value: 0, duration: 1.0 }));
          gsap.to(ringU.uA, { value: 0.4, duration: 0.8 });
        }
      }
      api.stepTo(target, inst, fx);
    },
    stepTo(target, inst, fx = {}) {
      if (st.walk) finishWalk();
      const from = st.step;
      st.step = target;
      if (inst || target === from) { st.botPos.copy(STEPS[target]); setStepLights(target, true); return; }
      st.walk = makeWalk(from, target, target, fx);
      st.walk.t0 = now() + 0.3;   // let the gauge break first
    },
    update(t, dt, camera) {
      const pdt = Math.min(dt, 0.25);   // particles and fragments stay roughly real-time on slow frames
      dt = Math.min(dt, 0.1);
      ptsPR.value = pr * (window.innerHeight / 1080);
      st.camQ = camera.quaternion;
      if (ironMat.envMap && armour.envMap !== ironMat.envMap) for (const m of [armour, darkPlate, jointMat, steel, ...rings.map(r => r.mat)]) { m.envMap = ironMat.envMap; m.needsUpdate = true; }
      // ---- gauge
      if (rune.visible) {
        rune.quaternion.slerp(camera.quaternion, Math.min(1, dt * 3));
        rune.position.y = RUNE_Y + Math.sin(t * 0.8) * 0.04;
        const left = api.countdownLeft();
        const counting = st.countdown && left != null;
        if (counting) {
          const el = (st.paused ?? now()) - st.countdown.start;
          ringU.uProg.value = el < 0 ? ringU.uProg.value : clamp(1 - el / st.countdown.dur, 0, 1);
          const k = el < 0 ? 0 : smooth(clamp((4.5 - left) / 2, 0, 1));
          st.cdColor.copy(EMERALD).lerp(WARN, k);
          ringU.uPulse.value = left < 3 && el >= 0 ? 0.5 + 0.5 * Math.sin(t * 14) : 0;
          // ratchet: the rune ring advances one notch per second
          if (el >= 0 && st.locked) {
            const sec = Math.floor(el);
            if (sec > st.lastTick) { st.lastTick = sec; if (sec > 0) { gsap.to(rings[1], { tick: rings[1].tick - TAU / 14, duration: 0.34, ease: "back.out(3.2)" }); rings[1].u.uFlash.value = Math.max(rings[1].u.uFlash.value, 0.3 + k * 0.6); } }
          }
        } else ringU.uPulse.value = 0;
        ringU.uCol.value.copy(st.cdColor).multiplyScalar(1.5);
        const spinOn = st.verdict !== "right";
        rings.forEach((r, i) => {
          if (spinOn && st.breakT < 0) r.rot += r.spec.spin * dt;
          const a = 1 - r.as.v;
          r.grp.rotation.z = r.rot + r.tick + a * (i % 2 ? -1 : 1) * (2.6 + i * 0.6);
          r.grp.position.z = r.spec.z + a * (0.9 + i * 0.45);
          r.grp.scale.setScalar(1 + a * 0.3);
          r.mat.opacity = clamp(r.as.v * 1.6, 0, 1) * st.fade.v;
          if (st.verdict === null && !gsap.isTweening(r.u.uFlash)) r.u.uFlash.value *= Math.exp(-dt * 3);
        });
        const sh = st.shud.v * 0.045;
        gauge.position.set((Math.random() - 0.5) * sh, (Math.random() - 0.5) * sh, 0);
        GU.uHot.value.copy(HOT_WHITE).lerp(HOT_RED, st.hotK.v);
      }
      updatePieces(pdt);
      sparks.update(pdt, 11.0, 0.5, 0.02);
      dust.update(pdt, 0.35, 2.6, 0.05);
      // ---- track and Doombot
      if (!track.visible) return;
      plates.forEach((p, i) => {
        p.shake *= Math.exp(-dt * 6);
        p.g.position.y = (p.rise.v - 1) * 0.5 - p.shake * 0.018 * (0.55 + 0.45 * Math.sin(t * 60));
        p.red.emissiveIntensity = p.lit.v * (1 + (p.lit.v > 1 ? 0.12 * Math.sin(t * 3.2 + i) : 0));
        if (p.flares.length) flareU.uOp.value[i] = clamp((p.lit.v - 0.1) * 0.45, 0.04, 1);
        flareU.uPY.value[i] = p.g.position.y;
      });
      VLI[0] = st.step > 0 ? 5 + plates[st.step].lit.v * 1.6 + Math.sin(t * 3.2) * 0.6 : 1.2;
      // pose
      const w = st.walk;
      if (w) {
        const tt = now() - w.t0;
        if (tt < 0) { idlePose(t); w.stance = null; }
        else {
          walkPose(w, tt, t);
          let i = 0; while (i < w.phases.length - 1 && tt >= w.phases[i].t0 + w.phases[i].dur) i++;
          w.stance = tt < T_ANT ? null : 1 - w.phases[i].swing;
          let done = 0; for (const ph of w.phases) if (tt >= ph.t0 + ph.dur) done++;
          st.botPos.lerpVectors(w.from, w.to, POSE.prog);
          bot.position.set(st.botPos.x, TOPY, st.botPos.z);
          while (w.fired < done) { bot.updateMatrixWorld(true); footfall(w, w.fired); w.fired++; }
          if (done >= w.phases.length && tt > w.total + 0.2) finishWalk();
        }
      } else idlePose(t);
      st.impact *= Math.exp(-dt * 7);
      bot.position.set(st.botPos.x, TOPY, st.botPos.z);
      bot.rotation.y = trackYaw - 0.12;
      const pw = st.power.v;
      // head: slow servo tracking of the viewer, with a deadband and rate limit
      bot.updateMatrixWorld(true);
      const cl = bot.worldToLocal(camera.position.clone());
      const tYaw = clamp(Math.atan2(cl.x, cl.z), -0.9, 0.9) + Math.sin(t * 0.37) * 0.08 * (w ? 0.3 : 1);
      const tPitch = clamp(-Math.atan2(cl.y - 3.0, Math.hypot(cl.x, cl.z)) * 0.8, -0.3, 0.3) + (1 - pw) * 0.45;
      const dy = tYaw - st.headYaw;
      if (Math.abs(dy) > 0.025) st.headYaw += clamp(dy, -0.9 * dt, 0.9 * dt);
      st.headPitch += (tPitch - st.headPitch) * Math.min(1, dt * 3);
      applyPose(POSE, t);
      if (pw < 1) { chest.rotation.x += (1 - pw) * 0.18; for (const A of arms) A.sh.rotation.x += (1 - pw) * 0.15; }
      head.rotation.set(st.headPitch, st.headYaw * 0.75 * pw, 0);
      neck.rotation.y = st.headYaw * 0.25 * pw;
      updatePistons();
      // visor: flicker with occasional dropouts; stutters on while powering up
      const fk = hash(Math.floor(t * 14));
      let flick = 0.88 + 0.12 * Math.sin(t * 31) * Math.sin(t * 7.3);
      if (fk > 0.965) flick *= 0.3;
      const boot = pw >= 1 ? 1 : pw < 0.15 ? 0 : (hash(Math.floor(t * 18) + 3.1) < pw ? pw : 0.05);
      const eye = st.eye.v * flick * boot;
      eyeMat.color.setRGB(1, 0.08, 0.04).multiplyScalar(5 * eye);
      coreMat.color.setRGB(1, 0.1, 0.05).multiplyScalar(2.5 * (0.35 + 0.65 * boot) * (0.9 + 0.1 * Math.sin(t * 2.2)));
      VLI[1] = 2.6 * eye;
      VLI[2] = 10 * (0.4 + 0.6 * pw);
      // virtual light positions (world, for the floor pool) and colours; view space is set per draw
      vlWorld[0].copy(plateLightPos);
      bot.updateMatrixWorld(true);
      for (let i = 1; i < 3; i++) vlWorld[i].copy(VLLocal[i]).applyMatrix4(bot.matrixWorld);
      for (let i = 0; i < 3; i++) VL.uVLC.value[i].copy(VLC[i]).multiplyScalar(VLI[i]);
      flareU.uOp.value[4] = VLI[2] * 0.03;
    },
    // demo addition: the countdown holds while Doom's bargain scroll is open
    pauseCountdown(on) {
      if (on && st.paused == null) st.paused = now();
      else if (!on && st.paused != null) { if (st.countdown) st.countdown.start += now() - st.paused; st.paused = null; }
    },
    countdownLeft() {
      if (st.countdown) return clamp(st.countdown.dur - ((st.paused ?? now()) - st.countdown.start), 0, st.countdown.dur);
      return st.frozen;
    },
    get step() { return st.step; },
    setLow(on) { LOW = !!on; },   // optional: world.js can call this when it auto-switches to the low profile
  };
  api.reset();
  return api;
}
