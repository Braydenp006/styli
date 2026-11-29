package app.styli.ink

import java.io.File
import java.nio.file.Files
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

// A Markdown file is a plain `Name.md` in its folder: exactly its text, nothing added. Its pin and opened time are kept in
// the folder's `.folder.json` (the root's too). It is made, renamed, moved, trashed and restored like any note.
class VaultMarkdownTest {
    private lateinit var dir: File
    private var now = 1_000L
    private fun vault() = Vault(dir, clock = { now++ }).also { it.settleMs = -1 }

    @Before fun setUp() { dir = Files.createTempDirectory("md").toFile() }
    @After fun tearDown() { dir.deleteRecursively() }

    @Test fun aNewFileIsAnEmptyPlainFileAndItsTextIsNeverTouched() {
        val v = vault(); val l = v.load()
        val f = l.newFolder("F")
        val n = l.addFile(f, "Pasta", FileKind.MARKDOWN)
        val disk = File(dir, "F/Pasta.md")
        assertTrue(disk.isFile); assertEquals(0L, disk.length()); assertEquals(disk, n.disk)
        disk.writeText("# Pasta\nboil water\n") // what the editor does
        l.setPinned(n, true); l.open(n)
        assertTrue(v.save(l).isEmpty())
        assertEquals("# Pasta\nboil water\n", disk.readText()) // the app's saves leave the text alone
    }

    @Test fun pinAndOpenedTimeComeBackAfterALoadAndTheFolderFileHoldsThem() {
        val v = vault(); val l = v.load()
        val f = l.newFolder("F"); val n = l.addFile(f, "Pasta", FileKind.MARKDOWN)
        val top = l.addFile(l.root, "Loose", FileKind.MARKDOWN)
        l.setPinned(n, true); now = 5_000; l.open(n); l.setPinned(top, true)
        assertTrue(v.save(l).isEmpty())
        assertTrue(File(dir, "F/.folder.json").readText().contains("Pasta.md"))
        assertTrue(File(dir, ".folder.json").readText().contains("Loose.md")) // the root keeps its own
        val back = vault().load()
        val p = back.root.folders.single().files.single()
        assertEquals("Pasta", p.name); assertEquals(FileKind.MARKDOWN, p.kind); assertTrue(p.pinned); assertEquals(5_000L, p.opened)
        assertTrue(back.root.files.single().pinned)
    }

    @Test fun anOutsideFileWithNoDetailsLoadsWithItsFileTimes() {
        File(dir, "Notes").mkdirs(); File(dir, "Notes/Idea.MD").writeText("x"); File(dir, "Notes/.hidden.md").writeText("x"); File(dir, "Notes/readme.txt").writeText("x")
        val l = vault().load()
        assertEquals(listOf("Idea"), l.root.folders.single().files.map { it.name })
        assertFalse(l.root.folders.single().files.single().pinned)
    }

    @Test fun renamingAndMovingMoveTheFileAndNeverOverwriteOne() {
        val v = vault(); val l = v.load()
        val a = l.newFolder("A"); val b = l.newFolder("B")
        val n = l.addFile(a, "N", FileKind.MARKDOWN); File(dir, "A/N.md").writeText("one")
        File(dir, "B/N.md").writeText("two") // a different file already there (outside the app)
        l.renameFile(a, n, "M")
        assertEquals("one", File(dir, "A/M.md").readText()); assertFalse(File(dir, "A/N.md").exists())
        l.moveFile(a, n, b)
        assertEquals("one", File(dir, "B/M.md").readText()); assertEquals("two", File(dir, "B/N.md").readText())
        l.renameFolder(b, "C")
        assertEquals(File(dir, "C/M.md"), n.disk); assertEquals("one", n.disk!!.readText())
    }

    @Test fun theTrashKeepsTheFileAndRestoreBringsItBackAndPurgeIsTheOnlyWayOut() {
        val v = vault(); val l = v.load()
        val f = l.newFolder("F"); val n = l.addFile(f, "Pasta", FileKind.MARKDOWN)
        File(dir, "F/Pasta.md").writeText("keep me"); l.setPinned(n, true)
        l.delete(f, n)
        assertFalse(File(dir, "F/Pasta.md").exists())
        val t = l.trash.single()
        assertEquals("keep me", t.file.disk!!.listFiles()!!.single { it.name == "Pasta.md" }.readText())
        val reloaded = vault().load()
        assertEquals("keep me", reloaded.trash.single().file.disk!!.listFiles()!!.single { it.name == "Pasta.md" }.readText()) // listed after a restart
        assertTrue(reloaded.trash.single().file.pinned)
        l.restore(t)
        assertEquals("keep me", File(dir, "F/Pasta.md").readText())
        assertFalse(t.file.disk!!.parentFile.listFiles()!!.any { it.name.endsWith(".mdnote") }) // the wrapper is gone
        l.delete(f, n); l.purge(l.trash.single())
        assertFalse(File(dir, ".trash").listFiles()!!.any()) // only now is it gone
    }

    @Test fun aRestoreWillNotOverwriteAFileThatTookItsName() {
        val v = vault(); val l = v.load()
        val n = l.addFile(l.root, "N", FileKind.MARKDOWN); File(dir, "N.md").writeText("old")
        l.delete(l.root, n)
        File(dir, "N.md").writeText("new, made by someone else")
        l.restore(l.trash.single())
        assertEquals("new, made by someone else", File(dir, "N.md").readText())
        assertEquals("old", File(dir, "N (2).md").readText())
    }

    @Test fun theScanFindsNewAndRemovedFilesAndNotesATextChange() {
        val v = vault(); val l = v.load()
        val n = l.addFile(l.root, "N", FileKind.MARKDOWN); File(dir, "N.md").writeText("a")
        assertTrue(v.save(l).isEmpty()); v.mark()
        File(dir, "Fresh.md").writeText("b")
        File(dir, "N.md").writeText("changed, longer"); File(dir, "N.md").setLastModified(99_000)
        val r = v.rescan(l, v.look(), null)
        assertTrue(r.changed)
        assertEquals(setOf("N", "Fresh"), l.root.files.map { it.name }.toSet())
        assertEquals(99_000L, n.modified)
        v.mark(); File(dir, "Fresh.md").delete()
        v.rescan(l, v.look(), null)
        assertEquals(listOf("N"), l.root.files.map { it.name })
    }

    @Test fun anUnpluggedFolderDropsNothing() {
        val v = vault(); val l = v.load()
        l.addFile(l.root, "N", FileKind.MARKDOWN); File(dir, "N.md").writeText("a")
        assertTrue(v.save(l).isEmpty()); v.mark()
        val moved = File(dir.parentFile, dir.name + "-away"); assertTrue(dir.renameTo(moved))
        try { v.rescan(l, v.look(), null); assertEquals(1, l.root.files.size) } finally { moved.renameTo(dir) }
        assertNotNull(File(dir, "N.md"))
    }

    @Test fun aRenameOrMoveKeepsThePinAfterARestart() { // the info file must follow the new name and folder
        val v = vault(); val l = v.load()
        val a = l.newFolder("A"); val b = l.newFolder("B")
        val n = l.addFile(a, "N", FileKind.MARKDOWN); l.setPinned(n, true)
        assertTrue(v.save(l).isEmpty())
        l.renameFile(a, n, "M"); assertTrue(v.save(l).isEmpty())
        assertTrue(vault().load().root.folders.first { it.name == "A" }.files.single().pinned)
        l.moveFile(a, n, b); assertTrue(v.save(l).isEmpty())
        val back = vault().load()
        assertEquals(0, back.root.folders.first { it.name == "A" }.files.size)
        val m = back.root.folders.first { it.name == "B" }.files.single()
        assertEquals("M", m.name); assertTrue(m.pinned)
        l.delete(b, n); assertTrue(v.save(l).isEmpty())
        l.restore(l.trash.single()); assertTrue(v.save(l).isEmpty())
        assertTrue(vault().load().root.folders.first { it.name == "B" }.files.single().pinned)
    }

    @Test fun theForegroundScanFollowsMarkdownButLeavesInkAlone() {
        val v = vault(); val l = v.load()
        val ink = l.newFile(l.root, "Draw"); ink.notebook!!.current.add(app.styli.ink.proto.Tool.TOOL_PEN, 0xFF000000.toInt(), 40, listOf(Pt(1f, 1f, 0, 0.5f), Pt(5f, 5f, 10, 0.5f)))
        assertTrue(v.save(l).isEmpty()); v.mark()
        // The app writes more ink, then a sync drops a Markdown file in.
        ink.notebook!!.current.add(app.styli.ink.proto.Tool.TOOL_PEN, 0xFF000000.toInt(), 40, listOf(Pt(2f, 2f, 0, 0.5f), Pt(6f, 6f, 10, 0.5f)))
        assertTrue(v.save(l).isEmpty())
        File(dir, "Pulled.md").writeText("from the atrium")
        val pages = ink.notebook
        val r = v.rescan(l, v.look(), null, foreground = true)
        assertTrue(r.changed)
        assertEquals(setOf("Draw", "Pulled"), l.root.files.map { it.name }.toSet())
        assertTrue("the ink was read again under the pen", ink.notebook === pages && r.reloaded.isEmpty())
    }
}
