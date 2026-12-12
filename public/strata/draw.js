// draw.js: Strata's drawing kit. Everything on a plate is a groove, a frosted pad or
// engraved text. The canvases are light on nothing: what is drawn is what glows, and the
// alpha is how bright.
(function () {
  'use strict';
  const TAU = Math.PI * 2, rad = d => d * Math.PI / 180;
  const clamp = (v, a = 0, b = 1) => Math.max(a, Math.min(b, v));
  const lerp = (a, b, t) => a + (b - a) * t;
  const ease = t => { t = clamp(t); return t * t * (3 - 2 * t); };
  const rgba = (c, a = 1) => `rgba(${c[0] | 0},${c[1] | 0},${c[2] | 0},${Math.max(0, Math.min(1, a)).toFixed(3)})`;
  const mixc = (a, b, t) => [lerp(a[0], b[0], t), lerp(a[1], b[1], t), lerp(a[2], b[2], t)];

  class Path {
    constructor(pts = [], closed = false) { this.p = pts; this.closed = closed; this._l = null; }
    static line(...pts) { return new Path(pts); }
    // a polyline with every corner filleted to radius r (r may be an array per vertex)
    static round(pts, r = 10, closed = false) {
      const out = [], n = pts.length, rr = i => Array.isArray(r) ? r[i] ?? 0 : r;
      for (let i = 0; i < n; i++) {
        const b = pts[i]; if (!closed && (i === 0 || i === n - 1)) { out.push(b); continue; }
        const a = pts[(i - 1 + n) % n], c = pts[(i + 1) % n], d1 = Math.hypot(a[0] - b[0], a[1] - b[1]), d2 = Math.hypot(c[0] - b[0], c[1] - b[1]);
        const k = Math.min(rr(i), d1 / 2, d2 / 2); if (k < .5) { out.push(b); continue; }
        const p1 = [b[0] + (a[0] - b[0]) * k / d1, b[1] + (a[1] - b[1]) * k / d1], p2 = [b[0] + (c[0] - b[0]) * k / d2, b[1] + (c[1] - b[1]) * k / d2];
        const m = Math.max(4, Math.ceil(k / 3));
        for (let j = 0; j <= m; j++) { const t = j / m, u = 1 - t; out.push([u * u * p1[0] + 2 * u * t * b[0] + t * t * p2[0], u * u * p1[1] + 2 * u * t * b[1] + t * t * p2[1]]); }
      }
      return new Path(out, closed);
    }
    // corners cut at 45 degrees by c
    static cham(pts, c = 8, closed = true) {
      const out = [], n = pts.length, cc = i => Array.isArray(c) ? c[i] ?? 0 : c;
      for (let i = 0; i < n; i++) {
        const b = pts[i]; if (!closed && (i === 0 || i === n - 1)) { out.push(b); continue; }
        const a = pts[(i - 1 + n) % n], d = pts[(i + 1) % n], d1 = Math.hypot(a[0] - b[0], a[1] - b[1]), d2 = Math.hypot(d[0] - b[0], d[1] - b[1]), k = Math.min(cc(i), d1 / 2, d2 / 2);
        if (k < .5) { out.push(b); continue; }
        out.push([b[0] + (a[0] - b[0]) * k / d1, b[1] + (a[1] - b[1]) * k / d1], [b[0] + (d[0] - b[0]) * k / d2, b[1] + (d[1] - b[1]) * k / d2]);
      }
      return new Path(out, closed);
    }
    static arc(cx, cy, rx, ry, a0, a1, n) { // angles in radians, 0 = east, clockwise on screen
      n = n || Math.max(8, Math.ceil(Math.abs(a1 - a0) * Math.max(rx, ry) / 5)); const out = [];
      for (let i = 0; i <= n; i++) { const a = lerp(a0, a1, i / n); out.push([cx + Math.cos(a) * rx, cy + Math.sin(a) * ry]); }
      return new Path(out, Math.abs(Math.abs(a1 - a0) - TAU) < 1e-6);
    }
    static rect(x, y, w, h) { return new Path([[x, y], [x + w, y], [x + w, y + h], [x, y + h]], true); }
    static quad(a, c, b, n = 24) { const out = []; for (let i = 0; i <= n; i++) { const t = i / n, u = 1 - t; out.push([u * u * a[0] + 2 * u * t * c[0] + t * t * b[0], u * u * a[1] + 2 * u * t * c[1] + t * t * b[1]]); } return new Path(out); }
    static cubic(a, c1, c2, b, n = 32) { const out = []; for (let i = 0; i <= n; i++) { const t = i / n, u = 1 - t; out.push([u * u * u * a[0] + 3 * u * u * t * c1[0] + 3 * u * t * t * c2[0] + t * t * t * b[0], u * u * u * a[1] + 3 * u * u * t * c1[1] + 3 * u * t * t * c2[1] + t * t * t * b[1]]); } return new Path(out); }
    join(o) { return new Path(this.p.concat(o.p), false); }
    get lens() { if (!this._l) { const l = [0], p = this.p; for (let i = 1; i < p.length; i++) l.push(l[i - 1] + Math.hypot(p[i][0] - p[i - 1][0], p[i][1] - p[i - 1][1])); if (this.closed) l.push(l[l.length - 1] + Math.hypot(p[0][0] - p[p.length - 1][0], p[0][1] - p[p.length - 1][1])); this._l = l; } return this._l; }
    get len() { const l = this.lens; return l[l.length - 1]; }
    at(t) { const l = this.lens, p = this.closed ? this.p.concat([this.p[0]]) : this.p, d = clamp(t) * this.len; let i = 1; while (i < l.length - 1 && l[i] < d) i++; const a = p[i - 1], b = p[i], s = l[i] - l[i - 1] || 1, u = (d - l[i - 1]) / s; return [lerp(a[0], b[0], u), lerp(a[1], b[1], u), Math.atan2(b[1] - a[1], b[0] - a[0])]; }
    sub(t0, t1) { if (t0 <= 0 && t1 >= 1) return this; const l = this.lens, p = this.closed ? this.p.concat([this.p[0]]) : this.p, d0 = clamp(t0) * this.len, d1 = clamp(t1) * this.len, out = [this.at(t0).slice(0, 2)]; for (let i = 1; i < p.length; i++) if (l[i] > d0 && l[i] < d1) out.push(p[i]); out.push(this.at(t1).slice(0, 2)); return new Path(out); }
    trace(ctx) { const p = this.p; if (!p.length) return; ctx.moveTo(p[0][0], p[0][1]); for (let i = 1; i < p.length; i++) ctx.lineTo(p[i][0], p[i][1]); if (this.closed) ctx.closePath(); }
    hit(x, y) { const p = this.p; let c = false; for (let i = 0, j = p.length - 1; i < p.length; j = i++) if ((p[i][1] > y) !== (p[j][1] > y) && x < (p[j][0] - p[i][0]) * (y - p[i][1]) / (p[j][1] - p[i][1]) + p[i][0]) c = !c; return c; }
    move(dx, dy) { return new Path(this.p.map(q => [q[0] + dx, q[1] + dy]), this.closed); }
    bounds() { let a = 1e9, b = 1e9, c = -1e9, d = -1e9; for (const q of this.p) { a = Math.min(a, q[0]); b = Math.min(b, q[1]); c = Math.max(c, q[0]); d = Math.max(d, q[1]); } return { x: a, y: b, w: c - a, h: d - b }; }
  }

  // A groove. Unlit it is a faint scratch; lit it carries light from its start (the fed end),
  // fading a little with distance. `lit` is how far the light has got (0..1), `pulse` a traveling half-light.
  function groove(ctx, path, o = {}) {
    const { col = [255, 255, 255], a = 1, lit = 0, w = 1.7, etch = null, ea = .2, fade = .3, pulse = null, dash = null, cap = 'round' } = o;
    ctx.lineCap = cap; ctx.lineJoin = 'round';
    if (etch) { ctx.beginPath(); path.trace(ctx); ctx.lineWidth = w; ctx.strokeStyle = rgba(etch, ea); if (dash) ctx.setLineDash(dash); ctx.stroke(); ctx.setLineDash([]); }
    const draw = (p, al, ww, fd) => {
      if (p.p.length < 2) return; const s = p.p[0], e = p.p[p.p.length - 1];
      let style = rgba(col, al);
      if (fd > 0 && !p.closed && Math.hypot(e[0] - s[0], e[1] - s[1]) > 4) { const g = ctx.createLinearGradient(s[0], s[1], e[0], e[1]); g.addColorStop(0, rgba(col, al)); g.addColorStop(1, rgba(col, al * (1 - fd))); style = g; }
      ctx.beginPath(); p.trace(ctx); ctx.strokeStyle = rgba(col, al * .13); ctx.lineWidth = ww * 4.2; ctx.stroke();
      ctx.beginPath(); p.trace(ctx); ctx.strokeStyle = style; ctx.lineWidth = ww; if (dash) ctx.setLineDash(dash); ctx.stroke(); ctx.setLineDash([]);
    };
    if (lit > 0 && a > 0) draw(path.sub(0, lit), a, w, fade * lit);
    if (pulse) { const L = path.len, hl = (pulse.len || 46) / L, c = pulse.pos; draw(path.sub(c - hl, c), pulse.a ?? .5, w, 0); }
  }

  // Frost: a sandblasted patch. It scatters whatever light reaches it, so it is grain, never a flat fill.
  const noiseCache = new Map();
  function noise(col, dpr) {
    const key = (col[0] | 0) + ',' + (col[1] | 0) + ',' + (col[2] | 0) + '@' + dpr; let c = noiseCache.get(key); if (c) return c;
    const n = 256; c = document.createElement('canvas'); c.width = c.height = n; const x = c.getContext('2d'), im = x.createImageData(n, n); let s = 1234567;
    const rnd = () => (s = (s * 1664525 + 1013904223) >>> 0) / 4294967296;
    for (let i = 0; i < n * n; i++) { const v = rnd(), g = v * v; im.data[i * 4] = col[0]; im.data[i * 4 + 1] = col[1]; im.data[i * 4 + 2] = col[2]; im.data[i * 4 + 3] = 128 + g * 127; }
    x.putImageData(im, 0, 0); noiseCache.set(key, c); return c;
  }
  function frost(ctx, shape, o = {}) {
    const { col = [255, 255, 255], a = .1, from = null, reach = 200, dpr = 2, solid = 0 } = o;
    ctx.save(); ctx.beginPath(); shape.trace(ctx); ctx.clip();
    const b = shape.bounds();
    ctx.globalAlpha = clamp(a); const pat = ctx.createPattern(noise(col, dpr), 'repeat'); pat.setTransform(new DOMMatrix().scale(1 / dpr)); ctx.fillStyle = pat; ctx.fillRect(b.x, b.y, b.w, b.h);
    if (solid) { ctx.globalAlpha = clamp(solid); ctx.fillStyle = rgba(col, 1); ctx.fillRect(b.x, b.y, b.w, b.h); }
    if (from) { ctx.globalAlpha = 1; const g = ctx.createRadialGradient(from[0], from[1], 0, from[0], from[1], reach); g.addColorStop(0, rgba(col, a * .9)); g.addColorStop(1, rgba(col, 0)); ctx.fillStyle = g; ctx.fillRect(b.x, b.y, b.w, b.h); }
    ctx.restore();
  }

  // Engraved text. Tracking is in em. `tab` gives digits one fixed advance so values do not jitter.
  function text(ctx, str, x, y, o = {}) {
    const { font = 'sans-serif', size = 13, weight = 500, col = [255, 255, 255], a = 1, align = 'left', track = 0, base = 'alphabetic', tab = 0, italic = false } = o;
    str = String(str);
    ctx.font = `${italic ? 'italic ' : ''}${weight} ${size}px ${font}`; ctx.textBaseline = base; ctx.fillStyle = rgba(col, a);
    if (tab) { // tabular figures by hand
      const adv = ch => /[0-9]/.test(ch) ? tab * size : ctx.measureText(ch).width + track * size; let w = 0; for (const ch of str) w += adv(ch);
      let cx = align === 'center' ? x - w / 2 : align === 'right' ? x - w : x; ctx.textAlign = 'center';
      for (const ch of str) { const d = adv(ch); ctx.fillText(ch, cx + d / 2, y); cx += d; } return w;
    }
    if ('letterSpacing' in ctx) { ctx.letterSpacing = (track * size).toFixed(2) + 'px'; ctx.textAlign = align; const w = ctx.measureText(str).width - track * size; ctx.fillText(str, align === 'center' ? x + track * size / 2 : align === 'right' ? x + track * size : x, y); ctx.letterSpacing = '0px'; return w; }
    ctx.textAlign = align; ctx.fillText(str, x, y); return ctx.measureText(str).width;
  }
  function measure(ctx, str, o = {}) { const { font = 'sans-serif', size = 13, weight = 500, track = 0, italic = false } = o; ctx.font = `${italic ? 'italic ' : ''}${weight} ${size}px ${font}`; return ctx.measureText(str).width + track * size * (String(str).length - 1); }

  function dot(ctx, x, y, r, col, a = 1) { ctx.beginPath(); ctx.arc(x, y, r, 0, TAU); ctx.fillStyle = rgba(col, a); ctx.fill(); }
  function glow(ctx, x, y, r, col, a = 1) { const g = ctx.createRadialGradient(x, y, 0, x, y, r); g.addColorStop(0, rgba(col, a)); g.addColorStop(1, rgba(col, 0)); ctx.fillStyle = g; ctx.fillRect(x - r, y - r, r * 2, r * 2); }
  function fill(ctx, shape, col, a = 1) { ctx.beginPath(); shape.trace(ctx); ctx.fillStyle = rgba(col, a); ctx.fill(); }
  function stroke(ctx, shape, col, a = 1, w = 1.5) { ctx.beginPath(); shape.trace(ctx); ctx.strokeStyle = rgba(col, a); ctx.lineWidth = w; ctx.lineCap = 'round'; ctx.lineJoin = 'round'; ctx.stroke(); }
  function makeCanvas(w, h, dpr) { const c = document.createElement('canvas'); c.width = Math.round(w * dpr); c.height = Math.round(h * dpr); const x = c.getContext('2d'); x.scale(dpr, dpr); c._x = x; c._w = w; c._h = h; c._dpr = dpr; return c; }
  function clear(c) { c._x.save(); c._x.setTransform(1, 0, 0, 1, 0, 0); c._x.clearRect(0, 0, c.width, c.height); c._x.restore(); }

  window.Strata = window.Strata || {};
  window.Strata.DRAW = { TAU, rad, clamp, lerp, ease, rgba, mixc, Path, groove, frost, text, measure, dot, glow, fill, stroke, makeCanvas, clear };
})();
