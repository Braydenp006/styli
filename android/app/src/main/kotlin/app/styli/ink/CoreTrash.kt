package app.styli.ink

import java.io.IOException
import kotlin.coroutines.CoroutineContext
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext

/**
 * One note in the sync core's trash (see core/mobile/trash.go). [stillOnAtrium] is "this device only": the atrium has it. For a
 * notebook, [dir] is its folder there (inside the notes folder), to read it from; the app never writes in it.
 */
class CoreTrashed(val id: String, val name: String, val folder: String, val deletedAt: Long, val stillOnAtrium: Boolean, val dir: String? = null)

/**
 * What [Vault] needs from the sync core to delete synced notes the way DESIGN.md says (Deletes and trash). Every call that
 * can fail throws [java.io.IOException] with a sentence for the person. Nothing here is called until the device is paired:
 * [idFor] gives null for a note the core does not track, and then the app's own trash is used.
 */
interface CoreTrash {
    /** The core's ID for the note (a Markdown file or a notebook's folder) at [rel] (a path inside the notes folder, with slashes), or null if it has none or there is no atrium. */
    fun idFor(rel: String): String?
    /** Moves the note to the core's trash; the delete reaches the atrium on the next sync. */
    fun deleteEverywhere(id: String)
    /** Removes the note from this device only, once the atrium confirms it holds exactly this version. */
    fun clearHere(id: String)
    fun list(): List<CoreTrashed>
    /** Puts the note back where it was, and returns its path inside the notes folder. */
    fun restore(id: String): String
    fun forever(id: String)
}

/** Only what syncs can be deleted everywhere: Markdown files, and the rest if [notebooks] do. */
fun canDeleteEverywhere(items: List<Any>, notebooks: Boolean): Boolean {
    val files = items.flatMap { if (it is Folder) it.allFiles().map { f -> f.second } else listOf(it as NoteFile) }
    return files.isNotEmpty() && files.all { notebooks || it.kind == FileKind.MARKDOWN }
}

/** Runs [slow] for each file off the UI thread until one refuses. Returns the ones that worked, and why it stopped (null: it did not). */
private suspend fun prepare(files: List<NoteFile>, io: CoroutineContext, slow: (NoteFile) -> Unit): Pair<List<NoteFile>, String?> = withContext(io) {
    val ok = ArrayList<NoteFile>()
    for (f in files) try { slow(f); ok.add(f) } catch (e: IOException) { return@withContext ok to "\"${f.name}\": ${e.message}" }
    ok to null
}

/**
 * Deletes [items] (files and folders) for [scope]; call on the UI thread. The first file that is refused stops the rest, and
 * folders then stay. Returns why it stopped, or null. [lock] keeps rescans of the folder out until the library agrees with the
 * disk again, and it is not cancelled halfway (the screen closing must not leave the two apart).
 */
suspend fun deleteItems(lib: Library, items: List<Any>, scope: DeleteScope, lock: Mutex, io: CoroutineContext = Dispatchers.IO): String? = withContext(NonCancellable) {
    lock.withLock {
        lib.store?.saveAll() // the core is not given a note that is not wholly on disk
        val folders = items.filterIsInstance<Folder>()
        val files = (items.filterIsInstance<NoteFile>() + folders.flatMap { f -> f.allFiles().map { it.second } }).distinct()
        val (ok, stopped) = prepare(files, io) { lib.store?.prepareDelete(it, scope) }
        var why = stopped
        for (f in ok) try { lib.root.allFiles().firstOrNull { it.second === f }?.let { lib.delete(it.first, f, scope) } } catch (e: IOException) { if (why == null) why = "\"${f.name}\": ${e.message}" }
        if (why == null) for (f in folders) try { if (lib.contains(f)) lib.deleteFolder(f, scope) } catch (e: IOException) { why = "\"${f.name}\": ${e.message}" }
        why
    }
}

/** Brings [list] back from the trash, like [deleteItems]. Returns the folders they went to, and why it stopped (or null). */
suspend fun restoreItems(lib: Library, list: List<Trashed>, lock: Mutex, io: CoroutineContext = Dispatchers.IO): Pair<List<Folder>, String?> = withContext(NonCancellable) {
    lock.withLock {
        val went = ArrayList<Folder>(); var why: String? = null
        for (t in list) {
            if (t !in lib.trash) continue
            try {
                lib.homeFor(t) // made before the core puts the file in it, or the app would make a second folder beside it
                why = prepare(listOf(t.file), io) { lib.store?.prepareRestore(it) }.second
                if (why == null) went.add(lib.restore(t))
            } catch (e: IOException) { why = "\"${t.file.name}\": ${e.message}" }
            if (why != null) break
        }
        went to why
    }
}

/** Deletes [list] for good, like [deleteItems]. Returns why it stopped, or null. */
suspend fun purgeItems(lib: Library, list: List<Trashed>, lock: Mutex, io: CoroutineContext = Dispatchers.IO): String? = withContext(NonCancellable) {
    lock.withLock {
        val mine = list.filter { it in lib.trash }
        val (ok, stopped) = prepare(mine.map { it.file }, io) { lib.store?.preparePurge(it) }
        var why = stopped
        for (t in mine) if (ok.any { it === t.file }) try { lib.purge(t) } catch (e: IOException) { if (why == null) why = "\"${t.file.name}\": ${e.message}" }
        why
    }
}
