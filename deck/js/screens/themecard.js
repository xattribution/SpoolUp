// A theme card for Settings and the first-run tour: the theme's colors at once, then its live
// mini deck (the demo, paused, in a scaled-down frame that saves nothing and makes no sound).
// The frame is only for looking: the card is the button.
import { h } from "../core/util.js";
import { getLang } from "../core/i18n.js";
import { icon } from "../core/icons.js";

const W = 1280, H = 800;

export function themeCard(theme, { active = false, onPick, live = true, current = "" } = {}) {
  const p = theme.preview || {};
  const view = h("div", { class: "su-tc-view", style: { "--p-bg": p.bg || "#0a0f18", "--p-panel": p.panel || "#121a28", "--p-accent": p.accent || "#38e1ff", "--p-text": p.text || "#fff", "--p-ok": p.ok || "#3ee08f", "--p-line": p.line || "rgba(255,255,255,.14)" } },
    h("div", { class: "su-tc-still", "aria-hidden": "true" },
      h("div", { class: "su-pv-rail" }, h("i"), h("i"), h("i")),
      h("div", { class: "su-pv-main" },
        h("div", { class: "su-pv-ring" }, h("b", { text: "84" })),
        h("div", { class: "su-pv-col" }, h("i", { class: "su-pv-on" }), h("i"), h("i", { class: "su-pv-on" })))));
  const blurb = theme.blurb ? theme.blurb[getLang()] || theme.blurb.en : "";
  if (active) view.append(h("span", { class: "su-tc-cur" }, icon("check", "su-tc-check"), h("span", { text: current })));
  const card = h("button", { class: "su-tc", type: "button", "aria-pressed": String(active), "aria-label": theme.name + (blurb ? ". " + blurb : "") },
    view,
    h("span", { class: "su-tc-meta" },
      h("b", { class: "su-tc-name", text: theme.name }),
      blurb ? h("span", { class: "su-tc-blurb", text: blurb }) : null));
  card.addEventListener("click", () => onPick && onPick(theme.id));

  if (live && !document.documentElement.classList.contains("reduce-data")) {
    const q = new URLSearchParams({ preview: "", demo: "combat", pause: "", theme: theme.id, station: "combat", lang: getLang() });
    const frame = h("iframe", { class: "su-tc-frame", title: theme.name, tabindex: "-1", "aria-hidden": "true", loading: "lazy", src: "index.html?" + q.toString().replace(/=(&|$)/g, "$1") });
    frame.style.width = W + "px"; frame.style.height = H + "px";
    frame.addEventListener("load", () => setTimeout(() => view.classList.add("is-live"), 450));
    view.append(frame);
    const fit = () => { const k = view.clientWidth / W; if (k > 0) frame.style.transform = `scale(${k})`; };
    if (typeof ResizeObserver === "function") new ResizeObserver(fit).observe(view);
    requestAnimationFrame(fit);
  }
  return card;
}
