// The connection to the SpoolUp core (PROTOCOL §1–3): pairing, the WebSocket, heartbeats,
// reconnects and latency. Emits:
//   status  {state, latency, pc}   state: "pairing" | "connecting" | "open" | "lost" | "auth"
//   msg     a message from the core (hello, catalog, snap, p, ack, alert, released, view, hb)
// A token is kept per PC id; the host the deck was opened from remembers which PC it is.
import { emitter, kv } from "./util.js";

const HB_MS = 1500, DEAD_MS = 5000;

export function deviceName() {
  const ua = navigator.userAgent;
  if (/iPad/.test(ua) || (/Macintosh/.test(ua) && navigator.maxTouchPoints > 1)) return "iPad";
  if (/iPhone/.test(ua)) return "iPhone";
  if (/Android/.test(ua)) return /Mobile/.test(ua) ? "Android phone" : "Android tablet";
  if (/Windows/.test(ua)) return "Windows browser";
  return "Browser";
}

const tokens = () => kv.get("tokens", {});
const hosts = () => kv.get("hosts", {});
function saveToken(pc, token) {
  kv.set("tokens", { ...tokens(), [pc.id]: token });
  kv.set("hosts", { ...hosts(), [location.host]: pc.id });
  kv.set("pcs", { ...kv.get("pcs", {}), [pc.id]: pc.name || pc.id });
}
export const tokenForHere = () => { const id = hosts()[location.host]; return id ? tokens()[id] || null : null; };
export function forgetHere() {
  const id = hosts()[location.host];
  const t = tokens(); if (id) delete t[id]; kv.set("tokens", t);
  const hs = hosts(); delete hs[location.host]; kv.set("hosts", hs);
}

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
  try { const r = await json("/api/pair?request=probe", {}, 2500); return !!r.body; } catch { return false; }
}

/** Trade a one-time QR code for a token. */
export async function pairWithCode(code) {
  const r = await json("/api/pair", { method: "POST", body: JSON.stringify({ code, name: deviceName(), kind: "deck" }) });
  if (r.status !== 200 || !r.body?.token) throw new Error(r.body?.error || "code");
  saveToken(r.body.pc, r.body.token);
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
      const r = await json("/api/pair", { method: "POST", body: JSON.stringify({ name: deviceName(), kind: "deck" }) });
      if (!r.body?.request) { onState({ state: r.status === 429 ? "busy" : "error" }); return; }
      req = r.body;
    } catch { onState({ state: "error" }); return; }
    onState({ state: "waiting", pin: req.pin });
    const poll = async () => {
      if (stopped) return;
      try {
        const r = await json("/api/pair?request=" + encodeURIComponent(req.request));
        const st = r.body?.state;
        if (st === "ok" && r.body.token) { saveToken(r.body.pc, r.body.token); onState({ state: "ok", pc: r.body.pc }); return; }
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
  let ws = null, n = 0, hbTimer = 0, deadTimer = 0, retryTimer = 0, retry = 0, closed = false, opened = false, failsBeforeOpen = 0;
  const sent = new Map(); // hb n → sent time
  let latency = null, pc = null, state = "connecting";
  const setState = (s) => { state = s; ev.emit("status", { state, latency, pc }); };

  function arm() {
    clearTimeout(deadTimer);
    deadTimer = setTimeout(() => { try { ws?.close(); } catch { /* already gone */ } }, DEAD_MS);
  }

  function open() {
    if (closed) return;
    setState(opened ? "lost" : "connecting");
    const proto = location.protocol === "https:" ? "wss:" : "ws:";
    ws = new WebSocket(`${proto}//${location.host}/ws?k=${encodeURIComponent(token)}`);
    let wasOpen = false;
    ws.onopen = () => {
      wasOpen = true; opened = true; retry = 0; failsBeforeOpen = 0;
      send({ t: "hello", kind: "deck", name: deviceName(), v: 3, catalog: true });
      clearInterval(hbTimer);
      hbTimer = setInterval(() => { const k = ++n; sent.set(k, performance.now()); send({ t: "hb", n: k }); }, HB_MS);
      arm();
      setState("open");
    };
    ws.onmessage = (m) => {
      arm();
      let msg; try { msg = JSON.parse(m.data); } catch { return; }
      if (msg.t === "hb") {
        const t0 = sent.get(msg.n);
        if (t0) { latency = Math.round(performance.now() - t0); sent.delete(msg.n); ev.emit("status", { state, latency, pc }); }
        return;
      }
      if (msg.t === "hello") { pc = msg.pc || null; if (pc) saveToken(pc, token); }
      ev.emit("msg", msg);
    };
    ws.onclose = async (e) => {
      clearInterval(hbTimer); clearTimeout(deadTimer); sent.clear();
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
  function send(obj) {
    if (ws && ws.readyState === 1) { ws.send(JSON.stringify(obj)); return true; }
    return false;
  }
  // Coming back from the background: don't wait for the dead timer.
  document.addEventListener("visibilitychange", () => {
    if (!document.hidden && ws && ws.readyState === 3 && !closed) { clearTimeout(retryTimer); retry = 0; open(); }
  });
  open();
  return {
    on: ev.on, send,
    get state() { return state; }, get latency() { return latency; }, get pc() { return pc; },
    close() { closed = true; clearInterval(hbTimer); clearTimeout(deadTimer); try { ws?.close(); } catch { /* gone */ } },
  };
}
