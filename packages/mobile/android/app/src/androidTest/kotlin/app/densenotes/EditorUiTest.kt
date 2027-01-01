package app.densenotes

import android.content.Context
import android.text.Spanned
import android.text.style.ImageSpan
import android.view.KeyEvent
import android.view.Menu
import android.view.View
import android.view.ViewGroup
import android.widget.CheckBox
import android.widget.EditText
import android.widget.ListView
import android.widget.ScrollView
import android.widget.TableLayout
import android.widget.TextView
import mobile.Client
import org.json.JSONArray
import org.json.JSONObject

private fun View.children(): Sequence<View> = sequence {
    yield(this@children)
    if (this@children is ViewGroup) {
        for (i in 0 until childCount) yieldAll(getChildAt(i).children())
    }
}

private fun View.measureEditor(width: Int, height: Int = 640) {
    measure(View.MeasureSpec.makeMeasureSpec(context.dp(width), View.MeasureSpec.EXACTLY),
        View.MeasureSpec.makeMeasureSpec(context.dp(height), View.MeasureSpec.AT_MOST))
    layout(0, 0, measuredWidth, measuredHeight)
}

private fun historyUi(context: Context, client: Client, note: JSONObject) {
    val source = "# **Previous**\n\n- [x] Packed\n\n| A | B |\n|---|---|\n| One | Two |"
    val old = JSONObject(note.toString()).put("Revision", "historical")
        .put("Updated", 1700000000000L).put("Text", source).put("Title", "Before")
    var restored: String? = null
    var closed = false
    val picker = VersionPicker(context, client, note) { closed = true }
    val guide = JSONArray(client.list("All notes", "")).getJSONObject(0)
    picker.display(JSONArray().put(old).put(guide)) { restored = it }
    fun size(width: Int, height: Int) {
        picker.measure(View.MeasureSpec.makeMeasureSpec(context.dp(width), View.MeasureSpec.EXACTLY),
            View.MeasureSpec.makeMeasureSpec(context.dp(height), View.MeasureSpec.EXACTLY))
        picker.layout(0, 0, picker.measuredWidth, picker.measuredHeight)
    }
    fun tool(name: String) = picker.children().single { it.contentDescription == name }
    val list = picker.children().filterIsInstance<ListView>().single()
    val preview = picker.children().filterIsInstance<ScrollView>().single()
    fun choose(i: Int) = check(list.performItemClick(list.adapter.getView(i, null, list), i, i.toLong()))
    fun text(value: String) = preview.children().filterIsInstance<TextView>().single { it.text.toString() == value }
    size(320, 640)
    check(!picker.isSaveFromParentEnabled && list.width == picker.width && preview.visibility == View.GONE)
    check(list.children().filterIsInstance<NoteRow>().count() == 3)
    check(list.children().filterIsInstance<TextView>().any { it.text.startsWith("Current version") })
    choose(1)
    size(320, 640)
    check(list.visibility == View.GONE && preview.width == picker.width)
    check(text("Previous").isTextSelectable && text("One").isTextSelectable)
    check(preview.children().filterIsInstance<TableLayout>().single().childCount == 2)
    val checked = preview.children().filterIsInstance<CheckBox>().single()
    check(checked.isChecked && !checked.isEnabled && preview.children().none { it is EditText })
    check(tool("Markdown").performClick() && text(source).isTextSelectable)
    check(tool("Formatted").performClick() && text("Previous").isTextSelectable)
    check(tool("Back to versions").performClick() && !closed && list.visibility == View.VISIBLE)
    size(760, 360)
    check(list.right <= preview.left && preview.height > 0 && tool("Restore version").isEnabled)
    choose(0)
    check(!tool("Restore version").isEnabled && text(note.getString("Text")).isTextSelectable)
    choose(2)
    check(tool("View image").isClickable && tool("View Mermaid diagram").isClickable)
    check(preview.children().none { it is ImagePreview || it is EditText })
    choose(1)
    check(tool("Restore version").performClick() && restored == "historical")
    picker.goBack()
    check(!closed && old.getString("Text") == source)
    picker.message("The note changed.")
    picker.goBack()
    check(closed)
}

internal fun editorUi(context: Context, client: Client) {
    // The attached client has the welcome note only. Keep the test edits off disk.
    check(JSONObject(client.counts()).getInt("All notes") == 1)
    val session = SessionEdits()
    val note = JSONObject(client.create("first")).put("Text", "A🦊").put("Revision", "original")
    val edits = session.open(note)
    val body = MarkdownEditor(context, note.getString("Text")) { edits.change(note, "Text", it) }
    val bar = EditorBar(context, body, {}, { edits.change(note, "Pinned", true) },
        { redo -> edits.move(note, redo) }, {})
    fun tool(name: String) = bar.children().single { it.contentDescription == name }
    fun update() = bar.update(note.getBoolean("Pinned"), edits)
    update()
    bar.measureEditor(360)
    check(!tool("Undo").isEnabled && !tool("Redo").isEnabled)
    for (button in listOf("Checklist", "Insert table", "Markdown")) {
        val view = tool(button) as TextView
        check(view.compoundDrawables.any { it != null && !it.bounds.isEmpty } && view.height >= context.dp(48))
    }
    for (width in listOf(320, 360, 600)) {
        bar.measureEditor(width)
        for (button in listOf("Pin", "Note actions", "Undo", "Redo")) {
            check(tool(button).right <= bar.width && tool(button).width >= context.dp(48))
        }
    }
    check(tool("Markdown").performClick() && body.markdown)
    check(tool("Formatted").performClick() && !body.markdown)
    check(tool("Pin").performClick())
    update()
    check(tool("Unpin").isEnabled && tool("Undo").performClick())
    update()
    check(!note.getBoolean("Pinned") && tool("Redo").performClick())
    check(note.getBoolean("Pinned"))
    fun shortcut(code: Int, mods: Int) = KeyEvent(0, 0, KeyEvent.ACTION_DOWN, code, 0, mods).historyShortcut()
    check(shortcut(KeyEvent.KEYCODE_Z, KeyEvent.META_CTRL_ON) == false)
    check(shortcut(KeyEvent.KEYCODE_Z, KeyEvent.META_CTRL_ON or KeyEvent.META_SHIFT_ON) == true)
    check(shortcut(KeyEvent.KEYCODE_Y, KeyEvent.META_CTRL_ON) == true)
    check(shortcut(KeyEvent.KEYCODE_Z, 0) == null)

    edits.change(note, "Title", "One 🦊")
    edits.change(note, "Title", "One big 🦊")
    edits.move(note, false)
    check(note.getString("Title") == "One 🦊" && titleCaret("One big 🦊", "One 🦊") == 4)
    edits.move(note, false)
    check(note.getString("Title").isEmpty())

    edits.change(note, "Text", "A🦁")
    check(edits.move(note, false) == 3 && note.getString("Text") == "A🦊")
    check(edits.move(note, true) == 3 && note.getString("Text") == "A🦁")
    edits.change(note, "Text", "A🦁b")
    edits.change(note, "Text", "A🦁bc")
    check(edits.move(note, false) == 3 && note.getString("Text") == "A🦁")
    edits.change(note, "Tags", JSONArray(listOf("second")))
    check(!edits.canRedo)
    edits.change(note, "Archived", true)
    edits.change(note, "Trashed", true)
    check(session.open(note) === edits)
    edits.move(note, false)
    check(!note.getBoolean("Trashed") && note.getBoolean("Archived"))
    edits.move(note, false)
    edits.move(note, false)
    check(note.tags() == "first" && !note.getBoolean("Archived"))

    val old = JSONObject(note.toString()).put("Revision", "historical").put("Updated", 1L)
        .put("Text", "Previous").put("Title", "Before").put("Pinned", false)
    historyUi(context, client, note)
    val restored = old.put("Revision", "forward")
    edits.restored(note, restored)
    edits.move(restored, false)
    check(restored.getString("Revision") == "forward" && restored.getString("Text") == "A🦁")
    check(restored.getBoolean("Pinned") && restored.getString("Title").isEmpty())
    edits.move(restored, true)
    check(restored.name() == "Before" && !restored.getBoolean("Pinned"))
    val fork = JSONObject(restored.toString()).put("ID", "copy").put("Revision", "fork")
        .put("ConflictOf", note.getString("ID"))
    val local = session.saved(restored, fork)
    check(local === edits && local.canUndo)
    local.move(fork, false)
    check(fork.getString("ID") == "copy" && fork.getString("Revision") == "fork")
    check(fork.getString("ConflictOf") == note.getString("ID"))
    check(!session.open(restored).canUndo)
    val synced = session.open(fork.put("Revision", "remote"))
    check(!synced.canUndo && !synced.canRedo)

    val bodies = listOf(
        "", "A🦊", "A🦁", "- [ ] Task", "- [x] Task\n- [ ] Next",
        "| A | B |\n|---|---|\n| 😁 | b |", "![Photo](assets/example.png)",
        "~~~mermaid\nflowchart TD\nA-->B\n~~~"
    )
    for (before in bodies) for (after in bodies) {
        val sample = JSONObject().put("Text", before)
        val history = NoteEdits("test")
        if (before == after) {
            check(!history.change(sample, "Text", after) && !history.canUndo)
        } else {
            check(history.change(sample, "Text", after))
            history.move(sample, false)
            check(sample.getString("Text") == before)
            history.move(sample, true)
            check(sample.getString("Text") == after)
        }
    }

    var filter = "Pinned"
    var closed = false
    val counts = JSONObject().put("Pinned", 1).put("All notes", 2).put("#Zoo", 1).put("#Desk", 2)
    val drawer = Navigation(context, filter, counts, { filter = it }, { closed = true }, {}, {})
    drawer.measureEditor(360)
    val list = drawer.children().filterIsInstance<ListView>().single()
    check((0 until list.count).map(list::getItemAtPosition) ==
        listOf("All notes", "Pinned", "Untagged", "Archived", "Trash", "Tags", "#Desk", "#Zoo"))
    check(!list.adapter.isEnabled(5))
    check(list.performItemClick(list.adapter.getView(6, null, list), 6, 6L))
    check(closed && filter == "#Desk")
}

internal fun listTools(context: Context) {
    val source = "- [ ] Tea\n- [x] Milk"
    val note = JSONObject().put("Text", source)
    val edits = NoteEdits("list")
    val body = MarkdownEditor(context, source) { edits.change(note, "Text", it) }
    val bar = EditorBar(context, body, {}, {}, { redo ->
        val caret = edits.move(note, redo)
        body.replace(note.getString("Text"), caret)
    }, {})
    fun tool(name: String) = bar.children().single { it.contentDescription == name }
    fun checkboxes() = body.children().filterIsInstance<CheckBox>().toList()
    fun state(value: String, vararg checked: Boolean) {
        check(body.noteText == value && note.getString("Text") == value) { body.noteText }
        check(checkboxes().map { it.isChecked } == checked.toList())
        check(mobile.Mobile.checklistSummary(value) == "${checked.count { it }} of ${checked.size} checked")
        bar.update(false, edits)
    }
    body.restore(false, 6, true)
    bar.measureEditor(320)
    val tasks = tool("Tasks") as TextView
    check(tasks.isClickable && tasks.right <= body.toolbar.width)
    check(tasks.compoundDrawables.any { it != null && !it.bounds.isEmpty })
    // This bar is measured off-screen. Invoke the native menu without a window.
    val menu = body.formatting.tasks(tasks).menu
    val items = (0 until menu.size()).map(menu::getItem)
    check(items.map { it.title.toString().trim() } == listOf("Check all", "Uncheck all", "Clear checked"))
    for (item in items) {
        val title = item.title as? Spanned
        check(item.icon != null || title?.getSpans(0, 1, ImageSpan::class.java)?.singleOrNull() != null)
    }
    fun task(name: String) {
        val item = items.single { it.title.toString().trim() == name }
        check(menu.performIdentifierAction(item.itemId, Menu.FLAG_PERFORM_NO_CLOSE))
    }
    check(checkboxes().first().performClick())
    val both = "- [x] Tea\n- [x] Milk"
    state(both, true, true)
    check(checkboxes().first().performClick())
    state(source, false, true)
    task("Clear checked")
    state("- [ ] Tea", false)
    for (action in listOf("Undo", "Redo")) {
        check(tool(action).performClick())
        if (action == "Undo") state(source, false, true) else state(both, true, true)
        check(tool(action).performClick())
        if (action == "Undo") state(both, true, true) else state(source, false, true)
        check(tool(action).performClick())
        if (action == "Undo") state(source, false, true) else state("- [ ] Tea", false)
    }
    val other = "\n\n- [x] Jam\n- [ ] Bread"
    val neither = "- [ ] Tea\n- [ ] Milk"
    note.put("Text", neither + other)
    body.replace(neither + other, 7)
    task("Check all")
    state(both + other, true, true, true, false)
    check(body.caret == 7)
    task("Uncheck all")
    state(neither + other, false, false, true, false)
    check(body.caret == 7)
    for (action in listOf("Undo", "Redo")) {
        check(tool(action).performClick())
        state(both + other, true, true, true, false)
        check(tool(action).performClick())
        state(neither + other, false, false, true, false)
    }
    for ((before, after) in listOf(
        source to "- [ ] Tea\n  - [x] Milk",
        "- Tea\n- Milk" to "- Tea\n  - Milk",
        "1. Tea\n2. Milk" to "1. Tea\n   1. Milk"
    )) {
        note.put("Text", before)
        body.replace(before, before.length)
        check(bar.children().any { it.contentDescription == "Tasks" } == (before == source))
        for ((action, expected) in listOf("Increase indent" to after, "Decrease indent" to before)) {
            val button = tool(action) as android.widget.ImageButton
            check(button.drawable != null && button.performClick())
            check(body.noteText == expected && body.caret == expected.length) { body.noteText }
        }
    }
    body.replace("Paragraph", 0)
    check(bar.children().none { it.contentDescription in listOf("Increase indent", "Decrease indent", "Tasks") })
}
