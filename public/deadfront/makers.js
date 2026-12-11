// makers.js: a maker is an avionics supplier. It brings its own metal, its own
// mechanisms, its own lamps and its own lettering. The panel's geography is the
// system's; everything bolted to it is the maker's.
(function () {
  'use strict';
  const nrm = v => { const l = Math.hypot(v[0], v[1], v[2]); return v.map(a => a / l); };
  // material ids, the same in every maker
  const M = { VOID: 0, PLATE: 1, PLATE2: 2, CHASSIS: 3, POCKET: 4, GLASS: 5, BEZEL: 6, CAP: 7, KNOB: 8, ACCENT: 9, RUBBER: 10, RED: 11, FACE: 12, BOLT: 13, SLOT: 14, JEWEL: 15, CAP2: 16, CAP3: 17, STEEL: 18, INLAY: 19, RUBY: 20 };

  const drake = {
    id: 'drake', name: 'Drake', plate: 'DRAKE INTERPLANETARY · PANEL ASSY 7741-C · REFIT',
    // lamps: filaments. They rise fast and die slowly.
    lamp: { rise: 70, fall: 220 },
    needle: { k: 150, c: 20 },             // damped, no overshoot: worn dampers
    fonts: { legend: '"Big Shoulders Stencil"', num: '"Big Shoulders"', small: '"Barlow Condensed"', legendW: 700, numW: 800, track: '.045em', legendScale: 1.0, numScale: 1.0 },
    light: { dir: nrm([-0.16, -0.62, 0.77]), key: 0.95, keyColor: [1.0, 0.95, 0.86], amb: 0.24, ambColor: [0.72, 0.84, 1.0], aoK: 0.26, aoK2: 0.06, shadowSlope: 0.6, relief: 1, fall: 0.3 },
    floor: 0.045,                          // what is left of the key light at night
    // light that comes out of the panel
    lit: { white: '#ffd9a3', green: '#a6d13c', amber: '#ff9a1f', red: '#ff4126', blue: '#59b7ff' },
    // the same on the lens faces, by day and by night (Drake's faces are always dark)
    face: { day: { bg: '#080807', bg2: '#0e0d0b', ink: '#f0d7ad', dim: '#8a7a60', faint: '#3a342a', hand: '#ffd9a3', green: '#a6d13c', amber: '#ff9a1f', red: '#ff4126', blue: '#59b7ff' },
      night: { bg: '#050504', bg2: '#080706', ink: '#d9b98a', dim: '#6d5f48', faint: '#2a251d', hand: '#f2c88e', green: '#93bb30', amber: '#f08a12', red: '#f0381f', blue: '#4aa3ea' } },
    engrave: { off: 'rgba(255,225,180,.06)', hi: 'rgba(0,0,0,.6)' },
    mats: [
      { c: '#000000' },
      { c: '#1c1d1a', gk: 3, grain: 0.22, bump: 0.1, rough: 0.5, spec: 0.13, metal: 0.6, wear: 0.3, wearC: '#55564f', dirt: 0.5 },      // PLATE: primer steel
      { c: '#232823', gk: 2, grain: 0.2, bump: 0.1, rough: 0.48, spec: 0.14, metal: 0.55, wear: 0.34, wearC: '#676961', dirt: 0.4 },        // PLATE2: a replacement panel off another hull
      { c: '#050505', rough: 0.9, spec: 0.05 },                                                                                          // CHASSIS
      { c: '#0d0d0c', gk: 1, grain: 0.3, rough: 0.8, spec: 0.1 },                                                                        // POCKET
      { c: '#030304', rough: 0.14, spec: 1.3, env: 0.9 },                                                                                // GLASS
      { c: '#22231f', gk: 2, grain: 0.22, bump: 0.16, rough: 0.4, spec: 0.9, metal: 0.8, wear: 0.6, wearC: '#8c8c82' },                  // BEZEL
      { c: '#111110', gk: 5, grain: 0.35, rough: 0.62, spec: 0.3, env: 0.12 },                                                           // CAP: molded black
      { c: '#191918', gk: 5, grain: 0.4, rough: 0.6, spec: 0.3, env: 0.1 },                                                              // KNOB
      { c: '#c2921a', gk: 3, grain: 0.3, rough: 0.6, spec: 0.25, wear: 0.5, wearC: '#3a3a36' },                                          // ACCENT: hazard paint
      { c: '#0b0b0b', gk: 5, grain: 0.5, rough: 0.8, spec: 0.15 },                                                                       // RUBBER
      { c: '#8a1f14', gk: 5, grain: 0.3, rough: 0.5, spec: 0.4, env: 0.15, wear: 0.3, wearC: '#2a2a28' },                                // RED
      { c: '#060606', rough: 0.9 },                                                                                                      // FACE
      { c: '#4a4b44', gk: 1, grain: 0.3, rough: 0.4, spec: 1.0, metal: 0.9, env: 0.3 },                                                  // BOLT
      { c: '#020202', rough: 0.95, spec: 0.02 },                                                                                         // SLOT
      { c: '#0a0908', rough: 0.2, spec: 1.0, env: 0.7 },                                                                                 // JEWEL
      { c: '#2b2d28', gk: 2, grain: 0.25, bump: 0.18, rough: 0.42, spec: 0.8, metal: 0.8, wear: 0.5, wearC: '#8c8c82' },                  // CAP2: a steel replacement key
      { c: '#3b3320', gk: 5, grain: 0.4, rough: 0.6, spec: 0.3, wear: 0.4, wearC: '#1a1a18' },                                           // CAP3: faded yellow plastic
      { c: '#6a6b63', gk: 4, grain: 0.3, bump: 0.2, rough: 0.34, spec: 1.1, metal: 1, env: 0.4 },                                        // STEEL
      { c: '#c2921a', rough: 0.6 },                                                                                                      // INLAY (unused)
      { c: '#2a0b08', gk: 5, grain: 0.2, rough: 0.3, spec: 0.8, env: 0.5 },                                                              // RUBY: a dark red lens
    ],
  };

  const origin = {
    id: 'origin', name: 'Origin', plate: 'ORIGIN JUMPWORKS · MANUFACTURE No. 0312',
    busPer: 4,                              // words around the top of a ring: four to a bus
    // lamps: jewels over warm sources. They bloom and settle.
    lamp: { rise: 130, fall: 280 },
    needle: { k: 210, c: 17 },             // a sprung movement: a hair of overshoot
    fonts: { legend: '"Cinzel"', num: '"Cormorant Garamond"', small: '"Jost"', legendW: 600, numW: 700, track: '.04em', legendScale: 0.86, numScale: 1.12 },
    light: { dir: nrm([-0.14, -0.6, 0.79]), key: 0.88, keyColor: [1.0, 0.975, 0.93], amb: 0.3, ambColor: [0.88, 0.94, 1.0], aoK: 0.26, aoK2: 0.07, shadowSlope: 0.7, relief: 1, fall: 0.22 },
    floor: 0.04,
    lit: { white: '#fff1d6', green: '#55d6a0', amber: '#ffb347', red: '#ff5a4d', blue: '#7fb9ff' },
    // cream enamel under the key light; lume on midnight blue when it goes out
    face: { day: { bg: '#efe7d5', bg2: '#e2d8c2', ink: '#15130f', dim: '#5d5648', faint: '#b9ae97', hand: '#1c3a6e', green: '#0f7a4c', amber: '#a85f00', red: '#b3211a', blue: '#1b55a8' },
      night: { bg: '#0a0f17', bg2: '#0d1420', ink: '#c9f2dc', dim: '#5e8f80', faint: '#1f3238', hand: '#dffbea', green: '#59e0a6', amber: '#ffb347', red: '#ff5a4d', blue: '#7fb9ff' } },
    engrave: { off: 'rgba(255,236,200,.1)', hi: 'rgba(0,0,0,.5)' },
    mats: [
      { c: '#000000' },
      { c: '#d2cab8', gk: 3, grain: 0.035, bump: 0.012, rough: 0.3, spec: 0.5, env: 0.3 },                  // PLATE: glazed ceramic
      { c: '#c9c0ae', gk: 1, grain: 0.03, rough: 0.3, spec: 0.5, env: 0.3 },                                // PLATE2
      { c: '#3a342a', rough: 0.9 },                                                                         // CHASSIS
      { c: '#b6ad9a', gk: 1, grain: 0.03, rough: 0.45, spec: 0.3, env: 0.1 },                               // POCKET
      { c: '#07070a', rough: 0.12, spec: 1.3, env: 0.95 },                                                  // GLASS
      { c: '#b08a44', gk: 4, grain: 0.1, bump: 0.05, rough: 0.28, spec: 1.2, metal: 1, env: 0.75 },         // BEZEL: gold
      { c: '#0b0b0f', rough: 0.13, spec: 1.2, env: 0.95 },                                                  // CAP: smoked glass
      { c: '#e4dccb', rough: 0.24, spec: 0.8, env: 0.5 },                                                   // KNOB: ivory
      { c: '#b08a44', rough: 0.28, spec: 1.2, metal: 1, env: 0.75 },                                        // ACCENT: gold
      { c: '#17171a', rough: 0.5, spec: 0.3, env: 0.2 },                                                    // RUBBER
      { c: '#9a1d19', rough: 0.2, spec: 1.0, env: 0.6 },                                                    // RED: enamel
      { c: '#e6ddca', rough: 0.3, spec: 0.5, env: 0.3 },                                                    // FACE
      { c: '#b08a44', rough: 0.28, spec: 1.2, metal: 1, env: 0.6 },                                         // BOLT
      { c: '#17140f', rough: 0.9, spec: 0.05 },                                                             // SLOT
      { c: '#0b100d', rough: 0.14, spec: 1.2, env: 0.85 },                                                  // JEWEL
      { c: '#0b0b0f', rough: 0.13, spec: 1.2, env: 0.95 },
      { c: '#0b0b0f', rough: 0.13, spec: 1.2, env: 0.95 },
      { c: '#aeaeaa', gk: 4, grain: 0.08, rough: 0.2, spec: 1.3, metal: 1, env: 0.85 },                     // STEEL: polished
      { c: '#b08a44', rough: 0.3, spec: 1.1, metal: 1, env: 0.6 },                                          // INLAY: gold wire
      { c: '#3a0a0a', rough: 0.14, spec: 1.2, env: 0.85 },                                                  // RUBY
    ],
  };

  // Roberts Space Industries: machined, anodized, clean. Its drawing of the parts is a kit
  // of its own (rsi.js); this is what the kit is made of.
  const rsi = {
    id: 'rsi', name: 'RSI', plate: 'ROBERTS SPACE INDUSTRIES · AVIONICS UNIT 2942-A',
    busPer: 6,                              // two rows of three pushbuttons, wide enough to read a name on
    // lamps: LEDs. On is on and off is off, with nothing in between to watch.
    lamp: { rise: 34, fall: 62 },
    needle: { k: 260, c: 31 },             // driven, not sprung: it goes where it is sent and stops
    // Exo 2 is the deck's own face, and the page brings it (index.html), so the panel ships no
    // copy. `page` is what to wait for before the bake; where the page could not fetch it
    // (a tablet with no way out of the house), `spare` takes its place in every legend: a face
    // the panel does ship. fig, adv and txt set the instruments' figures for a wide face: the
    // size of a digit, its advance, and the size of a line in the log.
    fonts: { legend: '"Exo 2"', num: '"Exo 2"', small: '"Exo 2"', legendW: 600, numW: 600, track: '.05em', legendScale: 0.74, numScale: 0.8, fig: 0.84, adv: 0.6, txt: 0.8,
      page: ['600 20px "Exo 2"'],
      spare: { legend: '"Barlow Condensed"', num: '"Barlow Condensed"', small: '"Barlow Condensed"', track: '.07em', legendScale: 0.98, numScale: 1.05, fig: 1, adv: 0.5, txt: 1 } },
    light: { dir: nrm([-0.15, -0.6, 0.78]), key: 0.92, keyColor: [0.97, 0.985, 1.0], amb: 0.3, ambColor: [0.8, 0.9, 1.0], aoK: 0.24, aoK2: 0.06, shadowSlope: 0.65, relief: 1, fall: 0.2 },
    floor: 0.045,
    lit: { white: '#eaf5ff', green: '#4fe592', amber: '#ffb43c', red: '#ff4c4f', blue: '#4fb3ff' },
    // dark glass by day and by night, cool white and cyan on it
    face: { day: { bg: '#04070a', bg2: '#0a1118', ink: '#e6f4ff', dim: '#7ea4c0', faint: '#263d4e', hand: '#5fdcff', green: '#4fe592', amber: '#ffb43c', red: '#ff4c4f', blue: '#4fb3ff' },
      night: { bg: '#030507', bg2: '#070c11', ink: '#c5dcec', dim: '#5f8098', faint: '#1c2e3b', hand: '#52c6e8', green: '#45cc82', amber: '#eba232', red: '#ee4346', blue: '#469fe4' } },
    engrave: { off: 'rgba(206,228,246,.085)', hi: 'rgba(0,0,0,.5)' },
    mats: [
      { c: '#000000' },
      { c: '#5d6a77', gk: 2, grain: 0.07, bump: 0.03, rough: 0.46, spec: 0.3, metal: 0.45, env: 0.08 },      // PLATE: satin anodized aluminum, blue-gray
      { c: '#566370', gk: 2, grain: 0.07, bump: 0.03, rough: 0.46, spec: 0.3, metal: 0.45, env: 0.08 },      // PLATE2: the same from another batch
      { c: '#0b0f13', rough: 0.9, spec: 0.04 },                                                             // CHASSIS: the floor of a milled channel
      { c: '#414c57', gk: 1, grain: 0.06, rough: 0.6, spec: 0.16, metal: 0.3 },                             // POCKET: a milled strip, left as cut
      { c: '#04070a', rough: 0.12, spec: 1.3, env: 0.9 },                                                   // GLASS
      { c: '#8d9aa7', gk: 4, grain: 0.07, bump: 0.035, rough: 0.34, spec: 0.8, metal: 0.85, env: 0.3 },     // BEZEL: clear anodized, turned
      { c: '#20272e', gk: 1, grain: 0.07, rough: 0.5, spec: 0.35, metal: 0.4, env: 0.1 },                   // CAP: a key's frame, black anodized
      { c: '#a3afba', gk: 4, grain: 0.06, bump: 0.03, rough: 0.3, spec: 1.0, metal: 1, env: 0.45 },         // KNOB: bare machined aluminum
      { c: '#2f9de6', rough: 0.4, spec: 0.5, env: 0.2 },                                                    // ACCENT: the index color
      { c: '#12161a', gk: 5, grain: 0.3, rough: 0.8, spec: 0.12 },                                          // RUBBER
      { c: '#b0251f', gk: 1, grain: 0.05, rough: 0.4, spec: 0.5, metal: 0.3, env: 0.2 },                    // RED: anodized
      { c: '#04070a', rough: 0.9 },                                                                         // FACE
      { c: '#b3bdc6', gk: 1, grain: 0.06, rough: 0.3, spec: 1.0, metal: 1, env: 0.4 },                      // BOLT: a countersunk screw
      { c: '#05070a', rough: 0.95, spec: 0.03 },                                                            // SLOT
      { c: '#081016', rough: 0.14, spec: 1.2, env: 0.8 },                                                   // JEWEL
      { c: '#7f8c98', gk: 1, grain: 0.06, rough: 0.36, spec: 0.8, metal: 0.85, env: 0.3 },                  // CAP2: a key of the deck's own, its frame left bare
      { c: '#20272e', gk: 1, grain: 0.07, rough: 0.5, spec: 0.35, metal: 0.4, env: 0.1 },                   // CAP3 (unused)
      { c: '#c0c9d1', gk: 4, grain: 0.05, rough: 0.22, spec: 1.2, metal: 1, env: 0.7 },                     // STEEL
      { c: '#dfeaf2', rough: 0.6 },                                                                         // INLAY: white fill
      { c: '#34090a', rough: 0.13, spec: 1.2, env: 0.85 },                                                  // RUBY: red glass
    ],
  };

  (window.Deadfront = window.Deadfront || {}).MAKERS = { drake, origin, rsi, M };
})();
