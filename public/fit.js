// Keeps each button's text inside the button (SpoolUp 2.3). Labels are written for a
// tablet and in English; on a phone's smaller buttons, and in Spanish, French and German,
// many are too long. After the deck draws or changes a button, and before the screen is
// painted, a button whose text reaches past it is given, in this order and only as far
// as it takes:
//   1. room to wrap between words, and smaller type down to 80 %;
//   2. words that break (hyphenated where the browser knows the language), and smaller
//      type down to half, though not under 8 px.
// When nothing fits, the try that reaches past the least stays.
// Sizes go on the text's own elements, so a redraw starts from the stylesheet again.
// Nothing here knows a button's kind: it measures what is drawn.
(function () {
  "use strict";
  if (typeof document === "undefined" || typeof MutationObserver === "undefined") return;

  const BUTTONS = ".hud-btn, .key, .em-tab";
  // [class to add, type size as a share of the stylesheet's], tried top to bottom.
  const TRIES = [
    ["fit-wrap", 1], ["fit-wrap", 0.93], ["fit-wrap", 0.86], ["fit-wrap", 0.8],
    ["fit-break", 1], ["fit-break", 0.93], ["fit-break", 0.86], ["fit-break", 0.8], ["fit-break", 0.74], ["fit-break", 0.68],
    // Larger text starts from 16 to 19 px, so its way down to the smallest is longer.
    ["fit-break", 0.62], ["fit-break", 0.56], ["fit-break", 0.5],
  ];
  const SMALLEST = 8;  // px: below this nobody reads it
  const SLACK = 0.5;   // px a letter may reach past an edge
  // Text and button size -> the try that fitted, for the next redraw; -1 is the button as
  // drawn. `stuck` holds the ones nothing fitted, whose try is the one that came closest.
  const known = new Map();
  const stuck = new Set();

  // Whether the button shows this text: hidden parts of a button (a key hint that is
  // switched off, a mark that isn't set) don't count. What hides the whole deck, as the
  // intro does, is no reason to skip it.
  function shown(el, btn) {
    if (getComputedStyle(el).visibility !== getComputedStyle(btn).visibility) return false;
    for (let up = el; up; up = up.parentElement) {
      if (Number(getComputedStyle(up).opacity) === 0) return false;
      if (up === btn) break;
    }
    return true;
  }

  // A button's own text: each text node with the element that holds it. Text inside a
  // button within this one belongs to that button.
  function textsOf(btn) {
    const out = [];
    const walk = document.createTreeWalker(btn, NodeFilter.SHOW_TEXT);
    for (let n = walk.nextNode(); n; n = walk.nextNode()) {
      if (!n.nodeValue.trim()) continue;
      const el = n.parentElement;
      if (!el || el.closest(BUTTONS) !== btn || !shown(el, btn)) continue;
      out.push({ node: n, el });
    }
    return out;
  }

  // How far the text reaches past the button, or past a box inside it that cuts it off.
  // A line counts as tall as its type, not as its line box, which is taller than the letters.
  function over(job) {
    const b = job.btn.getBoundingClientRect();
    if (b.width < 2 || b.height < 2) return 0; // not on screen
    const range = document.createRange();
    let worst = 0;
    for (const { node, el } of job.texts) {
      const size = parseFloat(getComputedStyle(el).fontSize) || 12;
      range.selectNodeContents(node);
      const boxes = [b];
      for (let up = el; up && up !== job.btn; up = up.parentElement) {
        const cs = getComputedStyle(up);
        if (cs.overflowX !== "visible" || cs.overflowY !== "visible") boxes.push(up.getBoundingClientRect());
      }
      for (const r of range.getClientRects()) {
        if (!r.width || !r.height) continue;
        const mid = (r.top + r.bottom) / 2;
        for (const box of boxes) worst = Math.max(worst, box.left - r.left, r.right - box.right, box.top - (mid - size / 2), mid + size / 2 - box.bottom);
      }
    }
    return worst;
  }

  function apply(job, at) {
    const [cls, share] = TRIES[at];
    job.btn.classList.remove("fit-wrap", "fit-break");
    job.btn.classList.add(cls);
    job.texts.forEach(({ el }, i) => {
      el.style.fontSize = share === 1 ? "" : `${Math.max(Math.min(SMALLEST, job.sizes[i]), Math.round(job.sizes[i] * share * 10) / 10)}px`;
    });
    job.at = at;
  }

  function undo(btn) {
    if (!btn.classList.contains("fit-wrap") && !btn.classList.contains("fit-break")) return;
    btn.classList.remove("fit-wrap", "fit-break");
    for (const el of btn.querySelectorAll("[style*='font-size']")) if (el.closest(BUTTONS) === btn) el.style.fontSize = "";
  }

  // Every step writes to all the buttons that still need it, then reads them all, so the
  // browser lays the page out once per step and not once per button.
  function fit(buttons) {
    let jobs = [];
    const held = new Set(); // elements whose transitions are off while they are measured
    for (const btn of buttons) {
      if (!btn.isConnected) continue;
      // With "Reduce motion" on, fx.css gives every change in a button a transition of
      // 0.01 ms, and a size on its way still reads as the old one. So the text's
      // transitions are off from before the last fit is taken back until the new one is
      // measured.
      const texts = textsOf(btn);
      for (const { el } of texts) { el.style.transitionProperty = "none"; held.add(el); }
      undo(btn);
      if (texts.length) jobs.push({ btn, texts, at: -1 });
    }
    if (!jobs.length) return;
    for (const job of jobs) {
      job.sizes = job.texts.map(({ el }) => parseFloat(getComputedStyle(el).fontSize) || 12);
      const b = job.btn.getBoundingClientRect();
      job.key = `${Math.round(b.width)}x${Math.round(b.height)}|${job.btn.className}|${job.texts.map((t) => t.node.nodeValue).join("|")}`;
    }
    // What fitted last time goes on first, so a redraw costs one look, and none where
    // nothing fitted.
    for (const job of jobs) if (known.has(job.key) && known.get(job.key) >= 0) apply(job, known.get(job.key));
    jobs = jobs.filter((job) => !stuck.has(job.key));
    const last = []; // through every try, and still too long
    for (let step = 0; step <= TRIES.length && jobs.length; step++) {
      const still = [];
      for (const job of jobs) {
        const by = over(job);
        if (by <= SLACK) { if (job.at >= 0) known.set(job.key, job.at); continue; }
        // An earlier try has larger type: a later one takes its place when it is closer.
        if (job.best === undefined || by < job.least - SLACK) { job.least = by; job.best = job.at; }
        (job.at < TRIES.length - 1 ? still : last).push(job);
      }
      jobs = still;
      for (const job of jobs) apply(job, job.at + 1);
    }
    for (const job of last) {
      if (job.best < 0) undo(job.btn); else if (job.best !== job.at) apply(job, job.best);
      known.set(job.key, job.best);
      stuck.add(job.key);
    }
    // The sizes are settled (read once more, so none is still on its way), and a press
    // or a lit state animates as before.
    for (const el of held) void getComputedStyle(el).fontSize;
    for (const el of held) el.style.transitionProperty = "";
  }

  // Which buttons a change touched: the ones added, and the one a changed text is in.
  const waiting = new Set();
  function note(node) {
    const el = node.nodeType === 1 ? node : node.parentElement;
    if (!el || !el.isConnected) return;
    const own = el.closest(BUTTONS);
    if (own) waiting.add(own);
    if (node.nodeType === 1) {
      if (node.matches(BUTTONS)) waiting.add(node);
      for (const b of node.querySelectorAll(BUTTONS)) waiting.add(b);
    }
  }
  let busy = false;
  function run() {
    if (busy || !waiting.size) return;
    busy = true;
    const list = [...waiting];
    waiting.clear();
    try { fit(list); } catch { /* a label left as it was drawn */ }
    busy = false;
  }
  const everything = () => { known.clear(); stuck.clear(); for (const b of document.querySelectorAll(BUTTONS)) waiting.add(b); run(); };

  // Observer callbacks run before the next paint, so no frame shows the long label.
  const watch = new MutationObserver((records) => {
    // Its own writes (a size, a class) aren't child or text changes, so they don't come back here.
    for (const r of records) {
      if (r.type === "characterData") note(r.target);
      else { note(r.target); for (const n of r.addedNodes) note(n); }
    }
    run();
  });
  // Larger text, key labels, the language and the theme change every button's type and
  // draw nothing again: each is an attribute of the page's root, set in Deck settings.
  const settings = new MutationObserver(everything);
  function start() {
    for (const id of ["canvas", "grid"]) {
      const root = document.getElementById(id);
      if (root) watch.observe(root, { childList: true, subtree: true, characterData: true });
    }
    settings.observe(document.documentElement, { attributes: true });
    everything();
    // Web fonts arrive after the first draw and change every width.
    if (document.fonts && document.fonts.ready) document.fonts.ready.then(everything, () => {});
    if (document.fonts && document.fonts.addEventListener) document.fonts.addEventListener("loadingdone", everything);
  }
  // The deck loads this at the end of the page, with the canvas already there.
  if (document.getElementById("canvas") || document.readyState !== "loading") start(); else document.addEventListener("DOMContentLoaded", start);

  window.DeckFit = { all: everything };
})();
