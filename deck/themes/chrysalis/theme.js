// Chrysalis — an interface that was grown, not built. Alien in form, plain in language:
// a bioluminescent honeycomb on a deep violet void where light comes from inside the cells.
// Implements the theme contract in deck/README.md.
import * as flight from "./views-flight.js";
import * as ship from "./views-ship.js";
import * as misc from "./views-misc.js";
import { hub, setLayer, tx, HR } from "./parts.js";

export const meta = {
  id: "chrysalis", name: "Chrysalis", version: 1, by: "SpoolUp",
  description: "Grown, not built: a bioluminescent honeycomb on a violet void. Cells fill with light, menus bloom under your finger, warnings ripple across the comb.",
};

// the theme's own words (api.tt); everything else comes from the deck's api.t
export const strings = {
  en: { cancel: "Cancel", slide: "Slide to a petal · release to choose", more: "Hold for more", touch: "Touch to dismiss", touchQuiet: "Touch to silence", silenced: "Silenced", nominal: "Nominal", fault: "Fault", faults: "Faults", cycle: "Cycle targets", g1: "Greet & signal", g2: "Celebrate", g3: "Moods", stations: "Stations", tapTo: "Tap: {x}", menu: "Menu", choose: "Tap or hold to choose", fill: "Hold until full", readout: "Reading only", travel: "Traveling" },
  es: { cancel: "Cancelar", slide: "Desliza a un pétalo · suelta para elegir", more: "Mantén para más", touch: "Toca para descartar", touchQuiet: "Toca para silenciar", silenced: "Silenciada", nominal: "Nominal", fault: "Fallo", faults: "Fallos", cycle: "Cambiar objetivo", g1: "Saludos y señales", g2: "Celebrar", g3: "Ánimos", stations: "Estaciones", tapTo: "Toca: {x}", menu: "Menú", choose: "Toca o mantén para elegir", fill: "Mantén hasta llenar", readout: "Solo lectura", travel: "En viaje" },
  fr: { cancel: "Annuler", slide: "Glissez vers un pétale · relâchez pour choisir", more: "Maintenir pour plus", touch: "Touchez pour ignorer", touchQuiet: "Touchez pour couper le son", silenced: "Silencieuse", nominal: "Nominal", fault: "Défaut", faults: "Défauts", cycle: "Changer de cible", g1: "Saluts et signaux", g2: "Célébrer", g3: "Humeurs", stations: "Postes", tapTo: "Touchez : {x}", menu: "Menu", choose: "Touchez ou maintenez pour choisir", fill: "Maintenir jusqu'au plein", readout: "Lecture seule", travel: "En voyage" },
  de: { cancel: "Abbrechen", slide: "Zu einem Blatt ziehen · loslassen zum Wählen", more: "Halten für mehr", touch: "Tippen zum Schließen", touchQuiet: "Tippen zum Stummschalten", silenced: "Stumm", nominal: "Normal", fault: "Störung", faults: "Störungen", cycle: "Ziele wechseln", g1: "Grüße & Zeichen", g2: "Feiern", g3: "Stimmungen", stations: "Stationen", tapTo: "Tippen: {x}", menu: "Menü", choose: "Tippen oder halten zum Wählen", fill: "Halten bis voll", readout: "Nur Anzeige", travel: "Unterwegs" },
};

export const tokens = {
  bg: "#06031a", bg2: "#0d0828", panel: "rgba(30, 18, 74, .5)", "panel-solid": "#120a2f",
  line: "rgba(170, 140, 255, .2)", "line-2": "rgba(170, 140, 255, .36)",
  text: "#f2edff", "text-2": "#bdb2e6", dim: "#988dc6", accent: "#3ff5d8",
  ok: "#3ff5d8", caution: "#d9ee4f", danger: "#ff2e7e", info: "#9d8cff",
  font: '"Oxanium", system-ui, sans-serif', "font-num": '"Oxanium", system-ui, sans-serif', radius: "22px",
};

// Organic and harmonic: water drops, glass bells, a sonar ping; the alarms are dyads.
const dyad = (at, a, b, len = 0.32, level = 0.11) => [{ wave: "sine", f: a, len, level, at, attack: 0.02 }, { wave: "triangle", f: b, len, level: level * 0.8, at, attack: 0.02 }];
export const sounds = {
  tap: [{ wave: "sine", f: [740, 1180], len: 0.05, level: 0.2 }, { wave: "sine", f: 2360, len: 0.03, level: 0.04, at: 0.012 }],
  tick: [{ wave: "sine", f: 1560, len: 0.018, level: 0.06 }],
  bloom: [{ wave: "sine", f: [420, 840], len: 0.16, level: 0.1, attack: 0.03 }, { wave: "sine", f: [630, 1260], len: 0.16, level: 0.05, at: 0.02, attack: 0.03 }],
  refused: [{ wave: "sine", f: [520, 300], len: 0.18, level: 0.22 }, { wave: "triangle", f: [390, 225], len: 0.2, level: 0.12, at: 0.05 }],
  arm: [{ wave: "sine", f: [196, 784], len: 1.3, level: 0.12, attack: 0.08 }, { wave: "triangle", f: [294, 1176], len: 1.3, level: 0.05, attack: 0.1 }],
  armed: [{ wave: "sine", f: 784, len: 0.09, level: 0.22 }, { wave: "sine", f: 1175, len: 0.22, level: 0.2, at: 0.07 }, { wave: "sine", f: 1568, len: 0.28, level: 0.08, at: 0.07 }],
  nav: [{ wave: "sine", f: [980, 1470], len: 0.05, level: 0.08 }],
  qspool: [{ wave: "sine", f: [110, 440], len: 0.85, level: 0.12, attack: 0.15 }, { wave: "triangle", f: [165, 660], len: 0.85, level: 0.05, attack: 0.2, lp: [400, 2200] }],
  qjump: [{ wave: "sawtooth", f: [80, 1600], len: 0.9, level: 0.12, attack: 0.02, lp: [300, 5000] }, { wave: "sine", f: [1760, 3520], len: 0.5, level: 0.05, at: 0.3 }],
  info: [{ wave: "sine", f: 1046, len: 0.18, level: 0.14 }, { wave: "sine", f: 1568, len: 0.24, level: 0.1, at: 0.09 }],
  // a sonar ping: a soft attack and a long tail
  caution: [{ wave: "sine", f: [1320, 1240], len: 0.9, level: 0.2, attack: 0.006 }, { wave: "sine", f: 2640, len: 0.25, level: 0.04 }],
  warning: [...dyad(0, 659, 988, 0.22, 0.13), ...dyad(0.26, 523, 784, 0.22, 0.13), ...dyad(0.52, 659, 988, 0.3, 0.13)],
  // the harmonic two-tone: a high fifth and a low fourth, twice
  critical: [...dyad(0, 880, 1320), ...dyad(0.36, 587, 784), ...dyad(0.72, 880, 1320), ...dyad(1.08, 587, 784)],
  online: [{ wave: "sine", f: 523, len: 0.14, level: 0.16 }, { wave: "sine", f: 784, len: 0.14, level: 0.16, at: 0.08 }, { wave: "sine", f: 1046, len: 0.3, level: 0.14, at: 0.16 }],
  offline: [{ wave: "sine", f: [784, 262], len: 0.5, level: 0.15 }],
};
export const haptics = { tap: [7], tick: [3], arm: [5], armed: [14, 40, 22], caution: [30], warning: [60, 60, 60], critical: [140, 90, 140, 90, 420] };

export const views = {
  status: flight.status, annunciators: flight.annunciators, instruments: flight.instruments, gear: flight.gear,
  mastermode: flight.mastermode, ifcs: flight.ifcs,
  quantum: ship.quantum, power: ship.power, shields: ship.shields, doors: ship.doors, opmode: ship.opmode,
  emergency: ship.emergency, perf: ship.perf,
  countermeasures: misc.countermeasures, weapons: misc.weapons, vitals: misc.vitals, location: misc.location,
  contract: misc.contract, wallet: misc.wallet, targeting: misc.targeting, emotes: misc.emotes,
  actions: misc.grid, comms: misc.grid,
  mining: misc.tool, salvage: misc.tool, scanning: misc.tool,
};

// how much room each kind takes in a column (by its size), with a few kinds tuned
const WEIGHT = { s: 1, m: 2, l: 3, xl: 4 };
const KW = { mastermode: 1, ifcs: 1.25, annunciators: 1.9, targeting: 1.1, wallet: 0.9, perf: 1.2, emergency: 1.2, opmode: 1.4 };
const PKW = { shields: 0.6, quantum: 0.75, location: 0.7, contract: 0.8 };
// kinds that read well half-width in the phone's staggered two-column comb
const HALF = new Set(["status", "mastermode", "opmode", "wallet", "perf", "emergency", "location"]);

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

const hexSvg = (api, cls) => api.s("svg", { class: cls, viewBox: "0 0 100 100", preserveAspectRatio: "none", "aria-hidden": "true" },
  api.s("polygon", { points: "25,2 75,2 98,50 75,98 25,98 2,50", "vector-effect": "non-scaling-stroke" }));

export function mountShell(root, api) {
  const { h, s, t, setText, setData, setStyle } = api;

  // ---- the void and its lattice ----
  const voidEl = h("div", { class: "cy-void", "aria-hidden": "true" }, h("i", { class: "v-base" }), h("i", { class: "v-calm" }), h("i", { class: "v-flight" }), h("i", { class: "v-q" }), h("i", { class: "v-threat" }), h("i", { class: "v-crit" }));
  const lat = s("svg", { class: "cy-lat", "aria-hidden": "true" },
    s("defs", null, s("pattern", { id: "cy-hexpat", width: 84, height: 48.5, patternUnits: "userSpaceOnUse", patternTransform: "scale(1)" },
      s("path", { d: "M14 24.25L28 0H56L70 24.25L56 48.5H28ZM0 24.25H14M70 24.25H84" }))),
    s("rect", { width: "100%", height: "100%", fill: "url(#cy-hexpat)" }));

  // ---- the seed: station navigation ----
  const seedIco = h("span", { class: "seed-ico" });
  const seed = h("button", { class: "cy-seed", type: "button", "aria-label": tx(api, "stations") }, hexSvg(api, "seed-hex"), h("i", { class: "seed-pulse" }), seedIco);
  const stName = h("b", { class: "cy-stn" }), crumb = h("span", { class: "cy-crumb" });
  const pips = h("div", { class: "cy-pips", "aria-hidden": "true" });
  const pipEls = new Map();
  for (const st of api.stations.list) { const p = h("i", { class: "pip" }); pipEls.set(st.id, p); pips.append(p); }
  const teth = s("path", { class: "teth" });
  const tethSvg = s("svg", { class: "cy-teth", "aria-hidden": "true" }, teth);

  const linkTxt = h("span"), link = h("span", { class: "cy-link" }, h("i"), linkTxt);
  const chArm = h("span", { class: "cy-chip", data: { tone: "ok" } }), chCrime = h("span", { class: "cy-chip", data: { tone: "danger" } }), chFocus = h("span", { class: "cy-chip", data: { tone: "caution" } });
  const setBtn = h("button", { class: "cy-set", type: "button", "aria-label": t("settings") }, hexSvg(api, "set-hex"), api.icon("settings", "set-ico"));
  setBtn.addEventListener("click", () => api.openSettings());
  const right = h("div", { class: "cy-right" }, chFocus, chArm, chCrime, link, api.demo ? demoControl(api) : null, setBtn);
  const top = h("header", { class: "cy-top" }, tethSvg, seed, h("div", { class: "cy-id" }, stName, crumb, pips), right);

  const alertHost = h("div", { class: "cy-alerts", "aria-live": "assertive" });
  const hint = h("div", { class: "cy-hint" });
  const cols = h("div", { class: "cy-cols" });
  const emptyHost = h("div", { class: "cy-empty" });
  const stageEl = h("div", { class: "cy-stage" }, cols, emptyHost);
  const ripples = h("div", { class: "cy-rip", "aria-hidden": "true" });
  const layer = h("div", { class: "cy-layer" });
  // shared gradients for every membrane (referenced by id from each cluster's outline)
  const stop = (o, c) => s("stop", { offset: o, "stop-color": c });
  const defs = s("svg", { class: "cy-defs", width: 0, height: 0, "aria-hidden": "true" }, s("defs", null,
    s("linearGradient", { id: "cy-gline", x1: 0, y1: 0, x2: 1, y2: 1 }, stop(0, "rgba(63,245,216,.85)"), stop(0.45, "rgba(150,110,255,.55)"), stop(1, "rgba(63,245,216,.4)")),
    s("linearGradient", { id: "cy-gfill", x1: 0, y1: 0, x2: 0, y2: 1 }, stop(0, "rgba(58,32,138,.34)"), stop(1, "rgba(14,7,40,.62)")),
    s("radialGradient", { id: "cy-glob", cx: 0.5, cy: 0.5, r: 0.5 }, stop(0, "rgba(63,245,216,.5)"), stop(1, "rgba(63,245,216,0)"))));
  const app = h("div", { class: "cy-app" }, defs, voidEl, lat, top, alertHost, hint, stageEl, ripples, layer);
  root.append(app);
  setLayer(layer);
  api.swipe(stageEl, (d) => { api.sound("nav"); api.stations.step(d); });

  // scale: the comb grows with the screen (1920×1200 is not a bigger empty 1280×800)
  function scale() {
    const z = api.size.cls === "phone" ? Math.min(1.15, Math.max(0.86, Math.min(innerWidth, innerHeight) / 390)) : Math.min(1.7, Math.max(0.9, api.size.orient === "portrait" ? Math.min(innerWidth / 800, innerHeight / 1280) : Math.min(innerWidth / 1280, innerHeight / 800)));
    app.style.setProperty("--z", z.toFixed(3));
    layer.style.setProperty("--z", z.toFixed(3));
  }
  scale();
  api.on("size", () => { scale(); placeTether(); });

  const stationIcon = (st) => (st && st.icon === "nav" ? "nav" : st ? st.icon : "dot");
  hub(api, seed, {
    title: tx(api, "stations"),
    petals: () => {
      const cur = api.stations.current && api.stations.current.id, sug = api.stations.suggested;
      const list = api.stations.list.map((st) => ({
        key: st.id, label: st.shortName, icon: stationIcon(st), sel: st.id === cur, sug: st.id === sug,
        hint: st.id === sug ? (st.id === cur && api.stations.following ? t("following") : "") : "",
        run: () => { api.sound("nav"); api.stations.select(st.id, true); },
      }));
      list.push({ key: "__follow", label: t("set.follow"), icon: "follow", st: api.settings.get("follow") ? "on" : "off", run: () => api.settings.set("follow", !api.settings.get("follow")) });
      return list;
    },
  });

  function placeTether() {
    const cur = api.stations.current && api.stations.current.id, sug = api.stations.suggested;
    const target = pipEls.get(sug);
    const follow = !!api.settings.get("follow");
    if (!target || !follow) { setData(tethSvg, "on", null); return; }
    const tr = top.getBoundingClientRect(), sr = seed.getBoundingClientRect(), pr = target.getBoundingClientRect();
    if (!pr.width) { setData(tethSvg, "on", null); return; }
    // a root from the seed's upper edge runs above the name and drops onto the station's pip
    const x0 = sr.left + sr.width * 0.74 - tr.left, y0 = sr.top + 3 - tr.top;
    const x1 = pr.left + pr.width / 2 - tr.left, y1 = pr.top - tr.top - 2;
    const r = Math.min(10, Math.max(0, y1 - y0));
    api.setAttr(teth, "d", `M${x0.toFixed(0)} ${y0.toFixed(0)}H${(x1 - r).toFixed(0)}Q${x1.toFixed(0)} ${y0.toFixed(0)} ${x1.toFixed(0)} ${(y0 + r).toFixed(0)}V${y1.toFixed(0)}`);
    setData(tethSvg, "on", sug === cur && api.stations.following ? "live" : "1");
  }
  function updateNav() {
    const st = api.stations.current;
    const cur = st && st.id, sug = api.stations.suggested;
    setText(stName, st ? (api.size.cls === "phone" ? st.shortName : st.name) : "");
    seedIco.textContent = "";
    seedIco.append(api.icon(stationIcon(st), "seed-svg"));
    for (const [id, p] of pipEls) { setData(p, "cur", id === cur ? "1" : null); setData(p, "sug", id === sug && api.settings.get("follow") ? "1" : null); }
    setData(seed, "follow", api.settings.get("follow") ? (api.stations.following ? "live" : "1") : null);
    requestAnimationFrame(placeTether);
  }
  api.on("station", updateNav);
  api.on("following", updateNav);

  function updateStatus() {
    const l = api.link();
    const me = api.store.get("me"), sh = api.store.get("ship");
    let state, txt;
    if (l.conn === "lost" || l.conn === "connecting") { state = "off"; txt = t("link." + l.conn); }
    else if (l.game && l.game !== "ingame") { state = "off"; txt = t("link.offline"); }
    else if (l.telemetry === "live") { state = "live"; txt = l.demo ? t("link.demo") : t("link.live"); }
    else if (l.keys) { state = "keys"; txt = t("link.keys"); }
    else { state = "off"; txt = t("link.offline"); }
    setData(link, "s", state);
    setText(linkTxt, txt + (l.latency != null && state !== "off" && !l.demo ? ` ${l.latency} ms` : ""));
    const path = me && me.loc && Array.isArray(me.loc.path) ? me.loc.path : [];
    const who = sh ? sh.name || sh.cls || "" : me ? (me.loco === "eva" ? "EVA" : t("scene.onfoot")) : "";
    setText(crumb, [who, path.slice(-2).join(" › ")].filter(Boolean).join("  ·  "));
    const arm = me && me.loc ? me.loc.armistice : null;
    setText(chArm, arm ? t("loc.armistice") : ""); setData(chArm, "hide", arm ? null : "1");
    const cs = me ? me.crime : 0;
    setText(chCrime, cs > 0 ? `CrimeStat ${cs}` : ""); setData(chCrime, "hide", cs > 0 ? null : "1");
    const noFocus = l.game === "ingame" && l.keys && !l.actions && l.focus === false;
    setText(chFocus, noFocus ? t("link.focus") : ""); setData(chFocus, "hide", noFocus ? null : "1");
    const showHint = l.game === "ingame" && l.telemetry && l.telemetry !== "live" && l.conn === "open";
    setText(hint, showHint ? t("link.telemetryOff") : "");
    setData(hint, "on", showHint ? "1" : null);
    setData(app, "live", state);
  }
  for (const p of ["link", "deck", "me.loc", "me.crime", "me.loco", "ship.name", "ship"]) api.store.on(p, updateStatus);
  updateStatus();
  updateNav();

  let current = null;
  function cl(it) {
    // in a portrait column the round widgets (shields, the quantum iris) can't use extra height:
    // they take less of it, so the combs beside them in the column get it
    const tall = api.size.orient === "portrait" ? PKW[it.spec.kind] || 1 : 1;
    const w = (WEIGHT[it.spec.size] || 2) * (KW[it.spec.kind] || 1) * (it.spec.compact ? 0.9 : 1) * tall;
    it.el.style.flexGrow = w.toFixed(2);
    return it.el;
  }
  return {
    alertHost, app, seed, stageEl,
    showStation(station, items) {
      const sz = api.size;
      cols.textContent = "";
      setData(app, "station", station.id);
      const phone = sz.cls === "phone";
      setData(cols, "mode", phone ? (sz.orient === "portrait" ? "comb" : "two") : "fit");
      if (phone && sz.orient === "portrait") {
        // the staggered two-column comb: wide clusters span, the narrow ones pair up and interlock
        const sorted = items.map((it, i) => ({ it, i })).sort((a, b) => (a.it.spec.prio || 2) - (b.it.spec.prio || 2) || a.i - b.i).map((x) => x.it);
        // consecutive narrow clusters pair up side by side, the right one dropped half a cell;
        // a narrow one with no partner takes the full width
        let run = [];
        const flush = () => {
          if (run.length === 1) cols.append(h("div", { class: "cy-row" }, run[0].el));
          for (let i = 0; i + 1 < run.length; i += 2) cols.append(h("div", { class: "cy-pair" }, h("div", { class: "cy-pc" }, run[i].el), h("div", { class: "cy-pc" }, run[i + 1].el)));
          if (run.length > 1 && run.length % 2) cols.append(h("div", { class: "cy-row" }, run[run.length - 1].el));
          run = [];
        };
        for (const it of sorted) {
          it.el.style.flexGrow = "";
          if (HALF.has(it.spec.kind) && it.spec.size !== "l" && it.spec.size !== "xl") { run.push(it); continue; }
          flush();
          cols.append(h("div", { class: "cy-row" }, it.el));
        }
        flush();
      } else {
        const n = phone ? 2 : sz.orient === "landscape" ? 3 : 2;
        const groups = [];
        for (const it of items) {
          const gid = it.spec.group ?? groups.length + 1;
          let g = groups.find((x) => x.id === gid);
          if (!g) groups.push((g = { id: gid, items: [], w: 0, wide: false }));
          g.items.push(it); g.w += WEIGHT[it.spec.size] || 2; g.wide = g.wide || !!it.spec.wide;
        }
        const columns = partition(groups, n);
        columns.forEach((colGroups, ci) => {
          const wide = colGroups.some((g) => g.wide);
          // a wide widget's column gets more room, but not so much that the comb columns beside it starve
          const col = h("div", { class: "cy-col", data: { i: String(ci) }, style: { flexGrow: wide && columns.length > 1 ? (sz.w < 1180 ? "1.15" : "1.35") : "1" } });
          for (const g of colGroups) for (const it of g.items) col.append(cl(it));
          cols.append(col);
        });
      }
      if (current !== station.id) { stageEl.classList.remove("in"); void stageEl.offsetWidth; stageEl.classList.add("in"); stageEl.scrollTop = 0; }
      current = station.id;
      updateNav();
    },
    showEmpty(kind, el) {
      emptyHost.textContent = "";
      setData(stageEl, "empty", kind || null);
      if (el) emptyHost.append(h("div", { class: "cy-dormant", "aria-hidden": "true" }, h("i"), h("i"), h("i")), el);
    },
    destroy() { setLayer(null); app.remove(); },
  };
}

function demoControl(api) {
  const { h, t, setText, setData } = api;
  const label = h("span", { class: "dm-scene" });
  const btn = h("button", { class: "cy-dm", type: "button" }, h("b", { text: t("demo") }), label);
  const menu = h("div", { class: "cy-dmm", role: "menu" });
  const play = h("button", { class: "dm-i dm-play", type: "button" });
  menu.append(play);
  for (const id of api.demo.scenes) {
    const it = h("button", { class: "dm-i", type: "button", role: "menuitem", text: t("scene." + id), data: { id } });
    it.addEventListener("click", () => { api.demo.jump(id); menu.classList.remove("on"); });
    menu.append(it);
  }
  play.addEventListener("click", () => api.demo.setPlaying(!api.demo.playing));
  btn.addEventListener("click", () => menu.classList.toggle("on"));
  const wrap = h("div", { class: "cy-dmw" }, btn, menu);
  document.addEventListener("pointerdown", (e) => { if (!wrap.contains(e.target)) menu.classList.remove("on"); });
  const upd = () => {
    setText(label, t("scene." + api.demo.scene));
    setText(play, t(api.demo.playing ? "demo.pause" : "demo.play"));
    for (const it of menu.querySelectorAll("[data-id]")) setData(it, "cur", it.dataset.id === api.demo.scene ? "1" : null);
  };
  api.demo.onScene(upd);
  upd();
  return wrap;
}

// ---- warnings: ripples and swarms ----
// which widget an alert is about, so the ripple starts at the edge nearest to it
const ABOUT = {
  missile: ["countermeasures", "shields", "annunciators"], hit: ["shields", "status", "annunciators"], "shields-low": ["shields", "status"],
  "hull-critical": ["status", "shields"], "fuel-low": ["status"], "qfuel-low": ["quantum", "status"], "boost-critical": ["status"],
  "gear-up-low": ["gear", "instruments"], "gear-down-fast": ["gear", "instruments"], "armistice-in": ["location", "weapons"], "armistice-out": ["location", "weapons"],
  crime: ["location"], "o2-low": ["vitals"], "health-low": ["vitals"], hunger: ["vitals"], thirst: ["vitals"], "no-air": ["vitals"], radiation: ["vitals"],
  "q-ready": ["quantum"], "q-arrive": ["quantum", "location"], "contract-time": ["contract"], dead: ["vitals"], downed: ["vitals"],
  "ann-major": ["annunciators", "status"], "net-poor": ["perf"],
};
const RANK = { info: 0, caution: 1, warning: 2, critical: 3 };

export function presentAlerts(api, shell) {
  const { h, s, t, setData, setText, setStyle } = api;
  const sev = h("span", { class: "al-sev" }), txt = h("b", { class: "al-txt" }), more = h("span", { class: "al-more" }), tip = h("span", { class: "al-tip", text: tx(api, "touch") });
  const banner = h("button", { class: "cy-banner", type: "button", "aria-label": t("ack") },
    s("svg", { class: "al-mb", viewBox: "0 0 1000 100", preserveAspectRatio: "none", "aria-hidden": "true" },
      s("path", { d: "M30 2H970L998 50L970 98H30L2 50Z", "vector-effect": "non-scaling-stroke" })),
    h("i", { class: "al-glow" }), sev, txt, more, tip);
  const tendril = h("i", { class: "al-tendril", "aria-hidden": "true" });
  shell.alertHost.append(tendril, banner);
  let top = null, repeat = 0;
  // touching the banner dismisses what it shows (a deck action, never a game press): a momentary
  // alert goes, a latched one (its condition still holds) is silenced and stays, steady and quiet
  api.bind(banner, { mode: "tap", sound: false, onFire: () => { if (top && !(top.latched && top.silenced)) { api.haptic("tap"); api.alerts.ack(top.id); } } });
  const stopRepeat = () => { clearInterval(repeat); repeat = 0; };
  const calm = () => api.calm() || api.reducedMotion();

  const flares = new Map(); // cluster → timer
  function related(a) {
    for (const kind of ABOUT[a.key] || []) { const el = shell.app.querySelector(`.cy-cl[data-kind="${kind}"]`); if (el) return el; }
    return null;
  }
  function render(list) {
    top = list[0] || null;
    setData(shell.alertHost, "on", top ? top.sev : null);
    if (top) {
      setData(banner, "sev", top.sev);
      setData(banner, "quiet", top.silenced ? "1" : null);
      setText(sev, t("sev." + top.sev));
      setText(txt, top.label || top.text);
      setText(more, list.length > 1 ? `+${list.length - 1}` : "");
      // what a touch does now: dismiss it, silence it (latched), or nothing more (already quiet)
      setText(tip, top.latched ? (top.silenced ? tx(api, "silenced") : tx(api, "touchQuiet")) : tx(api, "touch"));
      api.setAttr(banner, "aria-label", top.latched ? (top.silenced ? tx(api, "silenced") : tx(api, "touchQuiet")) : t("ack"));
    }
    const worst = list.reduce((m, a) => Math.max(m, RANK[a.sev] ?? 0), -1);
    const name = worst >= 0 ? Object.keys(RANK)[worst] : null;
    setData(shell.app, "alert", name);
    // what still calls for attention (not silenced): only that may pulse
    setData(shell.app, "loud", api.alerts.loud());
    // the widgets an active warning is about keep a glow while it lasts (steady once silenced)
    const hot = new Set();
    for (const a of list) if ((RANK[a.sev] ?? 0) >= 1) { const el = related(a); if (el && !hot.has(el)) { hot.add(el); setData(el, "alarm", a.sev); setData(el, "quiet", a.silenced ? "1" : null); } }
    for (const el of shell.app.querySelectorAll(".cy-cl[data-alarm]")) if (!hot.has(el)) { setData(el, "alarm", null); setData(el, "quiet", null); }
    if (!list.some((a) => a.sev === "critical" && !a.silenced)) stopRepeat();
  }
  function ripple(a) {
    const n = a.sev === "caution" ? 1 : a.sev === "warning" ? 2 : a.sev === "critical" ? 3 : 0;
    // calm alerts and reduced motion: no ripples or flares, the banner and steady glows say it
    if (!n || calm()) return;
    const W = innerWidth, H = innerHeight;
    const el = related(a);
    let x = 40, y = 40;
    if (el) {
      const r = el.getBoundingClientRect();
      const cx = r.left + r.width / 2, cy = r.top + r.height / 2;
      const d = [cx, W - cx, cy, H - cy];
      const m = d.indexOf(Math.min(...d));
      [x, y] = m === 0 ? [0, cy] : m === 1 ? [W, cy] : m === 2 ? [cx, 0] : [cx, H];
      if (a.sev !== "caution") {
        clearTimeout(flares.get(el));
        el.classList.remove("is-flare"); void el.offsetWidth; el.classList.add("is-flare");
        setData(el, "flare", a.sev);
        flares.set(el, setTimeout(() => { el.classList.remove("is-flare"); setData(el, "flare", null); }, 2600));
      }
    } else {
      const r = shell.seed.getBoundingClientRect();
      x = r.left + r.width / 2; y = r.top + r.height / 2;
    }
    const size = 2.3 * Math.hypot(W, H);
    for (let i = 0; i < n; i++) {
      const ring = h("i", { class: "rp", data: { sev: a.sev } }, s("svg", { viewBox: "0 0 100 100", "aria-hidden": "true" }, s("polygon", { points: "25,6.7 75,6.7 100,50 75,93.3 25,93.3 0,50" })));
      setStyle(ring, "left", (x - size / 2).toFixed(0) + "px"); setStyle(ring, "top", (y - size / 2).toFixed(0) + "px");
      setStyle(ring, "width", size.toFixed(0) + "px"); setStyle(ring, "height", size.toFixed(0) + "px");
      setStyle(ring, "animation-delay", (i * 0.32).toFixed(2) + "s");
      shell.app.querySelector(".cy-rip").append(ring);
      setTimeout(() => ring.remove(), 2600 + i * 320);
    }
  }
  api.alerts.on("change", render);
  api.alerts.on("raise", (a) => {
    const pref = api.alerts.pref(a.sev);
    if (pref.show !== false) ripple(a);
    if (!api.reducedMotion()) { banner.classList.remove("grow"); void banner.offsetWidth; banner.classList.add("grow"); }
    if (pref.sound) api.sound(a.sev);
    if (pref.vibrate) api.haptic(a.sev);
    // a critical alert repeats its tone a few times until it's silenced or gone
    if (a.sev === "critical" && pref.sound && !repeat) {
      let n = 0;
      repeat = setInterval(() => {
        const still = api.alerts.list().some((x) => x.sev === "critical" && !x.silenced);
        if (!still || ++n > 3) { stopRepeat(); return; }
        api.sound("critical");
        if (pref.vibrate) api.haptic("critical");
      }, 3400);
    }
  });
  api.alerts.on("silence", () => { if (!api.alerts.list().some((x) => x.sev === "critical" && !x.silenced)) stopRepeat(); });
  render(api.alerts.list());
  return { destroy() { stopRepeat(); for (const tm of flares.values()) clearTimeout(tm); } };
}

// ---- ambient light: the void's hue follows what you're doing ----
export function ambient(api, root) {
  const app = root.querySelector(".cy-app");
  if (!app) return { destroy() {} };
  const upd = () => {
    const me = api.store.get("me"), sh = api.store.get("ship");
    const q = sh && sh.q ? sh.q.state : null;
    const op = me ? me.op : null;
    let ctx = "flight";
    if (q === "travel" || q === "align") ctx = "quantum";
    else if (op === "combat" || op === "missile" || op === "turret" || (me && me.crime > 0)) ctx = "threat";
    else if (me && me.loc && me.loc.armistice) ctx = "calm";
    api.setData(app, "ctx", ctx);
    api.setData(app, "q", q);
  };
  for (const p of ["me.op", "me.loc", "me.crime", "ship.q.state", "ship"]) api.store.on(p, upd);
  upd();
  return { destroy() {} };
}
