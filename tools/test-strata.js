// Tests for the Strata interface (public/strata/) and for what it stands on
// (public/cockpit.js). What a layout is read into and the text run anywhere; the plates
// need a browser, so those tests run when Playwright can be loaded and are skipped
// without it:
//
//   NODE_PATH=$(npm root -g) node --test tools/test-strata.js
"use strict";
const { test, before, after } = require("node:test");
const assert = require("node:assert/strict");
const fs = require("fs");
const http = require("http");
const path = require("path");

const ROOT = path.join(__dirname, "..");
const DIR = path.join(ROOT, "public", "strata");
const isBtn = (o) => Boolean(o) && typeof o === "object" && typeof o.id === "string" && typeof o.keys === "string";

// cockpit.js reads a layout with no page behind it; only this much of a browser is needed.
function reader() {
  const kept = { window: global.window, document: global.document };
  global.window = {};
  global.document = { documentElement: { lang: "en" } };
  const file = path.join(ROOT, "public", "cockpit.js");
  delete require.cache[require.resolve(file)];
  require(file);
  const read = global.window.DeckCockpit.read;
  global.window = kept.window; global.document = kept.document;
  return read;
}
const layouts = () => fs.readdirSync(path.join(ROOT, "layouts")).filter((f) => f.endsWith(".json"))
  .map((f) => [f, JSON.parse(fs.readFileSync(path.join(ROOT, "layouts", f), "utf8"))]);

test("every button of every built-in layout has a place: on a panel or on a mechanism, never both", () => {
  const read = reader();
  let checked = 0;
  for (const [file, layout] of layouts()) {
    if (!layout.panels) continue; // tabbed layouts keep the older renderer
    const ids = new Set();
    const each = (o) => { if (Array.isArray(o)) { o.forEach(each); return; } if (!o || typeof o !== "object") return; if (isBtn(o)) ids.add(o.id); Object.values(o).forEach(each); };
    each(layout.panels);
    const M = read(layout);
    const placed = new Set(M.taken);
    for (const p of M.panels) {
      const once = new Set();
      for (const e of p.entries) {
        if (!e.btn) continue;
        assert.ok(!once.has(e.btn.id), `${file}: ${e.btn.id} is on ${p.id} twice`);
        assert.ok(!M.taken.has(e.btn.id), `${file}: ${e.btn.id} is on a mechanism and on a panel`);
        once.add(e.btn.id); placed.add(e.btn.id);
      }
    }
    assert.deepEqual([...ids].filter((id) => !placed.has(id)), [], `${file}: buttons with no place`);
    // a mechanism is shown on the plate of the panel it was written in, so that panel is kept
    for (const at of Object.values(M.mech.at)) assert.ok(M.panels.some((p) => p.id === at), `${file}: ${at} holds a mechanism and is shown`);
    checked++;
  }
  assert.ok(checked > 5);
});

test("a plate's instruments and key clusters hold every button its panel shows, each key in one cluster", () => {
  const read = reader();
  let instruments = 0;
  for (const [file, layout] of layouts()) {
    if (!layout.panels) continue;
    for (const p of read(layout).panels) {
      const held = new Set(), keyed = new Set();
      for (const s of p.sections) {
        assert.ok(Array.isArray(s.when) && Array.isArray(s.btns), `${file}: ${p.id} has a ${s.kind} section the plate can lay out`);
        for (const b of s.btns) held.add(b.id);
        // a second switch for the same power is shown once: only where it presses the same keys
        for (const b of s.folded || []) { assert.ok(s.btns.some((t) => t.keys === b.keys && t.state.group === b.state.group), `${file}: ${b.id} is folded into a switch that presses the same keys`); held.add(b.id); }
        if (s.kind !== "keys") { instruments++; continue; }
        assert.ok(s.items.length > 0, `${file}: ${p.id} has no empty cluster`);
        for (const it of s.items) if (it.btn) { assert.ok(!keyed.has(it.btn.id), `${file}: ${it.btn.id} is in two clusters of ${p.id}`); keyed.add(it.btn.id); }
      }
      assert.deepEqual(p.entries.filter((e) => e.btn && !held.has(e.btn.id)).map((e) => e.btn.id), [], `${file}: ${p.id} shows buttons its plate has no place for`);
    }
  }
  assert.ok(instruments > 20, "the layouts' instruments were found");
  // the HUD's Pilot panel: the dial, the power levels with what sets them, the drive, and the lever with its group
  const pilot = read(JSON.parse(fs.readFileSync(path.join(ROOT, "layouts", "hud.json"), "utf8"))).panels.find((p) => p.id === "pilot");
  assert.deepEqual(pilot.sections.map((s) => s.kind), ["keys", "lever", "rotary", "keys", "power", "quantum", "keys", "fader"]);
  assert.equal(pilot.sections[1].home, pilot.sections[0].id, "the lever knows the cluster it was written in");
  const power = pilot.sections.find((s) => s.kind === "power");
  assert.deepEqual(power.cols.map((q) => [q.max && q.max.id, q.min && q.min.id, q.toggle && q.toggle.id]), [["pw-wep-max", "pw-wep-min", "qt-wep"], ["pw-thr-max", "pw-thr-min", "qt-thr"], ["pw-shd-max", "pw-shd-min", "sh-power"]]);
  assert.equal(power.reset.id, "pw-reset");
});

test("the HUD's lever, levels, fader and slide are set aside, each with the panel it was written in", () => {
  const M = reader()(JSON.parse(fs.readFileSync(path.join(ROOT, "layouts", "hud.json"), "utf8")));
  assert.equal(M.mech.lever.button.id, "pl-gear");
  assert.deepEqual(M.mech.levels.map((l) => l.id), ["pw-wep-level", "pw-thr-level", "pw-shd-level"]);
  assert.deepEqual(M.mech.toggles.map((b) => b && b.state.group), ["weapons-power", "thruster-power", "shield-power"]);
  assert.equal(M.mech.fader.id, "fa-range");
  assert.equal(M.mech.slider.id, "qt-eject");
  assert.deepEqual(M.mech.at, { lever: "power-landing", levels: "power-landing", fader: "flight-assist", slider: "qt-systems" });
  assert.equal(M.chrome.length, 5);
  assert.equal(M.voice, true);
  assert.equal(M.grid, true);
  const pilot = M.panels[0].entries;
  assert.ok(pilot.some((e) => e.local && e.local.group === "approach"));
  assert.deepEqual(pilot.find((e) => e.btn && e.btn.id === "pl-vtol").when, [["approach", "landing"]]);
});

test("a panel with nothing but a mechanism is still a panel, and an empty one is not", () => {
  const key = (id) => ({ id, label: id, keys: "f1" });
  const M = reader()({ regions: [{ id: "left", panels: ["a", "lev"] }],
    panels: { a: { title: "A", elements: [key("one"), { type: "row", items: [key("two"), { ref: "three" }] }] }, lev: { title: "Lever", elements: [{ type: "lever", button: key("gear") }] }, b: { title: "B", elements: [key("three")] }, empty: { title: "Empty", elements: [] } } });
  assert.deepEqual(M.panels.map((p) => [p.id, p.entries.map((e) => e.btn.id)]), [["a", ["one", "two", "three"]], ["lev", []], ["b", ["three"]]]);
  assert.equal(M.mech.at.lever, "lev");
  assert.ok(M.taken.has("gear"));
  assert.equal(M.grid, false);
});

test("the files the loader names are there, and so is the font's license", () => {
  const index = fs.readFileSync(path.join(DIR, "index.js"), "utf8");
  const files = JSON.parse(index.match(/const FILES = (\[[^\]]+\])/)[1].replace(/'/g, '"'));
  assert.ok(files.length >= 4);
  for (const f of [...files, "strata.css"]) assert.ok(fs.existsSync(path.join(DIR, f)), f);
  const css = fs.readFileSync(path.join(DIR, "strata.css"), "utf8");
  const fonts = [...css.matchAll(/url\(((?:\.\.\/deadfront\/)?fonts\/[^)]+)\)/g)].map((m) => m[1]);
  assert.ok(fonts.length > 0);
  for (const f of fonts) assert.ok(fs.existsSync(path.join(DIR, f)), f);
  assert.deepEqual(fs.readdirSync(path.join(DIR, "fonts")).filter((f) => f.endsWith(".woff2")).sort(), fonts.filter((f) => f.startsWith("fonts/")).map((f) => f.slice(6)).sort(), "every font shipped is one the plates use");
  // each family shipped in this folder has its copyright line above the license
  const license = fs.readFileSync(path.join(DIR, "fonts", "OFL.txt"), "utf8");
  assert.match(license, /SIL OPEN FONT LICENSE Version 1\.1/);
  const families = [...css.matchAll(/font-family: "([^"]+)";[^}]*url\(fonts\//g)].map((m) => m[1]);
  assert.deepEqual([...new Set(families)].sort(), ["Cormorant Garamond", "Dosis", "Jost", "Poiret One"]);
  for (const family of families) assert.ok(license.split("\n\n")[0].includes(`${family}: Copyright`), family);
  // the installer's notices carry it, and the page loads the interface
  assert.match(fs.readFileSync(path.join(ROOT, "scripts", "build.js"), "utf8"), /"public", "strata", "fonts", "OFL\.txt"/);
  assert.match(fs.readFileSync(path.join(ROOT, "public", "index.html"), "utf8"), /<script src="strata\/index\.js"><\/script>/);
});

test("what is engraved on the plates has Spanish, French and German rows", () => {
  const kept = { window: global.window, document: global.document, localStorage: global.localStorage, navigator: global.navigator };
  const set = (name, value) => Object.defineProperty(global, name, { value, configurable: true, writable: true });
  set("window", {}); set("document", { documentElement: {} }); set("localStorage", { getItem: () => null, setItem() {} }); set("navigator", { language: "en" });
  const file = path.join(ROOT, "public", "i18n.js");
  delete require.cache[require.resolve(file)];
  require(file);
  const I = global.window.DeckI18n;
  const deck = fs.readFileSync(path.join(DIR, "deck.js"), "utf8"), cockpit = fs.readFileSync(path.join(ROOT, "public", "cockpit.js"), "utf8");
  const words = new Set([...deck.matchAll(/tr\('([^']+)'\)/g)].map((m) => m[1]));
  // what an instrument is called where the layout gives it no name, and the names of its halves
  const parts = fs.readFileSync(path.join(DIR, "parts.js"), "utf8");
  for (const m of parts.matchAll(/tr\('([^']+)'\)|\|\| '([A-Z][A-Za-z -]+)'/g)) words.add(m[1] || m[2]);
  for (const m of deck.matchAll(/\[\['SPEED'[^\n]+|\[\['H2'[^\n]+/g)) for (const w of m[0].matchAll(/\['([A-Z0-9]+)'/g)) words.add(w[1]);
  for (const m of cockpit.matchAll(/text: '([^']+)'|\['[a-z0-9]+', '([A-Z ]+)', '(?:amber|red)'/g)) words.add(m[1] || m[2]);
  // what a control says while the game wouldn't act on it
  const needs = /const NEED_WORD = \{([^}]+)\}/.exec(cockpit);
  for (const m of needs[1].matchAll(/: '([A-Z ]+)'/g)) words.add(m[1]);
  assert.ok(words.has("NEEDS NAV") && words.has("WEAPONS OFF"));
  assert.ok(words.size > 20, "the words were found");
  for (const w of ["NOT TAKEN", "ASSUMED", "NOT KNOWN", "NO ALERTS", "FUEL LOW", "Not connected to the PC"]) assert.ok(words.has(w), w);
  // the same in all four languages
  const same = new Set(["PC", "G", "H2", "Quantum"]);
  for (const w of [...words, "Strata could not be drawn on this device"]) {
    if (same.has(w)) continue;
    assert.ok(["es", "fr", "de"].some((lang) => { I.set(lang); return I.t(w) !== w; }), `${w} has no row`);
  }
  I.set("en");
  for (const [k, v] of Object.entries(kept)) set(k, v);
});

// ---------- the plates in a browser ----------
let playwright = null;
try { playwright = require("playwright"); } catch { /* skipped below */ }
const skip = playwright ? false : "needs Playwright";

const TYPES = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".json": "application/json", ".svg": "image/svg+xml", ".png": "image/png", ".webmanifest": "application/manifest+json", ".woff2": "font/woff2" };
let server = null, browser = null, origin = "";

before(async () => {
  if (!playwright) return;
  // public/ at the root and layouts/ beside it, as the website's "Try it" page has them.
  server = http.createServer((req, res) => {
    const name = decodeURIComponent(new URL(req.url, "http://x").pathname).replace(/^\/+/, "") || "index.html";
    const file = path.join(ROOT, name.startsWith("layouts/") ? "" : "public", name);
    if (!file.startsWith(ROOT + path.sep) || !fs.existsSync(file) || !fs.statSync(file).isFile()) { res.writeHead(404); res.end(); return; }
    res.writeHead(200, { "content-type": TYPES[path.extname(file)] || "application/octet-stream", "cache-control": "no-store" });
    res.end(fs.readFileSync(file));
  });
  await new Promise((done) => server.listen(0, "127.0.0.1", done));
  origin = `http://127.0.0.1:${server.address().port}`;
  browser = await playwright.chromium.launch();
});
after(async () => {
  if (browser) await browser.close();
  if (server) await new Promise((done) => server.close(done));
});

// A tablet with the deck open in its demo mode. `kept` is what the tablet remembers
// (Deck settings are kept in localStorage); `without` are files that fail to load.
async function tablet({ query = "?demo&ui=strata", kept = {}, without = [] } = {}) {
  const context = await browser.newContext({ viewport: { width: 1194, height: 834 }, screen: { width: 1194, height: 834 } });
  await context.route((url) => url.origin !== origin, (route) => route.abort());
  for (const f of without) await context.route(`**/${f}`, (route) => route.abort());
  await context.addInitScript(([settings]) => {
    for (const [k, v] of Object.entries(settings)) if (localStorage.getItem(k) === null) localStorage.setItem(k, v);
    // how often anything on the page asks for a frame
    window.frames_asked = 0;
    const raf = window.requestAnimationFrame.bind(window);
    window.requestAnimationFrame = (fn) => { window.frames_asked++; return raf(fn); };
  }, [{ lang: "en", "swipe-hint": "seen", ...kept }]);
  const page = await context.newPage();
  page.problems = [];
  page.on("pageerror", (err) => page.problems.push(err.message));
  await page.goto(`${origin}/index.html${query}`);
  return page;
}
const drawn = async (page) => {
  await page.waitForSelector("#canvas[data-ready]", { timeout: 30000 });
  // past the opening screen, the way a tap takes it away
  if (await page.locator("#intro").count()) await page.click("#intro", { timeout: 3000 }).catch(() => {});
  await page.waitForFunction(() => { const intro = document.getElementById("intro"); return !intro || intro.hidden || getComputedStyle(intro).display === "none"; }, null, { timeout: 10000 }).catch(() => {});
  await page.evaluate(() => { const intro = document.getElementById("intro"); if (intro) intro.remove(); });
  await page.waitForTimeout(600);
};
const center = async (page, selector) => { const box = await (await page.waitForSelector(selector)).boundingBox(); return { x: box.x + box.width / 2, y: box.y + box.height / 2, box }; };
const tapAt = async (page, selector) => { const c = await center(page, selector); await page.mouse.click(c.x, c.y); };
const pad = (id) => `.st-plate[data-depth="0"] [data-btn="${id}"]`;
const shows = (page, id) => page.evaluate((sel) => { const el = document.querySelector(sel); return el ? [el.dataset.state, el.dataset.word] : null; }, pad(id));
const deck = (page, key) => page.evaluate((k) => document.querySelector(".st-deck").dataset[k] || "", key);
const tab = (name) => `.st-lit > .st-hits [aria-label="${name}"]`;
const framesIn = async (page, ms) => {
  const from = await page.evaluate(() => window.frames_asked);
  await page.waitForTimeout(ms);
  return (await page.evaluate(() => window.frames_asked)) - from;
};
const dragTo = async (page, from, to, hold = 0) => {
  await page.mouse.move(from.x, from.y); await page.mouse.down();
  for (let i = 1; i <= 8; i++) { await page.mouse.move(from.x + (to.x - from.x) * i / 8, from.y + (to.y - from.y) * i / 8); await page.waitForTimeout(25); }
  if (hold) await page.waitForTimeout(hold);
  await page.mouse.up();
};

test("the plates draw the HUD; a press is sent, shown and recorded, and a refused one says so", { skip }, async () => {
  const page = await tablet();
  await drawn(page);
  assert.equal(await page.evaluate(() => document.documentElement.dataset.ui), "strata");
  assert.equal(await page.locator(".st-deck").count(), 1);
  // with no theme chosen the deck's is RSI, and so is the glass. Its lettering ships with the
  // plates, so it is there in a browser with no way out
  assert.equal(await page.evaluate(() => document.querySelector(".st-deck").dataset.maker), "rsi");
  assert.equal(await page.evaluate(() => document.fonts.check('600 16px "Barlow Condensed"')), true);
  const index = await center(page, tab("Pilot")), glass = await page.locator('.st-plate[data-depth="0"]').boundingBox();
  assert.ok(index.y < glass.y + 40 && index.box.height >= 44, "the index tabs are along the top");
  assert.equal(await page.locator("#canvas .hud-btn").count(), 0, "nothing of Classic is on the stage");
  // the Pilot plate is in front: thirteen pads down its sides, the rest as keys, and the top bar's five
  assert.equal(await page.locator(tab("Pilot")).getAttribute("aria-pressed"), "true");
  assert.ok(await page.locator('.st-plate[data-depth="0"] [data-btn]').count() >= 20);
  assert.equal(await page.locator(".st-lit > .st-hits [data-btn]").count(), 5);
  // VTOL is a switch the game would report; without the game the deck only counts presses
  assert.deepEqual(await shows(page, "pl-vtol"), ["off", "OFF"]);
  assert.equal(await deck(page, "record"), "");
  await tapAt(page, pad("pl-vtol"));
  await page.waitForTimeout(700);
  assert.deepEqual(await shows(page, "pl-vtol"), ["assumed", "ASSUMED"]);
  assert.equal(await deck(page, "record"), "pl-vtol:SENT");
  // a mode is the deck's own count once its key is pressed; a press the PC didn't take
  // counted for nothing, and says so
  await tapAt(page, pad("op-guns"));
  await page.waitForTimeout(700);
  assert.deepEqual(await shows(page, "op-guns"), ["assumed", "ASSUMED"]);
  await page.evaluate((sel) => document.querySelector(sel)._deny(), pad("op-guns"));
  await page.waitForTimeout(300);
  assert.equal((await shows(page, "op-guns"))[1], "NOT TAKEN");
  assert.equal(await deck(page, "alert"), "NOT TAKEN");
  assert.equal(await deck(page, "record"), "op-guns:NOT TAKEN pl-vtol:SENT");
  await page.waitForTimeout(2200);
  assert.deepEqual(await shows(page, "op-guns"), ["off", ""]);
  assert.equal(await deck(page, "alert"), "");
  // a press with no state of its own says it went, then says nothing
  await tapAt(page, pad("pl-autoland"));
  await page.waitForTimeout(150);
  assert.deepEqual(await shows(page, "pl-autoland"), ["asked", "SENT"]);
  await page.waitForTimeout(1100);
  assert.deepEqual(await shows(page, "pl-autoland"), ["off", ""]);
  assert.equal(await deck(page, "alert"), "");
  assert.deepEqual(page.problems, []);
  await page.context().close();
});

test("with nothing to show, the plates ask for no frames", { skip }, async () => {
  const page = await tablet();
  await drawn(page);
  await page.waitForTimeout(1500);
  assert.equal(await framesIn(page, 1500), 0, "idle");
  await tapAt(page, pad("op-guns"));
  assert.ok(await framesIn(page, 500) > 0, "a press wakes them");
  await page.waitForTimeout(1500);
  assert.equal(await framesIn(page, 1500), 0, "and they rest again");
  await page.context().close();
});

test("Origin's theme gets Origin's glass: a press is shown and recorded, it rests, and another theme cuts the plates again", { skip }, async () => {
  const page = await tablet({ kept: { theme: "origin" } });
  await drawn(page);
  const maker = () => deck(page, "maker");
  assert.equal(await maker(), "origin");
  // its spine is a hand of leaves along the foot of the screen, under the plate
  const leaf = await center(page, tab("Pilot")), plate = await page.locator('.st-plate[data-depth="0"]').boundingBox();
  assert.ok(leaf.y > plate.y + plate.height - 60 && leaf.box.width < 130, "the leaves are along the bottom");
  assert.equal(await page.locator(tab("Pilot")).getAttribute("aria-pressed"), "true");
  assert.deepEqual(await shows(page, "pl-vtol"), ["off", "OFF"]);
  await tapAt(page, pad("pl-vtol"));
  await page.waitForTimeout(700);
  assert.deepEqual(await shows(page, "pl-vtol"), ["assumed", "ASSUMED"]);
  assert.equal(await deck(page, "record"), "pl-vtol:SENT");
  await page.waitForTimeout(1500);
  assert.equal(await framesIn(page, 1500), 0, "idle");
  // a leaf is tapped where it is drawn, turned on its fan
  await tapAt(page, tab("Shields"));
  await page.waitForTimeout(600);
  assert.equal(await page.locator(tab("Shields")).getAttribute("aria-pressed"), "true");
  // Drake's theme racks the same plate in Drake's cage; a theme with no glass of its own keeps Drake's
  await page.evaluate(() => document.querySelector('.card[data-theme="drake"]').click());
  await page.waitForFunction(() => { const d = document.querySelector(".st-deck"); return d && d.dataset.maker === "drake" && document.getElementById("canvas").dataset.ready; }, null, { timeout: 30000 });
  assert.equal(await page.locator(".st-deck").count(), 1);
  assert.equal(await page.locator(tab("Shields")).getAttribute("aria-pressed"), "true");
  const rack = await center(page, tab("Shields"));
  assert.ok(rack.x < plate.x + 200 && rack.box.width > 140, "the rack is down the left");
  await page.evaluate(() => document.querySelector('.card[data-theme="aegis"]').click());
  await page.waitForTimeout(800);
  assert.equal(await maker(), "drake");
  // RSI's theme files it upright, with the same plate in front
  await page.evaluate(() => document.querySelector('.card[data-theme="rsi"]').click());
  await page.waitForFunction(() => { const d = document.querySelector(".st-deck"); return d && d.dataset.maker === "rsi" && document.getElementById("canvas").dataset.ready; }, null, { timeout: 30000 });
  assert.equal(await page.locator(tab("Shields")).getAttribute("aria-pressed"), "true");
  await page.evaluate(() => document.querySelector('.card[data-theme="origin"]').click());
  await page.waitForFunction(() => { const d = document.querySelector(".st-deck"); return d && d.dataset.maker === "origin" && document.getElementById("canvas").dataset.ready; }, null, { timeout: 30000 });
  assert.equal(await page.locator(".st-deck").count(), 1);
  assert.deepEqual(page.problems, []);
  await page.context().close();
});

test("a tap on the spine brings that plate forward, the choice is kept, and the spine pages", { skip }, async () => {
  const page = await tablet();
  await drawn(page);
  const before = await page.evaluate(() => [...document.querySelectorAll('.st-plate[data-depth="0"] [data-btn]')].map((el) => el.dataset.btn));
  await tapAt(page, tab("Shields"));
  await page.waitForTimeout(600);
  const now = await page.evaluate(() => [...document.querySelectorAll('.st-plate[data-depth="0"] [data-btn]')].map((el) => el.dataset.btn));
  assert.notDeepEqual(now, before);
  assert.equal(await page.locator(tab("Shields")).getAttribute("aria-pressed"), "true");
  assert.equal(await page.locator(tab("Pilot")).getAttribute("aria-pressed"), "false");
  assert.equal(JSON.parse(await page.evaluate(() => localStorage.getItem("strata"))).panel, "shields");
  // the HUD has sixteen panels: seven to a page of the spine, and MORE
  assert.equal(await page.locator(tab("Comms")).count(), 0);
  await tapAt(page, tab("MORE")); await page.waitForTimeout(300);
  await tapAt(page, tab("MORE")); await page.waitForTimeout(300);
  assert.equal(await page.locator(tab("Comms")).count(), 1);
  // it comes back to the same plate
  await page.reload();
  await drawn(page);
  assert.equal(await page.locator(tab("Shields")).getAttribute("aria-pressed"), "true");
  assert.deepEqual(page.problems, []);
  await page.context().close();
});

test("the levels step by presses, the lever pulls the gear once, and the slide is guarded", { skip }, async () => {
  const page = await tablet();
  await drawn(page);
  await tapAt(page, tab("Power/Landing"));
  await page.waitForTimeout(600);
  // the Weapons bead, dragged up: one press a step, kept where Classic keeps it
  const beam = await center(page, '.st-plate[data-depth="0"] [aria-label="Weapons"]');
  await dragTo(page, beam, { x: beam.x, y: beam.box.y + 22 }, 900);
  const level = JSON.parse(await page.evaluate(() => localStorage.getItem("deck-grid-large"))).levels["pw-wep-level"];
  assert.ok(level >= 2 && level <= 5, `the level went up by presses (${level})`);
  assert.match(await deck(page, "record"), /^pw-wep-up:SENT/);
  // the grip, dragged down
  const lever = await center(page, '.st-plate[data-depth="0"] [aria-label="LANDING GEAR"]');
  await dragTo(page, { x: lever.x, y: lever.box.y + 70 }, { x: lever.x, y: lever.box.y + lever.box.height - 50 });
  await page.waitForTimeout(300);
  assert.match(await deck(page, "record"), /^pl-gear:SENT/);
  const sent = (await deck(page, "record")).split(" ").filter((r) => r.startsWith("pl-gear")).length;
  await page.waitForTimeout(3000);
  assert.equal((await deck(page, "record")).split(" ").filter((r) => r.startsWith("pl-gear")).length, sent, "one pull, one press");
  // the slide: behind its guard it sends nothing; with the guard tapped away it does
  for (let i = 0; i < 3 && !(await page.locator(tab("QT/Systems")).count()); i++) { await tapAt(page, tab("MORE")); await page.waitForTimeout(300); }
  await tapAt(page, tab("QT/Systems"));
  await page.waitForTimeout(600);
  const slide = await center(page, '.st-plate[data-depth="0"] [aria-label="Slide to eject"]');
  const ends = [{ x: slide.box.x + 24, y: slide.y }, { x: slide.box.x + slide.box.width - 24, y: slide.y }];
  await dragTo(page, ends[0], ends[1]);
  await page.waitForTimeout(200);
  assert.doesNotMatch(await deck(page, "record"), /qt-eject/);
  await page.mouse.click(ends[0].x - 10, slide.y);
  await page.waitForTimeout(200);
  await dragTo(page, ends[0], ends[1]);
  await page.waitForTimeout(200);
  assert.match(await deck(page, "record"), /^qt-eject:SENT/);
  assert.deepEqual(page.problems, []);
  await page.context().close();
});

test("the mode dial offers the operator modes of the master mode in force, and a key the game wouldn't take says why", { skip }, async () => {
  const page = await tablet();
  await drawn(page);
  const gone = async (id) => (await page.locator(pad(id)).count()) === 0;
  // nothing has said which master mode the ship is in: both are marked so, and every mode is offered
  assert.deepEqual(await shows(page, "fa-scm"), ["unknown", "NOT KNOWN"]);
  assert.deepEqual(await shows(page, "fa-nav"), ["unknown", "NOT KNOWN"]);
  for (const id of ["op-flight", "op-guns", "op-missile", "op-quantum", "op-scan", "op-mining", "op-salvage"]) assert.equal(await gone(id), false, id);
  // the key that swaps the two says nothing about where it swapped from
  await tapAt(page, pad("qt-scm-nav"));
  await page.waitForTimeout(900);
  assert.deepEqual(await shows(page, "fa-nav"), ["unknown", "NOT KNOWN"]);
  // NAV by the deck's own press: Quantum, Flight and Scanning are left, and NAV starts in Quantum
  await tapAt(page, pad("fa-nav"));
  await page.waitForTimeout(900);
  assert.deepEqual(await shows(page, "fa-nav"), ["assumed", "ASSUMED"]);
  assert.deepEqual(await shows(page, "fa-scm"), ["off", ""]);
  for (const id of ["op-guns", "op-missile", "op-mining", "op-salvage"]) assert.equal(await gone(id), true, id);
  assert.deepEqual(await shows(page, "op-quantum"), ["assumed", "ASSUMED"]);
  assert.deepEqual(await shows(page, "qt-engage"), ["off", "HOLD"]);
  await tapAt(page, pad("op-scan"));
  await page.waitForTimeout(900);
  assert.deepEqual(await shows(page, "op-scan"), ["assumed", "ASSUMED"]);
  assert.deepEqual(await shows(page, "op-quantum"), ["off", ""]);
  // SCM: the weapons and the working modes, no Quantum, and the drive's key says what it needs
  await tapAt(page, pad("fa-scm"));
  await page.waitForTimeout(900);
  for (const id of ["op-quantum", "op-flight"]) assert.equal(await gone(id), true, id);
  for (const id of ["op-guns", "op-missile", "op-scan", "op-mining", "op-salvage"]) assert.equal(await gone(id), false, id);
  assert.deepEqual(await shows(page, "qt-engage"), ["blocked", "NEEDS NAV"]);
  // now the swap is counted
  await tapAt(page, pad("qt-scm-nav"));
  await page.waitForTimeout(1400);
  assert.deepEqual(await shows(page, "fa-nav"), ["assumed", "ASSUMED"]);
  // what the game reports stands over the deck's count
  await page.evaluate(() => window.DeckTele.feed({ v: { link: "live", mm: "scm", op: "missile" } }));
  await page.waitForTimeout(900);
  assert.deepEqual(await shows(page, "fa-scm"), ["on", "ON"]);
  assert.deepEqual(await shows(page, "op-missile"), ["on", "ON"]);
  assert.equal(await gone("op-quantum"), true);
  // the game says the weapons have no power: guns and missiles say so, scanning doesn't
  await page.evaluate(() => { for (const el of document.querySelectorAll('i[data-state-group="weapons-power"]')) if (el._rawState) { el.dataset.stateSrc = "game"; el._showState(false, false, true); } });
  await page.waitForTimeout(600);
  assert.deepEqual(await shows(page, "op-guns"), ["blocked", "WEAPONS OFF"]);
  assert.deepEqual(await shows(page, "op-scan"), ["off", ""]);
  // in NAV the weapons, countermeasures and shields are off, so the Combat plate's say what they need
  await page.evaluate(() => window.DeckTele.feed({ v: { link: "live", mm: "nav" } }));
  await tapAt(page, tab("Combat"));
  await page.waitForTimeout(900);
  assert.deepEqual(await shows(page, "cb-decoy"), ["blocked", "NEEDS SCM"]);
  assert.deepEqual(await shows(page, "sh-front"), ["blocked", "NEEDS SCM"]);
  assert.deepEqual(page.problems, []);
  await page.context().close();
});

test("a low reading from the game is on the alert line, most pressing first", { skip }, async () => {
  const page = await tablet();
  await drawn(page);
  assert.equal(await deck(page, "alert"), "");
  await page.evaluate(() => window.DeckTele.feed({ v: { link: "live", speed: 212, alt: 1840, g: 1.4, h2: 14, hull: 52, shield: 88 } }));
  await page.waitForTimeout(400);
  assert.equal(await deck(page, "alert"), "hull h2");
  assert.deepEqual(page.problems, []);
  await page.context().close();
});

test("a device that can't load the plates gets Classic", { skip }, async () => {
  const page = await tablet({ without: ["strata/makers.js"] });
  await page.waitForSelector("#canvas .hud-btn", { timeout: 30000 });
  assert.equal(await page.evaluate(() => document.documentElement.dataset.ui), "classic");
  assert.equal(await page.locator(".st-deck").count(), 0);
  await page.context().close();
});

test("switching to Classic takes the plates away, and back draws them again", { skip }, async () => {
  const page = await tablet({ query: "?demo", kept: { interface: "strata" } });
  await drawn(page);
  const pick = (id) => page.evaluate((id) => {
    const select = document.getElementById("uiPick");
    if (![...select.options].some((o) => o.value === id)) select.add(new Option(id, id));
    select.value = id; select.dispatchEvent(new Event("change"));
  }, id);
  await pick("classic");
  await page.waitForSelector("#canvas .hud-btn");
  assert.equal(await page.locator(".st-deck").count(), 0);
  assert.equal(await page.evaluate(() => document.getElementById("canvas").dataset.ready), undefined);
  await pick("strata");
  await drawn(page);
  assert.equal(await page.locator(".st-deck").count(), 1);
  assert.equal(await page.locator("#canvas .hud-btn").count(), 0);
  assert.deepEqual(page.problems, []);
  await page.context().close();
});

test("a phone keeps Classic for now, and Strata is not on the Interface list yet", { skip }, async () => {
  const phone = await tablet({ query: "?demo&ui=strata&device=phone" });
  await phone.waitForSelector("#canvas .hud-btn", { timeout: 30000 });
  assert.equal(await phone.evaluate(() => document.documentElement.dataset.ui), "classic");
  assert.equal(await phone.locator(".st-deck").count(), 0);
  assert.deepEqual(phone.problems, []);
  await phone.context().close();
  const page = await tablet({ query: "?demo" });
  await page.waitForSelector("#canvas .hud-btn", { timeout: 30000 });
  assert.ok(!(await page.evaluate(() => [...document.getElementById("uiPick").options].map((o) => o.value))).includes("strata"));
  await page.context().close();
});
