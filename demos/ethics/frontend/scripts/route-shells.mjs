/**
 * A file at every static route, so deep links and refreshes work on static
 * hosting. The apex serves static files first and answers anything else with
 * ITS OWN index.html (the marketing home page), so a route with no file behind
 * it would show the wrong site on reload. After `vite build`, this writes a
 * copy of dist/index.html at each route with that page's <title>.
 *
 * A case report is not written one by one: every link the app makes is
 * /cases/case?ref=<ref>, served by the one file at /cases/case/index.html.
 */
import { mkdir, readFile, writeFile } from "node:fs/promises";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
const dist = join(here, "..", "dist");
const shell = await readFile(join(dist, "index.html"), "utf8");
const BRAND = "Sutrava";
const escape = (s) => s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");

const routes = [
  ["speak-up", "Speak-Up Helpline"],
  ["cases", "Ethics Office: cases"],
  ["cases/case", "Ethics Office: case report"],
];

for (const [path, title] of routes) {
  const html = shell.replace(/<title>[^<]*<\/title>/, `<title>${escape(`${title} · ${BRAND}`)}</title>`);
  const target = join(dist, path, "index.html");
  await mkdir(dirname(target), { recursive: true });
  await writeFile(target, html);
}
console.log(`route-shells: ${routes.length} routes`);
