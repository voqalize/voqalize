/**
 * The visitor's crest: drawn in the browser on a canvas, never uploaded.
 *
 * The Verdict shows it with a QR code. The code is a link to this same page with
 * the crest's four facts in the hash (`#crest?n=…&t=…&s=…&o=…`); a phone that
 * opens it draws the crest again from those facts and offers the image to keep.
 * Nothing is stored anywhere, so the link is the whole record.
 */

import qrcode from 'qrcode-generator';
import { drawSigil } from './scene/sigil.js';

export interface CrestFacts {
  address_as: string;
  title: string;
  score: number;
  total: number;
}

export const CREST_W = 1080;
export const CREST_H = 1350;

const EM = '#43ffa6';
const GOLD = '#e2bb62';
const BONE = '#ecf5f0';

/** The link a phone opens to get its crest. */
export function crestUrl(f: CrestFacts): string {
  const q = new URLSearchParams({ n: f.address_as, t: f.title, s: String(f.score), o: String(f.total) });
  return `${location.origin}${import.meta.env.BASE_URL}#crest?${q.toString()}`;
}

/** The facts back out of a `#crest?…` hash, or null for any other hash. */
export function crestFromHash(hash: string): CrestFacts | null {
  const m = /^#crest\?(.*)$/.exec(hash);
  if (!m) return null;
  const q = new URLSearchParams(m[1]);
  const n = (q.get('n') ?? '').slice(0, 40);
  const t = (q.get('t') ?? '').slice(0, 60);
  const s = Math.max(0, Math.min(99, Number(q.get('s')) | 0));
  const o = Math.max(1, Math.min(99, Number(q.get('o')) | 0 || 5));
  if (!n && !t) return null;
  return { address_as: n, title: t, score: s, total: o };
}

/** A QR code as SVG: dark modules on bone, with a quiet zone, so any phone reads it. */
export function qrSvg(text: string): string {
  const qr = qrcode(0, 'M');
  qr.addData(text);
  qr.make();
  const n = qr.getModuleCount();
  const pad = 3;
  let d = '';
  for (let r = 0; r < n; r++) for (let c = 0; c < n; c++) if (qr.isDark(r, c)) d += `M${c + pad} ${r + pad}h1v1h-1z`;
  const size = n + pad * 2;
  return `<svg viewBox="0 0 ${size} ${size}" xmlns="http://www.w3.org/2000/svg" shape-rendering="crispEdges" aria-hidden="true"><rect width="${size}" height="${size}" fill="#efe9dc"/><path d="${d}" fill="#0b0e0f"/></svg>`;
}

/** Wait for the two faces the crest is set in, so the first draw is not in a fallback. */
export async function crestFontsReady(): Promise<void> {
  try {
    await Promise.all([
      document.fonts.load('600 64px Cinzel'),
      document.fonts.load('700 96px Cinzel'),
      document.fonts.load('500 28px "IBM Plex Sans"'),
    ]);
  } catch {
    /* draw in the fallback rather than not at all */
  }
}

function shieldPath(cx: number, top: number, w: number, h: number): Path2D {
  // the sigil's own hexagonal war-shield, long lower point
  const p = new Path2D();
  const hw = w / 2;
  p.moveTo(cx, top);
  p.lineTo(cx + hw, top + h * 0.16);
  p.lineTo(cx + hw, top + h * 0.56);
  p.lineTo(cx, top + h);
  p.lineTo(cx - hw, top + h * 0.56);
  p.lineTo(cx - hw, top + h * 0.16);
  p.closePath();
  return p;
}

function fitText(ctx: CanvasRenderingContext2D, text: string, font: (px: number) => string, px: number, maxW: number): void {
  let s = px;
  ctx.font = font(s);
  while (s > 18 && ctx.measureText(text).width > maxW) {
    s -= 2;
    ctx.font = font(s);
  }
}

function tinted(size: number, color: string): HTMLCanvasElement {
  const c = document.createElement('canvas');
  c.width = c.height = size;
  const x = c.getContext('2d')!;
  drawSigil(x, size / 2, size / 2, size);
  x.globalCompositeOperation = 'source-in';
  x.fillStyle = color;
  x.fillRect(0, 0, size, size);
  return c;
}

/** Draw the crest into `canvas` at CREST_W x CREST_H. */
export function drawCrest(canvas: HTMLCanvasElement, f: CrestFacts): void {
  canvas.width = CREST_W;
  canvas.height = CREST_H;
  const ctx = canvas.getContext('2d')!;
  const W = CREST_W, H = CREST_H, cx = W / 2;

  // ground: dark iron, a storm-green breath behind the shield, vignette
  const g = ctx.createRadialGradient(cx, H * 0.4, 40, cx, H * 0.45, H * 0.8);
  g.addColorStop(0, '#13201b');
  g.addColorStop(0.45, '#0a100e');
  g.addColorStop(1, '#020303');
  ctx.fillStyle = g;
  ctx.fillRect(0, 0, W, H);
  ctx.globalAlpha = 0.05;
  ctx.fillStyle = '#ffffff';
  for (let x = 0; x < W; x += 3) ctx.fillRect(x, 0, 1, H);
  ctx.globalAlpha = 1;

  // frame: a forged border with clipped corners and a gold hairline
  const m = 36, c = 36;
  const frame = new Path2D();
  frame.moveTo(m + c, m); frame.lineTo(W - m - c, m); frame.lineTo(W - m, m + c); frame.lineTo(W - m, H - m - c);
  frame.lineTo(W - m - c, H - m); frame.lineTo(m + c, H - m); frame.lineTo(m, H - m - c); frame.lineTo(m, m + c); frame.closePath();
  ctx.lineWidth = 10; ctx.strokeStyle = '#1b2124'; ctx.stroke(frame);
  ctx.lineWidth = 1.5; ctx.strokeStyle = 'rgba(226,187,98,.55)'; ctx.stroke(frame);

  // eyebrow
  ctx.textAlign = 'center';
  ctx.textBaseline = 'alphabetic';
  ctx.fillStyle = '#22d48a';
  ctx.font = '500 26px "IBM Plex Sans", Arial, sans-serif';
  ctx.letterSpacing = '7px';
  ctx.fillText('BY DECREE OF DOOM', cx + 3.5, 128);
  ctx.letterSpacing = '0px';

  // the shield
  const sw = 520, sh = 620, top = 176;
  const sp = shieldPath(cx, top, sw, sh);
  ctx.save();
  ctx.shadowColor = 'rgba(0,0,0,.8)'; ctx.shadowBlur = 40; ctx.shadowOffsetY = 18;
  const iron = ctx.createLinearGradient(cx - sw / 2, top, cx + sw / 2, top + sh);
  iron.addColorStop(0, '#3b4449'); iron.addColorStop(0.35, '#1b2023'); iron.addColorStop(0.7, '#0e1113'); iron.addColorStop(1, '#050607');
  ctx.fillStyle = iron; ctx.fill(sp);
  ctx.restore();
  ctx.lineWidth = 14; ctx.strokeStyle = '#0b0e0f'; ctx.stroke(sp);
  const rim = ctx.createLinearGradient(0, top, 0, top + sh);
  rim.addColorStop(0, '#f6e4b8'); rim.addColorStop(0.5, GOLD); rim.addColorStop(1, '#7a5a1e');
  ctx.lineWidth = 6; ctx.strokeStyle = rim; ctx.stroke(sp);
  ctx.save();
  ctx.clip(sp);
  const inner = ctx.createRadialGradient(cx, top + sh * 0.36, 10, cx, top + sh * 0.36, sw * 0.6);
  inner.addColorStop(0, 'rgba(67,255,166,.16)'); inner.addColorStop(1, 'rgba(67,255,166,0)');
  ctx.fillStyle = inner; ctx.fillRect(cx - sw, top, sw * 2, sh);
  ctx.restore();

  // the sigil, etched in emerald light
  const sig = tinted(420, EM);
  ctx.save();
  ctx.shadowColor = EM; ctx.shadowBlur = 26;
  ctx.drawImage(sig, cx - 170, top + 60, 340, 340);
  ctx.restore();

  // score: forged pips across the shield's waist
  const total = Math.max(1, Math.min(10, f.total | 0));
  const score = Math.max(0, Math.min(total, f.score | 0));
  const pw = 44, gap = 14, row = total * pw + (total - 1) * gap;
  for (let i = 0; i < total; i++) {
    const x = cx - row / 2 + i * (pw + gap), y = top + 452;
    ctx.save();
    ctx.translate(x + pw / 2, y);
    ctx.rotate(Math.PI / 4);
    ctx.fillStyle = i < score ? GOLD : '#15191b';
    ctx.strokeStyle = i < score ? '#f6e4b8' : '#4a5357';
    ctx.lineWidth = 2;
    if (i < score) { ctx.shadowColor = GOLD; ctx.shadowBlur = 16; }
    ctx.fillRect(-13, -13, 26, 26);
    ctx.strokeRect(-13, -13, 26, 26);
    ctx.restore();
  }
  ctx.fillStyle = '#b4c3bd';
  ctx.font = '500 26px "IBM Plex Sans", Arial, sans-serif';
  ctx.letterSpacing = '6px';
  ctx.fillText(`${score} OF ${total}`, cx + 3, top + 520);
  ctx.letterSpacing = '0px';

  // the name, carved
  const name = f.address_as || 'Supplicant';
  fitText(ctx, name, (px) => `700 ${px}px Cinzel, serif`, 96, W - 200);
  ctx.save();
  ctx.shadowColor = 'rgba(67,255,166,.35)'; ctx.shadowBlur = 24;
  ctx.fillStyle = BONE; ctx.fillText(name, cx, 940);
  ctx.restore();
  ctx.lineWidth = 1; ctx.strokeStyle = 'rgba(67,255,166,.6)'; ctx.strokeText(name, cx, 940);

  // gold rule
  const rule = ctx.createLinearGradient(cx - 260, 0, cx + 260, 0);
  rule.addColorStop(0, 'rgba(226,187,98,0)'); rule.addColorStop(0.5, GOLD); rule.addColorStop(1, 'rgba(226,187,98,0)');
  ctx.fillStyle = rule; ctx.fillRect(cx - 260, 984, 520, 2);

  // the title
  const title = f.title || '';
  fitText(ctx, title, (px) => `600 ${px}px Cinzel, serif`, 56, W - 220);
  ctx.fillStyle = GOLD;
  ctx.save(); ctx.shadowColor = 'rgba(226,187,98,.45)'; ctx.shadowBlur = 18;
  ctx.fillText(title, cx, 1066);
  ctx.restore();

  // footer
  ctx.fillStyle = '#7d8a86';
  ctx.font = '500 22px "IBM Plex Sans", Arial, sans-serif';
  ctx.letterSpacing = '6px';
  ctx.fillText('AN AUDIENCE WITH DOOM', cx + 3, H - 110);
  ctx.letterSpacing = '0px';
}
