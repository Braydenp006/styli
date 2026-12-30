package app.styli.ink

import app.styli.ink.proto.Tool
import java.io.File
import java.io.IOException
import java.nio.file.Files
import java.util.concurrent.CountDownLatch
import java.util.concurrent.atomic.AtomicBoolean
import kotlin.concurrent.thread
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

// The app and the sync core both write in the notebooks' folders: one never does while the other has the folder.
class NotebookLockTest {
    private lateinit var dir: File
    private lateinit var v: Vault
    private lateinit var lib: Library
    private lateinit var f: Folder
    private lateinit var n: NoteFile
    private var now = 1_000L

    @Before fun setUp() {
        dir = Files.createTempDirectory("lock").toFile()
        val made = Vault(dir, clock = { now++ })
        made.load().let { l -> ink(l.newFile(l.newFolder("F"), "N")); l.newFolder("G"); assertTrue(made.save(l).isEmpty()) }
        v = Vault(dir, clock = { now++ }).also { it.settleMs = -1 }
        lib = v.load()
        f = lib.root.folders.single { it.name == "F" }; n = f.files.single()
    }
    @After fun tearDown() { dir.deleteRecursively() }

    private fun ink(x: NoteFile, k: Int = 1) = x.notebook!!.current.add(Tool.TOOL_PEN, 0xFF000000.toInt(), 40, listOf(Pt(k.toFloat(), k.toFloat(), 0, 0.5f), Pt(k + 4f, k + 4f, 10, 0.5f)))
    private fun snapshot() = dir.walkTopDown().filter { it.isFile && ".styli" !in it.path }.associate { it.path to it.readBytes().toList() }
    private fun settled() { v.autosave(lib, null); v.flush(); v.autosave(lib, null) }

    @Test fun theCoreIsRefusedWhileANoteIsOpenAndUntilItIsSaved() {
        assertTrue(v.lock.use(n))
        assertFalse(v.lock.hold("F/N.ink")); assertFalse(v.lock.free("F/N.ink"))
        assertTrue(v.lock.hold("G/Other.ink"))
        val gate = CountDownLatch(1)
        v.beforeWrite = { gate.await() } // the disk is slow
        ink(n, 9); v.autosave(lib, n)
        v.lock.leave(n)
        v.autosave(lib, null)
        assertFalse(v.lock.hold("F/N.ink")) // closed, and the stroke is still on its way
        gate.countDown(); v.flush()
        var told = 0; v.onLetGo = { told++ }
        settled()
        assertEquals(1, told)
        assertTrue(v.lock.hold("F/N.ink"))
    }

    @Test fun aNewNoteIsNotGivenBeforeItsPagesAreWritten() {
        val gate = CountDownLatch(1)
        v.beforeWrite = { gate.await() }
        lib.newFile(f, "New")
        assertFalse(v.lock.hold("F/New.ink"))
        v.autosave(lib, null)
        assertFalse(v.lock.hold("F/New.ink"))
        gate.countDown(); v.flush(); settled()
        assertTrue(v.lock.hold("F/New.ink"))
    }

    @Test fun aPdfBeingCopiedIsNotGiven() {
        val p = lib.newPdf(f, "P", listOf(100 to 100)); p.loadError = "it is still being copied"
        settled()
        assertFalse(v.lock.hold("F/P.ink"))
        p.loadError = null
        settled()
        assertTrue(v.lock.hold("F/P.ink"))
    }

    @Test fun whileTheCoreHasItTheAppWritesNothingThere() {
        assertTrue(v.lock.hold("F/N.ink"))
        val before = snapshot()
        assertFalse(v.lock.use(n))
        for (change in listOf<() -> Unit>(
            { lib.renameFile(f, n, "M") }, { lib.moveFile(f, n, lib.root) }, { lib.delete(f, n) },
            { lib.renameFolder(f, "H") }, { lib.moveFolder(f, lib.root.folders.single { it.name == "G" }) }, { lib.deleteFolder(f) },
            { v.writeCover(n, CoverPage.blank()) }, { v.removeCover(n) },
        )) { assertThrows(IOException::class.java) { change() } }
        n.pinned = true
        assertEquals(emptyList<String>(), v.autosave(lib, null))
        assertEquals(before, snapshot())
        assertEquals("N", n.name); assertSame(n, f.files.single()); assertEquals("F", f.name)
        v.lock.release("F/N.ink", "")
        assertFalse(v.lock.use(n)) // the app has not caught up yet
        v.autosave(lib, null)
        assertEquals(before, snapshot())
        assertTrue(v.afterCore(lib))
        assertTrue(v.lock.use(n)); assertTrue(n.pinned)
        v.autosave(lib, null)
        assertEquals(true, MiniJson.parse(File(dir, "F/N.ink/file.json").readText())!!["pinned"])
    }

    @Test fun aNameTheCoreIsAboutToMakeIsNotTaken() {
        assertTrue(v.lock.hold("F/New.ink"))
        assertThrows(IOException::class.java) { lib.newFile(f, "New") }
        assertFalse(File(dir, "F/New.ink").exists())
    }

    @Test fun whatTheCoreChangedIsReadAgain() {
        assertEquals(1, n.notebook!!.current.items.size)
        // Another device's page with two strokes, as a pull would write it.
        val other = Files.createTempDirectory("other").toFile()
        try {
            dir.copyRecursively(other, overwrite = true)
            val v2 = Vault(other, clock = { now++ }); val l2 = v2.load()
            ink(l2.root.folders.single { it.name == "F" }.files.single(), 7); assertTrue(v2.save(l2).isEmpty())
            assertTrue(v.lock.hold("F/N.ink"))
            File(other, "F/N.ink").copyRecursively(File(dir, "F/N.ink"), overwrite = true)
            v.lock.release("F/N.ink", "")
        } finally { other.deleteRecursively() }
        assertTrue(v.afterCore(lib))
        assertNull(n.notebook)
        assertTrue(v.attachPages(n, n.disk!!, v.readPages(n.disk!!)))
        assertEquals(2, n.notebook!!.current.items.size)
        assertNull(v.autosave(lib, null)) // nothing of it is a change to write
        assertFalse(v.afterCore(lib))
    }

    @Test fun aReadBegunBeforeIsNotHandedOver() {
        val pages = v.readPages(n.disk!!); val stamp = n.stamp
        v.lock.hold("F/N.ink"); v.lock.release("F/N.ink", ""); v.afterCore(lib)
        assertFalse(v.attachPages(n, n.disk!!, pages, stamp))
    }

    @Test fun whatTheCoreMovedGoesAlong() {
        assertTrue(v.lock.hold("F/N.ink")); assertTrue(v.lock.hold("G/N.ink"))
        assertTrue(File(dir, "F/N.ink").renameTo(File(dir, "G/N.ink")))
        assertFalse(v.rescan(lib, v.look(), null).changed) // a scan in between takes it for neither missing nor new
        assertFalse(n.missing)
        v.lock.release("F/N.ink", "G/N.ink")
        assertTrue(v.afterCore(lib))
        assertTrue(f.files.isEmpty())
        assertSame(n, lib.root.folders.single { it.name == "G" }.files.single())
        assertEquals(File(dir, "G/N.ink"), n.disk)
        assertNull(v.autosave(lib, null))
    }

    @Test fun aMoveToAFolderTheAppDoesNotKnowWaitsForIt() {
        v.lock.hold("F/N.ink"); v.lock.hold("New/N.ink")
        File(dir, "New").mkdirs(); assertTrue(File(dir, "F/N.ink").renameTo(File(dir, "New/N.ink")))
        v.lock.release("F/N.ink", "New/N.ink")
        assertFalse(v.afterCore(lib)); assertTrue(v.lock.waiting); assertFalse(v.lock.use(n))
        v.rescan(lib, v.look(), null, foreground = true)
        assertTrue(v.afterCore(lib)); assertFalse(v.lock.waiting)
        assertSame(n, lib.root.folders.single { it.name == "New" }.files.single())
    }

    @Test fun whatTheCoreDeletedLeavesTheListAndIsNotMissing() {
        v.lock.hold("F/N.ink"); File(dir, "F/N.ink").deleteRecursively(); v.lock.release("F/N.ink", "")
        v.rescan(lib, v.look(), null, foreground = true)
        assertFalse(n.missing)
        assertTrue(v.afterCore(lib))
        assertTrue(f.files.isEmpty())
        v.autosave(lib, null)
        assertFalse(File(dir, "F/N.ink").exists())
    }

    @Test fun whatTheCorePulledAppears() {
        v.lock.hold("G/New.ink")
        File(dir, "F/N.ink").copyRecursively(File(dir, "G/New.ink")); File(dir, "G/New.ink/file.json").delete()
        v.lock.release("G/New.ink", "")
        assertTrue(v.afterCore(lib))
        assertEquals(listOf("New"), lib.root.folders.single { it.name == "G" }.files.map { it.name })
        assertNull(v.autosave(lib, null))
    }

    @Test fun aClosingScreenRefusesTheCoreAndTheNextOneWaitsForIt() {
        assertTrue(v.lock.hold("F/N.ink"))
        val done = AtomicBoolean(false)
        val t = thread { Thread.sleep(150); done.set(true); v.lock.release("F/N.ink", "") }
        v.lock.shut()
        assertFalse(done.get()) // closing does not wait
        NotebookLock.settleLast()
        assertTrue(done.get()); t.join()
        assertFalse(v.lock.hold("G/Other.ink"))
    }

    // The core pulls over and over in one thread while the person opens, draws and closes in the other: no stroke is lost,
    // and neither ever has the folder while the other does.
    @Test fun twoThreads() {
        val stop = AtomicBoolean(false); var pulls = 0
        val bad = java.util.concurrent.ConcurrentLinkedQueue<String>()
        val page = File(dir, "F/N.ink").listFiles()!!.single { it.name.startsWith("page-") }
        val inside = AtomicBoolean(false)
        val core = thread {
            while (!stop.get()) {
                if (!v.lock.hold("F/N.ink")) { Thread.sleep(1); continue }
                inside.set(true)
                val bytes = page.readBytes() // checks it, and replaces it with the same: a stroke added in between would go
                Thread.sleep(1)
                val tmp = File(page.parentFile, ".tmp"); tmp.writeBytes(bytes); tmp.renameTo(page)
                pulls++
                inside.set(false)
                v.lock.release("F/N.ink", "")
                Thread.sleep(1)
            }
        }
        var drawn = 1; var opens = 0
        val end = System.currentTimeMillis() + 1500
        while (System.currentTimeMillis() < end) {
            v.afterCore(lib)
            if (n.notebook == null) v.attachPages(n, n.disk!!, v.readPages(n.disk!!), n.stamp)
            if (!v.lock.use(n)) { Thread.sleep(1); continue }
            opens++
            if (inside.get()) bad.add("opened while the core was inside")
            if (n.notebook!!.current.items.size != drawn) bad.add("opened with ${n.notebook!!.current.items.size} strokes of $drawn")
            ink(n, drawn); drawn++
            v.autosave(lib, n)
            v.lock.leave(n)
            settled()
        }
        stop.set(true); core.join()
        assertTrue(bad.toString(), bad.isEmpty())
        assertTrue("pulls $pulls, opens $opens", pulls > 5 && opens > 5)
        v.afterCore(lib)
        assertEquals(drawn, InkLogReader.read(page.readBytes()).page.items.size)
        assertNotNull(n.disk)
    }
}
