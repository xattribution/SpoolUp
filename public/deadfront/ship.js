// ship.js: binds the panel to the deck. What a layout holds, what the PC and the game say
// about it and every press come from cockpit.js, which Strata stands on too, so the two
// interfaces do the same things; this file gives each of them a place on the panel.
// What a lamp shows follows where the state comes from:
//   the game reports it        a lit word or window
//   the deck counts presses    an outline (it is what the deck asked for, not what it knows)
//   the game doesn't say now   a quiet "?"
(function () {
  'use strict';
  const DFX = window.Deadfront, CK = window.DeckCockpit;   // cockpit.js is loaded before this file
  const tr = (s, ...a) => (window.DeckI18n ? window.DeckI18n.t(s, ...a) : s);
  const up = s => String(s).toLocaleUpperCase(document.documentElement.lang || 'en');
  const clamp = (v, a, b) => (v < a ? a : v > b ? b : v);
  const PER_BANK = 9, LOG_ROWS = 6, MEM = 'deadfront';

  // Lamp groups that get a window on the eyebrow when the layout has them, in this order.
  const LAMPS = [['gear', 'GEAR DOWN', 'green'], ['vtol', 'VTOL', 'green'], ['lights', 'LIGHTS', 'green'], ['doors', 'DOORS OPEN', 'amber'],
    ['decoupled', 'DECOUPLED', 'blue'], ['flight-ready', 'FLIGHT READY', 'green'], ['speed-limiter', 'SPEED LIMIT', 'blue'], ['door-lock', 'DOORS LOCKED', 'green']];
  // The fixed legends, in the deck's language.
  function words() {
    const t = s => up(tr(s));
    return { spd: t('SPD'), alt: t('ALT'), max: t('MAX'), fuel: t('FUEL'), nodata: t('NO GAME DATA'),
      master: t('MASTER CAUT'), pc: t('PC LINK'), game: t('GAME DATA'), setup: t('SET UP'), full: t('FULL SCRN'), pnl: t('PNL LT'),
      gearT: t('LDG GEAR'), pwrT: t('PWR DIST'), busT: t('PANEL BUS'), keysT: t('KEY BANK'), emerT: t('EMER'), lift: t('LIFT · PULL'), pull: t('PULL'), xmit: t('XMIT'),
      prev: t('PREV'), next: t('NEXT'), bus: t('BUS'), down: t('DOWN'), moving: t('MOVING'), on: t('ON'), bind: t('BIND'), sent: t('SENT'), refused: t('NOT TAKEN'),
      voice: t('VOICE LIST'), reserves: t('RESERVES'), keylog: t('KEY LOG'), h2: t('H2'), hull: t('HULL'), shld: t('SHLD'), eject: '' };
  }

  // ---------- a layout, read for this panel ----------
  // Any layout works: its panels become the bus, its buttons the key bank, and the first
  // lever, levels, fader and slide-to-confirm it has go to the panel's own mechanisms. A
  // panel that held nothing but one of those has no keys to bring up, so it is not on the bus.
  const forPanel = M => Object.assign({}, M, { panels: M.panels.filter(p => p.entries.length) });
  const readLayout = layout => forPanel(CK.read(layout));

  // Which maker's panel to build: the deck's theme where the panel has that maker, else
  // Drake's (?maker=<id> tries one).
  function makerNow() {
    const want = new URLSearchParams(location.search).get('maker') || document.documentElement.dataset.theme;
    return typeof want === 'string' && DFX.MAKERS[want] && DFX.MAKERS[want].id === want ? want : 'drake';
  }

  // ---------- one panel on the stage ----------
  function mount(layout, D, host, onFail) {
    const stage = host.parentElement, html = document.documentElement;
    const W = words(), L0 = DFX.DECK.layout();
    const label = b => up(tr(b.short || b.label || b.id));

    // The panel is drawn at one size and scaled to the stage.
    const fit = () => Math.min(stage.clientWidth / L0.W, stage.clientHeight / L0.H) || 1;
    const place = () => { host.style.width = L0.W + 'px'; host.style.height = L0.H + 'px'; host.style.transform = 'translate(-50%, -50%) scale(' + fit().toFixed(4) + ')'; };
    stage.hidden = false; stage.classList.remove('landscape-only'); host.classList.remove('grid-mode', 'compact');
    const rot = stage.querySelector('.hud-rotate'); if (rot) rot.remove();
    host.textContent = '';
    const root = document.createElement('div'); root.className = 'df-deck'; host.appendChild(root);
    place();

    // The layout, live. What is remembered on this device is kept under the panel's own
    // name; the lever positions and switch values are the ones Classic keeps for a grid
    // layout, so the interfaces agree after a change.
    const C = CK.open(layout, D, { mem: MEM, host: root, logRows: LOG_ROWS });
    const M = forPanel(C.M), mem = C.mem, save = C.save, how = C.how;
    const ejectBtn = M.mech.slider;
    if (ejectBtn) W.eject = /eject/i.test(ejectBtn.id + ' ' + (ejectBtn.scAction || '')) ? up(tr('EJECT')) : label(ejectBtn);
    const dim0 = Number.isInteger(mem.dim) ? clamp(mem.dim, 0, 8) : 8;

    const query = new URLSearchParams(location.search);
    const maker = makerNow();
    const PER_BUS = DFX.MAKERS[maker].busPer || 6;
    const busPages = Math.max(1, Math.ceil(M.panels.length / PER_BUS));
    const ann = LAMPS.filter(([g]) => M.groups.has(g)).slice(0, 5).map(([g, text, color]) => ({ id: 'g:' + g, group: g, text: up(tr(text)), color }))
      .concat(CK.LOW.map(([k, text, color]) => ({ id: 'r:' + k, read: k, text: up(tr(text)), color })));
    const lever = m => (m ? { name: up(tr(m.item.label || m.item.id)), color: m.color || 'white', n: m.steps * 2 + 1 } : null);
    const spec = { ann, busPages, busPer: PER_BUS, dim: dim0, power: [0, 1, 2].map(i => lever(C.power[i])), fader: lever(C.fader) };
    const ro = typeof ResizeObserver === 'function' ? new ResizeObserver(place) : null; if (ro) ro.observe(stage);
    const calmQ = window.matchMedia('(prefers-reduced-motion: reduce)');
    const scale = clamp(Math.round((window.devicePixelRatio || 1) * fit() * 2) / 2, 1, 2);
    const deck = new DFX.DECK.Deck(root, { maker, scale, nogl: query.has('nogl'), hc: html.hasAttribute('data-contrast'), calm: calmQ.matches, words: W, spec, swiping: D.swiping });

    let dead = false, raf = 0, last = 0, tail = 0, errors = 0;
    const undo = [];                 // what dispose takes back
    const mounts = [];               // the instruments
    const S = { live: false, log: [] };  // what the instruments are given

    // The panel draws only while something on it moves. After the last change it runs on
    // for a moment so needles settle, then stops asking for frames until wake().
    const frame = now => {
      raf = 0; if (dead) return;
      const dt = clamp(now - last, 0, 50); last = now;
      let busy = false;
      try { busy = deck.tick(dt); for (const m of mounts) if (m.update(S, dt)) busy = true; }
      catch (err) { console.error('Deadfront:', err); if (++errors > 30) return; }
      tail = busy ? 1400 : tail - dt;
      if (tail > 0) raf = requestAnimationFrame(frame);
    };
    const wake = () => { if (dead) return; tail = Math.max(tail, 1400); if (!raf) { last = performance.now(); raf = requestAnimationFrame(frame); } };

    let P = null;
    const handle = { maker, dispose, pageAt: () => {}, showPanels: () => false, showPanel: () => false, panelList: () => M.panels.map(p => ({ id: p.id, title: p.title })),
      primaryPanel: () => (M.panels[0] ? M.panels[0].id : ''), editPlates: () => false, pressed: () => {}, sizeClass: () => 'large', wake };

    function dispose() {
      if (dead) return; dead = true;
      if (raf) cancelAnimationFrame(raf);
      if (ro) ro.disconnect();
      for (const fn of undo) { try { fn(); } catch (e) { /* already gone */ } }
      C.close(); deck.destroy(); root.remove(); delete host.dataset.ready;
      host.style.width = host.style.height = host.style.transform = '';
    }

    // a panel that can't be built (no memory for its picture, say) is handed back
    deck.build().then(() => { if (!dead) wire(); }).catch(err => { if (dead) return; dispose(); if (onFail) onFail(err); else console.error('Deadfront:', err); });

    function wire() {
      P = deck.parts;
      deck.onWake = wake;
      const PARTS = DFX.PARTS, LN = DFX.LENSES, KB = P.keys.keys;
      const sound = name => { if (window.DeckSound) window.DeckSound.play(name); };

      // ---- the instruments: what the game reports, and the deck's own record of presses
      const mL = LN.mount(deck, P.inst.L, { a: (d, H) => LN.levels(d, H, W.reserves, [[W.h2, 'h2', true], [W.hull, 'hull', true], [W.shld, 'shield', true]]) });
      const mC = LN.mount(deck, P.inst.C, { a: LN.primary });
      const mR = LN.mount(deck, P.inst.R, { a: (d, H) => LN.log(d, H, W.keylog, LOG_ROWS) });
      for (const m of [mL, mC, mR]) { m.show('a'); mounts.push(m); }

      // ---- cautions: the master lamp asks for the eyes until it is pressed
      const cautions = new Set(); let acked = true;
      const caution = (id, on) => {
        if (on === cautions.has(id)) return;
        if (on) { cautions.add(id); acked = false; P.eyebrow.masterLamp.set(1, 4); } else { cautions.delete(id); if (!cautions.size) { acked = true; P.eyebrow.masterLamp.set(0); } }
      };

      // ---- the two connections and the game's readings
      let pcWas = null, linkWas = null;
      const paintLinks = () => {
        const pc = C.readings.pc, link = C.readings.link;
        if (pc !== pcWas) { pcWas = pc; const A = P.eyebrow.link; A.setColor(pc ? 'green' : 'amber'); A.how = ''; A.show('on', pc ? 0 : 4); caution('pc', !pc); }
        if (link !== linkWas) { linkWas = link; const A = P.eyebrow.game, wait = link === 'waiting' || link === 'connecting'; A.setColor(wait ? 'blue' : 'green'); A.show(link === 'live' ? 'on' : wait ? 'assumed' : 'off'); }
      };
      const readGame = () => {
        Object.assign(S, C.readings);
        const low = new Set(C.alerts().map(a => a.id));
        for (const a of ann) if (a.read) { P.eyebrow.ann[a.id].show(low.has(a.read) ? 'on' : 'off', 3); caution(a.id, low.has(a.read)); }
        paintLinks(); wake();
      };

      // ---- the record of presses on the right instrument
      const showLog = () => { S.log = C.log().map(e => ({ id: e.id, label: label(e.btn), word: e.taken ? W.sent : W.refused, color: e.taken ? '' : 'amber' })); wake(); };

      // ---- a button on an element, and what its key shows
      const bindBtn = C.bind;
      const keyState = btn => {
        const k = C.keyState(btn);
        if (k.kind === 'unbound') return ['note', W.bind, 'amber'];
        if (k.kind === 'unknown') return ['note', '?', 'white'];
        if (k.kind === 'on') return ['on', k.word ? up(tr(k.word)) : W.on, k.color];
        if (k.kind === 'assumed') return ['assumed', '', k.color];
        return k.kind === 'asked' ? ['asked', '', k.color || 'white'] : ['off', '', ''];
      };

      // ---- the key bank and the panel bus
      const cur = { panel: Math.max(0, M.panels.findIndex(p => p.id === mem.panel)), page: 0, bus: 0 };
      const slots = new Array(PER_BANK).fill(null), sizes = new Array(PER_BANK).fill(0);
      const switchVal = C.switchVal, visible = C.visible;
      const defOf = e => ({ label: e.local ? up(tr(e.local.label || e.local.group)) : label(e.btn), variant: e.btn && (e.btn.style === 'danger' || e.btn.armMs) ? 4 : 1, entry: e });
      const paintSlot = k => {
        const e = slots[k]; if (!e) return;
        if (e.local) { const v = String(switchVal(e.local.group)), cap = v.charAt(0).toUpperCase() + v.slice(1); KB[k].state('note', up(tr(v) !== v ? tr(v) : tr(cap)), 'white'); return; }   // "landing" is listed as "Landing"
        KB[k].state.apply(KB[k], keyState(e.btn));
      };
      KB.forEach((key, k) => { key.onLegend = def => {
        const e = def && def.entry; if (!e || slots[k] !== e) return;
        const h = key.hit();
        if (e.local) { h.setAttribute('role', 'button'); h.setAttribute('aria-label', tr(e.local.label || e.local.group)); PARTS.tap(deck, h, () => C.flip(e.local)); }
        else bindBtn(h, e.btn, () => key.refuse());
        paintSlot(k);
      }; });
      let bankPages = 1;
      const showBank = () => {
        const p = M.panels[cur.panel], list = p ? visible(p) : [];
        bankPages = Math.max(1, Math.ceil(list.length / PER_BANK)); cur.page = clamp(cur.page, 0, bankPages - 1);
        const on = Array.from({ length: PER_BANK }, (_, k) => list[cur.page * PER_BANK + k] || null), defs = on.map(e => e ? defOf(e) : null);
        // the page's legends share a size where they can
        const caps = deck.tiers(defs.map(f => f ? f.label : ''), KB[0].fs, KB[0].availW, KB[0].availH, 3);
        for (let k = 0; k < PER_BANK; k++) { const e = on[k]; if (slots[k] !== e || (e && sizes[k] !== caps[k])) { slots[k] = e; sizes[k] = caps[k]; KB[k].set(e ? Object.assign(defs[k], { size: caps[k] }) : null); } paintSlot(k); }
        P.keys.page.text(bankPages > 1 ? (cur.page + 1) + '/' + bankPages : ''); P.keys.page.lamp.set(bankPages > 1 ? 0.85 : 0);
        P.keys.prev.state(bankPages > 1 && cur.page > 0 ? 'off' : 'dis'); P.keys.next.state(bankPages > 1 && cur.page < bankPages - 1 ? 'off' : 'dis');
      };
      const showBus = () => {
        const names = M.panels.slice(cur.bus * PER_BUS, cur.bus * PER_BUS + PER_BUS).map(p => up(tr(p.title)));
        const upAt = cur.panel - cur.bus * PER_BUS;
        P.bus.show(names, upAt >= 0 && upAt < PER_BUS ? upAt : -1);
        if (P.bus.pageLg) P.bus.pageLg.text((cur.bus + 1) + '/' + busPages);
        if (P.bus.page) P.bus.page.set(cur.bus);
      };
      const selectPanel = (i, o) => {
        if (!M.panels[i]) return false;
        const from = M.panels[cur.panel], same = i === cur.panel;
        cur.panel = i; cur.page = clamp(mem.pages[M.panels[i].id] || 0, 0, 99); cur.bus = Math.floor(i / PER_BUS);
        mem.panel = M.panels[i].id; save();
        showBus(); showBank();
        // the PC hears which panel is up, as it does from Classic (it moves a Stream Deck with it)
        if (!same && !(o && o.quiet) && M.panels[i].side && D.paged) D.paged(M.panels[i].side, M.panels[i].id, from ? from.id : '');
        return !same;
      };
      const turnBank = step => { const to = clamp(cur.page + step, 0, bankPages - 1); if (to === cur.page) return false; cur.page = to; mem.pages[M.panels[cur.panel].id] = to; save(); showBank(); sound('page'); return true; };

      // ---- keys that are always the same: the bezel keys carry the layout's top bar
      const fixed = [];
      const bezel = P.inst.keysL.concat(P.inst.keysR);
      // one legend size along the bezel, as in the key bank
      const onBezel = M.chrome.slice(0, M.voice ? bezel.length - 1 : bezel.length);
      const bezelCaps = deck.tiers(onBezel.map(label).concat(M.voice ? [W.voice] : []), bezel[0].fs, bezel[0].availW, bezel[0].availH, 3);
      onBezel.forEach((btn, i) => { const key = bezel[i]; key.set({ label: label(btn), size: bezelCaps[i] }); bindBtn(key.hit(), btn, () => key.refuse()); fixed.push({ key, btn }); });
      if (M.voice) { const key = bezel[bezel.length - 1]; key.set({ label: W.voice, size: bezelCaps[onBezel.length] }); const h = key.hit(); h.setAttribute('role', 'button'); h.setAttribute('aria-label', tr('Voice commands')); PARTS.tap(deck, h, () => D.openVoiceHelp()); }
      const paintFixed = () => { for (const f of fixed) f.key.state.apply(f.key, keyState(f.btn)); };
      const plain = (key, name, fn) => { const h = key.hit(); h.setAttribute('role', 'button'); h.setAttribute('aria-label', tr(name)); PARTS.tap(deck, h, fn); };
      plain(P.eyebrow.set, 'Deck settings', () => D.openPicker());
      plain(P.eyebrow.full, 'Fullscreen', () => D.toggleFullscreen());
      plain(P.eyebrow.master, 'Master caution', () => { if (!acked) { acked = true; P.eyebrow.masterLamp.set(0); D.buzz(); } });
      plain(P.keys.prev, 'Previous keys', () => turnBank(-1));
      plain(P.keys.next, 'Next keys', () => turnBank(1));
      // transmit: hold to talk
      { const key = P.guard.xmit, h = key.hit(); h.setAttribute('role', 'button'); h.setAttribute('aria-label', tr('Hold to talk')); D.bindTalk(h);
        h.addEventListener('pointerdown', () => key.state('on', '', 'green'));
        for (const t of ['pointerup', 'pointercancel']) h.addEventListener(t, () => key.state('off')); }

      // ---- the gear lever: one pull is one press, then it shows what the gear does
      const gear = C.gear;
      P.gear.lever.live = Boolean(gear);
      const gearWord = (text, color, lvl) => { const w = P.gear.word; w.text(text); if (text) w.size(deck.fitSize(text, 17, P.gear.wordW)); w.lamp.setColor(color); w.el.style.setProperty('--c', 'var(--l-' + color + ')'); w.lamp.set(lvl); };
      const paintGear = () => {
        if (!gear) return;
        const g = gear.state(), h = g.how, transit = g.transit, L = P.gear.lamp;
        if (!transit) P.gear.lever.set(g.down ? 1 : 0);
        L.tr.set(transit ? 1 : 0); L.on.set(!transit && h === 'on' ? 1 : 0); L.hol.set(!transit && h === 'assumed' ? 1 : 0);
        if (transit) gearWord(W.moving, 'amber', 0.9); else if (h === 'on') gearWord(W.down, 'green', 1); else if (h === 'assumed') gearWord(W.down, 'white', 0.6); else if (h === 'unknown') gearWord('?', 'white', 0.45); else gearWord('', 'white', 0);
      };

      // ---- levers that count presses: three for power, one fader
      const signed = n => (n > 0 ? '+' + n : n < 0 ? '−' + (-n) : '0');
      const pwr = [0, 1, 2].map(i => C.power[i] || null), fader = C.fader;
      const showLevel = m => {
        const i = pwr.indexOf(m);
        if (i >= 0) P.power.lev[i].set(m.steps - m.get());
        else if (m === fader) { P.limiter.fader.set(m.get() + m.steps); P.limiter.val.text(signed(m.get())); }
      };
      pwr.forEach((m, i) => { P.power.lev[i].ix.set(m ? 0.9 : 0); P.power.lg[i].lamp.set(m ? 0.6 : 0); if (m) showLevel(m); });
      P.limiter.ix.set(fader ? 0.9 : 0); P.limiter.lg.lamp.set(fader ? 0.6 : 0); P.limiter.val.lamp.set(fader ? 0.85 : 0); if (fader) showLevel(fader);
      // the bar switch above each power lever
      M.mech.toggles.forEach((btn, i) => { if (btn) bindBtn(PARTS.hit(P.power.sw[i].host), btn, null); });
      const paintSwitches = () => M.mech.toggles.forEach((btn, i) => { if (btn) P.power.sw[i].set(how(btn.state.group)); });

      // ---- the guarded handle
      P.guard.lg.lamp.set(ejectBtn ? 0.55 : 0);
      // ---- what the parts report
      deck.onAct = a => {
        switch (a.type) {
          case 'panel': if (selectPanel(cur.bus * PER_BUS + a.slot)) { D.buzz(); sound('page'); } return undefined;
          case 'bus': cur.bus = a.page; showBus(); sound('page'); return undefined;
          case 'dim': mem.dim = a.v; save(); light(); return undefined;
          case 'gear': return gear ? gear.pull(a.dir) : false;
          case 'power': return pwr[a.i] ? pwr[a.i].step(a.dir) : false;
          case 'fader': return fader ? fader.step(a.dir) : false;
          case 'release': { const m = a.part === 'power' ? pwr[a.i] : fader; if (m) m.release(); return undefined; }
          case 'cover': if (ejectBtn) { P.guard.open = true; D.buzz(); wake(); } return undefined;
          case 'eject': if (C.eject && C.eject.fire()) { D.buzz(40); sound('eject'); } return undefined;
          default: return undefined;
        }
      };

      // ---- the panel lights: the dimmer, and Night mode on top of it
      // (turned all the way down the metal still shows, so the dimmer can be found again)
      const light = () => deck.setKey(Math.min(0.14 + 0.86 * (Number.isInteger(mem.dim) ? mem.dim : 8) / 8, html.hasAttribute('data-night') ? 0.2 : 1));
      deck.onKey = () => { P.bus.light(); };
      const htmlWatch = new MutationObserver(() => { light(); if (deck.hc !== html.hasAttribute('data-contrast')) deck.setContrast(html.hasAttribute('data-contrast')); });
      htmlWatch.observe(html, { attributes: true, attributeFilter: ['data-night', 'data-contrast'] }); undo.push(() => htmlWatch.disconnect());
      const calmNow = () => { deck.calm = calmQ.matches; wake(); };
      if (calmQ.addEventListener) { calmQ.addEventListener('change', calmNow); undo.push(() => calmQ.removeEventListener('change', calmNow)); }

      // ---- what the layout says changed
      const paintKeys = () => { for (let k = 0; k < PER_BANK; k++) paintSlot(k); paintFixed(); };
      const paintGroup = g => {
        const A = P.eyebrow.ann['g:' + g]; if (A) { const h = how(g); A.show(h === 'unknown' ? 'off' : h, 0); }
        paintKeys(); paintSwitches(); if (gear && g === gear.group) paintGear();
      };
      undo.push(C.on((what, arg) => {
        if (what === 'group') paintGroup(arg);
        else if (what === 'asked') paintKeys();
        else if (what === 'log') showLog();
        else if (what === 'switch') { sound('page'); showBank(); }
        else if (what === 'gear') paintGear();
        else if (what === 'level') showLevel(arg);
        else if (what === 'game') { readGame(); return; }
        else return;
        wake();
      }));

      // ---- what the deck asks of an interface
      handle.pressed = id => C.pressed(id);
      // a swipe over the key bank turns its keys; anywhere else it throws the next breaker
      handle.pageAt = (x, y, step) => {
        const b = root.getBoundingClientRect(), k = b.width / L0.W || 1, r = L0.keys, px = (x - b.left) / k, py = (y - b.top) / k;
        if (bankPages > 1 && px >= r.x && px <= r.x + r.w && py >= r.y && py <= r.y + r.h && turnBank(step)) return;
        if (selectPanel(clamp(cur.panel + step, 0, M.panels.length - 1))) sound('page');
      };
      handle.showPanel = id => { const i = M.panels.findIndex(p => p.id === id); if (i < 0) return false; selectPanel(i); return true; };
      // a Stream Deck scene names a panel for each half; this panel shows one at a time
      handle.showPanels = want => {
        const id = want && (want.left || want.right); if (typeof id !== 'string') return false;
        const part = id.split('-');
        let i = M.panels.findIndex(p => p.id === id); if (i < 0) i = M.panels.findIndex(p => part.includes(p.id) || p.id.startsWith(id));
        return i >= 0 && selectPanel(i, { quiet: true });
      };

      for (const g of M.groups) { const A = P.eyebrow.ann['g:' + g]; if (A) { const h = how(g); A.show(h === 'unknown' ? 'off' : h, 0); } }
      selectPanel(cur.panel, { quiet: true });
      paintFixed(); paintSwitches(); paintGear(); light();
      C.start();   // from here on the layout's changes are heard; its first word is the game's
      host.dataset.ready = '1';
      wake();
    }

    return handle;
  }

  DFX.mount = mount; DFX.makerNow = makerNow;
  DFX.readLayout = readLayout;
})();
