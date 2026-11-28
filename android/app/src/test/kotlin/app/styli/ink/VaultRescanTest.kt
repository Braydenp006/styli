package app.styli.ink

import app.styli.ink.proto.Tool
import java.io.File
import java.nio.file.Files
import org.junit.After
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

// Another app or a computer changes the folder while Styli is away. The scan changes only what the app holds in memory:
// it never writes, moves or deletes a file, and a note whose folder is gone is kept (missing), never made again by itself.
class VaultRescanTest {
    private lateinit var dir: File
    private var now = 1_000L
    private fun vault() = Vault(dir, clock = { now++ }).also { it.settleMs = -1 } // nothing counts as freshly written

    @Before fun setUp() { dir = Files.createTempDirectory("rescan").toFile() }
    @After fun tearDown() { dir.deleteRecursively() }

    private fun pts(k: Int) = listOf(Pt(k.toFloat(), k.toFloat(), 0, 0.5f), Pt(k + 4f, k + 4f, 10, 0.5f))
    private fun ink(f: NoteFile, k: Int = 1) = f.notebook!!.current.add(Tool.TOOL_PEN, 0xFF000000.toInt(), 40, pts(k))
    private fun strokes(f: NoteFile) = f.notebook!!.current.items.size

    /** The app has left: its state is saved and the disk looked at. Returns the vault and library, as the app would hold them. */
    private fun left(): Pair<Vault, Library> {
        val v = vault(); val l = v.load()
        assertTrue(v.save(l).isEmpty()); v.mark()
        return v to l
    }
    private fun made() {
        val v = vault(); val l = v.load()
        val f = l.newFolder("F"); ink(l.newFile(f, "N")); ink(l.newFile(l.root, "Loose"), 7)
        assertTrue(v.save(l).isEmpty())
    }
    private fun back(v: Vault, l: Library, open: NoteFile? = null) = v.rescan(l, v.look(), open)
    private fun snapshot() = dir.walkTopDown().filter { it.isFile }.associate { it.path to it.readBytes().toList() to it.lastModified() }

    @Test fun aNoteFolderWithNoPagesYetIsNotMissing() { // a new note, or a PDF being copied in: its pages are written a moment later
        made(); val (v, l) = left()
        val n = l.root.folders.single().files.single()
        File(n.disk, "page-001.stylog").delete()
        back(v, l)
        assertFalse(n.missing)
    }

    @Test fun nothingChangedMeansNothingHappens() {
        made(); val (v, l) = left()
        val before = snapshot()
        val r = back(v, l)
        assertFalse(r.changed); assertTrue(r.reloaded.isEmpty())
        assertEquals(before, snapshot())
    }

    @Test fun aNoteAndAFolderAddedOutsideAppear() {
        made(); val (v, l) = left()
        File(dir, "F/N.ink").copyRecursively(File(dir, "Fresh/Copy.ink"))
        File(dir, "Fresh/Copy.ink/file.json").writeText("""{"name":"Copy","kind":"ink","created":5,"opened":5,"pinned":false}""")
        val r = back(v, l)
        assertTrue(r.changed)
        val fresh = l.root.folders.single { it.name == "Fresh" }
        assertEquals(listOf("Copy"), fresh.files.map { it.name })
        assertNull(v.autosave(l, null)) // arriving is not a change to write
    }

    @Test fun aNoteDeletedOutsideIsKeptMissingAndNeverWrittenBack() {
        made(); val (v, l) = left()
        File(dir, "F/N.ink").deleteRecursively()
        val n = l.root.folders.single().files.single()
        back(v, l)
        assertTrue(n.missing)
        n.pinned = true // a change to a missing note: the autosave must not make its folder again
        v.autosave(l, null); v.save(l)
        assertFalse(File(dir, "F/N.ink").exists())
        assertEquals(listOf(n), l.root.folders.single().files) // still listed
    }

    @Test fun aMissingNoteIsPutBackFromWhatTheAppHolds() {
        made(); val (v, l) = left()
        val f = l.root.folders.single(); val n = f.files.single()
        v.readPages(n.disk!!).let { v.attachPages(n, n.disk!!, it) }
        File(dir, "F").deleteRecursively()
        back(v, l)
        assertTrue(n.missing)
        assertNull(v.putBack(l, f, n))
        assertFalse(n.missing)
        val again = vault().load()
        assertEquals(1, again.root.folders.single().files.single().let { x -> vault().readPages(x.disk!!).notebook.current.items.size })
    }

    @Test fun aFolderAndANoteRenamedOutsideShowTheirNewNames() {
        made(); val (v, l) = left()
        assertTrue(File(dir, "F").renameTo(File(dir, "Renamed")))
        assertTrue(File(dir, "Renamed/N.ink").renameTo(File(dir, "Renamed/Newer.ink")))
        back(v, l)
        val f = l.root.folders.single()
        assertEquals("Renamed", f.name); assertEquals(listOf("Newer"), f.files.map { it.name })
        v.save(l)
        assertTrue(File(dir, "Renamed/Newer.ink").exists()); assertFalse(File(dir, "F").exists()) // saving does not rename them back
        assertEquals("Renamed", vault().load(pages = false).root.folders.single().name)
    }

    @Test fun namesWithSpacesWork() {
        made(); val (v, l) = left()
        assertTrue(File(dir, "F").renameTo(File(dir, "Maths test")))
        back(v, l)
        assertEquals("Maths test", l.root.folders.single().name)
        v.save(l); v.mark()
        assertTrue(File(dir, "Maths test/N.ink").renameTo(File(dir, "Maths test/Calculus notes test.ink")))
        back(v, l)
        assertEquals(listOf("Calculus notes test"), l.root.folders.single().files.map { it.name })
    }

    @Test fun aNoteRenamedOutsideFollowsItsNewPlace() {
        made(); val (v, l) = left()
        val n = l.root.files.single()
        assertTrue(File(dir, "Loose.ink").renameTo(File(dir, "F/Elsewhere.ink")))
        val r = back(v, l)
        assertFalse(n.missing)
        assertEquals(File(dir, "F/Elsewhere.ink"), n.disk)
        assertTrue(l.root.files.isEmpty()); assertTrue(n in l.root.folders.single().files)
        assertEquals(listOf(n), r.reloaded)
    }

    @Test fun aNoteChangedOutsideIsReadAgainAndAStaleReadIsRefused() {
        made(); val (v, l) = left()
        val n = l.root.folders.single().files.single()
        v.attachPages(n, n.disk!!, v.readPages(n.disk!!))
        val old = v.readPages(n.disk!!); val stamp = n.stamp
        vault().let { o -> val ol = o.load(); ink(ol.root.folders.single().files.single(), 30); assertTrue(o.save(ol).isEmpty()) } // another app draws
        val r = back(v, l)
        assertEquals(listOf(n), r.reloaded); assertNull(n.notebook)
        assertFalse(v.attachPages(n, n.disk!!, old, stamp)) // a read begun before the change is not handed over
        assertTrue(v.attachPages(n, n.disk!!, v.readPages(n.disk!!)))
        assertEquals(2, strokes(n))
        assertNull(v.autosave(l, null))
    }

    @Test fun aNoteWithUnsavedInkThatChangedOutsideKeepsItsInkAsACopy() {
        made(); val (v, l) = left()
        val f = l.root.folders.single(); val n = f.files.single()
        v.attachPages(n, n.disk!!, v.readPages(n.disk!!))
        vault().let { o -> val ol = o.load(); ink(ol.root.folders.single().files.single(), 30); assertTrue(o.save(ol).isEmpty()) } // another app draws
        val page = File(n.disk, "page-001.stylog"); val onDisk = page.readBytes()
        ink(n, 50) // drawn here before the scan, not saved yet
        val r = back(v, l, open = n)
        assertEquals(listOf("N" to "N (this device)"), r.copies); assertTrue(r.conflicts.isEmpty())
        assertArrayEquals(onDisk, page.readBytes()) // the outside version is left exactly as it is
        assertNull(n.notebook); assertNull(n.loadError) // and is read again
        val copy = f.files.single { it.name == "N (this device)" }
        v.save(l); v.flush()
        val again = vault().load()
        val saved = again.root.folders.single().files.single { it.name == "N (this device)" }
        assertEquals(2, saved.notebook!!.current.items.size) // the first stroke and the new one
        assertNull(vault().let { x -> val l2 = x.load(); x.autosave(l2, null) })
    }

    @Test fun ifTheCopyCannotBeWrittenTheInkStaysInMemoryAndNothingIsWritten() {
        made(); val (v, l) = left()
        val f = l.root.folders.single(); val n = f.files.single()
        v.attachPages(n, n.disk!!, v.readPages(n.disk!!))
        vault().let { o -> val ol = o.load(); ink(ol.root.folders.single().files.single(), 30); assertTrue(o.save(ol).isEmpty()) }
        val page = File(n.disk, "page-001.stylog"); val onDisk = page.readBytes()
        ink(n, 50)
        val blocker = File(dir, "F"); blocker.setWritable(false) // no new folder can be made in F
        org.junit.Assume.assumeFalse("running as root: permissions do not apply", File(blocker, "probe").let { it.mkdir().also { ok -> it.delete() } })
        try {
            val r = back(v, l, open = n)
            assertTrue(r.copies.isEmpty()); assertEquals(listOf(n), r.conflicts); assertNotNull(n.loadError); assertEquals(2, strokes(n))
        } finally { blocker.setWritable(true) }
        v.autosave(l, n); v.save(l)
        assertArrayEquals(onDisk, page.readBytes())
    }

    @Test fun aFileStillBeingWrittenIsLeftForTheNextScan() {
        made(); val (v, l) = left()
        v.settleMs = 60_000 // everything just written counts as fresh
        File(dir, "F/N.ink").copyRecursively(File(dir, "F/Late.ink"))
        File(dir, "F/Late.ink/file.json").writeText("""{"name":"Late","kind":"ink","created":9,"opened":9,"pinned":false}""")
        val r = back(v, l)
        assertTrue(r.pending)
        assertEquals(listOf("N"), l.root.folders.single().files.map { it.name })
        v.settleMs = -1
        assertTrue(back(v, l).changed)
        assertEquals(setOf("N", "Late"), l.root.folders.single().files.map { it.name }.toSet())
    }

    @Test fun theScanItselfNeverTouchesTheDisk() {
        made(); val (v, l) = left()
        File(dir, "F/N.ink").deleteRecursively()
        File(dir, "Loose.ink").renameTo(File(dir, "Moved.ink"))
        val before = snapshot()
        back(v, l)
        assertEquals(before, snapshot())
    }

    @Test fun anUnplugedRootMarksNothingMissing() {
        made(); val (v, l) = left()
        val moved = File(dir.parentFile, dir.name + "-away"); assertTrue(dir.renameTo(moved))
        try { back(v, l); assertTrue(l.root.allFiles().none { it.second.missing }) } finally { moved.renameTo(dir) }
    }
}
