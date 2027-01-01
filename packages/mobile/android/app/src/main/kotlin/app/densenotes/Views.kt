package app.densenotes

import android.app.Activity
import android.app.AlertDialog
import android.content.Context
import android.content.ContextWrapper
import android.graphics.Color
import android.graphics.Typeface
import android.graphics.drawable.ColorDrawable
import android.graphics.drawable.GradientDrawable
import android.graphics.drawable.RippleDrawable
import android.os.Build
import android.text.Editable
import android.text.SpannableString
import android.text.Spanned
import android.text.TextUtils
import android.text.TextWatcher
import android.text.style.ImageSpan
import android.view.Gravity
import android.view.MenuItem
import android.view.View
import android.view.ViewGroup.LayoutParams.MATCH_PARENT
import android.view.ViewGroup.LayoutParams.WRAP_CONTENT
import android.view.Window
import android.view.WindowManager.LayoutParams.FLAG_SECURE
import android.widget.EditText
import android.widget.ImageButton
import android.widget.LinearLayout
import android.widget.PopupMenu
import android.widget.TextView
import android.widget.Toast
import org.json.JSONObject
import kotlin.math.roundToInt

internal val ink = Color.rgb(25, 25, 28)
internal val blue = Color.rgb(8, 109, 214)
internal val neutral = Color.rgb(94, 99, 109)
internal val edge = Color.rgb(223, 225, 228)
internal val surface = Color.rgb(244, 245, 247)
internal val danger = Color.rgb(183, 41, 35)

internal fun Context.dp(value: Int) = (value * resources.displayMetrics.density).roundToInt()
internal fun View.pad(x: Int, y: Int) = setPadding(context.dp(x), context.dp(y), context.dp(x), context.dp(y))

internal fun Context.rounded(color: Int, radius: Int = 10) = GradientDrawable().apply {
    setColor(color)
    cornerRadius = dp(radius).toFloat()
}

internal fun Context.column() = LinearLayout(this).apply { orientation = LinearLayout.VERTICAL }
internal fun Context.row() = LinearLayout(this).apply { gravity = Gravity.CENTER_VERTICAL }

// Keep 8dp between visible controls, including when a neighbor is hidden.
internal fun LinearLayout.spaceActions() {
    val gap = context.dp(8)
    dividerDrawable = GradientDrawable().apply {
        setColor(Color.TRANSPARENT)
        setSize(gap, gap)
    }
    showDividers = LinearLayout.SHOW_DIVIDER_MIDDLE
}

internal fun Context.actionRow() = row().apply { spaceActions() }

internal fun LinearLayout.fill(child: View) {
    val horizontal = orientation == LinearLayout.HORIZONTAL
    addView(child, LinearLayout.LayoutParams(if (horizontal) 0 else MATCH_PARENT, if (horizontal) WRAP_CONTENT else 0, 1f))
}

internal fun LinearLayout.divider() = addView(View(context).apply { setBackgroundColor(edge) }, MATCH_PARENT, 1)

internal fun Context.label(value: CharSequence, size: Int = 16, color: Int = ink, bold: Boolean = false) =
    TextView(this).apply {
        text = value
        textSize = size.toFloat()
        setTextColor(color)
        setLinkTextColor(blue)
        if (bold) typeface = Typeface.DEFAULT_BOLD
    }

internal fun TextView.lines(maximum: Int = 1): TextView = apply {
    maxLines = maximum
    ellipsize = TextUtils.TruncateAt.END
}

internal fun EditText.showCaret() {
    isCursorVisible = true
    if (Build.VERSION.SDK_INT >= 29) {
        textCursorDrawable = context.rounded(blue, 1).apply { setSize(context.dp(2), context.dp(20)) }
    }
}

internal fun Context.field(value: String, placeholder: String) = EditText(this).apply {
    styleField(value, placeholder)
}

internal fun EditText.styleField(value: String, placeholder: String) {
    background = context.rounded(surface)
    setSingleLine(true)
    setText(value)
    showCaret()
    hint = placeholder
    setTextColor(ink)
    setHintTextColor(neutral)
    textSize = 16f
    pad(12, 10)
}

internal fun EditText.watch(changed: () -> Unit) {
    addTextChangedListener(object : TextWatcher {
        override fun afterTextChanged(s: Editable?) = changed()
        override fun beforeTextChanged(s: CharSequence?, start: Int, count: Int, after: Int) {}
        override fun onTextChanged(s: CharSequence?, start: Int, before: Int, count: Int) {}
    })
}

internal fun Context.icon(image: Int, description: String, action: () -> Unit) = ImageButton(this).apply {
    layoutParams = LinearLayout.LayoutParams(dp(48), dp(48))
    contentDescription = description
    tooltipText = description
    setImageResource(image)
    setColorFilter(neutral)
    background = RippleDrawable(android.content.res.ColorStateList.valueOf(0x22086dd6), null, rounded(ink, 24))
    setOnClickListener { action() }
}

internal fun Context.button(title: String, click: () -> Unit) = label(title, 16, blue, true).apply {
    gravity = Gravity.CENTER
    minWidth = dp(48)
    minHeight = dp(48)
    pad(12, 0)
    background = RippleDrawable(android.content.res.ColorStateList.valueOf(0x22086dd6), null, ColorDrawable(ink))
    setOnClickListener { click() }
}

internal fun TextView.symbol(image: Int, color: Int, size: Int = 20, trailing: Boolean = false) {
    val icon = context.getDrawable(image)!!.mutate()
    icon.setTint(color)
    icon.setBounds(0, 0, context.dp(size), context.dp(size))
    // Android 9 can leave relative drawables unresolved for a dynamically
    // sized toolbar. Choose the edge before the first measurement.
    val rtl = resources.configuration.layoutDirection == View.LAYOUT_DIRECTION_RTL
    if (rtl != trailing) {
        setCompoundDrawables(null, null, icon, null)
    } else {
        setCompoundDrawables(icon, null, null, null)
    }
    compoundDrawablePadding = if (text.isEmpty()) 0 else context.dp(6)
}

internal class ActionMenu(private val anchor: View) : PopupMenu(anchor.context, anchor) {
    init {
        if (Build.VERSION.SDK_INT >= 29) setForceShowIcon(true)
    }

    fun action(name: String, icon: Int, block: () -> Unit): MenuItem {
        // Android 9 hides native popup icons and has no force-show API.
        val id = menu.size() + 1
        val item = if (Build.VERSION.SDK_INT >= 29) menu.add(0, id, 0, name).setIcon(icon)
        else menu.add(0, id, 0, SpannableString("   $name").apply {
            setSpan(ImageSpan(anchor.context, icon), 0, 1, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE)
        })
        return item.setOnMenuItemClickListener { block(); true }
    }
}

internal fun Context.message(text: String) = Toast.makeText(this, text, Toast.LENGTH_LONG).show()

internal fun Window.setCaptureBlocked(blocked: Boolean) {
    if (blocked) addFlags(FLAG_SECURE) else clearFlags(FLAG_SECURE)
}

// Dialogs have independent windows. Their themes can wrap the activity
// in several contexts, including for a confirmation over another dialog.
internal fun Window.inheritCapturePolicy() {
    val host = generateSequence(context) { (it as? ContextWrapper)?.baseContext }
        .filterIsInstance<Activity>().firstOrNull() ?: return
    setCaptureBlocked(host.window.attributes.flags and FLAG_SECURE != 0)
}

internal fun AlertDialog.Builder.privateDialog() = create().apply {
    window?.inheritCapturePolicy()
}

internal fun JSONObject.name() = optString("Title").ifBlank { "Untitled" }
internal fun JSONObject.tags(): String {
    val tags = optJSONArray("Tags") ?: return ""
    return (0 until tags.length()).joinToString(", ") { tags.getString(it) }
}
