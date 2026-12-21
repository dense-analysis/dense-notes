package app.densenotes

import android.content.Context
import android.view.KeyEvent
import android.view.View
import android.widget.ImageButton
import android.widget.LinearLayout
import android.widget.TextView

// Keep both rows outside the scrollable note so the keyboard and a long
// document never cover the mode, formatting or history controls.
internal class EditorBar(
    context: Context,
    private val body: MarkdownEditor,
    back: () -> Unit,
    togglePin: () -> Unit,
    move: (Boolean) -> Unit,
    menu: (View) -> Unit
) : LinearLayout(context) {
    val status = context.label("", 12, neutral).lines()
    val progress = context.label("", 12, blue, true).lines()
    private val mode = context.button("") { body.switchMode(); updateMode() }.apply {
        textSize = 14f
        setTextColor(ink)
    }
    private val pin = context.icon(R.drawable.ic_pin, "Pin", togglePin)
    private val undo = context.icon(R.drawable.ic_undo, "Undo") { move(false) }
    private val redo = context.icon(R.drawable.ic_redo, "Redo") { move(true) }
    private var compact = false

    init {
        orientation = VERTICAL
        updateMode()
        addView(context.actionRow().apply {
            pad(4, 0)
            addView(context.icon(R.drawable.ic_arrow_left, "Back to notes", back))
            fill(context.column().apply { addView(status); addView(progress) })
            addView(mode)
            addView(pin)
            addView(context.icon(R.drawable.ic_more, "Note actions") {}.apply { setOnClickListener(menu) })
        })
        addView(context.actionRow().apply {
            pad(4, 0)
            fill(body.toolbar)
            addView(undo)
            addView(redo)
        })
    }

    override fun onMeasure(widthMeasureSpec: Int, heightMeasureSpec: Int) {
        val width = MeasureSpec.getSize(widthMeasureSpec)
        val narrow = width < context.dp(188) + context.dp(164) * resources.configuration.fontScale
        if (compact != narrow) {
            compact = narrow
            updateMode()
        }
        super.onMeasure(widthMeasureSpec, heightMeasureSpec)
    }

    private fun updateMode() {
        mode.showMode(body.markdown, compact)
    }

    fun update(pinned: Boolean, edits: NoteEdits) {
        val name = if (pinned) "Unpin" else "Pin"
        if (pin.contentDescription != name) {
            pin.contentDescription = name
            pin.tooltipText = name
            pin.setColorFilter(if (pinned) blue else neutral)
            pin.setImageResource(if (pinned) R.drawable.ic_pin_filled else R.drawable.ic_pin)
        }
        fun enable(button: ImageButton, available: Boolean) {
            button.isEnabled = available
            button.alpha = if (available) 1f else 0.34f
        }
        enable(undo, edits.canUndo)
        enable(redo, edits.canRedo)
    }
}

internal fun TextView.showMode(markdown: Boolean, compact: Boolean) {
    val name = if (markdown) "Formatted" else "Markdown"
    text = if (compact) "" else name
    contentDescription = name
    tooltipText = name
    pad(if (compact) 14 else 4, 0)
    symbol(if (markdown) R.drawable.ic_markdown else R.drawable.ic_code, neutral, if (compact) 20 else 18)
}

internal fun KeyEvent.historyShortcut(): Boolean? = when {
    keyCode == KeyEvent.KEYCODE_Z && hasModifiers(KeyEvent.META_CTRL_ON) -> false
    keyCode == KeyEvent.KEYCODE_Z && hasModifiers(KeyEvent.META_CTRL_ON or KeyEvent.META_SHIFT_ON) -> true
    keyCode == KeyEvent.KEYCODE_Y && hasModifiers(KeyEvent.META_CTRL_ON) -> true
    else -> null
}
