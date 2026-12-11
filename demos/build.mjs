#!/usr/bin/env node
/**
 * Assemble the demo UIs — every demo is a self-contained Vite app under
 * `demos/<name>/frontend/`, built at base `/demos/<name>/`. This script builds them
 * all and lays the output out under `demos/dist/demos/<name>/`:
 *
 *     demos/dist/
 *       demos/<name>/index.html, assets/…   ← each demo (base /demos/<name>/)
 *
 * There is no landing page here — the voqalize.com site links each demo from its
 * own pages. That site's build downloads this assembled `dist/` (as a versioned
 * artifact) and lays it under the apex domain at `/demos/<name>`, so the browser
 * loads a demo same-origin with the site and its `/api`.
 *
 * A demo installs stock pipecat plus `@voqalize/client-transport`, the open MIT
 * media manager that replaces pipecat's default (which loads a third-party call
 * machine into the page). Both come from npm at an exact version, and there is
 * no React client package to overlay since `sdk/react` was deleted on
 * 2026-08-24. What a reader copies out of a demo is what npm gives them.
 *
 * Per-demo wiring is baked at build (Vite inlines `import.meta.env.VITE_*`). Each
 * app reads the generic `VITE_AGENT_ID` / `VITE_PUBLISHABLE_KEY`; when building all
 * demos at once we map each demo's values from the per-demo `VITE_<NAME>_AGENT` /
 * `VITE_<NAME>_PK` env — the same interface the cloudbuild passes through. Missing
 * values just leave a demo unprovisioned (its UI shows a clear "publishableKey is
 * required" error).
 *
 * There is no organization in that list any more: a `pk_` key belongs to exactly one,
 * so the control plane reads it off the key. `VITE_DEMO_TENANT` stopped being passed
 * in on 2026-08-09 and nothing here ever read it.
 */

import { execSync, spawn } from "node:child_process";
import { cpSync, existsSync, mkdirSync, readdirSync, readFileSync, rmSync } from "node:fs";
import { availableParallelism, totalmem } from "node:os";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { DAILY_MARKER } from "./shared/no-daily.mjs";

const demosDir = dirname(fileURLToPath(import.meta.url));
const repoRoot = dirname(demosDir);
const distDir = join(demosDir, "dist");

const manifest = JSON.parse(readFileSync(join(demosDir, "manifest.json"), "utf8"));

/**
 * Every entry is built, listed or not. `"unlisted": true` keeps a demo off the
 * gallery and every other list (the marketing site and design/facts.yaml skip
 * it) but not out of the artifact: it still ships at /demos/<name>, and its
 * wiring maps from `VITE_<NAME>_AGENT` / `VITE_<NAME>_PK` like any other demo.
 * The field is `true` or absent, never `false`, so a reader can test it for
 * truth; a typo here would otherwise list a demo the owner kept off the site.
 */
function checkManifest(demos) {
  const seen = new Set();
  for (const d of demos) {
    for (const key of ["name", "title", "tagline"]) {
      if (typeof d[key] !== "string" || !d[key]) throw new Error(`manifest.json: ${JSON.stringify(d.name)} needs a ${key}`);
    }
    const extra = Object.keys(d).filter((k) => !["name", "title", "tagline", "unlisted"].includes(k));
    if (extra.length) throw new Error(`manifest.json: ${d.name} has unknown field(s) ${extra.join(", ")}`);
    if ("unlisted" in d && d.unlisted !== true) {
      throw new Error(`manifest.json: ${d.name} has "unlisted": ${JSON.stringify(d.unlisted)}; it is true or left out`);
    }
    if (seen.has(d.name)) throw new Error(`manifest.json: ${d.name} is listed twice`);
    seen.add(d.name);
  }
}
checkManifest(manifest.demos);
const demoNames = manifest.demos.map((d) => d.name);
const unlistedNames = manifest.demos.filter((d) => d.unlisted === true).map((d) => d.name);

/**
 * How many demos build at once. Each one is its own `pnpm install` + `tsc` +
 * `vite build`, and they share nothing but pnpm's store — one per user by
 * default, and safe to write from concurrent installs, so a package one demo
 * downloads is a hard link for the next. Run one after another they took
 * ~12.5 minutes of a ~14 minute Cloud Build.
 *
 * Default: one per CPU, but no more than memory allows at 1 GiB per build
 * (eight at once peaked at ~4.6 GB together, ~0.6 GB each, 2026-11-24).
 * `DEMOS_BUILD_JOBS=1` restores the old one-at-a-time order.
 */
const MEM_PER_BUILD = 1024 ** 3;
const defaultJobs = Math.max(1, Math.min(availableParallelism(), Math.floor(totalmem() / MEM_PER_BUILD)));
const jobs = Number.parseInt(process.env.DEMOS_BUILD_JOBS ?? "", 10) || defaultJobs;

function run(cmd, cwd, extraEnv = {}) {
  console.log(`\n$ ${cmd}\n  (cwd: ${cwd.replace(repoRoot, ".")})`);
  execSync(cmd, { cwd, stdio: "inherit", env: { ...process.env, ...extraEnv } });
}

/** `run`, but asynchronous and into a demo's own log instead of the terminal, so
 *  concurrent builds do not interleave. Rejects on a non-zero exit. */
function runBuffered(log, cmd, args, cwd, extraEnv = {}) {
  log.push(`\n$ ${[cmd, ...args].join(" ")}\n  (cwd: ${cwd.replace(repoRoot, ".")})\n`);
  return new Promise((resolve, reject) => {
    const child = spawn(cmd, args, {
      cwd,
      env: { ...process.env, ...extraEnv },
      stdio: ["ignore", "pipe", "pipe"],
    });
    child.stdout.on("data", (b) => log.push(b.toString()));
    child.stderr.on("data", (b) => log.push(b.toString()));
    child.on("error", reject);
    child.on("close", (code, signal) =>
      code === 0
        ? resolve()
        : reject(new Error(`${cmd} ${args.join(" ")} exited with ${signal ?? code}`)),
    );
  });
}

/** Install (standalone, outside any workspace) and build one Vite app, then copy
 *  its `dist/` into the assembled tree at `outDir`. */
async function buildApp(log, appDir, outDir, env = {}) {
  await runBuffered(log, "pnpm", ["install", "--ignore-workspace", "--frozen-lockfile"], appDir);
  await runBuffered(log, "pnpm", ["build"], appDir, env);
  mkdirSync(outDir, { recursive: true });
  cpSync(join(appDir, "dist"), outDir, { recursive: true });
}

/** Every file under a demo's `src/`, concatenated — enough for a coarse grep. */
function readSource(appDir) {
  const walk = (dir) =>
    readdirSync(dir, { withFileTypes: true }).flatMap((e) =>
      e.isDirectory() ? walk(join(dir, e.name)) : [readFileSync(join(dir, e.name), "utf8")],
    );
  return walk(join(appDir, "src")).join("\n");
}

/**
 * The one voice-ui-kit export that renders no DOM of its own — it just attaches
 * the bot's audio track to a hidden `<audio>`. Demos still on the kit keep it —
 * sugar plays the coach with pipecat's own `PipecatClientAudio` — and none of
 * them needs the kit's stylesheet for it.
 */
const HEADLESS_KIT_EXPORTS = new Set(["BotAudioOutput"]);

/**
 * Exports that are headless only under a prop, mapped to the prop that makes
 * them so. `PipecatAppBase` returns a bare `PipecatClientProvider` (plus the
 * headless `BotAudioOutput`) when it is given `noThemeProvider`, and wraps that
 * in the kit's styled `ThemeProvider` when it is not — so whether it puts styled
 * DOM on the page is a property of the call site, not of the import.
 */
const CONDITIONALLY_HEADLESS_KIT_EXPORTS = new Map([["PipecatAppBase", "noThemeProvider"]]);

/** Named bindings a demo imports from `@pipecat-ai/voice-ui-kit`. */
function kitImports(src) {
  const names = new Set();
  const re = /import\s*\{([^}]*)\}\s*from\s*["']@pipecat-ai\/voice-ui-kit["']/g;
  for (const m of src.matchAll(re)) {
    for (const part of m[1].split(",")) {
      const binding = part.trim().split(/\s+as\s+/).pop()?.trim();
      if (binding) names.add(binding);
    }
  }
  return names;
}

/**
 * Guard against the regression where a demo renders Tailwind-styled voice-ui-kit
 * components but never imports the kit's stylesheet — the components then render
 * as raw browser defaults.
 *
 * Since the catalog moved to the shared `AmbientPresence` ring (Release 3), the
 * demos render *no* styled kit component: they import at most the headless
 * `BotAudioOutput`, so none of them imports a kit stylesheet and none of them
 * needs to. The old trigger (`UserAudioControl` in the source) therefore matches
 * nothing and would silently pass a demo that reintroduced, say, a
 * `<ControlBar>` — so the check now derives the trigger from the imports instead
 * of a hardcoded component name: **any** binding taken from the kit that isn't
 * headless and is actually rendered as JSX means styled kit UI is on the page,
 * and then both the stylesheet import and a built CSS asset are required.
 *
 * "Headless" is read at the same coarseness as everything else here — a grep over
 * the demo's whole `src/`, which is why the conditional entries look for their
 * disabling prop anywhere in the file rather than on the tag itself.
 */
function assertStylesheetShipped(log, name, appDir, outDir) {
  const src = readSource(appDir);
  const styled = [...kitImports(src)].filter((n) => {
    if (HEADLESS_KIT_EXPORTS.has(n)) return false;
    if (!new RegExp(`<${n}[\\s/>]`).test(src)) return false;
    const prop = CONDITIONALLY_HEADLESS_KIT_EXPORTS.get(n);
    return !(prop && new RegExp(`\\b${prop}\\b`).test(src));
  });
  const importsStyles = /@pipecat-ai\/voice-ui-kit\/styles/.test(src);

  if (styled.length === 0) {
    if (importsStyles) {
      log.push(`  · ${name}: imports the kit stylesheet but renders no kit UI — drop the import\n`);
    }
    return;
  }

  if (!importsStyles) {
    throw new Error(
      `${name}: renders styled @pipecat-ai/voice-ui-kit components ` +
        `(${styled.join(", ")}) but never imports the kit's stylesheet — they ` +
        `will render unstyled. Import "@pipecat-ai/voice-ui-kit/styles.scoped" ` +
        `and wrap those components in a .vkui-root element.`,
    );
  }

  const assets = join(outDir, "assets");
  const css = (existsSync(assets) ? readdirSync(assets, { withFileTypes: true }) : []).filter(
    (e) => e.isFile() && e.name.endsWith(".css"),
  );
  if (css.length === 0) {
    throw new Error(
      `${name}: renders styled @pipecat-ai/voice-ui-kit components ` +
        `(${styled.join(", ")}) but built no CSS asset — the kit's stylesheet ` +
        `import was tree-shaken or the build dropped it.`,
    );
  }
  log.push(`  ✓ ${name}: voice-ui-kit stylesheet shipped (${css.map((e) => e.name).join(", ")})\n`);
}

// 1. The gallery's own shared chrome — the ambient presence ring and the
// notice-and-consent wording every demo shows before it opens a microphone. It
// reads pipecat's transport state and nothing else.
run("pnpm install --ignore-workspace --frozen-lockfile", join(demosDir, "shared"));
run("pnpm build", join(demosDir, "shared"));

// daily-js must not ship: every demo's vite config aliases it away with
// `noDaily()` (shared/no-daily.mjs). Its own strings in a built file mean it got in.
function assertNoDaily(log, name, outDir) {
  const assets = join(outDir, "assets");
  const hit = readdirSync(assets).filter(
    (f) => f.endsWith(".js") && DAILY_MARKER.test(readFileSync(join(assets, f), "utf8")),
  );
  if (hit.length) {
    throw new Error(`${name}: daily-js is in ${hit.join(", ")} — add noDaily() to its vite.config.ts`);
  }
  log.push(`  ✓ ${name}: no daily-js\n`);
}

// Fresh output tree.
rmSync(distDir, { recursive: true, force: true });
mkdirSync(distDir, { recursive: true });

// 2. Each demo → dist/demos/<name>/, with its wiring mapped from per-demo env,
// `jobs` at a time. Each demo's output is buffered and printed as one block when
// it finishes. The first failure stops new demos from starting; the ones already
// running finish, then the failed demos' logs are printed again in full and the
// build exits non-zero.
async function buildDemo(name) {
  const log = [];
  const started = Date.now();
  const up = name.toUpperCase();
  const appDir = join(demosDir, name, "frontend");
  const outDir = join(distDir, "demos", name);
  let error;
  try {
    await buildApp(log, appDir, outDir, {
      VITE_AGENT_ID: process.env[`VITE_${up}_AGENT`] ?? "",
      VITE_PUBLISHABLE_KEY: process.env[`VITE_${up}_PK`] ?? "",
      // Optional per-demo avatar: a character name, and an unreleased runtime that
      // only this demo loads (the global AVATAR_RUNTIME still applies when unset).
      VITE_CHARACTER: process.env[`VITE_${up}_CHARACTER`] ?? "",
      ...(process.env[`${up}_AVATAR_RUNTIME`] ? { AVATAR_RUNTIME: process.env[`${up}_AVATAR_RUNTIME`] } : {}),
    });
    assertStylesheetShipped(log, name, appDir, outDir);
    assertNoDaily(log, name, outDir);
  } catch (e) {
    error = e;
    log.push(`\n✗ ${e instanceof Error ? e.message : String(e)}\n`);
  }
  const secs = ((Date.now() - started) / 1000).toFixed(1);
  const status = error ? "FAILED" : "ok";
  console.log(`\n=== ${name} (${status}, ${secs}s) ===${log.join("").trimEnd()}`);
  return { name, secs, error, log };
}

console.log(`\nbuilding ${demoNames.length} demos, ${jobs} at a time (DEMOS_BUILD_JOBS to change)`);
if (unlistedNames.length) console.log(`unlisted (built, no gallery card): ${unlistedNames.join(", ")}`);
// Longest first, so the slowest demo is not the last one started: a build script
// with more steps than `tsc && vite build` (fernhollow renders its product
// images, ~80 s; several write route shells) goes ahead of the rest. The sort is
// stable, so ties keep manifest order. Output layout does not depend on order.
const buildSteps = (name) =>
  (JSON.parse(readFileSync(join(demosDir, name, "frontend", "package.json"), "utf8")).scripts
    ?.build ?? "").split("&&").length;
const queue = [...demoNames].sort((a, b) => buildSteps(b) - buildSteps(a));
const results = [];
let failed = false;
await Promise.all(
  Array.from({ length: Math.min(jobs, queue.length) }, async () => {
    while (!failed && queue.length) {
      const r = await buildDemo(queue.shift());
      results.push(r);
      if (r.error) failed = true;
    }
  }),
);

const failures = results.filter((r) => r.error);
if (failures.length) {
  for (const f of failures) {
    console.error(`\n=== ${f.name}: full log of the failed build ===${f.log.join("").trimEnd()}`);
  }
  const skipped = queue.length ? `; not started: ${queue.join(", ")}` : "";
  console.error(`\n✗ ${failures.map((f) => f.name).join(", ")} failed${skipped}`);
  process.exit(1);
}

const slowest = [...results].sort((a, b) => b.secs - a.secs).slice(0, 5);
console.log(`\nslowest: ${slowest.map((r) => `${r.name} ${r.secs}s`).join(", ")}`);
console.log(`\n✓ assembled ${demoNames.length} demos → ${distDir.replace(repoRoot, ".")}`);
