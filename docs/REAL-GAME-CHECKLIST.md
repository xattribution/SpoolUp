# First run against the real game

SpoolUp 3 has been tested end to end only against its simulated game
(`internal/mockgame`, `--demo`). The game installed while it was built was
4.10, which has no Game Telemetry. This is the checklist for the first time it
meets a telemetry-capable build (Star Citizen 5.0 or newer). Go through it in
order: each step relies on the ones before.

**Where failures show up**

- The **SpoolUp window** (the Bridge): the headline, the setup checks (Live game
  data, Keybinds, Network) and **Show activity** (the log, with a Warnings
  filter).
- `SpoolUp.exe --diagnose` in a terminal (it asks the running SpoolUp): the
  install and version, `Telemetry: <state>`, the `user.cfg` flags, `passphrase
  found`, `last error from the game's telemetry`, `game actions listed`, the
  bind counts, focus and elevation.
- The log file, `%APPDATA%\SpoolUp\logs\spoolup.log`.
- For the raw stream without SpoolUp's core in between:
  `go run ./cmd/scmock -client 127.0.0.1:2942 -passphrase <passphrase>` prints
  one line a second of what arrives.

Write down for each step: the game version and channel, what you saw, and the
`--diagnose` output when something is off. Don't paste the passphrase
anywhere.

## 0. Before you start

- [ ] Build `dist\SpoolUp.exe` (`scripts\build.ps1`) or take a release. Run it
      with `--console` the first time, so the log is in front of you.
- [ ] Copy the game's `user.cfg` (in the channel folder, such as
      `...\StarCitizen\LIVE\user.cfg`) somewhere safe yourself, even though
      SpoolUp keeps a backup.
- [ ] The Bridge shows the right install and version (Settings → **Game
      folder** if not). `--diagnose`: `Star Citizen installs found` lists it
      with a 5.x version.

## 1. Turn on live data

- [ ] With the game **not** running, click **Turn on live data**. The Bridge
      says "Live data turned on · Goes live the next time Star Citizen starts".
- [ ] `user.cfg` ends with SpoolUp's block, and nothing else in the file
      changed:
      ```
      ; SpoolUp telemetry: begin (SpoolUp removes these lines when you turn telemetry off in it)
      server.game.telemetry.enabled = 1
      server.game.telemetry.trigger.actions.enabled = 1
      server.game.telemetry.debug.displayinfo = 1
      ; SpoolUp telemetry: end
      ```
- [ ] A backup `user.cfg.spoolup-<date>-<time>.bak` sits next to it.
- [ ] `--diagnose`: `user.cfg: telemetry on yes, actions on yes, port 2942`.
- [ ] **Undo** removes exactly the block (compare with your copy), then turn it
      on again.

## 2. The passphrase

The game makes a passphrase the first time telemetry is turned on and saves
it in the profile; SpoolUp reads it from `USER\Client\<n>\Profiles\default\attributes.xml`
(the `GameTelemetryPassphrase` attribute, as CIG's StarDeck reads it), newest
profile first, else from `user.cfg`.

- [ ] Start the game and wait for the main menu.
- [ ] In game: **Options → Comms, FOIP, VR & Head Tracking**, at the end: Game
      Telemetry **Yes**, Game Telemetry Actions **Yes**, Debug Info **Yes**.
- [ ] The log says `telemetry passphrase found`; `--diagnose`: `passphrase
      found: yes`.
- [ ] If not: look for the attribute in `attributes.xml` by hand (is the name
      right? is it written only on exit?). Bridge state **disabled** with the
      game answering means the game has no passphrase yet (gRPC
      `UNAVAILABLE`); **denied** means a wrong one (`UNAUTHENTICATED`; **Repair**
      in the Bridge).

## 3. The stream goes live

- [ ] Bridge: the game node shows **Live data**; the headline "Star Citizen is
      live". Log: `telemetry: live, <N> game actions`. `--diagnose`:
      `Telemetry: live`.
- [ ] On a deck: `link.game` is `frontend` at the menu, `loading`, then
      `ingame`; frame rate and ping show (Debug Info).
- [ ] In game, on foot: health, oxygen, location path, jurisdiction and
      armistice are filled and change as you move. Sit in a ship as pilot:
      `ship` appears (name, gear, power, shields, quantum), and goes away when
      you leave the seat. Compare a few values with the in-game HUD.
- [ ] Nothing that the game doesn't send shows as "off": unknown readouts look
      unknown.
- [ ] Quit the game: telemetry goes `off`, readouts go unknown, the deck says
      the game isn't running.

## 4. The action list

- [ ] `--diagnose`: `game actions listed: <N> (catalog: 262)`. SpoolUp's
      snapshot (`data/triggerable.json`) has 193. Note any difference; if the
      game lists actions the catalog doesn't have, refresh the snapshot
      (`node tools/catalog/triggerable.js <actions.toml>`) and add them to
      `data/actions.json`.
- [ ] Bridge: "Readouts are live and <N> actions work without keys."
- [ ] If `N` is 0 while live: Game Telemetry Actions is off in game (the game
      answers `PERMISSION_DENIED`; the log says `press: the game refuses
      trigger actions; using keys`).

## 5. A triggerable action without focus (landing gear)

- [ ] In a ship, pilot seat, landed. Click another window (the Bridge) so
      Star Citizen is **not** in front.
- [ ] Tap **Landing Gear** on the deck once. The gear moves, exactly once; the
      deck shows `lowering`/`raising` then `down`/`up` from the game; no
      "isn't in front" refusal.
- [ ] Tap it again quickly twice: the game rate-limits the same action within
      200 ms (the deck may show "Too fast"); nothing is pressed twice.
- [ ] Log: no `press:` warnings. A `the game answered FILTERED` line is
      expected only with a menu open.

## 6. A keys-only action with and without focus (countermeasures)

- [ ] In a ship with countermeasures, Star Citizen **in front**: tap **Decoy**
      (`v_weapon_countermeasure_decoy_launch`, keys only, default `h`). One
      decoy launches. The Bridge's Keybinds check shows your binds loaded.
- [ ] Rebind decoy in game to another key, save; the log says `keybinds changed;
      reloaded`; tap again: the new key fires.
- [ ] With another window **in front**: tap Decoy. The deck says "Star
      Citizen isn't in front", and nothing reaches the other window.
- [ ] If the game runs as administrator, the Bridge warns "Star Citizen runs
      as administrator" and keys don't arrive; triggerable actions still do.

## 7. Hold actions (quantum)

- [ ] Pilot seat, quantum target selected, out of armistice. Hold **Engage Quantum**
      (`v_toggle_qdrive_engagement`, a `hold` action) for the time the game
      wants. The game is told once, at release, with how long it was held
      (at most 10 s). The drive spools and jumps; the deck follows `ship.q`
      from spool to travel to arrival, with the ETA.
- [ ] A short hold: no jump (an early release is a short hold).
- [ ] Hold, then close the deck's tab (or turn off the tablet's Wi-Fi)
      mid-hold: nothing is pressed (a hold whose device goes away is dropped).
- [ ] With telemetry off (keys path): hold Engage with the game in front; the
      key goes down at the touch and up at release; alt-tab mid-hold releases
      it (`released`, why `focus`).

## 8. Alerts

- [ ] Fly out of an armistice zone: **LEAVING ARMISTICE ZONE** (caution), and
      **ENTERING ARMISTICE ZONE** coming back.
- [ ] Take a hit (an NPC, a friend, a collision): **TAKING FIRE**; with shields
      down, **SHIELDS LOW**. Missile lock: **MISSILE INBOUND**.
- [ ] The alert shows on every device, sounds and vibrates per the device's
      settings, never covers controls, and never presses anything.
- [ ] With lights set up (step 11), they go to the alert's severity.

## 9. Stream Deck, real hardware

- [ ] Double-click `SpoolUp.streamDeckPlugin`; the Stream Deck app (7.1+)
      installs it and offers the SpoolUp profile for each connected model.
      Install it; the pages are the stations.
- [ ] The plugin pairs itself: the Bridge lists **Apps on this PC** /
      Stream Deck as online.
- [ ] Keys show live state (gear, shields, warning lamps); Action keys press
      once per key press; a hold key holds.
- [ ] On a Stream Deck + or + XL: each dial turns through its choices, pushes
      act once, and touch-strip segments render.
- [ ] Quit SpoolUp: the keys show offline; start it again: they reconnect by
      themselves.

## 10. Android on a real device

- [ ] Install the APK. The app finds the PC on its own (DNS-SD); with one PC
      it opens it after a beat.
- [ ] Approve flow: the app shows a PIN, the Bridge shows "<device> wants to
      connect · PIN"; **Allow**. Then **Deny** on a second try from another
      device: it's refused.
- [ ] QR flow: **Scan QR code** with the Bridge's code pairs at once.
- [ ] Change the PC's IP address (renew the DHCP lease or switch networks),
      restart SpoolUp: the app finds the PC by its id and stays paired, with
      no new approval.
- [ ] Haptics, keep screen on and the back gesture's Stay / Switch PC / Close.

## 11. Lights with a real device

- [ ] Bridge → **Lights** → **Discover** finds your device (or add it by
      address); **Test** flashes it.
- [ ] In game: calm in armistice, the quantum effect in travel, a red wash for
      a warning or critical alert, a flash on a hit; quitting the game leaves
      the lights as they were.
- [ ] `go run ./internal/lights/cmd/lightstest` helps when the window doesn't.

## 12. Game 4.10.3 and the environment variable (unverified)

Players have reported that 4.10.3 builds may start the telemetry service when
the game is launched with the environment variable
`GRPC_CLIENT_SERVER_ENABLED=true`. This is community-reported and **not
verified**; it isn't in CIG's documentation, and SpoolUp doesn't set it. If
you try it: SpoolUp connects to whatever answers on the telemetry port no matter
the version, so `--diagnose` will show `Telemetry:` other than `off` and the
Bridge may still say the version has no Game Telemetry. Note what happens, and
don't recommend it to players unless CIG documents it.

## Owner decisions still open

Not test steps, but answers needed before 3.0 is released:

- [ ] **"Two settings" vs three lines.** The Bridge's text says "Adds two
      documented settings" and "Repair rewrites SpoolUp's two lines", but
      SpoolUp writes three (`enabled`, `trigger.actions.enabled`, and
      `debug.displayinfo` for frame rate and ping). Keep Debug Info and fix the
      text, or drop it.
- [ ] **The paid SpoolUp for Stream Deck 2.x** stops working with 3.0 (new
      protocol and pairing), and 3.0 ships a free plugin. What to tell its
      buyers, and what happens to the Elgato Marketplace listing.
- [ ] **Developer Terms questions:** whether decks on the home network count as
      the "player's device and connected local peripherals" for telemetry;
      whether writing `user.cfg` (the documented way to turn telemetry on) and a
      profile in `Controls\Mappings` is fine under "change game files … directly";
      whether the telemetry client and `data/triggerable.json` count as
      adaptations that must carry the Developer Terms licence text; a support
      and privacy contact (the README points to GitHub issues).
- [ ] **Where the Stream Deck plugin is published** (GitHub releases only, or
      also the Elgato Marketplace).
- [ ] **The Android key:** sign 3.0 with the 2.x app's key so it installs as an
      update.
- [ ] **The Bridge's "stopped" message** says "Start SpoolUp from the Start
      menu", but a portable exe has no Start menu entry.

## Star Citizen 5.0 control changes

5.0 tidied the ship keybinds. Check these once on a 5.0 build:

- **Release-activated toggles.** Operator modes (mining, salvage, refuel,
  scanning, quantum, missiles, guns, flight) and door and port toggles now act
  when the key is released. With live data off (keys mode), tap each once and
  confirm it switches exactly once.
- **Deleted duplicate binds.** If you had rebound a door or port action, confirm
  the deck presses your key. `SpoolUp.exe --diagnose` shows how many of your own
  binds were read.
- **Remote turrets.** As pilot, enter a remote turret (Ship station) and press a
  flight, quantum or power control: the deck should say "Not available here",
  and the Combat station should come up by itself. In a ground vehicle the
  driver keeps driving controls.
- **Keybind profile.** If you install the SpoolUp keybind profile on 5.0, check
  that door and port buttons stop showing as needing a key. If they still do,
  the profile bound the copy 5.0 removed; report it.

