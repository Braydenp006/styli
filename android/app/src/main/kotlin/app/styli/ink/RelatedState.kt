package app.styli.ink

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import java.io.File
import java.io.IOException
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/** A note the atrium's AI found to be about the same thing as another: [id] is the atrium's id for it. */
data class RelatedNote(val id: String, val title: String, val folder: String, val reason: String)

/** One row of the related-notes section: the note, and whether it is on this tablet to open. */
data class RelatedRow(val id: String, val title: String, val folder: String, val reason: String, val local: Boolean)

/** What the section shows: nothing, a look still in progress, the rows (and what is still being looked at), or what went wrong. */
sealed interface RelatedUi {
    object None : RelatedUi
    class Waiting(val text: String) : RelatedUi
    class Rows(val rows: List<RelatedRow>, val waiting: String?) : RelatedUi
    class Failed(val message: String) : RelatedUi
}

/** The decisions behind the related-notes section, as plain functions so they can be tested without a device. */
object RelatedState {
    const val NOT_LOCAL = "Not on this device yet"

    /** Ask only while paired, the atrium is not too old for it, and the screen is in front (the caller's scope). */
    fun shouldLoad(paired: Boolean, supported: Boolean, onScreen: Boolean) = paired && supported && onScreen

    /** An atrium too old for related notes hides the section quietly (the same words ConvertState recognises); anything else is said in words. */
    fun errorHides(message: String?): Boolean = message.orEmpty().contains("too old")

    /** "Looking for related notes" with how many pairs the atrium still has to check, or null when it has none. */
    fun waitingText(n: Int): String? = when {
        n <= 0 -> null
        n == 1 -> "Looking for related notes: 1 pair still to check"
        else -> "Looking for related notes: $n pairs still to check"
    }

    /** The notes become rows, muted when they are not on this tablet; the order the atrium gave (best first) is kept. */
    fun rows(notes: List<RelatedNote>, local: Set<String>): List<RelatedRow> = notes.map { RelatedRow(it.id, it.title, it.folder, it.reason, it.id in local) }

    /** What the section shows: what went wrong in words, a look still in progress, nothing at all, or the rows (with what is still being looked at). */
    fun section(rows: List<RelatedRow>, waiting: Int, error: String?): RelatedUi = when {
        error != null -> RelatedUi.Failed(error)
        rows.isEmpty() -> waitingText(waiting)?.let { RelatedUi.Waiting(it) } ?: RelatedUi.None
        else -> RelatedUi.Rows(rows, waitingText(waiting))
    }

    /** The section with one note taken out, at once, before the atrium's next answer; the last row gone leaves nothing to show. */
    fun without(ui: RelatedUi.Rows, id: String): RelatedUi {
        val rows = ui.rows.filter { it.id != id }
        return if (rows.isEmpty()) (ui.waiting?.let { RelatedUi.Waiting(it) } ?: RelatedUi.None) else RelatedUi.Rows(rows, ui.waiting)
    }

    /** The label of the section's button, or null when there is nothing to show (no rows, nothing waiting, nothing wrong). */
    fun buttonLabel(ui: RelatedUi?): String? = when (ui) {
        null, RelatedUi.None -> null
        is RelatedUi.Rows -> "Related (${ui.rows.size})"
        is RelatedUi.Waiting, is RelatedUi.Failed -> "Related"
    }
}

/**
 * The related notes of the open notebook, asked of the atrium once when the note opens, again after a sync changed things, and again
 * when the sheet is opened: never on a loop. Everything that waits runs off the main thread, only while paired, and nothing is kept on
 * disk. A note that is on this tablet is opened through [open], the way the Library opens it.
 */
class RelatedController(
    private val scope: CoroutineScope,
    private val root: File,
    private val folder: () -> File?, // the open note's folder now (the core may have moved it), never kept
    private val files: () -> List<NoteFile>, // the notes on this tablet, never kept
    private val open: (NoteFile) -> Unit,
) {
    var ui by mutableStateOf<RelatedUi?>(null); private set
    var busy by mutableStateOf(false); private set
    private var supported = true // false once the atrium answers that it is too old for it: the section hides for good
    private var local = emptyMap<String, NoteFile>() // the atrium's ids of the notes on this tablet, from the last answer
    @Volatile private var id: String? = null // the open note's own id never changes, and asking for it looks through all the notes

    /**
     * Asks the atrium again. A quiet no-op while unpaired, unsupported or busy (the answer that is out is the one that counts).
     * Found on this tablet instead (Settings, On-device AI), it runs only when [asked]: the person opened the related notes.
     */
    fun load(asked: Boolean = false) {
        val core = SyncCore.current ?: return
        val here = !core.status.paired && core.relatedHere()
        if (here && !asked) return
        if (busy || !RelatedState.shouldLoad(core.status.paired || here, supported, onScreen = true)) return
        busy = true
        scope.launch {
            try {
                val rel = folder()?.let { ConvertState.relPath(root, it) } ?: throw IOException("This notebook could not be found.")
                val (notes, waiting) = withContext(Dispatchers.IO) {
                    val myId = id ?: (if (here) core.idHere(rel) else core.idFor(rel))?.also { id = it } ?: throw IOException("This notebook is not synced yet.")
                    core.relatedTo(myId)
                }
                val here = withContext(Dispatchers.IO) { localIds(core) }
                local = here
                ui = RelatedState.section(RelatedState.rows(notes.map { RelatedNote(it.id, it.title, it.folder, it.reason) }, here.keys), waiting, null)
            } catch (e: CancellationException) { throw e } catch (e: Exception) {
                if (RelatedState.errorHides(e.message)) { supported = false; ui = null } else ui = RelatedUi.Failed(e.message ?: "The related notes could not be read")
            } finally { busy = false }
        }
    }

    /**
     * Tells the atrium the row's note is not related, then takes the row away and asks again. While the atrium cannot be reached the row stays
     * and [notice] says why; nothing is kept to send later.
     */
    fun dismiss(row: RelatedRow, notice: (String) -> Unit) {
        val core = SyncCore.current ?: return
        val myId = id ?: return // only rows of a list already asked for (which found the id) can be dismissed
        scope.launch {
            try {
                withContext(Dispatchers.IO) { core.dismissRelated(myId, row.id) }
                (ui as? RelatedUi.Rows)?.let { now -> ui = RelatedState.without(now, row.id) }
                load()
            } catch (e: CancellationException) { throw e } catch (e: Exception) { notice("Not changed: ${e.message ?: "the atrium could not be reached"}") }
        }
    }

    /** Opens the note of a row that is on this tablet (the muted rows cannot be tapped). */
    fun open(row: RelatedRow) { local[row.id]?.let(open) }

    /** The atrium's id of each note on this tablet, to tell which related notes can be opened here. Not for the UI thread. */
    private fun localIds(core: SyncCore): Map<String, NoteFile> {
        val out = HashMap<String, NoteFile>()
        val ids = runCatching { core.idsByPath() }.getOrDefault(emptyMap())
        for (f in files()) {
            val rel = f.disk?.let { ConvertState.relPath(root, it) } ?: continue
            ids[rel]?.let { out[it] = f }
        }
        return out
    }
}
