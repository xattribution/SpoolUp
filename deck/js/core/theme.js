// Theme loading. A theme lives in deck/themes/<id>/ as theme.js + theme.css and is listed in
// deck/themes/themes.json. See deck/README.md for the contract a theme implements.
import { fetchJSON } from "./util.js";
import { addStrings } from "./i18n.js";

let link = null;
let applied = [];

export async function listThemes() {
  const j = await fetchJSON("themes/themes.json");
  return (j && j.themes) || [{ id: "meridian", name: "Meridian" }];
}

/** Load a theme's module and stylesheet; resolves once the CSS is applied. */
export async function loadTheme(id) {
  const mod = await import(`../../themes/${id}/theme.js`);
  await new Promise((resolve) => {
    const next = document.createElement("link");
    next.rel = "stylesheet";
    next.href = `themes/${id}/theme.css`;
    next.onload = next.onerror = () => resolve();
    document.head.appendChild(next);
    if (link) link.remove();
    link = next;
  });
  applyTokens(mod.tokens || {});
  if (mod.strings) addStrings(id, mod.strings);
  document.documentElement.dataset.theme = id;
  return mod;
}

/** Tokens become CSS custom properties on :root: {"bg": "#000"} → --bg. The last theme's go first. */
export function applyTokens(tokens) {
  const root = document.documentElement.style;
  for (const k of applied) root.removeProperty("--" + k);
  applied = Object.keys(tokens);
  for (const k in tokens) root.setProperty("--" + k, tokens[k]);
}
