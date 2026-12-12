// icons.js: the deck's own line icons (../icons.js), cut into the glass. Each is read once
// from its SVG into paths a canvas can draw, so an icon on a plate is the same drawing as on
// a Classic button: outlines in the color it is given, with the solid parts filled.
(function () {
  'use strict';
  const ST = window.Strata, cache = new Map();
  const num = (a, k, d) => { const m = new RegExp('(?:^|\\s)' + k + '="([^"]*)"').exec(a); return m ? parseFloat(m[1]) : d; };
  const str = (a, k) => { const m = new RegExp('(?:^|\\s)' + k + '="([^"]*)"').exec(a); return m ? m[1] : ''; };
  // rotate(a cx cy) and translate(x y), in the order they are written
  const moves = t => { const out = []; String(t).replace(/(rotate|translate)\(([^)]*)\)/g, (m, kind, args) => { out.push([kind].concat(args.split(/[\s,]+/).filter(Boolean).map(Number))); return m; }); return out; };
  function read(name) {
    if (cache.has(name)) return cache.get(name);
    const src = (window.DECK_ICONS || {})[name], ops = [], stack = [{ tf: [], op: 1 }];
    if (src && typeof Path2D === 'function') src.replace(/<(\/?)(g|path|circle|ellipse|rect)\b([^>]*?)\/?>/g, (m, close, tag, a) => {
      const top = stack[stack.length - 1];
      if (tag === 'g') { if (close) { if (stack.length > 1) stack.pop(); } else stack.push({ tf: top.tf.concat(moves(str(a, 'transform'))), op: top.op * num(a, 'opacity', 1) }); return m; }
      let path;
      if (tag === 'path') path = new Path2D(str(a, 'd'));
      else {
        path = new Path2D();
        if (tag === 'circle') path.arc(num(a, 'cx', 0), num(a, 'cy', 0), num(a, 'r', 0), 0, Math.PI * 2);
        else if (tag === 'ellipse') path.ellipse(num(a, 'cx', 0), num(a, 'cy', 0), num(a, 'rx', 0), num(a, 'ry', 0), 0, 0, Math.PI * 2);
        else {
          const x = num(a, 'x', 0), y = num(a, 'y', 0), w = num(a, 'width', 0), h = num(a, 'height', 0), r = Math.min(num(a, 'rx', 0), w / 2, h / 2);
          if (r > 0) { path.moveTo(x + r, y); path.arcTo(x + w, y, x + w, y + h, r); path.arcTo(x + w, y + h, x, y + h, r); path.arcTo(x, y + h, x, y, r); path.arcTo(x, y, x + w, y, r); path.closePath(); } else path.rect(x, y, w, h);
        }
      }
      const dash = str(a, 'stroke-dasharray');
      ops.push({ path, fill: str(a, 'fill') === 'currentColor', line: str(a, 'stroke') !== 'none', op: top.op * num(a, 'opacity', 1), tf: top.tf.concat(moves(str(a, 'transform'))), dash: dash ? dash.split(/[\s,]+/).map(Number) : null, sw: num(a, 'stroke-width', 0) });
      return m;
    });
    const got = ops.length ? ops : null; cache.set(name, got); return got;
  }
  // Drawn about (cx, cy), `size` across; `w` is the line's width on the icon's own 48 grid.
  function draw(x, name, cx, cy, size, col, a, w) {
    const ops = read(name); if (!ops) return false;
    const k = size / 48, css = ST.DRAW.rgba(col, 1);
    x.save(); x.translate(cx - size / 2, cy - size / 2); x.scale(k, k); x.lineCap = 'round'; x.lineJoin = 'round'; x.strokeStyle = css; x.fillStyle = css;
    for (const o of ops) {
      x.save(); x.globalAlpha = (a === undefined ? 1 : a) * o.op;
      for (const t of o.tf) { if (t[0] === 'translate') x.translate(t[1] || 0, t[2] || 0); else { x.translate(t[2] || 0, t[3] || 0); x.rotate(t[1] * Math.PI / 180); x.translate(-(t[2] || 0), -(t[3] || 0)); } }
      if (o.fill) x.fill(o.path);
      if (o.line) { x.lineWidth = o.sw || w || 2.4; if (o.dash) x.setLineDash(o.dash); x.stroke(o.path); if (o.dash) x.setLineDash([]); }
      x.restore();
    }
    x.restore(); return true;
  }
  // The icon a button goes by: its own, or the one named as it is without its panel's prefix.
  const ALIAS = { 'request-dock': 'docking', 'dock-vtol': 'vtol', 'dock-cam': 'dock-camera', engage: 'quantum-jump' };
  function of(btn) {
    const I = window.DECK_ICONS || {}, id = String(btn.id || ''), tail = id.replace(/^[a-z]+-/, '');
    for (const n of [btn.icon, id, tail, ALIAS[tail], 'emote-' + tail]) if (n && I[n] && n !== 'default') return n;
    return '';
  }
  ST.ICON = { draw, of, has: name => Boolean(read(name)) };
})();
