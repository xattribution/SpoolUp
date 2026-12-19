// Deck settings, kept per device in localStorage. settings.get(k), set(k, v), on(k, fn).
// override(k, v) changes a value for this visit only (?theme=, ?lang=, ?station= links for
// demos, tests and screenshots); set(k, v) by the player drops the override and saves.
import { kv, emitter } from "./util.js";

export const DEFAULTS = {
  theme: "meridian",
  lang: "auto",            // auto | en | es | fr | de
  follow: true,            // show the station that fits what the player is doing in game
  sounds: true,
  volume: 0.7,
  haptics: true,
  wake: true,              // keep the screen on
  large: false,            // larger text
  dim: 0,                  // night dim: 0, 0.3 or 0.55
  left: false,             // left-handed: navigation and primary controls swap sides
  calm: false,             // calm alerts: steady colors, nothing flashes, pulses or strobes
  reduce: false,           // reduce motion (also on when the system asks for it)
  alerts: {
    info: { show: true, sound: true, vibrate: false },
    caution: { show: true, sound: true, vibrate: true },
    warning: { show: true, sound: true, vibrate: true },
    critical: { show: true, sound: true, vibrate: true },
  },
};

const REMOVED_THEMES = ["chrysalis", "solstice"];

export function createSettings() {
  const ev = emitter();
  const saved = kv.get("settings", {});
  const values = { ...DEFAULTS, ...saved, alerts: { ...DEFAULTS.alerts, ...(saved.alerts || {}) } };
  // themes that were removed in 3.0: a deck that had one picked comes back to Meridian
  if (REMOVED_THEMES.includes(values.theme)) { values.theme = DEFAULTS.theme; kv.set("settings", values); }
  const over = {};
  return {
    get: (k) => (k in over ? over[k] : values[k]),
    all: () => ({ ...values, ...over }),
    /** Is k overridden for this visit? */
    overridden: (k) => k in over,
    set(k, v) {
      const was = k in over ? over[k] : values[k];
      delete over[k];
      values[k] = v;
      kv.set("settings", values);
      if (was !== v || typeof v === "object") { ev.emit(k, v); ev.emit("*", k, v); }
    },
    override(k, v) { over[k] = v; ev.emit(k, v); ev.emit("*", k, v); },
    on: ev.on,
  };
}
