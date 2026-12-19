// The Bridge's only link to the core: GET /api/bridge/status, the server-sent events at
// /api/bridge/events and the POST routes (docs/PROTOCOL.md §8). Same origin, loopback only,
// no token.

const BASE = "/api/bridge/";

/** POST a route; resolves with the JSON answer or throws an Error with a readable message. */
export async function post(route, body = {}, { timeout = 30000 } = {}) {
  const ctl = new AbortController();
  const timer = setTimeout(() => ctl.abort(), timeout);
  let res;
  try {
    res = await fetch(BASE + route, {
      method: "POST", headers: { "content-type": "application/json" },
      body: JSON.stringify(body), signal: ctl.signal, cache: "no-store",
    });
  } catch (e) {
    const err = new Error(e.name === "AbortError" ? "timeout" : "offline");
    err.code = err.message;
    throw err;
  } finally { clearTimeout(timer); }
  let data = {};
  try { data = await res.json(); } catch { /* an empty or non-JSON answer */ }
  if (!res.ok) {
    const err = new Error(data.error || `HTTP ${res.status}`);
    err.status = res.status;
    err.code = res.status === 404 ? "missing" : "failed";
    throw err;
  }
  return data;
}

/**
 * Follows the status: one GET, then the event stream. onStatus(status) on every change,
 * onLink(up) when the link to the core drops or returns. Reconnects by itself with a growing
 * pause (EventSource gives up on a refused connection, so the reconnect is ours).
 */
export function follow({ onStatus, onLink }) {
  let es = null;
  let delay = 800;
  let timer = 0;
  let up = null;
  let closed = false;
  const setUp = (v) => { if (v !== up) { up = v; onLink(v); } };

  const connect = () => {
    if (closed) return;
    clearTimeout(timer);
    es = new EventSource(BASE + "events");
    es.onmessage = (ev) => {
      let st;
      try { st = JSON.parse(ev.data); } catch { return; }
      delay = 800;
      setUp(true);
      onStatus(st);
    };
    es.onerror = () => {
      // The browser may retry by itself (readyState CONNECTING); a CLOSED stream it won't.
      setUp(false);
      if (es.readyState === EventSource.CLOSED) retry();
      else { clearTimeout(timer); timer = setTimeout(() => { if (es.readyState !== EventSource.OPEN) { es.close(); retry(); } }, 4000); }
    };
  };
  const retry = () => {
    clearTimeout(timer);
    timer = setTimeout(() => { poll(); }, delay);
    delay = Math.min(delay * 1.6, 5000);
  };
  // A plain GET first: it answers fast, and tells us whether the core is there at all.
  const poll = async () => {
    try {
      const res = await fetch(BASE + "status", { cache: "no-store" });
      if (!res.ok) throw new Error(res.status);
      onStatus(await res.json());
      setUp(true);
      connect();
    } catch { setUp(false); retry(); }
  };
  poll();
  return { close() { closed = true; clearTimeout(timer); es?.close(); }, reconnect() { es?.close(); delay = 800; poll(); } };
}
