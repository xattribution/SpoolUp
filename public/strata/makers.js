// makers.js: a maker supplies a glass, a cut, a way of feeding light to a pad and a way
// of stacking the plates. Drake racks wired safety glass in a card cage: the spine is a
// rack down the left, and the plates are cards pulled out of it.
(function () {
  'use strict';
  const ST = window.Strata, { Path, rgba, dot, fill, stroke, makeCanvas, TAU } = ST.DRAW;
  const W = 1194, H = 834, SLOTS = 8;

  // Where things are on a tablet held sideways, in the panel's own 1194 x 834 points.
  function drakeLayout() {
    const plate = { x: 186, y: 72, w: 968, h: 748 }, tabs = [];
    for (let i = 0; i < SLOTS; i++) tabs.push({ x: 14, y: 72 + i * 84, w: 156, h: 78 });
    return { W, H, plate, tabs, mode: { x: 14, y: 752, w: 156, h: 68 }, ptt: { x: 986, y: 752, w: 168, h: 68 },
      link: { x: 14, y: 8, w: 156, h: 40 }, alert: { x: 190, y: 4, w: 372, h: 40 }, top: { x: 580, y: 4, w: 600, h: 40 },
      notches: [{ side: 'br', w: 182, h: 80 }], pad: { w: 152, h: 84, gap: 14, L: 118, inset: 44 }, k: 1 };
  }
  function drakeOutline(R, notches, k) {
    const { x, y, w, h } = R, pts = [[x, y], [x + w, y]], ch = [30 * k, 12 * k];
    const br = (notches || []).find(n => n.side === 'br');
    if (br) { pts.push([x + w, y + h - br.h], [x + w - br.w, y + h - br.h], [x + w - br.w, y + h]); ch.push(12 * k, 0, 8 * k); } else { pts.push([x + w, y + h]); ch.push(12 * k); }
    pts.push([x, y + h]); ch.push(12 * k);
    return Path.cham(pts, ch, true);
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

  const DRAKE = {
    id: 'drake', name: 'Drake', arc: 1.1,
    col: { etch: [156, 176, 152], ink: [236, 229, 202], accent: [247, 196, 44], green: [143, 226, 96], amber: [255, 146, 44], red: [255, 70, 46], blue: [124, 202, 238] },
    font: { label: 'Dosis', lw: 600, lt: 0.09, value: 'Dosis', vw: 300, tab: 0.52, word: 'Dosis', ww: 500, wt: 0.08, mark: '"Big Shoulders Stencil"', mw: 700 },
    faces: ['600 16px Dosis', '500 16px Dosis', '300 64px Dosis', '700 20px "Big Shoulders Stencil"'],
    layout: drakeLayout, outline: drakeOutline, body: drakeBody, backdrop: drakeBase, feeds: drakeFeeds,
    // where the pads of a column sit: stacked up from the bottom corner, leaning in along a thumb's arc
    column(specs, side, R, L, floor) {
      const P = L.pad, out = []; let y = R.y + R.h - (floor || 0) - 16 * L.k;
      for (const s of specs) {
        const h = s.h || P.h, w = s.w || P.w, cy = y - h / 2, u = (R.y + R.h - cy) / R.h, inset = P.inset * (0.55 + this.arc * u * u);
        out.push(Object.assign({}, s, { x: side === 'l' ? R.x + inset : R.x + R.w - inset - w, y: y - h, w, h, side })); y -= h + P.gap;
      }
      return out;
    },
    padShape(r, k) { const c = Math.min(13 * (k || 1), r.h * 0.22); return Path.cham([[r.x, r.y], [r.x + r.w, r.y], [r.x + r.w, r.y + r.h], [r.x, r.y + r.h]], [c, 2.5, c, 2.5]); },
    // the pilot: a strip masked off from the pad by a stencil bridge, on the side the light comes in
    pilot(p, k) {
      const c = Math.min(13 * k, p.h * 0.22), w = 7 * k, g = 3.5 * k;
      if (p.side === 'r') return { pilot: new Path([[p.x + p.w - w, p.y], [p.x + p.w, p.y], [p.x + p.w, p.y + p.h - c], [p.x + p.w - w, p.y + p.h - c + w]], true), body: Path.cham([[p.x, p.y], [p.x + p.w - w - g, p.y], [p.x + p.w - w - g, p.y + p.h], [p.x, p.y + p.h]], [c, 0, 0, 2.5]), tx: 0 };
      return { pilot: new Path([[p.x, p.y + c], [p.x + w, p.y + c - w], [p.x + w, p.y + p.h], [p.x, p.y + p.h]], true), body: Path.cham([[p.x + w + g, p.y], [p.x + p.w, p.y], [p.x + p.w, p.y + p.h], [p.x + w + g, p.y + p.h]], [0, 2.5, c, 0]), tx: w + g };
    },
    // back plates sit up and to the right, rigid, as cards deeper in the cage
    stack(d, L) { return { tx: 18 * L.k * d, ty: -12 * L.k * d, s: 1 - 0.012 * d }; },
  };

  ST.MAKERS = { drake: DRAKE };
})();
