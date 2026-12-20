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

Enable backup separately on each device. Drive failures leave editing and
Git sync available. Dense Notes never reads notes back from Drive.

### Desktop

Open **Settings → Connect Google Drive**. Use the option for your system.

- **Linux with [GNOME Online Accounts][goa]**. Select **Sign in to Google**
  if offered. Enable **Files** for your account and return to Dense Notes.
  Select **Refresh** and choose the Google account. The system handles
  consent and password entry. Dense Notes requests an access token from
  the system when uploading and stores only the account ID.
- **Windows and macOS**. Choose **Get Drive for desktop** if necessary.
  Sign in to [Google Drive for desktop][drive], return to Dense Notes,
  select **Refresh** and choose **My Drive**.
- **Any desktop with a mounted or synced Drive**. Select **Choose Drive
  folder** and pick a folder inside Google Drive. Use this option if
  Online Accounts lacks **Files**, as on [some Linux systems][linux].
  An ordinary local folder only creates local copies. On systems without
  Google file access, a Drive mount or folder provider is required.

Choose **Save settings**. Look in Drive for a folder named `Dense Notes`
followed by eight characters unique to this notebook. Each backup updates
`YYYY-MM-DD.zip` for the current day. Previous days remain in Drive.
With a synced folder, **Updated** confirms the local write. Check Drive
for the completed upload. To disable backup, select **Turn off** and save.
If upgrading from a named backup destination, reconnect once in Settings.

### Android

1. Install Google Drive and sign in. In Dense Notes, open **Settings** and
   tap **Choose Google Drive**.
2. In the [Android document picker][os], select Google Drive and create a
   dedicated ZIP file. Return to Dense Notes and tap **Save**.
3. Verify the ZIP appears in Drive. Android rewrites that one file for each
   backup. **Updated** means the document provider accepted the write.
   Drive may finish uploading later. A failed write can leave a partial ZIP.

To switch files or stop backups, tap **Change backup file** or
**Turn off**, then **Save**.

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
