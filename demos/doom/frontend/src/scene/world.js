// The throne hall: stone, iron, storm windows, emerald fire, haze, camera, post.
import { gsap } from "gsap";
import * as THREE from "three";
import { EffectComposer } from "three/addons/postprocessing/EffectComposer.js";
import { RenderPass } from "three/addons/postprocessing/RenderPass.js";
import { UnrealBloomPass } from "three/addons/postprocessing/UnrealBloomPass.js";
import { ShaderPass } from "three/addons/postprocessing/ShaderPass.js";
import { mergeGeometries } from "three/addons/utils/BufferGeometryUtils.js";
import { G, EMERALD, GOLD, createChapters, createTerrain, lancetShape, lancetPts, terrainHeight, setHoloQuality } from "./holo.js";
import { createTrial } from "./trial.js";
import { drawSigil } from "./sigil.js";
import { buildProfile, describeProfile, platformHints, TIERS, frameGreen, noMsaaLook, rememberNoMsaa } from "./gpu.js";

const V3 = (x, y, z) => new THREE.Vector3(x, y, z);
const TABLE = V3(0, 0, -6);
const TOP = 1.36;
const THRONE_Z = -33;
// where the avatar slot sits on the throne: a seated figure, head and torso (throne-local z)
const SLOT = { z: -1.9, w: 2.6, h: 3.32, seat: 3.5 };

// ---------------------------------------------------------------- procedural textures
function hash(x, y, s) { let h = (x * 374761393 + y * 668265263 + s * 982451653) | 0; h = Math.imul(h ^ (h >>> 13), 1274126177); return ((h ^ (h >>> 16)) >>> 0) / 4294967295; }
function vnoise(x, y, P, s) {
  const xi = Math.floor(x), yi = Math.floor(y), xf = x - xi, yf = y - yi;
  const u = xf * xf * (3 - 2 * xf), v = yf * yf * (3 - 2 * yf);
  const m = (a) => ((a % P) + P) % P;
  const a = hash(m(xi), m(yi), s), b = hash(m(xi + 1), m(yi), s), c = hash(m(xi), m(yi + 1), s), d = hash(m(xi + 1), m(yi + 1), s);
  return a + (b - a) * u + (c - a) * v + (a - b - c + d) * u * v;
}
function fbm(x, y, P, s, o = 4) { let t = 0, a = 0.5, f = 1; for (let i = 0; i < o; i++) { t += a * vnoise(x * f, y * f, P * f, s + i); f *= 2; a *= 0.5; } return t; }

function stoneTextures(size, rowH, minW, maxW, seed, tone, wet) {
  const c = document.createElement("canvas"); c.width = c.height = size;
  const b = document.createElement("canvas"); b.width = b.height = size;
  const r = document.createElement("canvas"); r.width = r.height = size;
  const cx = c.getContext("2d"), bx = b.getContext("2d"), rx = r.getContext("2d");
  const ci = cx.createImageData(size, size), bi = bx.createImageData(size, size), ri = rx.createImageData(size, size);
  const rows = Math.round(size / rowH), rh = size / rows;
  const cuts = [];
  for (let j = 0; j < rows; j++) {
    const arr = []; let x = hash(j, 7, seed) * maxW;
    while (x < size + x * 0) { arr.push(x); x += minW + hash(j, arr.length, seed + 1) * (maxW - minW); if (arr.length > 64) break; if (x >= size + arr[0]) break; }
    cuts.push(arr);
  }
  const P = 8;
  for (let y = 0; y < size; y++) {
    const j = Math.floor(y / rh), ry = y - j * rh;
    const arr = cuts[j];
    for (let x = 0; x < size; x++) {
      // find stone segment (wrapping)
      let k = 0, L = arr[arr.length - 1] - size, R = arr[0];
      for (k = 0; k < arr.length; k++) { if (arr[k] > x) { R = arr[k]; L = k ? arr[k - 1] : arr[arr.length - 1] - size; break; } }
      if (k === arr.length) { L = arr[arr.length - 1]; R = arr[0] + size; }
      const id = hash(j, k % arr.length, seed + 3);
      const dEdge = Math.min(ry, rh - ry, x - L, R - x);
      const n = fbm((x / size) * P, (y / size) * P, P, seed + 5, 5);
      const fine = vnoise((x / size) * 64, (y / size) * 64, 64, seed + 9);
      const mortar = dEdge < 2.5 ? 1 : 0;
      const bevel = Math.min(1, dEdge / 9);
      let v = tone * (0.62 + id * 0.55) * (0.7 + n * 0.6) * (0.85 + fine * 0.3);
      v *= mortar ? 0.25 : 0.55 + 0.45 * bevel;
      const crack = Math.abs(fbm((x / size) * 16, (y / size) * 16, 16, seed + 11, 3) - 0.5) < 0.008 ? 0.55 : 1;
      v *= crack;
      const i4 = (y * size + x) * 4;
      ci.data[i4] = Math.min(255, v * 255 * 0.84); ci.data[i4 + 1] = Math.min(255, v * 255 * 0.93); ci.data[i4 + 2] = Math.min(255, v * 255 * 1.05); ci.data[i4 + 3] = 255;
      const hgt = mortar ? 0 : (0.4 + 0.6 * bevel) * (0.6 + n * 0.4) * crack;
      bi.data[i4] = bi.data[i4 + 1] = bi.data[i4 + 2] = hgt * 255; bi.data[i4 + 3] = 255;
      const puddle = wet ? Math.max(0, Math.min(1, (fbm((x / size) * 3, (y / size) * 3, 3, seed + 21, 3) - 0.52) * 9)) : 0;
      const rough = (0.78 + fine * 0.18) * (1 - puddle * 0.66) + (mortar ? 0.1 : 0);
      ri.data[i4] = ri.data[i4 + 1] = ri.data[i4 + 2] = Math.min(255, rough * 255); ri.data[i4 + 3] = 255;
    }
  }
  cx.putImageData(ci, 0, 0); bx.putImageData(bi, 0, 0); rx.putImageData(ri, 0, 0);
  const mk = (cv, srgb) => { const t = new THREE.CanvasTexture(cv); t.wrapS = t.wrapT = THREE.RepeatWrapping; t.anisotropy = 8; if (srgb) t.colorSpace = THREE.SRGBColorSpace; return t; };
  return { map: mk(c, true), bump: mk(b), rough: mk(r) };
}

function ironTexture(size) {
  const c = document.createElement("canvas"); c.width = c.height = size;
  const x = c.getContext("2d"); const im = x.createImageData(size, size);
  for (let j = 0; j < size; j++) for (let i = 0; i < size; i++) {
    const n = fbm((i / size) * 6, (j / size) * 6, 6, 41, 5), s = vnoise((i / size) * 200, (j / size) * 4, 200, 43);
    const v = 0.35 + n * 0.5 + s * 0.15;
    const k = (j * size + i) * 4; x.fillStyle; im.data[k] = im.data[k + 1] = im.data[k + 2] = v * 255; im.data[k + 3] = 255;
  }
  x.putImageData(im, 0, 0);
  const t = new THREE.CanvasTexture(c); t.wrapS = t.wrapT = THREE.RepeatWrapping; return t;
}

function engravingTexture(size) {
  const c = document.createElement("canvas"); c.width = c.height = size;
  const x = c.getContext("2d");
  x.fillStyle = "#000"; x.fillRect(0, 0, size, size);
  x.translate(size / 2, size / 2);
  x.strokeStyle = "#fff";
  const R = size / 2;
  for (const [r, w, a] of [[0.97, 3, 1], [0.93, 1, 0.6], [0.7, 2, 0.9], [0.66, 1, 0.5], [0.4, 1.5, 0.8], [0.22, 1, 0.5]]) { x.globalAlpha = a; x.lineWidth = w; x.beginPath(); x.arc(0, 0, r * R, 0, Math.PI * 2); x.stroke(); }
  for (let i = 0; i < 120; i++) { const a = (i / 120) * Math.PI * 2, l = i % 10 === 0 ? 0.08 : i % 5 === 0 ? 0.05 : 0.025; x.globalAlpha = i % 10 === 0 ? 0.9 : 0.45; x.lineWidth = i % 10 === 0 ? 2 : 1; x.beginPath(); x.moveTo(Math.cos(a) * 0.93 * R, Math.sin(a) * 0.93 * R); x.lineTo(Math.cos(a) * (0.93 - l) * R, Math.sin(a) * (0.93 - l) * R); x.stroke(); }
  for (let i = 0; i < 8; i++) { const a = (i / 8) * Math.PI * 2 + Math.PI / 8; x.globalAlpha = 0.7; x.lineWidth = 1.5; x.beginPath(); x.moveTo(Math.cos(a) * 0.42 * R, Math.sin(a) * 0.42 * R); x.lineTo(Math.cos(a) * 0.66 * R, Math.sin(a) * 0.66 * R); x.stroke(); }
  x.globalAlpha = 1;
  x.resetTransform();
  drawSigil(x, size / 2, size / 2, size * 0.3);
  const t = new THREE.CanvasTexture(c); t.anisotropy = 8; return t;
}

function crestTexture(size) {
  const c = document.createElement("canvas"); c.width = size; c.height = Math.round(size * 1.2);
  const x = c.getContext("2d");
  drawSigil(x, size / 2, c.height / 2, c.height * 0.94);
  const t = new THREE.CanvasTexture(c); t.anisotropy = 8; return t;
}

export function bevelBox(w, h, d, b = 0.05) {
  const sh = new THREE.Shape(); const x = w / 2 - b, y = h / 2 - b;
  sh.moveTo(-x, -y); sh.lineTo(x, -y); sh.lineTo(x, y); sh.lineTo(-x, y); sh.closePath();
  const g = new THREE.ExtrudeGeometry(sh, { depth: Math.max(0.001, d - 2 * b), bevelEnabled: true, bevelThickness: b, bevelSize: b, bevelSegments: 1 });
  g.translate(0, 0, -(d - 2 * b) / 2);
  return g;
}

// the key light's shadow of the throne on the floor plane, rendered once: every caster's triangles
// projected from the light onto y = 0 into a top-down mask, then blurred (sharper at the throne's
// foot, softer down the nave, like the PCF shadow it replaces). Returns a floor-space texture.
function bakeKeyShadow(renderer, casters, root, P, box, W, H) {
  root.updateMatrixWorld(true);
  const rt = new THREE.WebGLRenderTarget(W, H);
  const mat = new THREE.ShaderMaterial({
    uniforms: { uP: { value: P.clone() }, uBox: { value: new THREE.Vector4(box.x0, box.z0, 1 / (box.x1 - box.x0), 1 / (box.z1 - box.z0)) } },
    vertexShader: `uniform vec3 uP; uniform vec4 uBox; void main(){ vec4 w = modelMatrix * vec4(position, 1.0); float t = uP.y / max(uP.y - w.y, 1e-3); vec2 g = uP.xz + (w.xz - uP.xz) * t; gl_Position = vec4(((g - uBox.xy) * uBox.zw) * 2.0 - 1.0, 0.0, 1.0); }`,
    fragmentShader: `void main(){ gl_FragColor = vec4(1.0); }`, side: THREE.DoubleSide, depthTest: false, depthWrite: false,
  });
  const ss = new THREE.Scene();
  for (const m of casters) { const c = new THREE.Mesh(m.geometry, mat); c.matrixAutoUpdate = false; c.matrix.copy(m.matrixWorld); c.frustumCulled = false; ss.add(c); }
  const cam = new THREE.Camera();
  const prevRT = renderer.getRenderTarget(), prevCol = renderer.getClearColor(new THREE.Color()), prevA = renderer.getClearAlpha();
  renderer.setRenderTarget(rt); renderer.setClearColor(0x000000, 1); renderer.clear(); renderer.render(ss, cam);
  const px = new Uint8Array(W * H * 4); renderer.readRenderTargetPixels(rt, 0, 0, W, H, px);
  renderer.setRenderTarget(prevRT); renderer.setClearColor(prevCol, prevA);
  rt.dispose(); mat.dispose();
  // variable-radius box blur, two passes each way
  let a = new Float32Array(W * H), b = new Float32Array(W * H);
  for (let i = 0; i < W * H; i++) a[i] = px[i * 4] / 255;
  const zOf = (j) => box.z0 + ((j + 0.5) / H) * (box.z1 - box.z0);
  const rad = (j) => Math.round(1 + Math.max(0, zOf(j) + 34) / 60 * 3);
  for (let pass = 0; pass < 2; pass++) {
    for (let j = 0; j < H; j++) { const r = rad(j); for (let i = 0; i < W; i++) { let s = 0, n = 0; for (let k = -r; k <= r; k++) { const x = i + k; if (x >= 0 && x < W) { s += a[j * W + x]; n++; } } b[j * W + i] = s / n; } }
    for (let j = 0; j < H; j++) { const r = rad(j); for (let i = 0; i < W; i++) { let s = 0, n = 0; for (let k = -r; k <= r; k++) { const y = j + k; if (y >= 0 && y < H) { s += b[y * W + i]; n++; } } a[j * W + i] = s / n; } }
  }
  const out = new Uint8Array(W * H * 4);
  for (let i = 0; i < W * H; i++) { const v = Math.round(a[i] * 255); out[i * 4] = out[i * 4 + 1] = out[i * 4 + 2] = v; out[i * 4 + 3] = 255; }
  const t = new THREE.DataTexture(out, W, H); t.magFilter = t.minFilter = THREE.LinearFilter; t.wrapS = t.wrapT = THREE.ClampToEdgeWrapping; t.needsUpdate = true;
  return t;
}

// Static hall merge: every mesh under root is baked into world space and merged per material
// (BufferGeometryUtils.mergeGeometries), so walls, floor, pillars, arches, ribs, windows, steps,
// the throne's parts, braziers, table and seams become ~20 draws instead of ~400. Meshes tagged by
// wallMat(rx, ry) share stoneMat with their texture repeat baked into the UVs; stone is split into
// three bands along the nave so it still culls and sorts roughly front to back.
function mergeStatic(root, stoneMat) {
  root.updateMatrixWorld(true);
  const buckets = new Map();
  root.traverse(o => {
    if (!o.isMesh || o.isInstancedMesh) return;
    let mat = o.material, rep = null;
    if (mat.userData.stone) { rep = mat.userData.stone; mat = stoneMat; }
    const g = o.geometry.index ? o.geometry.toNonIndexed() : o.geometry.clone();
    for (const k of Object.keys(g.attributes)) if (!(k === "position" || k === "normal" || k === "uv" || /^a[A-Z]/.test(k))) g.deleteAttribute(k);
    g.clearGroups(); g.morphAttributes = {};
    if (rep) { const uv = g.attributes.uv; for (let i = 0; i < uv.count; i++) uv.setXY(i, uv.getX(i) * rep[0], uv.getY(i) * rep[1]); }
    g.applyMatrix4(o.matrixWorld);
    let band = 0;
    if (mat === stoneMat) { g.computeBoundingBox(); const cz = (g.boundingBox.min.z + g.boundingBox.max.z) / 2; band = cz < -22 ? 0 : cz < 10 ? 1 : 2; }
    const id = mat.uuid + ":" + band;
    if (!buckets.has(id)) buckets.set(id, { mat, list: [], ro: o.renderOrder });
    buckets.get(id).list.push(g);
  });
  root.clear();
  const out = [];
  for (const { mat, list, ro } of buckets.values()) {
    const g = list.length === 1 ? list[0] : mergeGeometries(list);
    if (!g) { console.warn("[doom] merge failed for", mat.type); continue; }
    g.computeBoundingSphere();
    const m = new THREE.Mesh(g, mat); m.renderOrder = ro; m.matrixAutoUpdate = false; root.add(m); out.push(m);
  }
  return out;
}

// ---------------------------------------------------------------- shaders
const GLSL_NOISE = `
float hh(vec2 p){ return fract(sin(dot(p, vec2(127.1,311.7)))*43758.5453); }
float vn(vec2 p){ vec2 i=floor(p), f=fract(p); f=f*f*(3.-2.*f);
  return mix(mix(hh(i),hh(i+vec2(1,0)),f.x), mix(hh(i+vec2(0,1)),hh(i+vec2(1,1)),f.x), f.y); }
float fb(vec2 p){ float s=0., a=.5; for(int i=0;i<4;i++){ s+=a*vn(p); p*=2.03; a*=.5; } return s; }
`;

const WINDOW_F = `
uniform float uTime, uL, uStorm, uSeed, uBolt, uBoltSeed, uBig; uniform vec2 uSize; uniform vec3 uTint;
varying vec3 vP;
${GLSL_NOISE}
void main(){
  vec2 p = vP.xy;                     // local metres: x in [-w/2,w/2], y from sill
  vec2 q = vec2(p.x / uSize.x, p.y / uSize.y);
  // storm sky: two cloud decks drifting at different speeds, a lit underside, rain
  float spd = 0.05 + uStorm * 0.05;
  float cl = fb(vec2(q.x * 1.6 + uTime * spd + uSeed, q.y * 1.8 - uTime * 0.012));
  float cl2 = fb(vec2(q.x * 3.4 + uTime * spd * 2.2 + uSeed * 1.7, q.y * 3.0 + 4.0));
  float deck = smoothstep(0.32, 0.78, cl * 0.7 + cl2 * 0.45);
  vec3 sky = mix(vec3(0.05, 0.07, 0.095), vec3(0.32, 0.41, 0.5), deck);
  sky += vec3(0.1, 0.13, 0.16) * smoothstep(0.55, 0.9, cl2) * deck;   // silver edges
  sky *= 0.62 + 0.62 * q.y;
  // rain: fine diagonal streaks behind the glass and a few drops running down it
  float rx = p.x * 30.0 + p.y * 6.0;
  float rain = step(0.9, hh(vec2(floor(rx), uSeed))) * smoothstep(0.7, 1.0, fract(p.y * 0.45 + uTime * (1.8 + hh(vec2(floor(rx), 3.0)))));
  sky += vec3(0.06, 0.08, 0.1) * rain * (0.5 + uStorm);
  float dx = floor(p.x * 9.0);
  float trail = step(0.86, hh(vec2(dx, uSeed + 13.0))) * smoothstep(0.03, 0.0, abs(fract(p.x * 9.0) - 0.5 - 0.06 * sin(p.y * 2.0 + dx)) / 9.0) * smoothstep(0.0, 1.0, fract(-p.y * 0.08 - uTime * 0.04 * (0.5 + hh(vec2(dx, 6.0)))));
  sky += vec3(0.16, 0.2, 0.24) * trail * (0.4 + uStorm * 0.6);
  float flash = uL * (0.55 + cl);
  sky += vec3(0.55, 0.7, 0.95) * flash * 2.2;
  // quarries: diamond lead lines
  float u = (p.x + p.y * 0.55) * 2.2, v = (p.x - p.y * 0.55) * 2.2;
  float lead = max(smoothstep(0.06, 0.0, abs(fract(u) - 0.5) - 0.44), smoothstep(0.06, 0.0, abs(fract(v) - 0.5) - 0.44));
  // per-pane glass tint variation, a few panes catch an emerald cast
  vec2 cell = floor(vec2(u, v));
  float tint = hh(cell + uSeed);
  vec3 glass = sky * (0.75 + tint * 0.5) + uTint * step(0.86, tint) * (0.08 + flash * 0.4);
  // mullions and transom
  float mx = abs(abs(p.x) - uSize.x / 6.0);
  float mull = smoothstep(0.07, 0.05, mx) + smoothstep(0.07, 0.05, abs(p.y - uSize.y * 0.62));
  // lightning bolt: a jagged branching channel, only in some windows per strike
  float pick = max(uBig, step(0.55, hh(vec2(uSeed * 3.1, uBoltSeed))));
  if (uBolt > 0.01 && pick > 0.5) {
    float sd = uBoltSeed + uSeed;
    float bx = (hh(vec2(sd, 1.0)) - 0.5) * 0.35 + (vn(vec2(q.y * 5.0, sd * 7.0)) - 0.5) * 0.32 + (vn(vec2(q.y * 19.0, sd * 3.0)) - 0.5) * 0.1;
    float d = abs(q.x - bx) * uSize.x;
    float cw = 0.03 + uSize.x * 0.012;
    float b = smoothstep(cw, 0.0, d) * 1.8 + smoothstep(cw * 9.0, 0.0, d) * 0.4;
    float b0 = 0.5 + hh(vec2(sd, 2.0)) * 0.3;
    float t = clamp((b0 - q.y) / 0.4, 0.0, 1.0);
    float dir = hh(vec2(sd, 3.0)) > 0.5 ? 1.0 : -1.0;
    float cx = bx + dir * t * 0.3 + (vn(vec2(q.y * 24.0, sd * 5.0)) - 0.5) * 0.06;
    float dd = abs(q.x - cx) * uSize.x;
    b += step(q.y, b0) * (1.0 - t) * (smoothstep(cw * 0.7, 0.0, dd) * 1.3 + smoothstep(cw * 6.0, 0.0, dd) * 0.25);
    glass += vec3(0.75, 0.85, 1.0) * b * uBolt * 7.0;
  }
  vec3 col = glass * (1.0 - lead * 0.92);
  col *= 1.0 - clamp(mull, 0.0, 1.0) * 0.96;
  gl_FragColor = vec4(col, 1.0);
}`;

const SHAFT_V = `varying vec3 vN; varying vec3 vW; varying float vT; varying float vA;
void main(){ vT = 1.0 - uv.y; vA = uv.x; vec4 w = modelMatrix*vec4(position,1.); vW = w.xyz; vN = normalize(mat3(modelMatrix)*normal); gl_Position = projectionMatrix*viewMatrix*w; }`;
const SHAFT_F = `
uniform float uTime, uI, uSeed; uniform vec3 uColor;
varying vec3 vN; varying vec3 vW; varying float vT; varying float vA;
${GLSL_NOISE}
void main(){
  vec3 V = normalize(cameraPosition - vW);
  float facing = pow(abs(dot(normalize(vN), V)), 2.2);
  float along = smoothstep(0.0, 0.12, vT) * pow(1.0 - vT, 1.2);
  float n = 0.5 + 0.5 * fb(vW.xz * 0.3 + vec2(uTime * 0.05, vW.y * 0.1 + uSeed));
  float streak = 0.55 + 0.45 * vn(vec2(vA * 38.0 + uSeed, uTime * 0.08));
  float near = smoothstep(1.0, 5.0, distance(cameraPosition, vW));
  float a = facing * along * n * streak * near * uI;
  gl_FragColor = vec4(uColor * a, 1.0);
}`;

const MIST_V = `varying vec3 vW; varying vec2 vUv; void main(){ vUv = uv; vec4 w = modelMatrix*vec4(position,1.); vW = w.xyz; gl_Position = projectionMatrix*viewMatrix*w; }`;
const MIST_F = `
uniform float uTime, uI, uL, uKind; uniform vec3 uColor; uniform sampler2D uNoise;
varying vec3 vW; varying vec2 vUv;
float nt(vec2 p){ return texture2D(uNoise, p).r; }
void main(){
  float a;
  if (uKind < 0.5) {            // ground mist: rolling sheets
    vec2 p = vW.xz * 0.035;
    float n = nt(p + vec2(uTime * 0.006, uTime * 0.003)) * 0.65 + nt(p * 2.3 - vec2(uTime * 0.009, 0.0)) * 0.35;
    a = smoothstep(0.38, 0.8, n);
    a *= smoothstep(0.0, 0.12, vUv.x) * smoothstep(1.0, 0.88, vUv.x) * smoothstep(0.0, 0.06, vUv.y) * smoothstep(1.0, 0.9, vUv.y);
  } else if (uKind < 1.5) {     // depth haze card, denser near the floor
    float n = nt(vec2(vW.x * 0.03 + uTime * 0.005, vW.y * 0.045 - uTime * 0.0025));
    a = (0.45 + 0.55 * n) * pow(1.0 - vUv.y, 1.6) * smoothstep(0.0, 0.25, vUv.x) * smoothstep(1.0, 0.75, vUv.x);
  } else {                      // storm glow before the great window
    vec2 d = (vUv - vec2(0.5, 0.42)) * vec2(1.0, 1.35);
    float n = nt(vec2(vW.x * 0.05 + uTime * 0.008, vW.y * 0.04));
    a = smoothstep(0.62, 0.0, length(d)) * (0.6 + 0.4 * n);
  }
  float near = smoothstep(1.5, 7.0, distance(cameraPosition, vW));
  a *= near * uI * (1.0 + uL * 3.5);
  gl_FragColor = vec4(uColor * a, 1.0);
}`;

const FLAME_V = `varying vec2 vUv; void main(){ vUv = uv; gl_Position = projectionMatrix*modelViewMatrix*vec4(position,1.); }`;
const FLAME_F = `
uniform float uTime, uI, uSeed; uniform vec3 uCore, uOuter;
varying vec2 vUv;
${GLSL_NOISE}
void main(){
  vec2 p = vUv;
  float n = fb(vec2(p.x * 3.0 + uSeed, p.y * 2.4 - uTime * 2.6 + uSeed));
  float w = abs(p.x - 0.5) * (1.6 + p.y * 2.8) + (n - 0.5) * 0.35;
  float body = smoothstep(0.5, 0.05, w) * smoothstep(1.0, 0.15, p.y + n * 0.45) * smoothstep(0.0, 0.1, p.y);
  vec3 col = mix(uOuter, uCore, body * body) * body * uI;
  gl_FragColor = vec4(col, body);
}`;

const RUNNER_F = `
uniform float uTime, uI; uniform vec3 uColor;
varying vec2 vUv;
void main(){
  float pulse = pow(fract(vUv.x * 6.0 + uTime * 0.18), 14.0);
  float edge = smoothstep(0.5, 0.2, abs(vUv.y - 0.5));
  gl_FragColor = vec4(uColor * edge * uI * (0.35 + pulse * 2.6), 1.0);
}`;

const PTS_V = `
uniform float uTime, uPR, uSize, uRise, uL;
attribute float aSeed; attribute vec3 aOrigin;
varying float vA;
void main(){
  vec3 p = position;
  float life = 1.0;
  if (uRise > 0.0) {
    float ph = fract(uTime * (0.12 + aSeed * 0.16) * uRise + aSeed * 7.0);
    p = aOrigin + vec3(sin(uTime * 1.3 + aSeed * 40.0) * 0.25 * ph, ph * (5.0 + aSeed * 4.0), cos(uTime * 1.1 + aSeed * 30.0) * 0.25 * ph);
    life = smoothstep(0.0, 0.08, ph) * (1.0 - ph);
  } else {
    p.x += sin(uTime * 0.07 + aSeed * 31.0) * 0.8;
    p.y += sin(uTime * 0.05 + aSeed * 17.0) * 0.5 + uTime * 0.02 * (aSeed - 0.5);
    p.z += cos(uTime * 0.06 + aSeed * 23.0) * 0.8;
  }
  vec4 mv = modelViewMatrix * vec4(p, 1.0);
  gl_PointSize = uSize * uPR * (0.5 + aSeed) * (10.0 / max(0.5, -mv.z));
  float tw = 0.55 + 0.45 * sin(uTime * (0.7 + aSeed * 2.0) + aSeed * 50.0);
  vA = life * tw * (0.35 + 0.65 * fract(aSeed * 97.0)) * smoothstep(55.0, 4.0, -mv.z) * smoothstep(0.3, 1.5, -mv.z) * (1.0 + uL * 2.0);
  gl_Position = projectionMatrix * mv;
}`;
const PTS_F = `uniform vec3 uColor; varying float vA;
void main(){ float d = length(gl_PointCoord - 0.5); float a = smoothstep(0.5, 0.0, d) * vA; gl_FragColor = vec4(uColor * a, a); }`;

// ---------------------------------------------------------------- merged (one draw) variants
// The per-object uniforms of the windows, flames, shafts and mist cards move into per-vertex
// attributes (passed on as flat varyings under the old uniform names), so each family is one
// merged mesh and one draw call with the exact same shading.
const WINDOW_V = `attribute vec3 aLocal; attribute vec4 aWin; varying vec3 vP; flat varying vec4 vWin;
void main(){ vP = aLocal; vWin = aWin; gl_Position = projectionMatrix*modelViewMatrix*vec4(position,1.); }`;
const WINDOW_FM = WINDOW_F.replace("uniform float uTime, uL, uStorm, uSeed, uBolt, uBoltSeed, uBig; uniform vec2 uSize; uniform vec3 uTint;",
  "uniform float uTime, uL, uStorm, uBolt, uBoltSeed; uniform vec3 uTint; flat varying vec4 vWin;\n#define uSize vWin.xy\n#define uSeed vWin.z\n#define uBig vWin.w");
const FLAME_VM = `attribute float aSeed; varying vec2 vUv; flat varying float vSeed; void main(){ vUv = uv; vSeed = aSeed; gl_Position = projectionMatrix*modelViewMatrix*vec4(position,1.); }`;
const FLAME_FM = FLAME_F.replace("uniform float uTime, uI, uSeed;", "uniform float uTime, uI; flat varying float vSeed;\n#define uSeed vSeed\n");
const SHAFT_VM = SHAFT_V.replace("varying vec3 vN;", "attribute vec2 aShaft; attribute vec3 aColor; flat varying vec2 vShaft; flat varying vec3 vColor; varying vec3 vN;")
  .replace("void main(){", "void main(){ vShaft = aShaft; vColor = aColor;");
const SHAFT_FM = SHAFT_F.replace("uniform float uTime, uI, uSeed; uniform vec3 uColor;",
  "uniform float uTime, uMul; flat varying vec2 vShaft; flat varying vec3 vColor;\n#define uI (vShaft.x * uMul)\n#define uSeed vShaft.y\n#define uColor vColor\n");
const MIST_VM = MIST_V.replace("varying vec3 vW;", "attribute vec2 aMist; attribute vec3 aColor; flat varying vec2 vMist; flat varying vec3 vColor; varying vec3 vW;")
  .replace("void main(){", "void main(){ vMist = aMist; vColor = aColor;");
const MIST_FM = MIST_F.replace("uniform float uTime, uI, uL, uKind; uniform vec3 uColor;",
  "uniform float uTime, uMul, uL; flat varying vec2 vMist; flat varying vec3 vColor;\n#define uI (vMist.x * uMul)\n#define uKind vMist.y\n#define uColor vColor\n");
// brazier halos: camera-facing quads in one draw, shaded exactly like the old SpriteMaterial
const HALO_V = `attribute vec2 aCorner; uniform float uScale; varying vec2 vUv;
#include <fog_pars_vertex>
void main(){ vUv = aCorner + 0.5; vec4 mvPosition = modelViewMatrix * vec4(position, 1.0); mvPosition.xy += aCorner * uScale; gl_Position = projectionMatrix * mvPosition;
#include <fog_vertex>
}`;
const HALO_F = `uniform sampler2D map; uniform vec3 uColor; uniform float uOpacity; varying vec2 vUv;
#include <fog_pars_fragment>
void main(){ vec4 t = texture2D(map, vUv); gl_FragColor = vec4(uColor * t.rgb, uOpacity * t.a);
#include <fog_fragment>
}`;

// ---------------------------------------------------------------- fake lights
// The braziers, rims, fill, hologram glow and trial key are not scene lights any more: their
// light is added inside every lit material by a short loop (same physical BRDF, same falloff and
// cone as three's point/spot lights, skipped when out of range or outside the cone), so they
// cost nothing where they do not reach and never change the renderer's light count (which would
// recompile every program). Only the moon and the great-window key stay real lights. The key's
// throne shadow is baked once into a floor-space texture and applied to that light alone.
const FAKE_PARS = (n) => `
#define FAKE_N ${n}
uniform vec3 fakePos[FAKE_N]; uniform vec3 fakeCol[FAKE_N]; uniform vec3 fakeDir[FAKE_N]; uniform vec4 fakePar[FAKE_N];
uniform sampler2D keyShadowMap; uniform float keyShadowOn, keyShadowZ; uniform vec4 keyShadowBox, keyLight; uniform mat4 fakeViewInv;
float keyShadowAt(vec3 gp, float coneCos) {
  if (keyShadowOn <= 0.0 || abs(coneCos - keyLight.w) > 1e-4) return 1.0;
  vec3 W = (fakeViewInv * vec4(gp, 1.0)).xyz;
  if (W.z > keyShadowZ || W.y >= keyLight.y) return 1.0;
  vec2 g = keyLight.xz + (W.xz - keyLight.xz) * (keyLight.y / (keyLight.y - W.y));
  vec2 uv = (g - keyShadowBox.xy) * keyShadowBox.zw;
  if (uv.x < 0.0 || uv.y < 0.0 || uv.x > 1.0 || uv.y > 1.0) return 1.0;
  return 1.0 - texture2D(keyShadowMap, uv).r * keyShadowOn;
}`;
const FAKE_LOOP = `
#if defined( RE_Direct )
for (int fi = 0; fi < FAKE_N; fi++) {
  vec3 fc = fakeCol[fi];
  if (fc.r + fc.g + fc.b <= 0.0) continue;
  vec4 fp = fakePar[fi];
  vec3 lv = fakePos[fi] - geometryPosition;
  float fd = length(lv);
  if (fd >= fp.x) continue;
  directLight.direction = lv / fd;
  float sa = 1.0;
  if (fp.z > -1.5) { sa = smoothstep(fp.z, fp.w, dot(directLight.direction, fakeDir[fi])); if (sa <= 0.0) continue; }
  directLight.color = fc * (sa * getDistanceAttenuation(fd, fp.x, fp.y));
  directLight.visible = true;
  RE_Direct( directLight, geometryPosition, geometryNormal, geometryViewDir, geometryClearcoatNormal, material, reflectedLight );
}
#endif
`;

// ONE post pass (was lens, OutputPass and grade): impact aberration, glitch and flash on the
// linear HDR image, then ACES filmic + sRGB exactly as OutputPass did, then the filmic grade in
// display space: teal-steel shadows, warm-green highlights, soft S-curve, vignette, mood tints
// (red rim of danger, a touch of warmth for amusement), luminance grain
const POST = {
  uniforms: {
    tDiffuse: { value: null }, uExposure: { value: 1 },
    uAberr: { value: 0 }, uGlitch: { value: 0 }, uTime: { value: 0 }, uFlash: { value: 0 }, uFlashCol: { value: new THREE.Color(0.6, 1, 0.8) },
    uVig: { value: 1 }, uGrain: { value: 0.045 }, uRes: { value: new THREE.Vector2(1, 1) }, uRed: { value: 0 }, uWarm: { value: 0 }, uGold: { value: 0 },
  },
  vertexShader: `varying vec2 vUv; void main(){ vUv = uv; gl_Position = projectionMatrix*modelViewMatrix*vec4(position,1.); }`,
  fragmentShader: `
uniform sampler2D tDiffuse; uniform float uExposure, uAberr, uGlitch, uTime, uFlash, uVig, uGrain, uRed, uWarm, uGold; uniform vec3 uFlashCol; uniform vec2 uRes;
varying vec2 vUv;
float h1(float n){ return fract(sin(n)*43758.5453); }
float h(vec2 p){ return fract(sin(dot(p, vec2(12.9898,78.233)))*43758.5453); }
vec3 postRRTFit(vec3 v){ vec3 a = v * (v + 0.0245786) - 0.000090537; vec3 b = v * (0.983729 * v + 0.4329510) + 0.238081; return a / b; }
vec3 acesFilmic(vec3 color){
  const mat3 ACESInputMat = mat3(vec3(0.59719, 0.07600, 0.02840), vec3(0.35458, 0.90834, 0.13383), vec3(0.04823, 0.01566, 0.83777));
  const mat3 ACESOutputMat = mat3(vec3(1.60475, -0.10208, -0.00327), vec3(-0.53108, 1.10813, -0.07276), vec3(-0.07367, -0.00605, 1.07602));
  color *= uExposure / 0.6; color = ACESInputMat * color; color = postRRTFit(color); color = ACESOutputMat * color; return clamp(color, 0.0, 1.0);
}
vec3 srgbOETF(vec3 c){ return mix(pow(c, vec3(0.41666)) * 1.055 - vec3(0.055), c * 12.92, vec3(lessThanEqual(c, vec3(0.0031308)))); }
void main(){
  // lens: glitch rows, aberration, flash (linear HDR)
  vec2 uv = vUv;
  if (uGlitch > 0.001) {
    float row = floor(uv.y * 46.0);
    float k = h1(row + floor(uTime * 22.0));
    if (k < uGlitch * 0.45) uv.x += (h1(row * 3.1 + floor(uTime * 31.0)) - 0.5) * 0.09 * uGlitch;
    float blk = step(0.93, h1(floor(uv.y * 9.0) * 7.0 + floor(uTime * 12.0))) * uGlitch;
    uv.x += blk * 0.03;
  }
  vec2 dd = uv - 0.5; float rr = length(dd);
  float ab = uAberr * (0.25 + rr * 1.8) + uGlitch * 0.006;
  vec3 c;
  if (ab > 0.0) {
    c.r = texture2D(tDiffuse, uv + dd * ab).r;
    c.g = texture2D(tDiffuse, uv).g;
    c.b = texture2D(tDiffuse, uv - dd * ab).b;
  } else c = texture2D(tDiffuse, uv).rgb;
  c += uFlashCol * uFlash;
  // output: tone map + sRGB
  c = srgbOETF(acesFilmic(c));
  // grade (display space)
  float l = dot(c, vec3(0.2126, 0.7152, 0.0722));
  vec3 sh = vec3(0.86, 0.97, 1.10), hi = vec3(1.03, 1.03, 0.93);
  c *= mix(sh, hi, smoothstep(0.08, 0.6, l));
  c += vec3(0.0, 0.006, 0.012) * (1.0 - smoothstep(0.0, 0.2, l));        // lifted, cold blacks
  c = clamp(c, 0.0, 1.0);
  c = mix(c, c * c * (3.0 - 2.0 * c), 0.22);
  c *= mix(vec3(1.0), vec3(1.06, 1.02, 0.92), uWarm);
  c = mix(c, c * vec3(1.08, 1.0, 0.85), uGold * smoothstep(0.2, 0.8, l));
  vec2 d = (vUv - 0.5) * vec2(uRes.x / uRes.y, 1.0) * 0.82;
  float r = length(d) * uVig;
  float v = smoothstep(1.08, 0.3, r);
  c *= mix(0.18, 1.0, v);
  c += vec3(0.11, 0.0, 0.004) * uRed * smoothstep(0.35, 1.0, r);
  float g = h(vUv * uRes + fract(uTime * 7.13) * 91.7) - 0.5;
  c += g * uGrain * (1.0 - l * 0.7);
  gl_FragColor = vec4(c, 1.0);
}`,
};

// ---------------------------------------------------------------- world
/**
 * quality: "auto" (the device profile decides) or a tier name (ultra/high/medium/low/minimal) that
 * overrides it. msaa: a sample count that overrides the tier's (diagnostics). selfTest: false
 * takes the best route untested (diagnostics: shows what the self-test protects against).
 */
export async function createWorld(canvas, { quality = "auto", msaa = null, selfTest = true, frameCheck = true, chapters: CHAPTERS, fx = {} }) {
  const hints = platformHints();
  // The power preference has to be chosen before a context exists, so no probe can inform it:
  // Apple (Safari/WebKit and Metal ANGLE) advise against "high-performance" (reported to run
  // worse there); elsewhere it asks a dual-GPU laptop for the discrete GPU.
  const powerPreference = hints.ios || hints.mac ? "default" : "high-performance";
  const renderer = new THREE.WebGLRenderer({ canvas, antialias: false, powerPreference, alpha: false });
  // a shader a GPU refuses names itself in the console, under the prefix the diagnostics look for
  renderer.debug.onShaderError = (gl, program, vs, fs) => {
    const log = (sh) => (sh && gl.getShaderInfoLog(sh)) || "";
    console.error(`[doom/gpu] shader error: program=${JSON.stringify(gl.getProgramInfoLog(program) || "")} vertex=${JSON.stringify(log(vs).slice(0, 400))} fragment=${JSON.stringify(log(fs).slice(0, 400))}`);
  };
  // the device profile (gpu.js): probe, GPU class, tier, and the render-target route proven by a
  // pixel self-test, all before anything is built. Software rasterisers (headless verification)
  // get a fixed reduced resolution so a frame stays near a second; the look is otherwise the same.
  const profile = buildProfile(renderer, hints, { forced: TIERS[quality] ? quality : null, msaa, selfTest });
  console.info(describeProfile(profile, powerPreference));
  const Q = profile.settings;
  const soft = profile.soft;
  const low = Q.low;
  setHoloQuality({ detail: Q.holoDetail, blend: Q.holoBlend });
  // pixel ratio = the tier's cap (setResolutionScale scales it)
  let basePR = Q.pixelRatio;
  const pr = basePR;
  let resScale = 1;
  renderer.setPixelRatio(pr);
  renderer.setSize(window.innerWidth, window.innerHeight, false);
  renderer.toneMapping = THREE.ACESFilmicToneMapping;
  renderer.toneMappingExposure = 1.0;
  renderer.outputColorSpace = THREE.SRGBColorSpace;

  const scene = new THREE.Scene();
  scene.background = new THREE.Color(0x020403);
  scene.fog = new THREE.FogExp2(0x070b11, 0.019);
  const camera = new THREE.PerspectiveCamera(35, window.innerWidth / window.innerHeight, 0.05, 220);

  // environment for metal reflections
  {
    const pm = new THREE.PMREMGenerator(renderer);
    const es = new THREE.Scene();
    es.add(new THREE.Mesh(new THREE.BoxGeometry(60, 40, 60), new THREE.MeshBasicMaterial({ color: 0x060908, side: THREE.BackSide })));
    const add = (w, h, x, y, z, col, ry = 0) => { const m = new THREE.Mesh(new THREE.PlaneGeometry(w, h), new THREE.MeshBasicMaterial({ color: col, side: THREE.DoubleSide })); m.position.set(x, y, z); m.rotation.y = ry; es.add(m); };
    add(7, 16, 0, 9, -28, new THREE.Color(0.55, 0.68, 0.82));
    for (const s of [-1, 1]) for (const z of [-15, 0, 15]) { add(3, 9, s * 28, 9, z, new THREE.Color(0.2, 0.28, 0.32), Math.PI / 2); add(1.2, 1.2, s * 7, 1.5, z, new THREE.Color(0.4, 2.4, 1.2)); }
    add(60, 60, 0, -19, 0, new THREE.Color(0.02, 0.03, 0.025));
    const env = pm.fromScene(es, 0.04).texture;
    scene.userData.env = env;
    pm.dispose();
  }

  // materials
  const stoneFloor = stoneTextures(Q.texture, 128, 120, 260, 3, 0.36, true);
  const stoneWall = stoneTextures(512, 64, 90, 200, 17, 0.3, false);
  const ironTex = ironTexture(256);
  stoneFloor.map.repeat.set(4, 12); stoneFloor.bump.repeat.set(4, 12); stoneFloor.rough.repeat.set(4, 12);
  const floorMat = new THREE.MeshStandardMaterial({ map: stoneFloor.map, bumpMap: stoneFloor.bump, bumpScale: 2.2, roughnessMap: stoneFloor.rough, roughness: 1, metalness: 0.0, color: 0x8d9bab });
  // all carved stone shares ONE material; wallMat(rx, ry) only tags a mesh with its texture
  // repeat, which the static merge bakes into the UVs (same look, one texture, one draw)
  const stoneMat = new THREE.MeshLambertMaterial({ map: stoneWall.map, bumpMap: stoneWall.bump, bumpScale: 3, color: 0x8796a8 });
  const wallMat = (rx, ry) => { const m = new THREE.MeshBasicMaterial(); m.userData.stone = [rx, ry]; return m; };
  const ironMat = new THREE.MeshStandardMaterial({ color: 0x3a3f42, metalness: 0.88, roughness: 0.42, roughnessMap: ironTex, bumpMap: ironTex, bumpScale: 0.6 });
  const darkIron = new THREE.MeshStandardMaterial({ color: 0x1c2022, metalness: 0.9, roughness: 0.5, roughnessMap: ironTex });
  const ENV = scene.userData.env;
  for (const m of [ironMat, darkIron]) { m.envMap = ENV; m.envMapIntensity = 0.6; }
  floorMat.envMap = ENV; floorMat.envMapIntensity = 0.55;
  floorMat.userData.keyShadowZ = 1e6;   // the baked throne shadow lands on the whole floor
  const inlayMat = new THREE.MeshStandardMaterial({ color: 0x020403, emissive: EMERALD.clone(), emissiveIntensity: 1.6, roughness: 0.4 });

  const hall = new THREE.Group(); scene.add(hall);
  // floor
  const floor = new THREE.Mesh(new THREE.PlaneGeometry(30, 96), floorMat);
  floor.rotation.x = -Math.PI / 2; floor.position.set(0, 0, 4);
  hall.add(floor);
  // walls
  for (const s of [-1, 1]) {
    const w = new THREE.Mesh(new THREE.BoxGeometry(1, 34, 96), wallMat(10, 4));
    w.position.set(s * 15, 17, 4); hall.add(w);
  }
  const back = new THREE.Mesh(new THREE.BoxGeometry(31, 40, 1), wallMat(4, 5)); back.position.set(0, 20, -41); hall.add(back);
  const front = new THREE.Mesh(new THREE.BoxGeometry(31, 40, 1), wallMat(4, 5)); front.position.set(0, 20, 52); hall.add(front);

  // windows
  const winU = { uTime: G.uTime, uL: { value: 0 }, uStorm: { value: 0.4 }, uBolt: { value: 0 }, uBoltSeed: { value: 0 } };
  const windowMat = new THREE.ShaderMaterial({ uniforms: { ...winU, uTint: { value: new THREE.Color(0.05, 0.5, 0.25) } }, vertexShader: WINDOW_V, fragmentShader: WINDOW_FM, fog: false });
  function addWindow(w, s, x, z, ry, sill, seed) {
    const sh = lancetShape(w, s);
    const geo = new THREE.ShapeGeometry(sh, 16);
    // per-window values ride on the vertices so all windows merge into one draw
    geo.setAttribute("aLocal", geo.attributes.position.clone());
    const n = geo.attributes.position.count, wv = new Float32Array(n * 4);
    for (let i = 0; i < n; i++) wv.set([w, s + w * 0.866, seed, w > 6 ? 1 : 0], i * 4);
    geo.setAttribute("aWin", new THREE.BufferAttribute(wv, 4));
    const m = new THREE.Mesh(geo, windowMat);
    const grp = new THREE.Group(); grp.position.set(x, sill, z); grp.rotation.y = ry; grp.add(m);
    // stone frame: outer lancet minus inner
    const outer = lancetShape(w + 0.9, s);
    outer.holes.push(lancetShape(w, s));
    const fr = new THREE.Mesh(new THREE.ExtrudeGeometry(outer, { depth: 0.7, bevelEnabled: false, curveSegments: 8 }), wallMat(1, 2));
    fr.position.z = -0.35; grp.add(fr);
    // sill
    const sl = new THREE.Mesh(new THREE.BoxGeometry(w + 1.2, 0.3, 1.2), wallMat(1, 1)); sl.position.set(0, -0.15, 0.2); grp.add(sl);
    hall.add(grp);
  }
  const PILLAR_Z = [];
  for (let z = 36; z >= -36; z -= 8) PILLAR_Z.push(z);
  for (const s of [-1, 1]) for (let z = 32; z >= -32; z -= 8) addWindow(3.0, 9.5, s * 14.45, z, s > 0 ? -Math.PI / 2 : Math.PI / 2, 4.5, z * 0.13 + s);
  addWindow(8.5, 12.5, 0, -40.45, 0, 3.5, 7.7);

  // pillars and arcades
  const pillarGeo = (() => {
    const parts = [new THREE.CylinderGeometry(0.85, 0.85, 22, 14)];
    for (let i = 0; i < 4; i++) { const g = new THREE.CylinderGeometry(0.26, 0.26, 22, 8); const a = (i / 4) * Math.PI * 2 + Math.PI / 4; g.translate(Math.cos(a) * 0.85, 0, Math.sin(a) * 0.85); parts.push(g); }
    return parts;
  })();
  const pillarMat = wallMat(1, 6);
  for (const s of [-1, 1]) for (const z of PILLAR_Z) {
    const g = new THREE.Group(); g.position.set(s * 10.5, 11, z);
    for (const pg of pillarGeo) g.add(new THREE.Mesh(pg, pillarMat));
    const base = new THREE.Mesh(new THREE.BoxGeometry(2.6, 0.9, 2.6), pillarMat); base.position.y = -10.55; g.add(base);
    const cap = new THREE.Mesh(new THREE.BoxGeometry(2.5, 0.6, 2.5), pillarMat); cap.position.y = 3.3; g.add(cap);
    hall.add(g);
  }
  // arcade arches between pillars
  {
    const W = 6.4, t = 0.7, spring = 14.6;
    const sh = new THREE.Shape();
    const o = lancetPts(W + 2 * t, 14), i2 = lancetPts(W, 14).reverse();
    sh.moveTo(o[0][0], o[0][1]); for (const [x, y] of o) sh.lineTo(x, y); for (const [x, y] of i2) sh.lineTo(x, y); sh.closePath();
    const geo = new THREE.ExtrudeGeometry(sh, { depth: 1.4, bevelEnabled: false });
    geo.translate(0, 0, -0.7);
    for (const s of [-1, 1]) for (let k = 0; k < PILLAR_Z.length - 1; k++) {
      const m = new THREE.Mesh(geo, pillarMat);
      m.position.set(s * 10.5, spring, (PILLAR_Z[k] + PILLAR_Z[k + 1]) / 2); m.rotation.y = Math.PI / 2; hall.add(m);
      const wall = new THREE.Mesh(new THREE.BoxGeometry(1.2, 12, 8), pillarMat); wall.position.set(s * 10.5, spring + 11.5, (PILLAR_Z[k] + PILLAR_Z[k + 1]) / 2); hall.add(wall);
    }
    // transverse ribs over the nave
    const W2 = 19.6, t2 = 0.6;
    const sh2 = new THREE.Shape(); const o2 = lancetPts(W2 + 2 * t2, 20), in2 = lancetPts(W2, 20).reverse();
    sh2.moveTo(o2[0][0], o2[0][1]); for (const [x, y] of o2) sh2.lineTo(x, y); for (const [x, y] of in2) sh2.lineTo(x, y); sh2.closePath();
    const rg = new THREE.ExtrudeGeometry(sh2, { depth: 0.8, bevelEnabled: false });
    for (const z of PILLAR_Z) { const m = new THREE.Mesh(rg, pillarMat); m.position.set(0, 14.3, z - 0.4); hall.add(m); }
  }

  // central runner: iron strip with emerald seams pulsing toward the throne
  const runnerU = { uTime: G.uTime, uI: { value: 1 }, uColor: { value: EMERALD.clone() } };
  {
    const runner = new THREE.Mesh(new THREE.BoxGeometry(2.6, 0.04, 62), new THREE.MeshStandardMaterial({ color: 0x15191b, metalness: 0.35, roughness: 0.85, envMap: ENV, envMapIntensity: 0.25 })); runner.position.set(0, 0.02, 0); hall.add(runner);
    const rm = new THREE.ShaderMaterial({ uniforms: runnerU, vertexShader: FLAME_V.replace("vUv = uv;", "vUv = vec2(uv.y, uv.x);"), fragmentShader: RUNNER_F, blending: THREE.AdditiveBlending, transparent: true, depthWrite: false, fog: true });
    rm.fog = false;
    for (const s of [-1, 1]) { const st = new THREE.Mesh(new THREE.PlaneGeometry(0.07, 62), rm); st.rotation.x = -Math.PI / 2; st.position.set(s * 1.26, 0.045, 0); hall.add(st); }
  }

  // dais + throne: the seat of power. The avatar slot sits on the seat (SLOT below), so the
  // throne is built around it: a four-step dais with lit nosings, a seat wider than the slot,
  // armrests and side towers that frame it, a tall carved back that rises well above it with
  // the crest mounted at its head, flanking blades and a crown of blades fanning from the top.
  const throne = new THREE.Group(); throne.position.set(0, 0, THRONE_Z); hall.add(throne);
  const throneInlay = new THREE.MeshStandardMaterial({ color: 0x020403, emissive: EMERALD.clone(), emissiveIntensity: 2.0 });
  const steelMat = new THREE.MeshStandardMaterial({ color: 0x5a656e, metalness: 1.0, roughness: 0.56, roughnessMap: ironTex, envMap: ENV, envMapIntensity: 0.4 });
  const seamMat = new THREE.MeshStandardMaterial({ color: 0x020403, emissive: EMERALD.clone(), emissiveIntensity: 0.7 });
  const throneCasters = [];
  const crestMat = new THREE.MeshBasicMaterial({ map: crestTexture(512), color: EMERALD.clone().multiplyScalar(2.2), transparent: true, blending: THREE.AdditiveBlending, depthWrite: false, fog: false });
  {
    const add = (geo, x, y, z, m = ironMat, parent = throne) => { const b = new THREE.Mesh(geo, m); b.position.set(x, y, z); parent.add(b); throneCasters.push(b); return b; };
    const dm = wallMat(3, 1);
    // dais: four steps, iron nosings with an emerald seam on each riser
    const STEP = [[16, 10.6], [13, 8.8], [10.2, 7.0], [8.0, 5.4]];
    STEP.forEach(([w, d], i) => {
      const y0 = i * 0.42, zc = -5.2 + d / 2;
      add(new THREE.BoxGeometry(w, 0.42, d), 0, y0 + 0.21, zc, dm);
      add(bevelBox(w + 0.06, 0.07, 0.16, 0.025), 0, y0 + 0.4, zc + d / 2 - 0.05, ironMat);
      const seam = new THREE.Mesh(new THREE.BoxGeometry(w * 0.96, 0.045, 0.02), throneInlay); seam.position.set(0, y0 + 0.16, zc + d / 2 + 0.005); throne.add(seam);
    });
    const DT = 4 * 0.42;                                   // dais top
    const SZ = SLOT.z;                                    // seat centre (local z)
    add(bevelBox(5.2, 0.5, 3.6, 0.08), 0, DT + 0.25, SZ, ironMat);                 // plinth
    add(bevelBox(3.9, 1.12, 2.7, 0.08), 0, DT + 0.5 + 0.56, SZ, darkIron);        // seat block
    const cloth = new THREE.MeshStandardMaterial({ color: 0x0c1a14, roughness: 0.85, metalness: 0.0 });
    add(bevelBox(3.45, 0.2, 2.35, 0.08), 0, DT + 1.72, SZ + 0.12, cloth);           // cushion
    add(bevelBox(3.7, 0.12, 0.14, 0.03), 0, DT + 1.6, SZ + 1.36, steelMat);         // seat lip catches light
    const SEAT = DT + 1.82;
    for (const x of [-1.15, 0, 1.15]) add(bevelBox(0.95, 0.7, 0.08, 0.03), x, DT + 1.05, SZ + 1.37, ironMat);   // seat-front relief
    for (const s of [-1, 1]) {
      const T = new THREE.Group(); T.position.set(s * 2.3, 0, SZ); throne.add(T);
      // armrest: support block, flared outer plate, long rest with a curled iron claw and a gem
      add(bevelBox(0.7, 1.3, 2.6, 0.06), 0, DT + 1.2, -0.1, darkIron, T);
      const flare = add(bevelBox(0.14, 1.6, 2.9, 0.04), s * 0.42, DT + 1.35, -0.05, ironMat, T); flare.rotation.z = s * 0.12;
      add(bevelBox(0.86, 0.2, 3.1, 0.06), 0, SEAT + 0.75, 0.05, ironMat, T);
      add(bevelBox(0.92, 0.07, 3.16, 0.02), 0, SEAT + 0.86, 0.05, steelMat, T);
      const claw = add(new THREE.TorusGeometry(0.28, 0.11, 6, 12, Math.PI * 1.25), 0, SEAT + 0.55, 1.6, ironMat, T); claw.rotation.y = Math.PI / 2; claw.rotation.z = -Math.PI * 0.35;
      const g = new THREE.Mesh(new THREE.OctahedronGeometry(0.09, 0), throneInlay); g.position.set(0, SEAT + 0.95, 1.4); g.scale.y = 1.6; T.add(g);
      // side tower: square post, banded, a spire finial
      add(bevelBox(0.62, 7.4, 0.7, 0.06), s * 0.15, DT + 3.7, -1.25, darkIron, T);
      for (const y of [SEAT + 0.95, 6.6, 8.3]) add(bevelBox(0.78, 0.14, 0.86, 0.03), s * 0.15, y, -1.25, ironMat, T);
      const sp = add(new THREE.ConeGeometry(0.42, 2.0, 4), s * 0.15, DT + 7.4 + 1.0, -1.25, darkIron, T); sp.rotation.y = Math.PI / 4;
      add(new THREE.OctahedronGeometry(0.2, 0), s * 0.15, DT + 7.4 + 0.15, -1.25, steelMat, T);
      // emerald seam up the inner face of the tower (a thin rim line that reads in the dark)
      const ln = new THREE.Mesh(new THREE.BoxGeometry(0.03, 5.6, 0.03), seamMat); ln.position.set(-s * 0.17, DT + 4.4, -0.9); T.add(ln);
    }
    // flanking blades on the dais: two per side, leaning out, polished edges
    const bladeGeo = (h, w) => { const sh = new THREE.Shape(); sh.moveTo(-w, 0); sh.lineTo(w, 0); sh.lineTo(w * 0.8, h * 0.78); sh.lineTo(0, h); sh.lineTo(-w * 0.8, h * 0.78); sh.closePath(); const g = new THREE.ExtrudeGeometry(sh, { depth: 0.04, bevelEnabled: true, bevelThickness: 0.06, bevelSize: 0.06, bevelSegments: 1 }); g.translate(0, 0, -0.02); return g; };
    for (const s of [-1, 1]) for (const [x, h, w, lean, z] of [[3.55, 7.2, 0.26, 0.07, -2.6], [4.45, 5.4, 0.22, 0.16, -2.2]]) {
      const b = add(bladeGeo(h, w), s * x, DT, z, steelMat); b.rotation.z = -s * lean; b.rotation.y = s * 0.35;
      add(bevelBox(0.8, 0.5, 0.6, 0.05), s * x, DT + 0.25, z, darkIron);           // collar
      add(bevelBox(0.62, 0.12, 0.5, 0.02), s * x, DT + 0.56, z, ironMat);
    }
    // the back: a pointed slab rising well above the sitter, stepped relief, organ-pipe ribs
    const backShape = (k) => { const sh = new THREE.Shape(); const pts = [[-1.95, 0], [1.95, 0], [1.95, 4.6], [1.6, 6.1], [0.9, 7.2], [0, 8.1], [-0.9, 7.2], [-1.6, 6.1], [-1.95, 4.6]]; pts.forEach(([x, y], i) => (i ? sh.lineTo(x * k, y * k) : sh.moveTo(x * k, y * k))); sh.closePath(); return sh; };
    const ext = (sh, d, b) => new THREE.ExtrudeGeometry(sh, { depth: d, bevelEnabled: true, bevelThickness: b, bevelSize: b, bevelSegments: 1 });
    const BZ = SZ - 1.35;
    add(ext(backShape(1), 0.42, 0.09), 0, SEAT - 0.1, BZ - 0.5, ironMat);
    add(ext(backShape(0.86), 0.08, 0.05), 0, SEAT + 0.35, BZ, darkIron);
    add(ext(backShape(0.68), 0.08, 0.05), 0, SEAT + 0.85, BZ + 0.12, ironMat);
    for (let i = -4; i <= 4; i++) { const h = 3.4 - Math.abs(i) * 0.36; add(bevelBox(0.15, h, 0.1, 0.03), i * 0.27, SEAT + 0.4 + h / 2, BZ + 0.22, i % 2 ? darkIron : ironMat); }
    for (const y of [SEAT + 0.4, SEAT + 3.95]) add(bevelBox(2.8 * (y > SEAT + 1 ? 0.8 : 1), 0.1, 0.14, 0.03), 0, y, BZ + 0.26, steelMat);
    {   // emerald seam tracing the back's outline
      const pts = [[-1.95, 0], [-1.95, 4.6], [-1.6, 6.1], [-0.9, 7.2], [0, 8.1], [0.9, 7.2], [1.6, 6.1], [1.95, 4.6], [1.95, 0]].map(([x, y]) => V3(x * 1.035, y * 1.02 + SEAT - 0.1, BZ - 0.02));
      for (let i = 0; i < pts.length - 1; i++) { const a = pts[i], b = pts[i + 1], L = a.distanceTo(b); const m = new THREE.Mesh(new THREE.BoxGeometry(0.035, L, 0.035), seamMat); m.position.copy(a).add(b).multiplyScalar(0.5); m.quaternion.setFromUnitVectors(V3(0, 1, 0), b.clone().sub(a).normalize()); throne.add(m); }
    }
    // crest at the head of the throne: dark hexagonal medallion, the sigil etched in light
    const CY = SEAT + 5.35, CZ = BZ + 0.45;
    const sh = new THREE.Shape(); [[0, 1.25], [0.95, 0.72], [0.95, -0.3], [0, -1.25], [-0.95, -0.3], [-0.95, 0.72]].forEach(([x, y], i) => (i ? sh.lineTo(x, y) : sh.moveTo(x, y))); sh.closePath();
    add(new THREE.ExtrudeGeometry(sh, { depth: 0.16, bevelEnabled: true, bevelSize: 0.07, bevelThickness: 0.06, bevelSegments: 1 }), 0, CY, CZ - 0.1, darkIron);
    const cp = new THREE.Mesh(new THREE.PlaneGeometry(2.0, 2.4), crestMat); cp.position.set(0, CY, CZ + 0.16); throne.add(cp);
    const gem = new THREE.Mesh(new THREE.OctahedronGeometry(0.12, 0), new THREE.MeshBasicMaterial({ color: EMERALD.clone().multiplyScalar(2.5) })); gem.position.set(0, SEAT + 7.75, BZ - 0.05); gem.scale.y = 1.8; throne.add(gem);
    for (let i = -5; i <= 5; i++) {   // crown of blades fanning from behind the apex
      const a = i * 0.2, h = 3.6 - Math.abs(i) * 0.38;
      const b = add(bladeGeo(h, 0.2), Math.sin(a) * 1.2, SEAT + 6.0 + Math.cos(a) * 0.9, BZ - 0.75, i % 2 ? darkIron : steelMat); b.rotation.z = -a;
    }
    SLOT.seat = SEAT;
  }

  // Chronicle table
  const tableEmissive = { value: 0.35 };
  const tableTop = new THREE.MeshStandardMaterial({ color: 0x23282a, roughness: 0.55, metalness: 0.2, emissive: EMERALD.clone(), emissiveMap: engravingTexture(1024), emissiveIntensity: 0.35, map: stoneWall.map });
  {
    const tg = new THREE.Group(); tg.position.copy(TABLE); hall.add(tg);
    const tm = wallMat(1, 1);
    const p1 = new THREE.Mesh(new THREE.CylinderGeometry(2.0, 2.3, 0.3, 8), tm); p1.position.y = 0.15; tg.add(p1);
    const p2 = new THREE.Mesh(new THREE.CylinderGeometry(1.1, 1.35, 0.8, 8), tm); p2.position.y = 0.7; tg.add(p2);
    const top = new THREE.Mesh(new THREE.CylinderGeometry(3.05, 2.85, 0.26, 8), tm); top.position.y = 1.2; top.rotation.y = Math.PI / 8; tg.add(top);
    const rim = new THREE.Mesh(new THREE.CylinderGeometry(3.12, 3.12, 0.16, 8, 1, true), ironMat); rim.position.y = 1.26; rim.rotation.y = Math.PI / 8; tg.add(rim);
    const face = new THREE.Mesh(new THREE.CircleGeometry(2.8, 72), tableTop); face.rotation.x = -Math.PI / 2; face.position.y = 1.335; tg.add(face);
    for (let i = 0; i < 8; i++) { const a = (i / 8) * Math.PI * 2 + Math.PI / 8; const s = new THREE.Mesh(new THREE.BoxGeometry(0.35, 0.22, 0.35), ironMat); s.position.set(Math.cos(a) * 3.05, 1.3, Math.sin(a) * 3.05); s.rotation.y = -a; tg.add(s); }
  }

  // hologram projection: cone, sparkles, scan ring
  const holoRoot = new THREE.Group(); holoRoot.position.set(TABLE.x, TOP, TABLE.z); scene.add(holoRoot);
  const presence = { value: 0 };
  const coneI = { value: 0 };
  const coneMat = new THREE.ShaderMaterial({
    uniforms: { uTime: G.uTime, uI: coneI, uColor: { value: EMERALD.clone() } },
    vertexShader: SHAFT_V, fragmentShader: SHAFT_F.replace("float along = smoothstep(0.0, 0.12, vT) * pow(1.0 - vT, 1.2);", "float along = pow(vT, 2.2) * 0.5;"),
    transparent: true, depthWrite: false, blending: THREE.AdditiveBlending,
  });
  const cone = new THREE.Mesh(new THREE.CylinderGeometry(3.1, 2.6, 3.6, 40, 1, true), coneMat); cone.position.y = 1.8; holoRoot.add(cone);
  const scanMat = new THREE.MeshBasicMaterial({ color: EMERALD.clone().multiplyScalar(2.5), transparent: true, opacity: 0, blending: THREE.AdditiveBlending, depthWrite: false });
  const scanRing = new THREE.Mesh(new THREE.TorusGeometry(2.75, 0.012, 4, 96), scanMat); scanRing.rotation.x = Math.PI / 2; holoRoot.add(scanRing);
  const chapters = createChapters(holoRoot, CHAPTERS, pr, holoRoot.position.y);
  const terrain = createTerrain(holoRoot);

  // braziers: emerald practicals down the nave and a pair on the dais flanking the throne
  const brazierPos = [];
  for (const z of [24, 14, 4, -16, -26]) for (const s of [-1, 1]) brazierPos.push(V3(s * 6.6, 0, z));
  brazierPos.push(V3(-5.5, 1.26, THRONE_Z - 0.6), V3(5.5, 1.26, THRONE_Z - 0.6));
  const flameU = { uTime: G.uTime, uI: { value: 2.2 } };
  const flameMat = new THREE.ShaderMaterial({ uniforms: { ...flameU, uCore: { value: new THREE.Color(0.75, 1.0, 0.85) }, uOuter: { value: new THREE.Color(0.05, 0.9, 0.42) } }, vertexShader: FLAME_VM, fragmentShader: FLAME_FM, transparent: true, depthWrite: false, blending: THREE.AdditiveBlending, side: THREE.DoubleSide });
  const brazierLights = [];
  const coalMat = new THREE.MeshBasicMaterial({ color: new THREE.Color(0.1, 1.4, 0.6) });
  const glowTex = (() => { const c = document.createElement("canvas"); c.width = c.height = 128; const x = c.getContext("2d"); const g = x.createRadialGradient(64, 64, 0, 64, 64, 64); g.addColorStop(0, "rgba(255,255,255,1)"); g.addColorStop(0.25, "rgba(255,255,255,.35)"); g.addColorStop(1, "rgba(255,255,255,0)"); x.fillStyle = g; x.fillRect(0, 0, 128, 128); return new THREE.CanvasTexture(c); })();
  const haloU = { ...THREE.UniformsUtils.clone(THREE.UniformsLib.fog), map: { value: glowTex }, uColor: { value: new THREE.Color(0.04, 0.38, 0.2) }, uOpacity: { value: 1 }, uScale: { value: 2.4 } };
  const haloMat = new THREE.ShaderMaterial({ uniforms: haloU, vertexShader: HALO_V, fragmentShader: HALO_F, fog: true, blending: THREE.AdditiveBlending, depthWrite: false, transparent: true });
  brazierPos.forEach((p, i) => {
    const g = new THREE.Group(); g.position.copy(p); hall.add(g);
    const pole = new THREE.Mesh(new THREE.CylinderGeometry(0.07, 0.12, 1.5, 6), darkIron); pole.position.y = 0.75; g.add(pole);
    const feet = new THREE.Mesh(new THREE.CylinderGeometry(0.45, 0.5, 0.12, 6), darkIron); feet.position.y = 0.06; g.add(feet);
    for (let k = 0; k < 3; k++) { const leg = new THREE.Mesh(new THREE.BoxGeometry(0.06, 0.9, 0.06), darkIron); const a = (k / 3) * Math.PI * 2; leg.position.set(Math.cos(a) * 0.32, 1.25, Math.sin(a) * 0.32); leg.rotation.set(Math.sin(a) * 0.45, 0, -Math.cos(a) * 0.45); g.add(leg); }
    const bowl = new THREE.Mesh(new THREE.CylinderGeometry(0.62, 0.3, 0.4, 8, 1, true), ironMat); bowl.position.y = 1.65; g.add(bowl);
    const lip = new THREE.Mesh(new THREE.TorusGeometry(0.62, 0.04, 4, 16), ironMat); lip.rotation.x = Math.PI / 2; lip.position.y = 1.85; g.add(lip);
    const coals = new THREE.Mesh(new THREE.CircleGeometry(0.58, 16), coalMat); coals.rotation.x = -Math.PI / 2; coals.position.y = 1.78; g.add(coals);
    for (let k = 0; k < 2; k++) {
      const fg = new THREE.PlaneGeometry(1.1, 1.9); fg.setAttribute("aSeed", new THREE.BufferAttribute(new Float32Array(fg.attributes.position.count).fill(i * 3.7), 1));
      const f = new THREE.Mesh(fg, flameMat); f.position.y = 2.6; f.rotation.y = (k * Math.PI) / 2; g.add(f);
    }
  });
  // halos: one draw of camera-facing quads (was a Sprite per brazier)
  {
    const n = brazierPos.length, pos = new Float32Array(n * 12), cor = new Float32Array(n * 8), idx = [];
    const C = [[-0.5, -0.5], [0.5, -0.5], [0.5, 0.5], [-0.5, 0.5]];
    brazierPos.forEach((p, i) => { for (let k = 0; k < 4; k++) { pos.set([p.x, p.y + 2.4, p.z], (i * 4 + k) * 3); cor.set(C[k], (i * 4 + k) * 2); } const b = i * 4; idx.push(b, b + 1, b + 2, b, b + 2, b + 3); });
    const hg = new THREE.BufferGeometry(); hg.setAttribute("position", new THREE.BufferAttribute(pos, 3)); hg.setAttribute("aCorner", new THREE.BufferAttribute(cor, 2)); hg.setIndex(idx);
    const halos = new THREE.Mesh(hg, haloMat); halos.frustumCulled = false; scene.add(halos);
  }
  // lights on the braziers nearest the action; the throne pair always lit
  const lightIdx = Q.lights;
  const LOW_LIGHTS = TIERS.low.lights;
  for (const i of lightIdx) {
    const p = brazierPos[i], dais = i >= 10;
    const L = new THREE.PointLight(new THREE.Color(0.2, 1.0, 0.56), 12, dais ? 13 : 16, 1.5);
    L.position.set(p.x, p.y + 2.5, p.z + (dais ? 0.6 : 0)); brazierLights.push({ L, base: dais ? 15 : 13, seed: i, keep: LOW_LIGHTS.includes(i) });
  }

  // light design. Key: cold storm light through the great window behind the throne (backlight,
  // long shafts, the throne's shadow down the wet nave). Side key: steel-blue moonlight through the
  // left lancets. Rim: two spots behind the throne that edge the towers, blades and figures (mood
  // tints them: red for anger, gold for respect). Fill: a faint cool top light so the carving reads.
  // Practicals: emerald braziers. Lightning: a hard blue-white wash for a beat.
  const hemi = new THREE.HemisphereLight(0x3a5670, 0x040608, 0.42); scene.add(hemi);
  const moon = new THREE.DirectionalLight(0x8fb0d8, 1.1); moon.position.set(-22, 20, 2); moon.target.position.set(2, 0, -8); scene.add(moon, moon.target);
  const winKey = new THREE.SpotLight(0xa9c6ea, 520, 80, 0.36, 0.7, 1.4); winKey.position.set(0, 16, -47); winKey.target.position.set(0, 0, -22); scene.add(winKey, winKey.target);
  // the lights below are FAKES (see FAKE_PARS): light objects kept only as data, never added to
  // the scene; their light is evaluated inside the lit materials
  const rims = [-1, 1].map(s => { const r = new THREE.SpotLight(0x9fc0dc, 160, 40, 0.4, 0.7, 1.3); r.position.set(s * 8, 12, THRONE_Z - 12); r.target.position.set(-s * 0.5, 5, THRONE_Z - 1); return r; });
  const fill = new THREE.SpotLight(0x8aa6c4, 45, 40, 0.3, 0.8, 1.2); fill.position.set(0, 15, THRONE_Z + 14); fill.target.position.set(0, 5.5, THRONE_Z - 2);
  const holoLight = new THREE.PointLight(new THREE.Color(0.2, 1, 0.55), 0, 12, 1.5); holoLight.position.set(0, 3, -6);
  const trialKey = { v: 0 };
  const key = new THREE.SpotLight(0xcfe6ff, 0, 40, 0.5, 0.8, 1.2); key.position.set(0, 16, -18); key.target.position.set(0, 2.5, -33);
  const fakeLights = [...brazierLights.map(b => b.L), ...rims, fill, holoLight, key];
  const FAKE_N = fakeLights.length;
  const fakeU = {
    fakePos: { value: fakeLights.map(() => V3(0, 0, 0)) }, fakeCol: { value: fakeLights.map(() => V3(0, 0, 0)) },
    fakeDir: { value: fakeLights.map(() => V3(0, 0, 0)) }, fakePar: { value: fakeLights.map(() => new THREE.Vector4()) },
    keyShadowMap: { value: null }, keyShadowOn: { value: 0 }, keyShadowBox: { value: new THREE.Vector4() },
    keyLight: { value: new THREE.Vector4(winKey.position.x, winKey.position.y, winKey.position.z, Math.cos(winKey.angle)) },
    fakeViewInv: { value: new THREE.Matrix4() },
  };
  const LIGHTS_BEGIN = THREE.ShaderChunk.lights_fragment_begin.replace("getSpotLightInfo( spotLight, geometryPosition, directLight );",
    "getSpotLightInfo( spotLight, geometryPosition, directLight );\n\t\tdirectLight.color *= keyShadowAt( geometryPosition, spotLight.coneCos );");
  const faked = new WeakSet();
  const BASE_OBC = THREE.Material.prototype.onBeforeCompile, BASE_KEY = THREE.Material.prototype.customProgramCacheKey;
  // add the fake lights to a lit material (chains any onBeforeCompile it already has)
  function injectFakes(m) {
    if (!m || faked.has(m) || m.userData.noFakeLights) return;
    if (!(m.isMeshStandardMaterial || m.isMeshLambertMaterial || m.isMeshPhongMaterial || m.isMeshToonMaterial)) return;
    faked.add(m);
    const prev = m.onBeforeCompile, chained = prev !== BASE_OBC;
    const prevKey = m.customProgramCacheKey !== BASE_KEY ? m.customProgramCacheKey.bind(m) : chained ? (() => prev.toString()) : (() => "");
    m.onBeforeCompile = function (sh, r) {
      if (chained) prev.call(this, sh, r);
      if (!sh.fragmentShader.includes("#include <lights_fragment_begin>") || !sh.fragmentShader.includes("#include <lights_pars_begin>")) return;
      Object.assign(sh.uniforms, fakeU);
      sh.uniforms.keyShadowZ = { value: m.userData.keyShadowZ ?? -26 };
      sh.fragmentShader = sh.fragmentShader.replace("#include <lights_pars_begin>", "#include <lights_pars_begin>\n" + FAKE_PARS(FAKE_N))
        .replace("#include <lights_fragment_begin>", LIGHTS_BEGIN + FAKE_LOOP);
    };
    m.customProgramCacheKey = () => prevKey() + "|fake" + FAKE_N;
    m.needsUpdate = true;
  }
  function injectAll(root) { root.traverse(o => { if (o.material) (Array.isArray(o.material) ? o.material : [o.material]).forEach(injectFakes); }); }
  const vTmp = V3(0, 0, 0);
  function updateFakes() {
    camera.updateMatrixWorld();
    const vm = camera.matrixWorldInverse;
    fakeU.fakeViewInv.value.copy(camera.matrixWorld);
    for (let i = 0; i < FAKE_N; i++) {
      const l = fakeLights[i];
      fakeU.fakePos.value[i].copy(l.position).applyMatrix4(vm);
      fakeU.fakeCol.value[i].set(l.color.r, l.color.g, l.color.b).multiplyScalar(l.visible ? l.intensity : 0);
      const p = fakeU.fakePar.value[i];
      if (l.isSpotLight) { fakeU.fakeDir.value[i].copy(l.position).sub(l.target.position).transformDirection(vm); p.set(l.distance, l.decay, Math.cos(l.angle), Math.cos(l.angle * (1 - l.penumbra))); }
      else p.set(l.distance, l.decay, -2, -2);
    }
  }

  // the throne's long shadow down the nave: baked once from the great-window key (a planar
  // projection of the throne's silhouette onto the floor, softened with distance) and applied to
  // that light alone, so no shadow map renders at run time. Tiers below medium and software GL
  // leave it off; ?shadow=1 forces it (look-dev check).
  const forceShadow = new URLSearchParams(location.search).get("shadow") === "1";
  if (Q.shadow || forceShadow) {
    const box = { x0: -14, x1: 14, z0: -41, z1: 31 }, W = 256, H = 640;
    fakeU.keyShadowBox.value.set(box.x0, box.z0, 1 / (box.x1 - box.x0), 1 / (box.z1 - box.z0));
    fakeU.keyShadowMap.value = bakeKeyShadow(renderer, throneCasters, hall, winKey.position, box, W, H);
    fakeU.keyShadowOn.value = 1;
  }
  mergeStatic(hall, stoneMat);

  // volumetric-looking shafts: additive cones with drifting noise and striations
  // all shafts are ONE merged mesh (per-shaft intensity, seed and colour per vertex)
  const shaftMul = { value: 1 };
  const shafts = [];
  function addShaft(from, to, r0, r1, I, col = new THREE.Color(0.42, 0.55, 0.64)) {
    const dir = to.clone().sub(from); const len = dir.length();
    const g = new THREE.CylinderGeometry(r0, r1, len, 24, 1, true);
    const n = g.attributes.position.count, sa = new Float32Array(n * 2), ca = new Float32Array(n * 3), seed = Math.random() * 10;
    for (let i = 0; i < n; i++) { sa[i * 2] = I; sa[i * 2 + 1] = seed; ca.set([col.r, col.g, col.b], i * 3); }
    g.setAttribute("aShaft", new THREE.BufferAttribute(sa, 2)); g.setAttribute("aColor", new THREE.BufferAttribute(ca, 3));
    const o = new THREE.Object3D();
    o.position.copy(from).add(to).multiplyScalar(0.5);
    o.quaternion.setFromUnitVectors(V3(0, 1, 0), dir.clone().normalize().negate());
    o.updateMatrix(); g.applyMatrix4(o.matrix);
    shafts.push(g);
  }
  const lowHaze = Q.haze === "low";
  const shaftZ = lowHaze ? [16, -16] : [24, 8, -8, -24];
  for (const z of shaftZ) { addShaft(V3(-13.8, 11, z), V3(-3.5, 0, z - 5), 1.2, 2.8, 0.13); addShaft(V3(13.8, 11, z - 4), V3(4.5, 0, z - 9), 1.2, 2.6, 0.06); }
  // the great window: a broad fan down past the throne onto the nave
  addShaft(V3(0, 15, -40.2), V3(0, 0, -15), 3.4, 7.5, 0.085, new THREE.Color(0.45, 0.6, 0.75));
  if (!lowHaze) for (const s of [-1, 1]) addShaft(V3(s * 2.4, 13, -40.2), V3(s * 7.5, 0, -22), 1.2, 3.2, 0.07, new THREE.Color(0.42, 0.56, 0.7));
  // merge: the ones the light profile keeps go first, so setLow only shortens the draw range
  const mergeKept = (list, keep, mat) => {
    const order = list.map((g, i) => [g, keep(i)]).sort((a, b) => b[1] - a[1]);
    const g = mergeGeometries(order.map(x => x[0]));
    const keptCount = order.filter(x => x[1]).reduce((s, x) => s + (x[0].index ? x[0].index.count : x[0].attributes.position.count), 0);
    const mesh = new THREE.Mesh(g, mat); mesh.frustumCulled = false; scene.add(mesh);
    return { mesh, keptCount };
  };
  const shaftMesh = mergeKept(shafts, (i) => !(i % 2) || i === shafts.length - 1,
    new THREE.ShaderMaterial({ uniforms: { uTime: G.uTime, uMul: shaftMul }, vertexShader: SHAFT_VM, fragmentShader: SHAFT_FM, transparent: true, depthWrite: false, blending: THREE.AdditiveBlending, side: THREE.DoubleSide }));

  // haze: ground mist sheets and faint depth cards so the hall reads in layers; a glow of
  // storm light in front of the great window that the throne cuts a silhouette out of
  const noiseTex = (() => {    // tileable fbm baked once: the haze samples it instead of computing noise per pixel
    const N = 128, d = new Uint8Array(N * N * 4);
    for (let j = 0; j < N; j++) for (let i = 0; i < N; i++) { const v = fbm((i / N) * 4, (j / N) * 4, 4, 61, 4); const k = (j * N + i) * 4; d[k] = d[k + 1] = d[k + 2] = Math.min(255, v * 255); d[k + 3] = 255; }
    const t = new THREE.DataTexture(d, N, N); t.wrapS = t.wrapT = THREE.RepeatWrapping; t.magFilter = t.minFilter = THREE.LinearFilter; t.needsUpdate = true; return t;
  })();
  const mistU = { uTime: G.uTime, uL: { value: 0 }, uNoise: { value: noiseTex }, uMul: { value: 1 } };
  const mists = [];
  function addMist(w, h, pos, rotX, I, col, kind) {
    const g = new THREE.PlaneGeometry(w, h);
    const n = g.attributes.position.count, ma = new Float32Array(n * 2), ca = new Float32Array(n * 3);
    for (let i = 0; i < n; i++) { ma[i * 2] = I; ma[i * 2 + 1] = kind; ca.set([col.r, col.g, col.b], i * 3); }
    g.setAttribute("aMist", new THREE.BufferAttribute(ma, 2)); g.setAttribute("aColor", new THREE.BufferAttribute(ca, 3));
    const o = new THREE.Object3D(); o.position.copy(pos); o.rotation.x = rotX; o.updateMatrix(); g.applyMatrix4(o.matrix);
    mists.push(g);
  }
  addMist(28, 88, V3(0, 0.35, 2), -Math.PI / 2, 0.16, new THREE.Color(0.26, 0.34, 0.42), 0);
  if (!lowHaze) addMist(28, 88, V3(0, 1.2, 2), -Math.PI / 2, 0.12, new THREE.Color(0.24, 0.32, 0.4), 0);
  for (const z of lowHaze ? [-12] : [22, 6, -12, -24]) addMist(22, 16, V3(0, 8, z), 0, 0.035, new THREE.Color(0.35, 0.45, 0.55), 1);
  addMist(16, 22, V3(0, 11, -39.2), 0, 0.3, new THREE.Color(0.38, 0.52, 0.68), 2);
  const mistMesh = mergeKept(mists, (i) => !(i % 2),
    new THREE.ShaderMaterial({ uniforms: mistU, vertexShader: MIST_VM, fragmentShader: MIST_FM, transparent: true, depthWrite: false, blending: THREE.AdditiveBlending, side: THREE.DoubleSide, fog: false }));

  // particles: dust and emerald embers
  const ptsPR = { value: pr * (window.innerHeight / 1080) };
  const pointSets = [];
  function makePoints(n, fill, uniforms) {
    const pos = new Float32Array(n * 3), org = new Float32Array(n * 3), seed = new Float32Array(n);
    for (let i = 0; i < n; i++) { fill(i, pos, org); seed[i] = Math.random(); }
    const g = new THREE.BufferGeometry();
    g.setAttribute("position", new THREE.BufferAttribute(pos, 3)); g.setAttribute("aOrigin", new THREE.BufferAttribute(org, 3)); g.setAttribute("aSeed", new THREE.BufferAttribute(seed, 1));
    const m = new THREE.ShaderMaterial({ uniforms: { uTime: G.uTime, uPR: ptsPR, uL: winU.uL, ...uniforms }, vertexShader: PTS_V, fragmentShader: PTS_F, transparent: true, depthWrite: false, blending: THREE.AdditiveBlending });
    const p = new THREE.Points(g, m); p.frustumCulled = false; scene.add(p); pointSets.push({ g, n }); return m;
  }
  const dustN = Q.dust;
  makePoints(dustN, (i, p) => {
    if (i % 2 === 0) { const z = shaftZ[(i / 2) % shaftZ.length | 0], t = Math.random(); p[i * 3] = -13.8 + 10.3 * t + (Math.random() - 0.5) * 3; p[i * 3 + 1] = 11 - 11 * t + (Math.random() - 0.5) * 2; p[i * 3 + 2] = z - 5 * t + (Math.random() - 0.5) * 3; }
    else { p[i * 3] = (Math.random() - 0.5) * 24; p[i * 3 + 1] = Math.random() * 12; p[i * 3 + 2] = -38 + Math.random() * 80; }
  }, { uSize: { value: 1.4 }, uRise: { value: 0 }, uColor: { value: new THREE.Color(0.48, 0.56, 0.66) } });
  const emberN = Q.ember;
  const emberMat = makePoints(emberN, (i, p, o) => { const b = brazierPos[i % brazierPos.length]; o[i * 3] = b.x + (Math.random() - 0.5) * 0.5; o[i * 3 + 1] = b.y + 2.0; o[i * 3 + 2] = b.z + (Math.random() - 0.5) * 0.5; p[i * 3] = o[i * 3]; p[i * 3 + 1] = o[i * 3 + 1]; p[i * 3 + 2] = o[i * 3 + 2]; },
    { uSize: { value: 1.6 }, uRise: { value: 1 }, uColor: { value: new THREE.Color(0.3, 1.6, 0.8) } });

  // trial
  const trial = createTrial(scene, holoRoot, ironMat, pr, { low });

  // ---------------------------------------------------------------- post
  let composer = null, bloom = null;
  // three passes: scene, bloom (its bright pass and blur chain run at half resolution and below),
  // and ONE combined pass for lens, tone mapping/output and grade
  const post = new ShaderPass(POST);
  post.material.toneMapped = false;   // it does the tone mapping itself
  {
    // MSAA samples and target type are the route the self-test proved (an M1 Mac in Chrome drew
    // no MAX-blended holograms through a multisampled target; such a GPU fails the test and
    // falls to the next step of the ladder)
    const rt = new THREE.WebGLRenderTarget(1, 1, { type: Q.targetType, samples: Q.msaa });
    composer = new EffectComposer(renderer, rt);
    composer.setPixelRatio(pr);
    composer.addPass(new RenderPass(scene, camera));
    if (Q.bloom !== "off") {
      bloom = new UnrealBloomPass(new THREE.Vector2(window.innerWidth / 2, window.innerHeight / 2), 0.5, 0.42, 0.82);
      // "half": the bright pass and blur chain at a quarter of the frame instead of half
      if (Q.bloom === "half") { const setSize = bloom.setSize.bind(bloom); bloom.setSize = (w, h) => setSize(Math.max(2, w / 2), Math.max(2, h / 2)); }
      composer.addPass(bloom);
    }
    composer.addPass(post);
  }

  // ---------------------------------------------------------------- camera rig
  const rig = { pos: V3(0, 2.0, 46), look: V3(0, 5, -30), mode: "free", fov: 35, path: null, orbit: null, drift: 1 };
  const shake = { impulse: 0 };
  const SHOTS = {
    summonsStart: [V3(0, 1.7, 47), V3(0, 6.0, -30)],
    summons: [V3(0, 2.3, 24), V3(0, 6.0, -33)],
    throne: [V3(1.2, 3.4, -6), V3(0, 6.0, -34)],
    table: [V3(-3.8, 5.6, 9.2), V3(1.0, 2.6, -6.2)],          // ~11 degrees down: vignette layers separate
    tableClose: [V3(-2.4, 4.8, 4.4), V3(0.7, 2.8, -6.2)],
    wide: [V3(0, 7.5, 24), V3(0, 3.5, -20)],
    trial: [V3(-4.6, 3.1, 6.6), V3(1.0, 2.8, -9.5)],
    trialClose: [V3(-2.2, 3.6, 2.4), V3(0.6, 3.2, -8)],
  };
  // Address framing: solved so the seat region (SLOT, a seated figure's head and torso) fills a
  // target rect on screen. main.js sizes and places #avatar-slot from avatarRect() every frame, so
  // the slot is exactly the projected seat; the target only sets how big it reads. It uses the
  // HUD's own design scale (main.js fitHud: 1920-wide canvas on 16:9, 1600-wide on 4:3, scaled
  // by min(w/designW, h/1080)): 360x460 design units, centred, 214 up from the bottom (clear of
  // the caption strip and of main.js's 200-unit floor), so the slot keeps one size relative to
  // the type at every aspect.
  const SLOT_DESIGN = { w: 360, h: 460, bottom: 214 };
  function slotScreen() {
    const w = window.innerWidth, h = window.innerHeight;
    const designW = w / h < 1.6 ? 1600 : 1920, S = Math.min(w / designW, h / 1080);
    const sw = SLOT_DESIGN.w * S, sh = SLOT_DESIGN.h * S;
    return { x: (w - sw) / 2, y: h - (SLOT_DESIGN.bottom + SLOT_DESIGN.h) * S, w: sw, h: sh };
  }
  function slotWorldCentre() { return V3(0, SLOT.seat + SLOT.h / 2 - 0.12, THRONE_Z + SLOT.z + 0.4); }
  const solveCam = new THREE.PerspectiveCamera();
  function throneFrame(camY = 2.9, push = 1) {
    const r = slotScreen(), vw = window.innerWidth, vh = window.innerHeight;
    const C = slotWorldCentre(), top = C.clone(), bot = C.clone();
    top.y += SLOT.h / 2; bot.y -= SLOT.h / 2;
    const cx = ((r.x + r.w / 2) / vw) * 2 - 1, cy = 1 - ((r.y + r.h / 2) / vh) * 2, hN = (r.h / vh) * 2;
    solveCam.fov = camera.fov; solveCam.aspect = camera.aspect; solveCam.near = 0.1; solveCam.far = 200; solveCam.updateProjectionMatrix();
    const tv = Math.tan((camera.fov * Math.PI) / 360);
    let D = SLOT.h / (hN * tv), X = 0, pitch = 0;
    const look = V3(0, 0, 0), p = V3(0, 0, 0);
    for (let i = 0; i < 8; i++) {
      solveCam.position.set(X, camY, C.z + D);
      look.set(X, camY + Math.sin(pitch) * 20, C.z + D - Math.cos(pitch) * 20);
      solveCam.lookAt(look); solveCam.updateMatrixWorld();
      const pt = p.copy(top).project(solveCam).y, pb = p.copy(bot).project(solveCam).y, pc = p.copy(C).project(solveCam);
      D *= (pt - pb) / hN;
      pitch += Math.atan((pc.y - cy) * tv) * 0.9;
      X += (pc.x - cx) * D * tv * camera.aspect * 0.9;
    }
    // push < 1 frames wider (same slot centre), for the approach before the close-up
    const pos = V3(X, camY, C.z + D / push);
    const lk = V3(X, camY + Math.sin(pitch) * 20, C.z + D / push - Math.cos(pitch) * 20);
    return [pos, lk];
  }
  let moveTween = null;
  function moveTo(pos, look, dur, inst, { arc = 0, ease = "power2.inOut", side = 0 } = {}) {
    if (moveTween) moveTween.kill();
    rig.mode = "free"; rig.path = null; rig.orbit = null; rig.named = null;
    if (inst || dur <= 0) { rig.pos.copy(pos); rig.look.copy(look); return; }
    const p0 = rig.pos.clone(), l0 = rig.look.clone();
    const ctrl = p0.clone().lerp(pos, 0.5); ctrl.y += arc; ctrl.x += side;
    const u = { v: 0 };
    moveTween = gsap.to(u, {
      v: 1, duration: dur, ease,
      onUpdate: () => {
        const t = u.v, a = (1 - t) * (1 - t), b = 2 * (1 - t) * t, c = t * t;
        rig.pos.set(a * p0.x + b * ctrl.x + c * pos.x, a * p0.y + b * ctrl.y + c * pos.y, a * p0.z + b * ctrl.z + c * pos.z);
        rig.look.lerpVectors(l0, look, gsap.parseEase("power1.inOut")(t));
      },
    });
  }
  function shot(name, dur, inst, opts) { const s = SHOTS[name]; moveTo(s[0], s[1], dur, inst, opts); }
  function flyover(inst) {
    if (moveTween) moveTween.kill();
    const c = holoRoot.position;
    const P = [V3(-1.0, 6.2, 8.5), V3(4.6, 3.8, 4.6), V3(4.4, 3.0, -2.6), V3(0.6, 3.6, -5.6), V3(-4.6, 4.6, 4.4)].map(v => v.add(c));
    const L = [V3(0, 0.3, 0), V3(-0.4, 0.4, -0.7), V3(-0.8, 0.6, -1.4), V3(-0.4, 0.3, 0.4), V3(0.5, 0.2, -0.2)].map(v => v.add(c));
    const cp = new THREE.CatmullRomCurve3([rig.pos.clone(), ...P], false, "centripetal");
    const cl = new THREE.CatmullRomCurve3([rig.look.clone(), ...L], false, "centripetal");
    rig.mode = "free";
    if (inst) { rig.pos.copy(P[P.length - 1]); rig.look.copy(L[L.length - 1]); return; }
    const u = { v: 0 };
    moveTween = gsap.to(u, { v: 1, duration: 9.5, ease: "sine.inOut", onUpdate: () => { cp.getPointAt(u.v, rig.pos); cl.getPointAt(u.v, rig.look); } });
  }
  function orbit(seconds, inst) {
    if (moveTween) moveTween.kill();
    const c = holoRoot.position.clone().add(V3(0, 1.0, 0));
    const off = rig.pos.clone().sub(c);
    const r = Math.max(7, Math.hypot(off.x, off.z));
    const a0 = Math.atan2(off.x, off.z);
    const st = { a: a0, r: Math.hypot(off.x, off.z), y: rig.pos.y, k: 0 };
    rig.mode = "orbit"; rig.orbit = { c, st };
    if (inst) { st.r = r; st.y = 5.2; return; }
    moveTween = gsap.to(st, { r: 8.5, y: 5.2, duration: Math.max(1, seconds || 2), ease: "power2.inOut" });
  }

  // ---------------------------------------------------------------- mood & storm
  const mood = { a: 0.0, m: 0, r: 0, ta: 0, tm: 0, tr: 0 };
  const light = { exposure: { v: 1 }, L: { v: 0 }, next: 4 + Math.random() * 4, flash: { v: 0 }, aberr: { v: 0 }, glitch: { v: 0 }, gold: { v: 0 }, red: { v: 0 }, scanY: { v: -1 } };
  function strike(intensity = 1) {
    const tl = gsap.timeline();
    const peaks = 2 + Math.floor(Math.random() * 2);
    for (let i = 0; i < peaks; i++) {
      tl.to(light.L, { v: intensity * (i === 0 ? 1 : 0.5 + Math.random() * 0.5), duration: 0.04, ease: "none" });
      tl.to(light.L, { v: 0.08, duration: 0.07 + Math.random() * 0.1, ease: "power2.out" });
    }
    tl.to(light.L, { v: 0, duration: 1.2, ease: "power2.out" });
    // the bolt itself: visible only on the bright pulses, a new shape each strike
    winU.uBoltSeed.value = Math.random() * 100;
    const bt = gsap.timeline();
    for (let i = 0; i < peaks; i++) { bt.set(winU.uBolt, { value: intensity * (i ? 0.7 : 1) }, i * 0.14); bt.set(winU.uBolt, { value: 0 }, i * 0.14 + 0.07); }
    fx.thunder && fx.thunder(intensity, 0.3 + Math.random() * 1.2);
  }

  // ---------------------------------------------------------------- hologram control
  let current = null;           // chapter object
  let focusPart = null;
  const holoState = { mapOn: false };
  function setPresence(v, inst, dur = 1.2) { if (inst) presence.value = v; else gsap.to(presence, { value: v, duration: dur, overwrite: true }); }
  function hideChapter(c, inst) {
    if (!c) return;
    if (inst) { c.U.uBuild.value = 0; c.group.visible = false; return; }
    gsap.to(c.U.uBuild, { value: 0, duration: 0.7, ease: "power2.in", overwrite: true, onComplete: () => { if (c !== current) c.group.visible = false; } });
  }
  function showChapter(id, inst) {
    const c = chapters[id]; if (!c) return;
    if (current && current !== c) hideChapter(current, inst);
    current = c; setFocus(null, true);
    c.group.visible = true; c.U.uOpacity.value = holoState.mapOn ? 0 : 1;
    setPresence(holoState.mapOn ? 0.8 : 1, inst);
    gsap.killTweensOf(c.U.uBuild);
    if (inst) { c.U.uBuild.value = 1; return; }
    c.U.uBuild.value = 0;
    gsap.to(c.U.uBuild, { value: 1, duration: 2.1, ease: "power2.out", delay: 0.45 });
    light.scanY.v = 0; gsap.fromTo(light.scanY, { v: 0 }, { v: 1, duration: 2.1, ease: "power2.out", delay: 0.45, onComplete: () => (light.scanY.v = -1) });
    gsap.fromTo(tableEmissive, { value: 2.2 }, { value: 0.9, duration: 1.6 });
    fx.build && fx.build();
  }
  function setFocus(pid, inst) {
    focusPart = null;
    if (!current) return;
    for (const k in current.parts) {
      const p = current.parts[k], on = pid && k === pid, dim = pid && !on ? 1 : 0;
      if (on) focusPart = p;
      if (inst) { p.m.u.uHi.value = on ? 1 : 0; p.m.u.uDim.value = dim; }
      else { gsap.to(p.m.u.uHi, { value: on ? 1 : 0, duration: 0.8, overwrite: true }); gsap.to(p.m.u.uDim, { value: dim, duration: 0.8, overwrite: true }); }
    }
  }
  function partWorld(p) { return p.anchor.clone().add(holoRoot.position); }

  function mapView(view, inst) {
    const on = view === "latveria";
    holoState.mapOn = on;
    const T = terrain;
    gsap.killTweensOf([T.U.uBuild, T.U.uRise]);
    Object.values(T.markers).forEach(m => gsap.killTweensOf(m.show));
    if (on) {
      T.group.visible = true;
      if (current) inst ? (current.U.uOpacity.value = 0) : gsap.to(current.U.uOpacity, { value: 0, duration: 0.8, overwrite: true });
      setPresence(0.8, inst);
      if (inst) { T.U.uBuild.value = 1; T.U.uRise.value = 1; Object.values(T.markers).forEach(m => (m.show.value = 1)); T.border.opacity = 0.9; flyover(true); return; }
      T.U.uBuild.value = 0; T.U.uRise.value = 0.05;
      gsap.to(T.U.uBuild, { value: 1, duration: 1.8, ease: "power2.out", delay: 0.3 });
      gsap.to(T.U.uRise, { value: 1, duration: 2.4, ease: "power3.inOut", delay: 0.8 });
      Object.values(T.markers).forEach((m, i) => gsap.to(m.show, { value: 1, duration: 0.6, delay: 2.2 + i * 0.5, onStart: () => fx.lock && fx.lock() }));
      gsap.fromTo(T.border, { opacity: 0 }, { opacity: 0.9, duration: 1, delay: 3.4 });
      fx.build && fx.build(1.2);
      flyover(false);
    } else {
      if (current) inst ? (current.U.uOpacity.value = 1) : gsap.to(current.U.uOpacity, { value: 1, duration: 1.2, delay: 0.6, overwrite: true });
      setPresence(current ? 1 : 0, inst);
      if (inst) { T.U.uBuild.value = 0; T.group.visible = false; Object.values(T.markers).forEach(m => (m.show.value = 0)); T.border.opacity = 0; return; }
      Object.values(T.markers).forEach(m => gsap.to(m.show, { value: 0, duration: 0.4 }));
      gsap.to(T.border, { opacity: 0, duration: 0.4 });
      gsap.to(T.U.uRise, { value: 0.02, duration: 1.0, ease: "power2.in" });
      gsap.to(T.U.uBuild, { value: 0, duration: 1.2, ease: "power2.in", delay: 0.4, onComplete: () => { if (!holoState.mapOn) T.group.visible = false; } });
    }
  }

  // ---------------------------------------------------------------- scenes
  let sceneName = null;
  function enterScene(name, inst) {
    const prev = sceneName; sceneName = name;
    trial.showTrack(name === "trial", inst);
    if (name !== "trial") trial.rune.visible = false;
    if (name === "summons") {
      if (inst) shot("summons", 0, true);
      else { rig.pos.copy(SHOTS.summonsStart[0]); rig.look.copy(SHOTS.summonsStart[1]); shot("summons", 9, false, { ease: "power1.out" }); strike(1.0); }
      gsap.fromTo(light.gold, { v: inst ? 0 : 0 }, { v: 0, duration: 0.01 });
    } else if (name === "throne") {
      { const [p, l] = throneFrame(2.9, 0.55); moveTo(p, l, 3.2, inst, { arc: 1.6, ease: "power3.inOut" }); }
      if (!inst) { gsap.fromTo(light.gold, { v: 0 }, { v: 1, duration: 1.2, delay: 2.0, yoyo: true, repeat: 1, repeatDelay: 2.4, ease: "sine.inOut" }); }
    } else if (name === "chronicle") {
      shot("table", 2.6, inst, { arc: 2.0, side: -1.5 });
    } else if (name === "trial") {
      if (current) hideChapter(current, inst);
      if (holoState.mapOn) mapView("off", inst);
      setPresence(0.6, inst);
      shot("trial", 3.4, inst, { arc: 1.4, side: -2.5, ease: "power2.inOut" });
      if (!inst) { strike(1.2); gsap.fromTo(light.red, { v: 0 }, { v: 1, duration: 2, delay: 1 }); gsap.fromTo(trialKey, { v: 0 }, { v: 1, duration: 2.5, delay: 1.2 }); } else { light.red.v = 1; trialKey.v = 1; }
      key.position.set(2.5, 10, trial.STEPS[3].z + 5); key.target.position.set(trial.STEPS[0].x, 1.5, (trial.STEPS[0].z + trial.STEPS[3].z) / 2);
    }
    if (name !== "trial") { light.red.v = 0; trialKey.v = 0; key.position.set(0, 16, -18); key.target.position.set(0, 2.5, -33); }
  }
  function cameraShot(name, seconds, inst) {
    const d = Math.max(0.3, +seconds || 2);
    if (name === "orbit") return orbit(d, inst);
    if (name === "close") {
      if (sceneName === "throne" || sceneName === "summons") { const [p, l] = throneFrame(); moveTo(p, l, d, inst, { ease: "power3.inOut", arc: 0.8 }); rig.named = "throneClose"; return; }
      if (sceneName === "trial") return shot("trialClose", d, inst);
      return shot("tableClose", d, inst);
    }
    if (name === "table") return shot("table", d, inst);
    if (name === "wide") return shot("wide", d, inst);
    console.warn("[doom] unknown shot", name);
  }

  // ---------------------------------------------------------------- frame
  const tmpV = V3(0, 0, 0);
  let lastT = performance.now() / 1000;
  const baseFov = 35, refAspect = 16 / 9;
  function fitCamera() {
    const w = window.innerWidth, h = window.innerHeight;
    renderer.setSize(w, h, false);
    composer.setSize(w, h);
    camera.aspect = w / h;
    // keep horizontal coverage on narrower screens (4:3 iPad) instead of cropping the sides
    if (camera.aspect < refAspect) {
      const hf = 2 * Math.atan(Math.tan((baseFov * Math.PI) / 360) * refAspect);
      camera.fov = (2 * Math.atan(Math.tan(hf / 2) / camera.aspect) * 180) / Math.PI;
      camera.fov = Math.min(camera.fov, 46);
    } else camera.fov = baseFov;
    camera.updateProjectionMatrix();
    post.uniforms.uRes.value.set(w, h);
    ptsPR.value = renderer.getPixelRatio() * (h / 1080);
    if (rig.named === "throneClose" && !(moveTween && moveTween.isActive())) { const [p, l] = throneFrame(); rig.pos.copy(p); rig.look.copy(l); rig.named = "throneClose"; }
  }
  fitCamera();
  window.addEventListener("resize", fitCamera);

  // drop to the light profile at runtime (auto-selected on slow GPUs, e.g. older iPads)
  let isLow = low;
  const lowListeners = [];
  function setLow(force = false) {
    if (isLow || (soft && !force)) return; isLow = true;
    if (bloom) bloom.enabled = false;
    for (const rt of [composer.renderTarget1, composer.renderTarget2]) { rt.samples = 0; rt.dispose(); }
    applyPixelRatio();
    brazierLights.forEach(b => { if (!b.keep) b.L.visible = false; });   // fakes: zero intensity, no recompile
    shaftMesh.mesh.geometry.setDrawRange(0, shaftMesh.keptCount);
    pointSets.forEach(ps => ps.g.setDrawRange(0, Math.floor(ps.n * 0.25)));
    // tell the holograms (and anyone else listening) so they can drop detail too
    for (const o of [chapters, terrain]) { try { o && typeof o.setLow === "function" && o.setLow(); } catch {} }
    try { trial && typeof trial.setLow === "function" && trial.setLow(true); } catch {}
    for (const fn of lowListeners) { try { fn(); } catch {} }
    mistMesh.mesh.geometry.setDrawRange(0, mistMesh.keptCount);
  }
  // pixel ratio = the tier's cap (1 at most once switched to the light profile) x resolution scale
  function applyPixelRatio() {
    const p = (isLow ? Math.min(basePR, 1) : basePR) * resScale;
    if (Math.abs(p - renderer.getPixelRatio()) < 1e-3) return;
    renderer.setPixelRatio(p); composer.setPixelRatio(p);
    fitCamera();
  }

  // smooth value noise for the handheld drift (1-D, cheap)
  const nz = (x) => { const i = Math.floor(x), f = x - i, u = f * f * (3 - 2 * f); const a = Math.sin(i * 127.1) * 43758.5453, b = Math.sin((i + 1) * 127.1) * 43758.5453; return ((a - Math.floor(a)) * (1 - u) + (b - Math.floor(b)) * u) * 2 - 1; };
  const camState = { roll: 0, prev: V3(0, 0, 0), vel: V3(0, 0, 0), first: true };
  const RIM_STEEL = new THREE.Color(0.62, 0.75, 0.88), RIM_RED = new THREE.Color(1.0, 0.16, 0.08), RIM_WARM = new THREE.Color(0.85, 0.78, 0.6);
  const camRight = V3(0, 0, 0);
  // A lost context (iOS under memory pressure, a GPU reset) would leave a black canvas for good.
  // three.js prevents the default and rebuilds its GL state on restore; frames are skipped while
  // it is lost, and listeners (the page's notice) hear of both.
  let contextLost = false;
  const contextListeners = [];
  canvas.addEventListener("webglcontextlost", (e) => {
    e.preventDefault();
    contextLost = true;
    console.warn("[doom/gpu] webglcontextlost: rendering paused");
    for (const fn of contextListeners) { try { fn(true); } catch {} }
  });
  canvas.addEventListener("webglcontextrestored", () => {
    contextLost = false;
    console.warn("[doom/gpu] webglcontextrestored: rebuilding and rendering again");
    // the composer's targets were made on the old context: three re-creates them on next use
    for (const fn of contextListeners) { try { fn(false); } catch {} }
  });

  function frame() {
    if (contextLost) return;
    const now = performance.now() / 1000;
    const dt = Math.min(0.5, now - lastT); lastT = now;
    const t = now;
    G.uTime.value = t % 1000;
    // mood easing
    const k = 1 - Math.exp(-dt * 1.6);
    mood.a += (mood.ta - mood.a) * k; mood.m += (mood.tm - mood.m) * k; mood.r += (mood.tr - mood.r) * k;
    // storm: anger brings the strikes closer together and the clouds faster
    light.next -= dt;
    if (light.next <= 0) { strike(0.55 + Math.random() * 0.45 + mood.a * 0.3); light.next = (11 - mood.a * 8) * (0.6 + Math.random() * 0.8); }
    const L = light.L.v;
    winU.uL.value = L; winU.uStorm.value = 0.35 + mood.a; mistU.uL.value = L;
    moon.intensity = 1.1 + L * 9;
    winKey.intensity = 520 * (1 + L * 4) * (1 - mood.a * 0.15);
    hemi.intensity = 0.42 - mood.a * 0.12 + L * 0.9;
    shaftMul.value = (1 + L * 5) * (0.9 + mood.a * 0.3);
    mistU.uMul.value = 1 + mood.a * 0.25;
    // braziers: layered flicker, harsher with anger
    const flickAmp = 0.14 + mood.a * 0.35;
    for (const b of brazierLights) { const f = Math.sin(t * 7.3 + b.seed) * Math.sin(t * 13.1 + b.seed * 2) * 0.6 + Math.sin(t * 23.7 + b.seed) * 0.25 + nz(t * 9 + b.seed * 5) * 0.35; b.L.intensity = b.base * (1 + mood.a * 0.4) * (1 + f * flickAmp); }
    flameU.uI.value = 2.0 + mood.a * 1.6;
    haloU.uOpacity.value = 0.75 + 0.25 * Math.sin(t * 11.0) * Math.sin(t * 6.3);
    emberMat.uniforms.uRise.value = 1 + mood.a * 0.8 + mood.m * 0.4;
    // gold for royal moments and respect; rim light carries the mood
    const gold = Math.max(light.gold.v, mood.r);
    crestMat.color.copy(EMERALD).lerp(GOLD, gold).multiplyScalar(1.3 + gold * 0.5 + L * 1.2);
    throneInlay.emissive.copy(EMERALD).lerp(GOLD, gold); throneInlay.emissiveIntensity = 1.1 + gold * 0.9;
    seamMat.emissive.copy(throneInlay.emissive); seamMat.emissiveIntensity = 0.55 + gold * 0.35 + L * 0.6;
    key.intensity = trialKey.v > 0 ? trialKey.v * 160 : gold * 5;
    key.color.setRGB(0.81, 0.9, 1.0).lerp(GOLD, trialKey.v > 0 ? 0 : 0.8);
    const rc = RIM_STEEL.clone().lerp(RIM_WARM, mood.m * 0.35).lerp(GOLD, gold * 0.7).lerp(RIM_RED, Math.min(1, mood.a * 0.85));
    for (const r of rims) { r.color.copy(rc); r.intensity = 160 * (1 + mood.a * 1.6 + gold * 0.3) + L * 900; }
    fill.color.setRGB(0.54, 0.65, 0.77).lerp(GOLD, gold * 0.3); fill.intensity = 45 * (1 + gold * 0.3);
    // hologram
    holoLight.intensity = presence.value * 9 * (0.9 + 0.1 * Math.sin(t * 9));
    coneI.value = presence.value * 0.45;
    cone.visible = coneI.value > 0.001;
    tableTop.emissiveIntensity = tableEmissive.value * (0.4 + presence.value * 0.8);
    if (light.scanY.v >= 0) { scanRing.position.y = light.scanY.v * 3.4; scanMat.opacity = Math.sin(Math.PI * light.scanY.v) * 0.9; } else scanMat.opacity = 0;
    scanRing.visible = scanMat.opacity > 0.001;
    for (const id in chapters) { const c = chapters[id]; if (!c.group.visible) continue; for (const pid in c.parts) for (const s of c.parts[pid].spin) { if (s.sway) s.obj.rotation.y = 0.35 + Math.sin(t * 0.5) * 0.35; else s.obj.rotation[s.axis] += dt * s.speed; } }
    terrain.update(t);
    trial.update(t, dt, camera);
    // camera: handheld drift at rest (noise, not sines), a bank into lateral moves for weight
    if (rig.mode === "orbit" && rig.orbit) {
      const { c, st } = rig.orbit; st.a += dt * 0.12;
      rig.pos.set(c.x + Math.sin(st.a) * st.r, st.y, c.z + Math.cos(st.a) * st.r); rig.look.copy(c);
    }
    if (camState.first) { camState.prev.copy(rig.pos); camState.first = false; }
    if (dt > 0) camState.vel.copy(rig.pos).sub(camState.prev).divideScalar(Math.max(dt, 1e-3));
    if (camState.vel.lengthSq() > 900) camState.vel.set(0, 0, 0);   // a cut or seek, not a move: no bank
    camState.prev.copy(rig.pos);
    camera.position.copy(rig.pos);
    const br = 0.03 * rig.drift;
    camera.position.x += nz(t * 0.23) * br + nz(t * 0.61 + 17) * br * 0.35;
    camera.position.y += nz(t * 0.19 + 5) * br * 0.7;
    const sh = Math.max(0, mood.a - 0.45) * 0.012 + shake.impulse;   // anger: a faint tremor, not a shake
    if (sh > 0.0005) {
      camera.position.x += (Math.sin(t * 41.3) * 0.6 + Math.sin(t * 67.1) * 0.4) * sh;
      camera.position.y += (Math.sin(t * 53.7) * 0.6 + Math.sin(t * 31.9) * 0.4) * sh;
    }
    shake.impulse *= Math.exp(-dt * 5);
    tmpV.copy(rig.look);
    tmpV.x += nz(t * 0.17 + 40) * br * 1.6; tmpV.y += nz(t * 0.21 + 70) * br * 1.2;
    if (sh > 0.0005) tmpV.y += Math.sin(t * 47.0) * sh * 0.5;
    camera.up.set(0, 1, 0);
    camera.lookAt(tmpV);
    camRight.set(1, 0, 0).applyQuaternion(camera.quaternion);
    const lateral = THREE.MathUtils.clamp(camState.vel.dot(camRight), -14, 14);
    const rollT = -lateral * 0.0035 + nz(t * 0.13 + 90) * 0.0025 * rig.drift;
    camState.roll += (rollT - camState.roll) * (1 - Math.exp(-dt * 3));
    camera.rotateZ(camState.roll);
    // post: aberration only on impacts; grade carries the mood
    const PU = post.uniforms;
    PU.uTime.value = t % 100;
    PU.uAberr.value = light.aberr.v;
    PU.uGlitch.value = light.glitch.v;
    PU.uFlash.value = light.flash.v + L * 0.04;
    PU.uVig.value = 1.0 + mood.a * 0.25;
    PU.uRed.value = light.red.v * (0.3 + mood.a * 0.7) + Math.max(0, mood.a - 0.5) * 0.5;
    PU.uWarm.value = mood.m * 0.6;
    PU.uGold.value = gold * 0.5;
    G.uGlitch.value = light.glitch.v;
    renderer.toneMappingExposure = PU.uExposure.value = light.exposure.v * (1 + L * 0.25);
    if (bloom) bloom.strength = 0.5 + mood.a * 0.15 + L * 0.3;
    updateFakes();
    renderer.info.autoReset = false; renderer.info.reset();
    composer.render(dt);
    lastInfo.calls = renderer.info.render.calls; lastInfo.tris = renderer.info.render.triangles;
    // software GL: wait for the frame to finish so GPU work never queues up behind the page
    if (soft) { const gl = renderer.getContext(); gl.readPixels(0, 0, 1, 1, gl.RGBA, gl.UNSIGNED_BYTE, syncPx); }
  }
  const syncPx = new Uint8Array(4);
  const lastInfo = { calls: 0, tris: 0 };

  function reset() {
    if (moveTween) moveTween.kill();
    rig.mode = "free"; rig.orbit = null;
    rig.pos.copy(SHOTS.summonsStart[0]); rig.look.copy(SHOTS.summonsStart[1]);
    for (const id in chapters) { const c = chapters[id]; c.U.uBuild.value = 0; c.U.uOpacity.value = 1; c.group.visible = false; for (const p in c.parts) { c.parts[p].m.u.uHi.value = 0; c.parts[p].m.u.uDim.value = 0; } }
    current = null; focusPart = null; holoState.mapOn = false;
    terrain.group.visible = false; terrain.U.uBuild.value = 0; terrain.U.uRise.value = 0; Object.values(terrain.markers).forEach(m => (m.show.value = 0)); terrain.border.opacity = 0;
    presence.value = 0; tableEmissive.value = 0.35;
    trialKey.v = 0; key.position.set(0, 16, -18); key.target.position.set(0, 2.5, -33);
    light.exposure.v = 1; light.L.v = 0; light.flash.v = 0; light.aberr.v = 0; light.glitch.v = 0; light.gold.v = 0; light.red.v = 0; light.scanY.v = -1;
    mood.a = mood.ta = 0; mood.m = mood.tm = 0; mood.r = mood.tr = 0;
    shake.impulse = 0; camState.first = true; camState.roll = 0;
    sceneName = null;
    trial.reset();
  }

  const project = (v) => {
    // tolerant: Vector3, {x,y,z} or [x,y,z]; anything else returns null instead of throwing
    if (!v) return null;
    const p = v.isVector3 ? v.clone() : Array.isArray(v) ? V3(+v[0], +v[1], +v[2]) : V3(+v.x, +v.y, +v.z);
    if (!Number.isFinite(p.x) || !Number.isFinite(p.y) || !Number.isFinite(p.z)) return null;
    p.project(camera);
    return { x: (p.x * 0.5 + 0.5) * window.innerWidth, y: (-p.y * 0.5 + 0.5) * window.innerHeight, behind: p.z > 1 };
  };

  // fake lights reach every lit material in the scene: hall, holograms, trial (chained onto any
  // onBeforeCompile those already have). warmup() repeats this for materials made later.
  injectAll(scene);

  // Every program of every scene (holograms, map, trial included) compiles here, with everything
  // made visible for the duration; one full composer frame then uploads every texture and builds
  // the post programs. main.js awaits it while the enter gate shows.
  // The real-frame check (after the self-test, which only draws synthetic quads): the first
  // chapter's MAX-blended surfaces, fully built, are drawn with the whole hall through the chosen
  // route and through the multisample-free routes, from a close camera on the table. The emerald
  // a route shows over the same frame without them is its hologram signal; a route showing under half of the
  // best one's has lost the holograms, so the composer drops to the best route (MSAA off, and
  // 8-bit if half-float lost them too). Inconclusive (no route shows the hologram) changes nothing.
  function checkRealFrame() {
    const HF = THREE.HalfFloatType, UB = THREE.UnsignedByteType;
    const cur = { samples: Q.msaa, type: Q.targetType };
    const routes = [cur];
    if (cur.samples > 0) routes.push({ samples: 0, type: cur.type });
    if (cur.type === HF) routes.push({ samples: 0, type: UB });
    if (routes.length < 2) return;
    const c = chapters[CHAPTERS[0].id]; if (!c) return;
    const U = c.U, saved = { vis: c.group.visible, build: U.uBuild.value, op: U.uOpacity.value, dis: U.uDis.value, disP: U.uDisP.value, f0: U.uFront0.value };
    const t0 = performance.now();
    const cam = new THREE.PerspectiveCamera(40, 1, 0.1, 100);
    cam.position.copy(holoRoot.position).add(V3(0, 2.6, 6.2)); cam.lookAt(holoRoot.position.clone().add(V3(0, 1.3, 0))); cam.updateMatrixWorld();
    if (Q.holoBlend !== "max") return;
    let base, withHolo; const hid = [];
    try {
      U.uOpacity.value = 0; c.group.visible = false;
      base = frameGreen(renderer, scene, cam, routes);
      c.group.visible = true; U.uBuild.value = 1; U.uOpacity.value = 1;
      // only the MAX-blended surfaces: the lines and motes are additive and survive the routes
      // that lose the surfaces, so they would hide the loss in the average
      c.group.traverse(o => { if (o.isMesh || o.isLine || o.isPoints) { hid.push([o, o.visible]); o.visible = !!o.material && o.material.blendEquation === THREE.MaxEquation && o.material.blending === THREE.CustomBlending; } });
      withHolo = frameGreen(renderer, scene, cam, routes);
    } finally {
      for (const [o, v] of hid) o.visible = v;
      U.uBuild.value = saved.build; U.uDis.value = saved.dis; U.uDisP.value = saved.disP; U.uFront0.value = saved.f0;
      U.uOpacity.value = saved.op; c.group.visible = saved.vis;
    }
    const sig = withHolo.map((g, i) => (Number.isFinite(g) && Number.isFinite(base[i]) ? g - base[i] : 0));
    const name = (r) => `msaa${r.samples}/${r.type === HF ? "half-float" : "8-bit"}`;
    // the best route = the first (highest quality) one within 10% of the strongest signal
    const top = Math.max(...sig); const best = Math.max(0, sig.findIndex(v => v >= 0.9 * top));
    let verdict;
    if (top < 0.004) verdict = "inconclusive: keep";
    else if (sig[0] >= 0.5 * sig[best]) verdict = "keep";
    else {
      const r = routes[best];
      for (const rt of [composer.renderTarget1, composer.renderTarget2]) { rt.samples = r.samples; rt.texture.type = r.type; rt.dispose(); }
      Object.assign(Q, { msaa: r.samples, targetType: r.type, target: r.type === HF ? "half-float" : "8-bit" });
      profile.why.push(`real-frame check: ${name(cur)} lost the holograms -> ${name(r)}`);
      if (cur.samples > 0 && r.samples === 0) {
        rememberNoMsaa(profile.probe.renderer);
        // the calmer no-MSAA look (gpu.js noMsaaLook), applied to the hall already built
        const calm = noMsaaLook({ bloom: Q.bloom }, basePR);
        if (bloom && Q.bloom === "full" && calm.bloom === "half") { const setSize = bloom.setSize.bind(bloom); bloom.setSize = (w, h) => setSize(Math.max(2, w / 2), Math.max(2, h / 2)); }
        Object.assign(Q, { bloom: calm.bloom, pixelRatio: calm.pixelRatio });
        basePR = calm.pixelRatio; applyPixelRatio(); fitCamera();
      }
      verdict = `switched to ${name(r)}`;
    }
    console.info(`[doom/gpu] real-frame check ${routes.map((r, i) => `${name(r)}=${sig[i].toFixed(4)}`).join(" ")} -> ${verdict} | ${(performance.now() - t0).toFixed(1)}ms`);
  }

  let warm = null;
  function warmup(onProgress) {
    if (warm) return warm;
    const prog = (p) => { try { typeof onProgress === "function" && onProgress(p); } catch {} };
    warm = (async () => {
      prog(0.02);
      injectAll(scene);
      const hidden = [];
      scene.traverse(o => { if (!o.visible) { hidden.push(o); o.visible = true; } });
      try {
        if (typeof renderer.compileAsync === "function") {
          let done = false; const t0 = performance.now();
          const creep = setInterval(() => { if (!done) prog(0.05 + 0.75 * (1 - Math.exp(-(performance.now() - t0) / 2500))); }, 120);
          try { await renderer.compileAsync(scene, camera); } finally { done = true; clearInterval(creep); }
        } else renderer.compile(scene, camera);
      } catch (e) { console.info("[doom] compileAsync failed; compiling synchronously", e); renderer.compile(scene, camera); }
      prog(0.85);
      composer.render(0.016);
      hidden.forEach(o => (o.visible = false));
      if (frameCheck && !soft) { try { checkRealFrame(); } catch (e) { console.warn("[doom/gpu] real-frame check threw", e); } }
      prog(1);
    })();
    return warm;
  }

  frame();

  return {
    frame, reset, enterScene, cameraShot, showChapter, mapView, project, strike,
    get scene() { return sceneName; },
    setMood(m, inst) { mood.ta = m.anger; mood.tm = m.amusement; mood.tr = m.respect; if (inst) { mood.a = mood.ta; mood.m = mood.tm; mood.r = mood.tr; } },
    focus(pid, inst) {
      setFocus(pid, inst);
      if (focusPart && !holoState.mapOn) {
        const w = partWorld(focusPart);
        const from = SHOTS.table[0].clone().sub(w).normalize();
        from.y = Math.max(from.y, 0.35); from.normalize();
        moveTo(w.clone().addScaledVector(from, 7.2).add(V3(0.4, 0.3, 0)), w.clone().add(V3(0.7, -0.15, 0)), 2.0, inst, { ease: "power3.inOut" });
      } else if (!pid && sceneName === "chronicle" && !holoState.mapOn) shot("table", 1.8, inst);
    },
    focusAnchor() { return focusPart ? partWorld(focusPart) : null; },
    // Throne hook for main.js: the world point the avatar slot's bottom-centre sits on (the
    // seat, under a seated figure). The address close-up is solved so this lands exactly on the
    // CSS slot's bottom edge; following it every frame keeps the slot seated during moves.
    avatarAnchor() { const C = slotWorldCentre(); C.y -= SLOT.h / 2; return C; },
    // The full seat region as a CSS-pixel rect { x, y, w, h, visible } through the live camera.
    avatarRect() {
      const C = slotWorldCentre(), hw = SLOT.w / 2, hh = SLOT.h / 2;
      let x0 = 1e9, y0 = 1e9, x1 = -1e9, y1 = -1e9, behind = false;
      for (const [dx, dy] of [[-hw, -hh], [hw, -hh], [-hw, hh], [hw, hh]]) { const q = project(V3(C.x + dx, C.y + dy, C.z)); behind ||= q.behind; x0 = Math.min(x0, q.x); x1 = Math.max(x1, q.x); y0 = Math.min(y0, q.y); y1 = Math.max(y1, q.y); }
      return { x: x0, y: y0, w: x1 - x0, h: y1 - y0, visible: !behind && x1 > 0 && x0 < window.innerWidth };
    },
    markerWorld(id) { const m = terrain.markers[id]; if (!m) return null; const v = m.group.position.clone(); v.y = v.y * terrain.U.uRise.value + 0.62; return v.add(holoRoot.position); },
    markerShow(id) { return terrain.markers[id]?.show.value || 0; },
    refuse(inst) {
      if (inst) return;
      const tl = gsap.timeline();
      tl.to(light.glitch, { v: 1, duration: 0.5, ease: "power2.in" });
      tl.add(() => { const f = camera.getWorldDirection(V3(0, 0, 0)); moveTo(rig.pos.clone().addScaledVector(f, 1.2), rig.look.clone(), 0.5, false, { ease: "power2.in" }); }, 0.1);
      tl.add(() => { light.glitch.v = 0; shake.impulse = 0.06; light.aberr.v = 0.02; light.flash.v = 0.5; gsap.to(light.aberr, { v: 0, duration: 1.2, ease: "power2.out" }); gsap.to(light.flash, { v: 0, duration: 0.6, ease: "power2.out" }); }, 0.98);
      tl.add(() => { if (sceneName === "chronicle" && !holoState.mapOn) shot("table", 2.4, false, { ease: "power2.inOut" }); }, 1.6);
      tl.to(light.exposure, { v: 0.5, duration: 0.8, ease: "power2.in" }, 0.2);
      tl.to(light.exposure, { v: 1, duration: 1.4, ease: "power2.inOut" }, 5.4);
    },
    ask(seconds, inst, onLock) { trial.ask(seconds, inst, onLock); setPresence(1, inst); },
    judge(verdict, step, inst) {
      trial.judge(verdict, step, inst, {
        shatter: () => { shake.impulse = 0.045; light.aberr.v = 0.015; light.flash.v = 0; gsap.to(light.aberr, { v: 0, duration: 1 }); fx.shatter && fx.shatter(); },
        step: (last) => { shake.impulse = Math.max(shake.impulse, last ? 0.045 : 0.022); fx.step && fx.step(last ? 1 : 0.7); },
      });
      if (!inst && verdict === "wrong") { light.flash.v = 0; gsap.fromTo(light.red, { v: 2.2 }, { v: 1, duration: 1.6, delay: 0.25 }); strike(0.9); }
      if (verdict === "right" && !inst) gsap.fromTo(light.gold, { v: 1 }, { v: 0, duration: 3 });
    },
    countdownLeft: () => trial.countdownLeft(),
    pauseCountdown: (on) => trial.pauseCountdown(on),
    camera, renderer, scene, composer, hall, soft, chapters, setLow, get isLow() { return isLow; },
    // the device profile: probe, GPU class, tier, self-test steps, settings and why (gpu.js)
    profile,
    // perf members: warm-up, adaptive resolution, last-frame stats
    warmup,
    setResolutionScale(s) { const v = Math.min(1, Math.max(0.5, +s || 1)); if (Math.abs(v - resScale) < 0.005) return resScale; resScale = v; applyPixelRatio(); return resScale; },
    get resolutionScale() { return resScale; },
    stats() {
      let lights = 0, transparent = 0;
      scene.traverseVisible(o => {
        if (o.isLight && !o.isAmbientLight && !o.isHemisphereLight) lights++;
        else if (o.isMesh || o.isLine || o.isPoints || o.isSprite) { const m = Array.isArray(o.material) ? o.material[0] : o.material; if (m && m.transparent) transparent++; }
      });
      return { calls: lastInfo.calls, tris: lastInfo.tris, lights, programs: renderer.info.programs ? renderer.info.programs.length : 0, transparent };
    },
    // register a lit material made after load so it gets the fake lights (braziers, rims, key...)
    addFakeLights(material) { injectFakes(material); },
    // register a callback for the runtime switch to the light profile (called once; at once if already low)
    // the WebGL context: lost now?, and a listener called with true on loss, false on restore
    get contextLost() { return contextLost; },
    onContext(fn) { if (typeof fn === "function") contextListeners.push(fn); },
    onLow(fn) { if (typeof fn !== "function") return; if (isLow) { try { fn(); } catch {} } else lowListeners.push(fn); },
  };
}
