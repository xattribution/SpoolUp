# SpoolUp

SpoolUp turns a tablet, a phone or a Stream Deck into a control deck for Star
Citizen. You run one small program, `SpoolUp.exe`, on your gaming PC; your
devices connect to it over your home network. Every touch presses one game
action, and the deck shows what the game reports back: landing gear, power,
shields, quantum drive, warning lamps, your health and location, and alerts
when something needs you. It's free, open source, and an unofficial fan
project.

> **Status:** SpoolUp 3.0 is new. It has been tested end to end against a
> simulated game; reports from the first players on the real game are very
> welcome ([open an issue](https://github.com/xattribution/SpoolUp/issues)).

<p align="center">
  <img src="docs/img/deck-meridian.png" alt="The deck on a tablet in the Meridian theme: landing gear, quantum drive, shields and warning lamps" width="100%">
</p>

<table>
<tr>
<td><img src="docs/img/deck-ironclad.png" alt="The Ironclad theme"></td>
<td><img src="docs/img/deck-deadfront-steel.png" alt="The Deadfront Steel theme"></td>
<td><img src="docs/img/deck-deadfront-brass.png" alt="The Deadfront Brass theme"></td>
</tr>
<tr>
<td><img src="docs/img/bridge.png" alt="The SpoolUp window on the PC: two devices linked, Star Citizen live, the setup checks and a QR code"></td>
<td><img src="docs/img/phone.png" alt="The deck on a phone"></td>
<td><img src="docs/img/streamdeck.png" alt="SpoolUp on a Stream Deck"></td>
</tr>
</table>

**Contents:** [Set up](#set-up-in-a-minute) · [What you get](#what-you-get) ·
[How pressing works](#how-pressing-works-and-why-its-safe) ·
[Privacy](#privacy) · [Troubleshooting](#troubleshooting) · [FAQ](#faq) ·
[Building from source](#building-from-source) · [Credits](#credits-and-disclaimer)

## Set up in a minute

You need Windows 10 or 11 on the gaming PC, and a tablet or phone on the same
home network.

1. **Download [`SpoolUp.exe`](https://github.com/xattribution/SpoolUp/releases/latest)
   and run it.** There is nothing to install: keep the file wherever you like.
   The SpoolUp window opens and an icon appears in the notification area.
   Windows may ask whether SpoolUp may use your network; allow it on private
   networks so your devices can reach the PC.
2. **Click Turn on next to Live data** in the SpoolUp window. This adds three
   documented settings to the game's `user.cfg` (Game Telemetry on, Game
   Telemetry Actions on, and Game Telemetry Debug Info on, which adds frame
   rate and ping), keeping a backup; **Undo** takes them out again. It needs
   Star Citizen 5.0 or newer and takes effect the next time the game starts.
   On older versions SpoolUp presses your own keybinds instead, and the live
   readouts stay dark. If the game runs with live data on but SpoolUp can't
   find its passphrase, the row asks you to paste it (Star Citizen shows it in
   its telemetry options); SpoolUp keeps it encrypted for your Windows account.
3. **Connect a device.** Scan the QR code in the SpoolUp window with the
   tablet's or phone's camera, or open the SpoolUp Android app, which finds the
   PC by itself (you confirm it with **Allow** in the SpoolUp window after
   checking the PIN). The deck opens in the browser, and the device stays
   paired.

Optional:

- **Stream Deck:** download `SpoolUp.streamDeckPlugin` from the same release
  and double-click it. It finds SpoolUp on the same PC and pairs itself, and
  it comes with a ready-made profile for each Stream Deck model.
- **Room lights:** in the SpoolUp window, **Lights** → **Discover** (or add one
  yourself). Your lights then glow with the game's alerts.
- **Start with Windows:** off until you turn it on in **Settings** or in the
  tray icon's menu.

SpoolUp keeps its settings and paired devices in `%APPDATA%\SpoolUp` and its
log in `%APPDATA%\SpoolUp\logs`. To remove SpoolUp, first click **Undo** for
live data (if you want the game's `user.cfg` back as it was) and turn off
**Start with Windows**, then quit it and delete `SpoolUp.exe` and that folder.
A firewall rule added by **Fix** is named "SpoolUp" in Windows Defender
Firewall's inbound rules.

## What you get

**Live game state**, read from Star Citizen's official Game Telemetry while
it's on:

- the game: in menu or in game, frame rate, ping, server
- you: health, oxygen, hunger and thirst, temperature, location and
  jurisdiction, armistice, CrimeStat, wallet, your contract and its timer
- your ship (as pilot): landing gear and VTOL, lights, doors and locks, speed,
  altitude, heading, G, hydrogen and quantum fuel, boost, the power of each
  system, shields by face, hull, master mode, the quantum drive from spool to
  arrival, the ten warning lamps and the flight assists (coupled, ESP, G-safe,
  speed limiter and more)
- weapons: the weapon groups, gimbals, missiles and countermeasures

Readouts the game doesn't report stay visibly "unknown", never "off". A few
toggles the game doesn't report (flight ready, helmet, flashlight, port locks)
are shown as SpoolUp's best guess and drawn differently, so you can tell.

**Alerts** from that state, with sound and vibration on the device (you
choose, by severity, which ones show, sound and vibrate): missile inbound, taking fire, shields low, hull critical,
hydrogen or quantum fuel low, boost depleted, gear up while low and slow, gear
down at speed, entering or leaving an armistice zone, CrimeStat, oxygen and
health low, hungry and thirsty, unbreathable air, radiation, quantum ready and
arrived, contract ending soon, you died or are incapacitated, a system fault
on the warning panel, and a poor connection. Alerts never cover your
controls, and an alert never presses anything.

**Four themes**, each its own way of drawing and operating the same controls:

- **Meridian:** a glass flight instrument, deep blue-black with one electric
  cyan.
- **Ironclad:** a warship's engineering console, with guarded toggle switches,
  rotary selectors, dials and lamps.
- **Deadfront Steel:** one console of black glass in a machined steel frame;
  legends stay dark until their lamp lights them, with faders, a panel-bus dial
  and a guarded pull handle.
- **Deadfront Brass:** the same console in cream enamel and engraved brass,
  with guilloché dials, a quantum telegraph and green glass jewels; its night
  dim turns the enamel to a warm oxblood.

**Five stations** that follow the game: **FLY**, **FIGHT**, **WORK** (mining,
salvage and scanning), **SYSTEMS** and **ON FOOT**. With **Follow the game** on,
the deck switches to the station for what you're doing (flying, in a turret or
under fire, in an operator mode, on foot), and you can always pick one
yourself. Every station has a **quick bar** (mobiGlas, Star Map, chat,
contacts, third person, lights, ATC, push-to-talk, the operator and master
modes; flashlight, helmet and inventory on foot) and a **status strip** with
the ten warning lamps, hull, shields, hydrogen and where you are; tap a lamp
to go to what deals with it. English, Español, Français and Deutsch.

**Stream Deck** (free plugin, Stream Deck app 7.1 or newer): keys for any
catalog action with its live state, gauges (hull, shields, fuel, speed,
altitude, heading, health, ping…), single warning lamps, the top alert,
the quantum drive, the shield faces, info (location, CrimeStat, contract),
saved camera views and the link status. The ready-made profiles are laid out
for the Stream Deck + XL and XL first: a page per station (Fly, Fight, Work,
Systems, On Foot) plus a **Camera** page, with the page keys, Follow, Alerts
and Status in the same place on every page and the keys in groups with room
between them. The 15-key gets each page's top tasks; the Mini, + and Neo a
simple layout. Dials on the Stream Deck + and + XL show instruments, ship,
power, quantum and operator modes, and a **Camera dial** zooms, changes the
field of view, orbits, tilts, focuses or raises the camera one step per detent
you turn. A refused press says why in one word (FOCUS, UNBOUND, SEAT, MODE,
RATE, OFF).
**Room lights** that follow the game: WLED, Philips Hue, Govee (LAN control),
Razer Chroma (through Synapse on the PC), OpenRGB and Home Assistant. They
show the most serious alert and what you're doing (in combat, in quantum, in
an armistice zone, dead). They only show; they never press anything.

**A demo** with a simulated game: `SpoolUp.exe --demo` on the PC (it presses no
keys), or the deck's demo on the website, no PC needed.

## How pressing works, and why it's safe

Every touch, key press or dial step is **one press of one action**. SpoolUp
has no macros, no sequences, no repeats and nothing that presses on a timer or
because of what the game reports. A press reaches the game in one of two ways:

1. **Through the game's own API.** When live data is on and the game lists the
   action as one a client may trigger, SpoolUp asks the game to do it
   (`TriggerGameAction`). No keys are involved, and Star Citizen doesn't need
   to be the window in front, except for the dangerous actions (eject,
   self-destruct, emergency exit, engaging the quantum drive and the other
   red buttons), which need it in front either way. When the game answers
   that it did nothing (the action isn't active from your seat, or it
   failed), SpoolUp presses your keybind for it once instead, and keeps using
   the keybind for it until the game restarts. When the game's answer is
   unclear, nothing is pressed a second time.
2. **Through your own keybind.** Otherwise SpoolUp presses the key you bound
   to that action in Star Citizen (or the game's default key), once, with
   Windows' `SendInput`, and **only while Star Citizen is the window in
   front**. A press while another window is in front is refused, not sent
   elsewhere.

A key that went down always comes up: held keys are let go when Star Citizen
leaves the front, when the device that held them disconnects or goes quiet,
and after two minutes at most.

**The game is never touched.** SpoolUp doesn't read or change the game's
memory, inject anything, hook into the game or talk to its servers. The only
game files it reads are your keybinds (`actionmaps.xml`), the telemetry
settings and passphrase (`user.cfg` and your profile's `attributes.xml`) and
the version (`build_manifest.id`); to find the game it also reads the RSI
Launcher's log, and while the game runs, the new lines of its `Game.log` (for
the telemetry service's port). It writes game files only when you click for it:

- **Turn on live data** adds the telemetry lines at the end of the game's
  `user.cfg`, between two SpoolUp comment lines, after saving a timestamped
  backup next to it. **Undo** removes exactly those lines.
- **Install keybind profile** (optional) writes `SpoolUp-Keyboard.xml` into the
  game's `Controls\Mappings` folder: your current binds plus keys for the few
  actions that have no default key, which you then load in the game yourself
  (Options → Keybindings → Advanced Controls Customization → Control
  Profiles). **Remove profile** deletes the file.
- **`SpoolUp.exe --undo-game-setup`** takes both back for every copy of the
  game it finds, and prints what it did (see Troubleshooting).

**Devices must be paired.** A device pairs by scanning the QR code (a one-time
code that expires after 10 minutes) or by being approved on the PC with a
PIN. Each device gets its own token, which you can see and remove in the
SpoolUp window. The SpoolUp window and its settings answer only the PC itself.

## Privacy

- Game data stays on your PC and the devices you pair on your home network.
  There are no accounts, no analytics and no tracking.
- The only request SpoolUp makes to the internet is the **update check**: once
  at start and once a day it asks GitHub for the latest release's version
  number, sending nothing about you. Turn it off in **Settings** →
  **Check for updates**. SpoolUp never downloads or installs anything itself.
- **Lights** talk only to the devices you add, on your network or your PC.
- Fonts are built in; the deck loads nothing from other sites.
- **Copy diagnostics** (in the SpoolUp window's **Log**) and `SpoolUp.exe --diagnose`
  make a report for a bug report with no IP addresses, names, tokens, codes or
  passphrase. Nothing leaves your PC unless you post it yourself.

Questions about privacy or support: [GitHub issues](https://github.com/xattribution/SpoolUp/issues).

## Troubleshooting

The SpoolUp window checks the usual problems itself and says what to do. The
common ones:

- **"Windows marks this network Public" or "Windows Firewall blocks
  SpoolUp":** devices can't reach the PC. Click **Fix**; Windows asks you to
  confirm, then SpoolUp is allowed on your local network. (Or set your network
  to Private in Windows' settings.)
- **"Star Citizen runs as administrator":** Windows then drops key presses
  from programs that aren't. Start Star Citizen normally, or run SpoolUp as
  administrator too. Presses through the game's API aren't affected.
- **"Star Citizen refused live data":** your `user.cfg` sets a telemetry
  passphrase SpoolUp doesn't know. Click **Repair**, then restart the game.
- **Live data stays off:** it needs Star Citizen 5.0 or newer, takes effect
  only at the next game start, and the game must be the copy SpoolUp found
  (Settings → **Game folder**). In game you can check **Options → Comms, FOIP,
  VR & Head Tracking → Game Telemetry**.
- **"This build has no live data":** the game's own log says this version of
  Star Citizen has no telemetry service. Nothing to fix on your side; SpoolUp
  presses your keybinds.
- **"user.cfg is linked to another file":** you share one `user.cfg` between
  game channels with a link, and SpoolUp won't break it. Add the three lines
  the message lists to the end of that file yourself.
- **"Star Citizen isn't in front" on the deck:** the action has no API route
  (or is one of the dangerous ones), so SpoolUp presses its key, and only
  while the game is the window in front. Click into the game.
- **Uninstalling, or taking back what SpoolUp changed in the game:** run
  `SpoolUp.exe --undo-game-setup` from a terminal. It removes SpoolUp's lines
  from every copy's `user.cfg` and the SpoolUp keybind profile file, leaves
  everything else alone, prints what it did, and works whether SpoolUp is
  running or not.
- **"No key bound":** the action has no key. Bind one in the
  game, or click **Install keybind profile** in the SpoolUp window.
- **Anything else:** click **Log** → **Copy diagnostics** in the SpoolUp window and paste
  it into an [issue](https://github.com/xattribution/SpoolUp/issues). The log
  is in `%APPDATA%\SpoolUp\logs\spoolup.log`.

## FAQ

**Is it allowed?** SpoolUp uses the Game Telemetry service Cloud Imperium
publishes for third-party tools
([official documentation](https://developers.robertsspaceindustries.com/sc/sdk/5.0.0/telemetry/))
and is built to follow the Star Citizen Developer Terms. They say: *"The
player controls each action. Display only permitted data to the player it
concerns. Send only documented commands that the player deliberately
initiates, including through a physical button or accessible input. A display
may update automatically in response to telemetry. That update must never
trigger a gameplay action."* and *"Do not automate gameplay, use bots or
prohibited macros"*. That's how SpoolUp works: one deliberate touch, one press,
and live data only ever changes what you see. Where the game offers no API
route, SpoolUp presses your own keybind once, as a keyboard would. This is not
legal advice, and SpoolUp is not endorsed by Cloud Imperium Games.

**Is it free?** Yes, all of it, including the Stream Deck plugin and the
Android app, and it stays free: the Developer Terms ask that tools for Star
Citizen and all their features stay free, with no fees, ads, paywalls or paid
bundles. SpoolUp is MIT licensed.

**iPad or iPhone?** Use Safari: scan the QR code, then **Share → Add to Home
Screen** for a full-screen deck that opens like an app. There is no iOS app.

**Android?** The SpoolUp app (`SpoolUp-<version>.apk` on the releases page)
finds the PC by itself, keeps the screen on, vibrates properly and keeps you
paired when the PC's address changes. Chrome works too.

**Can I still use SpoolUp 2's layouts, voice commands or themes?** No: 3.0 is a
rewrite around the game's live data, and some 2.x features aren't in it (see
[CHANGELOG.md](CHANGELOG.md)). SpoolUp 2's releases stay on the releases page.

## Building from source

You need Go (the version in `go.mod` or newer) and, for the checks, Node.js 20
or newer. From the repository:

```
powershell -File scripts\build.ps1                 # checks, then dist\SpoolUp.exe and the Stream Deck plugin
go run ./cmd/spoolup --demo --dev . --console      # run from source with a simulated game
```

[docs/DEVELOPMENT.md](docs/DEVELOPMENT.md) explains the architecture, the
checks and releases; [docs/PROTOCOL.md](docs/PROTOCOL.md) is the protocol
decks and plugins speak; [deck/README.md](deck/README.md) covers the deck and
writing a theme; [docs/ANDROID.md](docs/ANDROID.md) the Android app.
Security problems: [SECURITY.md](SECURITY.md).

## Credits and disclaimer

SpoolUp is an unofficial fan project, made by players. This project is
unofficial and independent. It is neither endorsed nor supported by Roberts
Space Industries or Cloud Imperium Games, and it is not affiliated with them.
Star Citizen, Roberts Space Industries and Cloud Imperium are trademarks of
Cloud Imperium Games. SpoolUp uses no game artwork or logos: its icons and
themes are its own.

SpoolUp is [MIT licensed](LICENSE). The fonts and other third-party parts are
listed in [THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md).
