# Writing and organizing notes

[Protect your notes](sync.md#protect-your-notes) and unlock the notebook.
If a note shows **Conflict**, [compare versions](sync.md#resolve-a-conflict)
and choose the ones to keep.

Open **Welcome to Dense Notes** to try the editor on a sample trip.
You can change the checklist, route table, picture and Mermaid diagram
in that note. It saves and syncs like your other notes. An update can
refresh an untouched sample. Your edits and deletions stay in place.

Start with **All notes** and choose **+**. Give the note a title such as
`Island weekend`, add a tag such as `Travel` and write in the body. Dense
Notes saves changes on this device as you type, even offline. Look for
**Saved locally** before closing the app.

- **Desktop** has three panes. Select a view or tag on the left, choose a
  note in the middle and work on the right. Drag the dividers to make more
  room. Press Enter in the title field to move to the body.
- **Android** shows one pane at a time. Tap a note to open it. Tap the back
  arrow to return to the list. To choose a view or tag, tap the menu or the
  current view name. The drawer shows the same categories, counts and
  tag icons as the desktop sidebar. Use **Back** to
  [revisit notes and lists](#find-and-organize-notes) and Home to leave
  the app.

Each note has a one-line title. The second line shows the local date and
time of the last edit and the tags that fit. Open the note for the full
set. The untouched guide has no personal edit time yet. A small ring next
to a title shows how many tasks are complete.

## Edit formatted text

The formatting toolbar offers **Checklist** and **Table**. On Android it
stays above the note as you scroll. Type other formatting directly.
Try typing `*lake` and then one more asterisk. The markers disappear and
**lake** turns bold.
Click or tap inside the word to change it while it stays formatted.

| Type | Result |
| --- | --- |
| `*lake*` or `**lake**` | **lake** |
| `_north dock_` | *north dock* |
| `~~cancelled~~` | ~~cancelled~~ |
| `` `ticket` `` | `ticket` |
| `## Packing` | A second-level heading |
| `- Canoe` | A bulleted item |

In formatted mode, typing `*lake*` saves `**lake**` in Markdown. This also
works in checklist items and table cells. Existing notes, pasted Markdown
and text entered in source mode follow standard Markdown rules, so a
single pair of asterisks there still means italics.

To change an existing heading, put the cursor before its first letter
in **Formatted** mode. Type one to six `#` characters, then press Space.
For example, typing `## ` changes a level four heading to level two.
You can edit the hashes before pressing Space. The title and its formatting
stay in place. A word like `#travel` stays part of the title.

Press Enter to insert a line at the cursor, even with more text below.
Press it again to add a blank line. Click or tap an empty line to write
there. Splitting a styled word keeps both parts formatted. Backspace at
the start of the second half joins the word and keeps its formatting.
On Android, keep pressing Backspace to delete blank lines and continue
into the previous paragraph without reopening the keyboard. At the start
of a heading or a list item with text, the first press removes its
formatting. Backspace on an empty checklist item removes the row,
whether the box is checked or unchecked.

On desktop, the up and down arrows follow the visible lines, including
wrapped headings. An unfinished marker stays visible until it pairs with
a closing marker. Inside fenced code and Mermaid blocks the same characters
stay literal.

Some Markdown readers turn a single newline into a space. Use a blank
line to start a separate paragraph when sharing Markdown with other apps.

Click or tap a different block to finish editing the previous one.
On Android, tapping a visible line moves the cursor without scrolling
back to the start of the note. Dismiss the keyboard to finish editing.
On desktop press Escape to finish and move to the end of the note.

Choose **Markdown** to edit the whole file as source. Choose **Formatted**
to return. Both modes save the same Markdown. Opening a different note
starts in formatted mode.
You can scroll past the last line to leave room for the cursor above
the bottom edge. The extra space adds no text to your note.

## Undo, redo and restore

The curved arrows beside the formatting controls undo and redo changes
to this note. Use Ctrl+Z to undo and Ctrl+Shift+Z or Ctrl+Y to redo.
Use Command in place of Ctrl on macOS. Consecutive typing can count as
one change. A new edit clears redo.

These actions cover text, title, tags, pinning, checklists, tables,
pictures, archive and Trash. If the note moved, reopen it in its new
view. Each recently edited note keeps up to 150 undo steps in memory
while you switch notes. A restart or a new version from another device
can clear them. Use **Trash** to recover a discarded conflict copy.
Permanent deletion cannot be undone.

Open **… → Version history** and choose a date to see the formatted
note, including its title, tags, status, checklists and pictures. Select
**Current version** to compare. Choose **Markdown** to inspect or copy
the source. The preview is read-only.

On desktop and wide Android screens, the list sits beside the preview.
On a phone, tap a version to see it. Back returns to the list, then to
your note.

**Restore version** saves the selected snapshot as a new edit. It also
restores the pin, archive and Trash status. You can undo the restore.
If the note changed during review, reopen its history.

Saved versions work offline and [sync with Git](sync.md#saved-versions).

## Start a code block

Type three backticks or three tildes at the start of a line. You can
include a language, as in ```` ```python ```` or `~~~typescript`.
Press Enter at the end of that line. The editor puts the cursor inside
the block and adds a matching closing line if one is missing.

This works in both modes. To continue writing below the block, move to
the end of its closing line and press Enter.

## Make a checklist

Choose **Checklist** on a blank line and type a task. Ticking the checkbox
crosses out the task, even while you edit it. Untick it to clear the strike.
Any text you crossed out yourself with `~~` stays crossed out.

Press Enter to continue a bulleted list, numbered list or checklist.
The next task starts unchecked. The previous task keeps its checkmark.
In the formatted editor, typing just `*`, `-`, `1.` or `- [ ]` and pressing
Enter keeps the first item empty and puts the cursor in the second.
Press Enter on a later empty item to leave the list. On Android the
keyboard stays open so you can keep typing.

To make tasks from existing text, select the lines and choose **Checklist**.
Click or tap a checkbox to mark the task complete. The ring in the note
list fills as you go. It disappears when there are no tasks.

Place the cursor in a checklist, bulleted list or numbered list to see
the indent controls. The right arrow nests the item under the previous
item. The left arrow moves it out one level. Select several items to
move them together. On narrow screens, swipe the Android toolbar sideways
to reach the other controls.

On desktop and Android, place the cursor in a checklist and open **Tasks**.
The menu applies to that checklist, including nested tasks. A blank line
separates checklists.

- **Check all** marks every task complete.
- **Uncheck all** resets every box so you can reuse the list.
- **Clear checked** removes completed tasks. Unchecked items under a
  removed task move up.

**Undo** reverses the whole action in one step. You can also undo and
redo individual checkbox changes.

## Edit a table

Choose **Table** to insert a small grid. Type column names in the first
row and values below. Click or tap a cell to edit it in place. The
rest of the table stays visible. The same controls work on tables pasted
from a browser or written in Markdown.

- **+ Row** inserts a row below the current cell. **+ Column** adds a
  column to its right. Choose **Remove** for the current row or column.
  Keep the header and at least one column.
- On desktop use Tab to advance and Shift+Tab to go back. Tab in the
  last cell adds another row. Press Enter to move down.
- On Android use **Next** on the keyboard to advance. Swipe across a
  wide table to see more columns.
- Choose **Done** to return to the normal toolbar.

On desktop, scroll up or down over any cell to move through the note,
including while editing. Scroll sideways to see the rest of a wide table.

If a row has more cells than the header, the editor falls back to editing
the table as Markdown so you can fix the extra cells without losing data.

## Add and view pictures

On Android, tap **Share** on a screenshot or select one or more pictures
in another app. Choose **Dense Notes** and unlock your notebook if asked.
Tap **New note** or search for a note in **All notes** and tap its row.
To cancel, tap **×** or go back before choosing a note.

Dense Notes saves the pictures locally and opens the editor. The pictures
go at the end of the note or just before an unfinished code block.
**Undo** removes the whole batch.

If a note changes during import, choose a destination again. If Android
cannot read a picture, check the file type and size, then share it again.

Drop image files on the note or open the note menu **…** and choose
**Insert image**. On Android, drag from an app that supports sharing files
across windows or use the system picker. Dense Notes saves an encrypted
copy before adding the link. The original file stays where it was.
If Android reopens the note while you choose a picture, Dense Notes checks
that the saved insertion point still belongs to this version of the note.
If the note changed, place the cursor again and choose the picture again.
If the cursor is in a table or a fenced block, the picture goes after
that block. With an unfinished fence, it goes before the opening line.

On native Wayland, drop files anywhere in the window with a note open.
They go after the active block, or at the end of the note if you have
not started editing. In **Markdown**, they go below the cursor's line.
Drag files from a file manager. If an app offers only image pixels,
save the image to a file and use **Insert image**.

- Drag a corner in the note to resize the picture. Its shape stays the
  same. Its width follows the note when you resize the window.
- Drag the middle of the picture to move it between blocks. On a touch
  screen, press and hold first so an ordinary swipe still scrolls.
  On desktop, press Escape during a drag to cancel it.
- Click or tap to enlarge a picture. Hold Ctrl and scroll over the image
  to zoom. Drag to pan. On Android the picture opens full screen. Pinch
  or double-tap to zoom. Tap once to show or hide the bottom toolbar.
  System Back returns to the note. Zoom leaves the note unchanged.
- On Android, tap the bin or press Delete. Confirm **Remove from note**.
  Cancel or Back keeps the picture. On desktop, Delete or the remove
  action removes the link immediately. Undo restores it. Other notes,
  saved versions, exports and earlier commits can still contain the
  original.

Use JPEG, PNG, GIF, WebP, BMP or TIFF files up to 20 MiB and 24 megapixels
each. The app displays still previews and preserves the original bytes,
including embedded photo metadata. Keep each image on its own line for
the inline viewer. Links to remote images never trigger downloads.

## Draw a Mermaid diagram

Type or paste a fenced Markdown block starting with three backticks and
`mermaid`. Try this [flowchart][flow].

~~~~markdown
```mermaid
flowchart LR
    A[Pack] --> B[Catch ferry]
    B --> C[Visit museum]
```
~~~~

Formatted mode displays the diagram. Click or tap it to zoom and pan.
Choose **Edit source** to change the Mermaid text. Leave the block to see
the updated drawing. Use **Copy image** in the enlarged view to paste
the entire rendering into a document. Desktop also accepts Ctrl+C or
Command+C there. In **Markdown**, select and copy the fenced source
to paste the code instead. On Android, paste the image before closing
Dense Notes or replacing the clipboard.

Previews work offline. The renderer covers common diagram types including
flowcharts, sequences, classes, states, pie charts and mind maps. If a
diagram is too large, unsupported or incomplete, you can still edit the
original text. Plaintext export keeps the Mermaid syntax in the note.

[flow]: https://mermaid.js.org/syntax/flowchart.html

## Try a Markdown example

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

Check **Pack lunch**. The half-filled ring in the list fills completely.
The source now reads `- [x] Pack lunch`. Select
the time next to **Museum** and change it. Dense Notes maintains the
column dividers and the row of dashes under the headings.

Both clients use [Goldmark](https://github.com/yuin/goldmark) to read
GitHub Flavored Markdown and footnotes. They also recognize bare web
addresses. Only HTTP, HTTPS and email links can open in other apps.
The editor never runs HTML or downloads remote images. An image appears
as a link using its description unless it is a local Dense Notes image.

## Select and copy

Drag over text on desktop, or hold Shift and click or use the arrow
keys to extend the selection. On Android, press and hold a word, then
adjust the selection handles. Delete, cut or type over selected text.
Drag a handle across list items and paragraphs in either direction.
A selection started inside a table cell stays in that cell. To select
the entire note body, use **… → Select all** or **Select all** on the
text menu. The note menu works even before you place the cursor.

**Formatted** copies HTML for rich text destinations, including emphasis,
lists and tables. A selection containing a diagram embeds its drawing in
the HTML. For a diagram alone, Dense Notes also offers an image format.
**Markdown** copies the selected text exactly as written, including
formatting marks. The receiving app decides which format to use.
Clipboard data can leave the encrypted notebook. Take care when copying
sensitive material, especially with clipboard history enabled.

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
- **Android** accepts [pictures](#add-and-view-pictures) and text from
  another app's share menu. For text, choose **Dense Notes**, review the
  excerpt and tap **Add note**. To send the Markdown body to another app,
  open **…** and choose **Share Markdown**.

## Screenshots and screen recordings

Dense Notes allows screenshots and screen recordings by default, including
after an upgrade. Check which notes are visible before sharing your screen.

On Android and Windows, open **Settings**, tick **Block screenshots and
screen recordings** and choose **Save**. Clear the checkbox and save to
allow capture again. This choice stays on this device. Protection depends
on the operating system and the recording tool. Linux and macOS have no
equivalent switch in Dense Notes.

## Find and organize notes

On Android, **Back** or the editor arrow returns to the list where you
opened the note. From the list, **Back** closes an open drawer or clears
a search first. Keep pressing **Back** to revisit earlier notes, views
and tags. The app remembers your search and list position for each visit.

For example, open a packing list in **Pinned**, go back to **Pinned**,
then choose the **Travel** tag and open a map. Press **Back** to see
**Travel**, again to reopen the packing list and again to see **Pinned**.
At the start of the history, **Back** leaves **All notes** open.
Restarting the app clears this history.

**Search notes** looks for all your words in the current view. They can
appear in any order, even across the title, body and tags. For example,
both `songs myself` and `myself songs` find **I write songs for myself**.
You can type part of a word. Search ignores letter case.

Notes with more of your words in the title come first. Whole title words
and phrases rank higher. Among equally good matches, pinned notes come
first, followed by the usual sort order. Clear the search to return to
the full list. Switching views also clears the search. If a note is
missing from **All notes**, check **Archived** and **Trash** separately.

- On desktop, type a tag and press Enter, type a comma or click away.
  Use the down arrow to pick an existing tag. Click a tag name to edit it
  on this note, or click its × to remove it.
- On Android, choose **+ Add tag** and type a name or pick a suggestion.
  Tap an existing tag to edit or remove it.
- A leading `#` is optional. Select **Travel** and choose **+** to start
  another note with that tag. **Untagged** shows active notes without tags.
- Use the pin icon at the top of a note to keep it first when browsing.
  The **Pinned** view shows just those active notes.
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
  and existing copies intact.

On desktop, **Archive** and **Move to trash** keep your current view
and search. The next note opens, or the previous one if you moved the
last note in the list. If no notes remain, the editor clears.

Trash keeps notes for **30 days** by default. Change **Settings** to keep
them for at least **1 day**. Shortening the period can delete old notes
as soon as you save. Editing a trashed note restarts its timer. Cleanup
runs locally and the deletion travels to other devices through Git.

## Desktop shortcuts

| Action | Windows and Linux | macOS |
| --- | --- | --- |
| New note | Ctrl+N | ⌘N |
| Search | Ctrl+F | ⌘F |
| Bold | Ctrl+B | ⌘B |
| Italic | Ctrl+I | ⌘I |
| Toggle Markdown source | Ctrl+E | ⌘E |
| Run Git sync now | Ctrl+S | ⌘S |
| Settings | Ctrl+, | ⌘, |

Use [Export plaintext ZIP](sync.md#export-all-notes-as-plaintext) to take
a readable copy of all your Markdown files, including Trash. Choose
[Import ZIP](import.md) in Settings to add notes from an export.

Local saving is automatic. See [Sync and recovery](sync.md) to connect a
Git repository over SSH or recover an earlier copy.
