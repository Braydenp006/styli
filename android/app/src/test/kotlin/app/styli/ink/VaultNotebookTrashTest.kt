package app.styli.ink

import app.styli.ink.proto.Tool
import java.io.File
import java.io.IOException
import java.nio.file.Files
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.sync.Mutex
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

// Deleting a synced notebook goes through the sync core's trash. The core itself is tested in Go (core/mobile); here it is a
// fake that asks for folders and moves them the way the real one does.
class VaultNotebookTrashTest {
    private lateinit var dir: File
    private lateinit var v: Vault
    private lateinit var l: Library
    private lateinit var core: Fake
    private var now = 1_000L
    private val io = Dispatchers.IO

    private inner class Fake : CoreTrash {
        val known = mutableMapOf("F/N.ink" to "id1")
        val where = mutableMapOf<String, Pair<String, Boolean>>() // id -> (path, this device only)
        val log = ArrayList<String>()
        var refuse: String? = null
        private fun files(id: String, path: String) = File(dir, ".ids/trash/$id/files/${path.substringAfterLast('/')}")
        private fun held(path: String, move: () -> Boolean) {
            if (!v.lock.hold(path)) throw IOException("it is open, or still being saved")
            try { if (!move()) throw IOException("could not move it") } finally { v.lock.release(path, "") }
        }
        private fun take(id: String, here: Boolean) {
            refuse?.let { throw IOException(it) }
            val p = known.entries.first { it.value == id }.key
            files(id, p).parentFile.mkdirs()
            held(p) { File(dir, p).renameTo(files(id, p)) }
            where[id] = p to here; known.remove(p); log += (if (here) "clear " else "everywhere ") + id
        }
        override fun idFor(rel: String) = known[rel]
        override fun deleteEverywhere(id: String) = take(id, false)
        override fun clearHere(id: String) = take(id, true)
        override fun list() = where.map { (id, w) -> w.first.let { p -> CoreTrashed(id, p.substringAfterLast('/'), p.substringBeforeLast('/', ""), 1L, w.second, files(id, p).relativeTo(dir).path) } }
        override fun restore(id: String): String {
            val p = where[id]!!.first
            if (File(dir, p).exists()) throw IOException("something with that name is already there")
            File(dir, p).parentFile.mkdirs()
            held(p) { files(id, p).renameTo(File(dir, p)) }
            where.remove(id); known[p] = id
            return p
        }
        override fun forever(id: String) { files(id, where[id]!!.first).deleteRecursively(); where.remove(id) }
    }

    private fun ink(x: NoteFile) = x.notebook!!.current.add(Tool.TOOL_PEN, 0xFF000000.toInt(), 40, listOf(Pt(1f, 1f, 0, 0.5f), Pt(5f, 5f, 10, 0.5f)))
    private fun start() { v = Vault(dir, clock = { now++ }).also { it.settleMs = -1 }; l = v.load(pages = false) }
    private val f get() = l.root.folders.single()
    private val n get() = f.files.single()
    private fun read(x: NoteFile) = assertTrue(v.attachPages(x, x.disk!!, v.readPages(x.disk!!)))
    private fun del(scope: DeleteScope, vararg x: Any) = runBlocking { deleteItems(l, x.toList(), scope, Mutex(), io) }
    private fun restore() = runBlocking { restoreItems(l, l.trash.toList(), Mutex(), io) }.second
    private fun settled() { v.afterCore(l); v.autosave(l, null); v.flush(); v.afterCore(l); v.autosave(l, null) }

    @Before fun setUp() {
        dir = Files.createTempDirectory("nt").toFile()
        val first = Vault(dir, clock = { now++ })
        first.load().let { x -> val p = x.newPdf(x.newFolder("F"), "N", listOf(100 to 100)); ink(p); x.setPinned(p, true); assertTrue(first.save(x).isEmpty()) }
        start(); core = Fake(); v.coreTrash = core; read(n)
    }
    @After fun tearDown() { dir.deleteRecursively() }

    @Test fun everywhereGoesThroughTheCoreAndComesBackWhole() {
        val x = n; val made = x.created
        assertNull(del(DeleteScope.EVERYWHERE, x))
        assertEquals(listOf("everywhere id1"), core.log)
        assertTrue(f.files.isEmpty()); assertEquals("id1", l.trash.single().coreId); assertFalse(l.trash.single().stillOnAtrium)
        assertFalse(File(dir, ".trash").exists())
        settled() // what the core did there is followed, and changes nothing more
        assertFalse(File(dir, "F/N.ink").exists()); assertEquals(1, l.trash.size)
        assertTrue(runCatching { l.restore(l.trash.single()) }.exceptionOrNull() is IOException) // only the core can take it out
        assertNull(restore())
        assertNull(n.notebook) // read again: the core may have put back something else
        settled()
        assertSame(x, n); assertEquals(File(dir, "F/N.ink"), n.disk); assertTrue(l.trash.isEmpty())
        read(n); assertEquals(1, n.notebook!!.current.items.size); assertTrue(n.pinned); assertEquals(made, n.created)
        assertNull(v.autosave(l, null)); assertTrue(v.lock.use(n))
    }

    @Test fun thisDeviceIsMarkedStillOnTheAtrium() {
        assertNull(del(DeleteScope.THIS_DEVICE, n))
        assertEquals(listOf("clear id1"), core.log); assertTrue(l.trash.single().stillOnAtrium)
    }

    @Test fun aRefusalChangesNothing() {
        core.refuse = "this note has changes the atrium doesn't have yet"
        assertTrue(del(DeleteScope.THIS_DEVICE, n)!!.contains("atrium doesn't have"))
        assertTrue(l.trash.isEmpty()); assertTrue(File(dir, "F/N.ink").isDirectory); assertTrue(v.lock.use(n))
    }

    @Test fun aStrokeNotSavedYetGoesWithIt() {
        val x = n
        v.lock.use(x); ink(x); v.lock.leave(x) // closed a moment ago
        assertNull(del(DeleteScope.EVERYWHERE, x))
        assertNull(restore()); settled()
        read(n); assertEquals(2, n.notebook!!.current.items.size)
    }

    @Test fun anOpenNoteIsNotDeleted() {
        v.lock.use(n)
        assertTrue(del(DeleteScope.EVERYWHERE, n)!!.contains("open"))
        assertTrue(File(dir, "F/N.ink").isDirectory); assertTrue(l.trash.isEmpty())
    }

    @Test fun afterARestartTheTrashShowsItAsItIsAndRestoringKeepsIt() {
        val made = n.created
        assertNull(del(DeleteScope.EVERYWHERE, f))
        assertTrue(l.root.folders.isEmpty())
        start(); v.coreTrash = core
        assertTrue(v.applyCoreTrash(l, core.list()))
        val t = l.trash.single()
        assertEquals("N", t.file.name); assertEquals(FileKind.PDF, t.file.kind); assertEquals(made, t.file.created); assertEquals(listOf("F"), t.from)
        read(t.file); assertEquals(1, t.file.notebook!!.current.items.size) // its cover can be drawn
        settled(); v.save(l)
        assertNull(restore()); settled()
        assertEquals("N", n.name); assertNull(n.notebook); assertEquals(File(dir, "F/N.ink"), n.disk); read(n)
        assertEquals(mapOf("title" to "N", "kind" to "pdf", "made" to made), MiniJson.parse(File(dir, "F/N.ink/note.json").readText()))
        assertEquals(made, MiniJson.parse(File(dir, "F/N.ink/file.json").readText())["created"])
    }

    @Test fun nothingIsEverWrittenInTheCoresTrash() {
        assertNull(del(DeleteScope.EVERYWHERE, n))
        start(); v.coreTrash = core; v.applyCoreTrash(l, core.list())
        fun look() = File(dir, ".ids").walkTopDown().filter { it.isFile }.associate { it.path to it.readBytes().toList() }
        val before = look()
        read(l.trash.single().file); l.setPinned(l.trash.single().file, false)
        v.autosave(l, null); v.save(l)
        assertEquals(before, look())
    }

    @Test fun aNameTakenSinceIsRefusedAndNothingIsLost() {
        assertNull(del(DeleteScope.EVERYWHERE, n)); settled()
        File(dir, "F/N.ink").mkdirs(); File(dir, "F/N.ink/mine").writeText("x")
        assertTrue(restore()!!.contains("already there"))
        assertEquals("x", File(dir, "F/N.ink/mine").readText()); assertEquals(1, l.trash.size); assertTrue(core.where.containsKey("id1"))
    }

    @Test fun restoredBesideOneThatShowsTheSameNameBothStay() { // the disk's names differ, so nothing is in the way
        assertNull(del(DeleteScope.EVERYWHERE, n)); settled()
        val other = NoteFile("N", FileKind.PDF, null, 1L, 1L).also { it.missing = true }
        f.files.add(other)
        assertNull(restore()); settled()
        val back = f.files.single { it !== other }
        assertEquals(File(dir, "F/N.ink"), back.disk); read(back); assertEquals(1, back.notebook!!.current.items.size)
    }

    @Test fun deletedForGood() {
        assertNull(del(DeleteScope.EVERYWHERE, n))
        assertNull(runBlocking { purgeItems(l, l.trash.toList(), Mutex(), io) })
        assertTrue(l.trash.isEmpty() && core.where.isEmpty()); settled()
        assertFalse(File(dir, "F/N.ink").exists())
    }

    @Test fun aDeleteFromElsewhereMovesItToTheTrashOnce() {
        core.deleteEverywhere("id1") // a sync pulled it
        v.rescan(l, v.look(), null, foreground = true); v.afterCore(l)
        assertTrue(v.applyCoreTrash(l, core.list())); assertTrue(f.files.isEmpty()); assertEquals(1, l.trash.size)
        assertFalse(v.applyCoreTrash(l, core.list()))
    }

    @Test fun oneTheCoreDoesNotKnowKeepsTheAppsTrash() {
        core.known.clear()
        assertTrue(del(DeleteScope.EVERYWHERE, n)!!.contains("does not sync"))
        assertNull(del(DeleteScope.THIS_DEVICE, n))
        assertNull(l.trash.single().coreId); assertEquals(1, File(dir, ".trash").list()!!.count { it.endsWith(".ink") })
        assertNull(restore()); assertTrue(File(dir, "F/N.ink").isDirectory)
    }
}
