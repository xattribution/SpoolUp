// The settings sheet. Everything here is kept on this device; nothing presses anything.
import { h } from "../core/util.js";
import { t, LANGS } from "../core/i18n.js";
import { icon } from "../core/icons.js";
import { forgetHere } from "../core/conn.js";

const LANG_NAMES = { auto: null, en: "English", es: "Español", fr: "Français", de: "Deutsch" };

function sw(on, onChange, label) {
  const b = h("button", { class: "st-switch", type: "button", role: "switch", "aria-checked": String(!!on), "aria-label": label }, h("i"));
  b.addEventListener("click", () => { const v = b.getAttribute("aria-checked") !== "true"; b.setAttribute("aria-checked", String(v)); onChange(v); });
  return b;
}
function seg(options, value, onChange) {
  const box = h("div", { class: "st-seg", role: "radiogroup" });
  for (const [v, label] of options) {
    const b = h("button", { type: "button", role: "radio", "aria-checked": String(v === value), text: label });
    b.addEventListener("click", () => { for (const x of box.children) x.setAttribute("aria-checked", "false"); b.setAttribute("aria-checked", "true"); onChange(v); });
    box.append(b);
  }
  return box;
}
const row = (label, sub, control) => h("div", { class: "st-row" }, h("div", { class: "st-text" }, h("b", { text: label }), sub ? h("span", { text: sub }) : null), control);

function previewCard(theme, active, onPick) {
  const p = theme.preview || {};
  const card = h("button", { class: "st-theme", type: "button", "aria-pressed": String(active), style: { "--p-bg": p.bg || "#0a0f18", "--p-panel": p.panel || "#121a28", "--p-accent": p.accent || "#38e1ff", "--p-text": p.text || "#fff", "--p-ok": p.ok || "#3ee08f", "--p-line": p.line || "rgba(255,255,255,.14)" } },
    h("div", { class: "st-prev" },
      h("div", { class: "pv-rail" }, h("i"), h("i"), h("i")),
      h("div", { class: "pv-main" },
        h("div", { class: "pv-ring" }, h("b", { text: "84" })),
        h("div", { class: "pv-col" }, h("i", { class: "pv-on" }), h("i"), h("i", { class: "pv-on" })))),
    h("div", { class: "st-theme-name" }, h("b", { text: theme.name }), active ? icon("check", "st-check") : null),
    theme.by ? h("span", { class: "st-theme-by", text: theme.by }) : null);
  card.addEventListener("click", onPick);
  return card;
}

export function openSettings({ api, settings, themes, demo }) {
  const old = document.querySelector(".st-sheet");
  if (old) { old.remove(); }
  const close = () => { wrap.classList.remove("on"); setTimeout(() => wrap.remove(), 260); };
  const body = h("div", { class: "st-body" });
  const wrap = h("div", { class: "st-sheet", role: "dialog", "aria-modal": "true", "aria-label": t("set.title") },
    h("div", { class: "st-scrim" }),
    h("div", { class: "st-panel" },
      h("header", { class: "st-head" }, h("h1", { text: t("set.title") }),
        h("button", { class: "st-close", type: "button", "aria-label": t("close") }, icon("close"))),
      body));
  wrap.querySelector(".st-scrim").addEventListener("click", close);
  wrap.querySelector(".st-close").addEventListener("click", close);
  addEventListener("keydown", function esc(e) { if (e.key === "Escape") { close(); removeEventListener("keydown", esc); } });

  const sec = (title, ...kids) => h("section", { class: "st-sec" }, h("h2", { text: title }), ...kids);

  // Theme
  const cards = h("div", { class: "st-themes" });
  for (const th of themes) cards.append(previewCard(th, th.id === settings.get("theme"), () => { if (th.id !== settings.get("theme")) { close(); settings.set("theme", th.id); } }));
  body.append(sec(t("set.theme"), cards));

  // Deck
  body.append(sec(t("set.deck"),
    row(t("set.follow"), t("set.followSub"), sw(settings.get("follow"), (v) => settings.set("follow", v), t("set.follow"))),
    row(t("set.lang"), null, seg([["auto", t("set.auto")], ...LANGS.map((l) => [l, LANG_NAMES[l]])], settings.get("lang"), (v) => { close(); settings.set("lang", v); })),
    row(t("set.large"), null, sw(settings.get("large"), (v) => settings.set("large", v), t("set.large"))),
    row(t("set.dim"), t("set.dimSub"), seg([[0, t("off")], [0.3, t("set.low")], [0.55, t("set.high")]], settings.get("dim") || 0, (v) => settings.set("dim", v))),
    row(t("set.left"), t("set.leftSub"), sw(settings.get("left"), (v) => settings.set("left", v), t("set.left"))),
    row(t("set.wake"), t("set.wakeSub"), sw(settings.get("wake"), (v) => settings.set("wake", v), t("set.wake"))),
  ));

  // Feedback
  const vol = h("input", { type: "range", min: 0, max: 1, step: 0.05, value: settings.get("volume"), class: "st-range", "aria-label": t("set.volume") });
  vol.addEventListener("input", () => settings.set("volume", Number(vol.value)));
  vol.addEventListener("change", () => api.sound("tap"));
  body.append(sec(t("set.feedback"),
    row(t("set.sounds"), null, sw(settings.get("sounds"), (v) => settings.set("sounds", v), t("set.sounds"))),
    row(t("set.volume"), null, vol),
    row(t("set.haptics"), t("set.hapticsSub"), sw(settings.get("haptics"), (v) => settings.set("haptics", v), t("set.haptics"))),
  ));

  // Alerts per severity
  const prefs = settings.get("alerts");
  const grid = h("div", { class: "st-alerts" }, h("span"), h("span", { text: t("set.show") }), h("span", { text: t("set.sound") }), h("span", { text: t("set.vibrate") }));
  for (const sev of ["critical", "warning", "caution", "info"]) {
    grid.append(h("b", { class: "sev", data: { sev }, text: t("sev." + sev) }));
    for (const k of ["show", "sound", "vibrate"]) {
      grid.append(sw(prefs[sev][k], (v) => { const p = structuredClone(settings.get("alerts")); p[sev][k] = v; settings.set("alerts", p); }, `${t("sev." + sev)} ${t("set." + k)}`));
    }
  }
  body.append(sec(t("set.alerts"), grid));

  // Connection
  const link = api.link();
  const pcName = demo ? t("set.demoPc") : (link.pc && link.pc.name) || "—";
  const switchBtn = h("button", { class: "st-btn", type: "button", text: demo ? t("set.leaveDemo") : t("set.switch") });
  switchBtn.addEventListener("click", () => {
    if (demo) { location.href = location.pathname; return; }
    if (confirm(t("set.switchConfirm"))) { forgetHere(); location.replace(location.pathname); }
  });
  body.append(sec(t("set.connection"),
    row(pcName, demo ? t("set.demoSub") : t("link." + (link.conn || "connecting")) + (link.latency != null ? ` · ${link.latency} ms` : ""), switchBtn)));
  body.append(h("p", { class: "st-foot", text: t("set.about") }));

  document.body.append(wrap);
  requestAnimationFrame(() => wrap.classList.add("on"));
  return close;
}
