// The deck: builds the theme API, mounts the theme's shell, and renders the current station's
// widgets (a model per widget, a view from the theme or the base views). Theme-independent.
import { h, s, setText, setAttr, setData, setStyle, toggle, clamp, smooth, arcPath, polar, isNum, emitter, reducedMotion, calm } from "./core/util.js";
import { bindPress, bindSwipe } from "./core/input.js";
import { t, tr, tns, getLang } from "./core/i18n.js";
import * as fmt from "./core/format.js";
import { icon } from "./core/icons.js";
import { createModel, pickTab } from "./widgets/index.js";
import { baseView, emptyState, actionButton } from "./base-views/index.js";
import { lamp } from "./widgets/index.js";
import { openSettings } from "./screens/settings.js";

export function createDeck({ root, theme, themeId, store, settings, actions, alerts, stations, sound, haptics, conn, demo }) {
  const ev = emitter();
  const shellScope = [];
  let scope = shellScope;
  const keep = (un) => { scope.push(un); return un; };

  // ---- size classes ----
  const sizeOf = () => {
    const w = innerWidth, hgt = innerHeight;
    return { cls: Math.min(w, hgt) < 600 ? "phone" : "tablet", orient: w >= hgt ? "landscape" : "portrait", w, h: hgt };
  };
  let size = sizeOf();
  const applySize = () => {
    const html = document.documentElement;
    html.dataset.size = size.cls; html.dataset.orient = size.orient;
  };
  applySize();

  // ---- the API every theme codes against (documented in deck/README.md) ----
  const api = {
    version: 1,
    store: { get: store.get, on: (p, fn) => keep(store.on(p, fn)) },
    settings: { ...settings, on: (k, fn) => keep(settings.on(k, fn)) },
    stations,
    alerts: { list: alerts.list, top: alerts.top, loud: alerts.loud, ack: alerts.ack, silence: alerts.silence, pref: alerts.pref, on: (e, fn) => keep(alerts.on(e, fn)) },
    link: () => ({ ...(store.get("link") || {}), conn: store.get("deck.link") || "connecting", latency: store.get("deck.latency") ?? null, pc: store.get("deck.pc") || null, demo: !!demo }),
    press: (id, ph) => actions.press(id, ph),
    hold: (id) => actions.hold(id),
    commit: (id) => actions.commit(id),
    action: (id) => actions.get(id),
    actionState: (id) => actions.state(id),
    label: (id) => actions.label(id),
    bind(el, opts) { const hd = bindPress(el, opts); keep(hd.unbind); return hd; },
    swipe: (el, fn) => keep(bindSwipe(el, fn)),
    onAck(id, fn) {
      if (typeof id === "function") return keep(actions.on("ack", id));
      return keep(actions.on("ack", (r) => { if (r.id === id) fn(r); }));
    },
    sound: (name) => sound.play(name),
    haptic: (kind) => haptics.play(kind),
    t, tr, fmt, lang: getLang,
    /** The theme's own string (theme `strings` export), else the deck's key of that name. */
    tt: (key, args) => tns(themeId, key, args),
    icon: (name, cls) => icon(name, cls),
    h, s, setText, setAttr, setData, setStyle, toggle, clamp, smooth, arcPath, polar, isNum, reducedMotion, calm,
    lamp,
    get size() { return size; },
    on: ev.on,
    /** Render a widget kind for a model with the theme's view or the base view. */
    view(model) { return renderView(model); },
    baseView: (model) => baseView(model, api),
    actionButton: (model, key, opts) => actionButton(api, model, key, opts),
    emptyState: (kind) => emptyState(kind, api),
    openSettings: () => openSettings({ api, settings, themes: api.themes, demo }),
    demo: demo || null,
    themes: [],
    /** A model of any kind, made now and dropped with the station (or the shell, if made there). */
    subModel(kind, spec = {}) { const m = createModel(kind, { kind, ...spec }, { store, actions }); keep(() => m.destroy()); return m; },
    /** Runs fn with its subscriptions and bindings kept apart: returns [result, dispose()] (a popover). */
    scoped(fn) { const mine = [], prev = scope; scope = mine; try { return [fn(), () => { for (const un of mine.splice(0)) un(); }]; } finally { scope = prev; } },
    /** Pick a WORK tab by hand: navigation only, it presses nothing. */
    pickTab: (model, tab) => pickTab(model, tab),
    /** The quick bar and status strip models, for the shell (the same all session). */
    chrome: null,
    /**
     * A warning lamp's shortcut (stations.json `shortcuts`): show the station that deals with
     * it and briefly highlight its sections. Navigation only: it never presses anything.
     */
    goto(lampKey) {
      const sc = stations.shortcuts[lampKey];
      if (!sc) return false;
      const target = stations.resolve(sc.station);
      if (!target) return false;
      ev.emit("goto", { key: lampKey, ...sc });
      wanted = sc.kinds || [];
      if (stations.current && stations.current.id === target.id) highlight();
      else stations.select(target.id, true);
      return true;
    },
  };
  let wanted = null;

  function renderView(model) {
    const fn = theme.views && theme.views[model.kind];
    try { if (fn) return fn(model, api); } catch (e) { console.error(`theme view ${model.kind}`, e); }
    return baseView(model, api);
  }

  // ---- the quick bar and the status strip: one model each for the whole session ----
  api.chrome = {
    quick: createModel("quickbar", { kind: "quickbar", ...stations.quickbar }, { store, actions }),
    strip: createModel("strip", { kind: "strip" }, { store, actions }),
  };
  shellScope.push(() => { api.chrome.quick.destroy(); api.chrome.strip.destroy(); });

  // ---- the shell, alerts, ambient ----
  const shell = theme.mountShell(root, api);
  theme.sounds && sound.setPalette(theme.sounds);
  theme.haptics && haptics.setPalette(theme.haptics);
  const presenter = theme.presentAlerts ? theme.presentAlerts(api, shell) : null;
  const ambient = theme.ambient ? theme.ambient(api, root) : null;

  // ---- stations ----
  // A widget whose model says the ship hasn't the thing (no quantum drive, no shields) is left
  // out; when that changes (another ship), the station is drawn again.
  let models = [], widgetScope = [], shown = null, emptyKind = null, items = [], absentSig = "", redraw = 0;
  function render() {
    const st = stations.current;
    for (const un of widgetScope) un();
    for (const m of models) m.destroy();
    models = []; widgetScope = []; items = [];
    if (!st) return;
    scope = widgetScope;
    const all = (st.widgets || []).map((spec) => ({ spec, model: createModel(spec.kind, spec, { store, actions }) }));
    models = all.map((x) => x.model);
    absentSig = models.map((m) => (m.absent ? 1 : 0)).join("");
    for (const { spec, model } of all) {
      if (model.absent) continue;
      let el;
      try { el = renderView(model); } catch (e) { console.error(e); el = baseView(model, api); }
      el.dataset.kind = el.dataset.kind || spec.kind;
      items.push({ spec, model, el });
    }
    for (const m of models) widgetScope.push(m.on(() => {
      if (models.map((x) => (x.absent ? 1 : 0)).join("") === absentSig) return;
      clearTimeout(redraw); redraw = setTimeout(render, 250);
    }));
    scope = shellScope;
    shown = st.id;
    shell.showStation(st, items);
    updateEmpty(true);
    if (wanted) requestAnimationFrame(highlight);
  }
  // the sections a lamp shortcut asked for: in view, and lit briefly
  function highlight() {
    const kinds = wanted || [];
    wanted = null;
    const els = items.filter((it) => kinds.includes(it.spec.kind)).map((it) => it.el);
    if (!els.length) return;
    if (shell.highlight) { shell.highlight(els); return; }
    els[0].scrollIntoView && els[0].scrollIntoView({ block: "nearest", behavior: reducedMotion() ? "auto" : "smooth" });
    for (const el of els) { el.classList.remove("su-hl"); void el.offsetWidth; el.classList.add("su-hl"); clearTimeout(el.__hl); el.__hl = setTimeout(() => el.classList.remove("su-hl"), 1900); }
  }
  // Station-level empty states
  function updateEmpty(force) {
    const link = store.get("link") || {};
    const me = store.get("me"), ship = store.get("ship");
    let k = null;
    if (link.game && link.game !== "ingame") k = "waiting";
    else if (me && me.dead) k = "dead";
    else if (link.telemetry === "live" && me && !ship && shown && shown !== "foot" && me.role !== "gunner") k = "noship";
    if (k === emptyKind && !force) return;
    emptyKind = k;
    shell.showEmpty && shell.showEmpty(k, k ? emptyState(k, api) : null);
  }
  for (const p of ["link", "me.dead", "ship"]) store.on(p, () => updateEmpty(false));

  stations.on("change", () => { render(); ev.emit("station", stations.current); });
  stations.on("suggested", () => ev.emit("following"));
  settings.on("follow", () => ev.emit("following"));

  let resizeTimer = 0;
  addEventListener("resize", () => {
    clearTimeout(resizeTimer);
    resizeTimer = setTimeout(() => {
      const next = sizeOf();
      const classChanged = next.cls !== size.cls || next.orient !== size.orient;
      size = next; applySize();
      ev.emit("size", size);
      if (classChanged) render();
    }, 120);
  });

  render();
  return {
    api, render, highlight: () => highlight(),
    destroy() {
      for (const un of widgetScope) un();
      for (const m of models) m.destroy();
      for (const un of shellScope) un();
      presenter && presenter.destroy && presenter.destroy();
      ambient && ambient.destroy && ambient.destroy();
      shell.destroy && shell.destroy();
      root.textContent = "";
    },
  };
}
