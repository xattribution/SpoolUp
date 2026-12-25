# Builds a SpoolUp release into dist\, from the version in package.json:
#
#   powershell -File scripts\build.ps1 [-SkipChecks] [-Android] [-Stage All|Exes|Package]
#
#   dist\SpoolUp.exe                                  the app: one portable exe, no installer
#   dist\spoolup-sd.exe                               the Stream Deck plugin's program
#   dist\streamdeck\SpoolUp.streamDeckPlugin          the Stream Deck plugin, with that exe inside
#   dist\SpoolUp-<version>.apk                        with -Android (SpoolUp-<version>-debug.apk without a release key)
#   dist\SHA256SUMS.txt                               the files a release publishes, in sha256sum format
#
# Steps: the checks (go vet, go test, the catalog check, the deck's node tests; -SkipChecks
# leaves them out), the Windows resources (icon, version, manifest) as .syso files, the two
# exes (GUI programs, stripped, version stamped), signing, the Stream Deck bundle
# (streamdeck/tools/sdbuild, which draws its images with headless Edge), the Android APK,
# the checksums.
#
# Signing: when SIGN_CMD is set, it runs once for each exe, with $f standing for the quoted
# file name and $q for a quote, through cmd.exe, e.g.
#   "C:\...\signtool.exe" sign /fd sha256 /tr http://timestamp.digicert.com /td sha256 /f cert.pfx /p <password> $f
# A signing service that works between steps (SignPath, in .github/workflows/release.yml)
# runs the stages separately: -Stage Exes builds and signs the two exes, -Stage Package
# makes the Stream Deck bundle (and APK) from the exes already in dist\ and writes the
# checksums. -Stage All (the default) does both.
#
# Needs Go (go.mod's version or newer; C:\Program Files\Go\bin is used if go isn't on PATH),
# Node.js for the checks, and Microsoft Edge or Chrome for the Stream Deck images. -Android
# needs JDK 17 or newer and the Android SDK (android\local.properties, ANDROID_HOME or
# ANDROID_SDK_ROOT). Works in Windows PowerShell 5.1 and PowerShell 7.
param(
  [switch]$SkipChecks,
  [switch]$Android,
  [ValidateSet("All", "Exes", "Package")]
  [string]$Stage = "All"
)
$ErrorActionPreference = "Stop"
$root = (Resolve-Path (Join-Path $PSScriptRoot "..")).Path
$dist = Join-Path $root "dist"

function Step([string]$text) { Write-Host ""; Write-Host "== $text" -ForegroundColor Cyan }

# Runs a program and stops the build when it fails.
function Run([string]$exe, [string[]]$argv) {
  & $exe @argv
  if ($LASTEXITCODE -ne 0) { throw "$exe $($argv -join ' ') failed (exit $LASTEXITCODE)" }
}

# Puts back an environment variable as it was before the build ($null: not set).
function Restore-Env([string]$name, $value) {
  if ($null -eq $value) { Remove-Item "env:$name" -ErrorAction SilentlyContinue } else { Set-Item "env:$name" $value }
}

function Size([string]$path) { "{0:N1} MB" -f ((Get-Item $path).Length / 1MB) }

# Signs one file with SIGN_CMD, if it is set.
function Sign([string]$file) {
  if (-not $env:SIGN_CMD) { return }
  Write-Host "signing $(Split-Path $file -Leaf)"
  $cmd = $env:SIGN_CMD.Replace('$f', '"' + $file + '"').Replace('$q', '"')
  $p = New-Object System.Diagnostics.Process
  $p.StartInfo.FileName = "cmd.exe"
  $p.StartInfo.Arguments = '/d /s /c "' + $cmd + '"'
  $p.StartInfo.UseShellExecute = $false
  [void]$p.Start()
  $p.WaitForExit()
  if ($p.ExitCode -ne 0) { throw "signing $file failed (exit $($p.ExitCode))" }
}

Push-Location $root
$savedEnv = @{ GOOS = $env:GOOS; GOARCH = $env:GOARCH; CGO_ENABLED = $env:CGO_ENABLED }
try {
  if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    $goBin = Join-Path $env:ProgramFiles "Go\bin"
    if (-not (Test-Path (Join-Path $goBin "go.exe"))) { throw "Go isn't installed (https://go.dev/dl/)." }
    $env:Path = "$goBin;$env:Path"
  }
  $version = (Get-Content (Join-Path $root "package.json") -Raw | ConvertFrom-Json).version
  if ($version -notmatch '^\d+\.\d+\.\d+([-+][0-9A-Za-z.-]+)?$') { throw "package.json's version '$version' isn't major.minor.patch." }
  # Windows' version resource takes numbers only: "3.0.1-beta.1" gives 3.0.1.
  $numeric = ($version -split '[-+]')[0]
  Write-Host "SpoolUp $version ($(go version))"
  New-Item -ItemType Directory -Force $dist | Out-Null

  if (-not $SkipChecks -and $Stage -ne "Package") {
    Step "checks"
    Run go @("vet", "./...")
    Run go @("test", "./...")
    Run node @("tools/catalog/check.js")
    foreach ($t in @("rules.test.mjs", "actions.test.mjs", "input.test.mjs", "alerts.test.mjs", "stations.test.mjs", "check-models.mjs")) {
      Run node @("--no-warnings", "deck/js/core/$t")
    }
    Run node @("--no-warnings", "internal/hangar/read.test.mjs")
  }

  $env:GOOS = "windows"; $env:GOARCH = "amd64"; $env:CGO_ENABLED = "0"
  $exe = Join-Path $dist "SpoolUp.exe"
  $sdExe = Join-Path $dist "spoolup-sd.exe"

  if ($Stage -ne "Package") {
    Step "Windows resources"
    foreach ($f in @($exe, $sdExe)) { Remove-Item $f -Force -ErrorAction SilentlyContinue }
    # The .syso files carry the version, so they're written per build and never committed.
    Run go @("run", "./internal/winres/mksyso", "-ico", "assets/icon/spoolup.ico", "-version", $numeric,
      "-name", "SpoolUp", "-desc", "SpoolUp", "-file", "SpoolUp.exe", "-o", "cmd/spoolup/rsrc_windows_amd64.syso")
    Run go @("run", "./internal/winres/mksyso", "-ico", "assets/icon/spoolup.ico", "-version", $numeric,
      "-name", "SpoolUp", "-desc", "SpoolUp for Stream Deck", "-file", "spoolup-sd.exe", "-o", "cmd/spoolup-sd/rsrc_windows_amd64.syso")

    Step "SpoolUp.exe"
    Run go @("build", "-trimpath", "-ldflags", "-H=windowsgui -s -w -X spoolup/internal/app.Version=$version", "-o", $exe, "./cmd/spoolup")
    Write-Host "dist\SpoolUp.exe $(Size $exe)"

    Step "spoolup-sd.exe"
    Run go @("build", "-trimpath", "-ldflags", "-H=windowsgui -s -w", "-o", $sdExe, "./cmd/spoolup-sd")
    Write-Host "dist\spoolup-sd.exe $(Size $sdExe)"

    if ($env:SIGN_CMD) {
      Step "signing"
      Sign $exe
      Sign $sdExe
    }
  }

  if ($Stage -ne "Exes") {
    foreach ($f in @($exe, $sdExe)) { if (-not (Test-Path $f)) { throw "$f is missing: run -Stage Exes first." } }

    Step "Stream Deck plugin"
    $sdOut = Join-Path $dist "streamdeck"
    Run go @("run", "./streamdeck/tools/sdbuild", "-out", $sdOut, "-version", $version, "-exe", $sdExe)
    $plugin = Join-Path $sdOut "SpoolUp.streamDeckPlugin"

    $apk = $null
    Get-ChildItem $dist -Filter "SpoolUp-*.apk" -ErrorAction SilentlyContinue | Remove-Item -Force
    if ($Android) {
      Step "Android app"
      $props = Join-Path $root "android\local.properties"
      if (-not (Test-Path $props) -and -not $env:ANDROID_HOME -and -not $env:ANDROID_SDK_ROOT) {
        throw "-Android needs the Android SDK: set ANDROID_HOME or write android\local.properties (docs/ANDROID.md)."
      }
      # A release build when a signing key is set up (docs/ANDROID.md), else a debug build.
      $release = [bool]$env:SPOOLUP_KEYSTORE -or (Test-Path (Join-Path $root "android\keystore\keystore.properties"))
      $task = if ($release) { "assembleRelease" } else { "assembleDebug" }
      Push-Location (Join-Path $root "android")
      try {
        foreach ($k in $savedEnv.Keys) { Restore-Env $k $savedEnv[$k] }
        Run ".\gradlew.bat" @("--no-daemon", "--console=plain", $task)
      } finally { Pop-Location }
      if ($release) {
        $apk = Join-Path $dist "SpoolUp-$version.apk"
        Copy-Item (Join-Path $root "android\app\build\outputs\apk\release\app-release.apk") $apk
      } else {
        $apk = Join-Path $dist "SpoolUp-$version-debug.apk"
        Copy-Item (Join-Path $root "android\app\build\outputs\apk\debug\app-debug.apk") $apk
      }
      Write-Host "$(Split-Path $apk -Leaf) $(Size $apk)"
    }

    Step "checksums"
    $files = @($exe, $plugin)
    if ($apk) { $files += $apk }
    $lines = foreach ($f in $files) {
      "{0}  {1}" -f (Get-FileHash $f -Algorithm SHA256).Hash.ToLower(), (Split-Path $f -Leaf)
    }
    $sums = Join-Path $dist "SHA256SUMS.txt"
    # LF line endings and no BOM, so sha256sum -c reads it anywhere.
    [IO.File]::WriteAllText($sums, (($lines -join "`n") + "`n"), (New-Object System.Text.UTF8Encoding $false))
    Get-Content $sums | ForEach-Object { Write-Host $_ }

    Step "done"
    foreach ($f in $files) { Write-Host ("{0,-40} {1}" -f $f.Substring($root.Length + 1), (Size $f)) }
  }
} finally {
  foreach ($k in $savedEnv.Keys) { Restore-Env $k $savedEnv[$k] }
  Pop-Location
}
