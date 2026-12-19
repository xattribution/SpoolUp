// The hand-written half of data/actions.json: what a pilot reads and says for each action, and
// what the game reports about it. build.js adds the mechanical half (default keys, action maps,
// profile keys, triggerability, the SpoolUp 2 voice phrases and translations).
//
// a(id, label, short, icon, cat, extra)
//   extra.t      [es, fr, de] for a label public/i18n.js has no entry for
//   extra.voice  phrases; replaces the SpoolUp 2 ones (old phrases that name one side of a toggle
//                move to that side's explicit action, so every phrase presses one thing)
//   extra.state  {path, on, na} for state the game reports (docs/PROTOCOL.md section 4), or
//                {assumed: group} (plus set: true/false on an explicit on/off action)
//   extra.pair   {on, off} explicit actions for a toggle
//   extra.mode, extra.ms, extra.tone
// The id is the game's action name; SpoolUp 2's button ids are not kept.

const list = [];
const a = (id, label, short, icon, cat, extra = {}) => list.push({ id, label, short, icon, cat, ...extra });

const ifcs = (field) => (on) => ({ path: `ship.ifcs.${field}`, on: [on], na: [-1] });
const DOWN = ['down', 'lowering'];
const UP = ['up', 'raising'];

// A toggle with explicit on/off actions: the toggle, then its two sides.
function trio(toggle, on, off, base, sides) {
  a(toggle, ...base.slice(0, 4), { ...base[4], pair: { on, off } });
  a(on, ...sides[0].slice(0, 4), sides[0][4]);
  a(off, ...sides[1].slice(0, 4), sides[1][4]);
}

// ---------- landing ----------
trio('v_toggle_landing_system', 'v_deploy_landing_system', 'v_retract_landing_system',
  ['Landing Gear', 'Gear', 'gear', 'landing', { state: { path: 'ship.gear', on: DOWN }, voice: ['gear', 'landing gear', 'toggle gear'] }],
  [['Gear Down', 'Gear Dn', 'gear', 'landing', { state: { path: 'ship.gear', on: DOWN }, voice: ['gear down', 'deploy landing gear', 'deploy gear'],
    t: ['Bajar tren', 'Sortir le train', 'Fahrwerk aus'] }],
   ['Gear Up', 'Gear Up', 'gear', 'landing', { state: { path: 'ship.gear', on: UP }, voice: ['gear up', 'retract landing gear', 'retract gear'],
    t: ['Subir tren', 'Rentrer le train', 'Fahrwerk ein'] }]]);
trio('v_vtol_toggle', 'v_vtol_on', 'v_vtol_off',
  ['VTOL', 'VTOL', 'vtol', 'landing', { state: { path: 'ship.vtol', on: DOWN }, voice: ['vtol', 'toggle vtol'], t: ['VTOL', 'VTOL', 'VTOL'] }],
  [['VTOL On', 'VTOL On', 'vtol', 'landing', { state: { path: 'ship.vtol', on: DOWN }, voice: ['vtol on', 'enable vtol'],
    t: ['Activar VTOL', 'Activer le VTOL', 'VTOL an'] }],
   ['VTOL Off', 'VTOL Off', 'vtol', 'landing', { state: { path: 'ship.vtol', on: UP }, voice: ['vtol off', 'disable vtol'],
    t: ['Desactivar VTOL', 'Couper le VTOL', 'VTOL aus'] }]]);
a('v_autoland', 'Auto Land', 'Autoland', 'autoland', 'landing', { t: ['Aterrizaje auto', 'Atterrissage auto', 'Auto-Landung'] });
a('v_atc_request', 'Request Landing', 'ATC', 'atc', 'landing');
a('v_atc_loading_area_request', 'Request Loading', 'Loading', 'cargo', 'landing',
  { voice: ['request loading', 'request cargo loading'], t: ['Solicitar carga', 'Demander le chargement', 'Beladung anfragen'] });
a('v_toggle_docking_request', 'Request Docking', 'Dock', 'docking', 'landing');
a('v_dock_toggle_view', 'Docking Camera', 'Dock Cam', 'dock-camera', 'landing');

// ---------- flight ----------
a('v_flightready', 'Flight Ready', 'Ready', 'flight-ready', 'flight', { tone: 'go', state: { assumed: 'flight-ready' } });
a('v_ifcs_speed_limiter_increment', 'Speed Range +', 'Range +', 'chev-up', 'flight');
a('v_ifcs_speed_limiter_decrement', 'Speed Range −', 'Range −', 'chev-down', 'flight');
a('v_ifcs_speed_limiter_up', 'Speed Limit +', 'Limit +', 'chev-up', 'flight',
  { mode: 'hold', voice: ['raise speed limit'], t: ['Límite de velocidad +', 'Limite de vitesse +', 'Tempolimit +'] });
a('v_ifcs_speed_limiter_down', 'Speed Limit −', 'Limit −', 'chev-down', 'flight',
  { mode: 'hold', voice: ['lower speed limit'], t: ['Límite de velocidad −', 'Limite de vitesse −', 'Tempolimit −'] });
a('v_ifcs_reset_gmeter_max', 'Reset G-Meter', 'G Reset', 'g-force', 'flight',
  { voice: ['reset g meter', 'reset accelerometer'], t: ['Reiniciar medidor G', 'Réinit. le compteur G', 'G-Messer zurücksetzen'] });
trio('v_transform_cycle', 'v_transform_deploy', 'v_transform_retract',
  ['Configuration', 'Config', 'transform', 'flight', { state: { path: 'ship.xform', on: DOWN }, voice: ['cycle configuration', 'transform'],
    t: ['Configuración', 'Configuration', 'Konfiguration'] }],
  [['Expand Config', 'Expand', 'transform', 'flight', { state: { path: 'ship.xform', on: DOWN }, voice: ['expand configuration'],
    t: ['Desplegar configuración', 'Déployer la configuration', 'Konfiguration ausfahren'] }],
   ['Retract Config', 'Retract', 'transform', 'flight', { state: { path: 'ship.xform', on: UP }, voice: ['retract configuration'],
    t: ['Replegar configuración', 'Replier la configuration', 'Konfiguration einfahren'] }]]);

// ---------- IFCS (flight assists) ----------
const coupled = ifcs('coupled');
trio('v_ifcs_vector_decoupling_toggle', 'v_ifcs_vector_decoupling_on', 'v_ifcs_vector_decoupling_off',
  ['Decoupled', 'Decouple', 'decoupled', 'ifcs', { state: coupled(0), voice: ['decoupled', 'decoupled mode', 'toggle decoupled'] }],
  [['Decoupled On', 'Decouple', 'decoupled', 'ifcs', { state: coupled(0), voice: ['decouple', 'decoupled on'],
    t: ['Activar desacoplado', 'Activer le découplé', 'Entkoppelt an'] }],
   ['Decoupled Off', 'Couple', 'decoupled', 'ifcs', { state: coupled(1), voice: ['couple', 'coupled mode', 'decoupled off'],
    t: ['Desactivar desacoplado', 'Couper le découplé', 'Entkoppelt aus'] }]]);
a('v_ifcs_toggle_esp', 'ESP', 'ESP', 'esp', 'ifcs', { state: ifcs('esp')(1), voice: ['esp', 'esp on', 'esp off', 'toggle esp'], t: ['ESP', 'ESP', 'ESP'] });

// The IFCS toggles with explicit on/off actions: [toggle, on, off, field, label, short, icon,
// on/off shorts, voice word, [es, fr, de] for the toggle, the "on" and the "off" label].
const assists = [
  ['v_ifcs_toggle_gforce_safety', 'v_ifcs_gsafe_on', 'v_ifcs_gsafe_off', 'gsafe', 'G-Safety', 'G-Safe', 'g-force', ['G On', 'G Off'],
    ['g safety', 'g force safety'], null,
    ['Activar seguridad G', 'Activer la sécurité G', 'G-Sicherung an'], ['Desactivar seguridad G', 'Couper la sécurité G', 'G-Sicherung aus']],
  ['v_ifcs_speed_limiter_toggle', 'v_ifcs_speed_limiter_on', 'v_ifcs_speed_limiter_off', 'limiter', 'Speed Limiter', 'Limiter', 'speed', ['Lim On', 'Lim Off'],
    ['speed limiter'], null,
    ['Activar limitador', 'Activer le limiteur', 'Tempolimit an'], ['Desactivar limitador', 'Couper le limiteur', 'Tempolimit aus']],
  ['v_ifcs_throttle_swap_mode', 'v_ifcs_throttle_set_sticky', 'v_ifcs_throttle_set_normal', 'cruise', 'Cruise Mode', 'Cruise', 'cruise', ['Crz On', 'Crz Off'],
    ['cruise', 'cruise mode'], ['Modo crucero', 'Mode croisière', 'Tempomat'],
    ['Activar crucero', 'Activer la croisière', 'Tempomat an'], ['Desactivar crucero', 'Couper la croisière', 'Tempomat aus']],
  ['v_ifcs_gravity_compensation_toggle', 'v_ifcs_gravity_compensation_on', 'v_ifcs_gravity_compensation_off', 'gcomp', 'Gravity Comp', 'Grav Cmp', 'gravity', ['Grav On', 'Grav Off'],
    ['gravity compensation'], ['Compensación de gravedad', 'Compensation de gravité', 'Schwerkraftausgleich'],
    ['Activar comp. gravedad', 'Activer la comp. gravité', 'Schwerkraftausgleich an'], ['Desactivar comp. gravedad', 'Couper la comp. gravité', 'Schwerkraftausgleich aus']],
  ['v_ifcs_proximity_assist_toggle', 'v_ifcs_proximity_assist_on', 'v_ifcs_proximity_assist_off', 'prox', 'Proximity Assist', 'Prox', 'proximity', ['Prox On', 'Prox Off'],
    ['proximity assist'], ['Asistencia de proximidad', 'Assistance de proximité', 'Annäherungsassistent'],
    ['Activar proximidad', 'Activer la proximité', 'Annäherung an'], ['Desactivar proximidad', 'Couper la proximité', 'Annäherung aus']],
  ['v_ifcs_stability_toggle', 'v_ifcs_stability_on', 'v_ifcs_stability_off', 'stability', 'Stability', 'Stabil.', 'stability', ['Stab On', 'Stab Off'],
    ['stability assist', 'stability'], ['Estabilidad', 'Stabilité', 'Stabilität'],
    ['Activar estabilidad', 'Activer la stabilité', 'Stabilität an'], ['Desactivar estabilidad', 'Couper la stabilité', 'Stabilität aus']],
  ['v_ifcs_core_toggle', 'v_ifcs_core_on', 'v_ifcs_core_off', 'core', 'IFCS Core', 'Core', 'ifcs', ['Core On', 'Core Off'],
    ['flight computer', 'ifcs core'], ['Núcleo IFCS', 'Cœur IFCS', 'IFCS-Kern'],
    ['Activar núcleo IFCS', 'Activer le cœur IFCS', 'IFCS-Kern an'], ['Desactivar núcleo IFCS', 'Couper le cœur IFCS', 'IFCS-Kern aus']],
  ['v_ifcs_wind_compensation_toggle', 'v_ifcs_wind_compensation_on', 'v_ifcs_wind_compensation_off', 'wind', 'Wind Comp', 'Wind', 'wind', ['Wind On', 'Wind Off'],
    ['wind compensation'], ['Compensación de viento', 'Compensation du vent', 'Windausgleich'],
    ['Activar comp. viento', 'Activer la comp. vent', 'Windausgleich an'], ['Desactivar comp. viento', 'Couper la comp. vent', 'Windausgleich aus']],
  ['v_ifcs_command_toggle', 'v_ifcs_command_on', 'v_ifcs_command_off', 'command', 'IFCS Command', 'Command', 'command', ['Cmd On', 'Cmd Off'],
    ['command mode', 'ifcs command'], ['Comando IFCS', 'Commande IFCS', 'IFCS-Befehl'],
    ['Activar comando IFCS', 'Activer la commande IFCS', 'IFCS-Befehl an'], ['Desactivar comando IFCS', 'Couper la commande IFCS', 'IFCS-Befehl aus']],
];
for (const [toggle, on, off, field, label, short, icon, [sOn, sOff], words, tT, tOn, tOff] of assists) {
  const st = ifcs(field);
  const careful = field === 'core' ? { tone: 'caution' } : {};
  trio(toggle, on, off,
    [label, short, icon, 'ifcs', { state: st(1), voice: [...words, ...words.map((w) => `toggle ${w}`)], ...careful, ...(tT ? { t: tT } : {}) }],
    [[`${label.replace('Proximity', 'Prox')} On`, sOn, icon, 'ifcs', { state: st(1), voice: words.map((w) => `${w} on`), t: tOn }],
     [`${label.replace('Proximity', 'Prox')} Off`, sOff, icon, 'ifcs', { state: st(0), voice: words.map((w) => `${w} off`), t: tOff, ...careful }]]);
}

// ---------- modes ----------
a('v_master_mode_cycle_long', 'SCM / NAV', 'SCM/NAV', 'scm-nav', 'modes',
  { mode: 'timed', ms: 400, state: { path: 'ship.mm', on: ['nav'] }, pair: { on: 'v_master_mode_set_nav', off: 'v_master_mode_set_scm' },
    t: ['SCM / NAV', 'SCM / NAV', 'SCM / NAV'] });
a('v_master_mode_cycle', 'Master Mode', 'Mode', 'scm-nav', 'modes',
  { state: { path: 'ship.mm', on: ['nav'] }, pair: { on: 'v_master_mode_set_nav', off: 'v_master_mode_set_scm' },
    voice: ['cycle master mode', 'next master mode'], t: ['Modo maestro', 'Mode maître', 'Hauptmodus'] });
a('v_master_mode_set_scm', 'Master: SCM', 'SCM', 'speed', 'modes', { state: { path: 'ship.mm', on: ['scm'] } });
a('v_master_mode_set_nav', 'Master: NAV', 'NAV', 'quantum-mode', 'modes', { state: { path: 'ship.mm', on: ['nav'] } });
const op = (mode) => ({ path: 'me.op', on: [mode] });
a('v_set_flight_mode', 'Flight Mode', 'Flight', 'ship', 'modes', { state: op('flight') });
a('v_set_guns_mode', 'Guns Mode', 'Guns', 'power-weapons', 'modes', { state: op('combat') });
a('v_set_missile_mode', 'Missile Mode', 'Missiles', 'missile', 'modes', { state: op('missile') });
a('v_set_quantum_mode', 'Quantum Mode', 'Quantum', 'quantum-mode', 'modes', { state: op('qnav') });
a('v_set_scan_mode', 'Scan Mode', 'Scan', 'scanning', 'modes', { state: op('scan') });
a('v_set_mining_mode', 'Mining Mode', 'Mining', 'mining', 'modes', { state: op('mining'), voice: ['mining mode'] });
a('v_set_salvage_mode', 'Salvage Mode', 'Salvage', 'salvage', 'modes', { state: op('salvage') });
a('v_set_refuel_mode', 'Refuel Mode', 'Refuel', 'fuel', 'modes',
  { state: op('refuel'), voice: ['refuel mode', 'refueling mode'], t: ['Modo repostaje', 'Mode ravitaillement', 'Betankungsmodus'] });
a('v_operator_mode_cycle_forward', 'Next Operator Mode', 'Next Op', 'cycle', 'modes',
  { voice: ['next operator mode', 'next mode'], t: ['Modo operador siguiente', 'Mode opérateur suivant', 'Nächster Bedienmodus'] });
a('v_operator_mode_cycle_back', 'Prev Operator Mode', 'Prev Op', 'cycle', 'modes',
  { voice: ['previous operator mode', 'previous mode'], t: ['Modo operador anterior', 'Mode opérateur précédent', 'Vorheriger Bedienmodus'] });

// ---------- power ----------
const pw = (field) => (on) => ({ path: `ship.power.${field}`, on: [on] });
trio('v_power_toggle', 'v_power_set_on', 'v_power_set_off',
  ['Power', 'Power', 'power', 'power', { tone: 'caution', state: pw('plants')(true), voice: ['power', 'toggle power'] }],
  [['Power On', 'Pwr On', 'power', 'power', { tone: 'go', state: pw('plants')(true), voice: ['power on'],
    t: ['Encender energía', "Allumer l'énergie", 'Energie an'] }],
   ['Power Off', 'Pwr Off', 'power', 'power', { tone: 'danger', state: pw('plants')(false), voice: ['power off'],
    t: ['Apagar energía', "Couper l'énergie", 'Energie aus'] }]]);
const powers = [
  ['v_power_toggle_weapons', 'v_power_set_weapons_on', 'v_power_set_weapons_off', 'weapons', 'Weapons', 'WEP', 'power-weapons',
    ['toggle weapons'], ['weapons on', 'enable weapons'], ['weapons off', 'disable weapons'],
    ['Energía de armas', 'Énergie des armes', 'Waffenenergie'], ['Encender armas', 'Activer les armes', 'Waffen an'], ['Apagar armas', 'Couper les armes', 'Waffen aus']],
  ['v_power_toggle_thrusters', 'v_power_set_thrusters_on', 'v_power_set_thrusters_off', 'engines', 'Thrusters', 'THR', 'power-engines',
    ['engines', 'toggle engines', 'toggle thrusters'], ['engines on', 'turn on engines', 'thrusters on'], ['engines off', 'turn off engines', 'thrusters off'],
    ['Energía de propulsores', 'Énergie des propulseurs', 'Triebwerksenergie'], ['Encender propulsores', 'Activer les propulseurs', 'Triebwerke an'],
    ['Apagar propulsores', 'Couper les propulseurs', 'Triebwerke aus']],
  ['v_power_toggle_shields', 'v_power_set_shields_on', 'v_power_set_shields_off', 'shgen', 'Shields', 'SHLD', 'power-shields',
    ['toggle shields'], ['shields on', 'enable shields'], ['shields off', 'disable shields'],
    ['Energía de escudos', 'Énergie des boucliers', 'Schildenergie'], ['Encender escudos', 'Activer les boucliers', 'Schilde an'], ['Apagar escudos', 'Couper les boucliers', 'Schilde aus']],
];
for (const [toggle, on, off, field, name, short, icon, vT, vOn, vOff, tT, tOn, tOff] of powers) {
  const st = pw(field);
  trio(toggle, on, off,
    [{ Weapons: 'Weapons Power', Thrusters: 'Thruster Power', Shields: 'Shield Power' }[name], short, icon, 'power',
      { state: st(true), voice: vT, t: tT }],
    [[`${name} On`, `${short} On`, icon, 'power', { state: st(true), voice: vOn, t: tOn }],
     [`${name} Off`, `${short} Off`, icon, 'power', { state: st(false), voice: vOff, t: tOff }]]);
}
for (const [sys, name, short] of [['weapons', 'Weapons', 'WEP'], ['engine', 'Thrusters', 'THR'], ['shields', 'Shields', 'SHLD']]) {
  const id = (s) => `v_engineering_assignment_${sys}_${s}`;
  a(id('max'), `Max ${name}`, `${short} Max`, 'chev-max', 'power', { mode: 'timed', ms: 900 });
  a(id('increase'), `${name} +`, `${short} +`, 'chev-up', 'power');
  a(id('decrease'), `${name} −`, `${short} −`, 'chev-down', 'power');
  a(id('min'), `Min ${name}`, `${short} Min`, 'chev-min', 'power', { mode: 'timed', ms: 900 });
}
a('v_engineering_assignment_reset', 'Reset Power', 'Reset', 'power-reset', 'power',
  { t: ['Reiniciar energía', "Réinit. l'énergie", 'Energie zurücksetzen'] });
a('v_power_throttle_up', 'Power Throttle +', 'Power +', 'power-up', 'power');
a('v_power_throttle_down', 'Power Throttle −', 'Power −', 'power-down', 'power');

// ---------- shields ----------
a('v_shield_raise_level_forward', 'Shields Front', 'Front', 'shield-front', 'shields');
a('v_shield_raise_level_back', 'Shields Back', 'Back', 'shield-back', 'shields');
a('v_shield_raise_level_left', 'Shields Left', 'Left', 'shield-left', 'shields');
a('v_shield_raise_level_right', 'Shields Right', 'Right', 'shield-right', 'shields');
a('v_shield_raise_level_up', 'Shields Top', 'Top', 'shield-top', 'shields');
a('v_shield_raise_level_down', 'Shields Bottom', 'Bottom', 'shield-bottom', 'shields');
a('v_shield_reset_level', 'Shields Reset', 'Reset', 'shield', 'shields');

// ---------- targeting ----------
for (const [kind, label, next, prev, icon] of [
  ['hostile', 'Hostile', 'Hostile', 'Prev Hst', 'hostile'], ['attacker', 'Attacker', 'Attacker', 'Prev Atk', 'attacker'],
  ['friendly', 'Friendly', 'Friendly', 'Prev Fr', 'friendly'], ['all', 'Any', 'Any', 'Prev Any', 'any'],
  ['in_view', 'In View', 'In View', 'Prev Vw', 'view'], ['subitem', 'Subtarget', 'Subtgt', 'Prev Sub', 'sub'],
]) {
  a(`v_target_cycle_${kind}_fwd`, `Next ${label}`, next, `next-${icon}`, 'targeting');
  a(`v_target_cycle_${kind}_back`, `Prev ${label}`, prev, `prev-${icon}`, 'targeting');
}
for (const n of [1, 2, 3]) a(`v_target_toggle_pin_index_${n}`, `Pin Target ${n}`, `Pin ${n}`, `pin-${n}`, 'targeting');
a('v_target_unlock', 'Unlock Target', 'Unlock', 'target-unlock', 'targeting');

// ---------- countermeasures ----------
a('v_weapon_countermeasure_decoy_launch', 'Decoy', 'Decoy', 'decoy', 'countermeasures');
a('v_weapon_countermeasure_noise_launch', 'Noise', 'Noise', 'noise', 'countermeasures');
a('v_weapon_countermeasure_decoy_launch_panic', 'Panic Decoys', 'Panic', 'decoy', 'countermeasures');
a('v_weapon_countermeasure_decoy_burst_increase', 'Decoy Burst +', 'Burst +', 'burst-up', 'countermeasures');
a('v_weapon_countermeasure_decoy_burst_decrease', 'Decoy Burst −', 'Burst −', 'burst-down', 'countermeasures');

// ---------- weapons ----------
a('v_weapon_launch_missile', 'Launch Missile', 'Missile', 'missile', 'weapons');
a('v_weapon_increase_max_missiles', 'More Missiles', 'Msl +', 'missile-more', 'weapons');
a('v_weapon_decrease_max_missiles', 'Fewer Missiles', 'Msl −', 'missile-fewer', 'weapons');
a('v_weapon_reset_max_missiles', 'Reset Missiles', 'Msl Rst', 'missile-reset', 'weapons');
for (const n of [1, 2, 3]) a(`v_enter_remote_turret_${n}`, `Remote Turret ${n}`, `Turret ${n}`, 'turret', 'weapons');
trio('v_weapon_gimbals_state_toggle', 'v_weapon_gimbals_state_set_locked', 'v_weapon_gimbals_state_set_unlocked',
  ['Gimbal Lock', 'Gimbal', 'gimbal', 'weapons', { state: { path: 'weapons.gimbalsLocked', on: [true] }, voice: ['gimbal lock', 'toggle gimbals'],
    t: ['Bloqueo de cardán', 'Verrou des cardans', 'Gimbal-Sperre'] }],
  [['Lock Gimbals', 'Gmb Lock', 'gimbal', 'weapons', { state: { path: 'weapons.gimbalsLocked', on: [true] }, voice: ['lock gimbals'],
    t: ['Bloquear cardán', 'Verrouiller les cardans', 'Gimbals sperren'] }],
   ['Unlock Gimbals', 'Gmb Free', 'gimbal', 'weapons', { state: { path: 'weapons.gimbalsLocked', on: [false] }, voice: ['unlock gimbals'],
    t: ['Liberar cardán', 'Libérer les cardans', 'Gimbals lösen'] }]]);
trio('v_weapon_staggered_fire_toggle', 'v_weapon_staggered_fire_on', 'v_weapon_staggered_fire_off',
  ['Staggered Fire', 'Stagger', 'stagger', 'weapons', { state: { path: 'weapons.staggered', on: [true] }, voice: ['staggered fire', 'toggle staggered fire'],
    t: ['Fuego escalonado', 'Tir échelonné', 'Gestaffeltes Feuer'] }],
  [['Stagger On', 'Stag On', 'stagger', 'weapons', { state: { path: 'weapons.staggered', on: [true] }, voice: ['staggered fire on'],
    t: ['Activar escalonado', "Activer l'échelonné", 'Staffelung an'] }],
   ['Stagger Off', 'Stag Off', 'stagger', 'weapons', { state: { path: 'weapons.staggered', on: [false] }, voice: ['staggered fire off'],
    t: ['Desactivar escalonado', "Couper l'échelonné", 'Staffelung aus'] }]]);
// PIP and gunnery options: the game sends these (WeaponsFrame.settings) but the SpoolUp 3 state
// tree does not carry them, so they stay assumed.
const assumedTrio = (toggle, on, off, group, base, sides) => trio(toggle, on, off,
  [...base.slice(0, 4), { ...base[4], state: { assumed: group } }],
  [[...sides[0].slice(0, 4), { ...sides[0][4], state: { assumed: group, set: true } }],
   [...sides[1].slice(0, 4), { ...sides[1][4], state: { assumed: group, set: false } }]]);
assumedTrio('v_weapon_pip_toggle_lead_lag', 'v_weapon_pip_set_lag', 'v_weapon_pip_set_lead', 'lag-pips',
  ['Lead / Lag Pips', 'Lead/Lag', 'pip', 'weapons', {}],
  [['Lag Pips', 'Lag', 'pip', 'weapons', { voice: ['lag pips'], t: ['Marcas de retraso', 'Repères de retard', 'Nachlaufmarken'] }],
   ['Lead Pips', 'Lead', 'pip', 'weapons', { voice: ['lead pips'], t: ['Marcas de avance', "Repères d'avance", 'Vorhaltemarken'] }]]);
assumedTrio('v_weapon_pip_combination_type_toggle', 'v_weapon_pip_combination_type_set_combined_weapon_group',
  'v_weapon_pip_combination_type_set_single', 'pip-grouped',
  ['Pip Grouping', 'Pip Grp', 'pip', 'weapons', { voice: ['pip grouping', 'toggle pip grouping'], t: ['Agrupar marcas', 'Groupement des repères', 'Marken gruppieren'] }],
  [['Pips per Type', 'Pip Type', 'pip', 'weapons', { voice: ['pips per type', 'one pip per weapon type'],
    t: ['Marcas por tipo', 'Repères par type', 'Marken je Typ'] }],
   ['Pips per Weapon', 'Pip Wpn', 'pip', 'weapons', { voice: ['pips per weapon', 'one pip per weapon'],
    t: ['Marcas por arma', 'Repères par arme', 'Marken je Waffe'] }]]);
assumedTrio('v_weapon_pip_fade_toggle', 'v_weapon_pip_fade_on', 'v_weapon_pip_fade_off', 'pip-fade',
  ['Pip Fading', 'Pip Fade', 'pip', 'weapons', { voice: ['pip fading', 'toggle pip fading'],
    t: ['Difuminado de marcas', 'Fondu des repères', 'Markenausblendung'] }],
  [['Pip Fading On', 'Fade On', 'pip', 'weapons', { voice: ['pip fading on'], t: ['Activar difuminado', 'Activer le fondu', 'Ausblendung an'] }],
   ['Pip Fading Off', 'Fade Off', 'pip', 'weapons', { voice: ['pip fading off'], t: ['Desactivar difuminado', 'Couper le fondu', 'Ausblendung aus'] }]]);
assumedTrio('v_weapon_pip_prec_line_toggle', 'v_weapon_pip_prec_line_on', 'v_weapon_pip_prec_line_off', 'pip-lines',
  ['Precision Lines', 'Prec Ln', 'pip', 'weapons', { voice: ['precision lines', 'toggle precision lines'],
    t: ['Líneas de precisión', 'Lignes de précision', 'Präzisionslinien'] }],
  [['Prec Lines On', 'Prec On', 'pip', 'weapons', { voice: ['precision lines on'], t: ['Activar líneas', 'Activer les lignes', 'Linien an'] }],
   ['Prec Lines Off', 'Prec Off', 'pip', 'weapons', { voice: ['precision lines off'], t: ['Desactivar líneas', 'Couper les lignes', 'Linien aus'] }]]);
assumedTrio('v_weapon_ui_scale_toggle', 'v_weapon_ui_scale_on', 'v_weapon_ui_scale_off', 'gun-zoom',
  ['Gunnery Zoom', 'Zoom', 'magnify', 'weapons', { voice: ['gunnery zoom', 'toggle gunnery zoom'],
    t: ['Zoom de artillería', 'Zoom de visée', 'Zielvergrößerung'] }],
  [['Gunnery Zoom On', 'Zoom On', 'magnify', 'weapons', { voice: ['gunnery zoom on'], t: ['Activar zoom', 'Activer le zoom', 'Vergrößerung an'] }],
   ['Gunnery Zoom Off', 'Zoom Off', 'magnify', 'weapons', { voice: ['gunnery zoom off'], t: ['Desactivar zoom', 'Couper le zoom', 'Vergrößerung aus'] }]]);

// ---------- quantum ----------
a('v_toggle_qdrive_engagement', 'Engage Quantum', 'Engage', 'quantum-jump', 'quantum');

// ---------- scanning ----------
a('v_invoke_ping', 'Radar Ping', 'Ping', 'scan-ping', 'scanning');
a('v_scanning_trigger_scan', 'Activate Scan', 'Scan', 'scanning', 'scanning',
  { mode: 'hold', voice: ['scan', 'start scan'], t: ['Activar escaneo', 'Lancer le scan', 'Scan starten'] });
a('v_inc_scan_focus_level', 'Scan Angle +', 'Angle +', 'chev-up', 'scanning',
  { voice: ['widen scan', 'scan angle up'], t: ['Ángulo de escaneo +', 'Angle de scan +', 'Scanwinkel +'] });
a('v_dec_scan_focus_level', 'Scan Angle −', 'Angle −', 'chev-down', 'scanning',
  { voice: ['narrow scan', 'scan angle down'], t: ['Ángulo de escaneo −', 'Angle de scan −', 'Scanwinkel −'] });

// ---------- mining ----------
a('v_toggle_mining_laser_fire', 'Fire Laser', 'Fire', 'laser', 'mining');
a('v_toggle_mining_laser_type', 'Fracture / Extract', 'Frac/Ext', 'swap', 'mining');
a('v_increase_mining_throttle', 'Laser Power +', 'Laser +', 'chev-up', 'mining');
a('v_decrease_mining_throttle', 'Laser Power −', 'Laser −', 'chev-down', 'mining');
for (const n of [1, 2, 3]) a(`v_mining_use_consumable${n}`, `Module ${n}`, `Module ${n}`, 'module', 'mining');
a('v_mining_use_permanent_modifier', 'Beam High / Low', 'Beam H/L', 'laser', 'mining',
  { voice: ['beam high low', 'switch beam power'], t: ['Haz alto / bajo', 'Faisceau haut / bas', 'Strahl hoch / niedrig'] });
a('v_jettison_volatile_cargo', 'Jettison Cargo', 'Jettison', 'jettison', 'mining', { tone: 'danger' });

// ---------- salvage ----------
a('v_salvage_cycle_modifiers_left', 'Modifier Left', 'Mod L', 'chev-left', 'salvage');
a('v_salvage_cycle_modifiers_right', 'Modifier Right', 'Mod R', 'chev-right', 'salvage');
a('v_salvage_cycle_modifiers_focused', 'Modifier Focused', 'Mod Foc', 'cycle', 'salvage',
  { voice: ['cycle focused modifier'], t: ['Modificador enfocado', 'Modificateur ciblé', 'Modifikator gewählt'] });
a('v_salvage_cycle_modifiers_structural', 'Structural Mode', 'Struct', 'cycle', 'salvage',
  { voice: ['structural mode', 'cycle structural mode'], t: ['Modo estructural', 'Mode structurel', 'Strukturmodus'] });
a('v_salvage_increase_beam_spacing', 'Beam Spacing +', 'Space +', 'chev-up', 'salvage');
a('v_salvage_decrease_beam_spacing', 'Beam Spacing −', 'Space −', 'chev-down', 'salvage');
a('v_salvage_toggle_beam_spacing_axis', 'Beam Axis', 'Axis', 'swap', 'salvage',
  { voice: ['beam axis', 'switch beam axis'], t: ['Eje del haz', 'Axe du faisceau', 'Strahlachse'] });
a('v_salvage_focus_left', 'Focus Left Head', 'Focus L', 'salvage-focus-left', 'salvage');
a('v_salvage_focus_all_heads', 'Focus All Heads', 'Foc All', 'salvage-focus-all', 'salvage');
a('v_salvage_focus_right', 'Focus Right Head', 'Focus R', 'salvage-focus-right', 'salvage');
a('v_salvage_focus_fracture', 'Focus Fracture', 'Fracture', 'salvage', 'salvage',
  { voice: ['focus fracture', 'fracture tool'], t: ['Enfocar fractura', 'Cibler la fracture', 'Bruchwerkzeug wählen'] });
a('v_salvage_focus_disintegrate', 'Focus Disintegrate', 'Disinteg', 'salvage', 'salvage',
  { voice: ['focus disintegrate', 'disintegration tool'], t: ['Enfocar desintegración', 'Cibler la désintégration', 'Zersetzer wählen'] });
a('v_salvage_toggle_fire_left', 'Fire Left Head', 'Fire L', 'salvage-fire-left', 'salvage');
a('v_salvage_toggle_fire_right', 'Fire Right Head', 'Fire R', 'salvage-fire-right', 'salvage');
a('v_salvage_toggle_gimbal_mode', 'Salvage Gimbal', 'Gimbal', 'gimbal', 'salvage',
  { voice: ['salvage gimbal', 'toggle salvage gimbal'], t: ['Cardán de recuperación', 'Cardan de récupération', 'Bergungs-Gimbal'] });
a('v_salvage_reset_gimbal', 'Reset Gimbal', 'Gmb Rst', 'gimbal', 'salvage',
  { voice: ['reset gimbal', 'center gimbal'], t: ['Reiniciar cardán', 'Réinit. le cardan', 'Gimbal zurücksetzen'] });
a('tractor_beam_vehicle_increase_distance', 'Tractor Distance +', 'Tract +', 'tractor-push', 'salvage',
  { voice: ['tractor beam out', 'push tractor beam'], t: ['Distancia tractor +', 'Distance tracteur +', 'Traktorabstand +'] });
a('tractor_beam_vehicle_decrease_distance', 'Tractor Distance −', 'Tract −', 'tractor-pull', 'salvage',
  { voice: ['tractor beam in', 'pull tractor beam'], t: ['Distancia tractor −', 'Distance tracteur −', 'Traktorabstand −'] });

// ---------- doors ----------
trio('v_toggle_all_doors', 'v_open_all_doors', 'v_close_all_doors',
  ['Doors', 'Doors', 'doors', 'doors', { state: { path: 'ship.doors.open', on: [true] }, voice: ['doors', 'toggle doors'] }],
  [['Open Doors', 'Open', 'doors', 'doors', { state: { path: 'ship.doors.open', on: [true] }, voice: ['open doors', 'open all doors'] }],
   ['Close Doors', 'Close', 'doors', 'doors', { state: { path: 'ship.doors.open', on: [false] }, voice: ['close doors', 'close all doors'] }]]);
trio('v_toggle_all_doorlocks', 'v_lock_all_doors', 'v_unlock_all_doors',
  ['Door Locks', 'Locks', 'lock', 'doors', { state: { path: 'ship.doors.locked', on: [true] }, voice: ['door locks', 'toggle door locks'],
    t: ['Cierre de puertas', 'Verrou des portes', 'Türverriegelung'] }],
  [['Lock Doors', 'Lock', 'lock', 'doors', { state: { path: 'ship.doors.locked', on: [true] }, voice: ['lock doors', 'lock all doors'] }],
   ['Unlock Doors', 'Unlock', 'unlock', 'doors', { state: { path: 'ship.doors.locked', on: [false] }, voice: ['unlock doors', 'unlock all doors'] }]]);
assumedTrio('v_toggle_all_portlocks', 'v_lock_all_ports', 'v_unlock_all_ports', 'port-locks',
  ['Port Locks', 'Ports', 'port-lock', 'doors', { voice: ['port locks', 'toggle port locks'] }],
  [['Lock Ports', 'Lock Prt', 'port-lock', 'doors', { voice: ['lock ports'], t: ['Bloquear puertos', 'Verrouiller les ports', 'Ports sperren'] }],
   ['Unlock Ports', 'Unlk Prt', 'port-lock', 'doors', { voice: ['unlock ports'], t: ['Desbloquear puertos', 'Déverrouiller les ports', 'Ports entsperren'] }]]);

// ---------- lights ----------
trio('v_lights', 'v_lights_on', 'v_lights_off',
  ['Lights', 'Lights', 'lights', 'lights', { state: { path: 'ship.lights', on: [true] }, voice: ['lights', 'toggle lights'] }],
  [['Lights On', 'Lts On', 'lights', 'lights', { state: { path: 'ship.lights', on: [true] }, voice: ['lights on'],
    t: ['Encender luces', 'Allumer les phares', 'Licht an'] }],
   ['Lights Off', 'Lts Off', 'lights', 'lights', { state: { path: 'ship.lights', on: [false] }, voice: ['lights off'],
    t: ['Apagar luces', 'Éteindre les phares', 'Licht aus'] }]]);
trio('v_light_amplification_toggle', 'v_light_amplification_on', 'v_light_amplification_off',
  ['Light Amp', 'LightAmp', 'light-amp', 'lights', { state: { path: 'ship.ifcs.lamp', on: [true] }, voice: ['light amp', 'night vision', 'toggle light amp'] }],
  [['Light Amp On', 'Amp On', 'light-amp', 'lights', { state: { path: 'ship.ifcs.lamp', on: [true] }, voice: ['light amp on', 'night vision on'],
    t: ['Activar ampl. de luz', "Activer l'ampli. lumière", 'Restlicht an'] }],
   ['Light Amp Off', 'Amp Off', 'light-amp', 'lights', { state: { path: 'ship.ifcs.lamp', on: [false] }, voice: ['light amp off', 'night vision off'],
    t: ['Desactivar ampl. de luz', "Couper l'ampli. lumière", 'Restlicht aus'] }]]);
a('toggle_flashlight', 'Flashlight', 'Light', 'flashlight', 'lights',
  { state: { assumed: 'flashlight' }, voice: ['flashlight', 'toggle flashlight'], t: ['Linterna', 'Lampe torche', 'Taschenlampe'] });

// ---------- comms ----------
a('foip_pushtotalk', 'Push to Talk', 'PTT', 'push-to-talk', 'comms');
a('foip_pushtotalk_proximity', 'Proximity PTT', 'Prox PTT', 'voip', 'comms');
a('foip_cyclechannel', 'Voice Channel', 'Channel', 'voice-channel', 'comms');
a('v_target_hail', 'Hail Target', 'Hail', 'hail', 'comms');
a('ui_notification_accept', 'Accept Invite', 'Accept', 'check', 'comms');
a('ui_notification_decline', 'Decline Invite', 'Decline', 'close', 'comms');
a('toggle_chat', 'Chat', 'Chat', 'chat', 'comms', { t: ['Chat', 'Chat', 'Chat'] });
a('toggle_contact', 'Contacts', 'Contacts', 'contacts', 'comms');

// ---------- view ----------
a('v_view_look_behind', 'Look Behind', 'Behind', 'look-back', 'view');
a('thirdperson', '3rd Person', '3rd Pers', 'camera', 'view');
a('foip_viewownplayer', 'Selfie Cam', 'Selfie', 'camera', 'view',
  { mode: 'hold', voice: ['selfie cam'], t: ['Cámara selfi', 'Caméra selfie', 'Selfie-Kamera'] });
a('headtrack_enabled', 'Head Tracking', 'HeadTrk', 'headtrack', 'view',
  { state: { assumed: 'headtrack' }, voice: ['head tracking', 'toggle head tracking'], t: ['Seguimiento de cabeza', 'Suivi de tête', 'Headtracking'] });
a('headtrack_recenter_device', 'Recenter Tracking', 'Recenter', 'recenter', 'view',
  { voice: ['recenter tracking', 'recenter head tracking'], t: ['Recentrar seguimiento', 'Recentrer le suivi', 'Tracking zentrieren'] });
a('hmd_toggle', 'VR Mode', 'VR', 'vr', 'view',
  { tone: 'caution', state: { assumed: 'vr' }, voice: ['vr mode', 'toggle vr'], t: ['Modo VR', 'Mode VR', 'VR-Modus'] });
a('hmd_recenter', 'Recenter VR', 'VR Ctr', 'recenter', 'view', { voice: ['recenter vr'], t: ['Recentrar VR', 'Recentrer la VR', 'VR zentrieren'] });
a('hmd_theater_mode_toggle', 'VR Theater Mode', 'Theater', 'vr', 'view',
  { state: { assumed: 'vr-theater' }, voice: ['theater mode', 'vr theater mode'], t: ['Modo cine VR', 'Mode cinéma VR', 'VR-Kinomodus'] });

// ---------- interface ----------
a('mobiglas', 'mobiGlas', 'mobiGlas', 'mobiglas', 'interface', { t: ['mobiGlas', 'mobiGlas', 'mobiGlas'] });
a('v_starmap', 'Star Map', 'Map', 'starmap', 'interface');
a('pc_pit_inventory', 'Inventory', 'Inv', 'inventory', 'interface');
a('pc_personal_thought', 'Inner Thought', 'Thought', 'thought', 'interface');
assumedTrio('v_flight_advanced_hud_toggle', 'v_flight_advanced_hud_on', 'v_flight_advanced_hud_off', 'adv-hud',
  ['Advanced HUD', 'Adv HUD', 'hud', 'interface', { voice: ['advanced hud', 'toggle advanced hud'], t: ['HUD avanzado', 'HUD avancé', 'Erweitertes HUD'] }],
  [['Advanced HUD On', 'HUD On', 'hud', 'interface', { voice: ['advanced hud on'],
    t: ['Activar HUD avanzado', 'Activer le HUD avancé', 'Erweitertes HUD an'] }],
   ['Advanced HUD Off', 'HUD Off', 'hud', 'interface', { voice: ['advanced hud off'],
    t: ['Desactivar HUD avanzado', 'Couper le HUD avancé', 'Erweitertes HUD aus'] }]]);

// ---------- on foot ----------
a('toggleEquipHelmet', 'Helmet', 'Helmet', 'helmet', 'foot',
  { tone: 'caution', state: { assumed: 'helmet' }, voice: ['helmet', 'toggle helmet'], t: ['Casco', 'Casque', 'Helm'] });
a('visor_wipe', 'Wipe Visor', 'Visor', 'visor-wipe', 'foot');
a('walk', 'Walk', 'Walk', 'walk', 'foot');
a('drop', 'Drop Item', 'Drop', 'drop', 'foot');
a('inspect', 'Inspect Item', 'Inspect', 'eye', 'foot');
a('pl_exit', 'Exit Seat', 'Exit', 'exit-seat', 'foot', { tone: 'caution' });

// ---------- emergency ----------
a('v_eject', 'Eject', 'Eject', 'eject', 'emergency', { tone: 'danger', t: ['Eyectar', "S'éjecter", 'Ausstoßen'] });
a('v_self_destruct', 'Self-Destruct', 'Self-D', 'self-destruct', 'emergency',
  { tone: 'danger', t: ['Autodestrucción', 'Autodestruction', 'Selbstzerstörung'] });
a('v_emergency_exit', 'Emergency Exit', 'Em. Exit', 'emergency-exit', 'emergency', { tone: 'danger' });

// ---------- emotes ----------
for (const [name, label] of [
  ['agree', 'Agree'], ['angry', 'Angry'], ['atease', 'At Ease'], ['attention', 'Attention'], ['blah', 'Blah'], ['bored', 'Bored'],
  ['bow', 'Bow'], ['burp', 'Burp'], ['cheer', 'Cheer'], ['chicken', 'Chicken'], ['clap', 'Clap'], ['come', 'Come'], ['cry', 'Cry'],
  ['dance', 'Dance'], ['disagree', 'Disagree'], ['failure', 'Failure'], ['flex', 'Flex'], ['flirt', 'Flirt'], ['gasp', 'Gasp'],
  ['gloat', 'Gloat'], ['greet', 'Greet'], ['laugh', 'Laugh'], ['launch', 'Launch'], ['point', 'Point'], ['rude', 'Rude'],
  ['salute', 'Salute'], ['sit', 'Sit'], ['sleep', 'Sleep'], ['smell', 'Smell'], ['taunt', 'Taunt'], ['threaten', 'Threaten'],
  ['wait', 'Wait'], ['wave', 'Wave'], ['whistle', 'Whistle'],
]) {
  a(`emote_${name}`, label, label.length > 8 ? 'Attn.' : label, `emote-${name}`, 'emotes', { voice: [`emote ${label.toLowerCase()}`] });
}

module.exports = list;
