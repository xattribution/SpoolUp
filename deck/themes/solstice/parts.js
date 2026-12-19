// Solstice building blocks: the sheet, numerals, hairline bars, the two-stop slider (toggles,
// master mode, the gear), the slide-to-confirm pill, tiles and steppers.
// Every write goes through api.set*, so a 10 Hz update that changes nothing touches nothing.

// The theme's own words (the deck's shared ones come from api.t).
const STR = {
  en: {
    follow: "Following the game", chosen: "Chosen by you", followOff: "Not following the game", suggest: "The game suggests {name}",
    resume: "Follow the game", dismiss: "Swipe to dismiss", sent: "Sent", fuel: "Fuel", from: "From", to: "To",
    nominal: "All nominal", attention: "{n} need attention", unknownLamps: "Not reported", decide: "Tap a mode to request it",
    "slide.spool": "Slide to spool", "slide.depart": "Slide to depart", "slide.cancel": "Slide to cancel", "slide.exit": "Slide to exit",
    "slide.eject": "Slide to eject", "slide.destruct": "Slide to self-destruct", "slide.confirm": "Slide to confirm",
    transit: "In quantum", spoolNote: "Spool and calibration", trip: "Trip", master: "Main power", assign: "Assignment",
    more: "More", less: "Less", max: "Max", raise: "Raise {face}", earlier: "Earlier modes", later: "Later modes", systems: "Systems",
    receipt: "Reserves", crew: "Crew", stays: "Waiting for the game", inUse: "in use", here: "You are here",
  },
  es: {
    follow: "Siguiendo el juego", chosen: "Elegida por ti", followOff: "Sin seguir el juego", suggest: "El juego sugiere {name}",
    resume: "Seguir el juego", dismiss: "Desliza para descartar", sent: "Enviado", fuel: "Combustible", from: "Desde", to: "Hacia",
    nominal: "Todo en orden", attention: "{n} requieren atención", unknownLamps: "Sin datos", decide: "Toca un modo para pedirlo",
    "slide.spool": "Desliza para cargar", "slide.depart": "Desliza para partir", "slide.cancel": "Desliza para cancelar", "slide.exit": "Desliza para salir",
    "slide.eject": "Desliza para eyectar", "slide.destruct": "Desliza para autodestruir", "slide.confirm": "Desliza para confirmar",
    transit: "En cuántico", spoolNote: "Carga y calibración", trip: "Viaje", master: "Energía principal", assign: "Asignación",
    more: "Más", less: "Menos", max: "Máx", raise: "Reforzar {face}", earlier: "Modos anteriores", later: "Modos siguientes", systems: "Sistemas",
    receipt: "Reservas", crew: "Tripulación", stays: "Esperando al juego", inUse: "en uso", here: "Estás aquí",
  },
  fr: {
    follow: "Suit le jeu", chosen: "Choisie par vous", followOff: "Ne suit pas le jeu", suggest: "Le jeu suggère {name}",
    resume: "Suivre le jeu", dismiss: "Balayez pour ignorer", sent: "Envoyé", fuel: "Carburant", from: "De", to: "Vers",
    nominal: "Tout est nominal", attention: "{n} à surveiller", unknownLamps: "Non communiqué", decide: "Touchez un mode pour le demander",
    "slide.spool": "Glissez pour charger", "slide.depart": "Glissez pour partir", "slide.cancel": "Glissez pour annuler", "slide.exit": "Glissez pour sortir",
    "slide.eject": "Glissez pour s’éjecter", "slide.destruct": "Glissez pour l’autodestruction", "slide.confirm": "Glissez pour confirmer",
    transit: "En quantique", spoolNote: "Charge et calibrage", trip: "Trajet", master: "Alimentation", assign: "Répartition",
    more: "Plus", less: "Moins", max: "Max", raise: "Renforcer {face}", earlier: "Modes précédents", later: "Modes suivants", systems: "Systèmes",
    receipt: "Réserves", crew: "Équipage", stays: "En attente du jeu", inUse: "en cours", here: "Vous êtes ici",
  },
  de: {
    follow: "Folgt dem Spiel", chosen: "Von dir gewählt", followOff: "Folgt dem Spiel nicht", suggest: "Das Spiel schlägt {name} vor",
    resume: "Dem Spiel folgen", dismiss: "Zum Schließen wischen", sent: "Gesendet", fuel: "Treibstoff", from: "Von", to: "Nach",
    nominal: "Alles im grünen Bereich", attention: "{n} brauchen Aufmerksamkeit", unknownLamps: "Keine Daten", decide: "Tippe einen Modus an, um ihn anzufordern",
    "slide.spool": "Zum Hochfahren schieben", "slide.depart": "Zum Aufbruch schieben", "slide.cancel": "Zum Abbrechen schieben", "slide.exit": "Zum Aussteigen schieben",
    "slide.eject": "Zum Schleudern schieben", "slide.destruct": "Zur Selbstzerstörung schieben", "slide.confirm": "Zum Bestätigen schieben",
    transit: "Im Quantensprung", spoolNote: "Laden und Kalibrierung", trip: "Reise", master: "Hauptenergie", assign: "Zuteilung",
    more: "Mehr", less: "Weniger", max: "Max", raise: "{face} verstärken", earlier: "Vorherige Modi", later: "Nächste Modi", systems: "Systeme",
    receipt: "Reserven", crew: "Crew", stays: "Wartet auf das Spiel", inUse: "aktiv", here: "Du bist hier",
  },
};
export function L(api, key, args) {
  let s = (STR[api.lang()] || STR.en)[key] ?? STR.en[key] ?? key;
  if (args) s = s.replace(/\{(\w+)\}/g, (_, k) => (args[k] != null ? args[k] : ""));
  return s;
}

/** A widget sheet: <section> with a small-caps title and a body. */
export function sheet(api, model, cls = "") {
  const { h } = api;
  const meta = h("span", { class: "sh-meta" });
  const body = h("div", { class: "sh-body" });
  const el = h("section", { class: `so-sheet k-${model.kind} ${cls}`, data: { kind: model.kind, size: model.size } },
    h("header", { class: "sh-head" }, h("h2", { text: model.title }), meta), body);
  if (model.spec.compact) el.classList.add("is-compact");
  return { el, body, meta };
}

/** A serif numeral with a small-caps unit: update({v, u, unknown}, tone). */
export function numeral(api, cls = "") {
  const { h, setText, setData } = api;
  const v = h("span", { class: "nm-v" }), u = h("span", { class: "nm-u" });
  const el = h("span", { class: "so-num " + cls }, v, u);
  return {
    el,
    // an unknown reads as a quiet dash, without a unit that would make it look measured
    update(x, tone) { setText(v, x.v); setText(u, x.unknown && x.v === "—" ? "" : x.u || ""); setData(el, "unknown", x.unknown ? "1" : null); setData(el, "tone", tone || null); },
  };
}

/** A hairline bar with an eased fill: update(ratio, tone). Unknown draws a dotted rule. */
export function hbar(api, cls = "") {
  const { h, setStyle, setData, isNum, clamp } = api;
  const fill = h("i", { class: "hb-fill" });
  const el = h("span", { class: "so-hbar " + cls }, fill);
  const sm = api.smooth(0, (v) => setStyle(fill, "transform", `scaleX(${v.toFixed(4)})`), { tau: 0.3 });
  return {
    el,
    update(r, tone) { setData(el, "unknown", isNum(r) ? null : "1"); setData(el, "tone", tone || null); sm.set(isNum(r) ? clamp(r) : 0); },
  };
}

/** The tone for a 0..1 reserve: danger under lo, caution under mid. */
export const levelTone = (r, lo = 0.25, mid = 0.5) => (r == null ? null : r < lo ? "danger" : r < mid ? "caution" : null);

/** Shows an action's acknowledgment on el (data-ack) and its refusal reason in note. */
export function ackNote(api, el, id, note) {
  api.onAck(id, (r) => {
    api.setData(el, "ack", r.ok ? "ok" : "err");
    if (note) api.setText(note, r.ok ? "" : api.t("err." + (r.err || "unknown")));
    clearTimeout(el.__ak);
    el.__ak = setTimeout(() => { api.setData(el, "ack", null); if (note) api.setText(note, ""); }, r.ok ? 700 : 2600);
  });
}

/**
 * A two-stop slider: toggles, master mode, the gear. Side 0 is left (or top), side 1 right
 * (or bottom). The thumb rests where the game says (set({pos})); null rests it in the middle.
 * Sliding it past half its travel commits once; a tap on the far stop commits too (unless
 * opts.slideOnly). commit(side) returns the press promise: if the press is refused, or the
 * game doesn't follow within a moment, the thumb glides back.
 */
export function slider(api, { axis = "x", labels = ["", ""], cls = "", commit, aria = "", slideOnly = false }) {
  const { h, setData, setStyle, setAttr } = api;
  const thumb = h("span", { class: "sl-th" }, h("b", { class: "sl-ap", text: "≈" }));
  const car = h("span", { class: "sl-car" }, thumb);
  const rail = h("span", { class: "sl-rail" }, car);
  const track = h("span", { class: "sl-track", "aria-hidden": "true" },
    h("span", { class: "sl-lab a", text: labels[0] }), h("span", { class: "sl-lab b", text: labels[1] }), rail);
  const grip = h("button", { class: "sl-grip", type: "button", "aria-label": aria });
  const ends = [0, 1].map((side) => h("button", { class: "sl-end " + (side ? "b" : "a"), type: "button", tabindex: "-1", "aria-hidden": "true" }));
  const el = h("div", { class: `so-sl ${cls}`, data: { axis, pos: "u" } }, track, grip, ends[0], ends[1]);
  if (slideOnly) setData(el, "slideonly", "1");

  let st = { pos: null }, pending = null, giveUp = 0, travel = 1, from = 0.5, target = 1;
  let pid = null, x0 = 0, y0 = 0, locked = false;
  // bindPress's slide measures +x (right) or −y (up); a negative dist flips it, so the same
  // gesture can run toward either stop.
  const sense = (side) => (axis === "x" ? 1 : -1) * (side === 1 ? 1 : -1);
  const place = (p, drag) => {
    setData(el, "drag", drag ? "1" : null);
    setStyle(car, "transform", axis === "x" ? `translateX(${(p * 100).toFixed(2)}%)` : `translateY(${(p * 100).toFixed(2)}%)`);
  };
  const rest = () => (pending != null ? pending : st.pos != null ? st.pos : 0.5);
  const render = () => {
    setData(el, "pos", st.pos == null ? "u" : String(st.pos));
    setData(el, "pending", pending != null ? String(pending) : null);
    setData(el, "assumed", st.assumed ? "1" : null);
    setData(el, "trans", st.trans ? "1" : null);
    const off = st.disabled ? "true" : null;
    setAttr(grip, "aria-disabled", off); setAttr(ends[0], "aria-disabled", off); setAttr(ends[1], "aria-disabled", off);
    place(rest(), false);
  };

  async function fire(side) {
    pending = side; clearTimeout(giveUp);
    render();
    const r = await commit(side);
    if (pending !== side) return;
    if (!r || !r.ok) { pending = null; render(); return; }
    if (st.pos === side) { pending = null; render(); return; }
    // known or assumed states follow the game; a press with nothing to show settles back
    giveUp = setTimeout(() => { pending = null; render(); }, st.pos == null && !st.known ? 650 : 2400);
  }

  const opts = {
    mode: "slide", axis, dist: 40,
    onProgress: (p) => {
      if (pid == null) return;
      const reach = Math.abs(opts.dist) / travel;
      place(from + (target === 1 ? 1 : -1) * Math.min(1, p) * reach, p > 0);
    },
    onFire: () => { pid = null; api.haptic("tick"); fire(target); },
    onCancel: () => { pid = null; render(); },
  };
  // These only aim the gesture (which stop it runs toward); the press itself goes through api.bind.
  grip.addEventListener("pointerdown", (e) => {
    if (st.disabled) return;
    pid = e.pointerId; x0 = e.clientX; y0 = e.clientY;
    const r = rail.getBoundingClientRect();
    travel = Math.max(1, axis === "x" ? r.width : r.height);
    from = rest();
    const known = pending != null ? pending : st.pos;
    locked = known != null;
    target = known != null ? 1 - known : 1;
    opts.dist = sense(target) * travel * (known != null ? 0.55 : 0.45);
  });
  grip.addEventListener("pointermove", (e) => {
    if (e.pointerId !== pid || locked) return;
    const d = axis === "x" ? e.clientX - x0 : e.clientY - y0;
    if (Math.abs(d) < 5) return;
    locked = true; target = d > 0 ? 1 : 0;
    opts.dist = sense(target) * travel * 0.45;
  });
  api.bind(grip, opts);
  ends.forEach((end, side) => api.bind(end, { mode: "tap", onFire: () => fire(side) }));

  return {
    el,
    /** {pos: 0|1|null, assumed, trans, disabled, known} */
    set(next) {
      st = next || { pos: null };
      if (pending != null && st.pos === pending) { pending = null; clearTimeout(giveUp); }
      if (pid == null) render();
    },
  };
}

/** A toggle row: the label, a state word and a pill slider. update(actionState, word?, tone?). */
export function toggleRow(api, model, k, { label, words, cls = "" } = {}) {
  const { h, setText, setData } = api;
  const a = model.actions[k];
  if (!a) return null;
  const word = h("span", { class: "tg-word" }), note = h("span", { class: "tg-note" });
  const sl = slider(api, { cls: "sl-toggle", aria: a.label, slideOnly: a.tone === "caution" || a.tone === "danger", commit: () => model.press(k) });
  const el = h("div", { class: "so-tg " + cls, title: a.keys ? `${a.label} · ${a.keys}` : a.label },
    h("span", { class: "tg-lab" }, h("b", { text: label || (cls.includes("tg-cell") ? a.short : a.label) }), note), word, sl.el);
  ackNote(api, el, a.id, note);
  const [wOn, wOff] = words || [api.t("on"), api.t("off")];
  return {
    el, sl,
    update(s, w, tone) {
      s = s || {};
      const known = s.on != null;
      sl.set({ pos: known ? (s.on ? 1 : 0) : null, assumed: !!(s.assumed && known), trans: !!s.trans, known: !!s.known });
      setText(word, w != null ? w : known ? (s.assumed ? "≈ " : "") + (s.on ? wOn : wOff) : "—");
      setData(el, "on", known ? String(s.on) : null);
      setData(el, "assumed", s.assumed && known ? "1" : null);
      setData(el, "tone", tone || null);
    },
  };
}

/** A slide-to-confirm pill for deliberate actions. set(label, disabled, tone). */
export function confirm(api, { label = "", tone = "", cls = "", onFire, icon = "right" }) {
  const { h, setText, setData, setStyle, setAttr } = api;
  const car = h("span", { class: "cf-car" }, h("span", { class: "cf-knob" }, api.icon(icon, "cf-ico"), api.icon("check", "cf-ok")));
  const rail = h("span", { class: "cf-rail" }, car);
  const text = h("span", { class: "cf-text", text: label });
  const wash = h("i", { class: "cf-wash" });
  const el = h("button", { class: `so-cf ${cls}`, type: "button", "aria-label": label, data: { tone } }, wash, text, rail);
  let travel = 1, base = label, timer = 0;
  const reset = () => { setData(el, "done", null); setData(el, "drag", null); setStyle(car, "transform", "translateX(0%)"); setStyle(wash, "transform", "scaleX(0)"); setStyle(text, "opacity", ""); setText(text, base); };
  const opts = {
    mode: "slide", axis: "x", dist: 200,
    onProgress: (p) => {
      setData(el, "drag", p > 0 ? "1" : null);
      setStyle(car, "transform", `translateX(${(p * 100).toFixed(2)}%)`);
      setStyle(wash, "transform", `scaleX(${p.toFixed(3)})`);
      setStyle(text, "opacity", String(Math.max(0, 1 - p * 1.6).toFixed(2)));
    },
    onFire: async () => {
      setData(el, "done", "1");
      setStyle(car, "transform", "translateX(100%)"); setStyle(wash, "transform", "scaleX(1)");
      api.haptic("armed"); api.sound(tone === "brass" ? "depart" : "armed");
      clearTimeout(timer);
      const r = await onFire();
      setStyle(text, "opacity", "1");
      setText(text, r && r.ok ? L(api, "sent") : api.t("err." + ((r && r.err) || "unknown")));
      setData(el, "done", r && r.ok ? "ok" : "err");
      timer = setTimeout(reset, r && r.ok ? 1100 : 2600);
    },
    onCancel: () => reset(),
  };
  el.addEventListener("pointerdown", () => { travel = rail.getBoundingClientRect().width || 1; opts.dist = travel * 0.92; });
  api.bind(el, opts);
  return {
    el,
    set(lbl, disabled, t2) {
      base = lbl;
      if (!el.dataset.done) setText(text, lbl);
      setAttr(el, "aria-label", lbl);
      setAttr(el, "aria-disabled", disabled ? "true" : null);
      if (t2 !== undefined) setData(el, "tone", t2 || null);
    },
  };
}

/** A refined tile for one action: fine line icon, label, a state dot. Danger actions become a confirm pill. */
export function tile(api, model, k, { label, icon, cls = "", noIcon = false } = {}) {
  const { h, setData } = api;
  const a = model.actions[k];
  if (!a) return null;
  if (a.guard) {
    const c = confirm(api, { label: label || a.label, tone: "danger", cls: "cf-tile", onFire: () => model.press(k) });
    return { el: c.el, update() {} };
  }
  const note = h("span", { class: "tl-note" });
  const el = h("button", { class: "so-tile " + cls, type: "button", "aria-label": a.label, title: a.keys ? `${a.label} · ${a.keys}` : a.label },
    noIcon ? null : api.icon(icon || a.icon, "tl-ico"), h("span", { class: "tl-lab", text: label || a.short }), h("i", { class: "tl-dot" }), note);
  setData(el, "tone", a.tone !== "neutral" ? a.tone : null);
  if (a.mode === "hold") {
    let rel = null;
    setData(el, "hold", "1");
    el.append(h("span", { class: "tl-hold", text: api.t("hold") }));
    api.bind(el, { mode: "hold", onDown: () => { rel = model.hold(k); }, onUp: () => { if (rel) rel(); rel = null; } });
  } else api.bind(el, { mode: "tap", onFire: () => model.press(k) });
  ackNote(api, el, a.id, note);
  return {
    el,
    update(s) {
      s = s || {};
      const known = s.on != null;
      setData(el, "on", known ? String(s.on) : null);
      setData(el, "assumed", s.assumed && known ? "1" : null);
      setData(el, "unknown", !known && s.known === false && !s.stateless ? "1" : null);
      setData(el, "trans", s.trans ? "1" : null);
    },
  };
}

/** A round stepper (+ or −) for one action. */
export function stepper(api, model, k, iconName, label) {
  const a = model.actions[k];
  if (!a) return null;
  const el = api.h("button", { class: "so-step", type: "button", "aria-label": label || a.label, title: a.keys ? `${a.label} · ${a.keys}` : a.label }, api.icon(iconName, "stp-ico"));
  api.bind(el, { mode: "tap", onFire: () => model.press(k) });
  ackNote(api, el, a.id, null);
  return el;
}

/** "MISSILE INBOUND" → "Missile inbound." (languages that capitalize nouns keep their case). */
export function sentence(api, s) {
  if (!s) return "";
  let x = String(s).trim();
  if (x === x.toUpperCase() && api.lang() !== "de") {
    x = x.toLowerCase();
    x = x.charAt(0).toUpperCase() + x.slice(1);
    x = x.replace(/crimestat/i, "CrimeStat");
  }
  return /[.!?…]$/.test(x) ? x : x + ".";
}
