# Verification

This page records what ran for the initial Dense Notes 0.1.0 fork and how
to repeat the checks. See [Build Dense Notes](build.md) for the required
tools and [How Dense Notes works](implementation.md) for the source history.

## Initial results on 20 December 2026

We built the four clients on Linux x86-64. The following results cover
the application at `53522ac`. The current documentation changes are
described [below](#markdown).

| Target | Verified here | Still unverified |
| --- | --- | --- |
| Linux x86-64 | Native GUI, editing and Git under Xvfb | Wayland paste |
| Windows x64 | Windows executable and clipboard under Wine | Native Windows |
| macOS Intel and ARM | Universal bundle and file integrity | Launch on a Mac |
| Android 9 and 15 | APK on x86-64 emulators, Git and offline use | ARM device |
| Google Drive | Local API fixture and Android provider | Live account |

### Desktop

- Linux passed the packaged application Git test with Drive unavailable.
  We also checked HTML paste, live preview, undo, tags, search, keyboard
  shortcuts, checkbox persistence, settings and offline credits.
- The Windows executable built with MinGW-w64 passed the same Git test
  under Wine. We checked paste from the Win32 clipboard with keyboard and
  context menu actions, UTF-8 selections, tables, task edits and restart.
- The macOS bundle contains x86-64 and arm64 Mach-O executables. We checked
  linked frameworks, executable permissions, bundle identifier, code page
  hashes, property list and resource seal. The third-party verifier reported
  a missing CMS signature on the ad hoc build. The independent file checks
  do not establish Developer ID signing, notarization or Gatekeeper acceptance.

### Android

Both emulators ran without hardware acceleration. The debug APK passed
signature verification and ZIP alignment checks. Both native libraries
have 16 KiB segment alignment. Android lint reported five warnings and
no errors. The warnings concerned the Gradle wrapper version, the API 33
back callback attribute and three programmatically constructed views.

On Android 9 we opened the list and editor, tapped a checkbox, checked
the saved Markdown, force-stopped the app and confirmed the checked state
after reopening offline. We also inspected settings and credits. Screenshots
caught a problem where the old screen showed through the new one. After
the background fix, we verified both screens again.

On Android 15, the emulator restarted system services during installation.
After we retried installation and precompiled the packages, instrumentation
passed. The system UI later stopped responding during a manual launch.
The launcher timed out. The list appeared after the dialog was dismissed.
A subsequent cold start reported success, but the emulator returned to its
lock screen when the system UI restarted. The full manual navigation check
ran on Android 9.

### Shared behavior

- The Go tests, vet and race checks passed. We ran the notebook tests
  five times under the race detector. They cover failed writes, offline
  restart, stale saves, concurrent edits, trash and deletion, missing or
  rewritten branches, invalid notes and unrelated repository files.
- SSH checks exercised a real Git repository, disposable keys, multiple
  advertised host keys, explicit fingerprint checks and `known_hosts`.
  A mismatched host key prevented an upload.
- In both Android runs the desktop Go client pushed an unchecked task.
  Android fetched it, checked it and pushed it back. The desktop client
  fetched the result and compared the Markdown. The native tests also
  rendered a pasted HTML table, clicked a checkbox, simulated a backup
  failure and checked that saved edits survived reopening.
- A real rclone process created and updated a ZIP against a local Drive API
  fixture. A denied write left the previous backup intact. Subsequent
  editing, reopening and Git upload succeeded. A separate test held the
  backup worker open while Git synchronized a later edit. On Android 15
  a test document provider checked replacement of an existing ZIP.

### Distribution

The initial local builds included Linux and Windows executables, a
universal Mac bundle and a debug APK. The desktop archives included the
license, attribution and third-party notices. We verified embedded credits
and license text in the Linux and Windows executables, both slices of the
Mac bundle and both Android libraries.

We packaged a source ZIP and a separate archive of logs and screenshots.
All 120 files in the initial source ZIP matched the fork. Tests, vet and a
Linux rebuild passed from a fresh extraction. SHA-256 checksums verified
the six archives and packages. No code or artifacts were published.

## Repeat the checks

Run from the project root. Use a disposable notebook and emulator. The
tests create temporary identities and loopback fixtures. The installed
clients never need to start those test services.

### Markdown

In a Git checkout, run the following before submitting documentation.

```sh
make docs-check
```

The check prints the file, line number and text of any Markdown line over
80 characters. It checks tracked and untracked source files and respects
Git exclusions. Linux CI runs the same check. Reflow prose at spaces and
use reference links when a long inline URL would exceed the limit.
Check changed links and keep code examples usable when wrapping them.

This documentation pass moved setup and recovery instructions to the
guides, recorded the implementation and test history, and added the length
rule to the [project instructions](../AGENTS.md) and editor settings.
The length check accepted 80 characters and rejected 81 for both ASCII
and Unicode input. We verified the internal links and external URLs,
checked the shell syntax of the examples and ran actionlint. The Go tests,
vet, race checks and the Linux desktop SSH test passed again.

We wrapped two paragraphs in the embedded welcome note and compared its
visible text, styles, links, task offsets and block structure with the
previous version. They matched. Existing notebooks keep their saved notes.

### Go, Git and Drive

Install Git for the disposable remote and rclone for the Drive fixture.
The fixture runs on Linux or macOS and skips if rclone is missing. It
uses test credentials and does not forward requests to Google.

```sh
make test
go test -count=1 -race ./packages/... ./cmd/dense-notes
go test -count=1 -v -run TestDriveUpload ./packages/notebook
```

The general Go test run skips the two packaged client tests unless the
corresponding environment variables are set. Run them separately.

### Desktop application

On a Linux desktop use `make desktop-check`. On headless Linux install
Xvfb and run the following.

```sh
xvfb-run -a make desktop-check
```

For macOS, build the bundle and point the test at its executable.

```sh
make macos
export DENSE_TEST_DESKTOP="$PWD/out/Dense Notes.app/Contents/MacOS/dense-notes"
go test -count=1 -v -run TestDesktopRoundTrip ./packages/notebook
```

On Windows, build the executable first, then run this in PowerShell.

```powershell
$env:DENSE_TEST_DESKTOP = (Resolve-Path out/dense-notes.exe).Path
go test -count=1 -v -run TestDesktopRoundTrip ./packages/notebook
```

The test launches the desktop process with a temporary home. It checks
that the client pulls another device's note and pushes a local draft even
when the configured Drive destination is unavailable.

### Android application

Connect a dedicated emulator. If several devices are attached, select
the test emulator with `ANDROID_SERIAL`.

```sh
adb devices
make android-check
```

This builds and installs the debug and instrumentation APKs. The test
uses `adb reverse` to reach the disposable SSH repository. Android 10 and
later also exercise the document provider's successful write path.

### Native CI

The [workflow](../.github/workflows/native.yml) defines separate Linux,
Windows, macOS and Android jobs. The Windows runner uses software OpenGL.
The Android job uses an API 35 emulator. The workflow passed actionlint.
The work stayed local, so there are no hosted CI results.
