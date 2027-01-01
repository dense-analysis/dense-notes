package app.densenotes

import android.content.Context
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Paint
import android.text.SpannableStringBuilder
import android.text.Spanned
import android.text.format.DateUtils
import android.text.style.ReplacementSpan
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.view.inputmethod.EditorInfo
import android.view.inputmethod.InputMethodManager
import android.widget.BaseAdapter
import android.widget.FrameLayout
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.ListView
import mobile.Client
import mobile.Mobile
import org.json.JSONArray
import org.json.JSONObject

private class TaskRing(context: Context) : View(context) {
    private val brush = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        style = Paint.Style.STROKE
        strokeWidth = context.dp(2).toFloat()
        strokeCap = Paint.Cap.ROUND
    }
    private var sweep = 0f

    fun bind(source: String) {
        val fraction = Mobile.checklistProgress(source)
        visibility = if (fraction < 0) GONE else VISIBLE
        contentDescription = if (fraction < 0) null else Mobile.checklistSummary(source)
        sweep = 360f * fraction.toFloat()
        invalidate()
    }

    override fun onDraw(canvas: Canvas) {
        val d = brush.strokeWidth / 2
        brush.color = edge
        canvas.drawArc(d, d, width - d, height - d, 0f, 360f, false, brush)
        if (sweep > 0) {
            brush.color = blue
            canvas.drawArc(d, d, width - d, height - d, -90f, sweep, false, brush)
        }
    }
}

// A span keeps a chip indivisible when Android ellipsizes the second line.
private class TagChip(private val pad: Int) : ReplacementSpan() {
    override fun getSize(paint: Paint, text: CharSequence, start: Int, end: Int,
                         fm: Paint.FontMetricsInt?) = paint.measureText(text, start, end).toInt() + pad * 2

    override fun draw(canvas: Canvas, text: CharSequence, start: Int, end: Int, x: Float,
                      top: Int, y: Int, bottom: Int, paint: Paint) {
        if (text[start] != '#') {
            // Ellipsized spans can still be drawn with the ellipsis as text.
            canvas.drawText(text, start, end, x, y.toFloat(), paint)
            return
        }
        val radius = pad.toFloat()
        val saved = paint.color
        paint.color = surface
        canvas.drawRoundRect(x, top.toFloat(), x + getSize(paint, text, start, end, null),
            bottom.toFloat(), radius, radius, paint)
        paint.color = Color.rgb(121, 127, 136)
        canvas.drawText("#", x + pad, y.toFloat(), paint)
        paint.color = saved
        canvas.drawText(text, start + 1, end, x + pad + paint.measureText("#"), y.toFloat(), paint)
    }
}

internal class NoteRow(context: Context) : LinearLayout(context) {
    private val icon = ImageView(context).apply { setColorFilter(blue) }
    private val name = context.label("", 17, bold = true).lines()
    private val conflict = context.label("Conflict", 13, danger, bold = true)
    private val progress = TaskRing(context)
    private val caption = context.label("", 13, neutral).lines()

    init {
        orientation = VERTICAL
        pad(16, 9)
        addView(context.row().apply {
            addView(icon, LayoutParams(context.dp(19), context.dp(19)).apply { marginEnd = context.dp(6) })
            fill(name)
            addView(conflict.apply { pad(6, 0) })
            addView(progress, LayoutParams(context.dp(16), context.dp(16)).apply { marginStart = context.dp(6) })
        })
        addView(caption, LayoutParams(-1, -2).apply { topMargin = context.dp(3) })
    }

    fun bind(note: JSONObject, versionLabel: String? = null) {
        name.text = note.name()
        conflict.visibility = if (note.optBoolean("HasConflict")) VISIBLE else GONE
        val pinned = note.getBoolean("Pinned")
        icon.setImageResource(if (pinned) R.drawable.ic_pin_filled else R.drawable.ic_notes)
        icon.contentDescription = if (pinned) "Pinned" else null
        progress.bind(note.getString("Text"))
        val modified = note.getLong("Updated")
        val line = SpannableStringBuilder()
        if (versionLabel != null) line.append(versionLabel)
        else if (modified > 1L) line.append(DateUtils.formatDateTime(context, modified,
            DateUtils.FORMAT_SHOW_DATE or DateUtils.FORMAT_SHOW_TIME or DateUtils.FORMAT_ABBREV_MONTH))
        for (tag in note.optJSONArray("Tags").values()) {
            if (line.isNotEmpty()) line.append("  ")
            val start = line.length
            line.append("#").append(tag)
            line.setSpan(TagChip(context.dp(4)), start, line.length, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE)
        }
        caption.text = line
    }
}

// The note list and share destination picker use the same search and rows.
internal class NoteSearch(
    host: Context, private val load: (String) -> String, bottomInset: Int = 0, open: (JSONObject) -> Unit
) : LinearLayout(host) {
    val search = host.field("", "Search notes")
    private val empty = host.label("", 16, neutral)
    private var rows = JSONArray()

    private val adapter = object : BaseAdapter() {
        override fun getCount() = rows.length()
        override fun getItem(position: Int) = rows.getJSONObject(position)
        override fun getItemId(position: Int) = position.toLong()
        override fun getView(position: Int, recycled: View?, parent: ViewGroup) =
            (recycled as? NoteRow ?: NoteRow(host)).apply { bind(getItem(position)) }
    }

    private val list = ListView(host).apply {
        adapter = this@NoteSearch.adapter
        emptyView = empty
        clipToPadding = false
        setPadding(0, 0, 0, host.dp(bottomInset))
        setOnItemClickListener { _, _, index, _ -> open(rows.getJSONObject(index)) }
    }

    init {
        orientation = VERTICAL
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
        addView(searchBar, LinearLayout.LayoutParams(-1, host.dp(48)).apply {
            setMargins(host.dp(16), 0, host.dp(16), host.dp(12))
        })
        divider()
        fill(FrameLayout(host).apply { addView(list); addView(empty.apply { gravity = Gravity.CENTER }) })
    }

    data class Position(val query: String = "", val row: Int = 0, val top: Int = 0)

    fun position() = Position(search.text.toString(), list.firstVisiblePosition, list.getChildAt(0)?.top ?: 0)

    fun reset(position: Position) {
        search.clearFocus()
        // Changing the query reloads the list through the search listener.
        if (position.query == search.text.toString()) reload() else search.setText(position.query)
        if (list.count > 0) list.setSelectionFromTop(position.row.coerceIn(0, list.count - 1), position.top)
    }

    fun reload() {
        rows = JSONArray(load(search.text.toString()))
        empty.text = if (search.text.isNotEmpty()) "No matching notes" else "No notes here"
        adapter.notifyDataSetChanged()
    }
}

// The mobile Standard Notes layout uses one pane at a time and a floating add button.
internal class NoteList(
    private val host: Context,
    private val client: Client,
    private val open: (JSONObject) -> Unit,
    private val preferences: () -> Unit
) : FrameLayout(host) {
    private data class Visit(val filter: String, val position: NoteSearch.Position, val noteID: String? = null)

    private val history = ArrayDeque<Visit>()
    private var lastNote: Visit? = null
    private var filter = "All notes"
    private var version = -1L
    private val title = host.label(filter, 22, bold = true).lines()
    private val status = host.label("", 12, neutral).lines()
    private val plus = host.icon(R.drawable.ic_add, host.getString(R.string.new_note), ::addNote)
    private val pane = host.column()
    private var navigation: Navigation? = null
    private val results = NoteSearch(host, { client.list(filter, it) }, 90, ::openNote)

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
            addView(host.icon(R.drawable.ic_sync, "Sync now", ::syncNow))
            addView(host.icon(R.drawable.ic_settings, "Settings", preferences))
        }
        addView(pane.apply {
            addView(bar)
            fill(results)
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

    private fun syncNow() {
        val settings = JSONObject(client.settings())
        if (settings.optString("Repository").isEmpty()) {
            preferences()
        } else {
            client.runNow()
        }
    }

    private fun chooseView() {
        if (navigation != null) return
        host.getSystemService(InputMethodManager::class.java).hideSoftInputFromWindow(windowToken, 0)
        results.search.clearFocus()
        val panel = Navigation(host, filter, JSONObject(client.counts()), ::select,
            ::closeNavigation, preferences, ::syncNow)
        pane.importantForAccessibility = IMPORTANT_FOR_ACCESSIBILITY_NO_HIDE_DESCENDANTS
        pane.descendantFocusability = FOCUS_BLOCK_DESCENDANTS
        plus.importantForAccessibility = IMPORTANT_FOR_ACCESSIBILITY_NO
        plus.isEnabled = false
        addView(panel)
        navigation = panel
    }

    private fun closeNavigation() {
        val panel = navigation ?: return
        removeView(panel)
        navigation = null
        pane.importantForAccessibility = IMPORTANT_FOR_ACCESSIBILITY_AUTO
        pane.descendantFocusability = FOCUS_BEFORE_DESCENDANTS
        plus.importantForAccessibility = IMPORTANT_FOR_ACCESSIBILITY_AUTO
        plus.isEnabled = true
    }

    override fun onDetachedFromWindow() {
        closeNavigation()
        super.onDetachedFromWindow()
    }

    private fun remember(visit: Visit) {
        history.addLast(visit)
        if (history.size > 50) history.removeFirst()
    }

    // The first Back from an editor always reveals its list. Only a new
    // choice makes the note we just left a destination for a later Back.
    private fun openNote(note: JSONObject) {
        val id = note.getString("ID")
        lastNote?.takeIf { it.noteID != id }?.let(::remember)
        lastNote = Visit(filter, results.position(), id)
        open(note)
    }

    private fun select(view: String) {
        if (view != filter) {
            remember(lastNote ?: Visit(filter, results.position()))
            lastNote = null
        }
        showList(view)
    }

    private fun showList(view: String, position: NoteSearch.Position = NoteSearch.Position()) {
        filter = view
        title.text = view
        plus.visibility = if (view == "Trash" || view == "Archived") GONE else VISIBLE
        results.reset(position)
    }

    private fun previousVisit() {
        lastNote = null
        while (history.isNotEmpty()) {
            val visit = history.removeLast()
            if (visit.filter.startsWith("#") && !JSONObject(client.counts()).has(visit.filter)) continue
            // Read the latest saved version. If the note left this view,
            // return to its list unless we're already there.
            val data = visit.noteID?.let { client.note(visit.filter, it) }
            if (data.isNullOrEmpty() && visit.filter == filter && visit.position.query.isEmpty()) continue
            showList(visit.filter, visit.position)
            if (!data.isNullOrEmpty()) {
                lastNote = visit
                open(JSONObject(data))
            }
            return
        }
        if (filter != "All notes") showList("All notes")
    }

    // Back stops at All notes. Home remains the explicit way to leave the app.
    fun goBack() {
        when {
            navigation != null -> closeNavigation()
            results.search.text.isNotEmpty() -> results.search.text.clear()
            else -> previousVisit()
        }
    }

    private fun addNote() {
        val tag = if (filter.startsWith("#")) filter.drop(1) else ""
        val note = JSONObject(client.create(tag)).put("Pinned", filter == "Pinned")
        openNote(note)
    }

    fun refresh(info: JSONObject) {
        val git = info.optString("Git")
        status.text = if (git == "Off" || git.isBlank()) "On this device" else "Git · $git"
        val current = info.getLong("Version")
        if (current != version) {
            version = current
            results.reload()
            navigation?.refresh(JSONObject(client.counts()))
        }
    }
}
