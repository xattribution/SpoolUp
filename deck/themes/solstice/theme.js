// Solstice — the owner's lounge of a luxury touring yacht. A light, editorial theme for the
// SpoolUp 3 deck: ivory paper, ink, one champagne accent; controls are slid, not tapped.
// Implements the theme contract in deck/README.md.
import * as flight from "./views-flight.js";
import * as ship from "./views-ship.js";
import * as misc from "./views-misc.js";
import { L, sentence } from "./parts.js";

export const meta = {
  id: "solstice", name: "Solstice", version: 1, by: "SpoolUp",
  description: "Ivory paper, ink and champagne: an editorial deck where toggles slide, stations swipe and alerts arrive as calm cards.",
};

// The theme's own words, read with api.tt (the deck's shared ones come from api.t).
export const strings = {
  en: {
    silenced: "Silenced", min: "Min", cycle: "Next mode",
    follow: "Following the game", chosen: "Chosen by you", followOff: "Not following the game", suggest: "The game suggests {name}",
    resume: "Follow the game", dismiss: "Swipe to dismiss", sent: "Sent", fuel: "Fuel", from: "From", to: "To",
    nominal: "All nominal", attention: "{n} need attention", unknownLamps: "Not reported", decide: "Tap a mode to request it",
    "slide.spool": "Slide to spool", "slide.depart": "Slide to depart", "slide.cancel": "Slide to cancel", "slide.exit": "Slide to exit",
    "slide.eject": "Slide to eject", "slide.destruct": "Slide to self-destruct", "slide.confirm": "Slide to confirm",
    transit: "In quantum", spoolNote: "Spool and calibration", trip: "Trip", master: "Main power", assign: "Assignment",
    more: "More", less: "Less", max: "Max", raise: "Raise {face}", earlier: "Earlier modes", later: "Later modes", systems: "Systems",
    receipt: "Reserves", crew: "Crew", stays: "Waiting for the game", inUse: "in use", here: "You are here",
  },
  es: {
    silenced: "Silenciada", min: "Mín", cycle: "Modo siguiente",
    follow: "Siguiendo el juego", chosen: "Elegida por ti", followOff: "Sin seguir el juego", suggest: "El juego sugiere {name}",
    resume: "Seguir el juego", dismiss: "Desliza para descartar", sent: "Enviado", fuel: "Combustible", from: "Desde", to: "Hacia",
    nominal: "Todo en orden", attention: "{n} requieren atención", unknownLamps: "Sin datos", decide: "Toca un modo para pedirlo",
    "slide.spool": "Desliza para cargar", "slide.depart": "Desliza para partir", "slide.cancel": "Desliza para cancelar", "slide.exit": "Desliza para salir",
    "slide.eject": "Desliza para eyectar", "slide.destruct": "Desliza para autodestruir", "slide.confirm": "Desliza para confirmar",
    transit: "En cuántico", spoolNote: "Carga y calibración", trip: "Viaje", master: "Energía principal", assign: "Asignación",
    more: "Más", less: "Menos", max: "Máx", raise: "Reforzar {face}", earlier: "Modos anteriores", later: "Modos siguientes", systems: "Sistemas",
    receipt: "Reservas", crew: "Tripulación", stays: "Esperando al juego", inUse: "en uso", here: "Estás aquí",
  },
  fr: {
    silenced: "En sourdine", min: "Min", cycle: "Mode suivant",
    follow: "Suit le jeu", chosen: "Choisie par vous", followOff: "Ne suit pas le jeu", suggest: "Le jeu suggère {name}",
    resume: "Suivre le jeu", dismiss: "Balayez pour ignorer", sent: "Envoyé", fuel: "Carburant", from: "De", to: "Vers",
    nominal: "Tout est nominal", attention: "{n} à surveiller", unknownLamps: "Non communiqué", decide: "Touchez un mode pour le demander",
    "slide.spool": "Glissez pour charger", "slide.depart": "Glissez pour partir", "slide.cancel": "Glissez pour annuler", "slide.exit": "Glissez pour sortir",
    "slide.eject": "Glissez pour s’éjecter", "slide.destruct": "Glissez pour l’autodestruction", "slide.confirm": "Glissez pour confirmer",
    transit: "En quantique", spoolNote: "Charge et calibrage", trip: "Trajet", master: "Alimentation", assign: "Répartition",
    more: "Plus", less: "Moins", max: "Max", raise: "Renforcer {face}", earlier: "Modes précédents", later: "Modes suivants", systems: "Systèmes",
    receipt: "Réserves", crew: "Équipage", stays: "En attente du jeu", inUse: "en cours", here: "Vous êtes ici",
  },
  de: {
    silenced: "Stumm", min: "Min", cycle: "Nächster Modus",
    follow: "Folgt dem Spiel", chosen: "Von dir gewählt", followOff: "Folgt dem Spiel nicht", suggest: "Das Spiel schlägt {name} vor",
    resume: "Dem Spiel folgen", dismiss: "Zum Schließen wischen", sent: "Gesendet", fuel: "Treibstoff", from: "Von", to: "Nach",
    nominal: "Alles im grünen Bereich", attention: "{n} brauchen Aufmerksamkeit", unknownLamps: "Keine Daten", decide: "Tippe einen Modus an, um ihn anzufordern",
    "slide.spool": "Zum Hochfahren schieben", "slide.depart": "Zum Aufbruch schieben", "slide.cancel": "Zum Abbrechen schieben", "slide.exit": "Zum Aussteigen schieben",
    "slide.eject": "Zum Schleudern schieben", "slide.destruct": "Zur Selbstzerstörung schieben", "slide.confirm": "Zum Bestätigen schieben",
    transit: "Im Quantensprung", spoolNote: "Laden und Kalibrierung", trip: "Reise", master: "Hauptenergie", assign: "Zuteilung",
    more: "Mehr", less: "Weniger", max: "Max", raise: "{face} verstärken", earlier: "Vorherige Modi", later: "Nächste Modi", systems: "Systeme",
    receipt: "Reserven", crew: "Crew", stays: "Wartet auf das Spiel", inUse: "aktiv", here: "Du bist hier",
  },
};

// The base names restyle the screens and the settings sheet; the theme's own palette is in theme.css.
export const tokens = {
  bg: "#f3eee4", bg2: "#ebe4d6", panel: "rgba(251, 248, 242, .94)", "panel-solid": "#fbf8f2",
  line: "rgba(43, 33, 20, .12)", "line-2": "rgba(43, 33, 20, .24)",
  text: "#1f1b16", "text-2": "#4f483e", dim: "#6b6155", accent: "#9c7c4c",
  ok: "#5d7d60", caution: "#b8681a", danger: "#b3262e", info: "#5f7186",
  font: '"So Manrope", "Manrope", system-ui, sans-serif', "font-num": '"So Fraunces", Georgia, serif', radius: "20px",
};

// A struck bell: a sine with two quieter partials, decaying.
const bell = (f, at = 0, level = 0.18, len = 1.5) => [
  { wave: "sine", f, len, level, at, attack: 0.004 },
  { wave: "sine", f: f * 2.01, len: len * 0.45, level: level * 0.3, at, attack: 0.003 },
  { wave: "sine", f: f * 3.03, len: len * 0.22, level: level * 0.1, at, attack: 0.002 },
];
export const sounds = {
  tap: [{ wave: "sine", f: [700, 540], len: 0.07, level: 0.14 }, { wave: "triangle", f: 1400, len: 0.02, level: 0.025 }],
  refused: [...bell(392, 0, 0.1, 0.45), ...bell(311, 0.13, 0.1, 0.6)],
  arm: [{ wave: "sine", f: [320, 640], len: 0.3, level: 0.05, attack: 0.08 }],
  armed: [...bell(1046.5, 0, 0.11, 0.7), ...bell(1568, 0.07, 0.08, 0.9)],
  nav: [{ wave: "sine", f: [480, 560], len: 0.12, level: 0.06, attack: 0.03 }],
  depart: [{ wave: "sine", f: [196, 784], len: 1.3, level: 0.07, attack: 0.35 }, ...bell(1318.5, 0.95, 0.1, 1.6), ...bell(1975.5, 1.1, 0.06, 1.4)],
  info: [...bell(784, 0, 0.15), ...bell(1046.5, 0.17, 0.13)],
  caution: [...bell(880, 0, 0.17, 1.2), ...bell(659.3, 0.2, 0.17, 1.4)],
  warning: [...bell(698.5, 0, 0.19, 1.1), ...bell(523.3, 0.18, 0.19, 1.2), ...bell(698.5, 0.62, 0.15, 1), ...bell(523.3, 0.8, 0.15, 1.3)],
  critical: [...bell(987.8, 0, 0.24, 0.9), ...bell(987.8, 0.21, 0.24, 0.9), ...bell(740, 0.42, 0.27, 1.7),
    { wave: "triangle", f: 185, len: 0.9, level: 0.12, at: 0.42, attack: 0.01 }],
  online: [...bell(659.3, 0, 0.11), ...bell(987.8, 0.12, 0.1)],
  offline: [...bell(523.3, 0, 0.11), ...bell(392, 0.15, 0.11)],
};
export const haptics = { tap: [5], tick: [3], armed: [14], info: [18], caution: [36, 70, 36], warning: [70, 60, 70], critical: [320, 120, 90, 120, 90, 120, 320] };

export const views = {
  status: flight.status, annunciators: flight.annunciators, instruments: flight.instruments, gear: flight.gear,
  mastermode: flight.mastermode, ifcs: flight.ifcs,
  quantum: ship.quantum, power: ship.power, shields: ship.shields, doors: ship.doors, opmode: ship.opmode,
  emergency: ship.emergency, perf: ship.perf,
  countermeasures: misc.countermeasures, weapons: misc.weapons, vitals: misc.vitals, location: misc.location,
  contract: misc.contract, wallet: misc.wallet,
  actions: misc.tiles, emotes: misc.tiles, comms: misc.tiles, targeting: misc.tiles,
  mining: misc.tool, salvage: misc.tool, scanning: misc.tool,
};

const WEIGHT = { s: 1, m: 2, l: 3, xl: 4 };
// sheets whose content composes into extra height; the rest keep their natural height
const ELASTIC = new Set(["instruments", "quantum", "shields", "vitals", "gear", "status", "power", "mining", "salvage", "scanning", "emotes", "opmode", "contract", "location", "emergency"]);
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
  const { h, t, setText, setData, setAttr, setStyle } = api;
  const html = document.documentElement;
  // the evening paper follows the deck's night-dim setting
  const evening = () => { if ((api.settings.get("dim") || 0) > 0) html.dataset.soEve = "1"; else delete html.dataset.soEve; };
  evening();
  const unEve = api.settings.on("dim", evening);

  // ---- the margin: where am I, what follows, the notes ----
  const linkDot = h("i", { class: "lk-dot" }), linkTxt = h("span", { class: "lk-txt" });
  const link = h("div", { class: "so-link" }, linkDot, linkTxt);
  const settingsBtn = h("button", { class: "so-gear", type: "button", "aria-label": t("settings") }, api.icon("settings", "so-gi"));
  settingsBtn.addEventListener("click", () => api.openSettings());
  const index = h("span", { class: "so-index" });
  const titleIn = h("span", { class: "tt-in" });
  const title = h("h1", { class: "so-title" }, titleIn);
  const crit = h("p", { class: "so-crit", role: "alert" });
  const follow = h("button", { class: "so-follow", type: "button" });
  follow.addEventListener("click", () => {
    const sug = api.stations.suggested, cur = api.stations.current;
    if (!api.settings.get("follow")) api.settings.set("follow", true);
    else if (sug && cur && sug !== cur.id) api.stations.select(sug, false);
  });
  const shipName = h("b", { class: "so-ship" }), crumb = h("span", { class: "so-crumb" });
  const chips = h("div", { class: "so-chips" });
  const chArm = h("span", { class: "so-chip", data: { tone: "ok" } }), chCrime = h("span", { class: "so-chip", data: { tone: "danger" } }), chFocus = h("span", { class: "so-chip", data: { tone: "caution" } });
  chips.append(chFocus, chArm, chCrime);
  const hint = h("p", { class: "so-hint" });
  const notes = h("div", { class: "so-notes", "aria-live": "assertive" });
  const foot = h("div", { class: "so-sfoot" }, settingsBtn);
  if (api.demo) foot.append(demoControl(api));
  const side = h("aside", { class: "so-side" },
    h("div", { class: "so-top" }, link, index),
    h("div", { class: "so-head" }, title, crit, follow),
    h("div", { class: "so-where" }, shipName, crumb, chips, hint),
    notes, foot);

  // ---- the segmented navigation that tracks the page ----
  const thumb = h("i", { class: "nv-thumb", "aria-hidden": "true" });
  const segs = new Map();
  const nav = h("nav", { class: "so-nav", role: "tablist" }, thumb);
  for (const st of api.stations.list) {
    const b = h("button", { class: "nv-seg", type: "button", role: "tab", "aria-label": st.name }, h("span", { text: st.shortName }), h("i", { class: "nv-sug" }));
    b.addEventListener("click", () => { api.sound("nav"); api.stations.select(st.id, true); });
    segs.set(st.id, b); nav.append(b);
  }
  const navWrap = h("div", { class: "so-navwrap" }, nav);

  const stage = h("div", { class: "so-stage" });
  const emptyHost = h("div", { class: "so-empty" });
  const main = h("div", { class: "so-main" }, navWrap, h("div", { class: "so-stagewrap" }, stage, emptyHost));
  const app = h("div", { class: "so-app" }, side, main);
  root.append(app);

  // ---- paging: swipes go through api.swipe (they never press); the page follows the finger ----
  let swipeDir = 0, swipeAt = 0, drag = null, changes = 0;
  api.swipe(stage, (d) => { swipeDir = d; swipeAt = performance.now(); api.sound("nav"); api.stations.step(d); });
  stage.addEventListener("pointerdown", (e) => {
    if (drag || e.target.closest("[data-control]") || !pageEl) return;
    drag = { id: e.pointerId, x0: e.clientX, y0: e.clientY, dx: 0, live: false, n: changes };
  });
  stage.addEventListener("pointermove", (e) => {
    if (!drag || e.pointerId !== drag.id) return;
    const dx = e.clientX - drag.x0, dy = e.clientY - drag.y0;
    if (!drag.live && (Math.abs(dx) < 10 || Math.abs(dx) < Math.abs(dy) * 1.4)) return;
    drag.live = true; drag.dx = dx;
    setData(app, "drag", "1");
    setStyle(pageEl, "transform", `translateX(${(dx * 0.42).toFixed(1)}px)`);
    setStyle(titleIn, "transform", `translateX(${(dx * 0.12).toFixed(1)}px)`);
  });
  const endDrag = (e) => {
    if (!drag || e.pointerId !== drag.id) return;
    const d = drag;
    drag = null;
    if (!d.live) return;
    // the swipe handler runs on the same pointerup; if it didn't page, spring back
    setTimeout(() => {
      setData(app, "drag", null);
      if (changes === d.n && pageEl) { setStyle(pageEl, "transform", ""); setStyle(titleIn, "transform", ""); }
    }, 0);
  };
  stage.addEventListener("pointerup", endDrag);
  stage.addEventListener("pointercancel", endDrag);

  function updateNav() {
    const cur = api.stations.current && api.stations.current.id;
    const sug = api.stations.suggested;
    for (const [id, b] of segs) {
      setAttr(b, "aria-selected", String(id === cur));
      setData(b, "sug", id === sug && id !== cur ? "1" : null);
    }
    placeThumb();
    const on = api.settings.get("follow");
    const sugSt = sug && api.stations.list.find((x) => x.id === sug);
    setText(follow, !on ? L(api, "followOff") : api.stations.following ? L(api, "follow")
      : sugSt && sug !== cur ? L(api, "suggest", { name: sugSt.name }) : L(api, "chosen"));
    setData(follow, "s", !on ? "off" : api.stations.following ? "on" : sugSt && sug !== cur ? "sug" : "manual");
    setAttr(follow, "aria-disabled", on && (api.stations.following || !sugSt || sug === cur) ? "true" : null);
  }
  function placeThumb() {
    const cur = api.stations.current && segs.get(api.stations.current.id);
    if (!cur || !cur.offsetWidth) return;
    setStyle(thumb, "width", cur.offsetWidth + "px");
    setStyle(thumb, "transform", `translateX(${cur.offsetLeft}px)`);
    if (nav.scrollWidth > nav.clientWidth + 2) {
      const want = cur.offsetLeft - (nav.clientWidth - cur.offsetWidth) / 2;
      nav.scrollTo({ left: want, behavior: api.reducedMotion() ? "auto" : "smooth" });
    }
  }
  const ro = new ResizeObserver(() => placeThumb());
  ro.observe(nav);
  api.on("station", updateNav);
  api.on("following", updateNav);
  api.on("size", () => requestAnimationFrame(() => { placeThumb(); fitTitle(); }));
  document.fonts && document.fonts.ready.then(() => { placeThumb(); fitTitle(); });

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
    setText(linkTxt, txt + (l.latency != null && state !== "off" && !l.demo ? ` · ${l.latency} ms` : ""));
    setText(shipName, sh ? sh.name || sh.cls || "" : me ? (me.loco === "eva" ? "EVA" : t("scene.onfoot")) : "");
    const path = me && me.loc && Array.isArray(me.loc.path) ? me.loc.path : [];
    setText(crumb, path.join("  ›  "));
    const arm = me && me.loc ? me.loc.armistice : null;
    setText(chArm, arm ? t("loc.armistice") : ""); setData(chArm, "hide", arm ? null : "1");
    const cs = me ? me.crime : 0;
    setText(chCrime, cs > 0 ? `CrimeStat ${cs}` : ""); setData(chCrime, "hide", cs > 0 ? null : "1");
    const noFocus = l.game === "ingame" && l.keys && !l.actions && l.focus === false;
    setText(chFocus, noFocus ? t("link.focus") : ""); setData(chFocus, "hide", noFocus ? null : "1");
    const showHint = l.game === "ingame" && l.telemetry && l.telemetry !== "live" && l.conn === "open";
    setText(hint, showHint ? t("link.telemetryOff") : "");
    setData(hint, "on", showHint ? "1" : null);
    setData(app, "q", sh && sh.q ? sh.q.state : null);
  }
  for (const p of ["link", "deck", "me.loc", "me.crime", "me.loco", "ship.name", "ship.q.state", "ship"]) api.store.on(p, updateStatus);
  updateStatus();
  updateNav();

  // ---- pages ----
  let pageEl = null, current = null;
  // the title shrinks a step at a time until its longest word fits the margin
  const fitTitle = () => {
    // and takes at most two lines; one step smaller is worth it when it saves a line
    const LENS = ["s", "m", "l", "xl"];
    const measure = (len) => {
      setData(title, "len", len);
      return { fits: titleIn.scrollWidth <= title.clientWidth + 1, lines: Math.round(titleIn.offsetHeight / (parseFloat(getComputedStyle(title).fontSize) * 1.08)) };
    };
    let pick = "xl";
    for (let i = 0; i < LENS.length; i++) {
      const a = measure(LENS[i]);
      if (!a.fits || a.lines > 2) continue;
      pick = LENS[i];
      if (a.lines > 1 && LENS[i + 1]) { const b = measure(LENS[i + 1]); if (b.fits && b.lines === 1) pick = LENS[i + 1]; }
      break;
    }
    setData(title, "len", pick);
  };
  // Columns keep their groups, but when one runs past the screen its least important widget
  // moves to a column with room, so a tablet shows the whole station without scrolling.
  // Spare height goes to the sheets that compose into it; a column without one lets its largest grow.
  function grow(page, fits) {
    for (const col of page.children) {
      if (!fits) { for (const x of col.children) x.style.flexGrow = "0"; continue; }
      const kids = [...col.children];
      const el = kids.filter((x) => ELASTIC.has(x.__kind));
      const pick = el.length ? el : [kids.reduce((a, b) => ((b.__w || 2) > (a.__w || 2) ? b : a), kids[0])];
      for (const x of kids) x.style.flexGrow = pick.includes(x) ? String(x.__w || 2) : "0";
    }
  }
  function balance(page) {
    const cols = [...page.children];
    if (cols.length < 2) return true;
    page.dataset.measure = "1";
    const cs = getComputedStyle(page);
    const room = stage.clientHeight - parseFloat(cs.paddingTop) - parseFloat(cs.paddingBottom);
    const gap = parseFloat(getComputedStyle(cols[0]).rowGap) || 0;
    const tall = (col) => { const k = [...col.children]; return k.reduce((a, el) => a + el.offsetHeight, 0) + gap * Math.max(0, k.length - 1); };
    for (let guard = 0; guard < 8; guard++) {
      const hs = cols.map(tall);
      const over = hs.findIndex((x) => x > room + 1);
      if (over < 0) { delete page.dataset.measure; return true; }
      const kids = [...cols[over].children];
      if (kids.length < 2) break;
      const order = kids.map((el, i) => ({ el, i })).sort((a, b) => (b.el.__prio || 2) - (a.el.__prio || 2) || b.i - a.i);
      let moved = false;
      for (const { el } of order) {
        const hEl = el.offsetHeight;
        let best = -1;
        for (let j = 0; j < cols.length; j++) if (j !== over && hs[j] + gap + hEl <= room && (best < 0 || hs[j] < hs[best])) best = j;
        if (best >= 0) { if (best < over) cols[best].append(el); else cols[best].prepend(el); moved = true; break; }
      }
      if (!moved) break;
    }
    const fits = cols.every((c) => tall(c) <= room + 1);
    delete page.dataset.measure;
    return fits;
  }
  return {
    app, notes, crit, title,
    showStation(station, items) {
      const n = columnCount(api.size);
      const list = api.stations.list;
      const idx = list.findIndex((x) => x.id === station.id);
      setText(index, `${String(idx + 1).padStart(2, "0")} / ${String(list.length).padStart(2, "0")}`);
      setText(titleIn, station.name); fitTitle();
      setData(app, "station", station.id);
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
      const page = h("div", { class: "so-page", data: { n: String(n) } });
      for (const colGroups of partition(groups, n)) {
        const wide = colGroups.some((g) => g.wide);
        const col = h("div", { class: "so-col", style: { flexGrow: wide && n > 1 ? "1.4" : "1" } });
        for (const g of colGroups) for (const it of g.items) { it.el.__prio = it.spec.prio || 2; it.el.__w = WEIGHT[it.spec.size] || 2; it.el.__kind = it.spec.kind; col.append(it.el); }
        page.append(col);
      }
      // a new station slides in; the title moves a shorter way (parallax)
      const old = pageEl;
      const fresh = current !== station.id;
      pageEl = page;
      changes++;
      if (old && fresh && !api.reducedMotion()) {
        const oi = list.findIndex((x) => x.id === current);
        const d = performance.now() - swipeAt < 600 && swipeDir ? swipeDir : idx >= oi ? 1 : -1;
        setStyle(page, "--d", String(d)); setStyle(old, "--d", String(d));
        old.classList.add("is-out"); page.classList.add("is-in");
        title.classList.remove("t-in"); void title.offsetWidth; setStyle(title, "--d", String(d)); title.classList.add("t-in");
        setStyle(titleIn, "transform", "");
        stage.append(page);
        setTimeout(() => old.remove(), 520);
        setTimeout(() => page.classList.remove("is-in"), 560);
        stage.scrollTop = 0;
      } else {
        if (old) old.remove();
        stage.append(page);
        if (fresh) stage.scrollTop = 0;
      }
      swipeDir = 0;
      current = station.id;
      grow(page, balance(page));
      if (document.fonts && document.fonts.status !== "loaded") document.fonts.ready.then(() => { if (pageEl === page) grow(page, balance(page)); });
      updateNav();
    },
    showEmpty(kind) {
      emptyHost.textContent = "";
      setData(main, "empty", kind || null);
      if (kind) emptyHost.append(emptyCard(api, kind));
    },
    destroy() { unEve(); ro.disconnect(); delete html.dataset.soEve; app.remove(); },
  };
}

function emptyCard(api, kind) {
  const { h, t } = api;
  const words = { waiting: ["empty.waiting", "empty.waitingSub"], noship: ["empty.noship", "empty.noshipSub"], dead: ["empty.dead", "empty.deadSub"] }[kind];
  if (!words) return h("div");
  const el = h("div", { class: "so-emptycard", data: { kind } }, h("span", { class: "so-cap", text: L(api, "stays") }), h("h2", { text: sentence(api, t(words[0])) }), h("p", { text: t(words[1]) }));
  if (kind === "noship") {
    const go = h("button", { class: "so-go", type: "button", text: t("empty.goFoot") });
    go.addEventListener("click", () => api.stations.select("foot"));
    el.append(go);
  }
  return el;
}

function demoControl(api) {
  const { h, t, setText, setData } = api;
  const label = h("span", { class: "dm-scene" });
  const btn = h("button", { class: "dm-btn", type: "button" }, h("b", { text: t("demo") }), label);
  const menu = h("div", { class: "dm-menu", role: "menu" });
  const play = h("button", { class: "dm-item dm-play", type: "button" });
  menu.append(play);
  for (const id of api.demo.scenes) {
    const it = h("button", { class: "dm-item", type: "button", role: "menuitem", text: t("scene." + id), data: { id } });
    it.addEventListener("click", () => { api.demo.jump(id); menu.classList.remove("on"); });
    menu.append(it);
  }
  play.addEventListener("click", () => api.demo.setPlaying(!api.demo.playing));
  btn.addEventListener("click", () => menu.classList.toggle("on"));
  const wrap = h("div", { class: "dm" }, btn, menu);
  const outside = (e) => { if (!wrap.contains(e.target)) menu.classList.remove("on"); };
  document.addEventListener("pointerdown", outside);
  const upd = () => {
    setText(label, t("scene." + api.demo.scene));
    setText(play, t(api.demo.playing ? "demo.pause" : "demo.play"));
    for (const it of menu.querySelectorAll("[data-id]")) setData(it, "cur", it.dataset.id === api.demo.scene ? "1" : null);
  };
  api.demo.onScene(upd);
  upd();
  return wrap;
}

// ---- notifications: calm cards in the margin; critical ones change the room ----
export function presentAlerts(api, shell) {
  const { h, t, setData, setText, setStyle, setAttr } = api;
  const cards = new Map(), now = new Map(); // id → card; id → the alert as last listed
  let repeat = 0, critId = null;
  const MAX = () => (api.size.cls === "phone" ? 2 : 4);

  function card(a) {
    const x = h("button", { class: "nt-x", type: "button", "aria-label": t("ack") }, api.icon("close", "nt-xi"));
    x.addEventListener("click", () => leave(a.id, 1));
    const el = h("div", { class: "so-note", role: "alert", data: { sev: a.sev } },
      h("i", { class: "nt-rule" }), h("span", { class: "nt-sev", text: t("sev." + a.sev) }), h("b", { class: "nt-txt" }), h("span", { class: "nt-more" }), x);
    // swipe the card away to dismiss it (a latched one is silenced and stays); nothing is pressed
    let g = null;
    el.addEventListener("pointerdown", (e) => { if (e.target.closest(".nt-x")) return; g = { id: e.pointerId, x0: e.clientX, y0: e.clientY, dx: 0, t0: performance.now() }; });
    el.addEventListener("pointermove", (e) => {
      if (!g || e.pointerId !== g.id) return;
      g.dx = e.clientX - g.x0;
      if (Math.abs(g.dx) < 6 && !el.dataset.drag) return;
      if (!el.dataset.drag) { try { el.setPointerCapture(e.pointerId); } catch { /* synthetic */ } }
      setData(el, "drag", "1");
      setStyle(el, "transform", `translateX(${g.dx.toFixed(1)}px)`);
      setStyle(el, "opacity", String(Math.max(0.15, 1 - Math.abs(g.dx) / (el.offsetWidth * 0.9)).toFixed(2)));
    });
    const up = (e) => {
      if (!g || e.pointerId !== g.id) return;
      const v = g.dx / Math.max(1, performance.now() - g.t0);
      const away = Math.abs(g.dx) > el.offsetWidth * 0.35 || (Math.abs(g.dx) > 40 && Math.abs(v) > 0.6);
      const dir = g.dx < 0 ? -1 : 1;
      g = null;
      setData(el, "drag", null);
      if (away) leave(a.id, dir);
      else { setStyle(el, "transform", ""); setStyle(el, "opacity", ""); }
    };
    el.addEventListener("pointerup", up);
    el.addEventListener("pointercancel", up);
    return el;
  }
  // Dismissing a momentary alert sends the card off; a latched one can't go while its condition
  // holds, so it is silenced: the card springs back and stays, quiet, marked as silenced.
  function leave(id, dir) {
    const el = cards.get(id), a = now.get(id);
    if (a && a.latched) {
      if (el) { setStyle(el, "transform", ""); setStyle(el, "opacity", ""); }
      api.alerts.silence(id);
      return;
    }
    if (el) { setStyle(el, "--out", String(dir)); setStyle(el, "transform", ""); el.classList.add("out"); }
    api.alerts.ack(id);
  }

  function render(list) {
    now.clear();
    for (const a of list) now.set(a.id, a);
    const critical = list.find((a) => a.sev === "critical") || null;
    const rest = list.filter((a) => a !== critical);
    const shown = rest.slice(0, MAX());
    const keep = new Set(shown.map((a) => a.id));
    for (const [id, el] of cards) if (!keep.has(id)) { el.classList.add("out"); setTimeout(() => el.remove(), 380); cards.delete(id); }
    shown.forEach((a, i) => {
      let el = cards.get(a.id);
      if (!el) { el = card(a); cards.set(a.id, el); el.classList.add("in"); setTimeout(() => el.classList.remove("in"), 700); }
      setText(el.querySelector(".nt-txt"), sentence(api, a.label || a.text));
      setText(el.querySelector(".nt-sev"), t("sev." + a.sev) + (a.silenced ? ` · ${L(api, "silenced")}` : ""));
      setData(el, "sev", a.sev);
      setData(el, "quiet", a.silenced ? "1" : null);
      setData(el.querySelector(".nt-x"), "hide", a.latched && a.silenced ? "1" : null);
      setText(el.querySelector(".nt-more"), i === shown.length - 1 && rest.length > shown.length ? `+${rest.length - shown.length}` : "");
      const live = [...shell.notes.children].filter((c) => !c.classList.contains("out"));
      if (live[i] !== el) shell.notes.insertBefore(el, live[i] || null);
    });
    // critical: the room turns; the alert becomes one clear sentence where the title was
    setData(shell.app, "crit", critical ? "1" : null);
    setText(shell.crit, critical ? sentence(api, critical.label || critical.text) : "");
    critId = critical ? critical.id : null;
    setData(shell.crit, "quiet", critical && critical.silenced ? "1" : null);
    setAttr(shell.crit, "title", critical ? (critical.latched ? (critical.silenced ? L(api, "silenced") : t("ack")) : t("ack")) : null);
    setData(shell.app, "alert", list.length ? list[0].sev : null);
    if (!critical || critical.silenced) { clearInterval(repeat); repeat = 0; }
  }
  // tapping the sentence dismisses the critical alert here (a latched one is silenced and stays)
  shell.crit.addEventListener("click", () => { if (critId) api.alerts.ack(critId); });
  api.alerts.on("change", render);
  api.alerts.on("raise", (a) => {
    const pref = api.alerts.pref(a.sev);
    if (pref.sound) api.sound(a.sev);
    if (pref.vibrate) api.haptic(a.sev);
    if (a.sev === "critical" && pref.sound && !repeat) {
      let n = 0;
      repeat = setInterval(() => {
        if (!api.alerts.list().some((x) => x.sev === "critical" && !x.silenced) || ++n > 2) { clearInterval(repeat); repeat = 0; return; }
        api.sound("critical");
      }, 4200);
    }
  });
  render(api.alerts.list());
  return { destroy() { clearInterval(repeat); } };
}

// ---- the room: the paper, the red wash and the vignette of a critical alert, the light of quantum travel ----
export function ambient(api, root) {
  const { h, setData } = api;
  const wash = h("div", { class: "so-wash", "aria-hidden": "true" });
  const vig = h("div", { class: "so-vig", "aria-hidden": "true" });
  root.prepend(wash);
  root.append(vig);
  const upd = (list) => {
    const crit = list.filter((a) => a.sev === "critical");
    setData(wash, "on", crit.length ? "1" : null);
    setData(vig, "on", crit.length ? "1" : null);
    // it breathes only while a critical alert is loud; silenced (or calm alerts, in CSS) it holds still
    setData(vig, "loud", crit.some((a) => !a.silenced) ? "1" : null);
  };
  api.alerts.on("change", upd);
  upd(api.alerts.list());
  const q = () => setData(wash, "q", (api.store.get("ship.q.state") || null) === "travel" ? "1" : null);
  api.store.on("ship.q.state", q); q();
  return { destroy() { wash.remove(); vig.remove(); } };
}
