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

// A made-up button put on the deck, with every size given here and one-width letters, so
// what fits is the same on every machine. Returns how fit.js left it: the class, the
// label's type size, how far its lines reach past the box (`out`), past the round shape
// (`round`) and into another text of the button (`onText`).
async function madeUp(page, { width, height, size, text, round = false, state = "" }) {
  return page.evaluate(async ({ width, height, size, text, round, state }) => {
    const btn = document.createElement("button");
    btn.className = "hud-btn";
    btn.style.cssText = `position:absolute; left:20px; top:120px; width:${width}px; height:${height}px; padding:0; border:0; gap:0; box-sizing:border-box;`
      + `font:${size}px/1.1 monospace; letter-spacing:0; text-transform:none; text-align:center; white-space:nowrap; clip-path:none; border-radius:${round ? "50%" : "0"};`;
    btn.innerHTML = `<span class="hud-lbl">${text}</span>` + (state ? `<span style="position:absolute; left:0; right:0; bottom:1px; font-size:8px; line-height:1;">${state}</span>` : "");
    document.getElementById("canvas").appendChild(btn);
    await new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done)));
    const b = btn.getBoundingClientRect();
    const lines = (el) => {
      const type = parseFloat(getComputedStyle(el).fontSize);
      const range = document.createRange();
      range.selectNodeContents(el.firstChild);
      return [...range.getClientRects()].filter((r) => r.width && r.height).map((r) => ({ left: r.left, right: r.right, mid: (r.top + r.bottom) / 2, type }));
    };
    const [label, word] = [...btn.children].map(lines);
    let out = 0, past = 0, onText = 0;
    for (const l of label) {
      out = Math.max(out, b.left - l.left, l.right - b.right, b.top - (l.mid - l.type / 2), l.mid + l.type / 2 - b.bottom);
      // Capital letters are about 0.7 of the type's height.
      for (const x of [l.left, l.right]) for (const y of [l.mid - l.type * 0.35, l.mid + l.type * 0.35]) {
        past = Math.max(past, Math.hypot(x - (b.left + b.right) / 2, y - (b.top + b.bottom) / 2) - b.width / 2);
      }
      for (const w of word || []) {
        const across = Math.min(l.right, w.right) - Math.max(l.left, w.left);
        const down = Math.min(l.mid + l.type / 2, w.mid + w.type / 2) - Math.max(l.mid - l.type / 2, w.mid - w.type / 2);
        if (across > 0 && down > 0) onText = Math.max(onText, Math.min(across, down));
      }
    }
    const left = { fit: btn.classList.contains("fit-break") ? "break" : btn.classList.contains("fit-wrap") ? "wrap" : "as drawn",
      type: parseFloat(getComputedStyle(btn.firstChild).fontSize), lines: label.length, out, round: past, onText };
    btn.remove();
    return left;
  }, { width, height, size, text, round, state });
}

test("a long label goes on down to half its type, 8 px at the least, and one that fits nowhere keeps the closest try", { skip }, async () => {
  const page = await deck();
  // Two words of ten letters, 16 px type, a button 56 wide and 20 high: a word is 96 px
  // wide as drawn, still 65 px at 10.9 px and 54 px at 9 px, where two lines fit.
  const long = await madeUp(page, { width: 56, height: 20, size: 16, text: "ABCDEFGHIJ KLMNOPQRST" });
  assert.deepEqual([long.fit, long.lines], ["break", 2]);
  assert.ok(long.type >= 8 && long.type < 10.9, `type ${long.type} px`);
  assert.ok(long.out <= 0.5, `reaches ${long.out} px past its button`);
  // The same words in a button they fit as drawn are left alone.
  const fits = await madeUp(page, { width: 220, height: 20, size: 16, text: "ABCDEFGHIJ KLMNOPQRST" });
  assert.deepEqual([fits.fit, fits.type, fits.lines], ["as drawn", 16, 1]);
  // Ten letters in a button 40 px wide and 8 high: nothing fits. One line at 8 px reaches
  // 4 px past each side; broken in two it would reach further past the top and bottom. So
  // the one line stays, and a redraw gives the same.
  const closest = await madeUp(page, { width: 40, height: 8, size: 10, text: "ABCDEFGHIJ" });
  assert.deepEqual([closest.fit, closest.type, closest.lines], ["wrap", 8, 1]);
  assert.deepEqual(await madeUp(page, { width: 40, height: 8, size: 10, text: "ABCDEFGHIJ" }), closest);
  await page.context().close();
});

test("a round button: the ends of each line stay inside the circle, not just inside its box", { skip }, async () => {
  const page = await deck();
  // Two words of eight letters at 12 px in a button 60 px square: each line is 58 px
  // wide, and the label fits on two lines at its own size.
  const square = await madeUp(page, { width: 60, height: 60, size: 12, text: "ABCDEFGH IJKLMNOP" });
  assert.deepEqual([square.fit, square.type, square.lines], ["wrap", 12, 2]);
  // In a circle 60 px across the box still holds those lines and the circle doesn't, 11 px
  // above and below its middle: the type gets smaller until it does.
  const round = await madeUp(page, { width: 60, height: 60, size: 12, text: "ABCDEFGH IJKLMNOP", round: true });
  assert.equal(round.lines, 2);
  assert.ok(round.out <= 0.5 && round.round <= 0.5, `reaches ${round.round} px past the circle`);
  assert.ok(round.type >= 8 && round.type <= 12);
  await page.context().close();

  // On the deck: Engage Quantum's round button on the first screen, in the four languages.
  for (const lang of ["en", "es", "fr", "de"]) {
    const phone = await deck({ lang });
    const past = await phone.evaluate(() => {
      const btn = document.querySelector("#canvas .cl-qhub");
      const b = btn.getBoundingClientRect(), label = btn.querySelector(".hud-lbl");
      const type = parseFloat(getComputedStyle(label).fontSize);
      const range = document.createRange();
      range.selectNodeContents(label);
      let worst = -Infinity;
      for (const r of range.getClientRects()) {
        for (const x of [r.left, r.right]) for (const y of [(r.top + r.bottom) / 2 - type * 0.35, (r.top + r.bottom) / 2 + type * 0.35]) {
          worst = Math.max(worst, Math.hypot(x - (b.left + b.right) / 2, y - (b.top + b.bottom) / 2) - b.width / 2);
        }
      }
      return worst;
    });
    assert.ok(past <= 0.5, `${lang}: the label reaches ${past} px past the circle`);
    await phone.context().close();
  }
});

// How far one text of a button lies on another text of the same button, at the worst, over
// every button on the screen: the smaller side of what their boxes share, in px.
const onOtherText = (page) => page.evaluate(() => {
  let worst = 0;
  for (const btn of document.querySelectorAll("#canvas .hud-btn")) {
    const walker = document.createTreeWalker(btn, NodeFilter.SHOW_TEXT);
    const boxes = [];
    let of = 0;
    for (let node = walker.nextNode(); node; node = walker.nextNode()) {
      if (!node.nodeValue.trim() || node.parentElement.closest(".hud-btn") !== btn) continue;
      const style = getComputedStyle(node.parentElement);
      if (style.visibility === "hidden" || !node.parentElement.offsetWidth) continue;
      const type = parseFloat(style.fontSize), range = document.createRange();
      range.selectNodeContents(node);
      for (const r of range.getClientRects()) {
        if (r.width && r.height) boxes.push({ of, left: r.left, right: r.right, top: (r.top + r.bottom) / 2 - type / 2, bottom: (r.top + r.bottom) / 2 + type / 2 });
      }
      of++;
    }
    for (const a of boxes) for (const c of boxes) {
      if (c.of <= a.of) continue;
      const across = Math.min(a.right, c.right) - Math.max(a.left, c.left), down = Math.min(a.bottom, c.bottom) - Math.max(a.top, c.top);
      if (across > 0 && down > 0) worst = Math.max(worst, Math.min(across, down));
    }
  }
  return worst;
});

test("a state word under the label: the label's last line stays off it", { skip }, async () => {
  const page = await deck();
  // 17 letters at 12 px are 122 px, in a button 120 wide and 30 high. On two lines they fit
  // the box and the second line lies on the 8 px word along the bottom; a little smaller
  // they fit on one line above it.
  const bare = await madeUp(page, { width: 120, height: 30, size: 12, text: "ABCDEFGH IJKLMNOP" });
  assert.deepEqual([bare.fit, bare.type, bare.lines], ["wrap", 12, 2]);
  const worded = await madeUp(page, { width: 120, height: 30, size: 12, text: "ABCDEFGH IJKLMNOP", state: "OFF" });
  assert.ok(worded.onText <= 0.5, `the label lies ${worded.onText} px on the word`);
  assert.ok(worded.out <= 0.5 && worded.type >= 8 && worded.type < 12);
  await page.context().close();

  // On the deck: the first screens that had a label on its state word or hold hint.
  for (const [lang, layout, width, height] of [["es", "", 390, 844], ["fr", "layouts/prospector.json", 852, 393], ["de", "layouts/prospector.json", 852, 393], ["es", "layouts/hud-classic-phone.json", 852, 393]]) {
    const phone = await deck({ lang, layout, width, height });
    const by = await onOtherText(phone);
    assert.ok(by <= 0.5, `${lang} ${layout || "default"} ${width}x${height}: one text lies ${by} px on another`);
    await phone.context().close();
  }
});
