# How Dense Notes works

Dense Notes saves encrypted Markdown on the device. If you connect a
repository, a background worker syncs changes directly over Git and SSH.
The notebook stays usable offline.

See [Writing notes](writing.md) for the editor, [Sync and recovery](sync.md)
for setup and [Verification](verification.md) for the checks and results.

## Origin of the fork

On 20 December 2026 we based Dense Notes on [Standard Notes][source].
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
The two indent arrows are original Dense Notes artwork shared by the
desktop SVGs and Android vector drawables.

We replaced the web and mobile runtimes, account and subscription flows,
storage and service integrations. The clients need no application server,
HTTP sync API or Standard Notes account. They contain no
Electron, React Native, WebView or JavaScript runtime. The supported systems
are Linux, Windows, macOS and Android. The project has no iOS target.

[Source and build instructions](build.md) cover the native toolchains.
[NOTICE](../NOTICE) records the changes and attribution. We retained
the upstream [AGPL text](../LICENSE) and collected the
[third-party notices](../licenses/THIRD-PARTY.txt). Both clients use the
same [embedded credits](../notices.go) in **Settings → Credits and license**.
The Free Software Foundation holds the copyright on the license document.
Dense Analysis created Dense Notes. Standard Notes and its contributors
receive credit for the retained upstream material.

The desktop metadata and [credits](../cmd/dense-notes/credits.go) read
the version from the first line of the shared notice. The credits link
to the upstream revision and keep the full license available offline.
See [Versioned releases](releases.md) for the package build numbers.

## Clients and shared code

| Location | Responsibility |
| --- | --- |
| [Desktop](../cmd/dense-notes/) | Go and Fyne windows and block editor |
| [Clipboard](../packages/clipboard/) | Native HTML clipboard formats |
| [Credentials](../packages/credentials/) | Desktop system credential stores |
| [Secrets](../packages/secret/) | Protected credential storage and erasure |
| [Icons](../packages/icons/) | Embedded artwork and desktop resources |
| [Markdown](../packages/markdown/) | Parsing, task edits and HTML conversion |
| [Notebook](../packages/notebook/) | Local files, search, Git and ZIPs |
| [Mobile bindings](../packages/mobile/mobile.go) | Go API for Android |
| [Android](../packages/mobile/android/) | Kotlin views and device services |
| [Packaging](../packaging/) | Desktop launchers, icons and AppImage |

The desktop client follows the three-pane workflow. It supports resizable
panes, keyboard shortcuts and context menus. The editor keeps
the current selection and undo history when unrelated notes change. If a
disk write fails, the editor keeps the draft and retries before closing or
switching notes. A file lock prevents two desktop windows from writing to
the same notebook. The desktop keeps a nonblocking exclusive lock on
`notebook.lock` via flock on Unix or LockFileEx on Windows. Closing the
file releases the lock, even when opening the vault fails.

Desktop toolbars and action groups follow the [eight-unit gap][spacing]
between adjacent buttons. Main controls sit at least 12 units from the
window edge. The [desktop panels](../cmd/dense-notes/panel.go) give the
title, scrollable body and actions the same side margins. Android uses
[48 dp action targets and 8 dp spacing][targets].

[spacing]: https://learn.microsoft.com/windows/apps/design/basics/content-basics
[targets]: https://support.google.com/accessibility/android/answer/7101858

The [desktop Settings form](../cmd/dense-notes/settings.go) uses up to
1,092 logical units of width for the Git and local notes sections. It
stacks them when fewer than 700 units are available. The panel leaves
at least 24 units on each side until it reaches its minimum width.

The [desktop palette](../cmd/dense-notes/theme.go) applies to the native
Go widgets and the custom drawing in the editor. At startup Windows uses
the system light or dark setting. Linux reads the [settings portal][xdg]
for appearance preferences and Plasma color roles. The app adjusts faint
accents for contrast. Mac controls retain their light appearance and
sizing. Dialog actions keep Fyne keyboard handling and focus. Each note
tag uses a single line of text with a centered background.

[File selection](../cmd/dense-notes/picker.go) uses the XDG file chooser,
Windows `IFileOpenDialog` or a macOS `NSOpenPanel` sheet for SSH keys,
ZIPs, export folders and images. Fyne handles missing system pickers.
Cancellation leaves the current selection alone. On Wayland the portal
opens without a parent because GLFW supplies a surface pointer and the
portal needs an exported window handle.

[xdg]: https://flatpak.github.io/xdg-desktop-portal/docs/

[Desktop startup](../cmd/dense-notes/startup.go) targets 80% of the
display work area in width and 84% in height, up to 2048 logical units
wide. The usual 1180 by 760 fallback shrinks on smaller displays to leave
room for panels and borders. The panes still enforce their minimum sizes.
Once the notebook opens, resizing is up to the user.

The desktop asks Fyne's existing GLFW backend for the monitor dimensions
and accounts for display and UI scaling. On Wayland the compositor places
the window. We request the notebook size before showing the centered
unlock form to leave room on screen for the editor after unlock.
The primary output is the initial estimate. After unlock, the surface
scale helps identify the output. Wayland hides global window positions,
so several monitors with the same scale can be ambiguous.

[Window resizing](../cmd/dense-notes/resize.go) keeps the sidebar and
note list at their preferred widths and gives extra space to the editor.
Dragging a divider changes the preference for this window. The panes
can shrink when space is tight and regain their widths when it returns.
Each resize updates the splits in the same layout pass. Waiting for an
animation callback can leave the panes a frame behind a blinking cursor.

The active editor, selection and decoded pictures stay mounted. The
graphics driver scales inline previews as the note width changes. Short
labels keep their measured width while they fit and use an ellipsis in
narrow panes. See [desktop packaging](build.md#desktop-packaging) for
the Wayland buffer fix.

Android uses one native screen at a time. The Gradle project links a Go
library built by [gomobile][mobile]. The generated bindings pass notes,
settings, status and parsed blocks between Go and Kotlin. The platform
handles the keyboard, share sheet, SSH key and ZIP file pickers. Edits
wait 250 milliseconds after typing before saving. The editor also flushes
pending changes on pause and before leaving the note.

### First launch

Both clients offer Git sync after successfully creating the local
notebook. The [notebook header](../packages/notebook/vault.go) tells
the next launch that setup is complete. Neither an empty Git address
nor a missing device key starts setup again.

On Android the password fields handle system Autofill events. Manual
edits stop a later fill of the other field from replacing that text.
The desktop password entry recognizes a paste into a blank setup form.
Both clients wait for the user to submit the password.

The setup screen and Settings share the repository, branch and SSH key
controls on each platform. Both use the same Go validation and local
settings. Android restores an in-progress draft across activity recreation
and waits until the user saves or skips before handling a pending share.
Skipping discards the draft and removes any key imported for it.

### Android Back history

`NoteList` keeps up to 50 previous visits in memory. Each visit holds
the view or tag, search query, first visible row, pixel offset and an
optional note ID. The editor returns to the same list. Choosing a
different note or view puts the last visit on the stack, so pressing
Back twice never sends you straight back into the editor you just left.

Back restores the list and asks the local notebook for the latest version
of the note in that view. If the note moved or was deleted, the list is
still available. Back skips tags that no longer exist. The history stays
out of the Android saved state, the notebook and sync.

## Note search

Desktop, Android and the Android share picker use the same
[Go search](../packages/notebook/search.go). Each query takes a snapshot
of the current view and counts conflicts across all views. The notebook
lock is released before scanning text. Ranking is local to the query and
requires no saved index, model or network access. The desktop sidebar
uses the same [counts](../packages/notebook/counts.go) as Android so
typing a letter no longer sorts three extra lists.

Search splits the query on whitespace and looks for each distinct term
as a case-insensitive substring. It skips the body and tags when the
title contains all the terms. Search ranks each match once, comparing
how many terms appear in the title and how many are whole words there.
For ties, it prefers the full phrase as an exact title, at the start
of a title, elsewhere in a title or in the body or tags, in that order.
Pins and the selected list order break remaining ties. See
[Find and organize notes](writing.md#find-and-organize-notes).

## Editing formatted Markdown

The native editor starts with formatted blocks and uses a text field for
the active block. There is no read-only mode. A source switch expands the
editable region to the whole note. Chips let users add, edit or remove
individual tags. The list uses the Markdown parser to count only actual
task markers, skipping examples in code blocks. The two-line note rows
reserve space for the title and last edit and show a progress ring for
tasks. Rounded tag labels follow `ListItemTags` in [Standard Notes][source].
The untouched guide keeps its sentinel timestamp across devices.

[Desktop editing](../cmd/dense-notes/document.go) uses UTF-8 byte ranges.
The app splices the changed span into the source and adjusts offsets of
later blocks when switching focus. It records reversible edits across
blocks. The theme keeps a nonzero insertion caret even on borderless
fields. Resizing reflows existing widgets. The editor reuses unchanged
formatted blocks instead of rebuilding the whole page on each change.

On Android, the Go bindings convert source offsets to UTF-16 indices for
Kotlin. Native fields handle the keyboard and cursor. Closing the keyboard
returns the edited block to its formatted appearance. Both clients use a
single editor surface and keep Markdown inside each encrypted note.

When you tap another formatted block, Android passes keyboard focus to
the new field before removing the old one. The note ignores requests to
scroll to the new field until layout gives it a position. A paragraph
can span several screens, so the editor asks Android to reveal just the
caret line. If that line is already visible, the note stays in place.
When the caret moves below the visible area, the editor leaves space
under it for typing.

[Inline formatting](../packages/markdown/inline.go) uses Goldmark to
match emphasis, strikethrough and code delimiters. The active text field
shows the styled words while the source keeps its markers. The shared
editor maps visible selections and carets back to the Markdown for edits.
Android uses native text spans. Desktop uses Fyne rich text and measures
the styled runs for pointer placement, selection and the insertion caret.
Source mode keeps the entire Markdown text visible.

Both clients distinguish a typed asterisk from a paste. When a single
asterisk completes a matched pair, the formatted editor expands that pair
to double asterisks and moves the source caret past the extra markers.
This preserves standard Markdown for sync and export. Explicit double and
triple delimiters, escaped characters and code keep their usual meaning.

At the start of an ATX heading in formatted mode, typed hashes are
ordinary editable title text until Space. If one to six hashes precede
that space, the shared editor replaces the hidden heading marker. It
preserves the indentation, separator and formatted title. On desktop,
one undo restores the original level. Pasting and source edits stay literal.

The editor shows soft line breaks as newlines. The parser omits empty
lines between blocks, so each client uses the source offsets to give
those lines space and accept clicks or taps. Enter splits a formatted
span into two valid spans and puts the caret before the second one.
The following block stays in place in the document. The margin below
the last line belongs to the scroll view and is never serialized.

### Undo and redo

The [desktop editor](../cmd/dense-notes/undo.go) and Android
`NoteEdits.kt` record text replacements in native cursor units. They
group adjacent typing and keep title, tag and status changes with the
note. Both cap recent undo steps and check the last saved revision before
reusing offsets. A fresh edit clears redo. Changing editor modes leaves
the Markdown and its history intact. Restores form one undoable step.
The apps never put the undo stack into a file or Android state bundle.

Android keeps the active input connection when splitting a list or joining
paragraphs. At the start of a formatted field, Backspace key events and
single backward deletions from the keyboard can reach the preceding line
break in the note. The shared [line editor](../packages/markdown/editing.go)
joins matching styles and returns the caret position. Android reuses the
focused field for the result. An empty task loses its whole row and the
caret moves to the preceding line when one exists.
The navigation drawer and fixed editor controls live in the main activity.
Select all is available from the note menu and the native text menu.
A formatted selection covers the Markdown snapshot across blocks.
The editor can offer Copy and Cut even if the focused field is empty.
The image viewer has its own window with a centered, uniformly
scaled image and a floating bin above the system navigation area. The
confirmation sheet closes before Back can dismiss the viewer.

### Screen capture

The local `BlockScreenCapture` setting defaults to false, including when
an older settings file omits the field. Both clients can read it before
unlock. Changing it alone leaves Git sync idle. See the
[screen capture setting](writing.md#screenshots-and-screen-recordings).

Android applies `FLAG_SECURE` to the activity when requested. Each dialog
copies the flag from the activity because it has its own window. Windows
uses `SetWindowDisplayAffinity` on the native window. If protection fails
on startup, Windows users can close the app or continue for that session.
Linux and macOS lack a reliable equivalent across supported capture tools.

### Formatting, checklists and tables

The [shared editor](../packages/markdown/editing.go) returns Markdown
and the updated selection for each formatting action. Desktop uses UTF-8
byte positions directly. The Android bindings convert both endpoints
between UTF-16 and UTF-8. The Enter action checks for a list item with
the Markdown parser so examples in code blocks stay literal. For a task
it keeps the existing marker and starts the next item unchecked.
In formatted mode the first empty marker starts a list. The renderer
keeps a row for the marker even if it has no text node. Enter on a later
empty item leaves the list. Markdown source mode uses `sourceEnter` to
leave the list on any empty item.

Enter after an opening code fence inserts a blank line and, if needed,
a matching closing fence. The parser distinguishes an opening fence from
an example inside code or a closing line. If more fences follow, the
editor checks whether reusing a closing line would swallow an existing
code block or diagram. Tables and pictures also use the fence boundaries
when choosing an insertion point.

Completed tasks use a strikethrough on the label in both the editor and
the preview. Toggling a checkbox only changes the task marker in the
source. The clients keep explicit inline strikethrough independent of
the checked state.

The [list commands](../packages/markdown/lists.go) use parsed list items
and their parent markers to shift indentation. A new numbered sublist
starts at one. Both clients show indent arrows in lists and a
[Tasks menu](writing.md#make-a-checklist) in checklists. All three menu
actions include nested tasks and stop at a blank line or an ordinary
sibling item. **Check all** and **Uncheck all** change only the marker
bytes that need updating, preserving the source offsets. **Clear checked**
removes completed tasks and promotes unchecked children. Each change
goes through the editor's normal save and undo paths as a single edit.

Checklist behavior follows the [Notes checklist][tasks] pattern.
Table creation and keyboard navigation follow [Notes tables][tables]. As in
[Google Docs][docs-tables], row and column actions use the selected cell.
The controls appear while working in the grid. The first row is the
Markdown header. The table editor maintains the alignment markers and
escapes literal pipes in cell text. Both clients save Markdown through
the normal encrypted save path. See [editing tables](writing.md#edit-a-table).

On desktop, a transparent widget over the table handles only scroll
events. It sends the vertical component to the page and the horizontal
component to the table. Taps and drags still reach the cells.

[tasks]: https://support.apple.com/en-us/102296
[tables]: https://support.apple.com/guide/notes/apd0a136b9cc/mac
[docs-tables]: https://support.google.com/docs/answer/1696711?hl=en

### Images and diagrams

[Picture validation](../packages/pictures/) uses the decoded format and
bounded dimensions. The [attachment store](../packages/notebook/images.go)
creates a UUID for each import. It encrypts the original bytes with the
local vault and authenticates the version and relative path. The app saves
that file before inserting an ordinary Markdown image with a title such as
`"width=75%"`. Resizing changes this percentage. It never resamples the
stored original. Image file names omit the original name and directory.

Android accepts `image/*` with `ACTION_SEND` and `ACTION_SEND_MULTIPLE`.
The [destination picker][share] opens after unlock. It uses the normal
note search in **All notes**. The receiver reads `content://` URIs from
`EXTRA_STREAM`, falling back to `ClipData` to avoid importing the same
files twice. The activity keeps pending shares out of saved view state.

After a choice, a worker reads one image at a time using the same limits
and encrypted storage as the document picker and drag and drop. The editor
adds all the links in one undo step. If the selected revision changed,
the picker asks again and reuses the encrypted copies. Cancelling or
failing partway through can leave unreferenced encrypted images locally.

[share]:
../packages/mobile/android/app/src/main/kotlin/app/densenotes/ImageShare.kt

[Dragging](../cmd/dense-notes/image_drag.go) previews a width or insertion
point. Release commits a single Markdown change if the original note is
still active and unchanged. Moving a link keeps its path, caption and
width. Each client reuses previews within a note as line offsets change.
On desktop, repeated links have distinct widgets. Joining lines avoids
temporarily mounting the whole note in the entry. Neither a line break
nor a redraw of the parent invalidates an unchanged image texture.

On native Wayland, GLFW ignores drag motion and Fyne reports the pointer
position from before the drag. [Desktop drops](../cmd/dense-notes/images.go)
check the native window type and use the active note and editing position
on that backend. X11, including XWayland, keeps coordinate-based placement.
Hidden notes and dialogs block imports. GLFW requires local file URIs.

ZIP export collects unique picture links across the current notes.
It reads one picture at a time and writes the original bytes in chunks
beside the Markdown. Removing a link can leave an unreferenced image
out of a later export. Local encrypted copies remain available for
undo and recovery.

[The renderer](../packages/diagrams/) uses [go-mermaid][mermaid] to
draw fenced Mermaid blocks in memory. Source limits are 32 KiB and 512
lines. Preview limits include 4096 pixels per side and about 4 megapixels
total. Rendering needs no browser, network or disk cache. Only the source
is saved, encrypted, merged and exported. See
[diagrams](writing.md#draw-a-mermaid-diagram).

Diagram editing uses Mermaid source. We may revisit a diagram button if
we build a visual diagram editor in the future.

[mermaid]: https://github.com/arlintdev/go-mermaid

## Selection and copy

The desktop [selection](../cmd/dense-notes/selection.go) stores cross-block
endpoints in Markdown bytes. Dragging uses rendered glyph positions.
The selected blocks stay in place until a replacement needs the native
text entry. On Android, long pressing a label or selecting all expands
the active field to hold the note. Native handles can then move between
rows. When the word was already in an editable block, a fresh field keeps
delayed text classification results in the old block. Spans draw list
markers as single units and preserve the original characters for edits.
The Go bridge maps visible UTF-16 offsets back to the source. Collapsing
the selection restores the individual blocks and their native checkboxes.
Table cells keep their own inputs.

[Copy conversion](../packages/markdown/copy.go) balances partial inline
styles, renders safe HTML and embeds local Mermaid drawings in mixed
selections. A standalone drawing offers PNG, plus a device-independent
bitmap on Windows. Linux serves clipboard requests from a helper process
until another owner takes over. It receives data over a pipe. Android
grants read access to one in-memory PNG through a private content provider.
The image expires on another Dense Notes copy or process exit. Source
mode copies ordinary Markdown text without running the HTML renderer.

## From paste to formatted text

1. Linux requests HTML through `wl-paste` or `xclip`. Windows reads CF_HTML
   and macOS reads the AppKit pasteboard. Android accepts clipboard text
   and shared text or HTML.
2. [Paste conversion](../packages/markdown/paste.go) preserves plain
   Markdown when a rich copy just adds styling. For structured HTML, it
   strips scripts, style rules, classes, fonts and unsafe destinations.
   A single HTML tree from Go's x/net parser feeds a native Markdown
   writer for lists, tables, checkboxes, code and inline structure.
3. [The parser](../packages/markdown/markdown.go) uses Goldmark with GitHub
   Flavored Markdown and footnotes. It emits blocks and styled text runs
   for native widgets. The editor never interprets HTML as executable
   content. Only recognized local image paths can load an attachment.
4. A task carries the byte offset of its marker in the original Markdown.
   A click toggles just that marker and saves the note. This preserves
   surrounding text, including non-ASCII characters and code examples.

## From edit to disk

[New IDs](../packages/notebook/id.go) use 16 bytes from crypto/rand
with the UUIDv4 version and variant bits set. Existing lowercase canonical
UUIDs remain valid regardless of their version.

[The notebook](../packages/notebook/book.go) indexes notes by UUID in
memory after a successful unlock. A new notebook starts with the
[welcome note](../packages/notebook/welcome.md). On first sync with an
existing notebook, the original guide is a known common version. This
keeps a fresh installation from restoring a deleted guide or creating a
conflict with an edited guide.

The [guide installer](../packages/notebook/welcome.go) encrypts a copy
of the original Dense Analysis illustration before saving the note.
Stable note and image IDs let new devices share the example. An exact
match for a previous guide, including metadata, qualifies for a
refresh on unlock. Sync treats this refresh as an unchanged guide when
a peer has edited or deleted it. A failed refresh leaves the old guide
available and retries on the next unlock.

[The vault](../packages/notebook/vault.go) derives a 256-bit AES key with
Argon2id using the second [RFC 9106 profile][argon]. Version 1 fixes the
cost at 64 MiB, three passes and four lanes with a random 16-byte salt.
The `notes/vault` header authenticates the version, salt and a reserved
zero byte with AES-GCM. Even an empty notebook requires the right password.
[Go's random-nonce GCM][gcm] prepends a fresh 12-byte nonce to each
ciphertext and includes a 16-byte authentication tag.

Each note has a binary version prefix. The prefix and filename serve as
authenticated data. The UTF-8 payload contains a JSON metadata line
between two `---` lines followed by Markdown.
The reader checks that the UUID matches the filename. It preserves the
body's line endings across restart, Git and export. Editors treat CRLF
as one newline and use LF when saving edits.
The files in `notes/` contain neither the password nor a key. While unlocked,
the app retains the password in memory to derive a key for another device's
branch salt. Closing destroys the session password and releases the index
and keys. See [secret handling](secrets.md) for the platform protections,
ownership rules and limits on erasure.

The app creates a vault only when `notes/` is absent or empty. It writes
the authenticated header before saving the first note. A populated
directory without its header fails closed and the files stay unchanged.
Only encrypted files are accepted as notes, locally and over Git.
The sync worker starts after a successful unlock.
Android uses [system Autofill][fill] for the setup and unlock fields.
See [password setup](sync.md#protect-your-notes).

A save encrypts in memory and writes a temporary file alongside the
destination, flushes and closes it, then renames it into place. Only a
successful write updates the in-memory note and schedules Git sync.
Editors receive a revision derived from the note body and metadata. This
value stays out of storage and exports. A stale save creates a conflict
copy even if the incoming change has the same timestamp as the open note.
Permanent deletion requires the current version of a trashed note.

A trashed note records when it entered Trash. Expiry uses the later of
that date and the last edit. Older files with no trash date receive a
full grace period when first seen. The default is 30 days and the minimum
is one day. The local policy runs when opening or configuring the notebook and
on the Git worker timer, even with Git disabled. Expired files follow
the same sync path as other permanent deletions.

The local settings file, imported keys and Git cache live outside `notes/`.
Android excludes app data from automatic system backup and device transfer.

### Remembering this device

In [Standard Notes][source], `RootKeyManager` in `RootKeyOnly` mode gets
the account root key from the platform keychain at startup. Dense Notes
uses the same startup flow. Its local notebook and each Git branch can
have independent Argon2id salts, including branches first encountered
after restarting. A local vault key alone cannot open those branches.

The Standard Notes desktop app checks Linux keychain access in
`Main/Keychain/Keychain.ts`. It calls `keytar`, which uses
[libsecret on Linux][keytar]. Its `Renderer/DesktopDevice.ts` can use
local storage if native keychain access is disabled. Dense Notes requires
OS protection for saved access and keeps password entry available if
that protection is unavailable.

After a successful manual unlock, [the shared core][device] generates a
random 256-bit device key. It encrypts the notebook password with that
key using AES-GCM and a fresh nonce. The resulting `device.unlock` file
lives outside `notes/`. The credential name and authenticated data bind
the record to the absolute notebook path and the complete vault header.
Git and plaintext exports exclude the record and key.

Desktop keeps the random key in the user's KDE Wallet, Secret Service,
Credential Manager or Keychain. Android wraps it with a non-exportable
AES-GCM key in [Android Keystore][keystore] and writes the wrapped bytes
to private storage excluded from backups. No credential store receives
the original password. Access to both the system credential and the
local record permits recovery of that password. Protect the OS login.

Startup authenticates the record, then opens the existing vault with the
usual password checks. Automatic unlock cannot initiate setup. Failure
returns to password recovery. Setup and recovery enroll automatically.
The desktop worker retries a fast service failure once at login. Android
retries failed enrollment on resume.

On Linux the client uses a local Unix session bus. It looks up existing
Secret Service entries first. On Plasma the [KDE Wallet client][wallet]
can open the configured wallet directly, even when KDE's Secret Service
interface is off. The wallet handles unlocking and permission prompts.
Dense Notes uses a stable application name and a `Dense Notes` folder,
requests a sync and reads the key back. The wallet service controls when
it writes to disk.

Since KDE Frameworks 6.14, [KWallet][kde-wallet] splits its work between
`ksecretd` and `kwalletd6`. The former owns `org.kde.secretservicecompat`
and may also own `org.freedesktop.secrets`. Dense Notes recognizes this
pair and can start the native wallet interface on demand through D-Bus.
When a new wallet opens before the interface returns a valid handle,
Dense Notes checks its name and lock state before retrying once.
A locked matching item in another keyring still stops the lookup.

Declining wallet access stops automatic retries. Entering the password
then opens the notebook for this session without changing the saved key.
The desktop recovery form can also retry the original wallet request.

If Linux has no keyring, the [credential helper][creds] can seal the
random device key as a [systemd user credential][systemd]. The client
checks that decryption works before it writes `device.credential` beside
`device.unlock`. Both files stay outside the synced and exported data.
A locked or faulty keyring prevents this fallback. Dense Notes stores
no plaintext fallback key. See [automatic unlock][automatic] for recovery.

[device]: ../packages/notebook/device.go
[wallet]: ../packages/credentials/kwallet_linux.go
[kde-wallet]: https://github.com/KDE/kwallet
[keytar]: https://github.com/atom/node-keytar/blob/v7.9.0/src/keytar_posix.cc
[keystore]: https://developer.android.com/privacy-and-security/keystore
[automatic]: sync.md#automatic-unlock
[creds]: ../packages/credentials/systemd_linux.go
[systemd]: https://www.freedesktop.org/software/systemd/man/systemd-creds.html

## How Git reconciles edits

[The Git client](../packages/notebook/git.go) uses go-git over SSH. Each
repository and branch pair has a local baseline commit ID and an
[encrypted object cache](../packages/notebook/git_objects.go). The storer
authenticates objects against their Git IDs. The cache keeps the encrypted
storer and uses go-git's object readers directly. It has no working tree.
Later launches can fetch incrementally. Authentication uses a dedicated
SSH private key.

[Host checks](../packages/notebook/ssh.go) honor previous pins and
OpenSSH trust databases. For an unknown host, the first connection records
the host key under `ssh/`, separately for each host and port. A changed
or revoked key blocks sync. The settings panel needs only the repository,
branch and key. See [first connection precautions](sync.md#set-up-git-sync).

1. Fetch the selected branch into a private local reference. Read the
   incoming tree directly without checking out files or executing hooks.
2. Authenticate the branch header and notes before merging. The first
   writer supplies the vault. Each device can use its own salt locally
   and the common branch salt for Git. Reject populated note trees without
   a header and reject changes to an established header. Preserve other
   top-level entries by Git object ID. If a previously synced branch goes
   missing or diverges from the last shared commit, stop the sync.
3. Compare the local notes and the incoming notes with that shared version.
   Apply independent changes by UUID. Keep both divergent edits as separate
   notes linked by an encrypted original ID. Keep an edit when the other
   copy was permanently deleted.
4. Save the reconciled files locally. Commit on the fetched tip when the
   snapshot differs from the incoming tree or the branch needs a vault.
   Keep exact blob IDs for unchanged encrypted notes. Only new or changed
   notes need fresh ciphertext. Git can track changes by file while Dense
   Notes handles comparisons after decryption.
   Never force a push. A competing push can cause a rejection. The next
   run fetches again and reconciles the new changes.

Before pushing, the client writes the outgoing commit ID to a local
`.pending` file next to the branch's `.base` file. If the connection drops
after the server accepts the push, the next fetch can confirm it. The
candidate must appear in the fetched history and directly follow the
recorded baseline, or be the initial commit for an empty branch. Once
the shared commit ID is saved, the client removes the pending marker.

The [conflict picker](../packages/notebook/conflicts.go) follows the
selection and default Trash behavior of `NoteConflictResolutionModal`
in [Standard Notes][source]. Users can keep one or several versions.
Dense Notes checks the full set of displayed versions under the notebook
lock. It saves the selected versions first and moves other versions to
Trash. Permanent deletion is a separate action in Trash.

Resolution is a normal synced change. If another device edited a selected
copy while offline, the two edits form a new comparison. When several
devices only disagree on which versions to keep, the next comparison
includes each chosen version once. Versions everyone discarded stay in
Trash. The merge recognizes edits already moved to a new conflict ID
within the same group. Independent notes can still have identical text.

[The scheduler](../packages/notebook/jobs.go) groups edits and backs off
after a failure. The polling interval runs from the end of each attempt.
The worker takes a snapshot before pushing so users can keep editing.
Edits made after the snapshot schedule another pass.
See [sync timing](sync.md#when-updates-run).

Following [KDE's status guidance][feedback], desktop shows progress at
the sync button. The same worker status drives the timestamp or error
in the sidebar and the selectable details in Settings. Android leaves
routine sync feedback in the note list and Settings.

[feedback]: https://develop.kde.org/hig/status_changes/

### Version history

The session and saved revision views in the Standard Notes
`NoteHistoryController` informed the design. Dense Notes handles session
undo in each editor. Both clients use the same Go
[checkpoint store](../packages/notebook/history.go) for durable history.
See [limits and recovery](sync.md#saved-versions).

Like the Standard Notes `RevisionHistoryModal`, both clients pair a
revision list with a read-only note. They reuse the ordinary note rows
and the Go Markdown parser. The [desktop block view][blocks] and Android
formatted views omit edit callbacks, resize handles and task changes
when displaying history. Switching to source leaves the live editor
untouched. A phone shows one pane at a time in the main activity.

[blocks]: ../cmd/dense-notes/blocks.go

Each immutable local checkpoint has a random filename. The local vault
authenticates both the note ID and that name. The in-memory index holds
timestamps, digests, sizes and image paths. The clients request full
versions for one note at a time. Restoring reads the authenticated record
again, verifies the expected live revision under the notebook lock and
keeps its ID, creation time and conflict link. The usual save path dates
the new edit and schedules sync.

[Git history sync](../packages/notebook/git_history.go) stores version
trees at `notes/history/<note-id>/`. Each entry names the Git object
containing an encrypted note. Shared snapshots reuse the original blob.
Local-only checkpoints are encrypted with the branch vault. The worker
unions revisions, sorts ties by revision digest and applies retention
consistently across devices. Plaintext digests stay out of Git paths.
History changes alone never make two live notes conflict. Restores only
advance the branch through the usual merge and push path.

### Git image storage

[Image sync](../packages/notebook/git_images.go) maintains a separate
`notes/images/` tree. Immutable image blobs can be reused by ID. Each new
image uses the branch vault. Before merging, the client authenticates the
incoming images and writes missing ones under the device vault.

Saved versions keep referenced images available offline. Reintroducing
a link after the last version expires can encrypt the original again.
A client that missed the intervening commit
checks the decrypted bytes against its authenticated local copy. If that
copy is missing, it checks the previous Git or LFS object instead. Different
contents under the same image ID stop the merge and leave local edits intact.

The [GitHub LFS client](../packages/notebook/lfs.go) uses the same SSH
identity and host checks for [LFS authorization][auth]. For GitHub only,
it talks to the [LFS batch endpoint][batch] over HTTPS. Short-lived
credentials stay in memory. The app refuses redirects, never uses a URL
from note data and sends only the action's headers to storage. The OID
is the SHA-256 of the encrypted object. Verify size and hash before
decrypting. The app writes a pointer and per-file `.gitattributes` rule
only after upload or confirmation that the object exists. A failed new
upload can fall back to a normal encrypted Git blob.

[auth]: https://github.com/git-lfs/git-lfs/blob/main/docs/api/authentication.md
[batch]: https://github.com/git-lfs/git-lfs/blob/main/docs/api/batch.md

## Plaintext export

[Export](../packages/notebook/export.go) runs only on a user's explicit
request. It takes a snapshot of note metadata and references to immutable
text under the notebook lock, then releases the lock. It writes a single
ZIP directly to the selected destination. Each entry gets the usual front
matter and a Markdown body copied in chunks of at most 32 KiB. ZIP entry
metadata and the list of notes grow with the note count. The app never
stages an extracted folder or a second ZIP. Edits made during the export
belong to the next snapshot. The writer retains the vault needed to
finish reading images even if the editor closes during the export.

Desktop creates a new file exclusively and requests mode `0600` on Unix.
Android writes through the document provider in bounded chunks and keeps
no persistent access grant for exports. Both report progress by note.
The [export guide](sync.md#export-all-notes-as-plaintext) covers contents,
privacy and recovery.

## Plaintext import

Both clients use the [ZIP reader](../packages/notebook/import.go).
It checks member paths and expanded sizes before reading any bodies,
decodes the same front matter the exporter writes and validates all
local picture links. It never extracts a user-supplied path. The open
notebook holds the notes in memory. Images are decoded one at a time.
Android borrows a read-only descriptor and uses a bounded memory buffer
for providers that return a pipe. See the [import limits](import.md).

The importer stages encrypted files outside the live note directory.
At publication it checks the latest local edits under the notebook lock.
An unfamiliar ID is added as supplied. A differing version of an existing
ID gets a fresh ID linked to the existing conflict group. Matching copies
are skipped. Git image downloads and imports check for competing writes
under the same lock. The app installs images before notes, then publishes
the new list and wakes the Git worker.

If a rename fails, the importer removes the files it just installed.
A crash during publication can leave part of the batch on disk. Reopening
and importing the same ZIP picks up missing notes. Interrupted imports can
leave encrypted staging files under `.import-*` in the notebook root.
With the app closed, these temporary directories can be removed.

## Linux packaging

The app sets the Wayland application ID to `app.densenotes`. On first
launch, a portable copy can register a matching hidden desktop file and
scalable icon without overwriting a launcher. The Linux installer and
AppImage use the same icon, application ID and executable. The build
pins the upstream runtime by version and SHA-256. See [build options][pkg].

## Fixes made during verification

- Windows now respects CF_HTML byte offsets even without fragment comments.
  This prevents text outside the selection from being pasted.
- The parser preserves nested lists after quoted items, checkbox labels
  wrapped in paragraphs, escaped entities and code spans with CRLF endings.
- Android preserves keyboard composition while typing. A white background
  clears the previous screen on older renderers.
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
[pkg]: build.md#build-a-linux-appimage

[argon]: https://www.rfc-editor.org/rfc/rfc9106.html#section-4
[gcm]: https://pkg.go.dev/crypto/cipher#NewGCMWithRandomNonce
[fill]: https://developer.android.com/identity/autofill/autofill-optimize
