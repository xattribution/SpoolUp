// Copies the deck (deck/, with data/ as deck/data/) into ios/Deck/ for the app's offline demo
// (DemoScheme.swift), the same files the Android app bundles:
//
//   node ios/bundle-deck.mjs
//
// Run it before each build. ios/Deck/ is never committed.
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const root = path.join(here, "..");
const out = path.join(here, "Deck");
const rel = (base, src) => path.relative(base, src).replaceAll("\\", "/");

fs.rmSync(out, { recursive: true, force: true });
const deck = path.join(root, "deck"), data = path.join(root, "data");
fs.cpSync(deck, out, { recursive: true, filter: (src) => !/^fixtures(\/|$)|(^|\/)dev(\/|$)|\.mjs$|^README\.md$/.test(rel(deck, src)) });
fs.mkdirSync(path.join(out, "data"), { recursive: true });
for (const f of fs.readdirSync(data)) {
  if (f.endsWith(".json") && !f.endsWith(".tests.json")) fs.copyFileSync(path.join(data, f), path.join(out, "data", f));
}
console.log(`Bundled the deck in ios/Deck/: ${fs.readdirSync(out, { recursive: true }).length} files and folders.`);
