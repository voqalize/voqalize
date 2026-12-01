/** Indian formats for the workspace: ₹1,50,000 and "1.5 lakh", DD MMM YYYY, places by unit. */
import { unitByCode } from "../data/company";
import type { PlaceValue, WhenValue } from "./store";

/** Indian digit grouping: 150000 → "1,50,000". */
export function groupIN(n: number): string {
  const neg = n < 0;
  const s = String(Math.round(Math.abs(n)));
  const last3 = s.slice(-3);
  const rest = s.slice(0, -3).replace(/\B(?=(\d{2})+(?!\d))/g, ",");
  return (neg ? "-" : "") + (rest ? `${rest},${last3}` : last3);
}

export const inr = (n: number) => `₹${groupIN(n)}`;

const trim = (x: number) => String(Number(x.toFixed(2)));

/** Words for an amount: 150000 → "1.5 lakh", 12500000 → "1.25 crore", 15000 → "15 thousand". */
export function inrWords(n: number): string {
  const a = Math.abs(n);
  if (a >= 1e7) return `${trim(a / 1e7)} crore`;
  if (a >= 1e5) return `${trim(a / 1e5)} lakh`;
  if (a >= 1e3) return `${trim(a / 1e3)} thousand`;
  return String(a);
}

const MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];
const MONTHS_LONG = ["January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"];

/** "2026-10-12" → "12 Oct 2026"; "2026-10" → "October 2026". */
export function fmtDay(iso: string | undefined): string {
  if (!iso) return "";
  const m = /^(\d{4})-(\d{2})(?:-(\d{2}))?/.exec(iso);
  if (!m) return iso;
  const [, y, mo, d] = m;
  const i = Number(mo) - 1;
  return d ? `${Number(d)} ${MONTHS[i]} ${y}` : `${MONTHS_LONG[i]} ${y}`;
}

export function whenLabel(w: WhenValue | undefined | null): string {
  if (!w) return "";
  const note = w.note ? ` (${w.note})` : "";
  switch (w.kind) {
    case "date":
      return (w.start ? `On ${fmtDay(w.start)}` : "On a date") + note;
    case "period":
      return `${w.start ? fmtDay(w.start) : "?"} to ${w.end ? fmtDay(w.end) : "?"}${note}`;
    case "ongoing":
      return (w.start ? `Since ${fmtDay(w.start)}, still going on` : "Still going on") + note;
    case "unsure":
      return w.note ? `Not sure exactly: ${w.note}` : "Not sure exactly";
  }
}

export function placeLabel(p: PlaceValue | undefined | null): string {
  if (!p) return "";
  const u = unitByCode(p.unit_code);
  const head = u ? `${u.name}, ${u.city} (${u.code})` : [p.city, p.pin].filter(Boolean).join(" ");
  return [head, p.note].filter(Boolean).join("; ");
}
