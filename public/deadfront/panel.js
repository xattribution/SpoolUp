// panel.js: the panel as an object. It owns the height field, the baked metal,
// the lamp pass, the lamps and the layers the parts put their moving pieces in.
// Nothing here knows about the game or the PC: ship.js binds the parts to the deck.
(function () {
  'use strict';
  const DFX = window.Deadfront, R = DFX.RF, { Field, LampPass, hexLin, clamp, mix } = R;

  const E = (tag, cls, parent, style) => { const e = document.createElement(tag); if (cls) e.className = cls; if (style) Object.assign(e.style, style); if (parent) parent.appendChild(e); return e; };
  const SVGNS = 'http://www.w3.org/2000/svg';
  const S = (tag, attrs, parent) => { const e = document.createElementNS(SVGNS, tag); if (attrs) for (const k in attrs) e.setAttribute(k, attrs[k]); if (parent) parent.appendChild(e); return e; };
  const box = (e, x, y, w, h) => { const s = e.style; s.left = x + 'px'; s.top = y + 'px'; s.width = w + 'px'; s.height = h + 'px'; return e; };
  const hex2 = h => { const n = parseInt(h.slice(1), 16); return [n >> 16 & 255, n >> 8 & 255, n & 255]; };
  const mixHex = (a, b, t) => { const A = hex2(a), B = hex2(b); return 'rgb(' + A.map((v, i) => Math.round(mix(v, B[i], t))).join(',') + ')'; };

  // Where things are. The geography is the system's and never moves:
  // eyebrow, instruments, pedestal.
  function layout() {
    const W = 1194, H = 834, eh = 100, ih = 346, py = eh + ih;
    return { W, H, FH: H, u: 1,
      sec: { eyebrow: { x: 0, y: 0, w: W, h: eh }, instruments: { x: 0, y: eh, w: W, h: ih }, pedestal: { x: 0, y: py, w: W, h: H - py } },
      eb: { r: { x: 0, y: 0, w: W, h: eh }, master: { x: 14, y: 12, w: 78, h: 76 }, win: { x: 108, y: 16, w: 604, h: 68, n: 8 },
        link: { x: 724, y: 16, w: 80, h: 68 }, game: { x: 810, y: 16, w: 80, h: 68 },
        set: { x: 900, y: 12, w: 88, h: 76 }, full: { x: 992, y: 12, w: 88, h: 76 }, dim: { x: 1094, y: 16, w: 88, h: 68 } },
      keysL: { x: 6, y: eh + 6, w: 84, h: ih - 10 }, lensL: { x: 94, y: eh + 6, w: 298, h: ih - 10 },
      lensC: { x: 400, y: eh + 6, w: 394, h: ih - 10 },
      lensR: { x: 802, y: eh + 6, w: 298, h: ih - 10 }, keysR: { x: 1104, y: eh + 6, w: 84, h: ih - 10 },
      gear: { x: 6, y: py + 4, w: 122, h: H - py - 10 }, power: { x: 132, y: py + 4, w: 264, h: H - py - 10 },
      mode: { x: 400, y: py + 4, w: 394, h: 270 }, limiter: { x: 400, y: py + 278, w: 394, h: H - py - 284 },
      keys: { x: 798, y: py + 4, w: 280, h: H - py - 10 }, guard: { x: 1082, y: py + 4, w: 106, h: H - py - 10 } };
  }

  class Lamp {
    constructor(deck, o) {
      this.deck = deck; this.level = 0; this.target = 0; this.shown = -1; this.els = []; this.color = o.color || 'white';
      this.spill = o.spill || null; this.rise = o.rise || deck.mk.lamp.rise; this.fall = o.fall || deck.mk.lamp.fall;
      this.flash = null; this.cb = o.cb || null;
    }
    bind(el, gain) { this.els.push([el, gain === undefined ? 1 : gain]); return this; }
    set(v, flashes) {
      if (this.full && this.deck.hc && v > 0) v = 1;
      if (v === this.target && !flashes) return this;
      this.target = v; if (flashes && v > 0) this.flash = { t: 0, n: flashes }; if (!v) this.flash = null;
      this.deck.wake(); return this;
    }
    setColor(c) { if (c === this.color) return; this.color = c; this.lin = null; for (const [el] of this.els) el.style.setProperty('--c', 'var(--l-' + c + ')'); this.shown = -1; this.deck.wake(); }
    // Moves the lamp toward its target. Returns whether it has further to go.
    step(dt) {
      let tg = this.target;
      // with motion reduced a lamp is simply on or off: no flash, no ramp
      if (this.deck.calm) { this.flash = null; this.level = tg; }
      if (this.flash) { this.flash.t += dt; const ph = this.flash.t / 150; if (ph >= this.flash.n * 2) this.flash = null; else if ((ph | 0) % 2 === 1) tg = 0; }
      const tau = tg > this.level ? this.rise : this.fall;
      this.level += (tg - this.level) * (1 - Math.exp(-dt / (tau * 0.45)));
      if (Math.abs(tg - this.level) < 0.004) this.level = tg;
      if (Math.abs(this.level - this.shown) > 0.006 || (this.level === tg && this.shown !== tg)) {
        this.shown = this.level;
        for (const [el, g] of this.els) el.style.opacity = Math.min(1, this.level * g).toFixed(3);
        if (this.cb) this.cb(this.level);
        if (this.spill) this.deck.dirty = true;
      }
      return this.flash !== null || this.level !== this.target;
    }
  }

  class Deck {
    // o: { maker, scale, nogl, hc, calm, words, spec, swiping }
    // spec says what the layout gives the fixed controls (parts.js reads it while building).
    constructor(root, o) {
      this.root = root; this.mk = DFX.MAKERS[o.maker] || DFX.MAKERS.drake; this.s = o.scale || 2; this.L = layout();
      this.u = this.L.u; this.nogl = !!o.nogl; this.hc = !!o.hc; this.calm = !!o.calm; this.words = o.words || {};
      this.lamps = []; this.parts = {}; this.sprites = {}; this.keyLevel = 1; this.back = 1;
      this.dirty = true; this.tickers = []; this.clocks = []; this.swaps = []; this.layers = {}; this.onWake = null; this.dead = false;
      this.keys = []; this.spec = o.spec || {}; this.onAct = null; this.onKey = null; this.swiping = o.swiping || (() => false);
    }
    async build() {
      let mk = this.mk, f = mk.fonts; const L = this.L, root = this.root;
      // Letters are painted into the metal, so the faces have to be there before the bake.
      // A face that will not load is no reason to show nothing: the bake goes ahead without it.
      const faces = ['700 20px "Big Shoulders Stencil"', '800 20px "Big Shoulders"', '600 20px "Big Shoulders"', '600 20px "Barlow Condensed"'];
      if (mk.id === 'origin') faces.push('600 20px "Cinzel"', '700 20px "Cormorant Garamond"', '600 20px "Jost"', '500 20px "Jost"');
      const load = x => document.fonts.load(x).catch(() => null), shipped = Promise.all(faces.map(load));
      // A maker may letter in a face the deck's page brings from outside the PC (RSI's Exo 2).
      // It gets a moment to arrive and no more. Without it the maker's spare face is used, on
      // this panel for good, so a legend fitted to one face is never shown in the other.
      if (f.page) {
        const got = await Promise.race([Promise.all(f.page.map(load)), new Promise(done => setTimeout(done, 2500))]);
        if (!got || got.some(x => !x || !x.length)) this.mk = mk = Object.assign({}, mk, { fonts: f = Object.assign({}, f, f.spare) });
      }
      await shipped;
      if (this.dead) return this;
      root.dataset.maker = mk.id; root.classList.toggle('hc', this.hc);
      root.style.width = L.W + 'px'; root.style.height = L.H + 'px';
      const st = root.style;
      st.setProperty('--f-legend', f.legend); st.setProperty('--f-legend-w', f.legendW); st.setProperty('--f-num', f.num); st.setProperty('--f-num-w', f.numW);
      st.setProperty('--f-small', f.small); st.setProperty('--f-track', f.track);
      for (const k in mk.lit) st.setProperty('--l-' + k, mk.lit[k]);
      st.setProperty('--eng-off', mk.engrave.off); st.setProperty('--eng-hi', mk.engrave.hi);
      this.F = new Field(L.W, L.FH, this.s);
      // sections and their layers; overlay coordinates are field coordinates
      this.world = E('div', 'world', root); this.world.style.width = L.W + 'px';
      this.secs = {};
      for (const id of ['pedestal', 'instruments', 'eyebrow']) {
        const r = L.sec[id];
        const sec = box(E('div', 'sec sec-' + id, this.world), r.x, r.y, r.w, r.h);
        const cv = E('canvas', 'metal', sec); cv.width = Math.round(r.w * this.s); cv.height = Math.round(r.h * this.s); cv.style.width = r.w + 'px'; cv.style.height = r.h + 'px';
        const ov = E('div', 'ov', sec); ov.style.transform = 'translate(' + (-r.x) + 'px,' + (-r.y) + 'px)'; ov.style.width = L.W + 'px'; ov.style.height = L.FH + 'px';
        this.secs[id] = { r, el: sec, cv, g: cv.getContext('2d'), ov };
        this.layers[id] = ov;
      }
      DFX.PARTS.build(this);
      const t0 = performance.now();
      this.baked = this.F.bake(mk.mats, mk.light);
      this.bakeMs = performance.now() - t0;
      this.litCanvas = E('canvas'); this.litCanvas.width = this.baked.W; this.litCanvas.height = this.baked.H;
      this.litCanvas.getContext('2d').putImageData(new ImageData(this.baked.lit, this.baked.W, this.baked.H), 0, 0);
      if (!this.nogl) {
        try { this.pass = new LampPass(this.baked); if (!this.pass.ok) this.pass = null; } catch (e) { console.warn('Deadfront: lamp pass off:', e.message); this.pass = null; }
        // The browser can take the drawing context away (memory, a long sleep). The baked
        // picture is still here, so the panel carries on without the lamps' spill.
        if (this.pass) this.pass.canvas.addEventListener('webglcontextlost', e => { e.preventDefault(); this.pass = null; this.setKey(this.keyLevel); this.wake(); });
      }
      this.F.z = this.F.m = this.F.a = null;   // the field is not needed again
      this.baked.nrm = this.baked.alb = this.baked.lit = null;   // the textures and the lit picture hold them now
      this.setKey(this.keyLevel);
      this.redraw();
      return this;
    }
    // ---- helpers for the parts ----
    // bake a small moving part once and reuse it
    sprite(key, w, h, pad, fn) {
      key = this.mk.id + ':' + key + ':' + w.toFixed(1) + 'x' + h.toFixed(1);
      if (this.sprites[key]) return this.sprites[key];
      const F = new Field(w + pad * 2, h + pad * 2, this.s);
      F.paint.translate(pad, pad);
      fn(F, pad, pad, w, h);
      const c = F.sprite(this.mk.mats, Object.assign({}, this.mk.light, { aoK2: 0, fall: 0 }));
      return (this.sprites[key] = { url: c.toDataURL('image/png'), w, h, pad, canvas: c });
    }
    spr(parent, sp, x, y, sh) {
      const e = E('div', 'spr', parent);
      box(e, x - sp.pad, y - sp.pad, sp.w + sp.pad * 2, sp.h + sp.pad * 2);
      e.style.backgroundImage = 'url(' + sp.url + ')'; if (sh !== undefined) e.style.setProperty('--sh', sh + 'px');
      return e;
    }
    lamp(o) { const l = new Lamp(this, o || {}); this.lamps.push(l); return l; }
    // the width of a legend's longest line at a size, tracking included
    textW(text, size) { const g = this.mg || (this.mg = document.createElement('canvas').getContext('2d')), f = this.mk.fonts; g.font = f.legendW + ' ' + size + 'px ' + f.legend;
      let m = 0; for (const ln of String(text).split('\n')) m = Math.max(m, g.measureText(ln).width + ln.length * parseFloat(f.track) * size); return m; }
    // the size at which a legend's longest line fits a width: a long word is set smaller, never broken
    fitSize(text, size, w) { return size * Math.min(1, w / (this.textW(text, size) || 1)); }
    // A label set on up to `max` lines so it can be as large as its window allows: the break
    // that leaves the widest line shortest wins, and the size is what that line and the
    // window's height allow. Returns { text, size }.
    wrap(label, size, w, h, max) {
      // a line may also end after a slash or a hyphen inside a word ("POWER/" "LANDING")
      const words = []; for (const wd of String(label).trim().split(/\s+/)) wd.split(/(?<=[/-])(?=.)/).forEach((t, i) => words.push({ t, sp: i === 0 }));
      const join = part => part.map((x, i) => (i && x.sp ? ' ' : '') + x.t).join(''), lh = 0.92;
      let best = null;
      const consider = lines => { const text = lines.join('\n'), z = Math.min(this.fitSize(text, size, w), h / (lines.length * lh)); if (!best || z > best.size + 0.05) best = { text, size: z }; };
      consider([join(words)]);
      const cut = (from, left, acc) => {
        if (left === 1) { consider(acc.concat(join(words.slice(from)))); return; }
        for (let i = from + 1; i <= words.length - (left - 1); i++) cut(i, left - 1, acc.concat(join(words.slice(from, i))));
      };
      for (let n = 2; n <= Math.min(max || 3, words.length); n++) cut(0, n, []);
      return best;
    }
    // The sizes for legends that sit side by side: one size for all of them, the largest
    // that fits them all. One very long legend doesn't drag the rest far down with it:
    // below 0.72 of full size it alone goes smaller.
    tiers(labels, size, w, h, max) {
      const z = labels.map(t => (t ? this.wrap(t, size, w, h, max).size : size));
      const shared = Math.max(Math.min(size, ...z), size * 0.72);
      return z.map(v => Math.min(v, shared));
    }
    // a legend: the engraving and, over it, the same letters lit
    legend(parent, x, y, w, h, text, o) {
      o = o || {};
      const e = box(E('div', 'lg' + (o.cls ? ' ' + o.cls : ''), parent), x, y, w, h);
      e.style.fontSize = (o.fit ? this.fitSize(text, o.size || 18, o.fit) : (o.size || 18)).toFixed(1) + 'px';
      const off = E('span', 'o', e), on = E('span', 'n', e);
      off.textContent = on.textContent = text;
      if (o.color) e.style.setProperty('--c', 'var(--l-' + o.color + ')');
      const lamp = o.lamp || this.lamp({ color: o.color || 'white' });
      lamp.bind(on);
      return { el: e, off, on, lamp, text(t) { if (off.textContent !== t) off.textContent = on.textContent = t; }, size(z) { e.style.fontSize = z.toFixed(1) + 'px'; } };
    }
    // a spill light for the lamp pass, in field coordinates
    spill(x, y, r, gain, z) { return { x: x * this.s, y: y * this.s, z: (z || 9) * this.s, r: r * this.s, gain: gain === undefined ? 1 : gain }; }
    // something to do after a while, on the panel's own clock (it stops with the panel)
    clock(ms, fn) { this.clocks.push({ t: ms, fn }); this.wake(); }
    wake() { if (this.onWake) this.onWake(); }
    // a control that presses no key itself says what was done to it; the answer false refuses a step
    act(a) { return this.onAct ? this.onAct(a) : undefined; }

    // the panel light dimmer: the key goes out, the backlight drops, lamps keep their meaning
    setKey(k) {
      this.keyLevel = clamp(k, 0, 1);
      const mk = this.mk, st = this.root.style, kb = mk.floor + (1 - mk.floor) * this.keyLevel;
      st.setProperty('--key', this.keyLevel.toFixed(3)); st.setProperty('--keyb', kb.toFixed(3));
      const t = 1 - this.keyLevel, a = mk.face.day, b = mk.face.night;
      for (const k2 in a) st.setProperty('--f-' + k2, mixHex(a[k2], b[k2], t));
      // high contrast: the quiet marks on a face move most of the way to full ink
      if (this.hc) { const up = (k2, m) => 'color-mix(in srgb, ' + mixHex(a.ink, b.ink, t) + ' ' + m + '%, ' + mixHex(a[k2], b[k2], t) + ')'; st.setProperty('--f-dim', up('dim', 62)); st.setProperty('--f-faint', up('faint', 34)); }
      st.setProperty('--hand-sh', (0.25 + 0.5 * this.keyLevel).toFixed(2));
      this.back = 0.62 + 0.38 * this.keyLevel;      // lamps dim a little with the panel lights
      st.setProperty('--bl', this.back.toFixed(3));
      this.dirty = true;
      if (this.secs) for (const id in this.secs) this.secs[id].cv.style.filter = this.pass ? '' : 'brightness(' + kb.toFixed(3) + ')';
      for (const k of this.keys) k.level();
      if (this.onKey) this.onKey();
      this.wake();
    }
    setContrast(on) { this.hc = !!on; this.root.classList.toggle('hc', this.hc); for (const l of this.lamps) if (l.full && l.target > 0) l.set(1); this.setKey(this.keyLevel); }
    // One step of the panel's clock. Returns whether anything is still moving; when nothing
    // is, the caller stops asking for frames until wake() is called.
    tick(dt) {
      let busy = false;
      if (this.clocks.length) {
        const due = []; this.clocks = this.clocks.filter(c => { c.t -= dt; if (c.t <= 0) { due.push(c); return false; } return true; });
        for (const c of due) c.fn();
        busy = busy || this.clocks.length > 0;
      }
      for (let i = 0; i < this.lamps.length; i++) if (this.lamps[i].step(dt)) busy = true;
      for (let i = 0; i < this.tickers.length; i++) if (this.tickers[i](dt)) busy = true;
      // keys changing their legend do it once their light is out
      if (this.swaps.length) { this.swaps = this.swaps.filter(k => !k.swapStep()); busy = busy || this.swaps.length > 0; }
      if (this.dirty) this.redraw();
      return busy;
    }
    redraw() {
      this.dirty = false; this.draws = (this.draws || 0) + 1;
      let src = this.litCanvas;
      if (this.pass) {
        const ls = [], back = this.back;
        for (const l of this.lamps) {
          if (!l.spill || l.level <= 0.004) continue;
          if (!l.lin) l.lin = hexLin(this.mk.lit[l.color] || '#ffffff');
          ls.push({ x: l.spill.x, y: l.spill.y, z: l.spill.z, r: l.spill.r, c: l.lin, i: l.level * l.spill.gain * back });
        }
        ls.sort((a, b) => b.i - a.i);
        this.pass.draw(this.keyLevel, this.mk.floor, ls);
        src = this.pass.canvas;
      }
      for (const id in this.secs) {
        const sc = this.secs[id], s = this.s;
        sc.g.drawImage(src, Math.round(sc.r.x * s), Math.round(sc.r.y * s), sc.cv.width, sc.cv.height, 0, 0, sc.cv.width, sc.cv.height);
      }
    }
    // Lets go of everything the panel holds: the drawing context, the baked pictures, its nodes.
    destroy() {
      this.dead = true; this.onWake = null; this.tickers = []; this.clocks = []; this.swaps = []; this.lamps = [];
      if (this.pass) { try { const x = this.pass.gl.getExtension('WEBGL_lose_context'); if (x) x.loseContext(); } catch (e) { /* already gone */ } this.pass = null; }
      this.litCanvas = null; this.sprites = {}; this.baked = null;
      if (this.world) this.world.remove();
    }
  }

  DFX.DECK = { Deck, layout, E, S, box, mixHex };
})();
