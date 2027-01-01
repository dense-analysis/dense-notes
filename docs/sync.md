# Sync and recovery

You can write, search and reopen notes offline. Dense Notes saves edits
locally. To use the same notes on several devices, connect each one to
your own Git repository. To transfer notes manually, use a
[plaintext ZIP](#export-all-notes-as-plaintext).

## Protect your notes

On first launch, choose a unique password of at least 12 characters. Use a
long generated password or passphrase. Save it in a password manager before
you encrypt the notebook. **There is no reset or recovery key.** Spaces
and capitalization matter. Enter the same password on every device that
will share a Git branch, including devices that start offline.

- On Android, use your password manager's system Autofill suggestion in
  either field. Dense Notes fills the other field if it's empty or still
  holds an earlier autofill. It keeps a confirmation you edited yourself.
- On desktop, paste into **Notebook password** while both fields are
  empty to fill both. Enter moves to confirmation during setup and
  submits the last field.
- If you type the password or your manager simulates typing, enter it in
  both fields. On Android, a regular paste also fills just one field.

Filling both fields leaves them on screen. Choose **Create notebook**
when you're ready. The next screen offers [Git sync](#set-up-git-sync).
Choose **Skip for now** to start writing offline. On Android, Back also
skips this step. You can set up sync later in **Settings**.

The offer appears once when you create a notebook. If you close the app
on the Git screen, your notebook is already saved. Reopening it or
unlocking an existing notebook takes you straight to your notes.

On desktop, an existing notebook can also accept one line from a pipe
with `--password-stdin`. A piped unlock bypasses automatic unlock and
leaves saved credentials unchanged. Keep passwords out of shell history.

The password protects titles, tags, flags, timestamps and Markdown, including
archived and trashed notes. Attached images are encrypted too.
File names reveal IDs and image types. Sizes and Git dates are visible.
Keep the repository private. Settings and SSH keys stay separate and
need their own protection. Clipboard contents, shared text, other copies,
device memory and system snapshots can still expose information. See
[secret handling](secrets.md) for what the app can erase. Dense Notes cannot
import encrypted Standard Notes data.

### Automatic unlock

Set up or unlock the notebook once and allow Dense Notes to save a key
on this device. Future launches can open the notebook offline. Anyone
using your unlocked session can open it too. Lock your computer or phone
when stepping away. Keep the notebook password for new devices and
recovery.

On KDE Plasma, open Dense Notes normally. If a previous launch could not
save a key, enter the notebook password once. KDE Wallet may ask you to
create or open a wallet and allow Dense Notes access. Choose permanent
access if offered. No separate Secret Service setup is required.

The wallet password belongs to KDE. To open the default `kdewallet` at
login, KDE needs a configured `kwallet_pam` module and a wallet password
matching the login password. Check the [KDE Wallet handbook][kde] and
your wallet's automatic closing settings if KDE keeps prompting.

Dense Notes can also use a Linux Secret Service keyring, Windows
Credential Manager, macOS Keychain or Android Keystore. If Linux has no
keyring, it tries the system's user credential service. If secure storage
is unavailable, the notebook stays encrypted and usable by password.

If you dismiss a wallet prompt on desktop, choose **Retry automatic
unlock** to try the wallet again. You can also enter the notebook
password for this session. After you decline access, Dense Notes leaves
your saved key alone and waits until the next launch to ask again.

If the app cannot save access, a notice appears above the editor. You can
dismiss it and keep writing. The same message remains in **Settings**
for that session. Check wallet permissions or disk access as indicated.
The next manual unlock will try to save the key again. If the saved key
is missing, use your notebook password to create a replacement.

[kde]:
  https://docs.kde.org/stable_kf6/en/kwalletmanager/kwalletmanager/index.html

On desktop, the sync icon shows the latest Git status. If you haven't
connected a repository, choose **Open Settings** to set up Git or
close the dialog to keep working offline.

## Set up Git sync

Dense Notes connects directly to your repository through [go-git over SSH][git].
It needs neither a system Git executable nor a running application server.

1. Create a private repository, ideally empty. Reserve its `notes/` directory
   for Dense Notes. Start with an empty directory or a complete encrypted
   notebook. The app preserves unrelated files outside that directory.
2. Give each device its own SSH key with read and write access limited to this
   repository. Dense Notes requires a key without a passphrase. Keep the
   private key outside the repository. Register only the public key with the
   Git host.
3. On **Set up Git sync** or in **Settings**, enter the address under
   **SSH repository**. Use an SSH address such as
   `git@host:owner/notes.git` or `ssh://git@host:2222/owner/notes.git`.
   Choose the same **Branch** on every device. The default is `main`.
4. On desktop, enter the **Private key** path or choose **Browse**. On
   Android, tap **Import SSH key**. Android copies the file into private
   app storage.
5. Check the address and use a trusted network for the first connection.
   Choose **Save and continue** during setup. In **Settings**, choose
   **Save settings** on desktop or **Save** on Android. Check that Git
   shows **Updated**. Repeat on the next device. Its existing local notes
   will join the same notebook.

The app checks existing desktop SSH trust records and remembers the host
key automatically. On a first visit to an unknown host it trusts the key
received. An attacker on that first connection could impersonate the host.
For stronger protection, install the operator's verified key in desktop
`~/.ssh/known_hosts` before connecting. Later key changes block sync.
Existing trust settings for the same repository remain in effect.

To stop future syncs, clear **SSH repository** and save. Local notes stay in
place. Changing repositories or branches can publish your current notes to
the new destination.

### Images on GitHub

Use the same SSH settings as for notes. Dense Notes automatically tries
[Git Large File Storage][lfs] for new images on GitHub.com. It uses your
SSH key for authorization. GitHub's standard LFS transfer uses HTTPS for
the encrypted image data. You don't need to install a Git LFS client,
manage tokens or configure tracking. GitHub usage limits and charges can
apply. Resizing an image changes only the Markdown.

If LFS is unavailable for a new upload, Dense Notes can put the encrypted
file directly in Git. Other SSH hosts use regular Git blobs. If a download
fails, the app keeps the current notes and retries sync later. Existing
LFS pointers still need their corresponding objects. Before moving to
another provider, finish syncing and [copy the encrypted notebook][copy]
on desktop. Connect the unlocked notebook to a fresh repository to
publish its local copy.

[copy]: #copy-an-encrypted-notebook

[lfs]: https://git-lfs.com/

### When updates run

Local saves take effect immediately. When Git is configured, the app
syncs after unlock and when you change repository settings. Changing
Trash retention triggers a sync only if notes expire.

- While idle, the app checks for incoming changes every five minutes.
- After an edit, it waits for a 12-second pause and at least 30 seconds
  since the previous sync. During continuous editing it syncs within
  a minute of the first pending edit.
- After a failure it retries after one minute, then two, then four,
  then every five minutes. Manual sync skips the wait. Android can
  suspend background work until the app runs again.

On desktop, click the sync button beside **Settings** or press Ctrl+S
or ⌘S. A progress ring replaces the button during sync. The sidebar shows
the last update time or an error. Open **Settings → Git sync** to read
and copy a longer message. If you have no repository, the sync button
takes you straight to Settings.

On Android, tap **Sync now** in the note list. Check the status there
or in **Settings**. You can keep editing during a sync on either device.

### Saved versions

Use [Version history](writing.md#undo-redo-and-restore) on either client.
Dense Notes saves a checkpoint before a burst of edits, about once a
minute during continuous editing, after an idle gap of ten seconds, and
before status changes, conflict choices and restores. The previous shared
version can also become a checkpoint when you sync. Changes to other notes
do not create versions of this one.

The app keeps up to 50 previous versions per note, newest first. The
combined budget is 8 MiB of Markdown and headers per note, always keeping
the newest checkpoint even if it alone is larger. Images are stored
separately. Git retains the encrypted images needed by those versions,
even if you removed their links from the current note.

Sync merges versions separately from the live note. Restoring offline
and editing elsewhere can produce a normal conflict. Each choice keeps
its own history. Restoring a version leaves the current conflict group
alone, including after you have resolved a conflict.

Permanent deletion and Trash expiry remove a note's saved versions from
the device and the next synced tree. They do not erase old Git commits,
separate copies or local encrypted image files. ZIP exports contain
the current notes and their linked images only.

### Resolve a conflict

Sync compares each note with its last shared version. Independent edits to
different notes merge automatically. When edits to one note diverge, both
versions stay available with a **Conflict** indicator. An edit wins over a
concurrent permanent deletion. You can keep writing offline.

1. Open either version and choose **Resolve conflict**. Compare the titles,
   tags, edit times and full Markdown. To combine parts, cancel, copy what
   you need into one version and open the comparison again.
2. Select one or more versions, then choose **Keep selected**. Select all
   to keep independent notes. A selected note in Trash returns to the
   notebook. Archived versions keep their archive status.
3. Unselected versions move to Trash under the usual retention policy.
   Dense Notes saves the choice locally and schedules sync. If a version
   changed during review, reopen the comparison before choosing again.

On Android, the current version appears first. Scroll each preview
independently. Wide screens show both side by side. In short windows
you can use the arrows to compare one version at a time. The selection
count includes versions off screen. Back cancels the review.

If several devices choose different versions offline, sync brings their
choices together for review. A version everyone discarded stays in Trash.
If one device moves a note to Trash while another edits it, you can review
both versions from either view until the usual Trash deadline.

If a push was interrupted, sync again. Dense Notes checks which changes the
server already accepted before applying later edits.

## Export all notes as plaintext

**Anyone who can open this ZIP can read all your notes.** Choose a private
destination outside your notebook and any synced folders. The archive
includes archived notes, notes in Trash and all unresolved versions.
It also includes the original images they reference. A photo may contain
location or camera metadata.

1. Open **Settings → Export plaintext ZIP** and review the warning.
2. On desktop, select **Choose folder** and confirm a private local
   folder in the picker. The app creates a dated ZIP with a unique suffix.
   On Android, tap **Choose file** and create a new ZIP in the system
   document picker.
3. Keep the app open until completion. The export writes one note at a
   time to the destination. Leave room for the ZIP itself. If a write
   fails, remove any partial ZIP before trying again.

Each `notes/<uuid>.md` file contains a JSON header between two `---` lines
followed by the original Markdown. The header includes the title, tags,
timestamps and note state. IDs keep duplicate titles distinct. There are
no passwords, settings, SSH keys, Git history or vault header in this ZIP.
Keep the adjacent `notes/images/` folder with the notes. Shared images
appear only once and the Markdown uses relative links. Mermaid diagrams
remain editable fenced code blocks.

Open **Settings → Import ZIP** to add the notes and pictures to another
notebook. You can also [prepare a ZIP from another app](import.md).
To keep an encrypted copy with version history on desktop, see
[Copy an encrypted notebook][copy].

## Local files and recovery

On desktop, **Settings → Local notes** shows the actual `notes/` path.
The default notebook folders are listed below.

| Platform | Notebook folder |
| --- | --- |
| Linux | `~/.config/Dense Notes` or `$XDG_CONFIG_HOME/Dense Notes` |
| macOS | `~/Library/Application Support/Dense Notes` |
| Windows | `%AppData%\Dense Notes` |

Set `DENSE_NOTES_HOME` before starting the desktop app to use a different
notebook folder. Android uses private app storage. Uninstalling the app
removes its local data, including any unsynced edits.

Each `notes/<uuid>.md` is a binary encrypted note. The optional
`notes/images/` directory contains encrypted originals. The matching
`notes/vault` file is essential, even for an empty notebook. Keep these
files together. Two devices using the same password can have different
vaults. Avoid editing the files in a text editor, mixing files from two
devices or resolving Git conflicts by hand.

### Copy an encrypted notebook

1. Close Dense Notes on desktop. Create a new folder in a private
   location and copy the entire `notes/` directory into it, including
   `vault` and any `images/`. Copy the adjacent `history/` directory if
   present to preserve saved versions. Keep the original layout.
2. Leave behind settings, the Git cache, keys and automatic unlock files.
   Keep the notebook password separately in a password manager.
3. Test a duplicate of the copy using the steps below. Opening a notebook
   can expire old notes in Trash. Preserve an untouched copy.

On Android, sync to a desktop client first to make this kind of copy.
You can also export and [import a plaintext ZIP](import.md) on either
platform. A plaintext export omits the vault and saved versions.

### Recover an encrypted copy

1. Keep your current notebook intact. On desktop, make an empty folder
   such as `Recovered` in your home directory. Put a duplicate of your
   encrypted copy inside so that `Recovered/notes/vault` exists.
2. Launch Dense Notes with `DENSE_NOTES_HOME` pointing to `Recovered`.
   Unlock it with the original password. Leave Git off during review.
3. To recover individual notes, copy their Markdown into new notes in
   the original notebook. Use a temporary plaintext export to reattach
   images. To bring in the whole collection, [import the export](import.md).
   Keep the ZIP private. To keep the recovered notebook separate, use
   a fresh private repository or branch. Connecting to the original
   branch merges the restored notes with its current contents.

You can also recover the latest synced notes and version history by
connecting a fresh notebook to the same branch with the same password.
If a local version cannot be authenticated, check the current notebook
for unsynced edits before switching.

For an older Git revision, copy the whole `notes/` directory from that
revision into an empty recovery folder. If it uses LFS, start from a
checkout with the actual objects downloaded. A Git archive containing
only pointers cannot restore those images. Git stores its versions under
`notes/history/` in its own format. Leave that directory in place. It
cannot substitute for the desktop's separate `history/` directory.

These examples use the desktop builds in `out/`. Run the appropriate command
from the project directory. Adjust the paths if you installed the app
elsewhere.

**Linux**

```sh
DENSE_NOTES_HOME="$HOME/Recovered" ./out/dense-notes
```

**macOS**

```sh
DENSE_NOTES_HOME="$HOME/Recovered" \
  "./out/Dense Notes.app/Contents/MacOS/dense-notes"
```

**Windows**

Use a fresh PowerShell window and close it after review.

```powershell
$env:DENSE_NOTES_HOME = "$HOME\Recovered"
Start-Process .\out\dense-notes.exe -Wait
```

## Troubleshooting

- **Asked for the password again.** Check that your system credential
  store is unlocked and accessible. See [automatic unlock](#automatic-unlock)
  for KDE Wallet and other keyrings. On desktop, moving the notebook
  changes its identity. If a saved unlock record is damaged,
  close Dense Notes and remove only `device.unlock` from the notebook
  folder. Keep `notes/vault` intact. This cannot reset a lost password.
- **Unlock failed.** Check the password, keyboard layout and saved entry.
  If files are missing or damaged, restore the entire directory from one
  good copy or Git revision. Keep the current files for recovery.
- **Git password error.** Sync stops before merging or pushing. Verify
  that you selected the right repository and branch. For a fresh device
  set up with a different password, preserve its local edits first. Use
  a fresh notebook with the matching password and copy edits through the
  editor. There is no in-place password change. To start a separate
  notebook with a new password, create it in an empty directory and use a
  fresh repository. Copy the notes you want to keep through the editor.
- **Missing image.** Check that the referenced file is available under
  `notes/images/`. Restore a complete matching copy in a separate folder
  if the original is missing. A broken link can prevent a complete export.
- **Cached Git object damaged.** On desktop, close Dense Notes. Move the
  affected `git/<hash>.cache` directory outside the notebook and reopen.
  Keep the corresponding `.base` and any `.pending` file for detecting
  offline changes and confirming the last push.
  A new fetch rebuilds the encrypted cache.
- **Offline or push rejected.** Edits survive a restart. Reconnect and run
  sync again. If the push still fails, check the branch and write access.
  Dense Notes never force pushes.
- **SSH key error.** Select the private key file, keep it readable only by
  your account and confirm that its public key has repository access.
- **Host key mismatch.** Confirm the address, port and fingerprint with the
  host operator. The app keeps local trust records under `ssh/` in the
  notebook folder. Preserve them until the operator confirms a key change.
- **Branch disappeared or history changed.** Sync stops to preserve local
  data. Restore the original branch and history or choose a fresh branch
  to publish the local notebook.
- **Invalid note file.** Check that the repository's `notes/` directory
  contains only regular Dense Notes files. Restore malformed files from a
  known good copy and check the IDs against their filenames.

[git]: https://pkg.go.dev/github.com/go-git/go-git/v5/plumbing/transport/ssh
