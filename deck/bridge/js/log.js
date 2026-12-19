// The activity bar at the bottom (the latest line) and its drawer: the core's last 200 lines,
// filterable by level and text, following new lines while scrolled to the end.
import { h, icon, setText, setData, setAttr, show } from "./dom.js";
import { t, clock } from "./i18n.js";
import { button, setLabel, copyDiagnostics } from "./kit.js";

export function mountLog(root) {
  const lastTime = h("span", { class: "lb-time" });
  const lastText = h("span", { class: "lb-text" });
  const warnChip = h("span", { class: "lb-warn", hidden: true });
  const chev = icon("chevronUp", "lb-chev");
  const label = h("span", { class: "lb-label" });
  const bar = h("button", { type: "button", class: "logbar", "aria-expanded": "false" }, icon("pulse", "lb-ico"), label, lastTime, lastText, warnChip, chev);

  const lines = h("ol", { class: "lines" });
  const empty = h("p", { class: "lines-empty", hidden: true });
  const chipAll = h("button", { type: "button", class: "chip", "aria-pressed": "true" });
  const chipWarn = h("button", { type: "button", class: "chip", "aria-pressed": "false" });
  const search = h("input", { type: "search", class: "search", spellcheck: "false" });
  const title = h("h2", { class: "dr-title" });
  const close = h("button", { type: "button", class: "icon-btn" }, icon("chevronDown"));
  const diag = button(t("diag.copy"), { kind: "ghost", size: "sm", ico: "copy", onClick: (b) => copyDiagnostics(b) });
  diag.classList.add("dr-diag");
  const drawer = h("section", { class: "drawer", "aria-hidden": "true" },
    h("header", { class: "dr-head" }, title,
      h("div", { class: "chips", role: "group" }, chipAll, chipWarn),
      h("label", { class: "search-box" }, icon("search", "search-ico"), search), diag, close),
    h("div", { class: "dr-body" }, lines, empty));
  root.append(drawer, bar);

  let open = false;
  let level = "all";
  let query = "";
  let data = [];
  const setOpen = (v) => {
    open = v;
    setData(drawer, "open", v ? "1" : null);
    setAttr(drawer, "aria-hidden", v ? "false" : "true");
    setAttr(bar, "aria-expanded", String(v));
    setAttr(bar, "title", t(v ? "log.close" : "log.open"));
    if (v) { draw(true); }
  };
  bar.addEventListener("click", () => setOpen(!open));
  close.addEventListener("click", () => setOpen(false));
  document.addEventListener("keydown", (e) => { if (e.key === "Escape" && open && !document.querySelector(".sheet[data-open]")) setOpen(false); });
  chipAll.addEventListener("click", () => { level = "all"; chips(); draw(true); });
  chipWarn.addEventListener("click", () => { level = "warn"; chips(); draw(true); });
  search.addEventListener("input", () => { query = search.value.trim().toLowerCase(); draw(true); });
  const chips = () => { setAttr(chipAll, "aria-pressed", String(level === "all")); setAttr(chipWarn, "aria-pressed", String(level === "warn")); };

  const keyOf = (l) => `${l.at}|${l.level}|${l.text}`;
  const match = (l) => (level === "all" || l.level === "warn" || l.level === "error") && (!query || l.text.toLowerCase().includes(query));
  const row = (l) => h("li", { class: "line", "data-level": l.level || "info" },
    h("time", { text: clock(l.at) }), h("i", { class: "lv" }), h("span", { text: l.text }));

  // Redraws only what changed: lines are appended while the filter stays the same.
  let drawn = [];
  function draw(full) {
    if (!open) return;
    const body = lines.parentElement;
    const atEnd = body.scrollHeight - body.scrollTop - body.clientHeight < 24;
    const want = data.filter(match);
    const same = !full && drawn.length <= want.length && drawn.every((k, i) => k === keyOf(want[i]));
    if (same) for (const l of want.slice(drawn.length)) lines.append(row(l));
    else lines.replaceChildren(...want.map(row));
    drawn = want.map(keyOf);
    setText(empty, data.length ? t("log.nomatch") : t("log.empty"));
    show(empty, !want.length);
    if (full || atEnd) body.scrollTop = body.scrollHeight;
  }

  return {
    update(st) {
      data = st.log || [];
      const last = data[data.length - 1];
      setText(lastTime, last ? clock(last.at) : "");
      setText(lastText, last ? last.text : t("log.empty"));
      setData(bar, "level", last?.level || null);
      const warns = data.filter((l) => l.level === "warn" || l.level === "error").length;
      setText(warnChip, warns ? String(warns) : ""); show(warnChip, warns > 0);
      setAttr(warnChip, "title", t("log.warn"));
      setText(label, t("log.title"));
      setText(title, t("log.title"));
      setText(chipAll, t("log.all")); setText(chipWarn, t("log.warn"));
      setAttr(search, "placeholder", t("log.filter")); setAttr(search, "aria-label", t("log.filter"));
      setAttr(close, "aria-label", t("log.close"));
      setLabel(diag, t("diag.copy"));
      setAttr(bar, "title", t(open ? "log.close" : "log.open"));
      draw(false);
    },
    close() { if (open) setOpen(false); },
  };
}
