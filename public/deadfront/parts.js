// parts.js: everything bolted to the panel. Each part cuts its own relief into
// the field, bakes the pieces of itself that move, and puts them in a layer.
// Shape says function: round turns, square presses, a bar has two positions,
// a T is an emergency pull, a cover means it can't be undone.
// A part only draws and moves. What a control sends is ship.js's business: a part
// either hands over an element to bind a button to, or reports through d.act().
(function () {
  'use strict';
  const DFX = window.Deadfront, R = DFX.RF, { rrect, circle, cutrect, ngon, line, minus, grow, clamp, hash } = R;
  const { M } = DFX.MAKERS, { E, S, box, layout } = DFX.DECK;
  const outline = (sh, w) => ({ x0: sh.x0 - w, y0: sh.y0 - w, x1: sh.x1 + w, y1: sh.y1 + w, d: (x, y) => Math.abs(sh.d(x, y)) - w / 2 });
  // A maker may bring a kit: its own drawing of a part, by the part's name (rsi.js is one).
  // A part asks for it first; with none, it is Drake's drawing or Origin's, written out below.
  // A kit cuts metal and says what size things are. What a part does (its drag, its lamps,
  // what it reports through d.act) stays here, the same whoever drew it.
  const kit = (d, name) => (d.mk.kit && d.mk.kit[name]) || null;

  // One finger at a time on a dragged control; a finger that is part of a swipe moves nothing.
  function drag(d, el, on) {
    let id = null;
    el.addEventListener('pointerdown', e => {
      if (id !== null || d.swiping()) return;
      e.preventDefault(); id = e.pointerId;
      try { el.setPointerCapture(id); } catch (err) { /* the pointer is already gone */ }
      if (on.down) on.down(e);
    });
    el.addEventListener('pointermove', e => { if (e.pointerId === id && on.move) on.move(e); });
    const up = e => { if (e.pointerId !== id) return; id = null; if (on.up) on.up(e); };
    el.addEventListener('pointerup', up); el.addEventListener('pointercancel', up);
    el.addEventListener('contextmenu', e => e.preventDefault());
  }
  // A tap on something that presses no key (a breaker, the cover): it counts on lift, and
  // not when the finger slid away or turned into a swipe.
  function tap(d, el, fn) {
    let p = null;
    el.addEventListener('pointerdown', e => { if (p || d.swiping()) return; p = { id: e.pointerId, x: e.clientX, y: e.clientY }; });
    const end = e => { if (!p || e.pointerId !== p.id) return; const q = p; p = null; if (e.type === 'pointerup' && !d.swiping() && Math.hypot(e.clientX - q.x, e.clientY - q.y) < 16) fn(e); };
    el.addEventListener('pointerup', end); el.addEventListener('pointercancel', end);
    el.addEventListener('contextmenu', e => e.preventDefault());
  }
  // The element a button is bound to: clear, over the control, and nothing else.
  function hit(parent) { return E('div', 'df-hit', parent); }

  // pointer position inside an element, in its own unscaled px
  function local(el, e) { const b = el.getBoundingClientRect(), k = el.offsetWidth / b.width || 1; return { x: (e.clientX - b.left) * k, y: (e.clientY - b.top) * k }; }

  // ---------- paint ----------
  function hazard(g, pathFn, w, a) {
    g.save(); g.beginPath(); pathFn(g); g.clip('evenodd');
    g.fillStyle = '#0c0c0b'; g.fillRect(-10, -10, 3000, 3000);
    g.fillStyle = a || '#c9981b';
    for (let i = -60; i < 400; i++) { g.beginPath(); const x = i * w * 2; g.moveTo(x, 0); g.lineTo(x + w, 0); g.lineTo(x + w - 2400, 2400); g.lineTo(x - 2400, 2400); g.fill(); }
    g.restore();
  }
  function stencil(d, g, text, x, y, size, align, color) {
    g.save(); g.font = '700 ' + size + 'px "Big Shoulders Stencil"'; g.textAlign = align || 'left'; g.textBaseline = 'alphabetic';
    try { g.letterSpacing = (size * 0.09).toFixed(1) + 'px'; } catch (e) { /* no letter spacing on this canvas */ }
    g.fillStyle = color || 'rgba(196,182,150,.72)'; g.fillText(text, x, y); g.restore();
  }

  // ---------- plates ----------
  function bolt(d, x, y) {
    const F = d.F, a = hash(x * 7 | 0, y * 13 | 0) * 1.0;
    F.add(circle(x, y, 5.6), { h: -1.4, bevel: 1.2, mat: M.SLOT });
    F.add(ngon(x, y, 4.6, 6, a), { h: 2.6, bevel: 1.1, mat: M.BOLT });
  }
  // A sub-panel. Drake bolts a plate on. Origin inlays a gold wire and cuts a title.
  function plate(d, r, o) {
    o = o || {}; const F = d.F, u = d.u, own = kit(d, 'plate');
    if (own) own(d, r, o);
    else if (d.mk.id === 'drake') {
      const g = 1.5, c = o.cut === undefined ? 7 : o.cut;
      F.add(cutrect(r.x + g, r.y + g, r.w - g * 2, r.h - g * 2, c), { h: 4, bevel: 1.5, mat: o.mat || M.PLATE });
      if (o.bolts !== false) { const i = 10; for (const [bx, by] of [[r.x + i + c * 0.3, r.y + i + c * 0.3], [r.x + r.w - i - c * 0.3, r.y + i + c * 0.3], [r.x + i + c * 0.3, r.y + r.h - i - c * 0.3], [r.x + r.w - i - c * 0.3, r.y + r.h - i - c * 0.3]]) bolt(d, bx, by); }
      if (o.title) stencil(d, F.paint, o.title, r.x + (o.tx === undefined ? 22 : o.tx), r.y + 19 * u, 12.5 * u, 'left');
    } else {
      const rad = Math.min(o.r === undefined ? 22 * u : o.r, r.h / 2 - 3), sh = rrect(r.x + 3, r.y + 3, r.w - 6, r.h - 6, rad);
      F.add(grow(sh, -1), { h: -0.9, bevel: 5, profile: 'smooth' });
      F.add(outline(sh, 1.7), { h: 1.0, bevel: 0.85, profile: 'round', mat: M.INLAY });
      if (o.title) {
        const size = 11.5 * u, cx = r.x + r.w / 2, ty = r.y + 3;
        F.paint.save(); F.paint.font = '600 ' + size + 'px "Cinzel"'; try { F.paint.letterSpacing = (size * 0.24).toFixed(1) + 'px'; } catch (e) { /* no letter spacing on this canvas */ }
        const tw = F.paint.measureText(o.title).width + 16; F.paint.restore();
        // break the wire for the title
        F.add(rrect(cx - tw / 2, ty - 3, tw, 6, 0), { h: 0, set: -0.2, mat: M.PLATE });
        const g = F.paint; g.save(); g.font = '600 ' + size + 'px "Cinzel"'; try { g.letterSpacing = (size * 0.24).toFixed(1) + 'px'; } catch (e) { /* no letter spacing on this canvas */ } g.textAlign = 'center'; g.textBaseline = 'middle'; g.fillStyle = '#7d5f25'; g.fillText(o.title, cx + size * 0.12, ty + 1); g.restore();
      }
    }
  }
  // a black glass legend window let into the surface
  function window_(d, x, y, w, h, rad) {
    const F = d.F, own = kit(d, 'window');
    if (own) own(d, x, y, w, h, rad);
    else if (d.mk.id === 'drake') {
      F.add(rrect(x - 2, y - 2, w + 4, h + 4, (rad || 2) + 1.5), { h: -3, bevel: 1.5, mat: M.SLOT });
      F.add(rrect(x, y, w, h, rad || 2), { h: 1.2, bevel: 0.8, mat: M.GLASS });
    } else {
      const rr = rad === undefined ? Math.min(w, h) / 2 : rad, sh = rrect(x, y, w, h, rr);
      F.add(grow(sh, 2.6), { h: 1.5, bevel: 1.3, profile: 'round', mat: M.BEZEL });
      F.add(sh, { h: -2.6, bevel: 1, mat: M.GLASS });
      F.add(sh, { h: 1.1, bevel: Math.min(w, h) * 0.5, profile: 'round' });
    }
  }

  // ---------- keys ----------
  function capSprite(d, w, h, variant, shape) {
    const drake = d.mk.id === 'drake', own = kit(d, 'cap');
    return d.sprite('cap' + variant + shape, w, h, 5, (F, x, y) => {
      if (own) own(d, F, x, y, w, h, variant, shape);
      else if (drake) {
        const mat = variant === 2 ? M.CAP2 : variant === 3 ? M.CAP3 : variant === 4 ? M.RUBY : M.CAP, rad = variant === 2 ? 2.5 : variant === 3 ? 9 : 5;
        F.add(rrect(x, y, w, h, rad), { h: 7, bevel: variant === 2 ? 2 : 3.2, profile: variant === 2 ? 'chamfer' : 'round', mat, solid: 1 });
        const i = variant === 2 ? 8 : 6;
        F.add(rrect(x + i, y + i, w - i * 2, h - i * 2, 3), { h: -1.3, bevel: 1, mat: M.GLASS });
        if (variant === 2) for (const [bx, by] of [[x + 4.2, y + 4.2], [x + w - 4.2, y + 4.2], [x + 4.2, y + h - 4.2], [x + w - 4.2, y + h - 4.2]]) F.add(circle(bx, by, 1.5), { h: -0.9, bevel: 0.8, mat: M.SLOT });
      } else {
        const rad = shape === 'round' ? Math.min(w, h) / 2 : Math.min(h / 2, 26 * d.u), mat = variant === 4 ? M.RUBY : M.CAP;
        F.add(rrect(x, y, w, h, rad), { h: 5.5, bevel: Math.min(9, h * 0.2), profile: 'round', mat, solid: 1 });
      }
    });
  }
  // How a key sits in its maker's panel: the gap around the cap, the legend's margin, how
  // much of the cap's width the letters keep clear of, and the face of the state word.
  // A kit's `key` says the same, and cuts its own well.
  const SEAT = { drake: { gap: 4, m: 8, clear: 18, word: '' }, origin: { gap: 5, m: 9, clear: 21, word: 'sm' } };
  class Key {
    // o: {variant, big, round, single, size, noWell}
    constructor(d, layer, r, o) {
      o = o || {}; this.d = d; this.o = o; this.r = r; this.st = ''; this.want = ['off']; this.def = null; this.emph = 1; this.dis = false; this.swap = 0; this.hitEl = null; this.onLegend = null;
      const drake = d.mk.id === 'drake', F = d.F, u = d.u, seat = kit(d, 'key') || SEAT[drake ? 'drake' : 'origin'];
      this.variant = o.variant || 1;
      const gap = seat.gap, cr = this.cr = { x: r.x + gap, y: r.y + gap, w: r.w - gap * 2, h: r.h - gap * 2 };
      if (!o.noWell) {
        if (seat.well) seat.well(d, r, cr, o);
        else if (drake) F.add(rrect(r.x + 1, r.y + 1, r.w - 2, r.h - 2, 5), { h: -6, bevel: 1.6, mat: M.SLOT });
        else { const rad = o.round ? Math.min(cr.w, cr.h) / 2 : Math.min(cr.h / 2, 26 * u); const sh = rrect(cr.x - 1.5, cr.y - 1.5, cr.w + 3, cr.h + 3, rad + 1.5); F.add(grow(sh, 2.4), { h: 1.5, bevel: 1.3, profile: 'round', mat: M.BEZEL }); F.add(sh, { h: -4.5, bevel: 1.2, mat: M.SLOT }); }
      }
      const el = this.el = box(E('div', 'df-key', layer), cr.x, cr.y, cr.w, cr.h), cap = E('div', 'cap', el);
      this.sprEl = d.spr(cap, capSprite(d, cr.w, cr.h, this.variant, o.round ? 'round' : 'sq'), 0, 0, 3);
      const fs = (o.size || (o.big ? 23 : 20)) * u * d.mk.fonts.legendScale, m = seat.m;
      const split = o.single ? 1 : 0.62;
      this.fs = fs; this.availW = cr.w - seat.clear; this.availH = (cr.h - m * 2) * split - 2;
      this.fn = d.legend(cap, m, m - 1, cr.w - m * 2, (cr.h - m * 2) * split, '', { size: fs });
      if (!o.single) {
        const sy = m + (cr.h - m * 2) * split, sh = (cr.h - m * 2) * (1 - split);
        this.wfs = fs * 0.82; this.wordW = cr.w - m * 2 - 4;
        this.word = d.legend(cap, m, sy, cr.w - m * 2, sh, '', { size: this.wfs, cls: seat.word });
        const bw = Math.min(cr.w - m * 2 - 10, 46 * u), bh = Math.max(6, sh * 0.34);
        this.bar = box(E('div', 'stbar', cap), (cr.w - bw) / 2, sy + (sh - bh) / 2, bw, bh);
        this.barLamp = d.lamp({}).bind(this.bar);
        this.wordSpill = this.word.lamp.spill = d.spill(cr.x + cr.w / 2, cr.y + cr.h * 0.8, 46 * u, 0.5, 7);
      }
      this.cx = cr.x + cr.w / 2; this.cy = cr.y + cr.h / 2;
      d.keys.push(this);
      this.level();
    }
    // A fresh element to bind this key's press to; the one before it is gone, with
    // whatever was bound to it.
    hit() {
      this.unhit();
      const h = this.hitEl = hit(this.el), el = this.el;
      h.addEventListener('pointerdown', () => el.classList.add('down'));
      for (const t of ['pointerup', 'pointercancel', 'pointerleave']) h.addEventListener(t, () => el.classList.remove('down'));
      return h;
    }
    unhit() { if (this.hitEl) { this.hitEl.remove(); this.hitEl = null; } this.el.classList.remove('down'); }
    // a replacement cap: the same key in another material
    cap(variant) { if (variant === this.variant) return; this.variant = variant; this.sprEl.style.backgroundImage = 'url(' + capSprite(this.d, this.cr.w, this.cr.h, variant, this.o.round ? 'round' : 'sq').url + ')'; }
    // the function legend's backlight: dim engraving, readable, or called up
    level() {
      if (this.swap) return;
      const on = !this.word && this.want[0] === 'on';
      const b = this.dis || !this.def ? 0 : on ? 1 : Math.min(1, 0.42 * this.emph);
      this.fn.lamp.set(this.refuseT ? 0 : b * this.d.back);
    }
    // relegend: the light goes down, the legend changes in the dark, the light comes back.
    // def: { label, variant } or null for a blank key. Nothing is bound while it changes.
    set(def) {
      def = def && def.label ? def : null;
      this.unhit(); this.next = def;
      if (!this.def && !this.swap) { this.apply(); return; }
      if (this.swap) return;
      this.swap = 1; this.fn.lamp.set(0); if (this.word) { this.word.lamp.set(0); this.barLamp.set(0); }
      this.d.swaps.push(this); this.d.wake();
    }
    // the panel's clock calls this until the light is out and the legend has changed
    swapStep() { if (!this.swap) return true; if (this.fn.lamp.level > 0.03) return false; this.apply(); return true; }
    apply() {
      const def = this.next; this.def = def; this.swap = 0; this.st = ''; this.dis = false;
      // a long legend is set on more lines and smaller, never cut
      const f = def ? this.d.wrap(def.label, def.size || this.fs, this.availW, this.availH, 3) : { text: '', size: this.fs };
      this.fn.text(f.text); this.fn.size(f.size);
      this.cap((def && def.variant) || this.o.variant || 1);
      this.paint();
      if (this.onLegend) this.onLegend(def);
    }
    // off | asked | on | assumed | note | dis.  on: the game says so. assumed: the deck's own
    // count of presses says so. note: a quiet word (not bound, not known).
    state(st, word, color) { this.want = [st, word || '', color || '']; if (!this.swap) this.paint(); }
    paint() {
      const st = this.want[0], word = this.want[1], color = this.want[2] || 'white';
      const key = st + '|' + word + '|' + color; if (key === this.st) return; this.st = key;
      this.dis = st === 'dis'; this.el.classList.toggle('dis', this.dis);
      if (!this.word) { this.fn.lamp.setColor(st === 'on' ? color : 'white'); this.level(); return; }
      this.level();
      this.word.lamp.setColor(color); this.word.el.style.setProperty('--c', 'var(--l-' + color + ')'); this.bar.style.setProperty('--c', 'var(--l-' + color + ')');
      const lit = st === 'on' || st === 'note';
      this.word.text(lit ? word : ''); if (lit) this.word.size(this.d.fitSize(word, this.wfs, this.wordW));
      this.bar.classList.toggle('dash', st === 'assumed');
      this.word.lamp.set(st === 'on' ? 1 : st === 'note' ? 0.5 : 0); this.barLamp.set(st === 'asked' || st === 'assumed' ? 0.9 : 0);
    }
    setEmph(e) { if (e !== this.emph) { this.emph = e; this.level(); } }
    // a press the PC didn't take: a quick double dim
    refuse() { this.refuseT = 1; this.level(); this.d.clock(90, () => { this.refuseT = 0; this.level(); }); this.d.clock(180, () => { this.refuseT = 1; this.level(); }); this.d.clock(270, () => { this.refuseT = 0; this.level(); }); }
  }

  // ---------- sliders, levers and faders ----------
  class Slider {
    // o: {x,y,len,vert,n,knob (sprite),value,onStep,onRelease,held,hitW,sh}
    // onStep(dir, v) is asked before each step and may answer false: the step is not taken.
    // held: the control sends a press per step, so its knob stays by the step it holds.
    constructor(d, layer, o) {
      this.d = d; this.o = o; this.n = o.n; this.v = o.value || 0; this.pos = this.tpos = this.v / (o.n - 1); this.dragging = false; this.live = true;
      const kw = o.knob.w, kh = o.knob.h, hitW = Math.max(o.hitW || 0, 44);
      const el = this.el = E('div', 'slider', layer);
      if (o.vert) box(el, o.x - hitW / 2, o.y - kh / 2, hitW, o.len + kh); else box(el, o.x - kw / 2, o.y - hitW / 2, o.len + kw, hitW);
      el.style.touchAction = 'none'; el.style.cursor = 'grab'; el.dataset.drag = o.vert ? 'y' : 'x';
      this.knob = E('div', 'abs', el); box(this.knob, o.vert ? (hitW - kw) / 2 : 0, o.vert ? 0 : (hitW - kh) / 2, kw, kh);
      d.spr(this.knob, o.knob, 0, 0, o.sh === undefined ? 7 : o.sh);
      let grab = 0;
      const at = e => { const p = local(el, e); return o.vert ? (p.y - kh / 2) / o.len : (p.x - kw / 2) / o.len; };
      drag(d, el, {
        down: e => { if (!this.live) return; this.dragging = true; const p = at(e); grab = Math.abs(p - this.pos) * o.len < (o.vert ? kh : kw) * 0.6 ? p - this.pos : 0; this.move(p - grab); },
        move: e => { if (this.dragging) this.move(at(e) - grab); },
        up: () => { if (!this.dragging) return; this.dragging = false; this.tpos = this.v / (this.n - 1); d.wake(); if (o.onRelease) o.onRelease(this.v); },
      });
      d.tickers.push(dt => this.tick(dt));
      this.place();
    }
    move(p) {
      p = clamp(p, 0, 1);
      const nv = Math.round(p * (this.n - 1));
      // the answer may move the knob itself (a lever that follows what it sent), so the step is set, not added
      while (nv !== this.v) { const dir = nv > this.v ? 1 : -1, to = this.v + dir; if (this.o.onStep && this.o.onStep(dir, to) === false) break; this.v = to; }
      if (this.o.held) { const c = this.v / (this.n - 1), k = 0.5 / (this.n - 1); p = clamp(p, c - k, c + k); }
      this.pos = this.tpos = p; this.place();
    }
    set(v) { this.v = v; if (!this.dragging) { this.tpos = v / (this.n - 1); if (this.pos !== this.tpos) this.d.wake(); } }
    tick(dt) {
      if (this.pos === this.tpos) return false;
      this.pos = this.d.calm ? this.tpos : this.pos + (this.tpos - this.pos) * (1 - Math.exp(-dt / 38));
      if (Math.abs(this.tpos - this.pos) < 0.0015) this.pos = this.tpos;
      this.place(); return this.pos !== this.tpos;
    }
    place() { const t = this.pos * this.o.len; this.knob.style.transform = this.o.vert ? 'translateY(' + t.toFixed(2) + 'px)' : 'translateX(' + t.toFixed(2) + 'px)'; }
  }

  // ---------- the eyebrow ----------
  // A dead-front window: black glass until its lamp is on.
  function annWindow(d, layer, x, y, w, h, text, color) {
    const u = d.u, drake = d.mk.id === 'drake';
    // the window's corner, its legend's full size and what the letters keep clear of
    const look = kit(d, 'ann') || (drake ? { rad: 2, size: 22, clear: 10 } : { rad: h / 2, size: 19, clear: 20 });
    window_(d, x, y, w, h, look.rad);
    const el = box(E('div', 'ann', layer), x, y, w, h); el.style.borderRadius = look.rad + 'px';
    const glow = box(E('div', 'glow', el), 0, 0, w, h); glow.style.setProperty('--c', 'var(--l-' + color + ')');
    const lamp = d.lamp({ color, spill: d.spill(x + w / 2, y + h / 2, 70 * u, 1.0, 10) }).bind(glow); lamp.full = true;      // in high contrast a window is on or off
    const f = d.wrap(text || ' ', look.size * u, w - look.clear, h - 10, 2);
    const lg = d.legend(el, 0, 0, w, h, text ? f.text : '', { size: f.size, color, lamp });
    const A = { el, lamp, lg, glow,
      setColor(c) { lamp.setColor(c); el.style.setProperty('--c', 'var(--l-' + c + ')'); glow.style.setProperty('--c', 'var(--l-' + c + ')'); lg.el.style.setProperty('--c', 'var(--l-' + c + ')'); },
      // on: the lamp is lit. assumed: an outline, for what the deck only counts. off: dark.
      show(how, flashes) { if (how === A.how) return; A.how = how; el.classList.toggle('assumed', how === 'assumed'); lamp.set(how === 'off' ? 0 : 1, how === 'on' ? flashes : 0); } };
    return A;
  }
  function eyebrow(d) {
    const L = d.L, eb = L.eb, F = d.F, u = d.u, drake = d.mk.id === 'drake', layer = d.layers.eyebrow, P = {}, W = d.words, own = kit(d, 'eyebrow');
    // the plate, the master key (its shape, legend size, and the lamp's inset and corner) and the gap between windows
    const look = own || (drake ? { plate: { x: 0, y: 0, w: L.W, h: eb.r.h }, round: false, size: 19, inset: 16, rad: '4px', gap: 4 }
      : { plate: { x: 2, y: 2, w: L.W - 4, h: eb.r.h - 3 }, round: true, size: 16, inset: 18, rad: '50%', gap: 8 });
    plate(d, look.plate, { r: 24 });
    // master caution: the one lamp that asks for your eyes
    const m = eb.master;
    if (own) own.master(d, m);
    else if (drake) hazard(F.paint, g => { g.rect(m.x - 5, m.y - 5, m.w + 10, m.h + 10); g.rect(m.x + 1, m.y + 1, m.w - 2, m.h - 2); }, 7);
    P.master = new Key(d, layer, m, { variant: 4, round: look.round, single: true, size: look.size });
    P.master.set({ label: W.master });
    P.masterGlow = box(E('div', 'glow', P.master.el.firstChild), 4, 4, m.w - look.inset, m.h - look.inset); P.masterGlow.style.borderRadius = look.rad;
    P.masterLamp = d.lamp({ color: 'red', spill: d.spill(m.x + m.w / 2, m.y + m.h / 2, 90 * u, 1.3, 12) }).bind(P.masterGlow, 1.5).bind(P.master.fn.on);
    d.lamps.splice(d.lamps.indexOf(P.master.fn.lamp), 1); P.master.fn.on.style.opacity = 0;
    P.master.fn.lamp = P.masterLamp; P.master.level = function () {};
    P.masterGlow.style.setProperty('--c', 'var(--l-red)'); P.master.fn.el.style.setProperty('--c', 'var(--l-red)');
    // the annunciator windows: what the layout's lamps and the game's readings can light
    const w = eb.win, gap = look.gap, ww = (w.w - gap * (w.n - 1)) / w.n;
    P.ann = {};
    if (drake) F.add(rrect(w.x - 5, w.y - 5, w.w + 10, w.h + 10, 4), { h: -2, bevel: 1.5, mat: M.POCKET });
    for (let i = 0; i < w.n; i++) {
      const a = d.spec.ann[i] || null;
      const A = annWindow(d, layer, w.x + i * (ww + gap), w.y, ww, w.h, a ? a.text : '', a ? a.color : 'amber');
      if (a) P.ann[a.id] = A;
    }
    // the two connections, each in its own window
    P.link = annWindow(d, layer, eb.link.x, eb.link.y, eb.link.w, eb.link.h, W.pc, 'green');
    P.game = annWindow(d, layer, eb.game.x, eb.game.y, eb.game.w, eb.game.h, W.game, 'green');
    // two keys that are the deck's own, in steel so they are not taken for the ship's
    P.set = new Key(d, layer, eb.set, { single: true, variant: 2, size: 17 }); P.set.set({ label: W.setup });
    P.full = new Key(d, layer, eb.full, { single: true, variant: 2, size: 17 }); P.full.set({ label: W.full });
    // the panel light dimmer
    const dm = eb.dim, ty = dm.y + dm.h * 0.66, x0 = dm.x + 14, len = dm.w - 28;
    if (own) own.dimmer(d, dm, x0, ty, len);
    else if (drake) { F.add(rrect(x0 - 8, ty - 5, len + 16, 10, 3), { h: -6, bevel: 1.5, mat: M.SLOT }); stencil(d, F.paint, W.pnl, dm.x + dm.w / 2, dm.y + 18, 12, 'center'); }
    else { const sh = rrect(x0 - 7, ty - 3.5, len + 14, 7, 3.5); F.add(grow(sh, 2), { h: 1.2, bevel: 1.1, profile: 'round', mat: M.BEZEL }); F.add(sh, { h: -4, bevel: 1, mat: M.SLOT });
      const g = F.paint; g.save(); g.font = '600 9.5px "Cinzel"'; try { g.letterSpacing = '2px'; } catch (e) { /* no letter spacing on this canvas */ } g.textAlign = 'center'; g.fillStyle = '#7d5f25'; g.fillText(W.pnl, dm.x + dm.w / 2 + 1, dm.y + 19); g.restore(); }
    const knob = d.sprite('dimknob', 20, 30, 6, (F2, x, y, kw, kh) => {
      if (own) own.dimKnob(d, F2, x, y, kw, kh);
      else if (drake) F2.add(rrect(x, y, kw, kh, 3), { h: 9, bevel: 4, profile: 'round', mat: M.CAP2, solid: 1, mod: (px) => 0.7 * Math.cos((px - x) * 1.6) });
      else F2.add(rrect(x, y, kw, kh, 10), { h: 9, bevel: 7, profile: 'round', mat: M.KNOB, solid: 1 });
    });
    P.dim = new Slider(d, layer, { x: x0, y: ty, len, n: 9, value: d.spec.dim, knob, sh: 5, onStep: (dir, v) => { d.act({ type: 'dim', v }); } });
    return P;
  }

  // ---------- lenses and their bezel keys ----------
  function lensHousing(d, r, kind) {
    const F = d.F, u = d.u, drake = d.mk.id === 'drake', layer = d.layers.instruments, own = kit(d, 'lens');
    // the glass (g), the element behind it, the size its faces are drawn at (vw, vh: the faces
    // are drawn at the tablet's size and scaled to whatever glass they are behind), and how
    // much of the lens's light reaches its frame
    let g, el, vw, vh, gain = drake ? 0.5 : 0.16;
    const T = layout(), tr = kind === 'center' ? T.lensC : T.lensL;
    if (own) ({ g, el, vw, vh, gain } = own(d, r, kind, tr));
    else if (drake) {
      const fw = 13 * u, c = 15 * u;
      F.add(minus(cutrect(r.x + 3, r.y + 3, r.w - 6, r.h - 6, c), cutrect(r.x + 3 + fw, r.y + 3 + fw, r.w - 6 - fw * 2, r.h - 6 - fw * 2, c * 0.6)), { h: 6, bevel: 3, mat: M.BEZEL });
      g = { x: r.x + 3 + fw, y: r.y + 3 + fw, w: r.w - 6 - fw * 2, h: r.h - 6 - fw * 2 };
      F.add(cutrect(g.x, g.y, g.w, g.h, c * 0.6), { h: -3, bevel: 2, mat: M.FACE });
      const bi = fw / 2 + 3, xs = kind === 'center' ? [r.x + c + 6, r.x + r.w / 2, r.x + r.w - c - 6] : [r.x + c + 6, r.x + r.w - c - 6];
      for (const bx of xs) { bolt(d, bx, r.y + bi); bolt(d, bx, r.y + r.h - bi); }
      el = box(E('div', 'lens rect', layer), g.x, g.y, g.w, g.h);
      const k = c * 0.6; el.style.clipPath = 'polygon(' + k + 'px 0,calc(100% - ' + k + 'px) 0,100% ' + k + 'px,100% calc(100% - ' + k + 'px),calc(100% - ' + k + 'px) 100%,' + k + 'px 100%,0 calc(100% - ' + k + 'px),0 ' + k + 'px)';
      g.round = false; vw = tr.w - 32; vh = tr.h - 32;
    } else {
      const cx = r.x + r.w / 2, cy = r.y + r.h / 2, Ro = Math.min(r.w, r.h) / 2 - 3, bw = (kind === 'center' ? 15 : 12) * u;
      F.add(circle(cx, cy, Ro + 4), { h: -1.6, bevel: 5, profile: 'smooth' });
      F.add(minus(circle(cx, cy, Ro), circle(cx, cy, Ro - bw)), { h: 6.5, bevel: bw * 0.45, profile: 'round', mat: M.BEZEL,
        mod: (px, py, dd) => { const rr = Math.hypot(px - cx, py - cy); return rr > Ro - bw * 0.42 ? 0.55 * Math.cos(Math.atan2(py - cy, px - cx) * Math.round(Ro * 0.9)) : 0; } });
      F.add(circle(cx, cy, Ro - bw), { h: -3, bevel: 1.5, mat: M.FACE });
      const ri = Ro - bw - 1;
      g = { x: cx - ri, y: cy - ri, w: ri * 2, h: ri * 2, round: true };
      el = box(E('div', 'lens round', layer), g.x, g.y, g.w, g.h); el.style.borderRadius = '50%';
      vw = vh = (Math.min(tr.w, tr.h) / 2 - 3 - (kind === 'center' ? 15 : 12) - 1) * 2;
    }
    el.style.background = 'var(--f-bg)';
    const svg = DFX.DECK.S('svg', { viewBox: '0 0 ' + vw.toFixed(1) + ' ' + vh.toFixed(1), preserveAspectRatio: 'xMidYMid meet' }, el);
    const glass = E('div', 'glass', el);
    // the lens throws a little of its own light on its bezel
    const lamp = d.lamp({ color: 'white', spill: d.spill(g.x + g.w / 2, g.y + g.h / 2, g.w * 0.62, gain, 26) });
    return { el, svg, glass, g, r, lamp, kind };
  }
  function bezelKeys(d, kr, lr, side) {
    const F = d.F, u = d.u, drake = d.mk.id === 'drake', layer = d.layers.instruments, keys = [], own = kit(d, 'bezelKeys');
    // a kit says where its three keys go ([place, options] each); the keys are made here
    if (own) for (const [r, o] of own(d, kr, lr, side)) keys.push(new Key(d, layer, r, o));
    else if (drake) {
      const gap = 6, kh = (kr.h - 10 - gap * 2) / 3;
      for (let i = 0; i < 3; i++) {
        const r = { x: kr.x + 4, y: kr.y + 5 + i * (kh + gap), w: kr.w - 8, h: kh };
        // a groove ties each key to its lens
        const yy = r.y + r.h / 2, xa = side < 0 ? r.x + r.w : lr.x + lr.w - 4, xb = side < 0 ? lr.x + 6 : r.x;
        F.add(line(xa, yy, xb, yy, 3), { h: -1.6, bevel: 1, mat: M.SLOT });
        keys.push(new Key(d, layer, r, { variant: i === 1 && side > 0 ? 2 : 1, size: 19 }));
      }
    } else {
      // Origin sets its keys on the arc of the dial
      const cx = lr.x + lr.w / 2, cy = lr.y + lr.h / 2, Ro = Math.min(lr.w, lr.h) / 2 - 3, kw = Math.min(kr.w - 4, 80 * u), kh = Math.min(76 * u, (kr.h - 20) / 3);
      const rad = Ro + kw / 2 + 5 * u;
      for (let i = 0; i < 3; i++) {
        const a = (i - 1) * Math.asin(Math.min(0.96, (kh + 9 * u) / rad)), kx = cx + side * rad * Math.cos(a), ky = cy + rad * Math.sin(a);
        keys.push(new Key(d, layer, { x: Math.max(1, Math.min(d.L.W - kw - 1, kx - kw / 2)), y: ky - kh / 2, w: kw, h: kh }, { size: 18 }));
      }
    }
    return keys;
  }
  function instruments(d) {
    const L = d.L, drake = d.mk.id === 'drake', P = {}, own = kit(d, 'instruments');
    if (own) own(d);
    else if (drake) {
      plate(d, { x: L.keysL.x - 6, y: L.lensL.y - 4, w: L.lensL.x + L.lensL.w - L.keysL.x + 9, h: L.lensL.h + 8 }, { bolts: false });
      plate(d, { x: L.lensC.x - 3, y: L.lensC.y - 4, w: L.lensC.w + 6, h: L.lensC.h + 8 }, { bolts: false });
      plate(d, { x: L.lensR.x - 3, y: L.lensR.y - 4, w: L.keysR.x + L.keysR.w - L.lensR.x + 9, h: L.lensR.h + 8 }, { bolts: false });
    }
    P.L = lensHousing(d, L.lensL, 'outer'); P.C = lensHousing(d, L.lensC, 'center'); P.R = lensHousing(d, L.lensR, 'outer');
    P.keysL = bezelKeys(d, L.keysL, L.lensL, -1); P.keysR = bezelKeys(d, L.keysR, L.lensR, 1);
    return P;
  }


  // ---------- the gear lever ----------
  function gear(d) {
    const r = d.L.gear, F = d.F, u = d.u, drake = d.mk.id === 'drake', layer = d.layers.pedestal, P = {}, W = d.words, own = kit(d, 'gear');
    // the gear lamp's size and corner
    const look = own || (drake ? { lw: 56, lh: 28, rad: '2px' } : { lw: 30, lh: 30, rad: '50%' });
    plate(d, r, { title: W.gearT });
    const cx = r.x + r.w / 2, y0 = r.y + 62 * u, len = r.h - 228 * u;
    let knob;
    if (own) knob = own.lever(d, cx, y0, len);
    else if (drake) {
      const sw = 26 * u;
      hazard(F.paint, g => { g.rect(cx - sw / 2 - 11, y0 - 30 * u, sw + 22, len + 60 * u); g.rect(cx - sw / 2 - 2, y0 - 22 * u, sw + 4, len + 44 * u); }, 8);
      F.add(rrect(cx - sw / 2, y0 - 20 * u, sw, len + 40 * u, 4), { h: -10, bevel: 2, mat: M.SLOT });
      // the gate: a notch at each end
      F.add(rrect(cx - sw / 2 - 6, y0 - 12 * u, sw + 12, 24 * u, 3), { h: -6, bevel: 2, mat: M.SLOT });
      F.add(rrect(cx - sw / 2 - 6, y0 + len - 12 * u, sw + 12, 24 * u, 3), { h: -6, bevel: 2, mat: M.SLOT });
      knob = d.sprite('gearknob', 78 * u, 54 * u, 8, (F2, x, y, w, h) => {
        // a wheel, seen edge on: the shape every hand knows for gear
        F2.add(rrect(x, y, w, h, 15 * u), { h: 13, bevel: 12 * u, profile: 'round', mat: M.RUBBER, solid: 1, mod: (px) => 1.1 * Math.max(0, Math.cos((px - x) * 0.62 / u)) });
        F2.add(rrect(x + w * 0.3, y - 2, w * 0.4, h + 4, 2), { h: 0, mat: M.ACCENT });
        F2.add(circle(x + w / 2, y + h / 2, h * 0.24), { h: 2.5, bevel: 2.5, profile: 'round', mat: M.STEEL });
        F2.add(ngon(x + w / 2, y + h / 2, h * 0.11, 6, 0.4), { h: -1.6, bevel: 1, mat: M.SLOT });
      });
    } else {
      const sw = 12 * u, sh = rrect(cx - sw / 2, y0 - 18 * u, sw, len + 36 * u, sw / 2);
      F.add(grow(sh, 3), { h: 1.6, bevel: 1.5, profile: 'round', mat: M.BEZEL });
      F.add(sh, { h: -7, bevel: 1.4, mat: M.SLOT });
      knob = d.sprite('gearknob', 56 * u, 56 * u, 8, (F2, x, y, w, h) => {
        F2.add(circle(x + w / 2, y + h / 2, 9 * u), { h: 6, bevel: 5, profile: 'round', mat: M.STEEL, solid: 1 });
        F2.add(circle(x + w / 2, y + h / 2, w / 2), { h: 15, dome: w / 2, mat: M.KNOB, solid: 1 });
        F2.add(outline(circle(x + w / 2, y + h / 2, w / 2 - 9 * u), 1.6), { h: 0.5, bevel: 0.8, mat: M.INLAY });
      });
    }
    // 0 is up, 1 is down. One pull is one press.
    P.lever = new Slider(d, layer, { x: cx, y: y0, len, vert: true, n: 2, value: 0, knob, hitW: r.w - 10, sh: 9, held: true, onStep: dir => d.act({ type: 'gear', dir }) });
    // one lamp for the gear, because the game says one thing about it: dark is up, striped
    // is moving, lit is down, an outline is down by the deck's own count
    const lw = look.lw * u, lh = look.lh * u, x = cx, y = r.y + r.h - 84 * u;
    if (own) own.lamp(d, x, y, lw, lh);
    else if (drake) window_(d, x - lw / 2, y - lh / 2, lw, lh, 2);
    else { F.add(circle(x, y, lw / 2 + 3), { h: 1.6, bevel: 1.5, profile: 'round', mat: M.BEZEL }); F.add(circle(x, y, lw / 2), { h: -2, bevel: 1, mat: M.JEWEL }); F.add(circle(x, y, lw / 2), { h: 3, dome: lw / 2 }); }
    const el = box(E('div', 'abs', layer), x - lw / 2, y - lh / 2, lw, lh); el.style.borderRadius = look.rad; el.style.overflow = 'hidden';
    const glow = box(E('div', 'glow df-gear-on', el), 0, 0, lw, lh);
    const tr = box(E('div', 'abs df-gear-moving', el), 0, 0, lw, lh); tr.style.opacity = 0;
    const hol = box(E('div', 'abs df-gear-counted', el), 2, 2, lw - 4, lh - 4); hol.style.borderRadius = look.rad; hol.style.opacity = 0;
    P.lamp = { on: d.lamp({ color: 'green', spill: d.spill(x, y, 40 * u, 0.6, 6) }).bind(glow), tr: d.lamp({ color: 'amber', spill: d.spill(x, y, 34 * u, 0.3, 6) }).bind(tr), hol: d.lamp({}).bind(hol) };
    let ph = 0; d.tickers.push(dt => { if (d.calm || P.lamp.tr.level <= 0.01) return false; ph = (ph + dt * 0.02) % 14.14; tr.style.backgroundPosition = ph.toFixed(1) + 'px 0'; return true; });
    if (drake) window_(d, r.x + 14, r.y + r.h - 40 * u, r.w - 28, 26 * u, 2); else window_(d, r.x + 16, r.y + r.h - 40 * u, r.w - 32, 24 * u);
    P.word = d.legend(layer, r.x + 14, r.y + r.h - 40 * u, r.w - 28, 26 * u, '', { size: 17 * u * d.mk.fonts.legendScale });
    P.wordW = r.w - 38;
    return P;
  }

  // ---------- the power quadrant ----------
  // Three levers, each with a bar switch above it. d.spec.power says what each one is
  // ({ name, color, n }), or nothing where the layout has no such control: that lever stays dark.
  function power(d) {
    const r = d.L.power, F = d.F, u = d.u, drake = d.mk.id === 'drake', layer = d.layers.pedestal, P = { lev: [], sw: [], lg: [] }, W = d.words, own = kit(d, 'power');
    // where the lit index sits on a lever's knob, in parts of the knob: left, top, width, height
    const look = own || { index: drake ? [0.24, 0.44, 0.52, 0.12] : [0.26, 0.455, 0.48, 0.09] };
    plate(d, r, { title: W.pwrT, mat: M.PLATE2 });
    const cw = (r.w - 16) / 3, y0 = r.y + 104 * u, len = r.h - 104 * u - 78 * u;
    const knob = (id, col) => d.sprite('pk' + id, Math.min(72 * u, cw - 10), 42 * u, 8, (F2, x, y, w, h) => {
      if (own) own.knob(d, F2, x, y, w, h, col);
      else if (drake) {
        // a T bar, ribbed for a gloved thumb, with a slot of its subsystem's color
        F2.add(rrect(x, y, w, h, 5), { h: 13, bevel: 6, profile: 'round', mat: M.CAP2, solid: 1, mod: (px, py) => 0.9 * Math.cos((py - y) * 1.25 / u) });
        F2.add(rrect(x + w * 0.2, y + h * 0.36, w * 0.6, h * 0.28, 2), { h: -2, bevel: 1.2, mat: M.GLASS });
        if (col) { F2.paint.fillStyle = col; F2.paint.fillRect(4, h * 0.36, w * 0.12, h * 0.28); F2.paint.fillRect(w - 4 - w * 0.12, h * 0.36, w * 0.12, h * 0.28); }
      } else {
        F2.add(rrect(x, y, w, h, h / 2), { h: 12, bevel: h * 0.42, profile: 'round', mat: M.KNOB, solid: 1 });
        F2.add(rrect(x + w * 0.22, y + h * 0.44, w * 0.56, h * 0.12, 2), { h: -1.2, bevel: 0.8, mat: M.GLASS });
        F2.add(circle(x + w * 0.11, y + h / 2, 2.6), { h: 0.3, mat: M.INLAY }); F2.add(circle(x + w * 0.89, y + h / 2, 2.6), { h: 0.3, mat: M.INLAY });
      }
    });
    for (let i = 0; i < 3; i++) {
      const sp = d.spec.power[i] || null, N = sp ? sp.n : 11, mid = (N - 1) / 2, cx = r.x + 8 + cw * (i + 0.5);
      // the travel: a slot with a notch at every detent
      if (own) own.travel(d, cx, y0, len, N, mid);
      else if (drake) {
        const sw = 20 * u; F.add(rrect(cx - sw / 2, y0 - 22 * u, sw, len + 44 * u, 3), { h: -9, bevel: 2, mat: M.SLOT });
        for (let k = 0; k < N; k++) { const yy = y0 + len * k / (N - 1); F.paint.fillStyle = k === mid ? 'rgba(210,196,160,.9)' : 'rgba(190,178,150,.5)'; F.paint.fillRect(cx - sw / 2 - (k === mid ? 17 : 14) * u, yy - 1, (k === mid ? 12 : 9) * u, 2); F.paint.fillRect(cx + sw / 2 + 5 * u, yy - 1, (k === mid ? 12 : 9) * u, 2); }
      } else {
        const sw = 9 * u, sh = rrect(cx - sw / 2, y0 - 20 * u, sw, len + 40 * u, sw / 2); F.add(grow(sh, 2.4), { h: 1.4, bevel: 1.2, profile: 'round', mat: M.BEZEL }); F.add(sh, { h: -6, bevel: 1.2, mat: M.SLOT });
        F.engrave(g => { for (let k = 0; k < N; k++) { const yy = y0 + len * k / (N - 1); g.fillRect(cx - 22 * u, yy - 0.6, (k === mid ? 12 : 8) * u, 1.2); g.fillRect(cx + (k === mid ? 10 : 14) * u, yy - 0.6, (k === mid ? 12 : 8) * u, 1.2); } }, 0.5, M.INLAY);
      }
      // the index on the knob, lit while the lever is in use. Up on the panel is more.
      const kn = knob(i, sp ? d.mk.lit[sp.color] : null);
      const sl = new Slider(d, layer, { x: cx, y: y0, len, vert: true, n: N, value: mid, knob: kn, hitW: cw - 4, sh: 8, held: true,
        onStep: dir => d.act({ type: 'power', i, dir: -dir }), onRelease: () => { d.act({ type: 'release', part: 'power', i }); } });
      const ix = box(E('div', 'abs df-index', sl.knob), kn.w * look.index[0], kn.h * look.index[1], kn.w * look.index[2], kn.h * look.index[3]);
      sl.ix = d.lamp({}).bind(ix); sl.N = N; sl.live = !!sp;
      P.lev.push(sl);
      // the name, in its own window
      const wy = r.y + r.h - 46 * u, ww = cw - 14;
      window_(d, cx - ww / 2, wy, ww, 30 * u, drake ? 2 : undefined);
      const f = d.wrap(sp ? sp.name : ' ', 20 * u * d.mk.fonts.legendScale, ww - 8, 26 * u, 2);
      P.lg.push(d.legend(layer, cx - ww / 2, wy, ww, 30 * u, sp ? f.text : '', { size: f.size, color: sp ? sp.color : 'white' }));
      // a bar switch above each lever: the subsystem's power, on or off
      const by = r.y + 30 * u, bw = Math.min(cw - 16, 62 * u), bh = 34 * u;
      const bk = d.sprite('bar', bw * 0.5, bh - 8, 5, (F2, x, y, w, h) => {
        if (own) own.bar(d, F2, x, y, w, h);
        else if (drake) F2.add(rrect(x, y, w, h, 2.5), { h: 8, bevel: 3, profile: 'round', mat: M.CAP, solid: 1, mod: (px) => 0.6 * Math.cos((px - x) * 1.7 / u) });
        else F2.add(rrect(x, y, w, h, h / 2), { h: 7, bevel: h * 0.4, profile: 'round', mat: M.ACCENT, solid: 1 });
      });
      if (own) own.barWell(d, cx, by, bw, bh);
      else if (drake) F.add(rrect(cx - bw / 2, by, bw, bh, 3), { h: -6, bevel: 1.6, mat: M.SLOT });
      else { const sh = rrect(cx - bw / 2, by, bw, bh, bh / 2); F.add(grow(sh, 2.2), { h: 1.4, bevel: 1.2, profile: 'round', mat: M.BEZEL }); F.add(sh, { h: -5, bevel: 1.2, mat: M.GLASS }); }
      // the touch area is taller than the switch, down to the top of the lever's travel
      const sel = box(E('div', 'abs', layer), cx - cw / 2 + 2, by - 6, cw - 4, 46 * u);
      const lampEl = box(E('div', 'abs df-swlamp', sel), (cw - 4 - bw) / 2 + 7, 6 + bh / 2 - 4, bw * 0.3, 8);
      const kEl = E('div', 'abs', sel); box(kEl, (cw - 4 - bw) / 2 + 4, 10, bk.w, bk.h); d.spr(kEl, bk, 0, 0, 3);
      const S2 = { host: sel, t: 0, pos: 0, how: '', lamp: d.lamp({ color: 'green', spill: d.spill(cx - bw * 0.22, by + bh / 2, 22 * u, 0.4, 5) }).bind(lampEl),
        // on | assumed | off | unknown: where the bar sits and what its lamp says
        set(how) { if (how === S2.how) return; S2.how = how; S2.t = how === 'on' || how === 'assumed' ? 1 : how === 'unknown' ? 0.5 : 0; lampEl.classList.toggle('hollow', how === 'assumed'); S2.lamp.set(how === 'on' || how === 'assumed' ? 1 : 0); d.wake(); } };
      d.tickers.push(dt => { if (S2.pos === S2.t && S2.init) return false; S2.init = 1; S2.pos = d.calm ? S2.t : S2.pos + (S2.t - S2.pos) * (1 - Math.exp(-dt / 30)); if (Math.abs(S2.t - S2.pos) < 0.01) S2.pos = S2.t; kEl.style.transform = 'translateX(' + (S2.pos * (bw - bk.w - 8)).toFixed(1) + 'px)'; return S2.pos !== S2.t; });
      P.sw.push(S2);
    }
    return P;
  }

  // ---------- the panel bus: the hinge of the system ----------
  // A row of breakers, one per panel of the layout. One is up: that panel's buttons are on the
  // key bank. A layout with more panels than breakers gets a selector under the row that
  // puts the next row of panels on the same breakers.
  // A kit brings its whole selector (rsi.js: a row of pushbuttons). Whatever it is, it reports a
  // choice as d.act({ type: 'panel', slot }) and a turn of the bus as d.act({ type: 'bus', page }),
  // and gives back what the breakers give: br, show(names, up), light, and page for more than one bus.
  // Origin's panel bus: a crown turned inside a smoked glass chapter ring. The panels of
  // the bus are engraved around the ring, the one that is up is lit from behind, and the
  // crown's cap steps to the next bus.
  function crown(d, P) {
    const r = d.L.mode, F = d.F, u = d.u, layer = d.layers.pedestal, W = d.words, pages = d.spec.busPages, per = d.spec.busPer;
    const Rg1 = Math.min((r.h - 44 * u) / 2, r.w / 2 - 24), Rg0 = Rg1 - 38 * u, Rk = Rg0 - 8 * u, cx = r.x + r.w / 2, cy = r.y + 26 * u + (r.h - 30 * u) / 2;
    F.add(circle(cx, cy, Rg1 + 3), { h: 1.6, bevel: 1.5, profile: 'round', mat: M.BEZEL });
    F.add(minus(circle(cx, cy, Rg1), circle(cx, cy, Rg0 - 2)), { h: -2.4, bevel: 1, mat: M.GLASS });
    F.add(circle(cx, cy, Rg0), { h: 0.4, bevel: 1.6, profile: 'round', mat: M.BEZEL });
    F.add(circle(cx, cy, Rg0 - 3), { h: -5, bevel: 2, mat: M.SLOT });
    const kn = d.sprite('crown', Rk * 2, Rk * 2, 8, (F2, x, y, w) => {
      const c = x + w / 2, cc = y + w / 2, n = Math.round(Rk * 0.62);
      F2.add(circle(c, cc, Rk), { h: 12, bevel: 9 * u, profile: 'round', mat: M.ACCENT, solid: 1, mod: (px, py) => { const rr = Math.hypot(px - c, py - cc); return rr > Rk * 0.74 ? 1.5 * Math.cos(Math.atan2(py - cc, px - c) * n) : 0; } });
      F2.add(circle(c, cc, Rk * 0.7), { h: -2.5, bevel: 2, profile: 'round' });
      F2.add(circle(c, cc, Rk * 0.66), { h: 3.5, dome: Rk * 0.66, mat: M.KNOB });
      F2.add(outline(circle(c, cc, Rk * 0.4), 1.4), { h: 0.5, bevel: 0.7, mat: M.INLAY });
    });
    const el = box(E('div', 'abs', layer), cx - Rg1, cy - Rg1, Rg1 * 2, Rg1 * 2);
    el.style.borderRadius = '50%'; el.style.cursor = 'grab'; el.style.touchAction = 'none'; el.dataset.drag = 'x';
    el.setAttribute('role', 'group'); el.setAttribute('aria-label', W.busT);
    d.spr(el, kn, Rg1 - Rk, Rg1 - Rk, 8);
    const ptr = box(E('div', 'abs', el), Rg1 - 1, Rg1 - Rk, 2, Rk * 2); ptr.style.pointerEvents = 'none';
    box(E('div', 'abs df-crown-tip', ptr), -3.5, Rk * 0.07, 9, Rk * 0.22);
    const svg = S('svg', { viewBox: '0 0 ' + Rg1 * 2 + ' ' + Rg1 * 2, style: 'position:absolute;left:0;top:0;width:100%;height:100%;pointer-events:none;overflow:visible' }, el);
    const ring = Rg1 - Rg0, rb = (Rg0 + Rg1) / 2 - 5 * u, rm = Rg0 + ring / 2, REST = Math.PI, SPAN = 4.1;   // the words keep to the upper arc, where they read upright
    const defs = S('defs', {}, svg), pid = 'df-ring-' + Math.random().toString(36).slice(2, 7);
    const arc = (rr, b0, b1) => 'M' + [b0, b1].map(b => (Rg1 + rr * Math.sin(b)).toFixed(1) + ' ' + (Rg1 - rr * Math.cos(b)).toFixed(1)).join('A' + rr.toFixed(1) + ' ' + rr.toFixed(1) + ' 0 0 1 ');
    const mg = document.createElement('canvas').getContext('2d'), f = d.mk.fonts;
    for (let i = 0; i < per; i++) {
      const path = S('path', { id: pid + i }, defs);
      // the lamp behind the glass at this position: a lit sector says where the crown points
      const sec = S('path', { fill: 'none', stroke: 'var(--l-white)', 'stroke-width': (ring - 10 * u).toFixed(1), opacity: 0 }, svg); sec.style.filter = 'blur(' + (2.5 * u).toFixed(1) + 'px)';
      const word = fill => { const t = S('text', { fill, style: 'letter-spacing:.07em;font-family:var(--f-legend);font-weight:var(--f-legend-w)' }, svg), tp = S('textPath', { href: '#' + pid + i, startOffset: '50%', 'text-anchor': 'middle' }, t); return { t, tp }; };
      const dim = word('var(--eng-off)'), lit = word('var(--l-white)'); lit.t.style.opacity = 0;
      const spill = d.spill(cx, cy - rm, 34 * u, 0.45, 6);
      // where a word is, for a reader that goes by names (the crown itself takes the touch)
      const at = box(E('div', 'abs', el), 0, 0, ring, ring); at.setAttribute('role', 'button'); at.style.pointerEvents = 'none'; at.hidden = true;
      P.br.push({ name: '', on: false, ang: null, path, sec, dim, lit, spill, at, word: d.lamp({}).bind(lit.t), back: d.lamp({ spill }).bind(sec, 0.22) });
    }
    // The words are set the way a chapter ring is engraved: each gets the arc its letters
    // need, with the same space between words, and the crown has a detent at each.
    const set = names => {
      let fz = 15 * u, wd = [], gapA = 0, tot = 0; const n = names.filter(Boolean).length;
      for (;;) {
        mg.font = f.legendW + ' ' + fz + 'px ' + f.legend; gapA = 14 * u / rb;
        wd = names.map(t => (t ? (mg.measureText(t).width + t.length * 0.07 * fz) / rb : 0));
        tot = wd.reduce((a, b) => a + b, 0) + gapA * Math.max(0, n - 1);
        if (tot <= SPAN || fz <= 9 * u) break; fz -= 0.5;
      }
      let a = -tot / 2;
      P.br.forEach((B, i) => {
        const t = names[i] || ''; B.name = t;
        B.at.hidden = !t; if (t) B.at.setAttribute('aria-label', t);
        if (!t) { B.ang = null; B.dim.tp.textContent = B.lit.tp.textContent = ''; B.sec.setAttribute('d', ''); return; }
        const c = a + wd[i] / 2, h = wd[i] / 2 + gapA * 0.45; a += wd[i] + gapA; B.ang = c;
        B.path.setAttribute('d', arc(rb, c - h, c + h)); B.sec.setAttribute('d', arc(rm, c - h, c + h));
        for (const q of [B.dim, B.lit]) { q.t.setAttribute('font-size', fz.toFixed(1)); q.tp.textContent = t; }
        B.spill.x = (cx + Math.sin(c) * rm) * d.s; B.spill.y = (cy - Math.cos(c) * rm) * d.s;
        B.at.style.left = (Rg1 + Math.sin(c) * rm - ring / 2).toFixed(1) + 'px'; B.at.style.top = (Rg1 - Math.cos(c) * rm - ring / 2).toFixed(1) + 'px';
      });
    };
    const light = () => { for (const B of P.br) { B.word.set(!B.name ? 0 : B.on ? d.back : 0.42 * d.back); B.back.set(B.name && B.on ? 1 : 0); B.at.setAttribute('aria-pressed', B.on ? 'true' : 'false'); } };
    P.show = (names, up) => {
      const change = P.br.some((B, i) => B.name !== (names[i] || ''));
      const put = () => { if (change || !P.shown) set(names); P.shown = 1; P.br.forEach((B, i) => { B.on = i === up; }); P.at = up; light(); d.wake(); };
      if (!change || !P.shown) { put(); return; }
      for (const B of P.br) { B.word.set(0); B.back.set(0); }
      d.clock(140, put);
    };
    P.light = light; P.at = -1;
    if (pages > 1) {
      // in the crown's cap: which bus the ring stands for. Press the cap for the next one.
      P.busLg = d.legend(el, Rg1 - 34 * u, Rg1 - 15 * u, 68 * u, 14 * u, W.bus, { size: 12 * u, cls: 'sm df-cap', fit: 60 * u });
      P.pageLg = d.legend(el, Rg1 - 34 * u, Rg1 - 1 * u, 68 * u, 20 * u, '', { size: 17 * u * f.numScale, cls: 'num df-cap' });
      P.busLg.lamp.set(0); P.pageLg.lamp.set(1);
      P.page = { v: 0, set(v) { this.v = v; } };
    }
    const near = a => { let b = -1; P.br.forEach((B, i) => { if (B.ang !== null && (b < 0 || Math.abs(B.ang - a) < Math.abs(P.br[b].ang - a))) b = i; }); return b; };
    const angAt = e => { const q = local(el, e); return Math.atan2(q.x - Rg1, -(q.y - Rg1)); };
    const go = i => { if (i >= 0 && i !== P.at) d.act({ type: 'panel', slot: i }); };
    let mode = '', moved = false, a0 = 0, from = 0;
    drag(d, el, {
      down: e => { const q = local(el, e), rr = Math.hypot(q.x - Rg1, q.y - Rg1); moved = false; a0 = angAt(e); from = P.at >= 0 && P.br[P.at].ang !== null ? P.br[P.at].ang : REST; mode = rr < Rk * 0.5 ? 'cap' : rr > Rg0 ? 'ring' : 'turn'; },
      move: e => { if (mode !== 'turn') return; let da = angAt(e) - a0; da = Math.atan2(Math.sin(da), Math.cos(da)); if (Math.abs(da) > 0.06) moved = true; if (moved) go(near(from + da)); },
      up: e => { if (e.type !== 'pointerup' || moved) return; if (mode === 'cap') { if (P.page) d.act({ type: 'bus', page: (P.page.v + 1) % pages }); } else go(near(angAt(e))); },
    });
    let ang = REST, init = false;
    d.tickers.push(dt => {
      const B = P.at >= 0 ? P.br[P.at] : null, t = B && B.ang !== null ? B.ang : REST;
      if (ang === t && init) return false; init = true;
      ang = d.calm ? t : ang + (t - ang) * (1 - Math.exp(-dt / 45)); if (Math.abs(t - ang) < 0.002) ang = t;
      ptr.style.transform = 'rotate(' + ang.toFixed(4) + 'rad)';
      return ang !== t;
    });
    return P;
  }

  function bus(d) {
    const r = d.L.mode, lr = d.L.limiter, F = d.F, u = d.u, layer = d.layers.pedestal, P = { br: [] }, W = d.words, pages = d.spec.busPages;
    plate(d, { x: r.x, y: r.y, w: r.w, h: lr.y + lr.h - r.y }, { title: W.busT });
    const own = kit(d, 'bus');
    if (own) return own(d, P);
    if (d.mk.id === 'origin') return crown(d, P);
    const per = d.spec.busPer, pitch = (r.w - 20) / per, top = r.y + 26 * u, lh = 38 * u, foot = pages > 1 ? 60 * u : 14 * u, rh = r.h - 26 * u - foot;
    const bw = Math.min(40 * u, pitch - 10), slotH = rh - lh - 8 * u, kn = d.sprite('brk', bw - 6, slotH * 0.5, 6, (F2, x, y, w, h) => {
      F2.add(rrect(x, y, w, h, 3), { h: 13, bevel: 6, profile: 'round', mat: M.CAP, solid: 1, mod: (px, py) => 0.9 * Math.max(0, Math.cos((py - y) * 0.9 / u)) });
      F2.add(rrect(x + 5, y + h * 0.44, w - 10, h * 0.12, 1), { h: -1.4, bevel: 1, mat: M.GLASS });
    });
    const lw = pitch - 6;
    for (let i = 0; i < per; i++) {
      const cx = r.x + 10 + pitch * (i + 0.5);
      window_(d, cx - lw / 2, top, lw, lh, 2);
      const lg = d.legend(layer, cx - lw / 2, top, lw, lh, '', { size: 17 * u });
      const sy = top + lh + 6 * u;
      F.add(rrect(cx - bw / 2, sy, bw, slotH, 3), { h: -9, bevel: 2, mat: M.SLOT });
      const el = box(E('div', 'abs', layer), cx - pitch / 2, top, pitch, rh); el.style.cursor = 'pointer';
      const k = E('div', 'abs', el); box(k, pitch / 2 - bw / 2 + 3, lh + 6 * u, kn.w, kn.h); d.spr(k, kn, 0, 0, 6);
      const ix = box(E('div', 'abs df-index', k), 6, kn.h * 0.45, kn.w - 12, kn.h * 0.1);
      const B = { lg, k, el, pos: 1, on: false, name: '', ix: d.lamp({ spill: d.spill(cx, sy + slotH * 0.25, 30 * u, 0.35, 8) }).bind(ix), travel: slotH - kn.h };
      P.br.push(B);
      tap(d, el, () => { if (B.name) d.act({ type: 'panel', slot: i }); });
    }
    d.tickers.push(dt => { let busy = false; for (const B of P.br) { const t = B.on ? 0 : 1; if (B.pos === t && B.init) continue; B.init = 1; B.pos = d.calm ? t : B.pos + (t - B.pos) * (1 - Math.exp(-dt / 34)); if (Math.abs(t - B.pos) < 0.004) B.pos = t; B.k.style.transform = 'translateY(' + (B.pos * B.travel).toFixed(1) + 'px)'; if (B.pos !== t) busy = true; } return busy; });
    const light = () => { for (const B of P.br) { B.lg.lamp.set(!B.name ? 0 : B.on ? d.back : 0.42 * d.back); B.ix.set(B.on ? 1 : 0); } };
    // names: the panel titles for the breakers, '' where there is none. up: the
    // breaker that is thrown, or -1. The legends change in the dark.
    P.show = (names, up) => {
      const change = P.br.some((B, i) => B.name !== (names[i] || ''));
      const put = () => { const caps = d.tiers(P.br.map((B, i) => names[i] || ''), 17 * u, lw - 8, lh - 6, 2); P.br.forEach((B, i) => { const n = names[i] || ''; if (n !== B.name || caps[i] !== B.cap) { B.name = n; B.cap = caps[i]; const f = d.wrap(n || ' ', caps[i], lw - 8, lh - 6, 2); B.lg.text(n ? f.text : ''); B.lg.size(f.size); B.el.setAttribute('aria-label', n); } B.on = i === up; }); light(); d.wake(); };
      if (!change || !P.shown) { P.shown = 1; put(); return; }
      for (const B of P.br) { B.lg.lamp.set(0); B.on = false; B.ix.set(0); }
      d.clock(140, put);
    };
    P.light = light;
    if (pages > 1) {
      // the selector: a bar that slides to the bus the breakers stand for
      const hy = r.y + r.h - 50 * u, hw = Math.min(170 * u, r.w * 0.5), hx = r.x + r.w / 2 - hw / 2, hh = 40 * u;
      hazard(F.paint, g => { g.rect(hx - 7, hy - 7, hw + 14, hh + 14); g.rect(hx, hy, hw, hh); }, 6);
      F.add(rrect(hx, hy, hw, hh, 3), { h: -6, bevel: 1.6, mat: M.SLOT });
      const kw = Math.min(hw * 0.46, (hw - 8) / pages);
      const hk = d.sprite('busbar', kw, hh - 8, 5, (F2, x, y, w, h) => { F2.add(rrect(x, y, w, h, 3), { h: 9, bevel: 4, profile: 'round', mat: M.CAP2, solid: 1, mod: (px) => 0.7 * Math.cos((px - x) * 1.5 / u) }); });
      P.page = new Slider(d, layer, { x: hx + 4 + kw / 2, y: hy + hh / 2, len: hw - 8 - kw, n: pages, value: 0, knob: hk, hitW: hh + 8, sh: 4, onStep: (dir, v) => { d.act({ type: 'bus', page: v }); } });
      const ww = Math.min(86 * u, (r.w - hw) / 2 - 16);
      window_(d, hx - ww - 10, hy + 6 * u, ww, 28 * u, 2); window_(d, hx + hw + 10, hy + 6 * u, ww, 28 * u, 2);
      P.busLg = d.legend(layer, hx - ww - 10, hy + 6 * u, ww, 28 * u, W.bus, { size: 19 * u, fit: ww - 8 }); P.busLg.lamp.set(0.42);
      P.pageLg = d.legend(layer, hx + hw + 10, hy + 6 * u, ww, 28 * u, '', { size: 22 * u * d.mk.fonts.numScale, cls: 'num' }); P.pageLg.lamp.set(0.85);
    }
    return P;
  }

  // ---------- the fader ----------
  // A horizontal lever for the layout's fader (the speed range): one press per detent.
  function limiter(d) {
    const r = d.L.limiter, F = d.F, u = d.u, drake = d.mk.id === 'drake', layer = d.layers.pedestal, P = {}, sp = d.spec.fader, own = kit(d, 'limiter');
    const N = sp ? sp.n : 11, mid = (N - 1) / 2;
    const lw = 70 * u, vw = 60 * u, cy = r.y + r.h * 0.52, x0 = r.x + lw + 46 * u, len = r.w - lw - vw - 92 * u;
    if (own) own.travel(d, x0, cy, len, N, mid);
    else if (drake) {
      F.add(rrect(x0 - 20 * u, cy - 9 * u, len + 40 * u, 18 * u, 3), { h: -9, bevel: 2, mat: M.SLOT });
      for (let k = 0; k < N; k++) { const xx = x0 + len * k / (N - 1), big = k === 0 || k === mid || k === N - 1; F.paint.fillStyle = big ? 'rgba(210,196,160,.9)' : 'rgba(190,178,150,.45)'; F.paint.fillRect(xx - 1, cy - 22 * u, 2, (big ? 9 : 6) * u); }
    } else {
      const sh = rrect(x0 - 18 * u, cy - 4.5 * u, len + 36 * u, 9 * u, 4.5 * u); F.add(grow(sh, 2.4), { h: 1.4, bevel: 1.2, profile: 'round', mat: M.BEZEL }); F.add(sh, { h: -6, bevel: 1.2, mat: M.SLOT });
      F.engrave(g => { for (let k = 0; k < N; k++) { const xx = x0 + len * k / (N - 1); g.fillRect(xx - 0.6, cy - 21 * u, 1.2, (k === 0 || k === mid || k === N - 1 ? 10 : 6) * u); } }, 0.5, M.INLAY);
    }
    const kn = d.sprite('limknob', 36 * u, 54 * u, 7, (F2, x, y, w, h) => {
      if (own) own.knob(d, F2, x, y, w, h);
      else if (drake) { F2.add(rrect(x, y, w, h, 4), { h: 11, bevel: 5, profile: 'round', mat: M.CAP2, solid: 1, mod: (px) => 0.8 * Math.cos((px - x) * 1.5 / u) }); F2.add(rrect(x + w * 0.42, y + 6, w * 0.16, h - 12, 1.5), { h: -1.4, bevel: 1, mat: M.GLASS }); }
      else { F2.add(rrect(x, y, w, h, w / 2), { h: 11, bevel: w * 0.42, profile: 'round', mat: M.KNOB, solid: 1 }); F2.add(rrect(x + w * 0.44, y + h * 0.2, w * 0.12, h * 0.6, 2), { h: -1.2, bevel: 0.8, mat: M.GLASS }); }
    });
    P.fader = new Slider(d, layer, { x: x0, y: cy, len, n: N, value: mid, knob: kn, hitW: r.h - 16, sh: 8, held: true,
      onStep: dir => d.act({ type: 'fader', dir }), onRelease: () => { d.act({ type: 'release', part: 'fader' }); } });
    P.fader.live = !!sp; P.fader.N = N;
    const ix = box(E('div', 'abs df-index', P.fader.knob), kn.w * 0.44, 7, kn.w * 0.12, kn.h - 14);
    P.ix = d.lamp({}).bind(ix);
    const wy = cy - 20 * u;
    window_(d, r.x + 14 * u, wy, lw, 40 * u, drake ? 2 : undefined); window_(d, r.x + r.w - vw - 14 * u, wy, vw, 40 * u, drake ? 2 : undefined);
    const f = d.wrap(sp ? sp.name : ' ', 17 * u * d.mk.fonts.legendScale, lw - 8, 34 * u, 2);
    P.lg = d.legend(layer, r.x + 14 * u, wy, lw, 40 * u, sp ? f.text : '', { size: f.size });
    P.val = d.legend(layer, r.x + r.w - vw - 14 * u, wy, vw, 40 * u, '', { size: 27 * u * d.mk.fonts.numScale, cls: 'num' });
    return P;
  }

  // ---------- the key bank ----------
  // Nine keys that take the legends of the panel the bus has selected, nine at a time,
  // and under them two steel keys that turn to the next nine.
  function keys(d) {
    const r = d.L.keys, u = d.u, drake = d.mk.id === 'drake', layer = d.layers.pedestal, P = { keys: [] }, W = d.words;
    plate(d, r, { title: W.keysT });
    const top = r.y + 26 * u, g = 6 * u, x = r.x + 8, w = r.w - 16, nh = 52 * u, ih = r.h - 26 * u - 8 - nh - g, kh = (ih - g * 2) / 3, kw = (w - g * 2) / 3;
    for (let i = 0; i < 9; i++) P.keys.push(new Key(d, layer, { x: x + (i % 3) * (kw + g), y: top + (i / 3 | 0) * (kh + g), w: kw, h: kh }, { size: 19 }));
    const ny = top + ih + g, nw = 72 * u;
    P.prev = new Key(d, layer, { x, y: ny, w: nw, h: nh }, { single: true, variant: 2, size: 15 }); P.prev.set({ label: W.prev });
    P.next = new Key(d, layer, { x: x + w - nw, y: ny, w: nw, h: nh }, { single: true, variant: 2, size: 15 }); P.next.set({ label: W.next });
    const wx = x + nw + g, ww = w - nw * 2 - g * 2, wh = nh - 16 * u;
    window_(d, wx, ny + 8 * u, ww, wh, drake ? 2 : undefined);
    P.page = d.legend(layer, wx, ny + 8 * u, ww, wh, '', { size: 22 * u * d.mk.fonts.numScale, cls: 'num' });
    return P;
  }

  // ---------- the guarded handle and the transmit key ----------
  function guard(d) {
    const r = d.L.guard, F = d.F, u = d.u, drake = d.mk.id === 'drake', layer = d.layers.pedestal, P = { open: false, pos: 0, pull: 0, fired: false }, W = d.words, own = kit(d, 'guard');
    plate(d, r, { title: W.emerT, tx: 18 });
    const xh = 96 * u, gy = r.y + 28 * u, gh = r.h - 28 * u - xh - 16 * u, gx = r.x + 9, gw = r.w - 18;
    if (own) own.well(d, gx, gy, gw, gh);
    else if (drake) { hazard(F.paint, g => { g.rect(gx - 5, gy - 5, gw + 10, gh + 10); g.rect(gx + 2, gy + 2, gw - 4, gh - 4); }, 8); F.add(rrect(gx, gy, gw, gh, 4), { h: -8, bevel: 2, mat: M.SLOT }); }
    else { const sh = rrect(gx, gy, gw, gh, gw / 2); F.add(grow(sh, 3), { h: 1.6, bevel: 1.5, profile: 'round', mat: M.BEZEL }); F.add(sh, { h: -6, bevel: 2, mat: M.SLOT }); }
    // the T: an emergency pull, in every maker
    const tw = gw - 14, th = Math.min(gh * 0.5, 92 * u), travel = gh - th - 26 * u;
    const tee = d.sprite('tee', tw, th, 7, (F2, x, y, w, h) => {
      if (own) { own.tee(d, F2, x, y, w, h); return; }
      const bar = rrect(x, y + h - 26 * u, w, 26 * u, drake ? 6 : 13 * u), stem = rrect(x + w / 2 - 8 * u, y, 16 * u, h - 14 * u, 4);
      F2.add(stem, { h: 7, bevel: 5, profile: 'round', mat: M.STEEL, solid: 1 });
      F2.add(bar, { h: 13, bevel: 8 * u, profile: 'round', mat: drake ? M.ACCENT : M.RED, solid: 1 });
      if (drake) hazard(F2.paint, g => g.rect(0, h - 26 * u, w, 26 * u), 6);
      else F2.add(outline(grow(bar, -5), 1.4), { h: 0.5, bevel: 0.7, mat: M.INLAY });
    });
    // under the cover, on the floor of the well: the one word the handle needs, lit only while the cover is up
    P.pullLg = d.legend(layer, gx, gy + gh - 46 * u, gw, 30 * u, W.pull, { size: (drake ? 22 : 18) * u * (drake ? 1 : d.mk.fonts.legendScale), fit: gw - 16, color: 'red' });
    P.pullLg.lamp.spill = d.spill(gx + gw / 2, gy + gh - 31 * u, 40 * u, 0.6, 6);
    const tEl = box(E('div', 'abs', layer), gx + 7, gy + 12 * u, tw, th + travel); tEl.style.cursor = 'grab';
    const tK = E('div', 'abs', tEl); box(tK, 0, 0, tw, th); d.spr(tK, tee, 0, 0, 9);
    let py0 = 0;
    tEl.dataset.drag = 'y';
    drag(d, tEl, { down: e => { py0 = local(tEl, e).y - P.pull * travel; },
      move: e => { if (!P.open) return; d.wake(); P.pull = clamp((local(tEl, e).y - py0) / travel, 0, 1); P.hand = true; if (P.pull > 0.92 && !P.fired) { P.fired = true; d.act({ type: 'eject' }); } },
      up: () => { P.hand = false; d.wake(); } });
    // the cover: lift it, then pull. It falls back by itself.
    const cov = d.sprite('cover', gw + 8, gh + 8, 6, (F2, x, y, w, h) => {
      if (own) own.cover(d, F2, x, y, w, h);
      else if (drake) {
        // a steel guard, striped only where a hand would take hold of it
        F2.add(rrect(x, y + 6, w, h - 6, 4), { h: 5, bevel: 2, mat: M.BEZEL, solid: 1 });
        F2.add(rrect(x + 7, y + 22, w - 14, h - 64, 3), { h: -1.6, bevel: 1.4, mat: M.PLATE2 });
        hazard(F2.paint, g => g.rect(0, h - 36, w, 36), 8);
        F2.add(rrect(x + 11, y + h * 0.3, w - 22, 36 * u, 2), { h: -1.4, bevel: 1, mat: M.GLASS });
        F2.paint.font = '700 ' + Math.min(12 * u, w * 0.13) + 'px "Big Shoulders Stencil"'; F2.paint.textAlign = 'center'; F2.paint.fillStyle = 'rgba(196,182,150,.7)'; F2.paint.fillText(W.lift, w / 2 + 1, h * 0.3 + 36 * u + 19 * u);
        F2.add(rrect(x, y, w, 11, 5), { h: 8, bevel: 5, profile: 'round', mat: M.STEEL, solid: 1 });
        F2.add(rrect(x + w * 0.3, y + h - 16, w * 0.4, 9, 3), { h: 3, bevel: 3, profile: 'round', mat: M.STEEL });
      } else {
        F2.add(rrect(x, y, w, h, w / 2), { h: 9, bevel: w * 0.4, profile: 'round', mat: M.CAP, solid: 1 });
        F2.add(rrect(x + w * 0.2, y, w * 0.6, 9, 4), { h: 5, bevel: 4, profile: 'round', mat: M.ACCENT, solid: 1 });
      }
    });
    const cEl = box(E('div', 'abs', layer), gx - 4, gy - 4, gw + 8, gh + 8); cEl.style.transformOrigin = '50% 2px'; cEl.style.cursor = 'pointer';
    const cs = d.spr(cEl, cov, 0, 0, 5); if (!drake && !own) cs.style.opacity = 0.5;
    // Origin's cover is crystal: a gold rim and one sheen, so it still reads as glass when it stands up
    if (!drake && !own) { const rimE = box(E('div', 'abs', cEl), 3, 3, gw + 2, gh + 2); rimE.style.cssText += ';border-radius:' + (gw / 2 + 1) + 'px;border:1.5px solid rgba(190,150,78,.85);background:linear-gradient(104deg,rgba(255,255,255,0) 30%,rgba(255,255,255,.16) 44%,rgba(255,255,255,.03) 52%,rgba(255,255,255,0) 60%);pointer-events:none;filter:brightness(var(--keyb,1))'; }
    // what is on the cover: its legend, and for a kit whatever else its cover carries
    P.lg = own ? own.lid(d, cEl, gw, gh, th) : drake ? d.legend(cEl, 11, (gh + 8) * 0.3, gw + 8 - 22, 36 * u, W.eject, { size: Math.min(25 * u, gw * 0.3), fit: gw - 24, color: 'red' }) : d.legend(cEl, 0, 12 * u + th + 12 * u, gw + 8, 30, W.eject, { size: 18 * u, fit: gw - 14, color: 'red' });
    tap(d, cEl, () => d.act({ type: 'cover' }));
    let since = 0, shown = -1;
    d.tickers.push(dt => {
      const t = P.open ? 1 : 0; let busy = P.hand;
      if (P.pos !== t || !P.init) { P.init = 1; P.pos = d.calm ? t : P.pos + (t - P.pos) * (1 - Math.exp(-dt / (t ? 55 : 90))); if (Math.abs(t - P.pos) < 0.004) P.pos = t;
        cEl.style.transform = 'perspective(500px) rotateX(' + (P.pos * 82).toFixed(1) + 'deg)'; cEl.style.filter = 'brightness(' + (1 - 0.35 * P.pos).toFixed(2) + ')'; cEl.style.pointerEvents = P.pos > 0.5 ? 'none' : 'auto'; busy = busy || P.pos !== t; }
      P.pullLg.lamp.set(P.pos > 0.5 && !P.fired ? 0.95 : 0);
      if (!P.hand && P.pull > 0) { P.pull = Math.max(0, P.pull - dt / 180); if (P.pull === 0) P.fired = false; busy = true; }
      if (P.pull !== shown) { shown = P.pull; tK.style.transform = 'translateY(' + (P.pull * travel).toFixed(1) + 'px)'; }
      // the cover falls back by itself a few seconds after the hand leaves it
      if (P.open && !P.hand && P.pull === 0) { since += dt; if (since > 3200) { P.open = false; since = 0; } busy = true; } else since = 0;
      return busy;
    });
    // transmit: hold to talk
    P.xmit = new Key(d, layer, { x: r.x + 6, y: r.y + r.h - xh - 6, w: r.w - 12, h: xh }, { single: true, size: 21, variant: 1 });
    P.xmit.set({ label: W.xmit });
    return P;
  }


  function build(d) {
    const F = d.F, L = d.L, drake = d.mk.id === 'drake';
    F.add(rrect(0, 0, L.W, L.FH, 0), { h: 0, mat: drake ? M.CHASSIS : M.PLATE });
    const P = d.parts;
    P.eyebrow = eyebrow(d); P.inst = instruments(d);
    P.gear = gear(d); P.power = power(d); P.bus = bus(d); P.limiter = limiter(d); P.keys = keys(d); P.guard = guard(d);
  }

  DFX.PARTS = { build, Key, Slider, tap, hit };
})();
