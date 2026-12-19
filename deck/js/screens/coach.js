// The first-run tour: three short cards over the deck the first time it opens paired (and
// with ?coach). Skippable at every step, shown once. It presses nothing; the last step picks
// the theme, which the deck behind it shows at once.
import { h } from "../core/util.js";
import { t } from "../core/i18n.js";
import { icon } from "../core/icons.js";
import { themeCard } from "./themecard.js";

export function showCoach({ settings, themes, done }) {
  if (document.querySelector(".su-coach")) return;
  const steps = [
    { key: "live", ico: "live" },
    { key: "st", ico: "stations" },
    { key: "look", ico: "palette" },
  ];
  let i = 0;
  const title = h("h1", { class: "su-co-title", id: "su-co-title" });
  const sub = h("p", { class: "su-co-sub" });
  const extra = h("div", { class: "su-co-extra" });
  const count = h("span", { class: "su-co-count" });
  const dots = h("span", { class: "su-co-dots", "aria-hidden": "true" }, ...steps.map(() => h("i")));
  const glyph = h("span", { class: "su-co-glyph", "aria-hidden": "true" });
  const skip = h("button", { class: "su-btn su-co-skip", type: "button", text: t("coach.skip") });
  const next = h("button", { class: "su-btn su-co-next", type: "button" });
  const card = h("div", { class: "su-co-card", role: "dialog", "aria-modal": "true", "aria-labelledby": "su-co-title" },
    h("div", { class: "su-co-top" }, glyph, h("div", { class: "su-co-head" }, title, sub)),
    extra,
    h("footer", { class: "su-co-foot" }, h("span", { class: "su-co-prog" }, dots, count), h("span", { class: "su-co-btns" }, skip, next)));
  const wrap = h("div", { class: "su-coach" }, h("div", { class: "su-co-scrim" }), card);

  function finish() {
    done && done();
    removeEventListener("keydown", key);
    wrap.classList.remove("on");
    setTimeout(() => wrap.remove(), 300);
  }
  function show() {
    const st = steps[i];
    title.textContent = t(`coach.${st.key}Title`);
    sub.textContent = t(`coach.${st.key}Sub`);
    glyph.textContent = ""; glyph.append(icon(st.ico, "su-co-ico"));
    count.textContent = t("coach.step", { n: i + 1, total: steps.length });
    [...dots.children].forEach((d, k) => d.classList.toggle("on", k === i));
    next.textContent = i === steps.length - 1 ? t("coach.done") : t("coach.next");
    skip.hidden = i === steps.length - 1;
    extra.textContent = "";
    card.dataset.step = st.key;
    if (st.key === "look") {
      const grid = h("div", { class: "su-co-themes" });
      const draw = () => {
        grid.textContent = "";
        for (const th of themes) grid.append(themeCard(th, { active: th.id === settings.get("theme"), current: t("set.current"), onPick: (id) => { settings.set("theme", id); draw(); } }));
      };
      draw();
      extra.append(grid);
    }
    next.focus({ preventScroll: true });
  }
  const key = (e) => { if (e.key === "Escape") finish(); };
  skip.addEventListener("click", finish);
  next.addEventListener("click", () => { if (i < steps.length - 1) { i++; show(); } else finish(); });
  addEventListener("keydown", key);
  document.body.append(wrap);
  show();
  requestAnimationFrame(() => wrap.classList.add("on"));
}
