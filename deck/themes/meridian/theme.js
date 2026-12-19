// Meridian — a precision glass flight instrument. The reference theme for SpoolUp 3.
// Implements the theme contract in deck/README.md.
import * as flight from "./views-flight.js";
import * as ship from "./views-ship.js";
import * as misc from "./views-misc.js";
import { key } from "./parts.js";

export const meta = {
  id: "meridian", name: "Meridian", version: 1, by: "SpoolUp",
  description: "A precision glass flight instrument: deep blue-black, one electric cyan, white numerals, color only where it means something.",
};

export const tokens = {
  bg: "#04070d", bg2: "#0b1424", panel: "rgba(17, 27, 45, .62)", "panel-solid": "#0c1422",
  line: "rgba(148, 186, 255, .13)", "line-2": "rgba(148, 186, 255, .24)",
  text: "#ffffff", "text-2": "#aebcd3", dim: "#8090a8", accent: "#38e1ff",
  ok: "#3ee08f", caution: "#ffb23e", danger: "#ff4757", info: "#8fb4ff",
  font: '"Saira SC", "Saira", system-ui, sans-serif', "font-num": '"Saira", system-ui, sans-serif', radius: "16px",
};

// Glassy, short, quiet; the warnings are the only loud sounds.
export const sounds = {
  tap: [{ wave: "sine", f: [1760, 1320], len: 0.035, level: 0.22 }, { wave: "triangle", f: 2640, len: 0.02, level: 0.05 }],
  refused: [{ wave: "triangle", f: [330, 247], len: 0.12, level: 0.25 }, { wave: "triangle", f: [247, 196], len: 0.14, level: 0.22, at: 0.12 }],
  arm: [{ wave: "sine", f: [420, 980], len: 0.5, level: 0.12, attack: 0.05 }],
  armed: [{ wave: "sine", f: 1046, len: 0.07, level: 0.25 }, { wave: "sine", f: 1568, len: 0.16, level: 0.22, at: 0.06 }],
  nav: [{ wave: "sine", f: [2200, 1800], len: 0.025, level: 0.08 }],
  qspool: [{ wave: "sawtooth", f: [60, 240], len: 0.85, level: 0.1, attack: 0.1, lp: [300, 1800] }],
  qjump: [{ wave: "sawtooth", f: [90, 1400], len: 0.9, level: 0.16, attack: 0.02, lp: [400, 6000] }, { wave: "sine", f: [2400, 3600], len: 0.5, level: 0.05, at: 0.3 }],
  info: [{ wave: "sine", f: 1318, len: 0.12, level: 0.18 }, { wave: "sine", f: 1760, len: 0.18, level: 0.16, at: 0.1 }],
  caution: [{ wave: "triangle", f: 740, len: 0.16, level: 0.28 }, { wave: "triangle", f: 740, len: 0.16, level: 0.28, at: 0.24 }],
  warning: [{ wave: "square", f: 932, len: 0.1, level: 0.12, lp: 2400 }, { wave: "square", f: 698, len: 0.1, level: 0.12, lp: 2400, at: 0.13 }, { wave: "square", f: 932, len: 0.1, level: 0.12, lp: 2400, at: 0.26 }],
  critical: [0, 0.16, 0.32, 0.6, 0.76, 0.92].map((at, i) => ({ wave: "sawtooth", f: i % 3 === 2 ? 1480 : 1175, len: 0.12, level: 0.13, at, lp: 3600 })),
  online: [{ wave: "sine", f: 880, len: 0.1, level: 0.16 }, { wave: "sine", f: 1320, len: 0.16, level: 0.16, at: 0.08 }],
  offline: [{ wave: "sine", f: [900, 440], len: 0.3, level: 0.16 }],
};
export const haptics = { tap: [6], critical: [260, 90, 260, 90, 260], warning: [90, 60, 90] };

// Meridian's own words (api.tt)
export const strings = {
  en: { silence: "Silence", silenced: "Silenced", lead: "Lead", lag: "Lag" },
  es: { silence: "Silenciar", silenced: "Silenciada", lead: "Avance", lag: "Retraso" },
  fr: { silence: "Couper le son", silenced: "Son coupé", lead: "Avance", lag: "Retard" },
  de: { silence: "Stumm", silenced: "Stummgeschaltet", lead: "Vorhalt", lag: "Nachlauf" },
};

export const views = {
  status: flight.status, annunciators: flight.annunciators, instruments: flight.instruments, gear: flight.gear,
  mastermode: flight.mastermode, ifcs: flight.ifcs, preflight: flight.preflight, work: misc.work,
  quantum: ship.quantum, power: ship.power, shields: ship.shields, doors: ship.doors, opmode: ship.opmode,
  emergency: ship.emergency, perf: ship.perf,
  countermeasures: misc.countermeasures, weapons: misc.weapons, vitals: misc.vitals, location: misc.location,
  contract: misc.contract, wallet: misc.wallet,
  actions: misc.grid, emotes: misc.grid, comms: misc.grid, targeting: misc.grid,
  mining: misc.tool, salvage: misc.tool, scanning: misc.tool,
};

const WEIGHT = { s: 1, m: 2, l: 3, xl: 4 };

/** Columns for the current size: 3 on landscape tablets, 2 on portrait tablets and landscape phones, 1 on phones. */
function columnCount(size) {
  if (size.cls === "phone") return size.orient === "landscape" ? 2 : 1;
  return size.orient === "landscape" ? 3 : 2;
}

/** Split groups into n contiguous columns, keeping the heaviest column as light as possible. */
function partition(groups, n) {
  if (groups.length <= n) return groups.map((g) => [g]);
  let best = null;
  const rec = (start, left, acc) => {
    if (left === 1) {
      const cols = [...acc, groups.slice(start)];
      const worst = Math.max(...cols.map((c) => c.reduce((a, g) => a + g.w, 0)));
      if (!best || worst < best.worst) best = { worst, cols };
      return;
    }
    for (let i = start + 1; i <= groups.length - left + 1; i++) rec(i, left - 1, [...acc, groups.slice(start, i)]);
  };
  rec(0, n, []);
  return best.cols;
}

export function mountShell(root, api) {
  const { h, t, setText, setData, setAttr } = api;
  const tabs = new Map();
  const tabList = h("div", { class: "rl-tabs", role: "tablist" });
  const follow = h("button", { class: "rl-follow", type: "button", title: t("set.follow") }, api.icon("follow", "rl-fico"), h("span", { text: "AUTO" }));
  follow.addEventListener("click", () => api.settings.set("follow", !api.settings.get("follow")));
  const gear = h("button", { class: "rl-set", type: "button", "aria-label": t("settings") }, api.icon("settings", "rl-ico"));
  gear.addEventListener("click", () => api.openSettings());
  const rail = h("nav", { class: "m-rail" }, h("div", { class: "rl-mark", "aria-hidden": "true" }, h("i"), h("i"), h("i")), follow, tabList, gear);

  for (const st of api.stations.list) {
    const b = h("button", { class: "rl-tab", type: "button", role: "tab", "aria-label": st.name }, api.icon(st.icon || "dot", "rl-ico"), h("span", { class: "rl-lbl", text: st.shortName }), h("i", { class: "rl-sug" }));
    b.addEventListener("click", () => { api.sound("nav"); api.stations.select(st.id, true); });
    tabs.set(st.id, b); tabList.append(b);
  }

  // Status row: the link, the ship and where it is (shown once, here), the chips
  const linkDot = h("i", { class: "lk-dot" }), linkTxt = h("span", { class: "lk-txt" });
  const link = h("div", { class: "st-link" }, linkDot, linkTxt);
  const shipName = h("b", { class: "st-ship" }), crumb = h("span", { class: "st-crumb" }), here = h("b", { class: "st-here" });
  const chips = h("div", { class: "st-chips" });
  const chArm = h("span", { class: "chip", data: { tone: "ok" } }), chCrime = h("span", { class: "chip", data: { tone: "danger", fill: "1" } }), chFocus = h("span", { class: "chip", data: { tone: "caution" } });
  chips.append(chFocus, chArm, chCrime);
  const status = h("header", { class: "m-top" }, link, h("div", { class: "st-id" }, shipName, h("span", { class: "st-where" }, crumb, here)), chips);
  if (api.demo) status.append(demoControl(api));

  const strip = stripBar(api);
  const quick = quickBar(api);
  const alertHost = h("div", { class: "m-alerts", "aria-live": "assertive" });
  const hint = h("div", { class: "m-hint" });
  const cols = h("div", { class: "m-cols" });
  const emptyHost = h("div", { class: "m-emptyhost" });
  const stage = h("div", { class: "m-stage" }, cols, emptyHost);
  const edge = h("div", { class: "m-edge", "aria-hidden": "true" });
  const main = h("div", { class: "m-main" }, status, strip.el, alertHost, hint, stage, quick.el);
  const app = h("div", { class: "m-app" }, rail, main, edge);
  root.append(app);
  api.swipe(stage, (d) => { api.sound("nav"); api.stations.step(d); });

  function updateTabs() {
    const cur = api.stations.current && api.stations.current.id;
    const sug = api.stations.suggested;
    for (const [id, b] of tabs) {
      setAttr(b, "aria-selected", String(id === cur));
      setData(b, "sug", id === sug && id !== cur ? "1" : null);
    }
    setData(follow, "on", api.settings.get("follow") ? (api.stations.following ? "live" : "1") : null);
    setAttr(follow, "aria-pressed", String(!!api.settings.get("follow")));
    const active = tabs.get(cur);
    if (active && active.scrollIntoView && api.size.cls === "phone") active.scrollIntoView({ block: "nearest", inline: "center", behavior: "smooth" });
  }
  api.on("station", updateTabs);
  api.on("following", updateTabs);

  function updateStatus() {
    const l = api.link();
    const me = api.store.get("me"), sh = api.store.get("ship");
    let state, txt;
    if (l.conn === "lost" || l.conn === "connecting") { state = "off"; txt = t("link." + l.conn); }
    else if (l.game && l.game !== "ingame") { state = "off"; txt = t("link.offline"); }
    else if (l.telemetry === "live" && l.actionsOff) { state = "keys"; txt = t("link.actionsOff"); }
    else if (l.telemetry === "live") { state = "live"; txt = l.demo ? t("link.demo") : t("link.live"); }
    else if (l.keys) { state = "keys"; txt = t("link.keys"); }
    else { state = "off"; txt = t("link.offline"); }
    setData(link, "s", state);
    setText(linkTxt, txt + (l.latency != null && state !== "off" && !l.demo ? `  ${l.latency} ms` : ""));
    setText(shipName, sh ? sh.name || sh.cls || "" : me ? (me.loco === "eva" ? "EVA" : t("scene.onfoot")) : "");
    const path = me && me.loc && Array.isArray(me.loc.path) ? me.loc.path.filter(Boolean) : [];
    setText(crumb, path.slice(0, -1).join("\u2002›\u2002") + (path.length > 1 ? "\u2002›\u2002" : ""));
    setText(here, path[path.length - 1] || "");
    const arm = me && me.loc ? me.loc.armistice : null;
    setText(chArm, arm ? t("loc.armistice") : ""); setData(chArm, "hide", arm ? null : "1");
    const cs = me ? me.crime : 0;
    setText(chCrime, cs > 0 ? `CS ${cs}` : ""); setData(chCrime, "hide", cs > 0 ? null : "1");
    const noFocus = l.game === "ingame" && l.keys && !l.actions && l.focus === false;
    setText(chFocus, noFocus ? t("link.focus") : ""); setData(chFocus, "hide", noFocus ? null : "1");
    const showHint = l.game === "ingame" && l.telemetry && l.telemetry !== "live" && l.conn === "open";
    setText(hint, showHint ? t("link.telemetryOff") : "");
    setData(hint, "on", showHint ? "1" : null);
    setData(app, "q", sh && sh.q ? sh.q.state : null);
  }
  for (const p of ["link", "deck", "me.loc", "me.crime", "me.loco", "ship.name", "ship.q.state", "ship"]) api.store.on(p, updateStatus);
  // a lamp's shortcut lights the station's tab as it goes there
  api.on("goto", () => updateTabs());
  updateStatus();
  updateTabs();

  let current = null;
  return {
    alertHost, edge, app,
    highlight(els) {
      els[0].scrollIntoView({ block: "nearest", behavior: api.reducedMotion() ? "auto" : "smooth" });
      for (const el of els) { el.classList.remove("m-hl"); void el.offsetWidth; el.classList.add("m-hl"); clearTimeout(el.__hl); el.__hl = setTimeout(() => el.classList.remove("m-hl"), 1900); }
    },
    showStation(station, items) {
      strip.station(items.map((it) => it.spec.kind));
      const n = columnCount(api.size);
      cols.textContent = "";
      setData(app, "station", station.id);
      setData(cols, "n", String(n));
      let groups = [];
      for (const it of items) {
        const g = it.spec.group ?? groups.length + 1;
        let grp = groups.find((x) => x.id === g);
        if (!grp) groups.push((grp = { id: g, items: [], w: 0, wide: false }));
        grp.items.push(it); grp.w += WEIGHT[it.spec.size] || 2; grp.wide = grp.wide || !!it.spec.wide;
      }
      if (n === 1) {
        const all = items.map((it, i) => ({ it, i })).sort((a, b) => (a.it.spec.prio || 2) - (b.it.spec.prio || 2) || a.i - b.i).map((x) => x.it);
        groups = [{ id: 0, items: all, w: 1, wide: false }];
      }
      // a portrait tablet: the station's wide widget (the quantum drive, the power board) runs
      // across the top, the rest in two columns under it
      let host = cols, rest = groups;
      setData(cols, "port", null);
      if (n === 2 && api.size.cls === "tablet" && api.size.orient === "portrait") {
        const wide = items.filter((it) => it.spec.wide);
        if (wide.length && items.length > wide.length) {
          setData(cols, "port", "1");
          const top = h("div", { class: "m-col m-top-row" });
          for (const it of wide) { it.el.style.flexGrow = "1"; top.append(it.el); }
          host = h("div", { class: "m-port" });
          cols.append(top, host);
          rest = groups.map((g) => ({ ...g, items: g.items.filter((it) => !it.spec.wide) })).filter((g) => g.items.length);
          rest.forEach((g) => { g.w = g.items.reduce((a, it) => a + (WEIGHT[it.spec.size] || 2), 0); g.wide = false; });
        }
      }
      const columns = partition(rest, Math.min(n, rest.length || 1));
      for (const colGroups of columns) {
        const wide = colGroups.some((g) => g.wide);
        const col = h("div", { class: "m-col", style: { flexGrow: wide && columns.length > 1 ? (columns.length === 2 ? "1.2" : "1.45") : "1" } });
        for (const g of colGroups) for (const it of g.items) {
          it.el.style.flexGrow = String(WEIGHT[it.spec.size] || 2);
          col.append(it.el);
        }
        host.append(col);
      }
      if (current !== station.id) { stage.classList.remove("in"); void stage.offsetWidth; stage.classList.add("in"); stage.scrollTop = 0; }
      current = station.id;
      updateTabs();
    },
    showEmpty(kind, el) {
      emptyHost.textContent = "";
      setData(stage, "empty", kind || null);
      if (el) emptyHost.append(el);
    },
    destroy() { app.remove(); },
  };
}

/**
 * The status strip: the ten warning lamps (each opens the station that deals with it,
 * api.goto: navigation only), hull, shields and hydrogen. A reading the station shows in
 * full (the shields on FIGHT) leaves the strip. Without a ship the strip folds away.
 */
function stripBar(api) {
  const { h, t, fmt, setData, setText } = api;
  const m = api.chrome.strip;
  const lamps = h("div", { class: "sb-lamps", role: "group", "aria-label": t("lamps") });
  const lampEls = m.value.lamps.map((l) => {
    const b = h("button", { class: "sb-l", type: "button", data: { k: l.key }, "aria-label": l.label }, h("b", { text: l.label }), h("i"));
    api.bind(b, { mode: "tap", sound: "nav", haptic: "nav", onFire: () => api.goto(l.key) });
    lamps.append(b);
    return b;
  });
  const mini = (k, label) => { const n = h("b", { class: "sb-n" }), fill = h("i"); const el = h("span", { class: "sb-m", data: { k } }, h("span", { class: "sb-ml", text: label }), h("span", { class: "sb-bar" }, fill), n); return { el, n, fill }; };
  const hull = mini("hull", t("hull")), shld = mini("shields", t("shields")), h2 = mini("h2", "H2");
  const el = h("div", { class: "m-strip" }, lamps, h("div", { class: "sb-minis" }, hull.el, shld.el, h2.el));
  const tone = (r, lo, mid) => (r == null ? null : r < lo ? "danger" : r < mid ? "caution" : null);
  const set = (x, r, tn, off) => {
    const known = r != null && !off;
    setText(x.n, off ? t("off").toUpperCase() : known ? fmt.percent(r).v + "%" : "—");
    api.setStyle(x.fill, "transform", `scaleX(${known ? Math.max(0, Math.min(1, r)).toFixed(3) : 0})`);
    setData(x.el, "tone", known ? tn : null); setData(x.el, "unknown", known || off ? null : "1");
  };
  let kinds = [];
  m.on((v) => {
    setData(el, "none", v.has ? null : "1");
    v.lamps.forEach((l, i) => { setData(lampEls[i], "level", v.live ? l.level : null); setData(lampEls[i], "flash", v.live && l.flash ? "1" : null); });
    set(hull, v.live ? v.hull : null, tone(v.hull, 0.3, 0.5));
    set(shld, v.live ? v.shields : null, tone(v.shields, 0.25, 0.4), v.live && v.shieldsOn === false);
    setData(shld.el, "hide", v.hasShields === false || kinds.includes("shields") ? "1" : null);
    set(h2, v.live ? v.h2 : null, tone(v.h2, 0.15, 0.3));
  });
  return { el, station(k) { kinds = k; m.refresh(); } };
}

/**
 * The quick bar: a slim glass rail of what is used all the time (seated or on foot), the
 * operator mode (tap it for the selector) and master mode. One row on a tablet; a row that
 * scrolls sideways on a phone.
 */
function quickBar(api) {
  const { h, t, setData, setText } = api;
  const m = api.chrome.quick;
  const row = h("div", { class: "qb-keys" });
  const keys = new Map();
  const opBtn = h("button", { class: "qb-op", type: "button", "aria-haspopup": "dialog" }, h("span", { class: "qb-cap", text: t("mode") }), h("b", { class: "qb-opv" }), api.icon("up", "qb-oi"));
  const mmSeg = h("div", { class: "qb-mm" });
  const mmKeys = new Map();
  const el = h("nav", { class: "m-quick", "aria-label": t("w.quickbar") }, row, h("div", { class: "qb-side" }, opBtn, mmSeg));
  let pop = null, dispose = null;
  const closePop = () => { if (pop) { pop.remove(); pop = null; dispose && dispose(); dispose = null; api.setAttr(opBtn, "aria-expanded", "false"); } };
  api.bind(opBtn, {
    mode: "tap", sound: "nav", haptic: false,
    onFire() {
      if (pop) { closePop(); return; }
      // the operator mode selector: the theme's opmode view, each mode one press
      let sub;
      const [view, done] = api.scoped(() => { sub = api.subModel("opmode", { modes: m.value.ops.map((o) => o.mode) }); return api.view(sub); });
      dispose = done;
      view.classList.add("qb-popview");
      const scrim = h("div", { class: "su-pop-scrim" });
      scrim.addEventListener("pointerdown", (e) => { e.preventDefault(); closePop(); });
      pop = h("div", { class: "qb-pop", role: "dialog" }, scrim, view);
      document.body.append(pop);
      api.setAttr(opBtn, "aria-expanded", "true");
      sub.on((v, prev) => { if (prev && v.op !== prev.op && v.op) setTimeout(closePop, 450); });
    },
  });
  m.on((v) => {
    const want = v.items;
    if (row.dataset.sig !== want.join(",")) {
      row.dataset.sig = want.join(",");
      row.textContent = "";
      for (const id of want) {
        let x = keys.get(id);
        if (!x) { x = key(api, m, id, { cls: "qb-k" }); keys.set(id, x); }
        if (x) row.append(x.el);
      }
    }
    for (const id of want) { const x = keys.get(id); x && x.update(v.act[id], ""); }
    setData(opBtn, "hide", v.ops.length ? null : "1");
    setText(opBtn.querySelector(".qb-opv"), v.op && v.live ? t("op." + v.op) : "—");
    setData(mmSeg, "hide", v.mm ? null : "1");
    if (v.mm) {
      const sig = v.mm.options.map((o) => o.key).join(",");
      if (mmSeg.dataset.sig !== sig) {
        mmSeg.dataset.sig = sig; mmSeg.textContent = "";
        for (const o of v.mm.options) { let x = mmKeys.get(o.key); if (!x) { x = key(api, m, o.key, { label: o.label, icon: false, cls: "mm-k" }); mmKeys.set(o.key, x); } mmSeg.append(x.el); }
      }
      for (const o of v.mm.options) { const x = mmKeys.get(o.key); x.update(null, ""); setData(x.el, "sel", v.live && v.mm.cur === o.mode ? "1" : null); setData(x.el, "spool", v.live && v.mm.cur === o.mode && v.mm.ready === false ? "1" : null); }
    }
    if (!v.ops.length) closePop();
  });
  return { el };
}

function demoControl(api) {
  const { h, t, setText, setData } = api;
  const label = h("span", { class: "dm-scene" });
  const btn = h("button", { class: "dm-btn", type: "button" }, h("b", { text: t("demo").toUpperCase() }), label, api.icon("down", "dm-ico"));
  const menu = h("div", { class: "dm-menu", role: "menu" });
  const play = h("button", { class: "dm-item dm-play", type: "button" });
  menu.append(play);
  for (const id of api.demo.scenes) {
    const it = h("button", { class: "dm-item", type: "button", role: "menuitem", text: t("scene." + id), data: { id } });
    it.addEventListener("click", () => { api.demo.jump(id); menu.classList.remove("on"); });
    menu.append(it);
  }
  play.addEventListener("click", () => { api.demo.setPlaying(!api.demo.playing); });
  btn.addEventListener("click", () => menu.classList.toggle("on"));
  document.addEventListener("pointerdown", (e) => { if (!wrap.contains(e.target)) menu.classList.remove("on"); });
  const wrap = h("div", { class: "dm" }, btn, menu);
  const upd = () => {
    setText(label, t("scene." + api.demo.scene));
    play.textContent = "";
    play.append(api.icon(api.demo.playing ? "pause" : "play", "dm-ico"), h("span", { text: t(api.demo.playing ? "demo.pause" : "demo.play") }));
    for (const it of menu.querySelectorAll("[data-id]")) setData(it, "cur", it.dataset.id === api.demo.scene ? "1" : null);
  };
  api.demo.onScene(upd);
  upd();
  return wrap;
}


// Alerts: a slim stack under the status row. The button on a momentary alert dismisses it; on a
// latched one (it stays while its condition holds) it silences it: the row then stays, steady and
// quiet, with a muted mark instead of the button. Only loud (unsilenced) alerts flash or sound.
export function presentAlerts(api, shell) {
  const { h, t, setData, setText, setAttr } = api;
  const rows = new Map();
  let repeat = 0;
  const loudCritical = () => api.alerts.list().some((x) => x.sev === "critical" && !x.silenced);
  function render(list) {
    const shown = list.slice(0, 3);
    const keep = new Set(shown.map((a) => a.id));
    for (const [id, r] of rows) if (!keep.has(id)) { r.el.classList.add("out"); setTimeout(() => r.el.remove(), 220); rows.delete(id); }
    shown.forEach((a, i) => {
      let r = rows.get(a.id);
      if (!r) {
        const x = h("button", { class: "al-x", type: "button" });
        x.addEventListener("click", () => { if (!x.hasAttribute("aria-disabled")) api.alerts.ack(a.id); });
        const el = h("div", { class: "m-al", role: "alert", data: { sev: a.sev } }, h("i", { class: "al-bar" }), h("span", { class: "al-sev", text: t("sev." + a.sev) }), h("b", { class: "al-txt" }), h("span", { class: "al-more" }), x);
        r = { el, x, icon: "" };
        rows.set(a.id, r);
      }
      const { el, x } = r;
      setData(el, "sev", a.sev);
      setData(el, "silenced", a.silenced ? "1" : null);
      const icon = a.silenced ? "volume-mute" : a.latched ? "volume-mute" : "close";
      if (r.icon !== icon) { r.icon = icon; x.textContent = ""; x.append(api.icon(icon, "al-xi")); }
      setAttr(x, "aria-label", a.silenced ? api.tt("silenced") : a.latched ? api.tt("silence") : t("ack"));
      setAttr(x, "aria-disabled", a.silenced ? "true" : null);
      setText(el.querySelector(".al-txt"), a.label || a.text);
      setText(el.querySelector(".al-more"), i === shown.length - 1 && list.length > 3 ? `+${list.length - 3}` : "");
      if (shell.alertHost.children[i] !== el) shell.alertHost.insertBefore(el, shell.alertHost.children[i] || null);
    });
    const crit = list.some((a) => a.sev === "critical" && !a.silenced);
    setData(shell.edge, "on", crit ? "1" : null);
    setData(shell.app, "alert", list.length ? list[0].sev : null);
    // every alert showing is silenced: the rest of the deck holds steady too (missile pulse, lamps)
    setData(shell.app, "hushed", list.length && !api.alerts.loud() ? "1" : null);
    if (!crit) { clearInterval(repeat); repeat = 0; }
  }
  api.alerts.on("change", render);
  api.alerts.on("silence", () => render(api.alerts.list()));
  api.alerts.on("raise", (a) => {
    const pref = api.alerts.pref(a.sev);
    if (pref.sound) api.sound(a.sev);
    if (pref.vibrate) api.haptic(a.sev);
    if (a.sev === "critical" && pref.sound && !repeat) {
      let n = 0;
      repeat = setInterval(() => {
        if (!loudCritical() || ++n > 3) { clearInterval(repeat); repeat = 0; return; }
        api.sound("critical");
      }, 3200);
    }
  });
  render(api.alerts.list());
  return { destroy() { clearInterval(repeat); } };
}

