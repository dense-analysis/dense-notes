# Build Dense Notes

Run these commands from the repository root. Use Go 1.26 and enable cgo.
The first build downloads dependencies. The [Go module](../go.mod) pins
[Fyne](https://docs.fyne.io/started/) 2.8.5 for desktop and the Go tools
for Android. Both clients compile the same notebook, Markdown parser
and Git over SSH implementation.

Both apps include Git support. You can build and run them without a Git
server or SSH key. See [Set up Git sync](sync.md#set-up-git-sync) to
connect a repository. For packaged downloads, see
[Versioned releases](releases.md).

## Get the source files

Install [Git LFS](https://git-lfs.com/) and run `git lfs install` before
cloning the source repository. The build needs the welcome image, app
icons and Android Gradle wrapper JAR. A source ZIP can contain small
text pointers in their place.

If you cloned before installing Git LFS, run `git lfs install` and
`git lfs pull` in that checkout. If the objects are already stored
locally, `git lfs checkout` restores them offline. Running the packaged
apps and syncing notes require no Git LFS installation.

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

For formatted copy, the Linux client loads GTK 3 at runtime to offer
HTML, text and diagram PNGs together. Without GTK 3 it tries `xclip`
or `wl-copy` for a single format. There is no new build dependency.

For desktop colors and native file selection, use `xdg-desktop-portal`
with your desktop's backend, such as `xdg-desktop-portal-kde` on Plasma.
Restart Dense Notes after changing your color scheme. Without a portal
you can still open local files in the built-in chooser. Set
`FYNE_THEME=light` or `FYNE_THEME=dark` to override automatic colors.

For automatic unlock, use KDE Wallet 5 or 6 on Plasma or a Secret Service
keyring that opens at login. The client talks to the wallet over D-Bus.
If neither is available, the client can also use `systemd-creds`
with user credentials on systemd 256 or newer. This requires a working
credentials service. See [automatic unlock](sync.md#automatic-unlock).

### Linux icon and installation

Wayland matches the window to `app.densenotes.desktop`. The portable
binary registers the matching SVG and a hidden desktop entry in the XDG
user data directory on Wayland when no launcher exists. This leaves the
application menu unchanged. For a visible launcher, run the following.

```sh
sudo apt-get install -y desktop-file-utils
make install
```

The default prefix is `~/.local`. Set `PREFIX` and `DESTDIR` for packaging.
The installer adds the executable, SVG and PNG icons, launcher and notices.
Use the desktop menu to launch it. Some desktops refresh their icon cache
on the next login.

### Build a Linux AppImage

On a native x86-64 or ARM64 Linux build host, use the following.

```sh
sudo apt-get install -y squashfs-tools desktop-file-utils curl fuse3
make appimage
image="./out/DenseNotes-$(uname -m).AppImage"
chmod +x "$image"
"$image"
```

The build checks the pinned Type 2 runtime against its SHA-256 digest.
The [AppDir][appdir] includes the same executable and artwork as the
installed app. Its runtime notices are under `usr/share/doc/dense-notes`.
It uses the system graphics drivers, libGL, libwayland-client and glibc.
Build on the oldest Linux distribution you want to support.

If FUSE is unavailable, run `"$image" --appimage-extract-and-run`.
To inspect the files in `squashfs-root`, use `"$image" --appimage-extract`.

[appdir]: https://docs.appimage.org/reference/appdir.html

## Desktop packaging

The [packaging command](../packaging/desktop/) runs on the build host.
It uses Go's release build tag for Fyne, trims paths and strips debug
symbols. It stages the pinned Fyne and Go GL modules under `out/` and
builds with a temporary module file. It leaves the source modules and
Go cache untouched. The temporary paths in `go version -m` refer to
these copies. The versions and checksums come from go.mod and go.sum.

- Workers send UI updates through `fyne.Do`. The app declares this in
  Fyne metadata and packaging sets the `migrated_fynedo` build tag.
  This avoids inspecting the call stack on every widget refresh.
- Linux packaging adjusts Fyne's Wayland resize and paint paths. The
  notebook keeps its graphics context current on the UI thread between
  frames. A driver can otherwise wait until the next swap to resize
  the drawing surface. Rebinding on each resize event can allocate a
  buffer too early, so those events only change the canvas layout.
  GLFW releases the binding when the window is destroyed. X11 keeps
  Fyne's original behavior. Check both call sites and the single-window
  assumption when upgrading Fyne. Run `make wayland-check`.
- The tool losslessly compresses all seven embedded fonts, including
  emoji. It decompresses and compares every byte before building. The
  application restores the original resources at startup. This trades
  startup work and heap memory for a smaller executable.
- The build keeps all mandatory OpenGL and GLES entry points and removes
  optional extension wrappers and their loader calls. A future use of a
  removed function breaks the build. Review the required function counts
  and font declarations when updating the upstream modules.
- Linux amd64 and arm64 builds enable `GOEXPERIMENT=runtimesecret` when
  the environment has no explicit experiment setting. See the limits on
  [memory protection](secrets.md#memory-protection-and-limits).
- The AppImage uses 1 MiB SquashFS blocks with Zstandard level 19.

A normal `go build ./cmd/dense-notes` still builds a development binary
from the original dependency sources. For the Wayland resize fix, use
`make desktop` and run `out/dense-notes`, or use the AppImage. Use
`go mod tidy -diff` to check dependencies across target platforms,
tests and Android build tools.

## Windows x64

Install 64-bit Go and MinGW-w64. Put the 64-bit GCC executable on
`PATH`. Run the following in PowerShell.

```powershell
$env:CGO_ENABLED = "1"
go run ./packaging/desktop -o out/dense-notes.exe
.\out\dense-notes.exe
```

With Make installed, `make windows` produces the same GUI executable.
The build leaves it unsigned. It needs an OpenGL driver at runtime.

## macOS

The app requires macOS 12 or newer. Install the Xcode command line tools
with `xcode-select --install`.
Use Go for the Mac's architecture and run the following in Terminal.

```sh
make macos
open "out/Dense Notes.app"
```

The target bundles the executable with the property list and icon from
`packaging/`. It builds for one architecture. To build and verify a
universal ZIP instead, use a Mac with an SDK that supports Intel and
Apple silicon.

```sh
sh packaging/macos-release.sh out/DenseNotes-macos-universal.zip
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

Release and trial builds use R8 and resource shrinking with the JNI keep
rules from the Go archive. All builds pack native relocations in Android's
API 28 format and compress both native libraries in the APK. Installation
extracts the library for the matching CPU. Leave room for the extracted
library as well as the APK. The debug build keeps its test hooks.

To install the debug APK on a connected device with USB debugging enabled,
authorize the computer on the device and run the following.

```sh
adb install -r out/dense-notes-debug.apk
```

The app ID is `app.densenotes`. The APK uses a debug signing key. Updates
need a matching signature. Preserve local notes before uninstalling the
app, since uninstalling removes its private storage. For a signed APK,
run `make android-release` on Linux. Read [Android signing][signing] first
to choose between an upgradable release and a separate test install.

[signing]: releases.md#android-signing

## Distribution

The build targets place binaries in `out/`. Keep the complete macOS bundle
together and preserve executable permissions when archiving desktop apps.
Include [LICENSE](../LICENSE), [NOTICE](../NOTICE) and the
[third-party notices](../licenses/THIRD-PARTY.txt) with distributions.
See [verification](verification.md) for platform checks.
