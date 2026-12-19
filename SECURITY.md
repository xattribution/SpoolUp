# Security policy

SpoolUp presses game actions on your PC and runs a small server on your home
network, so security problems matter. Thanks for helping keep it safe.

## Reporting a problem

Please **don't open a public issue** for a security problem. Report it
privately instead:

- **[Report a vulnerability](https://github.com/xattribution/SpoolUp/security/advisories/new)**
  on GitHub (the Security tab → "Report a vulnerability").

Include the SpoolUp version (`SpoolUp.exe --version`, or the top of **Copy
diagnostics** in the SpoolUp window), what someone could do, and the steps to make it happen. **Copy
diagnostics** gives a report without addresses, names or secrets; leave out
your own tokens, pairing codes, telemetry passphrase and IP addresses. You'll
get a reply as soon as possible. Once it's fixed, the fix ships in a new
release, and you're credited in the advisory unless you'd rather not be.

## Supported versions

Only the latest release gets security fixes. SpoolUp tells you in its window
when a new version is out (if the update check is on); it never downloads or
installs anything itself.

## What counts as a security problem

SpoolUp is meant to be safe on your own home network. These are in scope:

- Anything that lets a device or program **without a valid device token**
  press actions, read the game state, change settings or pair itself, or that
  reads a token, a pairing code or the telemetry passphrase.
- The **Bridge routes** (`/bridge/`, `/api/bridge/*`) answering anything other
  than the PC itself, or a web page you visit being able to use them.
- A press reaching **another window than Star Citizen**, a key staying down, or
  anything pressing **without a deliberate action** by the player (on a timer,
  from telemetry, from an alert).
- SpoolUp reading or changing the **game's memory**, or any game file beyond
  those the README lists, or writing them without the player's click.
- Diagnostics or logs that contain **IP addresses, names, tokens, codes or the
  passphrase**.
- Game state leaving the PC for anywhere but the player's paired devices.

## Known limits (not vulnerabilities)

- Decks talk to the PC over plain `http` and `ws` on your home network, so
  someone on the **same network** who can watch traffic could see a device's
  token and the game state. Don't use SpoolUp on networks you don't trust
  (LAN parties, dorms, hotels). Star Citizen's own telemetry service has the
  same limit, and SpoolUp only connects to it on the PC itself.
- A **QR code or pairing link** works once, for 10 minutes, for whoever opens
  it first. Don't share a photo of it. Approval requests show a PIN to compare.
- Anyone with **access to your Windows account** can read SpoolUp's settings
  and `local.json` (which programs on the PC use to connect) and change
  SpoolUp's files.
- Wrong tokens and codes are rate limited per address, which slows guessing
  but doesn't replace a trusted network.
- Releases are code-signed and list their SHA-256 checksums
  (`SHA256SUMS.txt`); they're built by GitHub Actions from this repository
  ([how](docs/DEVELOPMENT.md#releases-and-signing)).
