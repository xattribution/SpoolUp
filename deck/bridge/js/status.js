// The left column: the link hero (devices ↔ SpoolUp ↔ Star Citizen), the headline, and the
// setup checklist with one action per row.
import { h, icon, mark, setText, setData, setAttr, show, syncList } from "./dom.js";
import { t } from "./i18n.js";
import { hero, headline, steps } from "./model.js";
import { button, act, setLabel } from "./kit.js";

// A text is [key, args] (an arg may itself be [key, args]) or ["raw", text].
const tx = (pair) => {
  if (!pair) return "";
  if (pair[0] === "raw") return pair[1];
  const args = pair[1] && Object.fromEntries(Object.entries(pair[1]).map(([k, v]) => [k, Array.isArray(v) ? tx(v) : v]));
  return t(pair[0], args);
};

function node(id, orbContent) {
  const value = h("span", { class: "nd-value" });
  const sub = h("span", { class: "nd-sub" });
  const badge = h("span", { class: "nd-badge", hidden: true });
  const el = h("div", { class: "node", "data-node": id },
    h("div", { class: "orb" }, h("i", { class: "orb-ring" }), orbContent, badge),
    h("div", { class: "nd-cap" }, h("b", { class: "nd-name", text: t("node." + id) }), value, sub));
  return { el, value, sub, badge };
}

function wire(id, dir) {
  const tag = h("span", { class: "w-tag" });
  // Three packets per wire, staggered by CSS; dir says which way data flows.
  const el = h("div", { class: "wire", "data-wire": id, "data-dir": dir },
    h("i", { class: "w-track" }), h("i", { class: "w-flow" }, h("b"), h("b"), h("b")), tag);
  return { el, tag };
}

export function mountStatus(root, handlers = {}) {
  const nd = node("devices", icon("devices", "orb-ico"));
  const nc = node("core", mark("orb-mark"));
  const ng = node("game", icon("game", "orb-ico"));
  const w1 = wire("devices", "both");
  const w2 = wire("game", "in");
  const hl = h("h1", { class: "hl" });
  const sub = h("p", { class: "hl-sub" });
  const heroEl = h("section", { class: "card hero", "aria-live": "polite" },
    h("div", { class: "link" }, nd.el, w1.el, nc.el, w2.el, ng.el),
    h("div", { class: "headline" }, hl, sub));

  const count = h("span", { class: "setup-count" });
  const list = h("ol", { class: "steps" });
  const setupEl = h("section", { class: "card setup" }, h("header", { class: "card-head" }, h("h2", { text: t("steps.title") }), count), list);
  root.append(heroEl, setupEl);

  return {
    update(st, ctx) {
      const v = hero(st, ctx.linkUp);
      setData(w1.el, "state", v.devices.link);
      setData(w2.el, "state", v.game.link);
      setText(w1.tag, v.devices.wire ? t(v.devices.wire) : "");
      setText(w2.tag, v.game.wire ? t(v.game.wire) : "");
      show(w1.tag, !!v.devices.wire); show(w2.tag, !!v.game.wire);
      setData(nd.el, "state", v.devices.link);
      setData(ng.el, "state", v.game.link);
      setData(nc.el, "state", v.core.state);
      setText(nd.value, tx(v.devices.value));
      setText(nc.value, tx(v.core.value));
      setText(ng.value, tx(v.game.value));
      setText(ng.sub, v.game.sub);
      setText(nd.sub, v.devices.sub ? t(v.devices.sub) : "");
      setText(nc.sub, st.core ? "v" + st.core : "");
      setText(nd.badge, v.devices.count || "");
      show(nd.badge, v.devices.count > 0);

      const head = headline(st, ctx.linkUp, ctx.celebrate);
      setData(heroEl, "tone", head.tone);
      setText(hl, tx(head.h));
      setText(sub, tx(head.s));

      const ss = steps(st);
      const left = ss.filter((s) => s.state === "todo" || s.state === "warn").length;
      setText(count, left ? t("steps.left", { n: left }) : t("steps.done"));
      setData(count, "left", left ? (ss.some((s) => s.state === "warn") ? "warn" : "todo") : null);
      syncList(list, ss, (s) => s.id, makeStep, (li, s) => updateStep(li, s, handlers));
    },
  };
}

function makeStep(s) {
  const ico = h("span", { class: "st-ico" });
  const title = h("b", { class: "st-title" });
  const text = h("p", { class: "st-text" });
  const list = h("ol", { class: "st-list", hidden: true });
  const err = h("p", { class: "st-err", role: "alert", hidden: true });
  const actBox = h("div", { class: "st-act" });
  const li = h("li", { class: "step" }, ico, h("div", { class: "st-main" }, title, text, list, err), actBox);
  li._ = { ico, title, text, list, err, actBox, btn: null, undo: null, glyph: null, listKey: "" };
  return li;
}

const GLYPH = { done: "check", todo: null, warn: "alert", wait: null, info: "info", off: null };

function updateStep(li, s, handlers) {
  const r = li._;
  setData(li, "state", s.state);
  setData(li, "id", s.id);
  // The row's icon: the topic's own icon while there's something to do, a check when done.
  const glyph = GLYPH[s.state] || s.icon;
  if (r.glyph !== glyph) { r.ico.replaceChildren(s.state === "wait" ? h("i", { class: "spin" }) : icon(glyph, "st-glyph")); r.glyph = glyph; }
  setText(r.title, t(...s.title));

  // The detail line: plain text, or for the game a few facts joined.
  let text = s.text ? t(...s.text) : "";
  if (s.id === "game" && s.detail) {
    const d = s.detail;
    text = [`${d.channel} ${d.version}`, d.running ? t("st.game.running") : null, d.others.length ? t("st.game.also", { list: d.others.join(", ") }) : null].filter(Boolean).join(" · ");
  }
  if (s.note) text += " " + t(...s.note);
  setText(r.text, text);
  // A few numbered steps to take elsewhere (in the game), when the row has them.
  const items = (s.list || []).map((p) => t(...p));
  const listKey = items.join("|");
  if (r.listKey !== listKey) { r.listKey = listKey; r.list.replaceChildren(...items.map((x) => h("li", { text: x }))); }
  show(r.list, items.length > 0);

  // One action, kept across updates so a running request keeps its spinner.
  const want = s.action ? s.action.route + "|" + s.action.key : "";
  if ((r.btn?._want || "") !== want) {
    r.btn?.remove(); r.btn = null;
    if (s.action) {
      const a = s.action;
      r.btn = button(t(a.key), { kind: a.primary ? "primary" : "secondary", onClick: (b) => handlers[b._a.route]
        ? handlers[b._a.route](b, r.err)
        : act(b, b._a.route, b._a.body || {}, { errEl: r.err, timeout: b._a.timeout }) });
      r.btn._want = want;
      r.actBox.prepend(r.btn);
    }
  }
  if (r.btn) { r.btn._a = s.action; setLabel(r.btn, t(s.action.key)); }

  const wantUndo = s.undo ? s.undo.route : "";
  if ((r.undo?._want || "") !== wantUndo) {
    r.undo?.remove(); r.undo = null;
    if (s.undo) {
      r.undo = button(t(s.undo.key), { kind: "link", onClick: (b) => act(b, b._a.route, b._a.body || {}, { errEl: r.err }) });
      r.undo._want = wantUndo;
      r.actBox.append(r.undo);
    }
  }
  if (r.undo) { r.undo._a = s.undo; setLabel(r.undo, t(s.undo.key)); }
  setAttr(li, "aria-label", r.title.textContent);
  // A row that no longer needs the player drops its old error.
  if (!s.action && !s.undo && !r.err.hidden) { r.err.hidden = true; r.err.textContent = ""; }
}
