// rsi.js: Roberts Space Industries' drawing of the parts. This is a kit: parts.js asks it
// for a part's metal by the part's name and keeps the part's behavior itself, and lenses.js
// asks it how the glass is drawn on. What the metal is made of, the lamps and the lettering
// are RSI's entry in makers.js.
//
// The form: one sheet of satin aluminum, a channel milled around each sub-panel, one corner
// of each cut, countersunk screws, a small engraved title on a milled strip. A key is flat
// glass in a thin frame with cut corners. An instrument is a display in a turned bezel that
// carries its own keys. The panel bus is a block of pushbuttons, one of which stays in.
(function () {
  'use strict';
  const DFX = window.Deadfront, { rrect, circle, cutrect, ngon, minus, grow, hash, clamp } = DFX.RF;
  const { M } = DFX.MAKERS, { E, box, layout } = DFX.DECK, { tap } = DFX.PARTS;
  const L0 = layout();
  const WHITE = 'rgba(228,239,248,.82)', CYAN = '#38a8f2';

  // a box with its top right corner cut at 45 degrees
  function notched(x, y, w, h, c) {
    const b = rrect(x, y, w, h, 1.2), x1 = x + w;
    return { x0: x, y0: y, x1, y1: y + h, d: (px, py) => Math.max(b.d(px, py), (px - x1 - py + y + c) * 0.70711) };
  }
  // small engraved lettering, filled white
  function etch(d, g, text, x, y, size, align) {
    const f = d.mk.fonts;
    g.save(); g.font = f.legendW + ' ' + size + 'px ' + f.legend; g.textAlign = align || 'left'; g.textBaseline = 'middle';
    try { g.letterSpacing = (size * 0.14).toFixed(1) + 'px'; } catch (e) { /* no letter spacing on this canvas */ }
    g.fillStyle = WHITE; g.fillText(text, x, y); g.restore();
  }
  function screw(d, x, y) {
    const F = d.F;
    F.add(circle(x, y, 4), { h: -1.2, bevel: 2.4, mat: M.POCKET });
    F.add(circle(x, y, 2.8), { h: 0.5, bevel: 0.7, profile: 'round', mat: M.BOLT });
    F.add(ngon(x, y, 1.5, 6, hash(x | 0, y | 0)), { h: -0.9, bevel: 0.6, mat: M.SLOT });
  }
  // a raised lip of bare metal around something let into the panel
  const lip = (F, sh, w) => F.add(grow(sh, w || 2), { h: 0.9, bevel: 0.9, profile: 'round', mat: M.BEZEL });

  // ---------- plates and windows ----------
  // A sub-panel: the channel milled around it, its face a hair proud, one corner cut.
  function plate(d, r, o) {
    const F = d.F, c = 12, i = 8.5, sh = notched(r.x + 1, r.y + 1, r.w - 2, r.h - 2, c);
    F.add(grow(sh, 3), { set: -1.6, mat: M.CHASSIS });
    F.add(sh, { set: 0, h: 1.2, bevel: 1.1, mat: o.mat || M.PLATE });
    for (const [sx, sy] of [[r.x + i, r.y + i], [r.x + r.w - c, r.y + c], [r.x + i, r.y + r.h - i], [r.x + r.w - i, r.y + r.h - i]]) screw(d, sx, sy);
    if (o.title) {
      const sx = r.x + 17, sy = r.y + 6.5, sw = r.w - 34 - c, shh = 13;
      F.add(rrect(sx, sy, sw, shh, 1.5), { h: -0.8, bevel: 0.7, mat: M.POCKET });
      etch(d, F.paint, o.title, sx + 7, sy + shh / 2 + 0.5, 10.5);
    }
  }
  // a legend window: glass set just under a thin lip
  function window_(d, x, y, w, h, rad) {
    const sh = rrect(x, y, w, h, rad === undefined ? 2 : rad);
    lip(d.F, sh);
    d.F.add(sh, { h: -2.2, bevel: 0.8, mat: M.GLASS });
  }

  // ---------- keys ----------
  // An annunciator pushbutton: a thin frame with cut corners, its whole face glass.
  // 2 is a key of the deck's own (its frame left bare), 4 one that can't be undone (red glass).
  function cap(d, F, x, y, w, h, variant) {
    const c = Math.min(6, Math.min(w, h) * 0.13), i = 3.4;
    F.add(cutrect(x, y, w, h, c), { h: 5, bevel: 1.5, mat: variant === 2 ? M.CAP2 : M.CAP, solid: 1 });
    F.add(cutrect(x + i, y + i, w - i * 2, h - i * 2, c * 0.62), { h: -0.9, bevel: 0.6, mat: variant === 4 ? M.RUBY : M.GLASS });
  }
  const key = { gap: 3, m: 6, clear: 13, word: '',
    well(d, r, cr) { d.F.add(cutrect(cr.x - 1.5, cr.y - 1.5, cr.w + 3, cr.h + 3, 7), { h: -4.5, bevel: 1, mat: M.SLOT }); } };
  // a key's press, for the keys this file makes itself
  function press(el) {
    el.addEventListener('pointerdown', () => el.classList.add('down'));
    for (const t of ['pointerup', 'pointercancel', 'pointerleave']) el.addEventListener(t, () => el.classList.remove('down'));
  }

  // ---------- the eyebrow ----------
  const ann = { rad: 1.5, size: 15, clear: 9 };
  const eyebrow = {
    plate: { x: 0, y: 0, w: L0.W, h: L0.eb.r.h }, round: false, size: 20, inset: 14, rad: '2px', gap: 4,
    // master caution sits in a red frame: the one mark of color on the eyebrow
    master(d, m) { d.F.add(minus(rrect(m.x - 3, m.y - 3, m.w + 6, m.h + 6, 4), rrect(m.x, m.y, m.w, m.h, 2)), { h: 0.9, bevel: 0.8, profile: 'round', mat: M.RED }); },
    dimmer(d, dm, x0, ty, len) {
      const F = d.F, sh = rrect(x0 - 7, ty - 3.5, len + 14, 7, 2);
      lip(F, sh, 1.6); F.add(sh, { h: -5, bevel: 1.2, mat: M.SLOT });
      F.paint.fillStyle = WHITE; for (let k = 0; k < 9; k++) F.paint.fillRect(x0 + len * k / 8 - 0.5, ty - 23, 1, k % 4 ? 3 : 5);
      etch(d, F.paint, d.words.pnl, dm.x + dm.w / 2, dm.y + 12, 9.5, 'center');
    },
    dimKnob(d, F2, x, y, kw, kh) {
      F2.add(rrect(x, y, kw, kh, 3), { h: 8, bevel: 3, profile: 'round', mat: M.KNOB, solid: 1, mod: (px, py) => (Math.abs(px - x - kw / 2) > 2.4 ? 0.5 * Math.cos((py - y) * 1.9) : 0) });
      F2.paint.fillStyle = CYAN; F2.paint.fillRect(kw / 2 - 1, 3, 2, kh - 6);
    },
  };

  // ---------- the instruments ----------
  // Three display units, each one turned bezel; the outer two are wide enough to carry
  // their keys, the way a multifunction display does.
  function instruments(d) {
    const F = d.F, L = d.L, y = L.lensL.y - 2, h = L.lensL.h + 4, i = 8.5;
    const units = [{ x: L.keysL.x - 2, w: L.lensL.x + L.lensL.w - L.keysL.x + 4 }, { x: L.lensC.x - 2, w: L.lensC.w + 4 }, { x: L.lensR.x - 2, w: L.keysR.x + L.keysR.w - L.lensR.x + 4 }];
    for (const q of units) F.add(rrect(q.x - 3, y - 3, q.w + 6, h + 6, 9), { set: -1.6, mat: M.CHASSIS });
    for (const q of units) {
      F.add(rrect(q.x, y, q.w, h, 7), { set: 0, h: 4.2, bevel: 2.2, mat: M.BEZEL });
      for (const [sx, sy] of [[q.x + i, y + i], [q.x + q.w - i, y + i], [q.x + i, y + h - i], [q.x + q.w - i, y + h - i]]) screw(d, sx, sy);
    }
  }
  // the glass of one: cut corners, a dark step between it and the bezel's shine
  function lens(d, r, kind, tr) {
    const F = d.F, i = 14, c = 10, g = { x: r.x + i, y: r.y + i, w: r.w - i * 2, h: r.h - i * 2, round: false };
    F.add(cutrect(g.x - 2.5, g.y - 2.5, g.w + 5, g.h + 5, c + 1.5), { h: -1.4, bevel: 1.2, mat: M.CAP });
    F.add(cutrect(g.x, g.y, g.w, g.h, c), { h: -3.6, bevel: 1.4, mat: M.FACE });
    const el = box(E('div', 'lens rect', d.layers.instruments), g.x, g.y, g.w, g.h);
    el.style.clipPath = 'polygon(' + c + 'px 0,calc(100% - ' + c + 'px) 0,100% ' + c + 'px,100% calc(100% - ' + c + 'px),calc(100% - ' + c + 'px) 100%,' + c + 'px 100%,0 calc(100% - ' + c + 'px),0 ' + c + 'px)';
    // the faces are the strips and tapes, drawn at the size Drake's glass has on a tablet
    return { g, el, vw: tr.w - 32, vh: tr.h - 32, gain: 0.3 };
  }
  // three keys down the bezel's outer limb, each with a mark that runs to the glass
  function bezelKeys(d, kr, lr, side) {
    const F = d.F, gap = 8, top = kr.y + 18, kh = (kr.h - 36 - gap * 2) / 3, out = [];
    for (let i = 0; i < 3; i++) {
      const r = { x: kr.x + (side < 0 ? 2 : 4), y: top + i * (kh + gap), w: kr.w - 6, h: kh }, yy = r.y + r.h / 2;
      const xa = side < 0 ? r.x + r.w + 1 : lr.x + lr.w - 10, xb = side < 0 ? lr.x + 10 : r.x - 1;
      F.paint.fillStyle = WHITE; F.paint.fillRect(xa, yy - 0.75, xb - xa, 1.5);
      out.push([r, { size: 19 }]);
    }
    return out;
  }
  const face = {
    rect: true, hand: 'var(--f-hand)',
    // no game data: an amber caption in a box with two corners cut, as a display says it has no source
    flag(fg, G, word, { S, T, C }) {
      const fw = Math.max(112, word.length * 8.8 + 30), x = G.W - fw - 12, y = G.H - 39, h = 24, c = 6;
      S('path', { d: 'M' + (x + c) + ' ' + y + 'H' + (x + fw) + 'V' + (y + h - c) + 'L' + (x + fw - c) + ' ' + (y + h) + 'H' + x + 'V' + (y + c) + 'Z', fill: 'var(--f-bg)', stroke: C('amber'), 'stroke-width': 1.5 }, fg);
      T(fg, x + fw / 2, y + 16.5, word, { size: 12, fill: C('amber'), cls: 't-leg' });
    },
  };

  // ---------- levers ----------
  // Bare machined aluminum, grooved where it is held, with one line across it for an index.
  const gear = {
    lw: 60, lh: 15, rad: '2px',
    lever(d, cx, y0, len) {
      const F = d.F, u = d.u, sw = 14 * u, sh = rrect(cx - sw / 2, y0 - 22 * u, sw, len + 44 * u, 3);
      lip(F, sh); F.add(sh, { h: -9, bevel: 1.6, mat: M.SLOT });
      // the two ends of the travel
      F.paint.fillStyle = WHITE; for (const yy of [y0, y0 + len]) { F.paint.fillRect(cx - 51 * u, yy - 0.75, 8 * u, 1.5); F.paint.fillRect(cx + 43 * u, yy - 0.75, 8 * u, 1.5); }
      // a wheel seen edge on, as a gear handle is on any ship: here a knurled roller
      return d.sprite('gearknob', 76 * u, 40 * u, 8, (F2, x, y, w, h) => {
        F2.add(rrect(x, y, w, h, 5), { h: 13, bevel: h * 0.46, profile: 'round', mat: M.KNOB, solid: 1, mod: px => { const t = px - x; return t > 7 && t < w - 7 && Math.abs(t - w / 2) > 5 ? 0.7 * Math.cos(t * 2.1 / u) : 0; } });
        F2.paint.fillStyle = CYAN; F2.paint.fillRect(w / 2 - 1.5, 3, 3, h - 6);
      });
    },
    lamp(d, x, y, lw, lh) { window_(d, x - lw / 2, y - lh / 2, lw, lh, 2); },
  };
  const power = {
    index: [0.2, 0.455, 0.6, 0.09],
    knob(d, F2, x, y, w, h, col) {
      const u = d.u;
      F2.add(rrect(x, y, w, h, 4), { h: 12, bevel: 3.2, profile: 'round', mat: M.KNOB, solid: 1, mod: (px, py) => (Math.abs(py - y - h / 2) > 5.5 * u ? 0.75 * Math.cos((py - y) * 1.75 / u) : 0) });
      F2.add(rrect(x + w * 0.2, y + h * 0.455, w * 0.6, h * 0.09, 1), { h: -0.9, bevel: 0.5, mat: M.SLOT });
      // the subsystem's color, anodized into both ends
      if (col) { F2.paint.fillStyle = col; F2.paint.fillRect(2.5, h * 0.3, 3, h * 0.4); F2.paint.fillRect(w - 5.5, h * 0.3, 3, h * 0.4); }
    },
    travel(d, cx, y0, len, N, mid) {
      const F = d.F, u = d.u, sw = 10 * u, sh = rrect(cx - sw / 2, y0 - 21 * u, sw, len + 42 * u, 2.5);
      lip(F, sh); F.add(sh, { h: -8, bevel: 1.4, mat: M.SLOT });
      F.paint.fillStyle = WHITE;
      for (let k = 0; k < N; k++) { const yy = y0 + len * k / (N - 1), n = (k === mid ? 13 : 8) * u; F.paint.fillRect(cx - 12 * u - n, yy - 0.6, n, 1.2); F.paint.fillRect(cx + 12 * u, yy - 0.6, n, 1.2); }
    },
    bar(d, F2, x, y, w, h) { F2.add(rrect(x, y, w, h, 2.5), { h: 7, bevel: 2.4, profile: 'round', mat: M.KNOB, solid: 1, mod: px => 0.5 * Math.cos((px - x) * 2 / d.u) }); },
    barWell(d, cx, by, bw, bh) { const sh = rrect(cx - bw / 2, by, bw, bh, 3); lip(d.F, sh, 1.8); d.F.add(sh, { h: -5.5, bevel: 1.2, mat: M.SLOT }); },
  };
  const limiter = {
    travel(d, x0, cy, len, N, mid) {
      const F = d.F, u = d.u, sh = rrect(x0 - 19 * u, cy - 5 * u, len + 38 * u, 10 * u, 2.5);
      lip(F, sh); F.add(sh, { h: -8, bevel: 1.4, mat: M.SLOT });
      F.paint.fillStyle = WHITE;
      for (let k = 0; k < N; k++) { const xx = x0 + len * k / (N - 1), n = (k === 0 || k === mid || k === N - 1 ? 8 : 5) * u; F.paint.fillRect(xx - 0.6, cy - 30 * u - n, 1.2, n); }
    },
    knob(d, F2, x, y, w, h) {
      F2.add(rrect(x, y, w, h, 4), { h: 11, bevel: 3.2, profile: 'round', mat: M.KNOB, solid: 1, mod: px => (Math.abs(px - x - w / 2) > 4.5 ? 0.7 * Math.cos((px - x) * 1.8 / d.u) : 0) });
      F2.add(rrect(x + w * 0.44, y + 7, w * 0.12, h - 14, 1), { h: -0.9, bevel: 0.5, mat: M.SLOT });
    },
  };

  // ---------- the panel bus ----------
  // Pushbuttons that work as one: the panel that is up has its button in and a bar lit under
  // it. Two rows, so a panel's name can be read on its cap in the deck's wide lettering.
  // With more panels than buttons, two small keys under the block step to the next bus.
  function bus(d, P) {
    const r = d.L.mode, u = d.u, layer = d.layers.pedestal, W = d.words, pages = d.spec.busPages, per = d.spec.busPer, f = d.mk.fonts;
    const rows = 2, cols = Math.ceil(per / rows), pitch = (r.w - 16) / cols, kw = pitch - 6, kh = 68 * u, step = kh + 22 * u;
    const top = r.y + (pages > 1 ? 30 : 44) * u, g = key.gap, cw = kw - g * 2, ch = kh - g * 2, fs = 19 * u * f.legendScale, aw = cw - key.clear, ah = ch - key.m * 2;
    const sp = d.sprite('busk', cw, ch, 5, (F2, x, y) => cap(d, F2, x, y, cw, ch, 1));
    for (let i = 0; i < per; i++) {
      const x = r.x + 8 + pitch * (i % cols) + 3, y = top + step * (i / cols | 0), rr = { x, y, w: kw, h: kh }, cr = { x: x + g, y: y + g, w: cw, h: ch }, bw = cw * 0.46, by = y + kh + 3 * u;
      key.well(d, rr, cr);
      window_(d, x + kw / 2 - bw / 2, by, bw, 6 * u, 1.5);
      const el = box(E('div', 'df-key', layer), cr.x, cr.y, cw, ch), face_ = E('div', 'cap', el), k = box(E('div', 'abs', face_), 0, 0, cw, ch);
      el.setAttribute('role', 'button'); press(el);
      d.spr(k, sp, 0, 0, 3);
      const lg = d.legend(k, key.m, key.m, cw - key.m * 2, ah, '', { size: fs });
      const bar = box(E('div', 'abs df-busbar', layer), x + kw / 2 - bw / 2 + 1.5, by + 1.5, bw - 3, 6 * u - 3);
      const B = { el, k, lg, pos: 0, on: false, name: '', bar: d.lamp({ color: 'blue', spill: d.spill(x + kw / 2, by + 3 * u, 30 * u, 0.4, 6) }).bind(bar) };
      P.br.push(B);
      tap(d, el, () => { if (B.name) d.act({ type: 'panel', slot: i }); });
    }
    // the button of the panel that is up stays in
    d.tickers.push(dt => { let busy = false; for (const B of P.br) { const t = B.on ? 1 : 0; if (B.pos === t && B.init) continue; B.init = 1; B.pos = d.calm ? t : B.pos + (t - B.pos) * (1 - Math.exp(-dt / 26)); if (Math.abs(t - B.pos) < 0.01) B.pos = t; B.k.style.transform = 'translateY(' + (B.pos * 2.5).toFixed(2) + 'px)'; B.k.style.setProperty('--sh', (3 - 2.2 * B.pos).toFixed(2) + 'px'); if (B.pos !== t) busy = true; } return busy; });
    const light = () => { for (const B of P.br) { B.lg.lamp.set(!B.name ? 0 : B.on ? d.back : 0.42 * d.back); B.bar.set(B.on ? 1 : 0); B.el.setAttribute('aria-pressed', B.on ? 'true' : 'false'); } };
    // names: the panels' titles for the buttons, '' where there is none. up: the one that
    // is in, or -1. The legends change in the dark, and share one size.
    // A position with no panel stays a blank cap, and a screen reader isn't told of it.
    P.show = (names, up) => {
      const change = P.br.some((B, i) => B.name !== (names[i] || ''));
      const put = () => {
        const caps = d.tiers(P.br.map((B, i) => names[i] || ''), fs, aw, ah, 3);
        P.br.forEach((B, i) => {
          const n = names[i] || '';
          if (n !== B.name || caps[i] !== B.cap) { B.name = n; B.cap = caps[i]; const t = d.wrap(n || ' ', caps[i], aw, ah, 3); B.lg.text(n ? t.text : ''); B.lg.size(t.size); B.el.setAttribute('aria-label', n); B.el.setAttribute('aria-disabled', n ? 'false' : 'true'); B.el.setAttribute('aria-hidden', n ? 'false' : 'true'); B.el.style.cursor = n ? 'pointer' : 'default'; }
          B.on = i === up;
        });
        light(); d.wake();
      };
      if (!change || !P.shown) { P.shown = 1; put(); return; }
      for (const B of P.br) { B.lg.lamp.set(0); B.on = false; B.bar.set(0); }
      d.clock(140, put);
    };
    P.light = light;
    if (pages > 1) {
      // BUS and its number in one window, a key at each end of it to step down and up
      const sw = 46 * u, sh2 = 34 * u, ww = 132 * u, wh = 28 * u, cx = r.x + r.w / 2, y = r.y + r.h - 44 * u, sg = 10 * u;
      window_(d, cx - ww / 2, y + (sh2 - wh) / 2, ww, wh);
      P.busLg = d.legend(layer, cx - ww / 2, y + (sh2 - wh) / 2, ww * 0.5, wh, W.bus, { size: 17 * u * f.legendScale, fit: ww * 0.5 - 12 }); P.busLg.lamp.set(0.42);
      P.pageLg = d.legend(layer, cx - 4 * u, y + (sh2 - wh) / 2, ww * 0.5, wh, '', { size: 21 * u * f.numScale, cls: 'num' }); P.pageLg.lamp.set(0.85);
      const kcw = sw - g * 2, kch = sh2 - g * 2, ks = d.sprite('busstep', kcw, kch, 5, (F2, x2, y2) => cap(d, F2, x2, y2, kcw, kch, 2));
      const arrows = [-1, 1].map(dir => {
        const x = dir < 0 ? cx - ww / 2 - sg - sw : cx + ww / 2 + sg, rr = { x, y, w: sw, h: sh2 }, cr = { x: x + g, y: y + g, w: kcw, h: kch };
        key.well(d, rr, cr);
        const el = box(E('div', 'df-key', layer), cr.x, cr.y, kcw, kch), face_ = E('div', 'cap', el);
        el.setAttribute('role', 'button'); el.setAttribute('aria-label', (dir < 0 ? W.prev : W.next) + ' ' + W.bus); press(el);
        d.spr(face_, ks, 0, 0, 3);
        const aw2 = 9 * u, ah2 = 12 * u, at = (cls) => box(E('div', 'abs df-arrow ' + cls + (dir > 0 ? ' r' : ''), face_), (kcw - aw2) / 2, (kch - ah2) / 2, aw2, ah2);
        at('o'); const lamp = d.lamp({}).bind(at('n'));
        // the hit area reaches a little past the small cap, to a full finger's width
        const h = box(E('div', 'abs', el), -4, -6, kcw + 8, kch + 12);
        tap(d, h, () => { const to = clamp(P.page.v + dir, 0, pages - 1); if (to !== P.page.v) d.act({ type: 'bus', page: to }); });
        return { dir, lamp };
      });
      P.page = { v: 0, set(v) { this.v = v; for (const a of arrows) a.lamp.set((a.dir < 0 ? v > 0 : v < pages - 1) ? 0.7 * d.back : 0); } };
      P.page.set(0);
    }
    return P;
  }

  // ---------- the guarded handle ----------
  const FR = 6, TAB = 46;   // the cover's frame, and the solid foot of it that carries the legend
  const guard = {
    well(d, gx, gy, gw, gh) { const sh = cutrect(gx, gy, gw, gh, 8); lip(d.F, sh); d.F.add(sh, { h: -7, bevel: 1.6, mat: M.SLOT }); },
    // the T: a steel stem and a red grip, banded white. The only striping on the panel, and only here.
    tee(d, F2, x, y, w, h) {
      const u = d.u, bh = 26 * u;
      F2.add(rrect(x + w / 2 - 7 * u, y, 14 * u, h - 14 * u, 3), { h: 7, bevel: 4, profile: 'round', mat: M.STEEL, solid: 1 });
      F2.add(rrect(x, y + h - bh, w, bh, 5), { h: 13, bevel: 6 * u, profile: 'round', mat: M.RED, solid: 1, mod: px => (Math.abs(px - x - w / 2) > 12 * u ? 0.6 * Math.cos((px - x) * 1.7 / u) : 0) });
      F2.paint.fillStyle = '#e8eef3'; F2.paint.fillRect(w / 2 - 10 * u, h - bh + 1, 3 * u, bh - 2); F2.paint.fillRect(w / 2 + 7 * u, h - bh + 1, 3 * u, bh - 2);
    },
    // the cover: a red frame on a hinge, open in the middle (lid() glazes it), with a foot for the legend
    cover(d, F2, x, y, w, h) {
      const u = d.u, tab = TAB * u;
      F2.add(minus(rrect(x, y + 4, w, h - 4, 5), rrect(x + FR, y + 4 + FR, w - FR * 2, h - 4 - FR * 2 - tab, 3)), { h: 4.5, bevel: 1.6, mat: M.RED, solid: 1 });
      F2.add(rrect(x + FR + 1, y + h - FR - tab + 5, w - FR * 2 - 2, tab - 6, 2), { h: -1.3, bevel: 0.7, mat: M.GLASS });
      F2.add(rrect(x + 9, y, w - 18, 9, 4.5), { h: 6, bevel: 4, profile: 'round', mat: M.STEEL, solid: 1 });
    },
    lid(d, cEl, gw, gh) {
      const u = d.u, w = gw + 8, h = gh + 8, tab = TAB * u;
      box(E('div', 'abs df-pane', cEl), FR, 4 + FR, w - FR * 2, h - 4 - FR * 2 - tab);
      return d.legend(cEl, FR + 1, h - FR - tab + 5, w - FR * 2 - 2, tab - 6, d.words.eject, { size: 17 * u * d.mk.fonts.legendScale, fit: w - FR * 2 - 14, color: 'red' });
    },
  };

  DFX.MAKERS.rsi.kit = { plate, window: window_, cap, key, ann, eyebrow, instruments, lens, bezelKeys, face, gear, power, bus, limiter, guard };
})();
