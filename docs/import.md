# Import notes from a ZIP

If you already have a [plaintext export](sync.md#export-all-notes-as-plaintext),
use it as it is. You can import offline. You only need the password that
opens the destination notebook.

1. Open **Settings → Import ZIP → Choose file**.
2. Select the ZIP in the file picker and confirm. Keep Dense Notes open.
3. Check the totals. Close Settings and look in **All notes**, **Archived**
   or **Trash**. If you see **Conflict**, [review both versions][conflict].

Dense Notes encrypts the imported files on this device and syncs the
new notes if you have configured Git. **The original ZIP stays readable.**
Keep it private, outside your notebook. For a copy protected by the
notebook password, see [local files and recovery][local].

[local]: sync.md#local-files-and-recovery
[conflict]: sync.md#resolve-a-conflict

## What happens to my notes?

- Import adds notes. It leaves existing notes, version history and settings
  in place. Matching titles are fine. An ID identifies a note.
- Reimporting an unchanged note with the same ID skips it, even if its
  dates changed. If the title, body, tags or status differ, Dense Notes
  keeps both copies. You choose which to keep.
- An export includes archived notes, unresolved conflicts and Trash.
  Newly imported items in Trash get a full retention period. Import adds
  the current versions only. It does not reconstruct previous edits.
- A missing image, invalid note or damaged ZIP stops validation before
  notes are added. If interrupted, reopen the notebook and retry with
  the same ZIP. Keep the same IDs when correcting an archive.

## Prompt for a conversion agent

1. Open **Settings → Import ZIP → Copy prompt**. You can also copy
   [the prompt text](../packages/notebook/import-prompt.txt) directly.
   This copies instructions only. Dense Notes sends nothing to an agent.
2. Paste into an agent you trust with your notes. Replace
   `<source folder>` and `<output file>` with the paths you want.
   For private material, choose an agent that runs locally.
3. Check the conversion report and keep the ID mapping with the source
   files. Import the resulting ZIP using the steps above.

## Smallest working example

Save this as `notes/831f9655-4b7c-4366-9dba-fd38ae94ed48.md` and ZIP
the `notes` folder. Start with the first dash. Keep the JSON on one line.

```markdown
---
{"ID":"831f9655-4b7c-4366-9dba-fd38ae94ed48","Title":"Packing","Tags":["Trip"]}
---
- [x] Book train tickets
- [ ] Pack a charger
```

The ID in the header must match the filename. You can use LF or CRLF.
Use a new ID for each independent note. If both dates are missing they
default to import time. Status flags default to false. Existing exports
may also contain `ConflictOf` and `TrashedAt`. Leave those fields alone.
If you are preparing notes from another app, omit them.

Store a referenced picture under `notes/images/`. For example, a PNG
with ID `6fa81747-29da-4587-8c20-79c0f74bf564` can appear in the body as

```markdown
![Map](images/6fa81747-29da-4587-8c20-79c0f74bf564.png "width=75%")
```

A picture ID must always identify the same bytes. If a picture has
changed, give it a fresh UUID and update every link that should use it.

## Large imports

The limits per ZIP are 100,000 entries, 64 MiB per Markdown file,
256 MiB for all Markdown files and 8 GiB of pictures, measured before
compression. Split larger collections and include each batch's linked
images. Leave room for the new encrypted files. On Android, if a document
provider only offers a stream and the ZIP exceeds 64 MiB, save it to
**Downloads** and choose that local file.
