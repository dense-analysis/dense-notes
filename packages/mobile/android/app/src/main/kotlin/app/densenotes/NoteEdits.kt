package app.densenotes

import android.os.SystemClock
import org.json.JSONArray
import org.json.JSONObject

// In-memory steps belong to the exact revision last edited, including while
// navigating away to Archive or Trash. Never put plaintext in a state Bundle.
internal class SessionEdits {
    private val recent = LinkedHashMap<String, NoteEdits>(16, 0.75f, true)

    fun open(note: JSONObject): NoteEdits {
        val id = note.getString("ID")
        val revision = note.optString("Revision")
        val known = recent[id]
        if (known?.revision == revision) {
            known.finishTyping()
            return known
        }
        recent.entries.removeAll { !it.value.canUndo && !it.value.canRedo }
        val fresh = NoteEdits(revision)
        recent[id] = fresh
        // One oversized paste may exceed a note's budget. Do not retain
        // many of them while switching between large notes.
        while (recent.size > 16 || recent.values.sumOf { it.size.toLong() } > 4L * 1024 * 1024) {
            recent.remove(recent.keys.first())
        }
        return fresh
    }

    // A concurrent save can put the local edit in a new conflict copy.
    // Follow that copy only if its editable content is still identical.
    fun saved(previous: JSONObject, saved: JSONObject): NoteEdits {
        val id = saved.getString("ID")
        val original = previous.getString("ID")
        val edits = recent.remove(original) ?: return open(saved)
        if (id != original && (previous.getString("Text") != saved.getString("Text") ||
                Properties(previous) != Properties(saved))) return open(saved)
        edits.revision = saved.getString("Revision")
        recent[id] = edits
        return edits
    }

    fun forget(id: String) { recent.remove(id) }
}

// Store only the part that changed, in EditText's UTF-16 coordinates.
// This also gives the caret position after undoing a deletion or replacement.
private class Splice(val at: Int, val removed: String, val inserted: String) {
    val size get() = removed.length + inserted.length

    val single: Boolean get() = size <= 2 && '\n' !in inserted && '\n' !in removed &&
        inserted.codePointCount(0, inserted.length) + removed.codePointCount(0, removed.length) == 1

    fun merge(next: Splice): Splice? {
        if (size >= 80) return null
        return when {
            removed.isEmpty() && next.removed.isEmpty() && at + inserted.length == next.at ->
                Splice(at, "", inserted + next.inserted)
            inserted.isEmpty() && next.inserted.isEmpty() && next.at + next.removed.length == at ->
                Splice(next.at, next.removed + removed, "")
            inserted.isEmpty() && next.inserted.isEmpty() && next.at == at ->
                Splice(at, removed + next.removed, "")
            else -> null
        }
    }

    fun apply(note: JSONObject, redo: Boolean): Int {
        val old = if (redo) removed else inserted
        val new = if (redo) inserted else removed
        note.put("Text", note.getString("Text").replaceRange(at, at + old.length, new))
        return at + new.length
    }

    companion object {
        fun between(old: String, new: String): Splice? {
            if (old == new) return null
            val limit = minOf(old.length, new.length)
            var start = 0
            while (start < limit && old[start] == new[start]) start++
            if (start > 0 && old[start - 1].isHighSurrogate()) start--
            var tail = 0
            while (tail < limit - start && old[old.lastIndex - tail] == new[new.lastIndex - tail]) tail++
            if (tail > 0 && old[old.length - tail].isLowSurrogate()) tail--
            return Splice(start, old.substring(start, old.length - tail), new.substring(start, new.length - tail))
        }
    }
}

internal fun titleCaret(before: String, after: String): Int {
    val edit = Splice.between(before, after) ?: return after.length
    return edit.at + edit.inserted.length
}

private data class Properties(
    val title: String, val tags: List<String>, val pinned: Boolean, val archived: Boolean, val trashed: Boolean
) {
    constructor(note: JSONObject) : this(note.getString("Title"), note.optJSONArray("Tags").values(),
        note.getBoolean("Pinned"), note.getBoolean("Archived"), note.getBoolean("Trashed"))

    val size get() = title.length + tags.sumOf { it.length }

    fun apply(note: JSONObject) {
        note.put("Title", title).put("Tags", JSONArray(tags)).put("Pinned", pinned)
            .put("Archived", archived).put("Trashed", trashed)
    }
}

private class Step(val body: Splice?, val before: Properties?, val after: Properties?, val typing: Splice?) {
    val size = (body?.size ?: 0) + (before?.size ?: 0) + (after?.size ?: 0)

    fun merge(next: Step): Step? {
        if ((body == null) != (next.body == null) || next.typing == null) return null
        val combined = typing?.merge(next.typing) ?: return null
        return if (body == null) Step(null, before, next.after, combined)
            else Step(combined, null, null, combined)
    }

    fun apply(note: JSONObject, redo: Boolean): Int? {
        (if (redo) after else before)?.apply(note)
        return body?.apply(note, redo)
    }
}

internal class NoteEdits(var revision: String) {
    private val steps = ArrayList<Step>()
    var size = 0
        private set
    private var position = 0
    private var lastEdit = 0L
    val canUndo get() = position > 0
    val canRedo get() = position < steps.size

    fun available(redo: Boolean) = if (redo) canRedo else canUndo

    fun change(note: JSONObject, key: String, value: Any): Boolean {
        val step = if (key == "Text") {
            val delta = Splice.between(note.getString(key), value as String) ?: return false
            note.put(key, value)
            Step(delta, null, null, delta.takeIf { it.single })
        } else {
            val before = Properties(note)
            note.put(key, value)
            val after = Properties(note)
            if (before == after) return false
            val title = Splice.between(before.title, after.title)
            Step(null, before, after, title?.takeIf { it.single })
        }
        record(step)
        return true
    }

    // A restored version is a single undoable operation. IDs, revision,
    // timestamps and conflict links always come from the latest local save.
    fun restored(previous: JSONObject, restored: JSONObject) {
        val delta = Splice.between(previous.getString("Text"), restored.getString("Text"))
        val before = Properties(previous)
        val after = Properties(restored)
        if (delta != null || before != after) record(Step(delta, before, after, null))
        revision = restored.getString("Revision")
    }

    private fun record(step: Step) {
        while (canRedo) size -= steps.removeAt(steps.lastIndex).size
        val now = SystemClock.uptimeMillis()
        val merged = if (now - lastEdit < 750) steps.lastOrNull()?.merge(step) else null
        if (merged != null) size -= steps.removeAt(steps.lastIndex).size
        steps.add(merged ?: step)
        size += steps.last().size
        // Always allow the latest operation, including a large paste.
        while (steps.size > 1 && (steps.size > 150 || size > 256 * 1024)) size -= steps.removeAt(0).size
        position = steps.size
        lastEdit = now
    }

    fun finishTyping() { lastEdit = -1000L }

    fun move(note: JSONObject, redo: Boolean): Int? {
        check(available(redo))
        finishTyping()
        val step = if (redo) steps[position++] else steps[--position]
        return step.apply(note, redo)
    }
}
