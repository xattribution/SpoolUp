// The Bridge: the page SpoolUp shows on the gaming PC. One calm screen that answers "is
// everything working, and what do I do next?". It follows the core's status over server-sent
// events and changes things only through the POST routes in docs/PROTOCOL.md §8.
import { h, icon, mark, setText, setData, show } from "./dom.js";
import { t, setLang } from "./i18n.js";
import { follow } from "./api.js";
import { mountStatus } from "./status.js";
import { mountConnect } from "./connect.js";
import { mountLog } from "./log.js";
import { mountSheets, chooseFolder } from "./sheets.js";
import { act, toast } from "./kit.js";

const app = document.getElementById("app");
const REPO = "https://github.com/xattribution/SpoolUp";

let status = null;
let linkUp = null;
let everUp = false;
let stopped = false;
let lang = null;
let ui = null;
let langPickedAt = 0; // a language just picked here wins over a status that hasn't caught up yet

function build() {
  app.replaceChildren();
  const pcName = h("span", { class: "tb-pc" });
  // Test mode (--dry-run, --demo) is said on every screen: nothing reaches the game.
  const dry = h("span", { class: "tb-dry", hidden: true, role: "status" }, icon("info", "tb-dry-ico"), h("span"));
  const nav = (id, ico, key) => {
    const b = h("button", { type: "button", class: "tb-btn", "data-sheet": id }, icon(ico, "tb-ico"), h("span", { text: t(key) }));
    b.addEventListener("click", () => (ui.sheets.current() === id ? ui.sheets.close() : ui.sheets.open(id)));
    return b;
  };
  const top = h("header", { class: "topbar" },
    h("div", { class: "brand" }, mark("brand-mark"), h("span", { class: "brand-name", text: "SpoolUp" }), pcName),
    h("nav", { class: "tb-nav" }, dry, nav("lights", "bulb", "top.lights"), nav("settings", "gear", "top.settings"), nav("about", "shield", "top.about")));
  const banner = h("div", { class: "banner", role: "status", hidden: true }, h("i", { class: "spin" }), h("span"));
  // A new version: one quiet row; nothing is downloaded or installed by SpoolUp.
  const updText = h("span", { class: "up-text" });
  const updNotesBtn = h("button", { type: "button", class: "up-link", "aria-expanded": "false" });
  const updGet = h("a", { class: "up-link", target: "_blank", rel: "noopener noreferrer", href: REPO + "/releases/latest" });
  const updNotes = h("pre", { class: "up-notes", hidden: true });
  const update = h("div", { class: "updrow", hidden: true }, h("div", { class: "up-line" }, icon("spark", "up-ico"), updText, updNotesBtn, updGet), updNotes);
  updNotesBtn.addEventListener("click", () => { const open = updNotes.hidden; updNotes.hidden = !open; updNotesBtn.setAttribute("aria-expanded", String(open)); });
  const left = h("div", { class: "col col-main" });
  const right = h("div", { class: "col col-side" });
  const main = h("main", { class: "main" }, h("div", { class: "grid" }, left, right));
  app.append(top, update, banner, main);

  // "Choose folder…" in the checklist: the core's folder picker, or the typed path in Settings.
  const statusView = mountStatus(left, { "game/locate": chooseFolderFromChecklist, "profile/install": installProfile });
  const connect = mountConnect(right);
  const log = mountLog(app);
  const sheets = mountSheets(app, { onLanguage: (code) => { langPickedAt = Date.now(); applyLanguage(code, true); } });
  connect.onCelebrate = () => render();

  ui = { top, pcName, dry, update, updText, updNotesBtn, updGet, updNotes, banner, statusView, connect, log, sheets, main };
}

function render() {
  if (!ui || !status) return;
  const ctx = { linkUp: !!linkUp, celebrate: ui.connect.celebrating()?.name || null };
  setText(ui.pcName, status.pc?.name || "");
  const upd = status.update || {};
  show(ui.update, !!upd.available);
  setText(ui.updText, t("upd.text", { v: upd.version || "" }));
  setText(ui.updNotesBtn, t("upd.notes")); show(ui.updNotesBtn, !!upd.notes);
  setText(ui.updGet, t("upd.get"));
  if (upd.url) ui.updGet.href = upd.url;
  setText(ui.updNotes, upd.notes || "");
  show(ui.dry, !!status.keys?.dryRun);
  setText(ui.dry.lastChild, t("top.dry"));
  ui.dry.title = t("st.keys.dry.d");
  ui.statusView.update(status, ctx);
  ui.connect.update(status, ctx);
  ui.log.update(status);
  ui.sheets.update(status);
  const down = everUp && !linkUp && !stopped;
  setData(app, "stale", down ? "1" : null);
  show(ui.banner, down);
  setText(ui.banner.lastChild, t("banner.down"));
  document.title = (status.pending || []).length ? `SpoolUp · ${t("hl.pending", { name: status.pending[0].name })}` : "SpoolUp";
}

/** Language: the saved setting, "" for automatic. Rebuilding keeps the open sheet. */
function applyLanguage(code, fromSettings) {
  const next = setLang(code || "");
  if (next === lang) return;
  lang = next;
  const open = ui?.sheets.current();
  build();
  render();
  if (open) ui.sheets.open(open, fromSettings ? ".seg [aria-checked='true']" : null);
}

function stoppedScreen() {
  stopped = true;
  app.replaceChildren(h("div", { class: "stopped" }, mark("stopped-mark"), h("h1", { text: t("stopped.t") }), h("p", { text: t("stopped.d") })));
  setTimeout(() => { try { window.close(); } catch { /* not a script-opened window */ } }, 1500);
}
document.addEventListener("bridge:stopped", () => { stoppedScreen(); conn.close(); });

/** "Install keybind profile": writes it, then says what moved; the row then shows the in-game steps. */
async function installProfile(btn, errEl) {
  const r = await act(btn, "profile/install", btn._a.body || {}, { errEl });
  if (!r) return;
  const moved = r.moved || [];
  toast(moved.length ? t("prof.done.moved", { n: moved.length }) : t("prof.done"));
}

async function chooseFolderFromChecklist(btn, errEl) {
  const input = { hidden: true, focus() { ui.sheets.open("settings"); const f = document.querySelector(".sheet input.mono"); if (f) { f.hidden = false; f.focus(); } } };
  await chooseFolder(btn, errEl, input);
}

setLang("");
lang = null;
const conn = follow({
  onStatus(st) {
    status = st;
    if (!ui || lang === null) applyLanguage(st.settings?.language || "");
    else if (Date.now() - langPickedAt > 3000 && setLangWanted(st.settings?.language)) applyLanguage(st.settings.language);
    render();
    app.removeAttribute("aria-busy");
  },
  onLink(up) {
    linkUp = up;
    if (up) everUp = true;
    if (!ui) { applyLanguage(""); }
    if (stopped) return;
    if (!up && !status) { // never reached the core: show the down state on an empty status
      status = { pc: {}, devices: [], pending: [], game: { installs: [] }, telemetry: {}, keys: {}, network: {}, urls: [], log: [], settings: {} };
    }
    render();
    app.removeAttribute("aria-busy");
  },
});

/** The language changed elsewhere (another Bridge window, or the tray). */
function setLangWanted(code) {
  if (code == null) return false;
  const want = code || (navigator.language || "en").slice(0, 2).toLowerCase();
  return want !== lang && ["en", "es", "fr", "de"].includes(want);
}
