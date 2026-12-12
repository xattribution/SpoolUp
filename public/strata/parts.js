// parts.js: what stands on a plate. A panel is its instruments (the mode dial, the shield
// ring, the reticle, the gear lever, the power beams) and clusters of keys, and a key is
// found by its picture, its color and its shape before its name:
//   the picture      the deck's own icon for the button
//   the color        the button's family (red weapons, blue travel, green ship, amber caution)
//   the shape        a cut key is tapped, a key with a lamp in its corner keeps a state, a
//                    round-ended key is held, one framed in hazard stripes is not to be
//                    touched by accident, a key in two halves steps down and up
// No key carries a line of color along an edge: the color is in the picture, and a state
// is the whole key.
//   the size         what the layout gives it room for
// Where the maker has one, a thing with a face or a track (a dial, a ring, a lever, a
// beam) stands in a mount of the maker's metal, and its face, its slots and its keys are
// wells cut into that mount; clusters of keys stand on the glass itself.
// A part is { zones, paint }: a zone is one touchable shape with the button it presses, and
// paint draws what is not a zone. deck.js places the parts and binds the zones.
(function () {
  'use strict';
  const ST = window.Strata, { Path, rgba, groove, frost, fill, stroke, dot, clamp, TAU } = ST.DRAW, ICON = ST.ICON;
  const HEAD = 24, GAP = 8, MINKEY = 76, GUARD = 7, MOUNT = 7;
  const isB = o => Boolean(o) && typeof o === 'object' && typeof o.id === 'string' && typeof o.keys === 'string';
  const rect = (x, y, w, h) => ({ x, y, w, h });
  const box4 = r => Path.rect(r.x, r.y, r.w, r.h);
  const pill = r => Path.round([[r.x, r.y], [r.x + r.w, r.y], [r.x + r.w, r.y + r.h], [r.x, r.y + r.h]], Math.min(r.w, r.h) / 2, true);
  const inset = (r, d) => rect(r.x + d, r.y + d, r.w - 2 * d, r.h - 2 * d);
  const sector = (cx, cy, r0, r1, a0, a1) => new Path(Path.arc(cx, cy, r1, r1, a0, a1).p.concat(r0 > 0.5 ? Path.arc(cx, cy, r0, r0, a1, a0).p : [[cx, cy]]), true);
  const ring = (cx, cy, r0, r1) => new Path(Path.arc(cx, cy, r1, r1, 0, TAU, 48).p.concat(Path.arc(cx, cy, r0, r0, TAU, 0, 48).p), true);
  const disc = (cx, cy, r) => new Path(Path.arc(cx, cy, r, r, 0, TAU, 40).p.slice(0, 40), true);
  const round = (cx, cy, r) => new Path(Path.arc(cx, cy, r, r, 0, TAU, 128).p.slice(0, 128), true);   // a large circle, round to the eye

  ST.parts = function (K) {
    const { mk, c, B, DARK, C, S, tr, up, say, sayFit, fitText, hatch, lookOf } = K;
    const famOf = b => c[b.color] || null;
    const stateful = b => Boolean(b.state) && typeof b.state.group === 'string';
    const behave = (b, danger) => (danger || b.style === 'danger' ? 'danger' : stateful(b) && typeof b.state.set !== 'boolean' ? 'toggle' : b.mode === 'hold' ? 'hold' : 'tap');
    const nameOf = b => up(tr(b.label || b.id));
    const head = (x, s, bx, by, w, dim) => {
      const tx = bx, r = sayFit(x, B.label, s, tx, by + 13, Math.max(40, w - 34), 12.5, { col: c.etch, a: dim ? 0.55 : 0.95 });
      if (tx + r.width + 12 < bx + w) groove(x, Path.line([tx + r.width + 10, by + 8], [bx + w, by + 8]), { etch: c.etch, ea: 0.22, w: 1 });
    };
    // the mount an instrument stands in, and the wells cut into it
    const MT = typeof mk.mount === 'function' && typeof mk.well === 'function';
    const bed = (x, b, dim) => { if (MT) mk.mount(x, rect(b.x - MOUNT, b.y - MOUNT, b.w + 2 * MOUNT, b.h + 2 * MOUNT), dim ? 0.5 : 1); };
    const well = (x, sh, dim) => { if (MT) mk.well(x, sh, dim ? 0.55 : 1); };
    const slot = (x, r, dim) => well(x, pill(r), dim);
    const seat = (zones, subs) => { if (MT) { for (const z of zones) if (z.draw === drawKey || z.local) z.sock = true; for (const p of subs || []) p.sock = true; } return zones; };
    function stripes(x, shape, r, col, inner) {
      x.save(); x.beginPath(); shape.trace(x); if (inner) { inner.trace(x); x.clip('evenodd'); } else x.clip(); x.fillStyle = rgba(DARK, 0.9); x.fillRect(r.x, r.y, r.w, r.h);
      x.strokeStyle = rgba(col, 0.95); x.lineWidth = 4; x.lineCap = 'butt'; x.beginPath();
      for (let d = -r.h; d < r.w + r.h; d += 11) { x.moveTo(r.x + d, r.y + r.h); x.lineTo(r.x + d + r.h, r.y); } x.stroke(); x.restore();
    }
    // The glass under a control: solid in its color when the game says it is on, hatched
    // when the deck only counted, pale hatch when the game isn't saying.
    function glass(x, sh, look, quiet) {
      const q = x.canvas._dpr;
      if (look.kind === 'on') { fill(x, sh, look.col, 1); return true; }
      frost(x, sh, { col: c.etch, a: look.kind === 'unbound' ? 0.05 : quiet ? 0.09 : 0.15, dpr: q });
      if (look.kind === 'assumed') hatch(x, sh, look.col, 0.36, 7, 1.6); else if (look.kind === 'unknown') hatch(x, sh, c.etch, 0.16, 9, 1.2);
      return false;
    }
    const rim = (x, sh, look, fam, lit) => {
      if (K.hc() && !lit) stroke(x, sh, c.ink, look.kind === 'unbound' ? 0.3 : 0.8, 1.3);
      if (look.kind === 'asked') stroke(x, sh, fam || c.ink, 0.95, 2);
      if (look.refused) stroke(x, sh, c.red, 1, 2);
    };

    // ---------- a key
    function drawKey(x, z, dim) {
      const b = z.btn, sh = z.shape, look = z.look ? z.look() : lookOf(b), fam = look.blocked ? null : famOf(b), off = look.kind === 'unbound' || Boolean(look.blocked), tog = z.be === 'toggle';
      // what a guarded key says stands inside its frame
      const r = z.be === 'danger' ? inset(z.r, GUARD - 2) : z.r;
      if (z.sock && look.kind !== 'on') well(x, sh, dim);
      const lit = glass(x, sh, look, z.quiet), al = (off ? 0.42 : 1) * (dim ? 0.62 : 1), ink = lit ? DARK : c.ink, icol = lit ? DARK : fam || c.ink;
      if (tog && !lit) { const lamp = mk.keyPilot(r); if (look.kind === 'assumed') stroke(x, lamp, look.col, 0.95, 1.2); else stroke(x, lamp, c.etch, 0.55, 1); }
      if (z.be === 'hold' && !lit) stroke(x, pill(inset(r, 4)), fam || c.etch, fam ? 0.7 : 0.45, 1.2);
      // a guarded key: hazard stripes all the way around it, as the frame of a switch guard
      if (z.be === 'danger') stripes(x, sh, z.r, c.amber, z.bare ? pill(inset(z.r, GUARD)) : mk.keyShape(inset(z.r, GUARD)));
      const cx = r.x + r.w / 2, name = z.icon, pl = tog && !mk.pilotRight ? 19 : 13, pr = tog && mk.pilotRight ? 18 : 10;
      const word = !dim && (look.kind === 'assumed' || look.kind === 'unknown' || off || look.refused) ? look.word : '';
      if (!z.label) { if (name) ICON.draw(x, name, cx, r.y + r.h / 2, clamp(Math.min(r.w, r.h) * 0.58, 18, z.max || 40), icol, al, 2.8); }
      else if (z.form === 'bar' || (z.form !== 'tile' && (r.w >= r.h * 1.9 || r.h < 58))) {
        // a low key keeps its picture small and close, so its name has the width
        const low = r.h < 46, gap = low ? 6 : 9, s = name ? (low ? 17 : clamp(r.h * 0.52, 20, z.max || 36)) : 0, lx = r.x + (low ? pl - 4 : pl) + (s ? s + gap : 0), room = r.x + r.w - (low ? pr - 3 : pr) - lx, cy = r.y + r.h / 2;
        if (name) ICON.draw(x, name, lx - gap - s / 2, cy, s, icol, al);
        const fl = fitText(z.label, room, z.size || clamp(r.h * 0.3, 13, 15), B.label, r.h >= 58 && !word), lh = fl.size * 1.14, y0 = cy + fl.size * 0.36 - (fl.lines.length - 1) * lh / 2 - (word ? 7 : 0);
        fl.lines.forEach((t, i) => say(x, B.label, t, lx, y0 + i * lh, { size: fl.size, track: fl.track, squeeze: fl.squeeze, col: ink, a: al }));
        if (word) sayFit(x, B.word, word, lx, y0 + (fl.lines.length - 1) * lh + fl.size * 0.95, room, 11.5, { col: lit ? DARK : look.wcol });
      } else {
        // the name stays; a state's word goes under it where the key is tall enough for both
        const under = word && name && r.h >= 96 ? 15 : 0, shown = word && !under && !name ? word : z.label;
        const fl = fitText(shown, r.w - 10, z.size || (name ? clamp(r.h * 0.125, 12, 15) : 14.5), B.label, r.h >= 74 || !name), lh = fl.size * 1.14, th = fl.lines.length * lh + under, room = r.h - th - 12;
        if (name) ICON.draw(x, name, cx, r.y + 7 + room / 2, clamp(Math.min(room * 0.84, r.w * 0.56), 18, z.max || (r.h > 120 ? 68 : 46)), icol, al);
        const y0 = name ? r.y + r.h - (z.bare ? r.h * 0.15 : z.be === 'hold' ? Math.max(14, r.h * 0.13) : 8) - under - (fl.lines.length - 1) * lh : r.y + r.h / 2 + fl.size * 0.36 - (fl.lines.length - 1) * lh / 2;
        fl.lines.forEach((t, i) => say(x, B.label, t, cx, y0 + i * lh, { size: fl.size, track: fl.track, squeeze: fl.squeeze, col: shown === word && !lit ? look.wcol : ink, a: al * (name ? 0.9 : 1), align: 'center' }));
        if (under) sayFit(x, B.word, word, cx, y0 + (fl.lines.length - 1) * lh + 14, r.w - 12, 11.5, { align: 'center', col: lit ? DARK : look.wcol });
      }
      rim(x, sh, look, fam, lit);
      if (!dim) K.tell(z.el, look);
    }
    const key = (btn, r, o) => { o = o || {}; const be = o.be || behave(btn, o.danger); return Object.assign({ btn, r, be, bare: Boolean(o.shape), shape: o.shape || (be === 'hold' ? pill(r) : mk.keyShape(r)), label: o.label === undefined ? nameOf(btn) : o.label, icon: o.icon === undefined ? ICON.of(btn) : o.icon, draw: drawKey }, o.more); };

    // ---------- a key in two halves: one name, a step down on the left and up on the right
    const PAIRS = [[/^(.*\S)\s*[−–-]$/, /^(.*\S)\s*\+$/, ['−', '+']], [/^(.*\S)\s+left$/i, /^(.*\S)\s+right$/i, ['chev-left', 'chev-right']], [/^prev(?:ious)?\s+(.*)$/i, /^next\s+(.*)$/i, ['chev-left', 'chev-right']]];
    function pairOf(a, b) {
      for (const [lo, hi, marks] of PAIRS) for (const [p, q] of [[a, b], [b, a]]) { const m = lo.exec(p.label || ''), n = hi.exec(q.label || ''); if (m && n && m[1].toLowerCase() === n[1].toLowerCase()) return { lo: p, hi: q, stem: m[1], marks }; }
      return null;
    }
    function drawHalf(x, z, dim) {
      const look = lookOf(z.btn), fam = famOf(z.btn), col = look.blocked ? c.etch : fam || c.ink, mx = z.r.x + z.r.w / 2 + z.lean, my = z.r.y + z.r.h / 2, a = (look.kind === 'unbound' || look.blocked ? 0.42 : 1) * (dim ? 0.62 : 1);
      if (!ICON.draw(x, z.mark, mx, my, clamp(z.r.h * 0.5, 20, 30), col, a, 3.2)) say(x, B.fig, z.mark, mx, my + 10, { size: 30, align: 'center', col, a });
      if (look.kind === 'asked') { x.save(); x.beginPath(); z.whole.trace(x); x.clip(); fill(x, z.shape, col, 0.32); x.restore(); stroke(x, z.whole, col, 0.9, 1.6); }
      if (look.refused) stroke(x, z.whole, c.red, 1, 2);
      if (!dim) K.tell(z.el, look);
    }
    function rocker(pair, r, o) {
      o = o || {}; const whole = mk.keyShape(r), h2 = r.w / 2, lean = Math.min(26, r.w * 0.16) - h2 / 2;
      const half = (btn, i) => ({ btn, r: rect(r.x + i * h2, r.y, h2, r.h), shape: box4(rect(r.x + i * h2, r.y, h2, r.h)), whole, mark: pair.marks[i], lean: i ? -lean : lean, draw: drawHalf });
      const label = up(tr(o.label || pair.stem)), icon = o.icon === undefined ? ICON.of(pair.hi) : o.icon, plain = /^chev-|^$/.test(icon || '');
      return { zones: [half(pair.lo, 0), half(pair.hi, 1)], paint(x, dim) {
        if (this.sock) well(x, whole, dim);
        frost(x, whole, { col: c.etch, a: 0.15, dpr: x.canvas._dpr }); if (K.hc()) stroke(x, whole, c.ink, 0.8, 1.3);
        const lock = Boolean(lookOf(pair.hi).blocked && lookOf(pair.lo).blocked), cx = r.x + r.w / 2, room = r.w - 104, a = (lock ? 0.42 : 1) * (dim ? 0.62 : 1), fam = lock ? c.etch : famOf(pair.hi);
        if (!plain && r.h >= 54) { ICON.draw(x, icon, cx, r.y + r.h * 0.36, Math.min(26, r.h * 0.4), fam || c.ink, a); sayFit(x, B.label, label, cx, r.y + r.h - 9, room, 11.5, { align: 'center', a: a * 0.9 }); }
        else { const fl = fitText(label, room, 13, B.label, r.h >= 50), lh = fl.size * 1.14, y0 = r.y + r.h / 2 + fl.size * 0.36 - (fl.lines.length - 1) * lh / 2; fl.lines.forEach((t, i) => say(x, B.label, t, cx, y0 + i * lh, { size: fl.size, track: fl.track, squeeze: fl.squeeze, align: 'center', a: a * 0.92 })); }
      } };
    }
    // a switch on the deck itself: every value is written, the one in force is solid
    function segments(sw, r) {
      const whole = mk.keyShape(r), z = { r, shape: whole, local: true, name: tr(sw.label || sw.group), tap: () => C.flip(sw), draw(x, zz, dim) {
        const n = sw.values.length, w = r.w / n, now = C.switchVal(sw.group);
        if (z.sock) well(x, whole, dim);
        frost(x, whole, { col: c.etch, a: 0.15, dpr: x.canvas._dpr });
        sw.values.forEach((v, i) => { const on = v === now, sr = rect(r.x + i * w, r.y, w, r.h);
          if (on) { x.save(); x.beginPath(); whole.trace(x); x.clip(); fill(x, box4(sr), c.accent, 1); x.restore(); }
          sayFit(x, B.label, up(tr(String(v).charAt(0).toUpperCase() + String(v).slice(1))), sr.x + w / 2, r.y + r.h / 2 + 5, w - 12, 13.5, { align: 'center', col: on ? DARK : c.ink, a: (on ? 1 : 0.72) * (dim ? 0.62 : 1) }); });
        if (K.hc()) stroke(x, whole, c.ink, 0.8, 1.3);
        if (!dim && z.el) { z.el.dataset.state = 'off'; z.el.dataset.word = up(tr(String(now).charAt(0).toUpperCase() + String(now).slice(1))); }
      } };
      return z;
    }

    // ---------- a cluster of keys, flowed as the layout spans them
    // `per` is how many keys of the cluster's smallest size go in a row; without it the
    // layout's own columns stand, fewer where the width can't hold them. A short key goes
    // under a short key where the row has a tall one beside them.
    function flowOf(sec, w, per) {
      const many = sec.cols > 8, base = many ? 8 : sec.cols, its = [], src = sec.items, dflt = many ? 1 : base >= 6 ? 2 : 1;
      const sw = a => (many ? 1 : Array.isArray(a.span) && a.span[0] > 0 ? a.span[0] : dflt), sh = a => (Array.isArray(a.span) && a.span[1] > 1 ? Math.min(3, Math.round(a.span[1])) : 1);
      for (let i = 0; i < src.length; i++) {
        const a = src[i], b = src[i + 1], pair = a.btn && b && b.btn ? pairOf(a.btn, b.btn) : null;
        if (pair) { its.push({ pair, sw: sw(a) + sw(b), sh: sh(a) }); i++; } else its.push(a.local ? { local: a.local, sw: Math.max(sw(a), base >= 6 ? 3 : 2), sh: 1 } : { btn: a.btn, sw: sw(a), sh: sh(a) });
      }
      const least = Math.min.apply(null, its.map(it => (it.pair ? it.sw / 2 : it.sw))), room = Math.max(1, Math.floor((w + GAP) / (MINKEY + GAP)));
      let cols = per ? per * least : base; if (!per && cols / least > room) cols = room * least;
      const rows = []; let row = null;
      for (const it of its) {
        const wide = Math.min(it.sw, cols), last = row && row.items[row.items.length - 1];
        if (last && it.sh === 1 && row.h > 1 && last.sw === wide && last.stack[0].sh === 1 && last.stack.length < row.h) { last.stack.push(it); continue; }
        if (!row || row.used + wide > cols + 0.01) rows.push(row = { items: [], used: 0, h: 1 });
        row.items.push({ sw: wide, stack: [it] }); row.used += wide; row.h = Math.max(row.h, it.sh);
      }
      return { cols, rows, least, units: rows.reduce((n, q) => n + q.h, 0), wide: Math.max.apply(null, rows.map(q => q.used)) / least, all: its.reduce((n, it) => n + it.sw, 0) / least };
    }
    const headOf = sec => (sec.title || sec.lead ? HEAD : 0);
    const needOf = (sec, w, cell, per) => { const f = flowOf(sec, w, per); return headOf(sec) + f.units * cell + (f.units - 1) * GAP; };
    const wideOf = (sec, per) => flowOf(sec, 4000, per).wide;   // in keys of the smallest size
    // the flow that gives a cluster its largest keys in a box: how many to a row, how tall
    function fit(sec, w, h, maxCell) {
      let best = null; const most = Math.min(14, Math.ceil(flowOf(sec, 4000).all));
      for (let per = 1; per <= most; per++) {
        const f = flowOf(sec, w, per), cell = Math.min(maxCell, (h - headOf(sec) - (f.units - 1) * GAP) / f.units), kw = Math.min((w + GAP) / f.wide - GAP, cell * 1.75);
        if (cell < 44 || kw < 64) continue;
        const end = f.rows[f.rows.length - 1], ragged = f.rows.length > 1 && end.used < f.rows[0].used * 0.6 ? 0.85 : 1, score = kw * Math.min(cell, kw) * ragged;
        if (!best || score > best.score * 0.99) best = { per, cell, score, w: f.wide * (kw + GAP) - GAP, h: headOf(sec) + f.units * cell + (f.units - 1) * GAP };
      }
      return best;
    }
    function keys(sec, b, cell, per, mid, full) {
      const f = flowOf(sec, b.w, per), zones = [], subs = [], danger = sec.style === 'danger';
      const unit = Math.min((b.w + GAP) / f.cols, full ? 4000 : (cell * 1.75 + GAP) / f.least);
      const used = unit * f.wide * f.least - GAP, bx = b.x + (mid ? Math.max(0, (b.w - used) / 2) : 0);
      let y = b.y + headOf(sec);
      const one = (it, r) => { if (it.pair) { const p = rocker(it.pair, r); subs.push(p); zones.push.apply(zones, p.zones); } else if (it.local) zones.push(segments(it.local, r)); else zones.push(key(it.btn, r, { danger })); };
      for (const row of f.rows) {
        const h = row.h * cell + (row.h - 1) * GAP; let xx = bx;
        for (const slot of row.items) {
          const r = rect(xx, y, unit * slot.sw - GAP, h), n = slot.stack.length, each = (h + GAP) / n - GAP; xx += unit * slot.sw;
          slot.stack.forEach((it, i) => one(it, n > 1 ? rect(r.x, r.y + i * (each + GAP), r.w, each) : r));
        }
        y += h + GAP;
      }
      return { zones, subs, paint(x, dim) { if (sec.title) head(x, up(tr(sec.title)), bx, b.y, used, dim); for (const p of subs) p.paint(x, dim); } };
    }

    // ---------- the instruments
    const centered = (b, top, foot) => { const hh = b.h - top - (foot || 0), R = Math.min(b.w, hh) / 2 - (MT ? 7 : 2); return { cx: b.x + b.w / 2, cy: b.y + top + hh / 2, R }; };
    const I = {};

    // The mode dial, in three rings. In the middle the key that swaps the master mode; around
    // it the two master modes, the one in force solid; outside, the operator modes that
    // master mode has, each its own button, the one in force solid. A mode the game
    // wouldn't take now (weapons without power) is dim and says why.
    I.rotary = { minW: 262, minH: 294, aspect: 0.95, maxW: 500, build(sec, b) {
      const it = sec.item, hub = isB(it.hub) ? it.hub : null, D = C.dial(it), opts = D.options, n = opts.length || 1, { cx, cy, R } = centered(b, HEAD);
      const rc = hub ? Math.max(22, R * 0.18) : 0, r0 = R * 0.54, half = TAU / n / 2, gap = n > 1 ? 0.02 : 0, rm = (r0 + 5 + R) / 2, zones = [], shown = [];
      const stand = (m, here) => (here ? { kind: m.how === 'on' ? 'on' : 'assumed', col: c.accent, word: up(tr(m.how === 'on' ? 'ON' : 'ASSUMED')) } : m.how === 'unknown' ? { kind: 'unknown', col: c.etch, word: up(tr('NOT KNOWN')) } : null);
      opts.forEach((o, i) => { const am = -Math.PI / 2 + i * TAU / n, shape = n > 1 ? sector(cx, cy, r0 + 5, R, am - half + gap, am + half - gap) : ring(cx, cy, r0 + 5, R), btn = o.btn;
        zones.push({ btn, shape, r: shape.bounds(), draw(x, z, dim) {
          const st = C.dial(it).options.find(q => q.btn === btn) || o, look = lookOf(btn), fam = famOf(btn), col = fam || c.accent;
          const mine = st.now ? { kind: st.how === 'on' ? 'on' : 'assumed', col, word: up(tr(st.how === 'on' ? 'ON' : 'ASSUMED')) } : look, lit = glass(x, shape, mine);
          const mx = cx + Math.cos(am) * rm, my = cy + Math.sin(am) * rm, s = clamp((R - r0) * 0.44, 20, 40), a = (!lit && (look.kind === 'unbound' || look.blocked) ? 0.42 : 1) * (dim ? 0.62 : 1);
          const room = Math.min(R - r0 - 4, 2 * rm * Math.sin(Math.min(half, 1.2))) - 14, why = look.blocked && !dim && R - r0 >= 64 ? look.word : '', up2 = why ? 6 : 0;
          ICON.draw(x, ICON.of(btn), mx, my - 7 - up2, s, lit ? DARK : look.blocked ? c.etch : fam || c.ink, a);
          sayFit(x, B.label, nameOf(btn), mx, my + s / 2 + 6 - up2, room, 11.5, { align: 'center', col: lit ? DARK : c.ink, a: a * 0.92 });
          if (why) sayFit(x, B.word, why, mx, my + s / 2 + 19 - up2, room, 10.5, { align: 'center', col: lit ? DARK : c.etch });
          rim(x, shape, look, fam, lit); if (!dim) K.tell(z.el, st.now ? mine : look);
        } }); });
      // a master mode: its own button where the layout has one, else only shown
      const master = (which, a0, a1, ty) => { const shape = sector(cx, cy, rc + (rc ? 4 : 0), r0 - 3, a0 + 0.035, a1 - 0.035), btn = D.set[which];
        const draw = (x, z, dim) => {
          const m = C.dial(it).master, look = btn ? lookOf(btn) : { kind: 'off', col: c.ink, word: '' }, mine = stand(m, m.val === which) || look, lit = glass(x, shape, mine), size = clamp((r0 - rc) * 0.4, 13, 22);
          say(x, B.mark, which.toUpperCase(), cx, cy + ty * (rc + r0) / 2 + size * 0.36, { size, align: 'center', col: lit ? DARK : c.ink, a: (mine.kind === 'unknown' ? 0.7 : 1) * (dim ? 0.62 : 1) });
          rim(x, shape, look, null, lit); if (!dim && z) K.tell(z.el, mine);
        };
        if (btn) zones.push({ btn, shape, r: shape.bounds(), draw }); else shown.push(draw); };
      master('scm', Math.PI, TAU, -1); master('nav', 0, Math.PI, 1);
      if (hub) { const shape = disc(cx, cy, rc); zones.push({ btn: hub, shape, r: shape.bounds(), draw(x, z, dim) {
        const look = lookOf(hub), a = dim ? 0.62 : 1; glass(x, shape, look); stroke(x, shape, c.etch, 0.5, 1.2);
        ICON.draw(x, ICON.of(hub), cx, cy, clamp(rc * 1.05, 20, 36), c.ink, a);
        rim(x, shape, look, null, false); if (!dim) K.tell(z.el, look);
      } }); }
      return { zones, paint(x, dim) { bed(x, b, dim); well(x, round(cx, cy, R + 4), dim); head(x, up(tr(it.label || 'Operator mode')), b.x, b.y, b.w, dim); for (const d of shown) d(x, null, dim); } };
    } };

    // The shield ring: four arcs about the ship and two inside them; a tap on a face sends
    // the shields there, the ship in the middle evens them out.
    I.shields = { minW: 290, minH: 330, aspect: 0.92, maxW: 520, build(sec, b) {
      const it = sec.item, faces = it.faces && typeof it.faces === 'object' ? it.faces : {}, foot = isB(it.power) ? 56 : 0, { cx, cy, R } = centered(b, HEAD, foot), zones = [];
      const face = (btn, am, span, ri, ro, lr) => { if (!isB(btn)) return; const shape = sector(cx, cy, R * ri, R * ro, am - span / 2, am + span / 2), fam = famOf(btn) || c.green;
        zones.push({ btn, shape, r: shape.bounds(), draw(x, z, dim) {
          const look = lookOf(btn), a = (look.blocked ? 0.42 : 1) * (dim ? 0.62 : 1), hot = look.kind === 'asked';
          if (hot) fill(x, shape, fam, 1); else frost(x, shape, { col: c.etch, a: look.blocked ? 0.08 : 0.17, dpr: x.canvas._dpr });
          if (!hot) stroke(x, shape, look.blocked ? c.etch : fam, look.blocked ? 0.4 : 0.8, 1.4);
          sayFit(x, B.label, nameOf(btn), cx + Math.cos(am) * R * lr, cy + Math.sin(am) * R * lr + 4.5, R * 0.42, 12, { align: 'center', col: hot && lr > ri && lr < ro ? DARK : c.ink, a: a * 0.9 });
          rim(x, shape, Object.assign({}, look, { kind: hot ? 'off' : look.kind }), fam, false); if (!dim) K.tell(z.el, look);
        } }); };
      face(faces.front, -Math.PI / 2, 1.26, 0.77, 1, 0.885); face(faces.right, 0, 1.26, 0.77, 1, 0.6); face(faces.back, Math.PI / 2, 1.26, 0.77, 1, 0.885); face(faces.left, Math.PI, 1.26, 0.77, 1, 0.6);
      face(faces.top, -Math.PI * 0.75, 1.1, 0.5, 0.71, 0.605); face(faces.bottom, Math.PI * 0.25, 1.1, 0.5, 0.71, 0.605);
      if (isB(it.reset)) { const shape = disc(cx, cy, R * 0.4); zones.push({ btn: it.reset, shape, r: shape.bounds(), draw(x, z, dim) {
        const look = lookOf(it.reset), a = dim ? 0.62 : 1; glass(x, shape, look, true); stroke(x, shape, c.etch, 0.45, 1.2);
        ICON.draw(x, 'ship', cx, cy - R * 0.06, R * 0.42, c.ink, a * 0.95); sayFit(x, B.label, nameOf(it.reset), cx, cy + R * 0.3, R * 0.6, 11.5, { align: 'center', col: c.etch, a });
        rim(x, shape, look, null, false); if (!dim) K.tell(z.el, look);
      } }); }
      if (foot) seat([zones[zones.push(key(it.power, rect(cx - Math.min(110, b.w / 2), b.y + b.h - 48, Math.min(220, b.w), 48), { form: 'bar' })) - 1]]);
      return { zones, paint(x, dim) {
        bed(x, b, dim); well(x, round(cx, cy, R + 4), dim);
        head(x, up(tr(it.label || 'Shields')), b.x, b.y, b.w, dim);
        if (!dim && S.live && S.shield !== undefined) { const low = S.shield < 25; say(x, B.value, K.num(S.shield), b.x + b.w, b.y + HEAD + 30, { size: 30, align: 'right', col: low ? c.amber : c.ink }); }
      } };
    } };

    // The reticle: the hostile in the middle, back on its left half and on on its right;
    // every other kind of target is a key in two halves.
    I.targeting = { minW: 320, minH: 300, aspect: 1.02, maxW: 600, build(sec, b) {
      const it = sec.item, corners = it.corners && typeof it.corners === 'object' ? Object.values(it.corners).filter(isB) : [], others = corners.concat(isB(it.sub) ? [it.sub] : []), n = others.length;
      const side = b.w >= (b.h - HEAD) * 1.3, rows = side ? n : Math.ceil(n / 2), rh = n ? clamp(side ? (b.h - HEAD + GAP) / n - GAP : 50, 44, 58) : 0;
      const area = side ? rect(b.x, b.y + HEAD, Math.min(b.h - HEAD, b.w * 0.5), b.h - HEAD) : rect(b.x, b.y + HEAD, b.w, b.h - HEAD - rows * (rh + GAP));
      const cx = area.x + area.w / 2, cy = area.y + area.h / 2, R = Math.min(area.w, area.h) / 2 - (MT ? 9 : 6), zones = [], subs = [], red = c.red;
      const halfZone = (btn, dir) => { if (!isB(btn)) return; const whole = !isB(dir > 0 ? it.prev : it.next), shape = whole ? disc(cx, cy, R) : sector(cx, cy, 0, R, dir > 0 ? -Math.PI / 2 : Math.PI / 2, dir > 0 ? Math.PI / 2 : Math.PI * 1.5);
        zones.push({ btn, shape, r: shape.bounds(), draw(x, z, dim) {
          const look = lookOf(btn), a = dim ? 0.62 : 1;
          if (look.kind === 'asked') fill(x, shape, famOf(btn) || red, 0.34);
          ICON.draw(x, dir > 0 ? 'chev-right' : 'chev-left', cx + dir * R * 0.7, cy, clamp(R * 0.34, 22, 40), c.ink, a, 3.2);
          if (look.refused) stroke(x, shape, c.red, 1, 2); if (!dim) K.tell(z.el, look);
        } }); };
      halfZone(it.prev, -1); halfZone(it.next, 1);
      others.forEach((p, i) => {
        const w = side ? b.w - area.w - 14 : (b.w - GAP) / 2, r = side ? rect(area.x + area.w + 14, b.y + HEAD + i * (rh + GAP), w, rh) : rect(b.x + (i % 2) * (w + GAP), area.y + area.h + GAP + Math.floor(i / 2) * (rh + GAP), n % 2 && i === n - 1 ? b.w : w, rh);
        const twin = sec.twins && sec.twins[p.id], label = String(p.label || p.id).replace(/^(prev(ious)?|next)\s+/i, '');
        if (twin) { const q = rocker({ lo: p, hi: twin, stem: label, marks: ['chev-left', 'chev-right'] }, r); subs.push(q); zones.push.apply(zones, q.zones); } else zones.push(key(p, r, { form: 'bar', label: up(tr(label)) }));
      });
      const lead = isB(it.next) ? it.next : it.prev; seat(zones, subs);
      return { zones, paint(x, dim) {
        const a = dim ? 0.62 : 1, ring = disc(cx, cy, R);
        bed(x, b, dim); well(x, round(cx, cy, R + 7), dim);
        head(x, up(tr(it.label || 'Targeting')), b.x, b.y, b.w, dim);
        frost(x, ring, { col: c.etch, a: 0.12, dpr: x.canvas._dpr }); stroke(x, ring, red, 0.85, 2);
        for (let i = 0; i < 4; i++) { const am = i * Math.PI / 2; groove(x, Path.line([cx + Math.cos(am) * R * 0.86, cy + Math.sin(am) * R * 0.86], [cx + Math.cos(am) * (R + 5), cy + Math.sin(am) * (R + 5)]), { etch: red, ea: 0.9, w: 2 }); }
        if (lead) { ICON.draw(x, 'target', cx, cy - 8, clamp(R * 0.62, 30, 76), red, a); sayFit(x, B.label, up(tr(String(lead.label || '').replace(/^(prev(ious)?|next)\s+/i, '') || 'Target')), cx, cy + R * 0.52, R * 0.9, 12.5, { align: 'center', a }); }
        for (const p of subs) p.paint(x, dim);
      } };
    } };

    // Countermeasures on the left, the missiles on the right: what is launched is large.
    I.countermeasures = { minW: 330, minH: 280, aspect: 1.2, maxW: 620, build(sec, b) {
      const it = sec.item, zones = [], subs = [], y0 = b.y + HEAD, hh = b.h - HEAD, lw = (b.w - 14) / 2, rx = b.x + lw + 14, used = new Set();
      const put = (btn, r, o) => { if (isB(btn)) { used.add(btn.id); zones.push(key(btn, r, o)); return true; } return false; };
      const small = 58, top = hh - small - GAP, tw = (lw - GAP) / 2;
      put(it.decoy, rect(b.x, y0, isB(it.noise) ? tw : lw, top), { form: 'tile', more: { max: 60, size: 13.5 } }); put(it.noise, rect(b.x + (isB(it.decoy) ? tw + GAP : 0), y0, isB(it.decoy) ? tw : lw, top), { form: 'tile', more: { max: 60, size: 13.5 } });
      put(it.panic, rect(b.x, y0 + top + GAP, lw, small), { form: 'bar' });
      const pair = isB(it.fewer) && isB(it.more) ? { lo: it.fewer, hi: it.more, stem: 'Missiles', marks: ['−', '+'] } : null, tail = [it.reset, it.pips].filter(isB), th = top - (pair ? small + GAP : 0);
      put(it.missile, rect(rx, y0, lw, th), { form: 'tile', more: { max: 60, size: 13.5 } });
      if (pair) { const q = rocker(pair, rect(rx, y0 + th + GAP, lw, small), { icon: 'missile' }); subs.push(q); zones.push.apply(zones, q.zones); used.add(it.fewer.id); used.add(it.more.id); }
      tail.forEach((t, i) => put(t, rect(rx + i * (lw + GAP) / tail.length, y0 + top + GAP, (lw + GAP) / tail.length - GAP, small), { form: 'bar', more: { size: 12 } }));
      return { zones, paint(x, dim) { head(x, up(tr(it.label || 'Countermeasures')), b.x, b.y, b.w, dim); for (const p of subs) p.paint(x, dim); } };
    } };

    // The drive: a spool about the button that engages it, lit while it is held.
    I.quantum = { minW: 220, minH: 270, aspect: 0.88, maxW: 440, build(sec, b) {
      const it = sec.item, btn = isB(it.engage) ? it.engage : sec.btns[0], { cx, cy, R } = centered(b, HEAD), fam = (btn && famOf(btn)) || c.blue, zones = [];
      const coil = new Path(Array.from({ length: 150 }, (_, i) => { const t = i / 149, a = -Math.PI / 2 + t * TAU * 3.25, r = R * (0.5 + 0.5 * t); return [cx + Math.cos(a) * r, cy + Math.sin(a) * r]; }));
      let down = false;
      if (btn) { const shape = disc(cx, cy, R * 0.44); zones.push({ btn, shape, r: shape.bounds(), wire(el, W) { const set = on => () => { if (down !== on) { down = on; W.redraw(); } }; el.addEventListener('pointerdown', set(true)); for (const e of ['pointerup', 'pointercancel', 'pointerleave']) el.addEventListener(e, set(false)); },
        draw(x, z, dim) {
          const look = lookOf(btn), lock = Boolean(look.blocked), fc = lock ? c.etch : fam, a = (look.kind === 'unbound' || lock ? 0.42 : 1) * (dim ? 0.62 : 1), hot = down || look.kind === 'asked';
          if (hot) fill(x, shape, fam, 1); else { frost(x, shape, { col: c.etch, a: 0.16, dpr: x.canvas._dpr }); stroke(x, disc(cx, cy, R * 0.44 - 5), fc, lock ? 0.4 : 0.75, 1.3); }
          stroke(x, shape, fc, lock ? 0.5 : 0.95, 2.2);
          ICON.draw(x, ICON.of(btn), cx, cy - R * 0.1, clamp(R * 0.36, 24, 54), hot ? DARK : fc, a);
          if (lock && !dim && !hot) sayFit(x, B.word, look.word, cx, cy + R * 0.36, R * 0.7, 11.5, { align: 'center', col: c.etch });
          const fl = fitText(nameOf(btn), R * 0.66, 12, B.label, true); fl.lines.forEach((t, i) => say(x, B.label, t, cx, cy + R * 0.2 + i * fl.size * 1.14, { size: fl.size, track: fl.track, squeeze: fl.squeeze, align: 'center', col: hot ? DARK : c.ink, a }));
          if (look.refused) stroke(x, shape, c.red, 1, 2.2); if (!dim) K.tell(z.el, look);
        } }); }
      return { zones, paint(x, dim) {
        bed(x, b, dim); well(x, round(cx, cy, R + 4), dim);
        head(x, up(tr(it.label || 'Quantum')), b.x, b.y, b.w, dim);
        const hot = down || (btn && lookOf(btn).kind === 'asked');
        if (hot) groove(x, coil, { col: fam, a: 0.95, lit: 1, w: 2.4, fade: 0.2 }); else groove(x, coil, { etch: fam, ea: dim ? 0.3 : 0.5, w: 1.8 });
      } };
    } };

    // where a plate has no room for the spool: the same button as a held key under its name
    I.quantum.mini = function (sec, b) {
      const it = sec.item, btn = isB(it.engage) ? it.engage : sec.btns[0], fam = (btn && famOf(btn)) || c.blue, r = rect(b.x, b.y + HEAD, b.w, b.h - HEAD);
      const z = key(btn, r, { be: 'hold', form: 'bar', more: { max: 40 } });
      return { zones: [z], paint(x, dim) { head(x, up(tr(it.label || 'Quantum')), b.x, b.y, b.w, dim); const lock = btn && lookOf(btn).blocked; stroke(x, pill(r), lock ? c.etch : fam, lock || dim ? 0.5 : 0.95, 2); } };
    };

    // Lights and doors, on a plan of the ship that shows what they are doing.
    I.hull = { minW: 340, minH: 250, aspect: 1.45, maxW: 640, build(sec, b) {
      const it = sec.item, d = it.doors && typeof it.doors === 'object' ? it.doors : {}, l = it.lock && typeof it.lock === 'object' ? it.lock : {}, zones = [], y0 = b.y + HEAD, hh = b.h - HEAD;
      const pw = Math.min(b.w * 0.38, hh * 0.78), kx = b.x + pw + 16, kw = b.x + b.w - kx, placed = new Set();
      const rowsOf = [[it.lights].filter(isB), [d.toggle, d.open, d.close].filter(isB), [l.lock, l.unlock].filter(isB)].filter(q => q.length);
      const rest = sec.btns.filter(q => !rowsOf.some(row => row.includes(q))); if (rest.length) rowsOf.push(rest.slice(0, 4));
      const rh = clamp((hh + GAP) / Math.max(1, rowsOf.length) - GAP, 46, 84);
      rowsOf.forEach((row, i) => row.forEach((q, j) => { placed.add(q.id); zones.push(key(q, rect(kx + j * (kw + GAP) / row.length, y0 + i * (rh + GAP), (kw + GAP) / row.length - GAP, rh), { form: row.length === 1 ? 'bar' : undefined })); }));
      const grp = q => (isB(q) && stateful(q) ? q.state.group : ''), how = g => (g ? C.how(g) : 'off');
      return { zones, paint(x, dim) {
        head(x, up(tr(it.label || 'Ship')), b.x, b.y, b.w, dim);
        const cx = b.x + pw / 2, cy = y0 + hh * 0.56, s = Math.min(pw * 0.52, hh * 0.4), P = (ux, uy) => [cx + ux * s, cy + uy * s], a = dim ? 0.5 : 0.8;
        const plan = Path.round([P(0, -1), P(0.17, -0.55), P(0.21, -0.1), P(0.66, 0.36), P(0.66, 0.56), P(0.21, 0.46), P(0.15, 0.9), P(-0.15, 0.9), P(-0.21, 0.46), P(-0.66, 0.56), P(-0.66, 0.36), P(-0.21, -0.1), P(-0.17, -0.55)], s * 0.07, true);
        frost(x, plan, { col: c.etch, a: 0.1, dpr: x.canvas._dpr }); stroke(x, plan, c.etch, a, 1.6);
        const lamp = how(grp(it.lights)), door = how(grp(d.toggle) || grp(d.open)), lock = how(grp(l.lock));
        const lit = h => h === 'on' || h === 'assumed', dash = h => (h === 'assumed' ? [4, 5] : null);
        if (lit(lamp)) for (const u of [-0.34, 0, 0.34]) groove(x, Path.line(P(u * 0.3, -1.08), P(u, -1.5)), { col: c.ink, a: 0.95, lit: 1, w: 2, fade: 0.5, dash: dash(lamp) });
        for (const sx of [-1, 1]) { const hinge = P(sx * 0.21, -0.02), open = lit(door), tip = open ? P(sx * 0.52, 0.1) : P(sx * 0.21, 0.3);
          groove(x, Path.line(hinge, tip), open ? { col: c.amber, a: 0.95, lit: 1, w: 2.4, fade: 0, dash: dash(door) } : { etch: c.etch, ea: 0.9, w: 2.4 }); dot(x, hinge[0], hinge[1], 2.4, open ? c.amber : c.etch, 1); }
        ICON.draw(x, lit(lock) ? 'lock' : 'unlock', cx, cy + s * 0.5, s * 0.34, lit(lock) ? c.red : c.etch, lit(lock) ? 1 : 0.5);
      } };
    } };

    // Mining: the laser's power is held up or down beside the key that fires it.
    I.mining = { minW: 320, minH: 280, aspect: 1.15, maxW: 600, build(sec, b) {
      const it = sec.item, zones = [], mods = (Array.isArray(it.modules) ? it.modules : []).filter(isB), y0 = b.y + HEAD, foot = mods.length ? 54 + GAP : 0, hh = b.h - HEAD - foot;
      const cw = Math.min(92, b.w * 0.24), sw = clamp(b.w * 0.3, 96, 150), mid = rect(b.x + cw + 12, y0, b.w - cw - sw - 24, hh), used = [];
      const put = (btn, r, o) => { if (isB(btn)) { used.push(btn); zones.push(key(btn, r, o)); } };
      const hold = (btn, r, shape) => { if (isB(btn)) { used.push(btn); zones.push(key(btn, r, { label: '', be: 'tap', shape, more: { max: 34 } })); } };
      const col = rect(b.x, y0 + 18, cw, hh - 18), whole = pill(col);
      hold(it.up, rect(col.x, col.y, cw, col.h / 2 - 2), box4(rect(col.x, col.y, cw, col.h / 2 - 2))); hold(it.down, rect(col.x, col.y + col.h / 2 + 2, cw, col.h / 2 - 2), box4(rect(col.x, col.y + col.h / 2 + 2, cw, col.h / 2 - 2)));
      const R = Math.min(mid.w, mid.h) / 2 - 4, fire = isB(it.fire) ? it.fire : null;
      if (fire) { used.push(fire); zones.push(key(fire, rect(mid.x + mid.w / 2 - R, mid.y + mid.h / 2 - R, 2 * R, 2 * R), { shape: disc(mid.x + mid.w / 2, mid.y + mid.h / 2, R), form: 'tile', more: { max: 64, size: 13.5 } })); }
      const side = [it.mode, it.laserType].filter(isB), sh = clamp((hh + GAP) / Math.max(1, side.length) - GAP, 46, 96);
      side.forEach((q, i) => put(q, rect(b.x + b.w - sw, y0 + i * (sh + GAP), sw, sh)));
      mods.forEach((q, i) => put(q, rect(b.x + i * (b.w + GAP) / mods.length, b.y + b.h - 54, (b.w + GAP) / mods.length - GAP, 54), { form: 'bar' }));
      return { zones, paint(x, dim) {
        head(x, up(tr(it.label || 'Mining')), b.x, b.y, b.w, dim);
        sayFit(x, B.label, up(tr('Laser Power')), col.x + cw / 2, y0 + 10, cw + 10, 11.5, { align: 'center', col: c.etch, a: dim ? 0.5 : 0.9 });
        x.save(); x.beginPath(); whole.trace(x); x.clip(); x.clearRect(col.x, col.y + col.h / 2 - 2, cw, 4); x.restore(); stroke(x, whole, c.etch, 0.5, 1.2);
        if (fire) stroke(x, disc(mid.x + mid.w / 2, mid.y + mid.h / 2, R + 3), famOf(fire) || c.red, 0.85, 2);
      } };
    } };

    // Salvage: two beams, how far apart they are and which way the modifier leans.
    I.salvage = { minW: 290, minH: 230, aspect: 1.3, maxW: 520, build(sec, b) {
      const it = sec.item, zones = [], subs = [], y0 = b.y + HEAD, rh = 56;
      const add = (pair, r) => { if (pair) { const q = rocker(pair, r); subs.push(q); zones.push.apply(zones, q.zones); } };
      const sp = isB(it.narrower) && isB(it.wider) ? { lo: it.narrower, hi: it.wider, stem: String(it.wider.label || '').replace(/\s*[+−–-]\s*$/, '') || 'Spacing', marks: ['−', '+'] } : null;
      const md = isB(it.left) && isB(it.right) ? { lo: it.left, hi: it.right, stem: String(it.left.label || '').replace(/\s+left$/i, '') || 'Modifier', marks: ['chev-left', 'chev-right'] } : null;
      const rows = [sp, md].filter(Boolean).length, art = rect(b.x, y0, b.w, b.h - HEAD - rows * (rh + GAP));
      add(sp, rect(b.x, art.y + art.h + GAP, b.w, rh)); add(md, rect(b.x, art.y + art.h + GAP + (sp ? rh + GAP : 0), b.w, rh));
      const loose = sec.btns.filter(q => !zones.some(z => z.btn === q)); loose.slice(0, 4).forEach((q, i) => zones.push(key(q, rect(b.x + i * (b.w + GAP) / Math.min(4, loose.length), art.y, (b.w + GAP) / Math.min(4, loose.length) - GAP, Math.min(art.h, 60)))));
      return { zones, paint(x, dim) {
        head(x, up(tr(it.label || 'Salvage')), b.x, b.y, b.w, dim);
        if (!loose.length && art.h > 50) { const cx = art.x + art.w / 2, top = art.y + 8, bot = art.y + art.h - 6, g = Math.min(54, art.w * 0.14);
          for (const sx of [-1, 1]) { groove(x, Path.line([cx + sx * g, top + 12], [cx + sx * g, bot - 8]), { col: c.amber, a: dim ? 0.5 : 0.9, lit: 1, w: 2.2, fade: 0.35 }); fill(x, Path.cham([[cx + sx * g - 11, top], [cx + sx * g + 11, top], [cx + sx * g + 7, top + 12], [cx + sx * g - 7, top + 12]], 2), c.etch, 0.7); }
          groove(x, Path.line([cx - g * 2.4, bot - 6], [cx + g * 2.4, bot - 6]), { etch: c.etch, ea: 0.7, w: 2.4 });
          ICON.draw(x, 'chev-left', cx - g - 20, (top + bot) / 2, 16, c.etch, 0.8, 3); ICON.draw(x, 'chev-right', cx + g + 20, (top + bot) / 2, 16, c.etch, 0.8, 3); }
        for (const p of subs) p.paint(x, dim);
      } };
    } };

    // The landing gear: a lever drawn down or pushed up, and the ship seen from the front.
    I.lever = { minW: 176, minH: 250, aspect: 0.46, maxW: 250, build(sec, b) {
      const it = sec.item, g = { cx: b.x + 52, yU: b.y + HEAD + 44, yD: b.y + b.h - 40 }, sx = b.x + 104 + (b.w - 104) / 2, s = clamp((b.w - 112) * 0.3, 26, 56), sy = b.y + HEAD + 26 + s * 0.6;
      // the keys of the group it was written in stand under the ship, beside the lever
      const kb = sec.keys ? rect(b.x + 112, sy + s * 0.78 + 56, b.w - 112, b.y + b.h - (sy + s * 0.78 + 56)) : null, ks = sec.keys ? Object.assign({}, sec.keys, { title: '' }) : null, rows = ks ? flowOf(ks, kb.w, 1).units : 0, tall = rows ? Math.min(84, (kb.h + GAP) / rows - GAP) : 0;
      const under = tall >= 40 ? keys(ks, kb, tall, 1, false, true) : null; if (under) seat(under.zones, under.subs);
      return { zones: under ? under.zones : [], lever: { g, r: rect(b.x, b.y + HEAD, 104, b.h - HEAD), name: up(tr(it.label || 'Landing Gear')) }, paint(x, dim) {
        const look = K.gearLook(), o = { w: 1.9, fade: 0 };
        bed(x, b, dim); slot(x, rect(g.cx - 13, g.yU - 28, 26, g.yD - g.yU + 56), dim);
        head(x, up(tr(it.label || 'Landing Gear')), b.x, b.y, b.w, dim);
        groove(x, Path.line([g.cx, g.yU - 24], [g.cx, g.yD + 24]), { etch: c.etch, ea: 0.5, w: 5 });
        for (const y of [g.yU - 24, g.yD + 24]) groove(x, Path.line([g.cx - 18, y], [g.cx + 18, y]), { etch: c.etch, ea: 0.55, w: 1.6 });
        ICON.draw(x, 'chev-up', g.cx, g.yU - 36, 14, c.etch, 0.8, 3.4); ICON.draw(x, 'chev-down', g.cx, g.yD + 36, 14, c.etch, 0.8, 3.4);
        if (look.kind === 'off' || look.kind === 'unknown') Object.assign(o, { etch: c.etch, ea: look.kind === 'off' ? 0.7 : 0.36 }); else Object.assign(o, { col: look.col, a: look.kind === 'on' ? 0.95 : 0.75, lit: 1, dash: look.kind === 'on' ? null : [5, 6] });
        K.shipFront(x, sx, sy, s, look.kind === 'transit' ? 0.5 : look.down && look.kind !== 'unknown' ? 1 : 0, o);
        // three lamps, one a leg: solid when the game says down, rings when the deck only counted
        for (const u of [-1, 0, 1]) { const lx = sx + u * s * 0.58, ly = sy + s * 0.78, ring = disc(lx, ly, 5.5); if (look.kind === 'on') fill(x, ring, look.col, 1); else stroke(x, ring, look.kind === 'off' || look.kind === 'unknown' ? c.etch : look.col, look.kind === 'off' ? 0.5 : 0.95, 1.5); }
        if (!dim) sayFit(x, B.mark, look.word, sx, sy + s * 0.78 + 34, b.w - 116, 19, { align: 'center', col: look.wcol === c.etch ? c.ink : look.wcol, a: look.wcol === c.etch ? 0.7 : 1 });
        if (dim) mk.grip(x, g.cx, look.down ? g.yD : g.yU);
        if (under) under.paint(x, dim);
      } };
    } };

    // The power beams: each level its own column, with what sets it to its ends above and
    // below the beam and its switch at the foot.
    I.power = { minW: 280, minH: 330, aspect: 0.84, maxW: 430, build(sec, b) {
      const cols = sec.cols.filter(q => q.index >= 0 && C.power[q.index]), n = cols.length || 1, cw = b.w / n, zones = [], top = b.y + 50, beams = [];
      if (sec.reset) zones.push(key(sec.reset, rect(b.x + b.w - Math.min(132, b.w * 0.42), b.y, Math.min(132, b.w * 0.42), 44), { form: 'bar', more: { size: 12.5, max: 24 } }));
      cols.forEach((q, i) => {
        const m = C.power[q.index], cx = b.x + cw * (i + 0.5), kw = Math.min(cw - 10, 124), kx = cx - kw / 2, hasT = Boolean(q.toggle);
        let yt = top + 30, yb = b.y + b.h - (hasT ? 52 : 0);
        if (q.max) { zones.push(key(q.max, rect(kx, yt, kw, 44), { label: '', icon: 'chev-max', more: { max: 30 } })); yt += 44; }
        if (q.min) { yb -= 44; zones.push(key(q.min, rect(kx, yb, kw, 44), { label: '', icon: 'chev-min', more: { max: 30 } })); }
        if (hasT) zones.push(key(q.toggle, rect(kx, b.y + b.h - 46, kw, 46), { label: '', icon: 'power', more: { max: 28 } }));
        yt += 16; yb -= 16;
        beams.push({ m, q, cx, yt, yb, cy: (yt + yb) / 2, step: (yb - yt) / (2 * m.steps), col: c[m.color] || c.accent, r: rect(cx - Math.min(cw / 2, 52), yt - 14, Math.min(cw, 104), yb - yt + 28), name: tr(q.level.label || q.level.id) });
      });
      seat(zones);
      return { zones, beams, paint(x, dim) {
        bed(x, b, dim); for (const g of beams) slot(x, rect(g.cx - 21, g.yt - 12, 42, g.yb - g.yt + 24), dim);
        head(x, up(tr('Power')), b.x, b.y + 10, b.w - (sec.reset ? Math.min(132, b.w * 0.42) + 10 : 0), dim);
        for (const g of beams) {
          const v = g.m.get(), icon = ICON.has(g.q.level.icon) ? g.q.level.icon : '';
          if (icon) ICON.draw(x, icon, g.cx - 18, top + 12, 24, g.col, dim ? 0.6 : 1); else sayFit(x, B.label, up(g.name), g.cx - 4, top + 17, cw * 0.5, 12, { align: 'right', a: dim ? 0.55 : 1 });
          if (!dim) say(x, B.fig, K.signed(v), g.cx + 2, top + 20, { size: 21, col: v ? g.col : c.etch, a: v ? 1 : 0.85 });
          groove(x, Path.line([g.cx, g.yb], [g.cx, g.yt]), { etch: c.etch, ea: 0.36, w: 2.2 });
          for (let s = -g.m.steps; s <= g.m.steps; s++) { const y = g.cy - s * g.step, h = s === 0 ? 14 : 7, on = v && s * v > 0 && Math.abs(s) <= Math.abs(v); groove(x, Path.line([g.cx - h, y], [g.cx + h, y]), on ? { col: g.col, a: 0.95, lit: 1, w: 1.6, fade: 0 } : { etch: c.etch, ea: s === 0 ? 0.7 : 0.4, w: 1.4 }); }
          if (v) groove(x, Path.line([g.cx, g.cy], [g.cx, g.cy - v * g.step]), { col: g.col, a: 0.95, lit: 1, w: 3.4, fade: 0 });
          if (dim) K.drawBead(x, g.cx, g.cy - v * g.step, g.col, 8);
        }
      } };
    } };

    // ---------- the two that lie flat: a fader and the slide that ejects
    I.fader = { strip: 92, minW: 280, build(sec, b) {
      if (b.h > 104) b = rect(b.x, b.y + (b.h - 104) / 2, b.w, 104);   // in a taller box it keeps its own height, so its name stays above its track
      const m = C.fader, x0 = b.x + 26, x1 = b.x + b.w - 26, g = { m, x0, x1, cy: b.y + HEAD + Math.max(34, (b.h - HEAD) / 2), cx: (x0 + x1) / 2, step: (x1 - x0) / (2 * m.steps), col: c[m.color] || c.accent, r: rect(x0 - 24, b.y + HEAD + Math.max(34, (b.h - HEAD) / 2) - 30, x1 - x0 + 48, 60), name: tr(m.item.label || m.item.id) };
      return { zones: [], fader: g, paint(x, dim) {
        const v = m.get();
        bed(x, b, dim); slot(x, rect(x0 - 18, g.cy - 21, x1 - x0 + 36, 42), dim);
        head(x, up(g.name), b.x, b.y, b.w - 74, dim); if (!dim) say(x, B.fig, K.signed(v), b.x + b.w - 22, b.y + 16, { size: 20, align: 'right', col: v ? g.col : c.etch, a: v ? 1 : 0.85 });
        groove(x, Path.line([x0, g.cy], [x1, g.cy]), { etch: c.etch, ea: 0.36, w: 2.2 });
        for (let s = -m.steps; s <= m.steps; s++) { const px = g.cx + s * g.step, h = s === 0 ? 14 : 7, on = v && s * v > 0 && Math.abs(s) <= Math.abs(v); groove(x, Path.line([px, g.cy - h], [px, g.cy + h]), on ? { col: g.col, a: 0.95, lit: 1, w: 1.6, fade: 0 } : { etch: c.etch, ea: s === 0 ? 0.7 : 0.4, w: 1.4 }); }
        if (v) groove(x, Path.line([g.cx, g.cy], [g.cx + v * g.step, g.cy]), { col: g.col, a: 0.95, lit: 1, w: 3.4, fade: 0 });
        if (dim) K.drawBead(x, g.cx + v * g.step, g.cy, g.col, 8);
      } };
    } };
    I.slide = { strip: 104, minW: 300, build(sec, b) {
      const g = { x0: b.x + 30, x1: b.x + b.w - 30, cy: b.y + HEAD + 48, guard: rect(b.x, b.y + HEAD + 18, Math.min(170, b.w * 0.5), 60), armed: false }, flap = mk.keyShape(g.guard), run = Path.line([g.x0, g.cy], [g.x1, g.cy]);
      return { zones: [], slide: g, paint(x, dim) {
        const on = g.armed && !dim;
        head(x, up(tr(C.eject.btn.label || 'Eject')), b.x, b.y, b.w, dim);
        if (on) { groove(x, run, { col: c.red, a: 0.9, lit: 1, dash: [6, 7], w: 2.4, fade: 0 }); } else groove(x, run, { etch: c.etch, ea: 0.4, w: 2.4 });
        stroke(x, disc(g.x1, g.cy, 16), on ? c.red : c.etch, on ? 0.95 : 0.5, 1.8); ICON.draw(x, 'eject', g.x1, g.cy, 18, on ? c.red : c.etch, on ? 1 : 0.6);
        if (on) { x.save(); x.setLineDash([4, 5]); stroke(x, flap, c.amber, 0.7, 1.2); x.restore(); return; }
        frost(x, flap, { col: c.amber, a: 0.2, dpr: x.canvas._dpr }); hatch(x, flap, c.amber, dim ? 0.3 : 0.6, 12, 4); stroke(x, flap, c.amber, 0.9, 1.4);
        if (!dim) { const t = rect(g.guard.x + g.guard.w / 2 - 44, g.guard.y + 18, 88, 24); fill(x, mk.chip(t), c.amber, 1); sayFit(x, B.label, up(tr('GUARD')), t.x + t.w / 2, t.y + 17, t.w - 10, 13, { align: 'center', col: DARK }); }
      } };
    } };

    // the icon a plate goes by on its tab: its own where the deck's panels are known, else its
    // first instrument's, else its first button's
    const SIGN = { shields: 'power-shields', targeting: 'target', countermeasures: 'decoy', quantum: 'quantum-mode', rotary: 'scm-nav', mining: 'mining', salvage: 'salvage', hull: 'doors', power: 'sliders', lever: 'gear', fader: 'speed', slide: 'eject' };
    const OWN = { pilot: 'ship', 'combat-dash': 'missile', industry: 'cargo', 'power-landing': 'gear', 'flight-assist': 'speed', targets: 'target', 'qt-systems': 'quantum-mode', modes: 'scm-nav', combat: 'decoy', crew: 'doors', 'on-foot': 'walk', comms: 'comms', emotes: 'emote' };
    const signOf = p => { if (OWN[p.id] && ICON.has(OWN[p.id])) return OWN[p.id]; const s = p.sections.find(q => q.kind !== 'keys') || p.sections[0]; if (!s) return ''; if (s.kind !== 'keys') return SIGN[s.kind] || ''; const b = s.btns.find(q => ICON.of(q)); return b ? ICON.of(b) : ''; };

    return { I, keys, key, needOf, wideOf, flowOf, fit, signOf, HEAD, GAP, MINKEY, pill, disc };
  };
})();
