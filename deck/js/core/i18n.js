// Translations: English, Spanish, French and German. The deck's own strings live in
// deck/i18n/extras.json; data/i18n.json (shared with the core and the apps) is merged on top
// when present. Both may be {lang: {key: text}} or {key: {lang: text}}.
// t("key", {n: 3}) fills {n}; a missing key falls back to English, then to the key itself.
import { DATA } from "./util.js";

export const LANGS = ["en", "es", "fr", "de"];
const table = { en: {}, es: {}, fr: {}, de: {} };
let lang = "en";

function merge(src) {
  if (!src || typeof src !== "object") return;
  if (src.strings) src = src.strings;
  const byLang = LANGS.some((l) => src[l] && typeof src[l] === "object" && !Array.isArray(src[l]));
  if (byLang) { for (const l of LANGS) Object.assign(table[l], src[l] || {}); return; }
  for (const key in src) {
    const v = src[key];
    if (v && typeof v === "object") for (const l of LANGS) if (typeof v[l] === "string") table[l][key] = v[l];
  }
}

async function load(url) {
  try { const r = await fetch(url, { cache: "no-cache" }); return r.ok ? await r.json() : null; } catch { return null; }
}

export async function initI18n(base, setting) {
  merge(await load(base + "i18n/extras.json"));
  merge(await load(DATA + "i18n.json"));
  setLang(setting);
}
export function setLang(setting) {
  const nav = (navigator.language || "en").slice(0, 2).toLowerCase();
  lang = setting && setting !== "auto" ? setting : LANGS.includes(nav) ? nav : "en";
  document.documentElement.lang = lang;
}
export const getLang = () => lang;

export function t(key, args) {
  let s = table[lang][key] ?? table.en[key] ?? key;
  if (args) s = s.replace(/\{(\w+)\}/g, (_, k) => (args[k] != null ? args[k] : ""));
  return s;
}

/**
 * A theme's own strings ({en: {...}, es: {...}, fr: {...}, de: {...}}), kept under the
 * theme's namespace: key "mc" of theme "ironclad" is "ironclad.mc" in the table, so a theme
 * can never change the deck's own words by accident.
 */
export function addStrings(ns, src) {
  if (!src || typeof src !== "object") return;
  for (const l of LANGS) for (const k in src[l] || {}) table[l][ns + "." + k] = src[l][k];
}
/** A theme string, falling back to the deck's own key of the same name. */
export function tns(ns, key, args) {
  const full = ns + "." + key;
  return table[lang][full] != null || table.en[full] != null ? t(full, args) : t(key, args);
}
/** A localized field of a data entry: entry.i18n[lang] may be a string or {label, short, text}. */
export function tr(entry, field = "label") {
  if (!entry) return "";
  const x = entry.i18n && entry.i18n[lang];
  if (lang !== "en" && x) {
    // a short label falls back to the translated label, never to English (themes wrap long ones)
    if (typeof x === "string") return x;
    if (x[field]) return x[field];
    if (field === "short" && x.label) return x.label;
  }
  return entry[field] || (field === "short" ? entry.label : "") || "";
}
