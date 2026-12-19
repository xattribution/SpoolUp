// Base views: a plain but decent view for every widget kind, used for any kind a theme leaves
// out. They are built from model.describe() (readouts, lamps, list, toggles, buttons,
// guarded) and styled by base.css through the theme's tokens. Themes can also reuse
// actionButton() for their own views.
import { h, setText, setData, setAttr, setStyle, isNum } from "../core/util.js";
import { text as fmtText } from "../core/format.js";

/** A control for one of a model's actions, lit from its live state. Returns {el, update(state)}. */
export function actionButton(api, model, key, { cls = "su-b-btn", label, icon = true, guard = null, mode = null } = {}) {
  const a = model.actions[key];
  if (!a) return null;
  const el = h("button", { class: cls, type: "button", "aria-label": a.label, title: a.keys ? `${a.label} · ${a.keys}` : a.label });
  const fill = h("span", { class: "su-b-fill" });
  if (icon) el.append(api.icon(a.icon, "su-b-ico"));
  el.append(h("span", { class: "su-b-label", text: label || a.short }), fill);
  setData(el, "tone", a.tone);
  const g = guard || a.guard;
  const press = () => model.press(key);
  if (g && g.mode === "arm") {
    api.bind(el, { mode: "arm", ms: g.ms || 1400, onProgress: (p) => setStyle(fill, "transform", `scaleX(${p})`), onArmStart: () => api.haptic("arm"), onFire: () => { api.haptic("armed"); press(); }, onDone: () => setStyle(fill, "transform", "scaleX(0)") });
  } else if ((mode || a.mode) === "hold") {
    let release = null;
    api.bind(el, { mode: "hold", onDown: () => { release = model.hold(key); }, onUp: () => { release && release(); release = null; } });
  } else api.bind(el, { mode: "tap", onFire: press });
  api.onAck(a.id, (r) => {
    setData(el, "ack", r.ok ? "ok" : "err");
    if (!r.ok) setAttr(el, "data-err", api.t("err." + (r.err || "unknown")));
    clearTimeout(el.__ack);
    el.__ack = setTimeout(() => { setData(el, "ack", null); setAttr(el, "data-err", null); }, r.ok ? 500 : 2200);
  });
  return {
    el,
    update(st) {
      if (!st) return;
      setData(el, "on", st.on == null ? (st.known === false && model.value.live ? "unknown" : null) : String(st.on));
      setData(el, "assumed", st.assumed ? "1" : null);
      setData(el, "trans", st.trans ? "1" : null);
    },
  };
}

function readoutRow(r) {
  const val = h("span", { class: "su-b-val" }), unit = h("span", { class: "su-b-unit" });
  const bar = isNum(r.ratio) || r.ratio === null ? h("span", { class: "su-b-bar" }, h("i")) : null;
  const row = h("div", { class: "su-b-row" + (r.big ? " su-b-big" : "") }, h("span", { class: "su-b-lbl", text: r.label }), h("span", { class: "su-b-v" }, val, unit), bar);
  return {
    row,
    set(r2) {
      if (r2.fmt) { setText(val, r2.fmt.v); setText(unit, r2.fmt.u || ""); setData(row, "unknown", r2.fmt.unknown ? "1" : null); }
      else { setText(val, r2.text ?? "—"); setText(unit, ""); setData(row, "unknown", r2.text == null || r2.text === "—" ? "1" : null); }
      setData(row, "tone", r2.tone || null);
      if (bar) setStyle(bar.firstChild, "transform", `scaleX(${isNum(r2.ratio) ? Math.max(0, Math.min(1, r2.ratio)) : 0})`);
    },
  };
}

/** The generic view: works for every kind. */
export function baseView(model, api) {
  const body = h("div", { class: "su-b-body" });
  const root = h("section", { class: `su-b-card su-w-${model.kind}`, data: { kind: model.kind, size: model.size } },
    h("header", { class: "su-b-head" }, h("h2", { text: model.title })), body);
  let sig = "", parts = null;

  function build(d) {
    body.textContent = "";
    parts = { rows: [], lamps: [], btns: [] };
    if (d.readouts && d.readouts.length) {
      const box = h("div", { class: "su-b-readouts" });
      for (const r of d.readouts) { const x = readoutRow(r); parts.rows.push(x); box.append(x.row); }
      body.append(box);
    }
    if (d.lamps) {
      const box = h("div", { class: "su-b-lamps" });
      for (const l of d.lamps) { const el = h("span", { class: "su-b-lamp", text: l.label }); parts.lamps.push(el); box.append(el); }
      body.append(box);
    }
    if (d.list && d.list.length) body.append(h("ul", { class: "su-b-list" }, d.list.map((x) => h("li", { text: x.text, data: { tone: x.tone || "" } }))));
    const keys = [...(d.toggles || []), ...(d.buttons || []), ...(d.guarded || [])];
    if (keys.length) {
      const box = h("div", { class: "su-b-btns" });
      for (const k of keys) {
        const b = actionButton(api, model, k, d.guarded && d.guarded.includes(k) ? { guard: { mode: "arm", ms: 1500 } } : {});
        if (b) { b.key = k; b.toggle = (d.toggles || []).includes(k); parts.btns.push(b); box.append(b.el); }
      }
      body.append(box);
    }
  }

  model.on((v) => {
    const d = model.describe();
    const s = JSON.stringify([(d.readouts || []).map((r) => r.label), (d.lamps || []).length, (d.list || []).map((x) => x.text + x.tone), d.toggles, d.buttons, d.guarded]);
    if (s !== sig) { sig = s; build(d); }
    (d.readouts || []).forEach((r, i) => parts.rows[i].set(r));
    (d.lamps || []).forEach((l, i) => { setData(parts.lamps[i], "level", l.level); setData(parts.lamps[i], "flash", l.flash ? "1" : null); });
    for (const b of parts.btns) b.update(b.toggle ? v.act[b.key] : null);
    setData(root, "live", v.live ? "1" : null);
    setData(root, "has", v.has === false ? "0" : null);
  });
  return root;
}

/** Station-level empty states: "waiting" (no game), "noship" (on foot), "notelemetry". */
export function emptyState(kind, api) {
  const msg = { waiting: ["empty.waiting", "empty.waitingSub", "pilot"], noship: ["empty.noship", "empty.noshipSub", "foot"], dead: ["empty.dead", null, "destruct"] }[kind];
  if (!msg) return null;
  const el = h("div", { class: "su-b-empty", data: { kind } }, api.icon(msg[2], "su-b-empty-ico"), h("h2", { text: api.t(msg[0]) }), msg[1] ? h("p", { text: api.t(msg[1]) }) : null);
  if (kind === "noship") {
    const go = h("button", { class: "su-b-btn su-b-go", type: "button" }, h("span", { class: "su-b-label", text: api.t("empty.goFoot") }));
    api.bind(go, { mode: "tap", onFire: () => api.stations.select("foot") });
    el.append(go);
  }
  return el;
}

export { fmtText };
