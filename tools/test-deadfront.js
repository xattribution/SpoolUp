// Tests for the Deadfront interface (public/deadfront/). What it makes of a layout and
// its text run anywhere; the panel itself needs a browser, so those tests run when
// Playwright can be loaded and are skipped without it:
//
//   NODE_PATH=$(npm root -g) node --test tools/test-deadfront.js
"use strict";
const { test, before, after } = require("node:test");
const assert = require("node:assert/strict");
const fs = require("fs");
const http = require("http");
const path = require("path");

const ROOT = path.join(__dirname, "..");
const DIR = path.join(ROOT, "public", "deadfront");
const isBtn = (o) => Boolean(o) && typeof o === "object" && typeof o.id === "string" && typeof o.keys === "string";

// cockpit.js reads a layout and ship.js keeps what the panel shows of it, with no page
// behind them; only this much of a browser is needed.
function reader() {
  const kept = { window: global.window, document: global.document };
  global.window = { Deadfront: {} };
  global.document = { documentElement: { lang: "en" } };
  for (const file of [path.join(ROOT, "public", "cockpit.js"), path.join(DIR, "ship.js")]) {
    delete require.cache[require.resolve(file)];
    require(file);
  }
  const read = global.window.Deadfront.readLayout;
  global.window = kept.window; global.document = kept.document;
  return read;
}
const layouts = () => fs.readdirSync(path.join(ROOT, "layouts")).filter((f) => f.endsWith(".json"))
  .map((f) => [f, JSON.parse(fs.readFileSync(path.join(ROOT, "layouts", f), "utf8"))]);

test("every button of every built-in layout has a place on the panel", () => {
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
        assert.ok(!M.taken.has(e.btn.id), `${file}: ${e.btn.id} is on a mechanism and in the key bank`);
        once.add(e.btn.id); placed.add(e.btn.id);
      }
    }
    assert.deepEqual([...ids].filter((id) => !placed.has(id)), [], `${file}: buttons with no place`);
    checked++;
  }
  assert.ok(checked > 5);
});

test("the HUD's lever, power levels, fader and eject go to the panel's own mechanisms", () => {
  const M = reader()(JSON.parse(fs.readFileSync(path.join(ROOT, "layouts", "hud.json"), "utf8")));
  assert.equal(M.mech.lever.button.id, "pl-gear");
  assert.deepEqual(M.mech.levels.map((l) => l.id), ["pw-wep-level", "pw-thr-level", "pw-shd-level"]);
  assert.deepEqual(M.mech.toggles.map((b) => b && b.state.group), ["weapons-power", "thruster-power", "shield-power"]);
  assert.equal(M.mech.fader.id, "fa-range");
  assert.equal(M.mech.slider.id, "qt-eject");
  assert.equal(M.chrome.length, 5);
  assert.equal(M.voice, true);
  // the full-width panels first, then the left half's, then the right half's
  assert.deepEqual(M.panels.slice(0, 4).map((p) => [p.id, p.side]), [["pilot", ""], ["combat-dash", ""], ["industry", ""], ["power-landing", "left"]]);
  // what the Landing or Docking switch shows is kept with each button
  const pilot = M.panels[0].entries;
  assert.ok(pilot.some((e) => e.local && e.local.group === "approach"));
  assert.deepEqual(pilot.find((e) => e.btn && e.btn.id === "pl-dock-vtol").when, [["approach", "docking"]]);
  assert.deepEqual(pilot.find((e) => e.btn && e.btn.id === "pl-vtol").when, [["approach", "landing"]]);
});

test("a layout with none of those still shows all its buttons", () => {
  const key = (id) => ({ id, label: id, keys: "f1" });
  const M = reader()({ regions: [{ id: "left", panels: ["a"] }, { id: "right", panels: ["b"] }],
    panels: { a: { title: "A", elements: [key("one"), { type: "row", items: [key("two"), { ref: "three" }] }] }, b: { title: "B", elements: [key("three"), key("small"), { only: "small", items: [key("phone-only")] }] }, empty: { title: "Empty", elements: [] } } });
  assert.deepEqual(M.mech, { lever: null, levels: [], fader: null, slider: null, at: {}, toggles: [] });
  assert.deepEqual(M.panels.map((p) => [p.id, p.side, p.entries.map((e) => e.btn.id)]), [["a", "left", ["one", "two", "three"]], ["b", "right", ["three", "small"]]]);
  assert.equal(M.voice, false);
  assert.equal(M.grid, false);
});

test("the files the loader names are there, and so is the fonts' license", () => {
  const index = fs.readFileSync(path.join(DIR, "index.js"), "utf8");
  const files = JSON.parse(index.match(/const FILES = (\[[^\]]+\])/)[1].replace(/'/g, '"'));
  assert.ok(files.length >= 5);
  for (const f of [...files, "deadfront.css"]) assert.ok(fs.existsSync(path.join(DIR, f)), f);
  const css = fs.readFileSync(path.join(DIR, "deadfront.css"), "utf8");
  const fonts = [...css.matchAll(/url\((fonts\/[^)]+)\)/g)].map((m) => m[1]);
  assert.ok(fonts.length > 0);
  for (const f of fonts) assert.ok(fs.existsSync(path.join(DIR, f)), f);
  assert.deepEqual(fs.readdirSync(path.join(DIR, "fonts")).filter((f) => f.endsWith(".woff2")).sort(), fonts.map((f) => f.slice(6)).sort(), "every font shipped is one the panel uses");
  assert.match(fs.readFileSync(path.join(DIR, "fonts", "OFL.txt"), "utf8"), /SIL OPEN FONT LICENSE Version 1\.1/);
  // the server sends them as fonts
  assert.match(fs.readFileSync(path.join(ROOT, "server.js"), "utf8"), /"\.woff2": "font\/woff2"/);
});

test("the panel's engraving has Spanish, French and German rows", () => {
  const kept = { window: global.window, document: global.document, localStorage: global.localStorage, navigator: global.navigator };
  const set = (name, value) => Object.defineProperty(global, name, { value, configurable: true, writable: true });
  set("window", {}); set("document", { documentElement: {} }); set("localStorage", { getItem: () => null, setItem() {} }); set("navigator", { language: "en" });
  const file = path.join(ROOT, "public", "i18n.js");
  delete require.cache[require.resolve(file)];
  require(file);
  const I = global.window.DeckI18n;
  const ship = fs.readFileSync(path.join(DIR, "ship.js"), "utf8");
  const words = [...ship.slice(ship.indexOf("function words()"), ship.indexOf("// ---------- a layout")).matchAll(/t\('([^']+)'\)/g)].map((m) => m[1]);
  // the windows on the eyebrow: the lamp groups ship.js names, and the low readings cockpit.js keeps
  const cockpit = fs.readFileSync(path.join(ROOT, "public", "cockpit.js"), "utf8");
  const windows = [...ship.slice(ship.indexOf("const LAMPS"), ship.indexOf("// The fixed legends")).matchAll(/\['[a-z0-9-]+', '([^']+)'/g)].map((m) => m[1])
    .concat([...cockpit.matchAll(/\['[a-z0-9]+', '([A-Z ]+)', '(?:amber|red)'/g)].map((m) => m[1]));
  assert.ok(words.length > 25 && windows.length > 8 && windows.includes("FUEL LOW"), "the legends were found in ship.js and cockpit.js");
  // the same in all four languages: the game's own terms and unit-like marks
  const same = new Set(["MAX", "BUS", "H2", "VTOL"]);
  const others = ["Master caution", "Previous keys", "Next keys", "Deadfront could not be drawn on this device"];
  // (a row may hold the English word where a language uses it, so one of the three differing is the check)
  for (const w of [...words, ...windows, ...others]) {
    if (same.has(w)) continue;
    assert.ok(["es", "fr", "de"].some((lang) => { I.set(lang); return I.t(w) !== w; }), `${w} has no row`);
  }
  I.set("en");
  for (const [k, v] of Object.entries(kept)) set(k, v);
});

// ---------- the panel in a browser ----------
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
async function tablet({ query = "?demo&ui=deadfront", kept = {}, without = [] } = {}) {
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
const tapKey = async (page, id) => {
  const box = await (await page.waitForSelector(`[data-btn="${id}"]`)).boundingBox();
  await page.mouse.click(box.x + box.width / 2, box.y + box.height / 2);
};
const logRows = (page) => page.evaluate(() => [...document.querySelectorAll(".df-deck text")].map((t) => t.textContent).filter((t) => t === "SENT" || t === "NOT TAKEN"));
const framesIn = async (page, ms) => {
  const from = await page.evaluate(() => window.frames_asked);
  await page.waitForTimeout(ms);
  return (await page.evaluate(() => window.frames_asked)) - from;
};

test("the panel draws the HUD, a key press is sent and logged, and a refused one says so", { skip }, async () => {
  const page = await tablet({ kept: { theme: "drake" } });
  await drawn(page);
  assert.equal(await page.evaluate(() => document.documentElement.dataset.ui), "deadfront");
  assert.equal(await page.evaluate(() => document.querySelector(".df-deck").dataset.maker), "drake");
  assert.equal(await page.locator(".df-deck").count(), 1);
  assert.equal(await page.locator("#canvas .hud-btn").count(), 0, "nothing of Classic is on the stage");
  // nine keys in the bank, less the switch on the deck itself; five bezel keys; three power switches
  assert.ok(await page.locator("[data-btn]").count() >= 14);
  assert.deepEqual(await logRows(page), []);
  await tapKey(page, "op-guns");
  await page.waitForTimeout(400);
  assert.deepEqual(await logRows(page), ["SENT"]);
  await page.evaluate(() => document.querySelector('[data-btn="op-guns"]')._deny());
  await page.waitForTimeout(400);
  assert.deepEqual(await logRows(page), ["NOT TAKEN"]);
  assert.deepEqual(page.problems, []);
  await page.context().close();
});

test("with nothing to show, no maker's panel asks for frames", { skip }, async () => {
  for (const theme of ["rsi", "drake", "origin"]) {
    const page = await tablet({ kept: { theme } });
    await drawn(page);
    assert.equal(await page.evaluate(() => document.querySelector(".df-deck").dataset.maker), theme);
    await page.waitForTimeout(2500);
    assert.equal(await framesIn(page, 1500), 0, `${theme}: idle`);
    await tapKey(page, "op-guns");
    assert.ok(await framesIn(page, 500) > 0, `${theme}: a press wakes it`);
    await page.waitForTimeout(4000);
    assert.equal(await framesIn(page, 1500), 0, `${theme}: and it sleeps again`);
    await page.context().close();
  }
});

test("another panel's keys come up when its breaker is thrown, and the choice is kept", { skip }, async () => {
  // breakers are Drake's panel bus
  const page = await tablet({ kept: { theme: "drake" } });
  await drawn(page);
  assert.equal(await page.evaluate(() => document.querySelector(".df-deck").dataset.maker), "drake");
  const before = await page.evaluate(() => [...document.querySelectorAll("[data-btn]")].map((el) => el.dataset.btn));
  const breaker = page.locator('.df-deck [aria-label="COMBAT"]');
  assert.equal(await breaker.count(), 1);
  const box = await breaker.boundingBox();
  await page.mouse.click(box.x + box.width / 2, box.y + box.height / 2);
  await page.waitForTimeout(1200);
  const now = await page.evaluate(() => [...document.querySelectorAll("[data-btn]")].map((el) => el.dataset.btn));
  assert.notDeepEqual(now, before);
  assert.equal(JSON.parse(await page.evaluate(() => localStorage.getItem("deadfront"))).panel, "combat-dash");
  assert.deepEqual(page.problems, []);
  await page.context().close();
});

test("with no theme chosen the panel is RSI's: its bus selects a panel, and a press is logged", { skip }, async () => {
  // a tablet that has kept no theme gets the deck's default one, which is RSI's
  const page = await tablet();
  await drawn(page);
  assert.equal(await page.evaluate(() => document.documentElement.dataset.theme), "rsi");
  assert.equal(await page.evaluate(() => document.querySelector(".df-deck").dataset.maker), "rsi");
  // RSI's panel bus is six pushbuttons, one of them in; the panel that opens is the first
  const bus = () => page.evaluate(() => [...document.querySelectorAll('.df-deck [role="button"][aria-pressed]')].map((el) => [el.getAttribute("aria-label"), el.getAttribute("aria-pressed")]));
  const first = await bus();
  assert.equal(first.length, 6);
  assert.ok(first.every(([name]) => name), "every position of the first bus has a panel's name");
  assert.deepEqual(first.filter(([, pressed]) => pressed === "true").map(([name]) => name), [first[0][0]]);
  const keys = () => page.evaluate(() => [...document.querySelectorAll("[data-btn]")].map((el) => el.dataset.btn));
  const before = await keys();
  const button = page.locator('.df-deck [role="button"][aria-label="COMBAT"]');
  assert.equal(await button.count(), 1);
  assert.equal(await button.getAttribute("aria-pressed"), "false");
  let box = await button.boundingBox();
  await page.mouse.click(box.x + box.width / 2, box.y + box.height / 2);
  await page.waitForTimeout(1200);
  assert.deepEqual((await bus()).filter(([, pressed]) => pressed === "true").map(([name]) => name), ["COMBAT"], "one button stays in");
  assert.notDeepEqual(await keys(), before);
  assert.equal(JSON.parse(await page.evaluate(() => localStorage.getItem("deadfront"))).panel, "combat-dash");
  // the next bus brings other panels to the same six buttons, and the one that is up is not among them
  const next = page.locator('.df-deck [role="button"][aria-label="NEXT BUS"]');
  assert.equal(await next.count(), 1);
  box = await next.boundingBox();
  await page.mouse.click(box.x + box.width / 2, box.y + box.height / 2);
  await page.waitForTimeout(1200);
  const second = await bus();
  assert.notDeepEqual(second.map(([name]) => name), first.map(([name]) => name));
  assert.ok(second.every(([, pressed]) => pressed === "false"));
  assert.equal(JSON.parse(await page.evaluate(() => localStorage.getItem("deadfront"))).panel, "combat-dash", "paging the bus changes no panel");
  // a key of the panel that came up is pressed, sent and logged like any maker's
  assert.deepEqual(await logRows(page), []);
  const id = (await keys()).find((k) => !before.includes(k));
  await tapKey(page, id);
  await page.waitForTimeout(400);
  assert.deepEqual(await logRows(page), ["SENT"]);
  await page.evaluate((id) => document.querySelector(`[data-btn="${id}"]`)._deny(), id);
  await page.waitForTimeout(400);
  assert.deepEqual(await logRows(page), ["NOT TAKEN"]);
  assert.deepEqual(page.problems, []);
  await page.context().close();
});

test("the panel is built by the theme's maker, and a change of theme rebuilds it", { skip }, async () => {
  const page = await tablet({ kept: { theme: "origin" } });
  await drawn(page);
  const maker = () => page.evaluate(() => document.querySelector(".df-deck").dataset.maker);
  assert.equal(await maker(), "origin");
  // Origin's panel bus is a crown with the panels' names around it; a tap on a name selects it
  const word = page.locator('.df-deck [role="button"][aria-label="COMBAT"]');
  assert.equal(await word.count(), 1);
  assert.equal(await word.getAttribute("aria-pressed"), "false");
  const box = await word.boundingBox();
  await page.mouse.click(box.x + box.width / 2, box.y + box.height / 2);
  await page.waitForTimeout(1200);
  assert.equal(await word.getAttribute("aria-pressed"), "true");
  assert.equal(JSON.parse(await page.evaluate(() => localStorage.getItem("deadfront"))).panel, "combat-dash");
  // a theme with no maker of its own yet gets Drake's panel, in place, with the same panel up
  await page.evaluate(() => document.querySelector('.card[data-theme="drake"]').click());
  await page.waitForFunction(() => { const deck = document.querySelector(".df-deck"); return deck && deck.dataset.maker === "drake" && document.getElementById("canvas").dataset.ready; }, null, { timeout: 30000 });
  assert.equal(await page.locator(".df-deck").count(), 1);
  assert.equal(await page.locator('.df-deck [aria-label="COMBAT"]').count(), 1);
  await page.evaluate(() => document.querySelector('.card[data-theme="aegis"]').click());
  await page.waitForTimeout(800);
  assert.equal(await maker(), "drake");
  // and RSI's theme gets RSI's, with the panel that was up still up
  await page.evaluate(() => document.querySelector('.card[data-theme="rsi"]').click());
  await page.waitForFunction(() => { const deck = document.querySelector(".df-deck"); return deck && deck.dataset.maker === "rsi" && document.getElementById("canvas").dataset.ready; }, null, { timeout: 30000 });
  assert.equal(await page.locator(".df-deck").count(), 1);
  assert.equal(await page.locator('.df-deck [role="button"][aria-label="COMBAT"]').getAttribute("aria-pressed"), "true");
  assert.deepEqual(page.problems, []);
  await page.context().close();
});

test("a device that can't load the panel gets Classic", { skip }, async () => {
  const page = await tablet({ without: ["deadfront/relief.js"] });
  await page.waitForSelector("#canvas .hud-btn", { timeout: 30000 });
  assert.equal(await page.evaluate(() => document.documentElement.dataset.ui), "classic");
  assert.equal(await page.locator(".df-deck").count(), 0);
  await page.context().close();
});

test("switching to Classic takes the panel away, and back draws it again", { skip }, async () => {
  const page = await tablet({ query: "?demo", kept: { interface: "deadfront" } });
  await drawn(page);
  const pick = (id) => page.evaluate((id) => {
    const select = document.getElementById("uiPick");
    if (![...select.options].some((o) => o.value === id)) select.add(new Option(id, id));
    select.value = id; select.dispatchEvent(new Event("change"));
  }, id);
  await pick("classic");
  await page.waitForSelector("#canvas .hud-btn");
  assert.equal(await page.locator(".df-deck").count(), 0);
  assert.equal(await page.evaluate(() => document.getElementById("canvas").dataset.ready), undefined);
  await pick("deadfront");
  await drawn(page);
  assert.equal(await page.locator(".df-deck").count(), 1);
  assert.equal(await page.locator("#canvas .hud-btn").count(), 0);
  assert.deepEqual(page.problems, []);
  await page.context().close();
});

test("a phone keeps Classic for now", { skip }, async () => {
  const page = await tablet({ query: "?demo&ui=deadfront&device=phone" });
  await page.waitForSelector("#canvas .hud-btn", { timeout: 30000 });
  assert.equal(await page.evaluate(() => document.documentElement.dataset.ui), "classic");
  assert.equal(await page.locator(".df-deck").count(), 0);
  assert.deepEqual(page.problems, []);
  await page.context().close();
});

test("Deadfront is not on the Interface list yet", { skip }, async () => {
  const page = await tablet({ query: "?demo" });
  await page.waitForSelector("#canvas .hud-btn");
  assert.deepEqual(await page.evaluate(() => window.DeckInterfaces.list().map((i) => i.id)), ["classic"]);
  assert.equal(await page.evaluate(() => document.getElementById("uiRow").hidden), true);
  await page.context().close();
});
