package app.densenotes

import android.app.AlertDialog
import android.content.Context
import android.os.Bundle
import android.view.KeyEvent
import android.view.WindowManager
import android.view.inputmethod.EditorInfo
import android.widget.ArrayAdapter
import android.widget.AutoCompleteTextView
import android.widget.HorizontalScrollView
import android.widget.LinearLayout
import org.json.JSONArray

internal fun JSONArray?.values(): List<String> =
    if (this == null) emptyList() else (0 until length()).map(::getString)

internal class TagEditor(
    context: Context,
    private val choices: () -> List<String>,
    private val changed: (JSONArray) -> Unit
) : LinearLayout(context) {
    private val chips = context.row()
    private val scroll = HorizontalScrollView(context).apply {
        isHorizontalScrollBarEnabled = false
        addView(chips)
    }
    private var tags = emptyList<String>()
    private var dialog: AlertDialog? = null
    private var input: AutoCompleteTextView? = null
    private var selected: String? = null
    val editing get() = dialog != null

    init {
        addView(context.button("+ Add tag") { open(null) })
        fill(scroll)
    }

    fun showTags(values: List<String>) {
        tags = values
        chips.removeAllViews()
        for (value in tags) {
            val chip = context.button("#$value") { open(value) }.apply {
                contentDescription = "Edit tag $value"
                textSize = 14f
                minHeight = context.dp(36)
                background = context.rounded(surface, 18)
            }
            chips.addView(chip, LayoutParams(-2, -2).apply { marginEnd = context.dp(6) })
        }
    }

    fun saveState(out: Bundle) {
        input?.let {
            out.putString("tagInput", it.text.toString())
            out.putString("tagOriginal", selected)
        }
    }

    fun restore(state: Bundle) {
        state.getString("tagInput")?.let { draft ->
            post { if (isAttachedToWindow) open(state.getString("tagOriginal"), draft) }
        }
    }

    override fun onDetachedFromWindow() {
        dialog?.dismiss()
        super.onDetachedFromWindow()
    }

    private fun open(original: String?, draft: String = original.orEmpty()) {
        selected = original
        val field = AutoCompleteTextView(context).apply {
            styleField(draft, "Tag name")
            setSelection(length())
            imeOptions = EditorInfo.IME_ACTION_DONE
            threshold = 1
            setAdapter(ArrayAdapter(context, android.R.layout.simple_dropdown_item_1line, choices() - tags.toSet()))
        }
        input = field
        fun commit(replacements: List<String>) {
            val updated = tags.toMutableList()
            val index = updated.indexOf(original)
            if (index < 0) updated.addAll(replacements) else {
                updated.removeAt(index)
                updated.addAll(index, replacements)
            }
            showTags(updated.distinct())
            if (original == null) scroll.post { scroll.fullScroll(FOCUS_RIGHT) }
            changed(JSONArray(tags))
            dialog?.dismiss()
        }
        val prompt = AlertDialog.Builder(context)
            .setTitle(if (original == null) "Add tag" else "Edit tag")
            .setView(context.column().apply { pad(20, 12); addView(field) })
            .setNegativeButton("Cancel", null)
            .setPositiveButton(if (original == null) "Add" else "Save", null)
        if (original != null) prompt.setNeutralButton("Remove") { _, _ -> commit(emptyList()) }
        val alert = prompt.create()
        dialog = alert
        alert.setOnDismissListener { dialog = null; input = null }
        alert.window?.setSoftInputMode(WindowManager.LayoutParams.SOFT_INPUT_STATE_ALWAYS_VISIBLE)
        field.requestFocus()
        alert.show()
        val save = alert.getButton(AlertDialog.BUTTON_POSITIVE)
        save.setOnClickListener {
            val names = field.text.split(',').map { it.trim().removePrefix("#").trim() }.filter(String::isNotBlank)
            if (names.isEmpty()) field.error = "Enter a tag name" else commit(names)
        }
        field.setOnEditorActionListener { _, action, event ->
            // Physical keyboards send an Enter event with IME_NULL.
            when {
                event?.keyCode == KeyEvent.KEYCODE_ENTER ||
                    event?.keyCode == KeyEvent.KEYCODE_NUMPAD_ENTER -> {
                    if (event.action == KeyEvent.ACTION_DOWN && event.repeatCount == 0) save.performClick()
                    true
                }
                action == EditorInfo.IME_ACTION_DONE -> save.performClick()
                else -> false
            }
        }
    }
}
