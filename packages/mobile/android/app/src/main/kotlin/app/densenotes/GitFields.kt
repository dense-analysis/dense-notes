package app.densenotes

import android.content.Context
import android.graphics.Color
import android.text.InputType
import android.view.Gravity
import android.view.View
import android.widget.LinearLayout.LayoutParams
import android.widget.ScrollView
import org.json.JSONObject

internal class GitFields(
    private val context: Context,
    private val settings: JSONObject,
    firstRun: Boolean,
    importKey: () -> Unit,
    removeKey: () -> Unit,
) {
    private val repo = context.field(settings.getString("Repository"), "git@host:owner/notes.git").apply {
        inputType = InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_VARIATION_URI
    }
    private val branch = context.field(settings.getString("Branch"), "main").apply {
        inputType = InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS
    }
    private val key = context.button("Import SSH key", importKey)
    private val remove = context.button("Remove", removeKey)

    val form = context.column().apply {
        val address = input("SSH repository", repo)
        val ref = input("Branch", branch)
        if (firstRun) {
            addView(address)
            addView(ref)
            key.background = context.rounded(surface)
        } else {
            addView(context.row().apply {
                fill(address)
                addView(ref, LayoutParams(context.dp(94), -2).apply { marginStart = context.dp(10) })
            })
        }
        addView(context.label("Choose a private key without a passphrase. The first connection remembers this host.",
            14, neutral).apply { pad(0, 6) })
        addView(context.actionRow().apply {
            if (firstRun) fill(key) else addView(key)
            addView(remove)
        })
        keyImported(settings.getString("KeyPath").isNotEmpty())
    }

    private fun input(title: String, field: View) = context.column().apply {
        pad(0, 6)
        field.id = View.generateViewId()
        addView(context.label(title, 13, neutral, bold = true).apply {
            pad(0, 3)
            labelFor = field.id
        })
        field.minimumHeight = context.dp(48)
        addView(field)
    }

    fun keyImported(imported: Boolean) {
        key.text = if (imported) "Replace SSH key" else "Import SSH key"
        remove.visibility = if (imported) View.VISIBLE else View.GONE
    }

    fun draft(): JSONObject =
        settings.put("Repository", repo.text.toString()).put("Branch", branch.text.toString())

    fun setupScreen(save: () -> Unit, skip: () -> Unit) = ScrollView(context).apply {
        isFillViewport = true
        addView(context.column().apply {
            gravity = Gravity.CENTER_VERTICAL
            pad(24, 20)
            addView(context.label("Set up Git sync", 24, bold = true).apply { symbol(R.drawable.ic_sync, blue, 28) })
            addView(context.label("Your notebook is ready. Connect a private repository now or later in Settings.",
                16).apply { pad(0, 10) })
            addView(form)
            addView(context.button("Save and continue") {
                if (repo.text.isBlank()) {
                    repo.requestFocus()
                    repo.error = "Enter an SSH repository or skip for now."
                } else save()
            }.apply {
                setTextColor(Color.WHITE)
                background = context.rounded(blue)
            }, LayoutParams(-1, -2).apply { topMargin = context.dp(20) })
            addView(context.button("Skip for now", skip), LayoutParams(-1, -2).apply { topMargin = context.dp(8) })
        })
    }
}
