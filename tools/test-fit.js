// Tests for public/fit.js, which keeps a button's text inside the button. They need a
// browser, so they run when Playwright can be loaded and are skipped without it:
//
//   NODE_PATH=$(npm root -g) node --test tools/test-fit.js
//
// The deck runs in its demo mode (no PC), served from here, on a page the size of a phone.
// The web fonts are held back, so each machine measures its own system fonts and the
// tests ask what holds with any font.
"use strict";
const { test, before, after } = require("node:test");
const assert = require("node:assert/strict");
const fs = require("fs");
const http = require("http");
const path = require("path");

const ROOT = path.join(__dirname, "..");
let playwright = null;
try { playwright = require("playwright"); } catch { /* skipped below */ }
const skip = playwright ? false : "needs Playwright";

const TYPES = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".json": "application/json", ".svg": "image/svg+xml", ".png": "image/png", ".webmanifest": "application/manifest+json" };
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

// A phone with the deck open on its first screen. `kept` is what the phone remembers from
// last time (Deck settings are kept in localStorage).
async function deck({ width = 390, height = 844, lang = "en", layout = "", kept = {} } = {}) {
  const context = await browser.newContext({ viewport: { width, height }, screen: { width, height }, isMobile: true, hasTouch: true, reducedMotion: "reduce" });
  await context.route((url) => url.origin !== origin, (route) => route.abort());
  await context.addInitScript(([settings]) => {
    for (const [k, v] of Object.entries(settings)) localStorage.setItem(k, v);
  }, [{ lang, "swipe-hint": "seen", ...(layout ? { "layout-phone": layout } : {}), ...kept }]);
  const page = await context.newPage();
  await page.goto(`${origin}/index.html?demo&device=phone`);
  await page.waitForSelector("#canvas .hud-btn");
  await page.evaluate(() => document.fonts.ready);
  await page.waitForTimeout(300);
  return page;
}

// What fit.js did to each button on the page: its texts, the class it was given and the
// type sizes it set.
const fitted = (page) => page.evaluate(() => [...document.querySelectorAll("#canvas .hud-btn")].map((b) => {
  const sizes = [...b.querySelectorAll("*")].filter((el) => el.closest(".hud-btn") === b && el.style.fontSize).map((el) => el.style.fontSize);
  return `${b.textContent.replace(/\s+/g, " ").trim()} | ${b.classList.contains("fit-break") ? "break" : b.classList.contains("fit-wrap") ? "wrap" : "as drawn"} | ${sizes.join(" ")}`;
}));

test("Larger text and key labels switched in Deck settings: the buttons are fitted as on a deck that starts that way", { skip }, async () => {
  for (const [button, key] of [["largeBtn", "data-large"], ["keysBtn", "data-keys"]]) {
    const page = await deck();
    const plain = await fitted(page);
    await page.evaluate((id) => document.getElementById(id).click(), button);
    await page.waitForTimeout(100);
    const switched = await fitted(page);
    const started = await deck({ kept: { [key]: "1" } });
    assert.deepEqual(switched, await fitted(started), `${key} switched on`);
    assert.notDeepEqual(switched, plain, `${key} changes what fits`);
    // And off again: as it was.
    await page.evaluate((id) => document.getElementById(id).click(), button);
    await page.waitForTimeout(100);
    assert.deepEqual(await fitted(page), plain, `${key} switched off again`);
    await page.context().close();
    await started.context().close();
  }
});
