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
  const ST = window.Strata, { Path, rgba, groove, frost, text, measure, dot, glow, fill, stroke, makeCanvas, clear, clamp, ease, TAU } = ST.DRAW, ICON = ST.ICON;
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
    const mk = ST.MAKERS[makerNow()], L = mk.layout(), c = mk.col, f = mk.font, k = L.k, R = L.plate;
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
    const readCv = layer({ x: 0, y: 0, w: 452, h: L.strip.h }, dpr, 'st-read', F.el);
    readCv.style.left = (L.strip.x + L.strip.w - 452 - PR.x) + 'px'; readCv.style.top = (L.strip.y - PR.y) + 'px';
    const alwaysCv = layer(FULL, dpr, 'st-always', lit), ahits = E('div', 'st-hits', lit), fxCv = layer(FULL, 1, 'st-fx', lit);
    const O = mk.outline(R, L.notches, k), bodyCv = layer(PR, dpr, '', null);
    const mx = document.createElement('canvas').getContext('2d');   // for measuring only

    // ---------- lettering: nothing smaller than the floor, and a name too long for its
    // place is broken in two, then set smaller, then closer, then narrower
    const B = { label: { font: f.label, weight: f.lw, track: f.lt, col: c.ink, scale: f.ls || 1 }, word: { font: f.word, weight: f.ww, track: f.wt, col: c.ink, italic: Boolean(f.wi), lower: Boolean(f.wl), scale: f.ws || 1 },
      value: { font: f.value, weight: f.vw, tab: f.tab, col: c.ink }, fig: { font: f.fig || f.value, weight: f.fw || 500, col: c.ink }, mark: { font: f.mark, weight: f.mw, track: f.mt, col: c.ink } };
    const say = (x, base, s, px, py, o) => {
      o = Object.assign({}, base, o); if (!(o.size >= FLOOR)) o.size = FLOOR;
      if (o.lower) s = String(s).toLowerCase(); if (o.scale && !o.fitted && o.squeeze === undefined) o.size *= o.scale;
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
      // a key the game wouldn't act on now says what it needs, unless it has more pressing news
      const why = ks.kind === 'off' && !refused[btn.id] ? C.blocked(btn) : '';
      if (why) return { kind: 'off', blocked: true, col: c.etch, word: up(tr(why)), wcol: c.etch, tint: null, refused: false };
      return { kind: ks.kind, col, word: up(word), wcol, tint: c[ks.color] || null, refused: Boolean(refused[btn.id]) };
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
    const tell = (el, look) => { if (el) { el.dataset.state = look.blocked ? 'blocked' : look.kind; el.dataset.word = look.word || ''; } };
    const PLAIN = { kind: 'off', col: c.ink, word: '', wcol: c.etch, tint: null };

    // ---------- the parts every plate is built from (parts.js draws them)
    function drawBead(x, cx, cy, col, r) {
      glow(x, cx, cy, r * 1.7, col, 0.3); dot(x, cx, cy, r, col, 0.96); dot(x, cx - r * 0.28, cy - r * 0.3, r * 0.34, [255, 255, 255], 0.4);
      x.beginPath(); x.arc(cx, cy, r, 0, TAU); x.strokeStyle = 'rgba(0,0,0,.55)'; x.lineWidth = 1; x.stroke();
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
    const signed = v => (v > 0 ? '+' : v < 0 ? '−' : '') + Math.abs(v);
    const PARTS = ST.parts({ mk, L, c, f, B, DARK, C, S, tr, up, say, sayFit, fitText, hatch, lookOf, gearLook, drawBead, shipFront, signed, num, tell, hc: () => hc });
    const INS = PARTS.I, GUT = 18;
    // a key that presses nothing on the PC: set up, fullscreen, the voice list
    function plainKey(x, r, label, icon, o) {
      o = o || {}; const sh = mk.keyShape(r), s = icon && ICON.has(icon) ? Math.min(17, r.h * 0.44) : 0;
      frost(x, sh, { col: c.etch, a: 0.1, dpr: x.canvas._dpr }); if (hc) stroke(x, sh, c.ink, 0.8, 1.2);
      if (s) ICON.draw(x, icon, r.x + 9 + s / 2, r.y + r.h / 2, s, c.ink, 0.9);
      const fl = fitText(label, r.w - (s ? s + 22 : 12), o.size || 12.5, B.label, !s && r.h >= 44), lh = fl.size * 1.1, y0 = r.y + r.h / 2 + fl.size * 0.36 - (fl.lines.length - 1) * lh / 2;
      fl.lines.forEach((t, i) => say(x, B.label, t, s ? r.x + s + 15 : r.x + r.w / 2, y0 + i * lh, { size: fl.size, track: fl.track, squeeze: fl.squeeze, align: s ? 'left' : 'center', a: 0.9 }));
    }

    // ---------- a panel, laid out as a plate
    // Its instruments stand side by side, as large as the plate lets them; its clusters of
    // keys go beside them where there is room and under them where there is not. What one
    // plate can't hold is on further pages of the same plate.
    const info = M.panels.map(p => {
      const I = { ids: new Set(), groups: new Set(), lit: new Set(), refused: 0 };
      for (const sec of p.sections) for (const b of sec.btns) { I.ids.add(b.id); if (b.state && typeof b.state.group === 'string') { I.groups.add(b.state.group); if (b.state.set !== false) I.lit.add(b.state.group); } }
      return I;
    });
    const T = L.title, A = L.well, sum = list => list.reduce((n, v) => n + v, 0), most = list => Math.max.apply(null, list), KG = PARTS.GAP, HD = PARTS.HEAD;
    const works = s => s.kind === 'keys' || (INS[s.kind] && (s.kind !== 'power' || s.cols.some(q => q.index >= 0 && C.power[q.index])) && (s.kind !== 'fader' || C.fader) && (s.kind !== 'slide' || C.eject) && (s.kind !== 'lever' || C.gear));
    const big = s => s.kind !== 'keys' && s.kind !== 'mini' && !INS[s.kind].strip;
    const met = s => { const m = INS[s.kind]; return s.kind === 'lever' && s.keys ? { minW: 300, minH: 330, aspect: 0.66, maxW: 360 } : m; };
    // a small thing in a column w wide, its keys q tall: how many keys to a row, how tall it stands
    const stand = (s, w, q) => {
      if (s.kind === 'mini') return { h: HD + Math.min(q, 92), w: Math.min(w, 260) };
      if (s.kind !== 'keys') return { h: INS[s.kind].strip, w: Math.min(w, 380) };
      const per = clamp(Math.floor((w + KG) / (q * 1.2 + KG)), 1, Math.max(1, Math.ceil(PARTS.flowOf(s, 4000).all))), f = PARTS.flowOf(s, w, per);
      return { per, h: PARTS.needOf(s, w, q, per), w: f.wide * (Math.min((w + KG) / f.wide - KG, q * 1.75) + KG) - KG };
    };
    // the same thing lying in a row, as wide as it likes to be with keys q tall and `ar` wide for it
    const lie = (s, q, ar, lead) => {
      if (s.kind === 'mini') return { w: q * 2.4, h: HD + q };
      if (s.kind !== 'keys') return { w: INS[s.kind].minW, h: INS[s.kind].strip, flex: true };
      const w = PARTS.wideOf(s) * (q * ar + KG) - KG; return { w, h: PARTS.needOf(lead && !s.title ? Object.assign({}, s, { lead: true }) : s, w, q) };
    };
    function layPage(list) {
      let bigs = [], smalls = [], wmin = 0; const out = [], late = [];
      for (const s of list) { if (!big(s)) { smalls.push(s); continue; } const w = met(s).minW + (bigs.length ? GUT : 0); if (late.length || bigs.length === 4 || wmin + w > A.w) { late.push(s); continue; } bigs.push(s); wmin += w; }
      // an instrument that is one button gives up its place where the others would be cramped,
      // or where it would be left alone on a page: it stands among the keys
      const small = s => ({ kind: 'mini', of: s, btns: s.btns, item: s.item });
      if (!late.length && bigs.length > 1 && sum(bigs.map(s => met(s).minW)) * 1.12 + GUT * (bigs.length - 1) > A.w) { const s = bigs.slice().reverse().find(q => INS[q.kind].mini); if (s) { bigs = bigs.filter(q => q !== s); smalls.push(small(s)); } }
      if (late.length === 1 && INS[late[0].kind].mini && bigs.length) smalls.push(small(late[0]));
      const n = bigs.length, place = (s, x, y, w, h, o) => out.push(Object.assign({ sec: s, box: { x, y, w, h } }, o));
      const widths = h => { let ws = bigs.map(s => clamp(h * met(s).aspect, met(s).minW, met(s).maxW)); const mins = bigs.map(s => met(s).minW), over = sum(ws) + GUT * (n - 1) - A.w; if (over > 0) { const k = 1 - over / Math.max(1, sum(ws) - sum(mins)); ws = ws.map((w, i) => mins[i] + (w - mins[i]) * Math.max(0, k)); } return ws; };
      if (!n) {
        // one cluster and nothing else: its keys as large as the plate lets them
        if (smalls.length === 1 && smalls[0].kind === 'keys') { const f = PARTS.fit(smalls[0], A.w, A.h, 190); if (f) { place(smalls[0], A.x, A.y + (A.h - f.h) / 2, A.w, f.h, { cell: f.cell, per: f.per, mid: true }); return out; } }
        // no instrument: the clusters in shelves across the plate, as large as the plate lets them
        for (let take = smalls.length; take > 0; take--) for (let q = 150; q >= 56; q -= 6) {
          const some = smalls.slice(0, take), lead = some.some(s => s.title), shelves = []; let row = null, wide = true;
          for (const s of some) { const v = lie(s, q, 1.4, lead); if (v.w > A.w) { wide = false; break; } if (!row || row.w + v.w + GUT > A.w) shelves.push(row = { items: [], w: -GUT }); row.items.push({ s, v }); row.w += v.w + GUT; }
          if (!wide) continue;
          const hs = shelves.map(r => most(r.items.map(it => it.v.h))), all = sum(hs) + (GUT + 8) * (hs.length - 1); if (all > A.h) continue;
          // every shelf starts at one edge: the widest shelf stands in the middle of the plate
          let y = A.y + (A.h - all) / 2; const widest = most(shelves.map(r => r.w)), left = A.x + (A.w - widest) / 2;
          shelves.forEach((r, i) => {
            const flex = r.items.filter(it => it.v.flex), spare = flex.length ? Math.max(0, widest - r.w) : 0; for (const it of flex) it.v.w += spare / flex.length;
            let xx = left;
            for (const it of r.items) { place(it.s, xx, y, it.v.w, hs[i], { cell: q, lead: lead && it.s.kind === 'keys' && !it.s.title }); xx += it.v.w + GUT; }
            y += hs[i] + GUT + 8;
          });
          return out;
        }
        return out;
      }
      // beside the instruments, where they leave room: the clusters down one column from the top
      let ws = widths(A.h); const room = A.w - sum(ws) - GUT * n;
      if (smalls.length && room >= 236) {
        const cw = Math.min(room, 460);
        for (let take = smalls.length; take > 0; take--) for (let q = 132; q >= 56; q -= 4) {
          const some = smalls.slice(0, take), st = some.map(s => stand(s, cw, q)); if (sum(st.map(v => v.h)) + GUT * (take - 1) > A.h) continue;
          // the instruments and the column stand in the middle of the plate as one group
          const uw = most(st.map(v => v.w)); let xx = A.x + (A.w - sum(ws) - (GUT + 10) * n - uw) / 2, y = A.y;
          bigs.forEach((s, i) => { place(s, xx, A.y, ws[i], A.h); xx += ws[i] + GUT + 10; });
          some.forEach((s, i) => { place(s, xx, y, s.kind === 'keys' ? cw : st[i].w, st[i].h, { cell: q, per: st[i].per }); y += st[i].h + GUT; });
          return out;
        }
      }
      // under the instruments: one band of clusters, each as wide as its keys ask
      const floor = most(bigs.map(s => met(s).minH));
      for (let take = smalls.length; take >= 0; take--) for (let q = take ? 92 : 0; q >= (take ? 60 : 0); q -= 8) for (const ar of take ? [1.3, 1.15] : [1]) {
        const some = smalls.slice(0, take), lead = some.some(s => s.title || s.kind !== 'keys'), vs = some.map(s => lie(s, q, ar, lead)), all = sum(vs.map(v => v.w)) + GUT * (take - 1);
        const hk = take ? most(vs.map(v => v.h)) : 0, hi = A.h - (take ? hk + GUT + 6 : 0);
        if (take && (all > A.w || hi < floor)) continue;
        ws = widths(hi); const gap = n > 1 ? Math.min(64, (A.w - sum(ws)) / (n - 1)) : 0, bx = A.x + (A.w - sum(ws) - gap * (n - 1)) / 2; let xx = bx;
        bigs.forEach((s, i) => { place(s, xx, A.y, ws[i], hi); xx += ws[i] + gap; });
        if (!take) return out;
        // what is left of the width: to what lies flat first, then between the clusters
        const flex = vs.filter(v => v.flex), spare = A.w - all, give = Math.min(spare, flex.length * 200); for (const v of flex) v.w += give / flex.length;
        const sg = take > 1 ? Math.min(72, (spare - give) / (take - 1)) : 0; xx = A.x + (A.w - all - give - sg * (take - 1)) / 2;
        some.forEach((s, i) => { place(s, xx, A.y + hi + GUT + 6, vs[i].w, hk, { cell: q, lead: lead && s.kind === 'keys' && !s.title }); xx += vs[i].w + GUT + sg; });
        return out;
      }
      return out;
    }
    let models = {};
    function model(pi) {
      const p = M.panels[pi]; if (models[p.id]) return models[p.id];
      // the gear lever keeps the keys of the group it was written in beside it
      let rest = C.sections(p).filter(works); const levers = rest.filter(s => s.kind === 'lever' && s.home);
      for (const lv of levers) { const ks = rest.find(s => s.kind === 'keys' && s.id === lv.home); rest = rest.map(s => (s === lv ? Object.assign({}, lv, { keys: ks || null, btns: lv.btns.concat(ks ? ks.btns : []) }) : s)).filter(s => s !== ks); }
      const sheets = [];
      while (rest.length && sheets.length < 9) { const laid = layPage(rest); if (!laid.length) break; sheets.push(laid); const took = new Set(laid.map(q => q.sec.of || q.sec)); rest = rest.filter(s => !took.has(s)); }
      const pages = Math.max(1, sheets.length), page = clamp(mem.pages[p.id] | 0, 0, pages - 1);
      const parts = (sheets[page] || []).map(q => (q.sec.kind === 'keys' ? PARTS.keys(q.lead ? Object.assign({}, q.sec, { lead: true }) : q.sec, q.box, q.cell, q.per, q.mid) : q.sec.kind === 'mini' ? INS[q.sec.of.kind].mini(q.sec.of, q.box) : INS[q.sec.kind].build(q.sec, q.box)));
      // more than one page: the key that turns to the next is where the page number is
      let pager = null;
      if (pages > 1) { const r = { x: T.page.align === 'right' ? T.page.x - 96 : T.page.x, y: T.page.y - 30, w: 96, h: 44 }; pager = { r, shape: mk.keyShape(r), name: tr('MORE'), tap: () => { if (turn(1, true)) sound('page'); } }; }
      return (models[p.id] = { p, pi, parts, pager, pages, page, title: up(tr(p.title)), mech: parts.some(q => q.lever || q.beams || q.fader) });
    }
    function drawPlate(d) {
      const w = W[d], x = w.cv._x; clear(w.cv); if (w.pi < 0) return;
      const m = model(w.pi), dim = d > 0;
      if (!dim) fill(x, O, mk.under, 0.84);   // the plate in front hides most of what is behind it
      x.drawImage(bodyCv, PR.x, PR.y, PR.w, PR.h);
      sayFit(x, B.mark, m.title, T.x, T.y, T.room, T.size, { a: dim ? 0.5 : 0.94 });
      if (T.rule) groove(x, Path.line([A.x, T.rule], [A.x + A.w, T.rule]), { etch: c.etch, ea: 0.3, w: 1.2 });
      if (m.pager && !dim) { const r = m.pager.r; plainKey(x, r, (m.page + 1) + '/' + m.pages, 'page-next', { size: 14 }); }
      for (const pt of m.parts) { pt.paint(x, dim); for (const z of pt.zones) z.draw(x, z, dim); }
      if (!dim) drawStrip(x);
    }
    // The foot of the plate in front: the last press and what became of it.
    const SR = L.strip, READ_W = 452;
    function drawStrip(x) {
      const e = C.log()[0]; if (!e) return;
      const y = SR.y + SR.h / 2, icon = ICON.of(e.btn), room = SR.w - READ_W - 24 - (icon ? 30 : 0);
      if (icon) ICON.draw(x, icon, SR.x + 12, y, 22, e.taken ? c.etch : c.red, 0.95);
      const r = sayFit(x, B.label, up(tr(e.btn.label || e.id)), SR.x + (icon ? 30 : 0), y - 2, room, 13.5, { a: 0.9 });
      say(x, B.word, up(tr(e.taken ? 'SENT' : 'NOT TAKEN')), SR.x + (icon ? 30 : 0), y + 15, { size: 12, col: e.taken ? c.etch : c.red, a: e.taken ? 0.85 : 1 });
      return r;
    }

    // ---------- the readings: their own small sheet, so the game can talk without the plate being drawn again
    let readSig = '';
    const sigOfRead = () => (S.live ? [num(S.spd), S.alt === undefined ? '' : Math.round(S.alt / (S.alt >= 10000 ? 100 : 1)), num(S.g, 1), num(S.h2), num(S.hull), num(S.shield)].join('|') : '');
    function drawRead() {
      clear(readCv); readSig = sigOfRead(); if (!S.live) return;
      const x = readCv._x, hh = SR.h;
      [['SPEED', num(S.spd)], ['ALT', S.alt === undefined ? '' : S.alt >= 10000 ? num(S.alt / 1000, 1) + 'k' : num(S.alt)], ['G', num(S.g, 1)]].forEach(([name, v], i) => {
        const px = i * 100; say(x, B.label, up(tr(name)), px, 13, { size: FLOOR, a: 0.7 }); say(x, B.value, v || '– –', px, hh - 8, { size: 30 * (f.vs || 1), a: v ? 1 : 0.5 });
      });
      [['H2', S.h2, 20, c.amber], ['HULL', S.hull, 60, c.red], ['SHIELD', S.shield, 25, c.amber]].forEach(([name, v, low, warn], i) => {
        const y = 6 + i * (hh - 12) / 3, bar = { x: 356, y: y + 3, w: 62, h: 8 }, sh = Path.round([[bar.x, bar.y], [bar.x + bar.w, bar.y], [bar.x + bar.w, bar.y + bar.h], [bar.x, bar.y + bar.h]], 4, true), col = v !== undefined && v < low ? warn : c.green;
        say(x, B.label, up(tr(name)), 348, y + 11, { size: FLOOR, align: 'right', a: 0.7 }); frost(x, sh, { col: c.etch, a: 0.16, dpr });
        if (v === undefined) { hatch(x, sh, c.etch, 0.3, 6, 1); return; }
        x.save(); x.beginPath(); x.rect(bar.x, bar.y, bar.w * clamp(v / 100), bar.h); x.clip(); fill(x, sh, col, 0.9); x.restore();
        say(x, B.fig, num(v), READ_W, y + 11, { size: 12.5, align: 'right', col, tab: 0.56 });
      });
    }

    // ---------- what is always there: the spine, the alert line, the two connections,
    // the layout's top-bar buttons, set up, fullscreen and talk
    const per = N > 8 ? 7 : 8, spages = Math.max(1, Math.ceil(N / per));
    let spine = 0, note = '', talking = false;
    const topItems = M.chrome.map(btn => ({ btn, label: up(tr(btn.label || btn.id)) })).concat(M.voice ? [{ voice: true, label: up(tr('VOICE')) }] : []);
    { const n = topItems.length, w = n ? Math.min(118, (L.top.w - (n - 1) * 6) / n) : 0; topItems.forEach((it, i) => { it.r = { x: L.top.x + L.top.w - (n - i) * w - (n - 1 - i) * 6, y: L.top.y, w, h: L.top.h }; if (it.btn) it.z = PARTS.key(it.btn, it.r, { form: 'bar', more: { size: 12, max: 20, quiet: true } }); }); }
    const half = (L.mode.w - 6) / 2, modes = [{ r: { x: L.mode.x, y: L.mode.y, w: half, h: L.mode.h }, label: up(tr('SET UP')), icon: 'sliders', name: 'Deck settings', go: () => D.openPicker() },
      { r: { x: L.mode.x + half + 6, y: L.mode.y, w: half, h: L.mode.h }, label: up(tr('FULL SCRN')), icon: '', name: 'Fullscreen', go: () => D.toggleFullscreen() }];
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
      if (first) { const col = c[first.color] || c.amber, more = !note && al.length > 1 ? '  +' + (al.length - 1) : ''; lamp(A.x + 6, A.y + 21, col, 'on'); sayFit(x, B.label, (note ? up(tr('NOT TAKEN')) + '  ' + up(note) : up(tr(first.text)) + more), A.x + 16, A.y + 27, A.w - 20, 16, { col }); }
      else { lamp(A.x + 6, A.y + 21, c.etch, 'off'); say(x, B.label, up(tr('NO ALERTS')), A.x + 16, A.y + 27, { size: 14, col: c.etch, a: 0.8 }); }
      for (const it of topItems) { if (it.z) it.z.draw(x, it.z, false); else plainKey(x, it.r, it.label, 'mic', { size: 12 }); }
      // the spine: a plate's edge each, with one line of what is lit on it
      for (let i = 0; i < L.tabs.length; i++) {
        const t = L.tabs[i], more = N > 8 && i === 7, pi = spine * per + i; if (!more && (i >= per || pi >= N)) continue;
        const sel = !more && pi === F.pi, sh = mk.tabShape(t), ink = sel ? DARK : c.ink, depth = more ? -1 : W.findIndex(w => w.pi === pi), cen = mk.center, tx = cen ? t.x + t.w / 2 : t.x + 13, align = cen ? 'center' : 'left';
        // a leaf is turned on its fan and lifted by how far forward its plate is
        const lift = mk.lift ? mk.lift[depth >= 0 ? depth : 3] || 0 : 0, mcx = t.x + t.w / 2, mcy = t.y + t.h / 2;
        x.save(); if (t.rot || lift) { x.translate(mcx, mcy); x.rotate(t.rot || 0); x.translate(-mcx, -mcy - lift); }
        if (sel) fill(x, sh, c.accent, 1); else { frost(x, sh, { col: c.etch, a: 0.1, dpr }); if (hc) stroke(x, sh, c.ink, 0.7, 1.2); }
        if (!sel && mk.tabLens) { const lens = mk.tabLens(t); if (depth > 0) fill(x, lens, c.accent, depth === 1 ? 0.9 : 0.45); else stroke(x, lens, c.etch, 0.5, 1); }
        // a plate's own picture, so it is found before its name is read
        const sign = more || cen ? '' : PARTS.signOf(M.panels[pi]); if (sign) ICON.draw(x, sign, t.x + t.w - 21, t.y + 20, 20, sel ? DARK : c.etch, sel ? 1 : 0.9);
        const fl = fitText(more ? up(tr('MORE')) : up(tr(M.panels[pi].title)), t.w - (cen ? 16 : sign ? 50 : 26), 15, B.label, true), line = more ? { word: (spine + 1) + '/' + spages, col: c.etch } : tabLine(pi);
        fl.lines.forEach((s, j) => say(x, B.label, s, tx, t.y + (cen ? (fl.lines.length > 1 ? 27 : 34) : fl.lines.length > 1 ? 22 : 29) + j * fl.size * 1.12, { size: fl.size, track: fl.track, squeeze: fl.squeeze, col: ink, a: sel ? 1 : 0.9, align }));
        if (line) {
          const col = sel ? DARK : line.col, cy = t.y + t.h - (cen ? 13 : 15), ring = !more, wr = fitText(line.word, t.w - 42, 12.5, B.word, false), x0 = cen ? tx - (wr.width + (ring ? 13 : 0)) / 2 : t.x + (ring ? 14 : 13);
          if (ring) { const o = Path.arc(x0 + 4, cy, 4, 4, 0, TAU, 16); if (line.hollow) stroke(x, o, col, 1, 1.4); else fill(x, o, col, 1); }
          sayFit(x, B.word, line.word, x0 + (ring ? (cen ? 13 : 15) : 0), cy + 4.5, t.w - 42, 12.5, { col, a: col === c.etch ? 0.85 : 1 });
        }
        x.restore();
      }
      for (const md of modes) plainKey(x, md.r, md.label, md.icon, { size: 12 });
      // talk: held, so round-ended, and solid while it is held
      { const r = L.ptt, sh = talkShape, col = talking ? DARK : c.ink, s2 = Math.min(30, r.h * 0.5);
        if (talking) fill(x, sh, c.green, 1); else { frost(x, sh, { col: c.etch, a: 0.15, dpr }); stroke(x, PARTS.pill({ x: r.x + 4, y: r.y + 4, w: r.w - 8, h: r.h - 8 }), c.green, 0.7, 1.2); if (hc) stroke(x, sh, c.ink, 0.8, 1.3); }
        ICON.draw(x, 'push-to-talk', r.x + 22 + s2 / 2, r.y + r.h / 2, s2, talking ? DARK : c.green, 1);
        sayFit(x, B.label, up(tr('TALK')), r.x + 30 + s2, r.y + r.h / 2 + 6, r.w - s2 - 46, 16, { col }); }
    }
    const talkShape = PARTS.pill(L.ptt);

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
    let sprites = [], rests = [], held = 0, shapes = {};
    const ticks = new Set();
    const sprite = (w, h, draw) => { const cv = makeCanvas(w, h, dpr); cv.className = 'st-spr'; cv.style.width = w + 'px'; cv.style.height = h + 'px'; draw(cv._x); F.el.appendChild(cv); sprites.push(cv); return cv; };
    const move = (cv, cx, cy) => { cv.style.transform = 'translate(' + (cx - PR.x - cv._w / 2).toFixed(1) + 'px, ' + (cy - PR.y - cv._h / 2).toFixed(1) + 'px)'; };
    const settle = () => { if (!held) for (const fn of rests) fn(); };
    const redrawFront = () => { dirty.plate[0] = true; want(); };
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
    const wireBeam = g => beam(hit(F.hits, g.r, g.name, PR), g.m, sprite(34, 34, x => drawBead(x, 17, 17, g.col, 9)), p => (g.cy - p.y) / g.step, v => ({ x: g.cx, y: g.cy - v * g.step }));
    const wireFader = g => beam(hit(F.hits, g.r, g.name, PR), g.m, sprite(34, 34, x => drawBead(x, 17, 17, g.col, 9)), p => (p.x - g.cx) / g.step, v => ({ x: g.cx + v * g.step, y: g.cy }));
    // The slide that ejects: its guard is tapped away first, and closes again by itself.
    function wireSlide(g) {
      const spr = sprite(34, 34, x => drawBead(x, 17, 17, c.red, 9));
      const track = hit(F.hits, { x: g.x0 - 24, y: g.cy - 30, w: g.x1 - g.x0 + 48, h: 60 }, tr(C.eject.btn.label || 'Eject'), PR), guard = hit(F.hits, g.guard, tr('GUARD'), PR);
      let timer = 0;
      const arm = on => { g.armed = on; guard.hidden = on; spr.style.opacity = on ? '1' : '0'; clearTimeout(timer); if (on) timer = C.clock(4000, () => arm(false)); redrawFront(); };
      tap(guard, () => { D.buzz(); arm(true); });
      drag(track, {
        start() { if (!g.armed) return false; held++; spr.classList.add('drag'); },
        move(p) { move(spr, clamp(p.x, g.x0, g.x1), g.cy); },
        end(p, lifted) { held--; spr.classList.remove('drag'); if (lifted && g.armed && p.x >= g.x0 + (g.x1 - g.x0) * 0.92) { C.eject.fire(); arm(false); } move(spr, g.x0, g.cy); },
      });
      g.armed = false; move(spr, g.x0, g.cy); spr.style.opacity = '0'; guard.hidden = false;
    }
    function wireLever(lv) {
      const g = lv.g, G = mk.gripBox, spr = sprite(G.w, G.h, x => mk.grip(x, G.w / 2, G.h / 2 - 2)), h = hit(F.hits, lv.r, lv.name, PR);
      let from = false;
      const rest = () => move(spr, g.cx, C.gear.state().down ? g.yD : g.yU);
      drag(h, {
        start() { const s = C.gear.state(); if (s.transit) return false; from = s.down; held++; spr.classList.add('drag'); },
        move(q) { move(spr, g.cx, clamp(q.y, g.yU, g.yD)); },
        end(q, lifted) { held--; spr.classList.remove('drag'); const down = q.y > (g.yU + g.yD) / 2; if (lifted && down !== from) C.gear.pull(down ? 1 : -1); rest(); },
      });
      rests.push(rest); rest();
    }
    // A zone that is not a plain box is touched only inside its own outline.
    const outline = (h, z) => { if (z.shape.p.length <= 8) return; const cp = 'polygon(' + z.shape.p.map(q => (q[0] - z.r.x).toFixed(1) + 'px ' + (q[1] - z.r.y).toFixed(1) + 'px').join(',') + ')'; h.style.webkitClipPath = cp; h.style.clipPath = cp; };
    const WK = { redraw: redrawFront };
    function wireFocal() {
      F.hits.textContent = ''; for (const s of sprites) s.remove(); sprites = []; rests = []; held = 0; shapes = {};
      for (const id of ticks) clearInterval(id); ticks.clear();
      for (const it of topItems) if (it.btn) shapes[it.btn.id] = it.shape;
      if (F.pi < 0) return;
      const m = model(F.pi);
      for (const pt of m.parts) {
        for (const z of pt.zones) {
          const h = z.el = hit(F.hits, z.r, z.btn ? '' : z.name || '', PR); outline(h, z); bloom(h, z.shape);
          if (z.btn) { C.bind(h, z.btn); shapes[z.btn.id] = z.shape; } else if (z.tap) tap(h, z.tap);
          if (z.wire) z.wire(h, WK);
        }
        if (pt.lever) wireLever(pt.lever);
        for (const g of pt.beams || []) wireBeam(g);
        if (pt.fader) wireFader(pt.fader);
        if (pt.slide) wireSlide(pt.slide);
      }
      if (m.pager) { const h = hit(F.hits, m.pager.r, m.pager.name, PR); tap(h, m.pager.tap); bloom(h, m.pager.shape); }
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
        if (it.btn) { C.bind(h, it.btn); it.z.el = h; } else tap(h, () => D.openVoiceHelp());
        bloom(h, it.shape);
      }
      L.tabs.forEach((t, i) => {
        const h = hit(ahits, t, ''), sh = turned(mk.tabShape(t), t.x + t.w / 2, t.y + t.h / 2, t.rot); if (t.rot) h.style.transform = 'rotate(' + t.rot.toFixed(4) + 'rad)';
        tap(h, () => { if (N > 8 && i === 7) { spine = (spine + 1) % spages; dirty.always = true; want(); sound('page'); return; } const pi = spine * per + i; if (i < per && pi < N) focus(pi); });
        bloom(h, sh); t.hit = h;
      });
      for (const md of modes) { const h = hit(ahits, md.r, tr(md.name)); tap(h, md.go); bloom(h, mk.keyShape(md.r)); }
      { const h = hit(ahits, L.ptt, tr('Hold to talk')); D.bindTalk(h); bloom(h, talkShape);
        const set = on => () => { if (talking !== on) { talking = on; dirty.always = true; want(); } };
        h.addEventListener('pointerdown', set(true)); h.addEventListener('pointerup', set(false)); h.addEventListener('pointercancel', set(false)); }

      let gameSig = '', masterWas = C.master().val;
      const recut = () => { if (held || F.hits.querySelector('.pressed')) { C.clock(120, recut); return; } models = {}; wireFocal(); dirty.plate.fill(true); want(); };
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
        else if (what === 'log') { root.dataset.record = C.log().map(e => e.id + (e.taken ? ':SENT' : ':NOT TAKEN')).join(' '); dirty.plate[0] = true; }
        else if (what === 'switch') { models = {}; wireFocal(); dirty.plate.fill(true); }
        // another master mode has other operator modes: the plates are laid again, once no key is down
        else if (what === 'modes') { const mm = C.master().val; if (mm !== masterWas) { masterWas = mm; recut(); } dirty.plate.fill(true); }
        else if (what === 'gear' || what === 'level') { for (let d = 0; d < 3; d++) if (W[d].pi >= 0 && model(W[d].pi).mech) dirty.plate[d] = true; settle(); }
        else if (what === 'game') { if (sigOfRead() !== readSig) dirty.read = true; if (sigOfAlerts() !== alertSig) dirty.always = true; const g = (S.op || '') + '|' + (S.live && S.shield !== undefined ? Math.round(S.shield) : ''); if (g !== gameSig) { gameSig = g; dirty.plate.fill(true); } }
        want();
      });

      // ---- what the deck asks of an interface
      handle.pressed = id => { C.pressed(id); };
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
    Promise.race([faces, new Promise(res => setTimeout(res, 2500))]).then(() => {
      if (dead) return;
      mk.backdrop(baseCv, L); mk.body(bodyCv, R, O, L);
      wire();
    }).catch(fail);

    return handle;
  }

  ST.mount = mount; ST.makerNow = makerNow;
})();
