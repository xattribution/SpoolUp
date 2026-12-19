// Deadfront Brass — the same fixed console made by an instrument house: cream enamel, engraved
// brass bezels with knurled rims, Art Deco numerals on guilloché dials, and deep green glass
// jewels. A light theme; the night-dim setting turns the enamel to a warm oxblood dark. The
// console itself is shared with Deadfront Steel (../deadfront-common/); this file is the brass:
// palette, sounds (bells and a telegraph) and haptics. Implements deck/README.md's contract.
import { makeTheme } from "../deadfront-common/shell.js";
import { strings as common } from "../deadfront-common/strings.js";

const T = makeTheme("brass");
export const { views, presentAlerts, ambient, mountShell } = T;
export const strings = common;

export const meta = {
  id: "deadfront-brass", name: "Deadfront Brass", version: 1, by: "SpoolUp",
  description: "A dead-front console in cream enamel and engraved brass: guilloché dials, Art Deco numerals, green glass jewels and a telegraph.",
};

const JO = '"Jost", "Saira", system-ui, sans-serif';
export const tokens = {
  bg: "#e9e1cf", bg2: "#ddd3bd", panel: "#f3ecdc", "panel-solid": "#f1e9d7",
  line: "rgba(80, 58, 22, .18)", "line-2": "rgba(80, 58, 22, .34)",
  text: "#1e1a12", "text-2": "#4f4636", dim: "#7d7260", accent: "#0f7a4c",
  ok: "#0f7a4c", caution: "#a85f00", danger: "#b3211a", info: "#1b55a8",
  font: JO, "font-num": '"Cormorant Garamond", Georgia, serif', radius: "6px",
};

// A struck bell (a sine and two quieter partials) and the telegraph's mechanical clack.
const bell = (f, at = 0, level = 0.16, len = 1.3) => [
  { wave: "sine", f, len, level, at, attack: 0.003 },
  { wave: "sine", f: f * 2.76, len: len * 0.4, level: level * 0.28, at, attack: 0.002 },
  { wave: "sine", f: f * 5.4, len: len * 0.16, level: level * 0.1, at, attack: 0.001 },
];
const clack = (at = 0, lvl = 1) => [
  { wave: "square", f: [1900, 500], len: 0.014, level: 0.12 * lvl, lp: 4200, at },
  { wave: "triangle", f: [260, 140], len: 0.05, level: 0.22 * lvl, at: at + 0.004 },
];
export const sounds = {
  tap: [...clack(0, 0.7)],
  detent: [...clack(0, 0.8), ...clack(0.035, 0.4)],
  tick: [...clack(0, 0.35)],
  lever: [...clack(0, 1), ...clack(0.09, 0.8), ...bell(1318.5, 0.12, 0.05, 0.4)],
  cover: [{ wave: "triangle", f: [180, 110], len: 0.1, level: 0.25 }, ...clack(0.06, 0.5)],
  refused: [...bell(311, 0, 0.1, 0.5), ...bell(262, 0.16, 0.1, 0.6)],
  arm: [{ wave: "sine", f: [260, 520], len: 0.7, level: 0.05, attack: 0.1 }],
  armed: [...clack(0, 1), ...bell(1568, 0.03, 0.1, 0.8)],
  nav: [...clack(0, 0.45)],
  ack: [...clack(0, 0.9), ...bell(784, 0.04, 0.07, 0.4)],
  qjump: [...clack(0, 1), ...clack(0.12, 1), ...bell(523.3, 0.25, 0.12, 1.6), ...bell(784, 0.45, 0.1, 1.6), { wave: "triangle", f: [110, 70], len: 1.2, level: 0.1, at: 0.2 }],
  info: [...bell(1046.5, 0, 0.12), ...bell(1318.5, 0.2, 0.1)],
  // the telegraph's double ring
  caution: [...clack(0, 1), ...bell(880, 0.03, 0.15, 1.1), ...bell(880, 0.33, 0.13, 1.2)],
  warning: [...clack(0, 1), ...bell(698.5, 0.03, 0.18, 1), ...bell(698.5, 0.25, 0.16, 1), ...clack(0.6, 1), ...bell(698.5, 0.63, 0.18, 1), ...bell(698.5, 0.85, 0.16, 1.2)],
  critical: [0, 1, 2, 3, 4, 5].flatMap((i) => bell(i % 2 ? 740 : 988, i * 0.17, 0.2, 0.5)),
  online: [...bell(659.3, 0, 0.1), ...bell(987.8, 0.14, 0.09)],
  offline: [...bell(523.3, 0, 0.1), ...bell(392, 0.16, 0.1)],
};
export const haptics = {
  tap: [10], detent: [8, 24, 8], tick: [5], lever: [12, 40, 20], cover: [18], refused: [30, 50, 30], arm: [6], armed: [28], nav: [7], ack: [14],
  info: [20], caution: [40, 60, 40], warning: [80, 60, 80, 160, 80, 60, 80], critical: [260, 100, 260, 100, 260, 100, 260],
};
