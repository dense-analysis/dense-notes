package app.densenotes

import android.app.Dialog
import android.content.Context
import android.content.res.ColorStateList
import android.graphics.Color
import android.graphics.Typeface
import android.graphics.drawable.RippleDrawable
import android.os.Build
import android.view.View
import android.view.WindowInsets
import android.view.WindowManager
import android.widget.CheckBox
import android.widget.LinearLayout
import android.widget.ScrollView
import org.json.JSONArray
import java.text.DateFormat
import java.util.Date

// Reorder the display only. Resolve checks the original, ordered snapshot
// against the live notebook before it can move an unselected note to Trash.
internal class ConflictPicker(context: Context, versions: JSONArray, current: String) : LinearLayout(context) {
    private val notes = List(versions.length()) { versions.getJSONObject(it) }
        .sortedByDescending { it.getString("ID") == current }
    private val kept = linkedSetOf(current)
    val selected: Set<String> get() = kept.toSet()

    private val date = DateFormat.getDateTimeInstance(DateFormat.MEDIUM, DateFormat.MEDIUM)
    private val offsets = IntArray(notes.size)
    private val close = context.icon(R.drawable.ic_close, "Cancel") {}
    private val heading = context.label("Resolve conflict", 20, bold = true)
    private val hint = context.label("Keep one or more versions. The others move to Trash.", 14, neutral)
    private val count = context.label("", 14, neutral)
    private val keepButton = context.button("Keep selected") {}
    private val panels = context.column()
    private var compact = false
    private var condensed = false
    private val first = Preview(0)
    private val other = Preview(1)

    init {
        orientation = VERTICAL
        isSaveFromParentEnabled = false
        importantForAutofill = IMPORTANT_FOR_AUTOFILL_NO_EXCLUDE_DESCENDANTS
        setBackgroundColor(Color.WHITE)
        addView(context.row().apply {
            setPadding(context.dp(4), context.dp(8), context.dp(16), context.dp(8))
            addView(close)
            fill(context.column().apply {
                heading.isAccessibilityHeading = true
                addView(heading)
                addView(hint)
            })
        })
        divider()
        panels.apply {
            setBackgroundColor(surface)
            pad(12, 12)
            spaceActions()
            fill(first)
            fill(other)
        }
        fill(panels)
        divider()
        addView(context.actionRow().apply {
            pad(16, 8)
            count.accessibilityLiveRegion = ACCESSIBILITY_LIVE_REGION_POLITE
            fill(count)
            addView(keepButton)
        })
        update()
    }

    private fun update() {
        val enabled = kept.isNotEmpty()
        val all = kept.size == notes.size
        val summary = "${kept.size} of ${notes.size} selected"
        count.contentDescription = summary
        count.text = if (condensed) "${kept.size}/${notes.size}" else summary
        keepButton.isEnabled = enabled
        keepButton.contentDescription = if (all) "Keep all" else "Keep selected"
        keepButton.text = if (condensed && !all) "Keep" else keepButton.contentDescription
        keepButton.setTextColor(if (enabled) Color.WHITE else neutral)
        keepButton.background = RippleDrawable(ColorStateList.valueOf(0x33ffffff),
            context.rounded(if (enabled) blue else edge), null)
    }

    // Keep two independently scrollable versions visible on phones and
    // tablets. In a short split-screen window, page through one at a time.
    override fun onMeasure(widthMeasureSpec: Int, heightMeasureSpec: Int) {
        val width = MeasureSpec.getSize(widthMeasureSpec) - paddingLeft - paddingRight
        val height = MeasureSpec.getSize(heightMeasureSpec) - paddingTop - paddingBottom
        val scale = resources.configuration.fontScale.coerceAtLeast(1f)
        val sideBySide = width >= context.dp(600)
        val oneAtATime = !sideBySide && height < context.dp(500) * scale
        val direction = if (sideBySide) HORIZONTAL else VERTICAL
        if (panels.orientation != direction) {
            panels.orientation = direction
            for (i in 0 until panels.childCount) {
                val params = panels.getChildAt(i).layoutParams
                params.width = if (sideBySide) 0 else LayoutParams.MATCH_PARENT
                params.height = if (sideBySide) LayoutParams.MATCH_PARENT else 0
            }
        }
        if (oneAtATime != compact) {
            compact = oneAtATime
            if (compact) first.rememberOffset()
            first.visibility = if (compact) GONE else VISIBLE
            other.show(if (compact) 0 else maxOf(1, other.index))
            if (!compact) first.show(0)
        }
        // With large fonts in a very short window, prioritize the Trash
        // warning and the actual text over a second line of headings.
        val short = height < context.dp(300) * scale
        if (short != (heading.visibility == GONE)) {
            heading.visibility = if (short) GONE else VISIBLE
            hint.text = if (short) "Unchecked versions move to Trash."
                else "Keep one or more versions. The others move to Trash."
        }
        val small = width < context.dp(300) * scale
        if (condensed != small) {
            condensed = small
            update()
        }
        super.onMeasure(widthMeasureSpec, heightMeasureSpec)
    }

    private inner class Preview(initial: Int) : LinearLayout(this@ConflictPicker.context) {
        var index = initial
            private set
        private val choice = CheckBox(context).apply {
            minHeight = context.dp(48)
            textSize = 15f
            typeface = Typeface.DEFAULT_BOLD
            isSaveEnabled = false
        }
        private val previous = context.icon(R.drawable.ic_arrow_left, "Previous version") { show(index - 1) }
        private val next = context.icon(R.drawable.ic_arrow_left, "Next version") { show(index + 1) }
        private val header = context.row()
        private val scroll = ScrollView(context).apply { isVerticalScrollBarEnabled = true }
        private val title = context.label("", 18, bold = true)
        private val detail = context.label("", 13, neutral)
        private val tags = context.label("", 13, neutral)
        private val body = context.label("")

        init {
            orientation = VERTICAL
            background = context.rounded(Color.WHITE)
            clipToOutline = true
            header.pad(6, 0)
            header.fill(choice)
            if (initial != 0) {
                previous.scaleX = if (resources.configuration.layoutDirection == LAYOUT_DIRECTION_RTL) -1f else 1f
                next.scaleX = -previous.scaleX
                header.addView(previous)
                header.addView(next)
            }
            addView(header)
            divider()
            title.setTextIsSelectable(true)
            body.setTextIsSelectable(true)
            body.setLineSpacing(0f, 1.1f)
            scroll.addView(context.column().apply {
                pad(14, 10)
                addView(title)
                addView(detail)
                addView(tags)
                addView(View(context).apply { setBackgroundColor(edge) },
                    LayoutParams(-1, 1).apply { topMargin = context.dp(8); bottomMargin = topMargin })
                addView(body)
            })
            fill(scroll)
            show(initial)
        }

        fun rememberOffset() {
            offsets[index] = scroll.scrollY
        }

        fun show(position: Int) {
            if (position !in notes.indices) return
            if (index != position) rememberOffset()
            index = position
            val note = notes[index]
            val id = note.getString("ID")
            val start = if (compact) 0 else 1
            val browse = notes.size - start > 1
            previous.visibility = if (browse) VISIBLE else GONE
            next.visibility = previous.visibility
            previous.isEnabled = index > start
            next.isEnabled = index < notes.lastIndex
            previous.alpha = if (previous.isEnabled) 1f else .3f
            next.alpha = if (next.isEnabled) 1f else .3f
            choice.text = if (index == 0) "Version 1 (current)" else "Version ${index + 1} of ${notes.size}"
            choice.setOnCheckedChangeListener(null)
            choice.isChecked = id in kept
            choice.jumpDrawablesToCurrentState()
            highlight(choice.isChecked)
            choice.setOnCheckedChangeListener { _, checked ->
                if (checked) kept.add(id) else kept.remove(id)
                highlight(checked)
                update()
            }
            title.text = note.name()
            detail.text = listOfNotNull(
                date.format(Date(note.getLong("Updated"))),
                "Pinned".takeIf { note.optBoolean("Pinned") },
                "Archived".takeIf { note.optBoolean("Archived") },
                "In Trash".takeIf { note.optBoolean("Trashed") }
            ).joinToString("  ·  ")
            tags.text = note.tags()
            tags.visibility = if (tags.text.isEmpty()) GONE else VISIBLE
            val source = note.getString("Text")
            body.text = source.ifEmpty { "(Empty)" }
            body.setTextColor(if (source.isEmpty()) neutral else ink)
            scroll.post { if (index == position) scroll.scrollTo(0, offsets[position]) }
        }

        private fun highlight(checked: Boolean) {
            choice.setTextColor(if (checked) blue else ink)
            header.setBackgroundColor(if (checked) 0xffe8f2ff.toInt() else Color.WHITE)
        }
    }

    // AppTheme is non-floating. Draw within the same safe area as the editor
    // and protect this window independently from screenshots and Recents.
    fun dialog(keep: (Set<String>) -> Unit): Dialog {
        val dialog = Dialog(context, R.style.AppTheme)
        val window = requireNotNull(dialog.window)
        window.addFlags(WindowManager.LayoutParams.FLAG_SECURE)
        window.setSoftInputMode(WindowManager.LayoutParams.SOFT_INPUT_STATE_ALWAYS_HIDDEN)
        if (Build.VERSION.SDK_INT >= 30) {
            if (Build.VERSION.SDK_INT < 35) {
                @Suppress("DEPRECATION")
                window.setDecorFitsSystemWindows(false)
            }
            setOnApplyWindowInsetsListener { view, insets ->
                val bounds = insets.getInsets(WindowInsets.Type.systemBars() or WindowInsets.Type.displayCutout())
                view.setPadding(bounds.left, bounds.top, bounds.right, bounds.bottom)
                WindowInsets.CONSUMED
            }
        }
        close.setOnClickListener { dialog.cancel() }
        keepButton.setOnClickListener {
            if (kept.isNotEmpty() && dialog.isShowing) {
                dialog.dismiss()
                keep(selected)
            }
        }
        dialog.setContentView(this)
        window.setLayout(-1, -1)
        return dialog
    }
}
