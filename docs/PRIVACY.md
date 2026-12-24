# Privacy

SpoolUp runs on your PC and on the devices you pair with it. It has no
accounts, analytics or tracking.

## What SpoolUp reads

- Star Citizen's Game Telemetry, from the game on your PC, while live data is
  on.
- Game files: `actionmaps.xml` (keybinds), `user.cfg` and the profile's
  `attributes.xml` (telemetry settings and passphrase), `build_manifest.id`
  (version), the RSI Launcher log and `Game.log` (to find the game and its
  telemetry port).
- Windows: the network name and category, the firewall rule for SpoolUp, and
  which window is in front.
- Your RSI pledge list, only when you click **RSI hangar**: each ship's model,
  maker and the name you gave it. Pledge names, values, dates, ids and your
  account stay on RSI's page.

## Where it is stored

- On the PC, in `%APPDATA%\SpoolUp`: settings, paired devices (tokens stored
  hashed), lights, and the log in `logs\spoolup.log`. A telemetry passphrase
  you paste is encrypted for your Windows account. If the game has none yet,
  **Turn on** writes a random one to the game's `user.cfg`; **Undo** removes
  it. The RSI hangar window's
  sign-in and cookies stay in its own folder, `browser\`; delete it to sign
  out.
- On each device: deck settings and the device's token, in the browser's
  storage or, in the Android app, the Android Keystore.
- Nothing is stored anywhere else.

## Network traffic

- Between the PC and your paired devices, on your home network.
- Local network discovery, so the Android app can find the PC. Turn it off in
  **Settings → Let the SpoolUp app find this PC**.
- Lights: to the lights you add, on your network or your PC, and a search
  of your local network when you click **Discover**.
- The update check: once at start and once a day, SpoolUp asks GitHub for the
  latest release version. It sends no data about you. Turn it off in
  **Settings → Check for updates**. SpoolUp doesn't download or install
  updates itself.
- The RSI hangar window, only while it is open: robertsspaceindustries.com
  (and the sign-in checks RSI's page loads). The page can't go to other
  sites. To read your ships it loads the pledge list's pages from RSI, as the
  list's own pager does, and adds nothing of its own.

There are no other outgoing requests. The deck's fonts are built in.

## Lights

Lights are off until you add them in the SpoolUp window.

## Diagnostics

**Copy diagnostics** and `SpoolUp.exe --diagnose` produce a text report
without IP addresses, names, tokens, codes or passphrases. It goes nowhere
unless you post it.

## The website

The website is hosted on GitHub Pages. It loads nothing from other sites.
GitHub's own privacy statement applies to GitHub.

## Contact

[GitHub issues](https://github.com/xattribution/SpoolUp/issues)
