# Dense Notes

Dense Notes is an offline Markdown notebook for Linux, Windows, macOS and Android. Start it and write a note. There is no sign-in, service to run or subscription. You can keep the notebook entirely on one device.

![Dense Notes showing the notebook, search, tags, clickable tasks and a Markdown table](docs/desktop.png)

Use the sidebar to filter by tag or view, search titles and bodies in the middle pane, then read or edit on the right. On Android, tap a note to open it and use Back to return to the list. Both clients support pinning, archiving, moving to trash, restoring and permanently deleting notes.

## Writing

Use **Edit** to write Markdown and **Preview** to interact with it. A checkbox in the preview changes the underlying `[ ]` or `[x]` marker. Desktop also has a split view that updates as you type. The shared [Goldmark](https://github.com/yuin/goldmark) parser enables GitHub Flavored Markdown and footnotes. Tables, nested lists, tasks, strikethrough, links, quotes and code render through native widgets.

Paste from a browser or office application into the body. The editor converts the clipboard's HTML into Markdown, discards styles, scripts, fonts and colors, and keeps the structure. Plain Markdown remains editable text. Linux needs `xclip` on X11 or `wl-paste` from `wl-clipboard` on Wayland to read the rich clipboard format. Plain text still works without either program. Android also accepts shared text through the system share sheet.

The preview never executes HTML. External images appear as linked descriptions, so reading a note does not automatically contact any image host. Only HTTP, HTTPS and mail links can open externally.

| Desktop action | Windows and Linux | macOS |
| --- | --- | --- |
| New note | Ctrl+N | ⌘N |
| Search | Ctrl+F | ⌘F |
| Edit or preview | Ctrl+E | ⌘E |
| Split view | Ctrl+Shift+E | ⌘Shift+E |
| Run sync and backup now | Ctrl+S | ⌘S |
| Settings | Ctrl+, | ⌘, |

## Set up Git sync

**Notes, their history and backup ZIP files are plaintext.** Anyone with access to the repository or a backup can read the contents, including archived and trashed notes. Deleting a note does not erase earlier commits or backups. Dense Notes replaces the Standard Notes storage model and does not implement its end-to-end encryption or import encrypted Standard Notes data.

1. Create a private Git repository, ideally empty. Give each device a dedicated, repository-scoped SSH key with read and write access. This version requires a private key without a passphrase. Keep the private key outside the repository. Register only its public key with the Git host.
2. Open **Settings**. Enter an SSH URL such as `git@host:owner/notes.git` or `ssh://git@host:2222/owner/notes.git` and a branch. The default is `main`. All devices must select the same branch.
3. Enter the key path on desktop or use **Import private key** on Android. Android copies it into private app storage.
4. Enter the Git **host** fingerprint in `SHA256:…` form. Verify it with the host operator through a trusted channel. Choose the Ed25519 host fingerprint when the host offers Ed25519. This is different from your own public key fingerprint. Desktop can also verify against a preconfigured OpenSSH `known_hosts` file if the field is blank. Android requires the fingerprint.
5. Save settings. Check the Git status. When a second device connects, its existing notes are included too. Clearing the URL disables sync and leaves all local notes in place.

The client uses [go-git SSH transport](https://pkg.go.dev/github.com/go-git/go-git/v5/plumbing/transport/ssh) directly. The app does not start a listener or need a system Git executable. Git runs on launch, after three idle seconds following edits, once a minute and on manual request while the application is running. Offline work survives a restart. The next successful connection reconciles it.

Changes to different notes merge by ID. Concurrent edits to one note keep both versions, with one labelled **(conflict copy)**. An edit takes precedence over a concurrent permanent deletion. Resolve a conflict by editing the version to keep and trashing the other. Pushes never force an update. Rewritten history, a missing previously synced branch or invalid note files stop reconciliation and preserve local data. Restore the original branch or select a fresh branch to publish a local copy.

## Optional Google Drive backup

Enable this separately on the devices that should write backups. The backup worker runs on launch, roughly 15 seconds after edits, every ten minutes and on manual request while the application is running. If Android suspends the app, work resumes when the process runs again. Failures have a separate status and leave both local editing and Git sync available.

- **Desktop** uses [rclone's Google Drive backend](https://rclone.org/drive/). Install rclone, run `rclone config`, create a remote of type `drive`, and complete its authorization. Enter only the remote name in Settings, for example `mydrive`. A [one-way copy](https://rclone.org/commands/rclone_copyto/) updates `Dense Notes/YYYY-MM-DD.zip` on the remote. Use a separate Drive root per writing desktop to avoid overwriting another desktop's daily snapshot.
- **Android** uses the [system document picker](https://developer.android.com/training/data-storage/shared/documents-files). Install and sign into Google Drive, then choose **Settings → Choose backup file**, select Google Drive as the location, create a dedicated ZIP and save settings. Android updates that one file. Select a different file for every device. Provider acceptance is the last step the client can observe. Drive may upload the file later.

The ZIP contains only `notes/*.md`. Settings, keys and the Git cache stay local. A failed write may leave a partially written document on Android. Use Git history for version recovery. There is no automatic import from Drive.

## Local files and recovery

The desktop notebook lives in `Dense Notes` under the OS configuration folder. This normally means `~/.config` on Linux, `~/Library/Application Support` on macOS and `%AppData%` on Windows. The actual folder appears in Settings. Set `DENSE_NOTES_HOME` before launch to use a different notebook. Android uses private application storage. Uninstalling it removes local data.

Each note is a UTF-8 file at `notes/<uuid>.md`. A single JSON mapping between two `---` lines holds the ID, title, timestamps, tags and flags. The Markdown follows. Reserve the repository's `notes/` directory for those files. Unrelated files elsewhere in the repo are retained. The app edits its local notebook and keeps a separate bare Git cache. Avoid editing local files manually while it is running.

For a manual restore, extract the ZIP to a fresh directory, check the contents of `notes/`, and start the desktop client with `DENSE_NOTES_HOME` pointing to that directory. Keep sync disabled until the restored notebook has been reviewed.

## Build from source

Use Go 1.26, a C compiler with cgo enabled and a native graphics development environment. The desktop uses [Fyne](https://docs.fyne.io/started/). Android runs the same Go notebook, Markdown and SSH packages via [gomobile](https://go.dev/wiki/Mobile) with Kotlin platform views. The build generates JVM bindings. No JavaScript runtime, web view or application service is used.

| Target | Prerequisites and build | Output |
| --- | --- | --- |
| Linux x86-64 | On Debian install `build-essential pkg-config xorg-dev libgl1-mesa-dev libwayland-dev libxkbcommon-dev xclip wl-clipboard`. Run `make desktop`. | `out/dense-notes` |
| Windows x64 | Install a 64-bit MinGW-w64 GCC on PATH. Run `go build -ldflags="-s -w -H windowsgui" -o out/dense-notes.exe ./cmd/dense-notes` in PowerShell. | `out/dense-notes.exe` |
| macOS | Install Xcode command line tools and run `make macos` on the target architecture. This signs the bundle locally for testing. | `out/Dense Notes.app` |
| Android 9+ arm64 and x86-64 | Use a Unix build host with JDK 21, Android SDK 36, build tools 35/36, NDK 28.2.13676358 and platform-tools. Set `ANDROID_HOME` and `ANDROID_NDK_HOME`, put `adb` on PATH and run `make android`. | `out/dense-notes-debug.apk` |

The APK is a debug build. Production Android releases need a stable private signing key. A locally signed Mac build is not notarized. Windows builds are unsigned.

## Verification

Install Git for the integration tests and rclone for the Drive fixture. Tests generate disposable keys and run real Git pack operations over SSH on loopback. Test listeners exist only during tests.

- `make test` runs Go tests and vet. `go test -race -count=1 ./packages/...` checks the shared code with the race detector.
- `go test -count=1 -v -run TestDriveUpload ./packages/notebook` runs rclone against a local Drive API fixture on Linux or macOS. It verifies a create, update, rejected upload, offline reopen and a successful Git push. The test skips if rclone is missing.
- `make desktop-check` launches the compiled desktop app against a temporary notebook and SSH repository. Use `xvfb-run -a make desktop-check` on headless Linux. For another binary, set `DENSE_TEST_DESKTOP` to its absolute path and run `go test -count=1 -v -run TestDesktopRoundTrip ./packages/notebook`.
- `make android-check` installs both APKs on a dedicated connected emulator. It runs native instrumentation, verifies offline Markdown and backup handling, and checks desktop → Android → desktop Git interoperability. It uses `adb reverse` only to reach the disposable test repository.
- [Native CI](.github/workflows/native.yml) defines separate Linux, Windows, macOS and Android jobs.

## Origin and license

Dense Notes is an independent native port of [Standard Notes app at 9cd8ddc](https://github.com/standardnotes/app/tree/9cd8ddcf6aca08cca504310ad3b3aa144dc93079), modified in December 2026. It retains the upstream icon artwork in `packages/icons/src/Icons` and Android vector conversions, the Android Gradle wrapper and adapted project files. The interface follows the note list, tags and editor workflow. The client code, persistence and synchronization were rewritten in Go and Kotlin. This repository contains no Standard Notes service or account integration.

Copyright © 2026 Dense Notes contributors. Original Standard Notes material © Standard Notes and its contributors. The Free Software Foundation holds the copyright on the [GNU Affero General Public License v3 document](LICENSE). Read [the fork notice](NOTICE) and [third-party notices](licenses/THIRD-PARTY.txt) for attribution. Both applications show credits and the complete AGPL in **Settings → Credits and license**.
