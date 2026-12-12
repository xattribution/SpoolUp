// cockpit.js: what an interface that isn't a grid of buttons needs from a layout and the
// deck, without drawing anything. It reads a layout into panels, top-bar buttons and the
// few controls that are worth a mechanism of their own (a lever, power levels, a fader, a
// slide-to-confirm), and keeps what the PC and the game say about them.
//
// Every press leaves through the deck's own functions (D.bindButton, D.tapStep, D.bindTalk),
// exactly as in the Classic interface, so the PC's focus check, releases and pairing apply
// unchanged. Where a state comes from decides how sure the interface may look:
//   'on'       the game reports it
//   'assumed'  the deck counted presses (it is what was asked for, not what is known)
//   'unknown'  the game isn't saying right now
//   'off'      not on, or Button lights are off
(function () {
  'use strict';
  const tr = (s, ...a) => (window.DeckI18n ? window.DeckI18n.t(s, ...a) : s);
  const isBtn = o => Boolean(o) && typeof o === 'object' && typeof o.id === 'string' && typeof o.keys === 'string';
  const clamp = (v, a, b) => (v < a ? a : v > b ? b : v);
  const obj = v => (v && typeof v === 'object' && !Array.isArray(v) ? v : {});
  // The same limits Classic's sliders keep: a step is a real key press on the PC.
  const STEP_GAP_MS = 140, STEPS_PER_DRAG = 5, GEAR_MS = 2600;
  const COLORS = new Set(['green', 'amber', 'red', 'blue']);
  // Which power switch belongs to which level: by what the level is called.
  const POWER = [[/weap|wep/i, 'weapons-power'], [/thrust|engine|thr|eng/i, 'thruster-power'], [/shield|shd|shld/i, 'shield-power']];
  // Readings from the game that are worth a warning when they run low.
  // Clusters that are an instrument of their own, where the interface draws one.
  const INSTRUMENTS = new Set(['shields', 'targeting', 'countermeasures', 'quantum', 'rotary', 'mining', 'salvage', 'hull']);
  // The operator mode the game reports, and what a mode button of that mode is called.
  const MODES = { quantum_navigation: /quantum/, flight: /flight/, combat: /gun|combat/, missile: /missile/, scanning: /scan/, mining: /mining/, salvage: /salvage/ };
  const MODE_ACTION = { v_set_flight_mode: 'flight', v_set_guns_mode: 'combat', v_set_missile_mode: 'missile', v_set_quantum_mode: 'quantum_navigation', v_set_scan_mode: 'scanning', v_set_mining_mode: 'mining', v_set_salvage_mode: 'salvage' };
  // What interlocks with what, from Star Citizen's Master Modes guide and the 3.23 notes
  // (docs/DEVELOPMENT.md has the sources). A ship is in one of two master modes, and each
  // has its own operator modes; NAV starts in Quantum. A mode named in neither list (a
  // turret's, refueling, a button this can't place) is taken as there in both.
  const MASTERS = { scm: ['combat', 'missile', 'scanning', 'mining', 'salvage'], nav: ['quantum_navigation', 'flight', 'scanning'] };
  const MASTER_FIRST = { nav: 'quantum_navigation' };
  // What a button's action needs before the game acts on it: a master mode, an operator
  // mode, a system with power. The word is what the control says while that isn't so.
  const NEEDS = [
    [/^v_toggle_qdrive_engagement$/, { master: 'nav', op: 'quantum_navigation' }],
    [/^v_set_(guns|missile)_mode$/, { power: 'weapons-power' }],
    [/^v_weapon_launch_missile$/, { master: 'scm', op: 'missile', power: 'weapons-power' }],
    [/^v_weapon_(increase|decrease|reset)_max_missiles$/, { master: 'scm', op: 'missile' }],
    [/^v_weapon_/, { master: 'scm' }],   // guns, missiles and countermeasures are off in NAV
    [/^v_shield_(raise|reset)_level/, { master: 'scm' }],   // and so are the shields
    [/^v_toggle_mining_laser_fire$|^v_(in|de)crease_mining_throttle$|^v_mining_use_consumable/, { master: 'scm', op: 'mining' }],
    [/^v_salvage_/, { master: 'scm', op: 'salvage' }],
  ];
  const NEED_WORD = { nav: 'NEEDS NAV', scm: 'NEEDS SCM', missile: 'NEEDS MISSILE MODE', mining: 'NEEDS MINING MODE', salvage: 'NEEDS SALVAGE MODE', quantum_navigation: 'NEEDS QUANTUM MODE', 'weapons-power': 'WEAPONS OFF' };
  const MODES_KEPT_MS = 4 * 3600 * 1000;   // a mode the deck only counted is forgotten after this long
  const LOW = [['h2', 'FUEL LOW', 'amber', v => v < 20], ['shield', 'SHIELD LOW', 'amber', v => v < 25], ['hull', 'HULL DAMAGE', 'red', v => v < 60]];

  // ---------- a layout, read ----------
  // Any layout works: its panels in the order the layout shows them, each with its buttons
  // in the order they are written, and the first lever, levels, fader and slide-to-confirm
  // set aside as mechanisms (with the panel each was written in).
  function read(layout) {
    const panels = layout.panels && typeof layout.panels === 'object' && !Array.isArray(layout.panels) ? layout.panels : {};
    const order = [], add = id => { if (typeof id === 'string' && panels[id] && !order.includes(id)) order.push(id); };
    const g = layout.grid || {}, sideOf = {};
    for (const id of g.full || []) add(id);
    for (const side of ['left', 'right']) for (const id of (g.halves && g.halves[side]) || []) { add(id); sideOf[id] = side; }
    for (const reg of layout.regions || []) for (const id of reg.panels || []) { add(id); if (reg.id === 'left' || reg.id === 'right') sideOf[id] = reg.id; }
    for (const id of Object.keys(panels)) add(id);
    const each = (o, fn) => { if (Array.isArray(o)) { for (const x of o) each(x, fn); return; } if (!o || typeof o !== 'object') return; fn(o); for (const v of Object.values(o)) each(v, fn); };

    const byId = {}, all = [], seen = new Set(), switches = {};
    const mech = { lever: null, levels: [], fader: null, slider: null, at: {} };
    for (const id of order) each(panels[id].elements, it => {
      if (typeof it.id === 'string' && typeof it.ref !== 'string' && !byId[it.id]) byId[it.id] = it;
      if (isBtn(it) && !seen.has(it.id)) { seen.add(it.id); all.push(it); }
      if (it.type === 'switch' && typeof it.group === 'string' && Array.isArray(it.values) && it.values.length && !switches[it.group]) switches[it.group] = it;
      if (it.type === 'lever' && isBtn(it.button)) { if (!mech.lever) { mech.lever = it; mech.at.lever = id; } }
      else if (it.type === 'level' && isBtn(it.up) && isBtn(it.down)) { if (mech.levels.length < 3 && !mech.levels.includes(it)) { mech.levels.push(it); if (!mech.at.levels) mech.at.levels = id; } }
      else if (it.type === 'fader' && isBtn(it.up) && isBtn(it.down)) { if (!mech.fader) { mech.fader = it; mech.at.fader = id; } }
      else if (it.type === 'slider' && isBtn(it)) { if (!mech.slider) { mech.slider = it; mech.at.slider = id; } }
    });
    const chrome = (Array.isArray(layout.chrome) ? layout.chrome : []).filter(isBtn);
    const voice = (Array.isArray(layout.chrome) ? layout.chrome : []).some(c => c && c.type === 'voicehelp');
    // each level's own power switch, where the layout has one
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
    // The same panel as the pilot would name its parts: each instrument the layout holds
    // (a shield cluster, a mode dial, the gear lever, the power levels) and each cluster of
    // plain buttons, in the order they are written. An instrument keeps its own buttons, the
    // power levels take the buttons that set them (max, min, reset, each level's switch),
    // and a targeting cluster takes the Next twin of each of its Prev buttons.
    const sectionsOf = pid => {
      const out = [], seen = new Set(), cols0 = Number.isInteger(panels[pid].cols) ? panels[pid].cols : 6;
      let loose = null, power = null;
      const cluster = (o, cols) => ({ kind: 'keys', id: (o && o.id) || '', title: (o && (o.label || o.title)) || '', cols, style: (o && o.style) || '', when: [], items: [] });
      const btnsIn = o => { const list = []; each(o, it => { if (isBtn(it) && !list.includes(it)) list.push(it); }); return list; };
      const walk = (o, cond, sec, span, depth) => {
        if (depth > 12) return;
        if (Array.isArray(o)) { for (const x of o) walk(x, cond, sec, span, depth); return; }
        if (!o || typeof o !== 'object' || o.only === 'small') return;
        if (Array.isArray(o.when) && o.when.length === 2) cond = cond.concat([o.when]);
        if (typeof o.ref === 'string') { if (byId[o.ref]) walk(byId[o.ref], cond, sec, span, depth + 1); return; }
        const into = () => { if (sec) return sec; if (!loose) { loose = cluster(null, cols0); out.push(loose); } return loose; };
        const part = (kind, more) => { loose = null; out.push(Object.assign({ kind, item: o, when: cond, home: sec ? sec.id : '' }, more)); };
        if (o.type === 'switch' && switches[o.group] === o) { if (!seen.has('switch ' + o.group)) { seen.add('switch ' + o.group); into().items.push({ local: o, when: cond, span: o.span || span }); } return; }
        if (o === mech.lever) { part('lever', { btns: [o.button] }); return; }
        if (mech.levels.includes(o)) { if (!power) { part('power', { levels: [], btns: [] }); power = out[out.length - 1]; } if (!power.levels.includes(o)) power.levels.push(o); return; }
        if (o === mech.fader) { part('fader', { btns: [o.up, o.down] }); return; }
        if (o === mech.slider) { part('slide', { btns: [o] }); return; }
        if (INSTRUMENTS.has(o.type)) { part(o.type, { btns: btnsIn(o) }); return; }
        if (isBtn(o)) { if (!seen.has(o.id)) { seen.add(o.id); into().items.push({ btn: o, when: cond, span: o.span || span }); } return; }
        // anything else that holds buttons is a cluster of its own, with the name the layout gives it
        const kids = Array.isArray(o.elements) ? o.elements : Array.isArray(o.buttons) ? o.buttons : null, bank = kids && !o.elements ? kids.length : 0;
        let to = sec;
        if (!to) { to = cluster(o, kids && Number.isInteger(o.cols) ? o.cols : bank || cols0); loose = null; out.push(to); }
        const share = bank ? [sec && Array.isArray(o.span) ? o.span[0] / bank : 1, 1] : null;   // a bank's buttons share its width
        if (kids) walk(kids, cond, to, share, depth + 1); else for (const v of Object.values(o)) if (v && typeof v === 'object') walk(v, cond, to, null, depth + 1);
      };
      walk(panels[pid].elements, [], null, null, 0);
      const gone = new Set(), keyBtns = () => out.filter(s => s.kind === 'keys').reduce((l, s) => l.concat(s.items.filter(i => i.btn).map(i => i.btn)), []);
      for (const s of out) {
        if (s.kind === 'power') {
          s.cols = s.levels.map(lv => { const f = obj(lv.follows), b = k => (typeof f[k] === 'string' && isBtn(byId[f[k]]) ? byId[f[k]] : null); return { level: lv, index: mech.levels.indexOf(lv), max: b('max'), min: b('min'), toggle: mech.toggles[mech.levels.indexOf(lv)] || null, reset: b('center') }; });
          s.reset = (s.cols.find(q => q.reset) || {}).reset || null;
          for (const q of s.cols) s.btns.push(q.level.up, q.level.down, q.max, q.min, q.toggle);
          s.btns.push(s.reset); s.btns = s.btns.filter(Boolean);
          // another switch for the same power that presses the same keys, written elsewhere in
          // the panel, is the same switch: the plate shows it once, at the foot of its level
          const twins = s.cols.filter(q => q.toggle).map(q => q.toggle); s.folded = [];
          for (const b of keyBtns()) if (b.state && typeof b.state.set !== 'boolean' && !s.btns.includes(b) && twins.some(t => t.state.group === b.state.group && t.keys === b.keys)) { gone.add(b.id); s.folded.push(b); }
        } else if (s.kind === 'targeting') {
          s.twins = {};
          const others = keyBtns(), twin = b => others.find(q => !s.btns.includes(q) && String(q.label || '').toLowerCase() === String(b.label || '').toLowerCase().replace(/^prev/, 'next'));
          for (const b of s.btns.slice()) if (/^prev/i.test(b.label || '')) { const q = twin(b); if (q) { s.twins[b.id] = q; s.btns.push(q); } }
        }
        if (s.kind !== 'keys') for (const b of s.btns) gone.add(b.id);
      }
      for (const s of out) if (s.kind === 'keys') { s.items = s.items.filter(i => !i.btn || !gone.has(i.btn.id)); s.btns = s.items.filter(i => i.btn).map(i => i.btn); }
      return out.filter(s => s.kind !== 'keys' || s.items.length);
    };
    const mechAt = pid => Object.keys(mech.at).some(k => mech.at[k] === pid);
    const list = order.map(id => ({ id, title: panels[id].title || id, side: sideOf[id] || '', entries: entriesOf(id), sections: sectionsOf(id) })).filter(p => p.entries.length || mechAt(p.id));
    const groups = new Set();
    for (const b of all.concat(chrome)) if (b.state && typeof b.state.group === 'string') groups.add(b.state.group);
    const btnById = {}; for (const b of all.concat(chrome)) btnById[b.id] = b;
    return { panels: list, mech, chrome, voice, switches, groups, taken, btnById, grid: Boolean(layout.grid) };
  }

  // ---------- a layout, live ----------
  // o.mem: the key this interface keeps its own choices under; o.host: an element the
  // hidden state markers can live in; o.logRows: how many presses the record keeps.
  function open(layout, D, o) {
    const M = read(layout), T = window.DeckTele;
    const readJson = k => { try { const v = JSON.parse(D.store.get(k) || 'null'); return v && typeof v === 'object' ? v : {}; } catch (e) { return {}; } };
    // The lever positions and switch values are the same ones Classic keeps for a grid
    // layout, so the interfaces agree after a change.
    const mem = readJson(o.mem); mem.pages = obj(mem.pages);
    const SHARED = M.grid ? 'deck-grid-large' : '';
    const shared = SHARED ? readJson(SHARED) : mem;
    const levels = obj(shared.levels), switchVals = obj(shared.groups);
    const save = () => { const own = Object.assign({}, mem); if (SHARED) { delete own.levels; delete own.groups; } else { own.levels = levels; own.groups = switchVals; } D.store.set(o.mem, JSON.stringify(own)); };
    const saveShared = () => { if (!SHARED) { save(); return; } const now = readJson(SHARED); now.levels = levels; now.groups = switchVals; D.store.set(SHARED, JSON.stringify(now)); };

    let closed = false;
    const undo = [], timers = new Set(), hear = new Set();
    const emit = (what, arg) => { if (closed) return; for (const fn of hear) { try { fn(what, arg); } catch (e) { console.error(e); } } };
    const clock = (ms, fn) => { const id = setTimeout(() => { timers.delete(id); if (!closed) fn(); }, ms); timers.add(id); return id; };

    // ---- state groups: one hidden marker each, so the deck tells this what it tells Classic
    const G = {}, marks = document.createElement('div'); marks.hidden = true; o.host.appendChild(marks);
    let wired = false;
    for (const g of M.groups) {
      G[g] = { on: false, lit: true, src: '' };
      const el = document.createElement('i'); marks.appendChild(el);
      D.bindControl(el, { group: g, show(on, animate, lit) { G[g] = { on: Boolean(on), lit: lit !== false, src: el.dataset.stateSrc || '' }; if (wired) { emit('group', g); if (g === 'weapons-power') emit('modes'); } } });
    }
    const how = g => { const s = G[g]; if (!s || !s.lit) return 'off'; if (s.src === 'unknown') return 'unknown'; if (!s.on) return 'off'; return s.src === 'game' ? 'on' : 'assumed'; };

    // ---- the record of presses
    const logRows = o.logRows || 6;
    let log = [];
    const logSent = id => { const b = M.btnById[id]; if (!b) return; log = [{ id, btn: b, taken: true }].concat(log).slice(0, logRows); emit('log'); };
    const logRefused = id => { const i = log.findIndex(e => e.id === id && e.taken); if (i >= 0) { log = log.map((e, k) => (k === i ? Object.assign({}, e, { taken: false }) : e)); } modeRefused(id); emit('refused', id); emit('log'); };

    // ---- a button on an element, the deck's way
    const asked = {}, refusals = {};
    const bind = (el, btn, onRefuse) => {
      el.setAttribute('role', 'button'); el.setAttribute('aria-label', tr(btn.label || btn.id));
      D.bindButton(el, btn);
      const fxDeny = el._deny;
      el._deny = () => { try { fxDeny(); } catch (e) { /* its effect is not shown here */ } logRefused(btn.id); if (onRefuse) onRefuse(); };
      if (el._showState) el._showState = () => {};   // the group's marker above does this
    };
    // What a button's control should show: { kind, word, color }.
    // kind: 'off' | 'on' | 'assumed' | 'unknown' | 'asked' | 'unbound'
    const keyState = btn => {
      const color = COLORS.has(btn.color) ? btn.color : '';
      if (btn.unbound) return { kind: 'unbound', word: '', color: 'amber' };
      const g = btn.state && typeof btn.state.group === 'string' ? btn.state.group : '';
      if (g && btn.state.set !== false) {
        const h = how(g);
        if (h === 'unknown') return { kind: 'unknown', word: '', color: '' };
        if (h === 'on') return { kind: 'on', word: typeof btn.state.on === 'string' ? btn.state.on : '', color: color || 'green' };
        if (h === 'assumed') return { kind: 'assumed', word: typeof btn.state.on === 'string' ? btn.state.on : '', color: color || 'green' };
      }
      return asked[btn.id] ? { kind: 'asked', word: '', color } : { kind: 'off', word: '', color, stateful: Boolean(g) };
    };

    // ---- a switch on the deck itself (Landing or Docking): which of a panel's buttons show
    const switchVal = g => { const sw = M.switches[g], v = switchVals[g]; return sw ? (sw.values.includes(v) ? v : sw.values[0]) : v; };
    const flip = sw => { const v = switchVal(sw.group); switchVals[sw.group] = sw.values[(sw.values.indexOf(v) + 1) % sw.values.length]; saveShared(); D.buzz(); emit('switch', sw.group); };
    const shows = e => e.when.every(([g, v]) => switchVal(g) === v);
    const visible = p => p.entries.filter(shows);
    // a panel's sections as they stand now: without what a switch on the deck has put away
    const sections = p => p.sections.filter(shows).map(s => (s.kind === 'keys' ? Object.assign({}, s, { items: s.items.filter(shows) }) : s)).filter(s => s.kind !== 'keys' || s.items.length);
    // ---- the master mode and the operator mode: what the game reports, else what the deck's
    // own presses add up to (set SCM, set NAV, a mode button), else not known. A press of the
    // key that swaps the two says nothing where the mode it swaps from isn't known.
    const modeOf = b => MODE_ACTION[b.scAction] || Object.keys(MODES).find(k => MODES[k].test((b.id + ' ' + (b.label || '')).toLowerCase())) || '';
    const masterOf = b => { const a = b.scAction || '', t = b.label || '';
      return a === 'v_master_mode_set_scm' ? 'scm' : a === 'v_master_mode_set_nav' ? 'nav' : /^v_master_mode_cycle/.test(a) ? 'swap'
        : a ? '' : /scm\s*\/\s*nav/i.test(t) ? 'swap' : /master\W+scm$/i.test(t) ? 'scm' : /master\W+nav$/i.test(t) ? 'nav' : ''; };
    const masterBtn = { scm: null, nav: null, swap: null };
    for (const b of Object.values(M.btnById)) { const m = masterOf(b); if (m && !masterBtn[m]) masterBtn[m] = b; }
    const kept = () => { const m = obj(mem.modes); return Date.now() - (Number(m.at) || 0) < MODES_KEPT_MS ? m : {}; };
    const keep = (mm, op) => { mem.modes = { mm, op, at: Date.now() }; save(); emit('modes'); };
    // { val: 'scm' | 'nav' | '', how: 'on' | 'assumed' | 'unknown' }
    const masterNow = () => (S.mm ? { val: MASTERS[S.mm] ? S.mm : '', how: 'on' } : MASTERS[kept().mm] ? { val: kept().mm, how: 'assumed' } : { val: '', how: 'unknown' });
    const opNow = () => { if (S.op) return { val: S.op, how: 'on' }; const k = kept(), list = MASTERS[masterNow().val]; return k.op && (!list || list.includes(k.op)) ? { val: k.op, how: 'assumed' } : { val: '', how: 'unknown' }; };
    let modeUndo = null;
    const modePress = b => {
      const was = kept(), m = masterOf(b), now = masterNow().val; let to = null;
      if (m === 'swap') { if (now) to = [now === 'scm' ? 'nav' : 'scm', '']; }
      else if (m) to = [m, m === now ? was.op || '' : ''];
      else { const op = modeOf(b), list = MASTERS[now]; if (op && (!list || list.includes(op))) to = [was.mm || '', op]; }
      if (!to) return;
      if (to[0] !== (was.mm || '') && !to[1]) to[1] = MASTER_FIRST[to[0]] || '';
      modeUndo = { id: b.id, mm: was.mm || '', op: was.op || '' }; keep(to[0], to[1]);
    };
    // a press the PC didn't take changed nothing in the game
    const modeRefused = id => { if (modeUndo && modeUndo.id === id) { const u = modeUndo; modeUndo = null; keep(u.mm, u.op); } };
    // Why the game wouldn't act on this button now, as the word its control says, or ''.
    // A master mode counts when it is reported or the deck's own count; an operator mode
    // and a system's power only when the game reports them.
    const powerOff = g => { const st = G[g]; return Boolean(st && st.lit && st.src === 'game' && !st.on); };
    const blocked = b => {
      const a = b.scAction || '', rule = a && NEEDS.find(([re]) => re.test(a)), mm = masterNow().val, sets = MODE_ACTION[a];
      // a button that sets an operator mode needs the master mode that has it
      if (sets && MASTERS[mm] && !MASTERS[mm].includes(sets)) return NEED_WORD[mm === 'scm' ? 'nav' : 'scm'];
      if (!rule) return '';
      const need = rule[1];
      if (need.master && mm && mm !== need.master) return NEED_WORD[need.master];
      if (need.power && powerOff(need.power)) return NEED_WORD[need.power];
      if (need.op && S.op && S.op !== need.op) return NEED_WORD[need.op];
      return '';
    };
    // A mode dial as it stands: the master mode, the buttons that set it, and the operator
    // modes this master mode has (all of them while it isn't known), each with whether it is
    // the mode in force and why it wouldn't take.
    const dial = item => {
      const mm = masterNow(), list = MASTERS[mm.val], op = opNow(), every = [].concat(MASTERS.scm, MASTERS.nav);
      const options = (item.options || []).filter(isBtn).map(b => ({ btn: b, mode: modeOf(b) })).filter(o => !list || !every.includes(o.mode) || list.includes(o.mode))
        .map(o => Object.assign(o, { now: Boolean(op.val) && o.mode === op.val, how: op.how, blocked: blocked(o.btn) }));
      return { master: mm, set: { scm: masterBtn.scm, nav: masterBtn.nav }, options, sig: mm.val + '|' + options.map(o => o.btn.id).join(',') };
    };
    // which mode button the game says is the mode now, among a dial's options
    const modeNow = options => { const re = S.op && MODES[S.op]; return (re && options.find(b => re.test((b.id + ' ' + (b.label || '')).toLowerCase()))) || null; };

    // ---- the gear lever: one pull is one press, then it shows what the gear does
    const gearBtn = M.mech.lever ? M.mech.lever.button : null, gearGroup = gearBtn && gearBtn.state && typeof gearBtn.state.group === 'string' ? gearBtn.state.group : '';
    let transit = false, gearLocal = false;
    const gear = gearBtn ? {
      btn: gearBtn, group: gearGroup, item: M.mech.lever,
      // { how, down, transit }: how sure, where the lever belongs, whether the gear is moving
      state: () => ({ how: gearGroup ? how(gearGroup) : gearLocal ? 'assumed' : 'off', down: gearGroup ? Boolean(G[gearGroup].on) : gearLocal, transit }),
      pull(dir) {
        if (transit || !D.tapStep(gearBtn)) return false;
        transit = true; if (!gearGroup) gearLocal = dir > 0;
        clock(GEAR_MS, () => { transit = false; emit('gear'); });
        emit('gear'); return true;
      },
    } : null;
    if (gearBtn) refusals[gearBtn.id] = () => { transit = false; if (!gearGroup) gearLocal = !gearLocal; emit('gear'); };

    // ---- controls that count presses: the power levels and the fader
    const followers = {};
    const stepsOf = it => (Number.isInteger(it.steps) && it.steps > 0 && it.steps < 13 ? it.steps : 5);
    const counter = (item, i) => {
      if (!item) return null;
      const m = { item, steps: stepsOf(item), sent: 0, last: 0, color: COLORS.has(item.color) ? item.color : '' };
      m.get = () => clamp(Math.round(Number(levels[item.id]) || 0), -m.steps, m.steps);
      m.set = n => { levels[item.id] = clamp(n, -m.steps, m.steps); saveShared(); emit('level', m); };
      // one step per call, at the pace the PC can press; false when it didn't go
      m.step = dir => {
        const next = m.get() + dir, now = performance.now();
        if (Math.abs(next) > m.steps || now - m.last < STEP_GAP_MS || m.sent >= STEPS_PER_DRAG) return false;
        if (!D.tapStep(dir > 0 ? item.up : item.down)) { m.sent = STEPS_PER_DRAG; return false; }   // offline: no more from this drag
        m.last = now; m.sent++; m.set(next); return true;
      };
      m.release = () => { m.sent = 0; };
      m.toggle = i === undefined ? null : M.mech.toggles[i] || null;
      // a step the PC skipped didn't happen: take it back
      refusals[item.up.id] = () => m.set(m.get() - 1); refusals[item.down.id] = () => m.set(m.get() + 1);
      for (const [to, id] of Object.entries(item.follows || {})) if (typeof id === 'string') (followers[id] = followers[id] || []).push(() => m.set(to === 'max' ? m.steps : to === 'min' ? -m.steps : 0));
      return m;
    };
    const power = M.mech.levels.map((lv, i) => counter(lv, i));
    const fader = counter(M.mech.fader);

    // ---- the slide-to-confirm (eject)
    const eject = M.mech.slider ? { btn: M.mech.slider, fire: () => Boolean(D.tapStep(M.mech.slider)) } : null;

    // one hidden marker hears a refusal of any press the mechanisms sent
    { const el = document.createElement('i'); marks.appendChild(el); const ids = Array.from(M.taken).filter(id => !M.mech.toggles.some(b => b && b.id === id));
      D.bindControl(el, { ids, deny(id) { logRefused(id); if (refusals[id]) refusals[id](); } }); }

    // ---- the two connections and the game's readings
    const S = { live: false, pc: true, link: '' };
    const readGame = () => {
      S.pc = Boolean(D.canPress()); S.link = T ? T.link() : ''; S.live = S.link === 'live';
      for (const [k, f] of [['spd', 'speed'], ['alt', 'alt'], ['g', 'g'], ['h2', 'h2'], ['hull', 'hull'], ['shield', 'shield']]) { const v = S.live ? T.get(f) : undefined; S[k] = typeof v === 'number' && isFinite(v) ? v : undefined; }
      const op = S.live && T ? T.get('op') : undefined, mm = S.live && T ? T.get('mm') : undefined, had = (S.mm || '') + '|' + (S.op || '');
      S.op = typeof op === 'string' && op !== 'inactive' ? op : undefined; S.mm = typeof mm === 'string' ? mm : undefined;
      // what the game says is kept, so the dial stands as it was if the connection drops
      if ((S.mm || '') + '|' + (S.op || '') !== had) { const k = kept(), m2 = MASTERS[S.mm] ? S.mm : k.mm || ''; keep(m2, S.op || (m2 === (k.mm || '') ? k.op || '' : MASTER_FIRST[m2] || '')); }
      S.gmax = S.g === undefined ? (S.live ? S.gmax : undefined) : Math.max(S.gmax === undefined ? S.g : S.gmax, S.g);
      emit('game');
    };
    if (T) undo.push(T.on(null, readGame));
    const bodyWatch = new MutationObserver(readGame); bodyWatch.observe(document.body, { attributes: true, attributeFilter: ['class'] }); undo.push(() => bodyWatch.disconnect());
    // What is worth the pilot's eyes right now, most pressing first: { id, text, color }.
    const alerts = () => {
      const out = [];
      if (!S.pc) out.push({ id: 'pc', text: 'Not connected to the PC', color: 'amber' });
      for (const [k, text, color, low] of LOW) if (S[k] !== undefined && low(S[k])) out.push({ id: k, text, color, value: S[k] });
      return out.sort((a, b) => (b.color === 'red') - (a.color === 'red'));
    };

    const C = {
      M, mem, save, how, keyState, bind, switchVal, flip, visible, sections, modeNow, dial, blocked, master: masterNow, gear, power, fader, eject, readings: S, alerts, clock,
      log: () => log,
      on(fn) { hear.add(fn); return () => hear.delete(fn); },
      // the deck says a button's press went out (from any control, here or on a Stream Deck)
      pressed(id) {
        logSent(id);
        if (M.btnById[id]) modePress(M.btnById[id]);
        for (const fn of followers[id] || []) fn();
        asked[id] = true; clock(450, () => { delete asked[id]; emit('asked', id); });
        emit('asked', id);
      },
      start() { wired = true; readGame(); },
      close() { if (closed) return; closed = true; for (const id of timers) clearTimeout(id); timers.clear(); for (const fn of undo) { try { fn(); } catch (e) { /* already gone */ } } hear.clear(); marks.remove(); },
    };
    return C;
  }

  window.DeckCockpit = { read, open, COLORS, LOW };
})();
