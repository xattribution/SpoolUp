// The connection to the SpoolUp core (PROTOCOL §1–3): pairing, the WebSocket, heartbeats,
// reconnects and latency. Emits:
//   status  {state, latency, pc}   state: "pairing" | "connecting" | "open" | "lost" | "auth"
//   msg     a message from the core (hello, catalog, snap, p, ack, alert, released, view, hb)
// A token is kept per PC id; the host the deck was opened from remembers which PC it is.
// Inside the SpoolUp apps (window.SpoolUpApp) the app keeps the tokens (getToken, setToken,
// clearToken) and names the device (deviceName); a browser keeps them in localStorage. The
// app's methods may answer at once or with a Promise.
//
// Tablets sleep and Wi-Fi blinks: the deck must never show stale values as live. No message
// for STALE_MS marks the link "lost" at once (the deck draws live readouts as unknown and
// lets go of holds); DEAD_MS closes and reconnects. Coming back to the front (visibility,
// pageshow, online) reconnects at once, which also brings a fresh `snap`.
import { emitter, kv } from "./util.js";

const HB_MS = 1500, STALE_MS = 3000, DEAD_MS = 5000, RESUME_MS = 2000;
const app = () => (typeof window !== "undefined" && window.SpoolUpApp) || null;
const has = (name) => { const a = app(); return !!(a && typeof a[name] === "function"); };
const call = async (name, ...args) => { try { return await app()[name](...args); } catch { return null; } };

function browserName() {
  const ua = navigator.userAgent;
  if (/iPad/.test(ua) || (/Macintosh/.test(ua) && navigator.maxTouchPoints > 1)) return "iPad";
  if (/iPhone/.test(ua)) return "iPhone";
  if (/Android/.test(ua)) return /Mobile/.test(ua) ? "Android phone" : "Android tablet";
  if (/Windows/.test(ua)) return "Windows browser";
  return "Browser";
}
/** The name the PC shows for this device: the app's (the real device name) or a guess. */
export async function deviceName() {
  if (has("deviceName")) { const n = await call("deviceName"); if (n) return String(n); }
  return browserName();
}

const tokens = () => kv.get("tokens", {});
const hosts = () => kv.get("hosts", {});
let probed = null; // {id, name} of the PC answering here, from the probe
async function saveToken(pc, token) {
  if (!pc || !pc.id) return;
  if (has("setToken")) await call("setToken", pc.id, token);
  else kv.set("tokens", { ...tokens(), [pc.id]: token });
  kv.set("hosts", { ...hosts(), [location.host]: pc.id });
  kv.set("pcs", { ...kv.get("pcs", {}), [pc.id]: pc.name || pc.id });
}
const pcHere = () => hosts()[location.host] || (probed && probed.id) || null;
/** The token for the PC this page came from, or null. */
export async function tokenForHere() {
  const id = pcHere();
  if (!id) return null;
  if (has("getToken")) { const t = await call("getToken", id); return t ? String(t) : null; }
  return tokens()[id] || null;
}
export async function forgetHere() {
  const id = pcHere();
  if (id && has("clearToken")) await call("clearToken", id);
  const t = tokens(); if (id) delete t[id]; kv.set("tokens", t);
  const hs = hosts(); delete hs[location.host]; kv.set("hosts", hs);
}
/** The app can offer its own PC chooser. */
export const canSwitchPC = () => has("switchPC");
export const switchPC = () => call("switchPC");

async function json(url, opts = {}, ms = 6000) {
  const ac = new AbortController();
  const timer = setTimeout(() => ac.abort(), ms);
  try {
    const r = await fetch(url, { ...opts, signal: ac.signal, headers: { "content-type": "application/json", ...(opts.headers || {}) } });
    const type = r.headers.get("content-type") || "";
    return { status: r.status, body: type.includes("json") ? await r.json() : null };
  } finally { clearTimeout(timer); }
}

/** Is a SpoolUp core serving this page? A static host (the website, the dev server) is not. */
export async function coreHere() {
  if (location.protocol === "file:") return false;
  try {
    const r = await json("/api/pair?request=probe", {}, 2500);
    if (r.body && r.body.pc) probed = r.body.pc;
    return !!r.body;
  } catch { return false; }
}

/** Trade a one-time QR code for a token. */
export async function pairWithCode(code) {
  const r = await json("/api/pair", { method: "POST", body: JSON.stringify({ code, name: await deviceName(), kind: "deck" }) });
  if (r.status !== 200 || !r.body?.token) throw new Error(r.body?.error || "code");
  await saveToken(r.body.pc, r.body.token);
  return r.body;
}

/**
 * Ask the PC to approve this device. onState({state, pin}) is told "waiting" (with the PIN),
 * then "ok" | "denied" | "expired" | "error". Returns cancel().
 */
export function requestApproval(onState) {
  let stopped = false, timer = 0;
  (async () => {
    let req;
    try {
      const r = await json("/api/pair", { method: "POST", body: JSON.stringify({ name: await deviceName(), kind: "deck" }) });
      if (!r.body?.request) { onState({ state: r.status === 429 ? "busy" : "error" }); return; }
      req = r.body;
    } catch { onState({ state: "error" }); return; }
    onState({ state: "waiting", pin: req.pin });
    const poll = async () => {
      if (stopped) return;
      try {
        const r = await json("/api/pair?request=" + encodeURIComponent(req.request));
        const st = r.body?.state;
        if (st === "ok" && r.body.token) { await saveToken(r.body.pc, r.body.token); onState({ state: "ok", pc: r.body.pc }); return; }
        if (st === "denied" || st === "expired") { onState({ state: st }); return; }
      } catch { /* the PC is busy or the network blinked: keep asking */ }
      timer = setTimeout(poll, 1500);
    };
    timer = setTimeout(poll, 1500);
  })();
  return () => { stopped = true; clearTimeout(timer); };
}

/** A live connection to the core with the stored token. */
export function connect({ token }) {
  const ev = emitter();
  let ws = null, n = 0, hbTimer = 0, watchTimer = 0, retryTimer = 0, retry = 0, closed = false, opened = false, failsBeforeOpen = 0;
  let lastMsg = 0, hiddenAt = 0, name = browserName();
  deviceName().then((x) => { name = x; });
  const sent = new Map(); // hb n → sent time
  let latency = null, pc = null, state = "connecting";
  const setState = (s) => { if (s === state && s !== "open") return; state = s; ev.emit("status", { state, latency, pc }); };

  // One watchdog for the open socket: quiet for STALE_MS → "lost" (stale), DEAD_MS → reconnect.
  function watch() {
    clearInterval(watchTimer);
    watchTimer = setInterval(() => {
      if (!ws || ws.readyState !== 1) return;
      const quiet = performance.now() - lastMsg;
      if (quiet > DEAD_MS) reconnect();
      else if (quiet > STALE_MS && state === "open") setState("lost");
    }, 500);
  }

  function open() {
    if (closed) return;
    clearTimeout(retryTimer);
    setState(opened ? "lost" : "connecting");
    const proto = location.protocol === "https:" ? "wss:" : "ws:";
    const sock = new WebSocket(`${proto}//${location.host}/ws?k=${encodeURIComponent(token)}`);
    ws = sock;
    let wasOpen = false;
    sock.onopen = () => {
      if (ws !== sock) return;
      wasOpen = true; opened = true; retry = 0; failsBeforeOpen = 0; lastMsg = performance.now();
      send({ t: "hello", kind: "deck", name, v: 3, catalog: true });
      clearInterval(hbTimer);
      hbTimer = setInterval(() => { const k = ++n; sent.set(k, performance.now()); send({ t: "hb", n: k }); }, HB_MS);
      watch();
      setState("open");
    };
    sock.onmessage = (m) => {
      if (ws !== sock) return;
      lastMsg = performance.now();
      // a link we gave up on speaks again: what it says now may skip what we missed, so start
      // over with a fresh snap rather than trust it
      if (state === "lost" && wasOpen) { reconnect(); return; }
      let msg; try { msg = JSON.parse(m.data); } catch { return; }
      if (msg.t === "hb") {
        const t0 = sent.get(msg.n);
        if (t0) { latency = Math.round(performance.now() - t0); sent.delete(msg.n); ev.emit("status", { state, latency, pc }); }
        return;
      }
      if (msg.t === "hello") { pc = msg.pc || null; if (pc) saveToken(pc, token); }
      ev.emit("msg", msg);
    };
    sock.onclose = async (e) => {
      if (ws !== sock) return; // an old socket we already replaced
      clearInterval(hbTimer); clearInterval(watchTimer); sent.clear();
      if (closed) return;
      // A refused token: the core closes with 4001/4401/4003/4403, or refuses the upgrade
      // outright (no open at all). Ask an /api route whether the token still works.
      if ([4001, 4003, 4401, 4403].includes(e.code)) { setState("auth"); return; }
      if (!wasOpen && ++failsBeforeOpen >= 2) {
        try {
          const r = await json("/api/pair?check=1", { headers: { authorization: "Bearer " + token } }, 2500);
          if (r.status === 401 || r.status === 403) { setState("auth"); return; }
        } catch { /* the PC is unreachable: keep retrying */ }
      }
      setState(opened ? "lost" : "connecting");
      const wait = Math.min(5000, 400 * 2 ** retry++);
      retryTimer = setTimeout(open, wait);
    };
  }
  /** Drop the socket we have (it may be dead without knowing) and open a fresh one now. */
  function reconnect() {
    if (closed) return;
    const old = ws;
    ws = null;
    clearInterval(hbTimer); clearInterval(watchTimer); clearTimeout(retryTimer); sent.clear();
    if (old) { old.onopen = old.onmessage = old.onclose = null; try { old.close(); } catch { /* gone */ } }
    if (opened) setState("lost");
    retry = 0;
    open();
  }
  function send(obj) {
    if (ws && ws.readyState === 1) { ws.send(JSON.stringify(obj)); return true; }
    return false;
  }
  // Coming back from the background or the network: don't wait for timers. A page that was
  // away for a while reconnects even if its socket looks open (a sleeping tablet's socket is
  // often dead without knowing it), which also brings a fresh snap.
  const resume = () => {
    if (closed || document.hidden) return;
    const away = hiddenAt ? performance.now() - hiddenAt : 0;
    hiddenAt = 0;
    const dead = !ws || ws.readyState > 1; // closing or closed (a connecting one is left to finish)
    if (dead || away > RESUME_MS || (ws.readyState === 1 && performance.now() - lastMsg > STALE_MS)) reconnect();
  };
  document.addEventListener("visibilitychange", () => { if (document.hidden) hiddenAt = performance.now(); else resume(); });
  addEventListener("pageshow", (e) => { if (e.persisted) { hiddenAt = hiddenAt || 1; resume(); } });
  addEventListener("online", () => { hiddenAt = hiddenAt || 1; resume(); });
  open();
  return {
    on: ev.on, send, reconnect,
    get state() { return state; }, get latency() { return latency; }, get pc() { return pc; },
    close() { closed = true; clearInterval(hbTimer); clearInterval(watchTimer); clearTimeout(retryTimer); try { ws?.close(); } catch { /* gone */ } },
  };
}
