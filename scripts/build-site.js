// Puts the website together in _site/ for GitHub Pages:
//
//   node scripts/build-site.js
//
// - site/ is the page itself (index.html, style.css, main.js, img/*.webp);
// - docs/img/*.png go to img/ (hero.png is the page's Open Graph image);
// - the deck (deck/, without the Bridge, dev servers and tests) and the data files it reads
//   go to demo/, so demo/?demo runs the real deck with its simulated game. The deck loads
//   everything with relative URLs (data from "data/" next to index.html), so it works under
//   a project site's /SpoolUp/ path as is;
// - the deck's fonts go to fonts/ and the app icon to icon.svg / icon-*.png.
//
// Node built-ins only. It fails if the page links to a file the build didn't produce.
"use strict";
const fs = require("fs");
const path = require("path");

const ROOT = path.join(__dirname, "..");
const OUT = path.join(ROOT, "_site");
const rel = (p) => path.relative(ROOT, p).split(path.sep).join("/");

function copy(from, to, keep = () => true) {
  const src = path.join(ROOT, from);
  if (!fs.existsSync(src)) throw new Error(`${from} is missing`);
  fs.cpSync(src, path.join(OUT, to), { recursive: true, filter: (p) => keep(rel(p), fs.statSync(p).isDirectory()) });
}

fs.rmSync(OUT, { recursive: true, force: true });
fs.mkdirSync(OUT, { recursive: true });

copy("site", ".");
copy("docs/img", "img", (p, dir) => dir || /\.(png|jpe?g|webp|svg)$/i.test(p));

// The deck as the demo. Left out: the Bridge (the PC window), dev servers, docs, node
// checks and tests, and the stand-in catalog (data/actions.json is there).
const deckSkip = [/^deck\/bridge(\/|$)/, /^deck\/fixtures(\/|$)/, /^deck\/dev-server\.mjs$/, /\.md$/, /\.test\.m?js$/, /^deck\/js\/core\/check-models\.mjs$/];
copy("deck", "demo", (p) => !deckSkip.some((re) => re.test(p)));
// Only the data files the deck reads (main.js, icons.js, i18n.js).
const deckData = ["actions.json", "stations.json", "alerts.json", "icons.json", "i18n.json"];
for (const f of deckData) copy("data/" + f, "demo/data/" + f);

copy("deck/fonts", "fonts", (p, dir) => dir || /\.(woff2|md)$/.test(p));
copy("assets/icon/spoolup.svg", "icon.svg");
copy("assets/icon/png/spoolup-32.png", "icon-32.png");
copy("assets/icon/png/spoolup-256.png", "icon-256.png");
fs.writeFileSync(path.join(OUT, ".nojekyll"), ""); // serve files as they are

// Every local file the page points at must exist.
const html = fs.readFileSync(path.join(OUT, "index.html"), "utf8");
const css = fs.readFileSync(path.join(OUT, "style.css"), "utf8");
const refs = new Set();
for (const m of html.matchAll(/\s(?:src|href|data-src|data-img)="([^"#]+)"/g)) refs.add(m[1]);
for (const m of html.matchAll(/\ssrcset="([^"]+)"/g)) for (const part of m[1].split(",")) refs.add(part.trim().split(/\s+/)[0]);
for (const m of css.matchAll(/url\("?([^")]+)"?\)/g)) refs.add(m[1]);
const missing = [...refs]
  .filter((r) => !/^(https?:|mailto:|data:)/.test(r))
  .map((r) => r.replace(/&amp;/g, "&").split("?")[0])
  .filter((r) => r && !fs.existsSync(path.join(OUT, r.endsWith("/") ? r + "index.html" : r)));
if (missing.length) throw new Error("index.html or style.css links to files the build didn't make: " + missing.join(", "));
const external = [...html.matchAll(/\s(?:src|srcset)="(https?:[^"]+)"/g)].map((m) => m[1]);
if (external.length) throw new Error("the page loads from other sites: " + external.join(", "));

// Sizes
const walk = (dir) => fs.readdirSync(dir, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? walk(path.join(dir, e.name)) : [path.join(dir, e.name)]));
const kb = (n) => (n / 1024).toFixed(0).padStart(6) + " KB";
const size = (files) => files.reduce((n, f) => n + fs.statSync(f).size, 0);
const all = walk(OUT);
const under = (d) => all.filter((f) => f.startsWith(path.join(OUT, d) + path.sep));
const top = all.filter((f) => path.dirname(f) === OUT);
console.log("Built _site/:");
console.log(`  page (html, css, js, icons) ${kb(size(top))}`);
console.log(`  fonts                       ${kb(size(under("fonts")))}`);
console.log(`  img                         ${kb(size(under("img")))}`);
console.log(`  demo (the deck)             ${kb(size(under("demo")))}  ${under("demo").length} files`);
console.log(`  total                       ${kb(size(all))}  ${all.length} files`);
