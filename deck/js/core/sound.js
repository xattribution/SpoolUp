// UI sounds synthesized with Web Audio; there are no sound files. A theme supplies a palette:
//   { name: [tone, ...] }   tone = {wave, f: hz | [from, to], len: s, level: 0..1, at: s,
//                                   attack: s, lp: hz | [from, to]}
// Names the core plays: tap, ok, refused, arm, armed, nav, info, caution, warning, critical,
// online, offline. Themes can add their own and call api.sound(name).
// Browsers only start audio after a touch, so the context is created on the first one.

const DEFAULT = {
  tap: [{ wave: "triangle", f: [1180, 880], len: 0.06, level: 0.35 }],
  ok: [],
  refused: [{ wave: "square", f: 196, len: 0.08, level: 0.12 }, { wave: "square", f: 196, len: 0.08, level: 0.12, at: 0.11 }],
  arm: [{ wave: "sine", f: [500, 900], len: 0.12, level: 0.2 }],
  armed: [{ wave: "sine", f: 660, len: 0.08, level: 0.3 }, { wave: "sine", f: 990, len: 0.14, level: 0.3, at: 0.07 }],
  nav: [{ wave: "sine", f: [1400, 1000], len: 0.04, level: 0.15 }],
  info: [{ wave: "sine", f: 880, len: 0.16, level: 0.25 }],
  caution: [{ wave: "triangle", f: 660, len: 0.14, level: 0.3 }, { wave: "triangle", f: 660, len: 0.14, level: 0.3, at: 0.2 }],
  warning: [{ wave: "square", f: 880, len: 0.12, level: 0.16 }, { wave: "square", f: 660, len: 0.12, level: 0.16, at: 0.15 }],
  critical: [0, 0.18, 0.36].map((at) => ({ wave: "sawtooth", f: [1040, 1240], len: 0.13, level: 0.14, at, lp: 3200 })),
  online: [523, 659, 784].map((f, i) => ({ wave: "sine", f, len: 0.12, level: 0.22, at: i * 0.07 })),
  offline: [{ wave: "sine", f: [600, 280], len: 0.28, level: 0.22 }],
};

export function createSound(settings) {
  let ctx = null, master = null, palette = { ...DEFAULT };
  const unlock = () => {
    if (ctx) { if (ctx.state === "suspended") ctx.resume().catch(() => {}); return; }
    const AC = window.AudioContext || window.webkitAudioContext;
    if (!AC) return;
    ctx = new AC();
    master = ctx.createGain();
    master.connect(ctx.destination);
  };
  for (const e of ["pointerdown", "keydown"]) document.addEventListener(e, unlock, { capture: true, passive: true });

  function tone(t, t0) {
    const o = ctx.createOscillator(), g = ctx.createGain();
    const [f0, f1] = Array.isArray(t.f) ? t.f : [t.f, t.f];
    const at = t0 + (t.at || 0), len = t.len || 0.1, atk = t.attack ?? 0.004;
    o.type = t.wave || "sine";
    o.frequency.setValueAtTime(f0, at);
    if (f1 !== f0) o.frequency.exponentialRampToValueAtTime(Math.max(1, f1), at + len);
    g.gain.setValueAtTime(0.0001, at);
    g.gain.exponentialRampToValueAtTime(Math.max(0.0002, t.level ?? 0.3), at + atk);
    g.gain.exponentialRampToValueAtTime(0.0001, at + len);
    let node = o;
    if (t.lp) {
      const [l0, l1] = Array.isArray(t.lp) ? t.lp : [t.lp, t.lp];
      const f = ctx.createBiquadFilter();
      f.type = "lowpass"; f.frequency.setValueAtTime(l0, at);
      if (l1 !== l0) f.frequency.exponentialRampToValueAtTime(l1, at + len);
      node.connect(f); node = f;
    }
    node.connect(g); g.connect(master);
    o.start(at); o.stop(at + len + 0.02);
  }

  return {
    setPalette(p) { palette = { ...DEFAULT, ...(p || {}) }; },
    play(name) {
      if (!settings.get("sounds") || !ctx || document.hidden) return;
      const tones = typeof palette[name] === "function" ? palette[name]() : palette[name];
      if (!tones || !tones.length) return;
      master.gain.value = 0.6 * (settings.get("volume") ?? 0.7);
      const t0 = ctx.currentTime + 0.005;
      for (const t of tones) tone(t, t0);
    },
  };
}
