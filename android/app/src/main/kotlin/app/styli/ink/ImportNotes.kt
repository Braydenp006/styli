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
    fun summary(titles: List<String>, skipped: List<String>, failed: List<String>, where: String = FOLDER): String = buildString {
        when (titles.size) {
            0 -> {}
            1 -> append("Brought in \"${titles[0]}\" to $where.")
            else -> append("Brought in ${titles.size} notes to $where.")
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

/** Brings in the files at [uris] (see [NoteImport]) into [into], or the Imported folder when null, then shows the new notes in the library. */
internal suspend fun importNotes(context: android.content.Context, vault: Vault, lib: Library, ui: LibUi, uris: List<android.net.Uri>, into: Folder? = null) {
    val dest = into?.disk ?: java.io.File(vault.root, NoteImport.FOLDER)
    val where = if (into?.disk != null) into.name else NoteImport.FOLDER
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
                    ui.disk.withLock { Mobile.importNotesInto(tmp.path, name, vault.root.path, dest.path) }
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
        GettingStarted.complete(context, StartBranch.IMPORT)
        SyncCore.current?.let { s -> Thread { runCatching { s.rescan() } }.start() } // the core looks at the folder too
        var tries = 0
        while (true) { // the files were just written: they count as settled only after a moment (see Vault.settleMs)
            kotlinx.coroutines.delay(2500)
            val r = ui.disk.withLock { vault.rescan(lib, kotlinx.coroutines.withContext(io) { vault.look() }, null) }
            if (r.changed) ui.changed()
            if (!r.pending || ++tries > 3) break
        }
    }
    Toast.makeText(context, NoteImport.summary(titles, NoteImport.mergeSkipped(skipped), failed, where), Toast.LENGTH_LONG).show()
}

/**
 * "Make handwriting editable" for a PDF being added to [folder] (docs/goodnotes-and-editable-pdf-plan.md, E2): the core
 * counts the handwriting in it, and when there is some, [ask] asks the person. Yes: the core writes the notebook into the
 * folder (the PDF kept as it is, the handwriting as strokes on a copy without it), and the library picks it up as it does
 * imported notes. Returns false when the PDF should be added as it always is (no handwriting, "keep as it is", or anything
 * that went wrong before a note was made), true when it was handled here (added, or the person cancelled).
 */
internal suspend fun addPdfEditable(
    context: android.content.Context, vault: Vault, lib: Library, ui: LibUi, folder: Folder, uri: android.net.Uri, name: String,
    ask: suspend (Int) -> Boolean?, preset: String? = null,
): Boolean {
    val io = kotlinx.coroutines.Dispatchers.IO
    val dir = folder.disk ?: return false
    val tmp = kotlinx.coroutines.withContext(io) {
        runCatching {
            File.createTempFile("pdf", ".pdf", context.cacheDir).also { f ->
                (context.contentResolver.openInputStream(uri) ?: throw java.io.IOException("it could not be opened")).use { input -> f.outputStream().use { input.copyTo(it) } }
            }
        }.getOrNull()
    } ?: return false
    try {
        val strokes = kotlinx.coroutines.withContext(io) { runCatching { Mobile.pdfInk(tmp.path) }.getOrDefault(0L) }
        if (strokes <= 0L) return false
        when (ask(strokes.toInt())) {
            null -> return true // cancelled: nothing is added
            false -> return false
            true -> {}
        }
        kotlinx.coroutines.withContext(io) { ui.disk.withLock { vault.mark() } }
        val answer = kotlinx.coroutines.withContext(io) { runCatching { ui.disk.withLock { Mobile.importPdfEditable(tmp.path, "$name.pdf", dir.path, preset.orEmpty()) } } }
        answer.onFailure {
            Toast.makeText(context, NoteImport.errorText(name, it.message), Toast.LENGTH_LONG).show()
            return true
        }
        val title = runCatching { org.json.JSONObject(answer.getOrThrow()).optString("title") }.getOrNull()?.ifEmpty { null } ?: name
        SyncCore.current?.let { s -> Thread { runCatching { s.rescan() } }.start() }
        var tries = 0
        while (true) { // as importNotes: the new files count as settled only after a moment
            kotlinx.coroutines.delay(2500)
            val r = ui.disk.withLock { vault.rescan(lib, kotlinx.coroutines.withContext(io) { vault.look() }, null) }
            if (r.changed) ui.changed()
            if (!r.pending || ++tries > 3) break
        }
        Toast.makeText(context, "Added \"$title\" with its handwriting editable", Toast.LENGTH_LONG).show()
        return true
    } finally {
        kotlinx.coroutines.withContext(kotlinx.coroutines.NonCancellable + io) { tmp.delete() }
    }
}
