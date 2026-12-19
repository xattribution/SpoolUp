// Deck settings, kept per device in localStorage. settings.get(k), set(k, v), on(k, fn).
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
  alerts: {
    info: { show: true, sound: true, vibrate: false },
    caution: { show: true, sound: true, vibrate: true },
    warning: { show: true, sound: true, vibrate: true },
    critical: { show: true, sound: true, vibrate: true },
  },
};

export function createSettings() {
  const ev = emitter();
  const saved = kv.get("settings", {});
  const values = { ...DEFAULTS, ...saved, alerts: { ...DEFAULTS.alerts, ...(saved.alerts || {}) } };
  return {
    get: (k) => values[k],
    all: () => ({ ...values }),
    set(k, v) {
      values[k] = v;
      kv.set("settings", values);
      ev.emit(k, v);
      ev.emit("*", k, v);
    },
    on: ev.on,
  };
}
