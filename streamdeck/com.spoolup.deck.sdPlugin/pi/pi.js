// SpoolUp's property inspector: one page for every action, showing the
// choices that action has. The plugin sends the catalog (actions, gauge
// fields, lamps, stations) so the list is always the one SpoolUp uses.
"use strict";

const T = {
  en: {},
  es: {
    "Action": "Acción", "Search, e.g. gear": "Buscar, p. ej. tren", "No matches": "No hay coincidencias.",
    "Value": "Valor", "Low at": "Bajo en", "Critical at": "Crítico en", "Press": "Pulsar", "Nothing": "Nada",
    "Lamp": "Luz", "Shows": "Muestra", "Station": "Estación", "Follow game": "Seguir el juego",
    "Next station": "Estación siguiente", "Previous station": "Estación anterior",
    "Hold to press": "Mantén para pulsar",
    "Held while the key is down": "Se mantiene con la tecla pulsada",
    "SpoolUp not running. Start it on this PC.": "SpoolUp no está abierto. Ábrelo en este PC.",
    "Press to dismiss": "Pulsa para descartar",
    "Hold to engage": "Mantén para activar",
    "Turn to choose. Push to press once.": "Gira para elegir. Pulsa para presionar una vez.",
    "Optional press": "Pulsación opcional",
    "View": "Vista", "Does": "Hace", "Systems, then Camera": "Sistemas, luego Cámara",
    "Press: load. Hold: save the current view.": "Pulsa: cargar. Mantén: guardar la vista actual.",
    "One step per detent. Touch: next. Push: its button.": "Un paso por muesca. Tocar: siguiente. Pulsar: su botón.",
  },
  fr: {
    "Action": "Action", "Search, e.g. gear": "Rechercher, ex. train", "No matches": "Aucun résultat.",
    "Value": "Valeur", "Low at": "Bas à", "Critical at": "Critique à", "Press": "Appui", "Nothing": "Rien",
    "Lamp": "Voyant", "Shows": "Affiche", "Station": "Poste", "Follow game": "Suivre le jeu",
    "Next station": "Poste suivant", "Previous station": "Poste précédent",
    "Hold to press": "Maintenir pour appuyer",
    "Held while the key is down": "Maintenu tant que la touche est enfoncée",
    "SpoolUp not running. Start it on this PC.": "SpoolUp n'est pas lancé. Lancez-le sur ce PC.",
    "Press to dismiss": "Appuyer pour ignorer",
    "Hold to engage": "Maintenir pour engager",
    "Turn to choose. Push to press once.": "Tourner pour choisir. Enfoncer pour appuyer une fois.",
    "Optional press": "Appui facultatif",
    "View": "Vue", "Does": "Fait", "Systems, then Camera": "Systèmes, puis Caméra",
    "Press: load. Hold: save the current view.": "Appui : charger. Maintien : enregistrer la vue actuelle.",
    "One step per detent. Touch: next. Push: its button.": "Un pas par cran. Toucher : suivant. Enfoncer : son bouton.",
  },
  de: {
    "Action": "Aktion", "Search, e.g. gear": "Suchen, z. B. Fahrwerk", "No matches": "Keine Treffer.",
    "Value": "Wert", "Low at": "Niedrig bei", "Critical at": "Kritisch bei", "Press": "Drücken", "Nothing": "Nichts",
    "Lamp": "Leuchte", "Shows": "Zeigt", "Station": "Station", "Follow game": "Dem Spiel folgen",
    "Next station": "Nächste Station", "Previous station": "Vorige Station",
    "Hold to press": "Zum Auslösen halten",
    "Held while the key is down": "Gehalten, solange die Taste gedrückt ist",
    "SpoolUp not running. Start it on this PC.": "SpoolUp läuft nicht. Starte es auf diesem PC.",
    "Press to dismiss": "Drücken zum Ausblenden",
    "Hold to engage": "Halten zum Aktivieren",
    "Turn to choose. Push to press once.": "Drehen wählt. Drücken löst einmal aus.",
    "Optional press": "Optionaler Druck",
    "View": "Ansicht", "Does": "Macht", "Systems, then Camera": "Systeme, dann Kamera",
    "Press: load. Hold: save the current view.": "Drücken: laden. Halten: aktuelle Ansicht speichern.",
    "One step per detent. Touch: next. Push: its button.": "Ein Schritt pro Raste. Tippen: nächste. Drücken: ihre Taste.",
  },
};

let ws, uuid, action, settings = {}, lang = "en", cat = null;
const t = (s) => (T[lang] && T[lang][s]) || s;
const kind = () => (action || "").replace(/^com\.spoolup\.deck\./, "");
const words = (s) => (cat && cat.words && cat.words[s]) || s;
const el = (tag, attrs = {}, ...kids) => {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs)) {
    if (k === "text") e.textContent = v;
    else if (k.startsWith("on")) e.addEventListener(k.slice(2), v);
    else e.setAttribute(k, v);
  }
  for (const k of kids) if (k) e.append(k);
  return e;
};

// eslint-disable-next-line no-unused-vars
function connectElgatoStreamDeckSocket(port, inUUID, registerEvent, info, actionInfo) {
  uuid = inUUID;
  try { lang = (JSON.parse(info).application.language || "en").slice(0, 2); } catch { /* en */ }
  if (!T[lang]) lang = "en";
  try {
    const ai = JSON.parse(actionInfo);
    action = ai.action;
    settings = (ai.payload && ai.payload.settings) || {};
  } catch { /* nothing chosen yet */ }
  ws = new WebSocket("ws://127.0.0.1:" + port);
  ws.onopen = () => {
    ws.send(JSON.stringify({ event: registerEvent, uuid }));
    ws.send(JSON.stringify({ event: "sendToPlugin", action, context: uuid, payload: { t: "catalog" } }));
  };
  ws.onmessage = (e) => {
    const m = JSON.parse(e.data);
    if (m.event === "sendToPropertyInspector" && m.payload && m.payload.t === "catalog") { cat = m.payload; draw(); }
    if (m.event === "didReceiveSettings") { settings = m.payload.settings || {}; draw(); }
  };
}

function save(patch) {
  Object.assign(settings, patch);
  for (const k of Object.keys(settings)) if (settings[k] === "" || settings[k] === null) delete settings[k];
  ws.send(JSON.stringify({ event: "setSettings", context: uuid, payload: settings }));
}

const nameOf = (a) => (a.i18n && a.i18n[lang]) || a.label;

// picker is the search-as-you-type list of catalog actions, grouped by category.
function picker(field, allowNone) {
  const box = el("div");
  const chosen = cat.actions.find((a) => a.id === settings[field]);
  if (chosen) {
    const note = chosen.tone === "danger" ? t("Hold to press")
      : chosen.mode === "hold" ? t("Held while the key is down") : "";
    box.append(el("div", { class: "picked" }, nameOf(chosen), el("small", { text: words(catTitle(chosen.cat)) + " · " + chosen.short }),
      note ? el("small", { class: chosen.tone === "danger" ? "danger" : "", text: note }) : null));
  }
  const input = el("input", { type: "search", placeholder: t("Search, e.g. gear"), oninput: () => fill(input.value) });
  box.append(el("label", { class: "row" }, el("span", { text: field === "press" ? t("Press") : t("Action") }), input));
  const list = el("div", { class: "list" });
  box.append(list);
  const fill = (q) => {
    q = q.trim().toLowerCase();
    list.textContent = "";
    if (allowNone && !q) list.append(row({ id: "", label: t("Nothing") }, ""));
    let last = null, n = 0;
    for (const a of cat.actions) {
      const hay = (nameOf(a) + " " + a.label + " " + a.short + " " + a.id + " " + words(catTitle(a.cat))).toLowerCase();
      if (q && !q.split(/\s+/).every((w) => hay.includes(w))) continue;
      if (a.cat !== last) { list.append(el("div", { class: "cat", text: words(catTitle(a.cat)) })); last = a.cat; }
      list.append(row(a, a.short));
      n++;
    }
    if (!n && q) list.append(el("div", { class: "empty", text: t("No matches") }));
  };
  const row = (a, small) => el("div", { class: "item" + ((settings[field] || "") === a.id ? " on" : ""),
    onclick: () => { save({ [field]: a.id }); draw(); } }, el("span", { text: a.id ? nameOf(a) : a.label }), el("small", { text: small }));
  fill("");
  return box;
}

function catTitle(c) {
  if (c === "ifcs") return "Flight assists";
  if (c === "foot") return "On foot";
  return c ? c[0].toUpperCase() + c.slice(1) : "";
}

function select(label, field, options, fallback) {
  const s = el("select", { onchange: () => { save({ [field]: s.value }); draw(); } });
  for (const o of options) {
    const opt = el("option", { value: o.id, text: o.label });
    if ((settings[field] || fallback) === o.id) opt.selected = true;
    s.append(opt);
  }
  return el("label", { class: "row" }, el("span", { text: label }), s);
}

function stationName(s) {
  if (s.i18n && s.i18n[lang]) return typeof s.i18n[lang] === "string" ? s.i18n[lang] : s.i18n[lang].label;
  return s.label;
}

function draw() {
  const app = document.getElementById("app");
  app.textContent = "";
  if (!cat) { app.append(el("p", { class: "hint full", text: "…" })); return; }
  switch (kind()) {
    case "action":
      app.append(picker("action", false));
      break;
    case "gauge": {
      app.append(select(t("Value"), "field", cat.fields, "hull"));
      const f = cat.fields.find((x) => x.id === (settings.field || "hull")) || {};
      const num = (field, ph) => el("input", { type: "number", step: "any", placeholder: ph ? String(ph) : "—",
        value: settings[field] ?? "", onchange: (e) => save({ [field]: e.target.value === "" ? null : Number(e.target.value) }) });
      app.append(el("label", { class: "row" }, el("span", { text: t("Low at") + (f.unit ? " (" + f.unit + ")" : "") }), num("low", f.low)));
      app.append(el("label", { class: "row" }, el("span", { text: t("Critical at") + (f.unit ? " (" + f.unit + ")" : "") }), num("crit", f.crit)));
      app.append(el("p", { class: "hint", text: t("Optional press") }), picker("press", true));
      break;
    }
    case "lamp":
      app.append(select(t("Lamp"), "lamp", cat.lamps, "pwr"));
      break;
    case "info":
      app.append(select(t("Shows"), "field", cat.info, "location"));
      app.append(el("p", { class: "hint", text: t("Optional press") }), picker("press", true));
      break;
    case "shields":
      app.append(el("p", { class: "hint", text: t("Optional press") }), picker("press", true));
      break;
    case "station": {
      const opts = [{ id: "follow", label: t("Follow game") }, { id: "next", label: t("Next station") }, { id: "prev", label: t("Previous station") }, { id: "more", label: t("Systems, then Camera") }]
        .concat(cat.stations.map((s) => ({ id: s.id, label: stationName(s) })));
      app.append(select(t("Station"), "station", opts, "follow"));
      break;
    }
    case "alerts": app.append(el("p", { class: "hint full", text: t("Press to dismiss") })); break;
    case "quantum": app.append(el("p", { class: "hint full", text: t("Hold to engage") })); break;
    case "status": break;
    case "view":
      app.append(select(t("View"), "slot", [1, 2, 3, 4, 5, 6, 7, 8, 9].map((n) => ({ id: String(n), label: String(n) })), "1"));
      app.append(el("p", { class: "hint full", text: t("Press: load. Hold: save the current view.") }));
      break;
    case "dial.camera":
      app.append(select(t("Does"), "fn", cat.camera || [], "zoom"));
      app.append(el("p", { class: "hint full", text: t("One step per detent. Touch: next. Push: its button.") }));
      break;
    default: app.append(el("p", { class: "hint full", text: t("Turn to choose. Push to press once.") }));
  }
  if (!cat.online) app.append(el("p", { class: "hint full", text: t("SpoolUp not running. Start it on this PC.") }));
}
