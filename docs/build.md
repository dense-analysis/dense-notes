# Build Dense Notes

Run these commands from the repository root. Use Go 1.26 and enable cgo.
The first build downloads dependencies. The [Go module](../go.mod) pins
[Fyne](https://docs.fyne.io/started/) 2.8.5 for desktop and the Go tools
for Android. Both clients compile the same notebook, Markdown parser
and Git over SSH implementation.

You can build and run the app without a Git server, SSH key or Google
account. The client includes Git support. Desktop Google Drive backup
uses an optional `rclone` executable. Android uses the system file picker.

## Linux

On Debian or Ubuntu, install the compiler, Make and graphics headers.

```sh
sudo apt-get update
sudo apt-get install -y build-essential pkg-config xorg-dev \
  libgl1-mesa-dev libwayland-dev libxkbcommon-dev
make desktop
./out/dense-notes
```

`make run` builds and launches the same executable. Use a graphical
session with OpenGL support. For HTML paste, install `xclip` on X11 or
`wl-clipboard` on Wayland. Plain text paste works without these helpers.

## Windows x64

Install 64-bit Go and MinGW-w64. Put the 64-bit GCC executable on
`PATH`. Run the following in PowerShell.

```powershell
$env:CGO_ENABLED = "1"
go build -ldflags="-s -w -H windowsgui" -o out/dense-notes.exe `
  ./cmd/dense-notes
.\out\dense-notes.exe
```

With Make installed, `make windows` produces the same GUI executable.
The build leaves it unsigned. It needs an OpenGL driver at runtime.

## macOS

Install the Xcode command line tools with `xcode-select --install`.
Use Go for the Mac's architecture and run the following in Terminal.

```sh
make macos
open "out/Dense Notes.app"
```

The target bundles the executable with the property list and icon from
`packaging/`. It builds for one architecture. To package both Intel and
Apple silicon in the same app, run these steps after `make macos` on a
Mac with an SDK that supports both architectures.

```sh
app="out/Dense Notes.app"
for arch in amd64 arm64; do
  GOARCH="$arch" CGO_ENABLED=1 go build -ldflags="-s -w" \
    -o "out/dense-notes-$arch" ./cmd/dense-notes
done
lipo -create out/dense-notes-amd64 out/dense-notes-arm64 \
  -output "$app/Contents/MacOS/dense-notes"
codesign --force --sign - "$app"
```

Both recipes sign the app ad hoc for local use. Developer ID signing
and notarization are separate distribution steps.

## Android

Use a Linux or macOS build host with Make, JDK 21 and the Android SDK
command line tools. Adjust `ANDROID_HOME` to your SDK installation.

```sh
export ANDROID_HOME="$HOME/Android/Sdk"
export PATH="$ANDROID_HOME/cmdline-tools/latest/bin:$PATH"
export PATH="$ANDROID_HOME/platform-tools:$PATH"
sdkmanager "platform-tools" "platforms;android-36" \
  "build-tools;35.0.0" "build-tools;36.0.0" "ndk;28.2.13676358"
export ANDROID_NDK_HOME="$ANDROID_HOME/ndk/28.2.13676358"
make android
```

The [Makefile](../Makefile) installs `gomobile` and `gobind` in
`out/tools/` and builds `packages/mobile/android/app/libs/notebook.aar`.
The Gradle 8.14.3 wrapper packages the library with native Kotlin views
using Android Gradle Plugin 8.11.2 and Kotlin 2.2.21. The project targets
API 36 and supports Android 9 (API 28) and newer on arm64 and x86-64.

To install the debug APK on a connected device with USB debugging enabled,
authorize the computer on the device and run the following.

```sh
adb install -r out/dense-notes-debug.apk
```

The app ID is `app.densenotes`. The APK uses a debug signing key. Updates
need a matching signature. Preserve local notes before uninstalling the
app, since uninstalling removes its private storage. A production build
needs a stable release signing key.

## Distribution

The build targets place binaries in `out/`. Keep the complete macOS bundle
together and preserve executable permissions when archiving desktop apps.
Include [LICENSE](../LICENSE), [NOTICE](../NOTICE) and the
[third-party notices](../licenses/THIRD-PARTY.txt) with distributions.
See [verification](verification.md) for platform checks.
