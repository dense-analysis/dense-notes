package app.densenotes

import android.app.AlertDialog
import android.content.Context
import android.widget.CheckBox
import android.widget.ScrollView
import org.json.JSONArray
import java.text.DateFormat
import java.util.Date

// Shows the exact snapshots passed to Resolve. A newer sync must never silently
// substitute a different version for one the user just reviewed.
internal class ConflictPicker(context: Context, versions: JSONArray, current: String) : ScrollView(context) {
    private val choices = mutableMapOf<String, CheckBox>()
    val selected get() = choices.filterValues { it.isChecked }.keys

    init {
        importantForAutofill = IMPORTANT_FOR_AUTOFILL_NO_EXCLUDE_DESCENDANTS
        val content = context.column()
        content.pad(20, 8)
        addView(content)
        val date = DateFormat.getDateTimeInstance(DateFormat.MEDIUM, DateFormat.MEDIUM)
        for (i in 0 until versions.length()) {
            val note = versions.getJSONObject(i)
            val id = note.getString("ID")
            if (i > 0) content.divider()
            val choice = CheckBox(context).apply {
                text = note.name()
                textSize = 17f
                setTextColor(ink)
                minHeight = context.dp(48)
                isChecked = id == current
            }
            choices[id] = choice
            content.addView(choice)
            val info = listOf(
                if (id == current) "Current note" else "",
                date.format(Date(note.getLong("Updated"))),
                if (note.optBoolean("Pinned")) "Pinned" else "",
                if (note.optBoolean("Archived")) "Archived" else "",
                if (note.optBoolean("Trashed")) "In Trash" else "",
                note.tags()
            ).filter { it.isNotBlank() }.joinToString("  ·  ")
            content.addView(context.label(info, 14, neutral))
            val preview = context.label(note.getString("Text").ifEmpty { "(Empty)" }, 16)
            preview.pad(0, 12)
            preview.setTextIsSelectable(true)
            content.addView(preview)
        }
    }

    fun dialog(keep: (Set<String>) -> Unit): AlertDialog {
        val dialog = AlertDialog.Builder(context)
            .setTitle("Resolve conflict")
            .setView(context.column().apply {
                addView(context.label("Select one or more versions to keep. The others move to Trash.", 15)
                    .apply { pad(20, 10) })
                fill(this@ConflictPicker)
            })
            .setNegativeButton("Cancel", null)
            .setPositiveButton("Keep selected") { _, _ -> keep(selected) }
            .privateDialog()
        dialog.setOnShowListener {
            val apply = dialog.getButton(AlertDialog.BUTTON_POSITIVE)
            apply.isEnabled = selected.isNotEmpty()
            for (choice in choices.values) {
                choice.setOnCheckedChangeListener { _, _ -> apply.isEnabled = selected.isNotEmpty() }
            }
        }
        return dialog
    }
}
