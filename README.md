# SpoolUp

SpoolUp is a control deck for Star Citizen on a tablet, phone or Stream Deck.
A program on the gaming PC presses one game action per touch and sends the
game's live state to the deck.

<p align="center">
  <img src="docs/img/deck-meridian.png" alt="The deck on a tablet in the Meridian theme: the Fight station with shields, weapons, targeting and a missile alert" width="100%">
</p>

<table>
<tr>
<td><img src="docs/img/deck-ironclad.png" alt="The Ironclad theme"></td>
<td><img src="docs/img/deck-deadfront-steel.png" alt="The Deadfront Steel theme"></td>
<td><img src="docs/img/deck-deadfront-brass.png" alt="The Deadfront Brass theme"></td>
</tr>
<tr>
<td><img src="docs/img/window.png" alt="The SpoolUp window on the PC: devices, Star Citizen state, setup checks and a QR code"></td>
<td><img src="docs/img/phone.png" alt="The deck on a phone"></td>
<td><img src="docs/img/streamdeck.png" alt="SpoolUp on a Stream Deck"></td>
</tr>
</table>

## Download

[`SpoolUp.exe`](https://github.com/xattribution/SpoolUp/releases/latest) for
Windows 10 and 11. The same release has the Stream Deck plugin
(`SpoolUp.streamDeckPlugin`) and the Android app (`SpoolUp-<version>.apk`).

## Set up

You need the gaming PC and a tablet or phone on the same home network.

1. Run `SpoolUp.exe`. No installer. The SpoolUp window opens and an icon
   appears in the notification area. If Windows asks about network access,
   allow private networks.
2. In the SpoolUp window, click **Turn on** next to **Live data**. Needs Star
   Citizen 5.0 or newer; takes effect at the next game start.
3. Scan the QR code in the SpoolUp window with the tablet or phone camera. Or
   open the Android app, pick the PC, and click **Allow** in the SpoolUp
   window when the PIN matches.

If **Network** says **Blocked**, click **Allow devices**, then **Yes** in Windows.
Public networks are fine. If **Live data** shows **Finish**, click it and restart
Star Citizen.

**Start with Windows** is off until you turn it on in **Settings**.

## What it does

- Presses one Star Citizen action per touch, key press or dial step.
- Shows live state: landing gear, VTOL, lights, doors, speed, altitude,
  heading, G, hydrogen and quantum fuel, boost, power per system, shields by
  face, hull, master mode, quantum drive, the ten warning lamps, flight
  assists, weapon groups, countermeasures; on foot health, oxygen, hunger,
  thirst, temperature, location, jurisdiction, armistice, CrimeStat, wallet,
  contract.
- Shows values the game doesn't report as unknown.
- Five stations: **Fly**, **Fight**, **Work** (mining, salvage, scanning),
  **Systems**, **On Foot**. With **Follow the game** on, the deck switches
  station with your seat and mode.
- Quick bar on every station: mobiGlas, Star Map, chat, contacts, third
  person, lights, ATC, push-to-talk, operator mode, master mode; on foot
  flashlight, helmet, inventory.
- Status strip: warning lamps, hull, shields, hydrogen, location. Tap a lamp to
  open its station.
- Alerts with sound and vibration, set per severity on each device: missile
  inbound, taking fire, shields low, hull critical, fuel low, gear up low and
  slow, gear down at speed, armistice zone, CrimeStat, oxygen, health, hunger,
  thirst, unbreathable air, radiation, quantum ready, arrived, contract ending,
  death, incapacitated, system faults, poor connection.
- Four themes: Meridian, Ironclad, Deadfront Steel, Deadfront Brass.
- English, Spanish, French and German.
- Demo with a simulated game: `SpoolUp.exe --demo` (presses no keys), or the
  demo on the website.

## Stream Deck

Needs the Stream Deck app 7.1 or newer. Double-click
`SpoolUp.streamDeckPlugin`; it pairs with SpoolUp on the same PC and installs
a profile per Stream Deck model.

- Keys: any catalog action with its state, gauges, single warning lamps, the
  top alert, quantum drive, shield faces, info (location, CrimeStat,
  contract), saved camera views, link status.
- Profiles: a page per station plus **Camera**. The + XL and XL layouts are
  the full set; the 15-key gets each page's main keys; Mini, + and Neo a
  short layout.
- Dials (Stream Deck + and + XL): instruments, ship, power, quantum, operator
  mode, camera. The camera dial moves one step per detent.
- A refused press shows the reason: FOCUS, UNBOUND, SEAT, MODE, RATE or OFF.

## Android

`SpoolUp-<version>.apk` on the releases page. It finds the PC on the network,
keeps the screen on, vibrates, and stays paired when the PC's address changes.
On iPad and iPhone use Safari: scan the QR code, then **Share → Add to Home
Screen**.

## Lights

WLED, Philips Hue, Govee (LAN control), Razer Chroma (through Synapse),
OpenRGB and Home Assistant. In the SpoolUp window: **Lights → Discover**, or
**Add**. Lights show the most serious alert and the current activity (combat,
quantum, armistice, dead). They press nothing.

## Keys and the game's API

Each touch is one press of one action. SpoolUp has no macros, sequences,
repeats or timed presses, and alerts press nothing. A press reaches the game
one of two ways:

1. **Game API.** With live data on, actions the game lists as triggerable go
   through `TriggerGameAction`. Star Citizen doesn't need to be in front.
   Exceptions: eject, self-destruct, emergency exit, quantum engage and the
   other red buttons need the game in front.
2. **Your keybind.** Other actions press the key bound in Star Citizen (or the
   default key) once with Windows `SendInput`, only while Star Citizen is the
   window in front. Otherwise the press is refused.

If the game doesn't act on an API press (the action isn't available from your
seat, or it fails), SpoolUp presses the keybind once instead and uses the
keybind for that action until the game restarts. An unclear answer presses
nothing a second time.

Held keys are released when Star Citizen leaves the front, when the device
that held them disconnects, and after two minutes at most.

Game files SpoolUp reads: `actionmaps.xml` (keybinds), `user.cfg` and the
profile's `attributes.xml` (telemetry settings and passphrase),
`build_manifest.id` (version), the RSI Launcher log and new lines of
`Game.log` (telemetry port). It doesn't read or change game memory or talk to
the game's servers.

Game files SpoolUp writes, only on your click:

- **Turn on** (live data): adds telemetry lines to the end of `user.cfg`
  between two SpoolUp comment lines, after a timestamped backup. **Undo**
  removes them.
- **Install keybind profile**: writes `SpoolUp-Keyboard.xml` to the game's
  `Controls\Mappings` folder. Load it in game:
  1. Options → Keybindings → Advanced Controls Customization.
  2. Control Profiles.
  3. Select **SpoolUp Keyboard**.

  **Remove profile** deletes the file.
- `SpoolUp.exe --undo-game-setup` removes both from every game install it
  finds.

Devices pair with a one-time QR code (expires after 10 minutes) or by approval
with a PIN. Each device has its own token, listed and removable in the
window. The window's API answers only on the PC itself.

## Troubleshooting

| Message | Fix |
|---|---|
| Network: Blocked | Click **Allow devices**, then **Yes** in Windows. Works on Public and Private networks. |
| Star Citizen runs as administrator | Start Star Citizen normally, or run SpoolUp as administrator. API presses aren't affected. |
| Live data: One step left | Click **Finish**, then restart Star Citizen. |
| Live data: Refused by the game | Restart Star Citizen. Still refused: in the game, open Options → Comms, FOIP, VR & Head Tracking, click **Game Telemetry Passphrase** to copy it, paste it in SpoolUp, click **Save**. |
| Live data stays off | Needs Star Citizen 5.0+, a game restart, and the right **Game folder** in Settings. In game: Options → Comms, FOIP, VR & Head Tracking → Game Telemetry. |
| Not in this game build | This game version has no telemetry service. SpoolUp uses keybinds. |
| user.cfg is linked to another file | Add the listed lines to the end of that file yourself. |
| Star Citizen not in front (deck) | Click into the game. |
| No key bound | Bind the action in game, or click **Install keybind profile**. |
| Game actions off | Click **Turn on**, then restart the game. |

To undo SpoolUp's game changes: `SpoolUp.exe --undo-game-setup`.

To uninstall: click **Undo** for live data, turn off **Start with Windows**,
quit SpoolUp, delete `SpoolUp.exe` and `%APPDATA%\SpoolUp`. A firewall rule
added by **Allow devices** is named "SpoolUp" in Windows Defender Firewall's inbound
rules.

For anything else: **Log → Copy diagnostics** in the SpoolUp window, then
open an [issue](https://github.com/xattribution/SpoolUp/issues). The log is
in `%APPDATA%\SpoolUp\logs\spoolup.log`.

## Build from source

Needs Go (the version in `go.mod` or newer) and Node.js 20 or newer for the
checks.

```
powershell -File scripts\build.ps1                 # checks, then dist\SpoolUp.exe and the Stream Deck plugin
go run ./cmd/spoolup --demo --dev . --console      # run from source with a simulated game
```

Architecture, checks and releases: [docs/DEVELOPMENT.md](docs/DEVELOPMENT.md).
Protocol: [docs/PROTOCOL.md](docs/PROTOCOL.md). Deck and themes:
[deck/README.md](deck/README.md). Android: [docs/ANDROID.md](docs/ANDROID.md).
Security: [SECURITY.md](SECURITY.md).

## Privacy and Terms

[Privacy](docs/PRIVACY.md) · [Terms](docs/TERMS.md) · [MIT license](LICENSE) ·
[Third-party notices](THIRD-PARTY-NOTICES.md)

Unofficial. Not affiliated with Cloud Imperium Games. Star Citizen is a
trademark of Cloud Imperium Games.
