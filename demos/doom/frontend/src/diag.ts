/**
 * On-screen diagnostics: #diag (or ?diag=1) on the address.
 *
 * Phones have no console without a cable (Android Chrome needs USB debugging, iOS a Mac), so
 * this panel shows what the console would: the [doom/gpu] startup line, shader errors, context
 * loss, uncaught errors and the page's own [doom] lines, plus the browser and screen. "Copy"
 * puts it all on the clipboard; a screenshot works too. Installed first, before the scene
 * loads, so a failure while the hall is built is caught as well. Without the flag it only keeps
 * a short in-memory log (window.__doomDiag) and draws nothing.
 */

type Line = { t: number; level: string; text: string };

const MAX = 200;
const lines: Line[] = [];
const t0 = performance.now();
let panel: HTMLElement | null = null;
let body: HTMLElement | null = null;

const wanted = () =>
  new URLSearchParams(location.search).get('diag') === '1' ||
  new URLSearchParams(location.hash.replace(/^#/, '')).has('diag');

function fmt(args: unknown[]): string {
  return args
    .map((a) => {
      if (typeof a === 'string') return a;
      if (a instanceof Error) return `${a.name}: ${a.message}${a.stack ? `\n${a.stack.split('\n').slice(1, 4).join('\n')}` : ''}`;
      try { return JSON.stringify(a); } catch { return String(a); }
    })
    .join(' ');
}

function push(level: string, text: string) {
  lines.push({ t: performance.now() - t0, level, text });
  if (lines.length > MAX) lines.splice(0, lines.length - MAX);
  render();
}

function header(): string {
  const n = navigator as Navigator & { deviceMemory?: number; userAgentData?: { platform?: string; mobile?: boolean } };
  return [
    `url ${location.origin}${location.pathname}`,
    `ua ${navigator.userAgent}`,
    `platform ${n.userAgentData?.platform ?? navigator.platform} mobile=${n.userAgentData?.mobile ?? '?'} touch=${navigator.maxTouchPoints}`,
    `screen ${screen.width}x${screen.height} viewport ${innerWidth}x${innerHeight} dpr=${devicePixelRatio} memory=${n.deviceMemory ?? '?'} cores=${navigator.hardwareConcurrency ?? '?'}`,
  ].join('\n');
}

export function diagReport(): string {
  return `${header()}\n\n${lines.map((l) => `${(l.t / 1000).toFixed(1)}s ${l.level} ${l.text}`).join('\n')}`;
}

function render() {
  if (!body) return;
  body.textContent = diagReport();
}

function show(on: boolean) {
  if (on && !panel) {
    panel = document.createElement('div');
    panel.id = 'diag';
    panel.innerHTML =
      '<div class="diag-bar"><b>Diagnostics</b><button type="button" data-copy>Copy</button><button type="button" data-close>Close</button></div><pre></pre>';
    body = panel.querySelector('pre');
    panel.querySelector('[data-copy]')!.addEventListener('click', async (e) => {
      const b = e.currentTarget as HTMLButtonElement;
      try { await navigator.clipboard.writeText(diagReport()); b.textContent = 'Copied'; }
      catch {
        // no clipboard permission: select the text so a long-press copy works
        const r = document.createRange(); r.selectNodeContents(body!); const s = getSelection(); s?.removeAllRanges(); s?.addRange(r);
        b.textContent = 'Selected';
      }
      setTimeout(() => { b.textContent = 'Copy'; }, 1500);
    });
    panel.querySelector('[data-close]')!.addEventListener('click', () => show(false));
    const style = document.createElement('style');
    style.textContent =
      '#diag{position:fixed;left:8px;right:8px;bottom:8px;max-height:55vh;z-index:2147483000;display:flex;flex-direction:column;background:rgba(2,5,4,.92);border:1px solid #2f6b55;color:#cfeee0;font:11px/1.4 ui-monospace,Menlo,Consolas,monospace}' +
      '#diag .diag-bar{display:flex;gap:8px;align-items:center;padding:6px 8px;border-bottom:1px solid #24302c}#diag .diag-bar b{flex:1}' +
      '#diag button{font:inherit;color:#fff;background:#173b2e;border:1px solid #2f6b55;padding:6px 12px}' +
      '#diag pre{margin:0;padding:8px;overflow:auto;white-space:pre-wrap;word-break:break-word;-webkit-user-select:text;user-select:text}';
    panel.appendChild(style);
    (document.body || document.documentElement).appendChild(panel);
    render();
  } else if (!on && panel) {
    panel.remove(); panel = null; body = null;
  }
}

export function installDiag() {
  for (const level of ['info', 'warn', 'error'] as const) {
    const orig = console[level].bind(console);
    console[level] = (...args: unknown[]) => {
      orig(...args);
      const text = fmt(args);
      // the page's own lines always; anything else only when it is an error
      if (level === 'error' || text.startsWith('[doom')) push(level, text);
    };
  }
  addEventListener('error', (e) => push('uncaught', e.error ? fmt([e.error]) : `${e.message} at ${e.filename}:${e.lineno}`));
  addEventListener('unhandledrejection', (e) => push('rejection', fmt([e.reason])));
  (window as unknown as { __doomDiag: () => string }).__doomDiag = diagReport;
  const sync = () => show(wanted());
  addEventListener('hashchange', sync);
  if (document.body) sync(); else addEventListener('DOMContentLoaded', sync, { once: true });
}
