# SpoolUp for Android

The Android app (`android/`) is a thin native shell around the deck the SpoolUp core serves:
it finds the PC by itself, opens its deck full screen, keeps the screen on, keeps the
device's token safe, and plays real haptics. Pairing, the live link, reconnects and every
control are the deck page's, exactly as in a browser; every press still goes through the
core's pairing and focus checks.

- Package `dev.xattribution.spoolup` (the debug build is `dev.xattribution.spoolup.debug`,
  so both can be installed). The same package as the SpoolUp 2 app, so 3.0 installs as an
  update and takes over its list of PCs.
- Android 8.0 (API 26) and newer. Built against and targeting API 36 (Android 16), the
  newest platform in the build SDK.
- The version is SpoolUp's, read from the repository's `package.json` by
  `android/app/build.gradle.kts` (3.0.0 is version code 30000).
- Permissions: Internet and network state (to reach the PC), Wi-Fi multicast (so the Wi-Fi
  driver passes the PC's discovery answers), vibrate (haptics), camera (only for the QR
  code; asked the first time **Scan QR code** is tapped). No wake lock: the window keeps the
  screen on.

## Using it

1. Start SpoolUp on the PC. The phone or tablet and the PC need to be on the same network.
2. Open the app. It is already looking: "Looking for SpoolUp on your network…", and PCs
   appear by name as they answer.
   - **One PC:** it opens by itself after a short beat (with **Choose myself** to stop it).
   - **Several:** tap one. A PC running SpoolUp 2 shows up with "This PC runs an older
     SpoolUp. Update it to connect."
   - **None after 6 seconds:** a short help (is SpoolUp running? same Wi-Fi?) and **Scan QR
     code** comes forward. **Enter address** takes `192.168.1.20:8765` by hand.
3. The first time, the deck asks the PC to approve the device: it shows a PIN, and the
   player clicks **Allow** in the SpoolUp window. **Scan QR code** with the code in that
   window pairs at once instead.

After that the app goes straight to the last PC when it starts: it looks for it by its id
(so a PC whose address changed is still found), tries its last known address after 3
seconds, and shows the list if neither answers (the PC then still opens by itself when it
turns up: discovery sees it, or its last address answers again, asked quietly every 3 seconds). **Try the demo** opens the deck's demo from the app itself, with no PC and no
network.

On the deck, the back gesture asks first: **Stay**, **Switch PC** or **Close SpoolUp**. The
deck's own Switch PC button (`SpoolUpApp.switchPC()`) goes back to the list too.

## How it works

| part | what it does |
|---|---|
| Discovery | The core answers DNS-SD for `_spoolup._tcp` with TXT `v=3`, `id=<pc id>`, `name=<pc name>` (PROTOCOL.md §1). The app browses with Android's `NsdManager` while it's looking for a PC, resolves each answer one at a time (Android before 14 allows one resolve at a time), and keeps only home network IPv4 addresses. TXT `v` below 3, or missing, is a SpoolUp 2 PC. |
| Probe | Before a deck loads, the app asks `GET /api/pair?request=probe` (PROTOCOL.md §8). It learns the PC's id (typed addresses and QR codes don't carry it), and a PC that's off or isn't SpoolUp 3 gets a clear note instead of a browser error. A saved or discovered PC must answer with its own id; a pairing link takes any PC at that address. |
| Pairing | The deck runs it: approve-on-PC with a PIN, or the one-time code from the QR link (`http://<pc>:8765/?pair=CODE`, loaded as is). It stores the token through `SpoolUpApp.setToken`. A pairing link sent to the app with `ACTION_VIEW` opens the same way. |
| Saved PCs | Up to 12, filed by PC id, on the device and out of backups (`PcStore`). SpoolUp 2's list (no ids) is carried over once, filed by address until the app reaches each PC and learns its id. |
| Tokens | One per PC id, sealed with AES-256-GCM under a key that never leaves the Android Keystore (`KeystoreSealer`, `TokenStore`), out of backups. Nothing depends on the address, so a PC that moved stays paired. |
| Two WebViews | The launch screen (`app/src/main/assets/launch/index.html`, with `window.SpoolUpLaunch`) and the deck (the PC's page, with `window.SpoolUpApp`) each have their own WebView, so neither page ever sees the other's bridge. The "leave the deck?" sheet is the launch page drawn over the deck. |
| Home network only | Pages load only from RFC 1918 (10/8, 172.16/12, 192.168/16), link-local (169.254/16) and loopback IPv4 addresses (`PcAddress.isPrivateIpv4`); a typed name (`gaming-pc`, `gaming-pc.local`) is resolved and checked first. Android can't scope cleartext to IP ranges in the network security config (it matches host names), so the check is in code, and the deck's WebView refuses every request to another origin (`shouldInterceptRequest`). Links to other sites open in the browser. |
| Offline demo | The Gradle task `bundleDeck` copies the repository's `deck/` (and `data/` as `deck/data/`) into the APK's assets at build time, without the Bridge page, fixtures and Node tools (`*.mjs`). `WebViewAssetLoader` serves it at `https://appassets.androidplatform.net/deck/index.html?demo`, so ES modules and `fetch()` work as on a server. |
| Full screen | Edge to edge and immersive (a swipe from the edge shows the bars for a moment); nothing is drawn under a camera cutout (the strip takes the deck theme's background, light themes too). Any orientation the player's rotation lock allows (`fullUser`); rotating doesn't reload the deck (`configChanges`). The window, the splash and both WebViews are the deck's background color, so nothing flashes white. |
| Screen on | `FLAG_KEEP_SCREEN_ON` while a deck shows; the deck can turn it off with `keepAwake(false)`. |
| Losing the PC | Once a deck is up, going offline and reconnecting are the deck page's to show. Only when the page itself can't load does the app take over: "Waiting for <PC>", looking for the PC by id and at its last address every 2 seconds, and the deck opens again by itself when it answers. |
| Renderer crash | If a WebView's renderer crashes or is killed for memory, the app makes a new WebView and loads the same page again. |
| Console | Each page's console errors and warnings go to logcat under the tag `SpoolUpWeb`. |

### The bridge the deck sees

`window.SpoolUpApp` exists only in the deck's WebView and only answers while that WebView
shows the selected PC's origin (`http://<ip>:<port>`), or the bundled demo. The deck checks
for it before use, so the browser deck is unchanged.

| call | what it does |
|---|---|
| `getToken(pcId)` | The device token for that PC, or `""`. Only for the PC this deck belongs to; any other id gets `""`. |
| `setToken(pcId, token)` | Stores the token (printable ASCII, up to 512 characters). Same rule. |
| `clearToken(pcId)` | Forgets it. Same rule. |
| `deviceName()` | The device name set in Android's settings, else the model (`Pixel 8`). |
| `haptic(kind)` | `tap`, `ok`, `refused`, `arm`, `armed`, `nav`, `info`, `caution`, `warning`, `critical` (also `tick`, and SpoolUp 2's `press`, `heavy`, `error`). Each is a distinct effect: haptic primitives where the device has them (Android 11+), its predefined effects otherwise (Android 10), and plain waveforms on older devices. Unknown kinds are ignored. |
| `switchPC()` | Leaves the deck for the list of PCs. |
| `appVersion()` | `3.0.0` (`3.0.0-debug` in the debug build). |
| `keepAwake(on)` | Keeps the screen on (the default while a deck shows) or lets it sleep. |

In the demo the token calls do nothing (`getToken` returns `""`).

### The PC side

- The firewall rule SpoolUp adds covers the mDNS answers (UDP 5353) as well as the deck.
  On a network Windows treats as Public, neither works; the SpoolUp window says how to fix it.
- **Let the SpoolUp app find this PC** (the `discoverable` setting) turns the answers off;
  the app then needs the QR code or the address.

## Building

You need JDK 17 or newer and the Android SDK with platform 36 and build-tools 36.0.0.
Android Studio has both: open the `android/` folder and run the `app` configuration.

From the command line (Windows: `gradlew.bat`):

```sh
cd android
echo "sdk.dir=/path/to/android-sdk" > local.properties   # or set ANDROID_HOME; gitignored
./gradlew assembleDebug         # app/build/outputs/apk/debug/app-debug.apk
./gradlew testDebugUnitTest     # addresses, discovery, the PC and token stores, auto-connect, the probe
./gradlew lintRelease
./gradlew assembleRelease       # app/build/outputs/apk/release/app-release.apk (unsigned without a key)
./gradlew bundleRelease         # app/build/outputs/bundle/release/app-release.aab (Google Play)
```

On Windows, `local.properties` needs the path escaped:
`sdk.dir=C\:\\Program Files (x86)\\Android\\android-sdk`.

The Gradle wrapper downloads Gradle 8.14.3 and checks it against its SHA-256. Release
builds are shrunk with R8 (`proguard-rules.pro` keeps the bridges' `@JavascriptInterface`
methods). Every build copies the current `deck/` and `data/` into the APK for the demo.

Setting up the SDK without Android Studio, on Linux:

```sh
mkdir -p ~/android-sdk/cmdline-tools && cd ~/android-sdk/cmdline-tools
curl -LO https://dl.google.com/android/repository/commandlinetools-linux-13114758_latest.zip
unzip commandlinetools-linux-*_latest.zip && mv cmdline-tools latest
yes | latest/bin/sdkmanager --licenses
latest/bin/sdkmanager "platforms;android-36" "build-tools;36.0.0" "platform-tools"
```

## Signing

Android only installs an update over an installed app when both are signed with the same
key, so make the key once and keep it. **Back it up** (with its passwords) somewhere safe
and off the repository: if it's lost, players have to uninstall the app before installing a
build signed with a new key, and on Google Play only Google's support can reset an upload
key. If the SpoolUp 2 app was published with a key, sign 3.0 with that same key so it
installs as an update.

Make the key (keytool comes with the JDK):

```sh
cd android/keystore
keytool -genkeypair -keystore spoolup-upload.jks -storetype PKCS12 -alias spoolup \
  -keyalg RSA -keysize 4096 -validity 10000 -dname "CN=SpoolUp, O=Xattribution"
```

PKCS12 keystores use one password for the store and the key; give the same one to both
settings below.

**On your PC:** write `android/keystore/keystore.properties` (gitignored, like the `.jks`):

```properties
storeFile=keystore/spoolup-upload.jks
storePassword=...
keyAlias=spoolup
keyPassword=...
```

`./gradlew assembleRelease` then signs with it. Or pass the same settings as environment
variables, which is how the Release workflow does it (they win over the file):

```sh
SPOOLUP_KEYSTORE=/path/to/spoolup-upload.jks SPOOLUP_KEYSTORE_PASSWORD=... \
SPOOLUP_KEY_ALIAS=spoolup SPOOLUP_KEY_PASSWORD=... ./gradlew assembleRelease
```

**For the Release workflow:** add four repository secrets (GitHub: Settings > Secrets and
variables > Actions > New repository secret):

| secret | value |
|---|---|
| `ANDROID_KEYSTORE` | the keystore, base64-encoded: `base64 -w0 spoolup-upload.jks` (macOS: `base64 -i spoolup-upload.jks`; PowerShell: `[Convert]::ToBase64String([IO.File]::ReadAllBytes("spoolup-upload.jks"))`) |
| `ANDROID_KEYSTORE_PASSWORD` | the store password |
| `ANDROID_KEY_ALIAS` | `spoolup` |
| `ANDROID_KEY_PASSWORD` | the key password |

With all four set, the Release workflow's `android` job runs after the Windows build: unit
tests, lint, a signed APK and bundle, a signature check, and `SpoolUp-<version>.apk` (with
its `.sha256`) attached to the release. The `.aab` for Google Play stays a run artifact
(**SpoolUp-Android**). Without the secrets the job skips with a notice. In the build the
key exists only for the one Gradle step, as a temporary file it deletes afterward.

## Installing the APK (sideloading)

- With USB debugging: `adb install -r SpoolUp-3.0.0.apk`.
- Without a computer: copy the APK to the device, open it in Files, and allow **Install
  unknown apps** for Files when Android asks. Updates install over the old version and keep
  the saved PCs and tokens, as long as they're signed with the same key.

## Google Play

1. **Developer account.** Sign up at [play.google.com/console](https://play.google.com/console)
   with a Google account, pay the one-time registration fee, and verify your identity (a
   personal account needs a government ID; an organization account needs a D-U-N-S number).
   New personal accounts must run a **closed test with at least 12 testers for 14 days in a
   row** before they can publish to production, so line up testers early.
2. **Create the app.** Name: SpoolUp. Free. Category: Tools (it isn't a game itself).
3. **Play App Signing.** Required for new apps. Choose to **use your own key** and upload
   the key above with the tool the console offers (PEPK), so the APK on GitHub and the app
   from Play carry the same signature and a player can move between them without
   uninstalling. If you let Google generate the signing key instead, GitHub and Play
   installs can't update each other; say so on the download page.
4. **Store listing.** Say it's a fan project, not affiliated with or endorsed by Cloud
   Imperium Games, and that it needs SpoolUp running on a Windows PC; icon 512 x 512 PNG
   (`assets/icon/png/`); feature graphic 1024 x 500; phone and 7- and 10-inch tablet
   screenshots. Don't put "Star Citizen" in the app's title (trademark).
5. **Privacy policy.** Publish a short page: the app connects to the PC the player picks on
   their own network, uses the camera on the device to read a QR code, and keeps its list of
   PCs and its device tokens on the device. Data collected: none.
6. **Data safety form:** no user data collected or shared (data processed on the device and
   sent to the player's own PC doesn't count as collected). No account; uninstalling removes
   everything.
7. **App access.** Reviewers can use **Try the demo** on the first screen: the whole deck,
   offline, with a simulated ship. Mention it, plus the website link.
8. **Target API level.** Google Play requires targeting an API level within a year of the
   latest Android release: from 31 August 2026 that's API 36 (Android 16), which the app
   targets. Each August the bar moves up one level; raise `compileSdk` and `targetSdk` in
   `android/app/build.gradle.kts`, check that level's behavior changes, and test.
   **Android 17 (API 37)** adds local network protection: an app that targets it needs the
   runtime permission `ACCESS_LOCAL_NETWORK` (in the Nearby devices group) before it can
   browse mDNS or open a LAN address. When the app moves to API 37: declare it, ask for it
   on the launch screen before discovery starts (with a line on why), and fall back to the
   QR code and typed address when it's refused. Targeting 36, as now, it isn't needed.
9. **Release.** Upload the `.aab` to Internal testing first, then the closed test, then
   Production. A rebuild of the same version needs a new version code.

## Testing

**Automated:** `./gradlew testDebugUnitTest lintRelease`:

| test | what it checks |
|---|---|
| `PcAddressTest` | typed addresses, the `?pair=` link, private ranges (RFC 1918, link-local, loopback), names, same-origin matching, ids |
| `DiscoveryTest` | TXT records to a PC: `v`, `id`, `name`, old PCs, home network addresses only |
| `AutoConnectTest` | the last PC by id, its address after 3 s, the first-run beat, nothing automatic after a tap, help after 6 s |
| `ProbeTest` | the core's probe answer, and that nothing outside the home network is ever contacted |
| `PcStoreTest`, `TokenStoreTest` | saving by id, following a new address, the limit, SpoolUp 2's list carried over once, tokens sealed per id, bad ids and tokens refused |

**On the emulator** (mDNS doesn't cross into the emulator's NAT, so discovery needs a real
device; everything else can be tried). Run a core the emulator can reach at `10.0.2.2`:

```sh
SpoolUp.exe --demo tour --no-window --no-discovery --port 8830 --data-dir <temp dir>
adb install -r app/build/outputs/apk/debug/app-debug.apk
# a pairing link: take "pair.url" from http://127.0.0.1:8830/api/bridge/status and swap the host
adb shell am start -a android.intent.action.VIEW -d "http://10.0.2.2:8830/?pair=CODE" \
  -n dev.xattribution.spoolup.debug/dev.xattribution.spoolup.MainActivity
adb logcat -s SpoolUp SpoolUpWeb chromium
```

`chrome://inspect` on the PC attaches DevTools to either WebView in debug builds.

**By hand, on a real phone and tablet** on the same Wi-Fi as a PC running SpoolUp:

- [ ] First start: the launch screen is already looking; the PC shows up by name within a
      couple of seconds and, alone on the network, opens by itself after the beat.
- [ ] Two PCs: both listed, nothing opens by itself. A SpoolUp 2 PC shows the "older
      SpoolUp" row and can't be tapped.
- [ ] No PC (SpoolUp closed): the help appears after about 6 seconds; starting SpoolUp makes
      the PC appear.
- [ ] Unpaired: the deck shows the PIN; **Allow** on the PC opens the deck. **Scan QR code**
      asks for the camera once and pairs without a PIN. A website's QR code is refused.
- [ ] **Enter address** with `192.168.1.20`, with a port, with `pc-name.local`; an internet
      address is refused with a note.
- [ ] Next start: straight to the deck. With the PC's address changed (renew its DHCP
      lease): still straight to the deck, still paired.
- [ ] With the PC off: "Looking for <PC>", then the list with a note; starting SpoolUp opens
      the deck by itself.
- [ ] Haptics: presses, refusals, arming and alerts feel different from each other.
- [ ] The screen stays on with the deck open for longer than the screen timeout.
- [ ] Rotating keeps the deck and its connection; the camera cutout stays clear.
- [ ] Back on the deck asks first; **Switch PC** and the deck's own Switch PC button go back
      to the list.
- [ ] Quitting SpoolUp while the deck is open: the deck shows it's offline and reconnects
      when SpoolUp starts again (the app doesn't cover it).
- [ ] **Try the demo** in airplane mode.
- [ ] Updating over the SpoolUp 2 app keeps its PCs in **Opened before**.
- [ ] Phone and tablet sizes, Android 8 and a current version, gesture and three-button navigation.
