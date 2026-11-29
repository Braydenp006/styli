package app.styli.ink

import java.io.File
import java.io.IOException
import java.nio.file.Files
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

// Deleting a synced Markdown file goes through the sync core's trash (see CoreTrash); anything the core does not track keeps the
// app's own trash. The core itself is tested in Go (core/mobile); here it is a fake that moves files the way the real one does.
class VaultCoreTrashTest {
    private lateinit var dir: File
    private fun vault() = Vault(dir).also { it.settleMs = -1 }
    @Before fun setUp() { dir = Files.createTempDirectory("ct").toFile() }
    @After fun tearDown() { dir.deleteRecursively() }

    private class Fake(val root: File) : CoreTrash {
        val known = mutableMapOf<String, String>() // path -> id
        val held = mutableMapOf<String, Pair<String, ByteArray>>() // id -> (path, text) while in the core's trash
        val log = mutableListOf<String>()
        var refuse: String? = null
        override fun idFor(rel: String) = known[rel]
        private fun take(id: String) { val p = known.entries.first { it.value == id }.key; val f = File(root, p); held[id] = p to f.readBytes(); f.delete() }
        override fun deleteEverywhere(id: String) { take(id); log += "everywhere $id" }
        override fun clearHere(id: String) { refuse?.let { throw IOException(it) }; take(id); log += "clear $id" }
        override fun list() = held.map { (id, p) -> CoreTrashed(id, p.first.substringAfterLast('/'), p.first.substringBeforeLast('/', ""), 1L, log.contains("clear $id")) }
        override fun restore(id: String): String { val (p, b) = held[id]!!; val f = File(root, p); if (f.exists()) throw IOException("a file with that name is already there"); f.parentFile.mkdirs(); f.writeBytes(b); held.remove(id); return p }
        override fun forever(id: String) { held.remove(id) }
    }

    private fun setup(): Triple<Vault, Library, Fake> {
        val v = vault(); val l = v.load()
        val core = Fake(dir).also { v.coreTrash = it }
        return Triple(v, l, core)
    }

    @Test fun deleteEverywhereGoesThroughTheCoreAndRestoreBringsItBack() {
        val (v, l, core) = setup()
        val f = l.newFolder("F"); val n = l.addFile(f, "Pasta", FileKind.MARKDOWN)
        File(dir, "F/Pasta.md").writeText("keep me"); core.known["F/Pasta.md"] = "id1"
        l.delete(f, n, DeleteScope.EVERYWHERE)
        assertEquals(listOf("everywhere id1"), core.log)
        assertFalse(File(dir, "F/Pasta.md").exists()); assertFalse(File(dir, ".trash").exists() && File(dir, ".trash").list()!!.isNotEmpty())
        val t = l.trash.single(); assertEquals("id1", t.coreId); assertFalse(t.stillOnAtrium)
        l.restore(t)
        assertEquals("keep me", File(dir, "F/Pasta.md").readText()); assertEquals(File(dir, "F/Pasta.md"), n.disk); assertTrue(l.trash.isEmpty())
    }

    @Test fun thisDeviceAsksTheAtriumFirstAndMarksTheEntryStillOnTheAtrium() {
        val (_, l, core) = setup()
        val n = l.addFile(l.root, "A", FileKind.MARKDOWN); File(dir, "A.md").writeText("x"); core.known["A.md"] = "id1"
        l.store!!.prepareClear(n)
        assertEquals(listOf("clear id1"), core.log)
        l.delete(l.root, n)
        assertEquals(listOf("clear id1"), core.log) // not asked a second time
        assertTrue(l.trash.single().stillOnAtrium)
    }

    @Test fun aRefusedClearLeavesTheFileAndTheLibraryAsTheyWere() {
        val (_, l, core) = setup()
        val n = l.addFile(l.root, "A", FileKind.MARKDOWN); File(dir, "A.md").writeText("x"); core.known["A.md"] = "id1"
        core.refuse = "this note has changes the atrium doesn't have yet"
        val e = runCatching { l.store!!.prepareClear(n) }.exceptionOrNull()
        assertTrue(e is IOException && e.message!!.contains("atrium"))
        assertEquals("x", File(dir, "A.md").readText()); assertTrue(n in l.root.files); assertTrue(l.trash.isEmpty())
    }

    @Test fun aFileTheCoreDoesNotTrackKeepsTheAppsOwnTrash() {
        val (_, l, core) = setup()
        val n = l.addFile(l.root, "New", FileKind.MARKDOWN); File(dir, "New.md").writeText("x")
        l.store!!.prepareClear(n); l.delete(l.root, n, DeleteScope.EVERYWHERE)
        assertTrue(core.log.isEmpty()); assertNull(l.trash.single().coreId)
        assertTrue(File(dir, ".trash").list()!!.any { it.endsWith(".mdnote") })
    }

    @Test fun purgeAndTheCoresOwnListShowInTheTrash() {
        val (v, l, core) = setup()
        core.held["id9"] = "Old/Gone.md" to "t".toByteArray()
        assertTrue(v.applyCoreTrash(l, core.list()))
        val t = l.trash.single(); assertEquals("id9", t.coreId); assertEquals(listOf("Old"), t.from); assertEquals("Gone", t.file.name)
        assertFalse(v.applyCoreTrash(l, core.list())) // nothing new the second time
        l.purge(t)
        assertTrue(core.held.isEmpty() && l.trash.isEmpty())
        core.held["id10"] = "X.md" to ByteArray(0); v.applyCoreTrash(l, core.list()); core.held.clear()
        assertTrue(v.applyCoreTrash(l, core.list()) && l.trash.isEmpty()) // restored or emptied elsewhere: it leaves the list
    }

    @Test fun aRestoreThatTheCoreRefusesChangesNothing() {
        val (v, l, core) = setup()
        core.held["id1"] = "A.md" to "old".toByteArray(); v.applyCoreTrash(l, core.list())
        File(dir, "A.md").writeText("taken") // a file with that name appeared outside the app, which the library has not seen
        val t = l.trash.single()
        assertTrue(runCatching { l.restore(t) }.exceptionOrNull() is IOException)
        assertEquals("taken", File(dir, "A.md").readText())
        assertTrue(l.trash.single() === t && core.held.containsKey("id1") && l.root.files.isEmpty())
    }
}
