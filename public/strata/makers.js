// makers.js: a maker supplies a glass, a cut, a way of feeding light to a pad and a way
// of stacking the plates, and where everything is on the screen.
//   Drake   wired safety glass racked in a card cage: the spine is a rack down the left,
//           the plates are cards pulled out of it, the feeds are traces in lanes
//   Origin  cut crystal fanned about a hinge far below the screen: the spine is a hand of
//           leaves along the bottom, the pads are pills, the feeds are ribs sweeping to the rim
(function () {
  'use strict';
  const ST = window.Strata, { Path, rgba, dot, fill, stroke, makeCanvas, TAU, rad } = ST.DRAW;
  const cut = (r, ch) => Path.cham([[r.x, r.y], [r.x + r.w, r.y], [r.x + r.w, r.y + r.h], [r.x, r.y + r.h]], ch);
  const pill = (r, rr) => Path.round([[r.x, r.y], [r.x + r.w, r.y], [r.x + r.w, r.y + r.h], [r.x, r.y + r.h]], rr, true);
  const W = 1194, H = 834, SLOTS = 8;

  // Where things are on a tablet held sideways, in the panel's own 1194 x 834 points.
  function drakeLayout() {
    const plate = { x: 186, y: 72, w: 968, h: 748 }, tabs = [];
    for (let i = 0; i < SLOTS; i++) tabs.push({ x: 14, y: 72 + i * 84, w: 156, h: 78 });
    return { W, H, plate, tabs, mode: { x: 14, y: 752, w: 156, h: 68 }, ptt: { x: 986, y: 752, w: 168, h: 68 },
      link: { x: 14, y: 8, w: 156, h: 40 }, alert: { x: 190, y: 4, w: 372, h: 40 }, top: { x: 580, y: 4, w: 600, h: 40 },
      notches: [{ side: 'br', w: 182, h: 80 }], pad: { w: 152, h: 84, gap: 14, L: 118, inset: 44 }, k: 1,
      // the middle of a plate, its name, how many pads a side holds, and the gear lever's pad
      mid: { x: 424, w: 492, y: 156, floor: 794 }, title: { x: 424, y: 132, room: 422, size: 36, rule: 144, page: { x: 916, y: 132, align: 'right' } },
      caps: { l: 7, lever: 4, r: 6 }, lever: { up: 70, down: 58, label: 27, word: 12 } };
  }
  // Origin: the plate takes the whole width, and the leaves that name the plates fan along the foot.
  function originLayout() {
    const plate = { x: 18, y: 70, w: 1158, h: 660 }, tabs = [];
    for (let i = 0; i < SLOTS; i++) { const x = 176 + i * 105.75, u = (x + 50 - W / 2) / 421; tabs.push({ x, y: 750 + 14 * u * u, w: 100, h: 70, rot: u * 0.085 }); }
    return { W, H, plate, tabs, mode: { x: 14, y: 758, w: 150, h: 66 }, ptt: { x: 1036, y: 758, w: 144, h: 66 },
      link: { x: 24, y: 8, w: 156, h: 40 }, alert: { x: 200, y: 4, w: 372, h: 40 }, top: { x: 580, y: 4, w: 600, h: 40 },
      notches: [], pad: { w: 150, h: 78, gap: 16, L: 108, inset: 30 }, k: 1,
      mid: { x: 348, w: 498, y: 124, floor: 708 }, title: { x: 86, y: 99, room: 400, size: 19, page: { x: 852, y: 99, align: 'left' } },
      caps: { l: 6, lever: 3, r: 6 }, lever: { up: 92, down: 62, label: 46, room: 112, word: 14, wroom: 92 } };
  }
  function drakeOutline(R, notches, k) {
    const { x, y, w, h } = R, pts = [[x, y], [x + w, y]], ch = [30 * k, 12 * k];
    const br = (notches || []).find(n => n.side === 'br');
    if (br) { pts.push([x + w, y + h - br.h], [x + w - br.w, y + h - br.h], [x + w - br.w, y + h]); ch.push(12 * k, 0, 8 * k); } else { pts.push([x + w, y + h]); ch.push(12 * k); }
    pts.push([x, y + h]); ch.push(12 * k);
    return Path.cham(pts, ch, true);
  }
  // two small corners and two very large ones
  function originOutline(R, notches, k, inset) {
    inset = inset || 0; const x = R.x + inset, y = R.y + inset, w = R.w - inset * 2, h = R.h - inset * 2, big = Math.min(150 * k, R.h * 0.4) - inset, sm = 24 * k - inset * 0.6;
    return Path.round([[x, y], [x + w, y], [x + w, y + h], [x, y + h]], [sm, big, sm, big], true);
  }

  // ---------- the glass itself and whatever holds it
  function softEdgeMask(x, O, widths, a) {
    x.save(); x.globalCompositeOperation = 'destination-in'; x.lineJoin = 'round';
    const c = document.createElement('canvas'); c.width = x.canvas.width; c.height = x.canvas.height;
    const m = c.getContext('2d'); m.setTransform(x.getTransform()); m.lineJoin = 'round';
    for (const w of widths) { m.beginPath(); O.trace(m); m.lineWidth = w; m.strokeStyle = 'rgba(255,255,255,' + a + ')'; m.stroke(); }
    x.setTransform(1, 0, 0, 1, 0, 0); x.drawImage(c, 0, 0); x.restore();
  }
  function bolt(x, cx, cy, r) {
    const g = x.createRadialGradient(cx - r * 0.3, cy - r * 0.4, 0, cx, cy, r); g.addColorStop(0, '#6d6a5e'); g.addColorStop(1, '#22211c');
    x.beginPath(); for (let i = 0; i < 6; i++) { const a = i * TAU / 6 + 0.3; x.lineTo(cx + Math.cos(a) * r, cy + Math.sin(a) * r); } x.closePath();
    x.fillStyle = g; x.fill(); x.strokeStyle = 'rgba(0,0,0,.7)'; x.lineWidth = 0.8; x.stroke(); dot(x, cx, cy, r * 0.32, [12, 12, 10], 0.8);
  }
  function clampBracket(x, cx, cy, len, vert, k) {
    const w = vert ? 22 * k : len, h = vert ? len : 22 * k, X = cx - w / 2, Y = cy - h / 2, g = x.createLinearGradient(X, Y, vert ? X + w : X, vert ? Y : Y + h);
    g.addColorStop(0, '#34332c'); g.addColorStop(0.5, '#1d1c18'); g.addColorStop(1, '#141310');
    const P = Path.cham([[X, Y], [X + w, Y], [X + w, Y + h], [X, Y + h]], 4 * k);
    x.save(); x.shadowColor = 'rgba(0,0,0,.8)'; x.shadowBlur = 8 * k; x.shadowOffsetY = 2; x.beginPath(); P.trace(x); x.fillStyle = g; x.fill(); x.restore();
    x.beginPath(); P.trace(x); x.strokeStyle = 'rgba(120,116,100,.35)'; x.lineWidth = 0.8; x.stroke();
    const d = len / 2 - 10 * k; if (vert) { bolt(x, cx, cy - d, 4.6 * k); bolt(x, cx, cy + d, 4.6 * k); } else { bolt(x, cx - d, cy, 4.6 * k); bolt(x, cx + d, cy, 4.6 * k); }
  }
  // cv: a canvas the size of the panel. opt.slide: the smaller sheet that swings in front.
  function drakeBody(cv, R, O, L, opt) {
    opt = opt || {}; const x = cv._x, k = L.k, c = DRAKE.col;
    fill(x, O, [9, 14, 11], opt.slide ? 0.9 : 0.62);
    // the safety wire: it only shows where the edge light reaches it
    const t = makeCanvas(L.W, L.H, cv._dpr), m = t._x; m.save(); m.beginPath(); O.trace(m); m.clip(); m.strokeStyle = rgba(c.etch, 0.42); m.lineWidth = 0.8; const sp = 22 * k;
    m.beginPath(); for (let d = -R.h; d < R.w + R.h; d += sp) { m.moveTo(R.x + d, R.y); m.lineTo(R.x + d + R.h, R.y + R.h); m.moveTo(R.x + d + R.h, R.y); m.lineTo(R.x + d, R.y + R.h); } m.stroke(); m.restore();
    softEdgeMask(m, O, [104 * k, 72 * k, 44 * k, 20 * k], 0.2); x.drawImage(t, 0, 0, L.W, L.H);
    stroke(x, O, c.etch, 0.08, 7 * k); stroke(x, O, c.etch, 0.5, 1.2);
    x.save(); x.beginPath(); O.trace(x); x.clip(); x.translate(3.5 * k, 3.5 * k); stroke(x, O, c.etch, 0.16, 1); x.restore();
    if (opt.slide) { clampBracket(x, R.x + R.w * 0.5, R.y + 1, 70 * k, false, k); return; }
    for (const f of [0.3, 0.76]) clampBracket(x, R.x + R.w * f, R.y + 1, 64 * k, false, k);
    for (const f of [0.24, 0.58]) clampBracket(x, R.x + R.w * f, R.y + R.h - 1, 64 * k, false, k);
    clampBracket(x, R.x + R.w - 1, R.y + R.h * 0.3, 64 * k, true, k);
  }
  function drakeBase(cv, L) {
    const x = cv._x; x.fillStyle = '#080807'; x.fillRect(0, 0, L.W, L.H);
    const g = x.createRadialGradient(L.W * 0.6, L.H * 0.45, 0, L.W * 0.6, L.H * 0.45, L.W * 0.7); g.addColorStop(0, 'rgba(30,29,22,.55)'); g.addColorStop(1, 'rgba(0,0,0,0)'); x.fillStyle = g; x.fillRect(0, 0, L.W, L.H);
    // the card cage: a steel side wall with a guide slot for every plate
    const w = L.tabs[0].x + L.tabs[0].w + 10 * L.k, gg = x.createLinearGradient(0, 0, w, 0); gg.addColorStop(0, '#151512'); gg.addColorStop(1, '#0c0c0a'); x.fillStyle = gg; x.fillRect(0, 0, w, L.H);
    x.fillStyle = 'rgba(0,0,0,.6)'; x.fillRect(w, 0, 2, L.H); x.fillStyle = 'rgba(90,86,70,.22)'; x.fillRect(w - 1, 0, 1, L.H);
    for (const t of L.tabs) { x.fillStyle = 'rgba(0,0,0,.55)'; x.fillRect(0, t.y - 3 * L.k, w - 4, 2); x.fillStyle = 'rgba(96,92,76,.2)'; x.fillRect(0, t.y - 3 * L.k + 2, w - 4, 1); }
  }

  // Clear crystal with a beveled rim, and gold leaf laid in along the top beside the plate's name.
  const GOLD = [214, 176, 104];
  function originBody(cv, R, O, L) {
    const x = cv._x, k = L.k, c = ORIGIN.col, Oi = originOutline(R, null, k, 8 * k);
    fill(x, O, [13, 11, 9], 0.55);
    x.save(); x.beginPath(); O.trace(x); Oi.trace(x); const g = x.createLinearGradient(R.x, R.y, R.x + R.w, R.y + R.h);
    g.addColorStop(0, rgba(c.ink, 0.16)); g.addColorStop(0.5, rgba(c.ink, 0.04)); g.addColorStop(1, rgba(c.ink, 0.1)); x.fillStyle = g; x.fill('evenodd'); x.restore();
    stroke(x, O, c.ink, 0.62, 1.2); stroke(x, Oi, c.ink, 0.2, 1);
    const y = R.y + 22 * k, x0 = R.x + R.w * 0.42, x1 = R.x + R.w * 0.7, gg = x.createLinearGradient(x0, y, x1, y);
    gg.addColorStop(0, rgba(GOLD, 0)); gg.addColorStop(0.3, rgba(GOLD, 0.75)); gg.addColorStop(1, rgba(GOLD, 0.75));
    x.beginPath(); x.moveTo(x0, y); x.lineTo(x1, y); x.strokeStyle = gg; x.lineWidth = 1.2; x.stroke();
    const d = 4.5 * k; x.beginPath(); x.moveTo(x1 + d, y); x.lineTo(x1 + 2 * d, y - d * 0.8); x.lineTo(x1 + 3 * d, y); x.lineTo(x1 + 2 * d, y + d * 0.8); x.closePath(); x.fillStyle = rgba(GOLD, 0.85); x.fill();
  }
  function originBase(cv, L) {
    const x = cv._x; x.fillStyle = '#090807'; x.fillRect(0, 0, L.W, L.H);
    const g = x.createRadialGradient(L.W * 0.5, L.H * 1.25, 0, L.W * 0.5, L.H * 1.25, L.H * 1.1); g.addColorStop(0, 'rgba(70,52,28,.5)'); g.addColorStop(1, 'rgba(0,0,0,0)'); x.fillStyle = g; x.fillRect(0, 0, L.W, L.H);
  }

  // ---------- feeds: how a pad's groove reaches the edge that lights it
  // Drake routes them like traces to an edge connector, in lanes, bending at 45 degrees.
  function drakeFeeds(pads, side, R, connY, k) {
    const sgn = side === 'l' ? 1 : -1, edge = side === 'l' ? R.x : R.x + R.w;
    const above = pads.filter(p => p.y + p.h / 2 < connY).sort((a, b) => a.y - b.y), below = pads.filter(p => p.y + p.h / 2 >= connY).sort((a, b) => b.y - a.y);
    const pitch = 5.5 * k, jog = 7 * k;
    const run = (list, dir) => list.forEach((p, i) => {   // i = 0 is the farthest pad: outermost lane, outermost finger
      const cy = p.y + p.h / 2, lane = edge + sgn * (8 * k + i * pitch), fy = connY + dir * (4 * k + (list.length - 1 - i) * pitch), px = side === 'l' ? p.x : p.x + p.w;
      const pts = Math.abs(cy - fy) < jog * 2.2 ? [[edge, cy], [px, cy]] : [[edge, fy], [lane, fy], [lane, cy + dir * jog], [lane + sgn * jog, cy], [px, cy]];
      p.feed = new Path(pts); p.feedPt = [px, cy];
    });
    run(above, -1); run(below, 1);
  }
  // Origin sweeps them down to the rim in nested quarter turns, like the ribs of a fan:
  // the lowest pad's rib is the innermost, and no rib crosses a pad or another rib.
  function originFeeds(pads, side, R, connY, k) {
    if (!pads.length) return;
    const sgn = side === 'l' ? 1 : -1, by = R.y + R.h, inner = p => (side === 'l' ? p.x + p.w : p.x);
    const far = pads.reduce((m, p) => (sgn * inner(p) > sgn * m ? inner(p) : m), inner(pads[0]));
    pads.slice().sort((a, b) => b.y - a.y).forEach((p, i) => {
      const sx = inner(p), cy = p.y + p.h / 2, ex = far + sgn * (14 + 16 * i) * k;
      p.feed = Path.cubic([ex, by], [ex, by + (cy - by) * 0.62], [ex + (sx - ex) * 0.45, cy], [sx, cy], 30); p.feedPt = [sx, cy];
    });
  }

  // where the pads of a column sit: stacked up from the bottom corner, leaning in along a thumb's arc
  function column(mk, specs, side, R, L, floor) {
    const P = L.pad, out = []; let y = R.y + R.h - (floor || 0) - 16 * L.k;
    for (const s of specs) {
      const h = s.h || P.h, w = s.w || P.w, cy = y - h / 2, u = (R.y + R.h - cy) / R.h, inset = P.inset * (0.55 + mk.arc * u * u);
      out.push(Object.assign({}, s, { x: side === 'l' ? R.x + inset : R.x + R.w - inset - w, y: y - h, w, h, side })); y -= h + P.gap;
    }
    return out;
  }

  const DRAKE = {
    id: 'drake', name: 'Drake', arc: 1.1,
    col: { etch: [156, 176, 152], ink: [236, 229, 202], accent: [247, 196, 44], green: [143, 226, 96], amber: [255, 146, 44], red: [255, 70, 46], blue: [124, 202, 238] },
    font: { label: 'Dosis', lw: 600, lt: 0.09, value: 'Dosis', vw: 300, tab: 0.52, word: 'Dosis', ww: 500, wt: 0.08, mark: '"Big Shoulders Stencil"', mw: 700, mt: 0.07, css: '"Dosis", sans-serif' },
    under: [5, 8, 6],
    faces: ['600 16px Dosis', '500 16px Dosis', '300 64px Dosis', '700 20px "Big Shoulders Stencil"'],
    layout: drakeLayout, outline: drakeOutline, body: drakeBody, backdrop: drakeBase, feeds: drakeFeeds,
    column(specs, side, R, L, floor) { return column(this, specs, side, R, L, floor); },
    padShape(r, k) { const c = Math.min(13 * (k || 1), r.h * 0.22); return Path.cham([[r.x, r.y], [r.x + r.w, r.y], [r.x + r.w, r.y + r.h], [r.x, r.y + r.h]], [c, 2.5, c, 2.5]); },
    // the pilot: a strip masked off from the pad by a stencil bridge, on the side the light comes in
    pilot(p, k) {
      const c = Math.min(13 * k, p.h * 0.22), w = 7 * k, g = 3.5 * k;
      if (p.side === 'r') return { pilot: new Path([[p.x + p.w - w, p.y], [p.x + p.w, p.y], [p.x + p.w, p.y + p.h - c], [p.x + p.w - w, p.y + p.h - c + w]], true), body: Path.cham([[p.x, p.y], [p.x + p.w - w - g, p.y], [p.x + p.w - w - g, p.y + p.h], [p.x, p.y + p.h]], [c, 0, 0, 2.5]), tx: 0 };
      return { pilot: new Path([[p.x, p.y + c], [p.x + w, p.y + c - w], [p.x + w, p.y + p.h], [p.x, p.y + p.h]], true), body: Path.cham([[p.x + w + g, p.y], [p.x + p.w, p.y], [p.x + p.w, p.y + p.h], [p.x + w + g, p.y + p.h]], [0, 2.5, c, 0]), tx: w + g };
    },
    // back plates sit up and to the right, rigid, as cards deeper in the cage
    stack(d, L) { return { tx: 18 * L.k * d, ty: -12 * L.k * d, s: 1 - 0.012 * d }; },
    front: { tx: -24, ty: 16, s: 1.02 },
    // a key has no feed of its own: its pilot is a strip along its foot
    keyShape(r) { return cut(r, [8, 2, 2, 2]); },
    keyPilot(r) { return Path.rect(r.x + 9, r.y + r.h - 6, r.w - 18, 3); },
    chip(r) { return cut(r, 3); },
    // a plate's edge in the rack; the mark down its side is lit by how far out its card is
    tabShape(t) { return cut(t, [12, 3, 3, 3]); },
    tabMark(t) { return Path.line([t.x + t.w - 1, t.y + 5], [t.x + t.w - 1, t.y + t.h - 3]); },
    // the keys in the middle share one feed: a trunk from the top edge and a branch under each row
    bus(b) { const y = r => r.foot - 4.5, last = b.rows[b.rows.length - 1]; return [Path.line([b.x, b.R.y], [b.x, y(last)])].concat(b.rows.map(r => Path.line([b.x, y(r)], [r.x1 - 9, y(r)]))); },
    // the gear lever's grip: knurled steel with a hazard band, the one solid thing on the glass
    gripBox: { w: 112, h: 56 },
    grip(x, cx, cy) {
      const w = 100, h = 40, r = { x: cx - w / 2, y: cy - h / 2, w, h }, sh = cut(r, 7), g = x.createLinearGradient(0, r.y, 0, r.y + h);
      g.addColorStop(0, '#4a483f'); g.addColorStop(0.45, '#2b2a25'); g.addColorStop(1, '#151411');
      x.save(); x.shadowColor = 'rgba(0,0,0,.8)'; x.shadowBlur = 7; x.shadowOffsetY = 3; x.beginPath(); sh.trace(x); x.fillStyle = g; x.fill(); x.restore();
      x.strokeStyle = 'rgba(0,0,0,.6)'; x.lineWidth = 2; x.beginPath(); for (let i = -3; i <= 3; i++) { x.moveTo(cx + i * 11, r.y + 8); x.lineTo(cx + i * 11, r.y + h - 8); } x.stroke();
      x.beginPath(); sh.trace(x); x.strokeStyle = 'rgba(150,146,126,.5)'; x.lineWidth = 1; x.stroke();
      x.fillStyle = rgba(this.col.accent, 0.95); x.fillRect(r.x + 6, cy - 1.5, 8, 3); x.fillRect(r.x + w - 14, cy - 1.5, 8, 3);
    },
  };

  const ORIGIN = {
    id: 'origin', name: 'Origin', arc: 1.9, center: true,
    col: { etch: [190, 180, 164], ink: [248, 241, 228], accent: [238, 205, 142], green: [124, 224, 172], amber: [244, 172, 82], red: [248, 104, 92], blue: [150, 190, 244] },
    // Jost for names, Poiret One for numbers, and what a control says of itself in Cormorant's italic, in lower case
    font: { label: 'Jost', lw: 500, lt: 0.12, value: '"Poiret One"', vw: 400, vs: 0.85, tab: 0.66, word: '"Cormorant Garamond"', ww: 600, wt: 0.02, wi: true, wl: true, ws: 1.22, mark: 'Jost', mw: 400, mt: 0.3, fig: 'Jost', fw: 400, css: '"Jost", sans-serif' },
    faces: ['500 16px Jost', '400 20px Jost', '400 40px "Poiret One"', 'italic 600 16px "Cormorant Garamond"'],
    under: [8, 7, 6],
    layout: originLayout, outline: originOutline, body: originBody, backdrop: originBase, feeds: originFeeds,
    // the left column follows the big cut corner, so the pads sweep around the thumb
    column(specs, side, R, L, floor) {
      const out = column(this, specs, side, R, L, (floor || 0) + (side === 'l' ? 12 * L.k : 0)); if (side !== 'l') return out;
      const r = Math.min(150 * L.k, R.h * 0.4), cx = R.x + r, cy = R.y + R.h - r;
      for (const p of out) { const yb = p.y + p.h * 0.75; if (yb > cy) p.x = Math.max(p.x, cx - Math.sqrt(Math.max(0, r * r - (yb - cy) * (yb - cy))) + 16 * L.k); }
      return out;
    },
    padShape(r) { return pill(r, r.h / 2); },
    // the pilot: a small cut lens at the end the rib comes in
    pilot(p, k) { const f = p.feedPt || [p.x, p.y + p.h / 2], cx = f[0] < p.x + p.w / 2 ? p.x + 15 * k : p.x + p.w - 15 * k; return { pilot: Path.arc(cx, p.y + p.h / 2, 4.2 * k, 4.2 * k, 0, TAU, 20), body: this.padShape(p), tx: 0 }; },
    // back plates fan about a hinge far below the glass, like a hand of cards
    stack(d, L) { return { tx: 0, ty: -5 * L.k * d, s: 1 - 0.012 * d, rot: rad(1.3) * d, px: L.W / 2, py: L.H + 1100 }; },
    front: { tx: 0, ty: 8, s: 1.02, rot: rad(-1.3), px: W / 2, py: H + 1100 },
    // a key's pilot is a lens at its crown
    keyShape(r) { return pill(r, Math.min(r.h / 2, 28)); },
    keyPilot(r) { return Path.arc(r.x + r.w / 2, r.y + 8, 3, 3, 0, TAU, 16); },
    keyDrop: 3,
    chip(r) { return pill(r, r.h / 2); },
    // a leaf: the one in front is lifted, the next two a little, and the lens at its crown is lit to match
    tabShape(t) { return Path.round([[t.x, t.y], [t.x + t.w, t.y], [t.x + t.w, t.y + t.h], [t.x, t.y + t.h]], [16, 16, 3, 3], true); },
    tabMark(t) { return Path.arc(t.x + t.w / 2, t.y + 9, 3, 3, 0, TAU, 16); },
    lift: [8, 4, 2],
    // the keys in the middle are fed from the rim below: one rib, and a turn off it over each row
    bus(b) {
      const y = r => r.top - 5, by = b.R.y + b.R.h, top = b.rows[0];
      return [Path.line([b.x, by], [b.x, y(top) + 16])].concat(b.rows.map(r => Path.round([[b.x, y(r) + 16], [b.x, y(r)], [r.xc, y(r)]], 14)));
    },
    // the gear lever's grip: a pearl knob in a gold collar
    gripBox: { w: 60, h: 60 },
    grip(x, cx, cy) {
      const r = 19, g = x.createRadialGradient(cx - 6, cy - 8, 1, cx, cy, r); g.addColorStop(0, '#fffaf0'); g.addColorStop(0.55, '#d8ccb6'); g.addColorStop(1, '#8a7c66');
      x.save(); x.shadowColor = 'rgba(0,0,0,.75)'; x.shadowBlur = 7; x.shadowOffsetY = 3; x.beginPath(); x.arc(cx, cy, r, 0, TAU); x.fillStyle = g; x.fill(); x.restore();
      x.beginPath(); x.arc(cx, cy, r + 2.6, 0, TAU); x.strokeStyle = rgba(GOLD, 0.95); x.lineWidth = 2.2; x.stroke();
    },
  };

  ST.MAKERS = { drake: DRAKE, origin: ORIGIN };
})();
