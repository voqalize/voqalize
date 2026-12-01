/**
 * Screenshots of the demo, desktop 1440x900 and phone 390x844, driven through
 * `?debug=1` (the same Stage moves the agent makes, and a faked call), so
 * mid-flow states need no backend. Run the dev server first:
 *
 *   pnpm dev --port 5470 --strictPort
 *   node scripts/screenshots.mjs [baseUrl] [outDir]
 */
import { mkdir } from "node:fs/promises";
import { chromium } from "playwright";

const BASE = process.argv[2] ?? "http://localhost:5470/demos/ethics";
const OUT = process.argv[3] ?? "/home/samkeet/.claude/jobs/014e9405/tmp/ethics/shots";
const CHROME = "/home/samkeet/.cache/ms-playwright/chromium-1248/chrome-linux64/chrome";
await mkdir(OUT, { recursive: true });

async function launch() {
  try {
    return await chromium.launch();
  } catch {
    return await chromium.launch({ executablePath: CHROME });
  }
}

const HIDE = ".debug, .debug-fab { display: none !important; }";
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

async function run(page, move, args) {
  const line = await page.evaluate(([m, a]) => window.__ethics.run(m, a), [move, args]);
  if (!/applied|done|ok/i.test(line) && /refused|failed/i.test(line)) console.warn("  ", line);
  return line;
}

async function open(page, path) {
  await page.goto(`${BASE}${path}${path.includes("?") ? "&" : "?"}debug=1`, { waitUntil: "networkidle" });
  await page.addStyleTag({ content: HIDE });
  await page.waitForFunction(() => !!window.__ethics);
}

async function shot(page, name, full = false) {
  await sleep(500);
  await page.screenshot({ path: `${OUT}/${name}.png`, fullPage: full });
  console.log("saved", name);
}

const EX = {
  review: {
    title: "Repeated sexual remarks and late-night messages from a line supervisor at the Peenya factory",
    summary:
      "A factory employee reports that their line supervisor on the cutting floor has made repeated remarks about their appearance since September 2026 and sends personal messages late at night. The reporter is the affected person and says they are safe now. They have screenshots of the messages and name one colleague who heard the remarks. They have not reported it before and would like not to report to this supervisor while it is looked into.",
    timeline: ["Sep 2026 | Remarks about appearance begin after the shift change", "Oct 2026 | Messages late at night to a personal number", "Nov 2026 | Remarks continue on the cutting floor, in front of the line"],
    statements: ["He says it in front of the whole line so everyone laughs.", "The messages come after eleven at night."],
    triage: ["Specific place, period and the role of the person reported.", "Screenshots of the messages exist and are attached.", "A colleague on the same line heard the remarks."],
    next_steps: ["Internal Committee to acknowledge the complaint and open an inquiry.", "Consider an interim change of reporting line for the affected person."],
    questions: ["Have there been earlier complaints about this supervisor?"],
  },
};

async function posh(page) {
  await run(page, "intake.begin", { track: "ethics" });
  await run(page, "intake.text", { field: "description", text: "My line supervisor keeps making comments about how I look in front of everyone, and he sends me messages late at night. It started after the shift change in September.", mode: "replace" });
  await run(page, "intake.category", { category: "posh" });
  await run(page, "intake.choose", { field: "relationship", options: ["employee_factory"] });
  await run(page, "intake.anonymity", { mode: "anonymous" });
  await run(page, "intake.choose", { field: "posh_role", options: ["affected"] });
  await run(page, "intake.choose", { field: "posh_relation", options: ["manager"] });
  await run(page, "intake.choose", { field: "posh_nature", options: ["verbal", "online"] });
}

async function rest(page) {
  await run(page, "intake.choose", { field: "posh_frequency", options: ["repeated"] });
  await run(page, "intake.choose", { field: "safe_now", options: ["yes"] });
  await run(page, "intake.choose", { field: "interim_relief", options: ["separate"] });
  await run(page, "intake.when", { kind: "period", start: "2026-09", end: "2026-11", note: "most weeks since the shift change" });
  await run(page, "intake.where", { unit_code: "FAC-PNY", field: "where", note: "cutting floor, line 4" });
  await run(page, "intake.person", { kind: "subject", role: "Line supervisor, cutting floor", unit_code: "FAC-PNY" });
  await run(page, "intake.person", { kind: "witness", role: "Tailor on the same line", name: "Lakshmi" });
  await run(page, "intake.choose", { field: "reported_before", options: ["no"] });
  await run(page, "intake.step", { step: "evidence" });
  await page.evaluate(async () => {
    const c = document.createElement("canvas");
    c.width = 360;
    c.height = 640;
    const g = c.getContext("2d");
    g.fillStyle = "#ece5dd";
    g.fillRect(0, 0, 360, 640);
    g.fillStyle = "#075e54";
    g.fillRect(0, 0, 360, 64);
    for (let i = 0; i < 6; i++) {
      g.fillStyle = i % 2 ? "#dcf8c6" : "#ffffff";
      g.fillRect(i % 2 ? 120 : 16, 90 + i * 86, 220, 60);
    }
    const png = await new Promise((r) => c.toBlob(r, "image/png"));
    const files = [
      new File([png], "chat-screenshot-23-oct.png", { type: "image/png" }),
      new File([png], "chat-screenshot-02-nov.png", { type: "image/png" }),
      new File([new Uint8Array(184320)], "shift-roster-line4.pdf", { type: "application/pdf" }),
    ];
    window.__ethics.intake.getState().addFiles(files);
    window.__ethics.intake.getState().setEvidenceNote("More messages on my phone, and the line register shows who was on shift.");
  });
}

async function flow(browser, device, opts) {
  const ctx = await browser.newContext(opts);
  const page = await ctx.newPage();
  page.on("pageerror", (e) => console.error(`[${device}] page error:`, e.message));
  page.on("console", (m) => m.type() === "error" && console.error(`[${device}] console:`, m.text()));

  await open(page, "/");
  await page.evaluate(() => {
    window.__ethics.intake.getState().reset();
    window.__ethics.fake(false);
  });
  await shot(page, `${device}-01-contact`);

  await open(page, "/speak-up");
  await page.evaluate(() => {
    window.__ethics.intake.getState().reset();
    window.__ethics.fake(true, "speaking");
  });
  await sleep(900);
  await shot(page, `${device}-02-call-centred`);

  await page.evaluate(() => window.__ethics.fake(true, "listening"));
  await posh(page);
  await sleep(700);
  await page.evaluate(() => window.scrollTo(0, 0));
  await shot(page, `${device}-03-split-posh`);

  await rest(page);
  await sleep(400);
  await shot(page, `${device}-04-evidence`);

  await run(page, "intake.review", EX.review);
  await sleep(400);
  await page.evaluate(() => window.scrollTo(0, 0));
  await shot(page, `${device}-05-review`, device === "desktop");

  await page.click('[data-stage-thing="submit"]');
  await page.waitForSelector('[data-stage-thing="reference"]');
  const ref = await page.textContent('[data-stage-thing="reference"] .credential-value');
  await page.evaluate(() => window.scrollTo(0, 0));
  await shot(page, `${device}-06-submitted`);

  await open(page, "/cases");
  await page.evaluate(() => window.__ethics.fake(false));
  await sleep(600);
  await shot(page, `${device}-07-console`);

  await open(page, `/cases/case?ref=${encodeURIComponent(ref.trim())}`);
  await shot(page, `${device}-08-case-report`, true);

  // A customer-care call, quietly noted.
  await open(page, "/speak-up");
  await page.evaluate(() => {
    window.__ethics.intake.getState().reset();
    window.__ethics.fake(true, "speaking");
  });
  await run(page, "intake.begin", { track: "service" });
  await run(page, "intake.choose", { field: "service_kind", options: ["not_delivered"] });
  await run(page, "intake.noted", { summary: "The customer's order has not arrived a week after the promised date and they would like an update.", order_ref: "SUT-4471920" });
  await sleep(400);
  await shot(page, `${device}-09-noted`);
  const cc = await page.textContent('[data-stage-thing="reference"] .credential-value');
  await open(page, `/cases/case?ref=${encodeURIComponent(cc.trim())}`);
  await page.evaluate(() => window.__ethics.fake(false));
  await shot(page, `${device}-10-service-record`, true);
  await ctx.close();
}

const browser = await launch();
try {
  const only = process.env.ONLY;
  if (!only || only === "desktop") await flow(browser, "desktop", { viewport: { width: 1440, height: 900 } });
  if (!only || only === "phone") await flow(browser, "phone", { viewport: { width: 390, height: 844 }, deviceScaleFactor: 2, isMobile: true, hasTouch: true });
} finally {
  await browser.close();
}
