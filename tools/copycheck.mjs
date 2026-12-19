// Copy check: scans what players read (the string tables, README, website,
// changelog, privacy and terms) for filler, hype and AI-isms, and prints each
// hit with its file and line. Warning level: exits 0 unless --strict.
//
//   node tools/copycheck.mjs [--strict]
//
// Rules (docs/DESIGN.md, "Copy is labels, values and commands"):
// - banned words and phrases, everywhere scanned;
// - exclamation marks and emoji, everywhere scanned;
// - em dashes and sentences over 14 words, in the UI string tables only.
// A hit that is right as it is goes in ALLOW with the reason.
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const ROOT = path.join(path.dirname(fileURLToPath(import.meta.url)), "..");

// UI string tables: every string literal on these lines is player-facing text.
const TABLES = [
  "internal/winui/i18n.go",
  "internal/app/desktop.go",
  "deck/i18n/extras.json",
  "deck/themes/themes.json",
  "deck/themes/deadfront-common/strings.js",
  "data/i18n.json",
  "data/alerts.json",
  "streamdeck/com.spoolup.deck.sdPlugin/manifest.json",
  "streamdeck/com.spoolup.deck.sdPlugin/pi/pi.js",
  "android/app/src/main/res/values/strings.xml",
  "android/app/src/main/res/values-es/strings.xml",
  "android/app/src/main/res/values-fr/strings.xml",
  "android/app/src/main/res/values-de/strings.xml",
];
// Prose players read.
const DOCS = ["README.md", "site/index.html", "docs/PRIVACY.md", "docs/TERMS.md", "CHANGELOG.md"];

const BANNED = [
  /\bpowerful\b/i, /\bseamless(ly)?\b/i, /\bbeautiful(ly)?\b/i, /\bstunning\b/i, /\beffortless(ly)?\b/i,
  /\bunbelievabl[ey]\b/i, /\bsimply\b/i, /\bjust works\b/i, /\bnever leaves\b/i, /\byour choice\b/i,
  /\bso you can\b/i, /\bwhich means\b/i, /\bzero setup\b/i, /\bone exe\b/i, /\bout of the box\b/i,
  /\bcutting[- ]edge\b/i, /\bgame[- ]changer\b/i, /\brevolutionary\b/i, /\bsupercharge/i, /\bwith ease\b/i,
  /\bmagic(al)?\b/i, /\bblazing\b/i, /\bnothing to set up\b/i, /\bbuilt to be\b/i, /\bnot just\b/i,
];
const EMOJI = /\p{Extended_Pictographic}/u;

// [file, substring, reason]
const ALLOW = [
  ["data/i18n.json", "—", "unknown-value placeholder"],
];
const allowed = (file, text) => ALLOW.some(([f, s]) => f === file && text.includes(s));

const hits = [];
const hit = (file, line, rule, text) => { if (!allowed(file, text)) hits.push({ file, line, rule, text: text.trim().slice(0, 120) }); };

// string literals on a line ("..." or '...'), plus XML <string> bodies
function literals(file, line) {
  if (file.endsWith(".xml")) return [...line.matchAll(/<string[^>]*>([^<]*)<\/string>/g)].map((m) => m[1].replace(/\\'/g, "'"));
  const out = [];
  for (const m of line.matchAll(/"((?:[^"\\]|\\.)*)"/g)) out.push(m[1]);
  return out.filter((s) => /\s/.test(s) || /[A-Za-zÀ-ÿ]{3}/.test(s));
}
// code and comments in a table file aren't text: only lines that look like table entries
function tableLine(file, line) {
  const t = line.trim();
  if (t.startsWith("//") || t.startsWith("<!--") || t.startsWith("#") || t.startsWith("\"about\":")) return false; // notes for contributors
  if (file.endsWith(".js") && !/^\s*("[^"]*"|[\w.]+|"[\w.-]+")\s*:/.test(line) && !/^\s*"/.test(line)) return false;
  if (file.endsWith(".go") && !/^\s*"[^"]+":\s*\{/.test(line) && !/^\s*"(asks|off|live|keys|dry|nodev|onedev|devs)"/.test(line) && !/\{"(en|es|fr|de)"/.test(line)) return false;
  return true;
}
const words = (s) => s.replace(/\{[^}]*\}|%\d\$s/g, "x").split(/\s+/).filter(Boolean).length;

for (const file of TABLES) {
  const p = path.join(ROOT, file);
  if (!fs.existsSync(p)) { hit(file, 0, "missing", "file not found"); continue; }
  fs.readFileSync(p, "utf8").split(/\r?\n/).forEach((line, i) => {
    if (!tableLine(file, line)) return;
    for (const s of literals(file, line)) {
      if (/^[a-z0-9_.#-]+$/i.test(s) || /^(https?:|[./])/.test(s)) continue; // ids, keys, paths
      for (const re of BANNED) if (re.test(s)) hit(file, i + 1, "banned " + re.source, s);
      if (s.includes("!")) hit(file, i + 1, "exclamation", s);
      if (EMOJI.test(s)) hit(file, i + 1, "emoji", s);
      if (s.includes("—")) hit(file, i + 1, "em dash", s);
      for (const sentence of s.split(/(?<=[.?;:])\s+/)) if (words(sentence) > 14) hit(file, i + 1, "long sentence", sentence);
    }
  });
}

for (const file of DOCS) {
  const p = path.join(ROOT, file);
  if (!fs.existsSync(p)) { hit(file, 0, "missing", "file not found"); continue; }
  let lines = fs.readFileSync(p, "utf8").split(/\r?\n/);
  let first = 0;
  if (file === "CHANGELOG.md") {
    // only the newest version's section: older ones are history
    const a = lines.findIndex((l) => l.startsWith("## "));
    const b = lines.findIndex((l, k) => k > a && l.startsWith("## "));
    first = a; lines = lines.slice(a, b < 0 ? undefined : b);
  }
  let code = false;
  lines.forEach((line, k) => {
    if (/^\s*```/.test(line)) { code = !code; return; }
    if (/<(script|style)\b/.test(line) && !/<\/(script|style)>/.test(line)) { code = true; return; }
    if (/<\/(script|style)>/.test(line)) { code = false; return; }
    if (code) return;
    const text = file.endsWith(".html") ? line.replace(/<[^>]+>/g, " ").replace(/&amp;/g, "&") : line.replace(/`[^`]*`/g, "").replace(/\]\([^)]*\)/g, "]");
    for (const re of BANNED) if (re.test(text)) hit(file, first + k + 1, "banned " + re.source, text);
    if (/!(?![[(=])/.test(text.replace(/<!--.*?-->|<!doctype[^>]*>/gi, ""))) hit(file, first + k + 1, "exclamation", text);
    if (EMOJI.test(text)) hit(file, first + k + 1, "emoji", text);
  });
}

for (const h of hits) console.log(`${h.file}:${h.line}  ${h.rule}  ${h.text}`);
console.log(hits.length ? `copycheck: ${hits.length} warning${hits.length > 1 ? "s" : ""}` : "copycheck: clean");
if (hits.length && process.argv.includes("--strict")) process.exit(1);
