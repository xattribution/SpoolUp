// relief.js: the panel is a height field. It is lit once on the CPU under the
// fixed key light (the same code can run at build time), and a small WebGL pass
// adds the light of the panel's own lamps on top, drawn only when a lamp changes.
(function () {
  'use strict';
  const clamp = (v, a, b) => (v < a ? a : v > b ? b : v);
  const mix = (a, b, t) => a + (b - a) * t;
  const sstep = (a, b, x) => { const t = clamp((x - a) / (b - a), 0, 1); return t * t * (3 - 2 * t); };

  // ---------- shapes: signed distance in CSS px, with a bounding box ----------
  function rrect(x, y, w, h, r) {
    r = Math.min(r || 0, w / 2, h / 2);
    const cx = x + w / 2, cy = y + h / 2, hw = w / 2 - r, hh = h / 2 - r;
    return { x0: x, y0: y, x1: x + w, y1: y + h, d(px, py) {
      const qx = Math.abs(px - cx) - hw, qy = Math.abs(py - cy) - hh;
      const ax = qx > 0 ? qx : 0, ay = qy > 0 ? qy : 0;
      return Math.sqrt(ax * ax + ay * ay) + Math.min(Math.max(qx, qy), 0) - r;
    } };
  }
  function circle(cx, cy, r) {
    return { x0: cx - r, y0: cy - r, x1: cx + r, y1: cy + r, d(px, py) {
      const dx = px - cx, dy = py - cy; return Math.sqrt(dx * dx + dy * dy) - r;
    } };
  }
  // an ellipse (approximate distance, good enough for bevels)
  function ellipse(cx, cy, rx, ry) {
    const m = Math.min(rx, ry);
    return { x0: cx - rx, y0: cy - ry, x1: cx + rx, y1: cy + ry, d(px, py) {
      const dx = (px - cx) / rx, dy = (py - cy) / ry; return (Math.sqrt(dx * dx + dy * dy) - 1) * m;
    } };
  }
  // a box with 45 degree cut corners
  function cutrect(x, y, w, h, c) {
    const cx = x + w / 2, cy = y + h / 2, hw = w / 2, hh = h / 2, k = hw + hh - c;
    return { x0: x, y0: y, x1: x + w, y1: y + h, d(px, py) {
      const ax = Math.abs(px - cx), ay = Math.abs(py - cy);
      return Math.max(ax - hw, ay - hh, (ax + ay - k) * 0.70711);
    } };
  }
  function ngon(cx, cy, r, n, rot) {
    const an = Math.PI / n, ca = Math.cos(an); rot = rot || 0;
    return { x0: cx - r, y0: cy - r, x1: cx + r, y1: cy + r, d(px, py) {
      const dx = px - cx, dy = py - cy, l = Math.sqrt(dx * dx + dy * dy);
      let a = Math.atan2(dy, dx) - rot; a = ((a % (2 * an)) + 2 * an) % (2 * an) - an;
      return l * Math.cos(a) - r * ca;
    } };
  }
  function ring(cx, cy, r, w) {
    const R = r + w / 2;
    return { x0: cx - R, y0: cy - R, x1: cx + R, y1: cy + R, d(px, py) {
      const dx = px - cx, dy = py - cy; return Math.abs(Math.sqrt(dx * dx + dy * dy) - r) - w / 2;
    } };
  }
  // part of a ring between two angles (radians, clockwise from 12 o'clock)
  function arc(cx, cy, r, w, a0, a1) {
    const R = r + w / 2, am = (a0 + a1) / 2, ah = Math.abs(a1 - a0) / 2;
    return { x0: cx - R, y0: cy - R, x1: cx + R, y1: cy + R, d(px, py) {
      const dx = px - cx, dy = py - cy, l = Math.sqrt(dx * dx + dy * dy);
      let a = Math.atan2(dx, -dy) - am; a = Math.atan2(Math.sin(a), Math.cos(a));
      const da = (Math.abs(a) - ah) * l;
      return Math.max(Math.abs(l - r) - w / 2, da);
    } };
  }
  function line(xa, ya, xb, yb, w) {
    const r = w / 2, vx = xb - xa, vy = yb - ya, ll = vx * vx + vy * vy || 1;
    return { x0: Math.min(xa, xb) - r, y0: Math.min(ya, yb) - r, x1: Math.max(xa, xb) + r, y1: Math.max(ya, yb) + r, d(px, py) {
      const t = clamp(((px - xa) * vx + (py - ya) * vy) / ll, 0, 1);
      const dx = px - xa - vx * t, dy = py - ya - vy * t; return Math.sqrt(dx * dx + dy * dy) - r;
    } };
  }
  function union() {
    const s = Array.prototype.slice.call(arguments);
    return { x0: Math.min.apply(0, s.map(a => a.x0)), y0: Math.min.apply(0, s.map(a => a.y0)),
      x1: Math.max.apply(0, s.map(a => a.x1)), y1: Math.max.apply(0, s.map(a => a.y1)),
      d(px, py) { let m = 1e9; for (let i = 0; i < s.length; i++) { const v = s[i].d(px, py); if (v < m) m = v; } return m; } };
  }
  function minus(a, b) { return { x0: a.x0, y0: a.y0, x1: a.x1, y1: a.y1, d(px, py) { return Math.max(a.d(px, py), -b.d(px, py)); } }; }
  function both(a, b) { return { x0: Math.max(a.x0, b.x0), y0: Math.max(a.y0, b.y0), x1: Math.min(a.x1, b.x1), y1: Math.min(a.y1, b.y1), d(px, py) { return Math.max(a.d(px, py), b.d(px, py)); } }; }
  function grow(a, g) { return { x0: a.x0 - g, y0: a.y0 - g, x1: a.x1 + g, y1: a.y1 + g, d(px, py) { return a.d(px, py) - g; } }; }

  const PROFILE = {
    chamfer: t => t,
    round: t => Math.sqrt(1 - (1 - t) * (1 - t)),
    cove: t => 1 - Math.sqrt(1 - t * t),
    smooth: t => t * t * (3 - 2 * t),
  };

  function hash(x, y) {
    let n = Math.imul(x | 0, 374761393) + Math.imul(y | 0, 668265263) | 0;
    n = Math.imul(n ^ (n >>> 13), 1274126177);
    return ((n ^ (n >>> 16)) >>> 0) / 4294967296;
  }
  // smooth value noise
  function vnoise(x, y) {
    const xi = Math.floor(x), yi = Math.floor(y); let fx = x - xi, fy = y - yi;
    fx = fx * fx * (3 - 2 * fx); fy = fy * fy * (3 - 2 * fy);
    const a = hash(xi, yi), b = hash(xi + 1, yi), c = hash(xi, yi + 1), d = hash(xi + 1, yi + 1);
    return a + (b - a) * fx + (c - a) * fy + (a - b - c + d) * fx * fy;
  }

  const toLin = v => { v /= 255; return v <= 0.04045 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4); };
  const hexLin = h => { const n = parseInt(h.slice(1), 16); return [toLin(n >> 16 & 255), toLin(n >> 8 & 255), toLin(n & 255)]; };
  const LUT = new Uint8Array(4097);
  for (let i = 0; i <= 4096; i++) { const v = i / 4096; LUT[i] = Math.round(255 * (v <= 0.0031308 ? v * 12.92 : 1.055 * Math.pow(v, 1 / 2.4) - 0.055)); }

  // ---------- the field ----------
  class Field {
    constructor(w, h, s) {
      this.w = w; this.h = h; this.s = s;
      this.W = Math.round(w * s); this.H = Math.round(h * s);
      const n = this.W * this.H;
      this.z = new Float32Array(n);      // height, CSS px
      this.m = new Uint8Array(n);        // material id
      this.a = new Uint8Array(n);        // coverage, for sprites
      this.pc = document.createElement('canvas'); this.pc.width = this.W; this.pc.height = this.H;
      this.paint = this.pc.getContext('2d', { willReadFrequently: true });
      this.paint.scale(s, s);
    }
    // Add (or with o.set, level to) a shape. o: {h, bevel, profile, mat, mod, solid, set, matIn}
    add(shape, o) {
      const s = this.s, W = this.W, H = this.H, z = this.z, m = this.m, a = this.a;
      const X0 = Math.max(0, Math.floor(shape.x0 * s) - 1), X1 = Math.min(W, Math.ceil(shape.x1 * s) + 1);
      const Y0 = Math.max(0, Math.floor(shape.y0 * s) - 1), Y1 = Math.min(H, Math.ceil(shape.y1 * s) + 1);
      const bev = o.bevel || 0, pf = PROFILE[o.profile || 'chamfer'], hh = o.h || 0, mod = o.mod;
      const mat = o.mat, matIn = o.matIn || 0, inv = 1 / s;
      for (let y = Y0; y < Y1; y++) {
        const py = (y + 0.5) * inv;
        for (let x = X0; x < X1; x++) {
          const px = (x + 0.5) * inv, d = shape.d(px, py);
          if (d >= 0.5 * inv) continue;
          const cov = clamp(0.5 - d * s, 0, 1), i = y * W + x;
          let t = bev > 0 ? pf(clamp(-d / bev, 0, 1)) : cov;
          if (o.dome) { const q = clamp(-d / o.dome, 0, 1); t = Math.sqrt(1 - (1 - q) * (1 - q)); }
          let dz = hh * t;
          if (mod) dz += mod(px, py, d) * Math.min(1, cov * (bev > 0 ? clamp(-d / 1.5, 0, 1) : 1));
          if (o.set !== undefined) z[i] = mix(z[i], o.set + dz, cov); else z[i] += dz;
          if (mat !== undefined && d < -matIn && cov > 0.5) m[i] = mat;
          if (o.solid && cov * 255 > a[i]) a[i] = cov * 255;
        }
      }
      return this;
    }
    // cut text or line art into the surface: draw it with a 2D context, then sink by depth
    engrave(draw, depth, mat) {
      const c = document.createElement('canvas'); c.width = this.W; c.height = this.H;
      const g = c.getContext('2d'); g.scale(this.s, this.s); g.fillStyle = '#fff'; g.strokeStyle = '#fff';
      draw(g);
      const px = g.getImageData(0, 0, this.W, this.H).data, z = this.z, m = this.m;
      for (let i = 0, n = this.W * this.H; i < n; i++) {
        const al = px[i * 4 + 3]; if (!al) continue;
        z[i] -= depth * al / 255; if (mat !== undefined && al > 128) m[i] = mat;
      }
      return this;
    }

    // Light it. mats: id -> material. L: lighting setup. Returns {lit, nrm, alb} RGBA8.
    bake(mats, L) {
      const W = this.W, H = this.H, s = this.s, z = this.z, m = this.m, n = W * H;
      const zb = boxBlur(z, W, H, Math.max(1, Math.round((L.aoR || 5) * s)), 2);
      const zw = boxBlur(z, W, H, Math.max(2, Math.round((L.aoR2 || 16) * s)), 2);
      // shadows from the key light, which is straight above the top edge
      const sh = new Float32Array(n), slope = (L.shadowSlope || 0.55) / s;
      for (let x = 0; x < W; x++) {
        let hz = -1e9;
        for (let y = 0; y < H; y++) { const i = y * W + x; hz = Math.max(hz - slope, z[i]); sh[i] = hz - z[i]; }
      }
      const shb = boxBlur(sh, W, H, Math.max(1, Math.round(1.2 * s)), 2);
      const paint = this.paint.getImageData(0, 0, W, H).data;
      const lit = new Uint8ClampedArray(n * 4), nrm = new Uint8ClampedArray(n * 4), alb = new Uint8ClampedArray(n * 4);
      const kl = L.dir, kc = L.keyColor, kI = L.key, amb = L.amb, ac = L.ambColor;
      // half vector for a viewer straight in front
      let hx = kl[0], hy = kl[1], hz2 = kl[2] + 1; { const l = Math.hypot(hx, hy, hz2); hx /= l; hy /= l; hz2 /= l; }
      const M = mats.map(t => t && Object.assign({ rough: 0.6, metal: 0, spec: 0.2, env: 0, grain: 0, gk: 0, wear: 0, dirt: 0, bump: 0 }, t, { lin: hexLin(t.c), wearLin: hexLin(t.wearC || '#9a9a94') }));
      const relief = L.relief || 1;
      for (let y = 0; y < H; y++) {
        const ym = y > 0 ? y - 1 : y, yp = y < H - 1 ? y + 1 : y, fall = 1 + (L.fall || 0) * (0.5 - y / H) * 2;
        for (let x = 0; x < W; x++) {
          const i = y * W + x, xm = x > 0 ? x - 1 : x, xp = x < W - 1 ? x + 1 : x;
          const mt = M[m[i]] || M[0];
          let gx = (z[y * W + xp] - z[y * W + xm]) * s * 0.5 * relief, gy = (z[yp * W + x] - z[ym * W + x]) * s * 0.5 * relief;
          // grain: 1 fine anodize, 2 brushed along x, 3 cast, 4 brushed along y, 5 rubber
          let g = 0, tone = 0;
          const cx = x / s, cy = y / s;
          if (mt.gk === 1) { g = hash(x, y) - 0.5; tone = g * 0.5; }
          else if (mt.gk === 2) { g = (hash(x >> 4, y) * 0.5 + hash(x >> 2, y) * 0.3 + hash(x, y) * 0.2) - 0.5; tone = g; gy += g * mt.bump; }
          else if (mt.gk === 4) { g = (hash(x, y >> 4) * 0.5 + hash(x, y >> 2) * 0.3 + hash(x, y) * 0.2) - 0.5; tone = g; gx += g * mt.bump; }
          else if (mt.gk === 3) { const v = vnoise(cx * 0.9, cy * 0.9) - 0.5, v2 = vnoise(cx * 0.07 + 9, cy * 0.07) - 0.5; g = hash(x, y) - 0.5; tone = v * 0.5 + v2 * 0.9 + g * 0.35; gx += (vnoise(cx * 1.3 + 40, cy * 1.3) - 0.5) * mt.bump; gy += (vnoise(cx * 1.3, cy * 1.3 + 70) - 0.5) * mt.bump; }
          else if (mt.gk === 5) { g = hash(x, y) - 0.5; tone = g * 0.6 + (vnoise(cx * 0.5, cy * 0.5) - 0.5) * 0.6; }
          const il = 1 / Math.sqrt(gx * gx + gy * gy + 1);
          const nx = -gx * il, ny = -gy * il, nz = il;
          // occlusion: below the neighborhood is darker; above it is an exposed edge
          const cav = zb[i] - z[i], cav2 = zw[i] - z[i];
          let ao = 1 - clamp(cav * (L.aoK || 0.22), 0, 0.75) - clamp(cav2 * (L.aoK2 || 0.05), 0, 0.45); if (ao < 0.12) ao = 0.12;
          const edge = clamp(-cav * 0.9, 0, 1);
          const shd = 1 - 0.82 * sstep(0.15, 1.6, shb[i]);
          let r = mt.lin[0], gg = mt.lin[1], b = mt.lin[2];
          const tn = 1 + tone * mt.grain; r *= tn; gg *= tn; b *= tn;
          if (mt.wear) { const wv = edge * mt.wear * (0.6 + 0.8 * vnoise(cx * 0.35, cy * 0.35)); r = mix(r, mt.wearLin[0], clamp(wv, 0, 1)); gg = mix(gg, mt.wearLin[1], clamp(wv, 0, 1)); b = mix(b, mt.wearLin[2], clamp(wv, 0, 1)); }
          if (mt.dirt) { const dv = clamp(cav * 0.5, 0, 1) * mt.dirt; r *= 1 - dv; gg *= 1 - dv; b *= 1 - dv; }
          const pa = paint[i * 4 + 3] / 255;
          let rough = mt.rough, spec = mt.spec, env = mt.env, metal = mt.metal;
          if (pa > 0) {
            const k = pa * (mt.paintHold === undefined ? 1 : mt.paintHold);
            r = mix(r, toLinLUT[paint[i * 4]] * tn, k); gg = mix(gg, toLinLUT[paint[i * 4 + 1]] * tn, k); b = mix(b, toLinLUT[paint[i * 4 + 2]] * tn, k);
            metal *= 1 - k; spec = mix(spec, 0.12, k);
          }
          const ndl = nx * kl[0] + ny * kl[1] + nz * kl[2];
          const dif = clamp(ndl * 0.85 + 0.15, 0, 1);
          const ndh = clamp(nx * hx + ny * hy + nz * hz2, 0, 1);
          const shin = 2 / (rough * rough * rough * rough + 1e-3) - 2;
          const sp = Math.pow(ndh, shin) * spec * (shin + 8) / 25;
          // a soft box overhead, seen in glossy parts that tilt toward it
          const ry = 2 * nz * ny, rx = 2 * nz * nx;
          const ev = env * sstep(-0.10, -0.42, ry) * (1 - sstep(0.75, 0.98, -ry)) * (1 - 0.6 * Math.abs(rx));
          const k1 = kI * dif * shd * fall, a1 = amb * ao * (0.5 + 0.5 * fall);
          let R = r * (ac[0] * a1 + kc[0] * k1), G = gg * (ac[1] * a1 + kc[1] * k1), B = b * (ac[2] * a1 + kc[2] * k1);
          const sr = metal ? mix(1, r * 2.2, metal) : 1, sg = metal ? mix(1, gg * 2.2, metal) : 1, sb = metal ? mix(1, b * 2.2, metal) : 1;
          const hl = (sp * kI * shd + ev * (0.35 + 0.65 * shd) * kI) * ao * fall;
          R += hl * sr * kc[0]; G += hl * sg * kc[1]; B += hl * sb * kc[2];
          const dth = (hash(x + 7, y + 3) - 0.5) / 4096 * 10, o = i * 4;
          lit[o] = LUT[(clamp(R + dth, 0, 1) * 4096) | 0]; lit[o + 1] = LUT[(clamp(G + dth, 0, 1) * 4096) | 0]; lit[o + 2] = LUT[(clamp(B + dth, 0, 1) * 4096) | 0]; lit[o + 3] = 255;
          nrm[o] = (nx * 0.5 + 0.5) * 255 + (hash(x, y + 91) - 0.5); nrm[o + 1] = (ny * 0.5 + 0.5) * 255 + (hash(x + 55, y) - 0.5); nrm[o + 2] = ao * 255; nrm[o + 3] = clamp(spec * 0.5 + env * 0.5, 0, 1) * 255;
          alb[o] = LUT[(clamp(r, 0, 1) * 4096) | 0]; alb[o + 1] = LUT[(clamp(gg, 0, 1) * 4096) | 0]; alb[o + 2] = LUT[(clamp(b, 0, 1) * 4096) | 0]; alb[o + 3] = clamp(metal, 0, 1) * 255;
        }
      }
      return { W, H, lit, nrm, alb };
    }
    // a sprite: the lit picture with the coverage as alpha, as a canvas
    sprite(mats, L) {
      const b = this.bake(mats, L), a = this.a;
      for (let i = 0, n = b.W * b.H; i < n; i++) b.lit[i * 4 + 3] = a[i];
      const c = document.createElement('canvas'); c.width = b.W; c.height = b.H;
      c.getContext('2d').putImageData(new ImageData(b.lit, b.W, b.H), 0, 0);
      return c;
    }
  }
  const toLinLUT = new Float32Array(256); for (let i = 0; i < 256; i++) toLinLUT[i] = toLin(i);

  function boxBlur(src, W, H, r, passes) {
    let a = new Float32Array(src), b = new Float32Array(src.length);
    const inv = 1 / (2 * r + 1);
    for (let p = 0; p < passes; p++) {
      for (let y = 0; y < H; y++) {
        const o = y * W; let acc = 0;
        for (let k = -r; k <= r; k++) acc += a[o + clamp(k, 0, W - 1)];
        for (let x = 0; x < W; x++) { b[o + x] = acc * inv; acc += a[o + Math.min(W - 1, x + r + 1)] - a[o + Math.max(0, x - r)]; }
      }
      for (let x = 0; x < W; x++) {
        let acc = 0;
        for (let k = -r; k <= r; k++) acc += b[clamp(k, 0, H - 1) * W + x];
        for (let y = 0; y < H; y++) { a[y * W + x] = acc * inv; acc += b[Math.min(H - 1, y + r + 1) * W + x] - b[Math.max(0, y - r) * W + x]; }
      }
    }
    return a;
  }

  // ---------- the lamp pass ----------
  const MAXL = 40;
  const VS = '#version 300 es\nin vec2 p;out vec2 uv;void main(){uv=p*.5+.5;uv.y=1.-uv.y;gl_Position=vec4(p,0.,1.);}';
  const FS = `#version 300 es
precision highp float;
in vec2 uv; out vec4 o;
uniform sampler2D uLit, uNrm, uAlb;
uniform vec2 uSize; uniform float uKey, uFloor; uniform int uN;
uniform vec4 uLp[${MAXL}]; uniform vec3 uLc[${MAXL}];
float h(vec2 p){return fract(sin(dot(p,vec2(12.9898,78.233)))*43758.5453);}
vec3 lin(vec3 c){return pow(c,vec3(2.2));}
void main(){
  vec3 lit=lin(texture(uLit,uv).rgb); vec4 nr=texture(uNrm,uv); vec4 al=texture(uAlb,uv);
  vec3 N=vec3(nr.xy*2.-1.,0.); N.z=sqrt(max(0.,1.-dot(N.xy,N.xy)));
  vec3 A=lin(al.rgb); float ao=nr.z, gl=nr.w, metal=al.a;
  vec3 c=lit*mix(uFloor,1.,uKey);
  vec2 P=uv*uSize;
  for(int i=0;i<${MAXL};i++){ if(i>=uN)break;
    vec4 lp=uLp[i]; vec3 d=vec3(lp.xy-P,lp.z); float l=length(d); vec3 Ld=d/l;
    float q=l/lp.w; float at=1./(1.+q*q*q*q*3.)*smoothstep(3.2,1.2,q);
    float ndl=max(dot(N,Ld),0.);
    vec3 H=normalize(Ld+vec3(0.,0.,1.));
    float sp=pow(max(dot(N,H),0.),mix(18.,90.,gl))*gl*2.2*smoothstep(.3,.8,q);   // a lamp is behind its own glass: no glint there
    c+=uLc[i]*at*ao*(A*ndl*1.25+mix(vec3(1.),A*2.,metal)*sp);
  }
  c+= (h(gl_FragCoord.xy)-.5)/255.;
  o=vec4(pow(max(c,0.),vec3(1./2.2)),1.);
}`;

  class LampPass {
    constructor(baked) {
      this.W = baked.W; this.H = baked.H; this.ok = false;
      const c = this.canvas = document.createElement('canvas'); c.width = baked.W; c.height = baked.H;
      const gl = this.gl = c.getContext('webgl2', { antialias: false, alpha: false, preserveDrawingBuffer: true, powerPreference: 'low-power' });
      if (!gl) return;
      const sh = (t, src) => { const s = gl.createShader(t); gl.shaderSource(s, src); gl.compileShader(s); if (!gl.getShaderParameter(s, gl.COMPILE_STATUS)) throw new Error(gl.getShaderInfoLog(s)); return s; };
      const pr = this.pr = gl.createProgram();
      gl.attachShader(pr, sh(gl.VERTEX_SHADER, VS)); gl.attachShader(pr, sh(gl.FRAGMENT_SHADER, FS)); gl.linkProgram(pr);
      if (!gl.getProgramParameter(pr, gl.LINK_STATUS)) throw new Error(gl.getProgramInfoLog(pr));
      gl.useProgram(pr);
      const buf = gl.createBuffer(); gl.bindBuffer(gl.ARRAY_BUFFER, buf);
      gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([-1, -1, 1, -1, -1, 1, 1, 1]), gl.STATIC_DRAW);
      const loc = gl.getAttribLocation(pr, 'p'); gl.enableVertexAttribArray(loc); gl.vertexAttribPointer(loc, 2, gl.FLOAT, false, 0, 0);
      const tex = (unit, data, name) => {
        const t = gl.createTexture(); gl.activeTexture(gl.TEXTURE0 + unit); gl.bindTexture(gl.TEXTURE_2D, t);
        gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA8, baked.W, baked.H, 0, gl.RGBA, gl.UNSIGNED_BYTE, new Uint8Array(data.buffer));
        gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.NEAREST); gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.NEAREST);
        gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE); gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE);
        gl.uniform1i(gl.getUniformLocation(pr, name), unit);
      };
      tex(0, baked.lit, 'uLit'); tex(1, baked.nrm, 'uNrm'); tex(2, baked.alb, 'uAlb');
      gl.uniform2f(gl.getUniformLocation(pr, 'uSize'), baked.W, baked.H);
      this.u = { key: gl.getUniformLocation(pr, 'uKey'), floor: gl.getUniformLocation(pr, 'uFloor'), n: gl.getUniformLocation(pr, 'uN'), lp: gl.getUniformLocation(pr, 'uLp'), lc: gl.getUniformLocation(pr, 'uLc') };
      this.lp = new Float32Array(MAXL * 4); this.lc = new Float32Array(MAXL * 3);
      gl.viewport(0, 0, baked.W, baked.H);
      this.ok = true;
    }
    // lamps: [{x,y,z,r,c:[r,g,b] linear, i}] in device px
    draw(key, floor, lamps) {
      const gl = this.gl; let n = 0;
      for (let k = 0; k < lamps.length && n < MAXL; k++) {
        const L = lamps[k]; if (L.i <= 0.003) continue;
        this.lp[n * 4] = L.x; this.lp[n * 4 + 1] = L.y; this.lp[n * 4 + 2] = L.z; this.lp[n * 4 + 3] = L.r;
        this.lc[n * 3] = L.c[0] * L.i; this.lc[n * 3 + 1] = L.c[1] * L.i; this.lc[n * 3 + 2] = L.c[2] * L.i; n++;
      }
      gl.uniform1f(this.u.key, key); gl.uniform1f(this.u.floor, floor); gl.uniform1i(this.u.n, n);
      gl.uniform4fv(this.u.lp, this.lp); gl.uniform3fv(this.u.lc, this.lc);
      gl.drawArrays(gl.TRIANGLE_STRIP, 0, 4);
    }
  }

  (window.Deadfront = window.Deadfront || {}).RF = { Field, LampPass, rrect, circle, ellipse, cutrect, ngon, ring, arc, line, union, minus, both, grow, hash, vnoise, hexLin, clamp, mix, sstep, MAXL };
})();
