# SpoolUp for Android

The Android app: a thin native shell around the deck the SpoolUp core serves. It finds
SpoolUp PCs on the network by itself (mDNS, `_spoolup._tcp`), opens the deck full screen,
keeps device tokens in the Android Keystore, keeps the screen on and plays haptics. It also
carries the deck's offline demo. Building, signing, Google Play and testing:
[docs/ANDROID.md](../docs/ANDROID.md).

```sh
./gradlew assembleDebug testDebugUnitTest   # needs JDK 17+ and the Android SDK (platform 36, build-tools 36.0.0)
```

| path | what it is |
|---|---|
| `app/src/main/java/…/MainActivity.kt` | the window, the two WebViews (launch screen, deck), connecting, back, full screen |
| `app/src/main/java/…/Launch.kt` | what opens by itself (`AutoConnect`) and the core probe (`Probe`) |
| `app/src/main/java/…/Discovery.kt` | finds PCs with NsdManager |
| `app/src/main/java/…/Pc.kt` | a PC, and the address rules (home network only) |
| `app/src/main/java/…/Stores.kt` | saved PCs by id, and device tokens sealed with a Keystore key |
| `app/src/main/java/…/Bridges.kt` | `window.SpoolUpApp` (the deck) and `window.SpoolUpLaunch` (the launch screen) |
| `app/src/main/java/…/Haptics.kt` | the deck's haptic kinds as vibration effects |
| `app/src/main/java/…/ScanActivity.kt` | the QR code scanner (CameraX and ZXing, on the device) |
| `app/src/main/assets/launch/index.html` | the launch screen: searching, PCs, help, connecting, the leave sheet |
| `app/build.gradle.kts` (`bundleDeck`) | copies `deck/` and `data/` into the APK for the offline demo |
| `app/src/main/res/drawable/ic_launcher_*.xml`, `res/mipmap-anydpi/` | the adaptive icon, from `assets/icon/spoolup.svg` |
| `keystore/` | where the signing key goes (gitignored) |
