// Emerald holograms: shared shader, the six Chronicle chapters, and the Latveria terrain map.
//
// Look: each part is a faint volumetric fill (fresnel body, fine scanlines, interference bands,
// a chromatic rim) drawn with MAX blending so overlapping faces never add up and blow out,
// plus crisp additive edge lines and sparse motes. Build = a scan plane climbs and the part
// assembles bottom-up behind a white-hot construction edge, with dashed "blueprint" edges just
// above it. Dissolve (uBuild falling) = the part breaks into cells that lift and burn off while
// its motes rise as ash. Focus (uHi / uDim) = the part brightens with a hot outline, the rest
// dims and loses colour.
import * as THREE from "three";
import { mergeGeometries } from "three/addons/utils/BufferGeometryUtils.js";

export const G = { uTime: { value: 0 }, uGlitch: { value: 0 }, uFlash: { value: 0 } };

export const EMERALD = new THREE.Color(0.12, 1.0, 0.5);
export const EMERALD_HOT = new THREE.Color(0.55, 1.0, 0.78);
export const GOLD = new THREE.Color(1.0, 0.72, 0.28);
export const RED = new THREE.Color(1.0, 0.1, 0.06);
const PALE = new THREE.Color(0.55, 0.68, 0.78);

// detail: 0 = low/minimal tier, 1 = medium tier and software GL (headless verifier), 2 = high/ultra.
// The world sets it from the device profile (setHoloQuality) before building the chapters.
let DETAIL = 2;
const pick = (lo, soft, hi) => (DETAIL === 0 ? lo : DETAIL === 1 ? soft : hi);

// ---------------------------------------------------------------- shaders
// normalised build front, identical in JS and GLSL (world's scan ring climbs 3.4 units in sync)
const FRONT = b => b * 1.04 - 0.02;

const COMMON = `
uniform float uTime, uGlitch, uBuild, uY0, uH, uDis, uDisP, uFront0;
float h11(float n){ return fract(sin(n) * 43758.5453); }
float h21(vec2 p){ return fract(sin(dot(p, vec2(127.1, 311.7))) * 43758.5453); }
float h31(vec3 p){ return fract(sin(dot(p, vec3(127.1, 311.7, 74.7))) * 43758.5453); }
float frontN(){ return mix(uBuild * 1.04 - 0.02, uFront0, uDis); }
float building(){ return step(uBuild, 0.999) * (1.0 - uDis); }
`;

const holoVert = (withNormal) => `${COMMON}
varying vec3 vW; varying vec3 vO;${withNormal ? " varying vec3 vN;" : ""}
void main(){
  vec4 w = modelMatrix * vec4(position, 1.0);
  vO = w.xyz;
  // refusal glitch: rows tear sideways
  float row = floor(w.y * 9.0 + floor(uTime * 18.0));
  float g = uGlitch * step(0.55, h11(row));
  w.x += g * (h11(row * 1.7) - 0.5) * 0.9;
  w.z += g * (h11(row * 2.3) - 0.5) * 0.3;
  // interference band: a thin slice jitters as it climbs
  float hN = (vO.y - uY0) / uH;
  w.x += smoothstep(0.022, 0.0, abs(hN - fract(uTime * 0.11))) * 0.014 * sin(uTime * 53.0 + vO.y * 31.0);
  // dissolve: cells lift and drift apart
  if (uDis > 0.5) {
    float n = h31(floor(vO * 4.0));
    float p = uDisP * uDisP;
    w.y += p * (0.3 + n * 1.4);
    w.x += (n - 0.5) * p * 0.5;
    w.z += (h11(n * 91.0) - 0.5) * p * 0.5;
  }
  vW = w.xyz;${withNormal ? "\n  vN = normalize(mat3(modelMatrix) * normal);" : ""}
  gl_Position = projectionMatrix * viewMatrix * w;
}`;

const DISSOLVE = `
  float dEdge = 0.0;
  if (uDis > 0.5) {
    float k = h31(floor(vO * 14.0)) * 0.72 + (1.0 - clamp(h, 0.0, 1.0)) * 0.28;
    float th = uDisP * 1.06;
    if (k < th) discard;
    dEdge = smoothstep(0.08, 0.0, k - th);
  }`;

const LOOK = `
  vec3 base = uColor;
  float lum = dot(base, vec3(0.3, 0.59, 0.11));
  base = mix(base, vec3(lum) * vec3(0.78, 0.92, 1.0), uDim * 0.85);
  float sv = vW.y * 90.0 - uTime * 2.5;
  float flick = (0.95 + 0.05 * sin(uTime * 41.0) * sin(uTime * 17.3)) * (1.0 - 0.28 * step(0.976, h11(floor(uTime * 14.0))));`;

const SURF_F = `${COMMON}
uniform vec3 uColor; uniform float uHi, uDim, uOpacity;
varying vec3 vW; varying vec3 vO; varying vec3 vN;
void main(){
  float h = (vO.y - uY0) / uH;
  float front = frontN();
  if (h > front + (h21(floor(vO.xz * 40.0)) - 0.5) * 0.012) discard;
  float cedge = smoothstep(0.028, 0.0, front - h) * building();
  ${DISSOLVE}
  ${LOOK}
  vec3 V = normalize(cameraPosition - vW);
  float f = 1.0 - abs(dot(normalize(vN), V));
  float amp = 0.32 * clamp(1.0 - fwidth(sv) * 1.6, 0.0, 1.0);
  float scan = 1.0 - amp + amp * cos(6.2831853 * sv);
  float b1 = smoothstep(0.03, 0.0, abs(h - fract(uTime * 0.11)));
  float b2 = smoothstep(0.12, 0.0, abs(h - fract(uTime * 0.043 + 0.5)));
  float fill = (0.04 + f * f * 0.2 + b1 * 0.08 + b2 * 0.025) * scan * flick;
  fill += smoothstep(0.7, 0.97, f) * (0.05 + uHi * 0.3);
  fill *= (1.0 - uDim * 0.74) * (1.0 + uHi * 0.6);
  vec3 col = base * fill;
  // chromatic rim: cold blue outer fringe, warm inner fringe
  float ch = 1.0 - uDim * 0.8;
  col += vec3(0.04, 0.22, 0.6) * smoothstep(0.84, 1.0, f) * 0.22 * ch;
  col += vec3(0.3, 0.26, 0.0) * smoothstep(0.55, 0.72, f) * (1.0 - smoothstep(0.74, 0.88, f)) * 0.06 * ch;
  col *= uOpacity;
  col += vec3(0.65, 1.0, 0.82) * (cedge * 1.2 + dEdge * 0.55) * uOpacity;
  gl_FragColor = vec4(col, 1.0);
}`;

const LINE_F = `${COMMON}
uniform vec3 uColor; uniform float uHi, uDim, uOpacity, uLineA;
varying vec3 vW; varying vec3 vO;
void main(){
  float h = (vO.y - uY0) / uH;
  float front = frontN();
  float bd = building();
  float ghost = 0.0;
  if (h > front) {
    // blueprint: dashed edges flicker in just above the construction front
    float d = h - front;
    if (bd < 0.5 || d > 0.1) discard;
    ghost = (1.0 - d / 0.1) * step(0.6, fract(vO.y * 26.0 + vO.x * 7.0 + vO.z * 5.0 - uTime * 4.0));
    if (ghost <= 0.0) discard;
  }
  ${DISSOLVE}
  ${LOOK}
  float cedge = smoothstep(0.03, 0.0, abs(front - h)) * bd;
  float amp = 0.22 * clamp(1.0 - fwidth(sv) * 1.6, 0.0, 1.0);
  float scan = 1.0 - amp + amp * cos(6.2831853 * sv);
  float a = uLineA * 0.6 * scan * flick * (1.0 - uDim * 0.74) * (1.0 + uHi * 1.5);
  if (ghost > 0.0) a = ghost * 0.32 * uLineA;
  vec3 col = base * a + vec3(0.22, 0.28, 0.24) * uHi * a + vec3(0.7, 1.0, 0.85) * (cedge * 1.1 + dEdge * 0.5) * uLineA;
  gl_FragColor = vec4(col * uOpacity, 1.0);
}`;

const PTS_V = `${COMMON}
uniform float uPR, uHi, uDim, uOpacity;
attribute float aSeed;
varying float vA;
void main(){
  vec4 w = modelMatrix * vec4(position, 1.0);
  float h = (w.y - uY0) / uH;
  float front = frontN();
  float a = 0.0, sz = 1.0;
  if (uDis > 0.5) {
    if (h < front) {
      float p = clamp(uDisP * 1.35 - aSeed * 0.35, 0.0, 1.0);
      w.y += p * (0.4 + aSeed * 1.8);
      w.x += sin(aSeed * 40.0 + uTime * 2.0) * p * 0.18;
      w.z += cos(aSeed * 31.0 + uTime * 1.7) * p * 0.18;
      a = sin(3.14159 * p) * (0.8 + 0.6 * aSeed) * 1.5; sz = 1.3;
    }
  } else if (h < front) {
    float spark = smoothstep(0.05, 0.0, front - h) * building();
    float tw = step(0.84, fract(sin(aSeed * 91.0 + floor(uTime * 4.0 + aSeed * 10.0)) * 437.5));
    a = spark * 2.0 + tw * 0.5;
    sz = 1.0 + spark;
  }
  vA = a * uOpacity * (1.0 - uDim * 0.85) * (1.0 + uHi * 0.6);
  vec4 mv = viewMatrix * w;
  gl_PointSize = uPR * sz * (1.4 + aSeed * 2.2) * (13.0 / max(1.0, -mv.z));
  gl_Position = vA > 0.002 ? projectionMatrix * mv : vec4(2.0, 2.0, 2.0, 1.0);
}`;
const PTS_F = `
uniform vec3 uColor;
varying float vA;
void main(){
  float d = length(gl_PointCoord - 0.5);
  float a = smoothstep(0.5, 0.05, d) * vA;
  gl_FragColor = vec4((uColor * 1.4 + vec3(0.25)) * a, 1.0);
}`;

// build scan plane: concentric rings and ticks that ride the construction front
const SCAN_V = `${COMMON}
varying vec2 vP;
void main(){
  vP = position.xz;
  vec4 w = modelMatrix * vec4(position, 1.0);
  w.y = uY0 + clamp(frontN(), 0.0, 1.0) * uH;
  float on = building() * step(0.001, uBuild);
  gl_Position = on > 0.5 ? projectionMatrix * viewMatrix * w : vec4(2.0, 2.0, 2.0, 1.0);
}`;
const SCAN_F = `
uniform vec3 uColor; uniform float uOpacity, uRad, uBuild, uTime;
varying vec2 vP;
float lineAA(float v, float w){ float f = abs(fract(v) - 0.5); float d = fwidth(v); return smoothstep(0.5 - d * w, 0.5, f); }
void main(){
  float r = length(vP), rr = r / uRad;
  float ang = atan(vP.y, vP.x) / 6.2831853;
  float rings = lineAA(r * 3.5, 1.0) * 0.22;
  float ticks = step(0.93, rr) * step(rr, 0.985) * step(0.6, fract(ang * 96.0)) * 0.45;
  float rim = smoothstep(0.01, 0.0, abs(rr - 0.995));
  float sweep = pow(fract(ang + uTime * 0.5), 8.0) * smoothstep(0.3, 1.0, rr) * 0.5;
  float a = (rings + ticks + rim + sweep) * sin(3.14159 * clamp(uBuild, 0.0, 1.0)) * smoothstep(0.1, 0.45, rr);
  gl_FragColor = vec4(uColor * a * uOpacity * 0.6, 1.0);
}`;

// ---- merged chapter draws (performance): every part of a chapter shares ONE surface mesh, ONE
// line set and ONE mote cloud. Per-part focus values (uHi, uDim) and colours come from small
// uniform arrays indexed by the vertex attribute aPart; spinning pieces ("holders") are rigidly
// skinned: aBone picks the holder's matrix (relative to the chapter) from uB. Same look, 3 draws.
const NB = 16, NP = 4;
const MERGE_HEAD = `
attribute float aPart; attribute float aBone;
uniform mat4 uB[${NB}]; uniform float uHiA[${NP}]; uniform float uDimA[${NP}]; uniform vec3 uColA[${NP}];
varying vec3 vCol; varying float vHi; varying float vDim;
`;
const MERGE_SET = `int pi_ = int(aPart + 0.5); vHi = uHiA[pi_]; vDim = uDimA[pi_]; vCol = uColA[pi_];
  mat4 M_ = modelMatrix * uB[int(aBone + 0.5)];`;
const holoVertM = (withNormal) => holoVert(withNormal)
  .replace("void main(){", `${MERGE_HEAD}${withNormal ? "" : "attribute float aLA; varying float vLA;\n"}void main(){\n  ${MERGE_SET}${withNormal ? "" : " vLA = aLA;"}`)
  .replace("vec4 w = modelMatrix * vec4(position, 1.0);", "vec4 w = M_ * vec4(position, 1.0);")
  .replace("vN = normalize(mat3(modelMatrix) * normal);", "vN = normalize(mat3(M_) * normal);");
const SURF_FM = SURF_F.replace("uniform vec3 uColor; uniform float uHi, uDim, uOpacity;",
  "uniform float uOpacity; varying vec3 vCol; varying float vHi; varying float vDim;\n#define uColor vCol\n#define uHi vHi\n#define uDim vDim");
const LINE_FM = LINE_F.replace("uniform vec3 uColor; uniform float uHi, uDim, uOpacity, uLineA;",
  "uniform float uOpacity; varying vec3 vCol; varying float vHi; varying float vDim; varying float vLA;\n#define uColor vCol\n#define uHi vHi\n#define uDim vDim\n#define uLineA vLA");
const PTS_VM = PTS_V
  .replace("uniform float uPR, uHi, uDim, uOpacity;", `uniform float uPR, uOpacity;${MERGE_HEAD}`)
  .replace("vec4 w = modelMatrix * vec4(position, 1.0);", `${MERGE_SET}\n  float uHi = vHi, uDim = vDim;\n  vec4 w = M_ * vec4(position, 1.0);`);
const PTS_FM = PTS_F.replace("uniform vec3 uColor;", "varying vec3 vCol;\n#define uColor vCol");
for (const [n, a, b] of [["surf", SURF_F, SURF_FM], ["line", LINE_F, LINE_FM], ["ptsv", PTS_V, PTS_VM], ["ptsf", PTS_F, PTS_FM]]) if (a === b) throw new Error("holo merged shader patch failed: " + n);

export const MAXBLEND = { blending: THREE.CustomBlending, blendEquation: THREE.MaxEquation, blendEquationAlpha: THREE.MaxEquation, blendSrc: THREE.OneFactor, blendDst: THREE.OneFactor };
const ADD = { transparent: true, depthWrite: false, blending: THREE.AdditiveBlending };
// The hologram surfaces and terrain blend with MAX so overlapping layers never add up past their
// own colour. A GPU whose MAX blending failed the self-test (gpu.js) gets additive instead: a
// little brighter where layers overlap, but visible.
let HOLO_BLEND = MAXBLEND;
/** From the device profile, before createChapters/createTerrain: { detail: 0|1|2, blend: "max"|"additive" }. */
export function setHoloQuality({ detail, blend } = {}) {
  if (detail === 0 || detail === 1 || detail === 2) DETAIL = detail;
  HOLO_BLEND = blend === "additive" ? { blending: THREE.AdditiveBlending } : MAXBLEND;
}

// uBuild is an accessor: when the world lowers it (hide / interrupt) the chapter switches to
// dissolve mode, frozen at the front it had reached; raising it again builds.
export function makeChapterUniforms(y0, h) {
  const U = { uY0: { value: y0 }, uH: { value: h }, uDis: { value: 0 }, uDisP: { value: 0 }, uFront0: { value: 1 } };
  // U._watch (optional) is called whenever build / dissolve / opacity changes (visibility upkeep)
  let v = 0, start = 1, op = 1;
  U.uOpacity = { get value() { return op; }, set value(n) { op = n; U._watch && U._watch(); } };
  U.uBuild = {
    get value() { return v; },
    set value(n) {
      if (n < v - 1e-6) {
        if (U.uDis.value < 0.5) { U.uDis.value = 1; start = Math.max(v, 1e-4); U.uFront0.value = FRONT(v); }
        U.uDisP.value = Math.min(1, Math.max(0, 1 - n / start));
      } else if (n > v + 1e-6) { U.uDis.value = 0; U.uDisP.value = 0; }
      v = n;
      U._watch && U._watch();
    },
  };
  return U;
}

export function partMaterials(color, CU, pr = 1) {
  const u = {
    uTime: G.uTime, uGlitch: G.uGlitch, uPR: { value: pr },
    uBuild: CU.uBuild, uY0: CU.uY0, uH: CU.uH, uOpacity: CU.uOpacity,
    uDis: CU.uDis || { value: 0 }, uDisP: CU.uDisP || { value: 0 }, uFront0: CU.uFront0 || { value: 1 },
    uColor: { value: color.clone() }, uHi: { value: 0 }, uDim: { value: 0 }, uLineA: { value: 1 },
  };
  return {
    u,
    surface: new THREE.ShaderMaterial({ uniforms: u, vertexShader: holoVert(true), fragmentShader: SURF_F, transparent: true, depthWrite: false, side: THREE.DoubleSide, ...HOLO_BLEND }),
    line: new THREE.ShaderMaterial({ uniforms: u, vertexShader: holoVert(false), fragmentShader: LINE_F, ...ADD }),
    fine: new THREE.ShaderMaterial({ uniforms: { ...u, uLineA: { value: 0.45 } }, vertexShader: holoVert(false), fragmentShader: LINE_F, ...ADD }),
    points: new THREE.ShaderMaterial({ uniforms: u, vertexShader: PTS_V, fragmentShader: PTS_F, ...ADD }),
  };
}

// ---------------------------------------------------------------- geometry helpers
const V3 = (x, y, z) => new THREE.Vector3(x, y, z);
function hf(n) { const s = Math.sin(n * 127.1 + 311.7) * 43758.5453; return s - Math.floor(s); }
const TAU = Math.PI * 2;
const box = (w, h, d) => new THREE.BoxGeometry(w, h, d);
const cyl = (rt, rb, h, s = 8, hs = 1, open = false) => new THREE.CylinderGeometry(rt, rb, h, s, hs, open);
const cone = (r, h, s = 8) => new THREE.ConeGeometry(r, h, s);
const lathe = (pts, seg = 12, p0 = 0, pl = TAU) => new THREE.LatheGeometry(pts.map(([x, y]) => new THREE.Vector2(x, y)), seg, p0, pl);
function mtx(pos = [0, 0, 0], rot = [0, 0, 0], scl = [1, 1, 1], M = null) {
  const o = new THREE.Object3D(); o.position.set(...pos); o.rotation.set(...rot);
  if (typeof scl === "number") o.scale.setScalar(scl); else o.scale.set(...scl);
  o.updateMatrix();
  return M ? M.clone().multiply(o.matrix) : o.matrix.clone();
}
// non-indexed, position + normal only (so pieces can be merged)
function prep(geo) {
  const g = geo.index ? geo.toNonIndexed() : geo;
  if (!g.getAttribute("normal")) g.computeVertexNormals();
  const out = new THREE.BufferGeometry();
  out.setAttribute("position", g.getAttribute("position").clone());
  out.setAttribute("normal", g.getAttribute("normal").clone());
  return out;
}
function merge(list, normals = true) {
  let n = 0; for (const g of list) n += g.getAttribute("position").count;
  const P = new Float32Array(n * 3), N = normals ? new Float32Array(n * 3) : null;
  let o = 0;
  for (const g of list) {
    const p = g.getAttribute("position");
    for (let i = 0; i < p.count; i++) { P[(o + i) * 3] = p.getX(i); P[(o + i) * 3 + 1] = p.getY(i); P[(o + i) * 3 + 2] = p.getZ(i); }
    if (N) { const q = g.getAttribute("normal"); for (let i = 0; i < q.count; i++) { N[(o + i) * 3] = q.getX(i); N[(o + i) * 3 + 1] = q.getY(i); N[(o + i) * 3 + 2] = q.getZ(i); } }
    o += p.count;
  }
  const out = new THREE.BufferGeometry();
  out.setAttribute("position", new THREE.BufferAttribute(P, 3));
  if (N) out.setAttribute("normal", new THREE.BufferAttribute(N, 3));
  return out;
}
// bake several [geo, pos, rot, scl] pieces into one geometry
function bake(items) { return merge(items.map(([g, p, r, s]) => { const q = prep(g); q.applyMatrix4(mtx(p, r, s)); return q; })); }
function segsFromPolys(polys) {
  const a = [];
  for (const { pts, closed } of polys) {
    for (let i = 0; i < pts.length - 1; i++) a.push(pts[i].x, pts[i].y, pts[i].z, pts[i + 1].x, pts[i + 1].y, pts[i + 1].z);
    if (closed && pts.length > 2) { const p = pts[pts.length - 1], q = pts[0]; a.push(p.x, p.y, p.z, q.x, q.y, q.z); }
  }
  const g = new THREE.BufferGeometry(); g.setAttribute("position", new THREE.BufferAttribute(new Float32Array(a), 3)); return g;
}
const circle = (r, y = 0, n = 64, cx = 0, cz = 0, a0 = 0, a1 = TAU) => { const p = []; for (let i = 0; i <= n; i++) { const a = a0 + (a1 - a0) * (i / n); p.push(V3(cx + Math.cos(a) * r, y, cz + Math.sin(a) * r)); } return p; };
const vcircle = (r, n = 48) => { const p = []; for (let i = 0; i <= n; i++) { const a = (i / n) * TAU; p.push(V3(Math.cos(a) * r, Math.sin(a) * r, 0)); } return p; };
function strutGeo(a, b, r0, r1, sides = 6) {
  const d = new THREE.Vector3().subVectors(b, a), len = d.length();
  const g = new THREE.CylinderGeometry(r1, r0, len, sides); g.translate(0, len / 2, 0);
  g.applyQuaternion(new THREE.Quaternion().setFromUnitVectors(V3(0, 1, 0), d.normalize()));
  g.translate(a.x, a.y, a.z); return g;
}
function houseGeo(w, d, wh, rh) {
  const s = new THREE.Shape(); s.moveTo(-w / 2, 0); s.lineTo(w / 2, 0); s.lineTo(w / 2, wh); s.lineTo(0, wh + rh); s.lineTo(-w / 2, wh); s.closePath();
  const g = new THREE.ExtrudeGeometry(s, { depth: d, bevelEnabled: false }); g.translate(0, 0, -d / 2); return g;
}
function annulusGeo(R, r, depth, seg = 64) {
  const s = new THREE.Shape(); s.absarc(0, 0, R, 0, TAU, false);
  const h = new THREE.Path(); h.absarc(0, 0, r, 0, TAU, true); s.holes.push(h);
  const g = new THREE.ExtrudeGeometry(s, { depth, bevelEnabled: false, curveSegments: seg }); g.translate(0, 0, -depth / 2); return g;
}
// faceted peak (or mesa when `mesa` > 0 = top radius fraction); rings = flat contour loops
function peakGeo(r, h, seed, cols = 10, rows = 6, mesa = 0) {
  const grid = [], colF = [];
  for (let i = 0; i < cols; i++) colF.push(0.72 + 0.5 * hf(seed * 13 + i * 7.1));
  const apex = V3((hf(seed + 0.3) - 0.5) * 0.12 * r, h, (hf(seed + 0.7) - 0.5) * 0.12 * r);
  for (let j = 0; j <= rows; j++) {
    const t = j / rows, ring = [];
    for (let i = 0; i < cols; i++) {
      if (!mesa && j === rows) { ring.push(apex.clone()); continue; }
      const a = (i / cols) * TAU + seed;
      const prof = mesa ? 1 - t * (1 - mesa) : Math.pow(1 - t, 1.15);
      const rr = r * prof * colF[i] * (j === 0 ? 1 : 0.88 + 0.24 * hf(seed * 3 + i * 1.7 + j * 5.3));
      const lean = mesa ? 0 : t * t;
      ring.push(V3(Math.cos(a) * rr + apex.x * lean, t * h, Math.sin(a) * rr + apex.z * lean));
    }
    grid.push(ring);
  }
  const P = [];
  const tri = (a, b, c) => P.push(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z);
  for (let j = 0; j < rows; j++) for (let i = 0; i < cols; i++) {
    const a = grid[j][i], b = grid[j][(i + 1) % cols], c = grid[j + 1][i], d = grid[j + 1][(i + 1) % cols];
    tri(a, c, b); if (mesa || j < rows - 1) tri(b, c, d);
  }
  if (mesa) { const top = grid[rows], cc = V3(0, h, 0); for (let i = 0; i < cols; i++) tri(top[i], cc, top[(i + 1) % cols]); }
  const geo = new THREE.BufferGeometry(); geo.setAttribute("position", new THREE.BufferAttribute(new Float32Array(P), 3)); geo.computeVertexNormals();
  const rings = []; for (let j = mesa ? 0 : 1; j <= (mesa ? rows : rows - 1); j++) rings.push(grid[j]);
  const ridges = []; for (let i = 0; i < cols; i++) if (colF[i] > 0.98) ridges.push(grid.map(rg => rg[i]));
  return { geo, rings, ridges, top: grid[rows] };
}
function sampleMotes(g, n) {
  const P = g.getAttribute("position").array, T = P.length / 9;
  const cum = new Float64Array(T); let A = 0;
  const a = V3(0, 0, 0), b = V3(0, 0, 0), c = V3(0, 0, 0);
  for (let i = 0; i < T; i++) { a.fromArray(P, i * 9); b.fromArray(P, i * 9 + 3).sub(a); c.fromArray(P, i * 9 + 6).sub(a); A += b.cross(c).length() * 0.5; cum[i] = A; }
  const out = new Float32Array(n * 3), seed = new Float32Array(n);
  for (let k = 0; k < n; k++) {
    const r = Math.random() * A; let lo = 0, hi = T - 1;
    while (lo < hi) { const m = (lo + hi) >> 1; if (cum[m] < r) lo = m + 1; else hi = m; }
    let u = Math.random(), v = Math.random(); if (u + v > 1) { u = 1 - u; v = 1 - v; }
    for (let q = 0; q < 3; q++) out[k * 3 + q] = P[lo * 9 + q] + u * (P[lo * 9 + 3 + q] - P[lo * 9 + q]) + v * (P[lo * 9 + 6 + q] - P[lo * 9 + q]);
    seed[k] = Math.random();
  }
  const pg = new THREE.BufferGeometry();
  pg.setAttribute("position", new THREE.BufferAttribute(out, 3)); pg.setAttribute("aSeed", new THREE.BufferAttribute(seed, 1));
  return pg;
}

// ---------------------------------------------------------------- parts
// A part = group + focus uniforms + local anchor (for focus labels and camera push). Its pieces
// are only collected here; finishChapter merges every part of a chapter into one surface mesh,
// one line set and one mote cloud. Spinning pieces get a holder (an empty Object3D the world
// spins as before) that the merged draws follow as a rigid bone.
function makePart(chapter, id, color, anchor, opts = {}) {
  const u = { uHi: { value: 0 }, uDim: { value: 0 }, uColor: { value: color.clone() } };
  const group = new THREE.Group();
  chapter.group.add(group);
  const part = { id, group, m: { u }, anchor: V3(...anchor), spin: [], S: [], L: [], F: [], P: [], motes: opts.motes ?? 1 };
  chapter.parts[id] = part;
  const bone = (obj) => { chapter.bones.push(obj); if (chapter.bones.length > NB) throw new Error("holo: too many holders"); return chapter.bones.length - 1; };
  part.add = (geo, pos = [0, 0, 0], rot = [0, 0, 0], scl = [1, 1, 1], o = {}) => {
    const edges = o.edges === false ? null : new THREE.EdgesGeometry(geo, o.edgeAngle ?? 24);
    if (o.dyn) {
      const h = new THREE.Group(); h.position.set(...pos); h.rotation.set(...rot);
      if (typeof scl === "number") h.scale.setScalar(scl); else h.scale.set(...scl);
      const inner = o.pre ? new THREE.Group() : h;
      if (o.pre) { inner.rotation.set(...o.pre); h.add(inner); }
      const b = bone(inner);
      h.userData.bone = b;
      if (o.surface !== false) part.S.push({ g: prep(geo), b });
      if (edges) (o.fine ? part.F : part.L).push({ g: edges, b });
      (o.parent || group).add(h);
      return h;
    }
    const M = mtx(pos, rot, scl, o.M);
    if (o.surface !== false) { const g = prep(geo); g.applyMatrix4(M); part.S.push({ g, b: 0 }); }
    if (edges) { edges.applyMatrix4(M); (o.fine ? part.F : part.L).push({ g: edges, b: 0 }); }
    return null;
  };
  // polylines (Vector3 lists), optionally transformed
  part.poly = (pts, o = {}) => { const g = segsFromPolys([{ pts, closed: o.closed }]); if (o.M) g.applyMatrix4(o.M); (o.fine ? part.F : part.L).push({ g, b: 0 }); };
  part.dynLines = (polys, pos = [0, 0, 0], rot = [0, 0, 0], o = {}) => {
    const h = new THREE.Group(); h.position.set(...pos); h.rotation.set(...rot);
    const b = bone(h); h.userData.bone = b;
    (o.fine ? part.F : part.L).push({ g: segsFromPolys(polys), b });
    (o.parent || group).add(h); return h;
  };
  return part;
}
function tagGeo(g, pi, b, la) {
  const n = g.getAttribute("position").count;
  const out = new THREE.BufferGeometry();
  for (const k of ["position", "normal", "aSeed"]) if (g.getAttribute(k)) out.setAttribute(k, g.getAttribute(k));
  out.setAttribute("aPart", new THREE.BufferAttribute(new Float32Array(n).fill(pi), 1));
  out.setAttribute("aBone", new THREE.BufferAttribute(new Float32Array(n).fill(b), 1));
  if (la != null) out.setAttribute("aLA", new THREE.BufferAttribute(new Float32Array(n).fill(la), 1));
  return out;
}
// deterministic shuffle of a point cloud so a draw range keeps an even sample of every part
function shufflePoints(g) {
  const n = g.getAttribute("position").count, ord = Array.from({ length: n }, (_, i) => i);
  for (let i = n - 1; i > 0; i--) { const j = Math.floor(hf(i * 1.618 + 0.37) * (i + 1)); [ord[i], ord[j]] = [ord[j], ord[i]]; }
  for (const k in g.attributes) {
    const a = g.attributes[k], src = a.array.slice(), w = a.itemSize;
    for (let i = 0; i < n; i++) for (let q = 0; q < w; q++) a.array[i * w + q] = src[ord[i] * w + q];
  }
  return g;
}
function finishChapter(c) {
  const ids = Object.keys(c.parts);
  if (ids.length > NP) throw new Error("holo: too many parts in " + c.id);
  const S = [], L = [], P = [];
  ids.forEach((id, pi) => {
    const p = c.parts[id];
    const statics = p.S.filter(e => e.b === 0).map(e => e.g);
    for (const e of p.S) S.push(tagGeo(e.g, pi, e.b));
    for (const e of p.L) L.push(tagGeo(e.g, pi, e.b, 1));
    for (const e of p.F) L.push(tagGeo(e.g, pi, e.b, 0.45));
    const n = Math.round(pick(80, 220, 480) * p.motes);
    if (statics.length && n > 0) P.push(tagGeo(sampleMotes(merge(statics), n), pi, 0));
    for (const e of p.P) P.push(tagGeo(e.g, pi, e.b));
    p.S = p.L = p.F = p.P = null;
  });
  const bones = c.bones;
  const uB = Array.from({ length: NB }, () => new THREE.Matrix4());
  const CU = {
    uTime: G.uTime, uGlitch: G.uGlitch, uPR: { value: c.pr },
    uBuild: c.U.uBuild, uY0: c.U.uY0, uH: c.U.uH, uOpacity: c.U.uOpacity, uDis: c.U.uDis, uDisP: c.U.uDisP, uFront0: c.U.uFront0,
    uB: { value: uB }, uHiA: { value: new Array(NP).fill(0) }, uDimA: { value: new Array(NP).fill(0) },
    uColA: { value: Array.from({ length: NP }, (_, i) => (ids[i] ? c.parts[ids[i]].m.u.uColor.value : new THREE.Color())) },
  };
  // copy focus values and holder matrices into the arrays once per rendered frame
  const inv = new THREE.Matrix4();
  let stamp = -1;
  const sync = (renderer) => {
    const f = renderer.info.render.frame; if (f === stamp) return; stamp = f;
    ids.forEach((id, pi) => { const u = c.parts[id].m.u; CU.uHiA.value[pi] = u.uHi.value; CU.uDimA.value[pi] = u.uDim.value; });
    inv.copy(c.group.matrixWorld).invert();
    for (let i = 1; i < bones.length; i++) uB[i].multiplyMatrices(inv, bones[i].matrixWorld);
  };
  const add = (obj, order) => { obj.renderOrder = order; obj.frustumCulled = false; obj.onBeforeRender = sync; c.group.add(obj); return obj; };
  c.draws = {};
  if (S.length) c.draws.surface = add(new THREE.Mesh(mergeGeometries(S), new THREE.ShaderMaterial({ uniforms: CU, vertexShader: holoVertM(true), fragmentShader: SURF_FM, transparent: true, depthWrite: false, side: THREE.DoubleSide, ...HOLO_BLEND })), 0);
  if (L.length) c.draws.lines = add(new THREE.LineSegments(mergeGeometries(L), new THREE.ShaderMaterial({ uniforms: CU, vertexShader: holoVertM(false), fragmentShader: LINE_FM, ...ADD })), 2);
  if (P.length) c.draws.points = add(new THREE.Points(shufflePoints(mergeGeometries(P)), new THREE.ShaderMaterial({ uniforms: CU, vertexShader: PTS_VM, fragmentShader: PTS_FM, ...ADD })), 3);
}

function lancetShape(w, s) {
  const sh = new THREE.Shape();
  sh.moveTo(-w / 2, 0); sh.lineTo(-w / 2, s);
  for (const [x, y] of lancetPts(w, 12)) sh.lineTo(x, y + s);
  sh.lineTo(w / 2, 0); sh.closePath();
  return sh;
}
export function lancetPts(W, n = 16) {
  const pts = [];
  for (let i = 0; i <= n; i++) { const a = Math.PI - (Math.PI / 3) * (i / n); pts.push([W / 2 + W * Math.cos(a), W * Math.sin(a)]); }
  for (let i = 1; i <= n; i++) { const a = Math.PI / 3 - (Math.PI / 3) * (i / n); pts.push([-W / 2 + W * Math.cos(a), W * Math.sin(a)]); }
  return pts;
}
export { lancetShape };
// lancet outline as a Vector3 polyline in the xy plane (for window tracery)
const lancetLine = (w, s, x0, y0, z) => [V3(x0 - w / 2, y0, z), ...lancetPts(w, 6).map(([x, y]) => V3(x0 + x, y0 + s + y, z)), V3(x0 + w / 2, y0, z)];

// the projector plinth every chapter stands on
function addBase(c) {
  const b = makePart(c, "_base", EMERALD, [0, 0.05, 0], { motes: 0 });
  b.poly(circle(2.3, 0.012, 128), { closed: true });
  b.poly(circle(2.44, 0.012, 128), { closed: true, fine: true });
  const t = [];
  for (let i = 0; i < 120; i++) { const a = (i / 120) * TAU, r1 = i % 10 ? 2.36 : 2.44; t.push({ pts: [V3(Math.cos(a) * 2.3, 0.012, Math.sin(a) * 2.3), V3(Math.cos(a) * r1, 0.012, Math.sin(a) * r1)] }); }
  const tg = segsFromPolys(t); b.F.push({ g: tg, b: 0 });
  const arcs = [0, 1, 2].map(k => ({ pts: circle(2.18, 0, 24, 0, 0, (k / 3) * TAU, (k / 3) * TAU + 0.7) }));
  const h = b.dynLines(arcs, [0, 0.014, 0]);
  b.spin.push({ obj: h, axis: "y", speed: 0.1 });
  const arcs2 = [0, 1, 2, 3].map(k => ({ pts: circle(2.06, 0, 12, 0, 0, (k / 4) * TAU + 0.3, (k / 4) * TAU + 0.62) }));
  const h2 = b.dynLines(arcs2, [0, 0.014, 0], [0, 0, 0], { fine: true });
  b.spin.push({ obj: h2, axis: "y", speed: -0.16 });
}

// ---------------------------------------------------------------- figures (rival chapter)
// local frame: facing +z, feet at y = 0
function doomFigure(P, poly, M) {
  for (const s of [-1, 1]) {
    P(box(0.13, 0.11, 0.26), [s * 0.11, 0.055, 0.04]);
    P(cyl(0.075, 0.065, 0.48, 6), [s * 0.11, 0.35, 0]);
  }
  P(lathe([[0.3, 0.5], [0.27, 0.62], [0.21, 0.86], [0.19, 1.02]], 10), [0, 0, 0], [0, 0, 0], [1, 1, 0.8], { edges: false });
  P(cyl(0.27, 0.19, 0.56, 8), [0, 1.3, 0], [0, 0, 0], [1, 1, 0.72]);
  P(cyl(0.2, 0.2, 0.06, 8), [0, 1.03, 0], [0, 0, 0], [1, 1, 0.8]);
  P(box(0.09, 0.07, 0.03), [0, 1.03, 0.16]);
  for (const s of [-1, 1]) P(new THREE.SphereGeometry(0.16, 8, 4, 0, TAU, 0, Math.PI / 2), [s * 0.29, 1.5, 0], [0, 0, -s * 0.35], [1, 0.85, 1.1]);
  // left arm hangs, right arm extended toward the rival
  const arm = (a, b, r0, r1) => P(strutGeo(a, b, r0, r1, 6));
  arm(V3(-0.31, 1.48, 0), V3(-0.36, 1.17, 0.02), 0.065, 0.06);
  arm(V3(-0.36, 1.17, 0.02), V3(-0.37, 0.9, 0.08), 0.06, 0.085);
  P(box(0.1, 0.1, 0.1), [-0.37, 0.85, 0.08]);
  arm(V3(0.31, 1.48, 0), V3(0.34, 1.24, 0.2), 0.065, 0.06);
  arm(V3(0.34, 1.24, 0.2), V3(0.35, 1.2, 0.52), 0.06, 0.085);
  P(box(0.1, 0.1, 0.11), [0.35, 1.2, 0.58]);
  P(cyl(0.06, 0.07, 0.1, 6), [0, 1.62, 0]);
  P(new THREE.SphereGeometry(0.12, 10, 8), [0, 1.76, 0.01], [0, 0, 0], [0.9, 1.12, 0.95], { edges: false });
  // hood (open at the front), mantle, cloak (open at the front)
  P(new THREE.SphereGeometry(0.17, 12, 8, Math.PI / 2 + 0.95, TAU - 1.9, 0, Math.PI * 0.62), [0, 1.75, -0.01], [0, 0, 0], [1, 1.18, 1.05], { edges: false });
  P(lathe([[0.17, 1.68], [0.3, 1.6], [0.38, 1.45]], 14), [0, 0, 0], [0, 0, 0], [1, 1, 1], { edges: false });
  const cl = [[0.37, 1.5], [0.41, 1.2], [0.48, 0.8], [0.56, 0.36], [0.62, 0.02]];
  P(lathe(cl, 18, 0.8, TAU - 1.6), [0, 0, 0], [0, 0, 0], [1, 1, 1], { edges: false });
  // cloak hem, front edges and folds
  const ang = a => (r, y) => V3(r * Math.sin(a), y, r * Math.cos(a));
  const hem = []; for (let i = 0; i <= 30; i++) { const a = 0.8 + (TAU - 1.6) * (i / 30); hem.push(V3(0.62 * Math.sin(a), 0.02 + 0.03 * Math.sin(i * 1.3), 0.62 * Math.cos(a))); }
  poly(hem, { M });
  for (const a of [0.8, TAU - 0.8]) poly(cl.map(([r, y]) => ang(a)(r, y)), { M });
  for (const a of [2.0, 2.6, Math.PI, 3.7, 4.3]) poly(cl.map(([r, y]) => ang(a)(r * 1.01, y)), { M, fine: true });
  poly(circle(0.38, 1.45, 24), { M, fine: true });
}
function sciFigure(P, poly, M) {
  for (const s of [-1, 1]) {
    P(box(0.1, 0.07, 0.22), [s * 0.1, 0.035, 0.03]);
    P(strutGeo(V3(s * 0.1, 0.07, 0), V3(s * 0.1, 0.78, 0), 0.055, 0.065, 6));
  }
  const coat = [[0.27, 0.6], [0.25, 0.9], [0.22, 1.2], [0.21, 1.45], [0.15, 1.56]];
  P(lathe(coat, 14, 0.22, TAU - 0.44), [0, 0, 0], [0, 0, 0], [1, 1, 0.85], { edges: false });
  P(cyl(0.2, 0.17, 0.5, 8), [0, 1.25, 0], [0, 0, 0], [1, 1, 0.7]);
  for (const s of [-1, 1]) P(new THREE.SphereGeometry(0.085, 8, 6), [s * 0.21, 1.48, 0], [0, 0, 0], [1, 1, 1], { edges: false });
  const arm = (a, b, r0, r1) => P(strutGeo(a, b, r0, r1, 6));
  arm(V3(-0.23, 1.47, 0), V3(-0.27, 1.15, 0), 0.055, 0.05);
  arm(V3(-0.27, 1.15, 0), V3(-0.27, 0.88, 0.04), 0.05, 0.045);
  arm(V3(0.23, 1.47, 0), V3(0.27, 1.16, 0.03), 0.055, 0.05);
  arm(V3(0.27, 1.16, 0.03), V3(0.11, 1.17, 0.27), 0.05, 0.045);
  P(box(0.24, 0.018, 0.32), [0.04, 1.22, 0.3], [-1.0, 0, 0.15]); // tablet held to the chest
  P(cyl(0.05, 0.055, 0.1, 6), [0, 1.6, 0]);
  P(new THREE.SphereGeometry(0.115, 10, 8), [0, 1.72, 0], [0, 0, 0], [1, 1, 1], { edges: false });
  P(new THREE.SphereGeometry(0.123, 10, 6, 0, TAU, 0, Math.PI * 0.45), [0, 1.735, -0.012], [0, 0, 0], [1, 1, 1], { edges: false });
  // glasses, coat lapels, hem
  for (const s of [-1, 1]) { const g = vcircle(0.028, 12).map(p => p.add(V3(s * 0.045, 1.735, 0.112))); poly(g, { M, fine: true }); }
  poly([V3(-0.017, 1.735, 0.115), V3(0.017, 1.735, 0.115)], { M, fine: true });
  poly([V3(-0.13, 1.52, 0.1), V3(0, 1.3, 0.17), V3(0.13, 1.52, 0.1)], { M });
  const ang = a => (r, y) => V3(r * Math.sin(a), y, 0.85 * r * Math.cos(a));
  for (const a of [0.22, TAU - 0.22]) poly(coat.map(([r, y]) => ang(a)(r, y)), { M });
  const hem = []; for (let i = 0; i <= 24; i++) { const a = 0.22 + (TAU - 0.44) * (i / 24); hem.push(V3(0.27 * Math.sin(a), 0.6, 0.85 * 0.27 * Math.cos(a))); }
  poly(hem, { M });
}

// the iron mask: an original, generic forged face plate (oval, brow ridge, almond eye slits,
// a nose ridge, three breathing slots, rivets), tessellated finely and bent around a cylinder;
// returns the plate surface and its crisp outlines (rim front + back, holes, brow, nose, rivets)
function maskGeo() {
  const sh = new THREE.Shape();
  sh.moveTo(0, 0.48);
  sh.bezierCurveTo(0.22, 0.48, 0.37, 0.38, 0.37, 0.14);
  sh.bezierCurveTo(0.37, -0.1, 0.31, -0.3, 0.17, -0.42);
  sh.quadraticCurveTo(0, -0.52, -0.17, -0.42);
  sh.bezierCurveTo(-0.31, -0.3, -0.37, -0.1, -0.37, 0.14);
  sh.bezierCurveTo(-0.37, 0.38, -0.22, 0.48, 0, 0.48);
  const holes = [];
  for (const s of [-1, 1]) { const e = new THREE.Path(); e.moveTo(s * 0.3, 0.1); e.quadraticCurveTo(s * 0.18, 0.2, s * 0.05, 0.115); e.quadraticCurveTo(s * 0.18, 0.055, s * 0.3, 0.1); holes.push(e.getPoints(10)); }
  for (let k = 0; k < 3; k++) { const y = -0.2 - k * 0.06, w = 0.17 - k * 0.035; holes.push([new THREE.Vector2(-w / 2, y), new THREE.Vector2(w / 2, y), new THREE.Vector2(w / 2, y - 0.024), new THREE.Vector2(-w / 2, y - 0.024)]); }
  const rim = sh.getPoints(16);
  const inside = (x, y, poly) => { let c = false; for (let i = 0, j = poly.length - 1; i < poly.length; j = i++) { const a = poly[i], b = poly[j]; if ((a.y > y) !== (b.y > y) && x < ((b.x - a.x) * (y - a.y)) / (b.y - a.y) + a.x) c = !c; } return c; };
  const ok = (x, y) => inside(x, y, rim) && !holes.some(h => inside(x, y, h));
  const R = 0.42;
  const bend = (x, y, z = 0) => { const a = x / R; return V3((R + z) * Math.sin(a), y, (R + z) * Math.cos(a) - R - y * y * 0.35); };
  const P = [], st = 0.018;
  for (let x = -0.38; x < 0.38; x += st) for (let y = -0.53; y < 0.5; y += st) {
    const q = [[x, y], [x + st, y], [x + st, y + st], [x, y + st]];
    for (const t of [[0, 1, 2], [0, 2, 3]]) {
      const cx = (q[t[0]][0] + q[t[1]][0] + q[t[2]][0]) / 3, cy = (q[t[0]][1] + q[t[1]][1] + q[t[2]][1]) / 3;
      if (!ok(cx, cy)) continue;
      for (const i of t) { const v = bend(q[i][0], q[i][1]); P.push(v.x, v.y, v.z); }
    }
  }
  const geo = new THREE.BufferGeometry(); geo.setAttribute("position", new THREE.BufferAttribute(new Float32Array(P), 3)); geo.computeVertexNormals();
  const polys = [], fine = [];
  polys.push({ pts: rim.map(p => bend(p.x, p.y, 0.012)), closed: true });
  fine.push({ pts: rim.map(p => bend(p.x * 0.97, p.y * 0.97, -0.03)), closed: true });
  holes.forEach(h => polys.push({ pts: h.map(p => bend(p.x, p.y, 0.012)), closed: true }));
  const brow = []; for (let i = 0; i <= 24; i++) { const x = -0.33 + (i / 24) * 0.66; brow.push(bend(x, 0.215 + 0.03 * Math.cos(x * 4.5) - 0.02 * Math.abs(x) / 0.33, 0.035)); }
  polys.push({ pts: brow });
  fine.push({ pts: brow.map(p => p.clone().add(V3(0, -0.03, 0))) });
  polys.push({ pts: [bend(0, 0.17, 0.03), bend(0.022, -0.1, 0.045), bend(0, -0.13, 0.045), bend(-0.022, -0.1, 0.045), bend(0, 0.17, 0.03)] });
  sh.getSpacedPoints(16).forEach((p, i) => { if (i < 16 && Math.abs(p.y) > 0.05) fine.push({ pts: vcircle(0.012, 6).map(c => bend(p.x * 0.88 + c.x, p.y * 0.88 + c.y, 0.02)), closed: true }); });
  return { geo, lines: segsFromPolys(polys), fine: segsFromPolys(fine) };
}

// ---------------------------------------------------------------- chapters
const BUILDERS = {
  origin(c) {
    // a village on a low rise, church spire at its heart, a mountain range behind
    const v = makePart(c, "village", EMERALD, [-0.2, 0.9, 0.65]);
    const HX = -0.15, HZ = 0.6, HT = 0.3;
    const hill = peakGeo(1.85, HT, 3.1, 16, 2, 0.78);
    v.add(hill.geo, [HX, 0, HZ], [0, 0, 0], [1, 1, 1], { edges: false });
    hill.rings.forEach((rg, i) => v.poly(rg.map(p => p.clone().add(V3(HX, 0, HZ))), { closed: true, fine: i === 1 }));
    const houses = [
      [-0.95, 0.95, 0.3, 0.26, 0.36, 0.18, 0.14], [-0.6, 1.25, -0.2, 0.24, 0.32, 0.16, 0.13], [-0.15, 1.35, 0.1, 0.28, 0.34, 0.17, 0.15],
      [0.35, 1.15, 0.5, 0.24, 0.3, 0.16, 0.13], [0.7, 0.7, 1.1, 0.26, 0.34, 0.18, 0.14], [0.55, 0.22, 0.9, 0.22, 0.3, 0.15, 0.12],
      [-1.3, 0.45, 1.4, 0.24, 0.32, 0.16, 0.13], [-1.05, -0.05, 0.2, 0.26, 0.3, 0.17, 0.14], [0.18, 0.62, 0.25, 0.3, 0.38, 0.2, 0.16],
      [-0.3, 0.85, -0.15, 0.24, 0.3, 0.16, 0.13], [0.15, -0.12, 0.6, 0.24, 0.3, 0.16, 0.12], [-1.4, 0.95, 0.7, 0.22, 0.28, 0.15, 0.12],
    ];
    for (let [x, z, r, w, d, wh, rh] of houses) {
      const k = 1.55; w *= k; d *= k; wh *= k; rh *= k;
      v.add(houseGeo(w, d, wh, rh), [x, HT, z], [0, r, 0]);
      if (DETAIL > 0) { // door and window on the gable end
        const M = mtx([x, HT, z], [0, r, 0]);
        v.poly([V3(-0.03, 0, d / 2 + 0.002), V3(-0.03, 0.08, d / 2 + 0.002), V3(0.03, 0.08, d / 2 + 0.002), V3(0.03, 0, d / 2 + 0.002)], { M, fine: true });
        v.poly([V3(-0.025, wh + 0.02, d / 2 + 0.002), V3(0.025, wh + 0.02, d / 2 + 0.002), V3(0.025, wh + 0.06, d / 2 + 0.002), V3(-0.025, wh + 0.06, d / 2 + 0.002)], { M, fine: true, closed: true });
      }
    }
    // the church: nave, tower with belfry, tall spire
    const CM = mtx([-0.45, HT, 0.3], [0, 0.35, 0], 1.45);
    v.add(houseGeo(0.32, 0.62, 0.26, 0.2), [0, 0, 0], [0, 0, 0], [1, 1, 1], { M: CM });
    v.add(cyl(0.16, 0.16, 0.26, 10, 1, false), [0, 0.13, -0.31], [0, 0, 0], [1, 1, 0.6], { M: CM, edgeAngle: 30 });
    v.add(box(0.2, 0.72, 0.2), [0, 0.36, 0.38], [0, 0, 0], [1, 1, 1], { M: CM });
    v.add(box(0.24, 0.04, 0.24), [0, 0.74, 0.38], [0, 0, 0], [1, 1, 1], { M: CM });
    v.add(cone(0.15, 0.62, 4), [0, 1.07, 0.38], [0, Math.PI / 4, 0], [1, 1, 1], { M: CM });
    v.poly([V3(0, 1.38, 0.38), V3(0, 1.52, 0.38)], { M: CM });
    for (const s of [-1, 1]) v.poly(lancetLine(0.07, 0.08, 0, 0.52, s * 0.101).map(p => V3(p.x, p.y, p.z + 0.38)), { M: CM, fine: true });
    v.poly(lancetLine(0.1, 0.1, 0, 0.02, 0.312), { M: CM, fine: true });
    // pines, a well, the road into the village
    const pines = [[-1.6, 0.0], [-1.7, 0.35], [-1.55, 1.3], [-1.2, 1.55], [0.95, 1.2], [1.15, 0.85], [1.2, 0.3], [0.85, -0.25], [-1.5, -0.4], [0.5, 1.55]];
    pines.forEach(([x, z], i) => { const s = 0.8 + 0.4 * hf(i); v.add(cone(0.075 * s, 0.32 * s, 5), [x, HT * 0.6 + 0.16 * s, z], [0, i, 0]); });
    v.add(cyl(0.05, 0.05, 0.06, 10), [0.02, HT + 0.03, 0.42]);
    const road = [V3(1.5, 0.01, 2.0), V3(1.0, 0.08, 1.55), V3(0.6, HT, 0.95), V3(0.2, HT, 0.48), V3(-0.25, HT, 0.38)];
    const curve = new THREE.CatmullRomCurve3(road).getPoints(30);
    v.poly(curve.map(p => p.clone().add(V3(0.03, 0.004, 0.03))), { fine: true });
    v.poly(curve.map(p => p.clone().add(V3(-0.03, 0.004, -0.03))), { fine: true });

    const m = makePart(c, "mountains", EMERALD.clone().multiplyScalar(0.8), [0.35, 1.7, -1.75], { motes: 0.6 });
    const peaks = [[-1.75, -0.6, 0.62, 1.25, 1], [-1.05, -1.25, 0.85, 2.05, 2], [-0.1, -1.55, 1.0, 2.95, 3], [0.95, -1.35, 0.9, 2.4, 4], [1.75, -0.75, 0.7, 1.6, 5], [2.1, 0.1, 0.45, 0.9, 6], [0.45, -1.85, 0.5, 1.5, 7]];
    for (let [x, z, r, h, s] of peaks) {
      z -= 0.4; h *= 0.68;
      const pk = peakGeo(r, h, s * 1.37, 10, pick(5, 6, 7));
      m.add(pk.geo, [x, 0, z], [0, 0, 0], [1, 1, 1], { edges: false });
      pk.rings.forEach((rg, i) => m.poly(rg.map(p => p.clone().add(V3(x, 0, z))), { closed: true, fine: i < pk.rings.length - 1 }));
      pk.ridges.forEach(rd => m.poly(rd.map(p => p.clone().add(V3(x, 0, z)))));
      m.poly([pk.top[0].clone().add(V3(x, 0, z)), pk.top[0].clone().add(V3(x, 0.08, z))]);
    }
  },

  scar(c) {
    // an arcane-tech apparatus: two-tier dais, a great upright ring in a cradle, pylons with
    // coils, a counter-rotating inner ring, cables; the flare erupts from a breach in the ring
    const m = makePart(c, "machine", EMERALD, [-0.15, 1.35, -0.1]);
    m.add(cyl(1.5, 1.6, 0.12, 8), [0, 0.06, 0], [0, Math.PI / 8, 0]);
    m.add(cyl(1.12, 1.22, 0.12, 8), [0, 0.18, 0], [0, Math.PI / 8, 0]);
    m.poly(circle(0.62, 0.242, 64), { closed: true, fine: true });
    m.poly(circle(0.95, 0.242, 64), { closed: true, fine: true });
    for (let i = 0; i < 8; i++) { const a = (i / 8) * TAU; m.poly([V3(Math.cos(a) * 0.62, 0.242, Math.sin(a) * 0.62), V3(Math.cos(a) * 0.95, 0.242, Math.sin(a) * 0.95)], { fine: true }); }
    const RC = V3(-0.15, 1.5, -0.1), RY = 0.38;
    const RM = mtx([RC.x, RC.y, RC.z], [0, RY, 0]);
    m.add(annulusGeo(1.0, 0.86, 0.14, 64), [0, 0, 0], [0, 0, 0], [1, 1, 1], { M: RM });
    for (let i = 0; i < 16; i++) { const a = (i / 16) * TAU; m.add(box(0.07, 0.05, 0.2), [Math.cos(a) * 1.025, Math.sin(a) * 1.025, 0], [0, 0, a], [1, 1, 1], { M: RM }); }
    const tk = []; for (let i = 0; i < 64; i++) { const a = (i / 64) * TAU, r1 = i % 4 ? 0.9 : 0.94; tk.push({ pts: [V3(Math.cos(a) * 0.87, Math.sin(a) * 0.87, 0.072), V3(Math.cos(a) * r1, Math.sin(a) * r1, 0.072)] }); }
    const tg = segsFromPolys(tk); tg.applyMatrix4(RM); m.F.push({ g: tg, b: 0 });
    // cradle
    m.add(box(0.56, 0.3, 0.42), [0, -1.13, 0], [0, 0, 0], [1, 1, 1], { M: RM });
    for (const s of [-1, 1]) m.add(box(0.09, 0.52, 0.18), [s * 0.6, -0.8, 0], [0, 0, s * 0.68], [1, 1, 1], { M: RM });
    // pylons with coils, struts to the ring
    for (const s of [-1, 1]) {
      m.add(cyl(0.07, 0.15, 2.0, 4), [s * 1.32, -0.26, 0], [0, Math.PI / 4, 0], [1, 1, 1], { M: RM });
      m.add(new THREE.OctahedronGeometry(0.1, 0), [s * 1.32, 0.86, 0], [0, 0, 0], [1, 1.5, 1], { M: RM });
      for (let k = 0; k < 5; k++) m.poly(circle(0.2 - k * 0.012, 0, 24).map(p => p.add(V3(s * 1.32, -0.7 + k * 0.17, 0))), { M: RM, closed: true, fine: k % 2 === 1 });
      m.add(strutGeo(V3(s * 1.28, 0.45, 0), V3(s * 0.97, 0.3, 0), 0.025, 0.025, 4), [0, 0, 0], [0, 0, 0], [1, 1, 1], { M: RM });
      m.add(strutGeo(V3(s * 1.28, -0.2, 0), V3(s * 0.99, -0.12, 0), 0.025, 0.025, 4), [0, 0, 0], [0, 0, 0], [1, 1, 1], { M: RM });
    }
    // inner counter-rotating ring with ticks, a gimbal hoop, the lens at the centre
    const innerItems = [[annulusGeo(0.78, 0.74, 0.03, 48)]];
    for (let i = 0; i < 12; i++) { const a = (i / 12) * TAU; innerItems.push([box(0.03, 0.08, 0.05), [Math.cos(a) * 0.72, Math.sin(a) * 0.72, 0], [0, 0, a + Math.PI / 2]]); }
    const inner = m.add(bake(innerItems), [RC.x, RC.y, RC.z], [0, RY, 0], [1, 1, 1], { dyn: true, edgeAngle: 30 });
    m.spin.push({ obj: inner, axis: "z", speed: -0.35 });
    const hoop = m.dynLines([{ pts: vcircle(0.6, 64) }, { pts: vcircle(0.57, 64) }], [RC.x, RC.y, RC.z], [0, RY + Math.PI / 2, 0]);
    m.spin.push({ obj: hoop, axis: "y", speed: 0.5 });
    m.add(new THREE.IcosahedronGeometry(0.1, 0), [RC.x, RC.y, RC.z]);
    // cables snake across the dais; a control lectern
    for (const [a, b] of [[[-1.2, 0.25, 0.4], [-0.35, 0.25, 0.05]], [[1.1, 0.25, -0.45], [0.2, 0.25, -0.2]], [[-1.0, 0.13, -0.9], [-0.3, 0.25, -0.35]]]) {
      const cv = new THREE.CatmullRomCurve3([V3(...a), V3((a[0] + b[0]) / 2 + 0.2, 0.245, (a[2] + b[2]) / 2 + 0.25), V3(...b)]).getPoints(20);
      m.poly(cv); m.poly(cv.map(p => p.clone().add(V3(0, 0.025, 0))), { fine: true });
    }
    const LM = mtx([-1.05, 0.24, 0.95], [0, -0.5, 0]);
    m.add(cyl(0.03, 0.05, 0.52, 6), [0, 0.26, 0], [0, 0, 0], [1, 1, 1], { M: LM });
    m.add(box(0.34, 0.03, 0.22), [0, 0.55, 0.02], [0.6, 0, 0], [1, 1, 1], { M: LM });
    for (let i = 0; i < 3; i++) m.poly(circle(0.025, 0, 8).map(p => V3(p.x - 0.09 + i * 0.09, 0.565 + p.z * Math.sin(-0.6), 0.02 + p.z * Math.cos(0.6))), { M: LM, closed: true, fine: true });

    // the flare: a burst at a breach on the ring's rim
    const ba = 0.7, B = V3(Math.cos(ba) * 0.93, Math.sin(ba) * 0.93, 0.08).applyMatrix4(RM);
    const f = makePart(c, "flare", EMERALD_HOT, [B.x, B.y, B.z]);
    const core = f.add(new THREE.IcosahedronGeometry(0.15, 0), [B.x, B.y, B.z], [0, 0, 0], [1, 1, 1], { dyn: true });
    f.spin.push({ obj: core, axis: "y", speed: 1.2 });
    const out = V3(Math.cos(ba), Math.sin(ba), 0.35).applyMatrix4(new THREE.Matrix4().extractRotation(RM)).normalize();
    const spikes = [];
    for (let i = 0; i < 22; i++) {
      const rnd = V3(Math.sin(i * 2.4) * Math.cos(i * 1.3), Math.cos(i * 2.4), Math.sin(i * 2.4) * Math.sin(i * 1.3)).normalize();
      const dir = rnd.addScaledVector(out, 0.9).normalize();
      const len = 0.25 + hf(i * 3.3) * 0.6;
      const g = cone(0.028, len, 3); g.translate(0, len / 2 + 0.17, 0);
      g.applyQuaternion(new THREE.Quaternion().setFromUnitVectors(V3(0, 1, 0), dir));
      spikes.push([g, [B.x, B.y, B.z]]);
    }
    f.add(bake(spikes), [0, 0, 0], [0, 0, 0], [1, 1, 1], { edgeAngle: 20 });
    const shock = f.dynLines([{ pts: vcircle(0.34, 40) }, { pts: vcircle(0.52, 48) }], [B.x, B.y, B.z], [0.4, RY + 0.9, 0]);
    f.spin.push({ obj: shock, axis: "z", speed: 0.8 });
    // jagged fractures from the breach across the ring and into the core
    for (let k = 0; k < 4; k++) {
      const pts = []; let p = V3(Math.cos(ba) * 0.93, Math.sin(ba) * 0.93, 0.075);
      const tgt = k === 0 ? V3(0, 0, 0.075) : V3(Math.cos(ba + (k - 2) * 0.6) * 0.5, Math.sin(ba + (k - 2) * 0.6) * 0.5, 0.075);
      for (let i = 0; i <= 7; i++) { pts.push(p.clone()); p = p.clone().lerp(tgt, 1 / (8 - i)).add(V3((hf(k * 17 + i) - 0.5) * 0.12, (hf(k * 31 + i) - 0.5) * 0.12, 0)); }
      f.poly(pts, { M: RM, fine: k > 1 });
    }
    // flung debris
    const deb = [];
    for (let i = 0; i < 9; i++) {
      const d = V3(hf(i * 5.1) - 0.5, hf(i * 7.3) - 0.5, hf(i * 9.7) - 0.5).multiplyScalar(0.9).add(out).normalize();
      const p = B.clone().addScaledVector(d, 0.55 + hf(i * 2.2) * 0.6);
      deb.push([new THREE.TetrahedronGeometry(0.04 + hf(i) * 0.04), [p.x, p.y, p.z], [i, i * 2, 0]]);
    }
    f.add(bake(deb));
  },

  mask(c) {
    // a monastery forge: anvil on a stump, hearth with arched mouth, hood and chimney,
    // bellows, quench trough; the iron mask rests on the anvil
    const fp = makePart(c, "forge", EMERALD, [1.05, 0.8, -0.6]);
    const AX = -0.32, AZ = 0.3;
    fp.add(cyl(0.3, 0.36, 0.45, 9), [AX, 0.225, AZ]);
    fp.poly(circle(0.2, 0.452, 18, AX, AZ), { closed: true, fine: true });
    const an = new THREE.Shape();
    [[-0.3, 0], [0.3, 0], [0.22, 0.07], [0.13, 0.1], [0.13, 0.22], [0.26, 0.27], [0.3, 0.36], [0.3, 0.42], [-0.22, 0.42], [-0.3, 0.4], [-0.42, 0.37], [-0.58, 0.33], [-0.4, 0.29], [-0.24, 0.25], [-0.13, 0.22], [-0.13, 0.1], [-0.22, 0.07]]
      .forEach(([x, y], i) => (i ? an.lineTo(x, y) : an.moveTo(x, y)));
    const ag = new THREE.ExtrudeGeometry(an, { depth: 0.24, bevelEnabled: false }); ag.translate(0, 0, -0.12);
    fp.add(ag, [AX, 0.45, AZ], [0, 0.3, 0]);
    // hammer leaning on the stump
    fp.add(strutGeo(V3(AX + 0.5, 0.0, AZ + 0.25), V3(AX + 0.33, 0.48, AZ + 0.12), 0.018, 0.022, 6));
    fp.add(box(0.16, 0.07, 0.07), [AX + 0.33, 0.5, AZ + 0.12], [0, 0.6, 0.35]);
    // hearth
    const HM = mtx([1.1, 0, -0.65], [0, -0.3, 0]);
    const hs = new THREE.Shape();
    const hole = lancetPts(0.42, 8);
    hs.moveTo(-0.5, 0); hs.lineTo(-0.21, 0); hs.lineTo(-0.21, 0.3);
    hole.forEach(([x, y]) => hs.lineTo(x, y + 0.3)); hs.lineTo(0.21, 0.3); hs.lineTo(0.21, 0);
    hs.lineTo(0.5, 0); hs.lineTo(0.5, 0.74); hs.lineTo(-0.5, 0.74); hs.closePath();
    const hg = new THREE.ExtrudeGeometry(hs, { depth: 0.72, bevelEnabled: false }); hg.translate(0, 0, -0.36);
    fp.add(hg, [0, 0, 0], [0, 0, 0], [1, 1, 1], { M: HM });
    fp.add(box(1.12, 0.06, 0.82), [0, 0.77, 0], [0, 0, 0], [1, 1, 1], { M: HM });
    fp.add(cyl(0.17, 0.56, 0.5, 4), [0, 1.05, 0], [0, Math.PI / 4, 0], [1, 1, 1], { M: HM });
    fp.add(box(0.3, 1.2, 0.3), [0, 1.9, 0], [0, 0, 0], [1, 1, 1], { M: HM });
    fp.add(box(0.38, 0.06, 0.38), [0, 2.52, 0], [0, 0, 0], [1, 1, 1], { M: HM });
    for (let k = 0; k < 4; k++) fp.poly([V3(-0.5, 0.15 + k * 0.17, 0.362), V3(-0.21, 0.15 + k * 0.17, 0.362)], { M: HM, fine: true });
    for (let k = 0; k < 4; k++) fp.poly([V3(0.21, 0.15 + k * 0.17, 0.362), V3(0.5, 0.15 + k * 0.17, 0.362)], { M: HM, fine: true });
    // fire in the mouth
    const fl = [];
    for (let i = 0; i < 6; i++) { const h = 0.16 + hf(i * 4.1) * 0.2; fl.push([cone(0.045 + hf(i) * 0.03, h, 4), [-0.13 + i * 0.052, 0.06 + h / 2, 0.1 + (i % 2) * 0.08], [0, i, (hf(i * 2) - 0.5) * 0.4]]); }
    for (let i = 0; i < 5; i++) fl.push([new THREE.TetrahedronGeometry(0.045), [-0.14 + i * 0.07, 0.04, 0.2], [i, i, 0]]);
    fp.add(bake(fl), [0, 0, 0], [0, 0, 0], [1, 1, 1], { M: HM, edgeAngle: 20 });
    // bellows (side) and tongs
    const bs = new THREE.Shape(); bs.moveTo(0, 0.1); bs.quadraticCurveTo(0.24, 0.16, 0.42, 0.03); bs.lineTo(0.5, 0.015); bs.lineTo(0.5, -0.015); bs.lineTo(0.42, -0.03); bs.quadraticCurveTo(0.24, -0.16, 0, -0.1); bs.closePath();
    const bg = new THREE.ExtrudeGeometry(bs, { depth: 0.22, bevelEnabled: false, curveSegments: 6 }); bg.translate(0, 0, -0.11);
    fp.add(bg, [0.95, 0.42, 0.05], [0, Math.PI, 0.15], [1, 1, 1], { M: HM });
    fp.poly([V3(-0.62, 0.02, 0.3), V3(-0.54, 0.6, 0.32)], { M: HM }); fp.poly([V3(-0.58, 0.02, 0.36), V3(-0.54, 0.6, 0.32)], { M: HM });
    // quench trough
    fp.add(box(0.62, 0.2, 0.3), [0.95, 0.1, 0.55], [0, -0.3, 0]);
    for (let k = 0; k < 4; k++) fp.poly([V3(-0.27, 0.17, -0.1 + k * 0.067), V3(0.27, 0.17, -0.1 + k * 0.067)], { M: mtx([0.95, 0, 0.55], [0, -0.3, 0]), fine: true });

    // the mask, swaying gently on the anvil face, pre-turned toward the viewer
    const mk = makePart(c, "mask", EMERALD, [AX, 1.55, AZ + 0.05]);
    const MG = maskGeo();
    const mask = mk.add(MG.geo, [AX, 1.55, AZ + 0.05], [0, 0.35, 0], 1.3, { dyn: true, edges: false, pre: [0, -0.55, 0] });
    const mb = mask.userData.bone;
    mk.L.push({ g: MG.lines, b: mb }); mk.F.push({ g: MG.fine, b: mb });
    if (DETAIL > 0) mk.P.push({ g: sampleMotes(MG.geo, pick(0, 120, 260)), b: mb });
    mk.spin.push({ obj: mask, axis: "y", speed: 0.18, sway: true });
    mk.add(cyl(0.3, 0.3, 0.012, 24), [AX, 0.885, AZ], [0, 0, 0], [1, 1, 0.55], { edges: false });
    mk.poly(circle(0.3, 0.89, 32, 0, 0).map(p => V3(AX + p.x, p.y, AZ + p.z * 0.55)), { closed: true });
    for (let k = 0; k < 3; k++) mk.poly([0, 1, 2, 3, 4, 5].map(i => V3(AX - 0.15 + k * 0.15 + Math.sin(i * 1.7 + k) * 0.02, 2.28 + i * 0.07, AZ - 0.05)), { fine: true });
  },

  latveria(c) {
    // a castle on a crag: walls with merlons, round corner towers, keep and tall main tower;
    // the gate: gatehouse with portcullis and flanking towers, a road winding down the crag
    const k = makePart(c, "castle", EMERALD, [0, 1.75, -0.45]);
    const crag = peakGeo(1.9, 0.9, 11.3, 13, pick(4, 5, 6), 0.68);
    k.add(crag.geo, [0, 0, -0.25], [0, 0, 0], [1, 1, 1], { edges: false });
    crag.rings.forEach((rg, i) => k.poly(rg.map(p => p.clone().add(V3(0, 0, -0.25))), { closed: true, fine: i > 0 && i < crag.rings.length - 1 }));
    crag.ridges.forEach(rd => k.poly(rd.map(p => p.clone().add(V3(0, 0, -0.25))), { fine: true }));
    const T = 0.9, CZ = -0.3, HX = 0.82, HZ = 0.62;
    const merl = (x0, z0, x1, z1, y) => { const n = Math.max(2, Math.round(Math.hypot(x1 - x0, z1 - z0) / 0.14)); for (let i = 0; i <= n; i += 1) { if (i % 2) continue; const t = i / n; k.add(box(0.07, 0.08, 0.07), [x0 + (x1 - x0) * t, y, z0 + (z1 - z0) * t]); } };
    k.add(box(2 * HX, 0.4, 0.08), [0, T + 0.2, CZ - HZ]); merl(-HX, CZ - HZ, HX, CZ - HZ, T + 0.44);
    for (const s of [-1, 1]) { k.add(box(0.08, 0.4, 2 * HZ), [s * HX, T + 0.2, CZ]); merl(s * HX, CZ - HZ, s * HX, CZ + HZ, T + 0.44); }
    for (const s of [-1, 1]) { k.add(box(0.55, 0.4, 0.08), [s * 0.545, T + 0.2, CZ + HZ]); merl(s * 0.27, CZ + HZ, s * HX, CZ + HZ, T + 0.44); }
    for (const [x, z] of [[-HX, CZ - HZ], [HX, CZ - HZ], [-HX, CZ + HZ], [HX, CZ + HZ]]) {
      k.add(cyl(0.15, 0.17, 0.75, 10), [x, T + 0.375, z], [0, 0, 0], [1, 1, 1], { edgeAngle: 40 });
      k.add(cone(0.2, 0.4, 10), [x, T + 0.95, z], [0, 0, 0], [1, 1, 1], { edgeAngle: 40 });
      k.poly([V3(x, T + 1.15, z), V3(x, T + 1.28, z)]);
    }
    k.add(box(0.7, 0.9, 0.55), [-0.05, T + 0.45, -0.45]);
    merl(-0.4, -0.175, 0.3, -0.175, T + 0.94);
    k.add(cyl(0.19, 0.21, 0.72, 8), [0.12, T + 0.9 + 0.36, -0.5]);
    k.add(cone(0.25, 0.62, 8), [0.12, T + 1.62 + 0.31, -0.5]);
    k.poly([V3(0.12, T + 2.24, -0.5), V3(0.12, T + 2.38, -0.5)]);
    k.add(cyl(0.1, 0.11, 0.48, 8), [-0.3, T + 0.9 + 0.24, -0.36]);
    k.add(cone(0.14, 0.36, 8), [-0.3, T + 1.38 + 0.18, -0.36]);
    k.add(houseGeo(0.5, 0.34, 0.3, 0.18), [0.48, T, -0.6], [0, Math.PI / 2, 0]);
    for (const x of [-0.27, -0.05, 0.17]) k.poly(lancetLine(0.07, 0.1, x, T + 0.5, -0.172), { fine: true });
    for (let i = 0; i < 3; i++) k.poly(lancetLine(0.05, 0.08, 0.12 + Math.sin(i * 2.1) * 0.13, T + 1.15, -0.5 + Math.cos(i * 2.1) * 0.13 + 0.07), { fine: true });

    const g = makePart(c, "gate", EMERALD, [0, 1.25, 0.42]);
    const GZ = CZ + HZ, gs = new THREE.Shape(), arch = lancetPts(0.26, 8);
    gs.moveTo(-0.3, 0); gs.lineTo(-0.13, 0); gs.lineTo(-0.13, 0.22);
    arch.forEach(([x, y]) => gs.lineTo(x, y + 0.22)); gs.lineTo(0.13, 0.22); gs.lineTo(0.13, 0);
    gs.lineTo(0.3, 0); gs.lineTo(0.3, 0.62); gs.lineTo(-0.3, 0.62); gs.closePath();
    const gg = new THREE.ExtrudeGeometry(gs, { depth: 0.3, bevelEnabled: false }); gg.translate(0, 0, -0.15);
    g.add(gg, [0, T, GZ]);
    for (let i = 0; i < 5; i++) g.add(box(0.07, 0.08, 0.07), [-0.26 + i * 0.13, T + 0.66, GZ + 0.11]);
    for (const s of [-1, 1]) {
      g.add(cyl(0.11, 0.12, 0.8, 10), [s * 0.37, T + 0.4, GZ + 0.04], [0, 0, 0], [1, 1, 1], { edgeAngle: 40 });
      g.add(cone(0.15, 0.34, 10), [s * 0.37, T + 0.97, GZ + 0.04], [0, 0, 0], [1, 1, 1], { edgeAngle: 40 });
    }
    for (let i = 0; i < 5; i++) g.poly([V3(-0.1 + i * 0.05, T, GZ + 0.16), V3(-0.1 + i * 0.05, T + 0.3, GZ + 0.16)]);
    for (let i = 1; i < 4; i++) g.poly([V3(-0.13, T + i * 0.08, GZ + 0.16), V3(0.13, T + i * 0.08, GZ + 0.16)], { fine: true });
    g.add(box(0.26, 0.03, 0.36), [0, T + 0.01, GZ + 0.33], [0.12, 0, 0]);
    const road = new THREE.CatmullRomCurve3([V3(0, T + 0.01, GZ + 0.5), V3(0.15, T, 1.0), V3(0.85, 0.66, 1.15), V3(1.25, 0.45, 0.9), V3(0.75, 0.3, 1.45), V3(0.0, 0.12, 1.7), V3(-0.55, 0.01, 2.1)]).getPoints(48);
    const side = (d) => road.map((p, i) => { const q = road[Math.min(i + 1, road.length - 1)], r = road[Math.max(i - 1, 0)]; const t = V3(q.x - r.x, 0, q.z - r.z).normalize(); return V3(p.x - t.z * d, p.y + 0.01, p.z + t.x * d); });
    g.poly(side(0.045)); g.poly(side(-0.045));
    for (let i = 2; i < road.length; i += 4) { const a = side(0.045)[i], b = side(-0.045)[i]; g.poly([a, b], { fine: true }); }
  },

  rival(c) {
    // two figures face each other: Doom (hooded, cloaked, armoured, arm raised) and a plain
    // scientist in a coat with a tablet; interference crackles in the gap between them
    const d = makePart(c, "doom", EMERALD, [-1.1, 1.7, 0.05]);
    const DM = mtx([-1.1, 0.08, 0.05], [0, Math.PI / 2 - 0.5, 0], 1.4);
    d.add(cyl(0.6, 0.66, 0.08, 24), [-1.1, 0.04, 0.05]);
    d.poly(circle(0.5, 0.085, 48, -1.1, 0.05), { closed: true, fine: true });
    doomFigure((g, p, r, s, o = {}) => d.add(g, p, r, s, { ...o, M: DM }), d.poly, DM);
    const r = makePart(c, "rival", PALE, [1.15, 1.6, 0.05]);
    const SM = mtx([1.15, 0.08, 0.05], [0, -Math.PI / 2 + 0.5, 0], 1.38);
    r.add(cyl(0.6, 0.66, 0.08, 24), [1.15, 0.04, 0.05]);
    r.poly(circle(0.5, 0.085, 48, 1.15, 0.05), { closed: true, fine: true });
    sciFigure((g, p, rr, s, o = {}) => r.add(g, p, rr, s, { ...o, M: SM }), r.poly, SM);
    const t = makePart(c, "_tension", EMERALD, [0, 1.5, 0], { motes: 0 });
    for (let k = 0; k < 4; k++) {
      const pts = [];
      for (let i = 0; i <= 40; i++) { const x = -0.08 + (i / 40) * 0.6; pts.push(V3(x, 1.75 + Math.sin(x * 9 + k * 1.7) * 0.05 * (1 + k * 0.4) + (k - 1.5) * 0.05, 0.05 + (k - 1.5) * 0.04)); }
      t.poly(pts.filter(p => Math.abs(p.x - 0.22) > 0.06 + k * 0.02), { fine: k > 1 });
    }
    for (let i = 0; i < 14; i++) { const z = -1.3 + i * 0.2; t.poly([V3(0.02, 0.012, z), V3(0.02, 0.012, z + 0.11)], { fine: true }); }
  },

  multiverse(c) {
    // a ring of gothic portals, each holding a world, around a crowned spire
    const r = makePart(c, "ring", EMERALD, [0, 1.35, 0]);
    const w = makePart(c, "worlds", EMERALD_HOT, [1.4, 1.0, 1.0]);
    const RY = 0.5, RR = 1.85, N = 7;
    const fi = [[annulusGeo(2.05, 1.93, 0.04, 96), [0, 0, 0], [-Math.PI / 2, 0, 0]]];
    for (let i = 0; i < 48; i++) { const a = (i / 48) * TAU; fi.push([box(0.02, 0.02, i % 4 ? 0.07 : 0.14), [Math.cos(a) * 2.12, 0, Math.sin(a) * 2.12], [0, -a + Math.PI / 2, 0]]); }
    const floorRing = r.add(bake(fi), [0, RY - 0.02, 0], [0, 0, 0], [1, 1, 1], { dyn: true, edgeAngle: 30 });
    r.spin.push({ obj: floorRing, axis: "y", speed: 0.06 });
    const outer = lancetShape(0.62, 0.5);
    const inPts = [[-0.24, 0.05], [-0.24, 0.55], ...lancetPts(0.48, 12).map(([x, y]) => [x, y + 0.55]), [0.24, 0.55], [0.24, 0.05]];
    const holeP = new THREE.Path(); inPts.forEach(([x, y], i) => (i ? holeP.lineTo(x, y) : holeP.moveTo(x, y))); holeP.closePath();
    outer.holes.push(holeP);
    const frameGeo = new THREE.ExtrudeGeometry(outer, { depth: 0.05, bevelEnabled: false }); frameGeo.translate(0, 0, -0.025);
    const inShape = new THREE.Shape(); inPts.forEach(([x, y], i) => (i ? inShape.lineTo(x, y) : inShape.moveTo(x, y))); inShape.closePath();
    let best = -1e9, bestP = null;
    for (let i = 0; i < N; i++) {
      const a = (i / N) * TAU + 0.35, px = Math.cos(a) * RR, pz = Math.sin(a) * RR;
      const M = mtx([px, RY, pz], [0, Math.atan2(-px, -pz), 0]);
      r.add(frameGeo.clone(), [0, 0, 0], [0, 0, 0], [1, 1, 1], { M });
      r.add(new THREE.ShapeGeometry(inShape), [0, 0, 0], [0, 0, 0], [1, 1, 1], { M, edges: false });
      const sp = []; for (let k = 0; k <= 40; k++) { const t = k / 40, ang = t * 14, rr = 0.2 * t; sp.push(V3(Math.cos(ang) * rr, 0.5 + Math.sin(ang) * rr * 1.2, 0.01)); }
      r.poly(sp, { M, fine: true });
      r.poly([V3(0, 0.5 + 0.537, 0).applyMatrix4(M), V3(0, 2.25, 0)], { fine: true });
      // the world inside the portal
      const cpos = V3(0, 0.5, 0.06).applyMatrix4(M), rad = 0.13 + hf(i * 3.7) * 0.06;
      const hold = w.add(new THREE.IcosahedronGeometry(rad, 2), [cpos.x, cpos.y, cpos.z], [0.3 * (i % 3), 0, 0.2], [1, 1, 1], { dyn: true, edges: false });
      const lat = [{ pts: circle(rad * 1.01, 0, 32) }, { pts: circle(rad * 0.87, rad * 0.5, 28) }, { pts: circle(rad * 0.87, -rad * 0.5, 28) }];
      for (let q = 0; q < 3; q++) lat.push({ pts: vcircle(rad * 1.01, 32).map(p => p.applyAxisAngle(V3(0, 1, 0), (q / 3) * Math.PI)) });
      if (i % 3 === 1) lat.push({ pts: circle(rad * 1.6, 0, 40).map(p => p.applyAxisAngle(V3(1, 0, 0), 0.4)) }, { pts: circle(rad * 1.75, 0, 40).map(p => p.applyAxisAngle(V3(1, 0, 0), 0.4)) });
      if (i % 3 === 2) { const moon = vcircle(0.03, 10).map(p => p.add(V3(rad * 1.6, 0, 0))); lat.push({ pts: moon }, { pts: circle(rad * 1.6, 0, 36) }); }
      (i % 3 ? w.F : w.L).push({ g: segsFromPolys(lat), b: hold.userData.bone });
      w.spin.push({ obj: hold, axis: "y", speed: 0.3 + hf(i) * 0.4 });
      const score = px + pz * 0.8;
      if (score > best) { best = score; bestP = cpos; }
    }
    w.anchor.copy(bestP);
    // the crowned spire at the centre: one will rule
    r.add(cyl(0.02, 0.13, 1.8, 4), [0, RY + 0.9, 0], [0, Math.PI / 4, 0]);
    r.add(cyl(0.2, 0.24, 0.06, 6), [0, RY + 0.03, 0]);
    const crown = [];
    for (let i = 0; i < 6; i++) { const a = (i / 6) * TAU; crown.push([cone(0.03, 0.34, 3), [Math.cos(a) * 0.12, 2.3, Math.sin(a) * 0.12], [Math.sin(a) * 0.35, 0, -Math.cos(a) * 0.35]]); }
    r.add(bake(crown), [0, 0, 0], [0, 0, 0], [1, 1, 1], { edgeAngle: 20 });
    r.poly(circle(0.15, 2.2, 24), { closed: true });
    const sig = r.add(new THREE.OctahedronGeometry(0.13, 0), [0, 2.78, 0], [0, 0, 0], [1, 1.6, 1], { dyn: true });
    r.spin.push({ obj: sig, axis: "y", speed: 0.6 });
    for (const [t, sp] of [[0.35, 0.05], [-0.5, -0.04]]) {
      const o = r.dynLines([{ pts: circle(2.22, 0, 96) }], [0, 1.4, 0], [t, 0, 0.15], { fine: true });
      r.spin.push({ obj: o, axis: "y", speed: sp });
    }
  },
};

export function createChapters(root, CHAPTERS, pr, y0 = 0) {
  const chapters = {};
  for (const ch of CHAPTERS) {
    const c = { id: ch.id, group: new THREE.Group(), parts: {}, bones: [null], U: makeChapterUniforms(y0, 3.4), pr };
    c.group.visible = false;
    root.add(c.group);
    addBase(c);
    BUILDERS[ch.id]?.(c);
    finishChapter(c);
    // the scan plane that rides the construction front
    const scanU = { uTime: G.uTime, uGlitch: G.uGlitch, uBuild: c.U.uBuild, uY0: c.U.uY0, uH: c.U.uH, uDis: c.U.uDis, uDisP: c.U.uDisP, uFront0: c.U.uFront0, uOpacity: c.U.uOpacity, uColor: { value: EMERALD.clone() }, uRad: { value: 2.45 } };
    const sg = new THREE.RingGeometry(0.2, 2.45, 96, 1); sg.rotateX(-Math.PI / 2);
    const scan = new THREE.Mesh(sg, new THREE.ShaderMaterial({ uniforms: scanU, vertexShader: SCAN_V, fragmentShader: SCAN_F, ...ADD, side: THREE.DoubleSide }));
    scan.frustumCulled = false; scan.renderOrder = 1;
    c.group.add(scan);
    c.draws.scan = scan;
    // drawn only while it can show something: hidden once fully dissolved or faded out (map on),
    // the scan plane only while building. Hidden = visible false on every draw, not just faded.
    const U = c.U;
    const vis = bindVisibility(c.group, () => U.uOpacity.value > 0.001 && !(U.uDis.value > 0.5 && U.uDisP.value >= 0.999));
    U._watch = () => { setOwn(scan, U.uDis.value < 0.5 && U.uBuild.value < 0.999); vis.refresh(); };
    U._watch();
    chapters[ch.id] = c;
  }
  // runtime drop to low quality: keep a quarter of the motes (built geometry stays); idempotent
  Object.defineProperty(chapters, "setLow", {
    enumerable: false,
    value() {
      if (chapters._low) return;
      Object.defineProperty(chapters, "_low", { enumerable: false, value: true });
      DETAIL = 0;
      for (const id in chapters) chapters[id].group.traverse(o => { if (o.isPoints) o.geometry.setDrawRange(0, Math.ceil(o.geometry.getAttribute("position").count * 0.25)); });
    },
  });
  return chapters;
}

// ---------------------------------------------------------------- visibility upkeep
// Make `root.visible` drive every draw object under it (and an optional extra condition), so a
// hidden hologram leaves nothing flagged visible: renderer, compile pass and counters agree.
// A draw object can opt out for itself with setOwn(obj, false). Leaves are listed at bind time;
// userData.selfVis = true leaves an object alone (it manages its own visibility).
export function setOwn(o, on) {
  if (o.userData.own === !!on) return;
  o.userData.own = !!on;
  const r = o.userData.visRoot; if (r) r.userData.refreshVis(true);
}
export function bindVisibility(root, cond = null) {
  let on = root.visible, last = null;
  const leaves = [];
  root.traverse(o => { if (o !== root && !o.userData.selfVis && (o.isMesh || o.isLine || o.isPoints || o.isSprite)) { leaves.push(o); o.userData.visRoot = root; } });
  const apply = (force) => {
    const eff = on && (!cond || cond());
    if (eff === last && !force) return;
    last = eff;
    for (const o of leaves) o.visible = eff && o.userData.own !== false;
  };
  Object.defineProperty(root, "visible", { configurable: true, enumerable: true, get: () => on, set: (v) => { on = !!v; apply(true); } });
  root.userData.refreshVis = apply;
  apply(true);
  return { refresh: () => apply(false), leaves };
}

// ---------------------------------------------------------------- terrain map
const TERR_V = `
uniform float uRise, uTime, uGlitch;
attribute float aIn;
varying vec3 vL; varying vec3 vW; varying vec3 vN; varying float vH; varying float vIn;
void main(){
  vec3 p = position; p.y *= uRise;
  vL = p; vH = position.y; vIn = aIn;
  vec4 w = modelMatrix * vec4(p, 1.0);
  float row = floor(w.y * 9.0 + floor(uTime * 18.0));
  w.x += uGlitch * step(0.55, fract(sin(row) * 43758.5453)) * (fract(sin(row * 1.7) * 43758.5453) - 0.5) * 0.9;
  vW = w.xyz; vN = normalize(mat3(modelMatrix) * normal);
  gl_Position = projectionMatrix * viewMatrix * w;
}`;
const TERR_F = `
uniform vec3 uColor; uniform float uBuild, uTime, uR, uOpacity;
varying vec3 vL; varying vec3 vW; varying vec3 vN; varying float vH; varying float vIn;
float lineAA(float v, float w){ float f = abs(fract(v) - 0.5); float d = fwidth(v); return smoothstep(0.5 - d * w, 0.5, f); }
void main(){
  float r = length(vL.xz) / uR;
  float front = uBuild * 1.1;
  if (r > min(front, 1.0)) discard;
  float edge = smoothstep(0.035, 0.0, front - r) * step(uBuild, 0.999);
  float minor = lineAA(vH * 12.0, 1.1);
  float major = lineAA(vH * 2.4, 1.5);
  float grid = max(lineAA(vL.x * 1.5, 0.8), lineAA(vL.z * 1.5, 0.8));
  vec3 N = normalize(vN);
  float shade = clamp(dot(N, normalize(vec3(-0.45, 0.75, -0.35))), 0.0, 1.0);
  vec3 V = normalize(cameraPosition - vW);
  float fr = pow(1.0 - abs(dot(N, V)), 3.0);
  float ang = atan(vL.z, vL.x) / 6.2831853;
  float sweep = pow(fract(ang - uTime * 0.07), 10.0) * 0.12;
  float inn = vIn;
  float fill = 0.018 + shade * shade * 0.07 + vH * 0.05 + fr * 0.03;
  float lines = minor * 0.24 + major * 0.5;
  float a = fill * (0.35 + 0.65 * inn) + lines * (0.18 + 0.82 * inn) + grid * 0.045 * (1.0 - inn * 0.6) + sweep * inn;
  a *= 1.0 - smoothstep(0.9, 1.0, r) * 0.85;
  vec3 col = mix(uColor * vec3(0.5, 0.72, 0.85), uColor * (0.7 + vH * 0.5), inn);
  gl_FragColor = vec4(col * a * uOpacity * 0.6 + vec3(0.7, 1.0, 0.85) * edge * 0.7, 1.0);
}`;
// lines and ribbons draped on the terrain (border, river, roads, bezel). Merged per primitive type:
// colour, lift, glint, dash and flow ride on vertex attributes (aC, aE), aDF = follows the
// draw-on uniform (1) or is always fully drawn (0).
const DRAPE_V = `
uniform float uRise, uWallH;
attribute float aD; attribute float aS; attribute float aV; attribute vec3 aC; attribute vec4 aE; attribute float aDF;
varying float vD; varying float vS; varying float vV; varying vec3 vL; varying vec3 vC; varying vec4 vE; varying float vDF;
void main(){
  vec3 p = position; p.y = p.y * uRise + aE.x + aV * uWallH;
  vL = p; vD = aD; vS = aS; vV = aV; vC = aC; vE = aE; vDF = aDF;
  gl_Position = projectionMatrix * modelViewMatrix * vec4(p, 1.0);
}`;
const DRAPE_F = `
uniform float uA, uBuild, uR, uDraw, uTime;
varying float vD; varying float vS; varying float vV; varying vec3 vL; varying vec3 vC; varying vec4 vE; varying float vDF;
void main(){
  if (length(vL.xz) / uR > uBuild * 1.1) discard;
  float draw = vDF > 0.5 ? uDraw : 1.0;
  if (vD > draw) discard;
  float a = uA * (1.0 - vV);
  if (vE.z > 0.0) a *= step(0.42, fract(vS * vE.z - uTime * vE.w));
  float head = smoothstep(0.06, 0.0, draw - vD) * step(draw, 0.999);
  float glint = vE.y * pow(1.0 - abs(fract(vS * 0.35 - uTime * 0.25) - 0.5) * 2.0, 24.0);
  gl_FragColor = vec4(vC * (a + head * 1.5 + glint * uA), 1.0);
}`;
// map markers, all three in one mesh + one line set: a beam rises, a diamond drops onto it, rings
// pulse; per-marker state comes from uniform arrays (aM = marker, aK = which piece)
const MARK_V = `
uniform float uS[3]; uniform float uE[3]; uniform float uLY[3]; uniform float uRA[3]; uniform float uR2S[3]; uniform float uR2A[3]; uniform float uT;
attribute float aM; attribute float aK; attribute vec2 aUV; attribute vec3 aC; attribute vec3 aO;
varying vec3 vC; varying float vA; varying float vK; varying vec2 vUV;
vec3 rotY(vec3 p, float a){ float c = cos(a), s = sin(a); return vec3(c * p.x + s * p.z, p.y, -s * p.x + c * p.z); }
void main(){
  int m = int(aM + 0.5); float s = uS[m], e = uE[m];
  vec3 p = position; float a = s;
  if (aK < 0.5) p.y *= max(0.001, e);
  else if (aK < 1.5) a = uRA[m];
  else if (aK < 2.5) { p.xz *= uR2S[m]; a = uR2A[m]; }
  else if (aK < 4.5) { p = rotY(p, uT * 1.5); p.y += 0.55 + (1.0 - e) * 0.6; if (aK > 3.5) a = s * 0.8; }
  else { p = rotY(p, -uT * 0.5); p.y += 0.42; }
  vC = aC; vA = a; vK = aK; vUV = aUV;
  gl_Position = a > 0.0005 ? projectionMatrix * modelViewMatrix * vec4(p + aO + vec3(0.0, uLY[m], 0.0), 1.0) : vec4(2.0, 2.0, 2.0, 1.0);
}`;
const MARK_F = `
uniform float uTime;
varying vec3 vC; varying float vA; varying float vK; varying vec2 vUV;
void main(){
  float a = vA;
  if (vK < 0.5) a *= pow(1.0 - vUV.y, 1.5) * (0.75 + 0.25 * sin(vUV.y * 30.0 - uTime * 6.0));
  else if (vK > 2.5 && vK < 3.5 && !gl_FrontFacing) discard;
  gl_FragColor = vec4(vC * a, 1.0);
}`;

function hash(x, y) { const s = Math.sin(x * 127.1 + y * 311.7) * 43758.5453; return s - Math.floor(s); }
function vnoise(x, y) {
  const xi = Math.floor(x), yi = Math.floor(y), xf = x - xi, yf = y - yi;
  const u = xf * xf * (3 - 2 * xf), v = yf * yf * (3 - 2 * yf);
  const a = hash(xi, yi), b = hash(xi + 1, yi), c = hash(xi, yi + 1), d = hash(xi + 1, yi + 1);
  return a + (b - a) * u + (c - a) * v + (a - b - c + d) * u * v;
}
function fbm(x, y, o = 5) { let s = 0, a = 0.5, f = 1; for (let i = 0; i < o; i++) { s += a * vnoise(x * f, y * f); f *= 2.03; a *= 0.5; } return s; }

export function terrainHeight(x, z) {
  const r = Math.hypot(x, z);
  const mask = Math.max(0, Math.min(1, (3.35 - r) / 0.8));
  const north = Math.max(0, Math.min(1, (-z + 0.4) / 2.2));
  const ridge = 1 - Math.abs(fbm(x * 0.7 + 3, z * 0.7 - 1, 4) * 2 - 1);
  let h = 0.12 + fbm(x * 0.9, z * 0.9) * 0.25 + north * (ridge * ridge * 1.25 + fbm(x * 1.6, z * 1.6) * 0.35);
  const castle = Math.exp(-((x + 0.8) ** 2 + (z + 1.55) ** 2) / 0.12) * 0.5; // the crag
  const valley = Math.exp(-((x - 0.4) ** 2 + (z - 0.25) ** 2) / 0.9) * 0.22;
  h = h + castle - valley;
  return Math.max(0.02, h) * mask;
}

// the national border: an irregular outline, radius by angle (atan2(z, x))
function borderR(a) { return 2.58 + 0.24 * Math.sin(a * 3 + 0.6) + 0.13 * Math.sin(a * 5 + 2.1) + 0.07 * Math.sin(a * 9 + 0.4); }

function drapeGeo(rows, total) {
  // rows: [{x, h, z, s, v}] in order (line strip) -> geometry with aD (0..1), aS, aV
  const P = new Float32Array(rows.length * 3), D = new Float32Array(rows.length), S = new Float32Array(rows.length), Vv = new Float32Array(rows.length);
  rows.forEach((q, i) => { P[i * 3] = q.x; P[i * 3 + 1] = q.h; P[i * 3 + 2] = q.z; S[i] = q.s; D[i] = q.s / total; Vv[i] = q.v || 0; });
  const g = new THREE.BufferGeometry();
  g.setAttribute("position", new THREE.BufferAttribute(P, 3)); g.setAttribute("aD", new THREE.BufferAttribute(D, 1));
  g.setAttribute("aS", new THREE.BufferAttribute(S, 1)); g.setAttribute("aV", new THREE.BufferAttribute(Vv, 1));
  return g;
}
function pathRows(pts2) { let s = 0; return pts2.map(([x, z], i) => { if (i) s += Math.hypot(x - pts2[i - 1][0], z - pts2[i - 1][1]); return { x, z, h: terrainHeight(x, z), s }; }); }
// flat ribbon (w > 0) or vertical wall (wall = true) along a path, as an indexed strip
function ribbonGeo(pts2, w, wall = false) {
  const rows = pathRows(pts2), total = rows[rows.length - 1].s, out = [];
  rows.forEach((q, i) => {
    if (wall) { out.push({ ...q, v: 0 }, { ...q, v: 1 }); return; }
    const a = rows[Math.max(0, i - 1)], b = rows[Math.min(rows.length - 1, i + 1)];
    let tx = b.x - a.x, tz = b.z - a.z; const l = Math.hypot(tx, tz) || 1; tx /= l; tz /= l;
    for (const s of [1, -1]) { const x = q.x - tz * w * 0.5 * s, z = q.z + tx * w * 0.5 * s; out.push({ x, z, h: terrainHeight(x, z), s: q.s }); }
  });
  const g = drapeGeo(out, total), idx = [];
  for (let i = 0; i < rows.length - 1; i++) { const a = i * 2; idx.push(a, a + 1, a + 2, a + 1, a + 3, a + 2); }
  g.setIndex(idx);
  return g;
}
function lineGeo(pts2) { const rows = pathRows(pts2); return drapeGeo(rows, rows[rows.length - 1].s || 1); }
function smoothPath(ctrl, n) { return new THREE.CatmullRomCurve3(ctrl.map(([x, z]) => V3(x, 0, z))).getPoints(n).map(p => [p.x, p.z]); }

export function createTerrain(root) {
  const R = 3.4, seg = pick(100, 140, 170);
  const geo = new THREE.PlaneGeometry(2 * R, 2 * R, seg, seg);
  geo.rotateX(-Math.PI / 2);
  const p = geo.getAttribute("position"), inA = new Float32Array(p.count);
  for (let i = 0; i < p.count; i++) {
    const x = p.getX(i), z = p.getZ(i);
    p.setY(i, terrainHeight(x, z));
    inA[i] = Math.max(0, Math.min(1, (borderR(Math.atan2(z, x)) - Math.hypot(x, z)) / 0.12 + 0.5));
  }
  geo.setAttribute("aIn", new THREE.BufferAttribute(inA, 1));
  geo.computeVertexNormals();
  const U = { uTime: G.uTime, uGlitch: G.uGlitch, uBuild: { value: 0 }, uRise: { value: 0 }, uR: { value: R }, uOpacity: { value: 1 }, uColor: { value: EMERALD.clone() } };
  const mat = new THREE.ShaderMaterial({ uniforms: U, vertexShader: TERR_V, fragmentShader: TERR_F, transparent: true, depthWrite: false, side: THREE.DoubleSide, ...HOLO_BLEND });
  const mesh = new THREE.Mesh(geo, mat);
  const group = new THREE.Group();
  group.userData.perf = "terrain";
  group.add(mesh);
  group.visible = false;
  root.add(group);

  // draped linework: border (ribbon + glowing wall), river, roads, bezel; merged into one
  // ribbon mesh, one dashed-line set and one flat bezel set
  const bA = { value: 0 }, drawU = { value: 0 }, one = { value: 1 };
  const paint = (g, col, k, o = {}) => {
    const n = g.getAttribute("position").count, C = new Float32Array(n * 3), E = new Float32Array(n * 4), F = new Float32Array(n).fill(o.df ?? 0);
    const c = col.clone().multiplyScalar(k);
    for (let i = 0; i < n; i++) { C[i * 3] = c.r; C[i * 3 + 1] = c.g; C[i * 3 + 2] = c.b; E[i * 4] = o.lift ?? 0.012; E[i * 4 + 1] = o.glint ?? 0; E[i * 4 + 2] = o.dash ?? 0; E[i * 4 + 3] = o.flow ?? 0; }
    g.setAttribute("aC", new THREE.BufferAttribute(C, 3)); g.setAttribute("aE", new THREE.BufferAttribute(E, 4)); g.setAttribute("aDF", new THREE.BufferAttribute(F, 1));
    return g;
  };
  const toSegs = (g) => { const n = g.getAttribute("position").count, idx = []; for (let i = 0; i < n - 1; i++) idx.push(i, i + 1); g.setIndex(idx); return g.toNonIndexed(); };
  const drapeMat = (o) => new THREE.ShaderMaterial({
    uniforms: { uRise: o.flat ? one : U.uRise, uWallH: { value: o.wallH ?? 0 }, uA: o.a || bA, uBuild: o.flat ? one : U.uBuild, uR: { value: R }, uDraw: o.flat ? one : drawU, uTime: G.uTime },
    vertexShader: DRAPE_V, fragmentShader: DRAPE_F, ...ADD, side: THREE.DoubleSide,
  });
  const add = (obj, order = 2) => { obj.renderOrder = order; obj.frustumCulled = false; group.add(obj); return obj; };
  const bPts = []; for (let i = 0; i <= 240; i++) { const a = (i / 240) * TAU; const r = borderR(a); bPts.push([Math.cos(a) * r, Math.sin(a) * r]); }
  const river = smoothPath([[1.05, -2.35], [0.8, -1.6], [0.98, -0.85], [0.72, -0.15], [0.58, 0.32], [0.8, 1.0], [0.52, 1.7], [0.7, 2.35], [0.55, 3.0]], 140);
  // ribbons: border ribbon, river, then the border wall last (setLow trims it with the draw range)
  const ribs = [
    paint(ribbonGeo(bPts, 0.018), EMERALD_HOT, 0.55, { glint: 0.6 }),
    paint(ribbonGeo(river, 0.022), new THREE.Color(0.35, 0.95, 1.0), 0.6, { glint: 0.8, df: 1 }),
    paint(ribbonGeo(bPts, 0, true), EMERALD, 0.12, { lift: 0 }),
  ];
  const wallStart = ribs[0].index.count + ribs[1].index.count;
  const ribbons = add(new THREE.Mesh(mergeGeometries(ribs), drapeMat({ wallH: 0.12 })));
  // dashed lines: the inner border and the four roads (drawn on, flowing)
  const bOff = bPts.map(([x, z]) => { const l = Math.hypot(x, z); return [x * (l - 0.07) / l, z * (l - 0.07) / l]; });
  const roads = [
    [[0.45, 0.3], [0.1, -0.3], [-0.35, -0.85], [-0.75, -1.4]],
    [[0.45, 0.3], [0.3, 1.0], [0.12, 1.75], [0.12, 2.35]],
    [[0.45, 0.3], [-0.45, 0.62], [-1.35, 0.4], [-2.35, 0.75]],
    [[0.45, 0.3], [1.3, 0.15], [2.0, -0.35], [2.6, -0.5]],
  ];
  const dl = [paint(toSegs(lineGeo(bOff)), EMERALD, 0.5, { dash: 14 })];
  for (const rd of roads) dl.push(paint(toSegs(lineGeo(smoothPath(rd, pick(30, 40, 60)))), EMERALD_HOT, 0.65, { dash: 18, flow: 0.4, lift: 0.016, df: 1 }));
  add(new THREE.LineSegments(mergeGeometries(dl), drapeMat({})));
  // bezel on the table: rings, a north mark, then the ticks last (setLow trims them)
  const ringRows = (r) => { const out = []; for (let i = 0; i <= 160; i++) { const a = (i / 160) * TAU; out.push([Math.cos(a) * r, Math.sin(a) * r]); } return out; };
  const flatLine = (pts2) => { let s = 0; const rows = pts2.map(([x, z], i) => { if (i) s += Math.hypot(x - pts2[i - 1][0], z - pts2[i - 1][1]); return { x, z, h: 0, s }; }); return drapeGeo(rows, s || 1); };
  const fl = [paint(toSegs(flatLine(ringRows(3.42))), EMERALD, 0.45), paint(toSegs(flatLine(ringRows(3.52))), EMERALD, 0.45)];
  fl.push(paint(toSegs(flatLine([[-0.09, -3.56], [0, -3.78], [0.09, -3.56], [-0.09, -3.56]])), EMERALD_HOT, 0.7));
  const tickStart = fl.reduce((n, g) => n + g.getAttribute("position").count, 0);
  const tk = []; for (let i = 0; i < 144; i++) { const a = (i / 144) * TAU, r1 = i % 12 ? 3.47 : 3.52; tk.push(Math.cos(a) * 3.42, 0, Math.sin(a) * 3.42, Math.cos(a) * r1, 0, Math.sin(a) * r1); }
  const tkg = new THREE.BufferGeometry(); tkg.setAttribute("position", new THREE.BufferAttribute(new Float32Array(tk), 3));
  const zeros = new Float32Array(tk.length / 3); tkg.setAttribute("aD", new THREE.BufferAttribute(zeros, 1)); tkg.setAttribute("aS", new THREE.BufferAttribute(zeros, 1)); tkg.setAttribute("aV", new THREE.BufferAttribute(zeros, 1));
  fl.push(paint(tkg, EMERALD, 0.35, { lift: 0.01 }));
  const bezel = add(new THREE.LineSegments(mergeGeometries(fl), drapeMat({ flat: true, a: U.uBuild })));

  // markers: a beam rises from the ground, a diamond drops onto it, rings pulse; Castle Doom is gold
  const spots = { castle: [-0.8, -1.55], capital: [0.45, 0.3], border: (() => { const a = 1.5, r = borderR(a); return [Math.cos(a) * r, Math.sin(a) * r]; })() };
  const markers = {};
  const MU = { uS: { value: [0, 0, 0] }, uE: { value: [0, 0, 0] }, uLY: { value: [0, 0, 0] }, uRA: { value: [0, 0, 0] }, uR2S: { value: [1, 1, 1] }, uR2A: { value: [0, 0, 0] }, uT: { value: 0 }, uTime: G.uTime };
  const tris = [], segs = [];
  const piece = (g, list, mi, kind, col, O) => {
    g = g.index ? g.toNonIndexed() : g;
    const n = g.getAttribute("position").count, uv = g.getAttribute("uv");
    const out = new THREE.BufferGeometry(); out.setAttribute("position", g.getAttribute("position"));
    const UV = new Float32Array(n * 2); if (uv && kind === 0) UV.set(uv.array);
    const C = new Float32Array(n * 3), OO = new Float32Array(n * 3);
    for (let i = 0; i < n; i++) { C[i * 3] = col.r; C[i * 3 + 1] = col.g; C[i * 3 + 2] = col.b; OO[i * 3] = O.x; OO[i * 3 + 1] = O.y; OO[i * 3 + 2] = O.z; }
    out.setAttribute("aUV", new THREE.BufferAttribute(UV, 2)); out.setAttribute("aC", new THREE.BufferAttribute(C, 3)); out.setAttribute("aO", new THREE.BufferAttribute(OO, 3));
    out.setAttribute("aM", new THREE.BufferAttribute(new Float32Array(n).fill(mi), 1)); out.setAttribute("aK", new THREE.BufferAttribute(new Float32Array(n).fill(kind), 1));
    list.push(out);
  };
  Object.entries(spots).forEach(([id, [x, z]], mi) => {
    const royal = id === "castle", col = royal ? GOLD : EMERALD;
    const m = new THREE.Group();
    const y = terrainHeight(x, z);
    m.position.set(x, y, z);
    const lift = new THREE.Group(); m.add(lift);
    const H = royal ? 1.7 : 1.15, br = royal ? 0.026 : 0.02;
    const bg = new THREE.CylinderGeometry(br * 0.6, br, H, 10, 1, true); bg.translate(0, H / 2, 0);
    piece(bg, tris, mi, 0, col.clone().multiplyScalar(royal ? 1.7 : 1.0), m.position);
    const r1 = new THREE.RingGeometry(0.1, 0.122, 48); r1.rotateX(-Math.PI / 2); r1.translate(0, 0.012, 0);
    piece(r1, tris, mi, 1, col.clone().multiplyScalar(royal ? 1.6 : 1.1), m.position);
    const r2 = new THREE.RingGeometry(0.19, 0.2, 48); r2.rotateX(-Math.PI / 2); r2.translate(0, 0.012, 0);
    piece(r2, tris, mi, 2, col.clone().multiplyScalar(royal ? 1.6 : 1.1), m.position);
    const oct = new THREE.OctahedronGeometry(royal ? 0.085 : 0.065, 0);
    const dg = oct.clone(); dg.scale(1, 1.7, 1);
    piece(dg, tris, mi, 3, col.clone().multiplyScalar(royal ? 2.4 : 1.5), m.position);
    const eg = new THREE.EdgesGeometry(oct); eg.scale(1.35, 1.7 * 1.35, 1.35);
    piece(eg, segs, mi, 4, col.clone().multiplyScalar(royal ? 2.0 : 1.2), m.position);
    if (royal) {
      const cp = []; for (let i = 0; i < 5; i++) { const a = (i / 5) * TAU, b = a + TAU / 10; cp.push(Math.cos(a) * 0.15, 0, Math.sin(a) * 0.15, Math.cos(b) * 0.12, 0.07, Math.sin(b) * 0.12, Math.cos(b) * 0.12, 0.07, Math.sin(b) * 0.12, Math.cos(a + TAU / 5) * 0.15, 0, Math.sin(a + TAU / 5) * 0.15); }
      const cg = new THREE.BufferGeometry(); cg.setAttribute("position", new THREE.BufferAttribute(new Float32Array(cp), 3));
      piece(cg, segs, mi, 5, GOLD.clone().multiplyScalar(2.4), m.position);
    }
    group.add(m);
    markers[id] = { group: m, lift, index: mi, baseY: y, show: { value: 0 }, top: new THREE.Vector3(0, 0.7, 0) };
  });
  const markMat = new THREE.ShaderMaterial({ uniforms: MU, vertexShader: MARK_V, fragmentShader: MARK_F, ...ADD, side: THREE.DoubleSide });
  add(new THREE.Mesh(mergeGeometries(tris), markMat), 3);
  add(new THREE.LineSegments(mergeGeometries(segs), markMat), 3);
  bindVisibility(group);

  const borderCtl = {
    get opacity() { return bA.value; },
    set opacity(v) { bA.value = v; drawU.value = Math.min(1, Math.max(0, v / 0.9)); },
  };

  return {
    group, U, markers, border: borderCtl, R,
    // runtime drop to low quality: drop the border wall and bezel ticks (extra fill); idempotent
    setLow() { ribbons.geometry.setDrawRange(0, wallStart); bezel.geometry.setDrawRange(0, tickStart); },
    update(t) {
      MU.uT.value = t;
      for (const k in markers) {
        const mk = markers[k], i = mk.index, s = mk.show.value, e = 1 - (1 - s) ** 3;
        mk.lift.position.y = mk.baseY * (U.uRise.value - 1);
        MU.uS.value[i] = s; MU.uE.value[i] = e; MU.uLY.value[i] = mk.lift.position.y;
        MU.uRA.value[i] = s * (0.65 + 0.35 * Math.sin(t * 3 + k.length));
        const pulse = (t * 0.6 + k.length * 0.3) % 1;
        MU.uR2S.value[i] = 1 + pulse * 2.2;
        MU.uR2A.value[i] = s * (1 - pulse) * 0.9;
      }
    },
  };
}
