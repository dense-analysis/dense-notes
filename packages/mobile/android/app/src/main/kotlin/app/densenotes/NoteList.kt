package app.densenotes

import android.app.AlertDialog
import android.graphics.Color
import android.text.format.DateUtils
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.view.inputmethod.EditorInfo
import android.widget.BaseAdapter
import android.widget.FrameLayout
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.ListView
import mobile.Mobile
import org.json.JSONArray
import org.json.JSONObject

// The mobile Standard Notes layout uses one pane at a time and a floating add button.
internal class NoteList(private val host: MainActivity) : FrameLayout(host) {
    private val client = host.client
    private var filter = "All notes"
    private var version = -1L
    private val title = host.label(filter, 22, bold = true).lines()
    private val status = host.label("", 12, neutral).lines()
    private val search = host.field("", "Search notes")
    private val empty = host.label("", 16, neutral)
    private val plus = host.icon(R.drawable.ic_add, host.getString(R.string.new_note), ::addNote)
    private var rows = JSONArray()

    private inner class NoteRow : LinearLayout(host) {
        val icon = ImageView(host).apply { setColorFilter(blue) }
        val name = host.label("", 17, bold = true).lines()
        val conflict = host.label("Conflict", 13, danger, bold = true)
        val progress = host.label("", 13, blue, bold = true).lines()
        val summary = host.label("", 15).lines(2)
        val caption = host.label("", 13, neutral).lines()
        init {
            orientation = VERTICAL
            pad(18, 14)
            addView(host.row().apply {
                addView(icon, LayoutParams(host.dp(21), host.dp(21)).apply { marginEnd = host.dp(6) })
                fill(name)
                addView(conflict.apply { pad(6, 0) })
                addView(progress.apply { pad(4, 0) })
            })
            addView(summary.apply { pad(0, 4) })
            addView(caption)
        }
        fun bind(note: JSONObject) {
            name.text = note.name()
            conflict.visibility = if (note.optBoolean("HasConflict")) VISIBLE else GONE
            val pinned = note.getBoolean("Pinned")
            icon.setImageResource(if (pinned) R.drawable.ic_pin_filled else R.drawable.ic_notes)
            icon.contentDescription = if (pinned) "Pinned" else null
            val source = note.getString("Text")
            summary.text = Mobile.plain(source)
            progress.text = Mobile.checklistSummary(source)
            progress.visibility = if (progress.text.isEmpty()) GONE else VISIBLE
            summary.visibility = if (summary.text.isBlank()) GONE else VISIBLE
            val modified = note.getLong("Updated")
            val date = if (modified <= 1L) "" else DateUtils.getRelativeTimeSpanString(
                modified, System.currentTimeMillis(), DateUtils.MINUTE_IN_MILLIS)
            caption.text = listOf(date, note.tags()).filter { it.isNotBlank() }.joinToString("   ·   ")
        }
    }

    private val adapter = object : BaseAdapter() {
        override fun getCount() = rows.length()
        override fun getItem(position: Int) = rows.getJSONObject(position)
        override fun getItemId(position: Int) = position.toLong()
        override fun getView(position: Int, recycled: View?, parent: ViewGroup) =
            (recycled as? NoteRow ?: NoteRow()).apply { bind(getItem(position)) }
    }

    private val list = ListView(host).apply {
        adapter = this@NoteList.adapter
        emptyView = empty
        clipToPadding = false
        setPadding(0, 0, 0, host.dp(90))
        setOnItemClickListener { _, _, index, _ -> host.show(Editor(host, rows.getJSONObject(index))) }
    }

    init {
        val heading = host.column().apply {
            minimumHeight = host.dp(48)
            gravity = Gravity.CENTER_VERTICAL
            addView(title)
            addView(status)
            setOnClickListener { chooseView() }
        }
        val bar = host.actionRow().apply {
            pad(4, 8)
            addView(host.icon(R.drawable.ic_menu_open, "Views and tags", ::chooseView))
            fill(heading)
            addView(host.icon(R.drawable.ic_sync, "Sync now") {
                val settings = JSONObject(client.settings())
                if (settings.optString("Repository").isEmpty() && settings.optString("Drive").isEmpty()) {
                    preferences()
                } else {
                    client.runNow()
                    host.message("Checking for updates")
                }
            })
            addView(host.icon(R.drawable.ic_settings, "Settings", ::preferences))
        }
        val clear = host.icon(R.drawable.ic_close, "Clear search") { search.text.clear() }
        clear.visibility = GONE
        search.apply {
            background = null
            imeOptions = EditorInfo.IME_ACTION_SEARCH
            pad(8, 8)
            watch {
                clear.visibility = if (text.isEmpty()) GONE else VISIBLE
                reload()
                list.setSelection(0)
            }
        }
        val searchBar = host.actionRow().apply {
            background = host.rounded(surface)
            setPadding(host.dp(12), 0, 0, 0)
            addView(ImageView(host).apply {
                setImageResource(R.drawable.ic_search)
                setColorFilter(neutral)
            }, host.dp(20), host.dp(20))
            fill(search)
            addView(clear)
        }
        addView(host.column().apply {
            addView(bar)
            addView(searchBar, LinearLayout.LayoutParams(-1, host.dp(48)).apply {
                setMargins(host.dp(16), 0, host.dp(16), host.dp(12))
            })
            divider()
            fill(FrameLayout(host).apply { addView(list); addView(empty.apply { gravity = Gravity.CENTER }) })
        })
        plus.apply {
            background = host.rounded(blue, 30)
            setColorFilter(Color.WHITE)
            elevation = host.dp(4).toFloat()
        }
        addView(plus, LayoutParams(host.dp(58), host.dp(58), Gravity.END or Gravity.BOTTOM).apply {
            marginEnd = host.dp(22)
            bottomMargin = host.dp(22)
        })
    }

    private fun preferences() = host.show(Preferences(host, JSONObject(client.settings())))

    private fun chooseView() {
        val tags = JSONArray(client.tags().takeUnless { it == "null" } ?: "[]")
        val choices = mutableListOf("All notes", "Pinned", "Untagged", "Archived", "Trash")
        for (i in 0 until tags.length()) choices.add("#" + tags.getString(i))
        AlertDialog.Builder(host).setTitle("Views and tags")
            .setSingleChoiceItems(choices.toTypedArray(), choices.indexOf(filter)) { dialog, index ->
                select(choices[index])
                dialog.dismiss()
            }.privateDialog().show()
    }

    private fun select(view: String) {
        filter = view
        title.text = view
        plus.visibility = if (view == "Trash" || view == "Archived") GONE else VISIBLE
        search.text.clear()
        search.clearFocus()
        reload()
        list.setSelection(0)
    }

    fun clearFilter(): Boolean {
        if (search.text.isNotEmpty()) search.text.clear()
        else if (filter != "All notes") select("All notes")
        else return false
        return true
    }

    private fun addNote() {
        val tag = if (filter.startsWith("#")) filter.drop(1) else ""
        val note = JSONObject(client.create(tag)).put("Pinned", filter == "Pinned")
        host.show(Editor(host, note))
    }

    private fun reload() {
        rows = JSONArray(client.list(filter, search.text.toString()))
        empty.text = if (search.text.isNotEmpty()) "No matching notes" else "No notes here"
        adapter.notifyDataSetChanged()
    }

    fun refresh(info: JSONObject) {
        val git = info.optString("Git")
        status.text = if (git == "Off" || git.isBlank()) "On this device" else "Git · $git"
        val current = info.getLong("Version")
        if (current != version) {
            version = current
            reload()
        }
    }
}
