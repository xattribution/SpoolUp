// Number formats the way the game's HUD shows them. Each returns {v, u} (value and unit) so a
// theme can set the unit smaller; text(x) joins them. Unknown values come back as {v: "—"}.
import { isNum } from "./util.js";
import { getLang } from "./i18n.js";

const DASH = "—";
const none = (u = "") => ({ v: DASH, u, unknown: true });
const fixed = (n, d) => n.toLocaleString(getLang(), { minimumFractionDigits: d, maximumFractionDigits: d });

export const text = (x) => (x.u ? `${x.v} ${x.u}` : x.v);

/** Distances like the HUD: 850 m, 12.4 km, 8.21 Mm, 18.4 Gm. */
export function distance(m) {
  if (!isNum(m)) return none("km");
  const a = Math.abs(m);
  if (a < 1000) return { v: fixed(m, 0), u: "m" };
  if (a < 1e6) return { v: fixed(m / 1e3, a < 1e4 ? 2 : 1), u: "km" };
  if (a < 1e9) return { v: fixed(m / 1e6, a < 1e7 ? 2 : 1), u: "Mm" };
  return { v: fixed(m / 1e9, a < 1e10 ? 2 : 1), u: "Gm" };
}
/** Altitude: meters below 10 km, then km. */
export function altitude(m) {
  if (!isNum(m)) return none("m");
  if (Math.abs(m) < 10000) return { v: fixed(Math.round(m), 0), u: "m" };
  return { v: fixed(m / 1000, 1), u: "km" };
}
export function speed(ms) {
  if (!isNum(ms)) return none("m/s");
  if (Math.abs(ms) >= 1e5) return { v: fixed(Math.round(ms / 1000), 0), u: "km/s" };
  return { v: fixed(Math.round(ms), 0), u: "m/s" };
}
export function vspeed(ms) {
  if (!isNum(ms)) return none("m/s");
  const r = Math.round(ms * 10) / 10;
  return { v: (r > 0 ? "+" : r < 0 ? "−" : "") + fixed(Math.abs(r), Math.abs(r) < 10 ? 1 : 0), u: "m/s" };
}
export const heading = (d) => (isNum(d) ? { v: String(Math.round(((d % 360) + 360) % 360) || 0).padStart(3, "0"), u: "°" } : none("°"));
export const gforce = (g) => (isNum(g) ? { v: fixed(g, 1), u: "G" } : none("G"));
export const percent = (r) => (isNum(r) ? { v: String(Math.round(r * 100)), u: "%" } : none("%"));
export const pressure = (p) => (isNum(p) ? { v: fixed(p, 2), u: "atm" } : none("atm"));
export const temp = (c) => (isNum(c) ? { v: fixed(c, Math.abs(c) < 100 ? 1 : 0), u: "°C" } : none("°C"));
export const bpm = (b) => (isNum(b) ? { v: String(Math.round(b)), u: "BPM" } : none("BPM"));
export const credits = (n) => (isNum(n) ? { v: Math.round(n).toLocaleString(getLang()), u: "aUEC" } : none("aUEC"));
export const count = (n) => (isNum(n) ? { v: String(Math.round(n)), u: "" } : none());
export const ms = (n) => (isNum(n) ? { v: String(Math.round(n)), u: "ms" } : none("ms"));
export const fps = (n) => (isNum(n) ? { v: String(Math.round(n)), u: "fps" } : none("fps"));

/** Durations: 0:42, 12:07, 1:04:09. */
export function duration(s) {
  if (!isNum(s)) return none();
  s = Math.max(0, Math.round(s));
  const hh = Math.floor(s / 3600), mm = Math.floor((s % 3600) / 60), ss = s % 60;
  const p = (n) => String(n).padStart(2, "0");
  return { v: hh ? `${hh}:${p(mm)}:${p(ss)}` : `${mm}:${p(ss)}`, u: "" };
}
