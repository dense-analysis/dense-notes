# Writing and organizing notes

[Protect your notes](sync.md#protect-your-notes) and unlock the notebook.
If a note shows **Conflict**, [compare versions](sync.md#resolve-a-conflict)
and choose the ones to keep.

Start with **All notes** and choose **+**. Give the note a title such as
`Island weekend`, add a tag such as `Travel` and write in the body. Dense
Notes saves changes on this device as you type, even offline. Look for
**Saved locally** before closing the app.

- **Desktop** has three panes. Select a view or tag on the left, choose a
  note in the middle and work on the right. Drag the dividers to make more
  room. Press Enter in the title field to move to the body.
- **Android** shows one pane at a time. Tap a note to open it. Tap the back
  arrow to return to the list. To choose a view or tag, tap the menu or the
  current view name.

## Edit formatted text

Start typing in a new note or select the paragraph, heading, list item or
table you want to change. That part of the note shows its Markdown syntax
and a cursor. The rest stays formatted. Click or tap a different block to
finish editing the previous one. On desktop press Escape to finish and move
to the end of the note. On Android dismiss the keyboard.

Choose **Markdown** to edit the whole file as source. Use it to select
text across blocks. Choose **Formatted** to return. Both modes save the
same Markdown. Opening a different note starts in formatted mode.

## Try a checklist and a table

Paste this example into the body and finish editing the paragraph.

```markdown
## Saturday

- [x] Book the ferry
- [ ] Pack lunch
  - Sandwiches
  - Fruit

| Stop | Time |
| --- | --- |
| Harbor | 09:15 |
| Museum | 10:30 |

Meet at the **north gate** near the ~~red~~ blue sign.[^gate]

> Keep the ticket code `A42` handy.

[Timetable](https://example.org/ferry)

[^gate]: The south gate is closed for repairs.
```

Check **Pack lunch**. The note summary changes from **1 of 2 checked**
to **2 of 2 checked**. The source now reads `- [x] Pack lunch`. To add
another task, start a line with `- [ ]` and a space. For a table, keep
the row of dashes below the column names. Select a cell to edit the table
in place. On Android swipe sideways across a wide table to see more columns.

Both clients use [Goldmark](https://github.com/yuin/goldmark) to read
GitHub Flavored Markdown and footnotes. They also recognize bare web
addresses. Only HTTP, HTTPS and email links can open in other apps.
The editor never runs HTML or downloads remote images. An image appears
as a link using its description.

## Paste and share

Copy a table or list from a browser or office app. Paste into
the note body. When the clipboard includes HTML, Dense Notes converts its
structure to Markdown and discards scripts, fonts, colors and other styles.
Plain Markdown stays editable. A pasted HTML fragment such as
`<p><strong>Bring lunch</strong></p>` becomes `**Bring lunch**`.

- On **desktop**, use **Copy Markdown** in the note menu to copy the body
  without the title or tags.
- **Linux** needs `xclip` on X11 or `wl-paste` from `wl-clipboard` on
  Wayland to read the HTML clipboard format. Plain text works without them.
- **Android** also accepts text from another app's share menu. Choose
  **Dense Notes**, review the excerpt and tap **Add note**. To send the
  Markdown body to another app, open **…** and choose **Share Markdown**.

## Find and organize notes

**Search notes** matches text in titles, bodies and tags within the current
view. It ignores letter case. Switching views clears the search. If a note
is missing from **All notes**, check **Archived** and **Trash** separately.

- On desktop, type a tag and press Enter, type a comma or click away.
  Use the down arrow to pick an existing tag. Click a tag name to edit it
  on this note, or click its × to remove it.
- On Android, choose **+ Add tag** and type a name or pick a suggestion.
  Tap an existing tag to edit or remove it.
- A leading `#` is optional. Select **Travel** and choose **+** to start
  another note with that tag. **Untagged** shows active notes without tags.
- Use the pin icon on desktop or **…** then **Pin** on Android. Pinned
  notes appear first. The **Pinned** view shows just those active notes.
  On desktop, the sort button beside **+** lets you order notes by last
  change, creation date or title.
- Open **…** for note actions. On desktop you can also right-click a note
  in the list. Choose **Duplicate** on desktop to reuse a checklist with
  the same tags.
- Choose **Archive** to put a note aside. Open it in **Archived** and choose
  **Unarchive** to bring it back.
- Choose **Move to trash** to remove a note from the list. In **Trash**, use
  **Restore** or confirm **Delete permanently**. Restoring an archived note
  returns it to **Archived**. Permanent deletion leaves earlier Git commits
  and existing backup copies intact.

Trash keeps notes for **30 days** by default. Change **Settings** to keep
them for at least **10 days**. Shortening the period can delete old notes
as soon as you save. Editing a trashed note restarts its timer. Cleanup
runs locally and the deletion travels to other devices through Git.

## Desktop shortcuts

| Action | Windows and Linux | macOS |
| --- | --- | --- |
| New note | Ctrl+N | ⌘N |
| Search | Ctrl+F | ⌘F |
| Toggle Markdown source | Ctrl+E | ⌘E |
| Run sync and backup now | Ctrl+S | ⌘S |
| Settings | Ctrl+, | ⌘, |

Use [Export plaintext ZIP](sync.md#export-all-notes-as-plaintext) to take
a readable copy of all your Markdown files, including Trash.

Local saving is automatic. See [Sync and recovery](sync.md) to connect a
Git repository over SSH, set up optional Google Drive backups or recover
an earlier copy.
