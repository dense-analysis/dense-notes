package app.densenotes

import android.app.AlertDialog
import android.app.Dialog
import android.content.ActivityNotFoundException
import android.content.Intent
import android.graphics.Rect
import android.graphics.Typeface
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.text.InputType
import android.text.SpannableString
import android.text.Spanned
import android.text.style.ImageSpan
import android.view.DragAndDropPermissions
import android.view.DragEvent
import android.view.inputmethod.EditorInfo
import android.view.inputmethod.InputMethodManager
import android.widget.EditText
import android.widget.LinearLayout
import android.widget.PopupMenu
import android.widget.ScrollView
import mobile.Mobile
import org.json.JSONArray
import org.json.JSONObject
import kotlin.concurrent.thread

// Use one line separator in the editor and in its image insertion snapshots.
// Retain the stored revision. Opening a Windows note alone must not save it.
internal fun JSONObject.forEditing() = apply {
    val source = getString("Text")
    if ("\r\n" in source) put("Text", source.replace("\r\n", "\n"))
}

// The system picker can outlive the editor. Keep the text comparison in
// memory only. After a restart, check the saved note's revision before
// using the old offset, even if a sync delivered the same timestamp.
internal class ImageTarget(note: JSONObject, val offset: Int) {
    private val id = note.getString("ID")
    private val text = note.getString("Text")

    fun matches(note: JSONObject) = id == note.getString("ID") && text == note.getString("Text")

    fun saveState(out: Bundle, note: JSONObject) {
        if (!matches(note)) return
        out.putInt("imageOffset", offset)
        out.putString("imageRevision", note.optString("Revision"))
    }

    companion object {
        fun restore(state: Bundle?, note: JSONObject): ImageTarget? {
            if (state == null || state.getString("imageRevision") != note.optString("Revision")) return null
            val offset = state.getInt("imageOffset", -1)
            return if (offset in 0..note.getString("Text").length) ImageTarget(note, offset) else null
        }
    }
}

internal class Editor(
    private val host: MainActivity, initial: JSONObject, state: Bundle? = null
) : LinearLayout(host) {
    private var note = initial.forEditing()
    private val client = host.client
    private var edits = host.edits.open(note)
    private val bar: EditorBar
    private val status get() = bar.status
    private val progress get() = bar.progress
    private val conflict = host.button("Resolve conflict", ::resolve).apply {
        symbol(R.drawable.ic_warning, danger)
        setTextColor(danger)
        visibility = if (note.optBoolean("HasConflict")) VISIBLE else GONE
    }
    private var picker: Dialog? = null
    private var version = -1L
    private var applying = false
    private var dirty = note.getLong("Updated") == 0L && note.getString("Text").isNotEmpty()
    private val saveLater = Runnable { flush() }

    private val body = MarkdownEditor(host, note.getString("Text"), client) { change("Text", it) }
    private var imageTarget = ImageTarget.restore(state, note)
    private var importing = false
    private var imageDrag = false
    private val scroll = object : ScrollView(host) {
        init { isFillViewport = true }

        // Keep a few lines below the caret, even with the keyboard open.
        // Only expand small focus requests, never a whole page of text.
        override fun computeScrollDeltaToGetChildRectOnScreen(rect: Rect): Int {
            val gap = minOf(height / 5, host.dp(80))
            if (!body.hasFocus() || rect.height() + gap >= height) {
                return super.computeScrollDeltaToGetChildRectOnScreen(rect)
            }
            val target = Rect(rect).apply { bottom += gap }
            return super.computeScrollDeltaToGetChildRectOnScreen(target)
        }
    }
    private val tags = TagEditor(host, { JSONArray(client.tags()).values() }) { change("Tags", it) }
    private val title = object : EditText(host, null, 0, R.style.NoteField) {
        override fun onTextContextMenuItem(id: Int): Boolean = when (id) {
            android.R.id.undo -> move(false)
            android.R.id.redo -> move(true)
            else -> super.onTextContextMenuItem(id)
        }
    }.apply {
        styleField(note.getString("Title"), "Title")
        background = null
        pad(0, 4)
        inputType = InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_FLAG_CAP_SENTENCES
        typeface = Typeface.DEFAULT_BOLD
        textSize = 24f
        imeOptions = EditorInfo.IME_ACTION_NEXT
        setOnFocusChangeListener { _, focused -> if (focused) body.finishBlock() }
        setOnEditorActionListener { _, action, _ ->
            if (action == EditorInfo.IME_ACTION_NEXT) {
                body.restore(body.markdown, body.caret, true)
                true
            } else false
        }
        watch { if (!applying) change("Title", text.toString()) }
    }

    init {
        orientation = VERTICAL
        body.onHistory = ::move
        if (state != null) {
            body.restore(state.getBoolean("markdown"), state.getInt("caret"), state.getBoolean("bodyFocus"))
        }
        bar = EditorBar(host, body, host::goBack, { toggle("Pinned") }, { move(it) }) { anchor ->
            if (flush()) actions(PopupMenu(host, anchor))
        }
        bar.update(note.getBoolean("Pinned"), edits)
        addView(bar)
        divider()
        addView(conflict)
        tags.showTags(note.optJSONArray("Tags").values())
        val content = host.column().apply {
            pad(18, 8)
            addView(title)
            addView(tags)
            divider()
            addView(body, LayoutParams(-1, -2, 1f))
        }
        scroll.addView(content)
        fill(scroll)
        if (state != null) scroll.post { scroll.scrollTo(0, state.getInt("scroll")) }
        status.setText(if (isNew()) R.string.new_note else R.string.saved_locally)
        updateProgress()
        if (dirty) flush()
        val titleCursor = state?.getInt("titleCursor", -1) ?: if (isNew()) 0 else -1
        if (titleCursor >= 0) title.post {
            if (title.isAttachedToWindow && !tags.editing) {
                title.requestFocus()
                title.setSelection(titleCursor.coerceAtMost(title.length()))
                host.getSystemService(InputMethodManager::class.java).showSoftInput(title, InputMethodManager.SHOW_IMPLICIT)
            }
        }
    }

    private fun isNew() = note.getLong("Updated") == 0L

    private fun updateProgress() {
        progress.text = Mobile.checklistSummary(note.getString("Text"))
        progress.visibility = if (progress.text.isEmpty()) GONE else VISIBLE
    }

    private fun view() = when {
        note.getBoolean("Trashed") -> "Trash"
        note.getBoolean("Archived") -> "Archived"
        else -> "All notes"
    }

    fun keyboardHidden() = body.keyboardHidden()

    @Suppress("DEPRECATION")
    private fun pickImage() {
        if (importing || !flush()) return
        imageTarget = ImageTarget(note, body.insertionPoint)
        val picker = Intent(Intent.ACTION_OPEN_DOCUMENT).apply {
            addCategory(Intent.CATEGORY_OPENABLE)
            type = "image/*"
            putExtra(Intent.EXTRA_ALLOW_MULTIPLE, true)
        }
        try {
            host.startActivityForResult(picker, IMAGE)
        } catch (_: ActivityNotFoundException) {
            imageTarget = null
            host.message("No document picker is available on this device.")
        }
    }

    // Intercept image drops before an EditText can paste the provider URI.
    override fun dispatchDragEvent(event: DragEvent): Boolean {
        if (event.action == DragEvent.ACTION_DRAG_STARTED) {
            imageDrag = event.clipDescription?.hasMimeType("image/*") == true
        }
        if (!imageDrag) return super.dispatchDragEvent(event)
        if (event.action == DragEvent.ACTION_DRAG_ENDED) imageDrag = false
        if (event.action == DragEvent.ACTION_DROP) {
            if (importing || !flush()) return false
            val clip = event.clipData ?: return false
            val uris = (0 until clip.itemCount).mapNotNull { clip.getItemAt(it).uri }
            if (uris.isEmpty()) return false
            imageTarget = ImageTarget(note, body.dropPoint(this, event))
            pickedImages(uris, host.requestDragAndDropPermissions(event))
        }
        return true
    }

    fun pickedImages(uris: List<Uri>, permissions: DragAndDropPermissions? = null) {
        val target = imageTarget
        imageTarget = null
        if (target == null || !target.matches(note) || importing || uris.isEmpty()) {
            permissions?.release()
            host.message("Choose the image again.")
            return
        }
        importing = true
        val resolver = host.applicationContext.contentResolver
        thread(name = "Import note images") {
            val result = runCatching { uris.map { client.addImage(resolver.readImage(it)) } }
            permissions?.release()
            host.runOnUiThread {
                importing = false
                if (!isAttachedToWindow) return@runOnUiThread
                val paths = result.getOrElse {
                    host.message(it.message ?: "Could not add image")
                    return@runOnUiThread
                }
                if (!target.matches(note)) {
                    host.message("The note changed. Choose the image again.")
                    return@runOnUiThread
                }
                body.insertImages(paths, target.offset)
                flush()
            }
        }
    }

    // Persist text locally, then let the system retain just the navigation
    // position. Keep tag names and any unfinished tag prompt out of the bundle.
    fun saveState(out: Bundle) {
        if (!flush()) return
        imageTarget?.saveState(out, note)
        if (isNew()) {
            out.putBoolean("newNote", true)
            out.putBoolean("pinned", note.getBoolean("Pinned"))
        } else {
            out.putString("noteID", note.getString("ID"))
            out.putString("view", view())
        }
        out.putBoolean("markdown", body.markdown)
        out.putInt("caret", body.caret)
        out.putBoolean("bodyFocus", body.hasFocus())
        if (title.hasFocus()) out.putInt("titleCursor", title.selectionEnd)
        out.putInt("scroll", scroll.scrollY)
    }

    companion object {
        fun restore(host: MainActivity, state: Bundle): Editor? {
            val note = when {
                state.getBoolean("newNote") ->
                    JSONObject(host.client.create("")).put("Pinned", state.getBoolean("pinned"))
                state.containsKey("noteID") -> {
                    val data = host.client.note(state.getString("view"), state.getString("noteID"))
                    if (data.isEmpty()) return null
                    JSONObject(data)
                }
                else -> return null
            }
            return Editor(host, note, state)
        }
    }

    private fun change(key: String, value: Any) {
        if (!edits.change(note, key, value)) return
        bar.update(note.getBoolean("Pinned"), edits)
        dirty = true
        status.setText(R.string.saving)
        removeCallbacks(saveLater)
        postDelayed(saveLater, 250)
    }

    private fun toggle(key: String) {
        change(key, !note.getBoolean(key))
        if (flush() && key != "Pinned") host.goBack()
    }

    fun move(redo: Boolean): Boolean {
        if (!edits.available(redo)) return false
        val cursor = edits.move(note, redo)
        dirty = true
        displayNote(cursor != null, cursor?.takeIf { body.hasFocus() })
        flush()
        return true
    }

    private fun displayNote(replaceBody: Boolean = true, cursor: Int? = null) {
        updateTitle()
        tags.showTags(note.optJSONArray("Tags").values())
        if (replaceBody) body.replace(note.getString("Text"), cursor)
        bar.update(note.getBoolean("Pinned"), edits)
        conflict.visibility = if (note.optBoolean("HasConflict")) VISIBLE else GONE
        if (!dirty) updateProgress()
    }

    private fun updateTitle() {
        val before = title.text.toString()
        val after = note.getString("Title")
        if (before != after) {
            applying = true
            title.setText(after)
            title.setSelection(titleCaret(before, after))
            applying = false
        }
    }

    fun flush(): Boolean {
        removeCallbacks(saveLater)
        if (!dirty) return true
        updateProgress()
        return try {
            val previous = note
            note = JSONObject(client.save(note.toString()))
            edits = host.edits.saved(previous, note)
            bar.update(note.getBoolean("Pinned"), edits)
            updateTitle()
            conflict.visibility = if (note.optBoolean("HasConflict")) VISIBLE else GONE
            status.setText(if (previous.getString("ID") == note.getString("ID")) R.string.saved_locally
                else R.string.saved_conflict_copy)
            dirty = false
            true
        } catch (e: Exception) {
            status.setText(R.string.not_saved)
            host.message(e.message ?: "Could not save this note")
            false
        }
    }

    fun refresh(info: JSONObject) {
        val current = info.getLong("Version")
        if (dirty || isNew() || version == current || tags.editing || picker != null) return
        val data = client.note(view(), note.getString("ID"))
        val editing = body.hasFocus() || title.hasFocus()
        if (data.isEmpty()) {
            if (!editing) host.goBack()
            return
        }
        val latest = JSONObject(data)
        conflict.visibility = if (latest.optBoolean("HasConflict")) VISIBLE else GONE
        if (latest.getLong("Updated") != note.getLong("Updated") ||
            latest.optString("Revision") != note.optString("Revision")) {
            if (editing) return
            note = latest.forEditing()
            edits = host.edits.open(note)
            displayNote()
        }
        version = current
    }

    private fun history() {
        if (importing || isNew()) {
            host.message(if (importing) "Wait for the image import to finish." else host.getString(R.string.no_versions))
            return
        }
        if (!flush()) return
        edits.finishTyping()
        val current = JSONObject(note.toString())
        val id = current.getString("ID")
        val content = host.column()
        val hint = host.label("Loading versions…", 15, neutral).apply { pad(20, 12) }
        content.addView(hint)
        val dialog = AlertDialog.Builder(host).setTitle("Version history")
            .setView(content).setNegativeButton("Close", null).setPositiveButton("Restore", null).privateDialog()
        picker = dialog
        dialog.setOnDismissListener { if (picker === dialog) picker = null }
        dialog.show()
        val restore = dialog.getButton(AlertDialog.BUTTON_POSITIVE)
        restore.isEnabled = false
        thread(name = "Read note versions") {
            val result = runCatching { JSONArray(client.versions(id)) }
            host.runOnUiThread {
                if (!isAttachedToWindow || picker !== dialog) return@runOnUiThread
                val versions = result.getOrElse {
                    hint.text = it.message ?: "Could not load version history."
                    return@runOnUiThread
                }
                if (versions.length() == 0) {
                    hint.setText(R.string.no_versions)
                    return@runOnUiThread
                }
                var selected: String? = null
                content.removeAllViews()
                content.addView(VersionPicker(host, current, versions) {
                    selected = it
                    restore.isEnabled = it != null
                })
                restore.setOnClickListener {
                    val revision = selected ?: return@setOnClickListener
                    if (dirty || note.optString("Revision") != current.getString("Revision")) {
                        dialog.dismiss()
                        host.message("The note changed. Review its versions again.")
                        return@setOnClickListener
                    }
                    content.removeAllViews()
                    hint.setText(R.string.restoring_version)
                    content.addView(hint)
                    restore.isEnabled = false
                    dialog.getButton(AlertDialog.BUTTON_NEGATIVE).isEnabled = false
                    dialog.setCancelable(false)
                    restoreVersion(current, revision, dialog)
                }
            }
        }
    }

    private fun restoreVersion(current: JSONObject, revision: String, dialog: AlertDialog) {
        val snapshot = current.toString()
        thread(name = "Restore note version") {
            val result = runCatching { JSONObject(client.restoreVersion(snapshot, revision)).forEditing() }
            host.runOnUiThread {
                if (!isAttachedToWindow || picker !== dialog) return@runOnUiThread
                dialog.dismiss()
                val saved = result.getOrElse {
                    host.message(it.message ?: "Could not restore version.")
                    return@runOnUiThread
                }
                edits.restored(current, saved)
                note = saved
                displayNote()
                status.setText(R.string.saved_locally)
                scroll.scrollTo(0, 0)
            }
        }
    }

    private fun resolve() {
        if (!flush()) return
        val id = note.getString("ID")
        val snapshot = client.conflicts(id)
        val versions = JSONArray(snapshot)
        if (versions.length() < 2) {
            conflict.visibility = GONE
            host.message("This conflict was already resolved.")
            return
        }
        val dialog = ConflictPicker(host, versions, id).dialog { selected ->
            try {
                client.resolve(snapshot, JSONArray(selected).toString())
                val next = if (id in selected) id else selected.first()
                val saved = client.note("All notes", next).ifEmpty { client.note("Archived", next) }
                if (saved.isEmpty()) host.goBack() else host.show(Editor(host, JSONObject(saved)))
            } catch (e: Exception) {
                host.message(e.message ?: "Could not resolve conflict. Review the versions again.")
            }
        }
        picker = dialog
        dialog.setOnDismissListener { if (picker === dialog) picker = null }
        dialog.show()
    }

    override fun onDetachedFromWindow() {
        picker?.dismiss()
        super.onDetachedFromWindow()
    }

    private fun actions(popup: PopupMenu) {
        if (Build.VERSION.SDK_INT >= 29) popup.setForceShowIcon(true)
        fun action(name: String, icon: Int, block: () -> Unit) {
            // Android 9 hides native popup icons and has no force-show API.
            val item = if (Build.VERSION.SDK_INT >= 29) popup.menu.add(name).setIcon(icon)
            else popup.menu.add(SpannableString("   $name").apply {
                setSpan(ImageSpan(host, icon), 0, 1, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE)
            })
            item.setOnMenuItemClickListener { block(); true }
        }
        action(host.getString(android.R.string.selectAll), R.drawable.ic_select_all, body::selectAll)
        action("Version history", R.drawable.ic_history, ::history)
        if (conflict.visibility == VISIBLE) action("Resolve conflict", R.drawable.ic_warning, ::resolve)
        if (note.getBoolean("Trashed")) {
            action("Restore", R.drawable.ic_restore) { toggle("Trashed") }
            action("Delete permanently", R.drawable.ic_trash) {
                AlertDialog.Builder(host).setTitle("Delete this note permanently?")
                    .setMessage(note.name()).setNegativeButton("Cancel", null)
                    .setPositiveButton("Delete") { _, _ ->
                        try {
                            client.deleteNote(note.toString())
                            host.edits.forget(note.getString("ID"))
                            host.goBack()
                        } catch (e: Exception) {
                            host.message(e.message ?: "Could not delete note")
                        }
                    }.privateDialog().show()
            }
        } else {
            val archived = note.getBoolean("Archived")
            action(if (archived) "Unarchive" else "Archive",
                if (archived) R.drawable.ic_unarchive else R.drawable.ic_archive) { toggle("Archived") }
            action("Move to trash", R.drawable.ic_trash) { toggle("Trashed") }
        }
        action("Insert image", R.drawable.ic_photo, ::pickImage)
        action("Share Markdown", R.drawable.ic_share) {
            val share = Intent(Intent.ACTION_SEND).setType("text/plain")
                .putExtra(Intent.EXTRA_SUBJECT, note.name()).putExtra(Intent.EXTRA_TEXT, note.getString("Text"))
            host.startActivity(Intent.createChooser(share, "Share Markdown"))
        }
        popup.show()
    }
}
