# How Dense Notes works

Dense Notes saves Markdown on the device. Two independent workers can copy
that data elsewhere. Git is the only source of incoming changes. The Drive
worker can only write backups. Both workers can stay off indefinitely.

See [Writing notes](writing.md) for the editor, [Sync and recovery](sync.md)
for setup and [Verification](verification.md) for the checks and results.

## Origin of the fork

On 20 December 2026 we based Dense Notes 0.1.0 on [Standard Notes][source].
These revisions identify the source trees used for the initial work.

| Source | Git revision |
| --- | --- |
| Upstream Standard Notes | `9cd8ddcf6aca08cca504310ad3b3aa144dc93079` |
| Local `dense-notes-native` branch | `53522ac` |
| Initial import on `main` | `327cfd0` |

The local fork commit has the upstream commit as its parent. We verified
that 47 SVG icons, both Gradle launch scripts and the wrapper JAR match the
upstream files byte for byte. We adapted the Android project, manifest and
sharing workflow, converted icons for Android and added Dense Notes artwork.

We replaced the web and mobile runtimes, account and subscription flows,
storage and service integrations. The clients need no application server,
local listener, HTTP sync API or Standard Notes account. They contain no
Electron, React Native, WebView or JavaScript runtime. The supported systems
are Linux, Windows, macOS and Android. The project has no iOS target.

[Source and build instructions](build.md) cover the native toolchains.
[NOTICE](../NOTICE) records the changes and attribution. We retained
the upstream [AGPL text](../LICENSE) and collected the
[third-party notices](../licenses/THIRD-PARTY.txt). Both clients use the
same [embedded credits](../notices.go) in **Settings → Credits and license**.
The Free Software Foundation holds the copyright on the license document.
Standard Notes and Dense Notes contributors receive credit for their
respective work.

## Clients and shared code

| Location | Responsibility |
| --- | --- |
| [Desktop](../cmd/dense-notes/) | Go and Fyne windows, editor and preview |
| [Clipboard](../packages/clipboard/) | Native HTML clipboard formats |
| [Icons](../packages/icons/) | Embedded artwork and desktop resources |
| [Markdown](../packages/markdown/) | Parsing, task edits and HTML conversion |
| [Notebook](../packages/notebook/) | Local files, search, Git and ZIP jobs |
| [Mobile bindings](../packages/mobile/mobile.go) | Go API for Android |
| [Android](../packages/mobile/android/) | Kotlin views and device services |
| [Packaging](../packaging/) | macOS bundle metadata and application icon |

The desktop client follows the three-pane workflow. It supports resizable
panes, keyboard shortcuts, context menus and a split live preview. It keeps
the current selection and undo history when unrelated notes change. If a
disk write fails, the editor keeps the draft and retries before closing or
switching notes. A file lock prevents two desktop windows from writing to
the same notebook.

Android uses one native screen at a time. The Gradle project links a Go
library built by [gomobile][mobile]. The generated bindings pass notes,
settings, status and parsed blocks between Go and Kotlin. The platform
handles the keyboard, share sheet, key picker and backup document. Edits
wait 250 milliseconds after typing before saving. The editor also flushes
pending changes on pause and before leaving the note.

## From paste to preview

1. Linux requests HTML through `wl-paste` or `xclip`. Windows reads CF_HTML
   and macOS reads the AppKit pasteboard. Android accepts clipboard text
   and shared text or HTML.
2. [Paste conversion](../packages/markdown/paste.go) preserves plain
   Markdown when a rich copy just adds styling. For structured HTML, it
   strips scripts, style rules, classes, fonts and unsafe destinations.
   It converts lists, tables, checkboxes and inline structure to Markdown.
3. [The parser](../packages/markdown/markdown.go) uses Goldmark with GitHub
   Flavored Markdown and footnotes. It emits blocks and styled text runs
   for native widgets. The preview never interprets HTML as executable
   content. Image descriptions link out without fetching remote images.
4. A task carries the byte offset of its marker in the original Markdown.
   A click toggles just that marker and saves the note. This preserves
   surrounding text, including non-ASCII characters and code examples.

## From edit to disk

[The notebook](../packages/notebook/book.go) loads regular UTF-8 files
from `notes/` and indexes notes by UUID. A new notebook starts with the
[welcome note](../packages/notebook/welcome.md). It has a fixed ID and
timestamps so clients with the same guide can recognize it on first sync.

The file name must match the ID in its header. The header contains one
JSON object between two lines of three dashes. It holds the title, tags,
creation and update times, and pinned, archived and trashed flags. The
body follows as Markdown. The reader normalizes CRLF line endings.

A save writes a temporary file alongside the destination, flushes and
closes it, then renames it into place. Only a successful write updates the
in-memory note and schedules the workers. If a fetch changed the note since
the editor loaded it, saving the stale draft creates a conflict copy.
Permanent deletion requires the current version of a trashed note.

The local settings file, imported keys and Git cache live outside `notes/`.
Android excludes app data from automatic system backup and device transfer.
The app stores notes in plaintext. It cannot open encrypted Standard Notes
exports.

## How Git reconciles edits

[The Git client](../packages/notebook/git.go) uses go-git over SSH. Each
repository and branch pair gets its own local bare cache. Authentication
uses a dedicated private key and verifies the host before transfer.

1. Fetch the selected branch into a private local reference. Read the
   incoming tree directly without checking out files or executing hooks.
2. Validate the remote note files and their IDs. Preserve other top-level
   entries by Git object ID. If a previously synced branch disappears or
   its tip no longer descends from the last shared commit, stop the sync.
3. Compare the local notes and the incoming notes with that shared version.
   Apply independent changes by UUID. Keep both divergent edits as separate
   notes. Keep an edit when the other copy was permanently deleted.
4. Save the reconciled files locally. If the snapshot differs from the
   incoming tree, create a commit on the fetched tip and push normally.
   Never force a push. A competing push can cause a rejection. The next
   run fetches again and reconciles the new changes.

The worker takes a snapshot before pushing. A user can continue editing
during the transfer. Edits made after the snapshot schedule another pass.

## How backup stays independent

[The scheduler](../packages/notebook/jobs.go) runs separate Git and Drive
workers with their own timers, signals and status messages. A local edit
schedules both. A change received from Git also schedules a backup. Failed
or stalled uploads leave the Git worker free to run.

The backup worker writes a temporary ZIP of note files only. The
[desktop uploader](../packages/notebook/desktop.go) verifies the rclone
remote type before updating a dated archive. Android grants write access
to one selected document and replaces its contents through the system
provider. Neither client reads a backup into the sync process. See
[manual recovery](sync.md#restore-a-zip-safely) for the restore procedure.

## Fixes made during verification

- Windows now respects CF_HTML byte offsets even without fragment comments.
  This prevents text outside the selection from being pasted.
- The parser preserves nested lists after quoted items, checkbox labels
  wrapped in paragraphs, escaped entities and code spans with CRLF endings.
- Android preserves keyboard composition while typing. A white background
  clears the previous screen on older renderers. Backup opens the completed
  archive before truncating the destination.
- Git host checks handle hosts offering several key types. An explicit pin
  prefers Ed25519. A missing branch or a history reset cannot silently
  remove the local notebook.

## Maintaining the documentation

The [project rules](../AGENTS.md) call for updating the relevant guide
while changing the app. The root README gives readers a short introduction.
Build details, design decisions and test evidence live here in `docs/`.
The editor configuration and [Markdown check](verification.md#markdown)
keep the source lines within 80 characters.

[source]: https://github.com/standardnotes/app/tree/9cd8ddcf6aca
[mobile]: https://go.dev/wiki/Mobile
