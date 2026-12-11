// lenses.js: the instruments behind the glass. Three planes: the scale, the
// hands (which cast a shadow on it), and the glass. Everything drawn is a reading.
// Drake builds strip gauges and tapes in bolted boxes; Origin builds dials. A maker with a
// kit says which of the two its glass takes and how it is drawn on (kit.face).
(function () {
  'use strict';
  const DFX = window.Deadfront, { S } = DFX.DECK, { clamp, mix } = DFX.RF;
  // An attribute is written only when its value changes, so a still instrument costs nothing.
  const wr = (el, k, v) => { const c = el._a || (el._a = {}); v = String(v); if (c[k] !== v) { c[k] = v; el.setAttribute(k, v); } };
  const PI = Math.PI, RAD = PI / 180;
  const pt = (cx, cy, r, a) => [cx + r * Math.sin(a), cy - r * Math.cos(a)];        // a clockwise from 12 o'clock
  const f1 = v => v.toFixed(1);
  function arcD(cx, cy, r, a0, a1) { const p0 = pt(cx, cy, r, a0), p1 = pt(cx, cy, r, a1); return 'M' + f1(p0[0]) + ' ' + f1(p0[1]) + 'A' + r + ' ' + r + ' 0 ' + (Math.abs(a1 - a0) > PI ? 1 : 0) + ' ' + (a1 > a0 ? 1 : 0) + ' ' + f1(p1[0]) + ' ' + f1(p1[1]); }
  const INK = 'var(--f-ink)', DIM = 'var(--f-dim)', FAINT = 'var(--f-faint)', HAND = 'var(--f-hand)';
  const C = c => 'var(--f-' + c + ')';
  function T(p, x, y, s, o) { o = o || {}; const t = S('text', { x: f1(x), y: f1(y), 'font-size': o.size || 12, 'text-anchor': o.anchor || 'middle', fill: o.fill || INK, class: o.cls || '' }, p); if (o.ls) t.style.letterSpacing = o.ls; t.textContent = s; return t; }
  function tick(p, cx, cy, r0, r1, a, o) { const a0 = pt(cx, cy, r0, a), a1 = pt(cx, cy, r1, a); return S('line', Object.assign({ x1: f1(a0[0]), y1: f1(a0[1]), x2: f1(a1[0]), y2: f1(a1[1]), stroke: DIM, 'stroke-width': 1.5 }, o || {}), p); }
  class Spring { constructor(k, c, x) { this.k = k; this.c = c; this.x = x || 0; this.v = 0; }
    step(t, dt) { let n = Math.max(1, Math.ceil(dt / 8)), h = dt / n / 1000; while (n--) { this.v += ((t - this.x) * this.k - this.v * this.c) * h; this.x += this.v * h; } return this.x; } }
  const pad = (v, n) => { let s = String(Math.max(0, Math.round(v))); while (s.length < n) s = '0' + s; return s; };

  // a little ship, ours: a blunt wedge with a notched tail. Used wherever the ship is drawn.
  function shipPath(cx, cy, k) { const p = [[0, -30], [9, -16], [11, 6], [22, 20], [22, 27], [9, 23], [6, 30], [-6, 30], [-9, 23], [-22, 27], [-22, 20], [-11, 6], [-9, -16]]; return 'M' + p.map(q => f1(cx + q[0] * k) + ' ' + f1(cy + q[1] * k)).join('L') + 'Z'; }

  // ----- shared pieces, drawn in each maker's hand -----
  // dr: the strips and tapes (Drake's family of faces, for a rectangular glass) and not the
  // dials. A kit's face says `rect` for the first, and may bring the color of its hands and
  // its own flag for no data. A wide lettering face sets its figures smaller and further
  // apart, and the lines of the log smaller (fonts.fig, adv, txt).
  function styleOf(d) {
    const own = (d.mk.kit && d.mk.kit.face) || null, dr = own ? Boolean(own.rect) : d.mk.id === 'drake', f = d.mk.fonts;
    return { dr, sw: dr ? 2 : 1.1, swB: dr ? 3 : 1.8, cap: dr ? 'butt' : 'round', leg: dr ? 14 : 10.5, num: dr ? 1 : 1.08, k: d.mk.needle.k, c: d.mk.needle.c,
      hand: (own && own.hand) || INK, fig: f.fig || 1, adv: f.adv || 0.5, txt: f.txt || 1 };
  }
  // a number in a window; the digits are set one by one so they never jiggle
  function numBox(p, x, y, n, size, st, o) {
    o = o || {}; size *= st.fig; const adv = size * st.adv, w = adv * n + size * 0.5, h = size * 1.08;
    const g = S('g', {}, p);
    if (!o.bare) S('rect', { x: f1(x - w / 2), y: f1(y - h / 2), width: f1(w), height: f1(h), rx: st.dr ? 2 : h / 2, fill: 'var(--f-bg2)', stroke: st.dr ? DIM : C('dim'), 'stroke-width': st.dr ? 1.5 : 1 }, g);
    const t = S('text', { y: f1(y + size * (st.dr ? 0.36 : 0.31)), 'font-size': size, 'text-anchor': 'middle', fill: o.fill || INK, class: 'val' }, g);
    let last = null;
    return { g, t, set(s) { s = String(s); if (s === last) return; last = s; const xs = []; for (let i = 0; i < s.length; i++) xs.push(f1(x + (i - (s.length - 1) / 2) * adv)); wr(t, 'x', xs.join(' ')); t.textContent = s; }, fill(c) { wr(t, 'fill', c); } };
  }
  // a hand: Drake's is a lit bar, Origin's a blued leaf with a gold boss
  function hand(p, cx, cy, len, st, o) {
    o = o || {}; const g = S('g', { class: 'hand' }, p), w = o.w || (st.dr ? 4 : 5.5);
    if (st.dr) { S('rect', { x: f1(cx - w / 2), y: f1(cy - len), width: w, height: f1(len * (o.from === undefined ? 1.15 : 1 - o.from)), fill: st.hand }, g); if (o.boss !== false) S('circle', { cx, cy, r: w * 1.5, fill: 'var(--f-bg2)', stroke: DIM, 'stroke-width': 1.5 }, g); }
    else { S('path', { d: 'M' + cx + ' ' + f1(cy - len) + 'L' + f1(cx + w / 2) + ' ' + f1(cy - len * 0.32) + 'L' + f1(cx + w * 0.22) + ' ' + f1(cy + len * 0.2) + 'L' + f1(cx - w * 0.22) + ' ' + f1(cy + len * 0.2) + 'L' + f1(cx - w / 2) + ' ' + f1(cy - len * 0.32) + 'Z', fill: HAND }, g);
      if (o.boss !== false) { S('circle', { cx, cy, r: w * 0.95, fill: '#b08a44' }, g); S('circle', { cx: cx - w * 0.2, cy: cy - w * 0.25, r: w * 0.35, fill: '#e7cf96' }, g); } }
    return { g, set(a) { wr(g, 'transform', 'rotate(' + (a / RAD).toFixed(2) + ' ' + cx + ' ' + cy + ')'); } };
  }
  // Origin's engine turning: the dial's own texture, cut in the enamel
  function guilloche(p, cx, cy, r, n) { let dd = ''; for (let i = 0; i < n; i++) { const a = i * PI / n, rx = r, ry = r * 0.42, c = Math.cos(a), s = Math.sin(a); dd += 'M' + f1(cx + rx * c) + ' ' + f1(cy + rx * s) + 'A' + f1(rx) + ' ' + f1(ry) + ' ' + f1(a / RAD) + ' 1 0 ' + f1(cx - rx * c) + ' ' + f1(cy - rx * s) + 'A' + f1(rx) + ' ' + f1(ry) + ' ' + f1(a / RAD) + ' 1 0 ' + f1(cx + rx * c) + ' ' + f1(cy + rx * s); } return S('path', { d: dd, fill: 'none', stroke: FAINT, 'stroke-width': 0.5, opacity: 0.55 }, p); }
  function title(p, G, st, s) { if (st.dr) return T(p, 16, 25, s, { size: 13, anchor: 'start', fill: DIM, cls: 't-leg' }); const t = T(p, G.cx, G.cy - G.R + 30, s, { size: 11, fill: DIM, cls: 't-leg', ls: '.22em' }); return t; }
  function rim(p, G, st) { if (st.dr) return; S('circle', { cx: G.cx, cy: G.cy, r: G.R - 5, fill: 'none', stroke: DIM, 'stroke-width': 0.8 }, p); S('circle', { cx: G.cx, cy: G.cy, r: G.R - 8, fill: 'none', stroke: FAINT, 'stroke-width': 0.6 }, p); }

  // What an instrument is given, each field a number or undefined while the game doesn't say:
  //   s.live   the game connection is sending
  //   s.spd, s.alt, s.g, s.gmax, s.h2, s.hull, s.shield
  //   s.log    the last presses, newest first: { label, word, color }
  const known = v => typeof v === 'number' && isFinite(v);

  // ================= the primary instrument: it never changes =================
  function primary(d, H) {
    const st = styleOf(d), svg = H.svg, G = geom(H), g = S('g', {}, svg), P = {};
    const sG = new Spring(st.k, st.c, 1), sS = new Spring(st.k, st.c, 0), sA = new Spring(st.k, st.c, 0);
    const L = d.words;
    if (st.dr) {
      const W = G.W, Hh = G.H, tw = 84, ty = 38, th = Hh - ty - 16, my = ty + th / 2;
      const tape = (x, per, step, lab, name, unit, side) => {
        const tg = S('g', {}, g), id = 'c' + Math.random().toString(36).slice(2, 8);
        const cp = S('clipPath', { id }, svg); S('rect', { x, y: ty, width: tw, height: th }, cp);
        S('rect', { x, y: ty, width: tw, height: th, fill: 'var(--f-bg2)' }, tg);
        const cg = S('g', { 'clip-path': 'url(#' + id + ')' }, tg), mv = S('g', { class: 'val' }, cg);
        const ex = side < 0 ? x + tw : x, dir = side < 0 ? -1 : 1, max = side < 0 ? 1500 : 3000;
        let dd = '', d2 = '';
        for (let v = 0; v <= max; v += step) { const y = -v * per, big = v % lab === 0; (big ? (d2 += 'M' + ex + ' ' + f1(y) + 'h' + dir * 16) : (dd += 'M' + ex + ' ' + f1(y) + 'h' + dir * 9)); if (big) T(mv, side < 0 ? x + tw - 24 : x + 24, y + 6, v, { size: 17, anchor: side < 0 ? 'end' : 'start', fill: DIM }); }
        S('path', { d: dd, stroke: FAINT, 'stroke-width': 2 }, mv); S('path', { d: d2, stroke: DIM, 'stroke-width': 2 }, mv);
        // the drum falls away into the dark at top and bottom
        const gid = id + 'g', lg = S('linearGradient', { id: gid, x1: 0, y1: 0, x2: 0, y2: 1 }, svg);
        [[0, 1], [0.24, 0], [0.76, 0], [1, 1]].forEach(([o, a]) => S('stop', { offset: o, 'stop-color': 'var(--f-bg)', 'stop-opacity': a }, lg));
        S('rect', { x, y: ty, width: tw, height: th, fill: 'url(#' + gid + ')' }, tg);
        S('path', { d: 'M' + x + ' ' + ty + 'v' + th + 'M' + (x + tw) + ' ' + ty + 'v' + th, stroke: FAINT, 'stroke-width': 1.5 }, tg);
        S('rect', { x: x + (side < 0 ? 0 : 18), y: my - 40, width: tw - 18, height: 80, fill: 'var(--f-bg2)' }, tg);
        const nb = numBox(tg, x + tw / 2, my, 4, 34, st);
        wr(nb.g.firstChild, 'stroke', INK);
        T(g, side < 0 ? x : x + tw, 27, name, { size: 13, anchor: side < 0 ? 'start' : 'end', fill: DIM, cls: 't-leg' });
        T(g, side < 0 ? x + tw : x, 27, unit, { size: 10.5, anchor: side < 0 ? 'end' : 'start', fill: DIM, cls: 't-sm' });
        return { nb, set(v) { wr(mv, 'transform', 'translate(0 ' + f1(my + v * per) + ')'); } };
      };
      const sp = tape(14, 2.2, 10, 50, L.spd, 'M/S', -1), al = tape(W - 14 - tw, 0.55, 20, 100, L.alt, 'M', 1);
      // the middle: the G meter, and under it the most it has read
      const cx = W / 2, gy = 150, gr = 72, a0 = -112 * RAD, a1 = 112 * RAD, ga = v => mix(a0, a1, clamp((v + 2) / 10, 0, 1));
      S('path', { d: arcD(cx, gy, gr, a0, a1), fill: 'none', stroke: FAINT, 'stroke-width': 2 }, g);
      S('path', { d: arcD(cx, gy, gr + 4, ga(6), ga(7)), fill: 'none', stroke: C('amber'), 'stroke-width': 5 }, g);
      S('path', { d: arcD(cx, gy, gr + 4, ga(7), ga(8)), fill: 'none', stroke: C('red'), 'stroke-width': 5 }, g);
      for (let v = -2; v <= 8; v++) { tick(g, cx, gy, gr - (v % 2 ? 6 : 11), gr, ga(v), { 'stroke-width': 2, stroke: v % 2 ? FAINT : DIM }); if (v % 2 === 0) { const q = pt(cx, gy, gr - 25, ga(v)); T(g, q[0], q[1] + 5.5, v, { size: 16, fill: DIM }); } }
      const tmax = S('path', { d: 'M' + cx + ' ' + (gy - gr - 2) + 'l-5 -8h10z', fill: 'none', stroke: INK, 'stroke-width': 1.5, class: 'val' }, g);
      const gh = hand(g, cx, gy, gr - 5, st, { w: 4 });
      const gn = numBox(g, cx - 9, gy + 56, 3, 34, st, { bare: true }); T(g, cx + 38, gy + 68, 'G', { size: 17, fill: DIM, cls: 't-leg' });
      S('path', { d: 'M' + (cx - 62) + ' ' + (Hh - 52) + 'h124', stroke: FAINT, 'stroke-width': 1.5 }, g);
      T(g, cx - 58, Hh - 23, L.max, { size: 14, fill: DIM, cls: 't-leg', anchor: 'start' });
      const mn = numBox(g, cx + 30, Hh - 28, 3, 26, st, { bare: true });
      P.update = (s, dt) => {
        const spd = sS.step(known(s.spd) ? s.spd : 0, dt), alt = sA.step(known(s.alt) ? s.alt : 0, dt), gv = sG.step(known(s.g) ? s.g : 1, dt);
        sp.set(spd); sp.nb.set(!known(s.spd) ? '---' : spd >= 999.5 ? pad(spd, 4) : pad(spd, 3));
        al.set(alt); al.nb.set(known(s.alt) ? pad(alt, 4) : '----');
        gh.set(ga(gv)); gn.set(known(s.g) ? Math.abs(gv).toFixed(1) : '-.-'); gn.fill(gv > 7 ? C('red') : gv > 6 ? C('amber') : INK);
        wr(tmax, 'transform', 'rotate(' + f1(ga(known(s.gmax) ? s.gmax : 1) / RAD) + ' ' + cx + ' ' + gy + ')');
        mn.set(known(s.gmax) ? s.gmax.toFixed(1) : '-.-');
      };
    } else {
      const cx = G.cx, cy = G.cy, R = G.R, a0 = -135 * RAD, a1 = 135 * RAD;
      guilloche(g, cx, cy, R - 34, 30); rim(g, G, st);
      // the chapter ring carries speed; its numerals step up when the ship outruns them
      const labs = []; let max = 300;
      for (let i = 0; i <= 60; i++) { const a = mix(a0, a1, i / 60), big = i % 10 === 0; tick(g, cx, cy, R - (big ? 24 : i % 5 === 0 ? 19 : 15), R - 10, a, { stroke: big ? INK : DIM, 'stroke-width': big ? 1.8 : 0.9 }); if (big) { const q = pt(cx, cy, R - 37, a); labs.push(T(g, q[0], q[1] + 5.5, i * 5, { size: 16 })); } }
      const ang = v => mix(a0, a1, clamp(v / max, 0, 1.02));
      // apertures: speed at twelve, height at six
      const sn = numBox(g, cx, cy - 62, 4, 32, st); T(g, cx, cy - 37, 'm/s', { size: 10, fill: DIM, cls: 't-sm' });
      const an = numBox(g, cx, cy + 84, 4, 26, st); T(g, cx, cy + 108, 'm', { size: 10, fill: DIM, cls: 't-sm' });
      // two registers: fuel at nine, G at three
      const sub = (sx, name, lo, hi, lst, zones) => { const r = 31, b0 = -130 * RAD, b1 = 130 * RAD, fa = v => mix(b0, b1, clamp((v - lo) / (hi - lo), 0, 1));
        S('circle', { cx: sx, cy: cy + 12, r: r + 3, fill: 'var(--f-bg2)', stroke: DIM, 'stroke-width': 0.8 }, g);
        if (zones) for (const z of zones) S('path', { d: arcD(sx, cy + 12, r - 2, fa(z[0]), fa(z[1])), fill: 'none', stroke: C(z[2]), 'stroke-width': 3 }, g);
        lst.forEach((v, i) => { tick(g, sx, cy + 12, r - 6, r, fa(v), { stroke: INK, 'stroke-width': 1.1 }); if (i % 2 === 0) { const q = pt(sx, cy + 12, r - 13, fa(v)); T(g, q[0], q[1] + 3.8, v, { size: 10.5 }); } });
        T(g, sx, cy + 12 + 26.5, name, { size: 8.5, fill: DIM, cls: 't-leg', ls: '.14em' });
        return { h: hand(g, sx, cy + 12, r - 5, st, { w: 3.6 }), fa, sx, r }; };
      const fsub = sub(cx - 60, L.fuel, 0, 100, [0, 25, 50, 75, 100], [[0, 20, 'amber']]), gsub = sub(cx + 60, 'G', -2, 8, [0, 2, 4, 6, 8], [[6, 7, 'amber'], [7, 8, 'red']]);
      const tmax = S('circle', { cx: gsub.sx, cy: cy + 12 - gsub.r - 0.5, r: 2.4, fill: 'none', stroke: INK, 'stroke-width': 1.2, class: 'val' }, g);
      const sh = hand(g, cx, cy, R - 30, st, { w: 7 });
      const sF = new Spring(st.k, st.c, 0);
      P.update = (s, dt) => {
        const nm = known(s.spd) && s.spd > 290 ? 1500 : 300; if (nm !== max) { max = nm; labs.forEach((t, i) => { t.textContent = i * max / 6; wr(t, 'font-size', max > 999 ? 12.5 : 16); }); }
        const spd = sS.step(known(s.spd) ? s.spd : 0, dt), alt = sA.step(known(s.alt) ? s.alt : 0, dt), gv = sG.step(known(s.g) ? s.g : 1, dt), fu = sF.step(known(s.h2) ? s.h2 : 0, dt);
        sh.set(ang(spd)); sn.set(!known(s.spd) ? '---' : spd >= 999.5 ? pad(spd, 4) : pad(spd, 3)); an.set(known(s.alt) ? pad(alt, 4) : '----');
        fsub.h.set(fsub.fa(fu)); gsub.h.set(gsub.fa(gv));
        wr(tmax, 'transform', 'rotate(' + f1(gsub.fa(known(s.gmax) ? s.gmax : 1) / RAD) + ' ' + gsub.sx + ' ' + (cy + 12) + ')');
      };
    }
    return P;
  }

  function geom(H) {
    const vb = H.svg.viewBox.baseVal, W = vb.width, Hh = vb.height;
    return H.g.round ? { W, H: Hh, cx: W / 2, cy: Hh / 2, R: W / 2, round: true } : { W, H: Hh, cx: W / 2, cy: Hh / 2 + 8, R: Math.min(W, Hh) / 2, round: false };
  }

  // ================= how much is left: fuel, hull, shields =================
  // items: [label, field of s, amber when low]. A field the game isn't sending shows dashes
  // and an empty tube, never a zero.
  function levels(d, H, name, items) {
    const st = styleOf(d), G = geom(H), g = S('g', {}, H.svg), P = {};
    title(g, G, st, name); rim(g, G, st);
    const n = items.length, w = st.dr ? 34 : 12, h = st.dr ? 176 : 118, y = st.dr ? 72 : G.cy - h / 2 + 2, pitch = st.dr ? (G.W - 40) / n : 52, x0 = G.cx - pitch * (n - 1) / 2, bars = [];
    items.forEach(([lab, key, lowAmber], i) => { const x = x0 + i * pitch - w / 2;
      S('rect', { x, y, width: w, height: h, rx: st.dr ? 3 : w / 2, fill: 'var(--f-bg2)', stroke: DIM, 'stroke-width': st.dr ? 1.5 : 0.8 }, g);
      for (let k = 0; k <= 4; k++) S('path', { d: 'M' + (x - 7) + ' ' + f1(y + h - k * h / 4) + 'h5', stroke: k === 1 && lowAmber ? C('amber') : DIM, 'stroke-width': 1.5 }, g);
      const f = S('rect', { x: x + (st.dr ? 4 : 2), width: w - (st.dr ? 8 : 4), y, height: 0, rx: st.dr ? 0 : (w - 4) / 2, fill: st.dr ? DIM : INK, class: 'val' }, g);
      const top = S('rect', { x: x + 2, y, width: w - 4, height: st.dr ? 3 : 0, fill: INK, class: 'val' }, g);
      T(g, x + w / 2, y + h + (st.dr ? 24 : 16), lab, { size: st.dr ? 16 : 9.5, cls: 't-leg', fill: DIM, ls: st.dr ? '' : '.1em' });
      const nb = numBox(g, x + w / 2, y - (st.dr ? 16 : 12), 3, st.dr ? 22 : 16, st, { bare: true });
      const sp = new Spring(st.k, st.c, 0);
      bars.push((s, dt) => { const raw = s[key], ok = known(raw), v = sp.step(ok ? clamp(raw, 0, 100) : 0, dt), hh = (h - 6) * v / 100;
        wr(f, 'y', f1(y + h - 3 - hh)); wr(f, 'height', f1(Math.max(0, hh))); wr(top, 'y', f1(y + h - 3 - hh - 2)); wr(top, 'opacity', ok ? 1 : 0);
        nb.set(ok ? pad(v, 3) : '---'); const low = ok && lowAmber && raw < 20; wr(top, 'fill', low ? C('amber') : INK); nb.fill(low ? C('amber') : INK); });
    });
    P.update = (s, dt) => bars.forEach(b => b(s, dt));
    return P;
  }

  // ================= what was pressed, and what came of it =================
  // The deck's own record: it has something to say with or without the game.
  function log(d, H, name, rows) {
    const st = styleOf(d), G = geom(H), g = S('g', {}, H.svg), P = { own: true };
    title(g, G, st, name); rim(g, G, st);
    const x0 = st.dr ? 16 : G.cx - G.R * 0.56, x1 = st.dr ? G.W - 16 : G.cx + G.R * 0.56, y0 = st.dr ? 58 : G.cy - (rows - 1) * 14, pitch = st.dr ? (G.H - 78) / rows : 28, lines = [];
    for (let i = 0; i < rows; i++) { const y = y0 + i * pitch;
      if (st.dr && i) S('path', { d: 'M' + x0 + ' ' + f1(y - pitch * 0.62) + 'H' + x1, stroke: FAINT, 'stroke-width': 1 }, g);
      lines.push({ a: T(g, x0, y, '', { size: (st.dr ? 17 : 12.5) * st.txt, anchor: 'start', cls: 't-leg', fill: i ? DIM : INK }), b: T(g, x1, y, '', { size: (st.dr ? 15 : 11) * st.txt, anchor: 'end', cls: 't-sm', fill: DIM }) }); }
    let seen = null;
    P.update = s => { if (s.log === seen) return; seen = s.log;
      lines.forEach((ln, i) => { const e = s.log[i]; ln.a.textContent = e ? e.label : ''; ln.b.textContent = e ? e.word : ''; wr(ln.b, 'fill', e && e.color ? C(e.color) : DIM); }); };
    return P;
  }

  // ---------- a housing holds several faces and shows one; it changes in the dark ----------
  function mount(d, H, defs) {
    const M = { H, faces: {}, cur: null, want: null, fade: 1 };
    for (const k in defs) { const before = H.svg.childNodes.length; const f = defs[k](d, H); f.nodes = Array.prototype.slice.call(H.svg.childNodes, before).filter(n => n.tagName === 'g'); f.nodes.forEach(n => { n.style.display = 'none'; }); M.faces[k] = f; }
    // the flag that drops while the game isn't saying anything
    const G = geom(H), fg = S('g', { style: 'display:none' }, H.svg), dr = d.mk.id === 'drake', word = d.words.nodata, own = d.mk.kit && d.mk.kit.face;
    if (own && own.flag) own.flag(fg, G, word, { S, T, C });
    else {
      const pid = 'nl' + Math.random().toString(36).slice(2, 7), pat = S('pattern', { id: pid, width: 14, height: 14, patternUnits: 'userSpaceOnUse', patternTransform: 'rotate(45)' }, H.svg); S('rect', { width: 14, height: 14, fill: dr ? '#0c0c0b' : '#efe7d5' }, pat); S('rect', { width: 7, height: 14, fill: dr ? '#c9981b' : '#a85f00' }, pat);
      if (dr) { const fw = Math.max(104, word.length * 9.5 + 30); S('rect', { x: G.W - fw - 12, y: G.H - 40, width: fw, height: 28, fill: 'url(#' + pid + ')' }, fg); S('rect', { x: G.W - fw, y: G.H - 35, width: fw - 24, height: 18, fill: '#0c0c0b' }, fg); T(fg, G.W - fw / 2 - 12, G.H - 21, word, { size: 14, fill: '#c9981b', cls: 't-leg' }); }
      else { S('path', { d: arcD(G.cx, G.cy, G.R - 14, 150 * RAD, 210 * RAD), fill: 'none', stroke: 'url(#' + pid + ')', 'stroke-width': 13 }, fg); T(fg, G.cx, G.cy + G.R - 27, word, { size: 11, fill: C('amber'), cls: 't-leg', ls: '.16em' }); }
    }
    M.flag = fg;
    M.show = k => { M.want = k; };
    // Returns whether anything is still moving, so the deck knows when it can stop drawing.
    M.update = (s, dt) => {
      let busy = false;
      if (M.want !== M.cur) { busy = true; M.fade -= dt / (M.cur ? 110 : 1); if (M.fade <= 0) { if (M.cur) M.faces[M.cur].nodes.forEach(n => { n.style.display = 'none'; }); M.cur = M.want; M.faces[M.cur].nodes.forEach(n => { n.style.display = ''; }); M.fade = 0; } }
      else if (M.fade < 1) { busy = true; M.fade = Math.min(1, M.fade + dt / 150); }
      // an instrument that reads the game has nothing to say without it: it goes dark, its
      // values and hands are withdrawn, and the flag drops. The deck's own record stays lit.
      const face = M.cur && M.faces[M.cur], live = !face || face.own || s.live;
      if (M.nl !== !live) { M.nl = !live; H.svg.classList.toggle('nolink', M.nl); fg.style.display = live ? 'none' : ''; }
      if (face) { const o = (M.fade * (live ? 1 : 0.2)).toFixed(3); if (o !== M.op) { M.op = o; face.nodes.forEach(n => { n.style.opacity = o; }); } if (live || !M.frozen) face.update(s, dt); M.frozen = !live; }
      H.lamp.set(M.fade * (live ? 1 : 0.1));
      return busy;
    };
    return M;
  }

  DFX.LENSES = { primary, levels, log, mount, Spring };
})();
