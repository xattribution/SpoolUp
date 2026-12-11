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
    const mechAt = pid => Object.keys(mech.at).some(k => mech.at[k] === pid);
    const list = order.map(id => ({ id, title: panels[id].title || id, side: sideOf[id] || '', entries: entriesOf(id) })).filter(p => p.entries.length || mechAt(p.id));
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
      D.bindControl(el, { group: g, show(on, animate, lit) { G[g] = { on: Boolean(on), lit: lit !== false, src: el.dataset.stateSrc || '' }; if (wired) emit('group', g); } });
    }
    const how = g => { const s = G[g]; if (!s || !s.lit) return 'off'; if (s.src === 'unknown') return 'unknown'; if (!s.on) return 'off'; return s.src === 'game' ? 'on' : 'assumed'; };

    // ---- the record of presses
    const logRows = o.logRows || 6;
    let log = [];
    const logSent = id => { const b = M.btnById[id]; if (!b) return; log = [{ id, btn: b, taken: true }].concat(log).slice(0, logRows); emit('log'); };
    const logRefused = id => { const i = log.findIndex(e => e.id === id && e.taken); if (i >= 0) { log = log.map((e, k) => (k === i ? Object.assign({}, e, { taken: false }) : e)); } emit('refused', id); emit('log'); };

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
    const visible = p => p.entries.filter(e => e.when.every(([g, v]) => switchVal(g) === v));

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
      M, mem, save, how, keyState, bind, switchVal, flip, visible, gear, power, fader, eject, readings: S, alerts, clock,
      log: () => log,
      on(fn) { hear.add(fn); return () => hear.delete(fn); },
      // the deck says a button's press went out (from any control, here or on a Stream Deck)
      pressed(id) {
        logSent(id);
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
