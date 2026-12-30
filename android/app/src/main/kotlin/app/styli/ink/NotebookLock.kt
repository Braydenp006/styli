package app.styli.ink

import java.io.File
import java.io.IOException
import java.util.Collections
import java.util.IdentityHashMap

/**
 * Keeps the app and the sync core out of each other's way in the notebooks' folders, which both write in (see vault.Keeper
 * in the core). The core asks for a folder before it changes one, and is told no while the app uses it; the app leaves a
 * folder alone from the core's yes until it has caught up with what the core did there ([Vault.afterCore]).
 *
 * Everything that decides is short and runs under this object's own monitor, so neither side waits for the other's work.
 * The app's own changes to folders are made holding it too (`synchronized(lock)`), and must not call the core meanwhile.
 */
class NotebookLock(private val root: File) {
    /** What the core did in two folders: the first changed, or moved to the second, or is gone (the disk says which). */
    class Done(val from: File?, val to: File?)

    private val opened = identitySet<NoteFile>() // on the screen
    private val saving = identitySet<NoteFile>() // closed or just made, and not known to be on disk yet
    private val core = HashSet<File>() // the core is changing these now
    private val done = ArrayList<Done>() // it is finished with these, and the app has not caught up
    private var shut = false

    companion object {
        @Volatile private var last: NotebookLock? = null

        /** Call before reading the notes: waits (up to three seconds) until the core of the screen before this one is out of the folders it was in. */
        fun settleLast() { last?.settle(); last = null }
    }

    private fun file(dir: String) = File(root, dir)

    // ---- The core's side (any thread) ----

    @Synchronized fun free(dir: String): Boolean = !shut && file(dir).let { d -> (opened + saving).none { it.disk == d } }

    @Synchronized fun hold(dir: String): Boolean = free(dir).also { if (it) core.add(file(dir)) }

    @Synchronized fun release(from: String, to: String) {
        val d = Done(from.ifEmpty { null }?.let(::file), to.ifEmpty { null }?.let(::file))
        listOfNotNull(d.from, d.to).forEach(core::remove)
        done.add(d)
        (this as Object).notifyAll()
    }

    /** The screen is going away: the core gets no more folders. What it is doing now is waited for by the next screen, if one comes ([settleLast]). */
    @Synchronized fun shut() { shut = true; if (core.isNotEmpty()) last = this }

    @Synchronized private fun settle() {
        val end = System.currentTimeMillis() + 3000
        while (core.isNotEmpty() && System.currentTimeMillis() < end) (this as Object).wait(100)
    }

    // ---- The app's side (UI thread) ----

    /** The app starts using [f]. False if the core has its folder: try again in a moment. */
    @Synchronized fun use(f: NoteFile): Boolean {
        if (f.disk?.let(::held) == true) return false
        opened.add(f)
        return true
    }

    @Synchronized fun isOpen(f: NoteFile) = f in opened

    /** [f] is off the screen; the core can have it once it is saved. */
    @Synchronized fun leave(f: NoteFile) { if (opened.remove(f)) saving.add(f) }

    /** [f] was just made, and its pages are not on disk yet. */
    @Synchronized fun made(f: NoteFile) { saving.add(f) }

    /** Lets go of the notes that are [saved]. True if there was one. */
    @Synchronized fun letGo(saved: (NoteFile) -> Boolean): Boolean = saving.removeAll { it !in opened && saved(it) }

    /** True if the core has [dir] or a folder inside it. */
    @Synchronized fun held(dir: File): Boolean = (core + done.flatMap { listOfNotNull(it.from, it.to) }).any { it.startsWith(dir) }

    /** Throws, in plain words, if the core has one of [dirs] or a folder inside. Call it under the monitor, and make the change there. */
    @Synchronized fun check(vararg dirs: File?) {
        if (dirs.any { it != null && held(it) }) throw IOException("it is being synced; try again in a moment")
    }

    /** True if the app has something to catch up with. */
    val waiting: Boolean @Synchronized get() = done.isNotEmpty()

    /** Runs [follow] for each thing the core has finished, under the monitor; one it returns false for is kept for next time. */
    @Synchronized fun catchUp(follow: (Done) -> Boolean) {
        for (d in done.toList()) {
            if (d.from in core || d.to in core) continue // it is there again
            if (follow(d)) done.remove(d)
        }
    }

    private fun <T> identitySet(): MutableSet<T> = Collections.newSetFromMap(IdentityHashMap())
}
