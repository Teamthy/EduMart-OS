// Runs after `next build`: lists what the offline page needs and writes public/sw.js.
import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { posix } from "node:path";
import { gzipSync } from "node:zlib";
import { build } from "esbuild";

// Every student who downloads a set pays for this in data once, and it is what the download
// sheet tells them (APP_BYTES in lib/offline/worker.ts). Raise both together or neither.
const MAX_TRANSFER = 900_000;

const read = (path) => readFileSync(new URL(`../${path}`, import.meta.url));
const json = (path) => JSON.parse(read(path).toString());

const pages = json(".next/app-build-manifest.json").pages;
const files = new Set();
// What the page itself asks for (the site's error screen is only listed there). The polyfills are
// for browsers too old to have service workers.
const html = read(".next/server/app/offline.html");
for (const [, file] of html.toString().matchAll(/(?:src|href)="\/_next\/([^"?]+)/g)) {
  if (!file.includes("polyfills")) files.add(file);
}
for (const page of ["/layout", "/offline/layout", "/offline/page"]) {
  if (!pages[page]) throw new Error(`service worker: the build has no ${page}`);
  pages[page].forEach((file) => files.add(file));
}
const maths = Object.entries(json(".next/react-loadable-manifest.json")).filter(([key]) => key.endsWith("-> ./math-view"));
if (maths.length === 0) throw new Error("service worker: the maths typesetting was not found");
maths.forEach(([, entry]) => entry.files.forEach((file) => files.add(file)));

// The fonts the stylesheets name. Every phone that can run this reads woff2.
for (const css of [...files].filter((file) => file.endsWith(".css"))) {
  for (const [, url] of read(`.next/${css}`).toString().matchAll(/url\(["']?([^"')]+\.woff2)["']?\)/g)) {
    files.add(url.startsWith("/_next/") ? url.slice("/_next/".length) : posix.join(posix.dirname(css), url));
  }
}

// Names under _next/static carry a hash of their content, so they need no revision.
const entries = [...files].sort().map((file) => ({ url: `/_next/${file}`, revision: null }));
entries.push({ url: "/offline", revision: createHash("sha256").update(html).digest("hex").slice(0, 16) });

const transfer = [...files].reduce((n, file) => n + (file.endsWith(".woff2") ? read(`.next/${file}`).length : gzipSync(read(`.next/${file}`)).length), gzipSync(html).length);
if (transfer > MAX_TRANSFER) throw new Error(`service worker: ${transfer} bytes to save the offline page, more than ${MAX_TRANSFER}`);

await build({
  entryPoints: [new URL("../sw/worker.js", import.meta.url).pathname],
  outfile: new URL("../public/sw.js", import.meta.url).pathname,
  bundle: true,
  minify: true,
  target: "es2020",
  define: { "process.env.NODE_ENV": '"production"', "self.__PRECACHE__": JSON.stringify(entries) },
  logLevel: "warning",
});
console.log(`service worker: ${entries.length} files, ${Math.round(transfer / 1000)} kB to download`);
