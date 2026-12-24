# Real-game checklist

Checks of SpoolUp 3 against Star Citizen 5.0 or newer with Game Telemetry.
Go in order. For each step record the game version and channel, what you
saw, and `SpoolUp.exe --diagnose` output when something is off. Don't paste
the passphrase anywhere.

Where to look:

- The SpoolUp window: the state line, the setup rows (Live data, Keys,
  Network), **Log** with the Warnings filter.
- `SpoolUp.exe --diagnose` (asks the running SpoolUp).
- `%APPDATA%\SpoolUp\logs\spoolup.log`.
- Raw stream: `go run ./cmd/scmock -client 127.0.0.1:2942 -passphrase <passphrase>`.

## Verified on the real game

On a Prospector, Star Citizen 5.0.

- [x] Telemetry stream connects and goes live; `--diagnose` shows
      `Telemetry: live`.
- [x] Passphrase read from the profile's `attributes.xml`
      (`GameTelemetryPassphrase`) without pasting.
- [x] Action list received: 191 actions.
- [x] About 35 ship actions pressed through the game's API with real state
      back: power, operator modes, master mode, quantum spool, stagger,
      gimbal, doors, lights, flight ready, mobiGlas, Star Map.
- [x] API presses work with Star Citizen not in front.
- [x] Flight assists: an assist's `Enabled` is the pilot's switch and reads
      as on/off; `Active` is whether it is in effect.

## 0. Before you start

- [ ] Build `dist\SpoolUp.exe` (`scripts\build.ps1`) or take a release. First
      run with `--console`.
- [ ] Copy the game's `user.cfg` (e.g. `...\StarCitizen\LIVE\user.cfg`)
      somewhere safe.
- [ ] The window shows the right install and version (else Settings →
      **Game folder**). `--diagnose`: `Star Citizen installs found` lists it
      with a 5.x version.

## 1. Turn on live data

- [ ] Game not running: click **Turn on**. Row reads "On · from the next game
      start".
- [ ] `user.cfg` ends with SpoolUp's block and nothing else changed:
      ```
      ; SpoolUp telemetry: begin (SpoolUp removes these lines when you turn telemetry off in it)
      server.game.telemetry.enabled = 1
      server.game.telemetry.trigger.actions.enabled = 1
      server.game.telemetry.debug.displayinfo = 1
      ; SpoolUp telemetry: end
      ```
- [ ] Backup `user.cfg.spoolup-<date>-<time>.bak` next to it.
- [ ] `--diagnose`: `user.cfg: telemetry on yes, actions on yes, port 2942`.
- [ ] **Undo** removes exactly the block; turn it on again.
- [ ] Linked `user.cfg` (`mklink /H`, `mklink`): refused, lines listed, no file
      changed.
- [ ] UTF-16 `user.cfg`: refused.
- [ ] With `grpc.client.server.external = 1`: turns on; log warns the service
      is open to the network.

## 2. Telemetry port and builds

- [ ] `Game.log` has `Local services server is running on 127.0.0.1:<port>`;
      SpoolUp's log has `Game.log: the game's telemetry service is running on
      port <port>`; `/api/bridge/status` has `telemetry.service: "running"`
      and the same `telemetry.port`.
- [ ] `grpc.client.server.port = 2950` in `user.cfg`, restart: both follow to
      2950. Remove the line after.
- [ ] A build with `<GRPC Server> No services configured`: the row shows "Not
      in this game build".
- [ ] No passphrase yet: **Turn on** (or **Finish**), restart the game: **Live**, nothing pasted.
- [ ] Different passphrases in the profile and `user.cfg`: **Live** within half a minute.

## 3. Live state

- [ ] Deck `link.game`: `frontend` at the menu, `loading`, then `ingame`;
      frame rate and ping show.
- [ ] On foot: health, oxygen, location, jurisdiction, armistice match the HUD.
- [ ] Pilot seat: `ship` appears; leaving the seat removes it.
- [ ] Unreported readouts show unknown. Radar altitude in space is unknown.
- [ ] Health and oxygen ratios match the HUD.
- [ ] No one-frame lamp flicker through a landing and a fight. Own gear press
      shows on the first frame.
- [ ] `ship` stays while seated; goes on leaving, on death, or 3 s after the
      game stops sending it.
- [ ] Manned turret: light amplification lamp follows the toggle (note if the
      game sends no vehicle part).
- [ ] Quit the game: telemetry `off`, readouts unknown.

## 4. Action list timing

- [ ] At the menu and loading, 0 actions; the row shows "actions once you're
      in the world".
- [ ] After spawning the count fills within a few seconds. Note the delay.
- [ ] Game Telemetry Actions off in game: presses get `PERMISSION_DENIED`;
      window shows **Game actions off**.
- [ ] `--diagnose` count vs `data/triggerable.json` (193) and the catalog
      (262). Refresh with `node tools/catalog/triggerable.js <actions.toml>` if
      the game lists new actions.

## 5. API presses

- [ ] Landing gear, game not in front: moves once; deck shows lowering/raising
      then down/up.
- [ ] Two fast taps: one press; deck may show "Too fast".
- [ ] Menu open: deck shows refused; no key pressed.
- [ ] No `no clear answer from the game` log line. If one appears, note what
      was pressed and when.

## 6. Fallback to the keybind

- [ ] Game in front, seated: an action the game answers `MAP_INACTIVE` or
      `FAILED` for presses the key once and logs `it goes by keys until the
      game restarts`. Note each action and ship.
- [ ] Same with another window in front: "Star Citizen not in front", nothing
      pressed.
- [ ] After a game restart the first press goes to the game again.

## 7. Keybind presses

- [ ] Decoy (`v_weapon_countermeasure_decoy_launch`, default `h`), game in
      front: one decoy.
- [ ] Rebind in game: log `keybinds changed; reloaded`; the new key fires.
- [ ] Another window in front: refused; nothing reaches that window.
- [ ] Game as administrator: window warns; keys don't arrive; API presses do.
- [ ] Mouse-bound action (left, right, middle, 4, 5, wheel): one button press.
- [ ] Camera F4 combos (cycle view, zoom, orbit, saved views 1–9, save on hold).

## 8. Hold actions

- [ ] Quantum engage (`v_toggle_qdrive_engagement`), target selected, out of
      armistice: hold; the game gets one press at release with the held time
      (max 10 s); spool, travel, arrival and ETA follow.
- [ ] Short hold: no jump.
- [ ] Close the deck mid-hold: nothing pressed.
- [ ] Telemetry off: key down at touch, up at release; alt-tab mid-hold
      releases (`released`, why `focus`).
- [ ] Telemetry live, other window in front: refused (quantum engage, eject,
      emergency exit, self-destruct). Test with quantum and no target only.
- [ ] Rapid taps on a hold button (Look Behind, push-to-talk): nothing held
      after.

## 9. Alerts

- [ ] Leave and enter armistice: LEAVING / ENTERING ARMISTICE ZONE.
- [ ] Hit: TAKING FIRE; shields down: SHIELDS LOW; missile lock: MISSILE
      INBOUND.
- [ ] Lamp alerts about half a second after the lamp; ship power-up raises
      none.
- [ ] Shown on every device, sound and vibration per device settings, no
      press.

## 10. Stream Deck hardware

- [ ] Install `SpoolUp.streamDeckPlugin` (Stream Deck 7.1+); profiles
      offered per model.
- [ ] Plugin pairs: window lists **Apps on this PC** online.
- [ ] Keys show live state; one press per key press; hold keys hold.
- [ ] + / + XL dials: turn chooses, push acts once, camera dial one step per
      detent, touch strip renders.
- [ ] Quit SpoolUp: keys show offline; restart: reconnect.

## 11. Android device

- [ ] APK installs; finds the PC (DNS-SD).
- [ ] Approval: PIN on the app, "<device> wants to connect" in the window;
      **Allow** pairs, **Deny** refuses.
- [ ] **Scan QR code** pairs.
- [ ] Change the PC's IP, restart SpoolUp: app stays paired.
- [ ] Vibration, keep screen on, back gesture: Stay / Switch PC / Close.

## 12. Lights

- [ ] **Lights → Discover** finds the device (or **Add**); **Test** flashes it.
- [ ] Armistice, quantum, warning or critical alert, hit: matching effect;
      quitting the game restores the lights.
- [ ] `go run ./internal/lights/cmd/lightstest` for debugging.

## 13. Network fix

- [ ] Public network: **Allow devices**, **Yes** in Windows; the row turns green and devices connect.
- [ ] Firewall blocking: **Allow devices** adds the "SpoolUp" inbound rule; SpoolUp
      listens on the network after.

## 14. Star Citizen 5.0 control changes

- [ ] Keys mode: each operator mode and door/port toggle switches once per
      tap.
- [ ] Rebound door or port action: deck presses your key.
- [ ] Remote turret as pilot: flight, quantum or power control shows "Not
      available here"; Fight opens.
- [ ] Keybind profile on 5.0: door and port buttons no longer need a key.

## 15. Undo

- [ ] Game closed: `SpoolUp.exe --undo-game-setup` lists each install and what
      it removed. `user.cfg` matches the step 0 copy. Second run: nothing to
      remove.

## Open owner decisions

- [ ] SpoolUp for Stream Deck 2.x buyers and the Elgato Marketplace listing.
- [ ] Developer Terms: decks on the home network as "connected local
      peripherals"; writing `user.cfg` and `Controls\Mappings`; license text
      for the telemetry client and `data/triggerable.json`.
- [ ] Where the Stream Deck plugin is published.
- [ ] Sign the Android 3.0 APK with the 2.x key.
- [ ] Game 4.10.3 with `GRPC_CLIENT_SERVER_ENABLED=true` (community report,
      unverified, undocumented): note behavior; don't recommend it.

## Cargo (SpoolUp Cargo, back end)

No screens yet: watch the `cargo` root from a client that asks for
`want: ["cargo"]`, or turn the assistant on and call `cargo.get_run`.
Record line formats only; don't paste mission ids, names or amounts into an
issue.

- [ ] Accept two hauling contracts. `Game.log` shows `<SHUDEvent_OnNotification>
      Added notification "Contract Accepted: …"` with a `MissionId`, then `New
      Objective: Deliver 0/N SCU of … to …` with an `ObjectiveId` (seen on 4.x,
      not yet on 5.0). `cargo.lines` gets both, tagged `logged`.
- [ ] Track one: `me.contract.id` and `rev` appear; the contract's title,
      giver and due turn `seen`; `link` is `time` or `title`.
- [ ] Note the exact objective wording for a pickup, if the HUD shows one, and
      for box or crate counts (`data/cargo/patterns.en.json` marks those
      `planned`).
- [ ] Leave the pickup: the lines turn aboard (`est`) and `A,B LOADED?` asks.
- [ ] Quantum to the drop: a leg sample appears (`LEG … s` in the journal).
- [ ] Deliver: `Objective Complete`, `Contract Complete`, `Awarded N aUEC`
      lines; the payout matches within 8 s; a short payout is SHORT.
- [ ] Exit quantum early far from the destination: `INTERDICTED?` (speculative).
- [ ] Die with cargo aboard: `CARGO ABOARD?`; the run is in recovery.
- [ ] Check that `game_time_unix_ms` and the `Game.log` timestamps are the
      same clock (the payout window compares them).
## RSI hangar window

Needs an RSI account. Record what happened, never ship names, pledges or the
account in an issue.

- [ ] Click **RSI hangar**: a SpoolUp window opens on RSI's pledges page. Not
      signed in, RSI shows its restricted-area page; sign in from its account
      icon (two-step code and any captcha included).
- [ ] Signed in on the pledge list: within a few seconds the window closes and
      the **Ships** row shows the count and "N from RSI". Compare with the
      hangar: every ship of every page, packages' ships included, upgrades,
      paints and gear left out, custom ship names kept.
- [ ] `logs\spoolup.log`: "N ships read (… unsure)". Unsure above 0 means items
      with a maker but no kind; check whether any was a ship.
- [ ] Click **RSI hangar** again: no sign-in, the window closes by itself, the
      count is the same. Melt or buy something, refresh: the fleet follows.
- [ ] **Undo** takes the last changing read back.
- [ ] Try a link off RSI's site in the window (the footer's social links): it
      doesn't open. Saved passwords, autofill, right-click menu and F12 are
      off.
- [ ] Without the WebView2 runtime (a test PC): the button says it's needed.