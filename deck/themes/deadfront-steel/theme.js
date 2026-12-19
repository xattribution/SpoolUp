// Deadfront Steel — a fixed console of black glass in a machined steel frame. Legends are dark
// until their lamp lights them; cool white and ice-blue light the panel, and red, amber and
// green appear only when they mean something. The console itself is shared with Deadfront
// Brass (../deadfront-common/); this file is the steel: palette, sounds and haptics.
// Implements the theme contract in deck/README.md.
import { makeTheme } from "../deadfront-common/shell.js";
import { strings as common } from "../deadfront-common/strings.js";

const T = makeTheme("steel");
export const { views, presentAlerts, ambient, mountShell } = T;
export const strings = common;

export const meta = {
  id: "deadfront-steel", name: "Deadfront Steel", version: 1, by: "SpoolUp",
  description: "A dead-front console: black glass in a machined steel frame, legends that stay dark until lit, faders and a panel-bus dial.",
};

const BC = '"Barlow Condensed", "Saira SC", system-ui, sans-serif';
export const tokens = {
  bg: "#07090c", bg2: "#10151b", panel: "#0b1016", "panel-solid": "#0d1218",
  line: "rgba(190, 220, 245, .14)", "line-2": "rgba(190, 220, 245, .28)",
  text: "#e8f3ff", "text-2": "#a9bccd", dim: "#6c7f91", accent: "#5cc8ff",
  ok: "#4fe592", caution: "#ffb43c", danger: "#ff4c4f", info: "#eaf5ff",
  font: BC, "font-num": '"Big Shoulders Display", ' + BC, radius: "4px",
};

// Clean electronic tones: short sine and square blips, a two-tone chime, a warble.
const blip = (f, at = 0, len = 0.05, level = 0.12, wave = "sine") => ({ wave, f, len, level, at, attack: 0.003 });
export const sounds = {
  tap: [blip(2200, 0, 0.022, 0.07), blip(1100, 0.004, 0.03, 0.05, "triangle")],
  detent: [blip(1600, 0, 0.018, 0.08, "square"), blip(800, 0.002, 0.025, 0.05)],
  tick: [blip(2600, 0, 0.012, 0.045, "square")],
  lever: [blip(420, 0, 0.06, 0.12, "triangle"), blip(1400, 0.05, 0.03, 0.07, "square"), blip(700, 0.12, 0.09, 0.12, "triangle")],
  cover: [blip(300, 0, 0.08, 0.1, "triangle"), blip(1800, 0.02, 0.03, 0.04)],
  refused: [blip(220, 0, 0.12, 0.1, "square"), blip(196, 0.14, 0.16, 0.1, "square")],
  arm: [{ wave: "sine", f: [500, 1500], len: 0.8, level: 0.05, attack: 0.05 }],
  armed: [blip(1760, 0, 0.07, 0.11), blip(2637, 0.07, 0.12, 0.09)],
  nav: [blip(1320, 0, 0.03, 0.06)],
  ack: [blip(990, 0, 0.05, 0.1), blip(660, 0.05, 0.08, 0.08)],
  qjump: [{ wave: "sine", f: [180, 1400], len: 1.2, level: 0.1, attack: 0.08 }, { wave: "triangle", f: [90, 60], len: 1, level: 0.12, at: 0.15 }],
  info: [blip(1568, 0, 0.18, 0.1), blip(2093, 0.14, 0.3, 0.08)],
  caution: [blip(1047, 0, 0.22, 0.13), blip(784, 0.24, 0.36, 0.13)],
  warning: [0, 1, 2].flatMap((i) => [blip(1175, i * 0.2, 0.12, 0.12, "square")]).map((x) => ({ ...x, lp: 2600 })),
  critical: [0, 1, 2, 3].flatMap((i) => [{ wave: "square", f: [880, 1320], len: 0.16, level: 0.08, at: i * 0.34, lp: 3000 }, { wave: "square", f: [1320, 880], len: 0.16, level: 0.08, at: i * 0.34 + 0.17, lp: 3000 }]),
  online: [blip(880, 0, 0.08, 0.09), blip(1320, 0.09, 0.14, 0.09)],
  offline: [blip(1320, 0, 0.08, 0.09), blip(660, 0.09, 0.2, 0.09)],
};
export const haptics = {
  tap: [8], detent: [6, 20, 6], tick: [4], lever: [10, 30, 18], cover: [16], refused: [30, 40, 30], arm: [5], armed: [24], nav: [6], ack: [12],
  info: [16], caution: [50], warning: [90, 70, 90], critical: [300, 120, 300, 120, 300],
};
