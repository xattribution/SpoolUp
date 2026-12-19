// The settings sheet. Everything here is kept on this device; nothing presses anything. It is
// drawn by the core with the theme's tokens, so it belongs to every theme.
import { h } from "../core/util.js";
import { t, LANGS } from "../core/i18n.js";
import { icon } from "../core/icons.js";
import { forgetHere, canSwitchPC, switchPC } from "../core/conn.js";
import { themeCard } from "./themecard.js";

const LANG_NAMES = { auto: null, en: "English", es: "Español", fr: "Français", de: "Deutsch" };

function sw(on, onChange, label) {
  const b = h("button", { class: "su-switch", type: "button", role: "switch", "aria-checked": String(!!on), "aria-label": label }, h("i"));
  b.addEventListener("click", () => { const v = b.getAttribute("aria-checked") !== "true"; b.setAttribute("aria-checked", String(v)); onChange(v); });
  return b;
}
function seg(options, value, onChange) {
  const box = h("div", { class: "su-seg", role: "radiogroup" });
  for (const [v, label] of options) {
    const b = h("button", { type: "button", role: "radio", "aria-checked": String(v === value), text: label });
    b.addEventListener("click", () => { for (const x of box.children) x.setAttribute("aria-checked", "false"); b.setAttribute("aria-checked", "true"); onChange(v); });
    box.append(b);
  }
  return box;
}
const row = (label, sub, control) => h("div", { class: "su-row" }, h("div", { class: "su-text" }, h("b", { text: label }), sub ? h("span", { text: sub }) : null), control);

export function openSettings({ api, settings, themes, demo }) {
  const old = document.querySelector(".su-sheet");
  if (old) { old.remove(); }
  let closed = false;
  const close = () => {
    if (closed) return;
    closed = true;
    removeEventListener("keydown", esc);
    wrap.classList.remove("on");
    setTimeout(() => wrap.remove(), 260);
  };
  const esc = (e) => { if (e.key === "Escape") close(); };
  const body = h("div", { class: "su-body" });
  const wrap = h("div", { class: "su-sheet", role: "dialog", "aria-modal": "true", "aria-label": t("set.title") },
    h("div", { class: "su-scrim" }),
    h("div", { class: "su-panel" },
      h("header", { class: "su-head" }, h("h1", { text: t("set.title") }),
        h("button", { class: "su-close", type: "button", "aria-label": t("close") }, icon("close"))),
      body));
  wrap.querySelector(".su-scrim").addEventListener("click", close);
  wrap.querySelector(".su-close").addEventListener("click", close);
  addEventListener("keydown", esc);

  const sec = (title, ...kids) => h("section", { class: "su-sec" }, h("h2", { text: title }), ...kids);

  // The look comes first: large cards with each theme's live mini deck
  const cards = h("div", { class: "su-themes" });
  for (const th of themes) {
    cards.append(themeCard(th, {
      active: th.id === settings.get("theme"), current: t("set.current"),
      onPick: (id) => { if (id !== settings.get("theme")) { close(); settings.set("theme", id); } },
    }));
  }
  body.append(sec(t("set.theme"), h("p", { class: "su-secsub", text: t("set.themeSub") }), cards));

  // Deck
  body.append(sec(t("set.deck"),
    row(t("set.follow"), t("set.followSub"), sw(settings.get("follow"), (v) => settings.set("follow", v), t("set.follow"))),
    row(t("set.lang"), null, seg([["auto", t("set.auto")], ...LANGS.map((l) => [l, LANG_NAMES[l]])], settings.get("lang"), (v) => { close(); settings.set("lang", v); })),
    row(t("set.large"), null, sw(settings.get("large"), (v) => settings.set("large", v), t("set.large"))),
    row(t("set.dim"), t("set.dimSub"), seg([[0, t("off")], [0.3, t("set.low")], [0.55, t("set.high")]], settings.get("dim") || 0, (v) => settings.set("dim", v))),
    row(t("set.left"), t("set.leftSub"), sw(settings.get("left"), (v) => settings.set("left", v), t("set.left"))),
    row(t("set.reduce"), t("set.reduceSub"), sw(settings.get("reduce"), (v) => settings.set("reduce", v), t("set.reduce"))),
    row(t("set.wake"), t("set.wakeSub"), sw(settings.get("wake"), (v) => settings.set("wake", v), t("set.wake"))),
  ));

  // Feedback
  const vol = h("input", { type: "range", min: 0, max: 1, step: 0.05, value: settings.get("volume"), class: "su-range", "aria-label": t("set.volume") });
  vol.addEventListener("input", () => settings.set("volume", Number(vol.value)));
  vol.addEventListener("change", () => api.sound("tap"));
  body.append(sec(t("set.feedback"),
    row(t("set.sounds"), null, sw(settings.get("sounds"), (v) => settings.set("sounds", v), t("set.sounds"))),
    row(t("set.volume"), null, vol),
    row(t("set.haptics"), t("set.hapticsSub"), sw(settings.get("haptics"), (v) => settings.set("haptics", v), t("set.haptics"))),
  ));

  // Alerts: calm first, then per severity
  const prefs = settings.get("alerts");
  const grid = h("div", { class: "su-alerts" }, h("span"), h("span", { text: t("set.show") }), h("span", { text: t("set.sound") }), h("span", { text: t("set.vibrate") }));
  for (const sev of ["critical", "warning", "caution", "info"]) {
    grid.append(h("b", { class: "su-sev", data: { sev }, text: t("sev." + sev) }));
    for (const k of ["show", "sound", "vibrate"]) {
      grid.append(sw(prefs[sev][k], (v) => { const p = structuredClone(settings.get("alerts")); p[sev][k] = v; settings.set("alerts", p); }, `${t("sev." + sev)} ${t("set." + k)}`));
    }
  }
  body.append(sec(t("set.alerts"),
    row(t("set.calm"), t("set.calmSub"), sw(settings.get("calm"), (v) => settings.set("calm", v), t("set.calm"))),
    grid));

  // Connection
  const link = api.link();
  const pcName = demo ? t("set.demoPc") : (link.pc && link.pc.name) || "—";
  const switchBtn = h("button", { class: "su-btn", type: "button", text: demo ? t("set.leaveDemo") : t("set.switch") });
  switchBtn.addEventListener("click", async () => {
    if (demo) { location.href = location.pathname; return; }
    if (canSwitchPC()) { close(); switchPC(); return; } // the app has its own PC chooser
    if (confirm(t("set.switchConfirm"))) { await forgetHere(); location.replace(location.pathname); }
  });
  body.append(sec(t("set.connection"),
    row(pcName, demo ? t("set.demoSub") : t("link." + (link.conn || "connecting")) + (link.latency != null ? ` · ${link.latency} ms` : ""), switchBtn)));
  body.append(h("p", { class: "su-foot", text: t("set.about") }));

  document.body.append(wrap);
  requestAnimationFrame(() => wrap.classList.add("on"));
  return close;
}
