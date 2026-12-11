// ship.js: binds the panel to the deck. It reads a layout into what the panel has room
// for, gives every control its button, and shows what the PC and the game say.
//
// Every press leaves through the deck's own functions (D.bindButton, D.tapStep, D.bindTalk),
// exactly as in the Classic interface, so the PC's focus check, releases and pairing apply
// unchanged. What a lamp shows follows where the state comes from:
//   the game reports it        a lit word or window
//   the deck counts presses    an outline (it is what the deck asked for, not what it knows)
//   the game doesn't say now   a quiet "?"
(function () {
  'use strict';
  const DFX = window.Deadfront;
  const tr = (s, ...a) => (window.DeckI18n ? window.DeckI18n.t(s, ...a) : s);
  const up = s => String(s).toLocaleUpperCase(document.documentElement.lang || 'en');
  const isBtn = o => Boolean(o) && typeof o === 'object' && typeof o.id === 'string' && typeof o.keys === 'string';
  const clamp = (v, a, b) => (v < a ? a : v > b ? b : v);
  // The same limits Classic's sliders keep: a step is a real key press on the PC.
  const STEP_GAP_MS = 140, STEPS_PER_DRAG = 5;
  const PER_BANK = 9, GEAR_MS = 2600, LOG_ROWS = 6, MEM = 'deadfront';
  const COLORS = new Set(['green', 'amber', 'red', 'blue']);

  // Lamp groups that get a window on the eyebrow when the layout has them, in this order.
  const LAMPS = [['gear', 'GEAR DOWN', 'green'], ['vtol', 'VTOL', 'green'], ['lights', 'LIGHTS', 'green'], ['doors', 'DOORS OPEN', 'amber'],
    ['decoupled', 'DECOUPLED', 'blue'], ['flight-ready', 'FLIGHT READY', 'green'], ['speed-limiter', 'SPEED LIMIT', 'blue'], ['door-lock', 'DOORS LOCKED', 'green']];
  // Readings from the game that light a window when they run low.
  const READS = [['h2', 'FUEL LOW', 'amber', v => v < 20], ['shield', 'SHIELD LOW', 'amber', v => v < 25], ['hull', 'HULL DAMAGE', 'red', v => v < 60]];
  // Which power switch belongs to which lever: by what the lever is called.
  const POWER = [[/weap|wep/i, 'weapons-power'], [/thrust|engine|thr|eng/i, 'thruster-power'], [/shield|shd|shld/i, 'shield-power']];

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
  // lever, levels, fader and slide-to-confirm it has go to the panel's own mechanisms.
  function readLayout(layout) {
    const panels = layout.panels && typeof layout.panels === 'object' && !Array.isArray(layout.panels) ? layout.panels : {};
    const order = [], add = id => { if (typeof id === 'string' && panels[id] && !order.includes(id)) order.push(id); };
    const g = layout.grid || {}, sideOf = {};
    for (const id of g.full || []) add(id);
    for (const side of ['left', 'right']) for (const id of (g.halves && g.halves[side]) || []) { add(id); sideOf[id] = side; }
    for (const reg of layout.regions || []) for (const id of reg.panels || []) { add(id); if (reg.id === 'left' || reg.id === 'right') sideOf[id] = reg.id; }
    for (const id of Object.keys(panels)) add(id);
    const each = (o, fn) => { if (Array.isArray(o)) { for (const x of o) each(x, fn); return; } if (!o || typeof o !== 'object') return; fn(o); for (const v of Object.values(o)) each(v, fn); };

    const byId = {}, all = [], seen = new Set(), switches = {};
    const mech = { lever: null, levels: [], fader: null, slider: null };
    for (const id of order) each(panels[id].elements, it => {
      if (typeof it.id === 'string' && typeof it.ref !== 'string' && !byId[it.id]) byId[it.id] = it;
      if (isBtn(it) && !seen.has(it.id)) { seen.add(it.id); all.push(it); }
      if (it.type === 'switch' && typeof it.group === 'string' && Array.isArray(it.values) && it.values.length && !switches[it.group]) switches[it.group] = it;
      if (it.type === 'lever' && isBtn(it.button)) mech.lever = mech.lever || it;
      else if (it.type === 'level' && isBtn(it.up) && isBtn(it.down)) { if (mech.levels.length < 3 && !mech.levels.includes(it)) mech.levels.push(it); }
      else if (it.type === 'fader' && isBtn(it.up) && isBtn(it.down)) mech.fader = mech.fader || it;
      else if (it.type === 'slider' && isBtn(it)) mech.slider = mech.slider || it;
    });
    const chrome = (Array.isArray(layout.chrome) ? layout.chrome : []).filter(isBtn);
    const voice = (Array.isArray(layout.chrome) ? layout.chrome : []).some(c => c && c.type === 'voicehelp');
    // each lever's own power switch, where the layout has one
    mech.toggles = mech.levels.map(lv => { const m = POWER.find(([re]) => re.test(lv.id + ' ' + (lv.label || ''))); return (m && all.find(b => b.state && b.state.group === m[1] && typeof b.state.set !== 'boolean')) || null; });
    const taken = new Set();
    if (mech.lever) taken.add(mech.lever.button.id);
    for (const lv of mech.levels.concat(mech.fader || [])) { taken.add(lv.up.id); taken.add(lv.down.id); }
    for (const b of mech.toggles) if (b) taken.add(b.id);
    if (mech.slider) taken.add(mech.slider.id);

    // A panel's buttons in the order they are written, each once, with the switch
    // conditions (`when`) that decide whether it shows. A `ref` is the item it points at.
    const entriesOf = pid => {
      const out = [], ids = new Set();
      const walk = (o, cond, depth) => {
        if (depth > 12) return;
        if (Array.isArray(o)) { for (const x of o) walk(x, cond, depth); return; }
        if (!o || typeof o !== 'object' || o.only === 'small') return;
        if (Array.isArray(o.when) && o.when.length === 2) cond = cond.concat([o.when]);
        if (typeof o.ref === 'string') { if (byId[o.ref]) walk(byId[o.ref], cond, depth + 1); return; }
        if (o.type === 'switch' && switches[o.group] === o) { if (!ids.has('switch ' + o.group)) { ids.add('switch ' + o.group); out.push({ local: o, when: cond }); } return; }
        if (isBtn(o) && !ids.has(o.id)) { ids.add(o.id); if (!taken.has(o.id)) out.push({ btn: o, when: cond }); }
        for (const v of Object.values(o)) walk(v, cond, depth + 1);
      };
      walk(panels[pid].elements, [], 0);
      return out;
    };
    const list = order.map(id => ({ id, title: panels[id].title || id, side: sideOf[id] || '', entries: entriesOf(id) })).filter(p => p.entries.length);
    const groups = new Set();
    for (const b of all.concat(chrome)) if (b.state && typeof b.state.group === 'string') groups.add(b.state.group);
    const btnById = {}; for (const b of all.concat(chrome)) btnById[b.id] = b;
    return { panels: list, mech, chrome, voice, switches, groups, taken, btnById, grid: Boolean(layout.grid) };
  }

  // Which maker's panel to build: the deck's theme where the panel has that maker, else
  // Drake's (?maker=<id> tries one).
  function makerNow() {
    const want = new URLSearchParams(location.search).get('maker') || document.documentElement.dataset.theme;
    return typeof want === 'string' && DFX.MAKERS[want] && DFX.MAKERS[want].id === want ? want : 'drake';
  }

  // ---------- one panel on the stage ----------
  function mount(layout, D, host, onFail) {
    const stage = host.parentElement, html = document.documentElement;
    const M = readLayout(layout), W = words(), L0 = DFX.DECK.layout();
    const label = b => up(tr(b.short || b.label || b.id));
    const ejectBtn = M.mech.slider;
    if (ejectBtn) W.eject = /eject/i.test(ejectBtn.id + ' ' + (ejectBtn.scAction || '')) ? up(tr('EJECT')) : label(ejectBtn);

    // What is remembered on this device. The lever positions and switch values are the same
    // ones Classic keeps for a grid layout, so the two interfaces agree after a change.
    const readJson = k => { try { const v = JSON.parse(D.store.get(k) || 'null'); return v && typeof v === 'object' ? v : {}; } catch (e) { return {}; } };
    const obj = v => (v && typeof v === 'object' && !Array.isArray(v) ? v : {});
    const mem = readJson(MEM); mem.pages = obj(mem.pages);
    const SHARED = M.grid ? 'deck-grid-large' : '';
    const shared = SHARED ? readJson(SHARED) : mem;
    const levels = obj(shared.levels), switchVals = obj(shared.groups);
    const save = () => { D.store.set(MEM, JSON.stringify(SHARED ? { panel: mem.panel, pages: mem.pages, dim: mem.dim } : Object.assign({}, mem, { levels, groups: switchVals }))); };
    const saveShared = () => { if (!SHARED) { save(); return; } const now = readJson(SHARED); now.levels = levels; now.groups = switchVals; D.store.set(SHARED, JSON.stringify(now)); };
    const dim0 = Number.isInteger(mem.dim) ? clamp(mem.dim, 0, 8) : 8;

    const query = new URLSearchParams(location.search);
    const maker = makerNow();
    const PER_BUS = DFX.MAKERS[maker].busPer || 6;
    const busPages = Math.max(1, Math.ceil(M.panels.length / PER_BUS));
    const ann = LAMPS.filter(([g]) => M.groups.has(g)).slice(0, 5).map(([g, text, color]) => ({ id: 'g:' + g, group: g, text: up(tr(text)), color }))
      .concat(READS.map(([k, text, color, low]) => ({ id: 'r:' + k, read: k, text: up(tr(text)), color, low })));
    const stepsOf = it => (Number.isInteger(it.steps) && it.steps > 0 && it.steps < 13 ? it.steps : 5);
    const spec = { ann, busPages, busPer: PER_BUS, dim: dim0,
      power: [0, 1, 2].map(i => { const lv = M.mech.levels[i]; return lv ? { name: up(tr(lv.label || lv.id)), color: COLORS.has(lv.color) ? lv.color : 'white', n: stepsOf(lv) * 2 + 1 } : null; }),
      fader: M.mech.fader ? { name: up(tr(M.mech.fader.label || M.mech.fader.id)), n: stepsOf(M.mech.fader) * 2 + 1 } : null };

    // The panel is drawn at one size and scaled to the stage.
    const fit = () => Math.min(stage.clientWidth / L0.W, stage.clientHeight / L0.H) || 1;
    const place = () => { host.style.width = L0.W + 'px'; host.style.height = L0.H + 'px'; host.style.transform = 'translate(-50%, -50%) scale(' + fit().toFixed(4) + ')'; };
    stage.hidden = false; stage.classList.remove('landscape-only'); host.classList.remove('grid-mode', 'compact');
    const rot = stage.querySelector('.hud-rotate'); if (rot) rot.remove();
    host.textContent = '';
    const root = document.createElement('div'); root.className = 'df-deck'; host.appendChild(root);
    place();
    const ro = typeof ResizeObserver === 'function' ? new ResizeObserver(place) : null; if (ro) ro.observe(stage);
    const calmQ = window.matchMedia('(prefers-reduced-motion: reduce)');
    const scale = clamp(Math.round((window.devicePixelRatio || 1) * fit() * 2) / 2, 1, 2);
    const deck = new DFX.DECK.Deck(root, { maker, scale, nogl: query.has('nogl'), hc: html.hasAttribute('data-contrast'), calm: calmQ.matches, words: W, spec, swiping: D.swiping });

    let dead = false, wired = false, raf = 0, last = 0, tail = 0, errors = 0;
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

    // ---- state groups: one hidden marker each, so the deck tells this panel what it tells Classic
    const G = {};
    const marks = document.createElement('div'); marks.hidden = true; root.appendChild(marks);
    for (const g of M.groups) {
      G[g] = { on: false, lit: true, src: '' };
      const el = document.createElement('i'); marks.appendChild(el);
      D.bindControl(el, { group: g, show(on, animate, lit) { G[g] = { on: Boolean(on), lit: lit !== false, src: el.dataset.stateSrc || '' }; if (wired) paintGroup(g); } });
    }
    // on | assumed | unknown | off
    const how = g => { const s = G[g]; if (!s || !s.lit) return 'off'; if (s.src === 'unknown') return 'unknown'; if (!s.on) return 'off'; return s.src === 'game' ? 'on' : 'assumed'; };

    let P = null, paintGroup = () => {};
    const handle = { maker, dispose, pageAt: () => {}, showPanels: () => false, showPanel: () => false, panelList: () => M.panels.map(p => ({ id: p.id, title: p.title })),
      primaryPanel: () => (M.panels[0] ? M.panels[0].id : ''), editPlates: () => false, pressed: () => {}, sizeClass: () => 'large', wake };

    function dispose() {
      if (dead) return; dead = true;
      if (raf) cancelAnimationFrame(raf);
      if (ro) ro.disconnect();
      for (const fn of undo) { try { fn(); } catch (e) { /* already gone */ } }
      deck.destroy(); root.remove(); delete host.dataset.ready;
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
      const T = window.DeckTele;
      let pcWas = null, linkWas = null;
      const paintLinks = () => {
        const pc = Boolean(D.canPress());
        if (pc !== pcWas) { pcWas = pc; const A = P.eyebrow.link; A.setColor(pc ? 'green' : 'amber'); A.how = ''; A.show('on', pc ? 0 : 4); caution('pc', !pc); }
        const link = T ? T.link() : '';
        if (link !== linkWas) { linkWas = link; const A = P.eyebrow.game, wait = link === 'waiting' || link === 'connecting'; A.setColor(wait ? 'blue' : 'green'); A.show(link === 'live' ? 'on' : wait ? 'assumed' : 'off'); }
      };
      const readGame = () => {
        S.live = Boolean(T) && T.link() === 'live';
        for (const [k, f] of [['spd', 'speed'], ['alt', 'alt'], ['g', 'g'], ['h2', 'h2'], ['hull', 'hull'], ['shield', 'shield']]) { const v = S.live ? T.get(f) : undefined; S[k] = typeof v === 'number' && isFinite(v) ? v : undefined; }
        S.gmax = S.g === undefined ? (S.live ? S.gmax : undefined) : Math.max(S.gmax === undefined ? S.g : S.gmax, S.g);
        for (const a of ann) if (a.read) { const v = S[a.read], low = v !== undefined && a.low(v); P.eyebrow.ann[a.id].show(low ? 'on' : 'off', 3); caution(a.id, low); }
        paintLinks(); wake();
      };
      if (T) undo.push(T.on(null, readGame));
      const bodyWatch = new MutationObserver(paintLinks); bodyWatch.observe(document.body, { attributes: true, attributeFilter: ['class'] }); undo.push(() => bodyWatch.disconnect());

      // ---- the record of presses on the right instrument
      const logSent = id => { const b = M.btnById[id]; if (!b) return; S.log = [{ id, label: label(b), word: W.sent, color: '' }].concat(S.log).slice(0, LOG_ROWS); wake(); };
      const logRefused = id => { const i = S.log.findIndex(e => e.id === id && e.word === W.sent); if (i < 0) return; S.log = S.log.map((e, k) => (k === i ? Object.assign({}, e, { word: W.refused, color: 'amber' }) : e)); wake(); };

      // ---- binding a button to an element, the deck's way
      const asked = {};                // ids just sent: the key shows it for a moment
      const refusals = {};             // id -> what to do when the PC didn't take the press
      const bindBtn = (h, btn, onRefuse) => {
        h.setAttribute('role', 'button'); h.setAttribute('aria-label', tr(btn.label || btn.id));
        D.bindButton(h, btn);
        const fxDeny = h._deny;
        h._deny = () => { try { fxDeny(); } catch (e) { /* its effect is not shown here */ } logRefused(btn.id); if (onRefuse) onRefuse(); };
        if (h._showState) h._showState = () => {};   // the group's marker above does this
      };
      const keyState = btn => {
        if (btn.unbound) return ['note', W.bind, 'amber'];
        const g = btn.state && typeof btn.state.group === 'string' ? btn.state.group : '', c = COLORS.has(btn.color) ? btn.color : 'green';
        if (g && btn.state.set !== false) {
          const h = how(g);
          if (h === 'unknown') return ['note', '?', 'white'];
          if (h === 'on') return ['on', typeof btn.state.on === 'string' ? up(tr(btn.state.on)) : W.on, c];
          if (h === 'assumed') return ['assumed', '', c];
        }
        return asked[btn.id] ? ['asked', '', COLORS.has(btn.color) ? btn.color : 'white'] : ['off', '', ''];
      };

      // ---- the key bank and the panel bus
      const cur = { panel: Math.max(0, M.panels.findIndex(p => p.id === mem.panel)), page: 0, bus: 0 };
      const slots = new Array(PER_BANK).fill(null), sizes = new Array(PER_BANK).fill(0);
      const switchVal = g => { const sw = M.switches[g], v = switchVals[g]; return sw ? (sw.values.includes(v) ? v : sw.values[0]) : v; };
      const visible = p => p.entries.filter(e => e.when.every(([g, v]) => switchVal(g) === v));
      const defOf = e => ({ label: e.local ? up(tr(e.local.label || e.local.group)) : label(e.btn), variant: e.btn && (e.btn.style === 'danger' || e.btn.armMs) ? 4 : 1, entry: e });
      const paintSlot = k => {
        const e = slots[k]; if (!e) return;
        if (e.local) { const v = String(switchVal(e.local.group)), cap = v.charAt(0).toUpperCase() + v.slice(1); KB[k].state('note', up(tr(v) !== v ? tr(v) : tr(cap)), 'white'); return; }   // "landing" is listed as "Landing"
        KB[k].state.apply(KB[k], keyState(e.btn));
      };
      KB.forEach((key, k) => { key.onLegend = def => {
        const e = def && def.entry; if (!e || slots[k] !== e) return;
        const h = key.hit();
        if (e.local) { h.setAttribute('role', 'button'); h.setAttribute('aria-label', tr(e.local.label || e.local.group)); PARTS.tap(deck, h, () => flip(e.local)); }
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
      // a switch on the deck itself (Landing or Docking): which of a panel's buttons show
      function flip(sw) { const v = switchVal(sw.group); switchVals[sw.group] = sw.values[(sw.values.indexOf(v) + 1) % sw.values.length]; saveShared(); D.buzz(); sound('page'); showBank(); }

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
      const gearBtn = M.mech.lever ? M.mech.lever.button : null, gearGroup = gearBtn && gearBtn.state && typeof gearBtn.state.group === 'string' ? gearBtn.state.group : '';
      let transit = false, gearLocal = false;
      P.gear.lever.live = Boolean(gearBtn);
      const gearWord = (text, color, lvl) => { const w = P.gear.word; w.text(text); if (text) w.size(deck.fitSize(text, 17, P.gear.wordW)); w.lamp.setColor(color); w.el.style.setProperty('--c', 'var(--l-' + color + ')'); w.lamp.set(lvl); };
      const paintGear = () => {
        if (!gearBtn) return;
        const h = gearGroup ? how(gearGroup) : gearLocal ? 'assumed' : 'off', L = P.gear.lamp;
        if (!transit) P.gear.lever.set((gearGroup ? G[gearGroup].on : gearLocal) ? 1 : 0);
        L.tr.set(transit ? 1 : 0); L.on.set(!transit && h === 'on' ? 1 : 0); L.hol.set(!transit && h === 'assumed' ? 1 : 0);
        if (transit) gearWord(W.moving, 'amber', 0.9); else if (h === 'on') gearWord(W.down, 'green', 1); else if (h === 'assumed') gearWord(W.down, 'white', 0.6); else if (h === 'unknown') gearWord('?', 'white', 0.45); else gearWord('', 'white', 0);
      };
      const pullGear = dir => {
        if (!gearBtn || transit) return false;
        if (!D.tapStep(gearBtn)) return false;
        transit = true; if (!gearGroup) gearLocal = dir > 0;
        deck.clock(GEAR_MS, () => { transit = false; paintGear(); });
        paintGear(); return true;
      };
      if (gearBtn) refusals[gearBtn.id] = () => { transit = false; if (!gearGroup) gearLocal = !gearLocal; paintGear(); };

      // ---- levers that count presses: three for power, one fader
      const followers = {};
      const lever = (item, slider, vert, onShow) => {
        if (!item) return null;
        const m = { item, slider, steps: (slider.N - 1) / 2, sent: 0, last: 0 };
        m.get = () => clamp(Math.round(Number(levels[item.id]) || 0), -m.steps, m.steps);
        m.set = n => { n = clamp(n, -m.steps, m.steps); levels[item.id] = n; saveShared(); slider.set(vert ? m.steps - n : n + m.steps); if (onShow) onShow(n); };
        m.step = dir => {
          const next = m.get() + dir, now = performance.now();
          if (Math.abs(next) > m.steps || now - m.last < STEP_GAP_MS || m.sent >= STEPS_PER_DRAG) return false;
          if (!D.tapStep(dir > 0 ? item.up : item.down)) { m.sent = STEPS_PER_DRAG; return false; }   // offline: no more from this drag
          m.last = now; m.sent++; m.set(next); return true;
        };
        // a step the PC skipped didn't happen: take it back
        refusals[item.up.id] = () => m.set(m.get() - 1); refusals[item.down.id] = () => m.set(m.get() + 1);
        for (const [to, id] of Object.entries(item.follows || {})) if (typeof id === 'string') (followers[id] = followers[id] || []).push(() => m.set(to === 'max' ? m.steps : to === 'min' ? -m.steps : 0));
        slider.set(vert ? m.steps - m.get() : m.get() + m.steps); if (onShow) onShow(m.get());
        return m;
      };
      const pwr = [0, 1, 2].map(i => { const m = lever(M.mech.levels[i], P.power.lev[i], true); P.power.lev[i].ix.set(m ? 0.9 : 0); P.power.lg[i].lamp.set(m ? 0.6 : 0); return m; });
      const signed = n => (n > 0 ? '+' + n : n < 0 ? '−' + (-n) : '0');
      const fader = lever(M.mech.fader, P.limiter.fader, false, n => P.limiter.val.text(signed(n)));
      P.limiter.ix.set(fader ? 0.9 : 0); P.limiter.lg.lamp.set(fader ? 0.6 : 0); P.limiter.val.lamp.set(fader ? 0.85 : 0);
      // the bar switch above each power lever
      M.mech.toggles.forEach((btn, i) => { if (btn) bindBtn(PARTS.hit(P.power.sw[i].host), btn, null); });
      const paintSwitches = () => M.mech.toggles.forEach((btn, i) => { if (btn) P.power.sw[i].set(how(btn.state.group)); });

      // ---- the guarded handle
      P.guard.lg.lamp.set(ejectBtn ? 0.55 : 0);
      // one hidden marker hears a refusal of any press the mechanisms sent
      { const el = document.createElement('i'); marks.appendChild(el); const ids = Array.from(M.taken).filter(id => !M.mech.toggles.some(b => b && b.id === id));
        D.bindControl(el, { ids, deny(id) { logRefused(id); if (refusals[id]) refusals[id](); } }); }

      // ---- what the parts report
      deck.onAct = a => {
        switch (a.type) {
          case 'panel': if (selectPanel(cur.bus * PER_BUS + a.slot)) { D.buzz(); sound('page'); } return undefined;
          case 'bus': cur.bus = a.page; showBus(); sound('page'); return undefined;
          case 'dim': mem.dim = a.v; save(); light(); return undefined;
          case 'gear': return pullGear(a.dir);
          case 'power': return pwr[a.i] ? pwr[a.i].step(a.dir) : false;
          case 'fader': return fader ? fader.step(a.dir) : false;
          case 'release': { const m = a.part === 'power' ? pwr[a.i] : fader; if (m) m.sent = 0; return undefined; }
          case 'cover': if (ejectBtn) { P.guard.open = true; D.buzz(); wake(); } return undefined;
          case 'eject': if (ejectBtn && D.tapStep(ejectBtn)) { D.buzz(40); sound('eject'); } return undefined;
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

      // ---- a state group changed
      paintGroup = g => {
        const A = P.eyebrow.ann['g:' + g]; if (A) { const h = how(g); A.show(h === 'unknown' ? 'off' : h, 0); }
        for (let k = 0; k < PER_BANK; k++) paintSlot(k);
        paintFixed(); paintSwitches(); if (g === gearGroup) paintGear();
        wake();
      };

      // ---- what the deck asks of an interface
      handle.pressed = id => {
        logSent(id);
        for (const fn of followers[id] || []) fn();
        asked[id] = true; deck.clock(450, () => { delete asked[id]; for (let k = 0; k < PER_BANK; k++) paintSlot(k); paintFixed(); });
        for (let k = 0; k < PER_BANK; k++) paintSlot(k); paintFixed();
      };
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

      wired = true;
      for (const g of M.groups) { const A = P.eyebrow.ann['g:' + g]; if (A) { const h = how(g); A.show(h === 'unknown' ? 'off' : h, 0); } }
      selectPanel(cur.panel, { quiet: true });
      paintFixed(); paintSwitches(); paintGear(); readGame(); light();
      host.dataset.ready = '1';
      wake();
    }

    return handle;
  }

  DFX.mount = mount; DFX.makerNow = makerNow;
  DFX.readLayout = readLayout;
})();
