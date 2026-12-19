// The right column: connect a device (QR code, address, the app hint), approval requests on
// top of it, a short celebration when a device joins, and the device list.
import { h, icon, setText, setData, setAttr, show, syncList, deviceIcon } from "./dom.js";
import { t, ago } from "./i18n.js";
import { button, act, setLabel } from "./kit.js";
import { paired } from "./model.js";

export function mountConnect(root) {
  // ---- connect card ----
  const qr = h("div", { class: "qr", role: "img" });
  const url = h("code", { class: "url" });
  const copy = h("button", { type: "button", class: "icon-btn copy-btn" }, icon("copy"), icon("check", "ic copied-ico"));
  const fresh = button(t("conn.new"), { kind: "ghost", size: "sm", ico: "refresh" });
  const title = h("h2", { class: "cn-title" });
  const scan = h("p", { class: "cn-scan" });
  const or = h("p", { class: "cn-or" });
  const app = h("p", { class: "cn-app" }, icon("radar", "cn-app-ico"), h("span"));
  const nonet = h("p", { class: "cn-nonet", hidden: true });
  const once = h("p", { class: "cn-once" });
  const layer = h("div", { class: "cn-layer", "aria-live": "assertive" });
  const qrNote = h("span", { class: "qr-note" });
  const card = h("section", { class: "card connect" },
    h("div", { class: "cn-body" },
      title,
      h("div", { class: "qr-tile" }, qr, qrNote),
      h("div", { class: "cn-text" }, scan, nonet, h("div", { class: "cn-foot" }, fresh, once)),
      h("div", { class: "cn-addr" }, or, h("div", { class: "url-row" }, url, copy)),
      app),
    layer);

  copy.addEventListener("click", async () => {
    try { await navigator.clipboard.writeText(url.dataset.url || ""); copy.dataset.done = "1"; setTimeout(() => delete copy.dataset.done, 1600); }
    catch { const r = document.createRange(); r.selectNodeContents(url); getSelection().removeAllRanges(); getSelection().addRange(r); }
  });
  fresh.addEventListener("click", () => act(fresh, "pair/new"));

  // ---- devices card ----
  const devCount = h("span", { class: "dv-count" });
  const devList = h("ul", { class: "devices" });
  const devEmpty = h("p", { class: "dv-empty" });
  const devCard = h("section", { class: "card devcard" },
    h("header", { class: "card-head" }, h("h2", { class: "dv-title" }), devCount), devList, devEmpty);

  root.append(card, devCard);

  let lastQR = "";
  let known = null; // device ids seen so far: a new one that comes online is celebrated once
  let celebrating = null;
  let celebrateTimer = 0;

  const api = {
    celebrating: () => celebrating,
    onCelebrate: null,
    update(st, ctx) {
      const devices = st.devices || [];
      const compact = paired(st).length > 0;
      setData(card, "mode", compact ? "compact" : "big");
      setText(title, t(compact ? "conn.add" : "conn.title"));
      setText(scan, t("conn.scan"));
      setText(or, t("conn.or"));
      setText(app.lastChild, t("conn.app"));
      show(app, st.settings?.discoverable !== false);
      setText(once, t("conn.once"));
      setAttr(copy, "title", t("conn.copy")); setAttr(copy, "aria-label", t("conn.copy"));
      setLabel(fresh, t("conn.new"));
      const pairURL = st.pair?.url || "";
      const noNet = !pairURL || !(st.urls || []).length;
      setData(card, "nonet", noNet ? "1" : null);
      setText(nonet, t("conn.nonet")); show(nonet, noNet);
      if (url.dataset.url !== pairURL) {
        // Break the long address before its query, never inside the code.
        url.dataset.url = pairURL;
        const q = pairURL.indexOf("?");
        url.replaceChildren(q > 0 ? pairURL.slice(0, q) : pairURL, ...(q > 0 ? [h("wbr"), h("span", { class: "url-q", text: pairURL.slice(q) })] : []));
      }
      // Scanning can't work while Windows keeps devices out: say so on the code itself.
      const blocked = !noNet && (st.network?.public || st.network?.firewall === "blocked");
      setData(card, "blocked", blocked ? "1" : null);
      setText(qrNote, t("conn.blocked"));
      // The QR code arrives as SVG markup from the core (same origin, loopback only).
      const svg = noNet ? "" : st.pair?.qr || "";
      if (svg !== lastQR) {
        lastQR = svg;
        qr.innerHTML = svg;
        const el = qr.querySelector("svg");
        if (el) { el.removeAttribute("width"); el.removeAttribute("height"); el.setAttribute("aria-hidden", "true"); }
        qr.classList.remove("qr-new"); void qr.offsetWidth; qr.classList.add("qr-new");
      }
      setAttr(qr, "aria-label", pairURL);

      // A device that's new since the page opened and is now online: celebrate it once.
      if (known === null) known = new Set(devices.map((d) => d.id));
      else for (const d of devices) {
        if (!known.has(d.id) && d.online) { known.add(d.id); this.celebrate(d.name, d.id); }
        else if (!known.has(d.id) && !d.online) { /* paired, not yet connected: wait for online */ }
      }

      // Pending requests and the celebration share the layer over the card.
      const pending = st.pending || [];
      setData(card, "layer", pending.length ? "pending" : celebrating ? "cele" : null);
      if (pending.length) {
        if (!layer.querySelector(".pend-list")) layer.replaceChildren(h("div", { class: "pend-list" }));
        syncList(layer.firstChild, pending, (p) => p.id, makePending, (el, p) => updatePending(el, p, pending.length > 1));
      } else if (celebrating) {
        if (!layer.querySelector(".cele")) layer.replaceChildren(h("div", { class: "cele" },
          h("div", { class: "cele-ring" }, icon("check", "cele-ico")), h("h3", { class: "cele-t" }), h("p", { class: "cele-d" })));
        setText(layer.querySelector(".cele-t"), t("cele.t", { name: celebrating.name }));
        setText(layer.querySelector(".cele-d"), t("cele.d"));
      } else if (layer.firstChild) layer.replaceChildren();

      // Devices.
      setText(devCard.querySelector(".dv-title"), t("dev.title"));
      const online = devices.filter((d) => d.online).length;
      setText(devCount, devices.length ? `${online} / ${devices.length}` : "");
      // With no devices the connect card is the whole story; the list appears with the first.
      show(devCard, compact);
      setText(devEmpty, t("dev.empty")); show(devEmpty, !devices.length);
      const sorted = [...devices].sort((a, b) => (b.online - a.online) || (b.lastSeen || 0) - (a.lastSeen || 0));
      syncList(devList, sorted, (d) => d.id, makeDevice, (el, d) => updateDevice(el, d, celebrating?.id === d.id));
    },
    celebrate(name, id) {
      celebrating = { name, id };
      clearTimeout(celebrateTimer);
      celebrateTimer = setTimeout(() => { celebrating = null; api.onCelebrate?.(null); }, 4200);
      api.onCelebrate?.(name);
    },
  };
  return api;
}

function makePending(p) {
  const name = h("b", { class: "pd-name" });
  const wants = h("span", { class: "pd-wants" });
  const from = h("span", { class: "pd-from" });
  const pin = h("div", { class: "pin" });
  const check = h("p", { class: "pd-check" });
  const err = h("p", { class: "st-err", hidden: true, role: "alert" });
  const deny = button(t("pend.deny"), { kind: "secondary" });
  const allow = button(t("pend.allow"), { kind: "primary", ico: "check" });
  const el = h("div", { class: "pend" },
    h("div", { class: "pd-head" }, h("span", { class: "pd-ico" }, icon("tablet", "pd-dev")), h("div", { class: "pd-who" }, name, wants, from)),
    h("div", { class: "pd-pin" }, h("span", { class: "pd-pinlbl" }), pin), check, err, h("div", { class: "pd-btns" }, deny, allow));
  allow.addEventListener("click", () => act(allow, "pair/approve", { id: p.id }, { errEl: err }));
  deny.addEventListener("click", () => act(deny, "pair/deny", { id: p.id }, { errEl: err }));
  el._ = { name, wants, from, pin, check, deny, allow, ico: el.querySelector(".pd-ico"), lastPin: "" };
  return el;
}

function updatePending(el, p, many) {
  const r = el._;
  setData(el, "many", many ? "1" : null);
  setText(r.name, p.name);
  setText(r.wants, t("pend.wants"));
  setText(r.from, p.addr ? t("pend.from", { addr: p.addr }) : "");
  setText(el.querySelector(".pd-pinlbl"), t("pend.pin"));
  if (r.lastPin !== p.pin) { r.lastPin = p.pin; r.pin.replaceChildren(...String(p.pin || "").split("").map((c) => h("span", { text: c }))); }
  setText(r.check, t("pend.check", { name: p.name }));
  setLabel(r.deny, t("pend.deny")); setLabel(r.allow, t("pend.allow"));
  const ic = deviceIcon(p.kind, p.name);
  if (r.ico.dataset.ic !== ic) { r.ico.dataset.ic = ic; r.ico.replaceChildren(icon(ic, "pd-dev")); }
}

function makeDevice(d) {
  const ico = h("span", { class: "dv-ico" });
  const name = h("b", { class: "dv-name" });
  const meta = h("span", { class: "dv-meta" });
  const badge = h("span", { class: "dv-badge", hidden: true });
  const dot = h("i", { class: "dv-dot" });
  const rename = h("button", { type: "button", class: "icon-btn" }, icon("pencil"));
  const remove = h("button", { type: "button", class: "icon-btn icon-btn-danger" }, icon("trash"));
  const main = h("div", { class: "dv-main" }, h("div", { class: "dv-line" }, name, badge), meta);
  const tools = h("div", { class: "dv-tools" }, rename, remove);
  const err = h("p", { class: "st-err dv-err", hidden: true, role: "alert" });
  const li = h("li", { class: "dev" }, h("div", { class: "dv-row" }, ico, dot, main, tools), err);
  li._ = { ico, name, meta, badge, dot, rename, remove, main, tools, err, d: null, ic: "" };

  rename.addEventListener("click", () => startRename(li));
  remove.addEventListener("click", () => confirmRemove(li));
  return li;
}

function updateDevice(li, d, fresh) {
  const r = li._;
  r.d = d;
  setData(li, "online", d.online ? "1" : null);
  setData(li, "fresh", fresh ? "1" : null);
  const ic = deviceIcon(d.kind, d.name);
  if (r.ic !== ic) { r.ic = ic; r.ico.replaceChildren(icon(ic)); }
  if (!li.dataset.editing) setText(r.name, d.name);
  setText(r.badge, d.local ? t("dev.thispc") : ""); show(r.badge, !!d.local);
  const kind = t("dev.kind." + (d.kind || "deck"));
  setText(r.meta, `${kind} · ${d.online ? t("dev.online") : ago(d.lastSeen)}`);
  setAttr(r.rename, "title", t("dev.rename")); setAttr(r.rename, "aria-label", `${t("dev.rename")} ${d.name}`);
  setAttr(r.remove, "title", t("dev.remove")); setAttr(r.remove, "aria-label", `${t("dev.remove")} ${d.name}`);
}

function startRename(li) {
  const r = li._;
  if (li.dataset.editing) return;
  li.dataset.editing = "rename";
  const input = h("input", { class: "dv-input", value: r.d.name, maxlength: "40", "aria-label": t("dev.name"), spellcheck: "false" });
  const save = button(t("dev.save"), { kind: "primary", size: "sm" });
  const cancel = button(t("dev.cancel"), { kind: "ghost", size: "sm" });
  const form = h("form", { class: "dv-edit" }, input, cancel, save);
  r.main.hidden = true; r.tools.hidden = true;
  r.main.after(form);
  input.focus(); input.select();
  const done = () => { form.remove(); r.main.hidden = false; r.tools.hidden = false; delete li.dataset.editing; setText(r.name, r.d.name); };
  cancel.addEventListener("click", done);
  input.addEventListener("keydown", (e) => { if (e.key === "Escape") { e.stopPropagation(); done(); } });
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    const name = input.value.trim();
    if (!name || name === r.d.name) return done();
    const ok = await act(save, "devices/rename", { id: r.d.id, name }, { errEl: r.err });
    if (ok) { r.d = { ...r.d, name }; done(); }
  });
  save.type = "submit";
}

function confirmRemove(li) {
  const r = li._;
  if (li.dataset.editing) return;
  li.dataset.editing = "remove";
  const q = h("p", { class: "dv-q", text: t("dev.remove.q", { name: r.d.name }) });
  const cancel = button(t("dev.cancel"), { kind: "ghost", size: "sm" });
  const yes = button(t("dev.remove"), { kind: "danger", size: "sm" });
  const box = h("div", { class: "dv-confirm" }, q, h("div", { class: "dv-confirm-btns" }, cancel, yes));
  r.main.hidden = true; r.tools.hidden = true;
  r.main.after(box);
  const done = () => { box.remove(); r.main.hidden = false; r.tools.hidden = false; delete li.dataset.editing; };
  cancel.addEventListener("click", done);
  cancel.focus();
  yes.addEventListener("click", async () => {
    const ok = await act(yes, "devices/revoke", { id: r.d.id }, { errEl: r.err });
    if (ok) li.classList.add("leaving");
    else done();
  });
}
