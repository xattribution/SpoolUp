// Start-up: settings and language, then either the demo (no core here, or ?demo) or the
// connection to the core (pairing first if this device has no token), then the theme.
import { fetchJSON, DATA } from "./core/util.js";
import { createSettings } from "./core/settings.js";
import { initI18n, setLang, t } from "./core/i18n.js";
import { createStore } from "./core/store.js";
import { createActions } from "./core/actions.js";
import { createAlerts } from "./core/alerts.js";
import { createStations } from "./core/stations.js";
import { createSound } from "./core/sound.js";
import { createHaptics } from "./core/haptics.js";
import { createWake } from "./core/wake.js";
import { loadIcons } from "./core/icons.js";
import { loadTheme, listThemes } from "./core/theme.js";
import { connect, coreHere, pairWithCode, tokenForHere } from "./core/conn.js";
import { createDeck } from "./deck.js";
import { showPairing, showSplash, showLinkOverlay } from "./screens/pair.js";

const params = new URLSearchParams(location.search);
const root = document.getElementById("deck");
const settings = createSettings();

function applyLook() {
  const html = document.documentElement;
  html.classList.toggle("large-text", !!settings.get("large"));
  html.classList.toggle("left-handed", !!settings.get("left"));
  html.style.setProperty("--night", String(settings.get("dim") || 0));
}
applyLook();
for (const k of ["large", "left", "dim"]) settings.on(k, applyLook);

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
  const actions = createActions({
    send, store,
    feedback(kind) { if (kind === "press") { haptics.play("tap"); sound.play("tap"); } else if (kind === "refused") { haptics.play("refused"); sound.play("refused"); } },
  });
  const alerts = createAlerts({ settings, send });
  const stations = createStations({ store, settings, send });
  actions.load(catalog || []);
  stations.load(stationsJson || { stations: [] });

  // Which way in: the demo, a QR pairing code, a stored token, or pairing.
  const wantDemo = params.has("demo") || !(await coreHere());
  if (wantDemo) {
    // the demo is loaded only when it runs, so a live deck never downloads it
    const [rules, { createDemoCore }] = await Promise.all([fetchJSON(DATA + "alerts.json"), import("./core/demo.js")]);
    conn = createDemoCore({ rules: (rules && rules.rules) || [] });
  } else {
    const code = params.get("pair");
    if (code) {
      showSplash(root, t("pair.pairing"));
      try { await pairWithCode(code); } catch { history.replaceState(null, "", location.pathname); showPairing(root, { error: t("pair.codeBad") }); return; }
      history.replaceState(null, "", location.pathname);
    }
    const token = tokenForHere();
    if (!token) { showPairing(root, {}); return; }
    showSplash(root, t("link.connecting"));
    conn = connect({ token });
  }
  createWake(settings);

  // Messages from the core (or the demo)
  conn.on("msg", (m) => {
    switch (m.t) {
      case "hello":
        store.patch({ "deck.pc": m.pc || null, "deck.core": m.core || null });
        if (m.v > 3) console.warn(`SpoolUp core speaks protocol ${m.v}; this deck knows 3.`);
        break;
      case "catalog": if (m.actions) actions.load(m.actions); if (m.stations) stations.load({ stations: m.stations }); break;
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
    store.patch({ "deck.link": st.state, "deck.latency": st.latency ?? null });
    if (st.state === "lost") actions.releaseAll();
    if (st.state === "auth") { conn.close(); showPairing(root, { error: t("pair.revoked") }); return; }
    overlay = showLinkOverlay(overlay, st.state === "lost" ? "lost" : null);
  });
  if (wantDemo) conn.send({ t: "hello", kind: "deck", name: "demo", v: 3, catalog: false });

  // Theme
  let deck = null;
  const themes = await listThemes();
  async function mount(id) {
    let theme;
    try { theme = await loadTheme(id); } catch (e) { console.error(e); theme = await loadTheme("meridian"); }
    if (deck) deck.destroy();
    root.textContent = "";
    deck = createDeck({ root, theme, store, settings, actions, alerts, stations, sound, haptics, conn, demo: conn.demo || null });
    deck.api.themes = themes;
    window.__deck = { store, actions, alerts, stations, settings, deck, demo: conn.demo || null };
  }
  await mount(themes.find((x) => x.id === settings.get("theme")) ? settings.get("theme") : "meridian");
  settings.on("theme", (id) => mount(id));
  settings.on("lang", (l) => { setLang(l); stations.relabel(); mount(settings.get("theme")); });
  document.documentElement.classList.add("ready");
}

start().catch((e) => { console.error(e); root.textContent = "SpoolUp could not start: " + e.message; });
