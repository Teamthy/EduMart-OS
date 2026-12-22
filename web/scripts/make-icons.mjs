// Renders the app icons from one SVG. Run with: node scripts/make-icons.mjs
import { writeFileSync } from "node:fs";
import { chromium } from "playwright";

// `pad` is the safe-zone inset: a maskable icon may be cropped to a circle, so its mark must sit
// within the centre 80%.
const svg = (pad) => `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 512 512">
  <rect width="512" height="512" fill="#14121f" ${pad === 0 ? 'rx="96"' : ""}/>
  <g transform="translate(256 256) scale(${1 - pad}) translate(-256 -256)">
    <path d="M168 128h188v52H224v50h116v50H224v52h132v52H168z" fill="#b9a5ff"/>
  </g>
</svg>`;

writeFileSync("app/icon.svg", svg(0));
const browser = await chromium.launch();
for (const [name, size, pad] of [["icon-192", 192, 0], ["icon-512", 512, 0], ["maskable-512", 512, 0.28], ["apple-touch-icon", 180, 0.12]]) {
  const page = await browser.newPage({ viewport: { width: size, height: size } });
  await page.setContent(`<style>body{margin:0}svg{display:block;width:${size}px;height:${size}px}</style>${svg(pad)}`);
  await page.screenshot({ path: `public/icons/${name}.png`, omitBackground: pad === 0 });
  await page.close();
}
await browser.close();
