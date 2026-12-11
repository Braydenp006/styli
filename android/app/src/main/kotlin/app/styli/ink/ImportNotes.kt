package app.styli.ink

import android.widget.Toast
import app.styli.core.mobile.Mobile
import java.io.File
import kotlinx.coroutines.sync.withLock

/**
 * "Import notes": files from another note app (a Notability .note, a Samsung Notes .sdocx, or a .zip of them) become
 * handwritten notebooks in the Imported folder. The Go core does the reading and writing (see core/internal/importer);
 * this side copies each picked file to the cache, hands it over off the UI thread, then has the library look at the disk.
 */
object NoteImport {
    /** The folder in the notes folder that imported notes go to (the core's ImportFolder). */
    const val FOLDER = "Imported"

    /** The largest file brought in, as the core checks too. Copying stops a little past it, so a huge file is not copied whole. */
    const val MAX_BYTES = 256L shl 20

    /** What the person reads when [name] could not be brought in; [message] is the core's error text. */
    fun errorText(name: String, message: String?): String {
        val m = message.orEmpty()
        for (code in listOf("goodnotes: ", "not_recognised: ", "too_large: ")) {
            if (m.startsWith(code)) return "$name: ${m.removePrefix(code)}"
        }
        return if (m.isBlank()) "$name could not be read." else "$name could not be read: $m"
    }

    /** One short message for a finished import: how many notes came in, what was left out, and what failed. */
    fun summary(titles: List<String>, skipped: List<String>, failed: List<String>): String = buildString {
        when (titles.size) {
            0 -> {}
            1 -> append("Brought in \"${titles[0]}\" to $FOLDER.")
            else -> append("Brought in ${titles.size} notes to $FOLDER.")
        }
        if (skipped.isNotEmpty()) {
            if (isNotEmpty()) append(' ')
            append("Left out: ").append(skipped.joinToString(", ")).append('.')
        }
        for (f in failed) { if (isNotEmpty()) append(' '); append(f) }
        if (isEmpty()) append("No notes were brought in.")
    }

    /** Adds up the "2 audio recordings" lines from several files, so the same kind is counted once. */
    fun mergeSkipped(lines: List<String>): List<String> {
        val counts = LinkedHashMap<String, Int>()
        val plain = ArrayList<String>()
        for (l in lines) {
            val n = l.substringBefore(' ').toIntOrNull()
            if (n == null || n < 1) { if (l !in plain) plain.add(l); continue }
            val rest = l.substringAfter(' ')
            val one = if (n == 1) rest else singularOf(rest)
            counts[one] = (counts[one] ?: 0) + n
        }
        return counts.map { (k, n) -> if (n == 1) "1 $k" else "$n ${plural(k)}" } + plain
    }

    /** The plural the core uses (see importer.SkippedLines): "es" after x, "s" otherwise, with a " that…" tail kept at the end. */
    private fun plural(one: String): String {
        val head = one.substringBefore(" that "); val tail = one.removePrefix(head)
        return head + (if (head.endsWith("x")) "es" else "s") + tail
    }

    private fun singularOf(many: String): String {
        val head = many.substringBefore(" that "); val tail = many.removePrefix(head)
        val one = when { head.endsWith("xes") -> head.dropLast(2); head.endsWith("s") -> head.dropLast(1); else -> head }
        return one + tail
    }
}

/** Brings in the files at [uris] (see [NoteImport]), then shows the new notes in the library. */
internal suspend fun importNotes(context: android.content.Context, vault: Vault, lib: Library, ui: LibUi, uris: List<android.net.Uri>) {
    val io = kotlinx.coroutines.Dispatchers.IO
    val resolver = context.contentResolver
    Toast.makeText(context, if (uris.size == 1) "Importing the file…" else "Importing ${uris.size} files…", Toast.LENGTH_SHORT).show()
    // What the disk looks like before: the rescan below then takes only the imported notes as new, and leaves the rest alone.
    kotlinx.coroutines.withContext(io) { ui.disk.withLock { vault.mark() } }
    val titles = ArrayList<String>(); val skipped = ArrayList<String>(); val failed = ArrayList<String>()
    for (uri in uris) {
        val name = kotlinx.coroutines.withContext(io) {
            runCatching { resolver.query(uri, arrayOf(android.provider.OpenableColumns.DISPLAY_NAME), null, null, null)?.use { c -> if (c.moveToFirst()) c.getString(0) else null } }.getOrNull()
        }?.trim()?.ifEmpty { null } ?: "The file"
        val answer = kotlinx.coroutines.withContext(io) {
            runCatching {
                val tmp = File.createTempFile("import", null, context.cacheDir)
                try {
                    (resolver.openInputStream(uri) ?: throw java.io.IOException("it could not be opened")).use { input ->
                        tmp.outputStream().use { out ->
                            val buf = ByteArray(1 shl 16); var total = 0L
                            while (true) {
                                val n = input.read(buf); if (n < 0) break
                                out.write(buf, 0, n); total += n
                                if (total > NoteImport.MAX_BYTES) break // the core refuses it as too large
                            }
                        }
                    }
                    ui.disk.withLock { Mobile.importNotes(tmp.path, name, vault.root.path) }
                } finally { tmp.delete() }
            }
        }
        answer.onSuccess { json ->
            runCatching {
                val o = org.json.JSONObject(json)
                o.optJSONArray("notes")?.let { a -> for (i in 0 until a.length()) titles.add(a.getJSONObject(i).optString("title")) }
                o.optJSONArray("skipped")?.let { a -> for (i in 0 until a.length()) skipped.add(a.getString(i)) }
            }
        }.onFailure { failed.add(NoteImport.errorText(name, it.message)) }
    }
    if (titles.isNotEmpty()) {
        SyncCore.current?.let { s -> Thread { runCatching { s.rescan() } }.start() } // the core looks at the folder too
        var tries = 0
        while (true) { // the files were just written: they count as settled only after a moment (see Vault.settleMs)
            kotlinx.coroutines.delay(2500)
            val r = ui.disk.withLock { vault.rescan(lib, kotlinx.coroutines.withContext(io) { vault.look() }, null) }
            if (r.changed) ui.changed()
            if (!r.pending || ++tries > 3) break
        }
    }
    Toast.makeText(context, NoteImport.summary(titles, NoteImport.mergeSkipped(skipped), failed), Toast.LENGTH_LONG).show()
}
