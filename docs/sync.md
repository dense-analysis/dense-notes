# Sync, backups and recovery

You can write, search and reopen notes offline with both services turned off.
Dense Notes saves edits locally. Git is the only way the app syncs between
devices. Google Drive can keep a separate ZIP backup, even without Git.

## Protect your notes

On first launch, choose a unique password of at least 12 characters. Use a
long generated password or passphrase. Save it in a password manager before
you encrypt the notebook. **There is no reset or recovery key.** Spaces
and capitalization matter. Enter the same password on every device that
will share a Git branch, including devices that start offline.

- On desktop, paste or auto-type into the focused password field. Enter
  moves to confirmation during setup and submits the last field. An
  existing notebook can also accept one line from a pipe with
  `--password-stdin`. A piped unlock bypasses automatic unlock and leaves
  saved credentials unchanged. Keep passwords out of shell history.
- Android marks the password fields for system Autofill. A compatible
  password manager may offer to generate, save or fill the password.
  If it doesn't, save an entry for Dense Notes and paste from it.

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

On desktop, choose the sync icon to check both destinations. If neither
is set up, **Open Settings** leads to the repository and backup options.
You can also close the dialog and continue working offline.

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
3. Open **Settings**. Under **SSH repository**, enter the SSH address, such as
   `git@host:owner/notes.git` or `ssh://git@host:2222/owner/notes.git`.
   Choose the same **Branch** on every device. The default is `main`.
4. On desktop, enter the **Private key** path or choose **Browse**. On
   Android, tap **Import SSH key**. Android copies the file into private
   app storage.
5. Check the address and use a trusted network for the first connection.
   Choose **Save settings** on desktop or **Save** on Android. Check that
   Git shows **Updated**. Repeat on the next device. Its existing local
   notes will join the same notebook.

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
another provider, sync completely and take an encrypted backup. Connect
the unlocked notebook to a fresh repository to publish its local copy.

[lfs]: https://git-lfs.com/

### When updates run

Local saves take effect immediately. After unlock the app checks both
enabled destinations. Saving settings contacts the destination you changed.
Changing Trash retention only schedules network work if notes expire.

- Git checks for incoming changes every five minutes while idle. It waits
  for a 12-second pause in editing, leaving at least 30 seconds after the
  previous automatic run. Continuous edits get a turn after one minute.
  An idle device can take up to five minutes to see another device's edits.
- Drive checks every ten minutes and after 15 seconds without an edit.
- After a failure, the affected worker retries after one minute, then two,
  then four, up to its usual polling interval. Manual sync skips the wait.
  Android can suspend background work until the app runs again.

To run both enabled jobs now, use the sync button beside **Settings** on
desktop, press Ctrl+S or ⌘S, or tap **Sync now** in the Android note list.
Desktop shows separate Git and Drive results in the sidebar. The sync button
opens the full details. Android shows both results in **Settings**.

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
existing backups or local encrypted image files. Both ZIP exports and
automatic backups contain the current notes and their linked images only.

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
2. On desktop, select **Choose folder**, pick a destination and choose
   **Export here**. The app creates a new dated ZIP with a unique suffix.
   On Android, tap **Choose file** and create a new ZIP in the system
   document picker. Use a separate location from your automatic backup.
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
Keep exports out of the live notebook directory. For an automatic backup,
follow the [encrypted recovery instructions](#restore-a-zip-safely).

## Optional Google Drive backup

Enable backup separately on each device. Direct backup creates a
`Dense Notes` folder followed by eight characters unique to that
installation. It updates `YYYY-MM-DD.zip` for the current day and leaves
previous days in place. Check available Drive space periodically.

Only encrypted snapshots go to Drive. The app checks folder and file
metadata and never downloads notes from Drive. Use Git for two-way sync.
Drive failures leave editing and Git sync available.

### Desktop

1. Open **Settings → Connect Google Drive → Sign in with Google**.
2. Choose a Google account in your browser and approve access. Return
   to Dense Notes and choose **Save settings**.
3. Look for **Updated** and the new dated ZIP in Drive. Subsequent
   uploads can renew access without opening a browser.

**Other options** leads to system accounts and folders. Builds without
[a Google desktop registration](build.md#google-drive-registration) open
these options directly.

- **Linux with [GNOME Online Accounts][goa]**. Choose **Sign in to Google**
  if offered. Enable **Files** for your account, return to Dense Notes,
  select **Refresh**, choose the account and save.
- **Windows and macOS**. Sign in to [Google Drive for desktop][drive].
  Select **Refresh**, choose **My Drive** and save.
- **Any desktop with a mounted or synced Drive**. Select **Choose Drive
  folder** and choose a folder inside Google Drive. This also works when
  Online Accounts lacks **Files**, as on [some Linux systems][linux].
  A local folder alone keeps copies on this computer. **Updated** confirms
  a local write. Check that the Drive client has finished uploading.

### Android

1. Open **Settings → Connect Google Drive**. Choose the Google account
   for backups and approve access through Android.
2. Tap **Save**. Check the Drive status and look for the dated ZIP.
   Use **Reconnect or switch** to change accounts.

Direct sign-in requires Google Play services, a Google account and a
[registered app signature](build.md#google-drive-registration). If
sign-in is unavailable, **Choose backup file** or **Use a backup file
instead** opens the [system picker][os]. This fallback replaces a single
ZIP on each backup. **Updated** means the provider accepted the write.
A failed write can leave a partial file. Keep a separate recovery copy.

### Disconnecting

Choose **Turn off** in Settings and save to stop backups on this device.
Desktop removes the saved local Google grant. Android manages account
access for you. Existing Drive files stay in place. To revoke access
across the Google project, review [Google connections][connections].
Reconnect from Settings if Google expires or revokes access.

[connections]: https://myaccount.google.com/connections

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

For a complete local copy, close the app and keep the encrypted
`history/` directory beside `notes/`. Git stores its own version tree
under `notes/history/` using the repository vault. Sync to a fresh
notebook to load it. Copying that tree into local `history/` will fail.
If a local version cannot be authenticated, keep the notebook intact.
Recover the matching files from a good local copy or sync the repository
into a separate notebook. Check the current note for unsynced edits.

An automatic backup contains the encrypted note files and their vault
header. The ZIP directory itself is readable. Keys, settings and Git
caches stay on the device. For an older Git version, extract the whole
`notes/` directory from one revision into a new folder and follow the
review steps below. If the revision used LFS, use a checkout with the
actual objects downloaded. A Git archive with just the small pointer
files cannot restore those images. Automatic backups include full copies.

### Restore a ZIP safely

1. Download a copy of the ZIP. Keep your current notebook intact. Check the
   archive contains only regular note files, optional `images/` files
   and the matching `vault` under `notes/`. If an encrypted backup is
   incomplete, try an earlier backup or Git revision. A manual plaintext
   export cannot be opened as an encrypted notebook.
2. Extract into a new, empty folder on desktop. For example, create
   `Recovered` in your home folder and verify it contains `notes/` directly.
3. Launch Dense Notes with `DENSE_NOTES_HOME` pointing to `Recovered`.
   Unlock with the original password. Leave Git and Drive off while
   reviewing.
4. For individual notes, copy the Markdown bodies into new notes in the
   original notebook using the editor. Reattach images from a plaintext
   export of the recovered notes. To keep the recovered notebook
   separate, use a fresh private repository or branch. Connecting to the
   original branch merges the restored notes with its current contents.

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
  good backup or Git revision. Keep the current files for recovery.
- **Git password error.** Sync stops before merging or pushing. Verify
  that you selected the right repository and branch. For a fresh device
  set up with a different password, preserve its local edits first. Use
  a fresh notebook with the matching password and copy edits through the
  editor. There is no in-place password change. To start a separate
  notebook with a new password, create it in an empty directory and use a
  fresh repository. Copy the notes you want to keep through the editor.
- **Missing image.** Check that the referenced file is available under
  `notes/images/`. Restore a complete matching backup in a separate folder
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
- **Drive failed.** Check the account, file access and remaining space.
  Reconnect the account or choose a new backup destination. An empty
  notebook produces no ZIP.

[git]: https://pkg.go.dev/github.com/go-git/go-git/v5/plumbing/transport/ssh
[goa]: https://www.gnome.org/online-accounts-privacy-policy/
[drive]: https://support.google.com/drive/answer/10838124?hl=en
[linux]: https://discourse.gnome.org/t/google-drive-in-gnome-50/34417
[os]: https://developer.android.com/training/data-storage/shared/documents-files
