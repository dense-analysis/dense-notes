package app.densenotes

import android.app.AlertDialog
import android.content.ActivityNotFoundException
import android.content.Intent
import android.graphics.Rect
import android.graphics.Typeface
import android.net.Uri
import android.os.Bundle
import android.text.InputType
import android.view.DragAndDropPermissions
import android.view.DragEvent
import android.view.inputmethod.EditorInfo
import android.view.inputmethod.InputMethodManager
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
    private val status = host.label("", 13, neutral).lines()
    private val progress = host.label("", 13, blue, true).lines()
    private val conflict = host.button("Resolve conflict", ::resolve).apply {
        setTextColor(danger)
        visibility = if (note.optBoolean("HasConflict")) VISIBLE else GONE
    }
    private var picker: AlertDialog? = null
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
    private val title = host.field(note.getString("Title"), "Title").apply {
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
        val menu = host.icon(R.drawable.ic_more, "Note actions") {}
        menu.setOnClickListener { if (flush()) actions(PopupMenu(host, menu)) }
        if (state != null) {
            body.restore(state.getBoolean("markdown"), state.getInt("caret"), state.getBoolean("bodyFocus"))
        }
        fun modeLabel() = if (body.markdown) "Formatted" else "Markdown"
        val mode = host.button(modeLabel()) {}
        mode.setOnClickListener {
            body.switchMode()
            mode.text = modeLabel()
        }
        addView(host.actionRow().apply {
            pad(4, 4)
            addView(host.icon(R.drawable.ic_arrow_left, "Back to notes", host::goBack))
            fill(host.column().apply { addView(status); addView(progress) })
            addView(mode)
            addView(menu)
        })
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
        divider()
        addView(body.toolbar)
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

    fun keyboardHidden() = body.finishBlock()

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
        note.put(key, value)
        dirty = true
        status.setText(R.string.saving)
        removeCallbacks(saveLater)
        postDelayed(saveLater, 250)
    }

    private fun updateTitle() {
        if (note.getString("Title") != title.text.toString()) {
            applying = true
            title.setText(note.getString("Title"))
            title.setSelection(title.length())
            applying = false
        }
    }

    fun flush(): Boolean {
        removeCallbacks(saveLater)
        if (!dirty) return true
        updateProgress()
        return try {
            val original = note.getString("ID")
            note = JSONObject(client.save(note.toString()))
            updateTitle()
            conflict.visibility = if (note.optBoolean("HasConflict")) VISIBLE else GONE
            status.setText(if (original == note.getString("ID")) R.string.saved_locally else R.string.saved_conflict_copy)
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
            updateTitle()
            tags.showTags(note.optJSONArray("Tags").values())
            body.replace(note.getString("Text"))
            updateProgress()
        }
        version = current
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
        dialog.setOnDismissListener { picker = null }
        dialog.show()
    }

    override fun onDetachedFromWindow() {
        picker?.dismiss()
        super.onDetachedFromWindow()
    }

    private fun actions(popup: PopupMenu) {
        fun action(name: String, block: () -> Unit) {
            popup.menu.add(name).setOnMenuItemClickListener { block(); true }
        }
        fun toggle(key: String) {
            val prior = note.getBoolean(key)
            note.put(key, !prior)
            dirty = true
            if (flush()) host.goBack() else {
                note.put(key, prior)
                dirty = false
            }
        }
        if (conflict.visibility == VISIBLE) action("Resolve conflict", ::resolve)
        if (note.getBoolean("Trashed")) {
            action("Restore") { toggle("Trashed") }
            action("Delete permanently") {
                AlertDialog.Builder(host).setTitle("Delete this note permanently?")
                    .setMessage(note.name()).setNegativeButton("Cancel", null)
                    .setPositiveButton("Delete") { _, _ ->
                        try {
                            client.deleteNote(note.toString())
                            host.goBack()
                        } catch (e: Exception) {
                            host.message(e.message ?: "Could not delete note")
                        }
                    }.privateDialog().show()
            }
        } else {
            action(if (note.getBoolean("Pinned")) "Unpin" else "Pin") { toggle("Pinned") }
            action(if (note.getBoolean("Archived")) "Unarchive" else "Archive") { toggle("Archived") }
            action("Move to trash") { toggle("Trashed") }
        }
        action("Insert image", ::pickImage)
        action("Share Markdown") {
            val share = Intent(Intent.ACTION_SEND).setType("text/plain")
                .putExtra(Intent.EXTRA_SUBJECT, note.name()).putExtra(Intent.EXTRA_TEXT, note.getString("Text"))
            host.startActivity(Intent.createChooser(share, "Share Markdown"))
        }
        popup.show()
    }
}
