// SpoolUp's property inspector: one page for every action, showing the
// choices that action has. The plugin sends the catalog (actions, gauge
// fields, lamps, stations) so the list is always the one SpoolUp uses.
"use strict";

const T = {
  en: {},
  es: {
    "Action": "Acción", "Search, e.g. gear": "Buscar, p. ej. tren", "Nothing matches that.": "No hay coincidencias.",
    "Value": "Valor", "Low at": "Bajo en", "Critical at": "Crítico en", "Press": "Pulsar", "Nothing": "Nada",
    "Lamp": "Luz", "Shows": "Muestra", "Station": "Estación", "Follow game": "Seguir el juego",
    "Next station": "Estación siguiente", "Previous station": "Estación anterior",
    "Hold the key to press (a safety for this action).": "Mantén la tecla para pulsar (una seguridad para esta acción).",
    "Held while you hold the key.": "Se mantiene mientras mantienes la tecla.",
    "SpoolUp isn't running: start it to see the game on your keys.": "SpoolUp no está abierto: ábrelo para ver el juego en tus teclas.",
    "Shows the most serious alert. Press to dismiss it.": "Muestra la alerta más grave. Pulsa para descartarla.",
    "Shows the quantum drive. Hold to engage.": "Muestra el motor cuántico. Mantén para activarlo.",
    "Shows the link to the game and SpoolUp's round trip.": "Muestra el enlace con el juego y el tiempo de respuesta de SpoolUp.",
    "Turning the dial only chooses; pushing it presses once.": "Girar el dial solo elige; pulsarlo presiona una vez.",
    "Optional: an action this key presses.": "Opcional: una acción que pulsa esta tecla.",
    "View": "Vista", "Does": "Hace", "Systems, then Camera": "Sistemas, luego Cámara",
    "Press to load this view; hold to save the current view into it.": "Pulsa para cargar esta vista; mantén para guardar en ella la vista actual.",
    "Each detent you turn presses one step, up to ten a second. Touch the strip for the next; push for its button.": "Cada muesca que giras pulsa un paso, hasta diez por segundo. Toca la franja para el siguiente; pulsa para su botón.",
  },
  fr: {
    "Action": "Action", "Search, e.g. gear": "Rechercher, ex. train", "Nothing matches that.": "Aucun résultat.",
    "Value": "Valeur", "Low at": "Bas à", "Critical at": "Critique à", "Press": "Appui", "Nothing": "Rien",
    "Lamp": "Voyant", "Shows": "Affiche", "Station": "Poste", "Follow game": "Suivre le jeu",
    "Next station": "Poste suivant", "Previous station": "Poste précédent",
    "Hold the key to press (a safety for this action).": "Maintenez la touche pour appuyer (sécurité pour cette action).",
    "Held while you hold the key.": "Maintenu tant que vous maintenez la touche.",
    "SpoolUp isn't running: start it to see the game on your keys.": "SpoolUp n'est pas lancé : lancez-le pour voir le jeu sur vos touches.",
    "Shows the most serious alert. Press to dismiss it.": "Affiche l'alerte la plus grave. Appuyez pour l'ignorer.",
    "Shows the quantum drive. Hold to engage.": "Affiche le moteur quantique. Maintenez pour l'engager.",
    "Shows the link to the game and SpoolUp's round trip.": "Affiche le lien avec le jeu et le temps de réponse de SpoolUp.",
    "Turning the dial only chooses; pushing it presses once.": "Tourner la molette choisit seulement ; l'enfoncer appuie une fois.",
    "Optional: an action this key presses.": "Facultatif : une action que cette touche déclenche.",
    "View": "Vue", "Does": "Fait", "Systems, then Camera": "Systèmes, puis Caméra",
    "Press to load this view; hold to save the current view into it.": "Appuyez pour charger cette vue ; maintenez pour y enregistrer la vue actuelle.",
    "Each detent you turn presses one step, up to ten a second. Touch the strip for the next; push for its button.": "Chaque cran tourné appuie un pas, jusqu'à dix par seconde. Touchez la bande pour le suivant ; enfoncez pour son bouton.",
  },
  de: {
    "Action": "Aktion", "Search, e.g. gear": "Suchen, z. B. Fahrwerk", "Nothing matches that.": "Keine Treffer.",
    "Value": "Wert", "Low at": "Niedrig bei", "Critical at": "Kritisch bei", "Press": "Drücken", "Nothing": "Nichts",
    "Lamp": "Leuchte", "Shows": "Zeigt", "Station": "Station", "Follow game": "Dem Spiel folgen",
    "Next station": "Nächste Station", "Previous station": "Vorige Station",
    "Hold the key to press (a safety for this action).": "Taste halten, um auszulösen (eine Sicherung für diese Aktion).",
    "Held while you hold the key.": "Gehalten, solange du die Taste hältst.",
    "SpoolUp isn't running: start it to see the game on your keys.": "SpoolUp läuft nicht: starte es, um das Spiel auf deinen Tasten zu sehen.",
    "Shows the most serious alert. Press to dismiss it.": "Zeigt die ernsteste Warnung. Drücken blendet sie aus.",
    "Shows the quantum drive. Hold to engage.": "Zeigt den Quantenantrieb. Halten zum Aktivieren.",
    "Shows the link to the game and SpoolUp's round trip.": "Zeigt die Verbindung zum Spiel und SpoolUps Antwortzeit.",
    "Turning the dial only chooses; pushing it presses once.": "Drehen wählt nur aus; Drücken löst einmal aus.",
    "Optional: an action this key presses.": "Optional: eine Aktion, die diese Taste auslöst.",
    "View": "Ansicht", "Does": "Macht", "Systems, then Camera": "Systeme, dann Kamera",
    "Press to load this view; hold to save the current view into it.": "Drücken lädt diese Ansicht; halten speichert die aktuelle Ansicht darin.",
    "Each detent you turn presses one step, up to ten a second. Touch the strip for the next; push for its button.": "Jede gedrehte Raste drückt einen Schritt, bis zu zehn pro Sekunde. Tippe auf den Streifen für den nächsten; drücke für seine Taste.",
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
    const note = chosen.tone === "danger" ? t("Hold the key to press (a safety for this action).")
      : chosen.mode === "hold" ? t("Held while you hold the key.") : "";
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
    if (!n && q) list.append(el("div", { class: "empty", text: t("Nothing matches that.") }));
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
      app.append(el("p", { class: "hint", text: t("Optional: an action this key presses.") }), picker("press", true));
      break;
    }
    case "lamp":
      app.append(select(t("Lamp"), "lamp", cat.lamps, "pwr"));
      break;
    case "info":
      app.append(select(t("Shows"), "field", cat.info, "location"));
      app.append(el("p", { class: "hint", text: t("Optional: an action this key presses.") }), picker("press", true));
      break;
    case "shields":
      app.append(el("p", { class: "hint", text: t("Optional: an action this key presses.") }), picker("press", true));
      break;
    case "station": {
      const opts = [{ id: "follow", label: t("Follow game") }, { id: "next", label: t("Next station") }, { id: "prev", label: t("Previous station") }, { id: "more", label: t("Systems, then Camera") }]
        .concat(cat.stations.map((s) => ({ id: s.id, label: stationName(s) })));
      app.append(select(t("Station"), "station", opts, "follow"));
      break;
    }
    case "alerts": app.append(el("p", { class: "hint full", text: t("Shows the most serious alert. Press to dismiss it.") })); break;
    case "quantum": app.append(el("p", { class: "hint full", text: t("Shows the quantum drive. Hold to engage.") })); break;
    case "status": app.append(el("p", { class: "hint full", text: t("Shows the link to the game and SpoolUp's round trip.") })); break;
    case "view":
      app.append(select(t("View"), "slot", [1, 2, 3, 4, 5, 6, 7, 8, 9].map((n) => ({ id: String(n), label: String(n) })), "1"));
      app.append(el("p", { class: "hint full", text: t("Press to load this view; hold to save the current view into it.") }));
      break;
    case "dial.camera":
      app.append(select(t("Does"), "fn", cat.camera || [], "zoom"));
      app.append(el("p", { class: "hint full", text: t("Each detent you turn presses one step, up to ten a second. Touch the strip for the next; push for its button.") }));
      break;
    default: app.append(el("p", { class: "hint full", text: t("Turning the dial only chooses; pushing it presses once.") }));
  }
  if (!cat.online) app.append(el("p", { class: "hint full", text: t("SpoolUp isn't running: start it to see the game on your keys.") }));
}
