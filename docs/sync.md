# Sync, backups and recovery

You can write, search and reopen notes offline with both services turned off.
Dense Notes saves edits locally. Git is the only way the app syncs between
devices. Google Drive can keep a separate ZIP backup, even without Git.

**Notes, Git history and ZIP backups are plaintext.** Anyone with access can
read the contents, including archived and trashed notes. Permanent deletion
leaves earlier commits and backups intact. Dense Notes does not implement
Standard Notes end-to-end encryption or import encrypted Standard Notes data.

## Set up Git sync

Dense Notes connects directly to your repository through [go-git over SSH][git].
It needs neither a system Git executable nor a running application server.

1. Create a private repository, ideally empty. Reserve its `notes/` directory
   for Dense Notes. The app preserves unrelated files outside that directory.
2. Give each device its own SSH key with read and write access limited to this
   repository. Dense Notes requires a key without a passphrase. Keep the
   private key outside the repository. Register only the public key with the
   Git host.
3. Open **Settings**. Under **SSH repository**, enter the SSH address, such as
   `git@host:owner/notes.git` or `ssh://git@host:2222/owner/notes.git`.
   Choose the same **Branch** on every device. The default is `main`.
4. On desktop, enter the **Private key** path or choose **Browse**. On
   Android, tap **Import private key**. Android copies the file into private
   app storage.
5. Get the **host fingerprint** from the Git host operator through a trusted
   channel. Use the host's Ed25519 fingerprint when available. Enter the
   complete value starting with `SHA256:`. Your device's public key has a
   different fingerprint. Android requires the host fingerprint. Desktop can
   also use a verified entry in OpenSSH `known_hosts` for the host and port
   if you leave the field blank.
6. Choose **Save settings** on desktop or **Save** on Android. Check that
   Git shows **Updated**. Repeat on the next device. Its existing local
   notes will join the same notebook.

To stop future syncs, clear **SSH repository** and save. Local notes stay in
place. Changing repositories or branches can publish your current notes to
the new destination.

### When updates run

Both jobs run at launch, when you save settings and on manual request.
While the app runs, Git also checks every minute and after three seconds
without an edit. Drive checks every ten minutes and after 15 seconds without
an edit. Android can suspend this work until the app runs again.

To run both enabled jobs now, use the sync button beside **Settings** on
desktop, press Ctrl+S or ⌘S, or tap **Sync now** in the Android note list.
Desktop shows separate Git and Drive results in the sidebar. The sync button
opens the full details. Android shows both results in **Settings**.

### Resolve a conflict

Git sync compares note IDs against the last shared revision. Changes to
different notes merge automatically. If two devices changed the same note,
Dense Notes keeps both versions and labels one **(conflict copy)**. An edit
wins over a concurrent permanent deletion.

Search for `conflict copy`, compare the two notes, and combine the text you
want to keep in one of them. Move the other to Trash. Run sync and check the
result on your other device before permanently deleting the extra copy.

## Optional Google Drive backup

Enable backup separately on each device that should write a ZIP. **Give each
device a separate destination** so it cannot overwrite another device's
snapshot. Drive failures leave editing and Git sync available. Dense Notes
never reads notes back from Drive.

### Desktop

1. Install rclone and run `rclone config`. Create a remote of type `drive`
   and complete [Google Drive authorization][drive]. If several desktops
   use the same account, give each remote its own Drive root folder.
2. Run `rclone listremotes --long` to check the name and type. In
   **Settings**, enter only the name in **Drive remote**, such as `mydrive`.
   Omit the colon and any path. Choose **Save settings**.
3. Check Drive for `Dense Notes/YYYY-MM-DD.zip`. Each [one-way copy][copy]
   updates the current day's ZIP. Earlier days' files remain in Drive.

Clear **Drive remote** and save to disable backup.

### Android

1. Install Google Drive and sign in. In Dense Notes, open **Settings** and
   tap **Choose backup file**.
2. In the [Android document picker][os], select Google Drive and create a
   dedicated ZIP file. Return to Dense Notes and tap **Save**.
3. Verify the ZIP appears in Drive. Android rewrites that one file for each
   backup. **Updated** means the document provider accepted the write.
   Drive may finish uploading later. A failed write can leave a partial ZIP.

To switch files or stop backups, tap **Change backup file** or
**Disable backup**, then **Save**.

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

Each `notes/<uuid>.md` file contains UTF-8 text. One JSON object between
two `---` lines records the ID, title, timestamps, tags and flags. The
Markdown body follows. The ID must match the filename. Close the app before
making manual changes to these files.

The ZIP contains only `notes/*.md`. Keys, settings and the separate bare Git
cache stay on the device. Use Git history to find earlier versions of a note.

### Restore a ZIP safely

1. Download a copy of the ZIP. Keep your current notebook intact. Check the
   archive opens and contains only regular Markdown files under `notes/`.
   If it is incomplete, try an earlier backup or Git history.
2. Extract into a new, empty folder on desktop. For example, create
   `Recovered` in your home folder and verify it contains `notes/` directly.
3. Launch Dense Notes with `DENSE_NOTES_HOME` pointing to `Recovered`.
   Leave Git and Drive disabled while reviewing the restored notes.
4. For individual notes, copy the Markdown bodies into new notes in the
   original notebook. To keep the whole recovered notebook separate, use a
   fresh private repository or branch. Connecting to the original branch
   merges the restored notes with its current contents.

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

- **Offline or push rejected.** Edits survive a restart. Reconnect and run
  sync again. If the push still fails, check the branch and write access.
  Dense Notes never force pushes.
- **SSH key error.** Select the private key file, keep it readable only by
  your account and confirm that its public key has repository access.
- **Host key mismatch.** Confirm the address, port and fingerprint with the
  host operator before changing the saved fingerprint or `known_hosts`.
- **Branch disappeared or history changed.** Sync stops to preserve local
  data. Restore the original branch and history or choose a fresh branch
  to publish the local notebook.
- **Invalid note file.** Check that the repository's `notes/` directory
  contains only regular Dense Notes files. Restore malformed files from a
  known good copy and check the IDs against their filenames.
- **Drive failed.** On desktop, confirm rclone can find the authorized
  `drive` remote under the account running Dense Notes. On Android, choose
  a new backup file if access has expired. An empty notebook produces no ZIP.

[git]: https://pkg.go.dev/github.com/go-git/go-git/v5/plumbing/transport/ssh
[drive]: https://rclone.org/drive/
[copy]: https://rclone.org/commands/rclone_copyto/
[os]: https://developer.android.com/training/data-storage/shared/documents-files
