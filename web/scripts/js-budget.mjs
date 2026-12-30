// Fails the build when an exam screen needs more than 150 KB of JavaScript (gzipped) to open.
// Formula typesetting is not counted: it is fetched only for a question that has a formula.
import { readFileSync } from "node:fs";
import { gzipSync } from "node:zlib";

const BUDGET_KB = 150;
const SCREENS = ["/practice/[id]/page", "/mock/[id]/page", "/offline/page"];

const read = (file) => JSON.parse(readFileSync(new URL(`../.next/${file}`, import.meta.url), "utf8"));
const pages = read("app-build-manifest.json").pages;
const shared = read("build-manifest.json").rootMainFiles;
let over = false;
for (const screen of SCREENS) {
  if (!pages[screen]) throw new Error(`${screen} is not in the build`);
  const files = new Set([...shared, ...pages[screen]].filter((f) => f.endsWith(".js")));
  const kb = [...files].reduce((sum, f) => sum + gzipSync(readFileSync(new URL(`../.next/${f}`, import.meta.url))).length, 0) / 1024;
  console.log(`${screen}: ${kb.toFixed(1)} KB of ${BUDGET_KB}`);
  over ||= kb > BUDGET_KB;
}
if (over) {
  console.error("An exam screen is over its JavaScript budget.");
  process.exit(1);
}
