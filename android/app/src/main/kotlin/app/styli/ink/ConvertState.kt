package app.styli.ink

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import java.io.File
import java.io.IOException
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/** The decisions of "Convert now" on the tablet, as plain functions so they can be tested without a device. */
object ConvertState {
    const val FAST_MS = 2_000L // while the reader is converting
    const val SLOW_MS = 15_000L // otherwise
    const val CANCELLED = "The reader will come back once you leave this notebook alone"
    const val CLOSE_TO_BRING_IN = "Close the notebook to bring in the new text"
    const val NO_TEXT = "Nothing converted yet. When the AI reading is set up, your handwriting turns into plain Markdown here."
    private const val CLASH_MARK = "<<<<<<< this device"

    fun pollDelayMs(c: Conversion?): Long = if (c?.converting == true) FAST_MS else SLOW_MS

    /** Poll only when paired and the atrium has not shown that it is too old for it. (The note being open and the app in front are the caller's scope.) */
    fun shouldPoll(paired: Boolean, supported: Boolean) = paired && supported

    /** A failed poll stops for good only when the atrium is too old for it (see ErrOldAtrium in the core). Anything else passes: no network, a note not synced yet, a page still being written. */
    fun pollErrorStops(message: String?): Boolean = message.orEmpty().contains("too old")

    /** Why the button cannot be used, or null if it can. [c] is null until the first answer, which does not forbid it. */
    fun whyNot(paired: Boolean, c: Conversion?, pdf: Boolean, busy: Boolean): String? = when {
        pdf -> "PDF notes are not converted by the reader yet"
        !paired -> "Pair this device with an atrium to convert, or turn on reading handwriting in Settings, On-device AI"
        c != null && !c.reader -> "The atrium has no reader set up"
        c?.converting == true -> "The reader is already converting this notebook"
        busy -> "Working on it"
        else -> null
    }

    /** What the header says next to the button in place of "Not synced yet": the state, or nothing. */
    fun headerStatus(c: Conversion?): String? = when {
        c == null || !c.reader -> null
        c.converting -> "Converting"
        c.retrying -> "The reader gave no answer; it is tried again"
        c.waiting -> "Waiting for you to leave this notebook"
        c.failed > 0 -> if (c.failed == 1) "1 page could not be read" else "${c.failed} pages could not be read"
        else -> null
    }

    fun barTitle() = "The reader is converting this notebook"
    fun barCount(c: Conversion) = "${c.done} of ${c.total} pages"
    fun barFraction(c: Conversion): Float = if (c.total <= 0) 0f else (c.done.toFloat() / c.total).coerceIn(0f, 1f)

    /** A conversion that was running and now is not, while the note is open: its text comes in once the notebook is closed. */
    fun nextEnded(wasEnded: Boolean, prev: Conversion?, next: Conversion): Boolean =
        if (next.converting) false else wasEnded || prev?.converting == true && !next.waiting && !next.retrying

    fun saveFailed(why: String?) = "This note could not be saved, so the reader was not asked" + if (why.isNullOrBlank()) "" else ": $why"

    /** The note's folder as a path inside the notes folder, with slashes; null if it is not inside. */
    fun relPath(root: File, dir: File): String? =
        if (dir.startsWith(root) && dir != root) dir.relativeTo(root).invariantSeparatorsPath else null

    /** The Markdown the reader makes, in the notebook's folder: `Algebra.ink/Algebra.md` (see notemd.go in the core). */
    fun markdownOf(dir: File?): File? = dir?.let { File(it, (if (it.name.endsWith(".ink", ignoreCase = true)) it.name.dropLast(4) else it.name) + ".md") }

    /** The text without the `<!-- styli:... -->` lines, and without the blank lines that leaves at the top and the end. */
    fun stripMarkers(text: String): String =
        text.lineSequence().filterNot { val t = it.trim(); t.startsWith("<!-- styli:") && t.endsWith("-->") }.joinToString("\n").trim('\n', '\r')

    /** True if a line starts a clash the merge left in the text. */
    fun hasClash(lines: Sequence<String>) = lines.any { it.startsWith(CLASH_MARK) }

    /** True if the notebook's own Markdown has a clash in it (read line by line, so a big file is not held in memory). */
    fun markdownContested(dir: File): Boolean {
        val f = markdownOf(dir) ?: return false
        if (!f.isFile || f.length() > MarkdownDoc.MAX_BYTES) return false
        return try { f.bufferedReader().useLines { hasClash(it) } } catch (_: IOException) { false }
    }

    /** What a file looked like when it was last read, so it is read again only after a change. */
    data class Stamp(val modified: Long, val size: Long)
    fun stampOf(f: File?): Stamp? = f?.takeIf { it.isFile }?.let { Stamp(it.lastModified(), it.length()) }

    /** Reads the note's converted text (cleaned), or null if there is none or it cannot be read. Not for the UI thread. */
    fun readText(dir: File?): String? = markdownOf(dir)?.takeIf { it.isFile }?.let { f ->
        try { stripMarkers(MarkdownDoc.read(f)).ifBlank { null } } catch (_: IOException) { null }
    }
}

/** Counts the presses that make older answers out of date: an answer is used only if nothing was pressed since it was asked for. */
class Stale {
    private var n = 0
    val now get() = n
    fun mark() { n++ }
    fun fresh(token: Int) = token == n
}

/**
 * The state of the open notebook's conversion on the screen. Everything that waits runs off the main thread; what comes back
 * is applied here only while [scope] lives (it ends when the note is left), so an answer for a note no longer open is dropped.
 */
class ConvertController(
    private val scope: CoroutineScope,
    private val root: File,
    private val folder: () -> File?, // the note's folder now (the core may have renamed or moved it), never kept
    private val save: () -> List<String>, // the app's own save, on the main thread: waits until it is on disk, returns what went wrong
    private val notice: (String) -> Unit,
) {
    var conv by mutableStateOf<Conversion?>(null); private set
    var busy by mutableStateOf(false); private set
    var ended by mutableStateOf(false); private set
    private var supported = true // false once the atrium answers a poll with an error that says it is too old
    private val stale = Stale()
    @Volatile private var id: String? = null // it never changes, and asking for it looks through all the notes

    private suspend fun ask(op: (SyncCore, String) -> Conversion): Conversion {
        val core = SyncCore.current ?: throw IOException("Sync is not running yet. Try again in a moment.")
        val rel = folder()?.let { ConvertState.relPath(root, it) } ?: throw IOException("This notebook could not be found.")
        return withContext(Dispatchers.IO) { op(core, id ?: (if (core.status.paired) core.idFor(rel) else core.idHere(rel))?.also { id = it } ?: throw IOException("This notebook is not synced yet.")) }
    }

    private fun apply(c: Conversion) { ended = ConvertState.nextEnded(ended, conv, c); conv = c }

    private fun press(work: suspend () -> Unit) {
        if (busy) return
        busy = true; stale.mark() // an answer to a poll that was out is now old
        scope.launch {
            try { work() } catch (e: CancellationException) { throw e } catch (e: Exception) { notice(e.message ?: "Something went wrong") } finally { busy = false }
        }
    }

    fun convertNow() = press {
        val problems = save() // the open note, through the existing save path, before the reader is asked
        if (problems.isNotEmpty()) { notice(ConvertState.saveFailed(problems.first())); return@press }
        apply(ask { s, id -> s.convertNow(id) })
    }

    fun cancel() = press {
        conv = ask { s, id -> s.convertLater(id) } // stopped on purpose: not "ended", nothing new to bring in
        notice(ConvertState.CANCELLED)
    }

    /** Runs until the caller's scope ends (the note is left or the app goes behind). */
    suspend fun poll(paired: () -> Boolean) {
        while (true) {
            if (ConvertState.shouldPoll(paired(), supported)) {
                val token = stale.now
                try {
                    val c = ask { s, id -> s.conversionOf(id) }
                    if (stale.fresh(token)) apply(c)
                } catch (e: CancellationException) { throw e } catch (e: Exception) { if (ConvertState.pollErrorStops(e.message)) supported = false }
            }
            var waited = 0L // in steps, so that a conversion started meanwhile is followed at once
            while (waited < ConvertState.pollDelayMs(conv)) { delay(500); waited += 500 }
        }
    }
}
