// What the game itself reports (SpoolUp 2.3): the PC reads live state from Star Citizen
// (gamelink.js on the server) and sends paired decks the readings it allows in "tele"
// messages. This file keeps the deck's copy of them for anything that wants to draw one:
//   DeckTele.get(key)        the value, or undefined while it isn't known
//   DeckTele.on(keys, fn)    fn(changed keys) when one of `keys` changes (all when null)
//   DeckTele.link()          how the game link stands: "live", "waiting", "off", ...
// A key that is gone means unknown, never zero, and what the game sends is only ever
// written as text.
//
// It draws three plain things itself, kept small until the deck's redesign: a strip of
// readouts in the top bar's free space (speed, fuel, altitude, G, hull, shields) while the
// game sends them, the count left on the Decoy and Noise buttons, and one sentence in
// Deck settings.
// Nothing here presses anything.
(function () {
  "use strict";
  const hasPage = typeof document !== "undefined";
  const tr = (s, ...a) => (typeof window !== "undefined" && window.DeckI18n ? window.DeckI18n.t(s, ...a) : s);
  const KEY = "readouts";
  const store = {
    get() { try { return localStorage.getItem(KEY); } catch { return null; } },
    set(v) { try { localStorage.setItem(KEY, v); } catch { /* not kept */ } },
  };
  // The choice is kept here too, so the switch works in a browser that gives no storage.
  let showStrip = store.get() !== "off";
  const stripOn = () => showStrip;
  // The demo (?demo, or the website's Try it page) has no PC to wait for.
  const demo = () => hasPage && (new URLSearchParams(location.search).has("demo") || window.DECK_DEMO === true);

  let values = {};
  const watchers = [];
  const plain = (v) => typeof v === "string" || typeof v === "boolean" || (typeof v === "number" && isFinite(v))
    || (Array.isArray(v) && v.length <= 6 && v.every((n) => typeof n === "number" && isFinite(n)));

  function changed(keys) {
    if (!keys.size) return;
    for (const w of watchers) {
      if (w.keys && !w.keys.some((k) => keys.has(k))) continue;
      try { w.fn(keys); } catch (err) { console.error(err); }
    }
  }
  // One "tele" message: { full, v, x }. `full` replaces everything, `v` sets, `x` forgets.
  function feed(msg) {
    if (!msg || typeof msg !== "object") return;
    const keys = new Set();
    if (msg.full) { for (const k of Object.keys(values)) keys.add(k); values = {}; }
    for (const [k, v] of Object.entries(msg.v && typeof msg.v === "object" ? msg.v : {})) {
      if (plain(v)) { values[k] = v; keys.add(k); }
    }
    for (const k of Array.isArray(msg.x) ? msg.x : []) { if (k in values) { delete values[k]; keys.add(k); } }
    changed(keys);
  }
  // The connection to the PC went: nothing is known any more.
  function offline() {
    const keys = new Set(Object.keys(values));
    values = {};
    changed(keys);
  }
  const get = (key) => (Object.prototype.hasOwnProperty.call(values, key) ? values[key] : undefined);
  function on(keys, fn) {
    const w = { keys: keys ? [].concat(keys) : null, fn };
    watchers.push(w);
    return () => { const i = watchers.indexOf(w); if (i > -1) watchers.splice(i, 1); };
  }
  const link = () => (typeof values.link === "string" ? values.link : "");

  // ---------- the readout strip ----------

  // [key, label, how the number reads], most wanted first. An item shows only while its
  // value is known and there is room for it.
  const ITEMS = [
    ["speed", "SPD", (v) => `${v} m/s`],
    ["h2", "FUEL", (v) => `${v}%`],
    ["alt", "ALT", (v) => `${v} m`],
    ["g", "G", (v) => v.toFixed(1)],
    ["hull", "HULL", (v) => `${v}%`],
    ["shield", "SHLD", (v) => `${v}%`],
  ];
  const PLACE_MS = 1000;
  let strip = null;
  let placedAt = 0;
  let before = false; // placed before the status, not after it

  // The strip goes in the top bar's free space: right after the connection status, up to
  // the next button, or before the status where it sits against the next button (the
  // tabbed layout). Items that don't fit are left out, the last of ITEMS first, and with
  // no room at all (a phone held upright) the strip stays away. It is no wider than the
  // room it was given, so a number that grows doesn't push it over a button.
  const statusBox = () => [...document.querySelectorAll(".hud-status, #status")].find((el) => el.getClientRects().length);
  // Where the status text ends.
  function statusEnd(anchor) {
    const ends = [...anchor.children].map((c) => c.getBoundingClientRect()).filter((r) => r.width).map((r) => r.right);
    return ends.length ? Math.max(...ends) : anchor.getBoundingClientRect().right;
  }
  function place() {
    placedAt = Date.now();
    if (!strip) return;
    const anchor = statusBox();
    for (const item of strip.children) item.hidden = false;
    if (!anchor) { strip.classList.add("nofit"); return; }
    const a = anchor.getBoundingClientRect();
    const left = Math.round(statusEnd(anchor) + 14);
    const height = strip.offsetHeight;
    const top = Math.round(a.top + a.height / 2 - height / 2);
    let right = window.innerWidth - 8;
    for (const el of document.querySelectorAll(".hud-btn, .hbtn")) {
      const r = el.getBoundingClientRect();
      if (r.width && r.bottom > top && r.top < top + height && r.right > left && r.left - 10 < right) right = r.left - 10;
    }
    strip.style.top = `${Math.max(0, top)}px`;
    strip.style.maxWidth = "";
    const pad = strip.offsetWidth - strip.clientWidth + 24; // the border and the padding
    const into = (from, to) => {
      let used = pad;
      let fit = 0;
      for (const item of strip.children) {
        item.hidden = false;
        used += item.offsetWidth + (fit ? 14 : 0);
        if (used > to - from) item.hidden = true; else fit++;
      }
      strip.style.left = `${from}px`;
      strip.style.maxWidth = `${Math.max(0, to - from)}px`;
      return fit;
    };
    let fit = into(left, right);
    before = false;
    if (!fit) {
      let from = 8;
      for (const el of anchor.parentElement.children) {
        if (el === anchor) break;
        const r = el.getBoundingClientRect();
        if (r.width) from = Math.max(from, Math.round(r.right + 14));
      }
      fit = into(from, Math.round(a.left - 14));
      before = fit > 0;
    }
    strip.classList.toggle("nofit", !fit);
  }
  // The status text grows and shrinks ("Connected", then "Connected · 12 ms") while the
  // readings may stand still, so the strip also moves when the text reaches it or has
  // left a wide gap. A digit more or less in between moves nothing.
  function follow() {
    if (!strip || !strip.classList.contains("show")) return;
    const anchor = statusBox();
    if (!anchor) { place(); return; }
    if (before) { if (strip.getBoundingClientRect().right > anchor.getBoundingClientRect().left - 8) place(); return; }
    const gap = (parseFloat(strip.style.left) || 0) - statusEnd(anchor);
    if (gap < 8 || gap > 40) place();
  }

  function drawStrip() {
    if (!hasPage || !document.body) return;
    const shown = stripOn() ? ITEMS.filter(([key]) => typeof get(key) === "number") : [];
    if (!strip) {
      if (!shown.length) return;
      strip = document.createElement("div");
      strip.id = "teleStrip";
      strip.setAttribute("role", "status");
      document.body.appendChild(strip);
      window.addEventListener("resize", () => { if (strip.classList.contains("show")) place(); });
      setInterval(follow, PLACE_MS);
    }
    strip.classList.toggle("show", shown.length > 0);
    const have = [...strip.children].map((el) => el.dataset.key).join(" ");
    const redrawn = have !== shown.map(([key]) => key).join(" ");
    if (redrawn) {
      strip.textContent = "";
      strip.setAttribute("aria-label", tr("Readouts from the game")); // in the language of now
      for (const [key, label] of shown) {
        const item = document.createElement("span");
        item.dataset.key = key;
        const name = document.createElement("i");
        name.textContent = tr(label);
        item.append(name, document.createElement("b"));
        strip.appendChild(item);
      }
    }
    for (const [key, , read] of shown) {
      const b = strip.querySelector(`[data-key="${key}"] b`);
      const text = read(get(key));
      if (b && b.textContent !== text) b.textContent = text;
    }
    // Again now and then: the top bar moves when the deck is redrawn or turned.
    if (shown.length && (redrawn || Date.now() - placedAt > PLACE_MS)) place();
  }

  // ---------- counts on buttons ----------

  // Button id -> the reading shown in its corner: what is left to launch.
  const COUNTS = { "cb-decoy": "cm.decoy", "cb-noise": "cm.noise" };
  function count(el, key) {
    const v = get(key);
    let badge = el.querySelector(":scope > .tele-count");
    if (typeof v !== "number") { if (badge) badge.remove(); return; }
    if (!badge) {
      badge = document.createElement("span");
      badge.className = "tele-count";
      el.appendChild(badge);
    }
    if (badge.textContent !== String(v)) badge.textContent = String(v);
  }
  // app.js calls this for every button it draws.
  function badge(el, id) {
    if (!Object.prototype.hasOwnProperty.call(COUNTS, id)) return;
    el.dataset.teleCount = COUNTS[id];
    count(el, COUNTS[id]);
  }
  function drawCounts() {
    if (!hasPage) return;
    for (const el of document.querySelectorAll("[data-tele-count]")) count(el, el.dataset.teleCount);
  }

  // ---------- Deck settings ----------

  // One sentence for how the game link stands.
  const NOTES = {
    "live": "Live from Star Citizen: lit buttons and readouts follow the game.",
    "waiting": "Connected to Star Citizen. Waiting for you to spawn.",
    "connecting": "Looking for Star Citizen's live state…",
    "no-game": "Star Citizen isn't running. Lit buttons follow your taps.",
    "not-enabled": "Star Citizen isn't sending live state. Turn it on on the PC: click \"Set up Star Citizen...\" in the SpoolUp window.",
    "no-service": "This build of Star Citizen doesn't offer live state right now. Lit buttons follow your taps.",
    "off": "Live state is turned off on the PC. Lit buttons follow your taps.",
  };
  const NOTE_OTHER = "The PC can't read live state from this build of Star Citizen. Lit buttons follow your taps.";
  function fill() {
    if (!hasPage) return;
    const note = document.getElementById("teleNote");
    const btn = document.getElementById("teleBtn");
    if (note) {
      const state = link();
      note.dataset.link = state;
      note.textContent = state ? tr(NOTES[state] || NOTE_OTHER) : tr(demo() ? "Live state needs SpoolUp on your PC." : "Waiting for the PC");
    }
    if (btn) btn.setAttribute("aria-checked", String(stripOn()));
  }
  function wire() {
    const btn = document.getElementById("teleBtn");
    if (btn) btn.onclick = () => { showStrip = !showStrip; store.set(showStrip ? "" : "off"); fill(); drawStrip(); };
    fill();
  }

  on(null, (keys) => {
    drawStrip();
    if (keys.has("cm.decoy") || keys.has("cm.noise")) drawCounts();
    if (keys.has("link")) fill();
  });
  if (hasPage) {
    if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", wire); else wire();
  }

  if (typeof window !== "undefined") window.DeckTele = { get, on, link, feed, offline, badge, refresh() { fill(); if (strip) strip.textContent = ""; drawStrip(); } };
})();
