package app.densenotes

import android.content.Context
import android.view.View
import android.widget.AdapterView
import android.widget.ArrayAdapter
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.Spinner
import org.json.JSONArray
import org.json.JSONObject
import java.text.DateFormat
import java.util.Date

// Show the exact Markdown, including syntax and links, in a read-only preview.
// Switching back to Current makes comparison possible without closing it.
internal class VersionPicker(
    context: Context, current: JSONObject, previous: JSONArray, selected: (String?) -> Unit
) : LinearLayout(context) {
    init {
        orientation = VERTICAL
        importantForAutofill = IMPORTANT_FOR_AUTOFILL_NO_EXCLUDE_DESCENDANTS
        pad(20, 8)
        val versions = listOf(current) + (0 until previous.length()).map(previous::getJSONObject)
        val date = DateFormat.getDateTimeInstance(DateFormat.MEDIUM, DateFormat.MEDIUM)
        val labels = versions.mapIndexed { index, note ->
            if (index == 0) "Current" else "$index · " + date.format(Date(note.getLong("Updated")))
        }
        val title = context.label("", 18, bold = true)
        val info = context.label("", 14, neutral)
        val text = context.label("").apply {
            setTextIsSelectable(true)
            pad(0, 12)
        }
        val preview = ScrollView(context).apply {
            addView(context.column().apply {
                addView(title)
                addView(info)
                addView(text)
            })
        }
        fun show(position: Int) {
            val note = versions[position]
            title.text = note.name()
            info.text = listOf(
                if (note.optBoolean("Pinned")) "Pinned" else "",
                if (note.optBoolean("Archived")) "Archived" else "",
                if (note.optBoolean("Trashed")) "In Trash" else "",
                note.tags()
            ).filter(String::isNotBlank).joinToString("  ·  ")
            info.visibility = if (info.text.isEmpty()) GONE else VISIBLE
            text.text = note.getString("Text").ifEmpty { "(Empty)" }
            preview.scrollTo(0, 0)
            selected(if (position == 0) null else note.getString("Revision"))
        }
        addView(Spinner(context).apply {
            contentDescription = "Choose version"
            minimumHeight = context.dp(48)
            adapter = ArrayAdapter(context, android.R.layout.simple_spinner_dropdown_item, labels)
            onItemSelectedListener = object : AdapterView.OnItemSelectedListener {
                override fun onNothingSelected(parent: AdapterView<*>) = selected(null)
                override fun onItemSelected(parent: AdapterView<*>, view: View?, position: Int, id: Long) {
                    show(position)
                }
            }
            setSelection(1)
        })
        fill(preview)
        show(1)
    }
}
