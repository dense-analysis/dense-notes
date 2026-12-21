package app.densenotes

import android.app.Dialog
import android.content.Context
import android.content.res.ColorStateList
import android.graphics.Color
import android.graphics.Typeface
import android.graphics.drawable.RippleDrawable
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.widget.BaseAdapter
import android.widget.LinearLayout
import android.widget.ListView
import android.widget.ScrollView
import mobile.Client
import mobile.Mobile
import org.json.JSONArray
import org.json.JSONObject
import java.text.DateFormat
import java.util.Date

// One page inside the secure activity. On a phone Back walks from the
// preview to the list, then back to the same editor and its undo stack.
internal class VersionPicker(
    context: Context, private val client: Client, private val current: JSONObject, private val close: () -> Unit
) : LinearLayout(context) {
    private val date = DateFormat.getDateTimeInstance(DateFormat.MEDIUM, DateFormat.MEDIUM)
    private var notes = emptyList<JSONObject>()
    private var selected = 1
    private var wide = false
    private var compact = false
    private var showingDetail = false
    private var markdown = false
    private var rendered = -1
    private var restoring = false
    private var viewer: Dialog? = null
    private val back = context.icon(R.drawable.ic_arrow_left, "Back to note", ::goBack)
    private val mode = context.button("") {
        markdown = !markdown
        render()
    }.apply { textSize = 14f; setTextColor(ink); visibility = GONE }
    private val status = context.label("Loading versions…", 16, neutral).apply {
        gravity = Gravity.CENTER
        pad(20, 12)
        accessibilityLiveRegion = ACCESSIBILITY_LIVE_REGION_POLITE
    }
    private val rows = object : BaseAdapter() {
        override fun getCount() = notes.size
        override fun getItem(position: Int) = notes[position]
        override fun getItemId(position: Int) = position.toLong()
        override fun getView(position: Int, recycled: View?, parent: ViewGroup) =
            (recycled as? NoteRow ?: NoteRow(context)).apply {
                val note = getItem(position)
                bind(note, if (position == 0) "Current version" else timestamp(note))
                isActivated = wide && selected == position
                setBackgroundColor(if (isActivated) 0xffe8f2ff.toInt() else Color.TRANSPARENT)
            }
    }
    private val versions = ListView(context).apply { adapter = rows }
    private val separator = View(context).apply { setBackgroundColor(edge) }
    private val preview = ScrollView(context)
    private val panes = context.row()
    private val restore = context.button("Restore version") {}
    private val footer = context.column().apply {
        divider()
        addView(context.actionRow().apply {
            pad(16, 8)
            fill(context.label("Restoring creates a new version.", 14, neutral))
            addView(restore)
        })
    }

    init {
        orientation = VERTICAL
        isSaveFromParentEnabled = false
        importantForAutofill = IMPORTANT_FOR_AUTOFILL_NO_EXCLUDE_DESCENDANTS
        addView(context.actionRow().apply {
            pad(4, 4)
            addView(back)
            fill(context.label("Version history", 20, bold = true).apply { isAccessibilityHeading = true })
            addView(mode)
        })
        divider()
        fill(status)
        panes.apply {
            visibility = GONE
            addView(versions, -1, -1)
            addView(separator, 1, -1)
            addView(preview, LayoutParams(0, -1, 1f))
        }
        fill(panes)
        addView(footer.apply { visibility = GONE })
    }

    fun message(text: String, busy: Boolean = false) {
        restoring = busy
        back.isEnabled = !busy
        back.contentDescription = "Back to note"
        back.tooltipText = back.contentDescription
        mode.visibility = GONE
        panes.visibility = GONE
        footer.visibility = GONE
        status.text = text
        status.visibility = VISIBLE
    }

    private fun timestamp(note: JSONObject): String {
        val time = note.getLong("Updated")
        return if (time <= 1L) "Original version" else date.format(Date(time))
    }

    fun display(previous: JSONArray, onRestore: (String) -> Unit) {
        if (previous.length() == 0) {
            message(context.getString(R.string.no_versions))
            return
        }
        notes = listOf(current) + List(previous.length(), previous::getJSONObject)
        status.visibility = GONE
        panes.visibility = VISIBLE
        versions.setOnItemClickListener { _, _, index, _ ->
            selected = index
            showingDetail = true
            updatePanes()
        }
        restore.setOnClickListener {
            if (selected == 0 || restoring) return@setOnClickListener
            message(context.getString(R.string.restoring_version), busy = true)
            onRestore(notes[selected].getString("Revision"))
        }
        updatePanes()
    }

    fun goBack() {
        if (restoring) return
        if (!wide && showingDetail && panes.visibility == VISIBLE) {
            showingDetail = false
            updatePanes()
        } else close()
    }

    override fun onMeasure(widthMeasureSpec: Int, heightMeasureSpec: Int) {
        val width = MeasureSpec.getSize(widthMeasureSpec)
        val scale = resources.configuration.fontScale.coerceAtLeast(1f)
        val twoPanes = width >= context.dp(600) * scale
        val small = width < context.dp(360) * scale
        if (wide != twoPanes || compact != small) {
            wide = twoPanes
            compact = small
            updatePanes()
        }
        super.onMeasure(widthMeasureSpec, heightMeasureSpec)
    }

    private fun updatePanes() {
        if (panes.visibility != VISIBLE) return
        val showPreview = wide || showingDetail
        val target = if (showingDetail && !wide) "Back to versions" else "Back to note"
        back.contentDescription = target
        back.tooltipText = target
        versions.layoutParams.width = if (wide) context.dp(260) else LayoutParams.MATCH_PARENT
        versions.visibility = if (wide || !showingDetail) VISIBLE else GONE
        rows.notifyDataSetChanged()
        separator.visibility = if (wide) VISIBLE else GONE
        preview.visibility = if (showPreview) VISIBLE else GONE
        mode.visibility = preview.visibility
        footer.visibility = preview.visibility
        if (showPreview) {
            val enabled = selected > 0
            restore.isEnabled = enabled
            restore.text = if (compact) "Restore" else "Restore version"
            restore.contentDescription = "Restore version"
            restore.setTextColor(if (enabled) Color.WHITE else neutral)
            restore.background = RippleDrawable(ColorStateList.valueOf(0x33ffffff),
                context.rounded(if (enabled) blue else edge), null)
            if (selected != rendered) render() else mode.showMode(markdown, compact)
        }
    }

    private fun render() {
        rendered = selected
        mode.showMode(markdown, compact)
        val note = notes[selected]
        val detail = listOfNotNull(
            "Current version".takeIf { selected == 0 },
            timestamp(note),
            "Pinned".takeIf { note.optBoolean("Pinned") },
            "Archived".takeIf { note.optBoolean("Archived") },
            "In Trash".takeIf { note.optBoolean("Trashed") }
        ).joinToString("  ·  ")
        val tags = note.optJSONArray("Tags").values().joinToString("  ") { "#$it" }
        preview.removeAllViews()
        preview.addView(context.column().apply {
            pad(18, 12)
            addView(context.label(note.name(), 24, bold = true).apply { setTextIsSelectable(true) })
            addView(context.label(detail, 14, neutral).apply { pad(0, 6) })
            if (tags.isNotEmpty()) addView(context.label(tags, 14, blue).apply { pad(0, 4) })
            divider()
            addView(noteBody(note.getString("Text")))
        })
        preview.scrollTo(0, 0)
    }

    // Use the editor's parsed blocks and native views without attaching
    // fields, drag handles, task toggles or image removal actions.
    private fun noteBody(source: String): View {
        if (source.isEmpty()) return context.label("(Empty)", 16, neutral).apply { pad(0, 12) }
        if (markdown) return context.label(source).apply {
            typeface = Typeface.MONOSPACE
            setTextIsSelectable(true)
            pad(0, 12)
        }
        val blocks = JSONArray(Mobile.parse(source))
        val pixels = blocks.previewPixels()
        return context.column().apply {
            pad(0, 12)
            var previous = 0
            for (i in 0 until blocks.length()) {
                val block = blocks.getJSONObject(i)
                val gap = source.blankLineStarts(previous, block.getInt("Start"), leading = i == 0, trailing = false)
                if (gap.isNotEmpty()) addView(context.blankLines(gap.size))
                previous = block.getInt("End")
                addView(when (block.getString("Kind")) {
                    "table" -> context.table(block, null, null)
                    "image" -> {
                        val path = block.getString("Image")
                        context.mediaBlock("View image", block.getInt("Width"), pixels, { client.thumbnail(path) }) {
                            viewer = context.mediaDialog("Image", it, { client.image(path) })
                        }
                    }
                    "mermaid" -> {
                        val code = block.getJSONArray("Runs").getJSONObject(0).getString("Text")
                        val draw = { Mobile.diagram(code) }
                        context.mediaBlock("View Mermaid diagram", 100, pixels, draw, code) {
                            viewer = context.mediaDialog("Mermaid diagram", it, draw)
                        }
                    }
                    else -> context.formattedBlock(block)
                })
            }
        }
    }

    override fun onDetachedFromWindow() {
        viewer?.dismiss()
        super.onDetachedFromWindow()
    }
}
