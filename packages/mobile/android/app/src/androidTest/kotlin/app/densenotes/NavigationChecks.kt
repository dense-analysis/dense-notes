package app.densenotes

import android.app.Activity
import android.app.Instrumentation
import android.view.View.MeasureSpec
import android.widget.EditText
import android.widget.FrameLayout
import android.widget.ListView
import android.widget.TextView
import mobile.Client
import mobile.Mobile
import org.json.JSONObject
import java.nio.file.Files

internal fun Instrumentation.navigationChecks(password: String) {
    val folder = Files.createTempDirectory(targetContext.cacheDir.toPath(), "navigation-").toFile()
    try {
        val client = Mobile.open(folder.absolutePath, password.toByteArray(), true)
        try {
            withEditorWindow { host -> ui { host.checkNavigation(client) } }
        } finally {
            client.close()
        }
    } finally {
        folder.deleteRecursively()
    }
}

private fun Activity.checkNavigation(client: Client) {
    val first = JSONObject(client.save(JSONObject(client.create("")).put("Title", "Trip")
        .put("Pinned", true).toString()))
    val meeting = JSONObject(client.save(JSONObject(client.create("work")).put("Title", "Meeting").toString()))

    // The activity keeps the same list while the editor is open. Capture the
    // note handed to the editor, then resume the list as the activity does.
    val root = FrameLayout(this)
    setContentView(root)
    var opened: JSONObject? = null
    val page = NoteList(this, client, {
        opened = it
        root.removeAllViews()
    }, { error("Unexpected settings") })
    fun showList() {
        root.addView(page)
        page.refresh(JSONObject(client.status()))
    }
    showList()
    val search = page.tree().filterIsInstance<EditText>().single()
    val rows = page.tree().filterIsInstance<ListView>().single()
    fun drawer(): ListView {
        check(page.tree().single { it.contentDescription == "Views and tags" }.performClick())
        return page.tree().filterIsInstance<Navigation>().single().tree().filterIsInstance<ListView>().single()
    }
    fun ListView.choose(matches: (Any) -> Boolean) {
        val i = (0 until count).single { matches(getItemAtPosition(it)) }
        check(performItemClick(adapter.getView(i, null, this), i, i.toLong()))
    }
    fun expectList(name: String, query: String = "") {
        check(opened == null && page.tree().none { it is Navigation })
        check(page.tree().filterIsInstance<TextView>().any { it.text.toString() == name })
        check(search.text.toString() == query)
    }
    fun select(name: String) {
        drawer().choose { it == name }
        expectList(name)
    }
    fun returnFrom(title: String) {
        check(opened?.getString("Title") == title) { "Expected $title, opened ${opened?.name()}" }
        opened = null
        showList()
    }
    fun visit(title: String) {
        rows.choose { (it as JSONObject).getString("Title") == title }
        returnFrom(title)
    }

    select("Pinned")
    search.setText("Trip")
    visit("Trip")
    expectList("Pinned", "Trip")
    select("#work")
    visit("Meeting")
    expectList("#work")
    search.setText("Meet")
    drawer()
    page.goBack()
    expectList("#work", "Meet")
    page.goBack()
    expectList("#work")
    // A sync while away should reopen the latest revision.
    val updated = JSONObject(client.save(first.put("Title", "Trip plans").toString()))
    page.goBack()
    returnFrom("Trip plans")
    expectList("Pinned", "Trip")
    page.goBack()
    expectList("Pinned")
    page.goBack()
    expectList("All notes")

    visit("Meeting")
    visit("Trip plans")
    visit("Trip plans")
    page.goBack()
    returnFrom("Meeting")
    repeat(2) {
        page.goBack()
        expectList("All notes")
    }

    select("Archived")
    select("Trash")
    select("Trash")
    page.goBack()
    expectList("Archived")
    page.goBack()
    expectList("All notes")

    select("Pinned")
    visit("Trip plans")
    select("Archived")
    client.deleteNote(client.save(updated.put("Trashed", true).toString()))
    page.goBack()
    expectList("Pinned")
    page.goBack()
    expectList("All notes")

    // If the last note with a tag moves, skip the vanished tag as well.
    select("#work")
    visit("Meeting")
    select("Trash")
    client.save(meeting.put("Archived", true).toString())
    page.goBack()
    expectList("All notes")

    // Change the rows on screen before navigating back to a scrolled list.
    repeat(6) { client.save(JSONObject(client.create("")).put("Title", "Row $it").toString()) }
    page.refresh(JSONObject(client.status()))
    fun layoutList() {
        fun exact(size: Int) = MeasureSpec.makeMeasureSpec(dp(size), MeasureSpec.EXACTLY)
        page.measure(exact(360), exact(320))
        page.layout(0, 0, page.measuredWidth, page.measuredHeight)
    }
    layoutList()
    rows.setSelectionFromTop(2, -7)
    layoutList()
    val title = (rows.getItemAtPosition(2) as JSONObject).getString("Title")
    visit(title)
    select("Trash")
    layoutList()
    page.goBack()
    returnFrom(title)
    layoutList()
    check(rows.firstVisiblePosition == 2 && rows.getChildAt(0).top == -7)
}
