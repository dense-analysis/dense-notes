package app.densenotes

import android.content.Context
import android.content.res.ColorStateList
import android.graphics.Color
import android.graphics.drawable.RippleDrawable
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.widget.BaseAdapter
import android.widget.FrameLayout
import android.widget.ImageView
import android.widget.ListView
import org.json.JSONObject

// A modal drawer in the existing secure window, inside the system bar insets.
// Keep the same ordering, icons and counts as the desktop navigation pane.
internal class Navigation(
    context: Context,
    private val current: String,
    counts: JSONObject,
    private val select: (String) -> Unit,
    private val dismiss: () -> Unit,
    settings: () -> Unit,
    sync: () -> Unit
) : FrameLayout(context) {
    private val categories = linkedMapOf(
        "All notes" to R.drawable.ic_notes,
        "Pinned" to R.drawable.ic_pin,
        "Untagged" to R.drawable.ic_hashtag_off,
        "Archived" to R.drawable.ic_archive,
        "Trash" to R.drawable.ic_trash
    )
    private val list = ListView(context)
    private val drawer = context.column()

    init {
        elevation = context.dp(8).toFloat() // Above the floating New note button.
        setBackgroundColor(0x66000000)
        importantForAccessibility = IMPORTANT_FOR_ACCESSIBILITY_NO
        setOnClickListener { dismiss() }
        drawer.apply {
            setBackgroundColor(surface)
            elevation = context.dp(8).toFloat()
            isClickable = true
            accessibilityPaneTitle = "Views and tags"
            addView(context.actionRow().apply {
                pad(12, 8)
                addView(ImageView(context).apply { setImageResource(R.drawable.ic_launcher) },
                    context.dp(32), context.dp(32))
                fill(context.label("Dense Notes", 20, bold = true).lines())
                addView(context.icon(R.drawable.ic_close, "Close navigation", dismiss))
            })
            fill(list.apply {
                divider = null
                pad(8, 0)
                setOnItemClickListener { _, _, index, _ ->
                    val name = getItemAtPosition(index) as String
                    dismiss()
                    select(name)
                }
            })
            divider()
            addView(context.actionRow().apply {
                pad(8, 4)
                fill(context.button("Settings") { dismiss(); settings() }.apply {
                    gravity = Gravity.START or Gravity.CENTER_VERTICAL
                    symbol(R.drawable.ic_settings, neutral)
                    setTextColor(ink)
                })
                addView(context.icon(R.drawable.ic_sync, "Sync now") { dismiss(); sync() })
            })
        }
        addView(drawer)
        refresh(counts)
    }

    override fun onMeasure(widthMeasureSpec: Int, heightMeasureSpec: Int) {
        // Leave some of the notes pane visible as a target to dismiss.
        val width = MeasureSpec.getSize(widthMeasureSpec)
        drawer.layoutParams.width = minOf(context.dp(336), width - context.dp(48)).coerceAtLeast(0)
        super.onMeasure(widthMeasureSpec, heightMeasureSpec)
    }

    fun refresh(counts: JSONObject) {
        val tags = counts.keys().asSequence().filter { it.startsWith("#") }.sorted().toList()
        val names = categories.keys.toList() + listOf("Tags") + tags.ifEmpty { listOf("Add tags to organize notes") }
        val position = list.firstVisiblePosition
        val top = list.getChildAt(0)?.top ?: 0
        list.adapter = object : BaseAdapter() {
            override fun getCount() = names.size
            override fun getItem(position: Int) = names[position]
            override fun getItemId(position: Int) = position.toLong()
            override fun areAllItemsEnabled() = false
            override fun isEnabled(position: Int) = getItem(position).let { it in categories || it.startsWith("#") }
            override fun getView(position: Int, recycled: View?, parent: ViewGroup): View {
                val name = getItem(position)
                if (!isEnabled(position)) {
                    return context.label(name, 14, neutral, name == "Tags").apply { pad(14, 12) }
                }
                val selected = name == current
                val color = if (selected) blue else ink
                return context.actionRow().apply {
                    minimumHeight = context.dp(48)
                    pad(12, 4)
                    isSelected = selected
                    background = RippleDrawable(ColorStateList.valueOf(0x22086dd6),
                        context.rounded(if (selected) Color.WHITE else Color.TRANSPARENT), context.rounded(ink))
                    addView(ImageView(context).apply {
                        setImageResource(categories[name] ?: R.drawable.ic_hashtag)
                        setColorFilter(if (selected) blue else neutral)
                    }, context.dp(24), context.dp(24))
                    fill(context.label(name.removePrefix("#"), 16, color, selected).lines())
                    addView(context.label(counts.optInt(name).toString(), 13, neutral))
                }
            }
        }
        list.setSelectionFromTop(position, top)
    }
}
