# Verification

This page records which checks ran for each Dense Notes build and how
to repeat the checks. See [Build Dense Notes](build.md) for the required
tools and [How Dense Notes works](implementation.md) for the source history.

## Version 1.6.1

The [desktop Settings test](../cmd/dense-notes/settings_test.go) checked
window widths of 808, 1,024 and 1,920 logical units. The panel kept its
side margins and stopped growing at 1,132 units, including padding.
In the Linux AppImage under Weston, a 58-character SSH address fit on
one line without scrolling. We closed Settings without saving it.

`make test`, `make ci-validate`, `xvfb-run -a make desktop-check` and
`make wayland-check` passed. The
[release checks](releases.md#publish-and-recover) confirmed version 1.6.1
and local build 11.

The Android debug and test APKs built. Lint reported 14 warnings and
no errors. The debug APK's three DEX files and 36 compiled resources
matched 1.6.0 byte for byte. The Linux binary and both Android
architectures included the updated notice. We did not run Android,
Windows or macOS for this patch.

## Version 1.6.0

The [release checks](releases.md#publish-and-recover) confirmed version
1.6.0 and local build 10. Both tag formats produced build 11 in a simulated
eighth release run.

On the merged version, `make test` and `make ci-validate` passed. The
Linux desktop passed the Git over SSH round trip. The AppImage passed
the native Wayland checks for setup, resizing, encrypted saves, HTML
paste and Markdown copy. We verified the offline notice in the Linux
binary and both architectures of the Android debug APK.

The Android debug and test APKs built. Lint reported 14 warnings and
no errors. The focused Android checks below ran separately before the
merge. We did not run the merged APKs on a device or emulator.

### First launch and Git setup

`make test`, `xvfb-run -a make desktop-check` and `make wayland-check`
passed on Linux. In a fresh X11 notebook, one paste filled both masked
fields and waited. After **Create notebook**, **Skip for now** opened
the local notebook. With secure storage unavailable, we entered the
password again on restart and went straight to the notes. The desktop
tests also cover invalid settings, saving, closing during setup and
reopening the same notebook.

The Android debug and test APKs built. Lint reported 14 warnings and
no errors. With both APKs installed, run the focused checks with

```sh
adb shell am instrument -w -e focus setup \
  app.densenotes.test/app.densenotes.SmokeTest
```

The focused checks passed on Android 9. They send Android Autofill values
to either field, replace a previous fill, preserve manual edits and wait
for explicit submission. They also exercise the Git form, validation,
draft restoration and Skip.

On an Android 9 emulator, we launched a new install with a text share.
A temporary Autofill service offered a test password for just the first
field. Accepting the suggestion filled both masked fields. The password
screen stayed open until we tapped **Create notebook**. The Git form
and both actions fit the 360 by 640 display. **Skip for now** opened
the pending share. After dismissing it and restarting the app, we saw
**All notes** with no setup prompts.

After earlier emulator and test process interruptions, the full
[Android round trip](../packages/notebook/android_test.go) passed in
198 seconds. It used the setup form to connect to a temporary SSH
repository, pulled a desktop note and sent an edit back. Fresh tests
of the notebook, mobile bindings and Markdown packages also passed,
including offline restart, conflicts, ZIP transfer and HTML paste.

We did not test 1Password itself, a physical phone, Windows or macOS.

### Checklist menu

The [checklist tests](../packages/markdown/lists_test.go) passed for
mixed and nested tasks, empty labels, quoted numbered lists, CRLF and
examples in code and tables. On desktop we checked the menu icons,
strikethrough, focus, selection, Undo and Redo. In the Linux app we
checked and unchecked a list from a nested task. The progress ring
updated and the other checklist in the note stayed unchanged.

`make test` passed, covering offline restart, Markdown paste and rendering,
conflict preservation, ZIP import and export and Git over SSH. The Linux
AppImage passed the native Wayland checks. The desktop SSH round trip
passed on Linux and with the Windows x64 build under Wine. We combined
the macOS builds and verified both Intel and Apple silicon architectures.
We did not run native Windows or macOS.

The Android debug and test APKs built. Lint found 13 warnings and no
errors. On an Android 9 emulator the focused test checked that **Tasks**
fit a 320 dp editor bar. It invoked each menu item, checked its label
and icon, and verified the caret, progress, Undo and Redo. With both
APKs installed, run just the list controls test with this command.

```sh
adb shell am instrument -w -e focus lists \
  app.densenotes.test/app.densenotes.SmokeTest
```

The focused test used a native menu off screen. The software emulator
exited during repeated attempts at the full Android suite, so we could
not verify the Android SSH round trip. We did not test a physical phone.

## Version 1.5.0

`make test` and `make ci-validate` passed. The [release checks][v150]
confirmed 1.5.0 and local build 9. Both tag formats produced build 10
in a simulated seventh run. Only the version metadata and documentation
changed since 1.4.0. We did not rebuild or run the native apps for this tag.

[v150]: releases.md#publish-and-recover

## Version 1.4.0

The [release checks](releases.md#publish-and-recover) passed for 1.4.0,
local build 8. On Android 9 the debug APK updated in place from 1.2.1,
build 6. The signing certificates matched. We verified the alignment
and signatures of the debug and test-only APKs and found the new notice
in both ARM64 and x86-64 libraries. We built the unsigned release APK
and checked its alignment. Lint reported 14 warnings and no errors.
The test-only package used a disposable signing key.

`make test` and the Linux desktop SSH round trip under Xvfb passed.
The Go tests cover offline restart, Markdown rendering and HTML paste,
conflicts, ZIP import and export and Git over SSH. We did not test a
physical phone, Windows or macOS.

The [Android round trip](../packages/notebook/android_test.go) passed
on Android 9 in 129 seconds, including image sharing and Git over SSH.
An earlier run expected a single result for `Offline check` in the share
picker. The welcome guide contains both `offline` and `Checklist`.
We added `Simple` from the target note's body to the test query. One run
was interrupted before the successful rerun.

### Android Back history

`NavigationChecks.kt` in the [Android test suite][st] opens a temporary
notebook in a test window. It taps the native drawer and note rows,
captures which note the list sends to the editor and reattaches the list
on return. Run just these checks with the debug and test APKs installed.

```sh
adb shell am instrument -w -e focus navigation \
  app.densenotes.test/app.densenotes.SmokeTest
```

On an Android 9 x86-64 emulator we opened a pinned note from search,
then a second note under a tag. After closing the drawer and clearing
search, Back reopened the first note with its updated title. Its original
query and **Pinned** list were still available. The checks also passed
for two notes in one list, repeated taps, a deleted note, a removed tag,
restoring a partially visible row and stopping at **All notes**.

In the standalone test-only APK on Android 9, we opened **Trip** from
**Pinned** and tapped the editor arrow to return to **Pinned**. We
selected the **Guide** tag and opened **Welcome to Dense Notes**.
Successive system Back key presses showed **Guide**, **Trip**, **Pinned**
and **All notes**. A fifth press left **All notes** on screen.

Android 15 installed the debug and test APKs. A System UI timeout dialog
kept the test window from getting focus. The software emulator stopped
during the retries, including after a restart. We could not verify Back
on Android 15 or test the predictive Back gesture.

## Version 1.3.0

The [release checks](releases.md#publish-and-recover) verified that
the shared notice, Android and macOS versions agree on 1.3.0. Local
Android and macOS packages use build 7. We tested release stamping on
temporary files. The search checks below ran before the version bump.

### Multiword note search

The [search tests](../packages/notebook/search_test.go) cover word order,
partial words, case, extra spaces, terms in different fields, phrase
ranking and ties. They also check view filters and conflict flags.
The desktop tests checked selection with both Title and Created sorting.
In the packaged Linux app under Xvfb, typing `songs myself` or
`myself songs` selected **I write songs for myself** above a pinned
body match. Clearing search selected the pinned note again.

`make test`, the Linux desktop SSH round trip and `make wayland-check`
passed. These covered offline restart, conflict preservation, ZIP import
and export, Markdown rendering, HTML paste and Markdown copy. The notebook
and mobile search tests also passed with the Go race detector.

We built the Android debug and test APKs. Lint reported 14 warnings
and no errors. On an Android 15 x86-64 emulator, a Kotlin test loaded
the app's Go library and searched a temporary notebook. Adding two
words ranked an exact title above a pinned note with terms in its title,
body and tag. Clearing the query put the pinned note first again.
The emulator stopped during installation before we could test the native
search field. We did not test a physical phone, Windows or macOS.

This benchmark measures [note search](implementation.md#note-search).

```sh
go test ./packages/notebook -run '^$' -bench BenchmarkNoteSearch \
  -benchmem -cpu=1 -count=5 -benchtime=500ms
```

We compared median times over five runs on Linux x86-64 with 1,000
synthetic notes of about 1 KB each. These figures exclude rendering and
Android data transfer.

| Query | Previous search | Ranked search |
| --- | ---: | ---: |
| `lake` | 3.11 ms | 0.57 ms |
| `lake trip` | 3.00 ms | 4.28 ms |
| `trip lake` | 3.54 ms | 3.96 ms |

The previous search missed all 200 results for `trip lake`. For
`lake trip`, memory allocated per query fell from 2.45 MB to 1.11 MB.

## Version 1.2.1

We built the Android debug, test and unsigned release APKs. Both x86-64
emulators updated in place from local debug build 5 to 6 and reported
version 1.2.1. The debug certificates matched. The debug and release
APKs passed the alignment check and included the new notice in the
ARM64 and x86-64 libraries. Lint reported 14 warnings and no errors.
See the [release checks](releases.md#publish-and-recover) for tagged
builds.

`make test` passed, including Markdown paste and rendering, ZIP
transfer, offline restart, conflict preservation and Git over SSH.
The Linux desktop round trip also passed under Xvfb. We did not use
a physical phone or test Windows or macOS.

### Android cursor movement

On December 28, 2026 we tested the [formatted editor][writing-cursor]
in a long synthetic note with the software keyboard enabled.
`EditorScrollChecks.kt` in the [Android test suite][st] uses
the editor's scroll view in an Android window. It sends touch events to
text positions and records every change in scroll position, including
movement that later reverses.

Before the fix, on Android 9 and 15, tapping line 19 of a 20-line
paragraph placed the caret at the correct character. The viewport
scrolled from 2,026 pixels to 1,908 and then to 1,943. On Android 9,
tapping an entirely visible checklist row near the bottom also moved
the note by 54 pixels to leave extra room below the cursor.

With the stock keyboards, ordinary taps did not reproduce the jump
all the way to the first heading in the recording. We simulated a
request to reveal a checklist field before layout during a tap. On
Android 9 the old editor scrolled from 2,214 pixels to 76, then back
to 2,160.

With the fix, tapping between checklist rows, a short paragraph and
lines 19 and 17 of the long paragraph left the viewport in place. The
caret matched each tap. Moving the caret to the hidden first line of
the paragraph scrolled it into view. Android 9 passed the full
[instrumentation and SSH round trip](../packages/notebook/android_test.go)
in 164 seconds, including the new checks.

On Android 15 we ran only the cursor checks. The software emulator
had startup timeouts and a System UI dialog during the initial runs.
It also stopped during a test. After a restart the focused test
passed on 1.2.1 with the same APKs. We did not test the phone or
keyboard from the recording.

[writing-cursor]: writing.md#edit-formatted-text
[st]: ../packages/mobile/android/app/src/androidTest/kotlin/app/densenotes/

## Version 1.2.0

On December 22, 2026 we built the Android debug and instrumentation APKs
for [image sharing](writing.md#add-and-view-pictures). The debug APK has
version 1.2.0 and build number 5. We checked the offline version in both
Android native libraries and the Linux executable. The debug certificate
matches the previous local build. See the
[release checks](releases.md#publish-and-recover) for tagged builds.

Android lint reported no errors. It flagged the two new views along with
other code-only views that lack constructors for the XML layout editor.
`make test` passed, including offline reopen, Markdown paste and rendering,
conflict preservation, ZIP import and export and Git over SSH. The Linux
desktop SSH round trip passed under Xvfb.

On an Android 9 x86-64 emulator, system services restarted during the
first installation attempt. After restarting the emulator we installed
1.1.0 and updated it in place to 1.2.0. A share sent before notebook
setup opened the destination picker after setup. Without read access
to the file, the import returned to the list without adding a note.

We chose Dense Notes from Gallery's share menu for a screenshot, tapped
**New note** and gave it a title. A second share while the editor was
open offered that note. After selecting it, the Markdown showed both
local image links in order. The first preview could push the second
below the screen as it loaded. The editor now waits for the shared
picture to load before scrolling to it. After a restart we shared
another screenshot to the same note. The new image appeared on screen.
Undo removed only that link and kept the earlier two.

Android instrumentation checked intent resolution, single and multiple
streams, the `ClipData` fallback, invalid URIs and cancellation.
It exercised note search, a revision change before selection and a retry.
We used a private test provider and temporary notebooks. The suite
also passed offline reopen, ZIP transfer and a Git round trip over SSH.
After we added the scrolling check, one run timed out waiting for the
Markdown selection handles before reaching the image tests. A full
rerun on the same APKs passed. The test added two images in order as
one change to a long note and verified that the first one came into view.

We did not test a physical phone, newer Android releases or the Windows
and macOS clients for this change.

## Version 1.1.0

On December 22, 2026 we tested Enter after a bare marker, a marker with
a trailing space and a checked or unchecked task. The first row stayed
empty, the cursor moved to the next row and a further Enter left the
list. The tests also cover typing into a bare first row, nested lists,
numbering, CRLF and the existing Markdown source behavior.

We checked [screen capture](writing.md#screenshots-and-screen-recordings)
with missing settings, older settings, a rejected save and a restart.
Desktop tests used a simulated Windows control to check cancel, save,
the warning before revealing notes and failures to change protection.

`make test` passed, including offline reopen, conflict preservation, ZIP
import and export, Markdown and Git over SSH. The Linux AppImage passed
`make wayland-check`. The Linux client on Weston and the Windows build
under Wine both synced temporary notebooks over SSH. We checked both
architectures, resources and ad hoc signatures in the macOS bundle. We
could not test native Windows capture or run the app on macOS here.

The Android debug and test APKs built and lint passed. On an Android 9
emulator we upgraded from local build 3 to 4. The signing certificates
matched and a local Trash setting survived. See the
[release checks](releases.md#publish-and-recover) for tagged build numbers.

The first Android instrumentation run timed out waiting for the native
selection menu in Markdown mode. A full rerun with the same APKs passed,
including selection handles, repeated keyboard input on empty markers,
dialog capture flags, offline reopen and the temporary SSH sync test.
In the installed app we typed `*` and tapped the on-screen Enter key.
Two bullets appeared. The keyboard stayed open and the next letter went
into the second row.

We used Android's screenshot and screen recording tools with a temporary
notebook. The note list was visible by default. Leaving Settings without
saving kept capture available. After saving with blocking enabled,
Android returned no screenshot and all recorded frames hid the app.
The protected window flag survived a restart. Clearing the checkbox and
saving restored screenshots, including an open note after another restart.

## List controls and Android selection

On December 22, 2026 we tested the [list controls](writing.md#make-a-checklist)
with bullets, numbers and tasks. Cases included nested lists, emoji, CRLF,
empty labels, selections and examples in code and tables. We checked that
clearing a checklist kept unchecked children and left a separate checklist
alone. Both clients replayed checking, unchecking and clearing with Undo
and Redo. The desktop spacing test caught overlapping buttons after the
controls moved into the same order as on Android. It passed after we
refreshed the row when **Clear checked** appeared or disappeared.

On Android 9 we exercised both keyboard deletion APIs with empty tasks,
including checked and unchecked markers saved without a trailing space.
We typed and erased a label, removed the task and continued deleting in
the previous row on the same input connection.

In a temporary editor, a long press on **Tea** in a focused checklist
initially selected those letters but later moved to the start of the
note. Android delivered the old label offsets after the text expanded.
Giving the selection a fresh field in this case kept the handles on
**Tea** when the floating menu appeared. We dragged the end handle across
an unchecked task into the paragraph below and tapped **Cut**. Three taps
on the software keyboard's Backspace removed the empty checked row, the
blank line and the last character of the paragraph above. The keyboard
stayed open.

The Go tests, vet, Android debug build and lint passed. The Android 9
instrumentation and SSH round trip passed, including Select all, a
cross-block cut, offline restart, conflict handling and ZIP import.
The Linux AppImage passed the nested Wayland checks for resizing,
encrypted saves, rich paste and Markdown copy. The desktop SSH round
trip also passed.
We did not run Windows, macOS, physical Android devices or third-party
keyboards for this change.

## Android Backspace in formatted notes

On December 22, 2026 an Android 9 emulator reproduced the problem in
[formatted mode](writing.md#edit-formatted-text). With the cursor at the
start of the last of three paragraphs, the keyboard's deletion request
returned success but left the preceding line break and cursor unchanged.

With the fix, seven taps on the Android 9 software keyboard deleted all
of `A\n\nB\n\nC` in a temporary editor window. The caret moved back one
place per tap. Android reported the keyboard active and visible after
each press. Tapping a letter inserted it into the same focused field.

The Android 9 instrumentation and SSH round trip passed on a rerun after
an emulator exit and a timeout waiting for source selection handles.
Checks covered both keyboard deletion APIs, Backspace key events, a
selection starting at zero, blank lines, list items and a styled heading.
The Android 11 emulator exited during startup. We did not test a physical
device or third-party keyboards.

The Go suite, Go vet and a fuzz run of the formatting actions passed.
The packaged Linux client passed its Git over SSH round trip under Weston.
The Android debug and test APKs built and passed signature verification.
Lint reported 12 warnings and no errors.

## macOS Makefile compatibility

On December 21, 2026 GNU Make 3.81 on Linux reproduced the macOS
`multiple target patterns` error. Make parses the Windows rule even
when building macOS. The Windows SSH command now sets its executable
path with `env` so the rule needs no `private` modifier and the parallel
Go tests do not inherit that path.

All four [native CI targets](#native-ci) passed dry runs with GNU Make
3.81 and 4.4.1. The Windows test command and the macOS headless SSH
command passed with Linux test binaries in a path containing a space.
The native macOS and Windows jobs still need hosted verification.

## Native CI timings

On December 21, 2026 we tested the [parallel jobs](#native-ci) locally.
Actionlint, ShellCheck and `make ci-validate` passed. A temporary Git
repository covered 12 selection cases, including multi-commit pushes,
renames, the embedded welcome note and missing history.

- With warm Go caches the previous Linux tests and packaging took 72.2
  seconds. `make -j2 ci-linux` took 48.8 seconds. Both runs passed the
  Go suite, installation and AppImage checks, two SSH round trips and
  the Weston resize and clipboard tests. A separate headless SSH check
  passed using the saved test executables. The desktop and notebook
  test executables cross-compiled for Windows x64 and Apple silicon.
- With the Gradle distribution and dependencies already downloaded,
  `make ci-android` took 213 seconds with empty Go and Gradle build
  caches. Two clean checkouts with warm caches and fresh daemons took
  40.6 seconds rebuilding the Go library and 23.9 seconds reusing it.
  The libraries matched byte for byte. Both runs restored 35 of 71
  Gradle tasks and produced debug and instrumentation APKs. Lint found
  12 warnings and no errors.

These are single local runs with other builds sharing the machine.
They exclude runner setup, cache transfers and emulator time. We did
not run the new workflow on GitHub or execute the Windows or macOS jobs
on their native systems.

## SSH test cleanup

On December 21, 2026 Git traces showed pack commands accessing a deleted
test repository after a canceled sync. The [SSH fixture][fixture] now
closes active connections and waits for Git before removing the repository.

On Linux, `TestLFSReleasesGrantsAfterSync` passed 100 times with no
missing-repository errors. An extra check left a Git session open at
teardown. It failed before the fix and passed ten times afterward.
The full Go suite, Go vet and ten race-detector runs of the affected
LFS and SSH tests passed. The notebook tests cross-compiled for Apple
silicon. We did not run them on macOS.

[fixture]: ../packages/notebook/git_test.go

## Android 15 selection and autofill

On API 35, the hosted test installed both APKs and selected text, then
timed out waiting for the Markdown selection handles. The long press
now sends touchscreen input for both press and release. It still requires
the floating Copy action, both native handles and the expected clipboard
text. The formatted selection must also preserve its bold HTML.

On December 21, 2026 the debug and test APKs built, passed signature
checks and installed on a software Android 15 emulator. System dialogs
about the launcher and System UI blocked the first window. After clearing
them on the disposable emulator, the same APKs passed the editor input,
selection handle and Select all checks with the original timeouts.

That run then stopped because Android included a second password hint.
The test now ignores the system's `passwordAuto` hint and still requires
exactly `password` for unlock and `newPassword` for setup.

With both test changes, `TestAndroidRoundTrip` passed in 343.6 seconds
without KVM, within the original six-minute limit. This covered both
selection modes, password autofill, offline restart, conflicts, ZIP
transfers, version restore and Git over SSH. The emulator logged graphics
warnings during the run and crashed on shutdown after the test passed.
We have not rerun this on GitHub Actions.

## Hosted runner checks

On December 21, 2026 we checked the updated workflows locally.

- Actionlint, ShellCheck, the Go suite, Go vet and the desktop tests
  with the `ci` tag passed. The headless desktop SSH round trip passed
  without a display on Linux. Its test executable cross-compiled for
  Apple silicon. We could not run macOS or verify its signature here.
- The Linux workflow built the desktop once. Both the original and the
  extracted AppImage passed the SSH round trip. We reproduced the
  1228×808 GTK frame around the 1180×760 app surface. Six Weston runs
  passed across GTK, Cairo and undecorated windows. The regression tests
  rejected stale app buffers and a trace without a drag.
- We checked command-line tools 22.0, the SDK package list and the NDK
  compilers for both targets. With the installed SDK and Java 21, debug,
  instrumentation and unsigned release APKs built. Lint reported 12
  warnings and no errors. A second clean debug and instrumentation build
  restored 32 Gradle tasks from the local cache.
- We did not run GitHub-hosted jobs, test a fresh SDK installation,
  restore a remote cache or boot the API 35 emulator for these changes.

## Desktop archive and Trash navigation

On December 21, 2026 the desktop tests for Archive and Move to trash
passed. They checked a filtered tag view, next and previous selection,
the empty list and undo after reopening the moved note.
The desktop Go suite and Linux AppImage Wayland checks passed. We did
not exercise the menu on macOS or Windows.

## Desktop appearance, file selection and version history

On December 21, 2026 we tested with disposable notebooks and keys.

- `make test` and the desktop and mobile Go race tests passed. They covered
  offline restart, Git over SSH, conflict preservation, ZIP transfers,
  Markdown rendering and read-only previews. The history tests checked
  restore, undo and changes arriving while an older version was open.
- The Linux desktop round trip passed under Xvfb. The AppImage passed
  `make wayland-check` under Weston, including resize, encrypted save,
  rich paste and Markdown copy. We inspected tags, Settings, credits,
  history and the sync indicator with a simulated Plasma color palette.
  We did not run a full KDE Plasma session.
- The GTK portal opened the SSH key picker, handled Escape and returned a
  filename containing spaces, `+` and `#`. We exported a plaintext ZIP
  and imported it again through the portal. Go tests exercised missing
  portals, invalid selections and immediate replies.
- Windows x64 and both Mac architectures cross-compiled. Under Wine the
  Windows app passed the desktop SSH round trip and focused UI tests.
  We also exercised picker cancellation and folder selection there.
  We did not run the app on Windows or macOS hardware.
- Android debug and unsigned release builds passed. Debug lint reported
  12 warnings about API levels and layout tooling, with no errors.
  On an Android 9 emulator we inspected phone and tablet previews with
  test notes, including tags, checked tasks and progress rings.
  [Instrumentation](../packages/notebook/android_test.go) passed for
  narrow and wide history, read-only content, Markdown, images, offline
  restart, ZIP import and a checklist edit synced to desktop over SSH.
  We did not test a physical Android device.

## Git sync and manual ZIP transfers

On December 21, 2026 we tested the clients with Git as the only sync
service. We used disposable notebooks, SSH keys and repositories.

- `make test` and the race tests for desktop, mobile and notebook passed.
  Checks covered offline restart, Git over SSH, concurrent edits, note
  history and ZIP transfers with images. `go mod tidy -diff` was clean.
- We reopened an older notebook with a saved key and a configured
  destination folder. The folder stayed empty. Saving settings discarded
  the obsolete field and preserved the branch and Trash retention.
  For all three previous welcome notes, an untouched guide refreshed
  and a guide with personal edits kept the edits.
- The Linux desktop round trip passed under Xvfb. We opened a copy of
  an encrypted notebook with images. The AppImage passed the Wayland
  checks for setup, resize, encrypted save, rich paste and Markdown copy.
  Windows x64 and macOS x64 and arm64 cross-compiled on Linux. We did
  not run those builds on their target systems.
- We scanned the desktop binaries, Android bindings and both APKs.
  We found no obsolete sign-in or upload endpoints. The debug and
  unsigned release builds passed. Debug lint reported 10 warnings
  and no errors.
- The [Android round trip](../packages/notebook/android_test.go) passed
  on an Android 9 emulator. It covered local editing, offline restart,
  ZIP import, conflict previews and a checklist edit that synced back
  to the desktop over SSH. We did not test on a physical phone.

## ZIP import, Git frequency and Android controls

On December 21, 2026 we used disposable notebooks and test identities.

- `make test`, `make docs-check` and the desktop, notebook and mobile
  packages with `go test -tags ci -race -count=1` passed. The tests cover
  restart, Markdown paste, rendering, Git over SSH, conflicting edits,
  and the one-day Trash boundary. Retention defaults to 30 days.
  One day means a full 24 hours.
- [ZIP tests](../packages/notebook/import_test.go) covered encrypted
  storage, duplicate imports, collisions during Git image transfer,
  edits during import, malformed archives and rollback. We imported
  [the example](import.md#smallest-working-example), reopened it,
  checked repeat import and re-exported it. Desktop tests verified
  the copyable conversion prompt. We exercised the Linux file chooser.
- [Worker tests](../packages/notebook/jobs_test.go) used a virtual
  clock to count automatic runs during idle time, pauses, continuous
  editing, retries, manual sync and a save during transfer. The SSH
  round trip also ran with accelerated test timers.
- `xvfb-run -a make desktop-check` and `make wayland-check` passed.
  The latter exercised the AppImage under Weston, including resize,
  rich paste and Markdown copy. Windows x64 and both macOS architectures
  cross-compiled on Linux. We did not run those binaries natively.
- The Android debug and unsigned release APKs built. Debug lint found
  no errors and 11 warnings about API levels and layout tooling. The
  [Android SSH round trip](../packages/notebook/android_test.go) passed
  on a software Android 9 emulator. Instrumentation exercised ZIP import,
  the floating Select all command from a one-word paragraph, formatted
  and Markdown copy, and cutting a whole table. It verified image zoom,
  visible navigation, Back, cancel and confirmed image removal.
- We inspected synthetic Android previews of the image controls and
  conflict comparison. Tests checked stacked and side-by-side previews,
  one-at-a-time navigation, independent scroll positions, 200% text
  and the keep and cancel paths. These checks used a disposable profile.
  Physical phones, vendor customizations and modern gesture navigation
  remain unverified.

## Android editing and version history

On December 20–21, 2026, we used temporary notebooks, SSH identities and
repositories for the following checks.

- `make test` passed. The desktop, notebook and mobile packages also
  passed `go test -tags ci -race -count=1`. The tests cover undo across
  fields and modes, offline restart, encrypted checkpoints, retention,
  tamper rejection, archive, Trash and exports.
- The [Git tests](../packages/notebook/git_history_test.go) passed with
  Git over SSH. We restored a version whose image was absent from the
  live note, edited on a second device and resolved the conflict. Both
  devices agreed on the versions and a further sync made no commit.
  The LFS checks used a test endpoint.
- `xvfb-run -a make desktop-check` and `make wayland-check` passed. We
  checked the desktop controls and version preview at narrow and wide
  sizes. The Windows and both macOS builds cross-compiled on Linux.
  We did not run those builds on Windows or macOS.
- The Android debug and release APKs built. Debug lint finished with
  warnings. The [Android round trip](../packages/notebook/android_test.go)
  passed on Android 9 and 10 emulators. The phone received a desktop
  checklist, changed it, restored an earlier version, rejected a stale
  restore and synced the checked item back to the desktop.
- Instrumentation used a real window and input connection for checklist
  Enter, continued typing, table focus, long press and copying in both
  modes. Android 10 also checked the two native handle windows. We
  checked the full-screen viewer's aspect ratio, double-tap zoom, pan,
  recentering and the earlier immediate removal flow, since replaced
  by the confirmation above. We exercised the drawer, Back, mode switch,
  pin and undo controls on a disposable Android 9 profile.

To repeat the device checks, run `make android-check` with a dedicated
emulator selected through `ANDROID_SERIAL`. On Android 15 the emulator
stopped after both APKs installed. A second launch also stopped before
instrumentation. This leaves predictive Back, modern keyboard insets
and the Android 13+ input path unverified on a device. We did not use a
physical phone or a production repository.

## Live desktop resize

The second Linux recording showed all three headers shifting together
under a stationary title bar. The first test below checked dimensions
on Mesa, which can resize a detached drawing surface in time for paint.
Other drivers can display one frame at the previous height. See the
[driver notes][egl-resize] for an example of this behavior.

We repeated the drag in KWin 6.3.6 under Xvfb with software rendering.

- At 150% scale a test build delayed a detached resize until the next
  buffer swap. This reproduced the blank band and clipped headers. With
  the context kept current, all three headers stayed on the same pixel
  rows across 101 captures. This simulated the driver behavior. We did
  not test the original GPU.
- With the packaged executable at 2880 by 2160 and 172.5% scale, we
  tracked text relative to the window top in 63 bottom-right and 58
  top-left drag captures. None of the three headers moved vertically.
- The updated AppImage test failed on the previous executable and passed
  on the new package. The X11 desktop round trip passed as well.

KWin can report a rounded scale before the first frame and restore that
initial size during fast unlock. The notebook can therefore open smaller
than the target on a fractionally scaled display.

[egl-resize]: https://github.com/NVIDIA/egl-wayland2#readme

### Initial Weston measurements

During fast drags in the Linux recording, content shifted vertically
and the right edge got cut off. We reproduced this with the illustrated
welcome note in Weston under Xvfb. The old build sometimes submitted a
buffer sized for an earlier resize event. The first fix avoided binding
the graphics context during each intermediate resize event.

We used the same 1180 by 760 starting size, 120 pointer moves at roughly
20 ms intervals and software rendering. We compared attached buffers
with the latest requested content size. Counts below give mismatches
over total presentations during each drag.

| Corner | Previous build | New build |
| --- | ---: | ---: |
| Top left | 33 / 35 | 0 / 61 |
| Bottom right | 32 / 33 | 0 / 69 |

A separate 2880 by 2160 run at 2× scale had 0 mismatches in 22 frames.
The development binary built directly with Go still reproduced the
upstream Wayland issue. Use [desktop packaging](build.md#desktop-packaging)
for this check. These measurements cover one virtual desktop. Frame
timing varies with the compositor, hardware and note. We did not run
on the original KDE session.

[Layout tests](../cmd/dense-notes/resize_test.go) check the current pane
sizes with animations paused, divider drags, shrinking and re-expanding,
focus, selection and image reuse. The Go suite, vet, editor race tests,
Wayland AppImage check and X11 desktop round trip passed. The Windows
desktop round trip also passed under Wine. We cross-built the Intel and
Arm macOS binaries. Native Windows and macOS resizing remain unverified.

## Desktop startup size

[Startup tests](../cmd/dense-notes/startup_test.go) cover small, large and
ultrawide work areas, existing larger windows, fullscreen, an unavailable
monitor and moving to a smaller screen. We checked setup and unlock on
X11 and nested Weston. On a 1920 by 1080 desktop the notebook opened at
1536 by 908 pixels. On a 1280 by 720 desktop it opened at 1180 by 648.
At 2× scale on Weston, both the form and the notebook fit a logical
960 by 540 desktop. We did not test mixed monitors on physical hardware.

## Protected secrets and smaller builds

We compared the binaries in `out/` before these changes with new builds
from the same checkout. The release APK comparison uses two unsigned
dual-ABI builds from the same toolchain. Sizes are bytes on disk.

| Build | Before | After | Smaller |
| --- | ---: | ---: | ---: |
| Linux x86-64 | 32,679,320 | 29,784,568 | 8.9% |
| Linux x86-64 AppImage | 14,907,896 | 14,162,424 | 5.0% |
| Windows x64 | 33,206,784 | 30,304,768 | 8.7% |
| macOS Intel | 32,585,288 | 29,556,624 | 9.3% |
| macOS Arm | 30,734,002 | 27,768,306 | 9.6% |
| Android debug | 34,459,201 | 15,284,585 | 55.6% |
| Android release | 34,143,175 | 11,629,419 | 65.9% |

A separate stripped Linux rebuild of `a76c3b3` from a clean archive
was 32,655,352 bytes with Go 1.26.12. The new Linux executable was byte
identical on consecutive builds. Every packaged build inflates and
compares the original font bytes. Driver tests covered OpenGL and GLES
on Linux. We kept both SVG readers after finding decoding differences.
We retained standard cryptography and Git's SSH and object libraries.

We compared the runtime imports from `go list -deps` with cgo enabled
for each target and checked the Android tools separately. Excluding the
main module, Linux and Windows went from 49 to 45 modules, macOS from
48 to 44 and the Android Go core from 28 to 25. Four external modules
left go.mod. Browser-only transitive modules required by `go mod tidy`
do not appear in the native runtime graphs.

### Checks and limits

- `make test`, `go mod tidy -diff`, release metadata checks and race
  tests for the shared packages and the desktop editor passed. The Go
  notebook, credential and secret tests also passed with
  `GOEXPERIMENT=runtimesecret`.
- We tested nested formatting, structured logs, JSON and XML, revocation,
  cancellation, panic cleanup, cloning, racing borrows and shutdown.
  Linux smaps confirmed inaccessible idle pages, dump exclusion and
  fork protection. Under Wine, VirtualQuery confirmed idle and active
  permissions. See [memory limits](secrets.md#memory-protection-and-limits).
- An isolated GNOME Keyring accepted enrollment and opened the notebook
  on two subsequent launches without re-entry. The KDE service tests
  used private D-Bus fixtures. We did not repeat the earlier live
  KDE Wallet integration tests for this build.
- The native Wayland AppImage check passed setup, encrypted save, paste
  and copy. Linux and Windows under Wine passed the desktop SSH test.
  Shared tests covered offline restart, separate process locks, conflicts,
  encrypted images and ZIP export. We used temporary SSH identities
  and simulated LFS responses.
- We compared 209 paste samples against the old converter. Normalized
  results matched in 186. We reviewed differences in whitespace, inline
  punctuation, code, headings and table layout. Additional generated
  cases exposed regressions around links following literal exclamation
  marks, styled checkboxes, neighboring code and multiline table cells.
  New regression tests and Markdown fuzz runs passed.
- macOS cross-builds completed for both CPUs. We did not launch a Mac or
  run on native Windows. Windows lock contention and vault tests passed
  under Wine. We did not test a physical Android device.
- Android built debug, release, trial and instrumentation APKs. Lint
  completed without errors. Both native libraries retained 16 KiB load
  alignment. We verified test signatures. The debug APK in `out/` keeps
  its previous signing identity. A disposable release signer was used
  for the emulator upgrade test only.
- On an Android 10 x86-64 emulator we installed the compressed R8 build
  over an APK built from the previous sources with the same test signer.
  The existing encrypted notebook reopened using its Keystore key.
  Only the x86-64 native library was extracted, using 14,727,832 bytes
  in addition to the signed 11,638,974-byte APK.
- Android debug instrumentation passed the SSH round trip in 68 seconds.
  We streamed a temporary private key over adb stdin. The suite covered
  Autofill fields, Unicode, credential cleanup, Keystore recovery,
  headings and selections, Markdown, images, Mermaid and export.
  We did not run on Arm Android or with a third-party Autofill provider.

## KDE Wallet with separate services

We reproduced the repeated notebook prompt in build `6fe3bc0` with
KDE Wallet 6.32. On a private D-Bus session we started `ksecretd` with
the wallet locked and left `kwalletd6` available for activation. The
old client opened the notebook by password but saved no unlock record.

We used the same test notebook in the rebuilt client. One manual unlock
and KDE approval saved the key. The next two processes opened without
another notebook password. We also checked the following cases.

- On nested Weston we restarted twice and wrote a note after each
  launch. The wallet dialogs ran on a virtual X display.
- Setup worked with a new wallet, an open wallet and a locked wallet.
  We observed a failed handle after successful creation and checked
  that the retry obtained a working handle.
- Cancelling an unlock, entering an incorrect notebook password and
  then correcting it left the saved key and local record usable.
- After the wallet wrote to disk, we stopped both KDE services. Once
  KDE reopened its wallet, two launches reused the original record.
  Killing the service immediately after enrollment could lose a pending
  write. Keep the notebook password for recovery.
- KDE Wallet 6.13 and GNOME Keyring each passed two restarts on X11.
  We did not test the user's Plasma login or PAM configuration.

The [private bus tests][kwtests] cover the two service owners, activation
before the wallet process starts, cancellation, missing services and
competition with another keyring. These tests use synthetic keys.

We also declined enrollment and saw the warning above the editor.
The terminal printed a fixed message with no password or key. The UI
tests checked dismissal, editor layout and the message in Settings.
The Windows round trip passed under Wine. Both macOS architectures
cross-compiled. We did not exercise native Windows or macOS logins.

## Encrypted notebooks

Tests created new notebooks in absent and empty directories. A populated
directory missing its vault header refused setup and left its files alone.
A Git branch containing plaintext notes stopped sync before merging or
pushing. We also checked Git conflicts and the contents of the streamed
Markdown and image export.

We exchanged encrypted notebooks with build `ab4363a` in both directions.
The saved device key, original image bytes and CRLF text survived restart.
The tests used temporary directories, repositories and credentials.

On an Android 10 emulator we created a note in the previous encrypted
APK and installed the new build over it. The emulator exited during the
first verification run. After a full reboot with the same data, the
activity showed the saved note without displaying a password field.
We used a disposable Android Keystore and a debug signing key.

The Android smoke suite and Git over SSH round trip passed. Setup refused
a populated folder without a header. Adding a plaintext note to a valid
vault blocked opening it. Removing that file restored automatic unlock
with the original Keystore entry. APK signature and 16 KiB alignment
checks passed. Android lint reported nine existing warnings and no errors.

## KDE Wallet and automatic unlock

We ran the old and rebuilt `out/dense-notes` in isolated D-Bus sessions
with disposable KDE Wallet 5.103 and 6.13 daemons. The old build could
create a notebook but left no `device.unlock`. In the rebuilt app one
manual unlock enrolled that notebook. Two new processes then opened it
without another notebook password. We tested with KDE's Secret Service
interface both enabled and disabled.

- Under nested Weston the native Wayland client reopened twice and saved
  a new note after each restart. The wallet dialogs ran under Xvfb.
- We created a new wallet, restarted a wallet daemon and tried a launch
  without Plasma environment variables. A locked wallet could still ask
  for its own password. We did not test a real Plasma login or PAM setup.
- Cancelling, trying a wrong notebook password and then using the correct
  password left the original saved key usable. **Retry automatic unlock**
  reopened the wallet without asking for the notebook password.
- The rebuilt app reused a key saved by the previous build in a separate
  GNOME Keyring session. [Private bus tests][kwtests] cover missing,
  disabled and competing providers, locked items and failed writes.

Go tests, vet, race checks, X11 restart and the Wayland AppImage check
passed. The Windows desktop round trip passed under Wine. We built macOS
for Intel and Apple silicon without running a Mac or testing Keychain.

[kwtests]: ../packages/credentials/kwallet_linux_test.go

## Automatic unlock and editing

We used a private D-Bus session and a test Secret Service under Weston.
Setup enrolled the desktop without a preference change. Opening the app
again survived a brief service failure. A locked keyring blocked fallback.
After deleting or damaging a local record, entering the password restored
automatic unlock. A piped password left saved access alone.

On X11 we set up a fresh notebook with an isolated GNOME Keyring 48.
Two cold starts opened the welcome note without another password prompt.
Under Wine we stored, read, replaced and deleted a test credential.

We ran [the restart test][restart] as an unprivileged user with no
Secret Service. A private instance of systemd 257 served credentials
over its Unix socket with a disposable host key. Reopening worked offline.
Another Unix user and a different notebook ID could not use the credential.
Use `DENSE_TEST_SYSTEMD_CREDENTIALS=1` only with an isolated store.

[restart]: ../packages/notebook/desktop_linux_test.go

On X11 we dragged images by the middle and corners, zoomed with Ctrl and
the wheel, then used Delete and Undo. In the desktop test driver we ran
ten Enter and Backspace pairs above a 3200 by 1200 PNG. The number of
preview reloads fell from 20 to zero. Across three runs, median time fell
from 4.49 seconds to 95 milliseconds with synchronous preview loading.
These measurements cover the test driver. Real window timings vary.
The [regression tests][pictures] check reuse, duplicate links, changed
notes during a drag and Windows line endings.

[pictures]: ../cmd/dense-notes/image_drag_test.go

On Wayland we selected styled text across paragraphs, copied HTML,
deleted the selection and undid the edit. Markdown copy kept the exact
source. Native clipboard tests covered X11, Weston and Windows under
Wine. We opened the Mermaid viewer on X11 and copied a diagram using
both the button and Ctrl+C. The PNGs matched. We pasted into LibreOffice
Writer, saved a DOCX and reopened it. It contained one graphic with all
1158 by 240 pixels matching the original rendering.

The AppImage initially lost plain Markdown on Wayland when checking
for HTML took keyboard focus. The [Wayland test][wayland] now pastes
a diagram, replaces the clipboard and copies the source back. It passed
after the editor started reading the plain text first. We also checked
the formatted PNG against the X11 rendering, reopened the AppImage with
GNOME Keyring and made a new offline edit.

[wayland]: ../packaging/check-wayland.sh

We checked offline sync setup and Settings at 820 by 512 pixels. We
resized the two-line note rows, checked progress rings and tested long
tags with two-digit overflow counts. The packaged AppImage passed the
native Wayland checks. Linux and Windows under Wine synced over test SSH.
We cross-compiled both macOS architectures. We did not test native
Windows, macOS or Microsoft Word.

The Android 10 emulator caught two errors. Long press read the wrong
text to find word boundaries, and image accessibility controls used
invalid action IDs. After both fixes, instrumentation passed selection,
image gestures, diagram copy, compact rows, Keystore restart, export
and a two-way Git exchange over SSH with a desktop peer.
APK signature and 16 KiB alignment checks passed. Lint reported nine
existing warnings and no errors. We did not use a physical phone or
live GitHub LFS credentials.

We ran the Go suite, vet and race checks. Each of the ten patches passed
focused Go tests. The Android and test sources compiled at each Kotlin
change using the final Go bindings. We replayed the patches on a clean
archive of `8f10e69` and compared all 256 files with the working tree.

## Combined editor workflow

A [desktop test](../cmd/dense-notes/welcome_test.go) edits the actual
welcome note. It changes a heading, continues a checked item, types bold
and italic text, then starts a TypeScript block above a table. The first
run exposed an error where the new block used the Python example's closing
line and took the table and diagram with it.

The corrected test run preserved both. We inserted a row, typed bold text
in the new cell and simulated a native Wayland drop with stale coordinates.
The image appeared after the table. We reopened the encrypted notebook
and verified the original file in the exported ZIP.

Go tests, vet, race checks and the AppImage check passed. Linux and Wine
passed the packaged SSH tests. Both macOS builds cross-compiled. We ran
the editor on X11 and the native Wayland file checks under Weston.

Each of the seven patches passed focused Go tests. The Kotlin app and
test sources compiled at every step that changed them, using the final
Go bindings. We replayed the patches on a clean archive of `e9b2677`.
The 230 files matched the working tree byte for byte, including the PNG.
The reconstructed tree passed the Go suite, vet and internal link checks.

Android 9 and 10 instrumentation covered typing, both editor modes,
previews, plaintext export and two-way SSH. APK signing and alignment
checks passed. Lint reported nine warnings and no errors.

We did not test on physical phones, native Windows or macOS, or with
a live GitHub LFS account.

## Wayland image drops

We used a GTK file drag source and a native Wayland window under Weston.
Moving the pointer over the sidebar before dragging a file to the editor
reproduced the failure. A Wayland trace confirmed the file arrived with
the wrong position in the callback.

Nine file-drop checks passed after the fix. They included a focused
paragraph, source mode, a 125% scale, multiple files, names with spaces
and Unicode, Settings and an empty selection. We reopened encrypted
notebooks and compared original bytes. A source offering only raw PNG
data never reached GLFW's file callback. The [regression tests][drops]
also check X11 hit testing and modal dialogs.

[drops]: ../cmd/dense-notes/images_test.go

## Welcome note

[Guide tests](../packages/notebook/welcome_test.go) checked the sample
blocks, diagram rendering, encrypted files, plaintext ZIP contents and
first sync over SSH. We reopened both earlier templates with saved unlock,
kept edits, pins and deletions, and left a different image at the same
path untouched. The upgrade converged without an extra Git commit.
We also opened the sample on desktop and checked the Android image and
diagram previews.

## Scrolling across tables

[Desktop scroll tests](../cmd/dense-notes/scroll_test.go) reproduced
the stuck page over six combinations of table width and pointer position.
They now pass over rendered cells and the active field. We checked
diagonal scrolling and tapping cells with the desktop test driver.
We also scrolled across the sample table in an X11 window.

## Code blocks on Enter

[Shared tests](../packages/markdown/editing_test.go) cover backticks,
tildes, language names, longer fences, lists, quotes, indentation, CRLF
and existing closing lines. We tested adding a fence above an existing
diagram and between examples. Desktop and Android tests checked literal
code, the caret position and surrounding paragraphs in both modes.

## Changing heading levels

[Heading tests](../cmd/dense-notes/heading_test.go) cover levels one
through six, changing the prefix before Space, a seventh hash, undo,
redo and navigation. We also checked formatted Unicode titles, pasted
hashes, selections, source mode and Enter with a following paragraph.
Android tests cover an input method sending several hashes together.
The original level stays in effect until Space replaces the marker.

## Completed tasks

Desktop tests checked the current rendered label and the focused text
field after a click, undo and redo. Clearing the checkbox preserved
explicit strikethrough, bold, italics and inline code. Enter started a
new unchecked task without the line through its text. On X11 we also
checked a completed task with a bold word beside an unchecked item.

## Bold and italic typing

Tests cover typing `*word*` to save `**word**`, typing `_word_` for italics,
explicit double and triple asterisks, Unicode offsets, inline code, escapes,
links, asterisks typed in either order and pasting existing Markdown.
Desktop checks include undo, redo, Enter, source mode and table cells.

## Three-device sync and editor review

- The [SSH tests](../packages/notebook/git_convergence_test.go) had three
  offline clients choose three different versions. Reconnecting produced
  one comparison with three choices. A fourth version that everyone rejected
  stayed in Trash. Further syncs made no extra commits. Matching edits
  appeared once, continued edits replaced their earlier drafts and all
  three distinct picture edits survived.
- When an edit raced a move to Trash, both upload orders preserved the
  retention date and offered the comparison from either version. Choosing
  the trashed copy restored it on the other device.
- The [image tests](../packages/notebook/git_images_test.go) reproduced
  an offline client missing a removal and undo. Both ordinary Git and a
  simulated LFS store accepted fresh encryption of the original picture
  and rejected a replacement, including after loss of the local file.
- [Desktop tests](../cmd/dense-notes/enter_test.go) covered arrow keys
  between headings, checklists and styled lines. We checked Home and End
  inside a wrapped heading. Backspace and Delete rejoined split styled
  words with the original caret and Markdown. Inline tests also exercised
  nested selections, Unicode and text after the join.
- Go tests, vet, race checks and the Wayland AppImage check passed.
  X11 and Wine passed the packaged SSH test. The credential store tests
  passed with an isolated GNOME Keyring and under Wine. We stopped the
  Linux process, reopened the app and wrote another encrypted note
  without entering the password. Both macOS targets cross-compiled.
- On Android 9, tapping the end of `First` after adding a paragraph
  placed the caret at offset 11 in the previous build. The rebuilt APK
  placed it at 5 and passed the Enter and SSH checks. We tested restoring
  the image picker's saved position and rejecting stale revisions. We
  did not force process death with the system picker open. Signature and
  alignment checks passed. Lint reported nine warnings and no errors.
- We replayed 13 patches from a clean archive of the starting commit.
  The Go packages and tests compiled at every step. The final tree matched
  the working files byte for byte and passed the full Go tests, vet and
  internal link checks. We did not run the Git staging or commit loop.

## Follow-up review

We reproduced these edge cases and added regression tests.

- [Sync retries](../packages/notebook/git_convergence_test.go) used
  disposable SSH repositories. We interrupted local bookkeeping after
  the server accepted a push. After restart and another device's push,
  the original client kept its newer edit and permanent deletion.
  A rejected push and an unrelated pending marker also preserved edits.
- Two clients made different selections for the same conflict offline.
  The choices appeared together once. Repeating the merge preserved
  the result and left jointly rejected copies in Trash. An archived
  version kept its archive flag. A fresh device respected changes to
  the welcome note, including deletion.
- A stale editor could previously overwrite a note with an identical
  timestamp. We checked stale saves and permanent deletion, including
  the desktop editor and list refresh. An invalid UTF-8 edit left the
  previous file readable. Windows line endings survived sync and restart
  without extra commits. The desktop editor handled End and repeated
  Enter without splitting a CRLF pair.
- [Image insertion](../packages/markdown/images_test.go) preserved grids,
  code and Mermaid blocks, even with a missing closing fence. Adjacent
  text and task labels left standalone pictures visible. Extra checks
  covered 50,000 generated image positions and 549,366 formatting fuzz
  cases. An export that outlived the open editor still included the
  original image bytes.
- After a saved-key restart we exported 16 notes, including archived
  and trashed notes. Each held a CRLF table, Mermaid source and a
  generated picture. The ZIP received 50,377,948 bytes in 1,555 writes
  of at most 32 KiB. We checked every entry and compared all 16 original
  image hashes. The tables and diagrams retained their line endings.
- We reopened an encrypted notebook on X11 after terminating the process.
  GNOME Keyring restored access without typing the password. The test
  home contained no literal copy of the fixture password, title or body.
  The Wayland AppImage check and the Linux and Wine desktop SSH checks
  passed again. Intel and Apple silicon builds cross-compiled.
- The rebuilt Android 9 emulator suite passed the SSH round trip, saved
  unlock and fallback, stale drafts with matching timestamps, Windows
  line breaks on paste and Enter, a checklist before a table, picture
  zoom and ZIP metadata. Lint reported nine warnings and no errors.
- The combined Go tests, race detector, vet, release metadata check and
  documentation checks passed. We also tested a clean source tree
  reconstructed from all seven proposed patches.

## Inline editing, Enter and window resizing

The [writing guide](writing.md) describes the two toolbar actions and
the Markdown syntax for other formatting. The combined build passed the
Go suite, vet, race checks and the Linux X11 and Wayland tests.

- Tests covered closing a marker while typing, editing inside the styled
  word, selection across styles, replacing a whole note, paste, undo,
  headings, task labels, cells, source mode and unfinished code fences.
  An extra 240,000 randomized alignment and replacement cases exercised
  Unicode, mixed formatting, escapes and code. A separate ten-second
  fuzz run completed 92,031 cases without a failure.
- We reproduced repeated Enter leaving the cursor at the same height
  while adding newlines to the file. Regression tests now check both the
  saved text and the cursor position before existing paragraphs, lists,
  headings and tables. We clicked a middle blank line, typed there and
  checked the text on either side. On X11 we inserted three lines
  between styled paragraphs and compared the result with source mode.
- Android 9 instrumentation checked the first blank line and repeated
  Enter before existing content, splitting a line or styled word, a
  table boundary, heading syntax and Enter after keyboard composition.
- We tested scrolling and typing on short and tall windows in both
  modes. Clicking below the last line moved the cursor without adding
  content. X11 and native Wayland left about 104 pixels below the last
  line while typing in the larger window.
- With 100 notes, a one-pixel resize in the software layout benchmark
  went from 3.54 ms and 1,279,808 allocated bytes to 0.39 ms and
  15,423 bytes. In a separate 75-step drag in Weston under Xvfb with
  software rendering, the Wayland client submitted 30 frames during the
  drag, up from 4. The longest interval fell from 459 ms to 64 ms. The
  final layout matched. Results will vary by compositor and hardware.

To repeat the layout measurement, run the desktop benchmark.

```sh
go test -run '^$' -bench '^BenchmarkWindowResize$' -benchmem ./cmd/dense-notes
```

## Cross-device workflows

The [workflow tests](../packages/notebook/workflow_test.go) restart an
offline device using its saved key. Two clients edit a shared note with
different images and Mermaid source, then sync over SSH. They resolve
the conflict, restart and export the notebook. The ZIP contains both
the chosen and trashed versions with their formatting, image widths
and byte-identical originals. Another test edits
a linked copy during resolution and checks both orders of pushing to Git.

Desktop tests also switch between the table, diagram viewer and Markdown
source, use the note actions and resize an image after editing an earlier
paragraph. The mobile tests verify the same caret mapping across emoji
and reversed selections.

## Automatic unlock

We tested [device unlock](sync.md#automatic-unlock) with throwaway keys,
temporary notebooks and disposable operating system credential stores.

- Tests covered repeated restarts, a stored key for the wrong notebook,
  a damaged unlock record, a failed disk write and a locked keyring.
  Forgetting the key left the current session usable. The next manual
  unlock created a different key. The Go tests, vet and race checks passed.
- A remembered client automatically exchanged notes with a separately
  salted Git branch it had never seen. We checked that neither the Git
  tree nor the plaintext ZIP contained the local unlock record.
- On X11 we set a password, closed the app and reopened without a prompt
  using GNOME Keyring in a private D-Bus session. We tested forgetting,
  wrong-password retry, another automatic restart, explicit pipe input
  and fallback when Secret Service was unavailable. The Linux desktop
  SSH check and Wayland AppImage check passed.
- Windows credential creation, replacement, retrieval and deletion passed
  under Wine. Both macOS architectures cross-compiled. Native Windows
  and macOS keychain behavior still needs verification.
- Android 9 instrumentation verified a non-exportable Keystore key, cold
  reopen, a corrupted record, cleanup after a simulated write failure,
  another manual unlock and removal of the saved data and key alias.
  The same run passed desktop-to-Android SSH sync. We also set up the
  installed app through its launcher, force-stopped it and launched it
  again. A new process opened the note list without password entry.

To exercise the real desktop store, use a disposable login session with
an unlocked credential store and run the following. The ordinary suite
uses an in-memory substitute.

```sh
DENSE_TEST_CREDENTIALS=1 go test -count=1 ./packages/credentials
```

## Pictures, Git LFS and Mermaid diagrams

We used synthetic pictures, sample diagrams and disposable repositories.
See [pictures](writing.md#add-and-view-pictures),
[diagrams](writing.md#draw-a-mermaid-diagram) and
[GitHub storage](sync.md#images-on-github).

- Go tests covered six raster formats, dimensions and file size limits,
  path validation, authenticated storage, offline reopen and corruption.
  Plaintext exports contained original images and editable diagrams.
  Repeated references produced one file per image.
- Two clients synced via loopback SSH using encrypted Git blobs, simulated
  LFS objects and fallback on an unavailable LFS upload. Resizing changed
  only one note. Both images survived a conflict and its resolution.
  A corrupt download stopped the merge. Retrying interrupted transfers
  reused completed uploads and downloads in the same session.
- Separate tests used real local SSH authentication and a simulated HTTPS
  service for GitHub discovery, batch requests, upload, verification,
  download, header isolation and redirect refusal. No real repository,
  credentials or paid storage were used.
- Native preview checks exercised flowcharts, sequence, class, state and
  pie diagrams and mind maps. They checked visible output, malformed input,
  oversized diagrams and keeping source text out of error messages.
- Linux X11 tests covered a real file drop, the picker, resizing, zoom,
  panning and editing a diagram. After restart, a ZIP with six notes
  contained the three original PNGs byte for byte and Mermaid source.
  Wayland checks covered startup and paste. Windows x64 under Wine
  passed the SSH round trip. Both macOS slices cross-compiled.
- Android 9 instrumentation exercised image import, relative width,
  zoom, pan, reset, export and diagram viewing and editing. APK signature
  and alignment checks passed. Lint reported nine warnings and no errors.

Live GitHub LFS, a cross-app drop on Android, physical touchscreens and
native execution on Windows and macOS remain unverified.

## Formatting, checklists and table cells

See [Writing notes](writing.md#edit-formatted-text) for the controls.

- We tested selection and caret positions, Enter on a checked item,
  splitting a task, leaving a list, nested lists and fenced code. Table
  tests covered empty cells, pasted HTML, escaped pipes, links, alignment,
  short rows and preservation of Markdown outside the edited table.
- In an additional run, 11,826 combinations of Android toolbar actions
  and selection endpoints produced valid ranges, including emoji. We
  tried 1,000 cell, row and column changes and parsed the resulting
  grids again as GitHub Flavored Markdown.
- A mobile binding test edited a pasted table and checklist, then saved
  and reopened the encrypted notebook. The exported Markdown still
  matched the edits. The formatting and table fuzz tests also passed.
- On Linux, X11 checks covered a live checkbox, a new unchecked item
  after a completed task and editing a cell without leaving the table.
  We checked the controls at 1180 × 760 and 808 × 510, including
  scrolling to a new column and moving back with Shift+Tab.
- Android 9 instrumentation exercised Enter on a checked task, the soft
  keyboard on an empty item, bold text and direct cell edits. We added
  and removed rows and columns, used Next in the last cell and typed a
  paragraph after leaving the table.

## Streaming plaintext export

We tested the [one-time export](sync.md#export-all-notes-as-plaintext)
with temporary notebooks and synthetic data.

- The shared tests covered duplicate titles, archived and trashed notes,
  edits during export and metadata for unresolved conflicts. We compared
  each exported file with the original. Simulating a full destination
  stopped the writer during the first large note. Retrying
  succeeded. The mobile binding forwarded write errors and progress.
- With sixteen 4 MiB bodies, the destination had received 27,873,280 bytes
  halfway through and 55,780,288 bytes at completion. We read all entries
  back and checked their CRCs. Go allocated 886,104 bytes during export
  in this run, excluding the already open notebook. Memory use also
  depends on the number of entries and the size of their metadata.
- On Linux we exercised the folder picker and progress display with 101
  notes. The desktop tests also checked file permissions and protection
  against overwriting or exporting into the encrypted notes folder.
  Closing mid-export warned us and let the write finish.
- On Android 9, instrumentation verified progress, ZIP contents and
  propagation of a closed output stream error. It used a local stream.

## Password encryption and conflict resolution

We used temporary notebooks, loopback SSH repositories and test keys. See
[password setup](sync.md#protect-your-notes) and the
[storage design](implementation.md#from-edit-to-disk).

- Go tests, vet and race checks passed. Tests covered offline restart,
  wrong passwords with and without notes, exact spaces and Unicode,
  modified or renamed ciphertext and rejection of plaintext during setup
  and restart.
- Two independent clients running their automatic workers synced without
  manual requests. Changing one note produced one changed Git path.
  Tests verified unchanged blob reuse, wrong-password rejection, encrypted
  object caching and rejection of plaintext notes on the branch.
- A conflict survived restart and appeared on both devices. Selecting the
  other device's version synced that choice, left the other version in
  Trash and produced no further commits on repeated sync. We also tested
  keeping all versions and rejecting a stale comparison.
- The desktop UI tests covered paste, confirmation and the version picker.
  X11 checks included wrong-password retry and three versions. The Linux
  AppImage under Weston completed setup, rich HTML paste and encrypted
  save. The packaged Linux client and a Windows x64 build under Wine
  passed the SSH round trip. Both macOS architectures cross-compiled.
- The Android debug and instrumentation APKs built. Signature and 16 KiB
  alignment checks passed. Lint reported nine warnings and no errors.
  An Android 9 x86-64 emulator passed the desktop-to-Android SSH round
  trip, simulated Autofill, encrypted restart, wrong-password handling,
  conflict selection, Markdown paste and rendering.
  The Android 15 emulator stopped during its first boot.

Native Windows and macOS, physical Android devices and third-party
password managers were not tested. These functional checks do not
constitute an independent security audit.

## Version tag builds

For the [release workflow](releases.md), run the following from the
repository root. The metadata check uses temporary copies. Native CI
runs it once during validation.

```sh
bash packaging/check-release.sh
shellcheck packaging/*release.sh
go run github.com/rhysd/actionlint/cmd/actionlint@v1.7.9
make test
make docs-check
```

We tested a disposable checkout with tag `v1.2.3-rc.4` and run number 95.
The embedded notice and Android version name used `1.2.3-rc.4`. The Mac
short version was `1.2.3`. Both package build numbers were 97.

- Both Linux AppImages extracted to the original executable. Both passed
  the desktop Git over SSH round trip under Xvfb, including the offline
  edit. The ARM64 run used QEMU and software GL.
- We cross-built the Windows executable with MinGW-w64. PowerShell
  compressed and extracted the ZIP, then verified the hashes of the
  executable and all notices. The extracted program passed the same
  Git over SSH test under Wine.
- We cross-built the Intel and Apple silicon Mac slices on Linux. We
  verified both architectures, ad hoc signatures, resource hashes, ZIP
  contents, minimum OS version and executable permissions.
- Both Android signing paths built non-debuggable APKs with ARM64 and
  x86-64 code. Signature and alignment checks passed with disposable
  keys. Both APKs installed side by side on an Android 9 x86-64 emulator.
  We verified each version name and launched each main activity. Every
  partial combination of credentials and an invalid password stopped
  the build.
- A local stand-in for GitHub CLI checked the publication commands for
  stable and prerelease tags with and without the `v` prefix. We verified
  five asset names and checksums, the prerelease flag and the Android test
  warning. The `v1.2.3-rc.4` check used all five built packages. A changed
  tag and each missing or empty asset prevented publication.

No tag or release was published. GitHub-hosted jobs, native Windows and
macOS execution, Apple packaging tools and physical ARM64 devices remain
untested here.

## Formatted editing and desktop integration update

We rebuilt the four targets on Linux. The earlier results below describe
the initial fork. The following checks cover the revised clients.

| Target | Checks performed |
| --- | --- |
| Linux x86-64 | X11, nested Wayland, raw binary, installation and AppImage |
| Windows x64 | GUI, rich clipboard paste, settings and Git under Wine |
| macOS | Intel and Apple silicon executable and ad hoc bundle validation |
| Android 9 | APK on an x86-64 emulator, native views and Git round trip |

- Go tests, race detection and vet passed. The editing tests cover cursor
  offsets in wrapped text and tables, source switching, tasks, undo, tag
  editing and reuse of formatted blocks across resize and typing. We
  checked a 30-day default, the former 10-day minimum, Trash migration,
  deletion after expiry and an edit concurrent with deletion.
- The SSH tests exercised first-use trust, established keys, explicit
  trust files, changed and revoked keys and failed writes to the local
  trust record.
- On Linux we opened the AppImage with FUSE and with extraction. Weston
  received the expected app ID. The portable launcher and bundled desktop
  entry passed validation. The editor kept the task state, table cells
  and emphasis of a styled HTML paste and removed presentation markup.
  The settings panel fit without scrolling at a height of 575 pixels.
  We exercised repeated resizes under Xvfb. No frame times were measured.
- The packaged Linux and Windows clients pulled a remote note and pushed
  an offline draft to a temporary SSH repository. The Windows test used
  Wine. Both Mac slices passed the code-page, property list and resource
  seal checks. The native Windows and macOS CI jobs remain unexecuted.
- The Android test edited a formatted heading containing multibyte text,
  checked a task after the text changed length, edited a table, switched
  modes and restored a caret. A desktop task made the return trip through
  Android and Git. Manual checks included the tag dialog, settings and
  task state after a forced restart. We fixed tag submission from a physical
  keyboard and confirmed that Enter wrote the renamed tag to disk.
  APK signing and alignment passed.
  Lint found seven warnings and no errors.
- The APK included ARM64 code but this run exercised only x86-64.
  The Mac bundle was ad hoc signed, the Windows build was unsigned and
  the APK used a debug key.
  The ARM64 Linux runtime checksum was verified without running that build.

We verified every file in the updated source archive against the checkout.
We extracted it to a new directory and ran the Go tests, vet and Linux
build there. The native workflow passed actionlint. No builds were
published to a remote repository.

## Initial results on 20 December 2026

We built the four clients on Linux x86-64. The following results cover
the application at `53522ac`. See the [documentation checks](#markdown).

| Target | Verified here | Still unverified |
| --- | --- | --- |
| Linux x86-64 | Native GUI, editing and Git under Xvfb | Wayland paste |
| Windows x64 | Windows executable and clipboard under Wine | Native Windows |
| macOS Intel and ARM | Universal bundle and file integrity | Launch on a Mac |
| Android 9 and 15 | APK on x86-64 emulators, Git and offline use | ARM device |

### Desktop

- Linux passed the packaged application Git test.
  We also checked HTML paste, undo, tags, search, keyboard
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
  rendered a pasted HTML table, clicked a checkbox and checked that
  saved edits survived reopening.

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
Git exclusions. CI runs the same check. Reflow prose at spaces and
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

### Go and Git

Install Git for the disposable remote. The tests use local SSH
repositories and simulate GitHub LFS responses over HTTPS.

```sh
make test
go test -count=1 -race ./packages/... ./cmd/dense-notes
go test -count=1 -v -run TestAutomaticEncryptedGitSync ./packages/notebook
```

The general Go test run skips the two packaged client tests unless the
corresponding environment variables are set. Run them separately.

### Desktop application

On a Linux desktop use `make desktop-check`. On headless Linux install
Xvfb and run the following.

```sh
xvfb-run -a make desktop-check
```

For an isolated Wayland check, install the [AppImage tools][appimage]
and the following extra packages on Debian or Ubuntu.

```sh
sudo apt-get install -y weston xvfb xdotool wl-clipboard dbus-daemon
make wayland-check
```

The [smoke test](../packaging/check-wayland.sh) uses Weston inside Xvfb
with a temporary notebook, clipboard and desktop session. It runs the
AppImage on the Wayland socket, verifies its identity, resizes the
welcome note and checks the Markdown produced by a rich HTML paste.
At 1× scale the [trace check](../packaging/testdata/wayland-resize.awk)
follows the app ID to the window's content surface. It compares buffers
on that surface with its opaque region and requires three distinct sizes
during the drag. Frame shadows and cursors have their own surfaces.
The script also compiles a [probe](../packaging/testdata/wayland-egl.c) in a
private directory. This forwards GLFW's calls to the system Wayland
library and checks for a current EGL draw surface during each resize.
Only the test process loads the probe. It is absent from the AppImage.

[appimage]: build.md#build-a-linux-appimage

For macOS, build the bundle and point the test at its executable.

```sh
make macos
export DENSE_TEST_DESKTOP="$PWD/out/Dense Notes.app/Contents/MacOS/dense-notes"
go test -count=1 -v -run TestDesktopRoundTrip ./packages/notebook
```

Some Mac runners lack the accelerated OpenGL format that GLFW requests.
The Mac job builds and verifies the signed bundle, then runs the same
SSH test with Fyne's in-memory driver. The [test entry point][headless]
runs the normal app startup and stays alive until the parent test exits.
This checks sync and encrypted storage. Use the bundle command above
to test native window creation on a Mac with a display.

```sh
go test -c -tags ci -o out/dense-notes-headless ./cmd/dense-notes
DENSE_TEST_DESKTOP="$PWD/out/dense-notes-headless" \
  go test -count=1 -v -run '^TestDesktopRoundTrip$' ./packages/notebook
```

[headless]: ../cmd/dense-notes/headless_test.go

On Windows, build the executable first, then run this in PowerShell.

```powershell
$env:DENSE_TEST_DESKTOP = (Resolve-Path out/dense-notes.exe).Path
go test -count=1 -v -run TestDesktopRoundTrip ./packages/notebook
```

The test launches the desktop process with a temporary home and supplies
a fixture password through a pipe. It checks that the client pulls another
device's note and pushes a local draft over SSH.

### Android application

Connect a dedicated emulator. If several devices are attached, select
the test emulator with `ANDROID_SERIAL`.

```sh
adb devices
make android-check
```

This builds and installs the debug and instrumentation APKs. The test
uses `adb reverse` to reach the disposable SSH repository.

With both APKs installed, rerun just the
[cursor movement checks](#android-cursor-movement) with this command.

```sh
adb shell am instrument -w -e focus scroll \
  app.densenotes.test/app.densenotes.SmokeTest
```

### Native CI

The [workflow](../.github/workflows/native.yml) runs `make ci-validate`
once for Markdown, release metadata and Go module consistency. It then
starts the affected platforms in parallel. A new build cancels an older
build for the same platform and Git ref.

The [selection script](../packaging/ci-targets.sh) checks the whole push
or pull request. Edits confined to `docs/`, `README.md` or `AGENTS.md`
need only validation. Changes under `cmd/dense-notes/` need the desktops
and changes under `packages/mobile/android/` need Android. Other paths,
including the shared Go code and embedded welcome note, require both.
Missing history and manual runs select all platforms. To repeat all
checks, use **Actions → Native clients → Run workflow** on the branch.

Use the matching target on each system to reproduce the build.

| Runner | Command | Integration checks |
| --- | --- | --- |
| Ubuntu | `make -j2 ci-linux` | Install, AppImage, Weston and SSH |
| Windows | `make -j2 ci-windows` | Packaged EXE with Mesa and SSH |
| macOS | `make -j2 ci-macos` | Ad hoc signature and headless SSH |
| Android | `make ci-android` | Build both APKs and run lint |

Desktop jobs overlap Go tests with packaging. Tests use Fyne's in-memory
driver and run on every selected platform, even on a cache hit. Each
package still builds the native window driver. Windows and macOS reuse
the test executables from `out/ci-tests/` for the SSH check.

Android runs `make android-test` on the API 35 emulator after the build.
Locally, `make android-check` builds and tests in one command. Native CI
and the [release workflow][release] use the same [Android setup][setup]
for Java 21, command-line tools, platform tools, API 36, build tools
and the NDK. Check those paths first if SDK setup fails.

#### Build caches

The [Go setup](../.github/actions/setup-go/action.yml) caches modules and
compiled packages by platform, Go version and module files. Validation,
Linux desktop and Android use separate keys. The Android job can reuse
`notebook.aar` only for an exact match of the Go version, source, embedded
files, build recipe and Android setup. CI saves it after a successful
build and lint check, before the emulator starts. A failed device test
still fails the job. Releases rebuild the library after version stamping.

The Gradle action validates the wrapper and caches its distribution,
dependencies, transforms and local build cache. Only the default branch
writes that cache. Releases restore it before stamping the Gradle file.
A change to the build files or wrapper can require fresh downloads.
Emulator data, signing keys and APKs stay out of the caches.

If a cache is damaged, delete the affected entry under **Actions →
Caches** and rerun the job on the default branch to populate it again.

[release]: ../.github/workflows/release.yml
[setup]: ../.github/actions/setup-android/action.yml
