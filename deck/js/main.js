// Start-up: settings and language, then either the demo (no core here, or ?demo) or the
// connection to the core (pairing first if this device has no token), then the theme.
//
// Links may set things for this visit only, never saved: ?theme=<id> ?lang=<en|es|fr|de>
// ?station=<id> (which also stops following the game, so the station stays), for demos, tests
// and screenshots. ?preview is a theme card's live mini deck: the demo, silent, saving
// nothing. ?coach shows the first-run tour again.
import { fetchJSON, DATA, kv } from "./core/util.js";
import { createSettings } from "./core/settings.js";
import { initI18n, setLang, t, LANGS } from "./core/i18n.js";
import { createStore } from "./core/store.js";
import { createActions } from "./core/actions.js";
import { createAlerts } from "./core/alerts.js";
import { createStations } from "./core/stations.js";
import { createSound } from "./core/sound.js";
import { createHaptics } from "./core/haptics.js";
import { createWake } from "./core/wake.js";
import { loadIcons } from "./core/icons.js";
import { loadTheme, listThemes } from "./core/theme.js";
import { currentGesture } from "./core/input.js";
import { connect, coreHere, pairWithCode, tokenForHere } from "./core/conn.js";
import { createDeck } from "./deck.js";
import { showPairing, showSplash, showLinkOverlay } from "./screens/pair.js";

const params = new URLSearchParams(location.search);
const preview = params.has("preview");
if (preview) kv.readonly = true;
const root = document.getElementById("deck");
const settings = createSettings();
if (preview) for (const [k, v] of [["sounds", false], ["haptics", false], ["wake", false], ["follow", false], ["reduce", true]]) settings.override(k, v);
if (params.get("lang") && LANGS.includes(params.get("lang"))) settings.override("lang", params.get("lang"));
if (params.has("station")) settings.override("follow", false);
if (params.has("calm")) settings.override("calm", true);
if (params.has("large")) settings.override("large", true);

function applyLook() {
  const html = document.documentElement;
  // the size class for the screens before the deck (the deck keeps it current after that)
  if (!html.dataset.size) { html.dataset.size = Math.min(innerWidth, innerHeight) < 600 ? "phone" : "tablet"; html.dataset.orient = innerWidth >= innerHeight ? "landscape" : "portrait"; }
  html.classList.toggle("large-text", !!settings.get("large"));
  html.style.setProperty("--scale", settings.get("large") ? "1.125" : "1");
  html.classList.toggle("left-handed", !!settings.get("left"));
  html.classList.toggle("calm-alerts", !!settings.get("calm"));
  html.classList.toggle("reduce-motion", !!settings.get("reduce"));
  html.classList.toggle("preview", preview);
  html.style.setProperty("--night", String(settings.get("dim") || 0));
}
applyLook();
for (const k of ["large", "left", "dim", "calm", "reduce"]) settings.on(k, applyLook);

async function start() {
  await initI18n("", settings.get("lang"));
  const iconsReady = loadIcons();

  // Data first: once the socket opens, messages arrive at once.
  const [catalog, stationsJson] = await Promise.all([
    fetchJSON(DATA + "actions.json").then((j) => j || fetchJSON("fixtures/actions.json")),
    fetchJSON(DATA + "stations.json"),
    iconsReady,
  ]);
  const store = createStore();
  const sound = createSound(settings);
  const haptics = createHaptics(settings);
  let conn = null;
  const send = (m) => (conn ? conn.send(m) : false);
  // A press's default feedback; a control bound with {sound: false | "name", haptic: …} changes
  // it (its theme plays its own), and a theme's palette can silence `tap` for all controls.
  const cue = (opt, dflt) => (opt === false ? null : typeof opt === "string" ? opt : dflt);
  const actions = createActions({
    send, store,
    feedback(kind) {
      const g = currentGesture() || {};
      if (kind === "press") { const hp = cue(g.haptic, "tap"), sn = cue(g.sound, "tap"); hp && haptics.play(hp); sn && sound.play(sn); }
      else if (kind === "refused") { haptics.play("refused"); sound.play("refused"); }
    },
  });
  const alerts = createAlerts({ settings, send });
  const stations = createStations({ store, settings, send });
  actions.load(catalog || []);
  stations.load(stationsJson || { stations: [] });
  const wantStation = params.get("station");
  if (wantStation) stations.select(wantStation, true, { save: false });

  // Which way in: the demo, a QR pairing code, a stored token, or pairing.
  const wantDemo = preview || params.has("demo") || !(await coreHere());
  if (wantDemo) {
    // the demo is loaded only when it runs, so a live deck never downloads it
    const [rules, { createDemoCore }] = await Promise.all([fetchJSON(DATA + "alerts.json"), import("./core/demo.js")]);
    conn = createDemoCore({ rules: (rules && rules.rules) || [], catalog: catalog || [] });
  } else {
    const code = params.get("pair");
    if (code) {
      showSplash(root, t("pair.pairing"));
      try { await pairWithCode(code); } catch { history.replaceState(null, "", location.pathname); showPairing(root, { error: t("pair.codeBad") }); return; }
      history.replaceState(null, "", location.pathname);
    }
    const token = await tokenForHere();
    if (!token) { showPairing(root, {}); return; }
    showSplash(root, t("link.connecting"));
    conn = connect({ token });
  }
  if (!preview) createWake(settings);

  // The core was updated since this page loaded (its hello names another build of the deck's
  // files): load the page again, once per build, so the deck, its themes and its data match.
  function newBuild(build) {
    if (!build) return false;
    const was = kv.get("build", null);
    kv.set("build", build);
    if (!was || was === build) return false;
    let tried = null;
    try { tried = sessionStorage.getItem("spoolup.reloadedFor"); } catch { /* private mode */ }
    if (tried === build) return false;
    try { sessionStorage.setItem("spoolup.reloadedFor", build); } catch { /* private mode */ }
    console.info("SpoolUp was updated: reloading the deck");
    location.reload();
    return true;
  }

  // Messages from the core (or the demo)
  conn.on("msg", (m) => {
    switch (m.t) {
      case "hello":
        store.patch({ "deck.pc": m.pc || null, "deck.core": m.core || null });
        if (m.v > 3) console.warn(`SpoolUp core speaks protocol ${m.v}; this deck knows 3.`);
        if (!wantDemo && newBuild(m.build)) return;
        break;
      case "catalog":
        if (m.actions) actions.load(m.actions);
        if (m.stations) stations.load({ ...(stationsJson || {}), stations: m.stations, ...(m.quickbar ? { quickbar: m.quickbar } : {}), ...(m.shortcuts ? { shortcuts: m.shortcuts } : {}) });
        break;
      case "snap": {
        const keepDeck = store.get("deck");
        store.snap({ ...(m.s || {}), deck: keepDeck });
        alerts.reset(m.alerts || []);
        break;
      }
      case "p": store.patch(m.d || {}); break;
      case "ack": actions.onAck(m); break;
      case "alert": if (m.a) alerts.set(m.a); break;
      case "released": actions.released(m.id); break;
      default: break;
    }
  });
  let overlay = null;
  conn.on("status", (st) => {
    const was = store.get("deck.link");
    store.patch({ "deck.link": st.state, "deck.latency": st.latency ?? null });
    if (st.state === "lost" && was !== "lost") {
      // Nothing we show is live any more: let go of holds, and keep the last values only as
      // stale (live readouts draw as unknown) until a fresh snap replaces them.
      actions.releaseAll();
      if (store.get("link.telemetry") === "live") store.patch({ "link.telemetry": "stale" });
    }
    if (st.state === "auth") { conn.close(); showPairing(root, { error: t("pair.revoked") }); return; }
    if (!preview) overlay = showLinkOverlay(overlay, st.state === "lost" ? "lost" : null);
  });
  if (wantDemo) conn.send({ t: "hello", kind: "deck", name: "demo", v: 3, catalog: false });

  // Theme
  let deck = null;
  const themes = await listThemes();
  const known = (id) => !!themes.find((x) => x.id === id);
  if (params.get("theme") && known(params.get("theme"))) settings.override("theme", params.get("theme"));
  async function mount(id) {
    let theme;
    // a saved theme that is gone (removed in an update) falls back, and the setting with it
    if (!known(id)) { id = "meridian"; if (!params.get("theme") && settings.get("theme") !== id && !deck) settings.set("theme", id); }
    try { theme = await loadTheme(id); } catch (e) { console.error(e); id = "meridian"; theme = await loadTheme(id); }
    if (deck) deck.destroy();
    root.textContent = "";
    deck = createDeck({ root, theme, themeId: id, store, settings, actions, alerts, stations, sound, haptics, conn, demo: conn.demo || null });
    deck.api.themes = themes;
    window.__deck = { store, actions, alerts, stations, settings, deck, demo: conn.demo || null };
  }
  await mount(settings.get("theme"));
  settings.on("theme", (id) => mount(id));
  settings.on("lang", (l) => { setLang(l); stations.relabel(); mount(settings.get("theme")); });
  document.documentElement.classList.add("ready");

  // The first-run tour: once, on a deck that is paired (or when asked for with ?coach).
  if (!preview && (params.has("coach") || (!wantDemo && !kv.get("coached", false)))) {
    const { showCoach } = await import("./screens/coach.js");
    showCoach({ settings, themes, api: () => deck.api, done: () => kv.set("coached", true) });
  }
}

start().catch((e) => { console.error(e); root.textContent = "SpoolUp could not start: " + e.message; });
