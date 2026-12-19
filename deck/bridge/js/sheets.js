// The side sheets: Lights, Settings, and About & privacy. One sheet is open at a time; each
// is rebuilt when it opens and kept in step with the status while open.
import { h, icon, mark, setText, setData, setAttr, show, syncList } from "./dom.js";
import { t, LANGS } from "./i18n.js";
import { button, act, toggle, setToggle, toast, setLabel, errText, copyDiagnostics } from "./kit.js";
import { post } from "./api.js";

const REPO = "https://github.com/xattribution/SpoolUp";

export function mountSheets(root, { onLanguage }) {
  const title = h("h2", { class: "sh-title" });
  const close = h("button", { type: "button", class: "icon-btn sh-close" }, icon("x"));
  const body = h("div", { class: "sh-body" });
  const panel = h("div", { class: "sh-panel", role: "dialog", "aria-modal": "true" }, h("header", { class: "sh-head" }, title, close), body);
  const scrim = h("div", { class: "sh-scrim" });
  const sheet = h("div", { class: "sheet" }, scrim, panel);
  root.append(sheet);

  let current = null; // {id, update(st)}
  let last = null;
  let opener = null;

  const api = {
    open(id, focus) {
      opener = document.activeElement;
      const make = { settings: settingsSheet, about: aboutSheet, lights: lightsSheet }[id];
      body.replaceChildren();
      current = make(body, { onLanguage, close: () => api.close() });
      current.id = id;
      setText(title, t(id === "about" ? "about.title" : id === "lights" ? "lights.title" : "set.title"));
      setAttr(close, "aria-label", t("close"));
      setData(sheet, "open", id);
      if (last) current.update(last);
      body.scrollTop = 0;
      requestAnimationFrame(() => (focus ? body.querySelector(focus) : close)?.focus());
    },
    close() {
      if (!current) return;
      setData(sheet, "open", null);
      current = null;
      opener?.focus?.();
    },
    current: () => current?.id || null,
    update(st) { last = st; current?.update(st); },
  };
  close.addEventListener("click", api.close);
  scrim.addEventListener("click", api.close);
  document.addEventListener("keydown", (e) => { if (e.key === "Escape" && current && !e.defaultPrevented) api.close(); });
  return api;
}

// ---- settings ----

function row(label, desc, control, cls = "") {
  return h("div", { class: "set-row " + cls }, h("div", { class: "set-text" }, h("b", { text: label }), desc ? h("span", { text: desc }) : null), control);
}

/** Sends one setting; the control shows the new value at once and goes back if it fails. */
async function saveSetting(patch, revert) {
  try { await post("settings", patch); return true; }
  catch (e) { revert?.(); toast(errText(e), "bad"); return false; }
}

function settingsSheet(body, { onLanguage }) {
  // Language: Automatic plus the four.
  const seg = h("div", { class: "seg", role: "radiogroup", "aria-label": t("set.lang") });
  for (const [code, name] of LANGS) {
    const b = h("button", { type: "button", role: "radio", "data-code": code, text: name || t("set.lang.auto") });
    b.addEventListener("click", async () => {
      const prev = seg.dataset.value;
      pick(code);
      onLanguage(code);
      saveSetting({ language: code }, () => { pick(prev); onLanguage(prev); });
    });
    seg.append(b);
  }
  const pick = (code) => { seg.dataset.value = code; for (const b of seg.children) setAttr(b, "aria-checked", String(b.dataset.code === code)); };

  const pcInput = h("input", { class: "field", maxlength: "40", spellcheck: "false", "aria-label": t("set.pc") });
  const pcSave = button(t("dev.save"), { kind: "secondary", size: "sm" });
  const pcErr = h("p", { class: "st-err", hidden: true, role: "alert" });
  const pcForm = h("form", { class: "inline-form" }, pcInput, pcSave);
  pcSave.type = "submit";
  let pcName = "";
  pcForm.addEventListener("submit", async (e) => {
    e.preventDefault();
    const name = pcInput.value.trim();
    if (!name || name === pcName) return;
    if (await act(pcSave, "settings", { pcName: name }, { errEl: pcErr })) toast(t("set.saved"));
  });

  const sw = {};
  // The switch is named after its row, so a screen reader says "Start with Windows", not "autostart".
  const mk = (key, label) => (sw[key] = toggle(false, { label, onChange: (on, el) => { setToggle(el, on); saveSetting({ [key]: on }, () => setToggle(el, !on)); } }));

  const dir = h("code", { class: "path" });
  const dirErr = h("p", { class: "st-err", hidden: true, role: "alert" });
  const choose = button(t("set.dir.choose"), { kind: "secondary", size: "sm", ico: "folder", onClick: (b) => chooseFolder(b, dirErr, dirInput) });
  const dirInput = h("input", { class: "field mono", spellcheck: "false", hidden: true, "aria-label": t("set.dir") });
  dirInput.addEventListener("change", async () => { if (await act(null, "settings", { gameDir: dirInput.value.trim() }, { errEl: dirErr })) toast(t("set.saved")); });

  const deckBtn = button(t("set.deck.btn"), { kind: "secondary", size: "sm", ico: "external", onClick: (b) => openDeck(b) });
  const quitBtn = button(t("set.quit.btn"), { kind: "danger-ghost", size: "sm", ico: "power", onClick: (b) => quit(b) });
  const ver = h("p", { class: "set-foot" });

  body.append(
    h("div", { class: "set-group" },
      row(t("set.lang"), null, seg, "set-row-stack"),
      row(t("set.pc"), t("set.pc.d"), pcForm, "set-row-stack"), pcErr),
    h("div", { class: "set-group" },
      row(t("set.auto"), t("set.auto.d"), mk("autostart", t("set.auto"))),
      row(t("set.disc"), t("set.disc.d"), mk("discoverable", t("set.disc"))),
      row(t("set.upd"), t("set.upd.d"), mk("updateCheck", t("set.upd")))),
    h("div", { class: "set-group" },
      row(t("set.dir"), null, h("div", { class: "path-row" }, dir, choose), "set-row-stack"), dirInput, dirErr),
    h("div", { class: "set-group" },
      row(t("set.deck"), t("set.deck.d"), deckBtn),
      row(t("set.quit"), t("set.quit.d"), quitBtn)),
    ver);

  return {
    update(st) {
      const s = st.settings || {};
      if (seg.dataset.value === undefined || !seg.contains(document.activeElement)) pick(s.language || "");
      pcName = st.pc?.name || "";
      if (document.activeElement !== pcInput && pcInput.value !== pcName && !pcInput.dataset.dirty) pcInput.value = pcName;
      for (const k of ["autostart", "discoverable", "updateCheck"]) setToggle(sw[k], !!s[k]);
      setText(dir, s.gameDir || t("set.dir.none"));
      setData(dir, "none", s.gameDir ? null : "1");
      if (document.activeElement !== dirInput) dirInput.value = s.gameDir || "";
      setText(ver, `SpoolUp ${st.core || ""}`);
    },
  };
}

/** "Choose folder…": the core opens Windows' folder picker; a core without it (404) lets the player type the path. */
export async function chooseFolder(btn, errEl, input) {
  try {
    btn.setAttribute("aria-busy", "true"); btn.disabled = true;
    await post("game/locate", {}, { timeout: 300000 });
  } catch (e) {
    if (e.code === "missing" && input) { input.hidden = false; input.focus(); }
    else if (errEl) { errEl.textContent = errText(e); errEl.hidden = false; }
  } finally { btn.removeAttribute("aria-busy"); btn.disabled = false; }
}

/** "Open deck on this PC": the core opens it in the default browser, already paired. */
export async function openDeck(btn) {
  const r = await act(btn, "deck/open", {}, { onError: (e, msg) => {
    if (e.code === "missing") window.open("/", "_blank", "noopener");
    else toast(msg, "bad");
  } });
  return r;
}

async function quit(btn) {
  if (!btn.dataset.confirm) {
    btn.dataset.confirm = "1";
    setLabel(btn, t("set.quit.q"));
    btn.classList.add("btn-confirm");
    setTimeout(() => { if (btn.isConnected) { delete btn.dataset.confirm; setLabel(btn, t("set.quit.btn")); btn.classList.remove("btn-confirm"); } }, 5000);
    return;
  }
  if (await act(btn, "quit")) document.dispatchEvent(new CustomEvent("bridge:stopped"));
}

// ---- about & privacy ----

function aboutSheet(body) {
  const para = (k) => h("section", { class: "ab-sec" }, h("h3", { text: t(k + ".h") }), h("p", { text: t(k) }));
  const ver = h("span", { class: "ab-ver" });
  body.append(
    h("div", { class: "ab-hero" }, mark("ab-mark"), h("div", {}, h("b", { class: "ab-name", text: "SpoolUp" }), ver)),
    para("about.what"), para("about.limits"), para("about.data"), para("about.free"),
    h("section", { class: "ab-sec" }, h("h3", { text: t("about.help.h") }), h("p", { text: t("about.help") }),
      h("a", { class: "ab-link", href: REPO + "/issues", target: "_blank", rel: "noopener noreferrer" }, icon("github", "ab-link-ico"), h("span", { text: "github.com/xattribution/SpoolUp/issues" }), icon("external", "ab-link-ext")),
      h("p", { class: "ab-diag-d", text: t("diag.d") }),
      button(t("diag.copy"), { kind: "secondary", size: "sm", ico: "copy", onClick: (b) => copyDiagnostics(b) })));
  return { update(st) { setText(ver, st.core ? `${st.core}` : ""); } };
}

// ---- lights ----

// What each kind needs; the core validates the same fields on lights/save.
export const KINDS = [
  { id: "wled", name: "WLED", fields: [{ k: "host", l: "lights.host", ph: "192.168.1.41" }] },
  { id: "hue", name: "Philips Hue", fields: [{ k: "host", l: "lights.host", ph: "192.168.1.12" }] },
  { id: "govee", name: "Govee", fields: [{ k: "host", l: "lights.host", ph: "192.168.1.57" }] },
  { id: "chroma", name: "Razer Chroma", fields: [] },
  { id: "openrgb", name: "OpenRGB", fields: [{ k: "host", l: "lights.host", ph: "127.0.0.1", def: "127.0.0.1" }, { k: "port", l: "lights.port", ph: "6742", def: "6742", num: true, narrow: true }] },
  { id: "homeassistant", name: "Home Assistant", fields: [
    { k: "url", l: "lights.url", ph: "http://homeassistant.local:8123" },
    { k: "token", l: "lights.token", secret: true },
    { k: "entities", l: "lights.entities", ph: "light.desk, light.shelf", list: true }] },
];
const kindName = (id) => KINDS.find((k) => k.id === id)?.name || id;
const NOTE = { wled: "lights.note.wled", hue: "lights.note.hue", govee: "lights.note.govee", chroma: "lights.note.chroma", openrgb: "lights.note.openrgb", homeassistant: "lights.note.ha" };

function lightsSheet(body) {
  const list = h("ul", { class: "lights" });
  const empty = h("div", { class: "lt-empty" }, h("div", { class: "lt-empty-art" }, icon("bulb", "lt-empty-ico")),
    h("b", { text: t("lights.empty") }), h("p", { text: t("lights.empty.d") }),
    h("div", { class: "lt-kinds" }, h("span", { class: "lt-label", text: t("lights.works") }), h("div", { class: "lt-kind-chips" }, KINDS.map((k) => h("span", { class: "lt-chip", text: k.name })))));
  const yours = h("h3", { class: "lt-sub", text: t("lights.yours") });
  const err = h("p", { class: "st-err", hidden: true, role: "alert" });
  const found = h("div", { class: "lt-found", hidden: true });
  const form = h("div", { class: "lt-form-wrap" });
  const discover = button(t("lights.discover"), { kind: "primary", size: "sm", ico: "radar" });
  const add = button(t("lights.add"), { kind: "secondary", size: "sm", ico: "plus" });

  body.append(h("p", { class: "sh-lead", text: t("lights.sub") }), h("div", { class: "lt-tools" }, discover, add), err, found, form, yours, list, empty);

  discover.addEventListener("click", async () => {
    setLabel(discover, t("lights.discovering"));
    const r = await act(discover, "lights/discover", {}, { errEl: err, timeout: 30000, onError: (e, msg) => { err.textContent = e.code === "missing" ? t("lights.missing") : msg; err.hidden = false; } });
    setLabel(discover, t("lights.discover"));
    if (!r) return;
    const items = r.found || [];
    found.hidden = false;
    found.replaceChildren(h("h3", { class: "lt-sub", text: t("lights.found") }),
      items.length ? h("ul", { class: "lt-found-list" }, items.map((f) => h("li", {},
        icon("bulb", "lt-ico"), h("div", { class: "lt-main" }, h("b", { text: f.name || kindName(f.kind) }), h("span", { text: [kindName(f.kind), f.host].filter(Boolean).join(" · ") })),
        button(t("lights.addone"), { kind: "secondary", size: "sm", ico: "plus", onClick: () => openForm(f.kind, f) }))))
        : h("p", { class: "lt-none", text: t("lights.nofound") }));
  });
  add.addEventListener("click", () => openForm("wled"));

  function openForm(kindId, preset = {}) {
    let kind = kindId;
    const kinds = h("div", { class: "seg seg-wrap", role: "radiogroup", "aria-label": t("lights.kind") });
    const fields = h("div", { class: "lt-fields" });
    const note = h("p", { class: "lt-note" });
    const ferr = h("p", { class: "st-err", hidden: true, role: "alert" });
    const save = button(t("lights.save"), { kind: "primary", size: "sm" });
    const cancel = button(t("lights.cancel"), { kind: "ghost", size: "sm" });
    save.type = "submit";
    const f = h("form", { class: "lt-form" }, h("span", { class: "lt-label", text: t("lights.kind") }), kinds, fields, note, ferr, h("div", { class: "lt-form-btns" }, cancel, save));
    for (const k of KINDS) {
      const b = h("button", { type: "button", role: "radio", text: k.name, "data-id": k.id });
      b.addEventListener("click", () => { kind = k.id; draw(); });
      kinds.append(b);
    }
    const inputs = {};
    function draw() {
      for (const b of kinds.children) setAttr(b, "aria-checked", String(b.dataset.id === kind));
      const def = KINDS.find((k) => k.id === kind);
      fields.replaceChildren();
      for (const fd of [{ k: "name", l: "lights.name", ph: preset.name || def.name }, ...def.fields]) {
        const keep = inputs[fd.k]?.value;
        const input = h("input", { class: "field" + (fd.secret ? " mono" : ""), type: fd.secret ? "password" : fd.num ? "number" : "text", placeholder: fd.ph || "", spellcheck: "false", autocomplete: "off" });
        input.value = keep ?? (preset[fd.k] != null ? String(preset[fd.k]) : fd.def || "");
        inputs[fd.k] = input;
        fields.append(h("label", { class: "lt-field" + (fd.narrow ? " narrow" : "") }, h("span", { class: "lt-label", text: t(fd.l) }), input));
      }
      for (const k of Object.keys(inputs)) if (![ "name", ...def.fields.map((x) => x.k)].includes(k)) delete inputs[k];
      setText(note, t(NOTE[kind]));
    }
    draw();
    cancel.addEventListener("click", () => form.replaceChildren());
    f.addEventListener("submit", async (e) => {
      e.preventDefault();
      const def = KINDS.find((k) => k.id === kind);
      // A light added here is meant to work: saved switched on.
      const out = { kind, enabled: true };
      for (const [k, input] of Object.entries(inputs)) {
        const fd = def.fields.find((x) => x.k === k);
        let v = input.value.trim();
        if (!v && k === "name") continue;
        if (fd?.num) v = Number(v);
        if (fd?.list) v = v.split(",").map((x) => x.trim()).filter(Boolean);
        out[k] = v;
      }
      const ok = await act(save, "lights/save", out, { errEl: ferr, onError: (er, msg) => { ferr.textContent = er.code === "missing" ? t("lights.missing") : msg; ferr.hidden = false; } });
      if (ok) { form.replaceChildren(); toast(t("set.saved")); }
    });
    form.replaceChildren(f);
    f.querySelector("input")?.focus();
  }

  return {
    update(st) {
      const outs = st.lights?.outputs || [];
      show(empty, !outs.length && !form.firstChild);
      show(yours, outs.length > 0);
      syncList(list, outs, (o) => o.id, makeLight, updateLight);
    },
  };
}

function makeLight(o) {
  const name = h("b");
  const meta = h("span", { class: "lt-meta" });
  const dot = h("i", { class: "dv-dot" });
  const err = h("p", { class: "st-err", hidden: true, role: "alert" });
  const test = button(t("lights.test"), { kind: "secondary", size: "sm", onClick: async (b) => {
    if (await act(b, "lights/test", { id: o.id, scene: "identify" }, { errEl: err })) toast(t("lights.tested", { name: li._.o.name }));
  } });
  const remove = h("button", { type: "button", class: "icon-btn icon-btn-danger", title: t("lights.remove"), "aria-label": t("lights.remove") }, icon("trash"));
  remove.addEventListener("click", () => act(remove, "lights/remove", { id: o.id }, { errEl: err }));
  const li = h("li", { class: "light" }, h("div", { class: "lt-row" }, h("span", { class: "dv-ico" }, icon("bulb")), dot, h("div", { class: "lt-main" }, name, meta), test, remove), err);
  li._ = { name, meta, o };
  return li;
}

function updateLight(li, o) {
  li._.o = o;
  setData(li, "online", o.ok ? "1" : null);
  setText(li._.name, o.name);
  setText(li._.meta, `${kindName(o.kind)} · ${t(o.ok ? "lights.ok" : "lights.bad")}`);
  // The core's own sentence for what's wrong with this light, when it has one.
  setAttr(li._.meta, "title", !o.ok && o.error ? o.error : null);
}
