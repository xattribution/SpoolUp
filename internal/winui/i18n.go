package winui

import (
	"fmt"
	"strings"
	"time"
)

// The window's words in English, Spanish, French and German: labels, values
// and commands only. A key with "#one" and "#other" forms is chosen by the
// argument "n"; "{name}" is replaced from the arguments.

var langIndex = map[string]int{"en": 0, "es": 1, "fr": 2, "de": 3}

var words = map[string][4]string{
	"lights":    {"Lights", "Luces", "Lumières", "Licht"},
	"settings":  {"Settings", "Ajustes", "Réglages", "Einstellungen"},
	"about":     {"About", "Acerca de", "À propos", "Info"},
	"close":     {"Close", "Cerrar", "Fermer", "Schließen"},
	"testmode":  {"Test mode", "Modo de prueba", "Mode test", "Testmodus"},
	"update":    {"Update {v}", "Actualizar a {v}", "Mise à jour {v}", "Update {v}"},
	"log":       {"Log", "Registro", "Journal", "Protokoll"},
	"activity":  {"Activity", "Actividad", "Activité", "Aktivität"},
	"node.dev":  {"Devices", "Dispositivos", "Appareils", "Geräte"},
	"node.core": {"SpoolUp", "SpoolUp", "SpoolUp", "SpoolUp"},
	"node.game": {"Star Citizen", "Star Citizen", "Star Citizen", "Star Citizen"},

	"dev.connected#one":   {"{n} connected", "{n} conectado", "{n} connecté", "{n} verbunden"},
	"dev.connected#other": {"{n} connected", "{n} conectados", "{n} connectés", "{n} verbunden"},
	"dev.none":            {"None", "Ninguno", "Aucun", "Keine"},
	"dev.offline":         {"Offline", "Desconectados", "Hors ligne", "Offline"},
	"dev.waiting":         {"Wants to connect", "Quiere conectarse", "Veut se connecter", "Möchte sich verbinden"},
	"dev.blocked":         {"Blocked", "Bloqueado", "Bloqué", "Blockiert"},
	"core.ok":             {"Running", "En marcha", "En marche", "Läuft"},
	"core.attn":           {"Action needed", "Acción necesaria", "À faire", "Aktion nötig"},
	"game.notfound":       {"Not found", "No encontrado", "Introuvable", "Nicht gefunden"},
	"game.notrunning":     {"Not running", "No está abierto", "Pas lancé", "Läuft nicht"},
	"game.live":           {"Live", "En vivo", "En direct", "Live"},
	"game.connecting":     {"Connecting", "Conectando", "Connexion", "Verbinde"},
	"game.keys":           {"Keys", "Teclas", "Touches", "Tasten"},
	"game.refused":        {"Refused", "Rechazado", "Refusé", "Abgelehnt"},
	"game.pass":           {"Setup not finished", "Falta terminar", "À terminer", "Nicht fertig"},
	"game.off":            {"Live data off", "Datos en vivo desactivados", "Données en direct coupées", "Live-Daten aus"},
	"game.admin":          {"Administrator", "Administrador", "Administrateur", "Administrator"},
	"actions#one":         {"{n} action", "{n} acción", "{n} action", "{n} Aktion"},
	"actions#other":       {"{n} actions", "{n} acciones", "{n} actions", "{n} Aktionen"},

	"wire.linked":     {"Linked", "Enlazado", "Relié", "Verbunden"},
	"wire.pairing":    {"Pairing", "Emparejando", "Appairage", "Kopplung"},
	"wire.blocked":    {"Blocked", "Bloqueado", "Bloqué", "Blockiert"},
	"wire.live":       {"Live", "En vivo", "Direct", "Live"},
	"wire.keys":       {"Keys", "Teclas", "Touches", "Tasten"},
	"wire.connecting": {"Connecting", "Conectando", "Connexion", "Verbinde"},
	"wire.refused":    {"Refused", "Rechazado", "Refusé", "Abgelehnt"},

	"hl.pending":       {"{name} wants to connect", "{name} quiere conectarse", "{name} veut se connecter", "{name} möchte sich verbinden"},
	"hl.nonet":         {"No network", "Sin red", "Pas de réseau", "Kein Netzwerk"},
	"hl.blocked":       {"Devices can't reach this PC", "Los dispositivos no llegan a este PC", "Les appareils ne joignent pas ce PC", "Geräte erreichen diesen PC nicht"},
	"hl.nogame":        {"Star Citizen not found", "Star Citizen no encontrado", "Star Citizen introuvable", "Star Citizen nicht gefunden"},
	"hl.ready":         {"Scan the code to add a device", "Escanea el código para añadir un dispositivo", "Scannez le code pour ajouter un appareil", "Scanne den Code, um ein Gerät hinzuzufügen"},
	"hl.wait":          {"Waiting for your devices", "Esperando a tus dispositivos", "En attente de vos appareils", "Warte auf deine Geräte"},
	"hl.admin":         {"Star Citizen runs as administrator", "Star Citizen se ejecuta como administrador", "Star Citizen tourne en administrateur", "Star Citizen läuft als Administrator"},
	"hl.devices#one":   {"1 device connected", "1 dispositivo conectado", "1 appareil connecté", "1 Gerät verbunden"},
	"hl.devices#other": {"{n} devices connected", "{n} dispositivos conectados", "{n} appareils connectés", "{n} Geräte verbunden"},
	"hl.live":          {"Star Citizen live", "Star Citizen en vivo", "Star Citizen en direct", "Star Citizen live"},
	"hl.keys":          {"Star Citizen running", "Star Citizen abierto", "Star Citizen lancé", "Star Citizen läuft"},
	"hl.idle":          {"Star Citizen not running", "Star Citizen no está abierto", "Star Citizen pas lancé", "Star Citizen läuft nicht"},

	"setup":            {"Setup", "Configuración", "Installation", "Einrichtung"},
	"setup.done":       {"All set", "Todo listo", "Tout est prêt", "Alles bereit"},
	"setup.left#one":   {"1 to do", "1 pendiente", "1 à faire", "1 offen"},
	"setup.left#other": {"{n} to do", "{n} pendientes", "{n} à faire", "{n} offen"},

	"row.game":             {"Star Citizen", "Star Citizen", "Star Citizen", "Star Citizen"},
	"row.tel":              {"Live data", "Datos en vivo", "Données en direct", "Live-Daten"},
	"row.keys":             {"Keys", "Teclas", "Touches", "Tasten"},
	"row.net":              {"Network", "Red", "Réseau", "Netzwerk"},
	"game.running":         {"running", "abierto", "lancé", "läuft"},
	"game.also":            {"also {list}", "también {list}", "aussi {list}", "auch {list}"},
	"game.choose":          {"Choose folder", "Elegir carpeta", "Choisir le dossier", "Ordner wählen"},
	"tel.live":             {"Live", "En vivo", "En direct", "Live"},
	"tel.connecting":       {"Connecting", "Conectando", "Connexion", "Verbinde"},
	"tel.stale":            {"Paused by the game", "Pausado por el juego", "En pause dans le jeu", "Vom Spiel pausiert"},
	"tel.denied":           {"Refused by the game · restart Star Citizen", "Rechazado por el juego · reinicia Star Citizen", "Refusé par le jeu · relancez Star Citizen", "Vom Spiel abgelehnt · Star Citizen neu starten"},
	"tel.pass":             {"One step left · click Finish, then restart Star Citizen", "Pulsa Terminar y reinicia el juego", "Terminer, puis relancez le jeu", "Fertigstellen, dann Spiel neu starten"},
	"tel.on.idle":          {"On · from the next game start", "Activado · desde el próximo inicio", "Activé · au prochain lancement", "An · ab dem nächsten Spielstart"},
	"tel.on.run":           {"On · restart Star Citizen", "Activado · reinicia Star Citizen", "Activé · relancez Star Citizen", "An · Star Citizen neu starten"},
	"tel.off":              {"Off", "Desactivado", "Désactivé", "Aus"},
	"tel.unsup":            {"Not in Star Citizen {version}", "No disponible en Star Citizen {version}", "Absent de Star Citizen {version}", "Nicht in Star Citizen {version}"},
	"tel.noservice":        {"Not in this game build", "No disponible en esta versión", "Absent de cette version", "Nicht in dieser Version"},
	"tel.nogame":           {"Needs Star Citizen", "Necesita Star Citizen", "Requiert Star Citizen", "Braucht Star Citizen"},
	"tel.x.unsupported":    {"unreadable data", "datos ilegibles", "données illisibles", "unlesbare Daten"},
	"tel.x.external":       {"open to your whole network", "abierto a toda tu red", "ouvert à tout votre réseau", "für dein ganzes Netzwerk offen"},
	"tel.x.actions-paused": {"keys for a few minutes", "teclas durante unos minutos", "touches pendant quelques minutes", "Tasten für ein paar Minuten"},
	"tel.x.no-actions-yet": {"actions once you're in the world", "acciones al entrar en el mundo", "actions une fois dans le monde", "Aktionen, sobald du in der Welt bist"},
	"tel.enable":           {"Turn on", "Activar", "Activer", "Einschalten"},
	"tel.actionsoff":       {"Game actions off", "Acciones del juego desactivadas", "Actions du jeu coupées", "Spielaktionen aus"},
	"tel.restart":          {"Restart the game", "Reinicia el juego", "Relancez le jeu", "Spiel neu starten"},
	"tel.undo":             {"Undo", "Deshacer", "Annuler", "Rückgängig"},
	"tel.finish":           {"Finish", "Terminar", "Terminer", "Fertigstellen"},
	"tel.paste":            {"Or paste Game Telemetry Passphrase", "O pega Game Telemetry Passphrase", "Ou collez Game Telemetry Passphrase", "Oder Game Telemetry Passphrase einfügen"},
	"tel.where":            {"Star Citizen: Options > Comms, FOIP, VR & Head Tracking > Game Telemetry Passphrase", "Star Citizen: Options > Comms, FOIP, VR & Head Tracking > Game Telemetry Passphrase", "Star Citizen: Options > Comms, FOIP, VR & Head Tracking > Game Telemetry Passphrase", "Star Citizen: Options > Comms, FOIP, VR & Head Tracking > Game Telemetry Passphrase"},
	"tel.saved":            {"Passphrase saved", "Contraseña guardada", "Phrase secrète enregistrée", "Passphrase gespeichert"},
	"tel.turnedon":         {"Live data turned on", "Datos en vivo activados", "Données en direct activées", "Live-Daten eingeschaltet"},
	"tel.turnedoff":        {"Live data turned off", "Datos en vivo desactivados", "Données en direct coupées", "Live-Daten ausgeschaltet"},
	"keys.binds":           {"{binds} binds · {custom} yours", "{binds} asignaciones · {custom} tuyas", "{binds} raccourcis · {custom} à vous", "{binds} Belegungen · {custom} eigene"},
	"keys.dry":             {"Test mode · no keys pressed", "Modo de prueba · sin teclas", "Mode test · aucune touche", "Testmodus · keine Tasten"},
	"keys.admin":           {"Blocked · Star Citizen runs as administrator", "Bloqueadas · Star Citizen es administrador", "Bloquées · Star Citizen en administrateur", "Blockiert · Star Citizen als Administrator"},
	"keys.none":            {"Load with Star Citizen", "Se cargan con Star Citizen", "Chargées avec Star Citizen", "Kommen mit Star Citizen"},
	"keys.need#one":        {"1 button without a key", "1 botón sin tecla", "1 bouton sans touche", "1 Knopf ohne Taste"},
	"keys.need#other":      {"{n} buttons without a key", "{n} botones sin tecla", "{n} boutons sans touche", "{n} Knöpfe ohne Taste"},
	"keys.load":            {"Profile installed · load “SpoolUp Keyboard” in Star Citizen", "Perfil instalado · carga “SpoolUp Keyboard” en Star Citizen", "Profil installé · chargez « SpoolUp Keyboard » dans Star Citizen", "Profil installiert · lade „SpoolUp Keyboard“ in Star Citizen"},
	"keys.install":         {"Install keybind profile", "Instalar perfil de teclas", "Installer le profil de touches", "Tastenprofil installieren"},
	"keys.remove":          {"Remove profile", "Quitar perfil", "Retirer le profil", "Profil entfernen"},
	"keys.installed":       {"Profile installed", "Perfil instalado", "Profil installé", "Profil installiert"},
	"net.fw":               {"Blocked · click Allow devices, then Yes", "Bloqueada · pulsa Permitir y luego Sí", "Bloqué · Autoriser, puis Oui", "Blockiert · Geräte erlauben, dann Ja"},
	"net.none":             {"No network", "Sin red", "Pas de réseau", "Kein Netzwerk"},
	"net.fix":              {"Allow devices", "Permitir dispositivos", "Autoriser les appareils", "Geräte erlauben"},
	"net.unknown":          {"firewall not checked", "firewall sin comprobar", "pare-feu non vérifié", "Firewall nicht geprüft"},
	"row.ships":            {"Ships", "Naves", "Vaisseaux", "Schiffe"},
	"ships.n#one":          {"1 ship", "1 nave", "1 vaisseau", "1 Schiff"},
	"ships.n#other":        {"{n} ships", "{n} naves", "{n} vaisseaux", "{n} Schiffe"},
	"ships.none":           {"None", "Ninguna", "Aucun", "Keine"},
	"ships.open":           {"Hangar open", "Hangar abierto", "Hangar ouvert", "Hangar offen"},
	"ships.read#one":       {"1 from RSI", "1 de RSI", "1 depuis RSI", "1 von RSI"},
	"ships.read#other":     {"{n} from RSI", "{n} de RSI", "{n} depuis RSI", "{n} von RSI"},
	"ships.noships":        {"No ships found", "Ninguna nave encontrada", "Aucun vaisseau trouvé", "Keine Schiffe gefunden"},
	"ships.failed":         {"Hangar not read", "Hangar sin leer", "Hangar non lu", "Hangar nicht gelesen"},
	"ships.rsi":            {"RSI hangar", "Hangar de RSI", "Hangar RSI", "RSI-Hangar"},
	"ships.nowebview":      {"Needs Microsoft Edge WebView2", "Necesita Microsoft Edge WebView2", "Requiert Microsoft Edge WebView2", "Braucht Microsoft Edge WebView2"},
	"ships.undone":         {"Hangar read undone", "Lectura del hangar deshecha", "Lecture du hangar annulée", "Hangar-Lesung rückgängig"},

	"conn.title":   {"Add a device", "Añadir un dispositivo", "Ajouter un appareil", "Gerät hinzufügen"},
	"conn.copy":    {"Copy address", "Copiar dirección", "Copier l'adresse", "Adresse kopieren"},
	"conn.copied":  {"Address copied", "Dirección copiada", "Adresse copiée", "Adresse kopiert"},
	"conn.new":     {"New code", "Código nuevo", "Nouveau code", "Neuer Code"},
	"conn.newdone": {"New code ready", "Código nuevo listo", "Nouveau code prêt", "Neuer Code bereit"},
	"conn.blocked": {"Allow devices first (Network)", "Primero permite dispositivos (Red)", "Autorisez d'abord les appareils (Réseau)", "Erst Geräte erlauben (Netzwerk)"},
	"conn.nonet":   {"No network", "Sin red", "Pas de réseau", "Kein Netzwerk"},
	"pend.wants":   {"wants to connect", "quiere conectarse", "veut se connecter", "möchte sich verbinden"},
	"pend.pin":     {"PIN", "PIN", "PIN", "PIN"},
	"pend.allow":   {"Allow", "Permitir", "Autoriser", "Erlauben"},
	"pend.deny":    {"Deny", "Rechazar", "Refuser", "Ablehnen"},
	"pend.allowed": {"{name} allowed", "{name} permitido", "{name} autorisé", "{name} erlaubt"},

	"dev.title":       {"Devices", "Dispositivos", "Appareils", "Geräte"},
	"dev.empty":       {"No devices", "Sin dispositivos", "Aucun appareil", "Keine Geräte"},
	"dev.online":      {"Online", "Conectado", "En ligne", "Online"},
	"dev.seen":        {"Seen {when}", "Visto {when}", "Vu {when}", "Gesehen {when}"},
	"dev.thispc":      {"This PC", "Este PC", "Ce PC", "Dieser PC"},
	"kind.deck":       {"Deck", "Panel", "Deck", "Deck"},
	"kind.streamdeck": {"Stream Deck", "Stream Deck", "Stream Deck", "Stream Deck"},
	"kind.local":      {"Apps on this PC", "Apps de este PC", "Applis de ce PC", "Apps auf diesem PC"},
	"kind.plugin":     {"Plugin", "Plugin", "Plugin", "Plugin"},
	"dev.rename":      {"Rename", "Renombrar", "Renommer", "Umbenennen"},
	"dev.remove":      {"Remove", "Quitar", "Retirer", "Entfernen"},
	"dev.remove.q":    {"Remove {name}?", "¿Quitar {name}?", "Retirer {name} ?", "{name} entfernen?"},
	"dev.removed":     {"{name} removed", "{name} quitado", "{name} retiré", "{name} entfernt"},
	"cancel":          {"Cancel", "Cancelar", "Annuler", "Abbrechen"},
	"save":            {"Save", "Guardar", "Enregistrer", "Speichern"},
	"saved":           {"Saved", "Guardado", "Enregistré", "Gespeichert"},
	"today":           {"today {time}", "hoy {time}", "aujourd'hui {time}", "heute {time}"},

	"log.all":     {"All", "Todo", "Tout", "Alle"},
	"log.warn":    {"Warnings", "Avisos", "Alertes", "Warnungen"},
	"log.empty":   {"Nothing yet", "Nada aún", "Rien pour l'instant", "Noch nichts"},
	"diag.copy":   {"Copy diagnostics", "Copiar diagnóstico", "Copier le diagnostic", "Diagnose kopieren"},
	"diag.copied": {"Diagnostics copied", "Diagnóstico copiado", "Diagnostic copié", "Diagnose kopiert"},

	"lights.discover": {"Discover", "Descubrir", "Découvrir", "Suchen"},
	"lights.add":      {"Add", "Añadir", "Ajouter", "Hinzufügen"},
	"lights.found":    {"Found", "Encontradas", "Trouvées", "Gefunden"},
	"lights.nofound":  {"Nothing new found", "Nada nuevo", "Rien de nouveau", "Nichts Neues gefunden"},
	"lights.yours":    {"Your lights", "Tus luces", "Vos lumières", "Deine Lichter"},
	"lights.empty":    {"No lights", "Sin luces", "Aucune lumière", "Keine Lichter"},
	"lights.test":     {"Test", "Probar", "Tester", "Testen"},
	"lights.ok":       {"Responding", "Responde", "Répond", "Antwortet"},
	"lights.bad":      {"Not responding", "No responde", "Ne répond pas", "Antwortet nicht"},
	"lights.tested":   {"Flashed {name}", "{name} parpadeó", "{name} a clignoté", "{name} hat geblinkt"},
	"lights.kind":     {"Kind", "Tipo", "Type", "Art"},
	"lights.name":     {"Name", "Nombre", "Nom", "Name"},
	"lights.host":     {"Address", "Dirección", "Adresse", "Adresse"},
	"lights.port":     {"Port", "Puerto", "Port", "Port"},
	"lights.url":      {"Home Assistant address", "Dirección de Home Assistant", "Adresse de Home Assistant", "Home-Assistant-Adresse"},
	"lights.token":    {"Access token", "Token de acceso", "Jeton d'accès", "Zugriffstoken"},
	"lights.entities": {"Light entity IDs", "IDs de entidad de luces", "ID d'entité des lumières", "Licht-Entitäts-IDs"},
	"lights.note.hue": {"Press the link button on the Hue Bridge, then Save.", "Pulsa el botón del Hue Bridge y luego Guardar.", "Appuyez sur le bouton du pont Hue, puis Enregistrer.", "Drücke die Taste an der Hue Bridge, dann Speichern."},
	"lights.saved":    {"Light saved", "Luz guardada", "Lumière enregistrée", "Licht gespeichert"},

	"set.lang":         {"Language", "Idioma", "Langue", "Sprache"},
	"set.auto":         {"Automatic", "Automático", "Automatique", "Automatisch"},
	"set.start":        {"Start with Windows", "Iniciar con Windows", "Démarrer avec Windows", "Mit Windows starten"},
	"set.disc":         {"Let the SpoolUp app find this PC", "Dejar que la app SpoolUp encuentre este PC", "Laisser l'app SpoolUp trouver ce PC", "SpoolUp-App diesen PC finden lassen"},
	"set.upd":          {"Check for updates", "Buscar actualizaciones", "Rechercher les mises à jour", "Nach Updates suchen"},
	"set.asst":         {"Assistant", "Asistente", "Assistant", "Assistent"},
	"set.asst.on":      {"Assistant (MCP)", "Asistente (MCP)", "Assistant (MCP)", "Assistent (MCP)"},
	"set.asst.run":     {"Run and plan", "Ruta y plan", "Tournée et plan", "Tour und Plan"},
	"set.asst.loc":     {"Location", "Ubicación", "Position", "Standort"},
	"set.asst.wallet":  {"Wallet and payouts", "Cartera y pagos", "Portefeuille et paiements", "Guthaben und Zahlungen"},
	"set.asst.player":  {"Player name", "Nombre del jugador", "Nom du joueur", "Spielername"},
	"set.asst.propose": {"Proposals and notes", "Propuestas y notas", "Propositions et notes", "Vorschläge und Notizen"},
	"set.dir":          {"Game folder", "Carpeta del juego", "Dossier du jeu", "Spielordner"},
	"set.dir.none":     {"Found automatically", "Se busca solo", "Trouvé automatiquement", "Automatisch gefunden"},
	"set.pc":           {"PC name", "Nombre del PC", "Nom du PC", "PC-Name"},
	"set.deck":         {"Open deck on this PC", "Abrir el panel en este PC", "Ouvrir le deck sur ce PC", "Deck auf diesem PC öffnen"},
	"set.open":         {"Open", "Abrir", "Ouvrir", "Öffnen"},
	"set.quit":         {"Quit SpoolUp", "Salir de SpoolUp", "Quitter SpoolUp", "SpoolUp beenden"},
	"set.quit.btn":     {"Quit", "Salir", "Quitter", "Beenden"},
	"set.quit.q":       {"Confirm quit", "Confirmar salida", "Confirmer", "Wirklich beenden"},

	"about.version": {"Version", "Versión", "Version", "Version"},
	"about.license": {"License", "Licencia", "Licence", "Lizenz"},
	"about.web":     {"Website", "Sitio web", "Site web", "Website"},
	"about.source":  {"Source code", "Código fuente", "Code source", "Quellcode"},
	"about.terms":   {"Terms", "Condiciones", "Conditions", "Bedingungen"},
	"about.privacy": {"Privacy", "Privacidad", "Confidentialité", "Datenschutz"},
	"about.cig":     {"Unofficial. Not affiliated with Cloud Imperium Games.", "No oficial. Sin relación con Cloud Imperium Games.", "Non officiel. Non affilié à Cloud Imperium Games.", "Inoffiziell. Nicht mit Cloud Imperium Games verbunden."},
}

// months for a device last seen on another day.
var months = [4][12]string{
	{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"},
	{"ene", "feb", "mar", "abr", "may", "jun", "jul", "ago", "sept", "oct", "nov", "dic"},
	{"janv.", "févr.", "mars", "avr.", "mai", "juin", "juil.", "août", "sept.", "oct.", "nov.", "déc."},
	{"Jan.", "Feb.", "März", "Apr.", "Mai", "Juni", "Juli", "Aug.", "Sept.", "Okt.", "Nov.", "Dez."},
}

// tr is a translator for one language.
type tr struct{ i int }

func newTr(lang string) tr { return tr{langIndex[lang]} }

// T returns the text for key with its arguments, given as name, value pairs.
func (t tr) T(key string, args ...any) string {
	vals := map[string]string{}
	for i := 0; i+1 < len(args); i += 2 {
		k, _ := args[i].(string)
		vals[k] = fmt.Sprint(args[i+1])
		if k == "n" {
			form := "#other"
			if n, ok := args[i+1].(int); ok && (n == 1 || (t.i == 2 && n == 0)) {
				form = "#one"
			}
			if _, ok := words[key+form]; ok {
				key += form
			}
		}
	}
	row, ok := words[key]
	if !ok {
		return key
	}
	s := row[t.i]
	if s == "" {
		s = row[0]
	}
	if strings.Contains(s, "{") {
		for k, v := range vals {
			s = strings.ReplaceAll(s, "{"+k+"}", v)
		}
	}
	return s
}

// clock is a time of day: 2:05 PM in English, 14:05 elsewhere.
func (t tr) clock(at time.Time) string {
	if t.i == 0 {
		return at.Format("3:04 PM")
	}
	return at.Format("15:04")
}

// seen is when a device was last connected: a time today, else a date.
func (t tr) seen(at, now time.Time) string {
	y1, m1, d1 := at.Date()
	y2, m2, d2 := now.Date()
	if y1 == y2 && m1 == m2 && d1 == d2 {
		return t.T("today", "time", t.clock(at))
	}
	m := months[t.i][at.Month()-1]
	switch t.i {
	case 0:
		return fmt.Sprintf("%s %d", m, at.Day())
	case 3:
		return fmt.Sprintf("%d. %s", at.Day(), m)
	}
	return fmt.Sprintf("%d %s", at.Day(), m)
}

// systemLang is Windows' display language ("en" elsewhere).
var systemLang = func() string { return "en" }

// PendingText is the notification for a device asking to connect, in lang
// ("" follows Windows).
func PendingText(lang, name, pin string) string {
	if lang == "" {
		lang = systemLang()
	}
	return newTr(lang).T("hl.pending", "name", name) + " · " + pin
}

// languageNames are the language list's entries, each in its own language.
var languageNames = []struct{ Code, Name string }{
	{"en", "English"}, {"es", "Español"}, {"fr", "Français"}, {"de", "Deutsch"},
}
