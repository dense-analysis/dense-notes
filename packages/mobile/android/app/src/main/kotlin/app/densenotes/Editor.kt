package app.densenotes

import android.app.AlertDialog
import android.content.Intent
import android.graphics.Typeface
import android.text.InputType
import android.view.Gravity
import android.view.inputmethod.InputMethodManager
import android.widget.LinearLayout
import android.widget.PopupMenu
import android.widget.ScrollView
import android.widget.TextView
import mobile.Mobile
import org.json.JSONArray
import org.json.JSONObject

internal class Editor(private val host: MainActivity, private var note: JSONObject) : LinearLayout(host) {
    private val client = host.client
    private lateinit var status: TextView
    private var editing = note.getLong("Updated") == 0L && note.getString("Text").isBlank()
    private var version = -1L
    private var dirty = note.getLong("Updated") == 0L && !editing
    private val saveLater = Runnable { flush() }

    init {
        orientation = VERTICAL
        drawPage()
        if (dirty) flush()
    }

    private fun drawPage() {
        removeAllViews()
        status = host.label("", 13, neutral).lines()
        val menu = host.icon(R.drawable.ic_more, "Note actions") {}
        menu.setOnClickListener { if (flush()) actions(PopupMenu(host, menu)) }
        addView(host.row().apply {
            pad(4, 4)
            addView(host.icon(R.drawable.ic_arrow_left, "Back to notes", host::goBack))
            fill(status)
            addView(host.button(if (editing) "Preview" else "Edit") {
                if (flush()) {
                    editing = !editing
                    host.getSystemService(InputMethodManager::class.java).hideSoftInputFromWindow(windowToken, 0)
                    drawPage()
                }
            })
            addView(menu)
        })
        divider()
        val content = host.column().apply { pad(18, 16) }
        fill(ScrollView(host).apply { isFillViewport = true; addView(content) })
        status.setText(if (note.getLong("Updated") == 0L) R.string.new_note else R.string.saved_locally)
        if (editing) edit(content) else preview(content)
    }

    private fun edit(content: LinearLayout) {
        val title = host.field(note.getString("Title"), "Title").apply {
            background = null
            pad(0, 4)
            typeface = Typeface.DEFAULT_BOLD
            textSize = 24f
            inputType = InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_FLAG_CAP_SENTENCES
            watch { change("Title", text.toString()) }
        }
        val tags = host.field(note.tags(), "Tags, separated by commas").apply {
            background = null
            setTextColor(blue)
            textSize = 14f
            pad(0, 10)
            watch {
                val values = text.split(',').map { it.trim().removePrefix("#").trim() }.filter(String::isNotBlank)
                change("Tags", JSONArray(values.distinct()))
            }
        }
        val body = MarkdownInput(host).apply {
            background = null
            pad(0, 14)
            setTextColor(ink)
            setHintTextColor(neutral)
            gravity = Gravity.TOP or Gravity.START
            hint = "Write in Markdown…"
            inputType = InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_FLAG_MULTI_LINE
            setLineSpacing(0f, 1.2f)
            textSize = 17f
            minLines = 8
            setText(note.getString("Text"))
            watch { change("Text", text.toString()) }
        }
        content.addView(title)
        content.addView(tags)
        content.divider()
        content.addView(body, LayoutParams(-1, -2, 1f))
        val focus = if (note.getLong("Updated") == 0L) title else body
        focus.post {
            if (focus.isAttachedToWindow) {
                focus.requestFocus()
                host.getSystemService(InputMethodManager::class.java).showSoftInput(focus, InputMethodManager.SHOW_IMPLICIT)
            }
        }
    }

    private fun preview(content: LinearLayout) {
        content.addView(host.label(note.name(), 24, bold = true))
        val tags = note.tags()
        if (tags.isNotEmpty()) content.addView(host.label(tags, 14, blue).apply { pad(0, 6) })
        val blocks = host.column().apply { pad(0, 16) }
        content.addView(blocks)
        blocks.render(note.getString("Text")) { offset ->
            val source = note.getString("Text")
            note.put("Text", Mobile.toggle(source, offset))
            dirty = true
            if (flush()) true else {
                note.put("Text", source)
                dirty = false
                false
            }
        }
    }

    private fun change(key: String, value: Any) {
        note.put(key, value)
        dirty = true
        status.setText(R.string.saving)
        removeCallbacks(saveLater)
        postDelayed(saveLater, 250)
    }

    fun flush(): Boolean {
        removeCallbacks(saveLater)
        if (!dirty) return true
        return try {
            val original = note.getString("ID")
            note = JSONObject(client.save(note.toString()))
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
        if (editing || dirty || note.getLong("Updated") == 0L || version == current) return
        version = current
        val view = when {
            note.getBoolean("Trashed") -> "Trash"
            note.getBoolean("Archived") -> "Archived"
            else -> "All notes"
        }
        val rows = JSONArray(client.list(view, ""))
        for (i in 0 until rows.length()) {
            val latest = rows.getJSONObject(i)
            if (latest.getString("ID") != note.getString("ID")) continue
            if (latest.getLong("Updated") != note.getLong("Updated")) {
                note = latest
                drawPage()
            }
            return
        }
        host.goBack()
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
                    }.show()
            }
        } else {
            action(if (note.getBoolean("Pinned")) "Unpin" else "Pin") { toggle("Pinned") }
            action(if (note.getBoolean("Archived")) "Unarchive" else "Archive") { toggle("Archived") }
            action("Move to trash") { toggle("Trashed") }
        }
        action("Share Markdown") {
            val share = Intent(Intent.ACTION_SEND).setType("text/plain")
                .putExtra(Intent.EXTRA_SUBJECT, note.name()).putExtra(Intent.EXTRA_TEXT, note.getString("Text"))
            host.startActivity(Intent.createChooser(share, "Share Markdown"))
        }
        popup.show()
    }
}
