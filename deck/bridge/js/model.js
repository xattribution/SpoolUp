// Reads the core's status (PROTOCOL.md §8) into what the Bridge shows: the three nodes and two
// links of the hero, the headline, and the setup checklist. Pure functions, no DOM.

/** Does the game have Game Telemetry? true, false, or null when it can't be told yet. */
export function telemetrySupported(st) {
  const tel = st.telemetry || {};
  if (typeof tel.supported === "boolean") return tel.supported;
  if (["connecting", "live", "stale", "denied"].includes(tel.state)) return true;
  const m = /^(\d+)\./.exec(st.game?.version || "");
  return m ? Number(m[1]) >= 5 : null;
}

const hostOf = (u) => { try { return new URL(u).host; } catch { return u || ""; } };

// telemetry.detail words that add a sentence to the live-data row ("no-service" has a row of its own).
const TEL_DETAILS = ["unsupported", "external", "actions-paused", "no-actions-yet"];

/**
 * The devices the player paired. "This PC" (the Stream Deck and local plugins, paired by
 * SpoolUp itself) only counts while something on it is connected, so a fresh install still
 * reads as "no devices yet".
 */
export const paired = (st) => (st.devices || []).filter((d) => !d.local || d.online);

export function netProblem(st) {
  const n = st.network || {};
  if (!st.urls || !st.urls.length) return "none";
  if (n.public) return "public";
  if (n.firewall === "blocked") return "firewall";
  return null;
}

/**
 * Setup steps, in order. state: done | todo (needs the player) | warn (something's wrong) |
 * wait (in progress) | info (fine, but worth a sentence) | off (not yet relevant).
 * action: {key, route, body, primary} for the one button; undo: the same for a quiet link.
 */
export function steps(st) {
  const out = [];
  const g = st.game || {};
  const installs = g.installs || [];
  const found = installs.length > 0;
  const cur = installs.find((i) => i.channel === g.channel) || installs[0];

  // 1. The game.
  if (found) {
    const others = installs.filter((i) => i !== cur).map((i) => `${i.channel} ${i.version}`);
    out.push({ id: "game", icon: "game", state: "done", title: ["st.game.ok"],
      detail: { channel: cur.channel, version: cur.version, running: !!(g.running || cur.running), others } });
  } else {
    out.push({ id: "game", icon: "game", state: "todo", title: ["st.game.no"], text: ["st.game.no.d"],
      action: { key: "st.game.choose", route: "game/locate", primary: true } });
  }

  // 2. Live game data.
  const tel = st.telemetry || {};
  const sup = telemetrySupported(st);
  const channel = g.channel || cur?.channel || "LIVE";
  let t;
  if (!found) t = { state: "off", title: ["st.tel"], text: ["st.tel.nogame.d"] };
  else if (tel.state === "live") t = { state: "done", title: ["st.tel"], text: ["st.tel.live.d", { n: tel.triggerable || 0 }] };
  else if (tel.state === "connecting") t = { state: "wait", title: ["st.tel"], text: ["st.tel.connecting.d"] };
  else if (tel.state === "stale") t = { state: "wait", title: ["st.tel"], text: ["st.tel.stale.d"] };
  else if (tel.state === "denied") t = { state: "warn", title: ["st.tel.denied"], text: ["st.tel.denied.d"],
    action: { key: "st.tel.repair", route: "telemetry/enable", body: { channel }, primary: true } };
  else if (sup === false) t = { state: "info", title: ["st.tel.unsupported"], text: ["st.tel.unsupported.d", { version: g.version || cur?.version || "" }] };
  else if (tel.detail === "no-service") t = { state: "info", title: ["st.tel.noservice"], text: ["st.tel.noservice.d"] };
  else if (tel.enabledInFile) t = { state: g.running ? "info" : "done", title: ["st.tel.on"], text: [g.running ? "st.tel.on.running" : "st.tel.on.idle"],
    undo: { key: "st.tel.undo", route: "telemetry/disable", body: { channel } } };
  else t = { state: "todo", title: ["st.tel.off"], text: ["st.tel.off.d"],
    action: { key: "st.tel.enable", route: "telemetry/enable", body: { channel }, primary: true } };
  // The core's word for what else is worth knowing (PROTOCOL §8 telemetry.detail).
  if (found && TEL_DETAILS.includes(tel.detail)) t.note = ["st.tel.x." + tel.detail];
  out.push({ id: "telemetry", icon: "pulse", ...t });

  // 3. Keys.
  const k = st.keys || {};
  let kk;
  if (k.dryRun && !found) kk = { state: "info", title: ["st.keys.dry"], text: ["st.keys.dry.d"] };
  else if (k.adminMismatch && !k.dryRun) kk = { state: "warn", title: ["st.keys.admin"], text: ["st.keys.admin.d"] };
  else if (!k.ok || !found) kk = { state: found ? "warn" : "off", title: ["st.keys.none"], text: ["st.keys.none.d"] };
  else if (k.needProfile > 0 && k.profileInstalled) {
    // Written to the game's folder, not loaded yet: the game doesn't say, so the steps stay
    // until its binds show up in the player's keybinds.
    kk = { state: "info", title: ["st.keys"], text: ["st.prof.load", { n: k.needProfile }],
      list: [["st.prof.s1"], ["st.prof.s2"], ["st.prof.s3"]],
      undo: { key: "st.prof.remove", route: "profile/remove", body: { channel } } };
  } else if (k.needProfile > 0) {
    kk = { state: "info", title: ["st.keys"], text: ["st.prof.need", { n: k.needProfile }],
      action: { key: "st.prof.install", route: "profile/install", body: { channel } } };
  } else kk = { state: "done", title: ["st.keys"], text: ["st.keys.d", { binds: k.binds || 0, custom: k.custom || 0 }],
    note: k.dryRun ? ["st.keys.dry.d"] : g.running && !k.focus ? ["st.keys.focus"] : null };
  out.push({ id: "keys", icon: "keyboard", ...kk });

  // 4. The network.
  const np = netProblem(st);
  const n = st.network || {};
  let nn;
  if (np === "none") nn = { state: "warn", title: ["st.net.none"], text: ["st.net.none.d"] };
  else if (np === "public") nn = { state: "warn", title: n.name ? ["st.net.public", { name: n.name }] : ["st.net.public.anon"], text: ["st.net.public.d"],
    action: { key: "st.net.fix", route: "network/fix", primary: true, timeout: 120000 } };
  else if (np === "firewall") nn = { state: "warn", title: ["st.net.fw"], text: ["st.net.fw.d"],
    action: { key: "st.net.fix", route: "network/fix", primary: true, timeout: 120000 } };
  else nn = { state: "done", title: ["st.net"], text: ["st.net.d", { addr: hostOf(st.urls[0]) }],
    note: n.firewall === "unknown" ? ["st.net.unknown"] : null };
  out.push({ id: "network", icon: "wifi", ...nn });

  return out;
}

/** The hero: node captions and the two links' states. */
export function hero(st, linkUp) {
  const devices = paired(st);
  const online = devices.filter((d) => d.online);
  const pending = st.pending || [];
  const np = netProblem(st);
  const g = st.game || {};
  const tel = st.telemetry || {};
  const found = (g.installs || []).length > 0;
  const k = st.keys || {};

  let dl, dv;
  if (!linkUp) { dl = "idle"; dv = null; }
  else if (np) { dl = "bad"; dv = online.length ? ["node.online", { n: online.length }] : ["node.none"]; }
  else if (pending.length) { dl = "wait"; dv = ["raw", pending[0].name]; }
  else if (online.length) { dl = "live"; dv = ["node.online", { n: online.length }]; }
  else { dl = "idle"; dv = devices.length ? ["node.offline"] : ["node.none"]; }

  let gl, gv;
  if (!linkUp) { gl = "idle"; gv = null; }
  else if (!found) { gl = "idle"; gv = ["node.notfound"]; }
  else if (!g.running) { gl = "idle"; gv = ["node.notrunning"]; }
  else if (tel.state === "denied") { gl = "bad"; gv = ["node.refused"]; }
  else if (k.adminMismatch) { gl = "bad"; gv = ["node.keys"]; }
  else if (tel.state === "live") { gl = "live"; gv = ["node.live"]; }
  else if (tel.state === "connecting" || tel.state === "stale") { gl = "wait"; gv = ["node.connecting"]; }
  else { gl = "keys"; gv = ["node.keys"]; }

  const wire = { live: "wire.linked", wait: "wire.pairing", bad: "wire.blocked", idle: null };
  const gwire = { live: "wire.live", keys: "wire.keys", wait: "wire.connecting", bad: k.adminMismatch && tel.state !== "denied" ? "wire.blocked" : "wire.refused", idle: null };
  // Only a problem asks for the player's attention here; an optional step (like turning on
  // live data) doesn't make SpoolUp less ready.
  const todo = steps(st).filter((s) => s.state === "warn").length;

  return {
    devices: { link: dl, value: dv, wire: wire[dl], count: online.length, sub: dl === "wait" ? "node.waiting" : null },
    core: { value: !linkUp ? ["node.down"] : todo || pending.length ? ["node.needs"] : ["node.ready"], state: !linkUp ? "bad" : todo || pending.length ? "attn" : "ok" },
    game: { link: gl, value: gv, wire: gwire[gl], sub: found ? `${g.channel || ""} ${g.version || ""}`.trim() : "" },
  };
}

/** The one sentence under the hero, and the one under that. */
export function headline(st, linkUp, celebrate) {
  if (!linkUp) return { tone: "bad", h: ["hl.down"], s: ["hl.down.s"] };
  const pending = st.pending || [];
  if (pending.length) return { tone: "attn", h: ["hl.pending", { name: pending[0].name }], s: ["hl.pending.s", { name: pending[0].name, pin: pending[0].pin }] };
  if (celebrate) return { tone: "ok", h: ["hl.cele", { name: celebrate }], s: ["hl.cele.s"] };
  const np = netProblem(st);
  if (np === "none") return { tone: "attn", h: ["hl.nonet"], s: ["hl.nonet.s"] };
  if (np) return { tone: "attn", h: ["hl.blocked"], s: [np === "public" ? "hl.blocked.public" : "hl.blocked.fw"] };
  const g = st.game || {};
  if (!(g.installs || []).length) return { tone: "attn", h: ["hl.nogame"], s: ["hl.nogame.s"] };
  const devices = paired(st);
  const n = devices.filter((d) => d.online).length;
  if (!devices.length) return { tone: "ready", h: ["hl.ready"], s: ["hl.ready.s"] };
  if (!n) return { tone: "idle", h: ["hl.wait"], s: ["hl.wait.s"] };
  if (!g.running) return { tone: "idle", h: ["hl.idle"], s: ["hl.idle.s", { n }] };
  const tel = st.telemetry || {};
  if (st.keys?.adminMismatch && tel.state !== "live") return { tone: "attn", h: ["hl.admin"], s: ["hl.admin.s"] };
  // Connected and running, but a row below needs the player: point at it.
  const warn = steps(st).find((x) => x.state === "warn");
  if (warn) return { tone: "attn", h: [tel.state === "live" ? "hl.live" : "hl.keys", { n }], s: ["hl.attn.s", { what: warn.title }] };
  if (tel.state === "live") return { tone: "ok", h: ["hl.live", { n }], s: ["hl.live.s", { n: tel.triggerable || 0 }] };
  return { tone: "ok", h: ["hl.keys", { n }], s: [tel.enabledInFile && telemetrySupported(st) !== false ? "hl.keys.next" : "hl.keys.s"] };
}
