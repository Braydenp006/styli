package app.styli.ink

import app.styli.ink.proto.Tool
import java.io.File
import java.nio.file.Files
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

// note.json is what belongs to a note and syncs (title, kind, made); a note with no pages left shows a blank one.
class VaultNoteJsonTest {
    private lateinit var dir: File
    private var now = 1_000L
    private fun vault() = Vault(dir, clock = { now++ }).also { it.settleMs = -1 }
    @Before fun setUp() { dir = Files.createTempDirectory("notejson").toFile() }
    @After fun tearDown() { dir.deleteRecursively() }

    private fun json(p: String) = MiniJson.parse(File(dir, p).readText())
    private fun put(p: String, text: String) = File(dir, p).writeText(text)
    private fun made(name: String = "N", pdf: Boolean = false): NoteFile {
        val v = vault(); val l = v.load()
        val f = if (pdf) l.newPdf(l.root, name, listOf(100 to 100)) else l.newFile(l.root, name)
        f.notebook!!.current.add(Tool.TOOL_PEN, 0xFF000000.toInt(), 40, listOf(Pt(1f, 1f, 0, 0.5f), Pt(5f, 5f, 10, 0.5f)))
        assertTrue(v.save(l).isEmpty())
        return f
    }
    private fun one(v: Vault = vault()) = v.load().root.files.single()
    private fun pages(d: String = "N.ink") = File(dir, d).list()!!.filter { it.startsWith("page-") }
    private fun emptied() { made(); File(dir, "N.ink/.deleted").mkdirs(); pages().forEach { File(dir, "N.ink/$it").renameTo(File(dir, "N.ink/.deleted/$it")) } }

    @Test fun aNewNoteHasOneAndOpeningOrPinningDoesNotTouchIt() {
        val f = made()
        assertEquals(mapOf("title" to "N", "kind" to "ink", "made" to f.created), json("N.ink/note.json"))
        val v = vault(); val l = v.load(); val n = l.root.files.single()
        val before = File(dir, "N.ink/note.json").let { it.setLastModified(5000); it.lastModified() }
        l.open(n); l.setPinned(n, true); v.save(l)
        assertEquals(before, File(dir, "N.ink/note.json").lastModified())
    }

    @Test fun aPdfAddedWithAPresetSaysSoAndKeepsItOnRename() {
        val v = vault(); val l = v.load()
        val f = l.newPdf(l.root, "D", listOf(100 to 100), preset = "lab")
        assertTrue(v.save(l).isEmpty())
        assertEquals(mapOf("title" to "D", "kind" to "pdf", "made" to f.created, "preset" to "lab"), json("D.ink/note.json"))
        l.renameFile(l.root, f, "E"); assertTrue(v.save(l).isEmpty())
        assertEquals("lab", json("E.ink/note.json")["preset"])
        val v2 = vault(); val l2 = v2.load(); assertTrue(v2.save(l2).isEmpty()) // read back from disk, not added here: kept as it is
        assertEquals("lab", json("E.ink/note.json")["preset"])
    }

    @Test fun aPdfNoteArrivesAsOneWithoutItsFileJson() {
        val f = made(pdf = true)
        File(dir, "N.ink/file.json").delete() // it does not sync
        one().let { assertEquals(FileKind.PDF, it.kind); assertEquals(f.created, it.created) }
    }

    @Test fun aTitleThatIsNoFileNameIsKept() {
        made("A/B?")
        File(dir, "A_B_.ink/file.json").delete()
        assertEquals("A/B?", one().name)
    }

    @Test fun noteJsonWinsOverFileJson() {
        made()
        put("N.ink/file.json", """{"name": "Old", "kind": "ink", "created": 7, "opened": 8, "pinned": true}""")
        put("N.ink/note.json", """{"title": "N", "kind": "pdf", "made": 42}""")
        one().let { assertEquals("N", it.name); assertEquals(FileKind.PDF, it.kind); assertEquals(42, it.created); assertTrue(it.pinned); assertEquals(8, it.opened) }
    }

    @Test fun anOlderNoteGetsOneOnce() {
        val f = made(pdf = true)
        File(dir, "N.ink/note.json").delete()
        val v = vault(); val l = v.load(pages = false)
        assertEquals(emptyList<String>(), v.autosave(l, null))
        assertEquals(mapOf("title" to "N", "kind" to "pdf", "made" to f.created), json("N.ink/note.json"))
        assertNull(v.autosave(l, null))
        val v2 = vault(); assertNull(v2.autosave(v2.load(pages = false), null))
    }

    @Test fun aTimeNobodyKnowsIsNotMadeUp() {
        made()
        File(dir, "N.ink/note.json").delete(); File(dir, "N.ink/file.json").delete()
        val v = vault(); v.save(v.load())
        assertFalse("made" in json("N.ink/note.json"))
        assertEquals("N", json("N.ink/note.json")["title"])
    }

    @Test fun renamingChangesTheTitleAndNothingElse() {
        made()
        put("N.ink/note.json", """{"title": "N", "made": 42, "kind": "ink", "x": [1, 2.50, {"a": [true, null]}], "big": -1.5e+300}""")
        val v = vault(); val l = v.load()
        l.renameFile(l.root, l.root.files.single(), "M")
        val m = json("M.ink/note.json")
        assertEquals("M", m["title"]); assertEquals(42L, m["made"])
        assertEquals(listOf(1L, "2.50".toBigDecimal(), mapOf("a" to listOf(true, null))), m["x"])
        assertEquals("-1.5e+300".toBigDecimal(), m["big"])
        assertEquals("M", one().name)
    }

    @Test fun aFolderRenamedElsewhereShowsItsNewNameAndTheTitleIsLeft() { // a parked "(moving)" one, say: both devices would write theirs
        made(); File(dir, "N.ink").renameTo(File(dir, "N (moving).ink"))
        val v = vault(); val l = v.load(); val n = l.root.files.single()
        assertEquals("N (moving)", n.name)
        l.open(n); v.save(l)
        assertEquals("N", json("N (moving).ink/note.json")["title"])
    }

    @Test fun oneThatCannotBeReadIsLeftAlone() {
        made(); put("N.ink/note.json", "{\"title\": ")
        val v = vault(); val l = v.load(); val n = l.root.files.single()
        assertEquals("N", n.name)
        l.renameFile(l.root, n, "M"); v.save(l)
        assertEquals("{\"title\": ", File(dir, "M.ink/note.json").readText())
        assertEquals("M", one().name)
    }

    @Test fun aTitleChangedByTheCoreIsFollowed() {
        made("A/B"); val v = vault(); val l = v.load(); val n = l.root.files.single()
        v.lock.hold("A_B.ink"); put("A_B.ink/note.json", """{"title":"A:B","kind":"ink","made":1}"""); v.lock.release("A_B.ink", "")
        v.afterCore(l)
        assertEquals("A:B", n.name)
        v.save(l)
        assertEquals("A:B", json("A_B.ink/note.json")["title"])
    }

    @Test fun aNotebookWithNoPagesShowsAndGetsOneOnlyWhenOpened() {
        emptied()
        val v = vault(); val l = v.load(pages = false); val n = l.root.files.single()
        assertTrue(v.attachPages(n, n.disk!!, v.readPages(n.disk!!)))
        assertEquals(1, n.notebook!!.pages.size)
        l.setPinned(n, true); v.save(l)
        assertTrue(pages().isEmpty()) // pinned, and still not there
        assertTrue(v.lock.hold("N.ink")); v.lock.release("N.ink", ""); v.afterCore(l) // nor does it keep the core out
        v.attachPages(n, n.disk!!, v.readPages(n.disk!!))
        assertTrue(v.lock.use(n)); l.open(n)
        v.autosave(l, n); v.flush()
        assertEquals(1, pages().size)
        v.lock.leave(n); v.autosave(l, null); v.flush(); v.autosave(l, null)
        assertTrue(v.lock.hold("N.ink"))
        assertEquals(1, one().notebook!!.pages.size)
    }

    @Test fun aStrokeOnTheBlankPageIsSavedEvenIfClosedAtOnce() {
        emptied()
        val v = vault(); val l = v.load(); val n = l.root.files.single()
        v.lock.use(n)
        n.notebook!!.current.add(Tool.TOOL_PEN, 0xFF000000.toInt(), 40, listOf(Pt(1f, 1f, 0, 0.5f), Pt(5f, 5f, 10, 0.5f)))
        v.lock.leave(n)
        assertTrue(v.save(l).isEmpty())
        assertEquals(1, one().notebook!!.current.items.size)
    }

    @Test fun lookedAtForLessThanASecondTheCoreStillGetsIt() {
        emptied()
        val v = vault(); val l = v.load(); val n = l.root.files.single()
        v.lock.use(n); v.lock.leave(n)
        v.save(l)
        assertTrue(pages().isEmpty()); assertTrue(v.lock.hold("N.ink"))
    }

    @Test fun pagesThatComeBackTakeTheBlankOnesPlace() {
        emptied()
        val v = vault(); val l = v.load(); val n = l.root.files.single()
        v.lock.hold("N.ink")
        File(dir, "N.ink/.deleted").listFiles()!!.forEach { it.renameTo(File(dir, "N.ink/${it.name}")) }
        v.lock.release("N.ink", ""); v.afterCore(l)
        v.attachPages(n, n.disk!!, v.readPages(n.disk!!))
        assertEquals(1, n.notebook!!.pages.size); assertEquals(1, n.notebook!!.current.items.size)
        v.lock.use(n); l.open(n); v.save(l)
        assertEquals(1, pages().size)
    }

    @Test fun conflictLogsAreNotPages() {
        made(); File(dir, "N.ink/${pages().single()}").copyTo(File(dir, "N.ink/conflict-page-001-abc.stylog"))
        assertEquals(1, one().notebook!!.pages.size); assertTrue(one().contested)
    }

    @Test fun aClashInTheNotebooksMarkdownMakesTheCardContested() {
        made(); val md = File(dir, "N.ink/N.md")
        md.writeText("# T\n\nfine\n"); assertFalse(one().contested)
        md.writeText("# T\n<<<<<<< this device\nmine\n=======\ntheirs\n>>>>>>> atrium\n"); assertTrue(one().contested)
        md.writeText("# T\nwrote <<<<<<< this device in a sentence\n"); assertFalse(one().contested) // only a line that starts with it
        File(dir, "N.ink/Other.md").writeText("<<<<<<< this device\n"); assertFalse(one().contested) // only the file named after the folder
    }

    @Test fun aConflictShowsWhenTheSyncMakesOneAndNoLongerOnceSettled() {
        made(); val v = vault(); val l = v.load(); val n = l.root.files.single()
        assertFalse(n.contested)
        fun core(change: () -> Unit) { assertTrue(v.lock.hold("N.ink")); change(); v.lock.release("N.ink", ""); v.afterCore(l) }
        val copy = File(dir, "N.ink/conflict-page-001-abc.stylog")
        core { File(dir, "N.ink/${pages().single()}").copyTo(copy) }
        assertTrue(n.contested)
        core { copy.delete() }
        assertFalse(n.contested)
    }

    @Test fun thePictureIsMadeAgainWhenTheSyncChangedThePage() { // a page read again counts its changes from the start
        made(); val v = vault(); val l = v.load(); val n = l.root.files.single()
        val before = Covers.version(n)
        v.lock.hold("N.ink"); v.lock.release("N.ink", ""); v.afterCore(l)
        v.attachPages(n, n.disk!!, v.readPages(n.disk!!))
        assertTrue(Covers.version(n) != before)
    }
}
