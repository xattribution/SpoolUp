// deck.js: Strata on a tablet held sideways. Every panel of the layout is a plate of
// edge-lit glass: the plate in front is sharp, the next two wait behind it, and the spine
// down the side names them all. A control is a frosted pad fed by a groove from the edge,
// and how sure the deck is of its state decides how it is lit:
//   the game reports it    solid pilot, lit feed, the word in color
//   the deck counted it    hollow pilot, hatched pad, dashed feed, ASSUMED
//   the game isn't saying  pale hatch, NOT KNOWN
// What a layout holds, what the PC and the game say and every press come from cockpit.js,
// so this file only draws. A plate is drawn again when what it shows changes; frames are
// asked for while a press or a plate is moving and at no other time.
(function () {
  'use strict';
  const ST = window.Strata, { Path, rgba, groove, frost, text, measure, dot, glow, fill, stroke, makeCanvas, clear, clamp, ease, TAU } = ST.DRAW;
  const tr = (s, ...a) => (window.DeckI18n ? window.DeckI18n.t(s, ...a) : s);
  const up = s => String(s).toUpperCase();
  const MEM = 'strata', DARK = [14, 13, 10], FLOOR = 11.5, OP = ['1', '.5', '.26'];
  const makerNow = () => { const q = new URLSearchParams(location.search).get('maker'), t = document.documentElement.dataset.theme; return ST.MAKERS[q] ? q : ST.MAKERS[t] ? t : 'drake'; };
  const E = (tag, cls, parent) => { const e = document.createElement(tag); if (cls) e.className = cls; if (parent) parent.appendChild(e); return e; };
  const box = (e, r) => { e.style.left = r.x + 'px'; e.style.top = r.y + 'px'; e.style.width = r.w + 'px'; e.style.height = r.h + 'px'; return e; };
  const turned = (path, cx, cy, a) => { if (!a) return path; const co = Math.cos(a), si = Math.sin(a); return new Path(path.p.map(q => [cx + (q[0] - cx) * co - (q[1] - cy) * si, cy + (q[0] - cx) * si + (q[1] - cy) * co]), path.closed); };
  function hatch(x, shape, col, a, gap, w) {
    const b = shape.bounds(); x.save(); x.beginPath(); shape.trace(x); x.clip(); x.strokeStyle = rgba(col, a); x.lineWidth = w; x.beginPath();
    for (let d = -b.h; d < b.w; d += gap) { x.moveTo(b.x + d, b.y + b.h); x.lineTo(b.x + d + b.h, b.y); } x.stroke(); x.restore();
  }
  const num = (v, d) => (v === undefined ? '' : (Math.abs(v) < 0.5 * Math.pow(10, -(d || 0)) ? 0 : v).toFixed(d || 0).replace('-', '−'));

  function mount(layout, D, host, onFail) {
    const html = document.documentElement, stage = document.getElementById('stage');
    const mk = ST.MAKERS[makerNow()], L = mk.layout(), c = mk.col, f = mk.font, k = L.k, R = L.plate, P = L.pad;
    // The deck is drawn at one size and scaled to the stage.
    const fit = () => Math.min(stage.clientWidth / L.W, stage.clientHeight / L.H) || 1;
    const place = () => { host.style.width = L.W + 'px'; host.style.height = L.H + 'px'; host.style.transform = 'translate(-50%, -50%) scale(' + fit().toFixed(4) + ')'; };
    stage.hidden = false; stage.classList.remove('landscape-only'); host.classList.remove('grid-mode', 'compact');
    const rot = stage.querySelector('.hud-rotate'); if (rot) rot.remove();
    host.textContent = '';
    const root = E('div', 'st-deck', host), lit = E('div', 'st-lit', root); root.dataset.maker = mk.id; root.style.setProperty('--st-ink', rgba(c.ink)); root.style.setProperty('--st-font', f.css);
    place();
    const ro = typeof ResizeObserver === 'function' ? new ResizeObserver(place) : null; if (ro) ro.observe(stage);
    const dpr = clamp(Math.round((window.devicePixelRatio || 1) * fit() * 2) / 2, 1, 2);
    const calmQ = window.matchMedia('(prefers-reduced-motion: reduce)');
    let calm = calmQ.matches, hc = html.hasAttribute('data-contrast'), dead = false, raf = 0;
    const undo = [];
    const C = window.DeckCockpit.open(layout, D, { mem: MEM, host: root, logRows: 5 });
    const M = C.M, mem = C.mem, S = C.readings, N = M.panels.length;
    const sound = name => { if (window.DeckSound) window.DeckSound.play(name); };

    // ---------- layers, back to front: the cage, three plates, what is always there, effects
    const FULL = { x: 0, y: 0, w: L.W, h: L.H }, PR = { x: R.x - 20, y: R.y - 20, w: R.w + 40, h: Math.min(L.H, R.y + R.h + 20) - R.y + 20 }, PC = { x: PR.x + PR.w / 2, y: PR.y + PR.h / 2 };
    const layer = (r, d, cls, parent) => { const cv = makeCanvas(r.w, r.h, d); if (cls) cv.className = cls; cv.style.width = r.w + 'px'; cv.style.height = r.h + 'px'; cv._x.translate(-r.x, -r.y); if (parent) parent.appendChild(cv); return cv; };
    // where a plate stands: moved, turned about the maker's hinge if it has one, and made a little smaller
    const tf = s => 'translate(' + s.tx + 'px, ' + s.ty + 'px)' + (s.rot ? ' translate(' + (s.px - PC.x) + 'px, ' + (s.py - PC.y) + 'px) rotate(' + s.rot.toFixed(5) + 'rad) translate(' + (PC.x - s.px) + 'px, ' + (PC.y - s.py) + 'px)' : '') + ' scale(' + s.s + ')';
    const baseCv = layer(FULL, 1, 'st-base', lit), W = [];
    for (const d of [2, 1, 0]) {
      const el = box(E('div', 'st-plate', lit), PR); el.dataset.depth = d; el.style.transform = tf(mk.stack(d, L));
      W[d] = { el, cv: layer(PR, d ? 1 : dpr, '', el), pi: -1 };
    }
    const F = W[0]; F.hits = E('div', 'st-hits', F.el);
    const MID = L.mid, readCv = layer({ x: 0, y: 0, w: MID.w, h: 84 }, dpr, 'st-read', F.el);
    const alwaysCv = layer(FULL, dpr, 'st-always', lit), ahits = E('div', 'st-hits', lit), fxCv = layer(FULL, 1, 'st-fx', lit);
    const O = mk.outline(R, L.notches, k), bodyCv = layer(PR, dpr, '', null);
    const mx = document.createElement('canvas').getContext('2d');   // for measuring only

    // ---------- lettering: nothing smaller than the floor, and a name too long for its
    // place is broken in two, then set smaller, then closer, then narrower
    const B = { label: { font: f.label, weight: f.lw, track: f.lt, col: c.ink }, word: { font: f.word, weight: f.ww, track: f.wt, col: c.ink, italic: Boolean(f.wi), lower: Boolean(f.wl), scale: f.ws || 1 },
      value: { font: f.value, weight: f.vw, tab: f.tab, col: c.ink }, fig: { font: f.fig || f.value, weight: f.fw || 500, col: c.ink }, mark: { font: f.mark, weight: f.mw, track: f.mt, col: c.ink } };
    const say = (x, base, s, px, py, o) => {
      o = Object.assign({}, base, o); if (!(o.size >= FLOOR)) o.size = FLOOR;
      if (o.lower) s = String(s).toLowerCase(); if (o.scale && !o.fitted) o.size *= o.scale;
      if (o.squeeze && o.squeeze < 1) { x.save(); x.translate(px, py); x.scale(o.squeeze, 1); text(x, s, 0, 0, o); x.restore(); } else text(x, s, px, py, o);
    };
    const fits = new Map();
    function fitText(s, room, want, base, two) {
      if (base.lower) s = String(s).toLowerCase(); if (base.scale) want *= base.scale;
      const key = s + '|' + room + '|' + want + '|' + base.font + (two ? 2 : 1); let r = fits.get(key); if (r) return r;
      const w = (t, size, track) => measure(mx, t, { font: base.font, weight: base.weight, track: track === undefined ? base.track : track, size, italic: base.italic });
      let lines = [s];
      if (two && w(s, want) > room && /\S(\s+|\/)\S/.test(s)) {
        // a name breaks at a space, or after a stroke
        const ws = s.replace(/\/(?=\S)/g, '/\n').split(/\s+/), glue = list => list.reduce((t, q) => t + (t && !t.endsWith('/') ? ' ' : '') + q, ''); let best = null;
        for (let i = 1; i < ws.length; i++) { const a = glue(ws.slice(0, i)), b = glue(ws.slice(i)), m = Math.max(w(a, want), w(b, want)); if (a.length > 2 && b.length > 2 && (!best || m < best.m)) best = { m, lines: [a, b] }; }
        if (best) lines = best.lines;   // a sign or a letter alone is not a line
      }
      const wide = (size, track) => Math.max.apply(null, lines.map(t => w(t, size, track)));
      const size = Math.max(FLOOR, Math.min(want, want * room / Math.max(1, wide(want))));
      let track = base.track || 0; const over = wide(size) - room;
      if (over > 0) track = Math.max(0, track - over / (Math.max.apply(null, lines.map(t => t.length)) * size));
      const left = wide(size, track);
      r = { lines, size, track, squeeze: left > room ? room / left : 1, width: Math.min(left, room) }; fits.set(key, r); return r;
    }
    const sayFit = (x, base, s, px, py, room, want, o) => { const r = fitText(s, room, want, base, false); say(x, base, s, px, py, Object.assign({ size: r.size, track: r.track, squeeze: r.squeeze, fitted: true }, o)); return r; };

    // ---------- what a control shows
    const refused = {};   // button id: the PC would not take its press, a moment ago
    function lookOf(btn) {
      const ks = C.keyState(btn), on = ks.kind === 'on' || ks.kind === 'assumed', col = c[ks.color] || (on ? c.green : c.ink);
      let word = '', wcol = c.etch;
      if (ks.kind === 'unbound') { word = tr('BIND'); wcol = c.amber; }
      else if (refused[btn.id]) { word = tr('NOT TAKEN'); wcol = c.red; }
      else if (ks.kind === 'asked') { word = tr('SENT'); wcol = col; }
      else if (ks.kind === 'on') { word = ks.word ? tr(ks.word) : tr('ON'); wcol = col; }
      else if (ks.kind === 'assumed') { word = tr('ASSUMED'); wcol = col; }
      else if (ks.kind === 'unknown') word = tr('NOT KNOWN');
      else if (ks.stateful && btn.state.set !== false) word = tr('OFF');
      else if (btn.mode === 'hold') word = tr('HOLD');
      return { kind: ks.kind, col, word: up(word), wcol, tint: c[ks.color] || null };
    }
    function gearLook() {
      const g = C.gear.state();
      if (g.transit) return { kind: 'transit', col: c.amber, word: up(tr('MOVING')), wcol: c.amber, down: g.down };
      if (g.how === 'unknown') return { kind: 'unknown', col: c.etch, word: up(tr('NOT KNOWN')), wcol: c.etch, down: g.down };
      if (g.how === 'on') return { kind: 'on', col: c.green, word: up(tr('DOWN')), wcol: c.green, down: true };
      if (g.how === 'assumed') return { kind: 'assumed', col: c.green, word: up(tr('ASSUMED')), wcol: c.green, down: true };
      return { kind: 'off', col: c.ink, word: up(tr('UP')), wcol: c.etch, down: false };
    }
    // What a control shows is also on its element, for whoever can't see the glass.
    const tell = (el, look) => { if (el) { el.dataset.state = look.kind; el.dataset.word = look.word || ''; } };
    const PLAIN = { kind: 'off', col: c.ink, word: '', wcol: c.etch, tint: null };

    // ---------- the parts
    function drawFeed(x, p, look) {
      if (!p.feed) return; let on = 0, a = 0, dash = null; const w = 1.6;
      if (look.kind === 'on') { on = 1; a = 0.95; } else if (look.kind === 'assumed' || look.kind === 'transit') { on = 1; a = 0.6; dash = [5, 6]; }
      if (dash) { groove(x, p.feed, { etch: c.etch, ea: 0.2, w }); groove(x, p.feed, { col: look.col, a, lit: on, dash, w, fade: 0 }); }
      else groove(x, p.feed, { col: look.col, a, lit: on, etch: c.etch, ea: look.kind === 'unbound' ? 0.09 : 0.22, w });
      // the contact where the groove meets the edge that lights it
      const e = p.feed.p[0], n = p.feed.p[1], h = Math.abs(n[0] - e[0]) > Math.abs(n[1] - e[1]);
      x.beginPath(); if (h) { x.moveTo(e[0], e[1] - 3.2); x.lineTo(e[0], e[1] + 3.2); } else { x.moveTo(e[0] - 3.2, e[1]); x.lineTo(e[0] + 3.2, e[1]); }
      x.strokeStyle = on ? rgba(look.col, a) : rgba(c.etch, 0.4); x.lineWidth = 3; x.lineCap = 'butt'; x.stroke(); x.lineCap = 'round';
    }
    // The pilot takes the light first; the pad catches what spills past it.
    function drawGlass(x, p, look) {
      const pl = p.pl, body = pl.body, q = x.canvas._dpr, off = look.kind === 'unbound';
      frost(x, body, { col: c.etch, a: off ? 0.045 : 0.13, dpr: q }); frost(x, pl.pilot, { col: c.etch, a: off ? 0.08 : 0.2, dpr: q });
      if (look.kind === 'on') {
        fill(x, pl.pilot, look.col, 0.95);
        x.save(); x.beginPath(); body.trace(x); x.clip(); glow(x, p.feedPt[0], p.feedPt[1], Math.max(p.w, p.h) * 1.06, look.col, 0.24); x.restore();
        frost(x, body, { col: look.col, a: 0.1, dpr: q, solid: hc ? 0.2 : 0 });
      } else if (look.kind === 'assumed' || look.kind === 'transit') { stroke(x, pl.pilot, look.col, 0.95, 1.3); hatch(x, body, look.col, 0.3, 7, 1.6); }
      else if (look.kind === 'unknown') { stroke(x, pl.pilot, c.etch, 0.5, 1); hatch(x, body, c.etch, 0.14, 9, 1.2); }
      else if (look.tint) stroke(x, pl.pilot, look.tint, 0.8, 1.2);
      if (hc) stroke(x, p.shape, c.ink, off ? 0.3 : 0.8, 1.4);
    }
    // A pad's name and, under it, what it says of itself: ranged left from the pilot, or
    // set in the middle where the maker's pads are cut that way.
    function padText(x, p, label, word, wcol, la, quiet) {
      const cen = mk.center, lx = cen ? p.x + p.w / 2 : p.x + p.pl.tx + 12, room = cen ? p.w - 56 : p.w - p.pl.tx - (p.pl.rx || (p.side === 'r' ? 30 : 22)), align = cen ? 'center' : 'left';
      const fl = fitText(label, room, 16, B.label, true), y0 = cen ? p.y + p.h / 2 + (fl.lines.length > 1 ? -4 : 5) - (word ? 8 : 0) : p.y + 27;
      fl.lines.forEach((s, i) => say(x, B.label, s, lx, y0 + i * fl.size * 1.14, { size: fl.size, track: fl.track, squeeze: fl.squeeze, a: la, align }));
      if (!quiet && word) sayFit(x, B.word, word, lx, p.y + p.h - (cen ? 15 : 12), room, 13, { col: wcol, a: wcol === c.etch ? 0.82 : 1, align });
    }
    function drawPad(x, p, dim) {
      const look = p.kind === 'btn' ? lookOf(p.btn) : Object.assign({}, PLAIN, { word: p.word || '', wcol: p.kind === 'switch' ? c.accent : c.etch });
      drawFeed(x, p, look); drawGlass(x, p, look);
      padText(x, p, p.label, look.word, look.wcol, (look.kind === 'unbound' ? 0.42 : look.kind === 'on' || look.kind === 'assumed' ? 1 : 0.86) * (dim ? 0.55 : 1), dim);
      if (!dim) tell(p.el, look);
    }
    // A small pad with no feed of its own: the maker says where its pilot is.
    function drawKey(x, r, label, look, o) {
      o = o || {}; const sh = mk.keyShape(r), strip = mk.keyPilot(r), cx = r.x + r.w / 2, two = r.h >= 56 && Boolean(look.word), drop = mk.keyDrop || 0;
      if (o.solid) fill(x, sh, o.solid, 1); else frost(x, sh, { col: c.etch, a: look.kind === 'unbound' ? 0.05 : 0.12, dpr: x.canvas._dpr });
      if (look.kind === 'on') fill(x, strip, look.col, 0.95); else if (look.kind === 'assumed') stroke(x, strip, look.col, 0.9, 1); else if (look.kind === 'unknown') { hatch(x, strip, c.etch, 0.5, 4, 1); if (drop) stroke(x, strip, c.etch, 0.5, 1); }
      if (hc && !o.solid) stroke(x, sh, c.ink, 0.8, 1.2);
      sayFit(x, B.label, label, cx, r.y + r.h / 2 + (two ? -4 : 5) + (two ? 0 : drop), r.w - 16, o.size || 13.5, { align: 'center', col: o.solid ? DARK : c.ink, a: (look.kind === 'unbound' ? 0.42 : 0.92) * (o.dim ? 0.55 : 1) });
      if (two && !o.dim) sayFit(x, B.word, look.word, cx, r.y + r.h - 12, r.w - 16, 12, { align: 'center', col: o.solid ? DARK : look.wcol, a: 0.9 });
    }
    function drawBead(x, cx, cy, col, r) {
      glow(x, cx, cy, r * 1.7, col, 0.3); dot(x, cx, cy, r, col, 0.96); dot(x, cx - r * 0.28, cy - r * 0.3, r * 0.34, [255, 255, 255], 0.4);
      x.beginPath(); x.arc(cx, cy, r, 0, TAU); x.strokeStyle = 'rgba(0,0,0,.55)'; x.lineWidth = 1; x.stroke();
    }
    const LV = L.lever, leverGeom = p => ({ cx: p.x + p.pl.tx + (p.w - p.pl.tx) / 2, yU: p.y + LV.up, yD: p.y + p.h - LV.down });
    function drawLever(x, p, dim) {
      const look = gearLook(), g = leverGeom(p), cen = mk.center, lx = cen ? g.cx : p.x + p.pl.tx + 12, room = p.w - p.pl.tx - 22, align = cen ? 'center' : 'left';
      drawFeed(x, p, look); drawGlass(x, p, look);
      groove(x, Path.line([g.cx, g.yU - 22], [g.cx, g.yD + 22]), { etch: c.etch, ea: 0.5, w: 5 });
      for (const y of [g.yU - 22, g.yD + 22]) groove(x, Path.line([g.cx - 16, y], [g.cx + 16, y]), { etch: c.etch, ea: 0.5, w: 1.6 });
      sayFit(x, B.label, p.label, lx, p.y + LV.label, LV.room || room, 16, { a: dim ? 0.55 : 1, align });
      if (!dim) sayFit(x, B.word, look.word, lx, p.y + p.h - LV.word, LV.wroom || room, 13, { col: look.wcol, a: look.wcol === c.etch ? 0.82 : 1, align });
      if (dim) mk.grip(x, g.cx, look.down ? g.yD : g.yU);
    }
    // Our own picture of a ship from the front, with its gear as far out as `gear` says.
    function shipFront(x, cx, cy, s, gear, o) {
      const body = Path.round([[cx - s * 0.3, cy + s * 0.02], [cx - s * 0.13, cy - s * 0.2], [cx + s * 0.13, cy - s * 0.2], [cx + s * 0.3, cy + s * 0.02], [cx + s * 0.12, cy + s * 0.14], [cx - s * 0.12, cy + s * 0.14]], s * 0.06, true);
      groove(x, body, o); groove(x, Path.line([cx - s * 0.3, cy + s * 0.02], [cx - s, cy + s * 0.08], [cx - s * 1.04, cy - s * 0.12]), o); groove(x, Path.line([cx + s * 0.3, cy + s * 0.02], [cx + s, cy + s * 0.08], [cx + s * 1.04, cy - s * 0.12]), o);
      groove(x, Path.arc(cx, cy - s * 0.2, s * 0.09, s * 0.09, Math.PI, TAU, 10), o);
      if (gear > 0.02) for (const [fx, fy, l] of [[cx, cy + s * 0.14, s * 0.3], [cx - s * 0.58, cy + s * 0.06, s * 0.38], [cx + s * 0.58, cy + s * 0.06, s * 0.38]]) {
        groove(x, Path.line([fx, fy], [fx, fy + l * gear]), o); if (gear > 0.98) groove(x, Path.line([fx - s * 0.07, fy + l], [fx + s * 0.07, fy + l]), o);
      }
    }

    // ---------- the middle of a plate: what its mechanisms and the record need
    const powerGeom = b => { const n = C.power.length, cw = b.w / 3, x0 = b.x + (b.w - n * cw) / 2; return C.power.map((m, i) => { const cx = x0 + cw * (i + 0.5), yt = b.y + 44, yb = b.y + b.h - 72; return { m, cx, yt, yb, cy: (yt + yb) / 2, step: (yb - yt) / (2 * m.steps), tog: m.toggle ? { x: cx - 64, y: b.y + b.h - 50, w: 128, h: 48 } : null }; }); };
    const faderGeom = b => { const m = C.fader, x0 = b.x + 24, x1 = b.x + b.w - 24; return { m, x0, x1, cy: b.y + 56, cx: (x0 + x1) / 2, step: (x1 - x0) / (2 * m.steps) }; };
    const slideGeom = b => ({ x0: b.x + 30, x1: b.x + b.w - 30, cy: b.y + 68, guard: { x: b.x, y: b.y + 38, w: 168, h: 60 } });
    const signed = v => (v > 0 ? '+' : v < 0 ? '−' : '') + Math.abs(v);
    let ejectArmed = false;
    const BLOCK = {
      read() {},
      power(x, b, dim) {
        for (const g of powerGeom(b)) {
          const m = g.m, col = c[m.color] || c.accent, v = m.get();
          sayFit(x, B.label, up(tr(m.item.label || m.item.id)), g.cx - 10, b.y + 20, 96, 15, { align: 'right', a: dim ? 0.55 : 1 });
          if (!dim) say(x, B.fig, signed(v), g.cx + 2, b.y + 22, { size: 22, col: v ? col : c.etch, a: v ? 1 : 0.8 });
          groove(x, Path.line([g.cx, g.yb], [g.cx, g.yt]), { etch: c.etch, ea: 0.34, w: 2.2 });
          for (let s = -m.steps; s <= m.steps; s++) { const y = g.cy - s * g.step, h = s === 0 ? 13 : 6, on = v && s * v > 0 && Math.abs(s) <= Math.abs(v); groove(x, Path.line([g.cx - h, y], [g.cx + h, y]), on ? { col, a: 0.9, lit: 1, w: 1.4, fade: 0 } : { etch: c.etch, ea: s === 0 ? 0.6 : 0.36, w: 1.4 }); }
          if (v) groove(x, Path.line([g.cx, g.cy], [g.cx, g.cy - v * g.step]), { col, a: 0.95, lit: 1, w: 3, fade: 0 });
          if (dim) drawBead(x, g.cx, g.cy - v * g.step, col, 8);
          if (g.tog) drawKey(x, g.tog, up(tr(m.toggle.label || m.toggle.id)), lookOf(m.toggle));
        }
      },
      fader(x, b, dim) {
        const g = faderGeom(b), m = g.m, col = c[m.color] || c.accent, v = m.get();
        sayFit(x, B.label, up(tr(m.item.label || m.item.id)), b.x, b.y + 20, b.w - 60, 15, { a: dim ? 0.55 : 1 });
        if (!dim) say(x, B.fig, signed(v), b.x + b.w, b.y + 22, { size: 22, align: 'right', col: v ? col : c.etch, a: v ? 1 : 0.8 });
        groove(x, Path.line([g.x0, g.cy], [g.x1, g.cy]), { etch: c.etch, ea: 0.34, w: 2.2 });
        for (let s = -m.steps; s <= m.steps; s++) { const px = g.cx + s * g.step, h = s === 0 ? 13 : 6, on = v && s * v > 0 && Math.abs(s) <= Math.abs(v); groove(x, Path.line([px, g.cy - h], [px, g.cy + h]), on ? { col, a: 0.9, lit: 1, w: 1.4, fade: 0 } : { etch: c.etch, ea: s === 0 ? 0.6 : 0.36, w: 1.4 }); }
        if (v) groove(x, Path.line([g.cx, g.cy], [g.cx + v * g.step, g.cy]), { col, a: 0.95, lit: 1, w: 3, fade: 0 });
        if (dim) drawBead(x, g.cx + v * g.step, g.cy, col, 8);
      },
      well(x, b, dim) {
        const look = gearLook(), cx = b.x + 112, cy = b.y + 54, o = { w: 1.9, fade: 0 };
        if (look.kind === 'off' || look.kind === 'unknown') Object.assign(o, { etch: c.etch, ea: look.kind === 'off' ? 0.6 : 0.34 });
        else Object.assign(o, { col: look.col, a: look.kind === 'on' ? 0.95 : 0.7, lit: 1, dash: look.kind === 'on' ? null : [5, 6] });
        shipFront(x, cx, cy, 60, look.kind === 'transit' ? 0.5 : look.down && look.kind !== 'unknown' ? 1 : 0, o);
        groove(x, Path.line([b.x + 12, b.y + b.h - 22], [b.x + 212, b.y + b.h - 22]), { etch: c.etch, ea: 0.4, w: 1.4 });
        if (!dim) say(x, B.mark, look.word, b.x + 252, b.y + 66, { size: 34, col: look.wcol === c.etch ? c.ink : look.wcol, a: look.wcol === c.etch ? 0.6 : 1 });
      },
      slide(x, b, dim) {
        const g = slideGeom(b), on = ejectArmed && !dim, run = Path.line([g.x0, g.cy], [g.x1, g.cy]), flap = mk.padShape(g.guard, k);
        sayFit(x, B.label, up(tr(C.eject.btn.label || 'Eject')), b.x + b.w, b.y + 22, b.w - 150, 15, { align: 'right', col: c.red, a: dim ? 0.5 : 0.95 });
        if (on) { groove(x, run, { col: c.red, a: 0.85, lit: 1, dash: [6, 7], w: 2.2, fade: 0 }); say(x, B.word, up(tr('ARMED')), b.x, b.y + 22, { size: 13, col: c.red }); }
        else groove(x, run, { etch: c.etch, ea: 0.36, w: 2.2 });
        stroke(x, Path.arc(g.x1, g.cy, 15, 15, 0, TAU, 28), on ? c.red : c.etch, on ? 0.95 : 0.45, 1.6);
        if (on) { x.save(); x.setLineDash([4, 5]); stroke(x, flap, c.amber, 0.6, 1.2); x.restore(); return; }
        frost(x, flap, { col: c.amber, a: 0.2, dpr: x.canvas._dpr }); hatch(x, flap, c.amber, dim ? 0.3 : 0.6, 12, 4); stroke(x, flap, c.amber, 0.85, 1.3);
        if (!dim) { const t = { x: g.guard.x + 44, y: g.guard.y + 18, w: 80, h: 24 }; fill(x, mk.chip(t), c.amber, 1); sayFit(x, B.label, up(tr('GUARD')), t.x + t.w / 2, t.y + 17, t.w - 10, 13, { align: 'center', col: DARK }); }
      },
      record(x, b, dim) {
        if (dim) return;
        C.log().slice(0, Math.floor(b.h / 28)).forEach((e, i) => {
          const y = b.y + 20 + i * 28;
          sayFit(x, B.label, up(tr(e.btn.label || e.id)), b.x, y, b.w - 130, 13.5, { a: i ? 0.62 : 0.92 });
          say(x, B.word, up(tr(e.taken ? 'SENT' : 'NOT TAKEN')), b.x + b.w, y, { size: 12.5, align: 'right', col: e.taken ? c.etch : c.red, a: e.taken ? 0.8 : 1 });
        });
      },
    };

    // ---------- a panel, laid out as a plate
    // Its controls go down the two sides where the thumbs are, the first of them at the
    // top, and along the foot when the sides are full. More than a plate holds are on
    // further pages of the same plate. The mechanisms written in the panel take the middle.
    const info = M.panels.map(p => {
      const at = M.mech.at, I = { ids: new Set(), groups: new Set(), lit: new Set(), refused: 0 };
      const add = b => { if (!b) return; I.ids.add(b.id); if (b.state && typeof b.state.group === 'string') { I.groups.add(b.state.group); if (b.state.set !== false) I.lit.add(b.state.group); } };
      for (const e of p.entries) add(e.btn);
      if (at.lever === p.id) add(M.mech.lever.button);
      if (at.levels === p.id) { for (const lv of M.mech.levels) { add(lv.up); add(lv.down); } for (const b of M.mech.toggles) add(b); }
      if (at.fader === p.id) { add(M.mech.fader.up); add(M.mech.fader.down); }
      if (at.slider === p.id) add(M.mech.slider);
      return I;
    });
    const KEY = { h: 56, gap: 10 }, T = L.title;
    let models = {};
    function model(pi) {
      const p = M.panels[pi]; if (models[p.id]) return models[p.id];
      const at = M.mech.at, has = { lever: Boolean(C.gear) && at.lever === p.id, power: C.power.length > 0 && at.levels === p.id, fader: Boolean(C.fader) && at.fader === p.id, slide: Boolean(C.eject) && at.slider === p.id };
      // the middle, from the plate's name down: the readings, this panel's mechanisms,
      // then as many rows of keys as are left
      const floor = MID.floor, blocks = []; let y = MID.y;
      const take = (kind, h) => { if (y + h <= floor) { blocks.push({ kind, x: MID.x, y, w: MID.w, h }); y += h + 12; } };
      take('read', 84); if (has.power) take('power', 278); if (has.fader) take('fader', 84); if (has.lever) take('well', 126); if (has.slide) take('slide', 108);
      const vis = C.visible(p), capL = has.lever ? L.caps.lever : L.caps.l, capR = L.caps.r, rowsMax = Math.max(0, Math.floor((floor - y + KEY.gap) / (KEY.h + KEY.gap))), cap = capL + capR + rowsMax * 3;
      const pages = vis.length > cap ? Math.ceil(vis.length / (cap - 1)) : 1, page = clamp(mem.pages[p.id] | 0, 0, pages - 1);
      const items = pages > 1 ? vis.slice(page * (cap - 1), (page + 1) * (cap - 1)) : vis, n = items.length;
      let nL, nR; if (n >= capL + capR) { nL = capL; nR = capR; } else { nR = Math.min(capR, n >> 1); nL = n - nR; if (nL > capL) { nL = capL; nR = n - nL; } }
      const cap1 = s => s.charAt(0).toUpperCase() + s.slice(1);
      const spec = e => (e.local ? { kind: 'switch', sw: e.local, label: up(tr(e.local.label || e.local.group)), word: up(tr(cap1(String(C.switchVal(e.local.group))))) } : { kind: 'btn', btn: e.btn, label: up(tr(e.btn.label || e.btn.id)) });
      const left = items.slice(0, nL).map(spec).reverse(), right = items.slice(nL, nL + nR).map(spec).reverse(), rest = items.slice(nL + nR).map(spec);
      if (has.lever) left.unshift({ kind: 'lever', h: 232, label: up(tr(C.gear.item.label || C.gear.btn.label || 'Gear')) });
      const lp = mk.column(left, 'l', R, L, 0), rp = mk.column(right, 'r', R, L, L.notches[0] ? L.notches[0].h : 0);
      mk.feeds(lp, 'l', R, R.y + R.h * 0.56, k); mk.feeds(rp, 'r', R, R.y + R.h * 0.5, k);
      const pads = lp.concat(rp); for (const q of pads) { q.shape = mk.padShape(q, k); q.pl = mk.pilot(q, k); }
      if (pages > 1) rest.push({ kind: 'more', label: up(tr('MORE')), word: (page + 1) + '/' + pages });
      const kw = (MID.w - 2 * KEY.gap) / 3, keys = rest.map((s, i) => Object.assign(s, { r: { x: MID.x + (i % 3) * (kw + KEY.gap), y: y + Math.floor(i / 3) * (KEY.h + KEY.gap), w: kw, h: KEY.h } }));
      for (const q of keys) q.shape = mk.keyShape(q.r);
      const rows = Math.ceil(keys.length / 3), bus = rows ? mk.bus({ x: MID.x - 12, R, rows: Array.from({ length: rows }, (_, i) => { const top = y + i * (KEY.h + KEY.gap), x1 = MID.x + Math.min(3, keys.length - i * 3) * (kw + KEY.gap) - KEY.gap; return { top, foot: top + KEY.h, x0: MID.x, x1, xc: x1 - kw / 2 }; }) }) : null;
      y += rows * (KEY.h + KEY.gap);
      if (floor - y >= 48) blocks.push({ kind: 'record', x: MID.x, y: y + 6, w: MID.w, h: floor - y - 6 });
      return (models[p.id] = { p, pi, pads, keys, bus, blocks, pages, page, title: up(tr(p.title)), mech: has.lever || has.power || has.fader || has.slide });
    }
    function drawPlate(d) {
      const w = W[d], x = w.cv._x; clear(w.cv); if (w.pi < 0) return;
      const m = model(w.pi), dim = d > 0;
      if (!dim) fill(x, O, mk.under, 0.84);   // the plate in front hides most of what is behind it
      x.drawImage(bodyCv, PR.x, PR.y, PR.w, PR.h);
      sayFit(x, B.mark, m.title, T.x, T.y, T.room, T.size, { a: dim ? 0.5 : 0.94 });
      if (m.pages > 1 && !dim) say(x, B.word, (m.page + 1) + '/' + m.pages, T.page.x, T.page.y, { size: 15, align: T.page.align, col: c.etch, a: 0.9 });
      if (T.rule) groove(x, Path.line([MID.x, T.rule], [MID.x + MID.w, T.rule]), { etch: c.etch, ea: 0.3, w: 1.2 });
      for (const p of m.pads) (p.kind === 'lever' ? drawLever : drawPad)(x, p, dim);
      // the keys in the middle share one feed, run the maker's way
      if (m.bus) for (const q of m.bus) groove(x, q, { etch: c.etch, ea: 0.3, w: 1.6 });
      for (const q of m.keys) { const look = q.kind === 'btn' ? lookOf(q.btn) : Object.assign({}, PLAIN, { word: q.word, wcol: q.kind === 'switch' ? c.accent : c.etch }); drawKey(x, q.r, q.label, look, { dim }); if (!dim) tell(q.el, look); }
      for (const b of m.blocks) BLOCK[b.kind](x, b, dim);
    }

    // ---------- the readings: their own small sheet, so the game can talk without the plate being drawn again
    let readAt = null, readSig = '';
    const sigOfRead = () => (S.live ? [num(S.spd), S.alt === undefined ? '' : Math.round(S.alt / (S.alt >= 10000 ? 100 : 1)), num(S.g, 1), num(S.h2), num(S.hull), num(S.shield)].join('|') : '');
    function drawRead() {
      clear(readCv); readSig = sigOfRead(); if (!readAt || !S.live) return;
      const x = readCv._x;
      [['SPEED', num(S.spd)], ['ALT', S.alt === undefined ? '' : S.alt >= 10000 ? num(S.alt / 1000, 1) + 'k' : num(S.alt)], ['G', num(S.g, 1)]].forEach(([name, v], i) => {
        const px = i * 112; say(x, B.label, up(tr(name)), px, 14, { size: FLOOR, a: 0.7 }); say(x, B.value, v || '– –', px, 62, { size: 40 * (f.vs || 1), a: v ? 1 : 0.5 });
      });
      [['H2', S.h2, 20, c.amber], ['HULL', S.hull, 60, c.red], ['SHIELD', S.shield, 25, c.amber]].forEach(([name, v, low, warn], i) => {
        const y = 12 + i * 26, bar = { x: 372, y: y - 2, w: 82, h: 9 }, sh = Path.round([[bar.x, bar.y], [bar.x + bar.w, bar.y], [bar.x + bar.w, bar.y + bar.h], [bar.x, bar.y + bar.h]], 4.5, true), col = v !== undefined && v < low ? warn : c.green;
        say(x, B.label, up(tr(name)), 364, y + 7, { size: FLOOR, align: 'right', a: 0.7 }); frost(x, sh, { col: c.etch, a: 0.16, dpr });
        if (v === undefined) { hatch(x, sh, c.etch, 0.3, 6, 1); return; }
        x.save(); x.beginPath(); x.rect(bar.x, bar.y, bar.w * clamp(v / 100), bar.h); x.clip(); fill(x, sh, col, 0.9); x.restore();
        say(x, B.fig, num(v), MID.w, y + 7, { size: 12.5, align: 'right', col, tab: 0.56 });
      });
    }

    // ---------- what is always there: the spine, the alert line, the two connections,
    // the layout's top-bar buttons, set up, fullscreen and talk
    const per = N > 8 ? 7 : 8, spages = Math.max(1, Math.ceil(N / per));
    let spine = 0, note = '', talking = false;
    const topItems = M.chrome.map(btn => ({ btn, label: up(tr(btn.label || btn.id)) })).concat(M.voice ? [{ voice: true, label: up(tr('VOICE')) }] : []);
    { const n = topItems.length, w = n ? Math.min(118, (L.top.w - (n - 1) * 6) / n) : 0; topItems.forEach((it, i) => { it.r = { x: L.top.x + L.top.w - (n - i) * w - (n - 1 - i) * 6, y: L.top.y, w, h: L.top.h }; }); }
    const half = (L.mode.w - 6) / 2, modes = [{ r: { x: L.mode.x, y: L.mode.y, w: half, h: L.mode.h }, label: up(tr('SET UP')), name: 'Deck settings', go: () => D.openPicker() },
      { r: { x: L.mode.x + half + 6, y: L.mode.y, w: half, h: L.mode.h }, label: up(tr('FULL SCRN')), name: 'Fullscreen', go: () => D.toggleFullscreen() }];
    function tabLine(pi) {
      const I = info[pi]; if (I.refused) return { word: up(tr('NOT TAKEN')), col: c.red, hollow: false };
      let on = 0, as = 0; for (const g of I.lit) { const h = C.how(g); if (h === 'on') on++; else if (h === 'assumed') as++; }
      return on ? { word: on + ' ' + up(tr('ON')), col: c.green, hollow: false } : as ? { word: as + ' ' + up(tr('ASSUMED')), col: c.green, hollow: true } : null;
    }
    // the spine's elements say which plate each stands for, and which one is in front
    const nameTabs = () => L.tabs.forEach((t, i) => { if (!t.hit) return; const more = N > 8 && i === 7, pi = spine * per + i, there = more || (i < per && pi < N); t.hit.hidden = !there; if (!there) return; t.hit.setAttribute('aria-label', more ? tr('MORE') : tr(M.panels[pi].title)); t.hit.setAttribute('aria-pressed', String(!more && pi === F.pi)); });
    const sigOfAlerts = () => C.alerts().map(a => a.id).join(',') + '|' + S.pc + '|' + S.link;
    let alertSig = '';
    function drawAlways() {
      const x = alwaysCv._x; clear(alwaysCv); alertSig = sigOfAlerts(); nameTabs();
      // the two connections: to the PC, and the PC's to the game
      const lamp = (cx, cy, col, kind) => { const ring = Path.arc(cx, cy, 5, 5, 0, TAU, 20); if (kind === 'on') fill(x, ring, col, 0.95); else stroke(x, ring, col, kind === 'off' ? 0.45 : 0.95, 1.4); };
      lamp(L.link.x + 8, L.link.y + 20, S.pc ? c.green : c.amber, S.pc ? 'on' : 'hollow'); say(x, B.label, up(tr('PC')), L.link.x + 20, L.link.y + 25, { size: 13, a: 0.9 });
      const gl = S.live ? 'on' : !S.link || S.link === 'off' ? 'off' : 'hollow';
      lamp(L.link.x + 70, L.link.y + 20, gl === 'on' ? c.green : gl === 'off' ? c.etch : c.amber, gl); sayFit(x, B.label, up(tr('GAME')), L.link.x + 82, L.link.y + 25, 70, 13, { a: gl === 'off' ? 0.6 : 0.9 });
      // the alert line: the most pressing thing first, and how many more
      const al = C.alerts(), A = L.alert, first = note ? { text: note, color: 'red' } : al[0];
      root.dataset.alert = note ? 'NOT TAKEN' : al.map(a => a.id).join(' ');
      if (first) { const col = c[first.color] || c.amber, more = !note && al.length > 1 ? '  +' + (al.length - 1) : ''; fill(x, Path.rect(A.x, A.y + 10, 5, A.h - 16), col, 1); sayFit(x, B.label, (note ? up(tr('NOT TAKEN')) + '  ' + up(note) : up(tr(first.text)) + more), A.x + 16, A.y + 27, A.w - 20, 16, { col }); }
      else { stroke(x, Path.rect(A.x, A.y + 10, 5, A.h - 16), c.etch, 0.45, 1); say(x, B.label, up(tr('NO ALERTS')), A.x + 16, A.y + 27, { size: 14, col: c.etch, a: 0.8 }); }
      for (const it of topItems) drawKey(x, it.r, it.label, it.btn ? lookOf(it.btn) : PLAIN);
      // the spine: a plate's edge each, with one line of what is lit on it
      for (let i = 0; i < L.tabs.length; i++) {
        const t = L.tabs[i], more = N > 8 && i === 7, pi = spine * per + i; if (!more && (i >= per || pi >= N)) continue;
        const sel = !more && pi === F.pi, sh = mk.tabShape(t), ink = sel ? DARK : c.ink, depth = more ? -1 : W.findIndex(w => w.pi === pi), cen = mk.center, tx = cen ? t.x + t.w / 2 : t.x + 13, align = cen ? 'center' : 'left';
        // a leaf is turned on its fan and lifted by how far forward its plate is
        const lift = mk.lift ? mk.lift[depth >= 0 ? depth : 3] || 0 : 0, mcx = t.x + t.w / 2, mcy = t.y + t.h / 2;
        x.save(); if (t.rot || lift) { x.translate(mcx, mcy); x.rotate(t.rot || 0); x.translate(-mcx, -mcy - lift); }
        if (sel) fill(x, sh, c.accent, 1); else { frost(x, sh, { col: c.etch, a: 0.1, dpr }); if (hc) stroke(x, sh, c.ink, 0.7, 1.2); }
        if (!sel) { const mark = mk.tabMark(t); if (mark.closed) { if (depth > 0) fill(x, mark, c.accent, depth === 1 ? 0.9 : 0.45); else stroke(x, mark, c.etch, 0.5, 1); } else groove(x, mark, depth > 0 ? { col: c.accent, a: depth === 1 ? 0.8 : 0.4, lit: 1, w: 1.8, fade: 0 } : { etch: c.etch, ea: 0.4, w: 1.8 }); }
        const fl = fitText(more ? up(tr('MORE')) : up(tr(M.panels[pi].title)), t.w - (cen ? 16 : 26), 15, B.label, true), line = more ? { word: (spine + 1) + '/' + spages, col: c.etch } : tabLine(pi);
        fl.lines.forEach((s, j) => say(x, B.label, s, tx, t.y + (cen ? (fl.lines.length > 1 ? 27 : 34) : fl.lines.length > 1 ? 22 : 29) + j * fl.size * 1.12, { size: fl.size, track: fl.track, squeeze: fl.squeeze, col: ink, a: sel ? 1 : 0.9, align }));
        if (line) {
          const col = sel ? DARK : line.col, cy = t.y + t.h - (cen ? 13 : 15), ring = !more, wr = fitText(line.word, t.w - 42, 12.5, B.word, false), x0 = cen ? tx - (wr.width + (ring ? 13 : 0)) / 2 : t.x + (ring ? 14 : 13);
          if (ring) { const o = Path.arc(x0 + 4, cy, 4, 4, 0, TAU, 16); if (line.hollow) stroke(x, o, col, 1, 1.4); else fill(x, o, col, 1); }
          sayFit(x, B.word, line.word, x0 + (ring ? (cen ? 13 : 15) : 0), cy + 4.5, t.w - 42, 12.5, { col, a: col === c.etch ? 0.85 : 1 });
        }
        x.restore();
      }
      for (const md of modes) drawKey(x, md.r, md.label, PLAIN, { size: 12.5 });
      { const p = talkPad, look = talking ? { kind: 'on', col: c.green } : PLAIN; drawGlass(x, p, look);
        padText(x, p, up(tr('TALK')), up(tr(talking ? 'ON' : 'HOLD')), talking ? c.green : c.etch, 1); }
    }
    const talkPad = Object.assign({ side: 'l', feedPt: [L.ptt.x, L.ptt.y + L.ptt.h / 2] }, L.ptt); talkPad.shape = mk.padShape(talkPad, k); talkPad.pl = mk.pilot(talkPad, k);

    // ---------- effects: the bloom under a finger, a press on its way down the feed, a refusal
    const fx = [];
    function drawFx(now) {
      const x = fxCv._x; clear(fxCv);
      for (let i = fx.length - 1; i >= 0; i--) {
        const e = fx[i], u = calm ? 0.5 : (now - e.t) / e.ms; if ((now - e.t) / e.ms >= 1) { fx.splice(i, 1); continue; }
        if (e.kind === 'pulse') { groove(x, e.feed, { pulse: { pos: u * 1.2, a: 0.7, len: 54 }, col: e.col, w: 1.6 }); continue; }
        x.save(); x.beginPath(); e.shape.trace(x); x.clip();
        if (e.kind === 'press') glow(x, e.x, e.y, 16 + e.reach * ease(u), c.ink, 0.5 * (1 - u));
        else { const v = 1 - u; x.fillStyle = rgba(c.red, 0.6 * v * v); x.fillRect(0, 0, L.W, L.H); }
        x.restore();
      }
    }
    const effect = e => { e.t = performance.now(); e.ms = calm ? 150 : e.ms; fx.push(e); want(); };
    const at = (cx, cy) => { const b = root.getBoundingClientRect(), s = b.width / L.W || 1; return { x: (cx - b.left) / s, y: (cy - b.top) / s }; };
    const bloom = (h, shape) => h.addEventListener('pointerdown', e => { if (D.swiping()) return; const p = at(e.clientX, e.clientY), b = shape.bounds(); effect({ kind: 'press', shape, x: p.x, y: p.y, reach: Math.max(b.w, b.h) * 1.2, ms: 420 }); });

    // ---------- touch
    // A tap on something that presses no key counts on lift, and not when the finger
    // slid away or the touch turned into a swipe.
    function tap(el, fn) {
      let p = null;
      el.addEventListener('pointerdown', e => { if (p || D.swiping()) return; p = { id: e.pointerId, x: e.clientX, y: e.clientY }; });
      const end = e => { if (!p || e.pointerId !== p.id) return; const q = p; p = null; if (e.type === 'pointerup' && !D.swiping() && Math.hypot(e.clientX - q.x, e.clientY - q.y) < 16) fn(e); };
      el.addEventListener('pointerup', end); el.addEventListener('pointercancel', end);
      el.addEventListener('contextmenu', e => e.preventDefault());
    }
    function drag(el, o) {
      let id = null;
      el.addEventListener('pointerdown', e => { if (id !== null || D.swiping()) return; const p = at(e.clientX, e.clientY); if (o.start(p) === false) return; id = e.pointerId; try { el.setPointerCapture(id); } catch (err) { /* it still follows inside the element */ } });
      el.addEventListener('pointermove', e => { if (e.pointerId === id) o.move(at(e.clientX, e.clientY)); });
      const end = e => { if (e.pointerId !== id) return; id = null; o.end(at(e.clientX, e.clientY), e.type === 'pointerup'); };
      el.addEventListener('pointerup', end); el.addEventListener('pointercancel', end);
      el.addEventListener('contextmenu', e => e.preventDefault());
    }
    const hit = (parent, r, name, o) => { const h = box(E('div', 'st-hit', parent), o ? { x: r.x - o.x, y: r.y - o.y, w: r.w, h: r.h } : r); if (name) { h.setAttribute('role', 'button'); h.setAttribute('aria-label', name); } return h; };

    // ---------- the plate in front, wired: a clear element over each control, and the
    // parts that move under a finger as small sheets of their own
    let parts = [], rests = [], held = 0, shapes = {}, feeds = {};
    const ticks = new Set();
    const sprite = (w, h, draw) => { const cv = makeCanvas(w, h, dpr); cv.className = 'st-spr'; cv.style.width = w + 'px'; cv.style.height = h + 'px'; draw(cv._x); F.el.appendChild(cv); parts.push(cv); return cv; };
    const move = (cv, cx, cy) => { cv.style.transform = 'translate(' + (cx - PR.x - cv._w / 2).toFixed(1) + 'px, ' + (cy - PR.y - cv._h / 2).toFixed(1) + 'px)'; };
    const settle = () => { if (!held) for (const fn of rests) fn(); };
    // A bead on a beam: it follows the finger, and the level follows it a step at a time,
    // at the pace the PC can press.
    function beam(h, m, spr, valueAt, posOf) {
      let wantV = null, timer = 0;
      const chase = () => { if (wantV === null) return; const v = m.get(); if (wantV !== v) m.step(wantV > v ? 1 : -1); };
      const rest = () => { const q = posOf(m.get()); move(spr, q.x, q.y); };
      drag(h, {
        start(p) { held++; spr.classList.add('drag'); wantV = m.get(); timer = setInterval(chase, 150); ticks.add(timer); this.move(p); },
        move(p) { const v = clamp(valueAt(p), -m.steps, m.steps), q = posOf(v); move(spr, q.x, q.y); wantV = Math.round(v); chase(); },
        end() { held--; spr.classList.remove('drag'); clearInterval(timer); ticks.delete(timer); wantV = null; m.release(); rest(); },
      });
      rests.push(rest); rest();
    }
    const WIRE = {
      power(b) {
        for (const g of powerGeom(b)) {
          const m = g.m, col = c[m.color] || c.accent, h = hit(F.hits, { x: g.cx - 52, y: g.yt - 20, w: 104, h: g.yb - g.yt + 40 }, tr(m.item.label || m.item.id), PR);
          beam(h, m, sprite(34, 34, x => drawBead(x, 17, 17, col, 9)), p => (g.cy - p.y) / g.step, v => ({ x: g.cx, y: g.cy - v * g.step }));
          if (g.tog) { const t = hit(F.hits, g.tog, '', PR), sh = mk.keyShape(g.tog); C.bind(t, m.toggle); bloom(t, sh); shapes[m.toggle.id] = sh; }
        }
      },
      fader(b) {
        const g = faderGeom(b), m = g.m, h = hit(F.hits, { x: g.x0 - 22, y: g.cy - 30, w: g.x1 - g.x0 + 44, h: 60 }, tr(m.item.label || m.item.id), PR);
        beam(h, m, sprite(34, 34, x => drawBead(x, 17, 17, c[m.color] || c.accent, 9)), p => (p.x - g.cx) / g.step, v => ({ x: g.cx + v * g.step, y: g.cy }));
      },
      // The slide that ejects: its guard is tapped away first, and closes again by itself.
      slide(b) {
        const g = slideGeom(b), spr = sprite(34, 34, x => drawBead(x, 17, 17, c.red, 9));
        const track = hit(F.hits, { x: g.x0 - 24, y: g.cy - 30, w: g.x1 - g.x0 + 48, h: 60 }, tr(C.eject.btn.label || 'Eject'), PR), guard = hit(F.hits, g.guard, tr('GUARD'), PR);
        let timer = 0;
        const arm = on => { ejectArmed = on; guard.hidden = on; spr.style.opacity = on ? '1' : '0'; clearTimeout(timer); if (on) timer = C.clock(4000, () => arm(false)); dirty.plate[0] = true; want(); };
        tap(guard, () => { D.buzz(); arm(true); });
        drag(track, {
          start() { if (!ejectArmed) return false; held++; spr.classList.add('drag'); },
          move(p) { move(spr, clamp(p.x, g.x0, g.x1), g.cy); },
          end(p, lifted) { held--; spr.classList.remove('drag'); if (lifted && ejectArmed && p.x >= g.x0 + (g.x1 - g.x0) * 0.92) { C.eject.fire(); arm(false); } move(spr, g.x0, g.cy); },
        });
        move(spr, g.x0, g.cy); spr.style.opacity = ejectArmed ? '1' : '0'; guard.hidden = ejectArmed;
      },
    };
    function wireLever(p) {
      const g = leverGeom(p), G = mk.gripBox, spr = sprite(G.w, G.h, x => mk.grip(x, G.w / 2, G.h / 2 - 2)), h = hit(F.hits, p, p.label, PR);
      let from = false;
      const rest = () => move(spr, g.cx, C.gear.state().down ? g.yD : g.yU);
      drag(h, {
        start() { const s = C.gear.state(); if (s.transit) return false; from = s.down; held++; spr.classList.add('drag'); },
        move(q) { move(spr, g.cx, clamp(q.y, g.yU, g.yD)); },
        end(q, lifted) { held--; spr.classList.remove('drag'); const down = q.y > (g.yU + g.yD) / 2; if (lifted && down !== from) C.gear.pull(down ? 1 : -1); rest(); },
      });
      rests.push(rest); rest();
    }
    function wireFocal() {
      F.hits.textContent = ''; for (const s of parts) s.remove(); parts = []; rests = []; held = 0; shapes = {}; feeds = {}; ejectArmed = false;
      for (const id of ticks) clearInterval(id); ticks.clear();
      for (const it of topItems) if (it.btn) shapes[it.btn.id] = it.shape;
      readAt = null; readCv.hidden = true;
      if (F.pi < 0) return;
      const m = model(F.pi);
      for (const p of m.pads) {
        if (p.kind === 'lever') { wireLever(p); continue; }
        const h = p.el = hit(F.hits, p, p.kind === 'btn' ? '' : p.label, PR);
        if (p.kind === 'btn') { C.bind(h, p.btn); bloom(h, p.shape); shapes[p.btn.id] = p.shape; feeds[p.btn.id] = p; }
        else if (p.kind === 'switch') { tap(h, () => C.flip(p.sw)); bloom(h, p.shape); }
      }
      for (const q of m.keys) {
        const h = q.el = hit(F.hits, q.r, q.kind === 'btn' ? '' : q.label, PR); bloom(h, q.shape);
        if (q.kind === 'btn') { C.bind(h, q.btn); shapes[q.btn.id] = q.shape; }
        else if (q.kind === 'switch') tap(h, () => C.flip(q.sw));
        else tap(h, () => { if (turn(1, true)) sound('page'); });
      }
      for (const b of m.blocks) {
        if (b.kind === 'read') { readAt = b; readCv.hidden = false; readCv.style.left = (b.x - PR.x) + 'px'; readCv.style.top = (b.y - PR.y) + 'px'; }
        else if (WIRE[b.kind]) WIRE[b.kind](b);
      }
    }

    // ---------- which plates are out
    const dirty = { plate: [false, false, false], always: false, read: false };
    const all = () => { dirty.plate.fill(true); dirty.always = dirty.read = true; want(); };
    function show(pi, dir) {
      F.pi = N ? pi : -1; W[1].pi = N > 1 ? (pi + 1) % N : -1; W[2].pi = N > 2 ? (pi + 2) % N : -1;
      for (const w of W) w.el.hidden = w.pi < 0;
      wireFocal(); all();
      if (!dir || calm) return;
      // each plate arrives from where the one behind it was; going back, from in front
      W.forEach((w, d) => { const s = dir > 0 ? mk.stack(d + 1, L) : d ? mk.stack(d - 1, L) : mk.front; w.el.style.setProperty('--from', tf(s)); w.el.style.setProperty('--from-o', dir > 0 ? (OP[d + 1] || '0') : d ? OP[d - 1] : '0'); });
      lit.classList.remove('shift'); void lit.offsetWidth; lit.classList.add('shift');
    }
    function focus(pi, o) {
      if (!N) return false; pi = clamp(pi, 0, N - 1); if (pi === F.pi) return false;
      const dir = pi > F.pi ? 1 : -1, to = M.panels[pi], from = M.panels[F.pi]; mem.panel = to.id; spine = Math.floor(pi / per); C.save();
      show(pi, o && o.quiet ? 0 : dir); if (!(o && o.quiet)) sound('page');
      // the PC hears which panel is up, as it does from Classic (it moves a Stream Deck with it)
      if (!(o && o.quiet) && to.side && D.paged) D.paged(to.side, to.id, from ? from.id : '');
      return true;
    }
    function turn(step, wrap) {
      if (F.pi < 0) return false; const m = model(F.pi); if (m.pages < 2) return false;
      let pg = m.page + step; if (wrap) pg = (pg + m.pages) % m.pages; else if (pg < 0 || pg >= m.pages) return false;
      mem.pages[m.p.id] = pg; C.save(); delete models[m.p.id]; wireFocal(); dirty.plate[0] = true; want(); return true;
    }
    const turnSpine = step => { const s = clamp(spine + step, 0, spages - 1); if (s === spine) return false; spine = s; dirty.always = true; want(); return true; };

    // ---------- drawing, only when something asked for it
    const fail = err => { if (dead) return; dispose(); if (onFail) onFail(err); else console.error('Strata:', err); };
    const want = () => { if (!raf && !dead) raf = requestAnimationFrame(frame); };
    function frame(now) {
      raf = 0; if (dead) return;
      try {
        for (let d = 0; d < 3; d++) if (dirty.plate[d]) { dirty.plate[d] = false; drawPlate(d); }
        if (dirty.always) { dirty.always = false; drawAlways(); }
        if (dirty.read) { dirty.read = false; drawRead(); }
        if (fx.length) { drawFx(now); if (fx.length) want(); else clear(fxCv); }
      } catch (err) { fail(err); }
    }

    function wire() {
      // what is always there gets its elements once
      for (const it of topItems) {
        const h = hit(ahits, { x: it.r.x, y: it.r.y, w: it.r.w, h: 44 }, it.voice ? tr('Voice commands') : ''); it.shape = mk.keyShape(it.r);
        if (it.btn) C.bind(h, it.btn); else tap(h, () => D.openVoiceHelp());
        bloom(h, it.shape);
      }
      L.tabs.forEach((t, i) => {
        const h = hit(ahits, t, ''), sh = turned(mk.tabShape(t), t.x + t.w / 2, t.y + t.h / 2, t.rot); if (t.rot) h.style.transform = 'rotate(' + t.rot.toFixed(4) + 'rad)';
        tap(h, () => { if (N > 8 && i === 7) { spine = (spine + 1) % spages; dirty.always = true; want(); sound('page'); return; } const pi = spine * per + i; if (i < per && pi < N) focus(pi); });
        bloom(h, sh); t.hit = h;
      });
      for (const md of modes) { const h = hit(ahits, md.r, tr(md.name)); tap(h, md.go); bloom(h, mk.keyShape(md.r)); }
      { const h = hit(ahits, L.ptt, tr('Hold to talk')); D.bindTalk(h); bloom(h, talkPad.shape);
        const set = on => () => { if (talking !== on) { talking = on; dirty.always = true; want(); } };
        h.addEventListener('pointerdown', set(true)); h.addEventListener('pointerup', set(false)); h.addEventListener('pointercancel', set(false)); }

      const touching = (d, id) => W[d].pi >= 0 && info[W[d].pi].ids.has(id);
      C.on((what, arg) => {
        if (what === 'group') { for (let d = 0; d < 3; d++) if (W[d].pi >= 0 && info[W[d].pi].groups.has(arg)) dirty.plate[d] = true; dirty.always = true; settle(); }
        else if (what === 'asked') { for (let d = 0; d < 3; d++) if (touching(d, arg)) dirty.plate[d] = true; if (topItems.some(it => it.btn && it.btn.id === arg)) dirty.always = true; }
        else if (what === 'refused') {
          const b = M.btnById[arg]; refused[arg] = (refused[arg] || 0) + 1; note = b ? tr(b.label || b.id) : '';
          const hitPanels = info.filter(I => I.ids.has(arg)); for (const I of hitPanels) I.refused++;
          C.clock(1800, () => { if (--refused[arg] <= 0) delete refused[arg]; for (const I of hitPanels) I.refused--; note = ''; all(); });
          if (shapes[arg]) effect({ kind: 'refuse', shape: shapes[arg], ms: 380 });
          all();
        }
        else if (what === 'log') { root.dataset.record = C.log().map(e => e.id + (e.taken ? ':SENT' : ':NOT TAKEN')).join(' '); if (F.pi >= 0 && model(F.pi).blocks.some(b => b.kind === 'record')) dirty.plate[0] = true; }
        else if (what === 'switch') { models = {}; wireFocal(); dirty.plate.fill(true); }
        else if (what === 'gear' || what === 'level') { for (let d = 0; d < 3; d++) if (W[d].pi >= 0 && model(W[d].pi).mech) dirty.plate[d] = true; settle(); }
        else if (what === 'game') { if (sigOfRead() !== readSig) dirty.read = true; if (sigOfAlerts() !== alertSig) dirty.always = true; }
        want();
      });

      // ---- what the deck asks of an interface
      handle.pressed = id => { C.pressed(id); const p = feeds[id]; if (p && p.feed && !calm) effect({ kind: 'pulse', feed: p.feed, col: lookOf(p.btn).col, ms: 450 }); };
      // a swipe over the spine turns it; over a plate with more pages it turns the page,
      // and otherwise brings the next plate forward
      handle.pageAt = (cx, cy, step) => { const p = at(cx, cy); if (p.x < R.x - 8) { if (turnSpine(step)) sound('page'); return; } if (turn(step)) { sound('page'); return; } focus(F.pi + step); };
      handle.showPanel = id => { const i = M.panels.findIndex(p => p.id === id); if (i < 0) return false; focus(i); return true; };
      // a Stream Deck scene names a panel for each half; one plate is in front at a time
      handle.showPanels = wantP => {
        const id = wantP && (wantP.left || wantP.right); if (typeof id !== 'string') return false;
        const part = id.split('-'); let i = M.panels.findIndex(p => p.id === id); if (i < 0) i = M.panels.findIndex(p => part.includes(p.id) || p.id.startsWith(id));
        if (i < 0) return false; focus(i, { quiet: true }); return true;
      };
      handle.redraw = () => { fits.clear(); all(); };

      const htmlWatch = new MutationObserver(() => { const now = html.hasAttribute('data-contrast'); if (now !== hc) { hc = now; all(); } });
      htmlWatch.observe(html, { attributes: true, attributeFilter: ['data-contrast'] }); undo.push(() => htmlWatch.disconnect());
      const calmNow = () => { calm = calmQ.matches; };
      if (calmQ.addEventListener) { calmQ.addEventListener('change', calmNow); undo.push(() => calmQ.removeEventListener('change', calmNow)); }

      C.start();
      const first = Math.max(0, M.panels.findIndex(p => p.id === mem.panel)); spine = Math.floor(first / per);
      show(first, 0);
      host.dataset.ready = '1';
    }

    const handle = { maker: mk.id, dispose, redraw: () => {}, pageAt: () => {}, showPanels: () => false, showPanel: () => false, panelList: () => M.panels.map(p => ({ id: p.id, title: p.title })),
      primaryPanel: () => (M.panels[0] ? M.panels[0].id : ''), editPlates: () => false, pressed: () => {}, sizeClass: () => 'large' };

    function dispose() {
      if (dead) return; dead = true;
      if (raf) cancelAnimationFrame(raf);
      if (ro) ro.disconnect();
      for (const id of ticks) clearInterval(id);
      for (const fn of undo) { try { fn(); } catch (e) { /* already gone */ } }
      C.close(); root.remove(); delete host.dataset.ready;
      host.style.width = host.style.height = host.style.transform = '';
    }

    // The faces are waited for, so nothing is engraved in a stand-in; a deck that can't
    // be built (no memory for its glass, say) is handed back.
    const faces = document.fonts && document.fonts.load ? Promise.all(mk.faces.map(face => document.fonts.load(face).catch(() => null))) : Promise.resolve();
    Promise.race([faces, new Promise(res => setTimeout(res, 2500))]).then(got => {
      if (dead) return;
      // A face the page was to bring that didn't come in time: the maker's spare takes its
      // place for as long as these plates stand, so a name fitted in one is never drawn in the other.
      if (f.page && !(got && mk.faces.every((face, i) => !face.includes(f.page) || (got[i] && got[i].length)))) {
        for (const b of Object.values(B)) if (b.font === f.page) b.font = f.spare;
        root.style.setProperty('--st-font', f.spare + ', sans-serif'); root.dataset.face = 'spare';
      }
      mk.backdrop(baseCv, L); mk.body(bodyCv, R, O, L);
      wire();
    }).catch(fail);

    return handle;
  }

  ST.mount = mount; ST.makerNow = makerNow;
})();
