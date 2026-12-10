// Doom's sigil for this direction: an original crest of interlocking angular forms.
// A hexagonal war-shield with a long lower point, an inverted chevron crossing a
// vertical blade, a cross-guard bar and two crown spikes. ViewBox 0 0 200 240.

export const SIGIL_VIEWBOX = "0 0 200 240";

// Each layer: d = path, kind = "stroke" | "fill", knock = width of the dark gap drawn
// around it first (this is what makes the forms read as interlocking).
export const SIGIL_LAYERS = [
  { d: "M100 8 L174 46 L174 130 L100 232 L26 130 L26 46 Z", kind: "stroke", w: 7, knock: 0 },
  { d: "M100 22 L160 54 L160 124 L100 208 L40 124 L40 54 Z", kind: "stroke", w: 2, knock: 0 },
  { d: "M50 66 L100 156 L150 66", kind: "stroke", w: 9, knock: 0 },
  { d: "M100 34 L113 100 L100 214 L87 100 Z", kind: "fill", w: 0, knock: 10 },
  { d: "M44 96 L156 96 L146 110 L54 110 Z", kind: "fill", w: 0, knock: 8 },
  { d: "M100 156 L50 66", kind: "stroke", w: 9, knock: 8 }, // re-draw left chevron arm over the bar
  { d: "M66 46 L76 20 L86 46 M114 46 L124 20 L134 46", kind: "stroke", w: 5, knock: 0 },
];

export function sigilSVG({ stroke = "currentColor", knockColor = "#050706", cls = "" } = {}) {
  let s = `<svg class="${cls}" viewBox="${SIGIL_VIEWBOX}" xmlns="http://www.w3.org/2000/svg" fill="none" stroke-linejoin="miter" stroke-linecap="square">`;
  for (const L of SIGIL_LAYERS) {
    if (L.knock) {
      s += `<path class="knock" d="${L.d}" stroke="${knockColor}" stroke-width="${(L.w || 0) + L.knock}" fill="${L.kind === "fill" ? knockColor : "none"}"/>`;
    }
    if (L.kind === "fill") s += `<path class="sg sg-fill" d="${L.d}" fill="${stroke}" stroke="${stroke}" stroke-width="1"/>`;
    else s += `<path class="sg" d="${L.d}" stroke="${stroke}" stroke-width="${L.w}"/>`;
  }
  return s + "</svg>";
}

// Draw onto a 2D canvas (white on transparent), used for the carved crest in 3D.
export function drawSigil(ctx, x, y, size) {
  const s = size / 240;
  ctx.save();
  ctx.translate(x - 100 * s, y - 120 * s);
  ctx.scale(s, s);
  ctx.lineJoin = "miter";
  ctx.lineCap = "square";
  for (const L of SIGIL_LAYERS) {
    const p = new Path2D(L.d);
    if (L.knock) {
      ctx.globalCompositeOperation = "destination-out";
      ctx.lineWidth = (L.w || 0) + L.knock;
      ctx.strokeStyle = "#000";
      ctx.stroke(p);
      if (L.kind === "fill") { ctx.fillStyle = "#000"; ctx.fill(p); }
      ctx.globalCompositeOperation = "source-over";
    }
    ctx.fillStyle = "#fff";
    ctx.strokeStyle = "#fff";
    if (L.kind === "fill") { ctx.fill(p); ctx.lineWidth = 1; ctx.stroke(p); }
    else { ctx.lineWidth = L.w; ctx.stroke(p); }
  }
  ctx.restore();
}
