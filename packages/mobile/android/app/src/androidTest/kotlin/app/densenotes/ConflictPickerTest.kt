package app.densenotes

import android.app.Instrumentation
import android.content.res.Configuration
import android.view.ContextThemeWrapper
import android.view.View
import android.view.ViewGroup
import android.widget.CheckBox
import android.widget.ScrollView
import android.widget.TextView
import org.json.JSONArray
import org.json.JSONObject
import java.util.concurrent.FutureTask

private fun View.conflictViews(): Sequence<View> = sequence {
    if (visibility != View.VISIBLE) return@sequence
    yield(this@conflictViews)
    if (this@conflictViews is ViewGroup) {
        for (i in 0 until childCount) yieldAll(getChildAt(i).conflictViews())
    }
}

private fun ConflictPicker.sizeForTest(width: Int, height: Int) {
    measure(View.MeasureSpec.makeMeasureSpec(context.dp(width), View.MeasureSpec.EXACTLY),
        View.MeasureSpec.makeMeasureSpec(context.dp(height), View.MeasureSpec.EXACTLY))
    layout(0, 0, measuredWidth, measuredHeight)
}

// Exercise both layout paths with an existing selection and identical titles.
// The current version is deliberately last in the supplied snapshot.
internal fun Instrumentation.conflictPickerChecks() = withEditorWindow { host ->
    fun <T> ui(block: () -> T): T {
        val task = FutureTask(block)
        runOnMainSync(task)
        return task.get()
    }
    fun note(id: String, text: String) = JSONObject()
        .put("ID", id).put("Title", "Travel plans").put("Text", text)
        .put("Tags", JSONArray().put("Trip")).put("Updated", 100000L)
    val current = "- [ ] Pack\n".repeat(100)
    val versions = JSONArray()
        .put(note("two", "# First stop").put("Archived", true))
        .put(note("three", "").put("Trashed", true))
        .put(note("one", current).put("Pinned", true))
    val original = versions.toString()
    ui {
        fun pickerForScale(scale: Float): ConflictPicker {
            val config = Configuration(host.resources.configuration).apply { fontScale = scale }
            val context = ContextThemeWrapper(host.createConfigurationContext(config), R.style.AppTheme)
            return ConflictPicker(context, versions, "one")
        }
        val picker = pickerForScale(1f)
        fun checkboxes() = picker.conflictViews().filterIsInstance<CheckBox>().toList()
        fun previews() = picker.conflictViews().filterIsInstance<ScrollView>().toList()
        fun action(name: String) = picker.conflictViews().single { it.contentDescription == name }
        fun text(value: String) = picker.conflictViews().filterIsInstance<TextView>()
            .single { it.text.toString() == value }

        picker.sizeForTest(320, 640)
        check(checkboxes().first().isChecked && !checkboxes().last().isChecked)
        check(text(current).isTextSelectable && text("# First stop").isTextSelectable)
        check(previews().size == 2 && previews().all { it.height > host.dp(80) })
        val panels = previews().map { it.parent as View }
        check(panels[0].bottom <= panels[1].top)
        check(panels.all { it.width >= host.dp(280) })
        previews().first().scrollTo(0, host.dp(120))
        check(previews().first().scrollY > 0 && previews().last().scrollY == 0)
        checkboxes().first().performClick()
        check(picker.selected.isEmpty() && !action("Keep selected").isEnabled)
        checkboxes().last().performClick()
        check(picker.selected == setOf("two") && action("Keep selected").isEnabled)
        action("Next version").performClick()
        check(!action("Next version").isEnabled && !checkboxes().last().isChecked)
        check(text("(Empty)").isTextSelectable)
        checkboxes().last().performClick()
        checkboxes().first().performClick()
        check(action("Keep all").isEnabled && picker.selected.size == 3)

        picker.sizeForTest(780, 360)
        check(panels[0].right <= panels[1].left && panels[0].top == panels[1].top)
        check(checkboxes().all { it.isChecked })
        action("Previous version").performClick()
        check(text("# First stop").isTextSelectable && checkboxes().last().isChecked)
        picker.sizeForTest(320, 360)
        check(previews().single().height > 0 && checkboxes().single().isChecked)
        checkboxes().single().performClick()
        check(picker.selected == setOf("two", "three"))
        action("Next version").performClick()
        check(text("# First stop").isTextSelectable && checkboxes().single().isChecked)
        picker.sizeForTest(320, 640)
        check(!checkboxes().first().isChecked && checkboxes().last().isChecked)
        check(text("2 of 3 selected").text.isNotEmpty() && versions.toString() == original)
        val large = pickerForScale(2f)
        large.sizeForTest(320, 420)
        check(large.conflictViews().filterIsInstance<ScrollView>().single().height >= host.dp(48))
        check(large.conflictViews().single { it.contentDescription == "Keep selected" }.height >= host.dp(48))
    }

    var result: Set<String>? = null
    val picker = ui { ConflictPicker(host, versions, "one") }
    val dialog = ui { picker.dialog { result = it }.apply { show() } }
    try {
        waitForIdleSync()
        ui {
            val window = checkNotNull(dialog.window)
            check(!window.isFloating)
            window.checkCaptureBlocked(false)
            check(picker.width > 0 && picker.height > 0 && !picker.isSaveFromParentEnabled)
            val selected = picker.conflictViews().filterIsInstance<CheckBox>().single { it.isChecked }
            selected.performClick()
            val keep = picker.conflictViews().single { it.contentDescription == "Keep selected" }
            check(!keep.isEnabled && dialog.isShowing && result == null)
            selected.performClick()
            keep.performClick()
            check(result == setOf("one") && !dialog.isShowing)
            result = null
            host.window.setCaptureBlocked(true)
            val cancelled = ConflictPicker(host, versions, "one")
            val second = cancelled.dialog { result = it }.apply { show() }
            checkNotNull(second.window).checkCaptureBlocked(true)
            cancelled.conflictViews().single { it.contentDescription == "Cancel" }.performClick()
            check(result == null && !second.isShowing)
        }
    } finally {
        ui { dialog.dismiss() }
    }
}
